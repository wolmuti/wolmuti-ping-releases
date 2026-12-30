package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

//go:embed legal/LICENZA-??.txt
var legalFS embed.FS

// license: le condizioni d'uso nella lingua scelta.
func license(l string) string {
	b, _ := legalFS.ReadFile("legal/LICENZA-" + strings.ToUpper(l) + ".txt")
	return string(b)
}

//go:embed legal/THIRD-PARTY.txt
var thirdParty string

/* ---------- aggiornamenti in diretta verso le finestre ---------- */

type client struct {
	ch    chan []byte
	alarm bool
}
type hub struct {
	mu      sync.Mutex
	clients map[*client]bool
	empty   time.Time // da quando non c'è nessuna finestra aperta
	ever    bool
	focus   time.Time // ultimo segnale "la finestra è in primo piano"
}

func newHub() *hub { return &hub{clients: map[*client]bool{}, empty: time.Now()} }

func (h *hub) send(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := []byte("event: " + name + "\ndata: " + string(b) + "\n\n")
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.ch <- msg:
		default: // finestra bloccata: la si chiude e il browser si ricollega da solo
			delete(h.clients, c)
			close(c.ch)
		}
	}
}

func (h *hub) count(alarmOnly bool) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for c := range h.clients {
		if c.alarm || !alarmOnly {
			n++
		}
	}
	return n
}

func (h *hub) focused() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients) > 0 && time.Since(h.focus) < 4*time.Second
}

func (h *hub) idleFor() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) > 0 {
		return 0
	}
	return time.Since(h.empty)
}

func (h *hub) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream", 500)
		return
	}
	c := &client{ch: make(chan []byte, 256), alarm: r.URL.Query().Get("alarm") == "1"}
	h.mu.Lock()
	h.clients[c] = true
	h.ever = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if h.clients[c] {
			delete(h.clients, c)
			close(c.ch)
		}
		if len(h.clients) == 0 {
			h.empty = time.Now()
		}
		h.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "retry: 1000\n\n")
	fl.Flush()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b, ok := <-c.ch:
			if !ok {
				return
			}
			w.Write(b)
		case <-ping.C:
			fmt.Fprint(w, ": ok\n\n")
		}
		fl.Flush()
	}
}

/* ---------- server locale ---------- */

type App struct {
	m     *Manager
	hub   *hub
	token string
	port  int
	quit  chan string
	upd   *updater
}

