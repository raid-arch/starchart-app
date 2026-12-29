package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const shortcutDescription = "星図を開く"

var shortcutLock sync.Mutex
var shortcutConflict = errors.New("同じ名前のファイルがあるため、上書きしませんでした。")

// Both the original Hoshizu.exe and an installed Hoshizu-<build>.exe can
// launch future signed updates when opened without the internal --updated flag.
func ensureShortcut(desktop, dir, exe string, repair bool, save func(path, target, icon string, existing bool) error) error {
	shortcutLock.Lock()
	defer shortcutLock.Unlock()

	path := filepath.Join(desktop, "星図 - PCとスマホ.lnk")
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	existing := err == nil
	if existing && !repair {
		return nil
	}
	if existing && !info.Mode().IsRegular() {
		return shortcutConflict
	}

	// Keep the icon at a fixed path across executable replacements.
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	icon := filepath.Join(dir, "hoshizu.ico")
	data := []byte(asset("hoshizu.ico"))
	if current, err := os.ReadFile(icon); err != nil || !bytes.Equal(current, data) {
		if err := stageFile(dir, icon, data); err != nil {
			return err
		}
	}
	return save(path, exe, icon, existing)
}
