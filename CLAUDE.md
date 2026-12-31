Leggi SVILUPPO.md prima di cambiare qualcosa, soprattutto «Nomi che non si cambiano».

- Ogni testo visibile sta in `web/lang/*.json`, in cinque lingue. Mai testi nel codice.
- Mai un comando che avvia o ferma tutti gli indirizzi insieme: si agisce su uno o su quelli spuntati.
- Nessun servizio, font o script esterno nella finestra.
- Le prove non devono mai contattare wolmuti.com: usa `-ldflags "-X main.siteURL=http://127.0.0.1:PORTA"`.
