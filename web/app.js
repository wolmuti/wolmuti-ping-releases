"use strict";
// Wolmuti Ping - interfaccia. Nessuna dipendenza esterna. I testi sono solo in web/lang/*.json.
let S = null, D = {}, page = "ping", sel = null, lang = "en";
const samples = {}; // id -> [[t, ms]]  ms < 0 = perso
const MAXS = 600;
const LANGS = [["it", "Italiano"], ["en", "English"], ["fr", "Français"], ["pt", "Português"], ["es", "Español"]];
// Quando i video sono pronti: aggiungere qui gli indirizzi, uno per lingua, es. { it: "https://…" }.
const VIDEO = [{ k: "video_start", url: {} }, { k: "video_alert", url: {} }, { k: "video_import", url: {} }];
const $ = (q, r = document) => r.querySelector(q), $$ = (q, r = document) => [...r.querySelectorAll(q)];
const T = (k, v) => (D[k] ?? k).replace(/\{(\w+)\}/g, (m, n) => (v && n in v ? v[n] : m));
const N = (k, n, v) => T(k + (n === 1 ? "_1" : "_n"), { n: num(n), ...v });
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const E = (k, v) => esc(T(k, v));
const P = {
  pulse: "M3 12h4l3-7 4 14 3-7h4", list: "M4 6h16M4 12h16M4 18h10", bell: "M6 17V11a6 6 0 0 1 12 0v6l2 2H4zM10 21h4", log: "M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6",
  video: "M3 5h18v14H3zM10 9l5 3-5 3z", gear: "M4 7h10m4 0h2M4 17h2m4 0h10M16 5v4M8 15v4", chat: "M4 5h16v11H10l-5 4v-4H4z", power: "M12 3v9M6 6a8 8 0 1 0 12 0",
  plus: "M12 5v14M5 12h14", up: "M12 16V4M7 9l5-5 5 5M4 21h16", down: "M12 3v12M7 11l5 5 5-5M4 21h16", play: "M7 4l13 8-13 8z", stop: "M6 6h12v12H6z", edit: "M4 20h4L19 9l-4-4L4 16z", trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13",
};
const ic = (n) => `<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="${P[n]}"/></svg>`;

