#!/usr/bin/env python3
"""Crea tutti i pacchetti da Linux: python3 tools/build.py VERSIONE CARTELLA [--site URL] [--pubkey CHIAVE] [--label VERSIONE]
--label serve solo alle prove: il programma dichiara un'altra versione, così si prova l'aggiornamento.
Servono: go, makensis, nfpm, go-winres, rcodesign, google-chrome (icone), ImageMagick."""
import argparse, json, os, shutil, struct, subprocess, tarfile, tempfile, zipfile
from concurrent.futures import ThreadPoolExecutor
R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
a = argparse.ArgumentParser(); a.add_argument('version'); a.add_argument('out'); a.add_argument('--site'); a.add_argument('--pubkey'); a.add_argument('--label'); a = a.parse_args()
V, OUT, SHORT = a.version, os.path.abspath(a.out), a.version.split('-')[0]
W = tempfile.mkdtemp(prefix='uping-'); os.makedirs(OUT, exist_ok=True)
os.environ['PATH'] += ':' + os.path.expanduser('~/go/bin')
run = lambda *c, **k: subprocess.run(c, check=True, stdout=subprocess.DEVNULL, **k)
rd = lambda p: open(os.path.join(R, p), encoding='utf-8').read()
L = ['IT', 'EN', 'FR', 'PT', 'ES']
PDF = [f'Wolmuti-Ping-{V}-{l}.pdf' for l in L]
P = f'{OUT}/WolmutiPing_{V}_'
UP = f'{OUT}/UniversalPing_{V}_update_'  # per aggiornare le copie fino alla 0.1.0-beta.2, che dentro cercano i nomi vecchi; poi il programma si rinomina da solo

# prima le prove: se una fallisce non si crea nessun pacchetto
for f in PDF:
    if not os.path.exists(f'{R}/docs/{f}'): raise SystemExit(f'manca docs/{f}: esegui prima tools/manuale.py')
run('go', 'vet', './...', cwd=R); subprocess.run(['go', 'test', './...'], check=True, cwd=R)

# icone
os.makedirs(W + '/ic')
def png(n): return f'{W}/ic/{n}.png'
open(W + '/ic/i.html', 'w').write('<style>*{margin:0}svg{display:block;width:1024px;height:1024px}</style>' + rd('web/img/icon.svg'))
run('google-chrome', '--headless=new', '--no-sandbox', '--hide-scrollbars', '--default-background-color=00000000', '--window-size=1024,1024', '--user-data-dir=' + W + '/cr', '--screenshot=' + png(1024), 'file://' + W + '/ic/i.html', stderr=subprocess.DEVNULL)
for n in (16, 32, 48, 64, 128, 256, 512): run('convert', png(1024), '-resize', f'{n}x{n}', png(n))
run('convert', *[png(n) for n in (16, 32, 48, 64, 128, 256)], W + '/ic/icon.ico')
ch = b''.join(t + struct.pack('>I', 8 + len(d)) + d for t, d in ((t, open(png(n), 'rb').read()) for t, n in ((b'ic11', 32), (b'ic12', 64), (b'ic07', 128), (b'ic08', 256), (b'ic09', 512), (b'ic10', 1024))))
open(W + '/ic/icon.icns', 'wb').write(b'icns' + struct.pack('>I', 8 + len(ch)) + ch)
run('convert', '-size', '164x314', 'xc:#0b1f3a', '(', png(256), '-resize', '110x110', ')', '-gravity', 'north', '-geometry', '+0+60', '-composite', '(', R + '/web/img/wolmuti-simbolo-scuro.png', '-resize', '40x40', ')', '-gravity', 'south', '-geometry', '+0+24', '-composite', '-type', 'truecolor', 'BMP3:' + W + '/ic/side.bmp')

# risorse di Windows (icona, versione)
res = {"RT_GROUP_ICON": {"APP": {"0000": "ic/icon.ico"}}, "RT_MANIFEST": {"#1": {"0409": {"identity": {"name": "Wolmuti Ping", "version": SHORT + ".0"}, "description": "Wolmuti Ping", "minimum-os": "win10", "execution-level": "as invoker", "dpi-awareness": "per monitor v2", "long-path-aware": True}}},
       "RT_VERSION": {"#1": {"0000": {"fixed": {"file_version": SHORT + ".0", "product_version": SHORT + ".0"}, "info": {"0409": {"CompanyName": "wolmuti", "FileDescription": "Wolmuti Ping BETA", "FileVersion": V, "LegalCopyright": "© 2026 wolmuti", "ProductName": "Wolmuti Ping", "ProductVersion": V, "OriginalFilename": "WolmutiPing.exe"}}}}}}
json.dump(res, open(W + '/winres.json', 'w'))
run('go-winres', 'make', '--in', W + '/winres.json', '--out', R + '/rsrc', '--arch', 'amd64,arm64', cwd=R)

