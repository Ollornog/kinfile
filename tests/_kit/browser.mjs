// Shared headless-Chrome driver for browser tests (kit variant `--browser`, todo @6cdedc). Node >= 22, no dependencies.
//
// The Python twin is `browser.py`; both follow the same rules:
//   * wait for a STATE, never for a fixed time: `until(expr)` polls inside the page and survives navigations, `open()`
//     waits for a new, complete document (not for one load event that may come before the listener or not at all),
//     `idle()` waits until no request of the current document is in flight;
//   * a red wait says where it stood (URL, readyState, requests in flight, console errors, machine load) and leaves a
//     trail: screenshot, DOM, console, network as files (`BROWSER_TRAIL_DIR`, uploaded by the CI as an artifact);
//   * Chrome is driven over `--remote-debugging-pipe`: no port, no `DevToolsActivePort` race, no WebSocket;
//   * the Chrome comes from `CHROME` first and is read once before the timed start (cold image disk, B-1/B-13).
//
// Environment: CHROME, BROWSER_START_LIMIT_S (60), BROWSER_WAIT_LIMIT_S (30, only stops a hang), BROWSER_TRAIL_DIR,
// BROWSER_CPU_SLOWDOWN (e.g. 4), BROWSER_LATENCY_MS (e.g. 200), BROWSER_LOAD_SAMPLE (tests only: "<load1> <cores>").
//
// The answer limit of every DevTools command grows with the host's load: factor max(1, load1 / cores), at most
// LOAD_CAP (S18: on a host at load 62 with 12 threads `Page.navigate` got no answer within 35 s). A command that still
// gets no answer names load and factor, so a red under overload reads as one.
//
// The page object is a superset of the former PWM-Control `shot.mjs` driver: errors, sleep, until, auth, size, open,
// eval, mouse, shot, close — plus key, idle, trail, failing, describe, cmd, console, network, dialogs.
import { spawn, spawnSync } from 'node:child_process';
import {
  accessSync, closeSync, constants, existsSync, mkdirSync, mkdtempSync, openSync, readdirSync, readFileSync, readSync,
  realpathSync, rmSync, statSync, writeFileSync,
} from 'node:fs';
import { availableParallelism, loadavg, tmpdir } from 'node:os';
import { delimiter, dirname, join } from 'node:path';

const num = (v, d) => (v !== undefined && v !== '' && Number.isFinite(Number(v)) ? Number(v) : d);
const pause = (ms) => new Promise((r) => setTimeout(r, ms));

// Highest factor for the answer limits under load: enough for an overloaded host, not a hung Chrome waiting forever.
export const LOAD_CAP = 4;

// { factor, load, cores } for the answer limits: max(1, load1 / cores), at most LOAD_CAP. `BROWSER_LOAD_SAMPLE`
// ("<load1> <cores>") replaces the measurement in tests.
export function loadFactor(env = process.env) {
  const text = String(env.BROWSER_LOAD_SAMPLE || '').trim();
  const sample = text ? text.split(/\s+/) : [];
  let [load, cores] = [loadavg()[0], availableParallelism()];
  if (sample.length === 2) {
    // a broken sample is factor 1, as in the Python twin (no silent fall back to the measurement)
    if (!sample.every((x) => Number.isFinite(Number(x)))) return { factor: 1, load: 0, cores: availableParallelism() };
    [load, cores] = sample.map(Number);
  }
  cores = Math.max(1, Math.trunc(cores));
  return { factor: Math.min(LOAD_CAP, Math.max(1, load / cores)), load, cores };
}
export const loadNote = (f) => `limit x${f.factor.toFixed(1)} for load ${f.load.toFixed(1)} on ${f.cores} cores`;

// The Chrome to run: `CHROME` (a path or a name on PATH) wins over `google-chrome`. A wrong `CHROME` stops the run
// instead of falling back to another Chrome, whose files may still be cold on the runner's disk.
export function findChrome(env = process.env) {
  const want = (env.CHROME || '').trim() || 'google-chrome';
  const candidates = want.includes('/') ? [want] : (env.PATH || '').split(delimiter).map((d) => join(d, want));
  for (const c of candidates) {
    try { accessSync(c, constants.X_OK); return c; } catch { /* next */ }
  }
  throw new Error(`${env.CHROME ? `CHROME=${JSON.stringify(want)}` : want} is not an executable`);
}

