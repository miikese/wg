import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {CollisionGrid,collisionFor,validateCollisionZone} from '../collision.js';
import {WorldModel,advance} from '../model.js';
import {City} from '../city.js';
import {Renderer} from '../render.js';
import {zone as resolvedZone} from './room-fixture.mjs';

const fixture=JSON.parse(await readFile(new URL('../../../../../../content/tests/collision_cases.json',import.meta.url),'utf8'));
const world=JSON.parse(await readFile(new URL('../../../../../../content/world.json',import.meta.url),'utf8'));
world.zones[0]=resolvedZone;
test('shared fixture covers at least 30 collision cases',()=>assert.ok(fixture.cases.length>=30));
test('hub collider authoring keeps roads, spawn, doors and interactions clear',()=>{
  assert.equal(validateCollisionZone(world.zones[0]),true);
  for(const mutate of [z=>z.colliders[0].position={...z.spawn},z=>z.colliders[0].position={x:0,z:-42},z=>z.colliders[0].position={...z.clothing_stores[0].position},z=>z.colliders[0].gap.width=.6,z=>z.colliders[0].yaw=Infinity,z=>z.colliders[1].id=z.colliders[0].id,z=>z.colliders[0].kind='tree']){
    const zone=structuredClone(world.zones[0]);mutate(zone);assert.throws(()=>validateCollisionZone(zone));
  }
});
for(const tc of fixture.cases)test('Go/JS fixture: '+tc.name,()=>{
  const g=new CollisionGrid(tc.colliders,tc.player_radius,tc.cell_size);let p=tc.start;
  assert.ok(g.clear(p),'start outside solids');
  for(let i=0;i<tc.steps;i++){const before=p;p=g.move(p,tc.move,tc.speed*.05,tc.bounds);assert.ok(g.clear(p),`step ${i} penetrated`);assert.ok(Math.hypot(p.x-before.x,p.z-before.z)<=tc.speed*.05+fixture.tolerance,'speed cap');}
  assert.ok(Math.hypot(p.x-tc.expected.x,p.z-tc.expected.z)<=fixture.tolerance,`got ${JSON.stringify(p)}, expected ${JSON.stringify(tc.expected)}`);
});
test('prediction replay stays against the wall through acknowledgments and idle deltas',()=>{
  let now=1000;const zone={id:'hub',speed:6,bounds:{min:{x:-20,z:-20},max:{x:20,z:20}},colliders:[{id:'wall',kind:'building',shape:'box',position:{x:2,z:0},size:{x:1,z:30},height:3,color:'64788c'}]};
  const model=new WorldModel({world:{zones:[zone]}},()=>now);model.snapshot({zone_id:'hub',self_id:'self',tick:0,last_seq:0,entities:[{id:'self',position:{x:0,z:0}}]});
  let server={x:0,z:0};const g=collisionFor(zone);
  for(let tick=1;tick<=40;tick++){
    now+=50;const input=model.input({x:1,z:1});server=advance(server,input.move,zone,g);
    if(tick%4===0){model.delta({zone_id:'hub',tick,last_seq:input.seq,self_position:{...server}});assert.ok(Math.hypot(model.position.x-server.x,model.position.z-server.z)<1e-6);}
    assert.ok(g.clear(model.position));
  }
  assert.ok(model.position.x<=1.100001);assert.ok(model.position.z>4);
});
test('city renders authoritative objects and wireframes preserve doorway gaps',()=>{
  const zone=world.zones[0],city=new City({board:{x:5,z:-4}},zone,null);assert.equal(city.colliderObjects,zone.colliders);assert.ok(city.stats().drawCalls<10);assert.ok(city.stats().triangles<50000);
  const renderer={model:{zone},root:city.root,showColliders:true};Renderer.prototype.rebuildColliderDebug.call(renderer);assert.equal(renderer.colliderWire.visible,true);assert.ok(renderer.colliderGeometry.attributes.position.count>100);Renderer.prototype.setColliderDebug.call(renderer,false);assert.equal(renderer.colliderWire.visible,false);
  renderer.colliderGeometry.dispose();renderer.colliderMaterial.dispose();city.dispose();
});
