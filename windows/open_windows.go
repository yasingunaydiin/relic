package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Edge comes with Windows. With --app it shows a page as a window of its own, without tabs or an address bar.
func openWindow(url string) error {
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		for _, exe := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(root, exe)
			if _, err := os.Stat(p); root != "" && err == nil && exec.Command(p, "--app="+url, "--window-size=1120,880", "--no-first-run").Start() == nil {
				return nil
			}
		}
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
func reveal(folder string) error { return exec.Command("explorer", folder).Start() }

func alert(s string) {
	text, _ := syscall.UTF16PtrFromString(s)
	title, _ := syscall.UTF16PtrFromString("RELIC")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x40)
}

// SD cards that hold a Switch's files.
func cards() []string {
	out := []string{}
	for c := 'D'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		if i, err := os.Stat(root + "atmosphere"); err == nil && i.IsDir() {
			out = append(out, root)
		}
	}
	return out
}
