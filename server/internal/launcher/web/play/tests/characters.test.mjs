import test from 'node:test';
import assert from 'node:assert/strict';
import * as THREE from '../vendor/three.module.js';
import {CharacterLibrary,styleFor,mascotFor,characterAssetURL,triangleCount} from '../characters.js';

test('chunky named rigs stay below 6000 triangles including back-face outlines',()=>{
  const library=new CharacterLibrary({loadAssets:false});
  for(const key of ['', 'wardrobe/full_skin/town_resident','wardrobe/full_skin/courier','wardrobe/full_skin/infiltrator','wardrobe/full_skin/eclipse_guardian']){
    const rig=library.create(key?{full_skin:key}:{});rig.root.updateMatrixWorld(true);
    for(const name of ['head','torso','arm_left','arm_right','leg_left','leg_right','foot_left','foot_right'])assert.ok(rig.root.getObjectByName(name),name);
    assert.ok(triangleCount(rig.root)<6000);assert.ok(rig.parts.head.children[0].scale.y>=1);
    assert.equal(rig.parts.head.children[1].material.side,THREE.BackSide);
    if(key)assert.ok(rig.root.getObjectByName('snout'));rig.dispose();
  }
  assert.equal(library.rigs.size,0);library.dispose();
});
test('catalog rarity and shapes derive from asset keys, with future mythic metadata',()=>{
  assert.equal(styleFor('wardrobe/top/night_hoodie','top').rarity,'rare');
  assert.equal(mascotFor('wardrobe/full_skin/courier'),'fox');assert.equal(mascotFor('wardrobe/full_skin/infiltrator'),'cat');
  const library=new CharacterLibrary({loadAssets:false});
  for(const [rarity,key] of [['common','wardrobe/head/canvas_cap'],['rare','wardrobe/top/night_hoodie'],['epic','wardrobe/accessory/hologram_pack'],['legendary','wardrobe/head/solar_halo'],['mythic','custom/aura']]){
    const slot=rarity==='rare'?'top':rarity==='epic'?'accessory':'head';const rig=library.create({[slot]:key},[{asset_key:key,rarity}]);
    assert.equal(rig.rarity,rarity);assert.equal(!!rig.rim,rarity!=='common');assert.equal(!!rig.particles,rarity==='legendary');assert.ok(triangleCount(rig.root)<6000);rig.dispose();
  }
  library.dispose();
});
test('speed drives idle/walk/run, short-arc turns, hop, blink and wave',()=>{
  const library=new CharacterLibrary({loadAssets:false}),rig=library.create();
  rig.update(.1,0,0,1000);assert.equal(rig.root.userData.animation,'idle');
  rig.root.rotation.y=3.1;rig.update(.1,2,-3.1,1100);assert.ok(rig.root.rotation.y>3.1);assert.equal(rig.root.userData.animation,'walk');assert.ok(rig.body.position.y>0);
  for(let i=0;i<12;i++)rig.update(.1,6,0,1200+i*100);assert.equal(rig.root.userData.animation,'run');assert.notEqual(rig.parts.legs[0].rotation.x,0);
  rig.wave(2500);rig.update(.1,0,0,2600);assert.equal(rig.root.userData.animation,'wave');assert.ok(rig.parts.arms[1].rotation.z<-1);
  rig.seed=0;rig.update(.1,0,0,4365);assert.equal(rig.eyes[0].scale.y,.08);
  library.dispose();
});
// A speed sitting on a gait boundary must not re-cross it every frame: each
// crossing costs a 0.18 s crossfade and an instant playback-rate change.
test('gait bands hold through hysteresis instead of flickering on a threshold',()=>{
  const library=new CharacterLibrary({loadAssets:false}),rig=library.create();
  for(let i=0;i<20;i++)rig.update(.1,6,0,1000+i*100);
  assert.equal(rig.root.userData.animation,'run');
  // 3.5 m/s is inside the raw jog band but still above run's hysteresis floor
  // of 3.44, so the rig keeps running instead of flip-flopping every frame.
  for(let i=0;i<20;i++){rig.update(.1,3.5,0,4000+i*100);assert.equal(rig.root.userData.animation,'run');}
  // Dropping under the floor commits to jog...
  for(let i=0;i<20;i++)rig.update(.1,3.0,0,7000+i*100);
  assert.equal(rig.root.userData.animation,'jog');
  // ...and 2.5 m/s hovers above jog's floor of 2.24 without falling to walk.
  for(let i=0;i<20;i++){rig.update(.1,2.5,0,10000+i*100);assert.equal(rig.root.userData.animation,'jog');}
  for(let i=0;i<20;i++)rig.update(.1,2.0,0,13000+i*100);
  assert.equal(rig.root.userData.animation,'walk');
  library.dispose();
});

