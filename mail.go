package main

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type message struct {
	subject, body string
	born          time.Time
	tries         int
	next          time.Time
}

// mailer accoda le email: se la rete manca (il caso tipico quando un ping si perde) riprova finché torna.
type mailer struct {
	m     *Manager
	mu    sync.Mutex
	queue []*message
	last  map[string]time.Time // ultimo allarme inviato per indirizzo
	sent  map[string]bool      // l'assenza in corso è stata segnalata per email
	skip  map[string]int
	wake  chan struct{}
	send  func(SMTP, string, string, string) error
}

func newMailer(m *Manager) *mailer {
	return &mailer{m: m, last: map[string]time.Time{}, sent: map[string]bool{}, skip: map[string]int{}, wake: make(chan struct{}, 1), send: sendMail}
}

func (q *mailer) add(subject, body string) {
	q.queue = append(q.queue, &message{subject: subject, body: body, born: time.Now()})
	if len(q.queue) > 200 {
		q.queue = q.queue[1:]
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func when(t time.Time) string { return t.Format("02/01/2006 15:04:05") }

// down e up vengono chiamate con il lucchetto del Manager preso.
func (q *mailer) down(c *Target, since int64, reason string, now time.Time, repeat bool) {
	s := q.m.cfg.Settings.SMTP
	if s.Host == "" || s.To == "" {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if l, ok := q.last[c.ID]; ok && now.Sub(l) < time.Duration(s.MinGapMin)*time.Minute {
		q.skip[c.ID]++
		return
	}
	q.last[c.ID], q.sent[c.ID] = now, true
	b := T("m_down_b", "n", c.label(), "h", hostText(c), "t", when(time.UnixMilli(since)), "e", reason)
	if repeat {
		b += T("m_down_for", "d", durText(now.Sub(time.UnixMilli(since))))
	}
	if n := q.skip[c.ID]; n > 0 {
		b += TN("m_more", n)
		q.skip[c.ID] = 0
	}
	q.add("[Wolmuti Ping] "+T("m_down_s", "n", c.label()), b)
}

func (q *mailer) up(c *Target, now time.Time, d time.Duration) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.sent[c.ID] {
		return
	}
	delete(q.sent, c.ID)
	q.add("[Wolmuti Ping] "+T("m_up_s", "n", c.label()),
		T("m_up_b", "n", c.label(), "h", hostText(c), "t", when(now), "d", durText(d)))
}

func hostText(c *Target) string {
	if c.Mode == "tcp" {
		return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) + " (TCP)"
	}
	return c.Host
}

func (q *mailer) run() {
	t := time.NewTicker(5 * time.Second)
	for {
		select {
		case <-q.wake:
		case <-t.C:
		}
		q.drain(time.Now())
	}
}

func (q *mailer) drain(now time.Time) {
	for {
		q.mu.Lock()
		if len(q.queue) == 0 || now.Before(q.queue[0].next) {
			q.mu.Unlock()
			return
		}
		msg := q.queue[0]
		q.mu.Unlock()
		s := q.m.settings().SMTP
		if s.Host == "" {
			q.pop(msg)
			continue
		}
		pass, err := unseal(s.PassEnc)
		if err == nil {
			body := msg.body
			if d := time.Since(msg.born); d > 2*time.Minute {
				body += T("m_late", "d", durText(d))
			}
			err = q.send(s, pass, msg.subject, body)
		}
		if err == nil {
			q.pop(msg)
			continue
		}
		msg.tries++
		if msg.tries == 1 {
			logf("email non inviata, riprovo: %v", err)
			q.m.hub.send("toast", T("m_retry", "e", mailErr(err)))
		}
		if time.Since(msg.born) > 24*time.Hour {
			logf("email abbandonata dopo 24 ore: %v", err)
			q.pop(msg)
			continue
		}
		msg.next = now.Add(time.Duration(min(msg.tries*15, 300)) * time.Second)
		return
	}
}

func (q *mailer) pop(msg *message) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.queue) > 0 && q.queue[0] == msg {
		q.queue = q.queue[1:]
	}
}

