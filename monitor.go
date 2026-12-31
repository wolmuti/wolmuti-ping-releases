package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxSamples = 600
	maxTargets = 200
)

// RT è lo stato in diretta di un indirizzo.
type RT struct {
	Running   bool    `json:"running"`
	Status    string  `json:"status"` // idle wait up warn down done
	IP        string  `json:"ip"`
	Error     string  `json:"error"`
	Last      float64 `json:"last"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	Avg       float64 `json:"avg"`
	Jitter    float64 `json:"jitter"`
	Sent      int64   `json:"sent"`
	Lost      int64   `json:"lost"`
	StartedAt int64   `json:"startedAt"`
	StoppedAt int64   `json:"stoppedAt"`
	EndsAt    int64   `json:"endsAt"`
	DownSince int64   `json:"downSince"`

	sum, jsum  float64
	recv, jn   int64
	prev       float64
	fails      int
	firstFail  int64
	session    int64 // ping inviati da questo avvio, per il limite di ping
	limit      int64
	lastRemind time.Time
}

type Alarm struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Host  string `json:"host"`
	Since int64  `json:"since"`
	Up    bool   `json:"up"`
	sound bool
}

type item struct {
	saved   *savedTarget // era attivo alla chiusura e aspetta di ripartire (per esempio finché non si accettano le nuove condizioni)
	cfg     Target
	rt      RT
	samples [][2]float64
	fresh   [][2]float64
	cancel  context.CancelFunc
	gen     int
}

type Manager struct {
	mu      sync.Mutex
	cfg     Config
	path    string
	items   []*item
	alarms  []*Alarm
	events  []Event
	snooze  time.Time
	grace   time.Time // dopo una sospensione del computer: i ping persi non fanno scattare allarmi
	dirty   bool
	hub     *hub
	log     pingLogger
	mail    *mailer
	logFail bool
	probe   func(context.Context, *Target, net.IP) (float64, error)
	play    func(kind string)
	desktop func(title, text string)
	window  func()
}

func newManager(cfg Config, path string, h *hub) *Manager {
	m := &Manager{cfg: cfg, path: path, hub: h, probe: probe, play: func(string) {}, desktop: func(string, string) {}, window: func() {}}
	m.mail = newMailer(m)
	for _, s := range cfg.Targets {
		it := &item{cfg: s.Target}
		it.rt = freshRT()
		if s.Running {
			it.saved = &s
		}
		m.items = append(m.items, it)
	}
	ev := readEvents()
	for i := len(ev) - 1; i >= 0 && len(m.events) < 500; i-- {
		m.events = append(m.events, ev[i])
	}
	return m
}

func freshRT() RT {
	return RT{Status: "idle", Last: -1, Min: -1, Max: -1, Avg: -1, Jitter: -1, prev: -1}
}

// save va chiamata con il lucchetto preso.
func (m *Manager) save() {
	m.cfg.Targets = nil
	for _, it := range m.items {
		s := savedTarget{Target: it.cfg, Running: it.rt.Running, EndsAt: it.rt.EndsAt}
		if it.saved != nil {
			s.Running, s.EndsAt, s.Left = true, it.saved.EndsAt, it.saved.Left
		} else if it.rt.limit > 0 {
			s.Left = it.rt.limit - it.rt.session
		}
		m.cfg.Targets = append(m.cfg.Targets, s)
	}
	b, _ := json.MarshalIndent(m.cfg, "", " ")
	if err := writeAtomic(m.path, b); err != nil {
		logf("salvataggio impostazioni: %v", err)
	}
}

func (m *Manager) resume() {
	m.mu.Lock()
	var saved []savedTarget
	for _, it := range m.items {
		if it.saved != nil {
			saved = append(saved, *it.saved)
			it.saved = nil
		}
	}
	on := m.cfg.Settings.Resume
	m.mu.Unlock()
	now := time.Now().UnixMilli()
	for _, s := range saved {
		if !on || !s.Running || (s.DurationSec > 0 && s.EndsAt <= now) || (s.MaxCount > 0 && s.Left <= 0) {
			continue
		}
		m.start(s.ID, s.EndsAt, s.Left)
	}
}

func (m *Manager) find(id string) *item {
	for _, it := range m.items {
		if it.cfg.ID == id {
			return it
		}
	}
	return nil
}

var errNotFound = errors.New("not found")

// start avvia i ping. endsAt e left servono solo a riprendere dopo un riavvio.
func (m *Manager) start(id string, endsAt, left int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	it := m.find(id)
	if it == nil {
		return errNotFound
	}
	it.saved = nil
	if it.rt.Running {
		return nil
	}
	now := time.Now()
	it.rt = freshRT()
	it.samples, it.fresh = nil, nil
	it.rt.Running, it.rt.Status, it.rt.StartedAt = true, "wait", now.UnixMilli()
	if it.cfg.DurationSec > 0 {
		it.rt.EndsAt = endsAt
		if endsAt == 0 {
			it.rt.EndsAt = now.UnixMilli() + it.cfg.DurationSec*1000
		}
	}
	it.rt.limit = it.cfg.MaxCount
	if left > 0 {
		it.rt.limit = left
	}
	ctx, cancel := context.WithCancel(context.Background())
	it.cancel = cancel
	it.gen++
	d := T("no_limit")
	if it.rt.EndsAt > 0 {
		d = T("for_d", "d", durText(time.Duration(it.rt.EndsAt-now.UnixMilli())*time.Millisecond))
	} else if it.rt.limit > 0 {
		d = fmt.Sprintf("%d ping", it.rt.limit)
	}
	m.event(it, "start", d)
	m.save()
	go m.loop(ctx, it, it.gen, it.cfg)
	return nil
}

func (m *Manager) stop(id, typ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	it := m.find(id)
	if it == nil {
		return errNotFound
	}
	m.stopLocked(it, typ)
	return nil
}

func (m *Manager) stopLocked(it *item, typ string) {
	if !it.rt.Running {
		return
	}
	it.cancel()
	it.rt.Running = false
	it.rt.StoppedAt = time.Now().UnixMilli()
	it.rt.DownSince = 0
	it.rt.Status = map[string]string{"stop": "idle", "done": "done"}[typ]
	m.dropAlarm(it.cfg.ID)
	m.event(it, typ, summary(&it.rt))
	m.log.close(it.cfg.ID)
	m.save()
}

func summary(r *RT) string {
	if r.Sent == 0 {
		return ""
	}
	s := T("sum", "s", r.Sent, "l", r.Lost, "p", pctText(r.Lost, r.Sent))
	if r.recv > 0 {
		s += T("sum_avg", "m", dec(fmt.Sprintf("%.1f ms", r.Avg)))
	}
	return s
}

// event va chiamata con il lucchetto preso.
func (m *Manager) event(it *item, typ, text string) {
	e := Event{T: time.Now().UnixMilli(), ID: it.cfg.ID, Name: it.cfg.label(), Host: it.cfg.Host, Type: typ, Text: text}
	m.events = append([]Event{e}, m.events...)
	if len(m.events) > 500 {
		m.events = m.events[:500]
	}
	m.dirty = true
	appendEvent(e)
	m.hub.send("event", e)
}

func (m *Manager) loop(ctx context.Context, it *item, gen int, c Target) {
	var ip net.IP
	var resolved time.Time
	next := time.Now()
	for {
		if ip == nil || time.Since(resolved) > 5*time.Minute {
			n, err := resolve(ctx, c.Host)
			if err == nil {
				ip, resolved = n, time.Now()
			} else if ip == nil {
				if m.result(ctx, it, gen, "", 0, err) || !wait(ctx, &next, c.IntervalMs) {
					return
				}
				continue
			} else {
				resolved = time.Now().Add(-4 * time.Minute) // DNS assente: tiene l'indirizzo noto e riprova tra un minuto
			}
		}
		ms, err := m.probe(ctx, &c, ip)
		if err != nil && net.ParseIP(c.Host) == nil && time.Since(resolved) > 30*time.Second {
			resolved = time.Time{} // il nome può aver cambiato indirizzo
		}
		if m.result(ctx, it, gen, ip.String(), ms, err) || !wait(ctx, &next, c.IntervalMs) {
			return
		}
	}
}

func wait(ctx context.Context, next *time.Time, every int) bool {
	*next = next.Add(time.Duration(every) * time.Millisecond)
	if now := time.Now(); next.Before(now) {
		*next = now
		if every > 200 { // dopo un'attesa lunga lascia comunque respiro alla rete
			*next = now.Add(100 * time.Millisecond)
		}
	}
	t := time.NewTimer(time.Until(*next))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// result registra un ping; restituisce true quando il controllo è finito.
func (m *Manager) result(ctx context.Context, it *item, gen int, ip string, ms float64, err error) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil || it.gen != gen || !it.rt.Running {
		return true
	}
	now := time.Now()
	r := &it.rt
	c := &it.cfg
	if err != nil && now.Before(m.grace) {
		return false // il computer si è appena risvegliato: la rete non è ancora pronta
	}
	r.Sent++
	r.session++
	if ip != "" {
		r.IP = ip
	}
	val := ms
	if err != nil {
		val = -1
		r.Lost++
		r.Last = -1
		r.Error = errText(err)
		r.fails++
		if r.fails == 1 {
			r.firstFail = now.UnixMilli()
		}
		switch {
		case r.DownSince > 0:
			if c.RepeatMin > 0 && now.Sub(r.lastRemind) >= time.Duration(c.RepeatMin)*time.Minute {
				r.lastRemind = now
				m.alert(it, now, true)
			}
		case r.fails >= c.Threshold:
			r.DownSince, r.Status, r.lastRemind = r.firstFail, "down", now
			m.event(it, "down", r.Error)
			m.alert(it, now, false)
		default:
			r.Status = "warn"
		}
	} else {
		r.recv++
		r.sum += ms
		r.Avg = r.sum / float64(r.recv)
		if r.Min < 0 || ms < r.Min {
			r.Min = ms
		}
		if ms > r.Max {
			r.Max = ms
		}
		if r.prev >= 0 {
			d := ms - r.prev
			if d < 0 {
				d = -d
			}
			r.jsum += d
			r.jn++
			r.Jitter = r.jsum / float64(r.jn)
		}
		r.prev, r.Last, r.Error, r.fails, r.Status = ms, ms, "", 0, "up"
		if r.DownSince > 0 {
			d := time.Duration(now.UnixMilli()-r.DownSince) * time.Millisecond
			r.DownSince = 0
			m.event(it, "up", T("after_d", "d", durText(d)))
			m.recovered(it, now, d)
		}
	}
	s := [2]float64{float64(now.UnixMilli()), val}
	it.samples = append(it.samples, s)
	if len(it.samples) > maxSamples {
		it.samples = append([][2]float64(nil), it.samples[len(it.samples)-maxSamples:]...)
	}
	it.fresh = append(it.fresh, s)
	m.dirty = true
	if c.LogMode == "all" || err != nil {
		m.logResult(m.log.write(c, now, ip, ms, err))
	}
	if (r.EndsAt > 0 && now.UnixMilli() >= r.EndsAt) || (r.limit > 0 && r.session >= r.limit) {
		m.stopLocked(it, "done")
		if c.Desktop {
			go m.desktop(appName, c.label()+": "+T("check_done", "s", summary(r)))
		}
		return true
	}
	return false
}

// logResult avvisa una sola volta se il disco non accetta i log.
func (m *Manager) logResult(err error) {
	if err == nil {
		return
	}
	if !m.logFail {
		m.logFail = true
		logf("scrittura log: %v", err)
		m.hub.send("toast", T("log_ko", "e", err))
	}
}

/* ---------- avvisi ---------- */

func (m *Manager) alert(it *item, now time.Time, repeat bool) {
	c := &it.cfg
	muted := now.Before(m.snooze)
	name := c.label()
	if !muted && (c.Sound || c.Screen) {
		if a := m.alarm(c.ID); a != nil {
			a.Up, a.Since, a.sound = false, it.rt.DownSince, c.Sound
		} else if c.Screen {
			m.alarms = append(m.alarms, &Alarm{ID: c.ID, Name: name, Host: c.Host, Since: it.rt.DownSince, sound: c.Sound})
		}
		if c.Sound {
			go m.play(m.cfg.Settings.Sound)
		}
		if c.Screen {
			m.hub.send("alarms", m.alarms)
			go m.window()
		}
	}
	title := T("n_down", "n", name)
	text := c.Host + ", " + it.rt.Error
	if repeat {
		text = c.Host + ", " + T("down_for", "d", durText(now.Sub(time.UnixMilli(it.rt.DownSince))))
	}
	if c.Desktop && !muted {
		go m.desktop(title, text)
	}
	if c.Email {
		m.mail.down(c, it.rt.DownSince, it.rt.Error, now, repeat)
	}
}

func (m *Manager) recovered(it *item, now time.Time, d time.Duration) {
	c := &it.cfg
	if a := m.alarm(c.ID); a != nil {
		if a.Up = true; !c.OnUp {
			m.dropAlarm(c.ID)
		}
		m.hub.send("alarms", m.alarms)
	}
	if !c.OnUp {
		return
	}
	if !now.Before(m.snooze) {
		if c.Sound {
			go m.play("up")
		}
		if c.Desktop {
			go m.desktop(T("n_up", "n", c.label()), c.Host+", "+T("was_down", "d", durText(d)))
		}
	}
	if c.Email {
		m.mail.up(c, now, d)
	}
}

func (m *Manager) alarm(id string) *Alarm {
	for _, a := range m.alarms {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (m *Manager) dropAlarm(id string) {
	for i, a := range m.alarms {
		if a.ID == id {
			m.alarms = append(m.alarms[:i:i], m.alarms[i+1:]...)
			m.hub.send("alarms", m.alarmList())
			return
		}
	}
}

func (m *Manager) alarmList() []*Alarm {
	if m.alarms == nil {
		return []*Alarm{}
	}
	return m.alarms
}

func (m *Manager) ack(snoozeMin int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.alarms = nil
	if snoozeMin > 0 {
		m.snooze = time.Now().Add(time.Duration(min(snoozeMin, 1440)) * time.Minute)
	}
	m.hub.send("alarms", m.alarmList())
}

/* ---------- lavori periodici ---------- */

func (m *Manager) background(ctx context.Context) {
	fast := time.NewTicker(500 * time.Millisecond)
	defer fast.Stop()
	last := time.Now()
	n := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-fast.C:
		}
		n++
		// Round(0) toglie l'orologio monotono: così si vede il tempo passato in sospensione.
		now := time.Now()
		if gap := now.Round(0).Sub(last.Round(0)); gap > 15*time.Second {
			m.slept(gap)
		}
		last = now
		m.push()
		if n%6 == 0 {
			if m.soundLoop() {
				go m.play(m.settings().Sound)
			}
		}
		if n%10 == 0 {
			if err := m.log.flush(); err != nil {
				m.mu.Lock()
				m.logResult(err)
				m.mu.Unlock()
			}
			keepAwake(m.settings().KeepAwake && m.running() > 0)
		}
		if n%7200 == 10 { // all'avvio e ogni ora
			if k := pruneLogs(m.settings().RetentionDays, now); k > 0 {
				logf("eliminati %d file di log oltre il limite", k)
			}
			m.mu.Lock()
			m.save()
			m.mu.Unlock()
		}
	}
}

func (m *Manager) slept(gap time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.grace = time.Now().Add(20 * time.Second)
	for _, it := range m.items {
		if it.rt.Running {
			m.event(it, "sleep", T("no_checks", "d", durText(gap)))
		}
	}
}

func (m *Manager) soundLoop() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.cfg.Settings.SoundLoop || time.Now().Before(m.snooze) {
		return false
	}
	for _, a := range m.alarms {
		if a.sound && !a.Up {
			return true
		}
	}
	return false
}

func (m *Manager) push() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.dirty {
		return
	}
	m.dirty = false
	rt, sm := map[string]RT{}, map[string][][2]float64{}
	for _, it := range m.items {
		rt[it.cfg.ID] = it.rt
		if len(it.fresh) > 0 {
			sm[it.cfg.ID] = it.fresh
			it.fresh = nil
		}
	}
	m.hub.send("tick", map[string]any{"rt": rt, "samples": sm})
}

func (m *Manager) settings() Settings { m.mu.Lock(); defer m.mu.Unlock(); return m.cfg.Settings }
func (m *Manager) running() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, it := range m.items {
		if it.rt.Running {
			n++
		}
	}
	return n
}

// shutdown salva tutto lasciando "attivi" i ping, così al prossimo avvio riprendono.
func (m *Manager) shutdown() {
	m.mu.Lock()
	m.save()
	for _, it := range m.items {
		if it.rt.Running {
			it.cancel()
			it.gen++
		}
	}
	ids := make([]string, 0, len(m.items))
	for _, it := range m.items {
		ids = append(ids, it.cfg.ID)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.log.close(id)
	}
	keepAwake(false)
}

/* ---------- indirizzi ---------- */

var reHost = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9._-]{0,251}[A-Za-z0-9_])?\.?$`)

