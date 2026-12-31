package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlp        = windows.NewLazySystemDLL("iphlpapi.dll")
	pCreate      = iphlp.NewProc("IcmpCreateFile")
	pCreate6     = iphlp.NewProc("Icmp6CreateFile")
	pClose       = iphlp.NewProc("IcmpCloseHandle")
	pSend        = iphlp.NewProc("IcmpSendEcho")
	pSend6       = iphlp.NewProc("Icmp6SendEcho2")
	pParse6      = iphlp.NewProc("Icmp6ParseReplies")
	icmpStatuses = map[uint32]string{
		11002: "e_net",
		11003: "e_host",
		11004: "e_proto",
		11005: "e_port",
		11009: "e_big",
		11013: "e_ttl",
		11050: "e_general",
	}
)

func icmpErr(code uint32) error {
	if code == 11010 || code == 0 {
		return errTimeout
	}
	if s, ok := icmpStatuses[code]; ok {
		return errors.New(T(s))
	}
	return fmt.Errorf("ICMP %d", code)
}

// icmpPing usa le funzioni ICMP di Windows: non servono permessi di amministratore.
func icmpPing(ip net.IP, size int, timeout time.Duration) (float64, error) {
	data := make([]byte, size+1) // +1: il puntatore resta valido anche con size 0
	for i := range data {
		data[i] = 'a' + byte(i%23)
	}
	ms := uint32(timeout.Milliseconds())
	v4 := ip.To4()
	if v4 == nil {
		return icmpPing6(ip, data, size, ms)
	}
	h, _, err := pCreate.Call()
	if h == 0 || h == uintptr(windows.InvalidHandle) {
		return 0, err
	}
	defer pClose.Call(h)
	reply := make([]byte, 128+size)
	start := time.Now()
	n, _, e := pSend.Call(h, uintptr(binary.LittleEndian.Uint32(v4)), uintptr(unsafe.Pointer(&data[0])), uintptr(size), 0,
		uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(ms))
	el := float64(time.Since(start).Microseconds()) / 1000
	if n == 0 {
		if en, ok := e.(windows.Errno); ok {
			return 0, icmpErr(uint32(en))
		}
		return 0, e
	}
	// ICMP_ECHO_REPLY: Address(4) Status(4) RoundTripTime(4)
	if st := binary.LittleEndian.Uint32(reply[4:]); st != 0 {
		return 0, icmpErr(st)
	}
	return refine(el, binary.LittleEndian.Uint32(reply[8:])), nil
}

func icmpPing6(ip net.IP, data []byte, size int, ms uint32) (float64, error) {
	h, _, err := pCreate6.Call()
	if h == 0 || h == uintptr(windows.InvalidHandle) {
		return 0, err
	}
	defer pClose.Call(h)
	src := windows.RawSockaddrInet6{Family: windows.AF_INET6}
	dst := windows.RawSockaddrInet6{Family: windows.AF_INET6}
	copy(dst.Addr[:], ip.To16())
	reply := make([]byte, 256+size)
	start := time.Now()
	n, _, e := pSend6.Call(h, 0, 0, 0, uintptr(unsafe.Pointer(&src)), uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&data[0])), uintptr(size), 0,
		uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(ms))
	el := float64(time.Since(start).Microseconds()) / 1000
	if n == 0 {
		if en, ok := e.(windows.Errno); ok {
			return 0, icmpErr(uint32(en))
		}
		return 0, e
	}
	pParse6.Call(uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)))
	// ICMPV6_ECHO_REPLY: IPV6_ADDRESS_EX (26 byte, allineato a 28) Status(4) RoundTripTime(4)
	if st := binary.LittleEndian.Uint32(reply[28:]); st != 0 {
		return 0, icmpErr(st)
	}
	return refine(el, binary.LittleEndian.Uint32(reply[32:])), nil
}

// refine: Windows dà millisecondi interi; la misura diretta aggiunge i decimali quando è coerente.
func refine(el float64, rtt uint32) float64 {
	if r := float64(rtt); el < r || el > r+1.5 {
		if rtt == 0 {
			return min(el, 0.9)
		}
		return r
	}
	return el
}
