package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"path"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ImportRow è una riga letta da un file o dal riquadro "Aggiungi indirizzi".
type ImportRow struct {
	Host       string `json:"host"`
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	Port       int    `json:"port"`
	IntervalMs int    `json:"intervalMs"` // 0 = quello scelto nella finestra
	Line       int    `json:"line"`
	Error      string `json:"error,omitempty"`
}

const maxImport = 5000

func parseImport(name string, data []byte) ([]ImportRow, error) {
	var rows [][]string
	var err error
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		rows, err = readXLSX(data)
	} else if bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0")) {
		err = errors.New(T("i_xls"))
	} else {
		rows, err = readText(data)
	}
	if err != nil {
		return nil, err
	}
	out := tableRows(rows)
	if len(out) == 0 {
		return nil, errors.New(T("i_none"))
	}
	return out, nil
}

func decodeText(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xfe}), bytes.HasPrefix(b, []byte{0xfe, 0xff}):
		le := b[0] == 0xff
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			if le {
				u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			} else {
				u[i] = uint16(b[2*i+1]) | uint16(b[2*i])<<8
			}
		}
		return string(utf16.Decode(u)), true
	case bytes.IndexByte(b, 0) >= 0:
		return "", false
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b), true
	}
	r := make([]rune, len(b)) // CSV salvato da Excel in codifica Windows
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r), true
}

func readText(b []byte) ([][]string, error) {
	s, ok := decodeText(b)
	if !ok {
		return nil, errors.New(T("i_type"))
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var sep rune
	best := 0
	for _, c := range ";\t," {
		if n := strings.Count(s, string(c)); n > best {
			best, sep = n, c
		}
	}
	if sep != 0 {
		c := csv.NewReader(strings.NewReader(s))
		c.Comma, c.FieldsPerRecord, c.LazyQuotes, c.TrimLeadingSpace = sep, -1, true, true
		var out [][]string
		for {
			r, err := c.Read()
			if err == io.EOF {
				return out, nil
			}
			if err != nil {
				return nil, errors.New(T("i_csv", "e", err))
			}
			if l, _ := c.FieldPos(0); l > 0 { // conserva i numeri di riga anche con righe vuote
				for len(out) < l-1 {
					out = append(out, nil)
				}
			}
			out = append(out, r)
		}
	}
	var out [][]string
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) > 1 && !allAddresses(f) { // "192.168.1.1 Router ufficio"
			f = []string{f[0], strings.Join(f[1:], " ")}
		}
		out = append(out, f)
	}
	return out, nil
}

func looksLikeAddress(s string) bool {
	s = strings.TrimSpace(s)
	if net.ParseIP(s) != nil {
		return true
	}
	if strings.ContainsAny(s, " ,;") || !strings.ContainsAny(s, ".:") {
		return false
	}
	_, err := cleanTarget(Target{Host: s})
	return err == nil
}

func allAddresses(c []string) bool {
	n := 0
	for _, s := range c {
		if strings.TrimSpace(s) == "" {
			continue
		}
		if !looksLikeAddress(s) {
			return false
		}
		n++
	}
	return n > 1
}

var headers = map[string]string{}

func init() {
	for k, v := range map[string]string{
		"host":     "indirizzo ip host address hostname dominio domain server indirizzoip adresse adresseip nomdhte domaine endereo endereco endereoip enderecoip domnio dominios direccin direccion direccinip direccionip servidor serveur site sitio ipaddress sito url",
		"name":     "nome etichetta name label descrizione description dispositivo device nom tiquette etiquette appareil etiqueta nombre equipo",
		"port":     "porta port portatcp tcpport puerto puertotcp porttcp",
		"interval": "ogni intervallo interval secondi seconds ognisecondi everyseconds intervallosecondi intervalseconds toutesles intervalle secondes toutesleseconds touteslessecondes acada acadasegundos intervalo segundos cada cadasegundos",
	} {
		for _, w := range strings.Fields(v) {
			headers[w] = k
		}
	}
}

