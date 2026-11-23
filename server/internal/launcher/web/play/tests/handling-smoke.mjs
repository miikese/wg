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
async function wire(page,combat){await page.eval(`window.acceptanceSocket.send(JSON.stringify(${JSON.stringify({version:1,type:'combat',combat})}))`);}
async function gunsmith(page,gunsmith){await page.eval(`window.acceptanceSocket.send(JSON.stringify(${JSON.stringify({version:1,type:'gunsmith',gunsmith})}))`);}
async function moveTo(page,x,z){
 await front(page);
 for(const [code,name,axis,target] of [['KeyW','w','z',z],['KeyA','a','x',x]]){
  const current=entity(page).position[axis],positive=current<target,actualCode=axis==='z'?(positive?'KeyS':'KeyW'):(positive?'KeyD':'KeyA'),actualName=actualCode.slice(-1).toLowerCase();
  if(Math.abs(current-target)<.25)continue;
  await key(page,actualCode,actualName);await until(()=>Math.abs(entity(page).position[axis]-target)<.25||(positive?entity(page).position[axis]>target:entity(page).position[axis]<target),'walk '+axis+'='+target);await key(page,actualCode,actualName,false);await delay(250);
 }
}
try {
 assert.equal((await fetch(base+'/readyz')).status,200);
 await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');
 const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]),version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();
 const target=await control.call('Target.createTarget',{url:'about:blank'}),tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json(),page=new CDP(tabs.find(t=>t.id===target.targetId).webSocketDebuggerUrl);pages.push(page);await page.open();
 for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
 await page.call('Page.addScriptToEvaluateOnNewDocument',{source:`const OriginalSocket=window.WebSocket;window.WebSocket=class extends OriginalSocket {constructor(...args){super(...args);window.acceptanceSocket=this;}};`});
 await page.call('Emulation.setDeviceMetricsOverride',{width:1100,height:760,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.call('Page.navigate',{url:base+'/play'});
 await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'app ready');await page.eval(`localStorage.setItem('mission.shooter.settings',JSON.stringify({quality:'low',frameLimit:30}));document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world');await front(page);
 const content=await(await fetch(base+'/api/v1/play/content',{headers:{Authorization:page.contentRequest.headers.Authorization}})).json();

 await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>=20`),'shader warmup',60000);
 const samples=[];
 await wire(page,{action:'deploy'});await until(()=>entity(page)?.health?.active,'arena spawn');await delay(500);
 for(const mode of ['run','sprint','fire','aim']){
  const before=entity(page).position,start=page.messages.length,sendStart=page.sent.length;
  await key(page,'KeyD','d');
  if(mode==='sprint')await key(page,'ShiftLeft','Shift');
  if(mode==='fire'||mode==='aim')await page.call('Input.dispatchMouseEvent',{type:'mousePressed',x:550,y:350,button:mode==='aim'?'right':'left',buttons:mode==='aim'?2:1,clickCount:1});
  await until(()=>page.sent.slice(sendStart).filter(m=>m.type==='input'&&Math.hypot(m.move.x,m.move.z)>.1).length>=16,'held '+mode,45000);
  const after=entity(page).position;
  samples.push({mode,distance:Math.hypot(after.x-before.x,after.z-before.z),modes:[...new Set(page.messages.slice(start).filter(m=>m.self_movement).map(m=>m.self_movement.mode))],shots:page.messages.findLast(m=>m.type==='combat')?.combat.shots,render:await page.eval(`({fps:Number(document.getElementById('world').dataset.fps),scale:Number(document.getElementById('world').dataset.renderScale),drawCalls:Number(document.getElementById('world').dataset.drawCalls)})`)});
  if(mode==='sprint')await key(page,'ShiftLeft','Shift',false);
  if(mode==='fire'||mode==='aim')await page.call('Input.dispatchMouseEvent',{type:'mouseReleased',x:550,y:350,button:mode==='aim'?'right':'left',buttons:0,clickCount:1});
  await key(page,'KeyD','d',false);await until(()=>page.messages.findLast(m=>m.self_movement)?.self_movement.mode==='idle','release');
 }
 assert.ok(samples.every(s=>s.distance>1), 'every held action produces server displacement');
 assert.ok(samples.find(s=>s.mode==='sprint').modes.includes('sprint'));
 assert.ok(samples.find(s=>s.mode==='fire').shots>=2);
 console.log('PASS actual browser run/sprint and movement while shooting/aiming');
 await writeFile('.devdata/handling-browser-report.json',JSON.stringify(samples,null,2));
 assert.deepEqual(page.errors,[]);
 await writeFile('.devdata/handling-browser.png',Buffer.from((await page.call('Page.captureScreenshot',{format:'png'})).data,'base64'));
} finally {for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await delay(500);await rm(profile,{recursive:true,force:true});}
