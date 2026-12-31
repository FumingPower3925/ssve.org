// Headless browser smoke check, no dependencies:
//   node --experimental-websocket scripts/smoke.mjs <dist-dir> <chrome-headless-shell>
// Serves dist over local HTTP, loads / and /editor/, and fails on any page
// error, console error, failed request or CSP violation. It then imports a
// generated image through the page's file input and runs the WebCodecs
// export, reporting the MP4 it gets (or why the browser cannot encode).
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const chrome = process.argv[3];
const dist = path.resolve(process.argv[2]);
const types = { '.html': 'text/html', '.js': 'text/javascript', '.wasm': 'application/wasm', '.json': 'application/json' };
// Apply dist/_headers as Netlify/Cloudflare Pages would, so the real CSP is
// enforced while the pages and the wasm run.
const rules = [];
{
  let cur = null;
  for (const line of fs.readFileSync(path.join(dist, '_headers'), 'utf8').split('\n')) {
    if (!line.trim()) continue;
    if (!/^\s/.test(line)) { cur = { pattern: line.trim(), headers: {} }; rules.push(cur); }
    else { const i = line.indexOf(':'); cur.headers[line.slice(0, i).trim()] = line.slice(i + 1).trim(); }
  }
}
const headersFor = (p) => {
  const h = {};
  for (const r of rules) {
    const hit = r.pattern.endsWith('*') ? p.startsWith(r.pattern.slice(0, -1)) : r.pattern === p;
    if (hit) Object.assign(h, r.headers);
  }
  return h;
};
const server = http.createServer((req, res) => {
  let p = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  if (p.endsWith('/')) p += 'index.html';
  const f = path.join(dist, p);
  if (!f.startsWith(dist) || !fs.existsSync(f)) { res.writeHead(404); return res.end('nf'); }
  res.writeHead(200, { 'Content-Type': types[path.extname(f)] || 'application/octet-stream', ...headersFor(p) });
  fs.createReadStream(f).pipe(res);
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const base = `http://127.0.0.1:${server.address().port}`;

const port = 9300 + Math.floor(Math.random() * 500);
const proc = spawn(chrome, ['--no-sandbox', '--disable-gpu-sandbox', '--use-angle=swiftshader', '--use-gl=angle', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist',
  `--remote-debugging-port=${port}`, '--user-data-dir=' + fs.mkdtempSync('/tmp/ssve-smoke-'), 'about:blank'], { stdio: 'ignore' });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let targets;
for (let i = 0; i < 50; i++) { try { targets = await (await fetch(`http://127.0.0.1:${port}/json`)).json(); break; } catch { await sleep(200); } }
const ws = new WebSocket(targets.find((t) => t.type === 'page').webSocketDebuggerUrl);
await new Promise((r) => (ws.onopen = r));
let id = 0; const pending = new Map(); const problems = []; const logs = [];
ws.onmessage = (m) => {
  const d = JSON.parse(m.data);
  if (d.id && pending.has(d.id)) { pending.get(d.id)(d); pending.delete(d.id); return; }
  if (d.method === 'Runtime.exceptionThrown') problems.push('exception: ' + (d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text));
  if (d.method === 'Runtime.consoleAPICalled') { const t = d.params.args.map((a) => a.value ?? a.description).join(' '); logs.push(d.params.type + ': ' + t); if (d.params.type === 'error') problems.push('console.error: ' + t); }
  if (d.method === 'Log.entryAdded' && d.params.entry.level === 'error') problems.push('log: ' + d.params.entry.text + ' ' + (d.params.entry.url || ''));
  if (d.method === 'Network.loadingFailed') problems.push('request failed: ' + d.params.errorText);
};
const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
const ev = async (expr) => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.result.exceptionDetails) throw new Error(JSON.stringify(r.result.exceptionDetails)); return r.result.result.value; };
const until = async (expr, ms, what) => { for (let t = 0; t < ms; t += 250) { if (await ev(expr)) return; await sleep(250); } throw new Error('timeout waiting for ' + what); };
for (const d of ['Runtime', 'Log', 'Network', 'Page']) await send(d + '.enable');

