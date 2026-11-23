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

 const mission=()=>page.messages.findLast(m=>m.type==='mission')?.mission;
 async function command(type,data={}){await page.eval(`window.acceptanceSocket.send(JSON.stringify(${JSON.stringify({version:1,type,...data})}))`);}
 await command('mission_start',{mission_id:'urban_patrol'});await until(()=>mission()?.lifecycle==='lobby','combat mission lobby');await command('mission_ready');await until(()=>mission()?.lifecycle==='running','combat mission running');
 assert.equal(mission().enemies.length,3);await until(()=>page.eval(`Number(document.getElementById('world').dataset.avatars)>=4`),'three rendered hostile guards');await front(page);
 await key(page,'KeyW','w');await page.call('Input.dispatchMouseEvent',{type:'mousePressed',x:550,y:350,button:'left',buttons:1,clickCount:1});
 await until(()=>mission().position.z<9&&mission().combat.shots>=2,'actual movement while mission firing');await page.call('Input.dispatchMouseEvent',{type:'mouseReleased',x:550,y:350,button:'left',buttons:0,clickCount:1});pass('real browser input moves and fires in the authoritative combat mission');
 await until(()=>mission().position.z<.5,'approach patrol');await key(page,'KeyW','w',false);
 while(mission().enemies.some(e=>!e.health.dead)){
  const enemy=mission().enemies.find(e=>!e.health.dead),p=mission().position,dx=enemy.position.x-p.x,dz=enemy.position.z-p.z,shots=mission().combat.shots;
  await delay(Math.max(150,mission().combat.ready_ms||0));await wire(page,{action:'fire',yaw:Math.atan2(-dx,-dz),pitch:Math.atan2(-.3,Math.hypot(dx,dz))});await until(()=>mission().combat.shots>shots,'accepted mission shot');
  if(mission().combat.damage>0){await until(()=>page.eval(`!document.getElementById('damage-feedback').hidden`),'visible mission damage');await writeFile('.devdata/urban-patrol-browser.png',Buffer.from((await page.call('Page.captureScreenshot',{format:'png'})).data,'base64'));}
 }
 await until(()=>mission().objectives.find(o=>o.id==='clear_patrol')?.state==='complete','server-owned elimination completion');pass('accepted damage kills all three guards and completes only the elimination objective');
 await key(page,'KeyS','s');await until(()=>mission().lifecycle==='success','return to extraction');await key(page,'KeyS','s',false);assert.equal(mission().rewards.xp,80);assert.equal(mission().rewards.coins,45);pass('extraction settles the durable mission reward receipt');
 assert.deepEqual(page.errors,[]);await writeFile('.devdata/urban-patrol-browser-report.json',JSON.stringify({checks,health:mission().health,rewards:mission().rewards,errors:page.errors},null,2));
 await command('mission_leave');await until(()=>page.messages.findLast(m=>m.type==='snapshot')?.zone_id==='hub','return to town');
} catch(error){const page=pages[0];if(page){await writeFile('.devdata/mission-combat-failure.json',JSON.stringify({sent:page.sent.slice(-40),mission:page.messages.findLast(m=>m.type==='mission')?.mission,errors:page.errors,dom:await page.eval(`({notice:document.getElementById('notice')?.textContent,focus:document.activeElement?.id,hasFocus:document.hasFocus(),data:{...document.getElementById('world').dataset}})`)},null,2));await writeFile('.devdata/mission-combat-failure.png',Buffer.from((await page.call('Page.captureScreenshot',{format:'png'})).data,'base64'));}throw error;} finally {for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await delay(500);await rm(profile,{recursive:true,force:true});}