func (a *App) url(alarm bool) string {
	s := fmt.Sprintf("http://127.0.0.1:%d/?k=%s", a.port, a.token)
	if alarm {
		s += "&alarm=1"
	}
	return s
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

type handler func(w http.ResponseWriter, r *http.Request) (any, error)

var okReply = map[string]bool{"ok": true}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	j := func(pat string, h handler) {
		mux.HandleFunc(pat, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
			v, err := h(w, r)
			if err != nil {
				code := 400
				if errors.Is(err, errNotFound) {
					code, err = 404, errors.New(T("e_notfound"))
				}
				fail(w, code, err.Error())
				return
			}
			if v != nil {
				reply(w, v)
			}
		})
	}
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/stream", a.hub.stream)
	j("GET /api/state", func(w http.ResponseWriter, r *http.Request) (any, error) { return a.state(), nil })
	j("POST /api/targets", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct {
			Target Target `json:"target"`
			Start  bool   `json:"start"`
		}
		if err := body(r, &b); err != nil {
			return nil, err
		}
		id, err := a.m.upsert(b.Target, b.Start)
		return map[string]string{"id": id}, err
	})
	j("DELETE /api/targets/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return okReply, a.m.remove(r.PathValue("id"))
	})
	j("POST /api/targets/{id}/{do}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := r.PathValue("id")
		switch r.PathValue("do") {
		case "start":
			return okReply, a.m.start(id, 0, 0)
		case "stop":
			return okReply, a.m.stop(id, "stop")
		case "reset":
			return okReply, a.m.reset(id)
		}
		return nil, errNotFound
	})
	j("POST /api/many/{do}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct{ IDs []string }
		if err := body(r, &b); err != nil {
			return nil, err
		}
		switch r.PathValue("do") {
		case "start", "stop":
			a.m.many(b.IDs, r.PathValue("do") == "start")
		case "remove":
			for _, id := range b.IDs {
				a.m.remove(id)
			}
		default:
			return nil, errNotFound
		}
		return okReply, nil
	})
	j("POST /api/import/read", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct {
			Name string
			Data []byte // base64
		}
		if err := body(r, &b); err != nil {
			return nil, err
		}
		rows, err := parseImport(b.Name, b.Data)
		return map[string]any{"rows": rows}, err
	})
	j("POST /api/import", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct {
			Rows  []ImportRow
			Base  Target
			Start bool
		}
		if err := body(r, &b); err != nil {
			return nil, err
		}
		n, dup, first, err := a.m.addMany(b.Rows, b.Base, b.Start)
		return map[string]any{"added": n, "skipped": dup, "id": first}, err
	})
	j("GET /api/targets.csv", func(w http.ResponseWriter, r *http.Request) (any, error) {
		download(w, T("fn_addr"), "text/csv; charset=utf-8")
		a.m.targetsCSV(w)
		return nil, nil
	})
	j("POST /api/ack", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct{ SnoozeMin int }
		if err := body(r, &b); err != nil {
			return nil, err
		}
		a.m.ack(b.SnoozeMin)
		return okReply, nil
	})
	j("POST /api/focus", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.hub.mu.Lock()
		a.hub.focus = time.Now()
		a.hub.mu.Unlock()
		return okReply, nil
	})
	j("POST /api/settings", a.setSettings)
	j("POST /api/smtp", a.setSMTP)
	j("POST /api/license", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct{ Daily bool }
		if err := body(r, &b); err != nil {
			return nil, err
		}
		a.m.mu.Lock()
		a.m.cfg.Terms, a.m.cfg.Settings.DailyStats = termsVersion, b.Daily
		a.m.save()
		a.m.mu.Unlock()
		a.m.resume() // dopo un cambio di condizioni riprendono i ping che erano attivi
		go a.m.telemetry()
		return okReply, nil
	})
	j("POST /api/test/{what}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		switch r.PathValue("what") {
		case "sound":
			go a.m.play(a.m.settings().Sound)
		case "desktop":
			if err := desktopNotify(appName, T("notif_ok")); err != nil {
				return nil, errors.New(T("notif_ko", "e", err))
			}
		}
		return okReply, nil
	})
	j("GET /api/logs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.m.log.flush()
		return map[string]any{"files": listLogs()}, nil
	})
	j("GET /api/logs/file", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.m.log.flush()
		name := r.URL.Query().Get("name")
		for _, f := range listLogs() { // solo file dell'elenco: nessun percorso arbitrario
			if f.Name == name {
				download(w, strings.ReplaceAll(name, "/", "_"), "text/csv; charset=utf-8")
				http.ServeFile(w, r, filepath.Join(logDir(), filepath.FromSlash(name)))
				return nil, nil
			}
		}
		return nil, errNotFound
	})
	j("GET /api/events.csv", func(w http.ResponseWriter, r *http.Request) (any, error) {
		download(w, T("fn_events")+"-"+time.Now().Format("2006-01-02")+".csv", "text/csv; charset=utf-8")
		writeEventsCSV(w)
		return nil, nil
	})
	j("GET /api/report", a.report)
	j("GET /api/thirdparty", func(w http.ResponseWriter, r *http.Request) (any, error) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, thirdParty)
		return nil, nil
	})
	j("GET /api/manual", func(w http.ResponseWriter, r *http.Request) (any, error) {
		p := manualPath()
		if p == "" {
			http.Redirect(w, r, pageURL(), http.StatusFound)
			return nil, nil
		}
		http.ServeFile(w, r, p)
		return nil, nil
	})
	j("GET /api/applog", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]string{"text": appLogTail(60 << 10)}, nil
	})
	j("POST /api/feedback", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var f Feedback
		if err := body(r, &f); err != nil {
			return nil, err
		}
		return okReply, sendFeedback(f)
	})
	j("POST /api/feedback/text", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var f Feedback
		if err := body(r, &f); err != nil {
			return nil, err
		}
		s, t := buildReport(f)
		return map[string]string{"subject": s, "text": t}, nil
	})
	j("POST /api/open-logs", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.m.log.flush()
		os.MkdirAll(logDir(), 0o755)
		return okReply, openPath(logDir())
	})
	j("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) (any, error) { return a.upd.check() })
	j("POST /api/update/install", func(w http.ResponseWriter, r *http.Request) (any, error) {
		go a.upd.install(a)
		return okReply, nil
	})
	j("POST /api/show", func(w http.ResponseWriter, r *http.Request) (any, error) {
		go openWindow(a.url(false), false)
		return okReply, nil
	})
	j("POST /api/wipe", func(w http.ResponseWriter, r *http.Request) (any, error) {
		time.AfterFunc(300*time.Millisecond, func() { a.quit <- "cancella" })
		return okReply, nil
	})
	j("POST /api/quit", func(w http.ResponseWriter, r *http.Request) (any, error) {
		time.AfterFunc(300*time.Millisecond, func() { a.quit <- "richiesta" })
		return okReply, nil
	})
	return a.guard(mux)
}

func download(w http.ResponseWriter, name, typ string) {
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)+`"`)
}

func body(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return errors.New(T("e_data"))
	}
	return nil
}

