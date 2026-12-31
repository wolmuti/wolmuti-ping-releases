package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Gli aggiornamenti sono accettati solo se firmati con la chiave privata wolmuti che corrisponde a questa.
var updateKey = "6avJ23WpaVz46QB0vPWmg+hezZ1xrYMae9a5Kaic468=" // gitleaks:allow (chiave pubblica)

type updInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Busy      bool   `json:"busy"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
	Error     string `json:"error,omitempty"`
}

type updFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Sha256 string `json:"sha256"`
}

type updater struct {
	mu  sync.Mutex
	st  updInfo
	hub *hub
}

func (u *updater) info() updInfo { u.mu.Lock(); defer u.mu.Unlock(); return u.st }
func (u *updater) set(f func(*updInfo)) {
	u.mu.Lock()
	f(&u.st)
	s := u.st
	u.mu.Unlock()
	u.hub.send("update", s)
}

var reVer = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$`)

// newer dice se a è successiva a b (semver, con le beta prima della versione finale).
func newer(a, b string) bool {
	x, y := reVer.FindStringSubmatch(a), reVer.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			return p > q
		}
	}
	if x[4] == "" || y[4] == "" {
		return x[4] == "" && y[4] != ""
	}
	p, q := strings.Split(x[4], "."), strings.Split(y[4], ".")
	for i := 0; i < len(p) && i < len(q); i++ {
		if p[i] == q[i] {
			continue
		}
		m, e1 := strconv.Atoi(p[i])
		n, e2 := strconv.Atoi(q[i])
		switch {
		case e1 == nil && e2 == nil:
			return m > n
		case e1 == nil:
			return false
		case e2 == nil:
			return true
		}
		return p[i] > q[i]
	}
	return len(p) > len(q)
}

func (u *updater) check() (updInfo, error) {
	r, err := httpc.Get(apiURL("/versione?app=" + appID))
	if err != nil {
		return updInfo{}, errors.New(T("v_check_ko", "e", errText(err)))
	}
	defer r.Body.Close()
	if r.StatusCode == http.StatusNotFound {
		return updInfo{Message: T("upd_latest")}, nil
	}
	var v struct{ Versione string }
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&v) != nil {
		return updInfo{}, errors.New(T("v_check_ko", "e", fmt.Sprintf("HTTP %d", r.StatusCode)))
	}
	u.set(func(s *updInfo) {
		s.Available, s.Version, s.Error = newer(v.Versione, version), v.Versione, ""
	})
	return u.info(), nil
}

// verify controlla la firma dell'elenco dei file e che sia davvero quello della versione richiesta.
func verify(raw []byte, key, want string) (map[string]updFile, error) {
	bad := errors.New(T("v_sign"))
	var m struct{ Payload, Signature string }
	if json.Unmarshal(raw, &m) != nil {
		return nil, bad
	}
	pk, e1 := base64.StdEncoding.DecodeString(key)
	sig, e2 := base64.StdEncoding.DecodeString(m.Signature)
	if e1 != nil || e2 != nil || len(pk) != ed25519.PublicKeySize || !ed25519.Verify(pk, []byte(m.Payload), sig) {
		return nil, bad
	}
	var p struct {
		App     string
		Version string
		Files   map[string]updFile
	}
	if json.Unmarshal([]byte(m.Payload), &p) != nil || p.App != appID || p.Version != want {
		return nil, bad
	}
	return p.Files, nil
}

// kind dice quale pacchetto serve a questa installazione.
// I tipi che finiscono in -2 usano i pacchetti con il nome nuovo. Quelli senza servono alle versioni fino alla 0.1.0-beta.2,
// che dentro il pacchetto cercano ancora UniversalPing.
func installKind() string {
	switch runtime.GOOS {
	case "windows":
		k := "windows-setup"
		if portable {
			k = "windows-portable"
		}
		if runtime.GOARCH == "arm64" {
			k += "-arm64"
		}
		if portable {
			k += "-2"
		}
		return k
	case "darwin":
		return "macos-2"
	}
	if strings.HasPrefix(exePath(), "/usr/") || strings.HasPrefix(exePath(), "/opt/") {
		if exec.Command("dpkg-query", "-S", exePath()).Run() == nil {
			return "linux-deb-" + runtime.GOARCH
		}
		return "linux-rpm-" + runtime.GOARCH
	}
	return "linux-portable-" + runtime.GOARCH + "-2"
}

func (u *updater) install(a *App) {
	u.mu.Lock()
	if u.st.Busy || !u.st.Available {
		u.mu.Unlock()
		return
	}
	u.st.Busy = true
	ver := u.st.Version
	u.mu.Unlock()
	step := func(s string) { u.set(func(i *updInfo) { i.Busy, i.Status, i.Error = true, s, "" }) }
	err := u.run(a, ver, step)
	if err != nil {
		logf("aggiornamento a %s: %v", ver, err)
		u.set(func(i *updInfo) { i.Busy, i.Status, i.Error = false, "", errText(err) })
	}
}

