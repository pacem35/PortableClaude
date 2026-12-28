// Claude Desktop USB: downloads Anthropic's official Claude Desktop package to
// the folder this exe is in, runs it from there, and bridges the claude://
// sign-in link to it only while it is open. Nothing is installed on the PC.
package main

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var feeds = []string{
	"https://claude.ai/api/desktop/win32/x64/msix/latest/redirect",
	"https://api.anthropic.com/api/desktop/win32/x64/msix/latest/redirect",
}

const title = "Claude Desktop USB"

var (
	root, appDir, dataDir, claudeExe string
	con                              io.Writer = io.Discard
	unsafeChars                                = regexp.MustCompile(`[^A-Za-z0-9_-]+`)
	verRe                                      = regexp.MustCompile(`/x64/(\d+(?:\.\d+)+)/`)
)

func box(msg string, flags uint32) int32 {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(msg)
	r, _ := windows.MessageBox(0, m, t, flags|windows.MB_SETFOREGROUND)
	return r
}
func fail(msg string) { box(msg, windows.MB_ICONERROR); os.Exit(1) }

// ---------- official package ----------

// latest asks Anthropic's download address which package is current.
func latest(timeout time.Duration) (pkgURL, version string, err error) {
	c := http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	err = errors.New("no response")
	for _, f := range feeds {
		u := f
		for hop := 0; hop < 5; hop++ {
			var r *http.Response
			if r, err = c.Get(u); err != nil {
				break
			}
			r.Body.Close()
			loc, e := r.Location()
			if e != nil {
				err = fmt.Errorf("download address answered %s", r.Status)
				break
			}
			u = loc.String()
			if m := verRe.FindStringSubmatch(u); m != nil && loc.Scheme == "https" && loc.Hostname() == "downloads.claude.ai" {
				return u, m[1], nil
			}
			err = errors.New("unexpected download address")
		}
	}
	return "", "", err
}

func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			q, _ = strconv.Atoi(y[i])
		}
		if p != q {
			return p > q
		}
	}
	return false
}

type progress struct {
	label       string
	done, total int64
	last        int64
	tick        func() // called whenever data arrives
}

func (p *progress) Write(b []byte) (int, error) { p.add(int64(len(b))); return len(b), nil }

func (p *progress) add(n int64) {
	if p.tick != nil {
		p.tick()
	}
	p.done += n
	if p.total > 0 {
		if pc := p.done * 100 / p.total; pc != p.last {
			p.last = pc
			fmt.Fprintf(con, "\r  %s %3d%%", p.label, pc)
		}
	}
}

func openConsole() {
	k := windows.NewLazySystemDLL("kernel32.dll")
	k.NewProc("AllocConsole").Call()
	t, _ := windows.UTF16PtrFromString(title)
	k.NewProc("SetConsoleTitleW").Call(uintptr(unsafe.Pointer(t)))
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		con = f
	}
}
func closeConsole() {
	con = io.Discard
	windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()
}

