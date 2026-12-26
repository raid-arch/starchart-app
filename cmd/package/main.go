// Release tooling. The Ed25519 signing key must stay outside the checkout.
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func read(p string) []byte { data, e := os.ReadFile(p); check(e); return data }
func main() {
	if len(os.Args) < 3 {
		panic("usage: package init KEY | package sign KEY BUILD DIST_DIRECTORY")
	}
	keyPath, err := filepath.Abs(os.Args[2])
	check(err)
	root, err := os.Getwd()
	check(err)
	if strings.HasPrefix(keyPath, root+string(os.PathSeparator)) {
		panic("keep the release key outside the checkout")
	}
	if os.Args[1] == "init" {
		pub, key, e := ed25519.GenerateKey(rand.Reader)
		check(e)
		f, e := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		check(e)
		_, e = f.Write(key)
		check(e)
		check(f.Close())
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return
	}
	if len(os.Args) != 5 || os.Args[1] != "sign" {
		panic("expected sign KEY BUILD DIST_DIRECTORY")
	}
	build, e := strconv.Atoi(os.Args[3])
	check(e)
	key := ed25519.PrivateKey(read(keyPath))
	if !strings.Contains(string(read("update.go")), fmt.Sprintf("const desktopBuild = %d\n", build)) {
		panic("incorrect build number")
	}
	if !strings.Contains(string(read("update.go")), base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))) {
		panic("wrong release key")
	}
	folder := os.Args[4]
	exe := read(filepath.Join(folder, "Hoshizu.exe"))
	digest := sha256.Sum256(exe)
	hash := hex.EncodeToString(digest[:])
	sig := ed25519.Sign(key, []byte(fmt.Sprintf("hoshizu-windows-x64/%d/%s", build, hash)))
	manifest, e := json.MarshalIndent(map[string]any{"build": build, "sha256": hash, "signature": base64.StdEncoding.EncodeToString(sig)}, "", "  ")
	check(e)
	f, e := os.Create("downloads/HoshizuServer-Windows-x64.zip")
	check(e)
	z := zip.NewWriter(f)
	for _, name := range []string{"Hoshizu.exe", "README.txt", "LICENSE-Go.txt", "LICENSE-systray.txt", "LICENSE-go-ole.txt", "LICENSE-x-sys.txt", "LICENSE-qrcode.txt"} {
		w, e := z.Create(name)
		check(e)
		_, e = w.Write(read(filepath.Join(folder, name)))
		check(e)
	}
	check(z.Close())
	check(f.Close())
	check(os.WriteFile("downloads/windows.json", append(manifest, '\n'), 0644))
}
