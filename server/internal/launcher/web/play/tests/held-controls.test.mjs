import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import {readFile} from 'node:fs/promises';
import * as modelExports from '../model.js';
import {InputCadence} from '../input-cadence.js';
const source=await readFile(new URL('../app.js',import.meta.url),'utf8');
const production=source.slice(source.indexOf('const movement=new Set('),source.indexOf('setInterval(()=>{\n  if(!model||!tokens'));
function harness(){
  let now=1000,timer;
  const handlers={},keys=new Set(),sent=[];
  const world={tagName:'CANVAS',focus(){document.activeElement=this;},addEventListener(){}},result={hidden:true};
  const document={activeElement:world,hidden:false,hasFocus:()=>true,addEventListener:(name,fn)=>handlers[name]=fn};
  const model=new modelExports.WorldModel({world:{zones:[{id:'hub',speed:6,jump:{speed:6,gravity:20},bounds:{min:{x:-500,z:-500},max:{x:500,z:500}}}]}},()=>now);
  model.snapshot({zone_id:'hub',self_id:'self',tick:0,last_seq:0,entities:[{id:'self',position:{x:0,z:0}}]});
  const context={...modelExports,InputCadence,shooter:null,performance:{now:()=>now},model,document,window:{addEventListener(){}},keys,renderer:{movement:(x,z)=>({x,z})},socket:{readyState:1,bufferedAmount:0,send:raw=>sent.push(JSON.parse(raw))},controls:{movement:(x,z)=>({x,z})},WebSocket:{OPEN:1},transition:false,panelKind:'',lastInput:{x:0,z:0},jumpQueued:false,$:id=>id==='world'?world:result,setInterval:fn=>timer=fn,clearInputs(){keys.clear();context.jumpQueued=false;},queueJump(){context.jumpQueued=true;}};
  vm.runInNewContext(production,context);
  return {model,keys,sent,press:(code,key,repeat=false)=>handlers.keydown({code,key,repeat,preventDefault(){}}),release:(code,key)=>handlers.keyup({code,key}),tick(ack=true){now+=50;timer();if(ack){const input=sent.at(-1);if(input)model.reconcile({...model.position},input.seq,model.flight);}},context};
}
test('one press keeps running for ten seconds without keyboard repeats; release stops',()=>{
  for(const [code,key,x,z] of [['KeyW','w',0,-1],['KeyS','s',0,1],['KeyA','a',-1,0],['KeyD','d',1,0]]){
    const h=harness();h.press(code,key);for(let tick=0;tick<200;tick++)h.tick();
    assert.equal(h.sent.length,200);assert.ok(h.sent.every(m=>m.move.x===x&&m.move.z===z));
    assert.ok(Math.abs(h.model.position.x-x*60)<1e-8&&Math.abs(h.model.position.z-z*60)<1e-8);
    h.release(code,key);const stopped={...h.model.position};for(let tick=0;tick<20;tick++)h.tick();assert.deepEqual(h.model.position,stopped);
  }
});
test('acknowledgment delay never loses the held direction and movement resumes after feedback',()=>{
  const h=harness();h.press('KeyW','w');for(let tick=0;tick<25;tick++)h.tick(false);
  assert.ok(h.keys.has('w'));assert.equal(h.sent.length,8,'bounded prediction stops accepting ahead of server feedback');
  h.model.reconcile({x:0,z:-3},h.sent.at(-1).seq,{height:0,velocity:0});h.tick();
  assert.equal(h.sent.at(-1).move.z,-1);assert.ok(h.model.position.z<-3);
});
test('jump while running preserves horizontal direction and Space repeats queue only one jump',()=>{
  const h=harness();h.press('KeyW','w');h.tick();h.press('Space',' ');h.tick();for(let tick=0;tick<30;tick++){h.press('Space',' ',true);h.tick();}
  assert.equal(h.sent.filter(m=>m.jump).length,1);assert.ok(h.sent.every(m=>m.move.z===-1));
});

test('release reaches the server during a prediction stall without growing the replay queue',()=>{
 const h=harness();h.press('KeyW','w');for(let i=0;i<20;i++)h.tick(false);assert.equal(h.model.pending.length,8);
 h.release('KeyW','w');for(let i=0;i<30;i++)h.tick(false);
 assert.ok(h.sent.slice(8).every(m=>m.move.x===0&&m.move.z===0));assert.equal(h.model.pending.length,8);
});
