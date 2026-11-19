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
const out=process.env.BROWSER_TEST_OUTPUT||'.devdata/jump-browser';await mkdir(out,{recursive:true});
const check=value=>{checks.push(value);console.log('PASS '+value);};
async function openGuest(port){
 const target=await control.call('Target.createTarget',{url:'about:blank'}),targets=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json();
 const page=new CDP(targets.find(t=>t.id===target.targetId).webSocketDebuggerUrl);pages.push(page);await page.open();
 for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
 await page.call('Emulation.setDeviceMetricsOverride',{width:960,height:720,deviceScaleFactor:1,mobile:false});
 await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});
 await page.call('Page.navigate',{url:base+'/play'});
 await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'guest controls');
 await page.eval(`document.getElementById('guest-play').click()`);
 await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world entry');
 await page.eval(`document.getElementById('quality').value='low';document.getElementById('quality').dispatchEvent(new Event('change'));document.getElementById('world').focus()`);
 return page;
}
const selfID=p=>p.messages.findLast(m=>m.type==='snapshot').self_id;
function worldFlight(page,id,start=0,airborne=true){return page.messages.slice(start).some(m=>[...(m.entities||[]),...(m.added||[]),...(m.updated||[])].some(e=>e.id===id&&(e.flight?.height>0)===airborne));}
function landedWorld(page,id,start){let flew=false;for(const m of page.messages.slice(start))for(const e of [...(m.entities||[]),...(m.added||[]),...(m.updated||[])])if(e.id===id){if(e.flight?.height>0)flew=true;else if(flew&&e.flight?.height===0)return true;}return false;}
function landedMission(page,start){let flew=false;for(const m of page.messages.slice(start))if(m.type==='mission'){if(m.mission.flight.height>0)flew=true;else if(flew&&m.mission.flight.height===0)return true;}return false;}
async function space(page){await page.call('Input.dispatchKeyEvent',{type:'keyDown',code:'Space',key:' ',windowsVirtualKeyCode:32});await page.call('Input.dispatchKeyEvent',{type:'keyUp',code:'Space',key:' ',windowsVirtualKeyCode:32});}
async function arc(a,b,trigger,label){
 const startA=a.messages.length,startB=b.messages.length,sent=a.sent.length,id=selfID(a);
 await trigger();await until(()=>a.sent.slice(sent).some(m=>m.type==='input'&&m.jump===true),label+' input');
 await until(()=>worldFlight(a,id,startA)&&worldFlight(b,id,startB),label+' shared takeoff');
 await until(()=>landedWorld(b,id,startB),label+' shared landing');
 assert.equal(a.sent.slice(sent).filter(m=>m.type==='input'&&m.jump===true).length,1,'press must send one jump');
 for(const msg of b.messages.slice(startB))for(const entity of [...(msg.added||[]),...(msg.updated||[])])if(entity.id===id){assert.ok(entity.flight.height<=.9+1e-9);assert.ok(Math.hypot(entity.position.x,entity.position.z)<.001);}
 check(label+' sends one jump, both tabs see takeoff/landing, and height stays at or below 0.9m');
}
try{
 await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');
 const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]);
 const version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();
 const a=await openGuest(port),b=await openGuest(port);assert.notEqual(selfID(a),selfID(b));
 await until(()=>worldFlight(b,selfID(a),0,false),'nearby guest');
 await arc(a,b,()=>space(a),'Space');
 await a.eval(`document.getElementById('chat-text').focus()`);const typing=a.sent.length;await space(a);await delay(300);assert.ok(!a.sent.slice(typing).some(m=>m.jump));await a.eval(`document.getElementById('world').focus()`);check('Space in chat never sends a jump');
 await a.call('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});await a.call('Emulation.setTouchEmulationEnabled',{enabled:true,maxTouchPoints:5});
 const button=await a.eval(`(()=>{const r=document.getElementById('touch-jump').getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2,width:r.width,height:r.height}})()`);assert.ok(button.width>0&&button.height>=40);
 await arc(a,b,async()=>{await a.call('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{id:1,x:button.x,y:button.y}]});await a.call('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});},'Phone Jump');
 assert.equal(await a.eval(`document.documentElement.scrollWidth<=innerWidth`),true);check('phone layout fits at 390px with a reachable Jump button');
 await a.eval(`window.testPad={index:0,id:'Jump acceptance',connected:true,mapping:'standard',axes:[0,0,0,0],buttons:Array.from({length:16},()=>({pressed:false,value:0}))};Object.defineProperty(navigator,'getGamepads',{configurable:true,value:()=>[window.testPad]})`);
 await a.eval(`new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))`);
 await arc(a,b,async()=>{const padStart=a.sent.length;await a.eval(`testPad.buttons[11]={pressed:true,value:1}`);await until(()=>a.sent.slice(padStart).some(m=>m.jump),'controller jump');await a.eval(`testPad.buttons[11]={pressed:false,value:0}`);},'Controller R3');
 await a.eval(`document.getElementById('missions-button').click()`);await until(()=>a.eval(`[...document.querySelectorAll('#panel-body button')].some(b=>b.textContent==='Start solo mission')`),'mission board');
 await a.eval(`[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Start solo mission').click()`);await until(()=>a.messages.findLast(m=>m.type==='mission')?.mission.lifecycle==='lobby','solo lobby');
 await a.eval(`document.getElementById('touch-action').click()`);await until(()=>a.messages.findLast(m=>m.type==='mission')?.mission.lifecycle==='running','solo running');
 await a.eval(`document.getElementById('world').focus()`);const missionStart=a.messages.length;await space(a);await until(()=>a.messages.slice(missionStart).some(m=>m.type==='mission'&&m.mission.flight.height>0),'solo takeoff');
 await until(()=>landedMission(a,missionStart),'solo landing');check('solo mission publishes authoritative jump height and landing');
 const returnStart=a.messages.length;await a.eval(`document.getElementById('leave-mission').click()`);await until(()=>a.messages.slice(returnStart).some(m=>m.type==='snapshot'&&m.zone_id==='hub'),'mission return');
 await a.eval(`testPad=null;document.getElementById('touch-home').click()`);await until(()=>a.messages.findLast(m=>m.type==='snapshot')?.zone_id.startsWith('house:'),'home entry');
 const homeStart=a.messages.length;await a.eval(`document.getElementById('world').focus()`);await space(a);await until(()=>worldFlight(a,selfID(a),homeStart),'private home takeoff');await until(()=>landedWorld(a,selfID(a),homeStart),'private home landing');check('private homes inherit jumping and reset flight on transfer');
 await until(()=>a.eval(`Number(document.getElementById('world').dataset.renderFrames)>0`),'rendered world');
 const screenshot=await a.call('Page.captureScreenshot',{format:'png'});await writeFile(join(out,'phone-home.png'),Buffer.from(screenshot.data,'base64'));
 for(const p of pages){assert.deepEqual(p.errors,[]);for(const input of p.sent.filter(m=>m.type==='input')){assert.ok(Object.keys(input).every(k=>['version','type','seq','move','jump'].includes(k)));assert.ok(Math.hypot(input.move.x,input.move.z)<=1.000001);}await p.eval(`document.getElementById('logout').click()`);}
 check('both clients send only input intent and report no browser runtime errors');
 await writeFile(join(out,'report.json'),JSON.stringify({passed:true,checks},null,2));
}finally{
 for(const p of pages)p.close();control?.close();browser.kill('SIGTERM');await Promise.race([new Promise(r=>browser.once('exit',r)),delay(1500)]);if(browser.exitCode===null)browser.kill('SIGKILL');await rm(profile,{recursive:true,force:true,maxRetries:5,retryDelay:100});
}