func recipients(to string) ([]string, error) {
	var out []string
	for _, a := range strings.FieldsFunc(to, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if a = strings.TrimSpace(a); a == "" {
			continue
		}
		p, err := mail.ParseAddress(a)
		if err != nil {
			return nil, errors.New(T("m_bad_addr", "a", a))
		}
		out = append(out, p.Address)
	}
	if len(out) == 0 {
		return nil, errors.New(T("m_no_to"))
	}
	return out, nil
}

func checkSMTP(s SMTP) error {
	if s.Host == "" {
		return nil // configurazione vuota: email disattivate
	}
	if strings.ContainsAny(s.Host, " /\r\n") || s.Port < 1 || s.Port > 65535 {
		return errors.New(T("m_bad_host"))
	}
	if _, err := mail.ParseAddress(s.From); err != nil {
		return errors.New(T("m_bad_from"))
	}
	if s.Security == "none" && s.User != "" {
		return errors.New(T("m_clear"))
	}
	_, err := recipients(s.To)
	return err
}

// loginAuth: alcuni server (es. Microsoft) accettano solo AUTH LOGIN. Usata solo su connessione cifrata.
type loginAuth struct{ user, pass string }

func (a loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errors.New("TLS")
	}
	return "LOGIN", nil, nil
}
func (a loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.Contains(strings.ToLower(string(from)), "user") {
		return []byte(a.user), nil
	}
	return []byte(a.pass), nil
}

func sendMail(s SMTP, pass, subject, body string) error {
	if err := checkSMTP(s); err != nil {
		return err
	}
	from, _ := mail.ParseAddress(s.From)
	to, err := recipients(s.To)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	conf := &tls.Config{ServerName: s.Host, InsecureSkipVerify: s.Insecure, MinVersion: tls.VersionTLS12}
	conn, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	if s.Security == "tls" {
		conn = tls.Client(conn, conf)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	host, _ := os.Hostname()
	if host = safeName(host); host == "" {
		host = "localhost"
	}
	if err = c.Hello(host); err != nil {
		return err
	}
	if s.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New(T("m_nostarttls"))
		}
		if err = c.StartTLS(conf); err != nil {
			return err
		}
	}
	if s.User != "" {
		ok, mech := c.Extension("AUTH")
		if !ok {
			return errors.New(T("m_noauth"))
		}
		var a smtp.Auth = smtp.PlainAuth("", s.User, pass, s.Host)
		if !strings.Contains(" "+strings.ToUpper(mech)+" ", " PLAIN ") {
			a = loginAuth{s.User, pass}
		}
		if err = c.Auth(a); err != nil {
			return err
		}
	}
	if err = c.Mail(from.Address); err != nil {
		return err
	}
	for _, r := range to {
		if err = c.Rcpt(r); err != nil {
			return fmt.Errorf("%s: %w", r, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write(buildMail(from, to, subject, body, host)); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	c.Quit()
	return nil
}

func buildMail(from *mail.Address, to []string, subject, body, host string) []byte {
	if from.Name == "" {
		from = &mail.Address{Name: appName, Address: from.Address}
	}
	body += "\n-- \nWolmuti Ping, wolmuti.com, " + T("m_computer") + ": " + host + "\n"
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@universal-ping>\r\nAuto-Submitted: auto-generated\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n",
		from.String(), strings.Join(to, ", "), mime.BEncoding.Encode("UTF-8", subject), time.Now().Format(time.RFC1123Z), newID(12))
	e := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	for len(e) > 76 {
		b.WriteString(e[:76] + "\r\n")
		e = e[76:]
	}
	b.WriteString(e + "\r\n")
	return b.Bytes()
}

func mailErr(err error) string {
	s := err.Error()
	var ne net.Error
	var ce *tls.CertificateVerificationError
	switch {
	case errors.As(err, &ce), strings.Contains(s, "certificate"):
		return T("m_cert") + " (" + s + ")"
	case strings.HasPrefix(s, "535"), strings.HasPrefix(s, "534"):
		return T("m_auth") + " (" + s + ")"
	case errors.As(err, &ne) && ne.Timeout():
		return T("m_noanswer")
	case strings.Contains(s, "first record does not look like a TLS"):
		return T("m_notls")
	case strings.Contains(s, "EOF"):
		return T("m_closed")
	}
	return errText(err)
}
