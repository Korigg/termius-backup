//go:build linux

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func getTermiusDataDir() string {
	// Termius on Linux uses ~/.config/Termius
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fatalf("cannot determine home directory: %v", err)
		}
		configDir = filepath.Join(home, ".config")
	}
	return filepath.Join(configDir, "Termius")
}

func setTermiusProfile(name string) error {
	if strings.EqualFold(name, "stable") || strings.EqualFold(name, "termius") {
		return nil
	}
	return fmt.Errorf("Termius profile %q is only supported on Windows", name)
}

func getKeychainKey() (string, error) {
	// Try secret-tool (GNOME Keyring / libsecret) first
	cmd := exec.Command("secret-tool", "lookup", "service", "Termius", "account", "localKey")
	out, err := cmd.Output()
	if err == nil && len(out) > 0 {
		return strings.TrimSpace(string(out)), nil
	}

	// Fallback: try keyctl (kernel keyring)
	cmd = exec.Command("keyctl", "request", "user", "termius:localKey")
	out, err = cmd.Output()
	if err == nil && len(out) > 0 {
		keyID := strings.TrimSpace(string(out))
		cmd = exec.Command("keyctl", "pipe", keyID)
		out, err = cmd.Output()
		if err == nil && len(out) > 0 {
			return string(out), nil
		}
	}

	// Fallback: check Termius Electron safe storage
	// Electron on Linux stores the encryption key in the app's Local State
	// or uses gnome-keyring via keytar
	dataDir := getTermiusDataDir()
	localState := filepath.Join(dataDir, "Local State")
	data, err := os.ReadFile(localState)
	if err == nil {
		var state map[string]interface{}
		if json.Unmarshal(data, &state) == nil {
			if os, ok := state["os_crypt"].(map[string]interface{}); ok {
				if key, ok := os["encrypted_key"].(string); ok && key != "" {
					return key, nil
				}
			}
		}
	}

	return "", fmt.Errorf("cannot read Termius key: tried secret-tool, keyctl, and Local State\nMake sure Termius has been used on this machine")
}

func setKeychainKey(key string) error {
	// Try secret-tool first
	cmd := exec.Command("secret-tool", "store", "--label=Termius localKey", "service", "Termius", "account", "localKey")
	cmd.Stdin = strings.NewReader(key)
	if err := cmd.Run(); err == nil {
		return nil
	}

	// Fallback: keyctl
	cmd = exec.Command("keyctl", "add", "user", "termius:localKey", key, "@u")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("cannot store Termius key: tried secret-tool and keyctl: %v\nInstall libsecret-tools or keyutils", err)
	}
	return nil
}

func isTermiusRunning() bool {
	cmd := exec.Command("pgrep", "-f", "Termius")
	return cmd.Run() == nil
}

func closeTermiusHint() string {
	return "On Linux: close Termius or run `pkill -f Termius`"
}
