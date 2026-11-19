import test from 'node:test';
import assert from 'node:assert/strict';
import {WorldModel} from '../model.js';
import {zone} from './room-fixture.mjs';
import {furnitureTargets,furnitureView,furnitureCameraYaw} from '../furniture-layout.js';
import {constrainCamera,containsBuilding} from '../building-layout.js';
import * as THREE from '../vendor/three.module.js';
import {CharacterLibrary} from '../characters.js';
import {planWalk} from './building-navigation.mjs';

test('shared poses clear on standing, legacy updates, reconnect and mission entry',()=>{
 const model=new WorldModel({world:{zones:[zone],clock:{}}},()=>1000);
 const entity={id:'self',name:'Self',position:zone.spawn,pose:{kind:'sit',target_id:'seat'}};
 const snapshot={zone_id:'hub',self_id:'self',tick:1,last_seq:0,entities:[entity]};
 model.snapshot(snapshot);assert.equal(model.entities.get('self').pose.kind,'sit');
 model.delta({zone_id:'hub',tick:2,last_seq:0,updated:[{...entity,pose:null}]});assert.equal(model.entities.get('self').pose,null);
 model.sample(entity);model.sample({...entity,pose:undefined});assert.equal(model.entities.get('self').pose,null);
 model.snapshot(snapshot);
 model.missionState({run_id:'run',position:zone.spawn,last_seq:0,zone,objectives:[],participants:[{character_id:'self',position:zone.spawn,role:'solo'}],lifecycle:'lobby'});
 assert.equal(model.entities.get('self').pose,null);
 model.disconnect();model.snapshot({...snapshot,entities:[{...entity,pose:null}]});assert.equal(model.entities.get('self').pose,null);
});

test('seated camera aims above sofa backs and stays inside rooms through a full orbit',()=>{
 for(const seat of furnitureTargets(zone).filter(t=>t.kind==='seat')){
  const focus=furnitureView(seat.position,seat.yaw,seat),room=zone.buildings.find(b=>b.id===seat.building_id);
  assert.ok(focus.y>1.4);
  for(let yaw=0;yaw<Math.PI*2;yaw+=Math.PI/8){
   const safe=constrainCamera(zone,seat.position,focus,{x:focus.x+Math.sin(yaw)*5,y:focus.y+1.2,z:focus.z+Math.cos(yaw)*5});
   assert.ok(containsBuilding(room,safe,room.wall_thickness));assert.ok(safe.y<room.height);assert.ok(Math.hypot(safe.x-focus.x,safe.y-focus.y,safe.z-focus.z)>.2);
  }
 }
});

test('full skins with a sit clip use cushion offsets; missing sit clips fall back and standing restores',async()=>{
 for(const hasSit of [true,false]){
  const library=new CharacterLibrary(),scene=new THREE.Group();scene.add(new THREE.Mesh(new THREE.BoxGeometry(1,2,1),new THREE.MeshBasicMaterial()));
  library.asset=async()=>({scene,animations:(hasSit?['idle','walk','run','sit']:['idle','walk','run']).map(name=>new THREE.AnimationClip(name,1,[]))});
  const rig=library.create({full_skin:'fixture/sitting'});await new Promise(r=>setTimeout(r,0));const entry=rig.actions[0];
  rig.update(.05,0,0,1000,{kind:'sit',seatHeight:.7,backOffset:.875});
  assert.equal(entry.object.visible,hasSit);assert.equal(rig.body.visible,!hasSit);assert.equal(entry.object.position.z,.875);
  rig.update(.05,0,0,2000);assert.equal(entry.object.visible,true);assert.equal(rig.body.visible,false);assert.deepEqual(entry.object.position,entry.bindPosition);library.dispose();
 }
});

test('sitting initially chooses a roomy view when the wall crowds the camera',()=>{
 for(const seat of furnitureTargets(zone).filter(t=>t.kind==='seat')){
  const yaw=furnitureCameraYaw(zone,seat.position,seat,seat.yaw,5,Math.atan2(1.2,5)),focus=furnitureView(seat.position,seat.yaw,seat);
  const safe=constrainCamera(zone,seat.position,focus,{x:focus.x+Math.sin(yaw)*5,y:focus.y+1.2,z:focus.z+Math.cos(yaw)*5});
  assert.ok(Math.hypot(safe.x-focus.x,safe.y-focus.y,safe.z-focus.z)>=2.4);
  assert.equal(furnitureCameraYaw(zone,seat.position,seat,yaw,5,Math.atan2(1.2,5)),yaw);
 }
});

test('live navigation can leave an authoritative wall contact despite its extra planning margin',()=>{
 const fixture={...zone,bounds:{min:{x:-10,z:-10},max:{x:10,z:10}},colliders:[{id:'box',kind:'crate',shape:'box',position:{x:0,z:0},size:{x:2,z:2},height:1,color:'ffffff'}]};
 const start={x:1.4,z:0},goal={x:3,z:0},path=planWalk(fixture,start,goal);
 assert.deepEqual(path[0],start);assert.deepEqual(path.at(-1),goal);assert.ok(path.every(p=>p.x>=1.4));
});
