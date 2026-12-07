package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	appName   = "termius-backup"
	version   = "1.0.0"
	backupExt = ".tbk"
)

// BackupMetadata stores information about the backup
type BackupMetadata struct {
	Version        string    `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
	Hostname       string    `json:"hostname"`
	LocalKey       string    `json:"local_key"`
	TermiusProfile string    `json:"termius_profile,omitempty"`
}

func fatalf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
	os.Exit(1)
}

// backup creates a .tbk file containing all Termius data
func backup(outPath string) {
	if isTermiusRunning() {
		fmt.Println("WARNING: Termius is running. For a clean backup, close it first.")
		fmt.Print("Continue anyway? [y/N]: ")
		var answer string
		fmt.Scanln(&answer)
		if strings.ToLower(answer) != "y" {
			fmt.Println("Backup cancelled.")
			return
		}
	}

	dataDir := getTermiusDataDir()
	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		fatalf("Termius data directory not found: %s", dataDir)
	}
	profileName := filepath.Base(dataDir)
	fmt.Printf("Backing up Termius profile: %s\n", profileName)

	localKey, err := getKeychainKey()
	if err != nil {
		fatalf("%v", err)
	}

	if outPath == "" {
		hostname, _ := os.Hostname()
		hostname = strings.ReplaceAll(hostname, ".", "-")
		outPath = fmt.Sprintf("termius-%s-%s%s", hostname, time.Now().Format("2006-01-02"), backupExt)
	} else if !strings.HasSuffix(outPath, backupExt) {
		outPath += backupExt
	}

	f, err := os.Create(outPath)
	if err != nil {
		fatalf("cannot create backup file: %v", err)
	}
	defer f.Close()

	gw := gzip.NewWriter(f)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	hostname, _ := os.Hostname()
	meta := BackupMetadata{
		Version:        version,
		CreatedAt:      time.Now(),
		Hostname:       hostname,
		LocalKey:       localKey,
		TermiusProfile: profileName,
	}
	metaJSON, _ := json.MarshalIndent(meta, "", "  ")
	writeToTar(tw, "metadata.json", metaJSON)

	// LevelDB directories to backup (same relative paths on all platforms)
	dirs := []string{
		filepath.Join("Local Storage", "leveldb"),
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb"),
	}

	fileCount := 0
	for _, dir := range dirs {
		fullDir := filepath.Join(dataDir, dir)
		if _, err := os.Stat(fullDir); os.IsNotExist(err) {
			fmt.Printf("  Skipping %s (not found)\n", dir)
			continue
		}

		entries, err := os.ReadDir(fullDir)
		if err != nil {
			fmt.Printf("  Warning: cannot read %s: %v\n", dir, err)
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() || entry.Name() == "LOCK" {
				continue
			}
			filePath := filepath.Join(fullDir, entry.Name())
			tarPath := filepath.Join(dir, entry.Name())

			data, err := os.ReadFile(filePath)
			if err != nil {
				fmt.Printf("  Warning: cannot read %s: %v\n", filePath, err)
				continue
			}

			writeToTar(tw, tarPath, data)
			fileCount++
		}
	}

	for _, extra := range []string{"window-state.json", "Preferences"} {
		fp := filepath.Join(dataDir, extra)
		data, err := os.ReadFile(fp)
		if err == nil {
			writeToTar(tw, extra, data)
			fileCount++
		}
	}

	fmt.Printf("Backup created: %s (%d files)\n", outPath, fileCount)
}

// restore applies a .tbk backup file to the local Termius installation
func restore(inPath string) {
	if isTermiusRunning() {
		fatalf("Termius is running. Please close it before restoring.\n  %s", closeTermiusHint())
	}

	if _, err := os.Stat(inPath); os.IsNotExist(err) {
		fatalf("backup file not found: %s", inPath)
	}

	dataDir := getTermiusDataDir()
	profileName := filepath.Base(dataDir)

	f, err := os.Open(inPath)
	if err != nil {
		fatalf("cannot open backup file: %v", err)
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		fatalf("invalid backup file (not gzip): %v", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)

	var meta BackupMetadata
	files := make(map[string][]byte)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			fatalf("error reading backup: %v", err)
		}

		data, err := io.ReadAll(tr)
		if err != nil {
			fatalf("error reading %s from backup: %v", header.Name, err)
		}

		if header.Name == "metadata.json" {
			if err := json.Unmarshal(data, &meta); err != nil {
				fatalf("invalid metadata in backup: %v", err)
			}
		} else {
			files[header.Name] = data
		}
	}

	if meta.Version == "" {
		fatalf("invalid backup file: no metadata found")
	}

	fmt.Printf("Restoring backup from %s (created %s)\n", meta.Hostname, meta.CreatedAt.Format("2006-01-02 15:04"))
	fmt.Printf("Target Termius profile: %s\n", profileName)
	fmt.Printf("This will overwrite that profile's data. Continue? [y/N]: ")
	var answer string
	fmt.Scanln(&answer)
	if strings.ToLower(answer) != "y" {
		fmt.Println("Restore cancelled.")
		return
	}

	if meta.LocalKey != "" {
		if err := setKeychainKey(meta.LocalKey); err != nil {
			fatalf("cannot restore encryption key: %v", err)
		}
		fmt.Println("  Restored encryption key")
	}

	restored := 0
	for name, data := range files {
		destPath := filepath.Join(dataDir, name)

		if err := os.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
			fmt.Printf("  Warning: cannot create directory for %s: %v\n", name, err)
			continue
		}

		if err := os.WriteFile(destPath, data, 0600); err != nil {
			fmt.Printf("  Warning: cannot write %s: %v\n", name, err)
			continue
		}
		restored++
	}

	fmt.Printf("Restored %d files. You can now open %s.\n", restored, profileName)
}

// list shows what's in a backup file
func list(inPath string) {
	f, err := os.Open(inPath)
	if err != nil {
		fatalf("cannot open backup file: %v", err)
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		fatalf("invalid backup file: %v", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			fatalf("error reading backup: %v", err)
		}

		data, _ := io.ReadAll(tr)

		if header.Name == "metadata.json" {
			var meta BackupMetadata
			json.Unmarshal(data, &meta)
			fmt.Printf("Backup version: %s\n", meta.Version)
			fmt.Printf("Created: %s\n", meta.CreatedAt.Format("2006-01-02 15:04:05"))
			fmt.Printf("Hostname: %s\n", meta.Hostname)
			if meta.TermiusProfile == "" {
				fmt.Println("Termius profile: not recorded")
			} else {
				fmt.Printf("Termius profile: %s\n", meta.TermiusProfile)
			}
			fmt.Println("---")
		} else {
			fmt.Printf("  %s (%d bytes)\n", header.Name, len(data))
		}
	}
}

func writeToTar(tw *tar.Writer, name string, data []byte) {
	header := &tar.Header{
		Name:    name,
		Size:    int64(len(data)),
		Mode:    0600,
		ModTime: time.Now(),
	}
	if err := tw.WriteHeader(header); err != nil {
		fatalf("cannot write tar header for %s: %v", name, err)
	}
	if _, err := tw.Write(data); err != nil {
		fatalf("cannot write tar data for %s: %v", name, err)
	}
}

const repoAPI = "https://api.github.com/repos/jimmyalcala/termius-backup/releases/latest"

type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func selfUpdate() {
	fmt.Println("Checking for updates...")

	resp, err := http.Get(repoAPI)
	if err != nil {
		fatalf("cannot check for updates: %v", err)
	}
	defer resp.Body.Close()

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		fatalf("cannot parse release info: %v", err)
	}

	latest := strings.TrimPrefix(release.TagName, "v")
	if latest == version {
		fmt.Printf("Already up to date (v%s)\n", version)
		return
	}

	// Find the right binary for this platform
	binaryName := fmt.Sprintf("tb-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}

	var downloadURL string
	for _, asset := range release.Assets {
		if asset.Name == binaryName {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}
	if downloadURL == "" {
		fatalf("no binary found for %s/%s in release %s", runtime.GOOS, runtime.GOARCH, release.TagName)
	}

	fmt.Printf("Updating v%s -> v%s ...\n", version, latest)

	resp, err = http.Get(downloadURL)
	if err != nil {
		fatalf("cannot download update: %v", err)
	}
	defer resp.Body.Close()

	newBinary, err := io.ReadAll(resp.Body)
	if err != nil {
		fatalf("cannot read update: %v", err)
	}

	// Find where we're running from
	exePath, err := os.Executable()
	if err != nil {
		fatalf("cannot determine executable path: %v", err)
	}
	exePath, err = filepath.EvalSymlinks(exePath)
	if err != nil {
		fatalf("cannot resolve executable path: %v", err)
	}

	// Write new binary: rename old, write new, remove old
	oldPath := exePath + ".old"
	os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		fatalf("cannot replace binary (try with sudo): %v", err)
	}
	if err := os.WriteFile(exePath, newBinary, 0755); err != nil {
		// Rollback
		os.Rename(oldPath, exePath)
		fatalf("cannot write new binary: %v", err)
	}
	os.Remove(oldPath)

	fmt.Printf("Updated to v%s\n", latest)
}

func printUsage() {
	fmt.Printf(`%s v%s - Backup and restore Termius SSH client data

Usage:
  tb                        Backup to auto-named file
  tb <output-file>          Backup to specific file
  tb restore <backup-file>  Restore from a backup
  tb restore --profile stable <backup-file>
  tb list <backup-file>     Show backup contents
  tb update                 Update tb to latest version
  tb help                   Show this help
  tb --version              Show version

The backup includes all hosts, SSH keys, snippets, identities,
groups, and settings. The .tbk file is portable between macOS,
Windows, and Linux.

Examples:
  tb                              # Backup to auto-named file
  tb my-hosts.tbk                 # Backup to specific file
  tb restore my-hosts.tbk         # Restore from backup
  tb restore --profile stable my-hosts.tbk
  tb list my-hosts.tbk            # Show backup contents
`, appName, version)
}

func parseProfileArgs(args []string) ([]string, string, error) {
	filtered := make([]string, 0, len(args))
	profile := ""
	profileSet := false

	setProfile := func(value string) error {
		if profileSet {
			return fmt.Errorf("--profile may only be specified once")
		}
		if value == "" {
			return fmt.Errorf("--profile requires a value (stable or beta)")
		}
		profile = value
		profileSet = true
		return nil
	}

	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--profile":
			if i+1 >= len(args) {
				return nil, "", fmt.Errorf("--profile requires a value (stable or beta)")
			}
			if err := setProfile(args[i+1]); err != nil {
				return nil, "", err
			}
			i++
		case strings.HasPrefix(args[i], "--profile="):
			if err := setProfile(strings.TrimPrefix(args[i], "--profile=")); err != nil {
				return nil, "", err
			}
		default:
			filtered = append(filtered, args[i])
		}
	}
	return filtered, profile, nil
}

func configureTermiusProfile(profile string) {
	if profile == "" {
		return
	}
	if err := setTermiusProfile(profile); err != nil {
		fatalf("%v", err)
	}
}

func main() {
	args, profile, err := parseProfileArgs(os.Args[1:])
	if err != nil {
		fatalf("%v", err)
	}
	if len(args) < 1 {
		configureTermiusProfile(profile)
		// No args = backup with auto-named file
		backup("")
		return
	}

	switch args[0] {
	case "restore", "r":
		configureTermiusProfile(profile)
		if len(args) < 2 {
			fmt.Println("Usage: tb restore <backup-file>")
			os.Exit(1)
		}
		restore(args[1])
	case "list", "l":
		if profile != "" {
			fatalf("--profile can only be used with backup or restore")
		}
		if len(args) < 2 {
			fmt.Println("Usage: tb list <backup-file>")
			os.Exit(1)
		}
		list(args[1])
	case "update":
		if profile != "" {
			fatalf("--profile can only be used with backup or restore")
		}
		selfUpdate()
	case "version", "-v", "--version":
		if profile != "" {
			fatalf("--profile can only be used with backup or restore")
		}
		fmt.Printf("tb v%s\n", version)
	case "help", "-h", "--help":
		if profile != "" {
			fatalf("--profile can only be used with backup or restore")
		}
		printUsage()
	default:
		configureTermiusProfile(profile)
		// Treat argument as output filename for backup
		backup(args[0])
	}
}