func headerKey(s string) string {
	return headers[strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r
		}
		return -1
	}, strings.ToLower(s))]
}

func tableRows(rows [][]string) []ImportRow {
	var out []ImportRow
	var cols map[string]int
	for i, r := range rows {
		full := false
		for _, c := range r {
			full = full || strings.TrimSpace(c) != ""
		}
		if !full || strings.HasPrefix(strings.TrimSpace(r[0]), "#") {
			continue
		}
		if len(out) == 0 && cols == nil {
			h := map[string]int{}
			for j, c := range r {
				if k := headerKey(c); k != "" {
					if _, dup := h[k]; !dup {
						h[k] = j
					}
				}
			}
			if _, ok := h["host"]; ok {
				cols = h
				continue
			}
			cols = map[string]int{}
		}
		if _, ok := cols["host"]; !ok && allAddresses(r) {
			for _, c := range r {
				if c = strings.TrimSpace(c); c != "" {
					out = append(out, makeRow(c, "", "", "", i+1))
				}
			}
			continue
		}
		get := func(k string) string {
			if j, ok := cols[k]; ok && j < len(r) {
				return strings.TrimSpace(r[j])
			}
			return ""
		}
		host, name := get("host"), get("name")
		if _, ok := cols["host"]; !ok {
			at := -1
			for j, c := range r {
				if looksLikeAddress(c) {
					at = j
					break
				}
			}
			if at < 0 {
				for j, c := range r {
					if strings.TrimSpace(c) != "" {
						at = j
						break
					}
				}
			}
			host = strings.TrimSpace(r[at])
			for j, c := range r {
				if j != at && strings.TrimSpace(c) != "" {
					name = strings.TrimSpace(c)
					break
				}
			}
		}
		out = append(out, makeRow(host, name, get("port"), get("interval"), i+1))
		if len(out) >= maxImport {
			break
		}
	}
	return out
}

func makeRow(host, name, port, interval string, line int) ImportRow {
	t := Target{Host: host, Name: strings.TrimPrefix(name, "'")}
	if port != "" {
		p, err := strconv.Atoi(strings.TrimSuffix(port, ".0"))
		if err != nil || p < 1 || p > 65535 {
			return ImportRow{Host: host, Name: name, Line: line, Error: T("i_port", "v", port)}
		}
		t.Mode, t.Port = "tcp", p
	}
	ms := 0
	if interval != "" {
		v, err := strconv.ParseFloat(strings.Replace(strings.TrimSuffix(strings.TrimSpace(interval), "s"), ",", ".", 1), 64)
		if err != nil || v < 0.2 || v > 3600 {
			return ImportRow{Host: host, Name: name, Line: line, Error: T("i_interval", "v", interval)}
		}
		ms = int(v * 1000)
	}
	if host == "" {
		return ImportRow{Name: name, Line: line, Error: T("i_missing")}
	}
	c, err := cleanTarget(t)
	if err != nil {
		return ImportRow{Host: host, Name: name, Line: line, Error: T("i_addr")}
	}
	return ImportRow{Host: c.Host, Name: c.Name, Mode: c.Mode, Port: c.Port, IntervalMs: ms, Line: line}
}

/* ---------- Excel .xlsx: primo foglio, solo testo e numeri ---------- */

