// Two rendered clients: server HP, incoming damage, full bar loss, death and respawn.
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {mkdtemp, readFile, writeFile, rm} from 'node:fs/promises';
import {join} from 'node:path';

const base=process.env.BROWSER_PLAY_URL||'http://127.0.0.1:8080';
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn,label,timeout=60000){
  const deadline=Date.now()+timeout;
  while(Date.now()<deadline){if(await fn())return;await delay(50);}
  for(const [index,page] of pages.entries())await writeFile(`.devdata/health-smoke-failure-${index}.json`,JSON.stringify({label,errors:page.errors,received:page.messages.filter(m=>m.type==='error'||[...(m.updated||[]),...(m.added||[])].some(e=>e.pose)).concat(page.messages.slice(-5)),sent:page.sent.filter(m=>m.jump||m.type==='traverse'||m.type==='combat').concat(page.sent.slice(-10))},null,2));throw new Error('Timed out: '+label);
}
class CDP {
  constructor(url){
    this.ws=new WebSocket(url);this.id=0;this.pending=new Map();this.messages=[];this.sent=[];this.errors=[];
    this.ws.onmessage=event=>{
      const message=JSON.parse(event.data);
      if(message.id){const pending=this.pending.get(message.id);if(pending){this.pending.delete(message.id);clearTimeout(pending.timer);message.error?pending.reject(new Error(message.error.message)):pending.resolve(message.result);}return;}
      if(message.method==='Network.requestWillBeSent'&&message.params.request.url.endsWith('/api/v1/play/content'))this.contentRequest=message.params.request;
      if(message.method==='Runtime.exceptionThrown')this.errors.push(message.params.exceptionDetails.exception?.description||message.params.exceptionDetails.text);
      for(const [method,list] of [['Network.webSocketFrameReceived',this.messages],['Network.webSocketFrameSent',this.sent]]){
        if(message.method===method)try{list.push(JSON.parse(message.params.response.payloadData));}catch{}
      }
    };
  }
  async open(){if(this.ws.readyState!==1)await new Promise((resolve,reject)=>{this.ws.onopen=resolve;this.ws.onerror=reject;});}
  call(method,params={}){
    return new Promise((resolve,reject)=>{const id=++this.id,timer=setTimeout(()=>{this.pending.delete(id);reject(new Error('CDP '+method));},30000);this.pending.set(id,{resolve,reject,timer});this.ws.send(JSON.stringify({id,method,params}));});
  }
  async eval(expression){const response=await this.call('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true});if(response.exceptionDetails)throw new Error(response.exceptionDetails.exception?.description||response.exceptionDetails.text);return response.result.value;}
  close(){this.ws.close();}
}
function entity(page,id=page.messages.findLast(m=>m.type==='snapshot')?.self_id){
  for(let i=page.messages.length-1;i>=0;i--){const frame=page.messages[i],found=[...(frame.entities||[]),...(frame.added||[]),...(frame.updated||[])].find(e=>e.id===id);if(found)return found;}
}
function flights(frames,id){return frames.flatMap(frame=>[...(frame.entities||[]),...(frame.added||[]),...(frame.updated||[])]).filter(e=>e.id===id).map(e=>e.flight);}
const profile=await mkdtemp('/tmp/mission-controls-chrome-');
const browser=spawn('google-chrome',['--headless','--no-sandbox',...(process.env.BROWSER_TEST_GPU==='1'?['--enable-gpu','--use-angle=gl','--ignore-gpu-blocklist']:['--use-angle=swiftshader','--enable-unsafe-swiftshader']),'--disable-dev-shm-usage','--disable-background-networking','--disable-extensions','--disable-background-timer-throttling','--disable-backgrounding-occluded-windows','--disable-renderer-backgrounding','--remote-debugging-port=0',`--user-data-dir=${profile}`,'about:blank'],{stdio:['ignore','ignore','pipe']});
let stderr='';browser.stderr.on('data',chunk=>stderr=(stderr+chunk).slice(-1500));
const pages=[],checks=[],proof={checks};let control;
const pass=text=>{checks.push(text);console.log('PASS '+text);};
async function front(page){
  for(const other of pages)if(other!==page)await other.call('Emulation.setFocusEmulationEnabled',{enabled:false});
  await page.call('Page.bringToFront');await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});
  await page.eval(`document.getElementById('world').focus()`);
}
async function key(page,code,name,down=true){
 const virtual=code==='Space'?32:code.startsWith('Shift')?16:code.startsWith('Control')?17:code.startsWith('Alt')?18:code.startsWith('Digit')?Number(code.slice(-1))+48:name.toUpperCase().charCodeAt(0);
 await page.call('Input.dispatchKeyEvent',{type:down?'keyDown':'keyUp',code,key:name,windowsVirtualKeyCode:virtual});
}
async function jump(page,trigger,label,observer){
  await front(page);await until(()=>entity(page)?.flight?.height===0,'grounded before '+label);
  const id=entity(page).id,start=page.messages.length,otherStart=observer?.messages.length;
  await trigger();await until(()=>flights(page.messages.slice(start),id).some(f=>f?.height>.1),label+' takeoff');
  if(observer)await until(()=>flights(observer.messages.slice(otherStart),id).some(f=>f?.height>.1),label+' shared takeoff');
  await until(()=>entity(page)?.flight?.height===0&&entity(page)?.flight?.velocity===0,label+' landing');
  if(observer)await until(()=>entity(observer,id)?.flight?.height===0,label+' shared landing');
  const heights=flights(page.messages.slice(start),id).map(f=>f.height);
  assert.ok(heights.every(h=>h>=0&&h<=2),'server bounds jump height');pass(label+' takes off and lands'+(observer?' in both tabs':''));
}
async function wire(page,combat){await page.eval(`window.acceptanceSocket.send(JSON.stringify(${JSON.stringify({version:1,type:'combat',combat})}))`);}
async function gunsmith(page,gunsmith){await page.eval(`window.acceptanceSocket.send(JSON.stringify(${JSON.stringify({version:1,type:'gunsmith',gunsmith})}))`);}
async function moveTo(page,x,z){
 await front(page);
 await page.eval(`window.acceptancePad={id:'Acceptance',index:0,connected:true,mapping:'standard',axes:[0,0,0,0],buttons:Array.from({length:16},()=>({pressed:false,value:0}))};Object.defineProperty(navigator,'getGamepads',{configurable:true,value:()=>[window.acceptancePad]})`);
 await until(()=>page.eval(`!document.getElementById('controller-status').hidden`),'neutral controller ready');await delay(300);
 for(const [axis,target] of [['z',z],['x',x]]){
  const deadline=Date.now()+45000;let previous;
  while(Math.abs(entity(page).position[axis]-target)>.15&&Date.now()<deadline){
   const delta=target-entity(page).position[axis],amount=Math.sign(delta)*(Math.abs(delta)>4?1:.25);
   if(previous!==amount){await page.eval(`window.acceptancePad.axes=${JSON.stringify(axis==='x'?[amount,0,0,0]:[0,amount,0,0])}`);previous=amount;}
   await delay(60);
  }
  await page.eval(`window.acceptancePad.axes=[0,0,0,0]`);await delay(350);
  assert.ok(Math.abs(entity(page).position[axis]-target)<.8,'controller approach missed '+axis);
 }
 await page.eval(`Object.defineProperty(navigator,'getGamepads',{configurable:true,value:()=>[]})`);await delay(300);
}

