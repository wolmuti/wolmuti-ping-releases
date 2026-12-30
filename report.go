package main

import (
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"
)

var reportT = template.Must(template.New("r").Parse(`<!DOCTYPE html><html lang="{{.Lang}}"><meta charset="utf-8"><title>{{.Title}}, {{.Name}}</title>
<link rel="stylesheet" href="/style.css"><style>body{background:#fff;color:#0B1F3A;max-width:860px;height:auto;margin:30px auto;padding:0 20px}header{display:flex;gap:14px;align-items:center;border-bottom:2px solid #0B1F3A;padding-bottom:14px}header img{width:48px}h2{margin:28px 0 8px}.k{display:grid;grid-template-columns:repeat(4,1fr);gap:14px;margin:20px 0}.k b{display:block;font:800 21px Montserrat,sans-serif}.k span,small,footer{color:#4F5B70}svg{width:100%;height:auto}td{white-space:normal}footer{margin-top:30px;font-size:13px}</style>
<header><img src="/img/wolmuti-simbolo-chiaro.png" alt="wolmuti"><div><h1>{{.Title}}: <b>{{.Name}}</b></h1><small>{{.Host}}, {{.From}} – {{.To}}</small></div></header>
<div class="k">{{range .K}}<div><b>{{index . 1}}</b><span>{{index . 0}}</span></div>{{end}}</div>
<h2>{{.ChartT}}</h2><svg viewBox="0 0 800 170" role="img" aria-label="{{.ChartT}}"><line x1="0" x2="800" y1="150" y2="150" stroke="#DCE3EC"/>{{range .Lost}}<line x1="{{.}}" x2="{{.}}" y1="10" y2="150" stroke="#A32A15" stroke-width="2"/>{{end}}{{range .Lines}}<polyline points="{{.}}" fill="none" stroke="#1C74BD" stroke-width="2" stroke-linejoin="round"/>{{end}}<text x="0" y="12" font-size="12" fill="#4F5B70">{{.Top}}</text><text x="0" y="166" font-size="12" fill="#4F5B70">{{.T0}}</text><text x="800" y="166" text-anchor="end" font-size="12" fill="#4F5B70">{{.T1}}</text></svg>
<h2>{{.EvT}}</h2><table>{{range .Ev}}<tr><td>{{index . 0}}</td><td>{{index . 1}}</td><td>{{index . 2}}</td></tr>{{else}}<tr><td>–</td></tr>{{end}}</table>
<footer>Wolmuti Ping {{.Ver}} BETA, wolmuti.com. {{.Note}}</footer></html>`))

func (a *App) report(w http.ResponseWriter, r *http.Request) (any, error) {
	a.m.mu.Lock()
	defer a.m.mu.Unlock()
	it := a.m.find(r.URL.Query().Get("id"))
	if it == nil {
		return nil, errNotFound
	}
	rt := it.rt
	ms := func(v float64) string {
		if v < 0 {
			return "–"
		}
		return dec(fmt.Sprintf("%.1f ms", v))
	}
	end := time.Now()
	if !rt.Running && rt.StoppedAt > 0 {
		end = time.UnixMilli(rt.StoppedAt)
	}
	from := "–"
	var down time.Duration
	outages := 0
	var ev [][3]string
	name := func(k string) string { return T("ev_" + k) }
	if rt.StartedAt > 0 {
		from = when(time.UnixMilli(rt.StartedAt))
		for _, e := range a.m.events {
			if e.ID == it.cfg.ID && e.T >= rt.StartedAt-1000 {
				ev = append(ev, [3]string{when(time.UnixMilli(e.T)), name(e.Type), e.Text})
				if e.Type == "down" {
					outages++
				}
			}
		}
	}
	if rt.DownSince > 0 {
		down = time.Since(time.UnixMilli(rt.DownSince))
	}
	loss := "–"
	if rt.Sent > 0 {
		loss = pctText(rt.Lost, rt.Sent)
	}
	k := [][2]string{{T("r_sent"), fmt.Sprint(rt.Sent)}, {T("r_lost"), fmt.Sprintf("%d (%s)", rt.Lost, loss)}, {T("r_out"), fmt.Sprint(outages)}, {T("avg"), ms(rt.Avg)}, {T("min"), ms(rt.Min)}, {T("max"), ms(rt.Max)}, {T("jitter"), ms(rt.Jitter)}}
	if down > 0 {
		k = append(k, [2]string{T("st_down"), T("since_for", "d", durText(down))})
	}
	top := 1.0
	for _, s := range it.samples {
		top = max(top, s[1])
	}
	var lines, lost []string
	var cur strings.Builder
	n := float64(max(1, len(it.samples)-1))
	for i, s := range it.samples {
		x := float64(i) / n * 800
		if s[1] < 0 {
			lost = append(lost, fmt.Sprintf("%.1f", x))
			if cur.Len() > 0 {
				lines = append(lines, cur.String())
				cur.Reset()
			}
			continue
		}
		fmt.Fprintf(&cur, "%.1f,%.1f ", x, 150-s[1]/top*130)
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	t0, t1 := "", ""
	if l := len(it.samples); l > 0 {
		t0, t1 = time.UnixMilli(int64(it.samples[0][0])).Format("15:04:05"), time.UnixMilli(int64(it.samples[l-1][0])).Format("15:04:05")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return nil, reportT.Execute(w, map[string]any{"Lang": curLang(), "Title": T("r_title"), "Name": it.cfg.label(), "Host": hostText(&it.cfg), "From": from, "To": when(end), "K": k,
		"ChartT": T("r_last", "n", len(it.samples)), "Lines": lines, "Lost": lost, "Top": T("r_max", "m", ms(top)), "T0": t0, "T1": t1, "EvT": T("r_events"), "Ev": ev, "Ver": version,
		"Note": T("r_note")})
}
