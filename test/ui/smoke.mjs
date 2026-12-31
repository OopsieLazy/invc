// Committed end-to-end UI smoke: station /app command window, M34 custom
// fields/tags in the inspector + search, metrics endpoint and structured access
// log. Spawns a throwaway INVC binary + temp DB; never touches a real shop DB.
import { createRequire } from 'node:module';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import net from 'node:net';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
let pw;
try {
  pw = require('playwright');
} catch (e) {
  pw = require(process.env.PLAYWRIGHT_CORE || 'playwright-core');
}

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
const bin = process.env.INVC_BIN || path.join(root, process.platform === 'win32' ? 'invc.exe' : 'invc');
if (!fs.existsSync(bin)) {
  console.error(`FAIL missing INVC binary at ${bin} (set INVC_BIN or build root invc/invc.exe)`);
  process.exit(1);
}

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.once('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const { port } = srv.address();
      srv.close(() => resolve(port));
    });
  });
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'invc-ui-smoke-'));
const port = await freePort();
const token = 'ui-smoke-token-0123456789abcdef';
let stderr = '';
let child;
let browser;
try {
  child = spawn(bin, [
    '-db', path.join(tmp, 'smoke.db'),
    'serve',
    '--addr', `127.0.0.1:${port}`,
    '--base-path', '/invc',
    '--token', token,
    '--no-update',
    '--access-log',
  ], { env: { ...process.env, INVC_DATA_DIR: tmp }, stdio: ['ignore', 'pipe', 'pipe'] });
  child.stderr.on('data', (d) => { stderr += d.toString(); });
  const base = `http://127.0.0.1:${port}/invc`;
  let healthy = false;
  for (let i = 0; i < 80; i++) {
    try {
      const r = await fetch(base + '/api/v1/health');
      if (r.ok) { healthy = true; break; }
    } catch (e) {}
    await sleep(100);
  }
  if (!healthy) throw new Error('server did not become healthy: ' + stderr.slice(-500));

  browser = await pw.chromium.launch({
    headless: true,
    executablePath: process.env.CHROME_PATH || undefined,
  });
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.goto(base + '/app', { waitUntil: 'networkidle' });
  await page.waitForFunction(() => document.getElementById('out').innerText.includes('DEPARTMENTS'));
  if (await page.locator('#inspector.open').count()) {
    throw new Error('inspector unexpectedly open on fresh home');
  }
  async function run(line, expected) {
    await page.fill('#cmd', line);
    await page.press('#cmd', 'Enter');
    await page.waitForFunction(
      (want) => document.getElementById('out').innerText.includes(want),
      expected,
      { timeout: 10000 }
    );
  }
  await run('field add material Material', 'custom field material = Material');
  await run('add "Petg reel" x4 @1101', 'C-001');
  await run('field set C-001 material PETG', 'material = PETG');
  await run('tag C-001 add needs-review', 'tagged C-001 with needs-review');
  await run('info C-001', 'Petg reel');
  await page.waitForSelector('#inspector.open');
  await page.waitForFunction(() => {
    const b = document.getElementById('inspector-body');
    return b && b.innerText.includes('custom fields') && b.innerText.includes('Material') &&
      b.innerText.includes('PETG') && b.innerText.includes('needs-review');
  }, null, { timeout: 10000 });
  const insp = await page.locator('#inspector-body').innerText();
  if (insp.includes('C-001') && !insp.includes('Petg reel')) throw new Error('inspector missing item name');
  await run('find PETG', 'Petg reel');
  await run('find needs-review', 'Petg reel');
  await page.screenshot({ path: process.env.UI_SMOKE_SHOT || path.join(tmp, 'station.png') });

  // Kiosk/attached client URL: windowed/fullscreen and exit/quit are locked
  // client-side (never call the remote station quit/window endpoints).
  const kiosk = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  kiosk.on('pageerror', (e) => errors.push('kiosk: ' + e.message));
  await kiosk.goto(base + '/app?attach=1&kiosk=1', { waitUntil: 'networkidle' });
  await kiosk.waitForFunction(() => document.getElementById('out').innerText.includes('DEPARTMENTS'));
  const krun = async (line, expected) => {
    await kiosk.fill('#cmd', line);
    await kiosk.press('#cmd', 'Enter');
    await kiosk.waitForFunction(
      (want) => document.getElementById('out').innerText.includes(want),
      expected,
      { timeout: 10000 }
    );
  };
  await krun('windowed', 'kiosk mode: fullscreen is locked');
  await krun('exit', 'kiosk mode: exit/quit is disabled');
  const stillHealthy = await fetch(base + '/api/v1/health');
  if (!stillHealthy.ok) throw new Error('kiosk exit affected server: ' + stillHealthy.status);
  await kiosk.close();

  // Metrics endpoint reflects real traffic and DB stats.
  const mr = await fetch(base + '/api/v1/metrics', { headers: { 'X-INVC-Token': token } });
  if (!mr.ok) throw new Error('metrics HTTP ' + mr.status);
  const metrics = await mr.json();
  if (!(metrics.requests > 0) || !(metrics.db_size_bytes > 0) || !metrics.status_counts) {
    throw new Error('unexpected metrics: ' + JSON.stringify(metrics));
  }
  if (metrics.items !== 1 || metrics.pieces !== 4) throw new Error('metrics stats wrong: ' + JSON.stringify(metrics));
  // Exercise a 400 for error counters.
  const bad = await fetch(base + '/api/v1/items', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-INVC-Token': token },
    body: JSON.stringify({ name: 'BODY_SECRET_UI', bin: 99999, qty: 1 }),
  });
  if (bad.status !== 400) throw new Error('expected 400, got ' + bad.status);
  const mr2 = await (await fetch(base + '/api/v1/metrics', { headers: { 'X-INVC-Token': token } })).json();
  if (!(mr2.errors >= 1) || !(mr2.client_errors >= 1)) throw new Error('error metrics did not move: ' + JSON.stringify(mr2));

  // Structured access log lines (stderr) must be JSON and never contain tokens/body.
  await sleep(150);
  const logLines = stderr.split(/\r?\n/).filter((l) => l.trim().startsWith('{'));
  if (!logLines.length) throw new Error('no JSON access log lines on stderr');
  let parsed = null;
  for (const l of logLines) {
    try { parsed = JSON.parse(l); break; } catch (e) {}
  }
  if (!parsed || !parsed.method || !parsed.path || !parsed.status || parsed.duration_ms === undefined) {
    throw new Error('bad access log record: ' + logLines[0]);
  }
  if (stderr.includes(token) || stderr.includes('BODY_SECRET_UI')) {
    throw new Error('access log leaked token or body');
  }
  if (errors.length) throw new Error('page errors: ' + errors.join(' | '));
  console.log('PASS UI smoke: /app fields+tags inspector/search, metrics, JSON access log');
} finally {
  if (browser) await browser.close().catch(() => {});
  if (child && !child.killed) {
    if (process.platform === 'win32') {
      spawnSync('taskkill', ['/pid', String(child.pid), '/T', '/F'], { stdio: 'ignore' });
    } else {
      child.kill('SIGTERM');
    }
    await sleep(200);
  }
  try { fs.rmSync(tmp, { recursive: true, force: true }); } catch (e) {}
}
