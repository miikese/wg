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
  const step=1/120,rows=[];
  for(let frame=0;frame<=Math.ceil(clip.duration/step);frame++){
    mixer.update(frame===0?0:step);
    scene.updateMatrixWorld(true);
    const row={};
    for(const side of ['left','right']){
      const bone=scene.getObjectByName(footNames[side]);
      row[side]=bone?bone.getWorldPosition(new THREE.Vector3()):null;
    }
    rows.push(row);
  }
  // Stance = the lowest part of the arc; its world travel equals capsule travel.
  const samples=['left','right'].map(side=>{
    const points=rows.map(row=>row[side]).filter(Boolean);
    if(points.length<10)return null;
    const low=Math.min(...points.map(p=>p.y)),high=Math.max(...points.map(p=>p.y));
    const threshold=low+(high-low)*.15;
    let best=null,start=-1;
    for(let i=0;i<=points.length;i++){
      const down=i<points.length&&points[i].y<=threshold;
      if(down&&start<0)start=i;
      if(!down&&start>=0){
        if(!best||i-1-start>best[1]-best[0])best=[start,i-1];
        start=-1;
      }
    }
    if(!best||best[1]<=best[0])return null;
    let distance=0;
    for(let i=best[0]+1;i<=best[1];i++)distance+=points[i].distanceTo(points[i-1]);
    const span=(best[1]-best[0])*step;
    return span>0?{speed:distance/span,span}:null;
  }).filter(Boolean);
  assert.ok(samples.length>0,'clip '+clip.name+' must expose a planted foot phase');
  const total=samples.reduce((sum,s)=>sum+s.span,0);
  return samples.reduce((sum,s)=>sum+s.speed*s.span,0)/total;
}

// Clips with a symmetric contact phase tolerate more measurement noise; the
// run family is measured consistently by both feet and must be tight.
const TIGHT=new Set(['run','jog','sprint','tactical']);

test('configured gait rates match the real foot speed of each shipped clip',()=>{
  for(const [gait,configured] of Object.entries(hub.animation_speeds)){
    const clip=clips.get(gait);
    if(!clip)continue;
    assert.ok(configured>0,gait+' must have a positive nominal speed');
    const measured=measuredFootSpeed(clip);
    const error=Math.abs(configured-measured)/measured;
    const tolerance=TIGHT.has(gait)?.12:.25;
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
