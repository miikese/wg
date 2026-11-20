import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {WorldModel, advance, clockAt, objectiveGraph, direction, cameraDirection, facing, lerpYaw} from '../web/play/model.js';
import {Renderer} from '../web/play/render.js';

const world=JSON.parse(await readFile(new URL('../../../../content/world.json',import.meta.url)));
const mission=JSON.parse(await readFile(new URL('../../../../content/missions/first_delivery.json',import.meta.url)));
const operation=JSON.parse(await readFile(new URL('../../../../content/missions/operation_blackout.json',import.meta.url)));
const content={world,missions:[mission]};
const entity=(id,x=0,appearance={})=>({id,name:id,position:{x,z:0},appearance_version:1,appearance});
const snapshot=(entities,zone='hub',seq=0)=>({zone_id:zone,self_id:'self',tick:10,last_seq:seq,entities});

test('diagonal prediction respects configured speed and bounds',()=>{
  assert.equal(Math.hypot(...Object.values(direction(1,1))),1);
  const zone={speed:6,bounds:{min:{x:-1,z:-1},max:{x:1,z:1}}};
  const moved=advance({x:0,z:0},{x:1,z:1},zone);assert.ok(Math.abs(Math.hypot(moved.x,moved.z)-.3)<1e-10);
  assert.deepEqual(advance({x:1,z:1},{x:1,z:1},zone),{x:1,z:1});
});
test('camera-relative movement preserves direction, diagonal speed and stop',()=>{
  for(const yaw of [0,Math.PI/2,-Math.PI/2,Math.PI,7]){
    const forward=cameraDirection(0,-1,yaw);
    assert.ok(Math.abs(forward.x+Math.sin(yaw))<1e-10);
    assert.ok(Math.abs(forward.z+Math.cos(yaw))<1e-10);
    assert.ok(Math.abs(Math.hypot(...Object.values(cameraDirection(1,-1,yaw)))-1)<1e-10);
    assert.equal(Math.hypot(...Object.values(cameraDirection(0,0,yaw))),0);
  }
});
test('wardrobe colours remain coloured with both CSS HSL syntaxes',()=>{
  const renderer={materials:new Map()};
  const modern=Renderer.prototype.material.call(renderer,'hsl(120 52% 62%)');
  const legacy=Renderer.prototype.material.call(renderer,'hsl(120,52%,62%)');
  assert.equal(modern,legacy);assert.ok(modern.color.g>modern.color.r);
  const glow=Renderer.prototype.material.call(renderer,'hsl(120 52% 62%)',true);
  assert.ok(glow.emissive.g>glow.emissive.r);
  for(const material of renderer.materials.values())material.dispose();
});
test('acknowledgments correct prediction and stalled feedback bounds pending input',()=>{
  let at=1000;const model=new WorldModel(content,()=>at);model.snapshot(snapshot([entity('self')]));
  const first=model.input({x:1,z:0});model.input({x:1,z:0});assert.equal(first.seq,1);
  model.delta({zone_id:'hub',tick:14,last_seq:1,updated:[entity('self',.2)]});assert.ok(Math.abs(model.position.x-.5)<1e-10);assert.equal(model.pending.length,1);
  for(let i=0;i<20;i++)model.input({x:1,z:0});assert.equal(model.pending.length,8);assert.deepEqual(model.input({x:0,z:0}).move,{x:0,z:0});assert.equal(model.pending.length,8);
  at+=1200;assert.equal(model.input({x:1,z:0}),null);
});
test('interpolates remote players, freezes stale samples, retains and clears appearances',()=>{
  let at=1000;const model=new WorldModel(content,()=>at);model.snapshot(snapshot([entity('self'),entity('other',0,{head:'cap'})]));
  at=1200;model.delta({zone_id:'hub',tick:14,last_seq:0,updated:[{id:'other',name:'other',position:{x:2,z:0},appearance_version:1}]});
  at=1200;assert.equal(model.renderPosition(model.entities.get('other')).x,1);assert.deepEqual(model.entities.get('other').appearance,{head:'cap'});
  at=1600;assert.equal(model.renderPosition(model.entities.get('other')).x,2);
  model.delta({zone_id:'hub',tick:18,last_seq:0,updated:[{...entity('other',2),appearance_version:2,appearance:{}}]});assert.deepEqual(model.entities.get('other').appearance,{});
  model.delta({zone_id:'hub',tick:19,last_seq:0,updated:[entity('other',2,{head:'stale'})]});assert.deepEqual(model.entities.get('other').appearance,{});
  model.delta({zone_id:'hub',tick:20,last_seq:0,removed:['other']});assert.equal(model.entities.has('other'),false);
});
test('house transfer discards old entities and pending direction but continues server sequence',()=>{
  const model=new WorldModel(content,()=>1000);model.snapshot(snapshot([entity('self'),entity('other')]));for(let i=0;i<8;i++)model.input({x:1,z:0});
  const house={layout:{min:{x:-8,z:-8},max:{x:8,z:8},speed:4}};
  model.snapshot(snapshot([entity('self')],'house:owned',7),house);assert.equal(model.entities.size,1);assert.equal(model.pending.length,0);assert.equal(model.input({x:0,z:1}).seq,9);assert.equal(model.zone.speed,4);
  model.delta({zone_id:'hub',tick:30,last_seq:8,added:[entity('stranger')]});assert.equal(model.entities.has('stranger'),false);
});
test('100ms yaw interpolation takes the shortest arc and freezes stale facing',()=>{
  let at=1000;const model=new WorldModel(content,()=>at);
  model.snapshot(snapshot([{...entity('self'),yaw:0},{...entity('other'),yaw:Math.PI-.1}]));
  at=1200;model.delta({zone_id:'hub',tick:14,last_seq:0,updated:[{...entity('other',2),yaw:-Math.PI+.1}]});
  assert.ok(Math.abs(model.renderYaw(model.entities.get('other'))-Math.PI)<1e-10);
  assert.equal(model.renderPosition(model.entities.get('other')).x,1);
  at=1600;assert.equal(model.renderYaw(model.entities.get('other')),-Math.PI+.1);
  model.input({x:1,z:0});assert.equal(model.renderYaw(model.entities.get('self')),-Math.PI/2);
  model.delta({zone_id:'hub',tick:18,last_seq:1,updated:[{...entity('self'),yaw:.75}]});
  assert.equal(model.renderYaw(model.entities.get('self')),.75);
  assert.equal(facing({x:0,z:0},.75),.75);
  assert.ok(Math.abs(lerpYaw(Math.PI-.1,-Math.PI+.1,.5)-Math.PI)<1e-10);
});
test('solo mission facing uses authoritative positions and clears departed participants',()=>{
  let at=1000;const model=new WorldModel(content,()=>at);model.selfID='self';
  const state={run_id:'run',mission_id:mission.id,lifecycle:'running',last_seq:0,position:{x:0,z:0},zone:mission.zone,objectives:[{id:'collect',state:'available'}]};
  model.missionState(state,mission);at=1200;model.missionState({...state,position:{x:1,z:0}},mission);
  assert.equal(model.renderYaw(model.entities.get('self')),-Math.PI/2);
  model.missionState({...state,participants:[{character_id:'npc',role:'support',npc:true,position:{x:0,z:0}}]},mission);
  assert.ok(model.entities.has('npc'));model.missionState(state,mission);assert.equal(model.entities.has('npc'),false);
});
test('mission reconnect resolves compact group geometry and resumes acknowledged sequence',()=>{
  const model=new WorldModel(content,()=>1000);model.selfID='self';
  model.missionState({run_id:'run',mission_id:mission.id,lifecycle:'running',last_seq:42,position:{x:1,z:0},zone:mission.zone,objectives:[{id:'collect',state:'available'}]},mission);
  assert.equal(model.mission.objectives[0].title,'Collect the parcel');assert.equal(model.input({x:1,z:0}).seq,43);
  model.missionState({...model.mission,lifecycle:'success',last_seq:43,objectives:[{id:'collect',state:'complete'}]},mission);assert.equal(model.pending.length,0);assert.equal(model.input({x:1,z:0}),null);
  model.disconnect();assert.equal(model.seq,0);assert.equal(model.entities.size,0);
  assert.equal(objectiveGraph({objectives:[{id:'collect',state:'contributed'}]},mission)[0].kind,'interact');
  model.missionState({run_id:'group',mission_id:operation.id,lifecycle:'running',last_seq:18,position:{x:0,z:0},zone:operation.zone,role:'hacker',objectives:[{id:'power_1',state:'available',required:2,contributors:1}],group:{stage:'power'}},operation);
  assert.equal(model.mission.objectives[0].title,'Hold district 1');assert.equal(model.mission.objectives[0].kind,'hold');assert.deepEqual(model.mission.objectives[0].position,{x:-6,z:-6});assert.equal(model.mission.objectives[0].required,2);assert.equal(model.input({x:1,z:0}).seq,19);
});
test('server clock interpolates all phases and wraps day without local wall time',()=>{
  const sample={day:7,fraction:.24,day_length_ms:20000};
  assert.equal(clockAt(sample,0,300,world.clock).phase,'dawn');assert.equal(clockAt(sample,0,2000,world.clock).phase,'day');assert.equal(clockAt(sample,0,10300,world.clock).phase,'dusk');assert.equal(clockAt(sample,0,12000,world.clock).phase,'night');
  const wrapped=clockAt(sample,0,16000,world.clock);assert.equal(wrapped.day,8);assert.ok(Math.abs(wrapped.fraction-.04)<1e-10);
});