func readXLSX(b []byte) ([][]string, error) {
	bad := errors.New(T("i_xlsx"))
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, bad
	}
	load := func(name string, v any) error {
		f, err := z.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		return xml.NewDecoder(io.LimitReader(f, 64<<20)).Decode(v)
	}
	var wb struct {
		Sheets []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rel struct {
		R []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if load("xl/workbook.xml", &wb) != nil || load("xl/_rels/workbook.xml.rels", &rel) != nil || len(wb.Sheets) == 0 {
		return nil, bad
	}
	sheet := ""
	for _, r := range rel.R {
		if r.ID == wb.Sheets[0].ID {
			if sheet = strings.TrimPrefix(r.Target, "/"); !strings.HasPrefix(r.Target, "/") {
				sheet = path.Join("xl", r.Target)
			}
		}
	}
	type rich struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	}
	text := func(x rich) string {
		s := x.T
		for _, r := range x.R {
			s += r.T
		}
		return s
	}
	var ss struct {
		SI []rich `xml:"si"`
	}
	load("xl/sharedStrings.xml", &ss) // facoltativo
	var sh struct {
		Rows []struct {
			N int `xml:"r,attr"`
			C []struct {
				Ref string `xml:"r,attr"`
				T   string `xml:"t,attr"`
				V   string `xml:"v"`
				IS  rich   `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if load(sheet, &sh) != nil {
		return nil, bad
	}
	var out [][]string
	for _, r := range sh.Rows {
		for r.N > 0 && r.N <= 1<<20 && len(out) < r.N-1 {
			out = append(out, nil)
		}
		var row []string
		for _, c := range r.C {
			v := c.V
			switch c.T {
			case "s":
				i, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil || i < 0 || i >= len(ss.SI) {
					return nil, bad
				}
				v = text(ss.SI[i])
			case "inlineStr":
				v = text(c.IS)
			}
			col := 0
			for _, l := range c.Ref {
				if l < 'A' || l > 'Z' {
					break
				}
				col = col*26 + int(l-'A') + 1
			}
			if col > 200 {
				continue
			}
			for col > 0 && len(row) < col-1 {
				row = append(row, "")
			}
			row = append(row, v)
		}
		out = append(out, row)
	}
	return out, nil
}

/* ---------- aggiunta e rimozione in blocco ---------- */

func key(t *Target) string {
	k := strings.ToLower(t.Host)
	if t.Mode == "tcp" {
		k += ":" + strconv.Itoa(t.Port)
	}
	return k
}

// addMany aggiunge le righe valide saltando gli indirizzi già in elenco.
func (m *Manager) addMany(rows []ImportRow, base Target, start bool) (added, skipped int, first string, err error) {
	var ids []string
	m.mu.Lock()
	have := map[string]bool{}
	for _, it := range m.items {
		have[key(&it.cfg)] = true
	}
	var fresh []*item
	for _, r := range rows {
		if r.Error != "" {
			continue
		}
		t := base
		t.ID, t.Host, t.Name, t.Mode, t.Port = "", r.Host, r.Name, r.Mode, r.Port
		if r.IntervalMs > 0 {
			t.IntervalMs = r.IntervalMs
		}
		t, e := cleanTarget(t)
		if e != nil {
			continue
		}
		if have[key(&t)] {
			skipped++
			continue
		}
		have[key(&t)] = true
		t.ID = newID(6)
		fresh = append(fresh, &item{cfg: t, rt: freshRT()})
		ids = append(ids, t.ID)
	}
	if n := len(m.items) + len(fresh); n > maxTargets {
		m.mu.Unlock()
		return 0, 0, "", errors.New(T("i_many", "m", maxTargets, "n", n))
	}
	m.items = append(m.items, fresh...)
	m.save()
	m.mu.Unlock()
	if start {
		m.many(ids, true)
	}
	if len(ids) > 0 {
		first = ids[0]
	}
	return len(ids), skipped, first, nil
}

func (m *Manager) targetsCSV(w io.Writer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	c.Comma, c.UseCRLF = ';', true
	c.Write(strings.Split(T("csv_addr"), ";"))
	for _, it := range m.items {
		p := ""
		if it.cfg.Mode == "tcp" {
			p = strconv.Itoa(it.cfg.Port)
		}
		s := strconv.FormatFloat(float64(it.cfg.IntervalMs)/1000, 'f', -1, 64)
		s = dec(s)
		c.Write([]string{it.cfg.Host, csvSafe(it.cfg.Name), p, s})
	}
	c.Flush()
}
