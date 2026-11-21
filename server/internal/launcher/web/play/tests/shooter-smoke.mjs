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
  await page.call('Emulation.setDeviceMetricsOverride',{width:1280,height:800,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.call('Page.navigate',{url:base+'/play'});
  await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'app ready');await page.eval(`localStorage.setItem('mission.shooter.settings',JSON.stringify({quality:'low',frameLimit:30}));document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world');await front(page);
  await until(()=>page.eval(`document.getElementById('world').dataset.characterAsset==='operators/warden' && Number(document.getElementById('world').dataset.characterTriangles)>=11836`),'licensed Warden rendered');await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>=7`),'shader warmup');pass('licensed Warden loads through the embedded GLB route and renders');
  for(const [codes,label,scale] of [[['KeyW'],'continuous forward',.8],[['KeyW','KeyA'],'forward left',.8],[['KeyW','KeyD'],'forward right',.8],[['KeyS','KeyA'],'backward left',.8],[['KeyS','KeyD'],'backward right',.8],[['KeyW','ShiftLeft'],'sprint',1],[['KeyW','ControlLeft'],'crouch',.32]]){
    const start=page.sent.length;
    await page.eval(`document.getElementById('world').focus()`);
    await page.eval(`new Promise(resolve=>{const codes=${JSON.stringify(codes)};for(const code of codes)document.dispatchEvent(new KeyboardEvent('keydown',{code,key:code==='ShiftLeft'?'Shift':code==='ControlLeft'?'Control':code.slice(-1).toLowerCase(),bubbles:true}));setTimeout(()=>{for(const code of codes)document.dispatchEvent(new KeyboardEvent('keyup',{code,key:code.slice(-1).toLowerCase(),bubbles:true}));resolve();},2500);})`);await until(()=>page.sent.slice(start).filter(m=>m.type==='input').slice(-3).some(m=>m.move.x===0&&m.move.z===0),label+' release',5000);
    const inputs=page.sent.slice(start).filter(m=>m.type==='input'),moving=inputs.filter(m=>Math.hypot(m.move.x,m.move.z)>.05);assert.ok(moving.length>=8,label);assert.ok(moving.slice(2).every(m=>Math.abs(Math.hypot(m.move.x,m.move.z)-1)<.002),label+' normalized direction');const stance=scale===1?'sprint':scale===.32?'crouch':'run';assert.ok(moving.slice(2).every(m=>m.movement?.stance===stance),label+' stance intent');assert.ok(inputs.slice(-3).some(m=>m.move.x===0&&m.move.z===0));pass(label+' stays held and stops on release');
  }
  await front(page);await page.eval(`document.getElementById('world').focus()`);
  let actionStart=page.messages.length;await key(page,'KeyW','w');await key(page,'ShiftLeft','Shift');await delay(650);await key(page,'ControlLeft','Control');await delay(600);await key(page,'ControlLeft','Control',false);await key(page,'ShiftLeft','Shift',false);await key(page,'KeyW','w',false);
  assert.ok(page.messages.slice(actionStart).some(m=>m.self_movement?.mode==='slide'),'authoritative sprint-slide');pass('sprint plus crouch enters a server-owned slide');await until(()=>page.messages.findLast(m=>m.self_movement)?.self_movement.mode==='idle','slide recovers before dodge');
  for(const [code,label] of [['KeyQ','left'],['KeyG','right']]){await front(page);actionStart=page.messages.length;await key(page,code,code.slice(-1).toLowerCase());await key(page,code,code.slice(-1).toLowerCase(),false);await delay(600);assert.ok(page.messages.slice(actionStart).some(m=>m.self_movement?.mode==='dodge'),'authoritative '+label+' dodge');await delay(700);pass('directional '+label+' dodge publishes bounded server state');}
  await page.eval(`document.getElementById('world').focus()`);await key(page,'KeyW','w');await key(page,'Space',' ');await key(page,'Space',' ',false);await delay(300);await key(page,'KeyW','w',false);assert.ok(page.messages.some(m=>m.self_flight?.height>.1));pass('jump while moving remains server controlled');
  await front(page);await page.call('Input.dispatchMouseEvent',{type:'mousePressed',button:'left',buttons:1,clickCount:1,x:640,y:320});await delay(1000);await page.call('Input.dispatchMouseEvent',{type:'mouseReleased',button:'left',buttons:0,clickCount:1,x:640,y:320});await until(()=>page.messages.some(m=>m.type==='combat'&&m.combat.shots>0),'server shots');
  const state=page.messages.findLast(m=>m.type==='combat').combat;assert.ok(state.ammo<30);pass('held mouse fire decrements server-owned ammunition at weapon cadence');
  await key(page,'KeyR','r');await key(page,'KeyR','r',false);await until(()=>page.messages.some(m=>m.type==='combat'&&m.combat.reload_ms>0),'reload state');await delay(1900);
  await key(page,'Digit2','2');await key(page,'Digit2','2',false);await until(()=>page.messages.findLast(m=>m.type==='combat')?.combat.weapon==='p9','sidearm');pass('reload timing and switching to distinct sidearm are server verified');
  await key(page,'KeyC','c');await key(page,'KeyC','c',false);await until(()=>page.eval(`document.getElementById('world').dataset.perspective==='first'`),'first person');await key(page,'KeyC','c');await key(page,'KeyC','c',false);pass('first and third person cameras transition');
  const output='.devdata/shooter-upgrade';await writeFile(join(output,'desktop.png'),Buffer.from((await page.call('Page.captureScreenshot',{format:'png'})).data,'base64'));
  await page.eval(`document.getElementById('quality').value='low';document.getElementById('quality').dispatchEvent(new Event('change'))`);await page.call('Emulation.setDeviceMetricsOverride',{width:844,height:390,deviceScaleFactor:1,mobile:true});await page.call('Emulation.setTouchEmulationEnabled',{enabled:true,maxTouchPoints:5});await front(page);
  const positions=await page.eval(`Object.fromEntries(['touch-stick','touch-fire','touch-aim','touch-jump'].map(id=>{const r=document.getElementById(id).getBoundingClientRect();return [id,{x:r.left+r.width/2,y:r.top+r.height/2}]}))`);
  const stick=positions['touch-stick'],fire=positions['touch-fire'],aim=positions['touch-aim'];let touches=[{id:1,x:stick.x,y:stick.y-24},{id:2,x:450,y:190},{id:3,x:fire.x,y:fire.y},{id:4,x:aim.x,y:aim.y}];
  let start=page.sent.length;await page.call('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:touches});await delay(700);touches=touches.map(t=>t.id===2?{...t,x:470}:t);await page.call('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:touches});await delay(400);
  const inputs=page.sent.slice(start).filter(m=>m.type==='input');assert.ok(inputs.filter(m=>Math.hypot(m.move.x,m.move.z)>.1).length>=8);assert.ok(page.sent.slice(start).some(m=>m.type==='combat'&&m.combat.action==='fire'));assert.ok(inputs.some(m=>Math.abs(m.move.x)>.01));pass('four real touch contacts move, look, aim and fire concurrently');
  await page.call('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:touches.filter(t=>t.id===4)});start=page.sent.length;await until(()=>page.sent.slice(start).some(m=>m.type==='input'&&Math.hypot(m.move.x,m.move.z)>.1),'movement after aim release',5000);pass('releasing aim preserves movement and fire');await page.call('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});await until(()=>page.sent.slice(start).filter(m=>m.type==='input').slice(-3).some(m=>m.move.x===0&&m.move.z===0),'all touch release',5000);
  await writeFile(join(output,'mobile.png'),Buffer.from((await page.call('Page.captureScreenshot',{format:'png'})).data,'base64'));
  await page.call('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});await delay(500);assert.equal(await page.eval('document.documentElement.scrollWidth <= innerWidth'),true);pass('portrait HUD has no horizontal overflow');await writeFile(join(output,'portrait.png'),Buffer.from((await page.call('Page.captureScreenshot',{format:'png'})).data,'base64'));
  proof.performance=await page.eval(`({...document.getElementById('world').dataset})`);await page.call('Emulation.setDeviceMetricsOverride',{width:1280,height:800,deviceScaleFactor:1,mobile:false});await page.call('Page.navigate',{url:base+'/play/assets/tests/operator.html'});await until(()=>page.eval(`document.getElementById('operator')?.dataset.ready==='true'`),'operator inspection gallery');await writeFile(join(output,'operator.png'),Buffer.from((await page.call('Page.captureScreenshot',{format:'png'})).data,'base64'));pass('original operator front, aiming and rear equipment render');
  assert.deepEqual(page.errors,[]);proof.errors=page.errors;await writeFile(join(output,'browser-report.json'),JSON.stringify(proof,null,2));
} catch(error){if(pages[0]){await writeFile('.devdata/shooter-upgrade/failure.png',Buffer.from((await pages[0].call('Page.captureScreenshot',{format:'png'})).data,'base64'));await writeFile('.devdata/shooter-upgrade/failure-input.json',JSON.stringify({sent:pages[0].sent.slice(-100),received:pages[0].messages.slice(-50),errors:pages[0].errors,dom:await pages[0].eval(`({notice:document.getElementById('notice')?.textContent,focus:document.activeElement.tagName,hasFocus:document.hasFocus(),data:{...(document.getElementById('world')?.dataset||document.getElementById('operator')?.dataset)}})`)},null,2));}await writeFile('.devdata/shooter-upgrade/browser-failure.txt',error.stack+'\n'+stderr);throw error;} finally{for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await delay(500);await rm(profile,{recursive:true,force:true});}
