package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setup(t *testing.T) *Manager {
	t.Helper()
	dataDir = t.TempDir()
	langSetting.Store("it")
	m := newManager(defaultConfig(), configPath(), newHub())
	t.Cleanup(func() { m.shutdown() })
	return m
}

func (m *Manager) mails() int { m.mail.mu.Lock(); defer m.mail.mu.Unlock(); return len(m.mail.queue) }
func (m *Manager) skipped(id string) int {
	m.mail.mu.Lock()
	defer m.mail.mu.Unlock()
	return m.mail.skip[id]
}
func (m *Manager) alarmsNow() []Alarm {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Alarm
	for _, a := range m.alarms {
		out = append(out, *a)
	}
	return out
}

func tgt(host string) Target {
	d := defaultTarget()
	d.Host, d.IntervalMs = host, 200
	return d
}

func (m *Manager) rtOf(id string) RT { m.mu.Lock(); defer m.mu.Unlock(); return m.find(id).rt }

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 200 {
		if f() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("non accaduto: ", what)
}

func TestCleanTarget(t *testing.T) {
	langSetting.Store("it")
	for in, want := range map[string]string{"192.168.1.1": "192.168.1.1", " https://wolmuti.com/it/ ": "wolmuti.com", "nas.local:443": "nas.local:443", "10.0.0.1:80": "10.0.0.1:80", "::1": "::1", "[::1]:22": "::1:22", "http://a.b:8080/x": "a.b:8080", "router": "router", "fe80::1": "fe80::1"} {
		c, err := cleanTarget(Target{Host: in})
		got := c.Host
		if c.Mode == "tcp" {
			got += fmt.Sprintf(":%d", c.Port)
		}
		if err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "300.1.1.1", "1.2.3", "a b", "-n", "--help", "a;rm", "$(x)", "..", "<b>"} {
		if c, err := cleanTarget(Target{Host: in}); err == nil {
			t.Errorf("%q accettato come %q", in, c.Host)
		}
	}
}

func TestDownUpAlerts(t *testing.T) {
	m := setup(t)
	var ok atomic.Bool
	var sounds, desk, win atomic.Int32
	ok.Store(true)
	m.probe = func(context.Context, *Target, net.IP) (float64, error) {
		if ok.Load() {
			return 1.5, nil
		}
		return 0, errTimeout
	}
	m.play = func(string) { sounds.Add(1) }
	m.desktop = func(string, string) { desk.Add(1) }
	m.window = func() { win.Add(1) }
	m.cfg.Settings.SMTP = SMTP{Host: "x", To: "a@b.it", From: "c@d.it", MinGapMin: 5}
	c := tgt("10.0.0.1")
	c.Threshold = 3
	id, err := m.upsert(c, true)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "up", func() bool { return m.rtOf(id).Status == "up" })
	ok.Store(false)
	until(t, "warn", func() bool { return m.rtOf(id).Status == "warn" })
	if sounds.Load() != 0 {
		t.Fatal("allarme prima della soglia")
	}
	until(t, "down", func() bool { return m.rtOf(id).Status == "down" })
	until(t, "avvisi", func() bool { return sounds.Load() == 1 && desk.Load() == 1 && win.Load() == 1 })
	if len(m.alarmsNow()) != 1 || m.mails() != 1 {
		t.Fatal("allarme o email mancanti")
	}
	time.Sleep(600 * time.Millisecond)
	if sounds.Load() != 1 {
		t.Fatal("allarme ripetuto senza richiesta")
	}
	ok.Store(true)
	until(t, "di nuovo up", func() bool { return m.rtOf(id).Status == "up" })
	until(t, "avviso ritorno", func() bool { return desk.Load() == 2 })
	if m.mails() != 2 || !m.alarmsNow()[0].Up {
		t.Fatal("manca il ritorno")
	}
	// Seconda caduta entro 5 minuti: niente email, ma suono sì.
	ok.Store(false)
	until(t, "seconda caduta", func() bool { return sounds.Load() >= 3 })
	if m.mails() != 2 || m.skipped(id) != 1 {
		t.Fatal("limite email non rispettato")
	}
	m.ack(60)
	ok.Store(true)
	until(t, "up", func() bool { return m.rtOf(id).Status == "up" })
	n := sounds.Load()
	ok.Store(false)
	until(t, "down", func() bool { return m.rtOf(id).Status == "down" })
	time.Sleep(100 * time.Millisecond)
	if sounds.Load() != n || len(m.alarmsNow()) != 0 {
		t.Fatal("silenzia non funziona")
	}
}

