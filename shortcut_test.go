package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestShortcutLifecycle(t *testing.T) {
	desktop := t.TempDir()
	dir := filepath.Join(t.TempDir(), "HoshizuApp")
	linkPath := filepath.Join(desktop, "星図 - PCとスマホ.lnk")
	iconPath := filepath.Join(dir, "hoshizu.ico")
	original := filepath.Join(t.TempDir(), "Hoshizu.exe")
	updated := release{Build: desktopBuild}.path(dir)

	// Stand in for Windows Script Host, keeping the real link/asset paths.
	var calls int
	save := func(path, target, icon string, existing bool) error {
		calls++
		if path != linkPath || icon != iconPath {
			t.Fatalf("unexpected paths: %q %q", path, icon)
		}
		if _, err := os.Stat(path); existing != (err == nil) {
			t.Fatalf("link state mismatch on call %d", calls)
		}
		if data, err := os.ReadFile(icon); err != nil || string(data) != asset("hoshizu.ico") {
			t.Fatal("shortcut icon unavailable")
		}
		return os.WriteFile(path, []byte(target), 0600)
	}
	check := func(exe string, repair bool, want string, count int) {
		t.Helper()
		if err := ensureShortcut(desktop, dir, exe, repair, save); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(linkPath); err != nil || string(data) != want || calls != count {
			t.Fatalf("target %q, calls %d: %v", data, calls, err)
		}
	}
	check(original, false, original, 1)
	check(updated, false, original, 1)
	if err := os.Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	check(updated, false, updated, 2)
	check(updated, false, updated, 2)
	if err := os.WriteFile(iconPath, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	check(updated, true, updated, 3)
}

func TestShortcutConflict(t *testing.T) {
	desktop := t.TempDir()
	if err := os.Mkdir(filepath.Join(desktop, "星図 - PCとスマホ.lnk"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := ensureShortcut(desktop, t.TempDir(), "Hoshizu.exe", true, nil); !errors.Is(err, shortcutConflict) {
		t.Fatal("should not overwrite a directory")
	}
}
