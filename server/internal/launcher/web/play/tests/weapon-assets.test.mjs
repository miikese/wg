import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {createHash} from 'node:crypto';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url))),world=JSON.parse(await readFile(new URL('../../../../../../content/world.json',import.meta.url))),loader=new GLTFLoader();loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
test('thirteen licensed PBR firearm GLBs share native geometry and metre-aligned sockets',async()=>{
 const hashes=new Set();assert.equal(Object.keys(hub.weapon_models).length,13);
 for(const weapon of world.zones[0].training.weapons){
  const definition=hub.weapon_models[weapon.id],bytes=await readFile(new URL('../assets/'+definition.browser_model,import.meta.url)),native=await readFile(new URL('../../../../../../client/assets/weapons/'+weapon.id+'.glb',import.meta.url));assert.deepEqual(bytes,native);hashes.add(createHash('sha256').update(bytes).digest('hex'));
  const model=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
  for(const name of ['muzzle_socket','right_grip','left_grip','magazine'])assert.ok(model.scene.getObjectByName(name),weapon.id+' '+name);
  const muzzle=model.scene.getObjectByName('muzzle_socket');assert.ok(Math.abs(muzzle.position.z+definition.length)<1e-7);let triangles=0;model.scene.traverse(o=>{if(o.isMesh){triangles+=(o.geometry.index?.count||o.geometry.attributes.position.count)/3;assert.ok(o.material.isMeshStandardMaterial);assert.ok(o.material.map);}});assert.equal(triangles,definition.triangles);assert.ok(triangles>=1000&&triangles<18000);assert.ok(['CC0-1.0','CC-BY-3.0'].includes(definition.source_license));
 }
 assert.equal(hashes.size,13);
});
test('all requested optical magnifications are defined with bounded compatible handling',()=>{
 const values=new Set(world.zones[0].training.attachments.filter(a=>a.slot==='optic').map(a=>a.magnification));for(const value of [1,2,3,4,6,8])assert.ok(values.has(value));assert.ok(world.zones[0].training.attachments.some(a=>a.id==='holo'));
});
