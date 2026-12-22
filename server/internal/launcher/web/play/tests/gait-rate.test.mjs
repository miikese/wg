import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
import {clone as cloneRig} from '../vendor/SkeletonUtils.js';

// Animation rate constants must match the clip they rate-scale, otherwise the
// feet travel faster or slower than the capsule (foot sliding). This measures
// the planted-foot speed of each shipped clip at 1x playback and compares it
// with content/client_hub.json animation_speeds.
const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url)));
const bytes=await readFile(new URL('../assets/characters/'+hub.operator+'.glb',import.meta.url));
const loader=new GLTFLoader();
loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
const clips=new Map(asset.animations.map(clip=>[clip.name,clip]));
const footNames=Object.fromEntries(['left','right'].map(side=>[side,hub.foot_ik.legs[side][2].replace(/[.:]/g,'')]));

function measuredFootSpeed(clip) {
  const scene=cloneRig(asset.scene);
  const mixer=new THREE.AnimationMixer(scene);
  mixer.clipAction(clip).play();
  const n=120,step=clip.duration/n,rows=[];
  for(let frame=0;frame<n;frame++){
    mixer.setTime(clip.duration*frame/n);
    scene.updateMatrixWorld(true);
    const row={};
    for(const side of ['left','right']){
      const bone=scene.getObjectByName(footNames[side]);
      row[side]=bone?bone.getWorldPosition(new THREE.Vector3()):null;
    }
    rows.push(row);
  }
  // Stance = the lowest part of the arc; its world travel equals capsule travel.
  // Runs can cross the loop boundary (the two feet are half a cycle apart), so
  // measure the longest circular low segment instead of only linear runs.
  const samples=['left','right'].map(side=>{
    const points=rows.map(row=>row[side]);
    if(points.some(point=>!point))return null;
    const low=Math.min(...points.map(p=>p.y)),high=Math.max(...points.map(p=>p.y));
    const threshold=low+(high-low)*.15;
    const down=points.map(p=>p.y<=threshold);
    if(down.every(Boolean)||!down.some(Boolean))return null;
    // Start just after a swing frame so circular stance runs stay contiguous.
    let start=down.findIndex(value=>!value);
    let best=null,runStart=-1;
    for(let offset=0;offset<=n;offset++){
      const index=(start+offset)%n;
      const planted=down[index];
      if(planted&&runStart<0)runStart=offset;
      if(!planted&&runStart>=0){
        if(!best||offset-1-runStart>best[1]-best[0])best=[runStart,offset-1];
        runStart=-1;
      }
    }
    if(!best||best[1]<=best[0])return null;
    let distance=0,previous=null;
    for(let offset=best[0];offset<=best[1];offset++){
      const point=points[(start+offset)%n];
      if(previous)distance+=point.distanceTo(previous);
      previous=point;
    }
    const span=(best[1]-best[0])*step;
    return span>0?{speed:distance/span,span}:null;
  }).filter(Boolean);
  assert.ok(samples.length>0,'clip '+clip.name+' must expose a planted foot phase');
  const total=samples.reduce((sum,s)=>sum+s.span,0);
  return samples.reduce((sum,s)=>sum+s.speed*s.span,0)/total;
}

test('configured gait rates match the real foot speed of each shipped clip',()=>{
  for(const [gait,configured] of Object.entries(hub.animation_speeds)){
    const clip=clips.get(gait);
    if(!clip)continue;
    assert.ok(configured>0,gait+' must have a positive nominal speed');
    const measured=measuredFootSpeed(clip);
    const error=Math.abs(configured-measured)/measured;
    const tolerance=.05;
    assert.ok(error<=tolerance,
      `${gait}: animation_speeds=${configured} but the clip moves feet at ${measured.toFixed(2)} m/s (${(error*100).toFixed(1)}% off, tolerance ${(tolerance*100).toFixed(0)}%)`);
  }
});

test('run family is fast enough for the authored sprint without hitting the rate cap',()=>{
  const nominal=hub.animation_speeds.run;
  const zoneSpeed=6,tactical=zoneSpeed*1.2;
  assert.ok(tactical/nominal<=hub.operator_profile.max_animation_rate,
    'tactical sprint must stay under max_animation_rate');
  assert.ok(zoneSpeed*.8/nominal>=1,'normal run must play at least at 1x');
});
