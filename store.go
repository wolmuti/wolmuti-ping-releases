package main

import (
	"bufio"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Target struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Host        string `json:"host"`
	Mode        string `json:"mode"` // icmp | tcp
	Port        int    `json:"port"`
	IntervalMs  int    `json:"intervalMs"`
	TimeoutMs   int    `json:"timeoutMs"`
	Size        int    `json:"size"`
	DurationSec int64  `json:"durationSec"` // 0 = infinito
	MaxCount    int64  `json:"maxCount"`    // 0 = nessun limite
	Threshold   int    `json:"threshold"`
	RepeatMin   int    `json:"repeatMin"`
	Sound       bool   `json:"sound"`
	Screen      bool   `json:"screen"`
	Desktop     bool   `json:"desktop"`
	Email       bool   `json:"email"`
	OnUp        bool   `json:"onUp"`
	LogMode     string `json:"logMode"` // all | lost
}

func (t *Target) label() string {
	if t.Name != "" {
		return t.Name
	}
	return t.Host
}

type savedTarget struct {
	Target
	Running bool  `json:"running"`
	EndsAt  int64 `json:"endsAt"`
	Left    int64 `json:"left"` // ping ancora da inviare quando c'è un limite
}

type SMTP struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Security  string `json:"security"` // starttls | tls | none
	Insecure  bool   `json:"insecure"`
	User      string `json:"user"`
	PassEnc   string `json:"passEnc,omitempty"`
	HasPass   bool   `json:"hasPass"`
	From      string `json:"from"`
	To        string `json:"to"`
	MinGapMin int    `json:"minGapMin"`
}

type Settings struct {
	Lang          string `json:"lang"`
	Theme         string `json:"theme"`
	Sound         string `json:"sound"`
	SoundLoop     bool   `json:"soundLoop"`
	Resume        bool   `json:"resume"`
	Background    bool   `json:"background"`
	Autostart     bool   `json:"autostart"`
	KeepAwake     bool   `json:"keepAwake"`
	RetentionDays int    `json:"retentionDays"`
	InstallStats  bool   `json:"installStats"`
	DailyStats    bool   `json:"dailyStats"`
	SMTP          SMTP   `json:"smtp"`
}

type Config struct {
	Terms       int           `json:"terms"`
	AppVersion  string        `json:"appVersion"` // versione che ha scritto il file: quando cambia se ne fa una copia
	InstallID   string        `json:"installId"`
	SentVersion string        `json:"sentVersion"` // ultima versione per cui è partito il messaggio di installazione
	LastDaily   string        `json:"lastDaily"`
	Settings    Settings      `json:"settings"`
	Targets     []savedTarget `json:"targets"`
}

func defaultConfig() Config {
	return Config{Settings: Settings{Theme: "auto", Sound: "alarm", Resume: true, Background: true, KeepAwake: true, RetentionDays: 90, InstallStats: true,
		SMTP: SMTP{Port: 587, Security: "starttls", MinGapMin: 5}}}
}

func defaultTarget() Target {
	return Target{Mode: "icmp", IntervalMs: 1000, TimeoutMs: 2000, Size: 32, Threshold: 1, Sound: true, Screen: true, Desktop: true, Email: true, OnUp: true, LogMode: "all"}
}

func newID(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

// writeAtomic evita file a metà se il computer si spegne durante il salvataggio.
func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadConfig(path string) (Config, error) {
	c := defaultConfig()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		// Il file rovinato si conserva, per poterlo recuperare.
		os.Rename(path, path+".rovinato-"+time.Now().Format("20060102-150405"))
		return defaultConfig(), err
	}
	return c, nil
}

