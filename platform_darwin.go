package main

import (
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func systemLocale() string {
	b, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
	if l, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output(); len(l) > 0 {
		// La lingua dell'interfaccia vince sul formato regionale.
		f := strings.FieldsFunc(string(l), func(r rune) bool { return strings.ContainsRune("()\", \n", r) })
		if len(f) > 0 {
			r := strings.TrimSpace(string(b))
			if _, c, ok := strings.Cut(r, "_"); ok {
				lang, _, _ := strings.Cut(f[0], "-")
				return lang + "_" + c
			}
			return f[0]
		}
	}
	return strings.TrimSpace(string(b))
}

func userDataDir() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Library", "Application Support", "Universal Ping")
}

func openPath(p string) error { return exec.Command("/usr/bin/open", p).Run() }

func browsers() []string {
	h, _ := os.UserHomeDir()
	var out []string
	for _, r := range []string{"/Applications", filepath.Join(h, "Applications")} {
		for _, n := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium", "Vivaldi"} {
			out = append(out, filepath.Join(r, n+".app", "Contents", "MacOS", n))
		}
	}
	return out
}

func playFile(p string) error { return exec.Command("/usr/bin/afplay", p).Run() }

func desktopNotify(title, text string) error {
	return exec.Command("/usr/bin/osascript", "-e", "on run argv", "-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", title, text).Run()
}

var awake *exec.Cmd

func keepAwake(on bool) {
	if on && awake == nil {
		c := exec.Command("/usr/bin/caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
		if c.Start() == nil {
			awake = c
		}
	} else if !on && awake != nil {
		awake.Process.Kill()
		awake.Wait()
		awake = nil
	}
}

func setAutostart(on bool) error {
	h, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	p := filepath.Join(h, "Library", "LaunchAgents", "com.wolmuti.universal-ping.plist")
	if !on {
		if err = os.Remove(p); os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var e strings.Builder
	xml.EscapeText(&e, []byte(exePath()))
	if err = os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>com.wolmuti.universal-ping</string><key>ProgramArguments</key><array><string>`+e.String()+`</string><string>-background</string></array><key>RunAtLoad</key><true/></dict></plist>
`), 0o644)
}

func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
