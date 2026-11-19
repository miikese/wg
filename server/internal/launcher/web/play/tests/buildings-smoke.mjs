import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {mkdtemp,readFile,writeFile,rm} from 'node:fs/promises';
import {join} from 'node:path';
import {navigator} from './building-navigation.mjs';
import {containsBuilding,toWorld} from '../building-layout.js';
import {furnitureTargets} from '../furniture-layout.js';
const base=process.env.BROWSER_PLAY_URL||'http://127.0.0.1:8080',delay=ms=>new Promise(r=>setTimeout(r,ms));
const profile=await mkdtemp('/tmp/mission-buildings-chrome-');
const browser=spawn('google-chrome',['--headless','--no-sandbox',...(process.env.BROWSER_TEST_GPU==='1'?['--use-angle=gl','--ignore-gpu-blocklist']:['--use-angle=swiftshader','--enable-unsafe-swiftshader']),'--disable-dev-shm-usage','--disable-background-networking','--disable-extensions','--disable-background-timer-throttling','--disable-renderer-backgrounding','--remote-debugging-port=0',`--user-data-dir=${profile}`,'about:blank'],{stdio:['ignore','ignore','pipe']});
let stderr='';browser.stderr.on('data',b=>stderr=(stderr+b).slice(-1500));
async function until(fn,label,timeout=30000){const end=Date.now()+timeout;while(Date.now()<end){if(await fn())return;await delay(50);}throw new Error('Timed out '+label);}
class CDP{
 constructor(url){this.ws=new WebSocket(url);this.id=0;this.pending=new Map();this.messages=[];this.responses=[];this.errors=[];this.sent=[];this.ws.onmessage=e=>{const m=JSON.parse(e.data);if(m.id){const p=this.pending.get(m.id);if(p){this.pending.delete(m.id);clearTimeout(p.timer);m.error?p.reject(new Error(m.error.message)):p.resolve(m.result);}return;}if(m.method==='Runtime.exceptionThrown')this.errors.push(m.params.exceptionDetails.exception?.description||m.params.exceptionDetails.text);if(m.method==='Network.responseReceived')this.responses.push(m.params);for(const [method,list]of [['Network.webSocketFrameReceived',this.messages],['Network.webSocketFrameSent',this.sent]])if(m.method===method)try{list.push(JSON.parse(m.params.response.payloadData));}catch{}};}
 async open(){if(this.ws.readyState!==1)await new Promise((r,j)=>{this.ws.onopen=r;this.ws.onerror=j;});}
 call(method,params={}){return new Promise((resolve,reject)=>{const id=++this.id,timer=setTimeout(()=>{this.pending.delete(id);reject(new Error('CDP '+method));},30000);this.pending.set(id,{resolve,reject,timer});this.ws.send(JSON.stringify({id,method,params}));});}
 async eval(expression){const r=await this.call('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true});if(r.exceptionDetails)throw new Error(r.exceptionDetails.exception?.description||r.exceptionDetails.text);return r.result.value;}
 close(){this.ws.close();}
}
let control;const pages=[],checks=[],proof={checks};const pass=text=>{checks.push(text);console.log('PASS '+text);};
try{
 await until(async()=>{try{return (await fetch(base+'/readyz')).status===200;}catch{return false;}},'gateway readiness');
 await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome');const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]),version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();
 for(let i=0;i<2;i++){
  const target=await control.call('Target.createTarget',{url:'about:blank'}),tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json(),page=new CDP(tabs.find(t=>t.id===target.targetId).webSocketDebuggerUrl);await page.open();pages.push(page);
  for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');await page.call('Emulation.setDeviceMetricsOverride',{width:Number(process.env.BROWSER_TEST_WIDTH)||960,height:Number(process.env.BROWSER_TEST_HEIGHT)||640,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.call('Page.navigate',{url:base+'/play'});
  await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'guest button');await page.eval(`document.getElementById('quality').value='low';document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'hub join');await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>0`),'rendering');
 }
 const [a,b]=pages,response=a.responses.find(r=>r.response.url===base+'/api/v1/play/content'),body=await a.call('Network.getResponseBody',{requestId:response.requestId}),content=JSON.parse(body.base64Encoded?Buffer.from(body.body,'base64').toString():body.body),zone=content.world.zones[0],nav=navigator(a,zone),other=navigator(b,zone);
 for(const room of process.env.BROWSER_TEST_INTERIORS_ONLY==='1'?[]:zone.buildings){
  await a.call('Page.bringToFront');await nav.moveTo(toWorld(room,{x:0,z:0}));await until(()=>a.eval(`document.getElementById('world').dataset.insideBuilding===${JSON.stringify(room.id)}&&Number(document.getElementById('world').dataset.roofOpacity)<.1`),'inside/faded '+room.id);
  const state=await a.eval(`(()=>{const c=document.getElementById('world');return {camera:JSON.parse(c.dataset.cameraPosition),roof:Number(c.dataset.roofOpacity),lights:Number(c.dataset.dynamicPointLights),calls:Number(c.dataset.drawCalls),triangles:Number(c.dataset.triangles)}})()`);assert.ok(containsBuilding(room,state.camera,room.wall_thickness));assert.ok(state.camera.y<room.height);assert.ok(state.roof<.1);assert.ok(state.lights<=4);
  assert.equal(a.messages.findLast(m=>m.type==='snapshot').zone_id,'hub');pass(`${room.id}: authoritative door entry without transfer, contained camera and faded roof`);
  if(room.kind==='cafe'){await b.call('Page.bringToFront');await other.moveTo(toWorld(room,{x:0,z:0}));await until(()=>b.messages.some(m=>[...(m.entities||[]),...(m.added||[]),...(m.updated||[])].some(e=>e.id===a.messages.find(m=>m.type==='snapshot').self_id&&containsBuilding(room,e.position))),'shared cafe visibility');pass('two players share the cafe and see each other');await other.moveTo({x:0,z:0});}
  await a.call('Page.bringToFront');await nav.moveTo({x:0,z:0});
 }
 if(process.env.BROWSER_TEST_INTERIORS==='1'){
  const mirror=furnitureTargets(zone).find(t=>t.kind==='wardrobe'),briefing=furnitureTargets(zone).find(t=>t.kind==='missions');
  if(process.env.BROWSER_TEST_SITTING_ONLY!=='1'){
  for(const [page,walk] of [[a,nav],[b,other]]){await page.call('Page.bringToFront');await walk.moveTo(mirror.position);await page.eval(`document.dispatchEvent(new KeyboardEvent('keydown',{code:'KeyE',key:'e',bubbles:true}));document.dispatchEvent(new KeyboardEvent('keyup',{code:'KeyE',key:'e',bubbles:true}));`);await until(()=>page.eval(`!!document.getElementById('wardrobe-preview')&&!document.getElementById('panel').hidden`),'mirror wardrobe');}
  for(const page of pages){await page.call('Page.bringToFront');const start=page.messages.length;await page.eval(`(()=>{const b=[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Equip');if(!b)throw new Error('No owned item to equip');b.click();})()`);await until(()=>page.messages.slice(start).some(m=>m.type==='wardrobe'&&m.action==='equip'),'confirmed equip');await page.eval(`document.getElementById('close-panel').click()`);}
  pass('both players use the store mirror and receive server-confirmed equipment');
  for(const [page,walk] of [[a,nav],[b,other]]){await page.call('Page.bringToFront');await walk.moveTo(briefing.position);await page.eval(`document.dispatchEvent(new KeyboardEvent('keydown',{code:'KeyE',key:'e',bubbles:true}));document.dispatchEvent(new KeyboardEvent('keyup',{code:'KeyE',key:'e',bubbles:true}));`);await until(()=>page.eval(`!document.getElementById('panel').hidden&&document.getElementById('panel-body').textContent.includes('Start solo mission')`),'briefing board');}
  pass('both players open the mission board from the briefing table');for(const page of pages)await page.eval(`document.getElementById('close-panel').click()`);
  }
  const seats=furnitureTargets(zone).filter(t=>t.id.startsWith('cafe:cafe_sofa:'));
  const selfID=page=>page.messages.find(m=>m.type==='snapshot').self_id;
  const latestEntity=(page,id)=>page.messages.flatMap(m=>[...(m.entities||[]),...(m.added||[]),...(m.updated||[])]).findLast(e=>e.id===id);
  const action=page=>page.eval(`document.dispatchEvent(new KeyboardEvent('keydown',{code:'KeyE',key:'e',bubbles:true}));document.dispatchEvent(new KeyboardEvent('keyup',{code:'KeyE',key:'e',bubbles:true}));`);
  for(const [index,page,walk] of [[0,a,nav],[1,b,other]]){
   await page.call('Page.bringToFront');await walk.moveTo(seats[index].position,.35);
   if(index===0)await action(page);else await page.eval(`document.getElementById('touch-action').click()`);
   await until(()=>latestEntity(page,selfID(page))?.pose?.target_id===seats[index].id,'confirmed sofa seat');
   await until(()=>page.eval(`document.getElementById('world').dataset.animation==='sit'`),'rendered sit pose');
   const camera=JSON.parse(await page.eval(`document.getElementById('world').dataset.cameraPosition`));
   assert.ok(Math.hypot(camera.x-seats[index].position.x,camera.z-seats[index].position.z)>2,'seated camera must show the character and furniture');
  }
  for(const page of pages)for(const peer of pages)assert.ok(latestEntity(page,selfID(peer))?.pose?.kind==='sit');
  pass('two sofa seats are authoritative, shared between tabs and rendered sitting through keyboard and touch actions');
  if(process.env.BROWSER_TEST_SITTING_SCREENSHOT){await a.call('Page.bringToFront');const shot=await a.call('Page.captureScreenshot',{format:'png'});await writeFile(process.env.BROWSER_TEST_SITTING_SCREENSHOT,Buffer.from(shot.data,'base64'));}
  await a.call('Page.bringToFront');await action(a);await until(()=>latestEntity(b,selfID(a))?.pose===null,'shared explicit stand');
  await b.call('Page.bringToFront');await pageKey(b,'keydown','w');await delay(120);await pageKey(b,'keyup','w');await until(()=>latestEntity(a,selfID(b))?.pose===null,'movement stand');
  pass('E and movement clear sitting for both tabs');
  await a.call('Page.bringToFront');await nav.moveTo(seats[0].position,.35);await action(a);await until(()=>latestEntity(b,selfID(a))?.pose?.kind==='sit','sit before reconnect');
  await a.eval(`document.getElementById('reconnect').click()`);await until(()=>a.messages.filter(m=>m.type==='snapshot').length===2,'reconnected snapshot');
  assert.equal(a.messages.findLast(m=>m.type==='snapshot').entities.find(e=>e.id===selfID(a)).pose,null);
  await b.call('Page.bringToFront');await other.moveTo(seats[0].position,.35);await action(b);await until(()=>latestEntity(b,selfID(b))?.pose?.target_id===seats[0].id,'reclaimed disconnected seat');await action(b);
  pass('reconnect resets the pose and releases the old seat for the other player');
 }
 await a.call('Page.bringToFront');if(process.env.BROWSER_TEST_SITTING_ONLY!=='1')await nav.moveTo(zone.buildings[0].position);await delay(1000);proof.renderer=await a.eval(`(()=>{const g=document.getElementById('world').getContext('webgl2'),e=g.getExtension('WEBGL_debug_renderer_info');return e?g.getParameter(e.UNMASKED_RENDERER_WEBGL):'unknown';})()`);proof.fps=Number(await a.eval(`document.getElementById('world').dataset.fps`));proof.quality='low';
 if(process.env.BROWSER_TEST_SCREENSHOT){const shot=await a.call('Page.captureScreenshot',{format:'png'});await writeFile(process.env.BROWSER_TEST_SCREENSHOT,Buffer.from(shot.data,'base64'));}
 for(const page of pages){assert.deepEqual(page.errors,[]);for(const m of page.sent.filter(m=>m.type==='input'))assert.deepEqual(Object.keys(m).sort(),['move','seq','type','version']);await page.eval(`document.getElementById('logout').click()`);}
 proof.passed=true;if(process.env.BROWSER_TEST_REPORT)await writeFile(process.env.BROWSER_TEST_REPORT,JSON.stringify(proof,null,2)+'\n');console.log(JSON.stringify(proof));
}catch(e){console.error(stderr);for(const p of pages)console.error(p.errors);throw e;}
finally{for(const p of pages)p.close();control?.close();browser.kill('SIGTERM');await Promise.race([new Promise(r=>browser.once('exit',r)),delay(1500)]);if(browser.exitCode===null)browser.kill('SIGKILL');await rm(profile,{recursive:true,force:true,maxRetries:5,retryDelay:100});}

async function pageKey(page,type,key){await page.eval(`document.dispatchEvent(new KeyboardEvent(${JSON.stringify(type)},{code:'Key'+${JSON.stringify(key.toUpperCase())},key:${JSON.stringify(key)},bubbles:true}));`);}
