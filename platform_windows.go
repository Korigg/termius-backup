//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32        = syscall.NewLazyDLL("advapi32.dll")
	procCredReadW   = advapi32.NewProc("CredReadW")
	procCredWriteW  = advapi32.NewProc("CredWriteW")
	procCredDeleteW = advapi32.NewProc("CredDeleteW")
	procCredFree    = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric  = 1
	credPersistLocal = 2
)

type termiusProfile struct {
	name             string
	credentialTarget string
	dataDir          string
}

var (
	termiusStableProfile = termiusProfile{
		name:             "Termius",
		credentialTarget: "Termius/localKey",
	}
	termiusBetaProfile = termiusProfile{
		name:             "Termius Beta",
		credentialTarget: "Termius Beta/localKey",
	}
	termiusProfileOverride string
)

type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func selectTermiusProfile(betaDirExists, stableDirExists, betaKeyExists, stableKeyExists bool, requested string) termiusProfile {
	switch requested {
	case "beta":
		return termiusBetaProfile
	case "stable":
		return termiusStableProfile
	}
	if betaDirExists && betaKeyExists {
		return termiusBetaProfile
	}
	if stableDirExists && stableKeyExists {
		return termiusStableProfile
	}
	if betaDirExists {
		return termiusBetaProfile
	}
	return termiusStableProfile
}

func setTermiusProfile(name string) error {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "beta":
		termiusProfileOverride = "beta"
	case "stable", "termius":
		termiusProfileOverride = "stable"
	default:
		return fmt.Errorf("invalid Termius profile %q; choose stable or beta", name)
	}
	return nil
}

func getAppDataDir() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fatalf("cannot determine home directory: %v", err)
		}
		appData = filepath.Join(home, "AppData", "Roaming")
	}
	return appData
}

func getTermiusProfile() termiusProfile {
	appData := getAppDataDir()
	betaDataDir := filepath.Join(appData, termiusBetaProfile.name)
	stableDataDir := filepath.Join(appData, termiusStableProfile.name)
	_, betaDirErr := os.Stat(betaDataDir)
	_, stableDirErr := os.Stat(stableDataDir)

	profile := selectTermiusProfile(
		betaDirErr == nil,
		stableDirErr == nil,
		hasCredential(termiusBetaProfile.credentialTarget),
		hasCredential(termiusStableProfile.credentialTarget),
		termiusProfileOverride,
	)
	profile.dataDir = filepath.Join(appData, profile.name)
	return profile
}

func getTermiusDataDir() string {
	return getTermiusProfile().dataDir
}

func hasCredential(target string) bool {
	_, err := readCredentialKey(target)
	return err == nil
}

func getKeychainKey() (string, error) {
	profile := getTermiusProfile()
	key, err := readCredentialKey(profile.credentialTarget)
	if err != nil {
		return "", fmt.Errorf("%w\nMake sure %s has been used on this machine", err, profile.name)
	}
	return key, nil
}

func readCredentialKey(target string) (string, error) {
	targetName, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return "", fmt.Errorf("invalid Windows Credential Manager target %q: %v", target, err)
	}
	var cred *credential

	ret, _, err := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetName)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if ret == 0 {
		return "", fmt.Errorf("cannot read %q from Windows Credential Manager: %v", target, err)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))

	if cred.CredentialBlobSize == 0 {
		return "", nil
	}
	blob := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return string(blob), nil
}

func setKeychainKey(key string) error {
	profile := getTermiusProfile()
	targetName, err := syscall.UTF16PtrFromString(profile.credentialTarget)
	if err != nil {
		return fmt.Errorf("invalid Windows Credential Manager target %q: %v", profile.credentialTarget, err)
	}
	userName, _ := syscall.UTF16PtrFromString("localKey")

	// Delete existing entry (ignore errors)
	procCredDeleteW.Call(
		uintptr(unsafe.Pointer(targetName)),
		uintptr(credTypeGeneric),
		0,
	)

	blob := []byte(key)
	cred := credential{
		Type:               credTypeGeneric,
		TargetName:         targetName,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     &blob[0],
		Persist:            credPersistLocal,
		UserName:           userName,
	}

	ret, _, err := procCredWriteW.Call(
		uintptr(unsafe.Pointer(&cred)),
		0,
	)
	if ret == 0 {
		return fmt.Errorf("cannot write Termius key to Windows Credential Manager: %v", err)
	}
	return nil
}

func isTermiusRunning() bool {
	cmd := exec.Command("tasklist", "/FO", "CSV", "/NH")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return isTermiusImageRunning(string(out))
}

func isTermiusImageRunning(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		imageName, _, _ := strings.Cut(strings.TrimSpace(line), ",")
		imageName = strings.Trim(imageName, `"`)
		if strings.EqualFold(imageName, "Termius.exe") || strings.EqualFold(imageName, "Termius Beta.exe") {
			return true
		}
	}
	return false
}

func closeTermiusHint() string {
	return "On Windows: close Termius or Termius Beta from the system tray, or run `taskkill /IM \"Termius.exe\"` or `taskkill /IM \"Termius Beta.exe\"`"
}
