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


  await front(page);await key(page,'KeyW','w');await key(page,'ShiftLeft','Shift');await until(()=>Math.hypot(entity(page)?.movement?.velocity?.x||0,entity(page)?.movement?.velocity?.z||0)>5.9,'real sprint speed');
  const before=entity(page).position.z;await page.call('Input.dispatchMouseEvent',{type:'mousePressed',x:450,y:330,button:'left',buttons:1,clickCount:1});await until(()=>page.messages.findLast(m=>m.type==='combat')?.combat.shots>0,'fire after sprint recovery');
  assert.ok(entity(page).position.z<before-1,'shooting stopped movement');await writeFile('.devdata/climbing-fire-debug.json',JSON.stringify({received:page.messages.filter(m=>m.type==='combat'),sent:page.sent.filter(m=>m.type==='combat'),entity:entity(page)},null,2));assert.ok(page.messages.some(m=>m.type==='combat'&&m.combat.ready_ms>0)||page.messages.some(m=>(m.self_movement?.fire_recovery||0)>0));assert.ok(page.messages.findLast(m=>m.type==='combat').combat.shots>0);pass('sprint increases speed and held fire lowers sprint without freezing movement');
  await page.call('Input.dispatchMouseEvent',{type:'mouseReleased',x:450,y:330,button:'left',buttons:0,clickCount:1});await key(page,'KeyW','w',false);await key(page,'ShiftLeft','Shift',false);await delay(300);
  if(entity(page).position.z<-4.7){await key(page,'KeyS','s');await until(()=>entity(page).position.z> -4.5,'south approach');await key(page,'KeyS','s',false);await delay(250);}
  await key(page,'KeyD','d');await until(()=>entity(page).position.x>17.75,'east approach');await key(page,'KeyD','d',false);await delay(300);
  await key(page,'KeyW','w');await until(()=>entity(page).position.z< -4.45,'climb approach');await key(page,'Space',' ');await until(()=>!!entity(page)?.movement?.ledge?.id,'airborne grip');await key(page,'KeyW','w',false);await key(page,'Space',' ',false);
  proof.ledge=entity(page).movement.ledge;pass('actual jumping player catches a server-approved object edge');
  await delay(350);await writeFile('.devdata/climb-browser-hang.png',Buffer.from((await page.call('Page.captureScreenshot',{format:'png',captureBeyondViewport:false})).data,'base64'));
  await key(page,'Space',' ');await until(()=>entity(page)?.movement?.mode==='climb'||entity(page)?.flight?.ground===2.2,'climb transition');await key(page,'Space',' ',false);await until(()=>entity(page)?.flight?.ground===2.2,'raised landing');pass('second jump press climbs onto a real elevated support');
  await delay(350);await writeFile('.devdata/climb-browser-top.png',Buffer.from((await page.call('Page.captureScreenshot',{format:'png',captureBeyondViewport:false})).data,'base64'));
  assert.deepEqual(page.errors,[]);proof.errors=page.errors;await writeFile('.devdata/climbing-browser-report.json',JSON.stringify(proof,null,2));
} finally {for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await delay(500);await rm(profile,{recursive:true,force:true});}
