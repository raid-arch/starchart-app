package main

import (
	"bytes"
	"debug/pe"
	"encoding/json"
	"os"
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
