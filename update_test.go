package main

import (
	"bytes"
	"context"
	"debug/pe"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Exercise the actual distribution from the perspective of an older launcher.
func TestWindowsPackage(t *testing.T) {
	raw, err := os.ReadFile("downloads/HoshizuServer-Windows-x64.zip")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile("downloads/windows.json")
	if err != nil {
		t.Fatal(err)
	}
	var r release
	if json.Unmarshal(manifest, &r) != nil || !r.trusted() || r.Build != desktopBuild {
		t.Fatal("bad release manifest")
	}
	data, err := unpack(r, raw, desktopBuild-1)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(releaseKey)) {
		t.Fatal("Windows client lacks current update public key")
	}
	exe, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer exe.Close()
	if exe.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || exe.OptionalHeader.(*pe.OptionalHeader64).Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || exe.Section(".rsrc") == nil {
		t.Fatal("expected x64 Windows GUI with icons")
	}
	if _, err = unpack(r, raw, desktopBuild); err == nil {
		t.Fatal("current version offered as update")
	}
	data[0] ^= 1
	if r.matches(data) {
		t.Fatal("damaged executable accepted")
	}
	r.Build++
	if r.trusted() {
		t.Fatal("changed version accepted")
	}
}

// Simulate a client with the current trust key, one build behind. Serve the
// actual release from disk without exposing a test key to the Windows app.
func TestSignedUpdateLifecycle(t *testing.T) {
	dir := t.TempDir()
	installed := desktopBuild - 1
	downloads := 0
	fetch := func(_ context.Context, name string, limit int64) ([]byte, error) {
		if name != "windows.json" {
			downloads++
		}
		data, err := os.ReadFile(filepath.Join("downloads", name))
		if int64(len(data)) > limit {
			t.Fatalf("package exceeds updater limit for %s", name)
		}
		return data, err
	}
	if ready, err := checkUpdateFor(dir, desktopBuild, fetch); err != nil || ready || downloads != 0 {
		t.Fatalf("current build should not download: %v", err)
	}
	if ready, err := checkUpdateFor(dir, installed, fetch); err != nil || !ready || downloads != 1 {
		t.Fatalf("failed to stage update: %v", err)
	}
	staged := cachedRelease(dir, installed)
	if staged.Build != desktopBuild || cachedRelease(dir, desktopBuild).Build != 0 {
		t.Fatal("unexpected staged build after restart")
	}
	if ready, err := checkUpdateFor(dir, installed, fetch); err != nil || !ready || downloads != 1 {
		t.Fatalf("staged update should be reused: %v", err)
	}
	if err := os.WriteFile(staged.path(dir), []byte("interrupted update"), 0600); err != nil {
		t.Fatal(err)
	}
	if cachedRelease(dir, installed).Build != 0 {
		t.Fatal("launcher accepted corrupt cached executable")
	}
	if ready, err := checkUpdateFor(dir, installed, fetch); err != nil || !ready || downloads != 2 || cachedRelease(dir, installed).Build != desktopBuild {
		t.Fatalf("failed to recover corrupt cached executable: %v", err)
	}
}

func TestRetiredSigningKey(t *testing.T) {
	// Real v1.10.0 manifest signed with the retired key.
	manifest := []byte(`{"build":2000,"sha256":"98f52e99607bc97997f62961858cbe3620ed21fb767b2708eeb208995d3441d0","signature":"HCLl3vrezRHoT8vzFvp0w4k5dnGnWLDwFw1hQw8CJ7R+DeIobujdhL0SmMcR6eGRMr1rXwhL1ufy3LIK4/rDDQ=="}`)
	fetch := func(_ context.Context, name string, _ int64) ([]byte, error) {
		if name != "windows.json" {
			t.Fatal("download attempted before checking trust")
		}
		return manifest, nil
	}
	if ready, err := checkUpdateFor(t.TempDir(), 1999, fetch); err == nil || ready {
		t.Fatal("retired signature accepted")
	}
}
