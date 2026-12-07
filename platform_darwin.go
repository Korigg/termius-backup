//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func getTermiusDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		fatalf("cannot determine home directory: %v", err)
	}
	return filepath.Join(home, "Library", "Application Support", "Termius")
}

func setTermiusProfile(name string) error {
	if strings.EqualFold(name, "stable") || strings.EqualFold(name, "termius") {
		return nil
	}
	return fmt.Errorf("Termius profile %q is only supported on Windows", name)
}

func getKeychainKey() (string, error) {
	cmd := exec.Command("security", "find-generic-password", "-s", "Termius", "-a", "localKey", "-w")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("cannot read Termius key from Keychain: %v\nMake sure Termius has been used on this machine", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func setKeychainKey(key string) error {
	// Delete existing entry if present (ignore errors)
	exec.Command("security", "delete-generic-password", "-s", "Termius", "-a", "localKey").Run()

	cmd := exec.Command("security", "add-generic-password", "-s", "Termius", "-a", "localKey", "-w", key)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("cannot write Termius key to Keychain: %v", err)
	}
	return nil
}

func isTermiusRunning() bool {
	cmd := exec.Command("pgrep", "-f", "Termius")
	return cmd.Run() == nil
}

func closeTermiusHint() string {
	return "On macOS: Cmd+Q or `pkill -f Termius`"
}
