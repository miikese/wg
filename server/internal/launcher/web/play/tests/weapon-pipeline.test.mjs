import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {createHash} from 'node:crypto';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
import {WeaponModels, weaponAssetPath} from '../weapon-view.js';

const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url))),world=JSON.parse(await readFile(new URL('../../../../../../content/world.json',import.meta.url))),training=world.zones[0].training;
const loader=new GLTFLoader();loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
const sockets=['muzzle_socket','ejection_port','optic_socket','right_grip','left_grip','magazine','underbarrel'];

test('imported AR-4 test candidate is registered as unapproved LODs behind the shipped fallback',()=>{
 const definition=hub.weapon_models.ar4,weapon=training.weapons.find(w=>w.id==='ar4');
 assert.equal(Object.keys(hub.weapon_models).length,13);
 assert.equal(weapon.asset,'ar4');
 assert.equal(definition.approved,false);
 assert.equal(definition.browser_model,'weapons/ar4.glb');
 assert.equal(definition.native_model,'res://assets/weapons/ar4.glb');
 assert.equal(definition.triangles,13526);
 assert.equal(definition.source_license,'CC0-1.0');
 assert.equal(definition.candidate_license,'CC0-1.0');
 assert.equal(definition.fallback.browser_model,'weapons/ar4.glb');
 assert.equal(definition.lods.length,3);
 assert.deepEqual(definition.lods.map(lod=>lod.level),[0,1,2]);
 for(const lod of definition.lods){
  assert.equal(lod.browser_model,`weapons/ar4_lod${lod.level}.glb`);
  assert.equal(lod.native_model,`res://assets/weapons/ar4_lod${lod.level}.glb`);
 }
 assert.ok(definition.lods[0].triangles>=12000&&definition.lods[0].triangles<=18000);
 assert.ok(definition.lods[1].triangles<definition.lods[0].triangles);
 assert.ok(definition.lods[2].triangles>0&&definition.lods[2].triangles<=3000);
});

test('imported LOD GLBs share native bytes and carry one textured material with all seven sockets',async()=>{
 const definition=hub.weapon_models.ar4,hashes=new Set();
 for(const lod of definition.lods){
  const bytes=await readFile(new URL('../assets/'+lod.browser_model,import.meta.url));
  const native=await readFile(new URL('../../../../../../client/assets/weapons/'+lod.browser_model.replace(/^weapons\//,''),import.meta.url));
  assert.deepEqual(bytes,native);
  hashes.add(createHash('sha256').update(bytes).digest('hex'));
  const model=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
  const materials=new Set();let triangles=0;
  model.scene.traverse(o=>{
   if(!o.isMesh)return;
   triangles+=(o.geometry.index?.count||o.geometry.attributes.position.count)/3;
   assert.ok(o.material.isMeshStandardMaterial);
   assert.ok(o.material.map);
   materials.add(o.material);
  });
  assert.equal(triangles,lod.triangles);
  assert.equal(materials.size,1);
  for(const name of sockets)assert.ok(model.scene.getObjectByName(name),`LOD${lod.level} ${name}`);
  const muzzle=model.scene.getObjectByName('muzzle_socket'),grip=model.scene.getObjectByName('right_grip'),optic=model.scene.getObjectByName('optic_socket'),under=model.scene.getObjectByName('underbarrel');
  assert.ok(Math.abs(muzzle.position.z+definition.length)<1e-5);
  assert.ok(grip.position.length()<1e-5);
  assert.ok(optic.position.y>under.position.y);
 }
 assert.equal(hashes.size,3);
});

test('client selection keeps fallback/procedural guns until approval, then picks FP LOD0 and avatar LOD2',async()=>{
 const ar4=hub.weapon_models.ar4,approved={...ar4,approved:true},candidateOnly={...ar4,approved:false};
 delete candidateOnly.browser_model;
 delete candidateOnly.native_model;
 assert.equal(weaponAssetPath(ar4),'weapons/ar4.glb');
 assert.equal(weaponAssetPath(ar4,'third'),'weapons/ar4.glb');
 assert.equal(weaponAssetPath(approved),'weapons/ar4_lod0.glb');
 assert.equal(weaponAssetPath(approved,'third'),'weapons/ar4_lod2.glb');
 assert.equal(weaponAssetPath(candidateOnly),null);
 assert.equal(weaponAssetPath({...candidateOnly,approved:true}),'weapons/ar4_lod0.glb');
 const requested=[],stub={loadAsync:async url=>{requested.push(url);return {scene:new THREE.Group()};}};
 const factory=definition=>{const models=new WeaponModels(hub.weapon_profiles,training.attachments,{ar4:definition});models.loader=stub;return models;};
 const url=path=>new URL('../assets/weapons/'+path,import.meta.url).href;

 let models=factory(ar4),root=models.create('rifle',{weapon:'ar4'});
 await new Promise(resolve=>setTimeout(resolve,0));
 assert.deepEqual(requested,[url('ar4.glb')]);
 assert.equal(root.userData.detailedAsset,'weapons/ar4.glb');
 models.dispose();

 requested.length=0;models=factory(approved);
 const first=models.create('rifle',{weapon:'ar4'}),third=models.create('rifle',{weapon:'ar4'},'third');
 await new Promise(resolve=>setTimeout(resolve,0));
 assert.deepEqual([...requested].sort(),[url('ar4_lod0.glb'),url('ar4_lod2.glb')].sort());
 assert.equal(first.userData.detailedAsset,'weapons/ar4_lod0.glb');
 assert.equal(third.userData.detailedAsset,'weapons/ar4_lod2.glb');
 models.dispose();

 requested.length=0;models=factory(candidateOnly);
 const procedural=models.create('rifle',{weapon:'ar4'});
 await new Promise(resolve=>setTimeout(resolve,0));
 assert.equal(requested.length,0);
 assert.ok(procedural.children.some(child=>child.geometry?.attributes?.position?.count>50));
 models.dispose();
});
