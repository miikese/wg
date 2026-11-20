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
async function key(page,code,name,down=true){await page.call('Input.dispatchKeyEvent',{type:down?'keyDown':'keyUp',code,key:name,windowsVirtualKeyCode:code==='Space'?32:name.toUpperCase().charCodeAt(0)});}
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
  assert.equal((await fetch(base+'/readyz')).status,200,'gateway ready');
  await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');
  const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]),version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();
  control=new CDP(version.webSocketDebuggerUrl);await control.open();
  for(let i=0;i<2;i++){
    const target=await control.call('Target.createTarget',{url:'about:blank'}),tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json(),page=new CDP(tabs.find(t=>t.id===target.targetId).webSocketDebuggerUrl);
    await page.open();pages.push(page);for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
    await page.call('Emulation.setDeviceMetricsOverride',{width:640,height:480,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});
    await page.call('Page.navigate',{url:base+'/play'});await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'guest controls');
    await page.eval(`document.getElementById('quality').value='low';document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world');
    await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>0`),'rendered world');
  }
  const [a,b]=pages;await front(a);
  // An uninterrupted press must keep sending direction without OS key repeat.
  for(const [code,name,x,z] of [['KeyW','w',0,-1],['KeyS','s',0,1],['KeyA','a',-1,0],['KeyD','d',1,0]]){
    const before={...entity(a).position},start=a.sent.length;
    await a.eval(`new Promise(resolve=>{document.dispatchEvent(new KeyboardEvent('keydown',{code:${JSON.stringify(code)},key:${JSON.stringify(name)},bubbles:true}));setTimeout(()=>{document.dispatchEvent(new KeyboardEvent('keyup',{code:${JSON.stringify(code)},key:${JSON.stringify(name)},bubbles:true}));resolve();},1500);})`);
    await delay(350);const inputs=a.sent.slice(start).filter(m=>m.type==='input'),moving=inputs.filter(m=>Math.hypot(m.move.x,m.move.z)>.1);
    assert.ok(moving.length>=12,'held '+name+' sends ongoing input');assert.ok(moving.every(m=>Math.abs(m.move.x-x*.8)<.001&&Math.abs(m.move.z-z*.8)<.001),'held '+name+' retains direction');
    const after=entity(a).position;assert.ok((after.x-before.x)*x+(after.z-before.z)*z>3,'held '+name+' moves authoritative player continuously');
    assert.ok(inputs.some(m=>m.move.x===0&&m.move.z===0),'release '+name+' sends stop');
  }
  pass('all four movement keys run continuously from one press and stop on release');
  await front(b);await until(()=>entity(b,a.messages.findLast(m=>m.type==='snapshot').self_id),'second player visibility');
  await jump(a,async()=>{await key(a,'Space',' ');await key(a,'Space',' ',false);},'Space jump',b);
  await a.call('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  await a.call('Emulation.setTouchEmulationEnabled',{enabled:true,maxTouchPoints:2});
  const touchPoint=async id=>a.eval(`(()=>{const rect=document.getElementById(${JSON.stringify(id)}).getBoundingClientRect();return {x:rect.left+rect.width/2,y:rect.top+rect.height/2};})()`);
  await jump(a,async()=>{const point=await touchPoint('touch-jump');assert.ok(point.x>0&&point.x<390&&point.y>0&&point.y<844,'Jump fits phone viewport');await a.call('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{...point,id:1}]});await a.call('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});},'phone Jump',b);
  const touchStart=a.sent.length;
  await jump(a,async()=>{
    const stick=await touchPoint('touch-stick'),button=await touchPoint('touch-jump');stick.y-=35;
    await a.call('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{...stick,id:1}]});
    await until(()=>a.sent.slice(touchStart).some(m=>m.type==='input'&&m.move.z<-.5),'thumbstick movement');
    await a.call('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{...stick,id:1},{...button,id:2}]});
    await a.call('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[{...stick,id:1}]});
  },'two-finger moving jump',b);
  assert.ok(a.sent.slice(touchStart).filter(m=>m.type==='input'&&m.jump).every(m=>m.move.z<-.5),'touch jump preserves held thumbstick');
  await a.call('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});await delay(350);
  await a.call('Emulation.setTouchEmulationEnabled',{enabled:false});await a.call('Emulation.setDeviceMetricsOverride',{width:640,height:480,deviceScaleFactor:1,mobile:false});
  await a.eval(`window.acceptancePad={index:0,id:'Acceptance controller',connected:true,mapping:'standard',axes:[0,0,0,0],buttons:Array.from({length:16},()=>({pressed:false,value:0}))};Object.defineProperty(navigator,'getGamepads',{configurable:true,value:()=>[window.acceptancePad]});`);
  await delay(250);
  const controllerStart=a.sent.length;
  await jump(a,async()=>{await a.eval(`window.acceptancePad.buttons[11]={pressed:true,value:1}`);await until(()=>a.sent.slice(controllerStart).some(m=>m.type==='input'&&m.jump),'controller jump intent');await a.eval(`window.acceptancePad.buttons[11]={pressed:false,value:0}`);},'controller jump',b);
  await front(a);const heldStart=a.sent.length;
  await a.eval(`new Promise(resolve=>{document.dispatchEvent(new KeyboardEvent('keydown',{code:'Space',key:' ',bubbles:true}));let repeats=0;const timer=setInterval(()=>{document.dispatchEvent(new KeyboardEvent('keydown',{code:'Space',key:' ',repeat:true,bubbles:true}));if(++repeats===15){clearInterval(timer);document.dispatchEvent(new KeyboardEvent('keyup',{code:'Space',key:' ',bubbles:true}));resolve();}},100);})`);
  assert.equal(a.sent.slice(heldStart).filter(m=>m.type==='input'&&m.jump).length,1,'holding Space launches once');pass('holding Space through landing causes no repeated jumps');
  const blockedStart=a.sent.length;await a.eval(`document.getElementById('chat-text').focus();document.dispatchEvent(new KeyboardEvent('keydown',{code:'Space',key:' ',bubbles:true}));document.dispatchEvent(new KeyboardEvent('keydown',{code:'KeyW',key:'w',bubbles:true}));`);await delay(250);
  assert.ok(a.sent.slice(blockedStart).filter(m=>m.type==='input').every(m=>!m.jump&&m.move.x===0&&m.move.z===0),'chat suppresses movement and jump');pass('chat focus prevents movement and jumping');
  await a.eval(`document.getElementById('chat-text').blur();document.getElementById('world').focus();document.dispatchEvent(new KeyboardEvent('keyup',{code:'KeyW',key:'w',bubbles:true}));`);
  for(const page of pages)assert.deepEqual(page.errors,[],'no browser runtime errors');
  proof.renderer=await a.eval(`(()=>{const gl=document.getElementById('world').getContext('webgl2'),extension=gl.getExtension('WEBGL_debug_renderer_info');return extension?gl.getParameter(extension.UNMASKED_RENDERER_WEBGL):gl.getParameter(gl.RENDERER);})()`);
  proof.hardwareRenderer=!/swiftshader|llvmpipe|softpipe/i.test(proof.renderer);
  proof.visibilityStates=await Promise.all(pages.map(page=>page.eval('document.visibilityState')));
  const frameMetrics=await a.eval(`new Promise(resolve=>{const samples=[],scales=[],reported=[];let last=Number(document.getElementById('world').dataset.renderFrames),at=performance.now();const timer=setInterval(()=>{const now=performance.now(),frames=Number(document.getElementById('world').dataset.renderFrames);samples.push((frames-last)*1000/(now-at));scales.push(Number(document.getElementById('world').dataset.renderScale));reported.push(Number(document.getElementById('world').dataset.fps));last=frames;at=now;if(samples.length===10){clearInterval(timer);resolve({fpsSamples:samples,renderScales:scales,reportedFPS:reported});}},1000);})`);
  Object.assign(proof,frameMetrics);
  proof.quality='low';proof.activeViews=proof.visibilityStates.filter(state=>state==='visible').length;proof.passed=true;
  console.log('Renderer: '+proof.renderer+'; foreground FPS: '+proof.fpsSamples.map(value=>value.toFixed(1)).join(', '));
  if(process.env.BROWSER_TEST_SCREENSHOT){await front(a);const shot=await a.call('Page.captureScreenshot',{format:'png'});await writeFile(process.env.BROWSER_TEST_SCREENSHOT,Buffer.from(shot.data,'base64'));}
  if(process.env.BROWSER_TEST_REPORT)await writeFile(process.env.BROWSER_TEST_REPORT,JSON.stringify(proof,null,2)+'\n');
}finally{
  for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');
  await Promise.race([new Promise(resolve=>browser.once('exit',resolve)),delay(3000)]);if(browser.exitCode===null)browser.kill('SIGKILL');
  await rm(profile,{recursive:true,force:true,maxRetries:5,retryDelay:100});
  if(!checks.length&&stderr)console.error(stderr);
}