func fileURL(name string) string { return siteURL + "/scarica/" + url.PathEscape(name) }

func (u *updater) run(a *App, ver string, step func(string)) error {
	step(T("v_checking"))
	r, err := httpc.Get(fileURL("UniversalPing_" + ver + "_update.json"))
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body.Close()
	if err != nil || r.StatusCode != 200 {
		return errors.New(T("v_notyet", "e", fmt.Sprintf("HTTP %d", r.StatusCode)))
	}
	files, err := verify(raw, updateKey, ver)
	if err != nil {
		return err
	}
	k := installKind()
	f, ok := files[k]
	if !ok {
		return errors.New(T("v_nopkg"))
	}
	dir := filepath.Join(dataDir, "aggiornamento")
	os.RemoveAll(dir)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	pkg := filepath.Join(dir, filepath.Base(f.Name))
	if err = fetch(f, pkg, step); err != nil {
		return err
	}
	step(T("v_installing"))
	return apply(a, k, dir, pkg)
}

func fetch(f updFile, dst string, step func(string)) error {
	c := &http.Client{Timeout: 30 * time.Minute}
	r, err := c.Get(fileURL(f.Name))
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", r.StatusCode)
	}
	o, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var n int64
	last := -1
	for {
		k, e := r.Body.Read(buf)
		if k > 0 {
			if n += int64(k); n > f.Size {
				break
			}
			h.Write(buf[:k])
			if _, err = o.Write(buf[:k]); err != nil {
				o.Close()
				return err
			}
			if p := int(100 * n / f.Size); p != last {
				last = p
				step(T("v_download", "p", p))
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			o.Close()
			return e
		}
	}
	if err = o.Close(); err != nil {
		return err
	}
	if n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.Sha256 {
		os.Remove(dst)
		return errors.New(T("v_damaged"))
	}
	return nil
}

func apply(a *App, kind, dir, pkg string) error {
	exe := exePath()
	switch {
	case strings.HasPrefix(kind, "windows-setup"):
		// L'installer aspetta che il programma si chiuda, copia i file e lo riapre.
		c := exec.Command(pkg, "/S", "/UPDATE")
		if err := c.Start(); err != nil {
			return err
		}
		a.quit <- "aggiornamento"
		return nil
	case strings.HasPrefix(kind, "linux-deb"), strings.HasPrefix(kind, "linux-rpm"):
		cmd := []string{"dpkg", "-i", pkg}
		if strings.HasPrefix(kind, "linux-rpm") {
			// Il pacchetto è già stato controllato con la nostra firma: rpm 6 rifiuta quelli senza firma GPG.
			cmd = []string{"rpm", "-U", "--nosignature", pkg}
		}
		if os.Geteuid() != 0 {
			if _, err := exec.LookPath("pkexec"); err != nil {
				return errors.New(T("v_pkexec"))
			}
			cmd = append([]string{"pkexec"}, cmd...)
		}
		if out, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput(); err != nil {
			logf("%s", out)
			return errors.New(T("v_cancelled"))
		}
	case kind == "macos-2":
		app := bundlePath(exe)
		if app == "" || strings.Contains(exe, "/AppTranslocation/") {
			return errors.New(T("v_move"))
		}
		x := filepath.Join(filepath.Dir(app), ".wolmuti-ping-nuovo")
		os.RemoveAll(x)
		defer os.RemoveAll(x)
		if err := unzip(pkg, x); err != nil {
			return err
		}
		n := filepath.Join(x, "Wolmuti Ping.app")
		if err := tryRun(filepath.Join(n, "Contents", "MacOS", "wolmuti-ping")); err != nil {
			return err
		}
		old := filepath.Join(x, "vecchia.app")
		if err := os.Rename(app, old); err != nil {
			return err
		}
		if err := os.Rename(n, app); err != nil {
			os.Rename(old, app)
			return err
		}
		exe = filepath.Join(app, "Contents", "MacOS", "wolmuti-ping")
	default: // portatili
		x := filepath.Join(dir, "x")
		var err error
		if strings.HasSuffix(pkg, ".zip") {
			err = unzip(pkg, x)
		} else {
			err = untar(pkg, x)
		}
		if err != nil {
			return err
		}
		src := filepath.Join(x, "WolmutiPing")
		main := "wolmuti-ping"
		if runtime.GOOS == "windows" {
			main = "WolmutiPing.exe"
		}
		if err = tryRun(filepath.Join(src, main)); err != nil {
			return err
		}
		if err = swapFiles(src, filepath.Dir(exe), main, filepath.Base(exe)); err != nil {
			return err
		}
	}
	c := exec.Command(exe, "-after-update")
	detach(c)
	if err := c.Start(); err != nil {
		return err
	}
	a.quit <- "aggiornamento"
	return nil
}