// A shipped model may not carry every gait. Playback and the rate scale must
// follow the clip that is actually on screen, not re-rate a clip that never
// appears. The fixture ships no `jog` and no `tactical`.
test('a missing gait clip plays and rates the closest clip the model ships',async()=>{
  const library=new CharacterLibrary({loadAssets:false,gaitSpeeds:{jog:9,run:3.16,sprint:3.16}});
  const clips=['idle','walk','run','sprint'].map(name=>new THREE.AnimationClip(name,1,[]));
  const scene=new THREE.Group();scene.add(new THREE.Mesh(new THREE.BoxGeometry(1,2,1),new THREE.MeshBasicMaterial()));
  library.asset=async()=>({scene,animations:clips});
  const rig=library.create({full_skin:'fixture/gait'});
  await new Promise(r=>setTimeout(r,0));
  assert.ok(rig.actions.length,'fixture clips must bind');
  assert.equal(rig.actions[0].actions.jog,undefined,'fixture must not ship jog');
  rig.operatorState={};
  for(let i=0;i<20;i++)rig.update(.1,3,0,1000+i*100);
  assert.equal(rig.actions[0].current,'run');
  assert.equal(rig.root.userData.animation,'run');
  // The rate uses the resolved clip's nominal (run, not the raw jog entry of 9).
  const runRate=rig.actions[0].actions.run.getEffectiveTimeScale();
  assert.ok(Math.abs(runRate-3/3.16)<.01,`run rate ${runRate}`);
  // tactical falls back to sprint and is rated as sprint, not left unrated.
  rig.operatorState={mode:'tactical'};
  for(let i=0;i<20;i++)rig.update(.1,5,0,4000+i*100);
  assert.equal(rig.actions[0].current,'sprint');
  assert.equal(rig.root.userData.animation,'sprint');
  const sprintRate=rig.actions[0].actions.sprint.getEffectiveTimeScale();
  assert.ok(Math.abs(sprintRate-5/3.16)<.01,`sprint rate ${sprintRate}`);
  library.dispose();
});

// The capsule rides a centimetre or two above the server ground on stairs and
// ramps; only a real gap commits the rig to the air, and landing holds the land
// pose for its full 200 ms instead of restarting it on every wobble.
test('a centimetre of ground wobble cannot commit the rig to the air',async()=>{
  const library=new CharacterLibrary({loadAssets:false});
  const clips=['idle','walk','run','jump','land'].map(name=>new THREE.AnimationClip(name,1,[]));
  const scene=new THREE.Group();scene.add(new THREE.Mesh(new THREE.BoxGeometry(1,2,1),new THREE.MeshBasicMaterial()));
  library.asset=async()=>({scene,animations:clips});
  const rig=library.create({full_skin:'fixture/air'});
  await new Promise(r=>setTimeout(r,0));
  rig.operatorState={};
  rig.update(.1,0,0,1000,null,{height:0,velocity:0});
  assert.equal(rig.root.userData.animation,'idle');
  // 1 cm above the ground with no velocity: still standing, not jumping.
  rig.update(.1,0,0,1100,null,{height:.01,velocity:0});
  assert.equal(rig.root.userData.animation,'idle');
  // A real gap takes the air and stays airborne even when the arc dips low.
  rig.update(.1,0,0,1200,null,{height:.5,velocity:4});
  assert.equal(rig.root.userData.animation,'jump');
  rig.update(.1,0,0,1300,null,{height:.02,velocity:1});
  assert.equal(rig.root.userData.animation,'jump');
  // Touching down holds the land pose for 200 ms, then returns to idle...
  rig.update(.1,0,0,1400,null,{height:0,velocity:0});
  assert.equal(rig.root.userData.animation,'land');
  rig.update(.1,0,0,1500,null,{height:0,velocity:0});
  assert.equal(rig.root.userData.animation,'land');
  rig.update(.1,0,0,1650,null,{height:0,velocity:0});
  assert.equal(rig.root.userData.animation,'idle');
  // ...and a later 1 cm wobble cannot restart it.
  rig.update(.1,0,0,1750,null,{height:.01,velocity:0});
  assert.equal(rig.root.userData.animation,'idle');
  library.dispose();
});

