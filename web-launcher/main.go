// Claude USB launcher: opens claude.ai in its own window using the PC's
// installed Edge/Chrome/Brave, with the browser profile stored beside this exe.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
	"unsafe"
)

const url = "https://claude.ai/new"

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func fail(msg string) {
	t, _ := syscall.UTF16PtrFromString("Claude USB")
	m, _ := syscall.UTF16PtrFromString(msg)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
	os.Exit(1)
}

func findBrowser() string {
	rel := []string{
		`Microsoft\Edge\Application\msedge.exe`,
		`Google\Chrome\Application\chrome.exe`,
		`BraveSoftware\Brave-Browser\Application\brave.exe`,
	}
	for _, r := range rel {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "ProgramW6432", "LOCALAPPDATA"} {
			if base := os.Getenv(env); base != "" {
				p := filepath.Join(base, r)
				if st, err := os.Stat(p); err == nil && !st.IsDir() {
					return p
				}
			}
		}
	}
	return ""
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		fail("Could not work out where this program is running from.")
	}
	browser := findBrowser()
	if browser == "" {
		fail("Microsoft Edge, Google Chrome or Brave was not found on this PC. One of them is needed to open Claude.")
	}
	// Windows ties saved sign-ins to one PC and account, so each gets a profile.
	id := unsafeChars.ReplaceAllString(os.Getenv("COMPUTERNAME")+"_"+os.Getenv("USERNAME"), "-")
	data := filepath.Join(filepath.Dir(exe), "ClaudeData", id)
	if err := os.MkdirAll(data, 0o700); err != nil {
		fail("Could not write to the USB drive. Check that it isn't full or write-protected.\n\n" + err.Error())
	}
	probe := filepath.Join(data, ".write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		fail("Could not write to the USB drive. Check that it isn't full or write-protected.\n\n" + err.Error())
	}
	os.Remove(probe)

	cmd := exec.Command(browser, "--app="+url, "--user-data-dir="+data,
		"--no-first-run", "--no-default-browser-check", "--disable-background-mode",
		"--window-size=1200,850")
	// Don't hold the USB as the browser's working folder.
	cmd.Dir = filepath.Dir(browser)
	if err := cmd.Start(); err != nil {
		fail("The browser would not start.\n\n" + err.Error())
	}
}