// download fetches u into dst. A partial file left by an earlier try is
// continued, so short sessions still finish an update in the end.
func download(u, dst string) error {
	// Give up if nothing arrives for a minute, rather than hanging forever.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const limit = time.Minute
	stall := time.AfterFunc(limit, cancel)
	defer stall.Stop()
	f, err := os.OpenFile(dst, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	have, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	switch {
	case have > 0 && r.StatusCode == http.StatusPartialContent &&
		strings.HasPrefix(r.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)):
		// continuing
	case r.StatusCode == http.StatusOK:
		if err := f.Truncate(0); err != nil {
			return err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		have = 0
	case have > 0 && (r.StatusCode == http.StatusPartialContent || r.StatusCode == http.StatusRequestedRangeNotSatisfiable):
		// The partial file doesn't fit what the server has: start over.
		f.Close()
		if err := os.Remove(dst); err != nil {
			return err
		}
		return download(u, dst)
	default:
		return fmt.Errorf("server answered %s", r.Status)
	}
	p := &progress{label: "Downloading", last: -1, tick: func() { stall.Reset(limit) }}
	if r.ContentLength > 0 {
		p.done, p.total = have, have+r.ContentLength
	}
	n, err := io.Copy(f, io.TeeReader(r.Body, p))
	if ctx.Err() != nil {
		return errors.New("the download stalled; check the internet connection and try again")
	}
	if err != nil {
		return err
	}
	if r.ContentLength > 0 && n != r.ContentLength {
		return errors.New("the download was cut short")
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// chunk is how much is read or written at once. The package and the unpacked
// files are on the same slow drive, where small alternating pieces crawl.
const chunk = 8 << 20

// alreadyUnpacked reports whether out holds exactly this package entry, from
// an earlier try that was cut off.
func alreadyUnpacked(e *zip.File, out string) bool {
	f, err := os.Open(out)
	if err != nil {
		return false
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || uint64(st.Size()) != e.UncompressedSize64 {
		return false
	}
	h := crc32.NewIEEE()
	if _, err := io.CopyBuffer(h, struct{ io.Reader }{f}, make([]byte, 1<<20)); err != nil {
		return false
	}
	return h.Sum32() == e.CRC32
}

// extract unpacks only the app/ folder. MSIX names are percent-encoded.
// Files that are already there and complete are kept.
func extract(pkg, dst string) error {
	z, err := zip.OpenReader(pkg)
	if err != nil {
		return err
	}
	defer z.Close()
	z.RegisterDecompressor(zip.Deflate, func(r io.Reader) io.ReadCloser {
		return flate.NewReader(bufio.NewReaderSize(r, chunk))
	})
	z.RegisterDecompressor(zip.Store, func(r io.Reader) io.ReadCloser {
		return io.NopCloser(bufio.NewReaderSize(r, chunk))
	})
	w := bufio.NewWriterSize(nil, chunk)
	p := &progress{label: "Unpacking  ", last: -1}
	for _, e := range z.File {
		if strings.HasPrefix(e.Name, "app/") {
			p.total += int64(e.UncompressedSize64)
		}
	}
	for _, e := range z.File {
		if !strings.HasPrefix(e.Name, "app/") || strings.HasSuffix(e.Name, "/") {
			continue
		}
		name, err := url.PathUnescape(strings.TrimPrefix(e.Name, "app/"))
		if err != nil {
			return err
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("unsafe path in package: %s", name)
		}
		out := filepath.Join(dst, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if alreadyUnpacked(e, out) {
			p.add(int64(e.UncompressedSize64))
			continue
		}
		in, err := e.Open()
		if err != nil {
			return err
		}
		f, err := os.Create(out)
		if err != nil {
			in.Close()
			return err
		}
		w.Reset(struct{ io.Writer }{f}) // hides f.ReadFrom, which would skip the buffer
		_, err = io.Copy(w, io.TeeReader(in, p)) // zip reader checks the CRC
		if err == nil {
			err = w.Flush()
		}
		in.Close()
		if err == nil {
			err = f.Sync() // the drive may be pulled soon after
		}
		if e2 := f.Close(); err == nil {
			err = e2
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// verifySigned checks the Windows signature is valid and is Anthropic's.
// It is a variable so that tests can replace it.
var verifySigned = func(exe string) error {
	ps := filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
	c := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command",
		`$s = Get-AuthenticodeSignature -LiteralPath $env:CLAUDE_USB_CHECK; "$($s.Status)|$($s.SignerCertificate.GetNameInfo('SimpleName',$false))"`)
	c.Env = append(os.Environ(), "CLAUDE_USB_CHECK="+exe)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := c.Output()
	if err != nil {
		return fmt.Errorf("could not check the signature: %w", err)
	}
	if got := strings.TrimSpace(string(out)); !strings.HasPrefix(got, "Valid|Anthropic") {
		return fmt.Errorf("signature check did not pass (%s)", got)
	}
	return nil
}

func freeSpace(dir string) uint64 {
	p, _ := windows.UTF16PtrFromString(dir)
	var free uint64
	if windows.GetDiskFreeSpaceEx(p, &free, nil, nil) != nil {
		return 1 << 62
	}
	return free
}

// ---------- updates ----------
//
// A new version is prepared in ClaudeDesktopApp.new while Claude is open, and
// swapped in when Claude is closed. usb-version.txt is written last, so a
// folder without it is unfinished and is never used.

const versionFile = "usb-version.txt"

// unpackingFile names the version being unpacked, so it can be continued.
const unpackingFile = "usb-unpacking.txt"

func newDir() string { return appDir + ".new" }
func oldDir() string { return appDir + ".old" }

// readyVersion returns the version in dir, or "" if it isn't complete.
func readyVersion(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, versionFile))
	if err != nil {
		return ""
	}
	if _, err := os.Stat(filepath.Join(dir, "claude.exe")); err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// stagedUpdate returns the prepared version if it is newer than the current one.
func stagedUpdate() string {
	if v := readyVersion(newDir()); v != "" && newer(v, readyVersion(appDir)) {
		return v
	}
	return ""
}

// removePackages deletes downloaded packages, except those whose name starts with keep.
func removePackages(keep string) {
	base := filepath.Base(appDir) + "."
	files, _ := os.ReadDir(filepath.Dir(appDir))
	for _, f := range files {
		n := f.Name()
		if !f.IsDir() && strings.HasPrefix(n, base) && (strings.HasSuffix(n, ".msix") || strings.HasSuffix(n, ".msix.part")) &&
			(keep == "" || !strings.HasPrefix(n, keep)) {
			os.Remove(filepath.Join(filepath.Dir(appDir), n))
		}
	}
}

// stage downloads, checks and unpacks a version next to the current one.
func stage(pkgURL, version string) error {
	if freeSpace(root) < 1500<<20 {
		return errors.New("about 1.5 GB of free space is needed on the USB")
	}
	pkg, tmp := appDir+"."+version+".msix", newDir()
	removePackages(filepath.Base(pkg))
	if b, _ := os.ReadFile(filepath.Join(tmp, unpackingFile)); string(b) != version {
		if err := os.RemoveAll(tmp); err != nil {
			return err
		}
	}
	if _, err := os.Stat(pkg); err != nil {
		if err := download(pkgURL, pkg+".part"); err != nil {
			return err
		}
		if err := os.Rename(pkg+".part", pkg); err != nil {
			return err
		}
	}
	fmt.Fprintln(con, "\n  Checking Anthropic's signature...")
	if err := verifySigned(pkg); err != nil { // covers every file in the package
		os.Remove(pkg)
		return err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	if err := writeSynced(filepath.Join(tmp, unpackingFile), version); err != nil {
		return err
	}
	if err := extract(pkg, tmp); err != nil {
		return err // continued on the next try
	}
	if err := verifySigned(filepath.Join(tmp, "claude.exe")); err != nil {
		os.RemoveAll(tmp)
		os.Remove(pkg)
		return err
	}
	os.Remove(filepath.Join(tmp, unpackingFile))
	if err := writeSynced(filepath.Join(tmp, versionFile), version); err != nil {
		return err
	}
	os.Remove(pkg)
	return nil
}

func writeSynced(name, s string) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	_, err = f.WriteString(s)
	if err == nil {
		err = f.Sync()
	}
	if e2 := f.Close(); err == nil {
		err = e2
	}
	return err
}

// renameRetry waits out antivirus programs that hold new files for a moment.
func renameRetry(from, to string) (err error) {
	for i := 0; i < 10; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return err
}

// apply swaps the prepared version in. Claude must be closed.
func apply() error {
	if readyVersion(newDir()) == "" {
		return errors.New("the new version isn't complete")
	}
	releaseImages()
	if err := os.RemoveAll(oldDir()); err != nil {
		return err
	}
	if _, err := os.Stat(appDir); err == nil {
		if err := renameRetry(appDir, oldDir()); err != nil {
			return err
		}
	}
	if err := renameRetry(newDir(), appDir); err != nil {
		os.Rename(oldDir(), appDir)
		return err
	}
	os.RemoveAll(oldDir())
	return nil
}

// recoverSwap finishes or undoes a swap that was cut off, for example by
// pulling the drive between the two renames.
func recoverSwap() {
	if _, err := os.Stat(appDir); err == nil {
		return
	}
	if readyVersion(newDir()) != "" {
		if os.Rename(newDir(), appDir) == nil {
			return
		}
	}
	if readyVersion(oldDir()) != "" {
		os.Rename(oldDir(), appDir)
	}
}

// note adds a line to the update log on the USB.
func note(format string, a ...any) {
	name := filepath.Join(root, "ClaudeDesktopData", "updates.log")
	if st, err := os.Stat(name); err == nil && st.Size() > 256<<10 {
		os.Remove(name)
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, time.Now().Format("2006-01-02 15:04:05 ")+format+"\r\n", a...)
}

// updating is held while the update folders are being changed.
var updating sync.Mutex

// checkOnce prepares the newest version if this USB doesn't have it yet.
func checkOnce() error {
	updating.Lock()
	defer updating.Unlock()
	if readyVersion(appDir) != "" {
		os.RemoveAll(oldDir()) // left over from an interrupted swap
	}
	u, v, err := latest(30 * time.Second)
	if err != nil {
		return err
	}
	if !newer(v, readyVersion(appDir)) || !newer(v, readyVersion(newDir())) {
		return nil
	}
	note("downloading %s", v)
	if err := stage(u, v); err != nil {
		return err
	}
	note("%s is ready; it is used after Claude is closed", v)
	return nil
}

// keepUpdated runs for as long as the launcher does.
func keepUpdated() {
	time.Sleep(time.Minute) // let Claude finish opening first
	for {
		wait := 4 * time.Hour
		if err := checkOnce(); err != nil {
			note("update check: %v", err)
			wait = 15 * time.Minute
		}
		time.Sleep(wait)
	}
}

// applyStaged swaps in a prepared update, if there is one and nothing is busy.
func applyStaged() {
	if !updating.TryLock() {
		return // still downloading; it continues next time
	}
	defer updating.Unlock()
	v := stagedUpdate()
	if v == "" || appRunning(claudeExe) {
		return
	}
	if err := apply(); err != nil {
		note("could not switch to %s: %v", v, err)
		return
	}
	note("switched to %s", v)
}

// ---------- preload into memory ----------

// preload reads the app into RAM in one fast pass, so Windows doesn't fetch it
// from the USB in thousands of small pieces. Nothing is written to the PC.
// It returns the less urgent files.
func preload() (rest []string) {
	var ms struct {
		Len, Load                                                              uint32
		TotPhys, AvailPhys, TotPage, AvailPage, TotVirt, AvailVirt, AvailExtra uint64
	}
	ms.Len = uint32(unsafe.Sizeof(ms))
	windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&ms)))
	if ms.AvailPhys < 2<<30 || appRunning(claudeExe) {
		return nil // too little free memory: preloading would slow the PC down
	}
	var first []string
	p := &progress{label: "Loading into memory", last: -1}
	filepath.WalkDir(appDir, func(f string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name, inApp := strings.ToLower(d.Name()), filepath.Dir(f) == appDir
		switch {
		case name == "cowork-svc.exe" || strings.HasSuffix(name, ".vhdx") || strings.HasPrefix(name, "license"):
			// not used from a USB
		case name == "app.asar" || name == "claude-native-binding.node" || inApp:
			if i, err := d.Info(); err == nil {
				first = append(first, f)
				p.total += i.Size()
			}
		case name == "ion-dist.asar":
			rest = append(rest, f)
		}
		return nil
	})
	openConsole()
	defer closeConsole()
	fmt.Fprintln(con, "Loading Claude into this PC's memory (nothing is copied to its drive)...")
	loadAll(first, p)
	return rest
}

func loadAll(files []string, p *progress) {
	buf := make([]byte, 4<<20)
	for _, f := range files {
		switch strings.ToLower(filepath.Ext(f)) {
		case ".exe", ".dll", ".node":
			if n, err := loadImage(f); err == nil {
				if p != nil {
					p.add(n)
				}
				continue
			}
		}
		h, err := os.Open(f)
		if err != nil {
			continue
		}
		for {
			n, err := h.Read(buf)
			if p != nil {
				p.add(int64(n))
			}
			if err != nil {
				break
			}
		}
		h.Close()
	}
}

// loadImage maps a program file the way Windows does when running it, so the
// loaded pages are the same ones Claude will use. The mapping is kept open on
// purpose, until this launcher exits, so the pages stay shared.
func loadImage(f string) (int64, error) {
	h, err := os.Open(f)
	if err != nil {
		return 0, err
	}
	defer h.Close()
	st, err := h.Stat()
	if err != nil {
		return 0, err
	}
	const secImage = 0x1000000
	m, err := windows.CreateFileMapping(windows.Handle(h.Fd()), nil, windows.PAGE_READONLY|secImage, 0, 0, nil)
	if err != nil {
		return 0, err
	}
	base, err := windows.MapViewOfFile(m, windows.FILE_MAP_READ, 0, 0, 0)
	windows.CloseHandle(m)
	if err != nil {
		return 0, err
	}
	imagesMu.Lock()
	images = append(images, base)
	imagesMu.Unlock()
	var last windows.MemoryBasicInformation
	for a := base; windows.VirtualQuery(a, &last, unsafe.Sizeof(last)) == nil && last.AllocationBase == base; a = last.BaseAddress + last.RegionSize {
		if last.State != windows.MEM_COMMIT || last.Protect&(windows.PAGE_NOACCESS|windows.PAGE_GUARD) != 0 {
			continue
		}
		rng := struct{ addr, size uintptr }{last.BaseAddress, last.RegionSize}
		prefetch.Call(uintptr(windows.CurrentProcess()), 1, uintptr(unsafe.Pointer(&rng)), 0)
	}
	return st.Size(), nil
}

var (
	imagesMu sync.Mutex
	images   []uintptr
)

// releaseImages lets go of the mapped files, so their folder can be renamed.
func releaseImages() {
	imagesMu.Lock()
	defer imagesMu.Unlock()
	for _, b := range images {
		windows.UnmapViewOfFile(b)
	}
	images = nil
}

var prefetch = windows.NewLazySystemDLL("kernel32.dll").NewProc("PrefetchVirtualMemory")

// ---------- registry bridge ----------

type regVal struct {
	Type uint32
	Data []byte
}
type regKey struct {
	Exists bool
	Vals   map[string]regVal
	Subs   map[string]*regKey
}

const protoKey = `Software\Classes\claude`

// Every HKCU key the app itself may write when it is not installed.
func watchedKeys() []string {
	k := []string{protoKey,
		`Software\Classes\Directory\shell\ClaudeCode`,
		`Software\Classes\Directory\Background\shell\ClaudeCode`}
	for _, b := range []string{`Google\Chrome`, `Microsoft\Edge`, `Palo Alto Networks\PrismaAccessBrowser`, `Island\Island`,
		`BraveSoftware\Brave-Browser`, `Chromium`, `ArcBrowser\Arc`, `Vivaldi`, `Opera Software\Opera Stable`} {
		k = append(k, `Software\`+b+`\NativeMessagingHosts\com.anthropic.claude_browser_extension`)
	}
	return k
}

func readKey(path string) *regKey {
	out := &regKey{Vals: map[string]regVal{}, Subs: map[string]*regKey{}}
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ)
	if err != nil {
		return out
	}
	defer k.Close()
	out.Exists = true
	names, _ := k.ReadValueNames(-1)
	for _, n := range names {
		sz, _, err := k.GetValue(n, nil)
		if err != nil {
			continue
		}
		buf := make([]byte, sz)
		sz, t, err := k.GetValue(n, buf)
		if err == nil {
			out.Vals[n] = regVal{t, buf[:sz]}
		}
	}
	subs, _ := k.ReadSubKeyNames(-1)
	for _, s := range subs {
		out.Subs[s] = readKey(path + `\` + s)
	}
	return out
}

func text(v regVal) string {
	if v.Type != registry.SZ && v.Type != registry.EXPAND_SZ || len(v.Data) < 2 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&v.Data[0])), len(v.Data)/2))
}

// ours reports whether text points into this USB copy. The drive letter is
// ignored, because the same USB can be E: one day and F: the next.
func ours(s string) bool {
	s = strings.ToLower(s)
	for _, d := range []string{appDir, dataDir} {
		if strings.Contains(s, strings.ToLower(d[len(filepath.VolumeName(d)):])+`\`) {
			return true
		}
	}
	return false
}
func (r *regKey) ours() bool {
	for _, v := range r.Vals {
		if ours(text(v)) {
			return true
		}
	}
	for _, s := range r.Subs {
		if s.ours() {
			return true
		}
	}
	return false
}

func deleteTree(path string) {
	if k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ); err == nil {
		subs, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, s := range subs {
			deleteTree(path + `\` + s)
		}
		registry.DeleteKey(registry.CURRENT_USER, path)
	}
}

func writeKey(path string, r *regKey) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.WRITE)
	if err != nil {
		return
	}
	defer k.Close()
	set := windows.NewLazySystemDLL("advapi32.dll").NewProc("RegSetValueExW")
	for n, v := range r.Vals {
		np, _ := windows.UTF16PtrFromString(n)
		var d *byte
		if len(v.Data) > 0 {
			d = &v.Data[0]
		}
		set.Call(uintptr(k), uintptr(unsafe.Pointer(np)), 0, uintptr(v.Type), uintptr(unsafe.Pointer(d)), uintptr(len(v.Data)))
	}
	for s, sub := range r.Subs {
		writeKey(path+`\`+s, sub)
	}
}

func bridgeCommand() string {
	return `"` + claudeExe + `" "--user-data-dir=` + dataDir + `" "--" "%1"`
}

// holdBridge points claude:// at this copy *with* its USB data folder. The app
// re-registers itself without that folder at startup, so this is re-checked.
func holdBridge() {
	cmdKey := protoKey + `\shell\open\command`
	if k, err := registry.OpenKey(registry.CURRENT_USER, cmdKey, registry.QUERY_VALUE); err == nil {
		s, _, _ := k.GetStringValue("")
		k.Close()
		if s == bridgeCommand() {
			return
		}
	}
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, protoKey, registry.WRITE); err == nil {
		k.SetStringValue("", "URL:claude")
		k.SetStringValue("URL Protocol", "")
		k.Close()
	}
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, cmdKey, registry.WRITE); err == nil {
		k.SetStringValue("", bridgeCommand())
		k.Close()
	}
}

// cleanup puts back what was there before, touching only entries that point here.
func cleanup(before map[string]*regKey) {
	for _, p := range watchedKeys() {
		if !readKey(p).ours() {
			continue
		}
		deleteTree(p)
		if b := before[p]; b != nil && b.Exists && !b.ours() {
			writeKey(p, b)
		}
	}
	const run = `Software\Microsoft\Windows\CurrentVersion\Run`
	if k, err := registry.OpenKey(registry.CURRENT_USER, run, registry.READ|registry.WRITE); err == nil {
		names, _ := k.ReadValueNames(-1)
		for _, n := range names {
			if s, _, err := k.GetStringValue(n); err == nil && ours(s) {
				k.DeleteValue(n)
			}
		}
		k.Close()
	}
}

// ---------- process tracking ----------

func appRunning(exe string) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "claude.exe") {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, 1024)
		n := uint32(len(buf))
		err = windows.QueryFullProcessImageName(h, 0, &buf[0], &n)
		windows.CloseHandle(h)
		if err == nil && strings.EqualFold(windows.UTF16ToString(buf[:n]), exe) {
			return true
		}
	}
	return false
}

func startClaude() error {
	c := exec.Command(claudeExe, "--user-data-dir="+dataDir)
	c.Dir = os.Getenv("SystemRoot") // don't pin the USB as working folder
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		fail("Could not work out where this program is running from.")
	}
	root = filepath.Dir(exe)
	id := unsafeChars.ReplaceAllString(os.Getenv("COMPUTERNAME")+"_"+os.Getenv("USERNAME"), "-")
	appDir = filepath.Join(root, "ClaudeDesktopApp")
	dataDir = filepath.Join(root, "ClaudeDesktopData", id)
	claudeExe = filepath.Join(appDir, "claude.exe")

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		fail("Could not write to the USB drive. Check that it isn't full or write-protected.\n\n" + err.Error())
	}

	rn, _ := windows.UTF16PtrFromString(`Local\ClaudeDesktopUSBReopen`)
	reopen, _ := windows.CreateEvent(nil, 0, 0, rn) // shared by both launchers

	// A second double-click brings the open window forward, or explains how to
	// switch to an update that is ready.
	mn, _ := windows.UTF16PtrFromString(`Local\ClaudeDesktopUSB`)
	if _, err := windows.CreateMutex(nil, false, mn); errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if !appRunning(claudeExe) {
			return
		}
		if v := stagedUpdate(); v != "" && box("Claude Desktop "+v+" is ready.\n\nChoose OK, then right-click Claude's icon by the clock and choose Quit. "+
			"Claude will reopen by itself as the new version.\n\nChoose Cancel to keep working for now.",
			windows.MB_OKCANCEL|windows.MB_ICONINFORMATION) == 1 {
			windows.SetEvent(reopen)
			return
		}
		startClaude()
		return
	}

	recoverSwap()
	if readyVersion(appDir) == "" {
		if box("This downloads the official Claude Desktop app from Anthropic (about 320 MB) onto this USB drive. After this, it keeps itself up to date.\n\nNothing is installed on this PC. Continue?",
			windows.MB_OKCANCEL|windows.MB_ICONINFORMATION) != 1 {
			return
		}
		u, v, err := latest(30 * time.Second)
		if err == nil {
			openConsole()
			fmt.Fprintf(con, "Getting Claude Desktop %s from Anthropic.\nKeep the USB plugged in; slow drives can take a while.\n\n", v)
			if err = stage(u, v); err == nil {
				err = apply()
			}
			closeConsole()
		}
		if err != nil {
			fail("Claude Desktop could not be set up on the USB.\n\n" + err.Error())
		}
	} else {
		applyStaged()
	}

	go keepUpdated()
	for runClaude(reopen) {
	}
}

// runClaude opens Claude, waits until it is closed, tidies up and swaps in an
// update if one is ready. It reports whether Claude should be opened again.
func runClaude(reopen windows.Handle) bool {
	// Remember this PC's settings on the USB, so that a yanked drive or a crash
	// can still be tidied up the next time it is used here.
	stateFile := filepath.Join(dataDir, "usb-bridge-restore.json")
	before := map[string]*regKey{}
	if b, err := os.ReadFile(stateFile); err != nil || json.Unmarshal(b, &before) != nil {
		before = map[string]*regKey{}
		for _, p := range watchedKeys() {
			before[p] = readKey(p)
		}
		b, _ := json.Marshal(before)
		if err := os.WriteFile(stateFile, b, 0o600); err != nil {
			fail("Could not write to the USB drive.\n\n" + err.Error())
		}
	}

	// Essentials first; the rest loads while Claude is opening.
	rest := preload()

	holdBridge()
	if err := startClaude(); err != nil {
		cleanup(before)
		os.Remove(stateFile)
		fail("Claude Desktop would not start. This PC may block programs from USB drives.\n\n" + err.Error())
	}
	go loadAll(rest, nil)
	// Stay until the app has been gone for a few seconds (it may restart itself).
	var asked time.Time
	for gone := 0; gone < 5; {
		time.Sleep(time.Second)
		if s, _ := windows.WaitForSingleObject(reopen, 0); s == windows.WAIT_OBJECT_0 {
			asked = time.Now()
		}
		if appRunning(claudeExe) {
			gone = 0
			holdBridge()
		} else {
			gone++
		}
	}
	cleanup(before)
	os.Remove(stateFile)
	applyStaged()
	return time.Since(asked) < 10*time.Minute
}
