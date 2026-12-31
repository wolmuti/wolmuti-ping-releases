// Wolmuti Ping (BETA): ping continuo verso uno o più indirizzi, con log e avvisi.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

var version = "0.1.0-beta.3"

// termsVersion aumenta quando cambia la licenza: il programma la mostra di nuovo.
const termsVersion = 2

var (
	dataDir  string
	portable bool
)

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	if q, err := filepath.EvalSymlinks(p); err == nil {
		return q
	}
	return p
}

// bundlePath: percorso della .app su macOS, vuoto altrove.
func bundlePath(exe string) string {
	if i := strings.Index(exe, ".app/Contents/MacOS/"); i > 0 {
		return exe[:i+4]
	}
	return ""
}

// findDataDir: con la cartella dati-data accanto al programma la versione è portatile.
func findDataDir() {
	base := filepath.Dir(exePath())
	if b := bundlePath(exePath()); b != "" {
		base = filepath.Dir(b)
	}
	p := filepath.Join(base, "dati-data")
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		t := filepath.Join(p, ".prova")
		if os.WriteFile(t, nil, 0o600) == nil {
			os.Remove(t)
			dataDir, portable = p, true
			return
		}
	}
	dataDir = userDataDir()
}

func manualName(l string) string {
	return "Wolmuti-Ping-" + version + "-" + strings.ToUpper(l) + ".pdf"
}