const isElf = (p) => {
  try {
    const fd = openSync(p, 'r');
    const b = Buffer.alloc(4);
    readSync(fd, b, 0, 4, 0);
    closeSync(fd);
    return b.toString('latin1') === '\x7fELF';
  } catch { return false; }
};

// The files a Chrome start reads first: the real binary (found through the wrapper scripts in front of it), its
// siblings (paks, ICU data, V8 snapshot, bundled libraries) and the shared libraries `ldd` lists.
export function chromeFiles(chrome) {
  const seen = new Set();
  let binary = null;
  const walk = (p) => {
    let real;
    try { real = realpathSync(p); } catch { return; }
    if (seen.has(real) || seen.size > 8) return;
    seen.add(real);
    if (isElf(real)) { binary ??= real; return; }
    const sibling = join(dirname(real), 'chrome');
    if (existsSync(sibling)) walk(sibling);
    let text = '';
    try { if (statSync(real).size < 65536) text = readFileSync(real, 'utf8'); } catch { /* not readable */ }
    for (const m of text.matchAll(/^\s*exec\s+(?:-a\s+\S+\s+)?"?(\/[^\s"]+)/gm)) walk(m[1]);
  };
  walk(chrome);
  if (!binary) return [];
  const files = [binary];
  if (binary.endsWith('/chrome')) {
    for (const n of readdirSync(dirname(binary)).sort()) {
      const f = join(dirname(binary), n);
      try { if (f !== binary && statSync(f).isFile()) files.push(f); } catch { /* vanished */ }
    }
  }
  const ldd = spawnSync('ldd', [binary], { encoding: 'utf8', timeout: 60000 });
  for (const m of (ldd.stdout || '').matchAll(/=> (\/\S+)/g)) {
    try { const f = realpathSync(m[1]); if (!files.includes(f) && statSync(f).isFile()) files.push(f); } catch { /* skip */ }
  }
  return files;
}

// Read Chrome's files once, before the timed start: on a fresh runner they are cold on the image disk, and Chrome
// would fault its ~300 MB binary in page by page inside the start limit (state D, folio_wait_bit_common).
export function prewarm(chrome) {
  const files = chromeFiles(chrome);
  const t0 = Date.now();
  const buf = Buffer.alloc(1 << 20);
  let bytes = 0;
  let count = 0;
  for (const f of files) {
    try {
      const fd = openSync(f, 'r');
      try { for (let n; (n = readSync(fd, buf, 0, buf.length, null)) > 0;) bytes += n; count++; } finally { closeSync(fd); }
    } catch { /* unreadable: Chrome will say so */ }
  }
  return { binary: files[0], count, bytes, seconds: (Date.now() - t0) / 1000 };
}

// Where a Chrome that does not answer is standing: load, free memory, state and kernel wait function of its processes.
export function chromeState(pid) {
  const rd = (p) => { try { return readFileSync(p, 'utf8').trim(); } catch { return '?'; } };
  const stat = (p) => {
    const r = rd(`/proc/${p}/stat`);
    return r.includes(')') ? r.slice(r.lastIndexOf(')') + 1).trim().split(' ') : ['?', ''];
  };
  const mem = rd('/proc/meminfo').split('\n').find((l) => l.startsWith('MemAvailable')) || '';
  const lines = [`load ${rd('/proc/loadavg').split(' ').slice(0, 3).join(' ')}; ${mem.replace(/\s+/g, ' ')}`];
  if (!pid) return lines[0];
  let pids = [];
  try { pids = readdirSync('/proc').filter((d) => /^\d+$/.test(d)); } catch { /* no /proc */ }
  const family = new Set([String(pid)]);
  for (let i = 0; i < 4; i++) for (const p of pids) if (family.has(stat(p)[1])) family.add(p);
  for (const p of [...family].sort((a, b) => a - b).slice(0, 30)) {
    lines.push(`pid ${p} ${rd(`/proc/${p}/comm`)} state=${stat(p)[0]} wchan=${rd(`/proc/${p}/wchan`)}`);
  }
  return lines.join(' | ');
}

