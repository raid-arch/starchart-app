package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"fyne.io/systray"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func dialog(text string, flags uint32) int32 {
	ret, _ := windows.MessageBox(0, wide(text), wide("星図"), flags|windows.MB_SETFOREGROUND)
	return ret
}
func alert(msg string) { dialog(msg, windows.MB_ICONWARNING) }

func shortcut(target string) error {
	desktop, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	if err != nil {
		return err
	}
	path := filepath.Join(desktop, "星図 - PCとスマホ.lnk")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if code, ok := err.(*ole.OleError); !ok || code.Code() != 1 {
			return err
		}
	}
	defer ole.CoUninitialize()
	shell, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return err
	}
	defer shell.Release()
	obj, err := shell.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer obj.Release()
	link, err := oleutil.CallMethod(obj, "CreateShortcut", path)
	if err != nil {
		return err
	}
	defer link.Clear()
	d := link.ToIDispatch()
	if d == nil {
		return errors.New("ショートカットを作成できません")
	}
	for name, value := range map[string]string{"TargetPath": target, "WorkingDirectory": filepath.Dir(target), "Description": "星図を開く", "IconLocation": target + ",0"} {
		if _, err := oleutil.PutProperty(d, name, value); err != nil {
			return err
		}
	}
	_, err = oleutil.CallMethod(d, "Save")
	return err
}

// Use the same browser profile as the earlier local server, including drafts.
func appWindow(url string) error {
	for _, binary := range []string{filepath.Join("Microsoft", "Edge", "Application", "msedge.exe"), filepath.Join("Google", "Chrome", "Application", "chrome.exe")} {
		for _, base := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			root := os.Getenv(base)
			if !filepath.IsAbs(root) {
				continue
			}
			path := filepath.Join(root, binary)
			if _, err := os.Stat(path); err != nil {
				continue
			}
			cmd := exec.Command(path, "--app="+url, "--window-size=1360,900")
			if err := cmd.Start(); err == nil {
				return cmd.Process.Release()
			}
		}
	}
	return errors.New("Microsoft Edge または Google Chrome をインストールしてから星図を開いてください。")
}

func resident(s *server, srv *http.Server, event windows.Handle, dir string) error {
	link := "http://127.0.0.1:" + port + "/#key=" + s.key
	open := func() {
		if err := appWindow(link); err != nil {
			alert(err.Error())
		}
	}
	systray.SetOnTapped(func() { go open() })
	systray.Run(func() {
		systray.SetIcon([]byte(asset("hoshizu.ico")))
		systray.SetTooltip("星図　PC・スマホ同期中")
		show := systray.AddMenuItem("星図を開く", "作品一覧を表示します")
		settings := systray.AddMenuItem("スマホ連携・設定", "QRコードと更新状況")
		systray.AddSeparator()
		update := systray.AddMenuItem("更新を確認中…", "")
		update.Disable()
		quit := systray.AddMenuItem("星図を終了（同期も停止）", "")
		go func() {
			for {
				rc, err := windows.WaitForSingleObject(event, windows.INFINITE)
				if err != nil || rc != windows.WAIT_OBJECT_0 {
					return
				}
				open()
			}
		}()
		go func() {
			for {
				select {
				case <-show.ClickedCh:
					open()
				case <-settings.ClickedCh:
					if err := appWindow("http://127.0.0.1:" + port + "/?settings=1#key=" + s.key); err != nil {
						alert(err.Error())
					}
				case <-quit.ClickedCh:
					if dialog("スマホからも接続できなくなります。両端末で保存済みであることを確認してください。\n\n星図サーバーを終了しますか？", windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON2) == 6 {
						ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
						srv.Shutdown(ctx)
						cancel()
						systray.Quit()
						return
					}
				}
			}
		}()
		go func() {
			for {
				ready, err := checkUpdate(dir)
				text := "最新版です"
				if err != nil {
					text = "更新を確認できませんでした"
				} else if ready {
					text = "次の起動で更新します"
				}
				s.mu.Lock()
				s.updateStatus = text
				s.mu.Unlock()
				update.SetTitle("v" + appVersion + "　" + text)
				if ready {
					return
				}
				time.Sleep(12 * time.Hour)
			}
		}()
		open()
	}, nil)
	return nil
}

func desktop() error {
	config, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return err
	}
	dir := filepath.Join(config, "HoshizuApp")
	if len(os.Args) == 1 {
		if r := cachedRelease(dir, desktopBuild); r.Build > desktopBuild {
			cmd := exec.Command(r.path(dir), "--updated")
			if cmd.Start() == nil {
				return cmd.Process.Release()
			}
		}
	}
	// A second click reopens the existing service. Never send a credential to
	// an unknown application that happens to be listening on the same port.
	event, err := windows.CreateEvent(nil, 0, 0, wide("Local\\Hoshizu-Open-48762"))
	if event != 0 {
		defer windows.CloseHandle(event)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) && event != 0 {
		return windows.SetEvent(event)
	}
	if err != nil {
		return err
	}
	return run(func(s *server, srv *http.Server) error {
		if len(os.Args) == 1 {
			if exe, err := os.Executable(); err == nil {
				go func() {
					if err := shortcut(exe); err != nil {
						alert("デスクトップにショートカットを作成できませんでした。次回も Hoshizu.exe から起動できます。")
					}
				}()
			}
		}
		return resident(s, srv, event, dir)
	})
}
func main() {
	if err := desktop(); err != nil {
		alert(fmt.Sprintf("星図を起動できませんでした。旧版の黒いサーバー画面が開いている場合は保存して終了してください。\n\n%v", err))
	}
}
