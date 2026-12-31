# Wolmuti Ping: come è fatto e come si compila

Ping continuo con registri e avvisi per Windows, macOS e Linux. Go senza cgo, interfaccia web locale in `web/`. Fino alla 0.1.0-beta.1 si chiamava Universal Ping.

- Prove: `go vet ./... && go test -race ./...`
- Immagini dei manuali: `node tools/anteprime.js CARTELLA_PLAYWRIGHT`
- Manuali in cinque lingue: `python3 tools/manuale.py` (testi in `tools/manuale/`)
- Pacchetti: `python3 tools/build.py VERSIONE CARTELLA` (esegue prima le prove; servono makensis, nfpm, go-winres, rcodesign, google-chrome, ImageMagick)
- Prove dei pacchetti su Windows, Mac e Linux veri, anche ARM: `tools/prova.py`. Su GitHub partono con un invio al ramo `prove` (`.github/workflows/controlli.yml`)
- Firma degli aggiornamenti: `go run tools/sign.go -key CHIAVE_PRIVATA -version VERSIONE -dir CARTELLA`
- Vulnerabilità: `govulncheck ./...`; chiavi dimenticate: `gitleaks dir .`

La versione si cambia in `main.go`, le novità in `web/lang/*.json` e `CHANGELOG.md`. Se cambiano le condizioni d'uso si alza anche `termsVersion`. La chiave privata degli aggiornamenti non va mai nel codice né online.

## Nomi che non si cambiano

Le copie già installate cercano questi nomi, quindi restano uguali: `app=universal-ping`, `UniversalPing_VERSIONE_update.json`, le cartelle dei dati, la chiave di registro `UniversalPing` e l'identificativo `com.wolmuti.universal-ping`.

Fino alla 0.1.0-beta.2 il programma cerca i nomi vecchi anche dentro i pacchetti `_update_`: vanno pubblicati finché esistono copie così vecchie. Dalla 0.1.0-beta.3 usa i pacchetti normali (tipi che finiscono in `-2` in `tools/sign.go`). Dopo l'aggiornamento il programma si rinomina da solo (`renamed` in `update.go`); su Mac fa da tramite `packaging/ponte`; su Linux il pacchetto `wolmuti-ping` sostituisce `universal-ping`.