// One DevTools connection over the pipe: fd 3 carries commands to Chrome, fd 4 its answers and events, each message
// ends with a NUL byte.
function pipeConnection(proc, onEvent, env = process.env) {
  const toChrome = proc.stdio[3];
  const fromChrome = proc.stdio[4];
  const waiting = new Map();
  let id = 0;
  let rest = Buffer.alloc(0);
  let closed = null;
  fromChrome.on('data', (chunk) => {
    rest = Buffer.concat([rest, chunk]);
    for (let end; (end = rest.indexOf(0)) >= 0;) {
      const text = rest.subarray(0, end).toString('utf8');
      rest = rest.subarray(end + 1);
      let m;
      try { m = JSON.parse(text); } catch { continue; }
      if (m.id !== undefined && waiting.has(m.id)) { const w = waiting.get(m.id); waiting.delete(m.id); w(m); }
      else if (m.method) onEvent(m);
    }
  });
  const fail = (why) => {
    closed ??= why;
    for (const w of waiting.values()) w({ error: { message: why } });
    waiting.clear();
  };
  fromChrome.on('close', () => fail('Chrome closed the DevTools pipe'));
  toChrome.on('error', () => fail('Chrome closed the DevTools pipe'));
  // `limitMs` turns a command Chrome never answers (renderer stuck) into an error instead of a hung run.
  const send = (method, params = {}, sessionId = undefined, limitMs = 0) => new Promise((res) => {
    if (closed) { res({ error: { message: closed } }); return; }
    const n = ++id;
    let t = null;
    waiting.set(n, (m) => { if (t) clearTimeout(t); res(m); });
    if (limitMs > 0) {
      const load = loadFactor(env);
      const ms = limitMs * load.factor;
      t = setTimeout(() => {
        waiting.delete(n);
        res({ error: { message: `no answer to ${method} within ${(ms / 1000).toFixed(1)} s (${loadNote(load)})`, hung: true } });
      }, ms);
    }
    const msg = { id: n, method, params };
    if (sessionId) msg.sessionId = sessionId;
    toChrome.write(`${JSON.stringify(msg)}\0`);
  });
  return { send, closed: () => closed };
}

const IGNORED_TYPES = new Set(['EventSource', 'WebSocket']);