try {
 assert.equal((await fetch(base+'/readyz')).status,200);
 await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');
 const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]),version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();
 for(let i=0;i<2;i++){
  const target=await control.call('Target.createTarget',{url:'about:blank'}),tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json(),page=new CDP(tabs.find(t=>t.id===target.targetId).webSocketDebuggerUrl);pages.push(page);await page.open();
  for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
  await page.call('Page.addScriptToEvaluateOnNewDocument',{source:`const OriginalSocket=window.WebSocket;window.WebSocket=class extends OriginalSocket {constructor(...args){super(...args);window.acceptanceSocket=this;}};`});
  await page.call('Emulation.setDeviceMetricsOverride',{width:1100,height:760,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.call('Page.navigate',{url:base+'/play'});
  await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'app ready');await page.eval(`localStorage.setItem('mission.shooter.settings',JSON.stringify({quality:'low',frameLimit:30}));document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world');await front(page);await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>=3`),'game rendered');
 }
 const [a,b]=pages,aid=entity(a).id,bid=entity(b).id;
 await front(a);await a.eval(`document.getElementById('combat-deploy').click()`);await until(()=>entity(a)?.health?.active,'first deployment');await front(b);await b.eval(`document.getElementById('combat-deploy').click()`);await until(()=>entity(b)?.health?.active,'second deployment');await until(()=>entity(a,bid)?.health?.active&&entity(b,aid)?.health?.active,'deployment replicated');pass('two rendered clients deploy through real controls and see authoritative arena health');
 await delay(2300);await front(a);
 let pa=entity(a).position,pb=entity(b).position,yaw=Math.atan2(-(pb.x-pa.x),-(pb.z-pa.z));
 await front(b);await wire(a,{action:'fire',yaw,pitch:0});await until(()=>entity(b).health.hp===75,'body damage');await until(()=>entity(a,bid)?.health?.hp===75,'replicated body damage');assert.equal(a.messages.findLast(m=>m.type==='combat').combat.ammo,29);pass('server confirms body damage, ammo consumption and matching observer HP');
 await until(()=>b.eval(`document.getElementById('health-value').textContent==='75'&&!document.getElementById('health-loss').hidden`),'victim displays actual HP loss');
 const wounded=await b.eval(`({hp:document.getElementById('health-value').textContent,loss:document.getElementById('health-loss').textContent,fill:document.getElementById('health-fill').style.width,trail:document.getElementById('health-trail').style.width,barHP:document.getElementById('health-fill').parentElement.getAttribute('aria-valuenow')})`);
 assert.equal(wounded.loss,'-25 HP');assert.equal(wounded.fill,'75%');assert.equal(wounded.barHP,'75');assert.ok(parseFloat(wounded.trail)>75);
 await writeFile('.devdata/health-browser-hit.png',Buffer.from((await b.call('Page.captureScreenshot',{format:'png',captureBeyondViewport:false})).data,'base64'));
 pass('victim sees 75 HP, -25 HP and a trailing health bar after an accepted shot');

 await gunsmith(a,{action:'configure',loadout:{weapon:'sr7',optic:'scope8'}});await until(()=>a.messages.findLast(m=>m.type==='combat')?.combat.weapon==='sr7','sniper equipped');await delay(1100);
 await wire(a,{action:'fire',yaw,pitch:0});await until(()=>a.messages.findLast(m=>m.type==='combat')?.combat.shots>=2,'accepted sniper shot');await until(()=>entity(b).health.dead,'sniper death');await until(()=>entity(a,bid)?.health?.dead,'replicated death');pass('sniper damage kills and death replicates');
 await until(()=>b.eval(`document.getElementById('health-value').textContent==='0'&&document.getElementById('combat-status').textContent.startsWith('RESPAWNING')`),'zero HP and visible respawn countdown');
 await writeFile('.devdata/health-browser-death.png',Buffer.from((await b.call('Page.captureScreenshot',{format:'png',captureBeyondViewport:false})).data,'base64'));
 await until(()=>!entity(b).health.dead&&entity(b).health.hp===100,'server respawn');pass('server respawns the victim with full health');

 await until(()=>b.eval(`document.getElementById('health-value').textContent==='100'&&document.getElementById('health-loss').hidden&&!document.getElementById('health-fill').parentElement.classList.contains('low-health')`),'respawn clears damage and low-health UI');
 assert.equal(await b.eval(`document.getElementById('notice').hidden`),true,'stale in-flight death input created an error banner');
 pass('respawn restores the displayed bar and clears the damage warning');
 for(const page of pages)assert.deepEqual(page.errors,[]);
 proof.wounded=wounded;proof.errors=[];await writeFile('.devdata/health-browser-report.json',JSON.stringify(proof,null,2));
} finally {for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await new Promise(resolve=>{if(browser.exitCode!==null||browser.signalCode!==null)resolve();else browser.once('exit',resolve);});await rm(profile,{recursive:true,force:true,maxRetries:10,retryDelay:200});}
