# Wolmuti Ping (BETA)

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

Le copie già installate cercano questi nomi, quindi restano uguali: `app=universal-ping`, `UniversalPing_VERSIONE_update.json`, la cartella `UniversalPing/` e i file `UniversalPing.exe`, `universal-ping` e `Universal Ping.app` nei pacchetti `_update_`, il pacchetto Linux `universal-ping`, le cartelle dei dati e la chiave di registro `UniversalPing`.
