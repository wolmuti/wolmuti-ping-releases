//go:build !windows

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
)

// Su macOS e Linux la password SMTP è cifrata con una chiave in un file leggibile solo dall'utente.
func sealKey() (cipher.AEAD, error) {
	p := filepath.Join(dataDir, "chiave.bin")
	k, err := os.ReadFile(p)
	if err != nil || len(k) != 32 {
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		k = make([]byte, 32)
		rand.Read(k)
		if err = writeAtomic(p, k); err != nil {
			return nil, err
		}
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func seal(s string) (string, error) {
	g, err := sealKey()
	if err != nil {
		return "", err
	}
	n := make([]byte, g.NonceSize())
	rand.Read(n)
	return base64.StdEncoding.EncodeToString(g.Seal(n, n, []byte(s), nil)), nil
}

func unseal(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	bad := errors.New(T("p_lost"))
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", bad
	}
	g, err := sealKey()
	if err != nil || len(b) < g.NonceSize() {
		return "", bad
	}
	o, err := g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], nil)
	if err != nil {
		return "", bad
	}
	return string(o), nil
}

func sealNote() string {
	return T("p_note")
}
