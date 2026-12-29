package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Exercise the real COM writer only on Windows, never on the user's Desktop.
func TestWindowsShortcut(t *testing.T) {
	desktop, dir := t.TempDir(), t.TempDir()
	target, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, repair := range []bool{false, true} {
		if err := ensureShortcut(desktop, dir, target, repair, saveShortcut); err != nil {
			t.Fatal(err)
		}
		link, err := os.Stat(filepath.Join(desktop, "星図 - PCとスマホ.lnk"))
		if err != nil || link.Size() == 0 {
			t.Fatalf("missing Windows shortcut: %v", err)
		}
	}
}
