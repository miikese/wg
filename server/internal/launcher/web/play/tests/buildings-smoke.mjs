import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {mkdtemp,readFile,writeFile,rm} from 'node:fs/promises';
import {join} from 'node:path';
import {navigator} from './building-navigation.mjs';
import {containsBuilding,toWorld} from '../building-layout.js';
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
 assert.equal((await fetch(base+'/readyz')).status,200);
 await until(async()=>{try{await readFile(join(profile,'DevToolsActivePort'));return true;}catch{return false;}},'Chrome');const port=Number((await readFile(join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]),version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();control=new CDP(version.webSocketDebuggerUrl);await control.open();
 for(let i=0;i<2;i++){
  const target=await control.call('Target.createTarget',{url:'about:blank'}),tabs=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json(),page=new CDP(tabs.find(t=>t.id===target.targetId).webSocketDebuggerUrl);await page.open();pages.push(page);
  for(const domain of ['Page','Runtime','Network'])await page.call(domain+'.enable');await page.call('Emulation.setDeviceMetricsOverride',{width:960,height:640,deviceScaleFactor:1,mobile:false});await page.call('Emulation.setFocusEmulationEnabled',{enabled:true});await page.call('Page.navigate',{url:base+'/play'});
  await until(()=>page.eval(`typeof document.getElementById('guest-play')?.onclick==='function'`),'guest button');await page.eval(`document.getElementById('quality').value='low';document.getElementById('guest-play').click()`);await until(()=>page.messages.some(m=>m.type==='snapshot'),'hub join');await until(()=>page.eval(`Number(document.getElementById('world').dataset.renderFrames)>0`),'rendering');
 }
 const [a,b]=pages,response=a.responses.find(r=>r.response.url===base+'/api/v1/play/content'),body=await a.call('Network.getResponseBody',{requestId:response.requestId}),content=JSON.parse(body.base64Encoded?Buffer.from(body.body,'base64').toString():body.body),zone=content.world.zones[0],nav=navigator(a,zone),other=navigator(b,zone);
 for(const room of zone.buildings){
  await a.call('Page.bringToFront');await nav.moveTo(toWorld(room,{x:0,z:0}));await until(()=>a.eval(`document.getElementById('world').dataset.insideBuilding===${JSON.stringify(room.id)}&&Number(document.getElementById('world').dataset.roofOpacity)<.1`),'inside/faded '+room.id);
  const state=await a.eval(`(()=>{const c=document.getElementById('world');return {camera:JSON.parse(c.dataset.cameraPosition),roof:Number(c.dataset.roofOpacity),lights:Number(c.dataset.dynamicPointLights),calls:Number(c.dataset.drawCalls),triangles:Number(c.dataset.triangles)}})()`);assert.ok(containsBuilding(room,state.camera,room.wall_thickness));assert.ok(state.camera.y<room.height);assert.ok(state.roof<.1);assert.ok(state.lights<=4);
  assert.equal(a.messages.findLast(m=>m.type==='snapshot').zone_id,'hub');pass(`${room.id}: authoritative door entry without transfer, contained camera and faded roof`);
  if(room.kind==='cafe'){await b.call('Page.bringToFront');await other.moveTo(toWorld(room,{x:1,z:0}));await until(()=>b.messages.some(m=>[...(m.entities||[]),...(m.added||[]),...(m.updated||[])].some(e=>e.id===a.messages.find(m=>m.type==='snapshot').self_id&&containsBuilding(room,e.position))),'shared cafe visibility');pass('two players share the cafe and see each other');await other.moveTo({x:0,z:0});}
  await a.call('Page.bringToFront');await nav.moveTo({x:0,z:0});
 }
 await a.call('Page.bringToFront');await nav.moveTo(zone.buildings[0].position);await delay(1000);proof.renderer=await a.eval(`(()=>{const g=document.getElementById('world').getContext('webgl2'),e=g.getExtension('WEBGL_debug_renderer_info');return e?g.getParameter(e.UNMASKED_RENDERER_WEBGL):'unknown';})()`);proof.fps=Number(await a.eval(`document.getElementById('world').dataset.fps`));proof.quality='low';
 for(const page of pages){assert.deepEqual(page.errors,[]);for(const m of page.sent.filter(m=>m.type==='input'))assert.deepEqual(Object.keys(m).sort(),['move','seq','type','version']);await page.eval(`document.getElementById('logout').click()`);}
 proof.passed=true;if(process.env.BROWSER_TEST_REPORT)await writeFile(process.env.BROWSER_TEST_REPORT,JSON.stringify(proof,null,2)+'\n');console.log(JSON.stringify(proof));
}catch(e){console.error(stderr);for(const p of pages)console.error(p.errors);throw e;}
finally{for(const p of pages)p.close();control?.close();browser.kill('SIGTERM');await Promise.race([new Promise(r=>browser.once('exit',r)),delay(1500)]);if(browser.exitCode===null)browser.kill('SIGKILL');await rm(profile,{recursive:true,force:true,maxRetries:5,retryDelay:100});}
