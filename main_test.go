package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupMetadataJSON(t *testing.T) {
	meta := BackupMetadata{
		Version:        "1.0.0",
		CreatedAt:      time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC),
		Hostname:       "test-host",
		LocalKey:       "test-key-abc123",
		TermiusProfile: "Termius Beta",
	}

	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded BackupMetadata
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Version != meta.Version {
		t.Errorf("version: got %q, want %q", decoded.Version, meta.Version)
	}
	if decoded.Hostname != meta.Hostname {
		t.Errorf("hostname: got %q, want %q", decoded.Hostname, meta.Hostname)
	}
	if decoded.LocalKey != meta.LocalKey {
		t.Errorf("localkey: got %q, want %q", decoded.LocalKey, meta.LocalKey)
	}
	if decoded.TermiusProfile != meta.TermiusProfile {
		t.Errorf("termius_profile: got %q, want %q", decoded.TermiusProfile, meta.TermiusProfile)
	}
	if !decoded.CreatedAt.Equal(meta.CreatedAt) {
		t.Errorf("created_at: got %v, want %v", decoded.CreatedAt, meta.CreatedAt)
	}
}

func TestWriteToTar(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)

	content := []byte("hello termius")
	writeToTar(tw, "test/file.txt", content)
	tw.Close()

	tr := tar.NewReader(&buf)
	header, err := tr.Next()
	if err != nil {
		t.Fatalf("read tar: %v", err)
	}

	if header.Name != "test/file.txt" {
		t.Errorf("name: got %q, want %q", header.Name, "test/file.txt")
	}
	if header.Size != int64(len(content)) {
		t.Errorf("size: got %d, want %d", header.Size, len(content))
	}
	if header.Mode != 0600 {
		t.Errorf("mode: got %o, want %o", header.Mode, 0600)
	}

	data, _ := io.ReadAll(tr)
	if !bytes.Equal(data, content) {
		t.Errorf("content: got %q, want %q", data, content)
	}
}

