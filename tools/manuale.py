#!/usr/bin/env python3
"""Crea i manuali PDF in docs/ dai testi di tools/manuale/ e dalle immagini di docs/img: python3 tools/manuale.py
[[chiave]] prende il nome del pulsante da web/lang: così manuale e programma usano sempre le stesse parole."""
import html, json, os, re, subprocess, tempfile
R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
V = re.search(r'version\s*=\s*"([^"]+)"', open(R + '/main.go').read()).group(1)
CSS = """@font-face{font-family:Inter;src:url(FONT/inter-latin-wght-normal.woff2);font-weight:100 900}@font-face{font-family:Montserrat;src:url(FONT/montserrat-latin-wght-normal.woff2);font-weight:100 900}
@page{size:A4;margin:17mm 17mm 19mm;@bottom-center{content:counter(page);font:9pt Inter;color:#56657a}}@page:first{@bottom-center{content:""}}*{box-sizing:border-box}body{font:10.4pt/1.55 Inter,Arial,sans-serif;color:#0b1f3a;margin:0}
.c{height:255mm;display:flex;flex-direction:column;justify-content:center;break-after:page}.c img{width:34mm}.c h1{font:800 38pt/1.1 Montserrat;margin:9mm 0 3mm}.c p{font-size:13pt;margin:1mm 0;color:#56657a;max-width:140mm}.c .t{color:#1b75bc;font-weight:600}
.toc{break-after:page}.toc a{display:flex;justify-content:space-between;text-decoration:none;color:inherit;padding:2mm 0;border-bottom:1px solid #dde5ee}
h2{font:700 17pt/1.25 Montserrat;margin:8mm 0 3mm;break-after:avoid}h3{font:700 11.5pt Montserrat;margin:5mm 0 1mm;break-after:avoid}p,ul,ol{margin:0 0 3mm}ul,ol{padding-left:6mm}li{margin-bottom:1.2mm}
img.s{display:block;width:80%;margin:3mm auto 4mm;border:1px solid #dde5ee;border-radius:3mm;break-inside:avoid}table{width:100%;border-collapse:collapse;margin:2mm 0 4mm}tr{break-inside:avoid}td,th{text-align:left;padding:1.7mm 2mm;border-bottom:1px solid #dde5ee;vertical-align:top}th{color:#56657a}
code,pre{font-family:'DejaVu Sans Mono',monospace;font-size:8.8pt}pre{background:#f4f6f9;padding:3mm 4mm;border-radius:2mm;margin:2mm 0 4mm;break-inside:avoid;white-space:pre-wrap}.n{background:#e8f3fc;border-radius:2mm;padding:3mm 4mm;margin:2mm 0 4mm;break-inside:avoid}""".replace('FONT', 'file://' + R + '/web/fonts')

def page(l):
    T = json.load(open(f'{R}/web/lang/{l}.json', encoding='utf-8'))
    def inline(s):
        s = html.escape(s, quote=False)
        s = re.sub(r'`([^`]+)`', r'<code>\1</code>', re.sub(r'\*\*(.+?)\*\*', r'<b>\1</b>', s))
        return re.sub(r'\[\[(\w+)\]\]', lambda m: '<b>' + html.escape(T[m[1]].rstrip('…')) + '</b>', s)
    meta, out, toc, mode, n = {}, [], [], None, 0
    def to(m):
        nonlocal mode
        if mode != m:
            if mode: out.append(f'</{mode}>')
            if m: out.append(f'<{m}>')
            mode = m
    for x in open(f'{R}/tools/manuale/{l}.txt', encoding='utf-8').read().splitlines():
        if mode == 'pre' and x != '```': out.append(html.escape(x)); continue
        if x == '```': to(None if mode == 'pre' else 'pre')
        elif x.startswith('@'): k, v = x[1:].split(' ', 1); meta[k] = v
        elif x.startswith('## '): to(None); out.append(f'<h3>{inline(x[3:])}</h3>')
        elif x.startswith('# '): to(None); n += 1; toc.append((n, x[2:])); out.append(f'<h2 id="s{n}">{n}. {inline(x[2:])}</h2>')
        elif x.startswith('> '): to(None); out.append(f'<div class="n">{inline(x[2:])}</div>')
        elif x.startswith('!'):
            to(None); f = f'{R}/docs/img/{l}-{x[1:]}.jpg'
            if not os.path.exists(f): raise SystemExit('manca ' + f)
            out.append(f'<img class="s" src="file://{f}">')
        elif x.startswith('| '):
            h = 'th' if mode != 'table' else 'td'; to('table'); out.append('<tr>' + ''.join(f'<{h}>{inline(c.strip())}</{h}>' for c in x[2:].split(' | ')) + '</tr>')
        elif x.startswith('- '): to('ul'); out.append(f'<li>{inline(x[2:])}</li>')
        elif x.startswith('1. '): to('ol'); out.append(f'<li>{inline(x[3:])}</li>')
        elif x: to(None); out.append(f'<p>{inline(x)}</p>')
    to(None)
    body = '\n'.join(out).replace('<pre>\n', '<pre>')
    index = ''.join(f'<a href="#s{i}">{i}. {html.escape(t)}</a>' for i, t in toc)
    return f'<!DOCTYPE html><html lang="{l}"><meta charset="utf-8"><title>Wolmuti Ping - {meta["title"]}</title><style>{CSS}</style><div class="c"><img src="file://{R}/web/img/icon.svg"><h1>Wolmuti Ping</h1><p class="t">{meta["title"]} · {V}</p><p>{meta["sub"]}</p><p style="margin-top:22mm">wolmuti.com<br>support@wolmuti.com</p></div><div class="toc"><h2>{meta["toc"]}</h2>{index}</div>' + body

for f in os.listdir(R + '/docs'):
    if f.endswith('.pdf'): os.remove(f'{R}/docs/{f}')
for l in ('it', 'en', 'fr', 'pt', 'es'):
    with tempfile.TemporaryDirectory() as d:
        open(d + '/m.html', 'w', encoding='utf-8').write(page(l))
        subprocess.run(['google-chrome', '--headless=new', '--no-sandbox', '--allow-file-access-from-files', '--no-pdf-header-footer', '--generate-pdf-document-outline', '--user-data-dir=' + d + '/c', f'--print-to-pdf={R}/docs/Wolmuti-Ping-{V}-{l.upper()}.pdf', 'file://' + d + '/m.html'], check=True, stderr=subprocess.DEVNULL)
