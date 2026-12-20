package main

import "testing"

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