// guard: risponde solo a questo computer, solo a chi ha il codice della finestra e mai a pagine di altri siti.
func (a *App) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				logf("PANIC %v %s", e, debug.Stack())
				fail(w, 500, "internal error")
			}
		}()
		host := fmt.Sprintf("127.0.0.1:%d", a.port)
		if r.Host != host {
			http.Error(w, "host", http.StatusForbidden)
			return
		}
		same := func(s string) bool { return subtle.ConstantTimeCompare([]byte(s), []byte(a.token)) == 1 }
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if k := r.URL.Query().Get("k"); k != "" && r.URL.Path == "/" && r.Method == "GET" {
			if !same(k) {
				http.Error(w, "token", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "uping", Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 86400 * 365})
			to := "/"
			if r.URL.Query().Get("alarm") == "1" {
				to = "/?alarm=1"
			}
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		c, err := r.Cookie("uping")
		if !(err == nil && same(c.Value)) && !same(r.Header.Get("X-UPing-Token")) {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, T("open_icon"))
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			o := r.Header.Get("Origin")
			if (o != "" && o != "http://"+host) || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				fail(w, http.StatusForbidden, "origin")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func publicSettings(s Settings) Settings {
	s.SMTP.HasPass = s.SMTP.PassEnc != ""
	s.SMTP.PassEnc = ""
	return s
}

func (a *App) state() map[string]any {
	type row struct {
		Target
		RT RT `json:"rt"`
	}
	m := a.m
	upd := a.upd.info()
	m.mu.Lock()
	defer m.mu.Unlock()
	rows, sm := []row{}, map[string][][2]float64{}
	for _, it := range m.items {
		rows = append(rows, row{it.cfg, it.rt})
		if it.samples != nil {
			sm[it.cfg.ID] = append([][2]float64(nil), it.samples...)
		}
	}
	al := []Alarm{}
	for _, x := range m.alarms {
		al = append(al, *x)
	}
	return map[string]any{"version": version, "lang": curLang(), "terms": m.cfg.Terms, "accepted": m.cfg.Terms >= termsVersion, "license": license(curLang()), "defaults": defaultTarget(),
		"targets": rows, "samples": sm, "events": append([]Event{}, m.events...), "alarms": al, "settings": publicSettings(m.cfg.Settings), "dataDir": dataDir, "portable": portable, "passNote": sealNote(), "update": upd}
}

func (a *App) setSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	m := a.m
	m.mu.Lock()
	old := m.cfg.Settings
	m.mu.Unlock()
	n := old
	if err := body(r, &n); err != nil {
		return nil, err
	}
	n.SMTP = old.SMTP // si cambia solo da /api/smtp
	in := func(v string, ok ...string) bool {
		for _, o := range ok {
			if v == o {
				return true
			}
		}
		return false
	}
	if !in(n.Lang, append([]string{""}, langs...)...) || !in(n.Theme, "auto", "light", "dark") || !in(n.Sound, "alarm", "bell", "sonar") {
		return nil, errors.New(T("e_data"))
	}
	n.RetentionDays = between(n.RetentionDays, 0, 3650)
	if n.Autostart != old.Autostart {
		if err := setAutostart(n.Autostart); err != nil {
			logf("avvio automatico: %v", err)
			return nil, errors.New(T("auto_ko", "e", err))
		}
	}
	langSetting.Store(n.Lang)
	m.mu.Lock()
	n.SMTP = m.cfg.Settings.SMTP
	m.cfg.Settings = n
	id := m.cfg.InstallID
	m.save()
	m.mu.Unlock()
	if old.DailyStats && !n.DailyStats {
		go forgetStats(id)
	}
	return map[string]any{"settings": publicSettings(n)}, nil
}

func (a *App) setSMTP(w http.ResponseWriter, r *http.Request) (any, error) {
	var b struct {
		SMTP
		Pass string `json:"pass"`
		Test bool   `json:"test"`
	}
	if err := body(r, &b); err != nil {
		return nil, err
	}
	n := b.SMTP
	if n.Security != "tls" && n.Security != "none" {
		n.Security = "starttls"
	}
	n.MinGapMin = between(n.MinGapMin, 0, 1440)
	if err := checkSMTP(n); err != nil {
		return nil, err
	}
	old := a.m.settings().SMTP
	n.PassEnc = ""
	switch {
	case b.Pass != "":
		e, err := seal(b.Pass)
		if err != nil {
			return nil, err
		}
		n.PassEnc = e
	case n.User != "" && n.Host == old.Host && n.User == old.User:
		n.PassEnc = old.PassEnc // la password salvata vale solo per lo stesso server e utente
	case n.User != "":
		return nil, errors.New(T("m_pass"))
	}
	a.m.mu.Lock()
	a.m.cfg.Settings.SMTP = n
	s := publicSettings(a.m.cfg.Settings)
	a.m.save()
	a.m.mu.Unlock()
	if b.Test {
		if n.Host == "" {
			return nil, errors.New(T("m_host"))
		}
		pass, err := unseal(n.PassEnc)
		if err != nil {
			return nil, err
		}
		if err = sendMail(n, pass, "[Wolmuti Ping] "+T("m_test_s"), T("m_test_b")); err != nil {
			logf("email di prova: %v", err)
			return nil, errors.New(T("m_saved_ko", "e", mailErr(err)))
		}
	}
	return map[string]any{"settings": s}, nil
}

func listen(port int) (net.Listener, error) {
	if port > 0 {
		for range 10 {
			if l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
				return l, nil
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	return net.Listen("tcp4", "127.0.0.1:0")
}
