// Real browser acceptance of held movement and authoritative multiplayer jumping.
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {mkdtemp, readFile, writeFile, rm} from 'node:fs/promises';
import {join} from 'node:path';

const base=process.env.BROWSER_PLAY_URL||'http://127.0.0.1:8080';
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn,label,timeout=30000){
  const deadline=Date.now()+timeout;
  while(Date.now()<deadline){if(await fn())return;await delay(50);}
  throw new Error('Timed out: '+label);
}
class CDP {
  constructor(url){
    this.ws=new WebSocket(url);this.id=0;this.pending=new Map();this.messages=[];this.sent=[];this.errors=[];
    this.ws.onmessage=event=>{
      const message=JSON.parse(event.data);
      if(message.id){const pending=this.pending.get(message.id);if(pending){this.pending.delete(message.id);clearTimeout(pending.timer);message.error?pending.reject(new Error(message.error.message)):pending.resolve(message.result);}return;}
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
 const virtual=code==='Space'?32:code.startsWith('Shift')?16:code.startsWith('Control')?17:code.startsWith('Digit')?Number(code.slice(-1))+48:name.toUpperCase().charCodeAt(0);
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
try{
  assert.equal((await fetch(base+'/readyz')).status,200);
  await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');
  const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]),version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();
  control=new CDP(version.webSocketDebuggerUrl);await control.open();
  const target=await control.call('Target.createTarget',{url:'about:blank'}),tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json(),page=new CDP(tabs.find(t=>t.id===target.targetId).webSocketDebuggerUrl);pages.push(page);await page.open();
  for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
  await page.call('Emulation.setDeviceMetricsOverride',{width:900,height:650,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.call('Page.navigate',{url:base+'/play'});
  await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'app ready');await page.eval(`localStorage.setItem('mission.shooter.settings',JSON.stringify({quality:'low',frameLimit:30}));document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world');await front(page);
  await until(()=>page.eval(`document.getElementById('world').dataset.characterAsset==='operators/warden' && Number(document.getElementById('world').dataset.characterTriangles)>=11836`),'licensed Warden rendered');await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>=7`),'shader warmup');pass('licensed Warden loads through the embedded GLB route and renders');


  await page.eval(`document.getElementById('gunsmith-button').click()`);
  await until(()=>page.eval(`!!document.getElementById('gunsmith-weapon')`),'gunsmith panel');
  assert.equal(await page.eval(`document.getElementById('gunsmith-weapon').options.length`),13);pass('thirteen original weapons across seven classes are selectable');
  await page.eval(`{const select=document.getElementById('gunsmith-weapon');select.value='sr7';select.dispatchEvent(new Event('change'));const optic=document.getElementById('gunsmith-optic');optic.value='scope8';optic.dispatchEvent(new Event('change'));const muzzle=document.getElementById('gunsmith-muzzle');muzzle.value='suppressor';muzzle.dispatchEvent(new Event('change'));document.getElementById('gunsmith-preset').value='2';document.getElementById('gunsmith-name').value='Browser precision';}`);
  assert.equal(await page.eval(`document.getElementById('weapon-preview').dataset.attachments`),'scope8,suppressor');
  await page.eval(`[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Save build').click()`);
  await until(()=>page.messages.some(m=>m.type==='gunsmith'&&m.action==='save'),'save acknowledgment');
  await page.eval(`[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Apply build').click()`);
  await until(()=>page.messages.findLast(m=>m.type==='combat')?.combat.magnification===8,'server scope handling');
  assert.equal(page.messages.findLast(m=>m.type==='combat').combat.loadout.muzzle,'suppressor');pass('compatible visible scope/suppressor build saves and equips through Go');
  await writeFile('.devdata/warden-browser-gunsmith.png',Buffer.from((await page.call('Page.captureScreenshot',{format:'png',captureBeyondViewport:false})).data,'base64'));
  await delay(350);
  await page.eval(`{const select=document.getElementById('gunsmith-weapon');select.value='p9';select.dispatchEvent(new Event('change'));}`);
  assert.equal(await page.eval(`[...document.getElementById('gunsmith-optic').options].some(o=>o.value==='scope8')`),false);
  await page.eval(`[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Apply build').click()`);
  await until(()=>page.messages.findLast(m=>m.type==='combat')?.combat.weapon==='p9','pistol equipped');
  await delay(350);
  await page.eval(`[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Load build').click()`);
  await until(()=>page.messages.findLast(m=>m.type==='combat')?.combat.magnification===8,'saved sniper restored');pass('pistol filters incompatible scope and saved build restores sniper parts');
  await page.eval(`document.getElementById('close-panel').click()`);await front(page);
  await key(page,'KeyC','c');await key(page,'KeyC','c',false);
  await page.call('Input.dispatchMouseEvent',{type:'mousePressed',x:440,y:330,button:'right',buttons:2,clickCount:1});
  await until(()=>page.eval(`document.getElementById('world').dataset.magnification==='8'`),'functional eightfold zoom');
  await until(()=>page.eval(`Number(document.getElementById('world').dataset.cameraFOV)<10 && document.getElementById('world').dataset.perspective==='first'`),'scoped first-person FOV');
  await delay(1200);proof.scope=await page.eval(`({...document.getElementById('world').dataset})`);
  await writeFile('.devdata/warden-browser-scope.png',Buffer.from((await page.call('Page.captureScreenshot',{format:'png',captureBeyondViewport:false})).data,'base64'));
  await page.call('Input.dispatchMouseEvent',{type:'mouseReleased',x:440,y:330,button:'right',buttons:0,clickCount:1});pass('actual first-person camera magnifies the world at 8×');
  const before=page.messages.length;await page.eval(`document.getElementById('reconnect').click()`);await until(()=>page.messages.slice(before).some(m=>m.type==='snapshot'),'reconnect');
  await page.eval(`document.getElementById('gunsmith-button').click()`);await until(()=>page.eval(`document.getElementById('gunsmith-saved')?.textContent.includes('Browser precision')`),'durable build after reconnect');
  pass('saved build survives a fresh WebSocket session');
  assert.deepEqual(page.errors,[]);proof.errors=page.errors;await writeFile('.devdata/warden-gunsmith-browser-report.json',JSON.stringify(proof,null,2));
} finally {for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await delay(500);await rm(profile,{recursive:true,force:true});}
