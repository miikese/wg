import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
import {CharacterLibrary} from '../characters.js';
const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url)));
test('real operator feet solve to support height and release their plants when airborne',async()=>{
  const bytes=await readFile(new URL('../assets/characters/'+hub.operator+'.glb',import.meta.url));
  const loader=new GLTFLoader();loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
  const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
  const library=new CharacterLibrary({loadAssets:false,operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});library.asset=async()=>asset;library.footIK=hub.foot_ik;library.groundSampler=()=>0;
  const rig=library.create({},[],'operator');await new Promise(resolve=>setTimeout(resolve,0));rig.operatorState={mode:'idle'};
  for(let i=0;i<12;i++)rig.update(.05,0,0,1000+i*50,null,{height:0,velocity:0});
  for(const side of ['left','right']){const foot=rig.loaded[0].getObjectByName(hub.foot_ik.legs[side][2].replace(/[.:]/g,''));assert.ok(Math.abs(foot.getWorldPosition(new THREE.Vector3()).y-hub.foot_ik.sole_height)<.035,side+' support');assert.ok(rig.footPlants.has(side));}
  rig.update(.05,0,0,2000,null,{height:.5,velocity:1});assert.equal(rig.footPlants.size,0);library.dispose();
});

// The shipped leg chain hangs the foot off an ankle bone under the skeleton root
// with the toe as a sibling, so moving only the foot shears it away from its toe
// and leaves the shin pointing at an ankle that never moved.
test('the ankle and toe travel with the foot so the shin still meets the ankle',async()=>{
  const bytes=await readFile(new URL('../assets/characters/'+hub.operator+'.glb',import.meta.url));
  const loader=new GLTFLoader();loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
  const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
  const library=new CharacterLibrary({loadAssets:false,operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});library.asset=async()=>asset;library.footIK=hub.foot_ik;library.groundSampler=()=>0;
  const rig=library.create({},[],'operator');await new Promise(resolve=>setTimeout(resolve,0));rig.operatorState={mode:'idle'};
  for(let i=0;i<6;i++)rig.update(.05,0,0,1000+i*50,null,{height:0,velocity:0});
  const object=rig.loaded[0],clean=name=>name.replace(/[.:]/g,'');
  const read=()=>Object.fromEntries(Object.entries({foot:hub.foot_ik.legs.left[2],ankle:'ankle.L',toe:'toe.L',shin:hub.foot_ik.legs.left[1]}).map(([key,name])=>[key,object.getObjectByName(clean(name)).getWorldPosition(new THREE.Vector3())]));
  const before=read();
  library.groundSampler=()=>.15;
  for(let i=0;i<6;i++)rig.update(.05,0,0,2000+i*50,null,{height:0,velocity:0});
  const after=read(),tolerance=.01;
  const delta=new THREE.Vector3(0,.15+hub.foot_ik.sole_height-before.foot.y,0);
  const moved=key=>after[key].clone().sub(before[key]);
  assert.ok(moved('foot').distanceTo(delta)<tolerance,'foot must reach the support target, moved '+moved('foot').toArray());
  assert.ok(moved('ankle').distanceTo(delta)<tolerance,'ankle must travel with the foot, moved '+moved('ankle').toArray());
  assert.ok(moved('toe').distanceTo(delta)<tolerance,'toe must stay attached to the foot, moved '+moved('toe').toArray());
  assert.ok(Math.abs(after.shin.distanceTo(after.ankle)-before.shin.distanceTo(before.ankle))<tolerance,'shin must still meet the ankle');
  library.dispose();
});