func TestIndependentStartStop(t *testing.T) {
	m := setup(t)
	m.probe = func(context.Context, *Target, net.IP) (float64, error) { return 1, nil }
	if _, err := m.upsert(tgt("10.0.0.1, 10.0.0.2 10.0.0.3"), true); err != nil {
		t.Fatal(err)
	}
	if m.running() != 3 {
		t.Fatal("non sono partiti tutti insieme")
	}
	a, b, c := m.items[0].cfg.ID, m.items[1].cfg.ID, m.items[2].cfg.ID
	m.stop(b, "stop")
	n := m.rtOf(b).Sent
	until(t, "gli altri continuano", func() bool { return m.rtOf(a).Sent > 3 && m.rtOf(c).Sent > 3 })
	if m.rtOf(b).Running || m.rtOf(b).Sent != n {
		t.Fatal("quello fermato continua")
	}
	m.many([]string{a, c}, false)
	if m.running() != 0 {
		t.Fatal("gruppo non fermato")
	}
	m.many([]string{b, c}, true)
	if m.rtOf(a).Running || !m.rtOf(b).Running || !m.rtOf(c).Running {
		t.Fatal("gruppo avviato male")
	}
}

func TestLimits(t *testing.T) {
	m := setup(t)
	m.probe = func(context.Context, *Target, net.IP) (float64, error) { return 1, nil }
	c := tgt("10.0.0.1")
	c.MaxCount = 4
	a, _ := m.upsert(c, true)
	c = tgt("10.0.0.2")
	c.DurationSec = 1
	b, _ := m.upsert(c, true)
	until(t, "fine", func() bool { return m.rtOf(a).Status == "done" && m.rtOf(b).Status == "done" })
	if n := m.rtOf(a).Sent; n != 4 {
		t.Fatalf("inviati %d invece di 4", n)
	}
	if r := m.rtOf(b); r.StoppedAt-r.StartedAt > 1600 {
		t.Fatal("durata non rispettata")
	}
}

func TestResume(t *testing.T) {
	m := setup(t)
	m.probe = func(context.Context, *Target, net.IP) (float64, error) { return 1, nil }
	a, _ := m.upsert(tgt("10.0.0.1"), true)
	b, _ := m.upsert(tgt("10.0.0.2"), false)
	c := tgt("10.0.0.3")
	c.DurationSec = 3600
	d, _ := m.upsert(c, true)
	end := m.rtOf(d).EndsAt
	m.shutdown()
	cfg, err := loadConfig(configPath())
	if err != nil {
		t.Fatal(err)
	}
	n := newManager(cfg, configPath(), newHub())
	n.probe = m.probe
	defer n.shutdown()
	n.resume()
	if !n.rtOf(a).Running || n.rtOf(b).Running || !n.rtOf(d).Running || n.rtOf(d).EndsAt != end {
		t.Fatal("ripresa sbagliata")
	}
}

func TestLogs(t *testing.T) {
	m := setup(t)
	i := 0
	m.probe = func(context.Context, *Target, net.IP) (float64, error) {
		if i++; i == 2 {
			return 0, errTimeout
		}
		return 1.25, nil
	}
	c := tgt("10.0.0.1")
	c.Name, c.MaxCount = "=Router/../x", 3
	id, _ := m.upsert(c, true)
	until(t, "fine", func() bool { return !m.rtOf(id).Running })
	l := listLogs()
	if len(l) != 1 {
		t.Fatal(l)
	}
	b, _ := os.ReadFile(filepath.Join(logDir(), l[0].Name))
	rows := strings.Split(strings.TrimSpace(string(b)), "\r\n")
	if len(rows) != 4 || !strings.Contains(rows[1], ";OK;1,25;") || !strings.Contains(rows[2], ";PERSO;;nessuna risposta") {
		t.Fatalf("%q", rows)
	}
	var e bytes.Buffer
	writeEventsCSV(&e)
	if !strings.Contains(e.String(), "'=Router") {
		t.Fatal("formula non neutralizzata")
	}
	old := filepath.Join(logDir(), "vecchio", "2020-01-01.csv")
	keep := filepath.Join(logDir(), "vecchio", "appunti.txt")
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, nil, 0o644)
	os.WriteFile(keep, nil, 0o644)
	if n := pruneLogs(90, time.Now()); n != 1 {
		t.Fatal(n)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("cancellato un file non nostro")
	}
}

