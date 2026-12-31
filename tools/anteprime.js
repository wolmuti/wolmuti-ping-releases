// Crea le immagini dei manuali con dati inventati: node tools/anteprime.js CARTELLA_PLAYWRIGHT
// Usa la vera interfaccia di web/ e risposte finte: nessun ping e nessun invio in rete.
const http = require('http'), fs = require('fs'), path = require('path');
const { chromium } = require(process.argv[2] || 'playwright');
const R = path.join(__dirname, '..'), W = R + '/web/', V = /version\s*=\s*"([^"]+)"/.exec(fs.readFileSync(R + '/main.go', 'utf8'))[1], now = Date.now();
const NAMES = { it: ['Router ufficio', 'Servizio esterno', 'Archivio', 'Sito', 'Stampante'], en: ['Office router', 'External service', 'Storage', 'Website', 'Printer'], fr: ['Routeur bureau', 'Service externe', 'Archives', 'Site', 'Imprimante'], pt: ['Router escritório', 'Serviço externo', 'Arquivo', 'Site', 'Impressora'], es: ['Router oficina', 'Servicio externo', 'Archivo', 'Sitio', 'Impresora'] };
const mk = (b, j, l, n = 230) => Array.from({ length: n }, (_, i) => [now - (n - i) * 1000, l(i) ? -1 : Math.max(.2, b + Math.sin(i / 9) * j + Math.abs(Math.sin(i * 7.3)) * j + (i % 61 === 40 ? b * 1.4 : 0))]);
function state(l, alarm, theme) {
  const D = { mode: 'icmp', port: 0, intervalMs: 1000, timeoutMs: 2000, size: 32, threshold: 1, repeatMin: 0, sound: true, screen: true, desktop: true, email: true, onUp: true, logMode: 'all', durationSec: 0, maxCount: 0 }, samples = {};
  const T = [['a', '192.168.1.1', 1000, mk(1.1, .5, () => 0), 'up'], ['b', '203.0.113.8', 1000, mk(14, 3, (i) => i === 200 || i === 201), 'up'], ['c', '192.168.1.20', 1000, mk(.9, .3, (i) => i > 207), 'down'], ['d', 'example.com', 5000, mk(31, 6, (i) => i === 80), 'up'], ['e', '192.168.1.45', 1000, [], 'idle']];
  const targets = T.map(([id, host, intervalMs, s, status], i) => { samples[id] = s; const o = s.map((p) => p[1]).filter((x) => x >= 0), lost = s.length - o.length; return { ...D, id, name: NAMES[l][i], host, intervalMs, rt: { running: status !== 'idle', status, ip: host.includes('e') ? '203.0.113.10' : host, last: s.length ? s.at(-1)[1] : -1, sent: s.length, lost, min: o.length ? Math.min(...o) : -1, max: o.length ? Math.max(...o) : -1, avg: o.length ? o.reduce((a, b) => a + b) / o.length : -1, jitter: .4, startedAt: status === 'idle' ? 0 : now - 230000, endsAt: i === 3 ? now + 2.9e7 : 0, downSince: status === 'down' ? now - 22000 : 0 } }; });
  return { version: V, lang: l, terms: 9, accepted: true, license: '', defaults: { ...D, email: false }, targets, samples, events: [], alarms: alarm ? [{ id: 'c', name: NAMES[l][2], host: '192.168.1.20', since: now - 22000 }] : [], dataDir: 'dati-data', portable: true, passNote: '', update: {},
    settings: { lang: l, theme, sound: 'alarm', resume: true, background: true, keepAwake: true, retentionDays: 90, installPing: true, smtp: { host: 'smtp.example.com', port: 587, security: 'starttls', user: 'avvisi@example.com', hasPassword: true, from: 'avvisi@example.com', to: 'nome@example.com', minGapMin: 5 } } };
}
let cur;
const TY = { '.svg': 'image/svg+xml', '.css': 'text/css', '.js': 'text/javascript', '.png': 'image/png', '.woff2': 'font/woff2', '.json': 'application/json', '.html': 'text/html' };
const srv = http.createServer((q, r) => { const u = q.url.split('?')[0]; if (u === '/api/state') return r.end(JSON.stringify(cur)); if (u.startsWith('/api')) return r.writeHead(204).end(); const f = W + (u === '/' ? 'index.html' : u.slice(1)); r.setHeader('content-type', TY[path.extname(f)] || 'text/plain'); r.end(fs.existsSync(f) ? fs.readFileSync(f) : ''); });
srv.listen(0, '127.0.0.1', async () => {
  const U = `http://127.0.0.1:${srv.address().port}/`, O = R + '/docs/img/'; fs.mkdirSync(O, { recursive: true });
  const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome', args: ['--no-sandbox'] });
  try {
    for (const l of Object.keys(NAMES)) {
      const p = await (await b.newContext({ viewport: { width: 1180, height: 760 }, deviceScaleFactor: 1.6, reducedMotion: 'reduce' })).newPage(); p.setDefaultTimeout(6000);
      const s = async (n) => { await p.waitForTimeout(400); await p.screenshot({ path: `${O}${l}-${n}.jpg`, type: 'jpeg', quality: 84 }); };
      cur = state(l, false, 'light'); await p.goto(U); await p.waitForSelector('.t1'); await s('ping');
      await p.click('[data-nav=addr]'); await s('addr'); await p.click('[data-nav=alerts]'); await s('alerts');
      await p.click('[data-nav=ping]'); await p.locator('#list [data-a=edit]').first().click(); await s('opt');
      cur = state(l, false, 'dark'); await p.goto(U); await p.waitForSelector('.t1'); await s('scuro');
      cur = state(l, true, 'light'); await p.goto(U); await p.waitForSelector('#alarm .disc'); await s('alarm');
      await p.context().close();
    }
  } catch (e) { console.error(e); process.exitCode = 1; }
  await b.close(); srv.close();
});
