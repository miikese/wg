// Targeted real-input acceptance through Chrome DevTools; no browser package.
import {spawn} from 'node:child_process';
import {mkdir,mkdtemp,readFile,rm,writeFile} from 'node:fs/promises';
import {join} from 'node:path';
import assert from 'node:assert/strict';

const base=process.env.BROWSER_PLAY_URL||'http://127.0.0.1:8080';
assert.equal((await fetch(base+'/readyz')).status,200,'gateway readiness');
const profile=await mkdtemp('/tmp/mission-movement-chrome-');
const browser=spawn('google-chrome',['--headless','--no-sandbox','--use-angle=swiftshader','--enable-unsafe-swiftshader','--disable-dev-shm-usage','--disable-crash-reporter','--disable-breakpad','--disable-background-networking','--disable-extensions','--disable-component-update','--disable-sync','--no-first-run','--disable-background-timer-throttling','--disable-backgrounding-occluded-windows','--disable-renderer-backgrounding','--remote-debugging-port=0',`--user-data-dir=${profile}`,'about:blank'],{stdio:['ignore','ignore','pipe']});
let stderr='';browser.stderr.on('data',chunk=>stderr=(stderr+chunk).slice(-1000));
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn,label,timeout=30000){const end=Date.now()+timeout;while(Date.now()<end){if(await fn())return;await delay(50);}throw new Error('Timed out: '+label);}
class CDP {
  constructor(url){
    this.ws=new WebSocket(url);this.id=0;this.pending=new Map();this.sent=[];this.frames=[];this.messages=[];this.errors=[];this.responses=[];
    this.ws.onmessage=e=>{
      const m=JSON.parse(e.data);if(m.id){const p=this.pending.get(m.id);if(p){this.pending.delete(m.id);clearTimeout(p.timer);m.error?p.reject(new Error(m.error.message)):p.resolve(m.result);}return;}
      if(m.method==='Runtime.exceptionThrown')this.errors.push(m.params.exceptionDetails.exception?.description||m.params.exceptionDetails.text);
      if(m.method==='Network.responseReceived')this.responses.push(m.params);
      if(m.method==='Network.webSocketFrameSent')try{this.frames.push({at:m.params.timestamp,message:JSON.parse(m.params.response.payloadData)});}catch{}
      for(const [method,list] of [['Network.webSocketFrameSent',this.sent],['Network.webSocketFrameReceived',this.messages]])if(m.method===method)try{list.push(JSON.parse(m.params.response.payloadData));}catch{}
    };
  }
  async open(){if(this.ws.readyState!==1)await new Promise((resolve,reject)=>{this.ws.onopen=resolve;this.ws.onerror=reject;});}
  call(method,params={}){const id=++this.id;return new Promise((resolve,reject)=>{const timer=setTimeout(()=>{this.pending.delete(id);reject(new Error('CDP timeout: '+method));},45000);this.pending.set(id,{resolve,reject,timer});this.ws.send(JSON.stringify({id,method,params}));});}
  async eval(expression){const r=await this.call('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true});if(r.exceptionDetails)throw new Error(r.exceptionDetails.exception?.description||r.exceptionDetails.text);return r.result.value;}
  close(){this.ws.close();}
}
let control;const pages=[],checks=[];
const out=process.env.BROWSER_TEST_OUTPUT||'.devdata/traversal-browser';await mkdir(out,{recursive:true});
const check=value=>{checks.push(value);console.log('PASS '+value);};
async function openGuest(port){
 const target=await control.call('Target.createTarget',{url:'about:blank'}),targets=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json();
 const page=new CDP(targets.find(t=>t.id===target.targetId).webSocketDebuggerUrl);pages.push(page);await page.open();
 for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
 await page.call('Emulation.setDeviceMetricsOverride',{width:960,height:720,deviceScaleFactor:1,mobile:false});
 await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});
 await page.call('Page.addScriptToEvaluateOnNewDocument',{source:`window._traverseMove=null;const OriginalSocket=window.WebSocket;window.WebSocket=class extends OriginalSocket{send(data){let m;try{m=JSON.parse(data);}catch{}if(m?.type==='input'&&window._traverseMove){m.move=window._traverseMove;m.movement={stance:'walk'};delete m.jump;data=JSON.stringify(m);}super.send(data);}};`});
 await page.call('Page.navigate',{url:base+'/play'});
 await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'guest controls');
 await page.eval(`document.getElementById('guest-play').click()`);
 await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world entry');
 await page.eval(`document.getElementById('quality').value='low';document.getElementById('quality').dispatchEvent(new Event('change'));document.getElementById('world').focus()`);
 return page;
}

