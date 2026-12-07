//go:build windows

package main

import "testing"

func TestSelectTermiusProfile(t *testing.T) {
	tests := []struct {
		name               string
		betaDir, stableDir bool
		betaKey, stableKey bool
		requested          string
		want               termiusProfile
	}{
		{
			name:      "select beta when beta data and key exist",
			betaDir:   true,
			stableDir: true,
			betaKey:   true,
			stableKey: true,
			want:      termiusBetaProfile,
		},
		{
			name:      "select stable when only stable key exists",
			betaDir:   true,
			stableDir: true,
			stableKey: true,
			want:      termiusStableProfile,
		},
		{
			name:      "explicit stable overrides beta detection",
			betaDir:   true,
			stableDir: true,
			betaKey:   true,
			requested: "stable",
			want:      termiusStableProfile,
		},
		{
			name:      "explicit beta overrides stable detection",
			betaDir:   true,
			stableDir: true,
			stableKey: true,
			requested: "beta",
			want:      termiusBetaProfile,
		},
		{
			name:    "select beta folder for a restore before its key exists",
			betaDir: true,
			want:    termiusBetaProfile,
		},
		{
			name: "default to stable profile",
			want: termiusStableProfile,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectTermiusProfile(tt.betaDir, tt.stableDir, tt.betaKey, tt.stableKey, tt.requested)
			if got.name != tt.want.name || got.credentialTarget != tt.want.credentialTarget {
				t.Errorf("selectTermiusProfile() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestSetTermiusProfileSelectsStable(t *testing.T) {
	previous := termiusProfileOverride
	t.Cleanup(func() {
		termiusProfileOverride = previous
	})

	if err := setTermiusProfile("stable"); err != nil {
		t.Fatal(err)
	}
	got := selectTermiusProfile(true, true, true, true, termiusProfileOverride)
	if got.name != termiusStableProfile.name {
		t.Errorf("selected profile = %q, want %q", got.name, termiusStableProfile.name)
	}
}

func TestIsTermiusRunningRecognizesBetaImage(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   bool
	}{
		{name: "stable", output: `"Termius.exe","1234","Console","1","12,345 K"`, want: true},
		{name: "beta", output: `"Termius Beta.exe","1234","Console","1","12,345 K"`, want: true},
		{name: "unrelated", output: `"not-termius.exe","1234","Console","1","12,345 K"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isTermiusImageRunning(tt.output)
			if got != tt.want {
				t.Errorf("isTermiusImageRunning() = %v, want %v", got, tt.want)
			}
		})
	}
}
