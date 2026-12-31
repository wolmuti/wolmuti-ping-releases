//go:build !windows

package main

import (
	"net"
	"testing"
	"time"
)

func TestSystemPing(t *testing.T) {
	if ms, err := systemPing(net.ParseIP("127.0.0.1"), 32, time.Second); err != nil {
		t.Log("ping di sistema: ", ms, err)
	}
}