func TestSleepGrace(t *testing.T) {
	m := setup(t)
	m.probe = func(context.Context, *Target, net.IP) (float64, error) { return 0, errTimeout }
	m.slept(time.Hour)
	id, _ := m.upsert(tgt("10.0.0.1"), true)
	time.Sleep(500 * time.Millisecond)
	if m.rtOf(id).Lost != 0 || len(m.alarmsNow()) != 0 {
		t.Fatal("falso allarme dopo la sospensione")
	}
}

func TestImport(t *testing.T) {
	langSetting.Store("it")
	show := func(rs []ImportRow) string {
		var s []string
		for _, r := range rs {
			x := r.Host + "|" + r.Name
			if r.Mode == "tcp" {
				x += fmt.Sprintf("|%d", r.Port)
			}
			if r.IntervalMs > 0 {
				x += fmt.Sprintf("|%dms", r.IntervalMs)
			}
			if r.Error != "" {
				x = "ERR " + fmt.Sprint(r.Line)
			}
			s = append(s, x)
		}
		return strings.Join(s, " ")
	}
	for in, want := range map[string]string{
		"192.168.1.1\n8.8.8.8\n":          "192.168.1.1| 8.8.8.8|",
		"192.168.1.1 Router ufficio\nnas": "192.168.1.1|Router ufficio nas|",
		"1.1.1.1, 8.8.8.8":                "1.1.1.1| 8.8.8.8|",
		"1.1.1.1 8.8.8.8":                 "1.1.1.1| 8.8.8.8|",
		"\ufeffIndirizzo IP;Nome;Porta;Ogni secondi\r\n10.0.0.1;NAS;;0,5\r\nweb.it;Sito;443;10": "10.0.0.1|NAS|500ms web.it|Sito|443|10000ms",
		"Name,Address\n\"Rossi, sede\",10.0.0.9\n":                                              "10.0.0.9|Rossi, sede",
		"Stampante;10.0.0.7\n":                "10.0.0.7|Stampante",
		"# commento\n\n10.0.0.1\n999.1.1.1\n": "10.0.0.1| ERR 4",
		"citt\xe0;10.0.0.7":                   "10.0.0.7|città",
		"ip;porta\n10.0.0.1;99999":            "ERR 2",
	} {
		r, err := parseImport("a.csv", []byte(in))
		if err != nil || show(r) != want {
			t.Errorf("%q\n  ha  %q %v\n  vuole %q", in, show(r), err, want)
		}
	}
	for _, in := range []string{"", "\x00\x01\x02", "\xd0\xcf\x11\xe0xxxx", "PK\x03\x04rotto"} {
		if _, err := parseImport("a", []byte(in)); err == nil {
			t.Errorf("%q accettato", in)
		}
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="F" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><t>Nome</t></si><si><t>IP</t></si><si><r><t>Rou</t></r><r><t>ter</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row><row r="3"><c r="A3" t="s"><v>2</v></c><c r="C3" t="inlineStr"><is><t>10.1.1.1</t></is></c></row></sheetData></worksheet>`,
	} {
		w, _ := z.Create(n)
		io.WriteString(w, s)
	}
	z.Close()
	r, err := parseImport("a.xlsx", b.Bytes())
	if err != nil || show(r) != "10.1.1.1|Router" || r[0].Line != 3 {
		t.Fatal(r, err)
	}
	// Aggiunta con doppioni e ritorno dall'esportazione.
	m := setup(t)
	m.upsert(tgt("10.0.0.1"), false)
	rows, _ := parseImport("a", []byte("10.0.0.1\n10.0.0.2;B\n10.0.0.2\nx.it:443"))
	n, dup, _, err := m.addMany(rows, defaultTarget(), false)
	if n != 2 || dup != 2 || err != nil {
		t.Fatal(n, dup, err)
	}
	var out bytes.Buffer
	m.targetsCSV(&out)
	r, _ = parseImport("e.csv", out.Bytes())
	if show(r) != "10.0.0.1||200ms 10.0.0.2|B|1000ms x.it||443|1000ms" {
		t.Fatal(show(r))
	}
	var many []ImportRow
	for i := range 250 {
		many = append(many, ImportRow{Host: fmt.Sprintf("10.9.%d.%d", i/200, i%200+1)})
	}
	if _, _, _, err := m.addMany(many, defaultTarget(), false); err == nil || len(m.items) != 3 {
		t.Fatal("limite superato")
	}
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		w    bool
	}{{"0.1.0-beta.2", "0.1.0-beta.1", true}, {"0.1.0-beta.10", "0.1.0-beta.9", true}, {"0.1.0", "0.1.0-beta.9", true}, {"0.1.0-beta.1", "0.1.0", false}, {"0.1.0", "0.1.0", false}, {"0.2.0-beta.1", "0.1.9", true}, {"x", "0.1.0", false}} {
		if newer(c.a, c.b) != c.w {
			t.Error(c)
		}
	}
}

func TestSignature(t *testing.T) {
	langSetting.Store("it")
	pub, priv, _ := ed25519.GenerateKey(nil)
	key := base64.StdEncoding.EncodeToString(pub)
	mk := func(p string) []byte {
		b, _ := json.Marshal(map[string]string{"payload": p, "signature": base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(p)))})
		return b
	}
	good := mk(`{"app":"universal-ping","version":"1.0.0","files":{"macos":{"name":"a"}}}`)
	if f, err := verify(good, key, "1.0.0"); err != nil || f["macos"].Name != "a" {
		t.Fatal(err)
	}
	if _, err := verify(good, key, "1.0.1"); err == nil {
		t.Fatal("versione diversa accettata")
	}
	if _, err := verify(bytes.Replace(good, []byte("macos"), []byte("linux"), 1), key, "1.0.0"); err == nil {
		t.Fatal("contenuto alterato accettato")
	}
	if _, err := verify(mk(`{"app":"altro","version":"1.0.0"}`), key, "1.0.0"); err == nil {
		t.Fatal("altro programma accettato")
	}
}

func TestSeal(t *testing.T) {
	setup(t)
	e, err := seal("pàss;word")
	if err != nil || strings.Contains(e, "word") {
		t.Fatal(err)
	}
	if p, err := unseal(e); err != nil || p != "pàss;word" {
		t.Fatal(p, err)
	}
}

func TestMailQueueRetries(t *testing.T) {
	m := setup(t)
	m.cfg.Settings.SMTP = SMTP{Host: "x"}
	var mu sync.Mutex
	n := 0
	m.mail.send = func(SMTP, string, string, string) error {
		mu.Lock()
		defer mu.Unlock()
		if n++; n < 3 {
			return errors.New("rete assente")
		}
		return nil
	}
	m.mail.add("a", "b")
	now := time.Now()
	for range 3 {
		m.mail.drain(now)
		now = now.Add(time.Minute)
	}
	if n != 3 || len(m.mail.queue) != 0 {
		t.Fatal(n, len(m.mail.queue))
	}
}

func TestAPIGuard(t *testing.T) {
	m := setup(t)
	a := &App{m: m, hub: m.hub, token: newID(24), quit: make(chan string, 1), upd: &updater{hub: m.hub}}
	s := httptest.NewServer(nil)
	defer s.Close()
	a.port = s.Listener.Addr().(*net.TCPAddr).Port
	s.Config.Handler = a.handler()
	do := func(method, path, body string, h map[string]string) (int, string) {
		r, _ := http.NewRequest(method, s.URL+path, strings.NewReader(body))
		for k, v := range h {
			if k == "Host" {
				r.Host = v
			} else {
				r.Header.Set(k, v)
			}
		}
		x, err := (&http.Transport{}).RoundTrip(r)
		if err != nil {
			t.Fatal(err)
		}
		defer x.Body.Close()
		b, _ := io.ReadAll(x.Body)
		return x.StatusCode, string(b)
	}
	js := "application/json"
	if c, _ := do("GET", "/api/state", "", nil); c != 403 {
		t.Fatal("senza codice: ", c)
	}
	if c, _ := do("GET", "/api/state", "", map[string]string{"X-UPing-Token": a.token, "Host": "evil.com"}); c != 403 {
		t.Fatal("host estraneo: ", c)
	}
	if c, _ := do("POST", "/api/quit", "{}", map[string]string{"X-UPing-Token": a.token, "Content-Type": js, "Origin": "https://evil.com"}); c != 403 {
		t.Fatal("origine estranea: ", c)
	}
	ok := map[string]string{"X-UPing-Token": a.token, "Content-Type": js}
	if c, b := do("POST", "/api/smtp", `{"host":"127.0.0.1","port":1,"security":"tls","user":"u","pass":"segreta1","from":"a@b.it","to":"c@d.it"}`, ok); c != 200 || strings.Contains(b, "passEnc") {
		t.Fatal(c, b)
	}
	if _, b := do("GET", "/api/state", "", ok); strings.Contains(b, "passEnc") || strings.Contains(b, "segreta1") || !strings.Contains(b, `"hasPass":true`) {
		t.Fatal("password esposta")
	}
	if c, _ := do("POST", "/api/smtp", `{"host":"altro.server","port":1,"security":"tls","user":"u","from":"a@b.it","to":"c@d.it"}`, ok); c != 400 {
		t.Fatal("password riusata per un altro server")
	}
	if c, _ := do("GET", "/api/logs/file?name=../impostazioni.json", "", ok); c != 404 {
		t.Fatal("percorso arbitrario: ", c)
	}
	if c, b := do("POST", "/api/import/read", `{"name":"a.csv","data":"`+base64.StdEncoding.EncodeToString([]byte("10.0.0.1;A"))+`"}`, ok); c != 200 || !strings.Contains(b, `"host":"10.0.0.1"`) {
		t.Fatal(c, b)
	}
}

func TestRealPing(t *testing.T) {
	if _, err := icmpPing(net.ParseIP("127.0.0.1"), 32, time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := icmpPing(net.ParseIP("192.0.2.1"), 32, 300*time.Millisecond); err == nil {
		t.Log("questa rete risponde per 192.0.2.1: prova di mancata risposta saltata")
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	p := l.Addr().(*net.TCPAddr).Port
	c := &Target{Mode: "tcp", Port: p, TimeoutMs: 500}
	if _, err := probe(context.Background(), c, net.ParseIP("127.0.0.1")); err != nil {
		t.Fatal(err)
	}
	l.Close()
	if _, err := probe(context.Background(), c, net.ParseIP("127.0.0.1")); err == nil {
		t.Fatal("porta chiusa risulta aperta")
	}
}

// Dopo un cambio di condizioni i ping attivi aspettano l'accettazione senza andare persi.
func TestResumeWaitsForTerms(t *testing.T) {
	m := setup(t)
	id, err := m.upsert(tgt("127.0.0.1"), true)
	if err != nil {
		t.Fatal(err)
	}
	m.shutdown()
	c, _ := loadConfig(configPath())
	n := newManager(c, configPath(), newHub())
	defer n.shutdown()
	n.mu.Lock()
	n.save() // per esempio l'utente cambia lingua nella finestra delle condizioni
	n.mu.Unlock()
	if c, _ = loadConfig(configPath()); !c.Targets[0].Running {
		t.Fatal("ping attivo dimenticato")
	}
	n.resume()
	if !n.rtOf(id).Running {
		t.Fatal("ping non ripreso")
	}
}

var reHold = regexp.MustCompile(`\{\w+\}`)

// Blocca la pubblicazione se manca una traduzione, un segnaposto o una chiave usata nel codice.
func TestTranslations(t *testing.T) {
	src := ""
	files, _ := filepath.Glob("*.go")
	for _, f := range append(files, "web/app.js") {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src += string(b)
	}
	it := texts["it"]
	for _, m := range regexp.MustCompile(`\b(TN|T|E|N|testa)\("([a-z][A-Za-z0-9_]*)"([),])`).FindAllStringSubmatch(src, -1) {
		keys := []string{m[2]}
		if m[1] == "TN" || m[1] == "N" {
			keys = []string{m[2] + "_1", m[2] + "_n"}
		}
		for _, k := range keys {
			if _, ok := it[k]; !ok {
				t.Errorf("chiave usata ma assente: %s", k)
			}
		}
	}
	for k := range it {
		base := strings.TrimSuffix(strings.TrimSuffix(k, "_1"), "_n")
		if !strings.Contains(src, `"`+base+`"`) && !strings.Contains(src, `"`+k+`"`) && !strings.HasPrefix(k, "st_") && !strings.HasPrefix(k, "ev_") && !strings.HasPrefix(k, "nav_") && len(k) != 2 && k != "news_text" && k != "lang_name" {
			t.Errorf("chiave non usata: %s", k)
		}
	}
	for _, l := range langs {
		if len(texts[l]) != len(it) {
			t.Errorf("%s: %d testi invece di %d", l, len(texts[l]), len(it))
		}
		for k, v := range it {
			x := texts[l][k]
			a, b := reHold.FindAllString(v, -1), reHold.FindAllString(x, -1)
			sort.Strings(a)
			sort.Strings(b)
			if strings.TrimSpace(x) == "" || strings.Join(a, "") != strings.Join(b, "") {
				t.Errorf("%s: testo %s mancante o con segnaposto diversi", l, k)
			}
		}
		lic := license(l)
		if strings.Count(lic, "\n\n") < 14 || !strings.Contains(lic, "Fly System di Toto Alex") || !strings.Contains(lic, fmt.Sprintf(": %d - ", termsVersion)) {
			t.Errorf("%s: condizioni d'uso incomplete", l)
		}
		if n := texts[l]["news_text"]; !strings.Contains(n, version) {
			t.Errorf("%s: mancano le novità della versione %s", l, version)
		}
	}
	// Nessun nome di prima della nuova denominazione nei testi, a parte dove si spiega il cambio.
	for _, l := range langs {
		for k, v := range texts[l] {
			if k != "news_text" && strings.Contains(v, "Universal") {
				t.Errorf("%s: %s cita il nome vecchio", l, k)
			}
		}
	}
}

func TestLanguageChoice(t *testing.T) {
	setup(t)
	langSetting.Store("")
	defer func(s string) { sysLocale = s }(sysLocale)
	for loc, want := range map[string]string{"it_IT.UTF-8": "it", "fr-CA": "fr", "pt_BR": "pt", "es": "es", "de_DE": "en", "": "en"} {
		if sysLocale = loc; curLang() != want {
			t.Errorf("%q: %s", loc, curLang())
		}
	}
}

// L'aggiornamento portatile tiene il nome che il programma ha qui e, se fallisce, rimette tutto com'era.
func TestSwapFiles(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(src, "UniversalPing.exe"), []byte("nuovo"), 0o755)
	os.WriteFile(filepath.Join(dst, "WolmutiPing.exe"), []byte("vecchio"), 0o755)
	if err := swapFiles(src, dst, "UniversalPing.exe", "WolmutiPing.exe"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "WolmutiPing.exe")); string(b) != "nuovo" {
		t.Fatal(string(b))
	}
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dst, "a.txt"), []byte("prima"), 0o644)
	os.Symlink(filepath.Join(src, "manca"), filepath.Join(src, "z.txt")) // la copia di questo fallisce
	if swapFiles(src, dst, "UniversalPing.exe", "WolmutiPing.exe") == nil {
		t.Fatal("doveva fallire")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "prima" {
		t.Fatal("versione precedente non ripristinata")
	}
}

func TestWipe(t *testing.T) {
	m := setup(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	m.upsert(tgt("127.0.0.1"), true)
	m.shutdown()
	os.WriteFile(filepath.Join(dataDir, "altro.txt"), nil, 0o600)
	wipeData()
	es, _ := os.ReadDir(dataDir)
	if len(es) != 1 || es[0].Name() != "altro.txt" {
		t.Fatal(es)
	}
}

// Le copie aggiornate dalle versioni con il nome vecchio prendono quello nuovo.
func TestNewPath(t *testing.T) {
	for _, c := range []struct {
		exe      string
		portable bool
		to       string
	}{
		{"/x/universal-ping", true, "/x/wolmuti-ping"}, {"/x/UniversalPing.exe", true, "/x/WolmutiPing.exe"}, {"/x/wolmuti-ping", true, ""}, {"/usr/bin/universal-ping", false, ""}, {"/x/altro", true, ""},
		{"/A/Universal Ping.app/Contents/MacOS/wolmuti-ping", false, "/A/Wolmuti Ping.app"}, {"/A/Wolmuti Ping.app/Contents/MacOS/wolmuti-ping", false, ""}, {"/A/AppTranslocation/1/Universal Ping.app/Contents/MacOS/wolmuti-ping", false, ""},
	} {
		if runtime.GOOS == "windows" && strings.Contains(c.exe, ".app/") {
			continue // le app per Mac si riconoscono solo dai percorsi con la barra /
		}
		if _, to := newPath(filepath.FromSlash(c.exe), c.portable); filepath.ToSlash(to) != c.to {
			t.Errorf("%s: %q invece di %q", c.exe, to, c.to)
		}
	}
}
