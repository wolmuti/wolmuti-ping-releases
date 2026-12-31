package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"time"
)

// I testi stanno solo in web/lang/<lingua>.json, uguali per finestra, avvisi, email e resoconti.
// Una lingua nuova: aggiungerla qui, in web/lang, in legal, in tools/manuale e nell'installer. I test controllano che non manchi nulla.
var langs = []string{"it", "en", "fr", "pt", "es"}

var texts = func() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, l := range langs {
		b, err := webFS.ReadFile("web/lang/" + l + ".json")
		m := map[string]string{}
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		if err != nil {
			panic(err)
		}
		out[l] = m
	}
	return out
}()

var langSetting atomic.Value // "" = quella del computer
var sysLocale = "en_US"      // es. it_IT, letto all'avvio

func curLang() string {
	if v, _ := langSetting.Load().(string); texts[v] != nil {
		return v
	}
	l, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(sysLocale), "-", "_"), "_")
	if l, _, _ = strings.Cut(l, "."); texts[l] != nil {
		return l
	}
	return "en"
}

// T restituisce il testo nella lingua scelta; kv sono coppie nome-valore per i segnaposto {nome}.
func T(key string, kv ...any) string {
	s, ok := texts[curLang()][key]
	if !ok {
		return key
	}
	r := make([]string, 0, len(kv))
	for i := 0; i+1 < len(kv); i += 2 {
		r = append(r, fmt.Sprintf("{%v}", kv[i]), fmt.Sprint(kv[i+1]))
	}
	return strings.NewReplacer(r...).Replace(s)
}

// TN sceglie fra singolare (chiave_1) e plurale (chiave_n).
func TN(key string, n int) string {
	if n == 1 {
		return T(key+"_1", "n", n)
	}
	return T(key+"_n", "n", n)
}

// dec: virgola decimale in tutte le lingue tranne l'inglese.
func dec(s string) string {
	if curLang() == "en" {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}

func pctText(part, all int64) string {
	return dec(fmt.Sprintf("%.2f%%", 100*float64(part)/float64(all)))
}

func region() string {
	s := strings.FieldsFunc(sysLocale, func(r rune) bool { return r == '_' || r == '-' || r == '.' || r == '@' })
	for _, p := range s[min(1, len(s)):] {
		if len(p) == 2 {
			return strings.ToUpper(p)
		}
	}
	return ""
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, errTimeout) {
		return T("no_reply")
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return T("e_dns")
	}
	s := err.Error()
	switch {
	case strings.Contains(s, "refused"):
		return T("e_refused")
	case strings.Contains(s, "no route to host"), strings.Contains(s, "unreachable"):
		return T("e_unreach")
	}
	return s
}

func durText(d time.Duration) string {
	s := int64(d.Round(time.Second) / time.Second)
	switch {
	case s >= 86400:
		return fmt.Sprintf("%d %s %d h", s/86400, T("day_short"), s%86400/3600)
	case s >= 3600:
		return fmt.Sprintf("%d h %d min", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	}
	return fmt.Sprintf("%d s", s)
}
