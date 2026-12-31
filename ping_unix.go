//go:build !windows

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

var seqN atomic.Uint32

// icmpPing usa un socket ICMP senza privilegi (macOS e la maggior parte dei Linux), poi un socket raw,
// infine il comando ping del sistema.
func icmpPing(ip net.IP, size int, timeout time.Duration) (float64, error) {
	v4 := ip.To4() != nil
	type mode struct {
		net string
		udp bool
	}
	modes := []mode{{"udp4", true}, {"ip4:icmp", false}}
	bind := "0.0.0.0"
	if !v4 {
		modes = []mode{{"udp6", true}, {"ip6:ipv6-icmp", false}}
		bind = "::"
	}
	for _, m := range modes {
		c, err := icmp.ListenPacket(m.net, bind)
		if err != nil {
			continue
		}
		defer c.Close()
		return echo(c, ip, v4, m.udp, size, timeout)
	}
	return systemPing(ip, size, timeout)
}

func echo(c *icmp.PacketConn, ip net.IP, v4, udp bool, size int, timeout time.Duration) (float64, error) {
	// I primi 8 byte sono casuali: riconoscono la nostra risposta anche con molti ping insieme.
	if size < 8 {
		size = 8
	}
	data := make([]byte, size)
	rand.Read(data[:8])
	n := seqN.Add(1)
	seq, id := int(n&0xffff), int((n>>16)&0xff)|0x4200
	var typ icmp.Type = ipv4.ICMPTypeEcho
	proto := 1
	if !v4 {
		typ, proto = ipv6.ICMPTypeEchoRequest, 58
	}
	msg := icmp.Message{Type: typ, Body: &icmp.Echo{ID: id, Seq: seq, Data: data}}
	b, err := msg.Marshal(nil)
	if err != nil {
		return 0, err
	}
	var dst net.Addr = &net.IPAddr{IP: ip}
	if udp {
		dst = &net.UDPAddr{IP: ip}
	}
	start := time.Now()
	c.SetDeadline(start.Add(timeout))
	if _, err = c.WriteTo(b, dst); err != nil {
		return 0, err
	}
	buf := make([]byte, 65536)
	for {
		k, _, err := c.ReadFrom(buf)
		el := float64(time.Since(start).Microseconds()) / 1000
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return 0, errTimeout
			}
			return 0, err
		}
		p := buf[:k]
		// macOS può consegnare anche l'intestazione IP.
		if v4 && runtime.GOOS == "darwin" && len(p) > 20 && p[0]>>4 == 4 {
			if hl := int(p[0]&15) * 4; hl < len(p) {
				p = p[hl:]
			}
		}
		r, err := icmp.ParseMessage(proto, p)
		if err != nil {
			continue
		}
		if r.Type != ipv4.ICMPTypeEchoReply && r.Type != ipv6.ICMPTypeEchoReply {
			continue
		}
		if e, ok := r.Body.(*icmp.Echo); ok && e.Seq == seq && len(e.Data) >= 8 && bytes.Equal(e.Data[:8], data[:8]) {
			return el, nil
		}
	}
}

var reTime = regexp.MustCompile(`time[=<]([0-9.]+)`)

func systemPing(ip net.IP, size int, timeout time.Duration) (float64, error) {
	bin, err := exec.LookPath("ping")
	if err != nil {
		return 0, errors.New(T("e_iputils"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+500*time.Millisecond)
	defer cancel()
	secs := int((timeout + time.Second - 1) / time.Second)
	cmd := exec.CommandContext(ctx, bin, "-n", "-c", "1", "-s", strconv.Itoa(size), "-W", strconv.Itoa(secs), ip.String())
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	out, err := cmd.Output()
	if m := reTime.FindSubmatch(out); m != nil {
		v, _ := strconv.ParseFloat(string(m[1]), 64)
		if v <= float64(timeout.Milliseconds()) {
			return v, nil
		}
		return 0, errTimeout
	}
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) && ctx.Err() == nil {
		return 0, err
	}
	return 0, errTimeout
}
