import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {advanceMovement,movementState} from '../tactical.js';
import {WorldModel} from '../model.js';
const fixture=JSON.parse(await readFile(new URL('../../../../../../client/tests/fixtures/tactical.json',import.meta.url)));
for(const c of fixture.cases)test('shared tactical trajectory: '+c.name,()=>{
 let state=movementState(fixture.config),input={move:{x:0,z:0},request:{stance:'run'},grounded:true,lease:true},position={x:0,z:0};
 for(let tick=0;tick<c.ticks;tick++){
  Object.assign(input,c.changes[tick]||{});state=advanceMovement(state,input.move,input.request,6,fixture.config,input.grounded,input.lease);
  position={x:position.x+state.velocity.x*.05,z:position.z+state.velocity.z*.05};
  const want=c.samples.find(s=>s.tick===tick);if(want){assert.equal(state.mode,want.state.mode);for(const key of ['stamina','remaining','dodge_cooldown','slide_cooldown'])assert.ok(Math.abs(state[key]-want.state[key])<1e-7,key);for(const key of ['x','z']){assert.ok(Math.abs(position[key]-want.position[key])<1e-7);assert.ok(Math.abs(state.velocity[key]-want.state.velocity[key])<1e-7);}assert.equal(state.exhausted,want.state.exhausted);}
 }
});
// Stance and local move direction are part of the pose, so they must be read
// off the same delayed ring as position. A remote body that goes prone must
// not show the prone pose a tenth of a second before it slides into place.
test('remote stance and velocity ride the same delayed ring as position',()=>{
  let now=1000;
  const model=new WorldModel({world:{zones:[{id:'hub',speed:6,bounds:{min:{x:-20,z:-20},max:{x:20,z:20}}}]}},()=>now);
  model.snapshot({zone_id:'hub',self_id:'me',tick:0,last_seq:0,entities:[]});
  model.sample({id:'remote',position:{x:0,z:0},yaw:0,movement:{mode:'idle',velocity:{x:0,z:0}}});
  now=1100;
  model.sample({id:'remote',position:{x:1,z:0},yaw:0,movement:{mode:'prone',velocity:{x:4,z:0}}});
  const entity=model.entities.get('remote');
  // 100 ms behind: the newest packet already says prone, the time base does not.
  assert.equal(model.renderMovement(entity).mode,'idle');
  now=1110;
  assert.equal(model.renderMovement(entity).mode,'idle');
  // Halfway between the samples the discrete fields flip at t=.5, exactly like
  // _blend_leg_state, while the velocity blends continuously.
  now=1150;
  const mid=model.renderMovement(entity);
  assert.equal(mid.mode,'prone');
  assert.ok(Math.abs(mid.velocity.x-2)<1e-9,`velocity ${mid.velocity.x}`);
  now=1140;
  assert.equal(model.renderMovement(entity).mode,'idle');
  assert.ok(Math.abs(model.renderMovement(entity).velocity.x-1.6)<1e-9);
  // Past the ring the newest sample wins, and a packet without leg fields falls
  // back to whatever the entity still carries.
  now=1250;
  assert.equal(model.renderMovement(entity).mode,'prone');
  assert.equal(model.renderMovement(entity).velocity.x,4);
  assert.equal(model.renderMovement({id:'none'}),null);
  assert.deepEqual(model.renderMovement({id:'none',movement:{mode:'crouch'}}),{mode:'crouch'});
});

test('prediction reconciles tactical state, clips a dodge at a thin wall and preserves a stalled release',()=>{
 const zone={id:'hub',speed:6,movement:fixture.config,spawn:{x:0,z:0},bounds:{min:{x:-20,z:-20},max:{x:20,z:20}},colliders:[{shape:'box',position:{x:.6,z:0},size:{x:.02,z:8}}]};
 const model=new WorldModel({world:{zones:[zone]}});model.snapshot({zone_id:'hub',self_id:'me',tick:0,last_seq:0,entities:[{id:'me',position:{x:0,z:0},movement:movementState(fixture.config)}]});
 const input=model.input({x:0,z:0},false,{stance:'run',dodge:{x:1,z:0}});assert.equal(input.movement.dodge.x,1);assert.ok(model.position.x<=.19+1e-8);assert.equal(model.movement.mode,'dodge');
 const state={...model.movement};model.reconcile(model.position,input.seq,{height:0,velocity:0},state);assert.equal(model.pending.length,0);assert.equal(model.movement.mode,'dodge');
 model.pending=Array(8).fill(input);assert.ok(model.input({x:0,z:0}));assert.equal(model.pending.length,8);
});
