import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
import {CharacterLibrary,triangleCount} from '../characters.js';
const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url)));
const bytes=await readFile(new URL('../assets/characters/'+hub.operator+'.glb',import.meta.url));
const loader=new GLTFLoader();loader.register(()=>({name:'TEST_EMBEDDED_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');

test('licensed operator copies are identical, weighted and retain real anatomy meshes',async()=>{
 const native=await readFile(new URL('../../../../../../client/assets/operators/'+hub.operator_profile.id+'.glb',import.meta.url));assert.deepEqual(native,bytes);
 assert.equal(asset.parser.json.skins[0].joints.length,122);assert.ok(triangleCount(asset.scene)>6000);assert.ok(triangleCount(asset.scene)<hub.operator_profile.max_triangles);
 for(const name of ['body','head','eyeL','eyeR','field_cap','field_face_covering'])assert.ok(asset.scene.getObjectByName(name),name);
 assert.ok(asset.scene.getObjectByName('finger_index03R'));assert.ok(asset.scene.getObjectByName('thumb03L'));
 asset.scene.traverse(mesh=>{if(mesh.isSkinnedMesh){const weights=mesh.geometry.attributes.skinWeight;for(let i=0;i<weights.count;i++){assert.ok(Math.abs(weights.getX(i)+weights.getY(i)+weights.getZ(i)+weights.getW(i)-1)<1e-5);}}});
 const notice=await readFile(new URL('../assets/characters/operators/RANGER_LICENSE.md',import.meta.url),'utf8');assert.match(notice,/by-sa\/2\.5/);
});

test('real movement clips animate legs and tactical carry differs from ordinary running',()=>{
 for(const name of ['idle','walk','jog','run','sprint','tactical','strafe_left','strafe_right','backward','jump','fall','land','crouch','slide','dodge','vault','mantle'])assert.ok(asset.animations.find(a=>a.name===name),name);
 const run=asset.animations.find(a=>a.name==='run'),track=run.tracks.find(t=>t.name.includes('thighR.quaternion'));assert.ok(track);assert.ok(new Set(Array.from(track.values).map(x=>x.toFixed(4))).size>12);
 const tactical=asset.animations.find(a=>a.name==='tactical');assert.notDeepEqual(tactical.tracks.find(t=>t.name.includes('IKhandR.position')).values,run.tracks.find(t=>t.name.includes('IKhandR.position')).values);
});

test('shared library loads the operator above the legacy budget and plays replicated traversal',async()=>{
 const library=new CharacterLibrary({operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});library.asset=async()=>asset;const rig=library.create({},[],'warden');await new Promise(resolve=>setTimeout(resolve,0));assert.equal(rig.loaded.length,1);assert.equal(rig.root.userData.asset,hub.operator);
 for(const mode of ['run','sprint','tactical']){rig.operatorState={mode,sprint:mode!=='run'};for(let i=0;i<8;i++)rig.update(.05,6,0,1000+i*50);assert.equal(rig.root.userData.animation,mode);}
 for(const kind of ['vault','mantle']){rig.operatorState={mode:kind,traversal:{elapsed:.45}};rig.update(.05,0,0,2000,{kind},{height:1.0,velocity:0});assert.equal(rig.root.userData.animation,kind);}
 library.dispose();
});

// This caught the hollow surfaces in actual native screenshots: IQE winds faces
// opposite glTF. Verify against authored normals rather than simply loading art.
test('Ranger anatomical and equipment surfaces face outward and retain PBR textures',()=>{
 asset.scene.traverse(mesh=>{if(!mesh.isMesh)return;
  const {position,normal}=mesh.geometry.attributes,index=mesh.geometry.index;
  let outward=0,total=0;
  for(let i=0;i<index.count;i+=3){const ids=[index.getX(i),index.getX(i+1),index.getX(i+2)];const a=new THREE.Vector3().fromBufferAttribute(position,ids[0]),b=new THREE.Vector3().fromBufferAttribute(position,ids[1]),c=new THREE.Vector3().fromBufferAttribute(position,ids[2]);const cross=b.sub(a).cross(c.sub(a));if(cross.lengthSq()<1e-14)continue;total++;if(cross.dot(new THREE.Vector3().fromBufferAttribute(normal,ids[0]))>0)outward++;}
  assert.ok(outward/total>.98,mesh.name+' outward normals');assert.ok(mesh.material.map,mesh.name+' diffuse map');assert.ok(mesh.material.isMeshStandardMaterial,mesh.name+' PBR material');
 });
});

test('moving operator turns its entire rig to every shooting angle and preserves traversal facing',async()=>{
 const library=new CharacterLibrary({operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});library.asset=async()=>asset;
 const rig=library.create({},[],'shooter');await new Promise(resolve=>setTimeout(resolve,0));
 for(const yaw of [-Math.PI,-Math.PI/2,0,Math.PI/2,Math.PI-.01]){
  rig.root.rotation.y=.5;rig.operatorState={fire:true,move:{x:1,z:0}};rig.update(1/60,4,yaw,1000);
  assert.ok(Math.abs(Math.atan2(Math.sin(rig.root.rotation.y-yaw),Math.cos(rig.root.rotation.y-yaw)))<1e-6,'full-body firing angle');
 }
 rig.operatorState={mode:'vault',traversal:{elapsed:.1}};rig.update(1/60,0,.2,2000,{kind:'vault'});assert.equal(rig.root.rotation.y,.2);
 library.dispose();
});
