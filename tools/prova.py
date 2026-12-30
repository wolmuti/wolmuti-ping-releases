#!/usr/bin/env python3
"""Prova i pacchetti veri sul computer dove gira: installa, avvia, fa ping, aggiorna, disinstalla.
python3 tools/prova.py CARTELLA_VECCHIA CARTELLA_NUOVA VERSIONE [TIPO...]
I pacchetti vanno creati con --site http://127.0.0.1:7080 e una chiave di prova: nulla arriva a wolmuti.com.
Su Linux va eseguito come root. Le schermate finiscono in ./schermate."""
import glob, http.cookiejar, http.server, json, os, platform, shutil, subprocess, sys, tempfile, threading, time, urllib.error, urllib.parse, urllib.request, zipfile

OLD, NEW, V = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2]), sys.argv[3]
S = {'Windows': 'win', 'Darwin': 'mac'}.get(platform.system(), 'linux')
# platform.machine() su Windows ARM può dire AMD64 quando Python è emulato
ARM = 'ARM64' in (os.environ.get('PROCESSOR_ARCHITEW6432', ''), os.environ.get('PROCESSOR_ARCHITECTURE', '')) or platform.machine().lower() in ('arm64', 'aarch64') or os.environ.get('PROVA_ARM') == '1'
A = 'arm64' if ARM else 'x64'
KINDS = sys.argv[4:] or {'win': ['portatile', 'installer'], 'mac': ['app'], 'linux': ['portatile', 'deb']}[S]
SHOTS = os.path.abspath('schermate'); os.makedirs(SHOTS, exist_ok=True)
bad, LOG, serve = [], [], {'dir': NEW}

def ok(n, c, extra=''):
    print(('ok   ' if c else 'FAIL ') + n + (f'  [{extra}]' if extra != '' else ''), flush=True)
    if not c: bad.append(n)
    return c

class Site(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def out(self, c, b, t='application/json'):
        self.send_response(c); self.send_header('Content-Type', t); self.send_header('Content-Length', str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_POST(self): LOG.append(self.path + ' ' + self.rfile.read(int(self.headers.get('Content-Length', 0))).decode()); self.out(200, b'{"ok":true}')
    def do_DELETE(self): self.out(200, b'{}')
    def do_GET(self):
        if '/versione' in self.path: return self.out(200, json.dumps({'versione': V}).encode())
        p = os.path.join(serve['dir'], os.path.basename(urllib.parse.unquote(self.path)))
        if self.path.startswith('/scarica/') and os.path.isfile(p): return self.out(200, open(p, 'rb').read(), 'application/octet-stream')
        self.out(404, b'{}')

def run(*c, t=180, **k):
    r = subprocess.run(c, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=t, **k)
    r.text = r.stdout.decode('utf-8', 'replace').strip(); return r

def shot(n):
    f = f'{SHOTS}/{n}.png'
    try:
        if S == 'win': run('powershell', '-NoProfile', '-Command', "Add-Type -A System.Windows.Forms,System.Drawing;$b=[Windows.Forms.Screen]::PrimaryScreen.Bounds;$i=New-Object Drawing.Bitmap $b.Width,$b.Height;[Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size);$i.Save('%s')" % f)
        elif S == 'mac': run('screencapture', '-x', f, t=30)
    except Exception as e: print('     schermata non riuscita:', e)

def instance(d, t=60):
    end = time.time() + t
    while time.time() < end:
        try:
            return json.load(open(d + '/istanza.json'))
        except (OSError, ValueError): pass
        time.sleep(.4)

def client(i):
    o = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())); u = f"http://127.0.0.1:{i['port']}"
    for n in range(20):
        try: o.open(f"{u}/?k={i['token']}", timeout=5).read(); break
        except OSError:
            if n == 19: raise
            time.sleep(.5)
    def f(p, b=None):
        q = urllib.request.Request(u + '/api/' + p, data=None if b is None else json.dumps(b).encode(), headers={'Content-Type': 'application/json', 'Origin': u})
        try: return json.loads(o.open(q, timeout=60).read() or b'null')
        except urllib.error.HTTPError as e: return {'errore': f'{e.code} {e.read().decode()}'}
    return f