func manualPath() string {
	d := filepath.Dir(exePath())
	for _, b := range []string{d, filepath.Join(d, "..", "Resources"), "/usr/share/doc/wolmuti-ping"} {
		p := filepath.Join(b, manualName(curLang()))
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

type instance struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func instancePath() string { return filepath.Join(dataDir, "istanza.json") }

// callInstance parla con il programma già aperto, se c'è.
func callInstance(in instance, method, path string) bool {
	req, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", in.Port, path), strings.NewReader("{}"))
	if err != nil {
		return false
	}
	req.Header.Set("X-UPing-Token", in.Token)
	req.Header.Set("Content-Type", "application/json")
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	r, err := c.Do(req)
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

// openWindow apre una finestra senza barra degli indirizzi con Edge, Chrome o simili; altrimenti usa il browser predefinito.
func openWindow(u string, alarm bool) {
	size := "--window-size=1280,860"
	if alarm {
		size = "--window-size=860,720"
	}
	for _, b := range browsers() {
		p := b
		if !filepath.IsAbs(b) {
			q, err := exec.LookPath(b)
			if err != nil {
				continue
			}
			p = q
		} else if _, err := os.Stat(b); err != nil {
			continue
		}
		args := []string{"--app=" + u, "--user-data-dir=" + filepath.Join(dataDir, "finestra"), "--no-first-run", "--no-default-browser-check", "--disable-sync", "--autoplay-policy=no-user-gesture-required", size}
		c := exec.Command(p, append(args, extraBrowserArgs...)...)
		detach(c)
		if err := c.Start(); err == nil {
			go c.Wait()
			return
		}
	}
	if err := openPath(u); err != nil {
		logf("finestra: %v", err)
		fmt.Println(T("open_addr"), u)
	}
}

var extraBrowserArgs []string

func main() {
	sysLocale = systemLocale()
	langSetting.Store("")
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		os.Exit(cli(os.Args[1:]))
	}
	bg := flag.Bool("background", false, "avvio senza finestra / start without a window")
	after := flag.Bool("after-update", false, "uso interno / internal use")
	ver := flag.Bool("version", false, "versione / version")
	flag.Parse()
	if *ver {
		fmt.Println(appName, version, "BETA")
		return
	}
	findDataDir()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var in instance
	if b, err := os.ReadFile(instancePath()); err == nil {
		json.Unmarshal(b, &in)
	}
	if in.Port > 0 && in.Token != "" {
		if *after {
			for i := 0; i < 60 && callInstance(in, "GET", "/api/applog"); i++ {
				time.Sleep(500 * time.Millisecond)
			}
		} else if *bg {
			if callInstance(in, "GET", "/api/applog") {
				return
			}
		} else if callInstance(in, "POST", "/api/show") {
			return
		}
	}
	if renamed() {
		return
	}
	if err := serve(in, !*bg, *after); err != nil {
		logf("%v", err)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(in instance, window, after bool) error {
	cfg, err := loadConfig(configPath())
	if err != nil {
		logf("impostazioni non leggibili, riparto da quelle iniziali: %v", err)
	}
	if cfg.InstallID == "" {
		cfg.InstallID = newID(16)
	}
	if cfg.AppVersion != version {
		if b, e := os.ReadFile(configPath()); e == nil {
			writeAtomic(configPath()+".precedente", b)
		}
		cfg.AppVersion = version
		if cfg.Settings.Autostart { // il programma può aver cambiato nome: l'avvio con il computer deve seguirlo
			if e := setAutostart(true); e != nil {
				logf("avvio automatico: %v", e)
			}
		}
	}
	langSetting.Store(cfg.Settings.Lang)
	logf("avvio %s %s/%s portatile=%v", version, runtime.GOOS, runtime.GOARCH, portable)
	h := newHub()
	m := newManager(cfg, configPath(), h)
	a := &App{m: m, hub: h, token: in.Token, quit: make(chan string, 4), upd: &updater{hub: h}}
	if len(a.token) < 32 {
		a.token = newID(24)
	}
	l, err := listen(in.Port)
	if err != nil {
		return err
	}
	a.port = l.Addr().(*net.TCPAddr).Port
	b, _ := json.Marshal(instance{a.port, a.token})
	if err = writeAtomic(instancePath(), b); err != nil {
		return err
	}
	m.play = func(k string) { playSound(h, k) }
	m.desktop = func(t, x string) {
		if err := desktopNotify(t, x); err != nil {
			logf("notifica: %v", err)
		}
	}
	m.window = func() {
		// Se la finestra è davanti agli occhi basta quella; altrimenti ne apre una dedicata all'allarme.
		if h.focused() || h.count(true) > 0 || !alarmGate() {
			return
		}
		openWindow(a.url(true), true)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(l)
	go m.mail.run()
	go m.background(ctx)
	if cfg.Terms >= termsVersion {
		m.resume()
	}
	go func() {
		time.Sleep(3 * time.Second)
		cleanOld()
		for {
			if m.accepted() {
				m.telemetry()
				if _, err := a.upd.check(); err != nil {
					logf("%v", err)
				}
			}
			time.Sleep(6 * time.Hour)
		}
	}()
	if after {
		time.Sleep(4 * time.Second) // la finestra aperta prima dell'aggiornamento si ricollega da sola
	}
	if (window || !m.accepted()) && h.count(false) == 0 {
		openWindow(a.url(false), false)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	tick := time.NewTicker(2 * time.Second)
	start := time.Now()
	why := ""
	for why == "" {
		select {
		case <-sig:
			why = "segnale"
		case why = <-a.quit:
		case <-tick.C:
			// Senza finestre: resta attivo solo se ci sono ping in corso e l'utente lo vuole.
			idle := h.idleFor()
			if h.ever && idle > 12*time.Second || !h.ever && time.Since(start) > 90*time.Second {
				if m.running() == 0 || !m.settings().Background {
					why = "finestra chiusa"
				}
			}
		}
	}
	logf("chiusura: %s", why)
	m.shutdown()
	srv.Close()
	if why == "cancella" {
		wipeData()
	}
	return nil
}

var lastAlarmWin time.Time
var alarmMu = make(chan struct{}, 1)

// alarmGate evita di aprire più finestre di allarme quando molti indirizzi cadono insieme.
func alarmGate() bool {
	alarmMu <- struct{}{}
	defer func() { <-alarmMu }()
	if time.Since(lastAlarmWin) < 8*time.Second {
		return false
	}
	lastAlarmWin = time.Now()
	return true
}

func (m *Manager) accepted() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Terms >= termsVersion
}