test('GLB URLs preserve nested asset keys and reject traversal or foreign URLs',()=>{
  assert.ok(characterAssetURL('wardrobe/full_skin/courier').endsWith('/assets/characters/wardrobe/full_skin/courier.glb'));
  for(const key of ['../secret','https://example.test/a','/absolute','foo//bar','a.glb','a?token'])assert.equal(characterAssetURL(key),null);
});
test('optional GLB loads use named animations, per-rig skeletons and budget fallback',async()=>{
  const library=new CharacterLibrary({loadAssets:false});
  const json={asset:{version:'2.0'},scene:0,scenes:[{nodes:[0]}],nodes:[{name:'original_mascot'}],animations:[{name:'idle',samplers:[],channels:[]},{name:'walk',samplers:[],channels:[]},{name:'run',samplers:[],channels:[]}]};
  const asset=await library.loader.parseAsync(JSON.stringify(json),'');asset.scene.add(new THREE.Mesh(new THREE.BoxGeometry(1,2,1),new THREE.MeshBasicMaterial()));
  library.asset=async()=>asset;
  const a=library.create({full_skin:'local/bear'}),b=library.create({full_skin:'local/bear'});await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(a.root.userData.asset,'local/bear');assert.equal(a.body.visible,false);assert.notEqual(a.loaded[0],b.loaded[0]);assert.equal(a.actions[0].current,'idle');
  a.update(.1,6,0,1000);assert.equal(a.actions[0].current,'run');a.wave(1100);a.update(.1,0,0,1200);assert.equal(a.body.visible,true);assert.equal(a.loaded[0].visible,false);a.update(.1,0,0,4000);assert.equal(a.body.visible,false);library.dispose();
});
test('binary GLB hook fetches once, shares GPU resources and falls back on missing clips',async()=>{
  const positions=new Float32Array([-.5,0,0,.5,0,0,0,1,0]);
  const json={asset:{version:'2.0'},scene:0,scenes:[{nodes:[0]}],nodes:[{mesh:0}],buffers:[{byteLength:positions.byteLength}],bufferViews:[{buffer:0,byteOffset:0,byteLength:positions.byteLength}],accessors:[{bufferView:0,componentType:5126,count:3,type:'VEC3',min:[-.5,0,0],max:[.5,1,0]}],meshes:[{primitives:[{attributes:{POSITION:0}}]}],animations:['idle','walk','run'].map(name=>({name,samplers:[],channels:[]}))};
  const encoded=new TextEncoder().encode(JSON.stringify(json)),jsonLength=Math.ceil(encoded.length/4)*4,binLength=Math.ceil(positions.byteLength/4)*4,bytes=new ArrayBuffer(12+8+jsonLength+8+binLength),view=new DataView(bytes);
  view.setUint32(0,0x46546c67,true);view.setUint32(4,2,true);view.setUint32(8,bytes.byteLength,true);view.setUint32(12,jsonLength,true);view.setUint32(16,0x4e4f534a,true);const dest=new Uint8Array(bytes);dest.fill(32,20,20+jsonLength);dest.set(encoded,20);view.setUint32(20+jsonLength,binLength,true);view.setUint32(24+jsonLength,0x004e4942,true);dest.set(new Uint8Array(positions.buffer),28+jsonLength);
  const original=globalThis.fetch;let requests=0;globalThis.fetch=async()=>{requests++;return new Response(bytes,{status:200});};
  const library=new CharacterLibrary();try{
    const a=library.create({full_skin:'fixture/bear'}),b=library.create({full_skin:'fixture/bear'});await Promise.all([...library.requests.values()]);await new Promise(r=>setTimeout(r,0));
    assert.equal(requests,1);assert.equal(a.body.visible,false);assert.equal(triangleCount(a.loaded[0]),1);assert.equal(a.loaded[0].children[0].geometry,b.loaded[0].children[0].geometry);
  }finally{library.dispose();globalThis.fetch=original;}
});

