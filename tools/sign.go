//go:build ignore

// sign crea la chiave degli aggiornamenti (go run tools/sign.go -genkey FILE) o firma i pacchetti
// (go run tools/sign.go -key FILE -version X -dir DIR) scrivendo UniversalPing_X_update.json.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	gen := flag.String("genkey", "", "")
	key := flag.String("key", "", "")
	ver := flag.String("version", "", "")
	dir := flag.String("dir", "", "")
	flag.Parse()
	if *gen != "" {
		if _, err := os.Stat(*gen); err == nil {
			log.Fatal("la chiave esiste già: non la sovrascrivo")
		}
		pub, priv, _ := ed25519.GenerateKey(nil)
		if err := os.WriteFile(*gen, []byte(base64.StdEncoding.EncodeToString(priv.Seed())+"\n"), 0o600); err != nil {
			log.Fatal(err)
		}
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return
	}
	k := os.Getenv("UPDATE_SIGNING_KEY")
	if *key != "" {
		b, err := os.ReadFile(*key)
		if err != nil {
			log.Fatal(err)
		}
		k = string(b)
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(k))
	if err != nil || len(seed) != ed25519.SeedSize {
		log.Fatal("chiave di firma mancante o non valida")
	}
	p, u := "WolmutiPing_"+*ver+"_", "UniversalPing_"+*ver+"_update"
	type file struct {
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		Sha256 string `json:"sha256"`
	}
	files := map[string]file{}
	for k, n := range map[string]string{
		"windows-setup": p + "Windows_x64_Setup.exe", "windows-setup-arm64": p + "Windows_arm64_Setup.exe",
		"windows-portable-2": p + "Windows_x64_Portable.zip", "windows-portable-arm64-2": p + "Windows_arm64_Portable.zip", "macos-2": p + "macOS_universal.zip",
		"linux-portable-amd64-2": p + "Linux_x64_Portable.tar.gz", "linux-portable-arm64-2": p + "Linux_arm64_Portable.tar.gz",
		// fino alla 0.1.0-beta.2 il programma cerca i nomi vecchi
		"windows-portable": u + "_Windows_x64.zip", "windows-portable-arm64": u + "_Windows_arm64.zip", "macos": u + "_macOS_universal.zip",
		"linux-deb-amd64": p + "Linux_x64.deb", "linux-deb-arm64": p + "Linux_arm64.deb", "linux-rpm-amd64": p + "Linux_x64.rpm", "linux-rpm-arm64": p + "Linux_arm64.rpm",
		"linux-portable-amd64": u + "_Linux_x64.tar.gz", "linux-portable-arm64": u + "_Linux_arm64.tar.gz",
	} {
		b, err := os.ReadFile(filepath.Join(*dir, n))
		if err != nil {
			log.Fatal(err)
		}
		h := sha256.Sum256(b)
		files[k] = file{n, int64(len(b)), hex.EncodeToString(h[:])}
	}
	pl, _ := json.Marshal(map[string]any{"app": "universal-ping", "version": *ver, "files": files})
	out, _ := json.Marshal(map[string]string{"payload": string(pl), "signature": base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), pl))})
	if err := os.WriteFile(filepath.Join(*dir, u+".json"), out, 0o644); err != nil {
		log.Fatal(err)
	}
}
