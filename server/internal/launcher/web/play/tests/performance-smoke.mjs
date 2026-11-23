// Actual rendered GPU gameplay; emits measured FPS/timings and an optional CPU profile.
// Real browser acceptance of held movement and authoritative multiplayer jumping.
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {mkdtemp, readFile, writeFile, rm} from 'node:fs/promises';
import {join} from 'node:path';

const base=process.env.BROWSER_PLAY_URL||'http://127.0.0.1:8080',profileCPU=process.env.PERFORMANCE_PROFILE==='1';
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
const profile=await mkdtemp('/tmp/mission-controls-chrome-');
const browser=spawn('google-chrome',[...(process.env.BROWSER_HEADFUL==='1'?[]:['--headless']),'--no-sandbox',...(process.env.BROWSER_TEST_GPU==='1'?['--enable-gpu','--use-angle=gl','--ignore-gpu-blocklist']:['--use-angle=swiftshader','--enable-unsafe-swiftshader']),'--disable-dev-shm-usage','--disable-background-networking','--disable-extensions','--disable-background-timer-throttling','--disable-backgrounding-occluded-windows','--disable-renderer-backgrounding','--remote-debugging-port=0',`--user-data-dir=${profile}`,'about:blank'],{stdio:['ignore','ignore','pipe']});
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
async function wire(page,combat){await page.eval(`window.acceptanceSocket.send(JSON.stringify(${JSON.stringify({version:1,type:'combat',combat})}))`);}
try {
 await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome startup');
 const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]),version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();
 const target=await control.call('Target.createTarget',{url:'about:blank'}),tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json(),page=new CDP(tabs.find(t=>t.id===target.targetId).webSocketDebuggerUrl);pages.push(page);await page.open();
 for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');
 await page.call('Page.addScriptToEvaluateOnNewDocument',{source:`const OriginalSocket=window.WebSocket;window.WebSocket=class extends OriginalSocket {constructor(...args){super(...args);window.acceptanceSocket=this;}};`});
 await page.call('Emulation.setDeviceMetricsOverride',{width:1100,height:760,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.call('Page.navigate',{url:base+'/play'});
 await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'app ready');
 await page.eval(`localStorage.setItem('mission.shooter.settings',JSON.stringify({quality:'low',frameLimit:30}));document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'guest world');await front(page);
 await page.eval(`(async()=>{window.perf={};for(const [file,type,methods] of [['render.js','Renderer',['draw','avatar']],['characters.js','CharacterRig',['update']],['shooter.js','Shooter',['update','input']]]){const module=await import('${base}/play/assets/'+file);for(const method of methods){const original=module[type].prototype[method],key=type+'.'+method;window.perf[key]=[];module[type].prototype[method]=function(...args){if(type==='Renderer')window.perfRenderer=this;const start=performance.now();try{return original.apply(this,args);}finally{window.perf[key].push(performance.now()-start);}};}}})()`);
 await until(()=>page.eval('!!window.perfRenderer'),'renderer');await until(()=>page.eval("document.getElementById('world').dataset.graphicsReady==='true'"),'interactive graphics',60000);
 const gpu=await page.eval(`(()=>{const gl=window.perfRenderer.webgl.getContext(),ext=gl.getExtension('WEBGL_debug_renderer_info');return {renderer:ext?gl.getParameter(ext.UNMASKED_RENDERER_WEBGL):gl.getParameter(gl.RENDERER),vendor:ext?gl.getParameter(ext.UNMASKED_VENDOR_WEBGL):gl.getParameter(gl.VENDOR)};})()`);
 console.log('GPU',gpu.renderer);await writeFile('.devdata/performance-system-gpu.json',JSON.stringify(await control.call('SystemInfo.getInfo')));if(process.env.BROWSER_TEST_GPU==='1')assert.ok(!/llvmpipe|swiftshader|softpipe/i.test(gpu.renderer),'Hardware GPU required; activate the owning desktop session before launching Chrome.');await wire(page,{action:'deploy'});await until(()=>entity(page)?.health?.active,'arena spawn');await delay(4000);
 const results=[];
 if(profileCPU){await page.call('Profiler.enable');await page.call('Profiler.start');}
 for(const [mode,code,name] of [['run','KeyD','d'],['sprint','KeyA','a'],['fire','KeyD','d'],['aim','KeyA','a']]){
  await key(page,code,name);
  if(mode==='sprint')await key(page,'ShiftLeft','Shift');
  if(mode==='fire'||mode==='aim')await page.call('Input.dispatchMouseEvent',{type:'mousePressed',x:550,y:350,button:mode==='aim'?'right':'left',buttons:mode==='aim'?2:1,clickCount:1});
  await delay(5000);
  if(mode==='fire'){await wire(page,{action:'reload'});await until(()=>page.messages.findLast(m=>m.type==='combat')?.combat.reload_ms===0,'reloaded for fire measurement');}
  await page.eval(`(()=>{for(const key in window.perf)window.perf[key]=[];window.perfFrames=[];window.perfStarted=performance.now();window.perfDrawStart=window.perfRenderer.renderFrames;let previous=window.perfStarted;window.perfSampling=true;function sample(now){if(!window.perfSampling)return;window.perfFrames.push(now-previous);previous=now;requestAnimationFrame(sample);}requestAnimationFrame(sample);})()`);
  const before=entity(page).position,shots=page.messages.findLast(m=>m.type==='combat')?.combat.shots||0;for(let i=0;i<10;i++){await delay(500);const combat=page.messages.findLast(m=>m.type==='combat')?.combat;if(mode==='fire'&&combat?.ammo<=3&&!combat.reload_ms)await wire(page,{action:'reload'});}
  const report=await page.eval(`(()=>{window.perfSampling=false;const stats=list=>{const ordered=[...list].sort((a,b)=>a-b);return {count:ordered.length,mean:ordered.reduce((a,b)=>a+b,0)/ordered.length,p95:ordered[Math.floor(ordered.length*.95)]};};return {averageFPS:(window.perfRenderer.renderFrames-window.perfDrawStart)*1000/(performance.now()-window.perfStarted),fps:Number(document.getElementById('world').dataset.fps),scale:Number(document.getElementById('world').dataset.renderScale),calls:Number(document.getElementById('world').dataset.drawCalls),frame:stats(window.perfFrames),timings:Object.fromEntries(Object.entries(window.perf).map(([k,v])=>[k,stats(v)])),triangles:window.perfRenderer.webgl.info.render.triangles,textures:window.perfRenderer.webgl.info.memory.textures};})()`);
  report.mode=mode;report.shots=(page.messages.findLast(m=>m.type==='combat')?.combat.shots||0)-shots;if(mode==='fire')assert.ok(report.shots>=15,'Measured fire must contain accepted shots and reloads');report.distance=Math.hypot(entity(page).position.x-before.x,entity(page).position.z-before.z);results.push(report);console.log(JSON.stringify(report));
  if(mode==='sprint')await key(page,'ShiftLeft','Shift',false);
  if(mode==='fire'||mode==='aim')await page.call('Input.dispatchMouseEvent',{type:'mouseReleased',x:550,y:350,button:mode==='aim'?'right':'left',buttons:0,clickCount:1});
  await key(page,code,name,false);await until(()=>page.messages.findLast(m=>m.self_movement)?.self_movement.mode==='idle','release');
 }
 if(profileCPU){const profiling=await page.call('Profiler.stop');await writeFile('.devdata/performance-browser.cpuprofile',JSON.stringify(profiling.profile));}
 await writeFile('.devdata/performance-browser-report.json',JSON.stringify({gpu,profileCPU,results,errors:page.errors},null,2));console.log('GPU',gpu.renderer);assert.deepEqual(page.errors,[]);const minimum=Number(process.env.PERFORMANCE_MIN_FPS||0);for(const result of results)assert.ok(result.averageFPS>=minimum,result.mode+' FPS '+result.averageFPS.toFixed(1)+' below '+minimum);console.log('PASS hardware performance, movement, sprint, moving fire/reload and aim');
} finally {for(const page of pages)page.close();control?.close();browser.kill('SIGTERM');await delay(500);await rm(profile,{recursive:true,force:true});}