func between[T int | int64](v, lo, hi T) T { return max(lo, min(hi, v)) }

// cleanTarget corregge ciò che si incolla di solito (https://…, host:porta) e controlla i valori.
func cleanTarget(t Target) (Target, error) {
	h := strings.TrimSpace(t.Host)
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	h, _, _ = strings.Cut(h, "/")
	if host, p, err := net.SplitHostPort(h); err == nil && net.ParseIP(h) == nil {
		if n, e := strconv.Atoi(p); e == nil && n > 0 && n < 65536 {
			h, t.Mode, t.Port = host, "tcp", n
		}
	}
	h = strings.Trim(h, "[]")
	if net.ParseIP(h) == nil {
		digits := strings.Trim(h, "0123456789.") == ""
		if !reHost.MatchString(h) || digits || len(h) > 253 {
			return t, errors.New(T("t_bad", "h", h))
		}
	}
	t.Host = h
	t.Name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		return r
	}, t.Name))
	if r := []rune(t.Name); len(r) > 60 {
		t.Name = string(r[:60])
	}
	if t.Mode != "tcp" {
		t.Mode = "icmp"
	} else if t.Port < 1 || t.Port > 65535 {
		return t, errors.New(T("t_port"))
	}
	t.IntervalMs = between(t.IntervalMs, 200, 3600000)
	t.TimeoutMs = between(t.TimeoutMs, 100, 60000)
	t.Size = between(t.Size, 0, 1472)
	t.DurationSec = between(t.DurationSec, 0, 100*365*86400)
	t.MaxCount = between(t.MaxCount, 0, 100000000)
	t.Threshold = between(t.Threshold, 1, 1000)
	t.RepeatMin = between(t.RepeatMin, 0, 1440)
	if t.LogMode != "lost" {
		t.LogMode = "all"
	}
	return t, nil
}

