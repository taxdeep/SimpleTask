// CDP 诊断：用系统 Chrome 加载真实页面，抓取 console 错误与未捕获异常。
// 用法: node tools/cdp_diag.cjs "/c/<id>/ap"
//   env: WB_DIAG_PASS 必填；WB_DIAG_EMAIL / WB_DIAG_BASE 可选（默认测试环境）。
const { spawn } = require('child_process');
const http = require('http');

const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe';
const PORT = 9333;
const BASE = process.env.WB_DIAG_BASE || 'http://192.168.2.97:8081';
const EMAIL = process.env.WB_DIAG_EMAIL || 'lei@example.com';
const PASS = process.env.WB_DIAG_PASS;
if (!PASS) { console.error('set WB_DIAG_PASS (login password)'); process.exit(2); }
const ROUTE = process.argv[2] || '/c/5f7c5db1-c496-46f8-a4b7-35ffbca87728/ap';

function sleep(ms){return new Promise(r=>setTimeout(r,ms));}
function httpGet(path){
  return new Promise((res,rej)=>{
    http.get({host:'127.0.0.1',port:PORT,path},r=>{
      let b='';r.on('data',c=>b+=c);r.on('end',()=>{try{res(JSON.parse(b));}catch(e){rej(e);}});
    }).on('error',rej);
  });
}

async function main(){
  const prof = require('os').tmpdir()+'/wbdiag-'+Date.now();
  const chrome = spawn(CHROME,[
    '--headless=new','--remote-debugging-port='+PORT,
    '--no-sandbox','--disable-gpu','--user-data-dir='+prof,'about:blank'
  ],{stdio:'ignore'});

  let version;
  for(let i=0;i<40;i++){try{version=await httpGet('/json/version');break;}catch{await sleep(300);}}
  if(!version){console.log('FAIL: no chrome');chrome.kill();process.exit(1);}

  const tabs = await httpGet('/json/list');
  const tab = tabs.find(t=>t.type==='page') || tabs[0];
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((r,rej)=>{ws.onopen=r;ws.onerror=rej;});

  let id=0;const pending=new Map();const logs=[];
  ws.onmessage=(ev)=>{
    const m=JSON.parse(ev.data);
    if(m.id&&pending.has(m.id)){const p=pending.get(m.id);pending.delete(m.id);m.error?p.rej(new Error(m.error.message)):p.res(m.result);return;}
    if(m.method==='Runtime.consoleAPICalled'){
      const t=m.params.type;
      if(t==='error'||t==='warning'){
        logs.push(t+': '+m.params.args.map(a=>a.value??a.description??'').join(' '));
      }
    }
    if(m.method==='Runtime.exceptionThrown'){
      const d=m.params.exceptionDetails;
      logs.push('EXCEPTION: '+d.text+' '+(d.exception?.description||''));
    }
  };
  function send(method,params={}){
    return new Promise((res,rej)=>{const i=++id;pending.set(i,{res,rej});ws.send(JSON.stringify({id:i,method,params}));});
  }

  await send('Runtime.enable');
  await send('Page.enable');

  await send('Page.navigate',{url:BASE+'/'});
  await sleep(3500);

  await send('Runtime.evaluate',{
    expression:`fetch('${BASE}/api/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email:'${EMAIL}',password:'${PASS}'})}).then(r=>r.status).catch(e=>'ERR:'+e)`,
    awaitPromise:true,returnByValue:true
  }).then(r=>console.log('login ->', r.result?.value)).catch(e=>console.log('login fail', e.message));
  await sleep(1500);

  // 验证 cookie 是否真的生效（HttpOnly 无法读 document.cookie，用 /api/me 探测）
  await send('Runtime.evaluate',{
    expression:`fetch('${BASE}/api/me').then(r=>r.status).catch(e=>'ERR:'+e)`,
    awaitPromise:true,returnByValue:true
  }).then(r=>console.log('me-after-login ->', r.result?.value)).catch(e=>console.log('me fail', e.message));

  logs.length=0;
  // 用 location.href 跳转更稳（避免 Page.navigate 的 URL 校验竞态）
  await send('Runtime.evaluate',{expression:`location.href=${JSON.stringify(BASE+ROUTE)}`,returnByValue:true});
  await sleep(4000);

  const body = await send('Runtime.evaluate',{expression:'document.body.innerText.slice(0,800)',returnByValue:true});
  const htmlLen = await send('Runtime.evaluate',{expression:'document.documentElement.outerHTML.length',returnByValue:true});
  console.log('=== route:', ROUTE);
  console.log('=== html length:', htmlLen?.result?.value);
  console.log('=== body text:', JSON.stringify(body?.result?.value));
  console.log('=== logs ('+logs.length+'):');
  logs.slice(0,20).forEach(l=>console.log('   ', l.slice(0,400)));

  ws.close();chrome.kill();process.exit(0);
}
main().catch(e=>{console.log('FAIL:',e.message);process.exit(1);});
