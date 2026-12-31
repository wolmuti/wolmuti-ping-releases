package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sync"
)

const rate = 22050

type note struct{ hz, at, len, vol float64 }

// I suoni sono generati dal programma: nessun file audio di terzi.
var tunes = map[string][]note{
	"alarm": {{880, 0, .22, .8}, {660, .25, .22, .8}, {880, .5, .22, .8}, {660, .75, .22, .8}, {880, 1.2, .22, .8}, {660, 1.45, .22, .8}, {880, 1.7, .22, .8}, {660, 1.95, .22, .8}},
	"bell":  {{1319, 0, 1.2, .6}, {2637, 0, .6, .25}, {1319, .7, 1.4, .6}, {2637, .7, .7, .25}},
	"sonar": {{520, 0, 1.5, .8}, {1040, 0, .5, .15}},
	"up":    {{660, 0, .25, .45}, {990, .18, .5, .45}},
}

func wav(kind string) []byte {
	ns, ok := tunes[kind]
	if !ok {
		ns = tunes["alarm"]
	}
	end := 0.0
	for _, n := range ns {
		end = max(end, n.at+n.len)
	}
	s := make([]float64, int((end+.05)*rate))
	for _, n := range ns {
		for i := range int(n.len * rate) {
			t := float64(i) / rate
			env := math.Min(1, t/.008) * math.Exp(-3*t/n.len) * math.Min(1, (n.len-t)/.02)
			if j := int(n.at*rate) + i; j < len(s) {
				s[j] += n.vol * env * (math.Sin(2*math.Pi*n.hz*t) + .25*math.Sin(4*math.Pi*n.hz*t)) / 1.25
			}
		}
	}
	var b bytes.Buffer
	size := uint32(len(s) * 2)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, 36+size)
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, []uint32{16, 1 | 1<<16, rate, rate * 2, 2 | 16<<16})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, size)
	for _, v := range s {
		binary.Write(&b, binary.LittleEndian, int16(math.Max(-1, math.Min(1, v))*32000))
	}
	return b.Bytes()
}

var playing sync.Mutex

// playSound suona dal programma; se il sistema non ha un lettore audio lo fa la finestra.
func playSound(h *hub, kind string) {
	if !playing.TryLock() {
		return // sta già suonando
	}
	defer playing.Unlock()
	p := filepath.Join(dataDir, "suoni", kind+".wav")
	b := wav(kind)
	if st, err := os.Stat(p); err != nil || st.Size() != int64(len(b)) {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := writeAtomic(p, b); err != nil {
			h.send("sound", kind)
			return
		}
	}
	if playFile(p) != nil {
		h.send("sound", kind)
	}
}
