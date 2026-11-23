import test from 'node:test';
import assert from 'node:assert/strict';
import {InputCadence} from '../input-cadence.js';
import {WorldModel} from '../model.js';
import {LowQualityBudget} from '../quality-budget.js';

test('60 Hz controls keep movement near 20 Hz and do not burst after a stall',()=>{
  const cadence=new InputCadence(),sent=[];
  for(let frame=0;frame<60;frame++){const now=frame*1000/60;if(cadence.ready(now))sent.push(now);}
  assert.equal(sent.length,20);
  const next=new InputCadence();assert.equal(next.ready(0),true);
  assert.equal(next.ready(500),true);
  for(let now=500;now<549;now++)assert.equal(next.ready(now),false);
  assert.equal(next.ready(550),true);
});

function modelWith(colliders=[]){
  let now=1000;
  const model=new WorldModel({world:{zones:[{id:'hub',speed:6,player_radius:.4,bounds:{min:{x:-10,z:-10},max:{x:10,z:10}},colliders}]}},()=>now);
  model.snapshot({zone_id:'hub',self_id:'self',tick:0,last_seq:0,entities:[{id:'self',position:{x:0,z:0}}]});
  model.movement.velocity={x:6,z:0};
  return {model,at:time=>{now=time;return model.renderPosition({id:'self'});}};
}

test('local rendering fills the 50 ms gap without changing gameplay or advancing on stale feedback',()=>{
  const {model,at}=modelWith(),state=structuredClone({position:model.position,movement:model.movement,seq:model.seq,pending:model.pending});
  assert.equal(at(1000).x,0);assert.ok(Math.abs(at(1025).x-.15)<1e-8);
  assert.ok(Math.abs(at(1050).x-.3)<1e-8);assert.deepEqual(at(9000),at(1050));
  assert.deepEqual({position:model.position,movement:model.movement,seq:model.seq,pending:model.pending},state);
  model.entities.get('self').health={dead:true};assert.deepEqual(at(1100),model.position);
});

test('visual motion cannot cross thin walls or move an airborne/hanging player',()=>{
  const {model,at}=modelWith([{shape:'box',position:{x:.5,z:0},size:{x:.02,z:4},height:2,yaw:0}]);
  assert.ok(at(1050).x<=.090001);
  model.flight.height=1;assert.deepEqual(at(1050),model.position);
  model.flight.height=0;model.movement.ledge={id:'ledge'};assert.deepEqual(at(1050),model.position);
});

test('60 FPS quality adapts under load and recovers only after sustained performance',()=>{
  const budget=new LowQualityBudget();assert.equal(budget.sample(45,2000,60),.9);
  const low=budget.ratio;assert.equal(budget.sample(60,4000,60),low);
  assert.ok(budget.sample(60,14000,60)>low);
});

test('small snapshot corrections stay visually continuous while large corrections apply immediately',()=>{
  const {model,at}=modelWith();const before=at(1025);
  model.reconcile({x:0,z:0},0,{height:0,velocity:0},{mode:'run',velocity:{x:6,z:0}});
  assert.deepEqual(at(1025),before);
  assert.ok(at(1050).x>before.x);
  model.reconcile({x:5,z:0},0,{height:0,velocity:0},{mode:'idle',velocity:{x:0,z:0}});
  assert.deepEqual(at(1050),{x:5,z:0});
});