// upsert crea (anche più indirizzi separati da virgola o spazio) o modifica; restituisce l'id del primo.
func (m *Manager) upsert(t Target, start bool) (string, error) {
	hosts := strings.FieldsFunc(t.Host, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t' })
	if len(hosts) == 0 {
		return "", errors.New(T("t_none"))
	}
	if t.ID != "" && len(hosts) > 1 {
		return "", errors.New(T("t_one"))
	}
	var list []Target
	for _, h := range hosts {
		c := t
		c.Host = h
		c, err := cleanTarget(c)
		if err != nil {
			return "", err
		}
		list = append(list, c)
	}
	var ids []string
	m.mu.Lock()
	if t.ID != "" {
		it := m.find(t.ID)
		if it == nil {
			m.mu.Unlock()
			return "", errNotFound
		}
		was := it.rt.Running
		m.stopLocked(it, "stop")
		m.log.close(t.ID)
		it.cfg = list[0]
		start = start || was
		ids = append(ids, t.ID)
	} else {
		if len(m.items)+len(list) > maxTargets {
			m.mu.Unlock()
			return "", errors.New(T("t_max", "m", maxTargets))
		}
		for _, c := range list {
			c.ID = newID(6)
			m.items = append(m.items, &item{cfg: c, rt: freshRT()})
			ids = append(ids, c.ID)
		}
	}
	m.save()
	m.mu.Unlock()
	if start {
		for _, id := range ids {
			m.start(id, 0, 0)
		}
	}
	return ids[0], nil
}

func (m *Manager) remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, it := range m.items {
		if it.cfg.ID == id {
			m.stopLocked(it, "stop")
			m.items = append(m.items[:i:i], m.items[i+1:]...)
			m.save()
			return nil
		}
	}
	return errNotFound
}

func (m *Manager) reset(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	it := m.find(id)
	if it == nil {
		return errNotFound
	}
	o := it.rt
	n := freshRT()
	n.Running, n.Status, n.IP, n.Error, n.StartedAt, n.StoppedAt, n.EndsAt, n.DownSince = o.Running, o.Status, o.IP, o.Error, o.StartedAt, o.StoppedAt, o.EndsAt, o.DownSince
	n.fails, n.firstFail, n.session, n.limit, n.lastRemind = o.fails, o.firstFail, o.session, o.limit, o.lastRemind
	it.rt, it.samples, it.fresh, m.dirty = n, nil, nil, true
	return nil
}

// many avvia o ferma solo gli indirizzi scelti.
func (m *Manager) many(ids []string, start bool) {
	for _, id := range ids {
		if start {
			m.start(id, 0, 0) // un id rimosso nel frattempo si ignora
		} else {
			m.stop(id, "stop")
		}
	}
}

func configPath() string { return filepath.Join(dataDir, "impostazioni.json") }