def install(kind, T):
    """Installa la versione vecchia; restituisce programma, comando da terminale, cartella dei dati."""
    P = f'{OLD}/WolmutiPing_{V}_'; h = os.path.expanduser('~')
    if S == 'win':
        L = os.environ['LOCALAPPDATA']
        if kind == 'installer':
            r = run(f'{P}Windows_{A}_Setup.exe', '/S'); ok('installer', r.returncode == 0, r.returncode)
            b = L + '\\Programs\\Wolmuti Ping'; return b + '\\WolmutiPing.exe', b + '\\uping.exe', L + '\\Universal Ping'
        zipfile.ZipFile(f'{P}Windows_{A}_Portable.zip').extractall(T); b = T + '\\WolmutiPing'
        return b + '\\WolmutiPing.exe', b + '\\uping.exe', b + '\\dati-data'
    if S == 'mac':
        run('ditto', '-xk', P + 'macOS_universal.zip', T); b = T + '/Wolmuti Ping.app'
        r = run('codesign', '--verify', '--deep', '--strict', b); ok('app integra (codesign)', r.returncode == 0, r.text)
        r = run('plutil', '-lint', b + '/Contents/Info.plist'); ok('Info.plist valido', r.returncode == 0, r.text)
        e = b + '/Contents/MacOS/universal-ping'; return e, e, h + '/Library/Application Support/Universal Ping'
    if kind == 'deb':
        r = run('dpkg', '-i', f'{P}Linux_{A}.deb'); ok('pacchetto .deb', r.returncode == 0, r.text[-120:] if r.returncode else '')
        return '/usr/bin/wolmuti-ping', '/usr/bin/uping', (os.environ.get('XDG_DATA_HOME') or h + '/.local/share') + '/universal-ping'
    if kind == 'rpm':
        r = run('rpm', '-i', '--nodeps', f'{P}Linux_{A}.rpm'); ok('pacchetto .rpm', r.returncode == 0, r.text[-120:] if r.returncode else '')
        return '/usr/bin/wolmuti-ping', '/usr/bin/uping', (os.environ.get('XDG_DATA_HOME') or h + '/.local/share') + '/universal-ping'
    run('tar', 'xzf', f'{P}Linux_{A}_Portable.tar.gz', '-C', T); b = T + '/WolmutiPing'
    return b + '/wolmuti-ping', b + '/wolmuti-ping', b + '/dati-data'

def target(f, host, name, **k):
    return f('targets', {'start': True, 'target': {'host': host, 'name': name, 'intervalMs': 1000, 'timeoutMs': 1000, 'size': 32, 'threshold': 2, 'logMode': 'all', **k}})
def status(s): return {x['name']: (x['rt']['status'], x['rt']['sent'], x['rt']['lost']) for x in s['targets']}
LIC = {'accept': True, 'accepted': True, 'clauses': True, 'telemetry': False, 'usage': False}

