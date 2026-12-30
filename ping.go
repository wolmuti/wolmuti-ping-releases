package main

import (
	"context"
	"errors"
	"net"
	"strconv"
	"time"
)

// errTimeout: nessuna risposta entro il tempo massimo.
var errTimeout = errors.New("timeout")

// probe esegue un controllo (ICMP o porta TCP) e restituisce il tempo di risposta in millisecondi.
func probe(ctx context.Context, c *Target, ip net.IP) (float64, error) {
	to := time.Duration(c.TimeoutMs) * time.Millisecond
	if c.Mode == "tcp" {
		start := time.Now()
		d := net.Dialer{Timeout: to}
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(c.Port)))
		el := float64(time.Since(start).Microseconds()) / 1000
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return 0, errTimeout
			}
			return 0, err
		}
		conn.Close()
		return el, nil
	}
	return icmpPing(ip, c.Size, to)
}

func resolve(ctx context.Context, host string) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return ip, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if ip.To4() != nil {
			return ip, nil
		}
	}
	if len(ips) == 0 {
		return nil, errors.New("DNS")
	}
	return ips[0], nil
}
