import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import {WorldModel, facing} from '../model.js';
import {Renderer} from '../render.js';
import {InputCadence} from '../input-cadence.js';
import * as modelExports from '../model.js';

// Exercise the production keyboard handlers and input timer, through the actual
// WorldModel input envelope, without a DOM or WebGL implementation.
const source=await readFile(new URL('../app.js',import.meta.url),'utf8');
const keyboard=source.slice(source.indexOf('const movement=new Set('),source.indexOf('setInterval(()=>{\n  if(!model||!tokens'));
function harness(yaw=0,topDown=false) {
  const handlers={},windowHandlers={},sent=[],keys=new Set();let poll,now=1000;
  const elements={result:{hidden:true},world:{id:'world',tagName:'CANVAS',focus(){document.activeElement=this;},addEventListener(){}}};
  const document={activeElement:elements.world,hidden:false,hasFocus:()=>true,addEventListener:(name,fn)=>handlers[name]=fn};
  const model=new WorldModel({world:{zones:[{id:'hub',speed:6,bounds:{min:{x:-100,z:-100},max:{x:100,z:100}}}]}},()=>1000);
  model.snapshot({zone_id:'hub',self_id:'self',tick:0,last_seq:0,entities:[{id:'self',position:{x:0,z:0},yaw:0}]});
  const renderer={yaw,topDown,movement:Renderer.prototype.movement};
  const socket={readyState:1,bufferedAmount:0,send:raw=>sent.push(JSON.parse(raw))};
  const controls={reset(){},movement:(x,z)=>({x,z})};
  const context={...modelExports,InputCadence,shooter:null,performance:{now:()=>now},document,window:{addEventListener:(name,fn)=>windowHandlers[name]=fn},keys,model,renderer,socket,controls,lastInput:{x:0,z:0},WebSocket:{OPEN:1},panelKind:'',transition:false,$:id=>elements[id],setInterval:fn=>poll=fn,clearInputs:()=>keys.clear(),toggleView:()=>renderer.topDown=!renderer.topDown,closePanel(){},guard:fn=>fn(),jumpQueued:false};
  context.queueJump=()=>{if(model.canMove()&&!context.panelKind&&!modelExports.isTextInput(document.activeElement))context.jumpQueued=true;};
  context.clearInputs=()=>{keys.clear();context.jumpQueued=false;};
  vm.runInNewContext(keyboard,context);
  const event=(code,key)=>({code,key,preventDefault(){}});
  return {model,renderer,keys,press:(code,key,repeat=false)=>handlers.keydown({...event(code,key),repeat}),release:(code,key)=>handlers.keyup(event(code,key)),focus(tagName){document.activeElement={tagName,isContentEditable:tagName==='DIV'};handlers.focusin?.({target:document.activeElement});},blur:()=>windowHandlers.blur(),hide(){document.hidden=true;handlers.visibilitychange();},poll(){now+=50;poll();return sent.at(-1);}};
}
function vector(actual,expected,label) {
  assert.ok(Math.abs(actual.x-expected[0])<1e-10&&Math.abs(actual.z-expected[1])<1e-10,`${label}: got (${actual.x}, ${actual.z}), expected (${expected})`);
}
const r=Math.SQRT1_2;
const inputs=[
  [['KeyW','w'],[0,-1]], [['KeyS','s'],[0,1]], [['KeyA','a'],[-1,0]], [['KeyD','d'],[1,0]],
  [['ArrowUp','ArrowUp'],[0,-1]], [['ArrowDown','ArrowDown'],[0,1]], [['ArrowLeft','ArrowLeft'],[-1,0]], [['ArrowRight','ArrowRight'],[1,0]],
  [['KeyW','w','KeyD','d'],[r,-r]], [['KeyW','w','KeyA','a'],[-r,-r]], [['KeyS','s','KeyD','d'],[r,r]], [['KeyS','s','KeyA','a'],[-r,r]],
  [['ArrowUp','ArrowUp','ArrowRight','ArrowRight'],[r,-r]], [['ArrowUp','ArrowUp','ArrowLeft','ArrowLeft'],[-r,-r]], [['ArrowDown','ArrowDown','ArrowRight','ArrowRight'],[r,r]], [['ArrowDown','ArrowDown','ArrowLeft','ArrowLeft'],[-r,r]],
];
// Explicit quarter-turn expectations, independent of the production rotation.
const rotations=[([x,z])=>[x,z],([x,z])=>[z,-x],([x,z])=>[-x,-z],([x,z])=>[-z,x]];
test('W/S/A/D, arrows and every diagonal send camera-relative unit input at four yaws',()=>{
  rotations.forEach((rotate,i)=>{
    for(const [events,local] of inputs){
      const h=harness(i*Math.PI/2);for(let j=0;j<events.length;j+=2)h.press(events[j],events[j+1]);
      const input=h.poll();assert.deepEqual(Object.keys(input).sort(),['move','seq','type','version','view']);assert.equal(input.type,'input');
      vector(input.move,rotate(local),`${i*90}° ${events}`);assert.ok(Math.abs(Math.hypot(input.move.x,input.move.z)-1)<1e-10);
      assert.ok(Math.abs(h.model.renderYaw(h.model.entities.get('self'))-facing(input.move))<1e-10);
    }
  });
});
test('physical movement codes work when printable keys differ by layout or modifiers',()=>{
  for(const [code,key,expected] of [['KeyW','z',[0,-1]],['KeyS','ы',[0,1]],['KeyA','q',[-1,0]],['KeyD','D',[1,0]]]){
    const h=harness();h.press(code,key);vector(h.poll().move,expected,code);h.release(code,'different');vector(h.poll().move,[0,0],`${code} release`);
  }
});
test('focusing chat clears held forward input so backward movement cannot cancel against it',()=>{
  for(const tagName of ['INPUT','SELECT','TEXTAREA','DIV']){
    const h=harness();h.press('KeyW','w');h.poll();h.focus(tagName);
    assert.equal(h.keys.size,0,`${tagName} focus retained W`);vector(h.poll().move,[0,0],'focus stop');
    h.focus('CANVAS');h.press('KeyS','s');vector(h.poll().move,[0,1],'S after typing');
  }
});
test('blur and visibility changes clear input; opposite keys stop; arrows release independently',()=>{
  for(const stop of ['blur','hide']){const h=harness();h.press('KeyW','w');h[stop]();assert.equal(h.keys.size,0);vector(h.poll().move,[0,0],stop);}
  const h=harness();h.press('KeyW','w');h.press('KeyS','s');vector(h.poll().move,[0,0],'opposites');h.release('KeyS','s');h.press('ArrowUp','ArrowUp');h.release('KeyW','w');vector(h.poll().move,[0,-1],'independent arrow');
});
test('north-up top-down input ignores the saved third-person yaw for all keys',()=>{
  for(const [events,local] of inputs){const h=harness(1.7,true);for(let j=0;j<events.length;j+=2)h.press(events[j],events[j+1]);vector(h.poll().move,local,'top-down');}
});
test('debug distinguishes the last server sample from prediction and reports movement keys',()=>{
  const h=harness(Math.PI/2);h.press('KeyW','w');const input=h.poll();
  vector(h.model.serverPosition,[0,0],'server sample');vector(h.model.position,[-.3,0],'prediction');
  const line=modelExports.movementDebug(h.keys,input.move,h.renderer.yaw,h.model.position,h.model.serverPosition);
  assert.match(line,/Keys: w/);assert.match(line,/input: \(-1.00, -?0.00\)/);assert.match(line,/yaw: 90.0°/);
  assert.match(line,/predicted: \(-0.30, -?0.00\)/);assert.match(line,/server: \(0.00, 0.00\)/);
  h.model.reconcile({x:-.6,z:0},input.seq);vector(h.model.serverPosition,[-.6,0],'new server sample');h.model.disconnect();assert.equal(h.model.serverPosition,null);
});

test('Space queues exactly one jump per press, preserves movement and clears on typing/blur',()=>{
  const h=harness();h.press('KeyW','w');h.press('Space',' ');
  const input=h.poll();assert.equal(input.jump,true);vector(input.move,[0,-1],'jump while walking');
  h.model.reconcile({x:0,z:0},input.seq);
  h.press('Space',' ',true);assert.equal(h.poll().jump,undefined);
  h.press('Space',' ');h.focus('INPUT');assert.equal(h.poll().jump,undefined);
  h.focus('CANVAS');h.press('Space',' ');h.blur();assert.equal(h.poll().jump,undefined);
  h.focus('TEXTAREA');h.press('Space',' ');assert.equal(h.poll().jump,undefined);
});

test('same-player corrective snapshots cannot replay already sent input sequences',()=>{
 const model=new WorldModel({world:{zones:[{id:'hub',speed:6,bounds:{min:{x:-100,z:-100},max:{x:100,z:100}}}]}});model.snapshot({zone_id:'hub',self_id:'one',tick:0,last_seq:0,entities:[]});model.seq=24;model.snapshot({zone_id:'hub',self_id:'one',tick:1,last_seq:20,entities:[]});assert.equal(model.seq,24);
});
