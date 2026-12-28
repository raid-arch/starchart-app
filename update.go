package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Keep the last signed update baseline for the manual 1.11.0 package.
const desktopBuild = 2000
const appVersion = "1.11.0"
const releaseKey = "0Zqyg5rnmr9lfKlOYU6OoRBtffnenTqGmzaQ3no9BMU="
const downloads = "https://raw.githubusercontent.com/raid-arch/starchart-app/main/downloads/"
const executableLimit = 32 << 20

type release struct {
	Build     int    `json:"build"`
	SHA       string `json:"sha256"`
	Signature string `json:"signature"`
}

func (r release) trusted() bool {
	pub, _ := base64.StdEncoding.DecodeString(releaseKey)
	sig, err := base64.StdEncoding.DecodeString(r.Signature)
	if err != nil || r.Build <= 0 || len(r.SHA) != 64 {
		return false
	}
	message := fmt.Sprintf("hoshizu-windows-x64/%d/%s", r.Build, r.SHA)
	return ed25519.Verify(pub, []byte(message), sig)
}
func (r release) path(dir string) string {
	return filepath.Join(dir, fmt.Sprintf("Hoshizu-%d.exe", r.Build))
}
func (r release) matches(data []byte) bool {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:]) == r.SHA
}
func cachedRelease(dir string) release {
	var r release
	manifest, err := os.ReadFile(filepath.Join(dir, "current.json"))
	if err != nil || json.Unmarshal(manifest, &r) != nil || !r.trusted() || r.Build <= desktopBuild {
		return release{}
	}
	// Recheck on every launch. A corrupt update must not break the bundled app.
	f, err := os.Open(r.path(dir))
	if err != nil {
		return release{}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, executableLimit))
	if err != nil || !r.matches(data) {
		return release{}
	}
	return r
}

func stageFile(dir, path string, data []byte) error {
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func unpack(r release, raw []byte, installed int) ([]byte, error) {
	if !r.trusted() || r.Build <= installed {
		return nil, errors.New("untrusted or old release")
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	for _, file := range archive.File {
		if file.Name != "Hoshizu.exe" || file.UncompressedSize64 >= executableLimit {
			continue
		}
		src, err := file.Open()
		if err != nil {
			return nil, err
		}
		defer src.Close()
		data, err := io.ReadAll(io.LimitReader(src, executableLimit))
		if err == nil && r.matches(data) {
			return data, nil
		}
	}
	return nil, errors.New("missing or damaged application")
}

func download(ctx context.Context, file string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", downloads+file, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("download: %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("download too large")
	}
	return data, err
}

// Downloads are staged separately from manuscripts. The original executable
// is the launcher and fallback. Never restart an editor to install an update.
func checkUpdate(dir string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	manifest, err := download(ctx, "windows.json", 4096)
	if err != nil {
		return false, err
	}
	var r release
	if json.Unmarshal(manifest, &r) != nil || !r.trusted() {
		return false, errors.New("invalid release signature")
	}
	if r.Build <= desktopBuild {
		return false, nil
	}
	if cachedRelease(dir).Build >= r.Build {
		return true, nil
	}
	raw, err := download(ctx, "HoshizuServer-Windows-x64.zip", 16<<20)
	if err != nil {
		return false, err
	}
	exe, err := unpack(r, raw, desktopBuild)
	if err != nil {
		return false, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	if err = stageFile(dir, r.path(dir), exe); err != nil {
		return false, err
	}
	if err = stageFile(dir, filepath.Join(dir, "current.json"), manifest); err != nil {
		return false, err
	}
	return true, nil
}