export async function browser({ dark = false, extra = [], env = process.env, quiet = false, ignore = [] } = {}) {
  const START_LIMIT_MS = num(env.BROWSER_START_LIMIT_S, 60) * 1000;
  const WAIT_LIMIT_MS = num(env.BROWSER_WAIT_LIMIT_S, 30) * 1000;
  const CPU = num(env.BROWSER_CPU_SLOWDOWN, 1);
  const LATENCY = num(env.BROWSER_LATENCY_MS, 0);
  const info = (s) => { if (!quiet) console.log(`  info ${s}`); };
  const dir = mkdtempSync(join(tmpdir(), 'kit-browser-'));
  const chrome = findChrome(env);
  const warm = prewarm(chrome);
  info(`Chrome ${chrome} -> ${warm.binary}: ${warm.count} files, ${(warm.bytes / 1e6).toFixed(0)} MB read before the start in ${warm.seconds.toFixed(1)} s`);
  const proc = spawn(chrome, [
    '--headless=new', '--no-sandbox', '--disable-gpu', '--hide-scrollbars', '--no-first-run',
    '--no-default-browser-check', '--disable-dev-shm-usage',
    // a busy machine must not make Chrome throttle the timers the waits poll with
    '--disable-background-timer-throttling', '--disable-renderer-backgrounding', '--disable-backgrounding-occluded-windows',
    '--remote-debugging-pipe', `--user-data-dir=${dir}`, ...extra, 'about:blank',
  ], { stdio: ['ignore', 'ignore', 'pipe', 'pipe', 'pipe'] });
  let stderr = '';
  let code = null;
  proc.stderr.on('data', (d) => { stderr = (stderr + d).slice(-4000); });
  proc.on('exit', (c, s) => { code = c ?? s; });
  // A run that stops with an exception must not leave its Chrome behind.
  const killer = () => { try { proc.kill('SIGKILL'); } catch { /* gone */ } };
  process.on('exit', killer);

  let sessionId = null;
  const consoleLog = [];
  const errors = [];
  const network = new Map();
  const dialogs = [];
  let loaderId = null;
  const conn = pipeConnection(proc, (m) => event(m), env);
  const started = Date.now();

  const stopWith = async (msg) => {
    killer();
    await pause(100);
    rmSync(dir, { recursive: true, force: true });
    throw new Error(msg);
  };
  // The start is done when Chrome answers on its pipe; a dead or stuck Chrome says why.
  const version = await conn.send('Browser.getVersion', {}, undefined, START_LIMIT_MS);
  if (version.error) {
    const where = code === null ? chromeState(proc.pid) : `exit ${code}`;
    await stopWith(`Chrome did not answer on its DevTools pipe (${version.error.message}): ${stderr.trim().split('\n').slice(-5).join(' | ')}\n  ${where}`);
  }
  info(`Chrome ${version.result.product} answered ${((Date.now() - started) / 1000).toFixed(1)} s after the start`);

  // Raw command with an error turned into an exception; `limitMs` 0 = the wait limit plus 5 s.
  const cmd = async (method, params = {}, limitMs = 0) => {
    const r = await conn.send(method, params, sessionId, limitMs || WAIT_LIMIT_MS + 5000);
    if (r.error) {
      const e = new Error(`${method}: ${r.error.message}`);
      e.cdp = r.error;
      throw e;
    }
    return r.result || {};
  };

  const eventWaiters = new Map();
  function event(m) {
    if (m.sessionId !== sessionId) return;
    const p = m.params || {};
    const w = eventWaiters.get(m.method);
    if (w) { eventWaiters.delete(m.method); for (const f of w) f(p); }
    switch (m.method) {
      case 'Runtime.consoleAPICalled': {
        const text = p.args.map((a) => (a.value !== undefined ? String(a.value) : a.description || a.type)).join(' ');
        consoleLog.push({ level: p.type, text, time: Date.now() });
        if (p.type === 'error') errors.push(text);
        break;
      }
      case 'Runtime.exceptionThrown': {
        const text = p.exceptionDetails.exception?.description || p.exceptionDetails.text;
        consoleLog.push({ level: 'exception', text, time: Date.now() });
        errors.push(text);
        break;
      }
      case 'Log.entryAdded': {
        // Chrome's own messages: CSP violations, blocked mixed content, interventions. Network failures are in the
        // network record and JavaScript errors come through Runtime, so only the others count as page errors.
        const e = p.entry;
        consoleLog.push({ level: `log-${e.level}`, text: `${e.source}: ${e.text}${e.url ? ` (${e.url})` : ''}`, time: Date.now() });
        if (e.level === 'error' && e.source !== 'network' && e.source !== 'javascript') errors.push(`${e.source}: ${e.text}`);
        break;
      }
      case 'Page.javascriptDialogOpening':
        // A dialog blocks every further command; answer it so a failed check cannot hang the run. A leave-page prompt
        // is expected after a check left unsaved changes, any other dialog counts as an error.
        dialogs.push({ type: p.type, message: p.message });
        if (p.type !== 'beforeunload') errors.push(`unexpected ${p.type} dialog: ${p.message}`);
        conn.send('Page.handleJavaScriptDialog', { accept: true }, sessionId);
        break;
      case 'Page.frameNavigated':
        if (!p.frame.parentId) {
          loaderId = p.frame.loaderId;
          // Chrome reports no end for a request of a document that went away; it is not in flight any more.
          for (const r of network.values()) if (r.end === undefined && r.loaderId !== loaderId) { r.end = Date.now(); r.error = 'document left'; }
        }
        break;
      case 'Network.requestWillBeSent': {
        const old = network.get(p.requestId);
        if (old && p.redirectResponse) { old.status = p.redirectResponse.status; old.end = Date.now(); network.delete(p.requestId); network.set(`${p.requestId}>${network.size}`, old); }
        network.set(p.requestId, { method: p.request.method, url: p.request.url, type: p.type, loaderId: p.loaderId, start: Date.now() });
        if (network.size > 2000) network.delete(network.keys().next().value);
        break;
      }
      case 'Network.responseReceived': {
        const r = network.get(p.requestId);
        if (r) { r.status = p.response.status; r.type = p.type || r.type; }
        if (p.response.status >= 400 && !ignore.some((part) => p.response.url.includes(part))) {
          consoleLog.push({ level: 'network', text: `${p.response.status} ${p.response.url}`, time: Date.now() });
        }
        break;
      }
      case 'Network.loadingFinished': {
        const r = network.get(p.requestId);
        if (r) r.end = Date.now();
        break;
      }
      case 'Network.loadingFailed': {
        const r = network.get(p.requestId);
        if (r) { r.end = Date.now(); r.error = p.errorText + (p.canceled ? ' (canceled)' : ''); }
        break;
      }
      default:
    }
  }

  // The page: the first tab Chrome opened, else a new one.
  const targets = await conn.send('Target.getTargets', {}, undefined, WAIT_LIMIT_MS);
  let targetId = targets.result?.targetInfos?.find((t) => t.type === 'page')?.targetId;
  if (!targetId) targetId = (await conn.send('Target.createTarget', { url: 'about:blank' }, undefined, WAIT_LIMIT_MS)).result?.targetId;
  if (!targetId) await stopWith(`Chrome opened no page: ${chromeState(proc.pid)}`);
  const attached = await conn.send('Target.attachToTarget', { targetId, flatten: true }, undefined, WAIT_LIMIT_MS);
  if (attached.error) await stopWith(`could not attach to the page: ${attached.error.message}`);
  sessionId = attached.result.sessionId;
  await cmd('Page.enable');
  await cmd('Runtime.enable');
  await cmd('Network.enable');
  await cmd('Log.enable');
  await cmd('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: dark ? 'dark' : 'light' }] });
  if (CPU > 1) { await cmd('Emulation.setCPUThrottlingRate', { rate: CPU }); info(`CPU slowed down ${CPU}x (BROWSER_CPU_SLOWDOWN)`); }
  if (LATENCY > 0) {
    await cmd('Network.emulateNetworkConditions', { offline: false, latency: LATENCY, downloadThroughput: -1, uploadThroughput: -1 });
    info(`network latency ${LATENCY} ms (BROWSER_LATENCY_MS)`);
  }

  const inflight = () => [...network.values()].filter((r) => r.end === undefined && !IGNORED_TYPES.has(r.type)
    && !ignore.some((part) => r.url.includes(part)));

  // Where the page stands, for an error message; never hangs (a page that does not answer says so).
  const describe = async () => {
    let where;
    let answers = true;
    try {
      const r = await cmd('Runtime.evaluate', { expression: '[location.href, document.readyState]', returnByValue: true }, 2000);
      where = `at ${r.result?.value?.[0]} readyState=${r.result?.value?.[1]}`;
    } catch (e) { where = `the page does not answer (${e.message})`; answers = false; }
    const open = inflight().slice(0, 10).map((r) => `${r.method} ${r.url} (${((Date.now() - r.start) / 1000).toFixed(1)} s)`);
    const lines = [where, open.length ? `requests in flight: ${open.join(', ')}` : 'no request in flight'];
    if (errors.length) lines.push(`page errors: ${errors.slice(-5).join(' | ')}`);
    // the machine always; Chrome's processes only when the page is stuck (state D, wchan)
    lines.push(chromeState(answers || code !== null ? null : proc.pid));
    return lines.join('\n  ');
  };

  let trails = 0;
  const trailDir = () => env.BROWSER_TRAIL_DIR || join(tmpdir(), `kit-browser-trail-${process.pid}`);
  // The trail of a red check: screenshot, DOM, console, network and a summary, as files `<dir>/<name>.*`. Every part
  // has its own short limit; a part that fails is named in the summary instead of stopping the rest.
  const trail = async (name, dirOut = trailDir()) => {
    mkdirSync(dirOut, { recursive: true });
    const base = join(dirOut, String(name).replace(/[^\w.-]+/g, '_').slice(0, 80) || 'trail');
    const summary = { name, time: new Date().toISOString(), missing: [] };
    try {
      const r = await cmd('Runtime.evaluate', { expression: '[location.href, document.readyState, document.title]', returnByValue: true }, 3000);
      [summary.url, summary.readyState, summary.title] = r.result?.value || [];
    } catch (e) { summary.missing.push(`location: ${e.message}`); }
    try {
      const r = await cmd('Page.captureScreenshot', { format: 'png' }, 10000);
      writeFileSync(`${base}.png`, Buffer.from(r.data, 'base64'));
    } catch (e) { summary.missing.push(`screenshot: ${e.message}`); }
    try {
      const r = await cmd('Runtime.evaluate', { expression: 'document.documentElement.outerHTML', returnByValue: true }, 5000);
      writeFileSync(`${base}.html`, String(r.result?.value ?? ''));
    } catch (e) { summary.missing.push(`dom: ${e.message}`); }
    writeFileSync(`${base}.console.txt`, consoleLog.map((c) => `${new Date(c.time).toISOString()} ${c.level} ${c.text}`).join('\n') + '\n');
    writeFileSync(`${base}.network.txt`, [...network.values()].map((r) => `${new Date(r.start).toISOString()} ${r.method} ${r.url} ${r.status ?? '-'} ${r.end === undefined ? `IN FLIGHT ${((Date.now() - r.start) / 1000).toFixed(1)} s` : `${r.end - r.start} ms`}${r.error ? ` ${r.error}` : ''}`).join('\n') + '\n');
    summary.inflight = inflight().map((r) => `${r.method} ${r.url}`);
    summary.errors = errors.slice(-50);
    summary.dialogs = dialogs;
    summary.machine = chromeState(null);
    writeFileSync(`${base}.json`, JSON.stringify(summary, null, 2) + '\n');
    return base;
  };
  // A red wait leaves its trail by itself (at most five per run), so a failure outside any check still has one.
  const waitError = async (why, cause, startedAt) => {
    let msg = `${why} (after ${((Date.now() - startedAt) / 1000).toFixed(1)} s)${cause ? ` — last: ${cause}` : ''}\n  ${await describe()}`;
    if (trails < 5) {
      trails++;
      try { msg += `\n  trail: ${await trail(`wait-${trails}`)}.*`; } catch (e) { msg += `\n  no trail: ${e.message}`; }
    }
    return new Error(msg);
  };

  // Wait until `expr` (JavaScript, evaluated in the page) is truthy and return its value. Polls inside the page every
  // 20 ms in slices of one second and starts a new slice after a navigation, so a check may wait across a reload.
  // `limitMs` only stops a hang; a normal run returns as soon as the state is there.
  const until = async (expr, why = `still false: ${expr}`, limitMs = WAIT_LIMIT_MS) => {
    const t0 = Date.now();
    let cause = '';
    for (;;) {
      const left = limitMs - (Date.now() - t0);
      if (left <= 0) throw await waitError(why, cause, t0);
      const slice = Math.min(left, 1000);
      const expression = `new Promise((res) => { const t0 = performance.now(); (function f() {
        let v, err; try { v = (${expr}); } catch (e) { err = String(e); }
        if (v) return res({ ok: true, v });
        if (performance.now() - t0 >= ${slice}) return res({ ok: false, err });
        setTimeout(f, 20); })(); })`;
      let r;
      try {
        r = await cmd('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, left + 5000);
      } catch (e) {
        // the document went away under the wait (navigation, reload): try again in the next one
        cause = e.message;
        await pause(50);
        continue;
      }
      if (r.exceptionDetails) { cause = r.exceptionDetails.exception?.description || r.exceptionDetails.text; await pause(50); continue; }
      const v = r.result?.value;
      if (v?.ok) return v.v;
      cause = v?.err || '';
    }
  };

  const evaluate = async (expr) => {
    let r;
    try {
      r = await cmd('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true });
    } catch (e) {
      if (e.cdp?.hung) throw new Error(`eval did not settle (${e.message}): ${expr}\n  ${await describe()}`);
      throw e;
    }
    if (r.exceptionDetails) throw new Error(`eval failed: ${expr}\n${r.exceptionDetails.exception?.description || JSON.stringify(r.exceptionDetails)}`);
    return r.result?.value;
  };

  const page = {
    errors,
    console: consoleLog,
    network,
    dialogs,
    limits: { start: START_LIMIT_MS, wait: WAIT_LIMIT_MS },
    cmd,
    // The next event `method`, as a promise; register it BEFORE the command that causes it. `.cancel()` drops it.
    // Waiting for a state (`until`, `open`) is the rule; an event is for what has no state in the page.
    once(method, limitMs = WAIT_LIMIT_MS) {
      let t;
      let f;
      const done = new Promise((res, no) => {
        f = (params) => { clearTimeout(t); res(params); };
        t = setTimeout(() => { done.cancel(); no(new Error(`no ${method} within ${limitMs / 1000} s`)); }, limitMs);
        if (!eventWaiters.has(method)) eventWaiters.set(method, []);
        eventWaiters.get(method).push(f);
      });
      done.cancel = () => {
        clearTimeout(t);
        const list = (eventWaiters.get(method) || []).filter((g) => g !== f);
        if (list.length) eventWaiters.set(method, list); else eventWaiters.delete(method);
      };
      return done;
    },
    describe,
    trail,
    until,
    eval: evaluate,
    // Only for negative checks ("nothing happens within …"); everything else waits for a state (`until`, `idle`).
    sleep: pause,
    async auth(user, pass) {
      await cmd('Network.setExtraHTTPHeaders', { headers: { Authorization: `Basic ${Buffer.from(`${user}:${pass}`).toString('base64')}` } });
    },
    async size(width, height) { await cmd('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false }); },
    // Open `url` as a fresh document and wait until it is complete, then until `ready` (an expression) is true. Waits
    // for the STATE of the new document (readyState complete), not for one load event. No mark in the old document is
    // needed: Chrome holds a `Runtime.evaluate` until a pending navigation has committed (measured 2026-12-14: 710 ms
    // behind a reload whose answer took 800 ms), so the wait never sees the old document. A URL that differs only in its hash is a same-document navigation; it is reloaded so the page reads its
    // hash again, as on a real visit — but only once the page shows the new URL: Chrome answers `Page.navigate` before
    // the renderer has taken the hash over, and a reload sent at once reloads the OLD URL or is cancelled by the hash
    // change, and then no load event ever comes (PWM-Control main 14.12.: "no Page.loadEventFired within 30 s:
    // …/config#net"). A failed navigation stops here with Chrome's reason.
    async open(url, ready) {
      const t0 = Date.now();
      const left = () => Math.max(1, WAIT_LIMIT_MS - (Date.now() - t0));
      const r = await cmd('Page.navigate', { url });
      if (r.errorText) throw new Error(`navigation to ${url} failed: ${r.errorText}\n  ${await describe()}`);
      if (!r.loaderId) {
        await until(`location.href === new URL(${JSON.stringify(url)}).href`, `${url}: the hash change did not arrive`, left());
        await cmd('Page.reload', {});
      }
      await until("document.readyState === 'complete'", `${url} did not load`, left());
      if (ready) await until(ready, `${url} loaded, but never ready: ${ready}`);
    },
    // Wait until no request of the current document has been in flight for `quietMs` (EventSource and WebSocket do
    // not count, nor addresses containing an `ignore` part).
    async idle(quietMs = 300, limitMs = WAIT_LIMIT_MS) {
      const t0 = Date.now();
      let quietSince = inflight().length ? null : Date.now();
      for (;;) {
        if (inflight().length) quietSince = null; else quietSince ??= Date.now();
        if (quietSince !== null && Date.now() - quietSince >= quietMs) return;
        if (Date.now() - t0 > limitMs) throw await waitError('the page did not become idle', '', t0);
        await pause(25);
      }
    },
    // Run `fn`; if it throws, write the trail `name` and throw on with the trail's path in the message.
    async failing(name, fn) {
      try {
        return await fn();
      } catch (e) {
        try { e.message += `\n  trail: ${await trail(name)}.*`; } catch (t) { e.message += `\n  no trail: ${t.message}`; }
        throw e;
      }
    },
    async mouse(type, x, y, buttons = 0) {
      await cmd('Input.dispatchMouseEvent', { type, x, y, button: type === 'mouseMoved' && !buttons ? 'none' : 'left', buttons, clickCount: type === 'mouseMoved' ? 0 : 1 });
    },
    async key(name) {
      const code = { Escape: 27, Enter: 13, Tab: 9, Backspace: 8, ArrowDown: 40, ArrowUp: 38 }[name];
      if (code === undefined) throw new Error(`unknown key ${name}`);
      for (const type of ['rawKeyDown', 'keyUp']) await cmd('Input.dispatchKeyEvent', { type, key: name, code: name, windowsVirtualKeyCode: code, nativeVirtualKeyCode: code });
    },
    async shot(path, full = true) {
      const r = await cmd('Page.captureScreenshot', { format: 'png', captureBeyondViewport: full });
      writeFileSync(path, Buffer.from(r.data, 'base64'));
    },
    // Stop Chrome, wait until it has exited, then remove its profile.
    async close() {
      if (code === null) {
        const gone = new Promise((r) => proc.once('exit', r));
        conn.send('Browser.close', {}, undefined, 2000);
        await Promise.race([gone, pause(5000)]);
        if (code === null) { killer(); await Promise.race([gone, pause(2000)]); }
      }
      process.removeListener('exit', killer);
      for (let i = 0; i < 10; i++) {
        try { rmSync(dir, { recursive: true, force: true }); return; } catch { await pause(200); }
      }
      info(`could not remove the Chrome profile ${dir}`);
    },
  };
  return page;
}