const results = {};
let failed = false;
try {
  await send('Page.navigate', { url: base + '/' });
  await until(`document.readyState==='complete'`, 10000, 'landing load');
  await until(`document.getElementById('engine').dataset.state==='ready'`, 60000, 'wasm preload');
  results.headers = await ev(`(async()=>{const r=await fetch('/editor/ssve.wasm',{method:'HEAD'});const l=await fetch('/');return {csp:!!l.headers.get('content-security-policy'),wasmCache:r.headers.get('cache-control'),wasmType:r.headers.get('content-type')};})()`);
  if (!results.headers.csp || results.headers.wasmCache !== 'no-cache') problems.push('headers not applied as in public/_headers: ' + JSON.stringify(results.headers));
  results.landing = await ev(`({title:document.title, engine:document.getElementById('engine').textContent, fileInput:!!document.querySelector('input[type=file][multiple]')})`);

  await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  await send('Page.navigate', { url: base + '/editor/' });
  await until(`window.SSVEGo && document.getElementById('loading').hidden===true`, 90000, 'editor ready');
  await sleep(1500);
  results.editor = await ev(`({canvases:document.querySelectorAll('#mygo canvas').length, status:document.getElementById('status').textContent, caps:SSVE.capabilities()})`);
  await send('Page.captureScreenshot', {}).then((r) => fs.writeFileSync('/tmp/ssve-editor.png', Buffer.from(r.result.data, 'base64')));

  results.import = await ev(`(async()=>{
    const c=document.createElement('canvas');c.width=640;c.height=360;const x=c.getContext('2d');x.fillStyle='#38a';x.fillRect(0,0,640,360);
    const blob=await new Promise(r=>c.toBlob(r,'image/png'));
    const dt=new DataTransfer();dt.items.add(new File([blob],'card.png',{type:'image/png'}));
    const inp=document.getElementById('file-input');inp.files=dt.files;inp.dispatchEvent(new Event('change'));
    for(let i=0;i<40;i++){await new Promise(r=>setTimeout(r,100));const p=JSON.parse(SSVEGo.projectJSON());if(p.assets.length)return {assets:p.assets.length,clips:p.tracks[0].clips.length,duration:p.tracks[0].clips[0].duration};}
    return null;})()`);
  // Malformed calls must be refused without killing the Go runtime.
  results.malformed = await ev(`(()=>{const r=[SSVEGo.muxVideo(),SSVEGo.muxBegin(1,2,3,'x'),SSVEGo.compose('x'),SSVEGo.addAssets(5),SSVEGo.loadProject(),SSVEGo.muxAudio({}, 1)];return {r, alive:JSON.parse(SSVEGo.projectJSON()).assets.length===1};})()`);
  if (!results.malformed.alive) problems.push('Go runtime died after malformed calls');
  results.export = await ev(`(async()=>{
    if(SSVE.capabilities())return {skipped:SSVE.capabilities()};
    let out=null;let file=null;SSVE.download=(n,m,b)=>{file=b;out={name:n,mime:m,bytes:b.length,ftyp:String.fromCharCode(...b.slice(4,8))};};
    const p=JSON.parse(SSVEGo.projectJSON());p.tracks[0].clips[0].duration=1000;
    await SSVE.exportMP4(JSON.stringify(p));
    if(!out)return {failed:document.getElementById('status').textContent};
    // Play the result back: the browser's own MP4 demuxer and H.264 decoder must accept it.
    const v=document.createElement('video');v.muted=true;v.src=URL.createObjectURL(new Blob([file],{type:'video/mp4'}));
    const meta=await new Promise((res)=>{v.onloadeddata=()=>res('ok');v.onerror=()=>res('error '+(v.error&&v.error.message));setTimeout(()=>res('timeout'),8000);});
    out.playback={result:meta,duration:v.duration,width:v.videoWidth,height:v.videoHeight};
    if(meta==='ok'){await new Promise((r)=>{v.onseeked=r;v.currentTime=0.3;});const c=document.createElement('canvas');c.width=64;c.height=36;const x=c.getContext('2d');x.drawImage(v,0,0,64,36);const d=x.getImageData(32,18,1,1).data;out.playback.centerPixel=[d[0],d[1],d[2]];}
    return out;})()`);
  await sleep(500);
} catch (e) { problems.push('harness: ' + e.message); }

console.log(JSON.stringify(results, null, 2));
console.log('console log lines:', logs.length); if (process.env.SMOKE_LOGS) console.log(logs.slice(0,40).join('\n'));
if (problems.length) { failed = true; console.log('PROBLEMS:\n' + problems.join('\n')); } else console.log('no page errors, console errors or failed requests');
ws.close(); proc.kill(); server.close();
process.exit(failed ? 1 : 0);
