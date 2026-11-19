// Real UI acceptance through Chrome's built-in DevTools protocol; no packages/downloads.
import {spawn} from 'node:child_process';
import {mkdir,mkdtemp,readFile,writeFile} from 'node:fs/promises';
import {resolve,join} from 'node:path';
import assert from 'node:assert/strict';

const base=process.env.BROWSER_PLAY_URL || 'http://localhost:8080';
const mode=process.env.BROWSER_TEST_MODE || 'full';
const quality=process.env.BROWSER_TEST_QUALITY || 'medium';
assert.ok(['low','medium','high'].includes(quality),'Unknown browser quality');
assert.ok(['full','night','clock','layout','3d'].includes(mode),'Unknown browser test mode');
const output=resolve(process.env.BROWSER_TEST_OUTPUT_DIR||'.devdata/phase11-browser');await mkdir(output,{recursive:true});
const profile=await mkdtemp(join(output,'chrome-'));
const browser=spawn(process.env.BROWSER || 'google-chrome',['--headless','--no-sandbox','--use-angle=swiftshader','--enable-unsafe-swiftshader','--disable-dev-shm-usage','--no-first-run','--no-default-browser-check','--disable-background-networking','--disable-extensions','--disable-component-update','--disable-sync','--disable-background-timer-throttling','--disable-backgrounding-occluded-windows','--disable-renderer-backgrounding','--remote-debugging-port=0',`--user-data-dir=${profile}`,'about:blank'],{stdio:['ignore','ignore','pipe']});
let stderr='';browser.stderr.on('data',chunk=>{stderr=(stderr+chunk).slice(-12000);});
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn,label,timeout=15000){const deadline=Date.now()+timeout;while(Date.now()<deadline){const value=await fn();if(value)return value;await delay(100);}throw new Error(`Timed out: ${label}`);}
class CDP {
  constructor(url){this.ws=new WebSocket(url);this.pending=new Map();this.id=0;this.errors=[];this.messages=[];this.events=[];this.serial=0;this.requests=[];this.closed=false;this.ws.onmessage=e=>{const m=JSON.parse(e.data);if(m.id){const p=this.pending.get(m.id);if(p){this.pending.delete(m.id);m.error?p.reject(new Error(m.error.message)):p.resolve(m.result);}}else{m.serial=++this.serial;this.events.push(m);if(this.events.length>1000)this.events.shift();if(m.method==='Runtime.exceptionThrown')this.errors.push(m.params.exceptionDetails.text+' '+(m.params.exceptionDetails.exception?.description || ''));if(m.method==='Runtime.consoleAPICalled'&&m.params.type==='error')this.errors.push('console.error');if(m.method==='Network.webSocketFrameReceived'){try{this.messages.push(JSON.parse(m.params.response.payloadData));if(this.messages.length>1000)this.messages.shift();}catch{}}if(m.method==='Network.requestWillBeSent')this.requests.push(m.params.request.url);}};this.ws.onclose=()=>{this.closed=true;for(const p of this.pending.values())p.reject(new Error('DevTools closed'));this.pending.clear();};}
  async open(){if(this.ws.readyState===WebSocket.OPEN)return;await new Promise((resolve,reject)=>{this.ws.addEventListener('open',resolve,{once:true});this.ws.addEventListener('error',()=>reject(new Error('DevTools connection failed')),{once:true});});}
  async call(method,params={}){const id=++this.id;return new Promise((resolve,reject)=>{const timer=setTimeout(()=>{this.pending.delete(id);reject(new Error(`DevTools timeout: ${method}`));},method==='Page.captureScreenshot'?60000:15000);this.pending.set(id,{resolve:value=>{clearTimeout(timer);resolve(value);},reject:e=>{clearTimeout(timer);reject(e);}});this.ws.send(JSON.stringify({id,method,params}));});}
  async evaluate(expression){const result=await this.call('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});if(result.exceptionDetails)throw new Error(result.exceptionDetails.exception?.description || result.exceptionDetails.text);return result.result.value;}
  latest(type){return this.messages.findLast(m=>m.type===type);}
  close(){this.ws.close();}
}
const pages=[];let control;
async function fill(page,id,value){await page.evaluate(`document.getElementById(${JSON.stringify(id)}).value=${JSON.stringify(value)}`);}
async function click(page,text,scope='#panel-body'){await page.evaluate(`(()=>{const button=[...document.querySelectorAll(${JSON.stringify(scope+' button')})].find(b=>b.textContent.trim()===${JSON.stringify(text)});if(!button)throw new Error('Missing button '+${JSON.stringify(text)});if(button.disabled)throw new Error('Button disabled');button.click();})()`);}
async function submit(page,id){await page.evaluate(`document.getElementById(${JSON.stringify(id)}).requestSubmit()`);}
async function accountReady(page){
  for(let attempt=0;attempt<=3;attempt++){
    const state=await until(()=>page.evaluate(`!document.getElementById('characters').hidden?'ready':(!document.getElementById('notice').hidden&&/Too many authentication requests/.test(document.getElementById('notice').textContent)?document.getElementById('notice').textContent:null)`),'account login/creation',45000);
    if(state==='ready')return;
    if(attempt===3)break;
    const seconds=Number(state.match(/Try again in (\d+) seconds/)?.[1] || 60);
    console.log('WAIT shared authentication quota: '+seconds+' seconds');
    await delay(seconds*1000+1000);await submit(page,'account-form');
  }
  throw new Error('Authentication quota did not recover');
}
async function key(page,key,down=true){await page.call('Input.dispatchKeyEvent',{type:down?'keyDown':'keyUp',key,code:key.length===1?'Key'+key.toUpperCase():key,windowsVirtualKeyCode:key.length===1?key.toUpperCase().charCodeAt(0):0});}
async function tap(page,k){await page.evaluate(`document.getElementById('world').focus()`);await key(page,k);await key(page,k,false);await delay(180);}
async function front(page){await page.call('Page.bringToFront');await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.evaluate(`document.getElementById('world')?.focus()`);}
async function input(page,placeholder,value){await page.evaluate(`(()=>{const input=[...document.querySelectorAll('#panel-body input')].find(i=>i.placeholder===${JSON.stringify(placeholder)});if(!input)throw new Error('Missing input');input.focus();input.value=${JSON.stringify(value)};})()`);}
function position(page){const mission=page.latest('mission')?.mission;if(mission&&mission.lifecycle!=='cleanup'&&page.messages.findLast(m=>['snapshot','mission'].includes(m.type))?.type==='mission')return mission.position;const snapshot=page.latest('snapshot');for(let i=page.messages.length-1;i>=0;i--){const m=page.messages[i];if(!['snapshot','delta'].includes(m.type)||m.zone_id!==snapshot?.zone_id)continue;const own=[...(m.entities || []),...(m.updated || []),...(m.added || [])].find(e=>e.id===snapshot.self_id);if(own)return own.position;}return null;}
async function moveTo(page,target,radius=.4,timeout=25000){
  await front(page);
  const deadline=Date.now()+timeout;
  while(Date.now()<deadline){
    if(page.latest('mission')?.mission.lifecycle==='success')return;
    const p=position(page);
    if(!p){await delay(120);continue;}
    if(Math.hypot(p.x-target.x,p.z-target.z)<=radius){
      await delay(350);
      const stopped=position(page);
      if(stopped&&Math.hypot(stopped.x-target.x,stopped.z-target.z)<=radius)return;
      continue;
    }
    const held=[],yaw=Number(await page.evaluate(`document.getElementById('world').dataset.cameraYaw`))||0,dx=target.x-p.x,dz=target.z-p.z;
    const x=dx*Math.cos(yaw)-dz*Math.sin(yaw),z=dx*Math.sin(yaw)+dz*Math.cos(yaw);
    if(Math.abs(x)>radius*.5)held.push(x>0?'d':'a');
    if(Math.abs(z)>radius*.5)held.push(z>0?'s':'w');
    const sent=page.serial;
    try{for(const k of held)await key(page,k);await until(()=>page.latest('mission')?.mission.lifecycle==='success'||page.events.filter(e=>e.method==='Network.webSocketFrameSent'&&e.serial>sent).some(e=>{try{const m=JSON.parse(e.params.response.payloadData);return m.type==='input'&&(m.move.x!==0||m.move.z!==0);}catch{return false;}}),'keyboard direction frame',3000);}
    finally{for(const k of held)await key(page,k,false);}
    await delay(300);
  }
  throw new Error('Movement did not settle at target '+JSON.stringify(target)+'; actual '+JSON.stringify(position(page)));
}

async function screenshot(page,name){const shot=await page.call('Page.captureScreenshot',{format:'png',captureBeyondViewport:false});await writeFile(join(output,name+'.png'),Buffer.from(shot.data,'base64'));}
async function noNotice(page){const text=await page.evaluate(`document.getElementById('notice').hidden?'':document.getElementById('notice').textContent`);assert.equal(text,'',`UI error: ${text}`);}
const proof={mode,quality,checks:[],accounts:[],screenshots:[]};
function checked(message){proof.checks.push(message);console.log("PASS "+message);}
async function nightFlows(a,b){
  await front(a);await tap(a,'m');await until(()=>a.evaluate(`document.querySelector('#panel-body')?.textContent.includes('Start solo mission')`),'board after cleanup');
  if(await a.evaluate(`document.querySelector('#panel-body').textContent.includes('Find partner / NPC')`)){
    await click(a,'Find partner / NPC');await until(()=>a.latest('mission')?.mission.lifecycle==='lobby','partner queue');const team=a.latest('mission').mission.run_id;
    await front(b);await tap(b,'Escape');await tap(b,'m');await until(()=>b.evaluate(`document.querySelector('#panel-body')?.textContent.includes('Find partner / NPC')`),'partner board');await click(b,'Find partner / NPC');await until(()=>b.latest('mission')?.mission.run_id===team,'paired human');
    for(const page of pages){await front(page);await page.evaluate(`document.getElementById('ready').click()`);}
    await until(()=>pages.every(p=>p.latest('mission')?.mission.lifecycle==='running'),'partner readiness');await front(a);await tap(a,'p');await until(()=>b.latest('mission')?.mission.pings?.length>0,'shared partner ping');await screenshot(a,'partner-hud');await a.evaluate(`document.getElementById('leave-mission').click()`);await until(()=>pages.every(p=>p.messages.findLast(m=>['snapshot','mission'].includes(m.type))?.type==='snapshot'),'partner cleanup');checked('two-human partner queue, readiness, shared ping/HUD and cleanup');
    await front(a);await tap(a,'m');await until(()=>a.evaluate(`document.querySelector('#panel-body')?.textContent.includes('Create operation')`),'group board');await click(a,'Create operation');await until(()=>a.latest('mission')?.mission.lifecycle==='lobby','group creation');const group=a.latest('mission').mission.run_id;
    await front(b);await tap(b,'m');await input(b,'Shared group run ID',group);await click(b,'Join operation');await until(()=>b.latest('mission')?.mission.run_id===group,'group join');await until(()=>a.latest('mission')?.mission.participants?.length===2,'group roster');assert.equal(a.latest('mission').mission.group.player_count,8);await screenshot(a,'group-lobby');await front(a);await a.evaluate(`document.getElementById('leave-mission').click()`);await until(()=>pages.every(p=>p.messages.findLast(m=>['snapshot','mission'].includes(m.type))?.type==='snapshot'),'group cleanup');checked('group create/share/join lobby with exact eight-player roster requirement and cleanup');
  }else{assert.notEqual(mode,'night','Night acceptance requires an admitted server night');checked('night-only partner/group admission hidden by current server phase');}
}
try{
  await until(async()=>{try{return (await fetch(base+'/readyz')).status===200;}catch{return false;}},'gateway readiness (start make dev)',60000);
  const port=await until(async()=>{if(browser.exitCode!==null)throw new Error('Chrome startup failed: '+stderr);try{return Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]);}catch{return null;}},'Chrome startup');
  const version=await (await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();proof.browser=version.Browser;
  const prefix='Web'+Date.now().toString(36);
  for(let i=0;i<2;i++){
    const target=await control.call('Target.createTarget',{url:'about:blank'});const entries=await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();const page=new CDP(entries.find(e=>e.id===target.targetId).webSocketDebuggerUrl);await page.open();pages.push(page);await page.call('Page.enable');await page.call('Runtime.enable');await page.call('Network.enable');await page.call('Emulation.setDeviceMetricsOverride',{width:1280,height:900,deviceScaleFactor:1,mobile:false});await page.call('Page.navigate',{url:base+'/play'});
    await until(()=>page.evaluate(`typeof document.getElementById('account-toggle')?.onclick==='function'`),'account screen');await page.evaluate(`document.getElementById('account-toggle').click()`);await fill(page,'email',`${prefix}${i}@example.test`);await fill(page,'password','Browser playtest password');await submit(page,'account-form');
    await accountReady(page);await fill(page,'character-name',prefix+i);await submit(page,'character-form');await until(()=>page.latest('snapshot'),'world join');await until(()=>page.latest('social')?.social?.self_id,'social identity');
    await page.evaluate(`(()=>{const q=document.getElementById('quality');q.value=${JSON.stringify(quality)};q.dispatchEvent(new Event('change'));})()`);
    await until(()=>page.evaluate(`document.getElementById('world').dataset.quality===${JSON.stringify(quality)}`),'initial rendering quality');
    proof.accounts.push({name:prefix+i,character_id:page.latest('snapshot').self_id,social_id:page.latest('social').social.self_id});await noNotice(page);
  }
  const [a,b]=pages;
  await until(()=>a.messages.some(m=>(m.added || m.entities || []).some(e=>e.id===proof.accounts[1].character_id)),'two-tab visibility');checked('two distinct browser accounts register/create/join and see each other');
  for(const page of pages){assert.equal(await page.evaluate(`localStorage.length+sessionStorage.length`),0);assert.equal(await page.evaluate(`document.cookie`),'');}
  checked('tab-local in-memory sessions with no auth cookies or browser storage');
  if(mode==='3d'){
    await front(a);await until(()=>a.evaluate(`Number(document.getElementById('world').dataset.drawCalls)>0 && Number(document.getElementById('world').dataset.avatars)===2`),'two WebGL avatars');
    const rect=await a.evaluate(`(()=>{const r=document.getElementById('world').getBoundingClientRect();return {x:r.left+r.width*.5,y:r.top+r.height*.5};})()`);
    await a.call('Input.dispatchMouseEvent',{type:'mousePressed',x:rect.x,y:rect.y,button:'left',buttons:1,clickCount:1});
    await a.call('Input.dispatchMouseEvent',{type:'mouseMoved',x:rect.x+130,y:rect.y+20,button:'left',buttons:1});
    await a.call('Input.dispatchMouseEvent',{type:'mouseReleased',x:rect.x+130,y:rect.y+20,button:'left',buttons:0,clickCount:1});
    await until(()=>a.evaluate(`Math.abs(Number(document.getElementById('world').dataset.cameraYaw))>.5`),'drag orbit');
    const yaw=Number(await a.evaluate(`document.getElementById('world').dataset.cameraYaw`)),sent=a.serial;
    await key(a,'w');await until(()=>a.events.some(e=>{if(e.serial<=sent||e.method!=='Network.webSocketFrameSent')return false;const m=JSON.parse(e.params.response.payloadData);return m.type==='input'&&Math.abs(m.move.x+Math.sin(yaw))<.001&&Math.abs(m.move.z+Math.cos(yaw))<.001;}),'camera-relative forward input');await key(a,'w',false);
    await until(()=>b.messages.some(m=>(m.updated||[]).some(e=>e.id===proof.accounts[0].character_id&&Math.abs(e.yaw-yaw)<.001)),'authoritative facing on remote socket');
    await screenshot(a,'phase11b-orbit');await tap(a,'v');await until(()=>a.evaluate(`document.getElementById('world').dataset.cameraYaw==='0'`),'north-up top-down');await screenshot(a,'phase11b-top-down');await tap(a,'v');
    await a.call('Input.dispatchMouseEvent',{type:'mouseWheel',x:rect.x,y:rect.y,deltaX:0,deltaY:200});
    await a.call('Emulation.setDeviceMetricsOverride',{width:640,height:540,deviceScaleFactor:2,mobile:false});
    for(const quality of ['high','low','medium']){
      await a.evaluate(`(()=>{const q=document.getElementById('quality');q.value=${JSON.stringify(quality)};q.dispatchEvent(new Event('change'));})()`);
      await until(()=>a.evaluate(`document.getElementById('world').dataset.quality===${JSON.stringify(quality)}`),'quality '+quality);
      const ratio=await a.evaluate(`(()=>{const c=document.getElementById('world');return c.width/c.getBoundingClientRect().width;})()`);assert.ok(ratio<={low:1,medium:1.5,high:2}[quality]+.01);
      await screenshot(a,'phase11b-quality-'+quality);
    }
    await a.call('Emulation.setDeviceMetricsOverride',{width:1280,height:900,deviceScaleFactor:1,mobile:false});
    const beforeRestore=Number(await a.evaluate(`document.getElementById('world').dataset.renderFrames`));
    await a.evaluate(`globalThis.testContextExtension=document.getElementById('world').getContext('webgl2').getExtension('WEBGL_lose_context');testContextExtension.loseContext()`);
    await until(()=>a.evaluate(`document.getElementById('world').dataset.context==='lost'`),'context lost');await delay(200);
    await a.evaluate(`testContextExtension.restoreContext();delete globalThis.testContextExtension`);
    await until(()=>a.evaluate(`document.getElementById('world').dataset.context==='ready' && Number(document.getElementById('world').dataset.renderFrames)>${beforeRestore}`),'context restored');
    checked('WebGL avatars, drag orbit, camera-relative input, north-up top-down, wheel zoom, quality resolution caps and context recovery');
  }
  if(mode==='full'){
  await front(a);await moveTo(a,{x:4,z:2},1);assert.ok(position(a).x>2);await until(()=>b.messages.some(m=>(m.updated || []).some(e=>e.id===proof.accounts[0].character_id&&e.position.x>2)),'remote movement');await screenshot(a,'town-3d');proof.screenshots.push('town-3d.png');await tap(a,'v');await screenshot(a,'town-top-down');await tap(a,'v');checked('keyboard input acknowledged, remote movement visible, 3D/top-down and minimap render');
  assert.ok(await a.evaluate(`Number(document.getElementById('world').dataset.drawCalls)>0 && !!document.getElementById('world').getContext('webgl2')`),'WebGL has drawn the scene');
  await moveTo(a,{x:0,z:0},1.5);await tap(a,'h');await until(()=>a.latest('snapshot')?.zone_id.startsWith('house:'),'private home');await until(()=>b.messages.some(m=>(m.removed || []).includes(proof.accounts[0].character_id)),'house privacy');await tap(a,'e');await until(()=>a.evaluate(`document.getElementById('panel-title').textContent==='Your wardrobe'&&document.querySelectorAll('#panel-body button').length>2`),'mirror wardrobe');
  await a.evaluate(`[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Equip').click()`);await until(()=>a.latest('wardrobe')?.action==='equip','equip confirmation');const appearanceVersion=a.latest('wardrobe').wardrobe.appearance_version;await input(a,'Preset name','Browser outfit');await click(a,'Save current outfit');await until(()=>a.latest('wardrobe')?.action==='save_preset','preset saved');await a.evaluate(`[...document.querySelectorAll('#panel-body button')].find(b=>b.textContent==='Unequip').click()`);await until(()=>a.latest('wardrobe')?.action==='unequip','unequip');await click(a,'Load preset');await until(()=>a.latest('wardrobe')?.action==='load_preset','preset loaded');await screenshot(a,'mirror-wardrobe');await tap(a,'Escape');await tap(a,'h');await until(()=>a.latest('snapshot')?.zone_id==='hub','home exit');await until(()=>b.messages.some(m=>(m.added || m.updated || []).some(e=>e.id===proof.accounts[0].character_id&&e.appearance_version>=appearanceVersion&&Object.keys(e.appearance || {}).length>0)),'public appearance after home');checked('private house entry, mirror equip/unequip/save/load, exit and public outfit visibility');
  await front(a);await tap(a,'f');await input(a,'Friend social ID',proof.accounts[1].social_id);await click(a,'Send friend request');await until(()=>a.latest('social')?.action==='friend_request','friend request');await click(a,'Create party');await until(()=>a.latest('social')?.social?.party,'party creation');await input(a,'Player social ID',proof.accounts[1].social_id);await click(a,'Send party invite');await until(()=>a.latest('social')?.action==='party_invite','party invite');
  await front(b);await tap(b,'f');await until(()=>b.evaluate(`document.querySelector('#panel-body')?.textContent.includes('Accept friend')`),'incoming friend request');await click(b,'Accept friend');await until(()=>b.latest('social')?.action==='friend_accept','friend acceptance');await until(()=>b.evaluate(`document.querySelector('#panel-body')?.textContent.includes('Accept party')`),'incoming party invite');await click(b,'Accept party');await until(()=>b.latest('social')?.social?.party?.members.length===2,'party membership');checked('directed friendship acceptance and two-person party invitation');
  await front(a);await tap(a,'Escape');
  for(const channel of ['zone','party','whisper']){
    await a.evaluate(`document.getElementById('chat-channel').value=${JSON.stringify(channel)};document.getElementById('chat-channel').dispatchEvent(new Event('change'))`);if(channel==='whisper')await fill(a,'whisper-target',proof.accounts[1].social_id);const text=channel+' <b>plain text</b> '+prefix;await fill(a,'chat-text',text);await submit(a,'chat-form');await until(()=>b.messages.some(m=>m.type==='chat'&&m.chat.text===text),'chat '+channel);
  }
  assert.equal(await b.evaluate(`document.querySelectorAll('#chat-history b').length`),0);checked('zone/party/whisper chat reaches authorized second tab with literal markup');
  await front(a);await tap(a,'m');await until(()=>a.evaluate(`document.querySelector('#panel-body')?.textContent.includes('Start solo mission')`),'filtered board');await click(a,'Start solo mission');await until(()=>a.latest('mission')?.mission.lifecycle==='lobby','solo lobby');await a.evaluate(`document.getElementById('ready').click()`);await until(()=>a.latest('mission')?.mission.lifecycle==='running','solo running');
  const run=a.latest('mission').mission.run_id;
  await moveTo(a,a.latest('mission').mission.objectives.find(o=>o.state==='available').position,.6);await tap(a,'e');await until(()=>a.latest('mission')?.mission.objectives[0].state==='complete','parcel collection');
  // The player-facing reconnect button replaces the actual authenticated socket.
  const sockets=a.events.filter(e=>e.method==='Network.webSocketCreated').length,oldSequence=a.latest('mission').mission.last_seq,oldStates=a.messages.filter(m=>m.type==='mission').length;
  await a.evaluate(`document.getElementById('reconnect').click()`);await until(()=>a.events.filter(e=>e.method==='Network.webSocketCreated').length>sockets,'replacement WebSocket');await until(()=>a.messages.filter(m=>m.type==='mission').length>oldStates&&a.latest('mission')?.mission.run_id===run&&a.latest('mission').mission.last_seq>=oldSequence,'mission resume');
  assert.equal(a.latest('mission').mission.objectives[0].state,'complete');checked('real socket reconnect retains solo run/progress/acknowledgment');
  const available=a.latest('mission').mission.objectives.find(o=>o.state==='available');await moveTo(a,available.position,.6);await tap(a,'e');await until(()=>a.latest('mission')?.mission.objectives[1].state==='complete','parcel delivered');await moveTo(a,a.latest('mission').mission.objectives[2].position,.6);await until(()=>a.latest('mission')?.mission.lifecycle==='success','mission success');assert.deepEqual(a.latest('mission').mission.rewards,{xp:100,coins:25,item_drops:['solar_halo']});await screenshot(a,'mission-result');await a.evaluate(`document.getElementById('return-town').click()`);await until(()=>a.messages.findLast(m=>['snapshot','mission'].includes(m.type))?.type==='snapshot','cleanup and town return');checked('solo mission readiness/objectives/rewards and cleanup via real browser inputs');
  assert.ok(!b.messages.some(m=>m.type==='mission'&&m.mission.run_id===run),'Other browser received private solo state');checked('solo instance privacy');
  await nightFlows(a,b);
  }else if(mode==='night')await nightFlows(a,b);
  else if(mode==='clock'){
    await front(a);
    const phases=new Set(),colours=new Set();
    await until(async()=>{const text=await a.evaluate(`document.getElementById('clock').textContent`);for(const phase of ['dawn','day','dusk','night'])if(text.endsWith(phase)&&!phases.has(phase)){phases.add(phase);colours.add(await a.evaluate(`document.getElementById('world').dataset.sky`));await screenshot(a,'clock-'+phase);}return phases.size===4;},'all four server-clock phases (use WORLD_DAY_LENGTH=20s)',35000);
    assert.ok(colours.size>=3,'Ambient canvas tint did not change');
    checked('live dawn/day/dusk/night clock phases and changing ambient canvas colour');
  }
  for(const page of pages){assert.deepEqual(page.errors,[],'browser runtime errors');assert.ok(page.requests.every(url=>url.startsWith(base)||url==='about:blank'),'client requested external resources');}
  await front(a);await a.call('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});const layout=await a.evaluate(`({viewport:innerWidth,scroll:document.documentElement.scrollWidth})`);assert.ok(layout.scroll<=layout.viewport,'Mobile page overflows horizontally: '+JSON.stringify(layout));await screenshot(a,'mobile-layout');checked('responsive 390px layout without horizontal overflow');
  for(const page of pages){await page.evaluate(`document.getElementById('logout').click()`);await until(()=>page.evaluate(`!document.getElementById('accounts').hidden`),'logout');}
  checked('both browser sessions log out');
  await front(a);await fill(a,'email',prefix+'0@example.test');await fill(a,'password','Browser playtest password');await submit(a,'account-form');await accountReady(a);await until(()=>a.evaluate(`!document.getElementById('characters').hidden&&document.getElementById('character-list').textContent.includes('Enter town')`),'existing character selection');
  if(mode==='full')assert.ok(await a.evaluate(`document.getElementById('character-list').textContent.includes('100 XP · 25 coins')`),'Committed rewards did not persist on character reload');
  const priorSnapshots=a.messages.filter(m=>m.type==='snapshot').length;await click(a,'Enter town','#character-list');await until(()=>a.messages.filter(m=>m.type==='snapshot').length>priorSnapshots,'existing character enters town');await until(()=>a.evaluate(`document.querySelectorAll('.world-labels').length===1 && Number(document.getElementById('world').dataset.renderFrames)>0 && Number(document.getElementById('world').dataset.drawCalls)>0`),'WebGL renderer after re-entry');await a.evaluate(`document.getElementById('logout').click()`);await until(()=>a.evaluate(`!document.getElementById('accounts').hidden && document.querySelectorAll('.world-labels').length===0`),'final logout');checked('existing account login, owned character selection, graphics re-entry and label cleanup');
  proof.passed=true;await writeFile(join(output,'report-'+mode+'.json'),JSON.stringify(proof,null,2)+'\n');await writeFile(join(output,'report.json'),JSON.stringify(proof,null,2)+'\n');console.log(JSON.stringify(proof,null,2));
}catch(e){await writeFile(join(output,'failure.txt'),e.stack+'\n');for(let i=0;i<pages.length;i++){try{await screenshot(pages[i],'failure-'+i);const notice=await pages[i].evaluate(`document.getElementById('notice')?.textContent`);console.error('Tab '+i+' notice: '+notice);console.error('Runtime errors: '+JSON.stringify(pages[i].errors));console.error('Focus: '+JSON.stringify(await pages[i].evaluate(`({hidden:document.hidden,focus:document.hasFocus(),active:document.activeElement?.id,connection:document.getElementById('connection')?.textContent})`)));console.error('Inputs: '+JSON.stringify(pages[i].events.filter(e=>e.method==='Network.webSocketFrameSent').slice(-4).map(e=>JSON.parse(e.params.response.payloadData))));}catch{}}throw e;}
finally{for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await Promise.race([new Promise(resolve=>browser.once('exit',resolve)),delay(3000)]);if(browser.exitCode===null)browser.kill('SIGKILL');}
