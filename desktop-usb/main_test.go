package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"19.39161.4", "19.39161.3", true},
		{"19.39161.4", "19.39161.4", false},
		{"19.4", "19.39161.4", false},
		{"20.0", "19.99999.9", true},
		{"19.39161.4.1", "19.39161.4", true},
	}
	for _, c := range cases {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestOursIgnoresDriveLetter(t *testing.T) {
	appDir = `E:\Tools\ClaudeDesktopApp`
	dataDir = `E:\Tools\ClaudeDesktopData\PC_me`
	cases := []struct {
		s    string
		want bool
	}{
		{`"E:\Tools\ClaudeDesktopApp\claude.exe" "--" "%1"`, true},
		{`"F:\tools\claudedesktopapp\claude.exe" "--" "%1"`, true},
		{`F:\Tools\ClaudeDesktopData\PC_me\host.json`, true},
		{`C:\Program Files\WindowsApps\Claude\app\claude.exe`, false},
		{`E:\Tools\ClaudeDesktopAppOld\claude.exe`, false},
		{``, false},
	}
	for _, c := range cases {
		if got := ours(c.s); got != c.want {
			t.Errorf("ours(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

// setup makes an empty USB folder with a current version in it.
func setup(t *testing.T, version string) {
	root = t.TempDir()
	appDir = filepath.Join(root, "ClaudeDesktopApp")
	dataDir = filepath.Join(root, "ClaudeDesktopData", "PC_me")
	claudeExe = filepath.Join(appDir, "claude.exe")
	os.MkdirAll(dataDir, 0o755)
	makeVersion(t, appDir, version)
	old := verifySigned
	verifySigned = func(string) error { return nil }
	t.Cleanup(func() { verifySigned = old })
}

func makeVersion(t *testing.T, dir, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "claude.exe"), []byte("app "+version), 0o644)
	if err := os.WriteFile(filepath.Join(dir, versionFile), []byte(version), 0o644); err != nil {
		t.Fatal(err)
	}
}

func servePackage(t *testing.T, ranges *[]string) *httptest.Server {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range map[string]string{"app/claude.exe": "new app", "app/resources/%40ant/x.js": "x", "other.txt": "no"} {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*ranges = append(*ranges, r.Header.Get("Range"))
		http.ServeContent(w, r, "p.msix", time.Time{}, bytes.NewReader(b.Bytes()))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestStageThenSwap(t *testing.T) {
	setup(t, "1.0")
	var ranges []string
	s := servePackage(t, &ranges)
	if err := stage(s.URL, "2.0"); err != nil {
		t.Fatal(err)
	}
	if got := readyVersion(appDir); got != "1.0" {
		t.Fatalf("staging changed the current version to %q", got)
	}
	if got := stagedUpdate(); got != "2.0" {
		t.Fatalf("staged %q", got)
	}
	applyStaged()
	if got := readyVersion(appDir); got != "2.0" {
		t.Fatalf("current version is %q after the swap", got)
	}
	if _, err := os.Stat(filepath.Join(appDir, "resources", "@ant", "x.js")); err != nil {
		t.Error(err)
	}
	left, _ := os.ReadDir(root)
	for _, f := range left {
		if strings.HasPrefix(f.Name(), "ClaudeDesktopApp.") {
			t.Errorf("left behind: %s", f.Name())
		}
	}
}

func TestDownloadContinues(t *testing.T) {
	setup(t, "1.0")
	var ranges []string
	s := servePackage(t, &ranges)
	whole := filepath.Join(root, "whole")
	if err := download(s.URL, whole); err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(whole)
	for _, have := range []int{50, len(want), len(want) + 10} { // partial, complete, too long
		part := filepath.Join(root, "part")
		b := append(append([]byte{}, want...), make([]byte, 10)...)[:have]
		os.WriteFile(part, b, 0o644)
		if err := download(s.URL, part); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(part); !bytes.Equal(got, want) {
			t.Errorf("starting with %d bytes gave the wrong file", have)
		}
	}
	if ranges[1] != "bytes=50-" {
		t.Errorf("did not continue: %q", ranges)
	}
}

func TestUnpackingContinues(t *testing.T) {
	setup(t, "1.0")
	var ranges []string
	s := servePackage(t, &ranges)
	pkg := filepath.Join(root, "p.msix")
	if err := download(s.URL, pkg); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "out")
	if err := extract(pkg, dst); err != nil {
		t.Fatal(err)
	}
	done, damaged := filepath.Join(dst, "resources", "@ant", "x.js"), filepath.Join(dst, "claude.exe")
	past := time.Now().Add(-time.Hour)
	os.Chtimes(done, past, past)
	os.WriteFile(damaged, []byte("bad app"), 0o644) // same size, wrong content
	if err := extract(pkg, dst); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(done); time.Since(st.ModTime()) < 30*time.Minute {
		t.Error("a finished file was unpacked again")
	}
	if b, _ := os.ReadFile(damaged); string(b) != "new app" {
		t.Errorf("a damaged file was kept: %q", b)
	}
}

func TestStageDropsOtherVersion(t *testing.T) {
	setup(t, "1.0")
	os.MkdirAll(newDir(), 0o755)
	os.WriteFile(filepath.Join(newDir(), unpackingFile), []byte("1.5"), 0o644)
	os.WriteFile(filepath.Join(newDir(), "old.txt"), nil, 0o644)
	var ranges []string
	if err := stage(servePackage(t, &ranges).URL, "2.0"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"old.txt", unpackingFile} {
		if _, err := os.Stat(filepath.Join(newDir(), n)); err == nil {
			t.Errorf("%s was kept", n)
		}
	}
}

func TestBadSignatureKeepsCurrent(t *testing.T) {
	setup(t, "1.0")
	verifySigned = func(string) error { return errors.New("bad") }
	var ranges []string
	if err := stage(servePackage(t, &ranges).URL, "2.0"); err == nil {
		t.Fatal("accepted a bad signature")
	}
	if readyVersion(appDir) != "1.0" || stagedUpdate() != "" {
		t.Error("a rejected package was kept")
	}
}

func TestUnfinishedOrOlderIsIgnored(t *testing.T) {
	setup(t, "2.0")
	makeVersion(t, newDir(), "1.0")
	if v := stagedUpdate(); v != "" {
		t.Errorf("offered older version %q", v)
	}
	makeVersion(t, newDir(), "3.0")
	os.Remove(filepath.Join(newDir(), versionFile))
	if v := stagedUpdate(); v != "" {
		t.Errorf("offered unfinished version %q", v)
	}
}

func TestRecoverSwap(t *testing.T) {
	setup(t, "1.0")
	os.Rename(appDir, oldDir())
	recoverSwap()
	if got := readyVersion(appDir); got != "1.0" {
		t.Errorf("undo gave %q", got)
	}
	os.Rename(appDir, oldDir())
	makeVersion(t, newDir(), "2.0")
	recoverSwap()
	if got := readyVersion(appDir); got != "2.0" {
		t.Errorf("finish gave %q", got)
	}
}