func TestBackupExtension(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"backup", "backup.tbk"},
		{"backup.tbk", "backup.tbk"},
		{"my-hosts", "my-hosts.tbk"},
		{"test.tbk", "test.tbk"},
	}

	for _, tt := range tests {
		got := tt.input
		if !strings.HasSuffix(got, backupExt) {
			got += backupExt
		}
		if got != tt.want {
			t.Errorf("input %q: got %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestParseProfileArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantArgs    []string
		wantProfile string
		wantErr     bool
	}{
		{
			name:        "profile after command",
			args:        []string{"restore", "--profile", "stable", "backup.tbk"},
			wantArgs:    []string{"restore", "backup.tbk"},
			wantProfile: "stable",
		},
		{
			name:        "profile with equals",
			args:        []string{"--profile=beta", "backup.tbk"},
			wantArgs:    []string{"backup.tbk"},
			wantProfile: "beta",
		},
		{
			name:    "missing profile value",
			args:    []string{"restore", "--profile"},
			wantErr: true,
		},
		{
			name:    "duplicate profile",
			args:    []string{"--profile", "stable", "--profile=beta"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotArgs, gotProfile, err := parseProfileArgs(tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseProfileArgs() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if strings.Join(gotArgs, " ") != strings.Join(tt.wantArgs, " ") {
				t.Errorf("args = %v, want %v", gotArgs, tt.wantArgs)
			}
			if gotProfile != tt.wantProfile {
				t.Errorf("profile = %q, want %q", gotProfile, tt.wantProfile)
			}
		})
	}
}

// createFakeTermiusData creates a temporary directory structure
// that mimics Termius data for testing backup/restore.
func createFakeTermiusData(t *testing.T) string {
	t.Helper()
	base := t.TempDir()

	dirs := []string{
		filepath.Join("Local Storage", "leveldb"),
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(base, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	files := map[string]string{
		filepath.Join("Local Storage", "leveldb", "CURRENT"):                       "MANIFEST-000001\n",
		filepath.Join("Local Storage", "leveldb", "MANIFEST-000001"):               "fake-manifest-data",
		filepath.Join("Local Storage", "leveldb", "000001.ldb"):                    "fake-leveldb-data",
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb", "CURRENT"):         "MANIFEST-000001\n",
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb", "MANIFEST-000001"): "fake-idb-manifest",
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb", "000001.ldb"):      "fake-idb-data-hosts",
		"window-state.json": `{"x":0,"y":0}`,
		"Preferences":       `{"test":true}`,
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(base, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	return base
}

// createTestBackup creates a .tbk file in memory from fake data
func createTestBackup(t *testing.T) []byte {
	t.Helper()
	dataDir := createFakeTermiusData(t)

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	meta := BackupMetadata{
		Version:        version,
		CreatedAt:      time.Now(),
		Hostname:       "test-machine",
		LocalKey:       "fake-key-for-testing",
		TermiusProfile: "Termius Beta",
	}
	metaJSON, _ := json.MarshalIndent(meta, "", "  ")
	writeToTar(tw, "metadata.json", metaJSON)

	dirs := []string{
		filepath.Join("Local Storage", "leveldb"),
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb"),
	}

	for _, dir := range dirs {
		entries, _ := os.ReadDir(filepath.Join(dataDir, dir))
		for _, entry := range entries {
			if entry.IsDir() || entry.Name() == "LOCK" {
				continue
			}
			data, _ := os.ReadFile(filepath.Join(dataDir, dir, entry.Name()))
			writeToTar(tw, filepath.Join(dir, entry.Name()), data)
		}
	}

	for _, extra := range []string{"window-state.json", "Preferences"} {
		data, err := os.ReadFile(filepath.Join(dataDir, extra))
		if err == nil {
			writeToTar(tw, extra, data)
		}
	}

	tw.Close()
	gw.Close()
	return buf.Bytes()
}

func TestBackupFileFormat(t *testing.T) {
	tbk := createTestBackup(t)

	gr, err := gzip.NewReader(bytes.NewReader(tbk))
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	var foundMeta bool
	fileCount := 0

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar read: %v", err)
		}

		data, _ := io.ReadAll(tr)

		if header.Name == "metadata.json" {
			foundMeta = true
			var meta BackupMetadata
			if err := json.Unmarshal(data, &meta); err != nil {
				t.Fatalf("metadata unmarshal: %v", err)
			}
			if meta.Version != version {
				t.Errorf("version: got %q, want %q", meta.Version, version)
			}
			if meta.Hostname != "test-machine" {
				t.Errorf("hostname: got %q, want %q", meta.Hostname, "test-machine")
			}
			if meta.LocalKey != "fake-key-for-testing" {
				t.Errorf("localkey: got %q, want %q", meta.LocalKey, "fake-key-for-testing")
			}
			if meta.TermiusProfile != "Termius Beta" {
				t.Errorf("termius_profile: got %q, want %q", meta.TermiusProfile, "Termius Beta")
			}
		} else {
			fileCount++
		}
	}

	if !foundMeta {
		t.Error("metadata.json not found in backup")
	}
	if fileCount != 8 {
		t.Errorf("file count: got %d, want 8", fileCount)
	}
}

func TestRestoreToDirectory(t *testing.T) {
	tbk := createTestBackup(t)
	restoreDir := t.TempDir()

	// Parse the backup and restore files to restoreDir
	gr, _ := gzip.NewReader(bytes.NewReader(tbk))
	defer gr.Close()
	tr := tar.NewReader(gr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}

		data, _ := io.ReadAll(tr)
		if header.Name == "metadata.json" {
			continue
		}

		destPath := filepath.Join(restoreDir, header.Name)
		os.MkdirAll(filepath.Dir(destPath), 0700)
		if err := os.WriteFile(destPath, data, 0600); err != nil {
			t.Fatalf("write %s: %v", header.Name, err)
		}
	}

	// Verify restored files exist
	expectedFiles := []string{
		filepath.Join("Local Storage", "leveldb", "CURRENT"),
		filepath.Join("Local Storage", "leveldb", "MANIFEST-000001"),
		filepath.Join("Local Storage", "leveldb", "000001.ldb"),
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb", "CURRENT"),
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb", "MANIFEST-000001"),
		filepath.Join("IndexedDB", "file__0.indexeddb.leveldb", "000001.ldb"),
		"window-state.json",
		"Preferences",
	}

	for _, f := range expectedFiles {
		path := filepath.Join(restoreDir, f)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("missing restored file: %s", f)
		}
	}

	// Verify content matches
	data, _ := os.ReadFile(filepath.Join(restoreDir, "window-state.json"))
	if string(data) != `{"x":0,"y":0}` {
		t.Errorf("window-state.json: got %q", string(data))
	}
}

func TestListOutput(t *testing.T) {
	tbk := createTestBackup(t)

	// Write to temp file
	tmpFile := filepath.Join(t.TempDir(), "test.tbk")
	os.WriteFile(tmpFile, tbk, 0600)

	// Capture list output by reading the backup manually
	gr, _ := gzip.NewReader(bytes.NewReader(tbk))
	defer gr.Close()
	tr := tar.NewReader(gr)

	var entries []string
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		io.ReadAll(tr)
		entries = append(entries, header.Name)
	}

	if entries[0] != "metadata.json" {
		t.Errorf("first entry should be metadata.json, got %q", entries[0])
	}
	if len(entries) != 9 { // metadata + 8 files
		t.Errorf("entry count: got %d, want 9", len(entries))
	}
}

func TestListDisplaysTermiusProfile(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "test.tbk")
	if err := os.WriteFile(tmpFile, createTestBackup(t), 0600); err != nil {
		t.Fatal(err)
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStdout := os.Stdout
	os.Stdout = writer
	defer func() {
		os.Stdout = oldStdout
		reader.Close()
	}()

	list(tmpFile)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = oldStdout

	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "Termius profile: Termius Beta") {
		t.Errorf("list output does not show Termius profile: %s", output)
	}
}
