import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
import {CharacterLibrary} from '../characters.js';

// Reload must keep the operator facing the aim direction. The retargeted
// reload clip used to carry the rest-bind root rotation, which is 180 deg
// away from every authored clip, so the whole character turned his back for
// the duration of the reload and snapped back afterwards.
const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url)));
const tolerance=1.5; // degrees
const DEG=180/Math.PI;
const wrap=a=>Math.atan2(Math.sin(a),Math.cos(a));

function glb(bytes){
  const jsonLength=bytes.readUInt32LE(12);
  const gltf=JSON.parse(bytes.subarray(20,20+jsonLength).toString('utf8'));
  const bin=bytes.subarray(20+jsonLength+8);
  return {gltf,bin};
}
function values(gltf,bin,index){
  const accessor=gltf.accessors[index],view=gltf.bufferViews[accessor.bufferView];
  const width={SCALAR:1,VEC4:4}[accessor.type],offset=(view.byteOffset||0)+(accessor.byteOffset||0);
  return Array.from({length:accessor.count},(_,i)=>Array.from({length:width},(_,c)=>bin.readFloatLE(offset+(i*width+c)*4)));
}
// World-space yaw of the operator's forward axis at every key of a clip's
// root rotation track, including the wrapper's coordinate-conversion rotation.
function rootYaw(gltf,bin,clipName){
  const clip=gltf.animations.find(animation=>animation.name===clipName);
  const origin=gltf.nodes.findIndex(node=>node.name==='origin');
  const wrapper=new THREE.Quaternion(...(gltf.nodes[gltf.scenes[0].nodes[0]].rotation||[0,0,0,1])).normalize();
  const channel=clip?.channels.find(c=>c.target.node===origin&&c.target.path==='rotation');
  assert.ok(channel,`${clipName} must carry an origin rotation track`);
  return values(gltf,bin,clip.samplers[channel.sampler].output).map(q=>{
    const world=wrapper.clone().multiply(new THREE.Quaternion(...q));
    const forward=new THREE.Vector3(1,0,0).applyQuaternion(world);
    return Math.atan2(-forward.x,-forward.z);
  });
}

test('shipped operator GLBs root the reload clip on the same facing as idle',async()=>{
  const assets=[
    ['../assets/characters/operators/ranger.glb',null],
    ['../assets/characters/operators/warden.glb',null],
    ['../../../../../../client/assets/operators/ranger.glb',null],
    ['../../../../../../client/assets/operators/warden.glb',null]
  ];
  for(const [path] of assets){
    const bytes=await readFile(new URL(path,import.meta.url));
    const {gltf,bin}=glb(bytes);
    const idle=rootYaw(gltf,bin,'idle')[0];
    for(const clip of ['aim','fire','reload']){
      const yaws=rootYaw(gltf,bin,clip);
      for(const [index,yaw] of yaws.entries()){
        const drift=Math.abs(wrap(yaw-idle))*DEG;
        assert.ok(drift<=tolerance,`${path} ${clip} key ${index} faces ${drift.toFixed(1)} deg away from idle`);
      }
      const span=Math.max(...yaws.map(yaw=>Math.abs(wrap(yaw-yaws[0]))))*DEG;
      assert.ok(span<=tolerance,`${path} ${clip} yaw changes ${span.toFixed(1)} deg across the clip`);
    }
  }
});

test('rig facing holds the aim yaw through reload in every stance and weapon class',async()=>{
  const bytes=await readFile(new URL('../assets/characters/'+hub.operator+'.glb',import.meta.url));
  const loader=new GLTFLoader();
  loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
  const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
  const library=new CharacterLibrary({loadAssets:false,operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});
  library.asset=async()=>asset;library.weaponGrips=hub.weapon_grips;library.weaponHolds=hub.weapon_holds;
  const rig=library.create({},[],'operator');
  await new Promise(resolve=>setTimeout(resolve,0));
  const origin=rig.loaded[0].getObjectByName('origin');
  assert.ok(origin,'operator skeleton root bone must load');
  rig.root.rotation.y=0.7;
  const facing=()=>{
    rig.root.updateMatrixWorld(true);
    const forward=new THREE.Vector3(1,0,0).applyQuaternion(origin.getWorldQuaternion(new THREE.Quaternion()));
    return Math.atan2(-forward.x,-forward.z);
  };
  const yaw=0.7;
  const stances=[
    {mode:'idle',crouch:false,speed:0},
    {mode:'idle',crouch:true,speed:0},
    {mode:'run',crouch:false,speed:3},
    {mode:'sprint',crouch:false,speed:5.5}
  ];
  for(const weaponClass of Object.keys(hub.weapon_grips)){
    for(const stance of stances){
      rig.operatorState={reload:true,crouch:stance.crouch,mode:stance.mode,move:{x:0,z:-1},weaponClass};
      let now=1000;
      for(let i=0;i<10;i++)rig.update(.05,stance.speed,yaw,now+=50,null,{height:0,velocity:0});
      const baseline=facing();
      assert.ok(Math.abs(wrap(baseline-yaw))*DEG<2,`${weaponClass}/${stance.mode}: idle-compatible facing is ${(baseline*DEG).toFixed(1)} deg, aim is ${(yaw*DEG).toFixed(1)}`);
      for(let i=0;i<40;i++){
        now+=50;rig.update(.05,stance.speed,yaw,now,null,{height:0,velocity:0});
        const drift=Math.abs(wrap(facing()-baseline))*DEG;
        assert.ok(drift<=tolerance,`${weaponClass}/${stance.mode}${stance.crouch?'/crouch':''} frame ${i}: reload turned the rig ${drift.toFixed(1)} deg`);
      }
      assert.equal(rig.root.userData.animation,'reload');
    }
  }
  library.dispose();
});