ld = f'-s -w -X main.version={a.label or V}' + (f' -X main.siteURL={a.site}' if a.site else '') + (f' -X main.updateKey={a.pubkey}' if a.pubkey else '')
def build(goos, arch, out, extra='', pkg='.'):
    run('go', 'build', '-trimpath', '-ldflags', ld + extra, '-o', out, pkg, cwd=R, env={**os.environ, 'CGO_ENABLED': '0', 'GOOS': goos, 'GOARCH': arch})
try:
    with ThreadPoolExecutor(3) as ex:
        list(ex.map(lambda t: build(*t), [*[t for g in ('amd64', 'arm64') for t in (('windows', g, f'{W}/win-{g}.exe', ' -H windowsgui'), ('windows', g, f'{W}/wincli-{g}.exe'))], ('linux', 'amd64', W + '/lin-amd64'), ('linux', 'arm64', W + '/lin-arm64'), ('darwin', 'amd64', W + '/mac-amd64'), ('darwin', 'arm64', W + '/mac-arm64')]))
finally:
    for g in ('amd64', 'arm64'):
        if os.path.exists(f'{R}/rsrc_windows_{g}.syso'): os.remove(f'{R}/rsrc_windows_{g}.syso')

AVVIO = json.load(open(R + '/packaging/avvio.json', encoding='utf-8'))
def docs(d, k):
    for f in ('LICENZA-LICENSE.txt', 'THIRD-PARTY.txt'): shutil.copy(f'{R}/legal/{f}', d)
    for f in PDF: shutil.copy(f'{R}/docs/{f}', d)
    if k:
        t = rd('packaging/README.txt').replace('@VER@', V)
        for l in L: t = t.replace(f'@{l}@', '\n'.join('   ' + x for x in AVVIO[k][l]))
        open(d + '/LEGGIMI-README.txt', 'w', encoding='utf-8-sig', newline='\r\n').write(t)
def portable(name, k, root='WolmutiPing'):
    d = f'{W}/{name}/{root}'; os.makedirs(d + '/dati-data'); docs(d, k)
    open(d + '/dati-data/LEGGIMI-README.txt', 'w', encoding='utf-8-sig', newline='\r\n').write('\n'.join(AVVIO['dati'][l] for l in L) + '\n')
    return d
def legacy(d, main, old):
    """La stessa cartella con i nomi interni che le versioni installate si aspettano."""
    n = f'{W}/upd-{os.path.basename(os.path.dirname(d))}/UniversalPing'; shutil.copytree(d, n, ignore=shutil.ignore_patterns('dati-data')); os.rename(f'{n}/{main}', f'{n}/{old}')
    return os.path.dirname(n)
def zipdir(root, out):
    with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for b, ds, fs in sorted(os.walk(root)):
            for f in sorted(fs): z.write(os.path.join(b, f), os.path.relpath(os.path.join(b, f), root))
def tardir(root, out):
    def own(i): i.uid = i.gid = 0; i.uname = i.gname = 'root'; return i
    with tarfile.open(out, 'w:gz') as t:
        for n in os.listdir(root): t.add(f'{root}/{n}', n, filter=own)

# Windows
os.makedirs(W + '/lic')
for l in L: open(f'{W}/lic/{l}.txt', 'w', encoding='utf-8-sig', newline='\r\n').write(rd(f'legal/LICENZA-{l}.txt'))
for go, m in (('amd64', 'x64'), ('arm64', 'arm64')):
    d = portable('win-' + go, 'windows')
    shutil.copy(f'{W}/win-{go}.exe', d + '/WolmutiPing.exe'); shutil.copy(f'{W}/wincli-{go}.exe', d + '/uping.exe')
    zipdir(os.path.dirname(d), f'{P}Windows_{m}_Portable.zip'); zipdir(legacy(d, 'WolmutiPing.exe', 'UniversalPing.exe'), f'{UP}Windows_{m}.zip')
    run('makensis', '-V2', f'-DVERSION={V}', f'-DVI={SHORT}.0', f'-DOUT={P}Windows_{m}_Setup.exe', f'-DSRC={d}', f'-DRES={W}/ic', f'-DLIC={W}/lic', f'-DARCH={m}', R + '/packaging/installer.nsi')

