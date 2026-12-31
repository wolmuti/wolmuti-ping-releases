//go:build unix

// ponte: nell'app per Mac aggiornata dalle versioni con il nome vecchio risponde al file universal-ping,
// che quelle versioni avviano dopo l'aggiornamento, e passa subito a wolmuti-ping.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func main() {
	p, err := os.Executable()
	if err == nil {
		p = filepath.Join(filepath.Dir(p), "wolmuti-ping")
		err = syscall.Exec(p, append([]string{p}, os.Args[1:]...), os.Environ())
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
