// Targeted real-input acceptance through Chrome DevTools; no browser package.
import {spawn} from 'node:child_process';
import {mkdtemp,readFile,rm,writeFile} from 'node:fs/promises';
import {join} from 'node:path';
import assert from 'node:assert/strict';
import {verifyHubCollision} from './collision-browser-check.mjs';

const base=process.env.BROWSER_PLAY_URL||'http://127.0.0.1:8080';
assert.equal((await fetch(base+'/readyz')).status,200,'gateway readiness');
const profile=await mkdtemp('/tmp/mission-movement-chrome-');
const browser=spawn('google-chrome',['--headless','--no-sandbox','--use-angle=swiftshader','--enable-unsafe-swiftshader','--disable-dev-shm-usage','--disable-crash-reporter','--disable-breakpad','--disable-background-networking','--disable-extensions','--disable-component-update','--disable-sync','--no-first-run','--disable-background-timer-throttling','--disable-backgrounding-occluded-windows','--disable-renderer-backgrounding','--remote-debugging-port=0',`--user-data-dir=${profile}`,'about:blank'],{stdio:['ignore','ignore','pipe']});
let stderr='';browser.stderr.on('data',chunk=>stderr=(stderr+chunk).slice(-1000));
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn,label,timeout=20000){const end=Date.now()+timeout;while(Date.now()<end){if(await fn())return;await delay(50);}throw new Error('Timed out: '+label);}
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
  call(method,params={}){const id=++this.id;return new Promise((resolve,reject)=>{const timer=setTimeout(()=>{this.pending.delete(id);reject(new Error('CDP timeout: '+method));},20000);this.pending.set(id,{resolve,reject,timer});this.ws.send(JSON.stringify({id,method,params}));});}
  async eval(expression){const r=await this.call('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true});if(r.exceptionDetails)throw new Error(r.exceptionDetails.exception?.description||r.exceptionDetails.text);return r.result.value;}
  close(){this.ws.close();}
}
let control,page;const checks=[];
function check(text){checks.push(text);console.log('PASS '+text);}
const key=(code,name,down=true)=>page.call('Input.dispatchKeyEvent',{type:down?'keyDown':'keyUp',code,key:name});
async function vector(events,expected){
  const start=page.sent.length;
  try{
    for(const [code,name] of events)await key(code,name);
    await until(()=>page.sent.slice(start).some(m=>m.type==='input'&&Math.hypot(m.move.x-expected.x,m.move.z-expected.z)<.001),'camera-relative input message',3000);
  }finally{for(const [code,name] of events)await key(code,name,false);}
}
function serverSample(){
  const index=page.messages.findLastIndex(m=>m.type==='snapshot'),snapshot=page.messages[index];
  let entity=snapshot?.entities.find(e=>e.id===snapshot.self_id);
  for(const m of page.messages.slice(index+1)){const self=[...(m.updated||[]),...(m.added||[])].find(e=>e.id===snapshot?.self_id);if(self)entity=self;}
  assert.ok(entity,'authoritative self sample');return entity;
}
try{
  await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');
  const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]);
  const version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();
  const target=await control.call('Target.createTarget',{url:'about:blank'}),targets=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  page=new CDP(targets.find(t=>t.id===target.targetId).webSocketDebuggerUrl);await page.open();
  for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
  await page.call('Emulation.setDeviceMetricsOverride',{width:1280,height:800,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});
  await page.call('Page.navigate',{url:base+'/play'});
  await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'guest controls');await page.eval(`document.getElementById('guest-play').click()`);
  await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world entry');
  await page.eval(`document.getElementById('quality').value='low';document.getElementById('quality').dispatchEvent(new Event('change'))`);
  await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>0`),'3D rendering');
  await page.eval(`document.getElementById('world').focus()`);
  await key('Backquote','~');await key('Backquote','~',false);await until(()=>page.eval(`!document.getElementById('fps-panel').hidden&&document.getElementById('fps-panel').textContent.includes('server:')`),'FPS movement debug');
  const response=page.responses.find(r=>r.response.url===base+'/api/v1/play/content');assert.ok(response,'configured content response');
  const body=await page.call('Network.getResponseBody',{requestId:response.requestId});
  const content=JSON.parse(body.base64Encoded?Buffer.from(body.body,'base64').toString():body.body);
  const snapshot=page.messages.findLast(m=>m.type==='snapshot'),speed=content.world.zones.find(z=>z.id===snapshot.zone_id).speed;
  if(process.env.BROWSER_TEST_COLLISION==='1'){
    await verifyHubCollision(page,content,check);
  }else{
  const before=serverSample().position,start=page.frames.length;
  // Schedule the one-second hold in the page to avoid CDP round-trip delays.
  await page.eval(`new Promise(resolve=>{document.dispatchEvent(new KeyboardEvent('keydown',{code:'KeyW',key:'w',bubbles:true}));setTimeout(()=>{document.dispatchEvent(new KeyboardEvent('keyup',{code:'KeyW',key:'w',bubbles:true}));resolve();},1000);})`);
  await until(()=>page.frames.slice(start).some(f=>f.message.type==='input'&&f.message.move.z<-.9),'W start');await delay(450);
  const held=page.frames.slice(start),first=held.findIndex(f=>f.message.type==='input'&&f.message.move.z<-.9),stop=held.slice(first+1).find(f=>f.message.type==='input'&&Math.hypot(f.message.move.x,f.message.move.z)===0);
  assert.ok(first>=0&&stop,'W movement followed by stop');const duration=stop.at-held[first].at;
  const after=serverSample().position,travel=Math.hypot(after.x-before.x,after.z-before.z);
  assert.ok(duration>=.8&&duration<=1.6,`one-second hold lasted ${duration.toFixed(2)}s`);
  assert.ok(Math.abs(travel-speed*duration)<.9,`W travel ${travel.toFixed(2)}m expected about ${(speed*duration).toFixed(2)}m`);assert.ok(after.z<before.z&&Math.abs(after.x-before.x)<.1);
  check(`W held for ${duration.toFixed(2)}s moves the authoritative player ${travel.toFixed(2)}m forward at configured ${speed}m/s`);
  const world=await page.eval(`(()=>{const r=document.getElementById('world').getBoundingClientRect();return {x:r.right-30,y:r.top+r.height*.5}})()`);
  const yaw=()=>page.eval(`Number(document.getElementById('world').dataset.cameraYaw)`);
  for(let quarter=0;quarter<4;quarter++){
    if(quarter){await page.call('Input.dispatchMouseEvent',{type:'mousePressed',button:'left',buttons:1,x:world.x,y:world.y,clickCount:1});await page.call('Input.dispatchMouseEvent',{type:'mouseMoved',button:'left',buttons:1,x:world.x-Math.PI/2/.006,y:world.y});await page.call('Input.dispatchMouseEvent',{type:'mouseReleased',button:'left',buttons:0,x:world.x-Math.PI/2/.006,y:world.y,clickCount:1});await until(async()=>Math.abs(await yaw()-quarter*Math.PI/2)<.02,'quarter-turn camera yaw');}
    const angle=await yaw(),c=Math.cos(angle),s=Math.sin(angle),r=Math.SQRT1_2;
    for(const [events,x,z] of [[['KeyW','w'],0,-1],[['KeyS','s'],0,1],[['KeyA','a'],-1,0],[['KeyD','d'],1,0],[['ArrowUp','ArrowUp'],0,-1],[['ArrowDown','ArrowDown'],0,1],[['ArrowLeft','ArrowLeft'],-1,0],[['ArrowRight','ArrowRight'],1,0]])await vector([events],{x:x*c+z*s,z:z*c-x*s});
    await vector([['KeyW','w'],['KeyD','d']],{x:r*c-r*s,z:-r*c-r*s});
  }
  check('real mouse orbit and WASD/arrows/diagonal messages work at 0/90/180/270°');
  await vector([['KeyW','z']],{x:-Math.sin(await yaw()),z:-Math.cos(await yaw())});
  await key('KeyW','w');await page.eval(`document.getElementById('chat-text').focus()`);await key('KeyW','w',false);await delay(300);
  assert.ok(page.sent.findLast(m=>m.type==='input').move.x===0&&page.sent.findLast(m=>m.type==='input').move.z===0);await page.eval(`document.getElementById('world').focus()`);
  await key('KeyV','v');await key('KeyV','v',false);await until(async()=>await yaw()===0,'north-up top-down');await vector([['ArrowDown','ArrowDown']],{x:0,z:1});await vector([['KeyW','w'],['KeyA','a']],{x:-Math.SQRT1_2,z:-Math.SQRT1_2});
  check('physical codes, focus clearing and Top-down (V) input work');
  await key('KeyV','v');await key('KeyV','v',false);
  await page.call('Emulation.setTouchEmulationEnabled',{enabled:true,maxTouchPoints:1});const oldYaw=await yaw();
  await page.call('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{id:1,x:world.x,y:world.y}]});await page.call('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:[{id:1,x:world.x-80,y:world.y}]});await page.call('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});await until(async()=>Math.abs(await yaw()-oldYaw)>.2,'single-finger orbit');
  check('one-finger drag orbits the camera');
  }
  for(const input of page.sent.filter(m=>m.type==='input')){assert.deepEqual(Object.keys(input).sort(),['move','seq','type','version']);assert.ok(Math.hypot(input.move.x,input.move.z)<=1.000001);}
  assert.deepEqual(page.errors,[]);assert.equal(serverSample().id,snapshot.self_id);
  if(process.env.BROWSER_TEST_SCREENSHOT){const shot=await page.call('Page.captureScreenshot',{format:'png'});await writeFile(process.env.BROWSER_TEST_SCREENSHOT,Buffer.from(shot.data,'base64'));}
  await page.eval(`document.getElementById('logout').click()`);console.log(JSON.stringify({passed:true,checks}));
}catch(error){console.error(stderr);if(page)console.error('Runtime errors:',page.errors);throw error;}
finally{page?.close();control?.close();browser.kill('SIGTERM');await Promise.race([new Promise(resolve=>browser.once('exit',resolve)),delay(1500)]);if(browser.exitCode===null)browser.kill('SIGKILL');await rm(profile,{recursive:true,force:true,maxRetries:5,retryDelay:100});}