const {zone}=await import('./room-fixture.mjs');const {traversalTargets}=await import('../traversal.js');const {collisionFor}=await import('../collision.js');
const grid=collisionFor(zone),targets=traversalTargets(zone);
const selfID=p=>p.messages.find(m=>m.type==='snapshot').self_id;
const position=p=>p.messages.findLast(m=>m.self_position)?.self_position||p.messages.find(m=>m.type==='snapshot').entities.find(e=>e.id===selfID(p)).position;
async function navigate(page,destination){
 const start=position(page),scale=.5,key=(x,z)=>`${x},${z}`,nodes=new Map(),open=[];
 const from={x:Math.round(start.x/scale),z:Math.round(start.z/scale),g:0,parent:null};from.key=key(from.x,from.z);nodes.set(from.key,from);open.push(from);let goal;
 while(open.length){open.sort((a,b)=>(a.g+Math.hypot(a.x*scale-destination.x,a.z*scale-destination.z))-(b.g+Math.hypot(b.x*scale-destination.x,b.z*scale-destination.z)));const current=open.shift();if(current.closed)continue;current.closed=true;const point={x:current.x*scale,z:current.z*scale};if(Math.hypot(point.x-destination.x,point.z-destination.z)<.4){goal=current;break;}
 for(const [dx,dz] of [[1,0],[-1,0],[0,1],[0,-1],[1,1],[1,-1],[-1,1],[-1,-1]]){const x=current.x+dx,z=current.z+dz,next={x:x*scale,z:z*scale};if(Math.abs(x)>100||Math.abs(z)>100||!grid.clear(next,.47))continue;const n=Math.hypot(dx,dz),moved=grid.move(point,{x:dx/n,z:dz/n},n*scale,zone.bounds);if(Math.hypot(moved.x-next.x,moved.z-next.z)>.001)continue;const id=key(x,z),cost=current.g+n*scale,old=nodes.get(id);if(old&&old.g<=cost)continue;const node={x,z,key:id,g:cost,parent:current};nodes.set(id,node);open.push(node);}}
 assert.ok(goal,'navigable route to target');const path=[];for(let n=goal;n.parent;n=n.parent)path.unshift({x:n.x*scale,z:n.z*scale});path.push(destination);
 for(let i=0;i<path.length;i++){const target=path[i];const deadline=Date.now()+10000;while(true){const p=position(page),dx=target.x-p.x,dz=target.z-p.z,n=Math.hypot(dx,dz);if(n<.2)break;if(Date.now()>deadline)throw new Error('navigation stalled at '+JSON.stringify({p,target,errors:page.errors,inputs:page.sent.filter(m=>m.type==='input').slice(-2),responses:page.messages.slice(-2).map(m=>({type:m.type,error:m.error}))}));await page.eval(`window._traverseMove=${JSON.stringify({x:dx/n,z:dz/n})}`);await delay(100);}}
 await page.eval('window._traverseMove={x:0,z:0}');await delay(500);
}
async function traverse(a,b,target,touch=false){
 await navigate(a,target.start);await navigate(b,{x:target.start.x+1.5,z:target.start.z});
 // Face the authored crossing with a short legitimate input; Go validates the pose.
 const dx=target.end.x-target.start.x,dz=target.end.z-target.start.z,n=Math.hypot(dx,dz);await a.eval(`window._traverseMove=${JSON.stringify({x:dx/n,z:dz/n})}`);await delay(100);await a.eval('window._traverseMove={x:0,z:0}');await delay(450);
 await until(()=>a.eval(`document.getElementById('context').textContent.includes('${target.kind.toUpperCase()} - PRESS SPACE')`),'contextual prompt');
 const before=a.sent.length,start=b.messages.length,id=selfID(a);
 if(touch)await a.eval("document.getElementById('touch-jump').dispatchEvent(new PointerEvent('pointerdown',{bubbles:true,pointerType:'touch',pointerId:17}))");else{await a.call('Input.dispatchKeyEvent',{type:'keyDown',code:'Space',key:' ',windowsVirtualKeyCode:32});await a.call('Input.dispatchKeyEvent',{type:'keyUp',code:'Space',key:' ',windowsVirtualKeyCode:32});}
 await until(()=>a.sent.slice(before).some(m=>m.type==='traverse'&&m.target_id===target.id),'target-only traverse request');
 await until(()=>b.messages.slice(start).some(m=>[...(m.added||[]),...(m.updated||[])].some(e=>e.id===id&&e.pose?.kind===target.kind)),'observer traversal pose');
 await until(()=>Math.hypot(position(a).x-target.end.x,position(a).z-target.end.z)<.1,'authoritative landing');
 
 assert.equal(a.sent.slice(before).filter(m=>m.type==='traverse').length,1);check(`${touch?'touch':'Space'} ${target.kind}: real prompt, target request, observer pose and controlled landing`);
}
try{
 await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]);const version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();const a=await openGuest(port),b=await openGuest(port);
 await traverse(a,b,targets.find(t=>t.id==='traversal_platform'));
 await a.eval('window._traverseMove={x:1,z:0}');await until(()=>position(a).x>10.5,'walk off the raised landing');await a.eval('window._traverseMove={x:0,z:0}');await delay(800);
 await traverse(a,b,targets.find(t=>t.id==='cafe:window:2:0'),true);
 assert.deepEqual(a.errors,[]);assert.deepEqual(b.errors,[]);await writeFile(join(out,'acceptance.json'),JSON.stringify({checks,errors:[...a.errors,...b.errors]},null,2));console.log('PASS connected traversal browser acceptance');
}finally{for(const p of pages)p.close();if(control){try{await control.call('Browser.close');}catch{}control.close();}browser.kill('SIGTERM');await delay(250);await rm(profile,{recursive:true,force:true}).catch(()=>{});}