// tryRun: la versione nuova deve almeno partire su questo computer, altrimenti non si tocca nulla.
func tryRun(p string) error {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	if err := exec.CommandContext(ctx, p, "-version").Run(); err != nil {
		logf("la nuova versione non parte: %v", err)
		return errors.New(T("v_cancelled"))
	}
	return nil
}

// swapFiles sostituisce i file del programma portatile; la cartella dei dati non viene toccata.
// Nei pacchetti di aggiornamento il programma ha sempre il nome interno (main): prende quello che ha qui (exe).
// Se qualcosa va storto rimette a posto quelli già cambiati.
func swapFiles(src, dst, main, exe string) error {
	es, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	var done []string
	undo := func() {
		for _, n := range done {
			os.Remove(filepath.Join(dst, n))
			os.Rename(filepath.Join(dst, n+".old"), filepath.Join(dst, n))
		}
	}
	for _, e := range es {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if n == main {
			n = exe
		}
		to := filepath.Join(dst, n)
		os.Remove(to + ".old")
		if err := os.Rename(to, to+".old"); err != nil && !os.IsNotExist(err) {
			undo()
			return err
		}
		done = append(done, n)
		if err := copyFile(filepath.Join(src, e.Name()), to); err != nil {
			undo()
			return err
		}
	}
	return nil
}

// newPath: dove deve stare il programma quando è stato aggiornato da una versione con il nome vecchio; vuoto se va già bene.
func newPath(exe string, portable bool) (from, to string) {
	if b := bundlePath(exe); b != "" {
		if filepath.Base(b) == "Universal Ping.app" && !strings.Contains(exe, "/AppTranslocation/") {
			return b, filepath.Join(filepath.Dir(b), "Wolmuti Ping.app")
		}
		return "", ""
	}
	n := map[string]string{"UniversalPing.exe": "WolmutiPing.exe", "universal-ping": "wolmuti-ping"}[filepath.Base(exe)]
	if !portable || n == "" {
		return "", ""
	}
	return exe, filepath.Join(filepath.Dir(exe), n)
}

// renamed dà il nome nuovo al programma e lo riavvia da lì. Se non riesce si continua con il nome vecchio.
func renamed() bool {
	exe := exePath()
	from, to := newPath(exe, portable)
	if from == "" {
		return false
	}
	if _, err := os.Lstat(to); err == nil {
		return false // c'è già un altro programma con quel nome: non si tocca
	}
	if err := os.Rename(from, to); err != nil {
		logf("nome nuovo: %v", err)
		return false
	}
	c := exec.Command(to+strings.TrimPrefix(exe, from), os.Args[1:]...)
	detach(c)
	if err := c.Start(); err != nil {
		logf("nome nuovo: %v", err)
		os.Rename(to, from)
		return false
	}
	return true
}

func copyFile(a, b string) error {
	in, err := os.Open(a)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	o, err := os.OpenFile(b, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, st.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err = io.Copy(o, in); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

// reOurs: i soli file del programma portatile che si possono togliere.
var reOurs = regexp.MustCompile(`^(UniversalPing\.exe|WolmutiPing\.exe|uping\.exe|universal-ping|wolmuti-ping|LEGGIMI-README\.txt|LICENZA-LICENSE\.txt|THIRD-PARTY\.txt|Wolmuti-Ping-[0-9A-Za-z.-]+-(IT|EN|FR|PT|ES)\.pdf|Manuale-Universal-Ping-BETA-ITA\.pdf|User-Guide-Universal-Ping-BETA-ENG\.pdf)$`)

// cleanOld toglie i manuali e i file .old lasciati dall'aggiornamento precedente.
func cleanOld() {
	os.RemoveAll(filepath.Join(dataDir, "aggiornamento"))
	if !portable {
		return
	}
	dir := filepath.Dir(exePath())
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		n := e.Name()
		cur := strings.HasPrefix(n, "Wolmuti-Ping-"+version+"-")
		if reOurs.MatchString(strings.TrimSuffix(n, ".old")) && (strings.HasSuffix(n, ".old") || !cur && strings.HasSuffix(n, ".pdf")) {
			os.Remove(filepath.Join(dir, n))
		}
	}
}

func inside(root, name string) (string, error) {
	p := filepath.Join(root, filepath.FromSlash(name))
	if !strings.HasPrefix(p, filepath.Clean(root)+string(os.PathSeparator)) && p != filepath.Clean(root) {
		return "", errors.New("archive path")
	}
	return p, nil
}

func put(p string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	o, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(o, r); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

func unzip(src, dst string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		p, err := inside(dst, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(p, 0o755)
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		err = put(p, r, f.Mode())
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	t := tar.NewReader(g)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		p, err := inside(dst, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(p, 0o755)
		case tar.TypeReg:
			if err = put(p, t, h.FileInfo().Mode()); err != nil {
				return err
			}
		}
	}
}