async function api(path, body, method) {
  let r;
  try { r = await fetch("api/" + path, body !== undefined || method ? { method: method || "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body ?? {}) } : {}); } catch { throw new Error(T("err_app_gone")); }
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || "HTTP " + r.status);
  return j;
}
const SEGNO = { ok: "✓ ", av: "! ", er: "× " };
const box = (c, h) => `<div class="x ${c}" role="${c === "er" ? "alert" : "status"}">${SEGNO[c]}${h}</div>`;
const tag = (c, h) => `<span class="tag ${c}">${SEGNO[c] || ""}${h}</span>`;
function toast(m, c = "av") { const d = document.createElement("div"); d.className = "x " + c; d.textContent = SEGNO[c] + m; $("#toasts").append(d); setTimeout(() => d.remove(), 5000); }
const act = async (fn) => { try { return await fn(); } catch (e) { toast(e.message, "er"); } };

/* ---------- formati ---------- */
const loc = () => ({ it: "it-IT", en: "en-GB", fr: "fr-FR", pt: "pt-PT", es: "es-ES" })[lang];
const num = (v, d = 0) => Number(v).toLocaleString(loc(), { maximumFractionDigits: d, useGrouping: v >= 10000 });
const ms = (v) => (v == null || v < 0 ? "–" : v < 10 ? v.toLocaleString(loc(), { minimumFractionDigits: 1, maximumFractionDigits: 1 }) + " ms" : num(Math.round(v)) + " ms");
const pct = (v) => num(v, v < 1 && v > 0 ? 2 : 1) + "%";
const clock = (x) => new Date(x).toLocaleTimeString(loc());
const dt = (x) => new Date(x).toLocaleString(loc(), { day: "2-digit", month: "2-digit", year: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit" });
function dur(s) {
  s = Math.max(0, Math.floor(s));
  const g = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60), x = s % 60;
  if (g) return `${g} ${T("day_short")} ${h} h`; if (h) return `${h} h ${m} min`; if (m) return `${m} min ${x} s`; return `${x} s`;
}
const every = (x) => (x < 1000 ? x + " ms" : num(x / 1000, 1) + " s");
const DUR = () => [[0, T("unlimited")], [60, "1 min"], [300, "5 min"], [900, "15 min"], [3600, N("hours", 1)], [28800, N("hours", 8)], [86400, N("hours", 24)], [604800, N("days", 7)], [-1, T("custom")]];
const INT = [200, 500, 1000, 2000, 5000, 10000, 30000, 60000, 300000];
const opts = (a, v) => a.map(([k, l]) => `<option value="${esc(k)}"${String(k) === String(v) ? " selected" : ""}>${esc(l)}</option>`).join("");
const stText = (s) => T("st_" + (["up", "down", "warn", "error", "wait", "done"].includes(s) ? s : "idle"));

/* ---------- struttura ---------- */
const NAV = [["ping", "pulse"], ["addr", "list"], ["alerts", "bell"], 0, ["log", "log"], ["guide", "video"], ["settings", "gear"], ["support", "chat"], ["quit", "power"]];
const dark = () => document.documentElement.dataset.theme === "dark";
const mark = () => "img/wolmuti-simbolo-" + (dark() ? "scuro" : "chiaro") + ".png";
function shell() {
  document.documentElement.lang = lang === "pt" ? "pt-PT" : lang;
  $("#app").innerHTML = `<div class="app"><div id="upd"></div><div class="cor"><aside><div class="nome"><img class="logo" src="${mark()}" alt="Wolmuti"><b class="m">Wolmuti Ping</b></div>
  <nav aria-label="${E("menu")}">${NAV.map((n) => (n ? `<button data-nav="${n[0]}"${n[0] === "support" ? ' class="fine"' : ""}>${ic(n[1])}<span>${E("nav_" + n[0])}</span>${n[0] === "ping" ? '<span class="cnt" id="cnt" hidden></span>' : ""}</button>` : "<hr>")).join("")}</nav></aside><main id="main" tabindex="-1"></main></div>
  <footer class="pie"><span>${E("version")} ${esc(S.version)} · <span id="fu"></span></span><label>${E("language")}: <select id="flang">${opts(LANGS, lang)}</select></label></footer></div>`;
  $("#flang").onchange = (e) => setLang(e.target.value);
  updBar();
}
async function setLang(v) { if (await save({ lang: v })) { await reload(); shell(); go(page); } }
let later = "";
function updBar() {
  const u = S.update, e = $("#upd"); if (!e) return;
  const on = u && u.available;
  $("#fu").textContent = T(on ? "upd_ready_short" : u && u.version ? "upd_latest_short" : "beta_short");
  e.innerHTML = on && (u.busy || later !== u.version) ? `<div class="upd"><span>${E("upd_ready", { v: u.version })}</span><button class="btn" data-a="upd-install"${u.busy ? " disabled" : ""}>${u.busy ? esc(u.status || "…") : E("upd_now")}</button>${u.busy ? "" : `<button class="btn s" data-a="upd-later">${E("upd_later")}</button>`}</div>` : "";
}
const PAG = {};
function go(p) {
  if (p === "quit") return confirmBox(T("quit_t"), T("quit_x"), T("nav_quit"), async () => { await act(() => api("quit", {})); closed(); });
  page = p; $$("nav [data-nav]").forEach((b) => (b.dataset.nav === p ? b.setAttribute("aria-current", "page") : b.removeAttribute("aria-current")));
  PAG[p](); $("#main").scrollTop = 0;
}
function closed() { document.body.innerHTML = `<div class="vuoto"><h1>Wolmuti Ping</h1><p>${E("closed")}</p></div>`; window.close(); }
const testa = (k, r = "") => `<div class="cima"><h1>${E(k)}</h1>${r}</div>`;
const card = (h, x) => `<section class="card">${h ? `<h2>${h}</h2>` : ""}${x}</section>`;
function confirmBox(title, text, yes, fn, danger) {
  modal(`<h1>${esc(title)}</h1><p>${esc(text)}</p><div class="az destra"><button class="btn s" data-a="close">${E("cancel")}</button><button class="btn${danger ? " r" : ""}" id="yes">${esc(yes)}</button></div>`, "picc");
  $("#yes").onclick = () => { closeModal(); fn(); };
  if (danger) $("#modal [data-a=close]").focus();
}
let back = null;
function modal(h, cls = "") {
  back = document.activeElement; $("#app").inert = true;
  $("#modal").innerHTML = `<div class="ov ${cls}"><div class="box ${cls}" role="dialog" aria-modal="true" aria-labelledby="mt">${h.replace("<h1", '<h1 id="mt"')}</div></div>`;
  const f = $("#modal input:not([type=checkbox]),#modal textarea,#modal .btn:not(.s):not(.r)"); f && f.focus();
}
function closeModal() { $("#modal").innerHTML = ""; $("#app").inert = false; back && back.isConnected && back.focus(); }

/* ---------- ping ---------- */
PAG.ping = () => {
  $("#main").innerHTML = `<div>${testa("nav_ping", `<span class="beta">BETA</span>`)}
  <form class="card" id="quick"><div class="rapido"><label class="campo">${E("ping_to")}<input name="host" required placeholder="${E("ph_host")}" autocomplete="off" spellcheck="false"></label>
  <label class="campo">${E("every")}<select name="interval">${opts(INT.map((x) => [x, every(x)]), 1000)}</select></label><label class="campo">${E("for_long")}<select name="dur">${opts(DUR(), 0)}</select></label>
  <div class="az"><button class="btn">${ic("play")}${E("start")}</button><button type="button" class="btn s" data-a="new">${E("options")}</button></div></div></form><div id="stage"></div></div>`;
  $(".cima h1").append($(".cima .beta"));
  $("#quick").onsubmit = (e) => {
    e.preventDefault(); const f = e.target, c = { ...S.defaults, host: f.host.value.trim(), name: "", intervalMs: +f.interval.value, durationSec: +f.dur.value };
    if (c.durationSec === -1) return editTarget({ ...c, durationSec: 7200 });
    act(async () => { const r = await api("targets", { target: c, start: true }); sel = r.id; f.host.value = ""; await reload(); PAG.ping(); });
  };
  drawStage();
};
const vuoto = () => `<div class="vuoto"><h2>${E("empty_t")}</h2><p>${E("empty_x")}</p><div class="az"><button class="btn s" data-nav="addr">${ic("plus")}${E("add_many")}</button><button class="btn s" data-a="import">${ic("up")}${E("import")}</button></div></div>`;
function drawStage() {
  const L = S.targets, e = $("#stage"); e.style.cssText = "display:grid;gap:16px";
  if (!L.length) { e.innerHTML = card("", vuoto()); return; }
  if (!L.some((x) => x.id === sel)) sel = L[0].id;
  e.innerHTML = `<div class="ping"><section class="card" id="det"></section><section class="card"><div class="testal"><input type="checkbox" id="pickall" aria-label="${E("select_all")}" title="${E("select_all")}"><h2 id="sum"></h2><span class="az" id="pickbar"></span></div><div id="list">${L.map((x) => row(x)).join("")}</div></section></div>
  ${card(E("times"), `<div class="lower"><div class="chart"><canvas id="big" role="img" aria-label="${E("times_alt")}"></canvas><div class="tip" id="tip"></div></div><pre class="con" id="con" tabindex="0" aria-label="${E("live")}"></pre></div><div class="num" id="facts"></div>`)}`;
  wireList(() => { drawDet(); tick(); }); drawDet(); tick();
}
const row = (x) => `<div class="t1" data-id="${x.id}" tabindex="0"><label class="pk"><input type="checkbox" data-pick="${x.id}"${picked.has(x.id) ? " checked" : ""} aria-label="${E("select")} ${esc(x.name || x.host)}"></label><span class="pun"></span><div class="chi"><b>${esc(x.name || x.host)}</b><span data-f="sub"></span></div><canvas aria-hidden="true"></canvas><div class="v" data-f="v"></div><div class="az"></div></div>`;
function wireList(pick) {
  $$("#list .t1").forEach((r) => { r.onclick = (ev) => { if (ev.target.closest("button,.pk")) return; sel = r.dataset.id; pick(); }; r.onkeydown = (ev) => { if (ev.key === "Enter" && ev.target === r) r.onclick(ev); }; });
  wirePick();
}
function wirePick() {
  $("#pickall").onchange = (ev) => { picked = new Set(ev.target.checked ? S.targets.map((x) => x.id) : []); $$("[data-pick]").forEach((c) => (c.checked = ev.target.checked)); tick(); };
  $$("[data-pick]").forEach((c) => (c.onchange = () => { picked = new Set($$("[data-pick]").filter((k) => k.checked).map((k) => k.dataset.pick)); tick(); }));
}
// Gli indirizzi spuntati: i pulsanti sopra l'elenco agiscono solo su questi. Non c'è un comando per tutti (richiesta di Alex).
let picked = new Set();
function pickTick(L) {
  picked = new Set(L.filter((x) => picked.has(x.id)).map((x) => x.id));
  const K = L.filter((x) => picked.has(x.id)), off = K.filter((x) => !x.rt.running).length, on = K.length - off, a = $("#pickall"); if (!a) return;
  a.checked = K.length === L.length && !!L.length; a.indeterminate = K.length > 0 && K.length < L.length;
  put($("#pickbar"), K.length ? `<small>${N("selected", K.length)}</small><button class="btn s" data-a="pick-start"${off ? "" : " disabled"}>${ic("play")}${E("start")}</button><button class="btn s" data-a="pick-stop"${on ? "" : " disabled"}>${ic("stop")}${E("stop")}</button>${page === "addr" ? `<button class="btn r" data-a="pick-del">${ic("trash")}${E("remove")}</button>` : ""}` : `<small>${E("pick_hint")}</small>`);
}
const put = (e, h) => { if (e && e._h !== h) { e._h = h; e.innerHTML = h; } };
function timeText(x) {
  const r = x.rt, now = Date.now();
  if (r.downSince) return `<span class="rosso">${E("down_for", { d: dur((now - r.downSince) / 1000) })}</span>`;
  if (!r.running) return r.startedAt ? E("ran", { d: dur((r.stoppedAt - r.startedAt) / 1000) }) : E("never_started");
  if (r.endsAt) return E("left", { d: dur((r.endsAt - now) / 1000) });
  if (x.maxCount) return `${num(r.sent)} / ${num(x.maxCount)} ping`;
  return E("running_for", { d: dur((now - r.startedAt) / 1000) });
}
const hostOf = (x) => esc(x.host) + (x.mode === "tcp" ? ", TCP " + x.port : "");
function tick() {
  if (!S) return; const L = S.targets;
  if (page === "addr") { for (const x of L) put($(`[data-st="${x.id}"]`), tag(x.rt.downSince || x.rt.status === "error" ? "er" : x.rt.status === "warn" ? "av" : x.rt.status === "up" ? "ok" : "nn", E("st_" + (x.rt.status || "idle")))); return pickTick(L); }
  if (page !== "ping" || !$("#list")) return;
  const on = L.filter((x) => x.rt.running), dn = L.filter((x) => x.rt.downSince);
  put($("#sum"), dn.length ? `<span class="rosso">${N("sum_down", dn.length)}</span>` : on.length ? N("sum_up", on.length) : E("sum_stopped"));
  for (const x of L) {
    const e = $(`#list [data-id="${x.id}"]`); if (!e) continue; const r = x.rt;
    e.className = `t1 ${r.status}${x.id === sel ? " sel" : ""}`; $(".pun", e).title = stText(r.status);
    put($("[data-f=sub]", e), r.downSince ? timeText(x) : (x.name || x.mode === "tcp" ? hostOf(x) + ", " : "") + esc(stText(r.status).toLowerCase()) + (r.running && (r.endsAt || x.maxCount) ? ", " + timeText(x) : ""));
    put($("[data-f=v]", e), `${r.downSince ? "–" : ms(r.last)}<small>${r.sent ? E("lost_pct", { p: pct((100 * r.lost) / r.sent) }) : ""}</small>`);
    put($(".az", e), `<button class="btn s" data-a="${r.running ? "stop" : "start"}" data-id="${x.id}" aria-label="${E(r.running ? "stop" : "start")} ${esc(x.name || x.host)}">${ic(r.running ? "stop" : "play")}${E(r.running ? "stop" : "start")}</button><button class="btn s" data-a="edit" data-id="${x.id}" title="${E("options")}" aria-label="${E("options")} ${esc(x.name || x.host)}">${ic("gear")}</button>`);
    bars($("canvas", e), samples[x.id] || []);
  }
  pickTick(L); detTick();
}
function prep(c) { const d = devicePixelRatio || 1, w = c.clientWidth, h = c.clientHeight; if (c.width !== Math.round(w * d) || c.height !== Math.round(h * d)) { c.width = Math.round(w * d); c.height = Math.round(h * d); } const g = c.getContext("2d"); g.setTransform(d, 0, 0, d, 0, 0); g.clearRect(0, 0, w, h); return [g, w, h]; }
const css = (v) => getComputedStyle(document.documentElement).getPropertyValue(v).trim();
function line(g, a, X, Y, col, w) { g.strokeStyle = col; g.lineWidth = w; g.lineJoin = "round"; g.beginPath(); let pen = false; a.forEach((p, i) => { if (p[1] < 0) { pen = false; return; } pen ? g.lineTo(X(i), Y(p[1])) : g.moveTo(X(i), Y(p[1])); pen = true; }); g.stroke(); }
function bars(c, all) {
  if (!c || !c.clientWidth) return; const [g, w, h] = prep(c), n = 30, st = w / n, a = all.slice(-n), m = Math.max(1, ...a.map((p) => p[1])); g.lineCap = "round"; g.lineWidth = Math.max(2, st - 2);
  for (let i = 0; i < n; i++) { const p = a[a.length - n + i], X = (i + 0.5) * st, k = !p ? 0 : p[1] < 0 ? 1 : 0.12 + 0.6 * (p[1] / m); g.strokeStyle = css(!p ? "--linea" : p[1] < 0 ? "--er" : "--graf"); g.beginPath(); g.moveTo(X, h - 2); g.lineTo(X, h - 2 - k * (h - 6)); g.stroke(); }
}
// Il quadrante: gli ultimi 60 ping come tacche di un orologio. Lunghezza = tempo di risposta, rossa e intera = perso.
function dial(x) {
  const c = $("#dial"); if (!c) return; const [g, w, h] = prep(c), R = w / 2, a = samples[x.id] || [], n = 60, last = a.slice(-n), m = Math.max(1, ...last.map((p) => p[1])) * 1.05, tot = x.rt.sent || a.length; g.translate(R, h / 2);
  const r0 = R * 0.68, r1 = R * 0.96; g.lineCap = "round"; g.lineWidth = Math.max(3, R * 0.03);
  for (let i = 0; i < n; i++) { const slot = (((tot - 1 - i) % n) + n) % n, p = last[last.length - 1 - i], an = (slot / n) * Math.PI * 2 - Math.PI / 2, f = !p ? 0.02 : p[1] < 0 ? 1 : 0.15 + 0.65 * (p[1] / m); g.strokeStyle = css(!p ? "--linea" : p[1] < 0 ? "--er" : "--graf"); g.beginPath(); g.moveTo(Math.cos(an) * r0, Math.sin(an) * r0); g.lineTo(Math.cos(an) * (r0 + (r1 - r0) * f), Math.sin(an) * (r0 + (r1 - r0) * f)); g.stroke(); }
  if (last.length) { const an = (((((tot - 1) % n) + n) % n) / n) * Math.PI * 2 - Math.PI / 2; g.fillStyle = css("--testo"); g.beginPath(); g.arc(Math.cos(an) * (r0 - 11), Math.sin(an) * (r0 - 11), 3.5, 0, 7); g.fill(); }
}
let hover = null;
function drawDet() {
  const x = S.targets.find((y) => y.id === sel), e = $("#det"); if (!e || !x) return;
  e.innerHTML = `<h2 class="centro">${esc(x.name || x.host)}</h2><div class="quad"><canvas id="dial" role="img" aria-label="${E("dial_alt")}"></canvas><div class="in"><div id="bn"></div><div class="tm" id="tm"></div></div></div><p class="t centro">${E("dial_legend")}</p><div class="az centro"><button class="btn s" data-a="reset" data-id="${x.id}">${E("reset")}</button><a class="btn s" href="api/report?id=${x.id}" target="_blank" rel="noopener">${E("report")}</a></div>`;
  $("#big").onmousemove = (ev) => { hover = ev.offsetX; big(x); }; $("#big").onmouseleave = () => { hover = null; $("#tip").style.display = "none"; big(x); };
  $("#con")._n = -1; detTick();
}
function detTick() {
  const x = S.targets.find((y) => y.id === sel); if (!x || !$("#dial")) return; const r = x.rt, lost = r.downSince || (r.sent && r.last < 0);
  dial(x);
  put($("#bn"), lost ? `<div class="big no">${E("st_down")}</div>` : r.sent ? `<div class="big">${ms(r.last).replace(" ms", "")}<small>${E("millis")}</small></div>` : `<div class="big">–</div>`);
  put($("#tm"), r.error ? esc(r.error) : timeText(x));
  put($("#facts"), [["sent", num(r.sent)], ["lost", num(r.lost)], ["min", ms(r.min)], ["avg", ms(r.avg)], ["max", ms(r.max)], ["jitter", ms(r.jitter)]].map(([a, b]) => `<div><small>${E(a)}</small><b>${b}</b></div>`).join(""));
  const a = samples[x.id] || [], c = $("#con"), last = a.length ? a[a.length - 1][0] : 0;
  if (c._n !== last) { const at = c.scrollTop + c.clientHeight >= c.scrollHeight - 24 || c._n === -1; c._n = last; c.innerHTML = a.slice(-120).map((p) => (p[1] < 0 ? `<span class="no">${clock(p[0])}  × ${E("no_reply")}</span>` : `${clock(p[0])}  ${esc(r.ip || x.host)}  ${ms(p[1])}`)).join("\n"); if (at) c.scrollTop = c.scrollHeight; }
  big(x);
}
function big(x) {
  const c = $("#big"); if (!c) return; const [g, w, h] = prep(c), a = (samples[x.id] || []).slice(-240), L = 56, B = 20, W = w - L - 8, H = h - B - 6;
  const raw = Math.max(1, ...a.map((p) => p[1])) * 1.15, mag = 10 ** Math.floor(Math.log10(raw)), top = [1, 2, 5, 10].map((k) => k * mag).find((k) => k >= raw), n = Math.max(60, a.length), X = (i) => L + W - (a.length - 1 - i) * (W / (n - 1)), Y = (v) => 6 + H - (v / top) * H;
  g.font = "12px Inter,sans-serif"; g.fillStyle = css("--tenue"); g.strokeStyle = css("--linea"); g.lineWidth = 1; g.textAlign = "right"; g.textBaseline = "middle";
  for (const k of [0, 0.5, 1]) { const y = Math.round(Y(top * k)) + 0.5; g.beginPath(); g.moveTo(L, y); g.lineTo(L + W, y); g.stroke(); g.fillText(num(top * k, 1) + " ms", L - 6, y); }
  if (!a.length) return; g.textBaseline = "alphabetic"; g.fillText(clock(a[a.length - 1][0]), L + W, h - 3); if (X(0) < L + W - 150) { g.textAlign = "left"; g.fillText(clock(a[0][0]), X(0), h - 3); }
  g.fillStyle = css("--er"); a.forEach((p, i) => { if (p[1] < 0) g.fillRect(X(i) - 1, 6, 2, H); }); line(g, a, X, Y, css("--graf"), 2);
  if (hover != null) { const i = Math.max(0, Math.min(a.length - 1, Math.round(a.length - 1 - (L + W - hover) / (W / (n - 1))))), p = a[i], px = X(i); g.strokeStyle = css("--tenue"); g.lineWidth = 1; g.beginPath(); g.moveTo(px, 6); g.lineTo(px, 6 + H); g.stroke(); const Q = $("#tip"); Q.style.display = "block"; Q.style.left = Math.min(w - 90, Math.max(90, px)) + "px"; Q.style.top = (p[1] < 0 ? 40 : Math.max(38, Y(p[1]))) + "px"; Q.textContent = clock(p[0]) + ", " + (p[1] < 0 ? T("st_warn").toLowerCase() : ms(p[1])); if (p[1] >= 0) { g.fillStyle = css("--graf"); g.beginPath(); g.arc(px, Y(p[1]), 4, 0, 7); g.fill(); } }
}

/* ---------- indirizzi ---------- */
PAG.addr = () => {
  const L = S.targets;
  $("#main").innerHTML = `<div>${testa("nav_addr", `<small>${E("addr_count", { n: L.length, m: 200 })}</small>`)}<section class="card" id="addc"></section>
  <section class="card"><div class="testal">${L.length ? `<input type="checkbox" id="pickall" aria-label="${E("select_all")}" title="${E("select_all")}">` : ""}<h2>${E("addr_list")}</h2><span class="az" id="pickbar"></span></div>${L.length ? L.map((x) => `<div class="riga"><label class="pk"><input type="checkbox" data-pick="${x.id}"${picked.has(x.id) ? " checked" : ""} aria-label="${E("select")} ${esc(x.name || x.host)}"></label><div class="chi"><b>${esc(x.name || x.host)}</b> <span data-st="${x.id}"></span><br><small>${hostOf(x)}, ${E("every_x", { x: every(x.intervalMs) })}</small></div><div class="az"><button class="btn s" data-a="edit" data-id="${x.id}" aria-label="${E("options")} ${esc(x.name || x.host)}">${ic("gear")}${E("options")}</button><button class="btn s" data-a="del" data-id="${x.id}" aria-label="${E("remove")} ${esc(x.name || x.host)}">${ic("trash")}${E("remove")}</button></div></div>`).join("") : `<p class="vuoto">${E("empty_t")}</p>`}
  <div class="az"><a class="btn s" href="api/targets.csv">${ic("down")}${E("export_list")}</a></div></section></div>`;
  addForm($("#addc"), false); if (L.length) wirePick(); tick();
};
function addForm(host, file) {
  let rows = null, timer = 0, seq = 0;
  host.innerHTML = `<form id="imp">${file ? `<h1>${E("import")}</h1><p>${E("import_x")}</p><button type="button" class="btn s" id="pickf">${ic("up")}${E("choose_file")}</button> <span class="t" id="fname"></span><input type="file" id="file" accept=".csv,.txt,.tsv,.xlsx,text/plain,text/csv" aria-label="${E("choose_file")}" hidden>` : `<h2>${E("add")}</h2><label class="campo">${E("one_per_line")}<textarea name="text" rows="3" spellcheck="false" placeholder="192.168.1.1; ${E("ph_router")}&#10;example.com"></textarea></label>`}
  <div class="prev" id="prev" tabindex="-1"></div><div id="ie"></div><div class="campi" style="margin-top:14px"><label class="campo">${E("ping_every")}<select name="interval">${opts(INT.map((x) => [x, every(x)]), 1000)}</select></label><label class="campo">${E("for_long")}<select name="dur">${opts(DUR().slice(0, -1), 0)}</select></label></div>
  <label class="c"><input type="checkbox" name="start" checked><span>${E("start_now")}</span></label><div class="az${file ? " destra" : ""}">${file ? `<button type="button" class="btn s" data-a="close">${E("cancel")}</button>` : ""}<button class="btn" id="impok" disabled>${E("add")}</button>${file ? "" : `<button type="button" class="btn s" data-a="import">${ic("up")}${E("import")}</button>`}</div></form>`;
  const f = $("#imp", host), pv = $("#prev", host), er = $("#ie", host), ok = $("#impok", host), key = (x) => x.host.toLowerCase() + (x.mode === "tcp" ? ":" + x.port : ""), have = new Set(S.targets.map(key));
  const none = () => { rows = null; pv.innerHTML = er.innerHTML = ""; ok.disabled = true; ok.textContent = T("add"); };
  const read = async (name, bytes) => {
    const my = ++seq; let s = ""; for (let i = 0; i < bytes.length; i += 8192) s += String.fromCharCode(...bytes.subarray(i, i + 8192));
    let r = null, e1 = ""; try { r = (await api("import/read", { name, data: btoa(s) })).rows; } catch (e) { e1 = e.message; }
    if (my !== seq || !pv.isConnected) return; none(); if (!r) { er.innerHTML = box("er", esc(e1)); return; }
    rows = r; const seen = new Set(have); let n = 0;
    const L = r.map((x) => { let st = ""; if (x.error) st = `<span class="rosso">× ${E("row_error", { n: x.line, e: x.error })}</span>`; else if (seen.has(key(x))) st = `<small>${E("already")}</small>`; else { seen.add(key(x)); n++; st = x.intervalMs ? E("every_x", { x: every(x.intervalMs) }) : ""; } return `<tr><td>${esc(x.host)}${x.mode === "tcp" ? ":" + x.port : ""}</td><td>${esc(x.name)}</td><td class="largo">${st}</td></tr>`; });
    pv.innerHTML = `<table>${L.slice(0, 300).join("")}</table>${L.length > 300 ? `<small>+ ${L.length - 300}</small>` : ""}`; ok.disabled = !n; ok.textContent = n ? N("add_x", n) : T("nothing_new");
  };
  if (file) { const i = $("#file", host); $("#pickf", host).onclick = () => i.click(); i.onchange = async () => { const x = i.files[0]; if (!x) return; if (x.size > 8e6) return (er.innerHTML = box("er", E("file_big"))); $("#fname", host).textContent = x.name; await read(x.name, new Uint8Array(await x.arrayBuffer())); }; }
  else f.text.oninput = () => { clearTimeout(timer); timer = setTimeout(() => { if (f.text.value.trim()) return read("testo.txt", new TextEncoder().encode(f.text.value)); seq++; none(); }, 250); };
  f.onsubmit = async (e) => {
    e.preventDefault(); if (!rows || ok.disabled) return;
    try { const r = await api("import", { rows, base: { ...S.defaults, intervalMs: +f.interval.value, durationSec: +f.dur.value }, start: f.start.checked }); if (file) closeModal(); if (r.id) sel = r.id; await reload(); go("ping"); toast(N("added", r.added) + (r.skipped ? " " + N("skipped", r.skipped) : ""), "ok"); } catch (x) { er.innerHTML = box("er", esc(x.message)); }
  };
}

/* ---------- opzioni di un indirizzo ---------- */
function editTarget(x) {
  const isNew = !x.id, d = x.durationSec, std = DUR().some(([k]) => k === d) && !x.maxCount, U = [[1, T("u_s")], [60, T("u_m")], [3600, T("u_h")], [86400, T("u_d")], ["n", T("u_n")]];
  let u = 1; for (const k of [86400, 3600, 60]) if (d && d % k === 0) { u = k; break; } if (x.maxCount) u = "n";
  const ck = (n, v, l) => `<label class="c"><input type="checkbox" name="${n}"${v ? " checked" : ""}><span>${l}</span></label>`;
  modal(`<form id="ed"><h1>${isNew ? E("new_addr") : E("opt_of", { n: x.name || x.host })}</h1><div class="campi">
  <label class="campo">${E("ip_or_name")}<input name="host" required value="${esc(x.host)}" spellcheck="false"></label><label class="campo">${E("label")}<input name="name" maxlength="60" value="${esc(x.name)}"></label>
  <label class="campo">${E("check_type")}<select name="mode">${opts([["icmp", "Ping (ICMP)"], ["tcp", T("tcp_port")]], x.mode)}</select></label><label class="campo" id="fp">${E("port")}<input name="port" type="number" min="1" max="65535" value="${x.port || 443}"></label></div>
  <h2>${E("dur_freq")}</h2><div class="campi"><label class="campo">${E("for_long")}<select name="dur">${opts(DUR(), std ? d : -1)}</select></label>
  <label class="campo cu">${E("amount")}<input name="qn" type="number" min="1" max="100000000" value="${x.maxCount || (d ? d / u : 2)}"></label><label class="campo cu">${E("unit")}<select name="qu">${opts(U, u)}</select></label>
  <label class="campo">${E("ping_every_ms")}<input name="interval" type="number" min="200" max="3600000" value="${x.intervalMs}"></label><label class="campo">${E("timeout_ms")}<input name="timeout" type="number" min="100" max="60000" value="${x.timeoutMs}"></label><label class="campo" id="fs">${E("size_b")}<input name="size" type="number" min="0" max="1472" value="${x.size}"></label></div>
  <h2>${E("when_alert")}</h2><div class="campi"><label class="campo">${E("alert_after")}<input name="thr" type="number" min="1" max="1000" value="${x.threshold}"></label><label class="campo">${E("repeat_min")}<input name="rep" type="number" min="0" max="1440" value="${x.repeatMin}"></label></div>
  <div class="campi" style="gap:0 14px;margin-top:6px">${ck("sound", x.sound, E("ch_sound"))}${ck("screen", x.screen, E("ch_screen"))}${ck("desktop", x.desktop, E("ch_desktop"))}${ck("email", x.email, E(S.settings.smtp.host ? "ch_email" : "ch_email_off"))}${ck("onUp", x.onUp, E("ch_up"))}</div>
  <h2>${E("nav_log")}</h2><label class="campo">${E("what_save")}<select name="log">${opts([["all", T("save_all")], ["lost", T("save_lost")]], x.logMode)}</select></label>
  <div id="ee"></div><div class="az destra"><button type="button" class="btn s" data-a="close">${E("cancel")}</button><button class="btn s" value="0">${E("save")}</button><button class="btn" value="1">${ic("play")}${E("save_start")}</button></div></form>`);
  const f = $("#ed"), sy = () => { $$(".cu", f).forEach((e) => (e.hidden = f.dur.value !== "-1")); $("#fp").hidden = f.mode.value !== "tcp"; $("#fs").hidden = f.mode.value === "tcp"; }; f.onchange = sy; sy();
  f.onsubmit = async (e) => {
    e.preventDefault(); const cu = f.dur.value === "-1", cnt = cu && f.qu.value === "n";
    const c = { id: x.id || "", host: f.host.value.trim(), name: f.name.value.trim(), mode: f.mode.value, port: +f.port.value, durationSec: cnt ? 0 : cu ? f.qn.value * f.qu.value : +f.dur.value, maxCount: cnt ? +f.qn.value : 0, intervalMs: +f.interval.value, timeoutMs: +f.timeout.value, size: +f.size.value, threshold: +f.thr.value, repeatMin: +f.rep.value, sound: f.sound.checked, screen: f.screen.checked, desktop: f.desktop.checked, email: f.email.checked, onUp: f.onUp.checked, logMode: f.log.value };
    const run = !e.submitter || e.submitter.value === "1";
    try { const r = await api("targets", { target: c, start: run }); sel = r.id; closeModal(); await reload(); go(run ? "ping" : page); } catch (er) { $("#ee").innerHTML = box("er", esc(er.message)); }
  };
}

/* ---------- registro ---------- */
const evTag = (v) => { const k = ["start", "stop", "done", "down", "up", "error", "sleep", "mail"].includes(v.type) ? E("ev_" + v.type) : esc(v.type); return tag({ down: "er", error: "er", up: "ok", sleep: "av", mail: "av" }[v.type] || "nn", k); };
PAG.log = async () => {
  const f = [["", T("f_all")], ["bad", T("f_bad")], ["up", T("f_up")], ["run", T("f_run")]];
  $("#main").innerHTML = `<div>${testa("nav_log", `<label class="campo" style="width:230px"><select id="fil" aria-label="${E("show")}">${opts(f, evFil)}</select></label>`)}
  <section class="card"><div class="sc"><table><thead><tr><th>${E("when")}</th><th>${E("address")}</th><th>${E("event")}</th><th>${E("details")}</th></tr></thead><tbody id="evs"></tbody></table></div><div class="az"><a class="btn s" href="api/events.csv">${ic("down")}${E("export_events")}</a></div></section>
  ${card(E("ping_files"), `<p class="t">${E("ping_files_x")} ${S.settings.retentionDays ? N("files_deleted", S.settings.retentionDays) : ""}</p><div class="sc" id="files"></div><div class="az"><button class="btn s" data-a="open-logs">${E("open_folder")}</button></div>`)}</div>`;
  $("#fil").onchange = (e) => { evFil = e.target.value; drawEvents(); };
  drawEvents(); const r = await act(() => api("logs")); if (!r || !$("#files")) return;
  $("#files").innerHTML = r.files.length ? `<table>${r.files.slice(0, 200).map((f) => `<tr><td class="largo"><a href="api/logs/file?name=${encodeURIComponent(f.name)}">${esc(f.name)}</a></td><td class="n">${num(f.size / 1024, 1)} KB</td></tr>`).join("")}</table>` : `<p class="t">${E("no_files")}</p>`;
};
let evFil = "";
const EVF = { bad: ["down", "error", "mail", "sleep"], up: ["up"], run: ["start", "stop", "done"] };
function drawEvents() { const e = $("#evs"); if (!e) return; const L = S.events.filter((v) => !evFil || EVF[evFil].includes(v.type)); e.innerHTML = L.length ? L.map((v) => `<tr><td>${dt(v.t)}</td><td class="largo">${esc(v.name)}</td><td>${evTag(v)}</td><td class="largo">${esc(v.text)}</td></tr>`).join("") : `<tr><td colspan="4" class="vuoto">${E("no_events")}</td></tr>`; }

/* ---------- avvisi ---------- */
PAG.alerts = () => {
  const m = S.settings.smtp, s = S.settings;
  $("#main").innerHTML = `<div class="stretto">${testa("nav_alerts", `<button class="btn s" data-a="t-screen">${E("t_screen")}</button>`)}
  ${card(E("snd_notif"), `<div class="campi"><label class="campo">${E("ch_sound")}<select id="snd">${opts([["alarm", T("snd_alarm")], ["bell", T("snd_bell")], ["sonar", T("snd_sonar")]], s.sound)}</select></label></div><label class="c"><input type="checkbox" id="loop"${s.soundLoop ? " checked" : ""}><span>${E("snd_loop")}</span></label><p class="t">${E("ch_note")}</p><div class="az"><button class="btn s" data-a="t-sound">${ic("play")}${E("t_sound")}</button><button class="btn s" data-a="t-desktop">${E("t_desktop")}</button></div>`)}
  <form class="card" id="smtp"><h2>${E("smtp_t")}</h2><div class="campi"><label class="campo">${E("smtp_host")}<input name="host" value="${esc(m.host)}" placeholder="smtp.example.com" spellcheck="false"></label><label class="campo">${E("smtp_sec")}<select name="security">${opts([["starttls", "STARTTLS (587)"], ["tls", "SSL/TLS (465)"], ["none", T("smtp_none")]], m.security)}</select></label><label class="campo">${E("port")}<input name="port" type="number" min="1" max="65535" value="${m.port}"></label>
  <label class="campo">${E("smtp_user")}<input name="user" value="${esc(m.user)}" autocomplete="off" spellcheck="false"></label><label class="campo">${E("password")}<input name="pass" type="password" autocomplete="new-password" placeholder="${m.hasPass ? E("pass_saved") : ""}"></label><label class="campo">${E("smtp_from")}<input name="from" value="${esc(m.from)}" placeholder="${E("ph_mail")}"></label></div>
  <label class="campo">${E("smtp_to")}<input name="to" value="${esc(m.to)}" placeholder="${E("ph_mail")}"></label><label class="campo" style="max-width:420px">${E("smtp_gap")}<input name="gap" type="number" min="0" max="1440" value="${m.minGapMin}"></label>
  <label class="c"><input type="checkbox" name="insecure"${m.insecure ? " checked" : ""}><span>${E("smtp_insecure")}</span></label><p class="t">${E("smtp_note")} ${esc(S.passNote)}</p><div id="sm"></div><div class="az"><button class="btn" value="test">${E("smtp_test")}</button><button class="btn s" value="save">${E("save")}</button></div></form></div>`;
  $("#snd").onchange = (e) => save({ sound: e.target.value }); $("#loop").onchange = (e) => save({ soundLoop: e.target.checked });
  const f = $("#smtp"); f.security.onchange = () => { f.port.value = { starttls: 587, tls: 465, none: 25 }[f.security.value]; };
  f.onsubmit = async (e) => {
    e.preventDefault(); const test = !e.submitter || e.submitter.value === "test", o = $("#sm"), bs = $$("button", f); bs.forEach((b) => (b.disabled = true)); o.innerHTML = "";
    try { const r = await api("smtp", { host: f.host.value.trim(), port: +f.port.value, security: f.security.value, user: f.user.value.trim(), pass: f.pass.value, from: f.from.value.trim(), to: f.to.value.trim(), minGapMin: +f.gap.value, insecure: f.insecure.checked, test }); S.settings = r.settings; f.pass.value = ""; o.innerHTML = box("ok", E(test ? "smtp_sent" : "saved")); } catch (er) { o.innerHTML = box("er", esc(er.message)); } bs.forEach((b) => (b.disabled = false));
  };
};
const save = (o) => act(async () => { const r = await api("settings", o); S.settings = r.settings; return r; });

/* ---------- guida e video ---------- */
const playable = (v) => v.url[lang] || v.url.en || "";
const videoBox = (v) => (playable(v) ? `<a class="video" href="${esc(playable(v))}" target="_blank" rel="noopener"><span class="play"></span><b class="m">${E(v.k)}</b><small>${E("video_play")}</small></a>` : `<div class="video"><b class="m">${E(v.k)}</b><span>${E("video_soon")}</span><small>${E("video_soon_x")}</small></div>`);
PAG.guide = () => {
  const altri = VIDEO.slice(1).map((v) => `<div class="riga"><span class="chi">${playable(v) ? `<a href="${esc(playable(v))}" target="_blank" rel="noopener">${E(v.k)}</a>` : E(v.k)}</span>${playable(v) ? "" : tag("nn", E("video_soon"))}</div>`).join("");
  $("#main").innerHTML = `<div>${testa("nav_guide")}<div class="due"><div>${videoBox(VIDEO[0])}<div class="az"><a class="btn" href="api/manual" target="_blank" rel="noopener">${E("open_manual")}</a></div>${card(E("faq"), [1, 2, 3, 4, 5, 6].map((i) => `<details><summary>${E(`q${i}`)}</summary><p>${E(`a${i}`)}</p></details>`).join(""))}</div>
  <div>${card(E("first_steps"), `<ol class="passi"><li>${E("step1")}</li><li>${E("step2")}</li><li>${E("step3")}</li></ol><div class="az"><button class="btn s" data-nav="ping">${E("step_go")}</button></div>`)}${card(E("other_videos"), altri)}${card(E("no_answer"), `<button class="btn s" data-nav="support">${ic("chat")}${E("write_us")}</button>`)}</div></div></div>`;
};

/* ---------- impostazioni ---------- */
PAG.settings = () => {
  const s = S.settings, ck = (k, l) => `<label class="c"><input type="checkbox" data-set="${k}"${s[k] ? " checked" : ""}><span>${E(l)}</span></label>`;
  $("#main").innerHTML = `<div class="stretto">${testa("nav_settings")}${card(E("look"), `<div class="campi"><label class="campo">${E("theme")}<select data-set="theme">${opts([["auto", T("th_auto")], ["light", T("th_light")], ["dark", T("th_dark")]], s.theme)}</select></label><label class="campo">${E("language")}<select data-set="lang">${opts([["", T("as_computer")], ...LANGS], s.lang)}</select></label></div>`)}
  ${card(E("behaviour"), ck("resume", "set_resume") + ck("background", "set_background") + ck("autostart", "set_autostart") + ck("keepAwake", "set_awake"))}
  ${card(E("data"), `<label class="campo" style="max-width:420px">${E("retention")}<input type="number" min="0" max="3650" data-set="retentionDays" value="${s.retentionDays}"></label><p class="t">${E("data_in")} <code>${esc(S.dataDir)}</code></p><div class="az"><button class="btn r" data-a="wipe">${ic("trash")}${E("wipe")}</button></div>`)}
  ${card(E("updates"), `<div class="riga" style="padding:0"><div class="chi">${E("version")} ${esc(S.version)}, ${E(S.portable ? "portable" : "installed")}</div><button class="btn s" data-a="upd-check">${E("upd_check")}</button></div><div id="um"></div>`)}
  ${card(E("privacy"), ck("installStats", "set_install") + ck("dailyStats", "set_daily") + `<p class="t">${E("privacy_x")}</p>`)}</div>`;
  $$("[data-set]").forEach((e) => (e.onchange = async () => { const k = e.dataset.set, v = e.type === "checkbox" ? e.checked : e.type === "number" ? +e.value : e.value; if (k === "lang") return setLang(v); if (!(await save({ [k]: v }))) return PAG.settings(); if (k === "theme") theme(); }));
};

/* ---------- assistenza ---------- */
let fb = { tipo: "problema", nome: "", email: "", messaggio: "", log: false };
PAG.support = () => {
  $("#main").innerHTML = `<div>${testa("nav_support")}<div class="due"><form class="card" id="fb"><label class="campo">${E("fb_what")}<select name="tipo">${opts([["problema", T("fb_problem")], ["idea", T("fb_idea")], ["feedback", T("fb_question")]], fb.tipo)}</select></label><label class="campo">${E("fb_msg")}<textarea name="messaggio" rows="6" required minlength="5" placeholder="${E("fb_ph")}">${esc(fb.messaggio)}</textarea></label>
  <div class="campi" style="margin-top:14px"><label class="campo">${E("fb_name")}<input name="nome" value="${esc(fb.nome)}"></label><label class="campo">${E("fb_email")}<input name="email" type="email" value="${esc(fb.email)}" placeholder="${E("ph_mail")}"></label></div><label class="c"><input type="checkbox" name="log"${fb.log ? " checked" : ""}><span>${E("fb_log")}</span></label><p class="t">${E("fb_also")}</p><div id="fm"></div>
  <div class="az"><button class="btn">${E("send")}</button><button type="button" class="btn s" data-a="fb-see">${E("fb_see")}</button><button type="button" class="btn s" data-a="fb-mail">${E("fb_mail")}</button><button type="button" class="btn s" data-a="fb-file">${E("fb_file")}</button></div></form>
  <div>${card(E("contacts"), `<p><a href="mailto:support@wolmuti.com">support@wolmuti.com</a></p><p class="t">${E("contacts_x")}</p>`)}${card(E("about"), `<p><b>Wolmuti Ping</b> ${esc(S.version)}</p><p class="t">© 2026 Fly System di Toto Alex – wolmuti.<br>${E("about_x")}</p><div class="az"><button class="btn s" data-a="news">${E("news")}</button><button class="btn s" data-a="license">${E("license")}</button><button class="btn s" data-a="parts">${E("parts")}</button><a class="btn s" href="https://wolmuti.com" target="_blank" rel="noopener">wolmuti.com</a></div>`)}${card(E("errlog"), `<p class="t">${E("errlog_x")}</p><div class="az"><button class="btn s" data-a="applog">${E("errlog_show")}</button></div>`)}</div></div></div>`;
  const f = $("#fb"); f.oninput = () => { for (const k of ["tipo", "nome", "email", "messaggio"]) fb[k] = f[k].value; fb.log = f.log.checked; };
  f.onsubmit = async (e) => { e.preventDefault(); const b = $(".btn", f); b.disabled = true; try { await api("feedback", fb); fb.messaggio = ""; f.messaggio.value = ""; $("#fm").innerHTML = box("ok", E("fb_ok")); } catch (er) { $("#fm").innerHTML = box("er", E("fb_ko", { e: er.message })); } b.disabled = false; };
};
const testo = (k, x) => modal(`<h1>${E(k)}</h1><div class="eula" tabindex="0" style="height:min(60vh,480px)">${esc(x)}</div><div class="az destra"><button class="btn" data-a="close">${E("close")}</button></div>`);

/* ---------- licenza al primo avvio ---------- */
function firstRun() {
  const old = S.terms > 0;
  modal(`<form id="lic"><div class="head"><img src="${mark()}" alt="Wolmuti"><h1>Wolmuti Ping <span class="beta">BETA</span></h1><label class="campo"><select id="llang" aria-label="${E("language")}">${opts(LANGS, lang)}</select></label></div>${old ? box("av", E("terms_new")) : ""}<h2 style="margin-top:12px">${E("terms_t")}</h2><div class="eula" tabindex="0">${esc(S.license)}</div>
  <label class="c"><input type="checkbox" name="a" required><span>${E("terms_a")}</span></label><label class="c"><input type="checkbox" name="b" required><span>${E("terms_b")}</span></label><p class="t">${E("terms_install")}</p><label class="c"><input type="checkbox" name="c"><span>${E("terms_daily")}</span></label>
  <div class="az destra"><button type="button" class="btn s" data-a="refuse">${E("terms_no")}</button><button class="btn">${E("terms_yes")}</button></div></form>`, "first");
  const f = $("#lic"); f.c.checked = old && S.settings.dailyStats;
  $("#llang").onchange = async (e) => { await save({ lang: e.target.value }); await reload(); shell(); go("ping"); firstRun(); };
  f.onsubmit = (e) => { e.preventDefault(); act(async () => { await api("license", { daily: f.c.checked }); await reload(); closeModal(); go(old ? "ping" : "guide"); }); };
}

/* ---------- allarme a schermo intero ---------- */
let alarms = [];
const solo = new URLSearchParams(location.search).has("alarm"); // finestra dedicata al solo allarme
function alarm() {
  const e = $("#alarm"); if (!alarms.length) { e.innerHTML = ""; document.title = "Wolmuti Ping BETA"; if (solo) { window.close(); $("#app").innerHTML = `<div class="vuoto">${E("alarm_closed")}</div>`; } return; }
  document.title = "⚠ " + T("alarm_title") + " - Wolmuti Ping";
  if (!$(".al", e)) { e.innerHTML = `<div class="al" role="alertdialog" aria-modal="true" aria-label="${E("alarm_title")}"><img class="lg" src="img/wolmuti-simbolo-scuro.png" alt="Wolmuti"><div class="disc"><h1></h1><div class="who"></div></div><div class="az"><button class="btn" data-a="ack">${E("got_it")}</button><button class="btn s" data-a="snooze">${E("snooze")}</button></div></div>`; $("#alarm button").focus(); }
  const dn = alarms.filter((a) => !a.up); $(".al", e).classList.toggle("good", !dn.length); put($("h1", e), E(dn.length ? "st_down" : "ev_up"));
  put($(".who", e), alarms.map((a) => `<div><b>${esc(a.name)}</b> ${a.name !== a.host ? esc(a.host) : ""}<br><small>${a.up ? E("reachable") : E("since_for", { d: dur((Date.now() - a.since) / 1000) })}</small></div>`).join(""));
}

/* ---------- azioni ---------- */
const byId = (b) => S.targets.find((x) => x.id === b.dataset.id);
const removed = (ids) => act(async () => { await api("many/remove", { ids }); await reload(); go(page); });
const report = async () => { if (fb.messaggio.trim().length < 5) throw new Error(T("fb_first")); return api("feedback/text", fb); };
const A = {
  close: closeModal, new: () => { const q = $("#quick"); editTarget({ ...S.defaults, host: q.host.value, name: "", intervalMs: +q.interval.value, durationSec: Math.max(0, +q.dur.value) }); },
  edit: (b) => editTarget(byId(b)), start: (b) => act(() => api(`targets/${b.dataset.id}/start`, {})), stop: (b) => act(() => api(`targets/${b.dataset.id}/stop`, {})),
  reset: (b) => act(async () => { await api(`targets/${b.dataset.id}/reset`, {}); samples[b.dataset.id] = []; tick(); }),
  import: () => { modal("<div id=\"impm\"><h1></h1></div>"); addForm($("#impm"), true); $("#impm h1").id = "mt"; $("#pickf").focus(); },
  "pick-del": () => { const K = S.targets.filter((x) => picked.has(x.id)); if (!K.length) return; const names = K.slice(0, 6).map((x) => x.name || x.host).join(", ") + (K.length > 6 ? "…" : ""); confirmBox(N("remove_q", K.length), names + ". " + T("remove_x"), T("remove"), () => removed(K.map((x) => x.id)), true); },
  "pick-start": () => act(() => api("many/start", { ids: [...picked] })), "pick-stop": () => act(() => api("many/stop", { ids: [...picked] })),
  del: (b) => { const x = byId(b); confirmBox(T("remove_one", { n: x.name || x.host }), T("remove_x"), T("remove"), () => removed([x.id]), true); },
  "open-logs": () => act(() => api("open-logs", {})), "t-sound": () => act(() => api("test/sound", {})), "t-desktop": () => act(() => api("test/desktop", {})), "t-screen": () => { alarms = [{ id: "test", name: T("alarm_test"), host: "192.168.1.1", since: Date.now() }]; alarm(); },
  ack: () => { alarms = []; alarm(); act(() => api("ack", {})); }, snooze: () => { alarms = []; alarm(); act(() => api("ack", { snoozeMin: 60 })); },
  applog: () => act(async () => { const r = await api("applog"); testo("errlog", r.text || T("errlog_none")); }), news: () => testo("news", D.news_text), license: () => testo("license", S.license),
  parts: () => act(async () => testo("parts", await (await fetch("api/thirdparty")).text())),
  "fb-see": () => act(async () => { const r = await report(); testo("fb_see", r.subject + "\n\n" + r.text); }),
  "fb-mail": () => act(async () => { const r = await report(); location.href = `mailto:support@wolmuti.com?subject=${encodeURIComponent(r.subject)}&body=${encodeURIComponent(r.text.slice(0, 1700))}`; }),
  "fb-file": () => act(async () => { const r = await report(), a = document.createElement("a"); a.href = URL.createObjectURL(new Blob([r.subject + "\n\n" + r.text])); a.download = "wolmuti-ping.txt"; a.click(); }),
  "upd-check": (b) => act(async () => { b.disabled = true; try { S.update = await api("update/check", {}); later = ""; updBar(); $("#um").innerHTML = S.update.available ? box("ok", E("upd_ready", { v: S.update.version })) : box("ok", esc(S.update.message || T("upd_latest"))); } finally { b.disabled = false; } }),
  "upd-later": () => { later = S.update.version; updBar(); },
  "upd-install": () => confirmBox(T("upd_q"), T("upd_x"), T("upd_now"), () => act(() => api("update/install", {}))),
  wipe: () => confirmBox(T("wipe_q"), T("wipe_x"), T("wipe"), () => act(async () => { await api("wipe", {}); closed(); }), true),
  refuse: () => { act(() => api("quit", {})); closed(); },
};
document.addEventListener("click", (e) => { const n = e.target.closest("[data-nav]"); if (n) return go(n.dataset.nav); const b = e.target.closest("[data-a]"); if (b && A[b.dataset.a]) A[b.dataset.a](b); });
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && $("#modal .ov:not(.first)")) return closeModal();
  if (e.key !== "Tab") return; const m = $("#alarm .al") || $("#modal .box"); if (!m) return; // il fuoco resta nella finestra aperta
  const L = $$("a[href],button:not(:disabled),input,select,textarea,[tabindex='0']", m).filter((x) => x.offsetParent !== null); if (!L.length) return;
  const i = L.indexOf(document.activeElement); if (e.shiftKey ? i <= 0 : i === L.length - 1 || i < 0) { e.preventDefault(); L[e.shiftKey ? L.length - 1 : 0].focus(); }
});

