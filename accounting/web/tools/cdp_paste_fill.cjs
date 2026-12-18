// CDP 交互测试：验证 LineGrid 的批量粘贴与拖动填充。
// 用法: node tools/cdp_paste_fill.cjs "/c/<id>/entries"
const { spawn } = require('child_process');
const http = require('http');

const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe';
const PORT = 9334;
const BASE = process.env.WB_DIAG_BASE || 'http://192.168.2.97:8081';
const EMAIL = process.env.WB_DIAG_EMAIL || 'lei@example.com';
const PASS = process.env.WB_DIAG_PASS;
if (!PASS) { console.error('set WB_DIAG_PASS (login password)'); process.exit(2); }
const ROUTE = process.argv[2] || '/c/889b0b06-63de-485c-b5d2-a391a847846e/entries';

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
function httpGet(path) {
  return new Promise((res, rej) => {
    http.get({ host: '127.0.0.1', port: PORT, path }, (r) => {
      let b = ''; r.on('data', (c) => (b += c)); r.on('end', () => { try { res(JSON.parse(b)); } catch (e) { rej(e); } });
    }).on('error', rej);
  });
}

async function main() {
  const prof = require('os').tmpdir() + '/wbpf-' + Date.now();
  const chrome = spawn(CHROME, [
    '--headless=new', '--remote-debugging-port=' + PORT,
    '--no-sandbox', '--disable-gpu', '--user-data-dir=' + prof, 'about:blank',
  ], { stdio: 'ignore' });

  let version;
  for (let i = 0; i < 40; i++) { try { version = await httpGet('/json/version'); break; } catch { await sleep(300); } }
  if (!version) { console.log('FAIL: no chrome'); chrome.kill(); process.exit(1); }

  const tabs = await httpGet('/json/list');
  const tab = tabs.find((t) => t.type === 'page') || tabs[0];
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((r, rej) => { ws.onopen = r; ws.onerror = rej; });

  let id = 0; const pending = new Map(); const errors = [];
  ws.onmessage = (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
    if (m.method === 'Runtime.exceptionThrown') errors.push(m.params.exceptionDetails.text);
    if (m.method === 'Runtime.consoleAPICalled' && m.params.type === 'error') {
      errors.push(m.params.args.map((a) => a.value).join(' '));
    }
  };
  const send = (method, params) => new Promise((res) => { const i = ++id; pending.set(i, res); ws.send(JSON.stringify({ id: i, method, params: params || {} })); });
  const evalJs = async (expr) => {
    const r = await send('Runtime.evaluate', { expression: expr, returnByValue: true, awaitPromise: true });
    if (r.result && r.result.exceptionDetails) return { __err: r.result.exceptionDetails.text };
    return r.result && r.result.result ? r.result.result.value : undefined;
  };

  await send('Runtime.enable');
  await send('Page.enable');

  // Navigate to the app origin first so the login fetch shares its cookie jar.
  await evalJs(`location.href=${JSON.stringify(BASE + '/')}`);
  await sleep(1800);
  const loginStatus = await evalJs(`fetch('/api/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email:'${EMAIL}',password:'${PASS}'}),credentials:'same-origin'}).then(r=>r.status)`);
  await evalJs(`location.href=${JSON.stringify(BASE + ROUTE)}`);
  await sleep(2600);
  console.log('LOGIN_STATUS:', loginStatus);

  // --- Test 1: paste a 3x2 TSV grid (debit column + credit column) ---
  const pasteResult = await evalJs(`(() => {
    const inputs = [...document.querySelectorAll('table.lines.grid input.cell')];
    if (inputs.length < 2) return 'NO_INPUTS';
    // Focus the debit cell of line 1 (index 1 = debit column of row 0).
    const target = inputs[1];
    target.focus();
    const tsv = '100.00\\t0\\n200.00\\t0\\n300.00\\t0';
    const dt = new DataTransfer();
    dt.setData('text/plain', tsv);
    const ev = new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true });
    target.dispatchEvent(ev);
    return 'DISPATCHED';
  })()`);
  await sleep(600);
  const afterPaste = await evalJs(`(() => {
    const rows = [...document.querySelectorAll('table.lines.grid tbody tr.grid-row')];
    const out = rows.map(r => [...r.querySelectorAll('input.cell')].map(i => i.value));
    return JSON.stringify({ rowCount: rows.length, values: out.slice(0,5) });
  })()`);

  // --- Test 2: type 50 into the debit cell (row 0), then drag its fill handle
  // down two rows; rows 1-2 should receive 50. ---
  const fillResult = await evalJs(`(() => {
    const inputs = [...document.querySelectorAll('table.lines.grid input.cell')];
    if (inputs.length === 0) return 'NO_INPUTS';
    const debit = inputs[0];
    // Set the value the way React sees it: native setter + input event.
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
    setter.call(debit, '50');
    debit.dispatchEvent(new Event('input', {bubbles:true}));
    return 'SET';
  })()`);
  await sleep(300);
  const fillResult2 = await evalJs(`(() => {
    const inputs = [...document.querySelectorAll('table.lines.grid input.cell')];
    const debit = inputs[0];
    const handle = debit.parentElement.querySelector('.fill-handle');
    if (!handle) return 'NO_HANDLE';
    handle.dispatchEvent(new MouseEvent('mousedown', {bubbles:true, clientX: 0, clientY: 0}));
    return 'MDOWN value=' + debit.value;
  })()`);
  await sleep(200);
  // Simulate moving the pointer over rows 1..2, then release.
  await evalJs(`(() => {
    const rows = [...document.querySelectorAll('table.lines.grid tbody tr.grid-row')];
    const r2 = rows[Math.min(2, rows.length-1)].getBoundingClientRect();
    window.dispatchEvent(new MouseEvent('mousemove', {clientX: 0, clientY: r2.top + r2.height/2, bubbles:true}));
    return 'MOVE';
  })()`);
  await sleep(200);
  await evalJs(`window.dispatchEvent(new MouseEvent('mouseup', {bubbles:true})); 'UP'`);
  await sleep(400);
  const afterFill = await evalJs(`(() => {
    const rows = [...document.querySelectorAll('table.lines.grid tbody tr.grid-row')];
    return JSON.stringify(rows.map(r => [...r.querySelectorAll('input.cell')].map(i => i.value)));
  })()`);

  console.log('PASTE_DISPATCH:', pasteResult);
  console.log('AFTER_PASTE:', afterPaste);
  console.log('FILL_START:', fillResult);
  console.log('AFTER_FILL:', afterFill);
  console.log('ERRORS:', errors.length ? errors.join(' | ') : 'none');

  chrome.kill();
  process.exit(0);
}
main().catch((e) => { console.log('FAIL', e); process.exit(1); });