// wipeData cancella tutto ciò che il programma ha creato, e solo quello.
func wipeData() {
	setAutostart(false)
	id := ""
	if c, err := loadConfig(configPath()); err == nil && c.Settings.DailyStats {
		id = c.InstallID
	}
	if id != "" {
		forgetStats(id)
	}
	names := []string{"log", "suoni", "finestra", "aggiornamento", "eventi.jsonl", "eventi.jsonl.1", "universal-ping.log", "universal-ping.log.1", "istanza.json", "chiave.bin"}
	old, _ := filepath.Glob(configPath() + "*")
	for _, p := range old {
		os.Remove(p)
	}
	for _, n := range names {
		for range 10 { // la finestra può tenere aperti i suoi file ancora per un momento
			if os.RemoveAll(filepath.Join(dataDir, n)) == nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	if !portable {
		os.Remove(dataDir) // riesce solo se è vuota
	}
}

/* ---------- registro tecnico del programma ---------- */

var appLogMu sync.Mutex

func logf(format string, a ...any) {
	appLogMu.Lock()
	defer appLogMu.Unlock()
	if dataDir == "" {
		return
	}
	p := filepath.Join(dataDir, "universal-ping.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), strings.ReplaceAll(fmt.Sprintf(format, a...), "\n", " | "))
}

func appLogTail(max int64) string {
	f, err := os.Open(filepath.Join(dataDir, "universal-ping.log"))
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, _ := f.Stat(); st != nil && st.Size() > max {
		f.Seek(-max, io.SeekEnd)
	}
	b, _ := io.ReadAll(f)
	return strings.ToValidUTF8(string(b), "")
}

/* ---------- log dei ping: un CSV al giorno per indirizzo ---------- */

type pingLogger struct {
	mu    sync.Mutex
	files map[string]*openLog
}
type openLog struct {
	path string
	f    *os.File
	w    *bufio.Writer
}

var reUnsafe = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

func safeName(s string) string {
	s = strings.Trim(reUnsafe.ReplaceAllString(s, "-"), "-. ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

func logDir() string { return filepath.Join(dataDir, "log") }

func targetDir(t *Target) string {
	n := safeName(t.Host)
	if t.Mode == "tcp" {
		n += fmt.Sprintf("-%d", t.Port)
	}
	if t.Name != "" {
		n += "_" + safeName(t.Name)
	}
	return n
}

// csvSafe impedisce che un nome che inizia con = + - @ sia letto da Excel come formula.
func csvSafe(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", ";", ",", `"`, "'").Replace(s)
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}

func fmtMs(v float64) string {
	return dec(fmt.Sprintf("%.2f", v))
}

func (l *pingLogger) write(t *Target, at time.Time, ip string, ms float64, err error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := filepath.Join(logDir(), targetDir(t), at.Format("2006-01-02")+".csv")
	o := l.files[t.ID]
	if o == nil || o.path != p {
		if o != nil {
			o.w.Flush()
			o.f.Close()
			delete(l.files, t.ID)
		}
		if e := os.MkdirAll(filepath.Dir(p), 0o755); e != nil {
			return e
		}
		f, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if e != nil {
			return e
		}
		o = &openLog{p, f, bufio.NewWriter(f)}
		if st, _ := f.Stat(); st != nil && st.Size() == 0 {
			o.w.WriteString("\ufeff" + T("csv_ping") + "\r\n")
		}
		if l.files == nil {
			l.files = map[string]*openLog{}
		}
		l.files[t.ID] = o
	}
	res, val, es := "OK", "", ""
	if err != nil {
		res = T("csv_lost")
		es = csvSafe(errText(err))
	} else {
		val = fmtMs(ms)
	}
	_, e := fmt.Fprintf(o.w, "%s;%s;%s;%s;%s;%s;%s\r\n", at.Format("2006-01-02"), at.Format("15:04:05.000"), csvSafe(t.Host), ip, res, val, es)
	return e
}

func (l *pingLogger) flush() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var err error
	for id, o := range l.files {
		if e := o.w.Flush(); e != nil {
			err = e
			o.f.Close()
			delete(l.files, id) // si riapre al prossimo ping
		}
	}
	return err
}

func (l *pingLogger) close(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if o := l.files[id]; o != nil {
		o.w.Flush()
		o.f.Close()
		delete(l.files, id)
	}
}

type logFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	day  string
}

var reLogDay = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.csv$`)

func listLogs() []logFile {
	out := []logFile{}
	dirs, _ := os.ReadDir(logDir())
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		fs, _ := os.ReadDir(filepath.Join(logDir(), d.Name()))
		for _, f := range fs {
			if i, err := f.Info(); err == nil && reLogDay.MatchString(f.Name()) {
				out = append(out, logFile{d.Name() + "/" + f.Name(), i.Size(), f.Name()})
			}
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].day != out[b].day {
			return out[a].day > out[b].day
		}
		return out[a].Name < out[b].Name
	})
	return out
}

// pruneLogs elimina solo i file AAAA-MM-GG.csv creati dal programma e più vecchi del limite.
func pruneLogs(days int, now time.Time) int {
	if days <= 0 {
		return 0
	}
	lim, n := now.AddDate(0, 0, -days).Format("2006-01-02")+".csv", 0
	for _, f := range listLogs() {
		if f.day < lim && os.Remove(filepath.Join(logDir(), filepath.FromSlash(f.Name))) == nil {
			n++
			os.Remove(filepath.Join(logDir(), filepath.Dir(filepath.FromSlash(f.Name)))) // riesce solo se è vuota
		}
	}
	return n
}

/* ---------- eventi ---------- */

type Event struct {
	T    int64  `json:"t"`
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Type string `json:"type"`
	Text string `json:"text"`
}

func eventsPath() string { return filepath.Join(dataDir, "eventi.jsonl") }

func appendEvent(e Event) {
	if st, err := os.Stat(eventsPath()); err == nil && st.Size() > 5<<20 {
		os.Rename(eventsPath(), eventsPath()+".1")
	}
	f, err := os.OpenFile(eventsPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		logf("eventi: %v", err)
		return
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	f.Write(append(b, '\n'))
}

func readEvents() []Event {
	var out []Event
	for _, p := range []string{eventsPath() + ".1", eventsPath()} {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var e Event
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.T > 0 {
				out = append(out, e)
			}
		}
		f.Close()
	}
	return out
}

func writeEventsCSV(w io.Writer) {
	io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	c.Comma, c.UseCRLF = ';', true
	c.Write(strings.Split(T("csv_events"), ";"))
	for _, e := range readEvents() {
		t := time.UnixMilli(e.T)
		c.Write([]string{t.Format("2006-01-02"), t.Format("15:04:05"), csvSafe(e.Name), csvSafe(e.Host), e.Type, csvSafe(e.Text)})
	}
	c.Flush()
}