test("character URL filtering leaves unrelated Three.js loaders untouched",()=>{
  const url="https://example.test/unrelated.png",before=THREE.DefaultLoadingManager.resolveURL(url);
  const library=new CharacterLibrary({loadAssets:false});
  assert.equal(THREE.DefaultLoadingManager.resolveURL(url),before);
  assert.notEqual(library.loader.manager,THREE.DefaultLoadingManager);
  assert.ok(library.loader.manager.resolveURL(url).startsWith("data:"));
  library.dispose();
});

test('GLB arm wave overrides gait animation after mixer evaluation',async()=>{
  const library=new CharacterLibrary({loadAssets:false}),scene=new THREE.Group(),arm=new THREE.Group();arm.name='arm_right';scene.add(arm,new THREE.Mesh(new THREE.BoxGeometry(1,2,1),new THREE.MeshBasicMaterial()));
  const clips=['idle','walk','run'].map(name=>new THREE.AnimationClip(name,1,[new THREE.QuaternionKeyframeTrack('arm_right.quaternion',[0,1],[0,0,0,1,0,0,0,1])]));
  library.asset=async()=>({scene,animations:clips});const rig=library.create({full_skin:'fixture/animated'});await new Promise(r=>setTimeout(r,0));rig.wave(1000);rig.update(.1,0,0,1100);assert.ok(rig.actions[0].arm.rotation.z<-1);rig.update(.1,0,0,4000);assert.ok(Math.abs(rig.actions[0].arm.rotation.z)<.001);library.dispose();
});
test('empty GLB scenes keep the procedural character visible',async()=>{
  const previous=globalThis.fetch;globalThis.fetch=async()=>new Response(JSON.stringify({asset:{version:'2.0'},scene:0,scenes:[{nodes:[0]}],nodes:[{}],animations:['idle','walk','run'].map(name=>({name,samplers:[],channels:[]}))}));const library=new CharacterLibrary();
  try{const rig=library.create({full_skin:'fixture/empty'});await Promise.all(library.requests.values());await new Promise(r=>setTimeout(r,0));assert.equal(rig.body.visible,true);assert.equal(rig.root.userData.asset,undefined);}finally{library.dispose();globalThis.fetch=previous;}
});

test('skinned GLB clones initialize bone matrices before body normalization',async()=>{
  const library=new CharacterLibrary({loadAssets:false}),scene=new THREE.Group(),geometry=new THREE.BoxGeometry(1,2,1),count=geometry.attributes.position.count;
  geometry.setAttribute('skinIndex',new THREE.Uint16BufferAttribute(new Uint16Array(count*4),4));const weights=new Float32Array(count*4);for(let i=0;i<count;i++)weights[i*4]=1;geometry.setAttribute('skinWeight',new THREE.Float32BufferAttribute(weights,4));
  const mesh=new THREE.SkinnedMesh(geometry,new THREE.MeshBasicMaterial()),bone=new THREE.Bone();bone.name='root_bone';mesh.add(bone);mesh.bind(new THREE.Skeleton([bone]));scene.add(mesh);scene.updateMatrixWorld(true);mesh.skeleton.update();
  library.asset=async()=>({scene,animations:['idle','walk','run'].map(name=>new THREE.AnimationClip(name,1,[]))});const rig=library.create({full_skin:'fixture/skinned'});await new Promise(r=>setTimeout(r,0));assert.equal(rig.body.visible,false);assert.equal(rig.root.userData.asset,'fixture/skinned');const clone=rig.loaded[0].children[0];assert.notEqual(clone.skeleton,mesh.skeleton);assert.ok(clone.skeleton.boneMatrices.some(v=>v!==0));assert.ok(Number.isFinite(rig.loaded[0].scale.y));library.dispose();geometry.dispose();mesh.material.dispose();
});
