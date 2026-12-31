package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"
)

// cli: ping continuo da riga di comando, es. "uping 192.168.1.1 -n 10 -i 1000".
func cli(args []string) int {
	host := args[0]
	f := flag.NewFlagSet("uping", flag.ContinueOnError)
	n := f.Int64("n", 0, T("c_n"))
	i := f.Int("i", 1000, T("c_i"))
	w := f.Int("w", 2000, T("c_w"))
	s := f.Int("s", 32, T("c_s"))
	d := f.Duration("t", 0, T("c_t"))
	if err := f.Parse(args[1:]); err != nil {
		return 2
	}
	t, err := cleanTarget(Target{Host: host, IntervalMs: *i, TimeoutMs: *w, Size: *s, Threshold: 1})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ip, err := resolve(ctx, t.Host)
	if err != nil {
		fmt.Fprintln(os.Stderr, errText(err))
		return 1
	}
	var r RT
	next, start := time.Now(), time.Now()
	for (*n == 0 || r.Sent < *n) && (*d == 0 || time.Since(start) < *d) {
		ms, err := probe(ctx, &t, ip)
		if ctx.Err() != nil {
			break
		}
		r.Sent++
		at := time.Now().Format("2006-01-02 15:04:05")
		if err != nil {
			r.Lost++
			fmt.Printf("%s  %s  %s  %s\n", at, ip, T("csv_lost"), errText(err))
		} else {
			r.recv++
			r.sum += ms
			r.Avg = r.sum / float64(r.recv)
			fmt.Printf("%s  %s  OK  %s ms\n", at, ip, fmtMs(ms))
		}
		if (*n > 0 && r.Sent >= *n) || !wait(ctx, &next, t.IntervalMs) {
			break
		}
	}
	fmt.Println(summary(&r))
	if r.Lost > 0 || r.Sent == 0 {
		return 1
	}
	return 0
}
