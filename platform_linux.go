package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func systemLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" && v != "C" && v != "POSIX" && !strings.HasPrefix(v, "C.") {
			return v
		}
	}
	return "en_US"
}

func userDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "universal-ping")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "universal-ping")
}

func openPath(p string) error {
	c := exec.Command("xdg-open", p)
	detach(c)
	return c.Start()
}

func browsers() []string {
	return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "vivaldi"}
}

func playFile(p string) error {
	for _, a := range [][]string{{"pw-play", p}, {"paplay", p}, {"aplay", "-q", p}} {
		if bin, err := exec.LookPath(a[0]); err == nil && exec.Command(bin, a[1:]...).Run() == nil {
			return nil
		}
	}
	return errors.New("player")
}

func desktopNotify(title, text string) error {
	return exec.Command("notify-send", "-a", appName, "-i", "wolmuti-ping", "-u", "critical", "--", title, text).Run()
}

var awake *exec.Cmd

func keepAwake(on bool) {
	if on && awake == nil {
		bin, err := exec.LookPath("systemd-inhibit")
		if err != nil {
			return
		}
		c := exec.Command(bin, "--what=idle", "--who=Wolmuti Ping", "--why=Ping", "--mode=block", "sleep", "infinity")
		// Se il programma si chiude all'improvviso il blocco finisce con lui.
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
		if c.Start() == nil {
			awake = c
			go c.Wait()
		}
	} else if !on && awake != nil {
		syscall.Kill(-awake.Process.Pid, syscall.SIGTERM)
		awake = nil
	}
}

func setAutostart(on bool) error {
	d, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	p := filepath.Join(d, "autostart", "wolmuti-ping.desktop")
	os.Remove(filepath.Join(d, "autostart", "universal-ping.desktop")) // nome usato fino alla 0.1.0-beta.2
	if !on {
		if err = os.Remove(p); os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err = os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	q := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%").Replace(exePath())
	return os.WriteFile(p, []byte("[Desktop Entry]\nType=Application\nName=Wolmuti Ping\nExec=\""+q+"\" -background\nIcon=wolmuti-ping\nX-GNOME-Autostart-enabled=true\n"), 0o644)
}

func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