/* ---------- avvio e aggiornamento in diretta ---------- */
const mq = matchMedia("(prefers-color-scheme:dark)");
const theme = () => { const v = S.settings.theme; document.documentElement.dataset.theme = v === "dark" || (v === "auto" && mq.matches) ? "dark" : "light"; $$(".logo").forEach((l) => (l.src = mark())); tick(); };
async function reload() { S = await api("state"); if (lang !== S.lang || !D.menu) { lang = S.lang; D = await (await fetch(`lang/${lang}.json`)).json(); } for (const [k, v] of Object.entries(S.samples || {})) samples[k] = v; alarms = S.alarms || []; }
let ac;
function uiSound(kind) { try { ac = ac || new AudioContext(); const f = { alarm: [880, 660, 880, 660], bell: [1320, 1320], sonar: [520] }[kind] || [880]; f.forEach((q, i) => { const o = ac.createOscillator(), g = ac.createGain(), at = ac.currentTime + i * 0.25; o.frequency.value = q; g.gain.setValueAtTime(0.4, at); g.gain.exponentialRampToValueAtTime(0.001, at + 0.24); o.connect(g).connect(ac.destination); o.start(at); o.stop(at + 0.25); }); } catch {} }
function stream() {
  const s = new EventSource("api/stream" + (solo ? "?alarm=1" : "")); let lost = false;
  s.onopen = async () => { if (lost) { lost = false; if (solo) return void (await act(reload), alarm()); const v = S.version; await act(reload); if (S.version !== v) location.reload(); updBar(); if (page === "ping" && !$("#modal .ov")) PAG.ping(); alarm(); } };
  s.onerror = () => { lost = true; };
  s.addEventListener("tick", (e) => { const d = JSON.parse(e.data); for (const x of S.targets) if (d.rt[x.id]) x.rt = d.rt[x.id]; for (const [k, v] of Object.entries(d.samples || {})) { const a = (samples[k] = samples[k] || []), l = a.length ? a[a.length - 1][0] : 0; a.push(...v.filter((p) => p[0] > l)); if (a.length > MAXS) a.splice(0, a.length - MAXS); } tick(); const n = S.targets.filter((x) => x.rt.downSince).length, c = $("#cnt"); if (c) { c.hidden = !n; c.textContent = n; c.title = N("sum_down", n); } });
  s.addEventListener("event", (e) => { S.events.unshift(JSON.parse(e.data)); S.events.length = Math.min(S.events.length, 500); if (page === "log") drawEvents(); });
  s.addEventListener("alarms", (e) => { alarms = JSON.parse(e.data); alarm(); }); s.addEventListener("sound", (e) => uiSound(JSON.parse(e.data)));
  s.addEventListener("update", (e) => { S.update = JSON.parse(e.data); updBar(); if (S.update.error) toast(S.update.error, "er"); }); s.addEventListener("toast", (e) => toast(JSON.parse(e.data)));
}
const focusPing = () => { if (!solo && document.hasFocus() && !document.hidden) api("focus", {}).catch(() => {}); };
setInterval(focusPing, 2000); addEventListener("focus", focusPing);
setInterval(() => { tick(); if (alarms.length) alarm(); }, 1000); addEventListener("resize", () => tick());
(async () => { try { await reload(); } catch (e) { $("#app").innerHTML = `<div class="vuoto"><h1>Wolmuti Ping</h1>${esc(e.message)}</div>`; return; } if (solo) { page = ""; theme(); alarm(); stream(); return; } theme(); shell(); go("ping"); mq.addEventListener("change", theme); if (!S.accepted) firstRun(); alarm(); stream(); })();