def prova(kind):
    print(f'\n== {platform.platform()} {A}: {kind}', flush=True)
    T = tempfile.mkdtemp(prefix='wping'); exe, cli, data = install(kind, T)
    if not ok('programma al suo posto', os.path.exists(exe), exe): return
    r = run(cli, '127.0.0.1', '-n', '3'); ok('ping da terminale', r.returncode == 0 and '127.0.0.1' in r.text, r.text.replace('\n', ' | ')[:300])
    p = subprocess.Popen([exe, '-background'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    i = instance(data)
    if not ok('avvio', bool(i)): p.kill(); return
    f = client(i); n = len(LOG); f('license', LIC); s = f('state'); ok('condizioni accettate', s['accepted']); old = s['version']
    target(f, '127.0.0.1', 'Locale'); target(f, 'localhost', 'Nome'); target(f, '127.0.0.1', 'Porta chiusa', mode='tcp', port=9, screen=True, sound=True, desktop=True); target(f, '192.0.2.1', 'Assente'); target(f, '127.0.0.1', 'Porta', mode='tcp', port=7080)
    time.sleep(9); s = f('state'); st = status(s)
    ok('risponde', st['Locale'][0] == 'up' and st['Locale'][2] == 0, st['Locale']); ok('nome tradotto in indirizzo', st['Nome'][0] == 'up', st['Nome'])
    ok('porta TCP aperta', st['Porta'][0] == 'up', st['Porta']); ok('porta TCP chiusa segnalata', st['Porta chiusa'][0] == 'down', st['Porta chiusa'])
    # alcune reti di prova rispondono al posto di chiunque: l'indirizzo assente si controlla solo dove tace davvero
    print('     indirizzo assente:', st['Assente']); ok('avviso attivo', len(s['alarms']) > 0, len(s['alarms']))
    ok('registri scritti', bool(glob.glob(glob.escape(data) + '/log/**/*', recursive=True)))
    # avvio automatico
    r = f('settings', {'autostart': True})
    where = {'win': lambda: run('reg', 'query', r'HKCU\Software\Microsoft\Windows\CurrentVersion\Run', '/v', 'UniversalPing').returncode == 0,
             'mac': lambda: run('plutil', '-lint', os.path.expanduser('~/Library/LaunchAgents/com.wolmuti.universal-ping.plist')).returncode == 0,
             'linux': lambda: os.path.exists(os.path.expanduser('~/.config/autostart/universal-ping.desktop'))}[S]
    ok('avvio con il computer: si attiva', where(), str(r)[:120] if 'errore' in r else ''); f('settings', {'autostart': False}); ok('avvio con il computer: si toglie', not where())
    if S != 'linux': # finestra: aprire il programma una seconda volta mostra quella già attiva
        subprocess.Popen([exe], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL); time.sleep(12)
        ok('finestra aperta nel browser', os.path.isdir(data + '/finestra') and bool(os.listdir(data + '/finestra'))); shot(f'{S}-{A}-{kind}-finestra')
    # aggiornamento
    c = f('update/check', {}); r = f('update/install', {}); ok('aggiornamento avviato', 'errore' not in (r or {}), r)
    s = {}
    for _ in range(90):
        time.sleep(1)
        try:
            j = instance(data, 1)
            if j: f = client(j); s = f('state')
            if s.get('version') == V: break
        except (OSError, ValueError): pass
    if not ok(f'aggiornato da {old} a {V}', s.get('version') == V, s.get('version') or c):
        try: print(open(data + '/universal-ping.log', encoding='utf-8').read()[-1500:])
        except OSError: pass
    else:
        time.sleep(4); s = f('state'); st = status(s); ok('dopo l\'aggiornamento i ping riprendono', st.get('Locale', ('',))[0] == 'up' and len(st) == 5, st)
    ok('nessun dato oltre ai messaggi anonimi', all('127.0.0.1' not in x and '192.0.2.1' not in x for x in LOG[n:]), len(LOG) - n)
    f('quit', {}); time.sleep(3)
    # disinstallazione
    if kind == 'installer':
        b = os.path.dirname(exe); run(b + '\\uninstall.exe', '/S'); time.sleep(8)
        ok('disinstallato', not os.path.exists(exe)); ok('i dati restano', os.path.exists(data + '/impostazioni.json'))
        ok('voce di Windows tolta', run('reg', 'query', r'HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\UniversalPing').returncode != 0)
    elif kind in ('deb', 'rpm'):
        run(*(['dpkg', '-r'] if kind == 'deb' else ['rpm', '-e']), 'universal-ping'); ok('disinstallato', not os.path.exists(exe))
    if kind in ('installer', 'deb', 'rpm', 'app'): shutil.rmtree(data, ignore_errors=True)

if __name__ == '__main__':
    if S == 'win': sys.stdout.reconfigure(encoding='utf-8')
    w = http.server.ThreadingHTTPServer(('127.0.0.1', 7080), Site); threading.Thread(target=w.serve_forever, daemon=True).start()
    for k in KINDS:
        try: prova(k)
        except Exception as e:
            import traceback; traceback.print_exc(); bad.append(f'{k}: {e}')
    print('\nNON RIUSCITE: ' + ', '.join(bad) if bad else '\nTutto riuscito'); sys.exit(bool(bad))