# Linux (il pacchetto wolmuti-ping prende il posto di universal-ping; il comando vecchio resta come collegamento)
for go, m in (('amd64', 'x64'), ('arm64', 'arm64')):
    d = portable('linp-' + go, 'linux')
    shutil.copy(W + '/lin-' + go, d + '/wolmuti-ping'); os.chmod(d + '/wolmuti-ping', 0o755)
    tardir(os.path.dirname(d), f'{P}Linux_{m}_Portable.tar.gz'); tardir(legacy(d, 'wolmuti-ping', 'universal-ping'), f'{UP}Linux_{m}.tar.gz')
    c = [{'src': d + '/wolmuti-ping', 'dst': '/usr/bin/wolmuti-ping'}, *[{'src': '/usr/bin/wolmuti-ping', 'dst': '/usr/bin/' + n, 'type': 'symlink'} for n in ('universal-ping', 'uping')], {'src': R + '/packaging/wolmuti-ping.desktop', 'dst': '/usr/share/applications/wolmuti-ping.desktop'}, {'src': R + '/web/img/icon.svg', 'dst': '/usr/share/icons/hicolor/scalable/apps/wolmuti-ping.svg'}, {'src': png(256), 'dst': '/usr/share/icons/hicolor/256x256/apps/wolmuti-ping.png'}]
    c += [{'src': f'{d}/{f}', 'dst': '/usr/share/doc/wolmuti-ping/' + f} for f in PDF + ['LICENZA-LICENSE.txt', 'THIRD-PARTY.txt']]
    cfg = {'name': 'wolmuti-ping', 'replaces': ['universal-ping'], 'provides': ['universal-ping'], 'arch': go, 'platform': 'linux', 'version': a.label or V, 'maintainer': 'wolmuti <support@wolmuti.com>', 'vendor': 'wolmuti', 'homepage': 'https://wolmuti.com', 'license': 'Proprietary (free)', 'section': 'net', 'description': 'Wolmuti Ping BETA\nContinuous ping with logs and alerts. Ping continuo con registri e avvisi.', 'contents': c,
           'overrides': {'deb': {'conflicts': ['universal-ping'], 'recommends': ['iputils-ping', 'libnotify-bin', 'xdg-utils']}, 'rpm': {'recommends': ['iputils', 'libnotify', 'xdg-utils']}}}
    json.dump(cfg, open(f'{W}/nfpm-{go}.yaml', 'w'))
    for k in ('deb', 'rpm'): run('nfpm', 'package', '-f', f'{W}/nfpm-{go}.yaml', '-p', k, '-t', f'{P}Linux_{m}.{k}')

# macOS: binario universale (Intel e Apple Silicon) e firma ad hoc
m = f'{W}/mac'; C = m + '/Wolmuti Ping.app/Contents'
for s in ('MacOS', 'Resources'): os.makedirs(f'{C}/{s}')
def fat(x, arm, out):
    off, hdr, body = 1 << 14, struct.pack('>II', 0xCAFEBABE, 2), b''
    for cpu, sub, f in ((0x01000007, 3, x), (0x0100000C, 0, arm)):
        b = open(f, 'rb').read(); hdr += struct.pack('>IIIII', cpu, sub, off + len(body), len(b), 14); body += b + b'\0' * (-len(b) % (1 << 14))
    open(out, 'wb').write(hdr.ljust(off, b'\0') + body); os.chmod(out, 0o755)
fat(W + '/mac-amd64', W + '/mac-arm64', C + '/MacOS/wolmuti-ping')
open(C + '/Info.plist', 'w').write(rd('packaging/Info.plist').replace('@SHORT@', SHORT)); shutil.copy(W + '/ic/icon.icns', C + '/Resources/icon.icns')
for l, t in AVVIO['rete'].items():
    os.makedirs(f'{C}/Resources/{l.lower()}.lproj'); open(f'{C}/Resources/{l.lower()}.lproj/InfoPlist.strings', 'w', encoding='utf-8').write(f'NSLocalNetworkUsageDescription = "{t}";\n')
docs(C + '/Resources', None)
run('rcodesign', 'sign', m + '/Wolmuti Ping.app', stderr=subprocess.DEVNULL)
docs(m, 'mac'); zipdir(m, P + 'macOS_universal.zip')
u = W + '/upd-mac/Universal Ping.app'; os.makedirs(W + '/upd-mac'); shutil.copytree(m + '/Wolmuti Ping.app', u)
for g in ('amd64', 'arm64'): build('darwin', g, f'{W}/ponte-{g}', pkg='./packaging/ponte')
fat(W + '/ponte-amd64', W + '/ponte-arm64', u + '/Contents/MacOS/universal-ping'); run('rcodesign', 'sign', u, stderr=subprocess.DEVNULL); zipdir(W + '/upd-mac', UP + 'macOS_universal.zip')

shutil.copy(R + '/legal/LICENZA-LICENSE.txt', OUT)
for f in PDF: shutil.copy(f'{R}/docs/{f}', OUT)
shutil.rmtree(W)
import hashlib
fs = sorted(f for f in os.listdir(OUT) if f != 'SHA256.txt' and not f.endswith('_update.json'))
open(OUT + '/SHA256.txt', 'w', newline='\n').write(''.join(f'{hashlib.sha256(open(f"{OUT}/{f}", "rb").read()).hexdigest()}  {f}\n' for f in fs))
print('\n'.join(fs))
