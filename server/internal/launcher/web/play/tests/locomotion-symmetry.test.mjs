import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {GLTFLoader} from '../vendor/GLTFLoader.js';
import {clone as cloneRig} from '../vendor/SkeletonUtils.js';
import {CharacterLibrary} from '../characters.js';

// Issue 2: the licensed walk/run/backward cycles were authored with different
// left/right stride length, phase and lateral offset. The importer now bakes
// an exact half-cycle mirror, and the runtime must preserve it after foot IK
// and after layering aim/fire upper-body clips over a gait. These checks cover
// the raw clips, the live rig (moving with foot IK and layered actions), and
// the IK swing release (a pinned walk foot used to snap forward at toe-off).
const hub=JSON.parse(await readFile(new URL('../../../../../../content/client_hub.json',import.meta.url)));
const loader=new GLTFLoader();
loader.register(()=>({name:'TEST_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
const bytes=await readFile(new URL('../assets/characters/'+hub.operator+'.glb',import.meta.url));
const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
const clean=name=>name.replace(/[.:]/g,'');
const footNames={left:clean(hub.foot_ik.legs.left[2]),right:clean(hub.foot_ik.legs.right[2])};
const DEG=180/Math.PI;
const wrap=angle=>Math.atan2(Math.sin(angle),Math.cos(angle));

function harmonic(values){
  const n=values.length,mean=values.reduce((sum,value)=>sum+value,0)/n;
  let cosine=0,sine=0;
  for(let i=0;i<n;i++){
    const theta=2*Math.PI*i/n;
    cosine+=values[i]*Math.cos(theta);sine+=values[i]*Math.sin(theta);
  }
  return {mean,amp:Math.hypot(cosine*2/n,sine*2/n),phase:Math.atan2(sine,cosine)};
}

function assertSymmetric(label,left,right,{phaseTolerance=2.5,ratioTolerance=.02,offsetTolerance=.02}={}){
  const l=harmonic(left),r=harmonic(right);
  assert.ok(l.amp>.001,`${label}: left foot must actually move`);
  const phase=Math.abs(wrap(r.phase-l.phase))*DEG;
  assert.ok(Math.abs(180-phase)<=phaseTolerance,
    `${label}: right foot is ${phase.toFixed(1)} deg from the left half-cycle phase`);
  assert.ok(Math.abs(r.amp/l.amp-1)<=ratioTolerance,
    `${label}: left/right stride amplitude ratio ${(r.amp/l.amp).toFixed(3)}`);
  assert.ok(Math.abs(r.mean-l.mean)<=offsetTolerance,
    `${label}: left/right mean foot offset ${(r.mean-l.mean).toFixed(3)} m`);
}

const RAW_MODES=[
  ['walk',[0,-1]],['run',[0,-1]],['sprint',[0,-1]],['jog',[0,-1]],
  ['tactical',[0,-1]],['crouch',[0,-1]],['backward',[0,1]],
  ['strafe_left',[-1,0]],['strafe_right',[1,0]],
  ['forward_left',[-1,-1]],['forward_right',[1,-1]],
  ['backward_left',[-1,1]],['backward_right',[1,1]]
];

test('every shipped locomotion clip has mirrored left/right foot phase, amplitude and offset',()=>{
  for(const [name,move] of RAW_MODES){
    const clip=asset.animations.find(animation=>animation.name===name);
    assert.ok(clip,`missing clip ${name}`);
    const length=Math.hypot(move[0],move[1]),axis={x:move[0]/length,z:move[1]/length};
    const scene=cloneRig(asset.scene),mixer=new THREE.AnimationMixer(scene),action=mixer.clipAction(clip);
    action.play();
    const n=120,along={left:[],right:[]},vertical={left:[],right:[]};
    for(let i=0;i<n;i++){
      action.time=clip.duration*i/n;
      mixer.update(0);
      scene.updateMatrixWorld(true);
      for(const side of ['left','right']){
        const point=scene.getObjectByName(footNames[side]).getWorldPosition(new THREE.Vector3());
        along[side].push(point.x*axis.x+point.z*axis.z);
        vertical[side].push(point.y);
      }
    }
    assertSymmetric(`${name} stride`,along.left,along.right,{phaseTolerance:2,ratioTolerance:.015,offsetTolerance:.015});
    assertSymmetric(`${name} vertical lift`,vertical.left,vertical.right,{phaseTolerance:2,ratioTolerance:.015,offsetTolerance:.01});
  }
});

test('the shipped server and native operator GLBs are byte-identical copies',async()=>{
  for(const name of ['ranger','warden']){
    const server=await readFile(new URL('../assets/characters/operators/'+name+'.glb',import.meta.url));
    const native=await readFile(new URL('../../../../../../client/assets/operators/'+name+'.glb',import.meta.url));
    assert.ok(server.equals(native),`${name}.glb differs between browser and Godot asset trees`);
  }
});

const RUNTIME_MODES=[
  {name:'walk',speed:2.7,state:{mode:'walk',move:{x:0,z:-1}},clip:'walk',move:[0,-1]},
  {name:'run',speed:4.8,state:{mode:'run',move:{x:0,z:-1}},clip:'run',move:[0,-1]},
  {name:'sprint',speed:6,state:{mode:'sprint',sprint:true,move:{x:0,z:-1}},clip:'sprint',move:[0,-1]},
  {name:'strafe_left',speed:2.88,state:{mode:'walk',aim:true,move:{x:-1,z:0}},clip:'strafe_left',move:[-1,0]},
  {name:'strafe_right',speed:2.88,state:{mode:'walk',aim:true,move:{x:1,z:0}},clip:'strafe_right',move:[1,0]},
  {name:'backward',speed:2.88,state:{mode:'walk',aim:true,move:{x:0,z:1}},clip:'backward',move:[0,1]},
  {name:'walk+aim',speed:2.88,state:{mode:'walk',aim:true,move:{x:0,z:-1}},clip:'jog',move:[0,-1]},
  {name:'run+aim',speed:4.8,state:{mode:'run',aim:true,move:{x:0,z:-1}},clip:'run',move:[0,-1]},
  {name:'run+fire',speed:4.8,state:{mode:'run',fire:true,aim:true,move:{x:0,z:-1}},clip:'run',move:[0,-1]}
];

function createRig(){
  const library=new CharacterLibrary({loadAssets:false,operator:hub.operator,profile:hub.operator_profile,gaitSpeeds:hub.animation_speeds});
  library.asset=async()=>asset;
  library.footIK=hub.foot_ik;
  library.groundSampler=()=>0;
  library.weaponGrips=hub.weapon_grips;
  library.weaponHolds=hub.weapon_holds;
  return {library,rig:library.create({},[],'symmetry')};
}

test('live locomotion keeps mirrored foot phase/offset/amplitude with foot IK and layered aim/fire',async()=>{
  const lowerPrefixes=(hub.operator_profile.lower_body||['thigh_','calf_','foot_']).map(name=>name.replace(/[.:]/g,''));
  const isLower=track=>lowerPrefixes.some(name=>track.name.includes(name));
  for(const mode of RUNTIME_MODES){
    const {library,rig}=createRig();
    await new Promise(resolve=>setTimeout(resolve,0));
    const length=Math.hypot(mode.move[0],mode.move[1]);
    const direction=new THREE.Vector3(mode.move[0]/length,0,mode.move[1]/length);
    let now=1000;
    const step=dt=>{
      now+=dt*1000;
      rig.root.position.addScaledVector(direction,mode.speed*dt);
      rig.operatorState={...mode.state,weaponClass:'rifle',dead:false,ground:0};
      rig.update(dt,mode.speed,0,now,null,{height:0,ground:0,velocity:0});
    };
    for(let i=0;i<120;i++)step(1/60);
    const entry=rig.actions[0];
    const activeName=entry.lowerCurrent||entry.current;
    assert.equal(activeName,mode.clip,`${mode.name} should play ${mode.clip}, got ${activeName}`);
    if(entry.lowerCurrent){
      assert.ok(entry.upperActions[entry.current],`${mode.name} must layer an upper-body action`);
      assert.equal(entry.playingAction,entry.upperActions[entry.current],`${mode.name} must play the upper-body clip`);
      assert.ok(entry.upperActions[entry.current].getClip().tracks.every(track=>!isLower(track)),
        `${mode.name} upper-body layer must not carry leg tracks`);
      assert.ok(entry.lowerActions[entry.lowerCurrent].getClip().tracks.every(isLower),
        `${mode.name} lower-body layer must carry only leg tracks`);
    }
    const active=entry.lowerActions[entry.lowerCurrent]||entry.actions[entry.current];
    const period=active.getClip().duration/active.getEffectiveTimeScale();
    const n=60,dt=period/n,along={left:[],right:[]},vertical={left:[],right:[]};
    for(let i=0;i<n;i++){
      step(dt);
      for(const side of ['left','right']){
        const point=rig.loaded[0].getObjectByName(footNames[side]).getWorldPosition(new THREE.Vector3()).sub(rig.root.position);
        along[side].push(point.x*direction.x+point.z*direction.z);
        vertical[side].push(point.y);
      }
    }
    assertSymmetric(`${mode.name} live stride`,along.left,along.right,{phaseTolerance:2.5,ratioTolerance:.02,offsetTolerance:.03});
    assertSymmetric(`${mode.name} live lift`,vertical.left,vertical.right,{phaseTolerance:2.5,ratioTolerance:.02,offsetTolerance:.015});
    library.dispose();
  }
});

test('moving foot IK lets the swing foot lift and releases it without a toe-off snap',async()=>{
  for(const mode of RUNTIME_MODES.filter(entry=>['walk','run'].includes(entry.name))){
    const {library,rig}=createRig();
    await new Promise(resolve=>setTimeout(resolve,0));
    const direction=new THREE.Vector3(0,0,-1);
    let now=1000;
    const step=dt=>{
      now+=dt*1000;
      rig.root.position.addScaledVector(direction,mode.speed*dt);
      rig.operatorState={...mode.state,weaponClass:'rifle',dead:false,ground:0};
      rig.update(dt,mode.speed,0,now,null,{height:0,ground:0,velocity:0});
    };
    for(let i=0;i<120;i++)step(1/60);
    const entry=rig.actions[0],active=entry.actions[entry.current];
    const period=active.getClip().duration/active.getEffectiveTimeScale();
    const n=120,dt=period/n,points={left:[],right:[]};
    for(let i=0;i<n;i++){
      step(dt);
      for(const side of ['left','right'])points[side].push(rig.loaded[0].getObjectByName(footNames[side]).getWorldPosition(new THREE.Vector3()));
    }
    for(const side of ['left','right']){
      const ys=points[side].map(point=>point.y);
      const range=Math.max(...ys)-Math.min(...ys);
      assert.ok(Math.min(...ys)>=hub.foot_ik.sole_height-.02,
        `${mode.name}/${side} foot sinks below support: ${Math.min(...ys).toFixed(3)}`);
      assert.ok(range>.04,`${mode.name}/${side} swing foot is pinned to the ground (range ${range.toFixed(3)})`);
      let maxStep=0;
      for(let i=1;i<n;i++)maxStep=Math.max(maxStep,points[side][i].distanceTo(points[side][i-1]));
      assert.ok(maxStep<.08,
        `${mode.name}/${side} foot snaps ${maxStep.toFixed(3)} m in one frame at ${(dt*1000).toFixed(1)} ms`);
    }
    library.dispose();
  }
});
