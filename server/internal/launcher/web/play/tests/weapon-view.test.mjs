import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
import {CharacterLibrary} from '../characters.js';
import {WeaponModels} from '../weapon-view.js';
import {gripPoints} from '../weapon-pose.js';
const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url))),world=JSON.parse(await readFile(new URL('../../../../../../content/world.json',import.meta.url))),training=world.zones[0].training;
const bytes=await readFile(new URL('../assets/characters/operators/warden.glb',import.meta.url)),loader=new GLTFLoader();loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');

test('seven data-authored weapon views have compatible visible parts and cache resources',()=>{
 const models=new WeaponModels(hub.weapon_profiles,training.attachments);
 assert.equal(new Set(training.weapons.map(w=>w.class)).size,7);
 for(const w of training.weapons){const model=models.create(w.class,{weapon:w.id,optic:'scope8',muzzle:'suppressor'});assert.equal(!!model.getObjectByName('scope8'),w.class==='sniper');assert.equal(!!model.getObjectByName('suppressor'),w.class!=='pistol');assert.ok(model.children[0].geometry.attributes.position.count>50);}
 const count=models.resources.length;models.create('sniper',{weapon:'sr7',optic:'scope8',muzzle:'suppressor'});assert.equal(models.resources.length,count);models.dispose();
});

test('Warden animated palms contact both rifle grips and pistol IK preserves compact spacing',async()=>{
 const library=new CharacterLibrary({operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});library.weaponGrips=hub.weapon_grips;library.asset=async()=>asset;
 const rig=library.create({});await new Promise(resolve=>setTimeout(resolve,0));
 for(const [state,speed] of [[{},0],[{},2],[{},3.4],[{},6],[{sprint:true},7.2],[{sprint:true,mode:'tactical'},8.7],[{aim:true},0],[{crouch:true},1.8],[{slide:true},5],[{dodge:true},5]]){
  rig.operatorState={...state,weaponClass:'rifle'};rig.speed=speed;
  for(let i=0;i<20;i++)rig.update(.05,speed,0,5000+i*50);
  const palms=gripPoints(rig),socket=rig.weaponSocket(hub.weapon_grips.rifle,'rifle');
  const point=key=>new THREE.Vector3(...hub.weapon_grips.rifle[key]).multiplyScalar(socket.scale).applyQuaternion(socket.quaternion).add(socket.position);
  assert.ok(point('right').distanceTo(palms.right)<.001,'right palm');assert.ok(point('left').distanceTo(palms.left)<.05,'support palm '+JSON.stringify(state));
 }
 rig.operatorState={aim:true,weaponClass:'pistol'};rig.speed=0;for(let i=0;i<20;i++)rig.update(.05,0,0,9000+i*50);
 const palms=gripPoints(rig);assert.ok(Math.abs(palms.right.distanceTo(palms.left)-.07)<.005);
 library.dispose();
});


test('firing recoil tracks cannot twist the rigid aimed weapon socket',async()=>{
 const library=new CharacterLibrary({operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});library.weaponGrips=hub.weapon_grips;library.weaponHolds=hub.weapon_holds;library.asset=async()=>asset;
 const rig=library.create({});await new Promise(resolve=>setTimeout(resolve,0));rig.operatorState={aim:true,fire:true,pitch:.2,weaponClass:'rifle'};
 let previous;for(let i=0;i<30;i++){rig.update(.05,4.8,0,1000+i*50);const socket=rig.weaponSocket(hub.weapon_grips.rifle,'rifle');if(previous)assert.ok(previous.angleTo(socket.quaternion)<1e-6,'fire changed gun angle');previous=socket.quaternion.clone();assert.equal(socket.scale,1);const palms=gripPoints(rig),right=new THREE.Vector3(...hub.weapon_grips.rifle.right).applyQuaternion(socket.quaternion).add(socket.position);assert.ok(right.distanceTo(palms.right)<.01,'hand lost rigid grip');}library.dispose();
});

test('moving fire keeps licensed legs cycling below the stabilized weapon frame',async()=>{
 const library=new CharacterLibrary({operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});library.weaponGrips=hub.weapon_grips;library.weaponHolds=hub.weapon_holds;library.asset=async()=>asset;const rig=library.create({});await new Promise(resolve=>setTimeout(resolve,0));rig.operatorState={fire:true,move:{x:0,z:-1},weaponClass:'rifle'};
 const object=rig.loaded[0],legs=[];object.traverse(b=>{if(b.isBone&&(hub.operator_profile.lower_body||[]).some(prefix=>b.name.includes(prefix.replace(/[.:]/g,''))))legs.push(b);});assert.ok(legs.length>2);
 let previous,changed=false;for(let i=0;i<24;i++){rig.update(.05,4.8,0,3000+i*50);const pose=legs.map(b=>b.quaternion.clone());if(previous&&pose.some((q,j)=>q.angleTo(previous[j])>.025))changed=true;previous=pose;}
 assert.ok(changed,'fire animation froze the legs');library.dispose();
});
