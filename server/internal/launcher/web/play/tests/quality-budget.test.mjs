import test from 'node:test';
import assert from 'node:assert/strict';
import {LowQualityBudget,FrameCadence,warmAsset,disposeAfterWarmups} from '../quality-budget.js';
import * as THREE from '../vendor/three.module.js';
import {Renderer} from '../render.js';
import {bone} from '../weapon-pose.js';

test('overload lowers resolution gradually and preserves the minimum pixel budget',()=>{
  const budget=new LowQualityBudget();
  assert.equal(budget.ratio,1);
  const first=budget.sample(20,2000);
  assert.ok(first<1&&first>.7);
  for(let now=4000;now<=40000;now+=2000)budget.sample(15,now);
  assert.equal(budget.ratio,.7);
});

test('stable rendering restores resolution slowly with a full-resolution ceiling',()=>{
  const budget=new LowQualityBudget();
  for(let now=2000;now<=6000;now+=2000)budget.sample(20,now);
  const low=budget.ratio;
  budget.sample(30,8000);assert.equal(budget.ratio,low);
  budget.sample(30,16000);assert.ok(budget.ratio>low&&budget.ratio<1);
  for(let now=18000;now<=120000;now+=2000)budget.sample(30,now);
  assert.equal(budget.ratio,1);
});

test('short intervals and invalid or regressed timing cannot change resolution',()=>{
  const budget=new LowQualityBudget();
  for(const [fps,now] of [[20,500],[20,1000],[NaN,2000],[Infinity,2000],[-1,2000],[20,NaN],[20,-1]])assert.equal(budget.sample(fps,now),1);
  budget.sample(20,2000);const reduced=budget.ratio;
  assert.equal(budget.sample(10,2100),reduced);
  assert.equal(budget.sample(10,1000),reduced);
});

test('selecting quality again resets the budget and its recovery timer',()=>{
  const budget=new LowQualityBudget();budget.sample(20,2000);
  budget.reset(5000);
  assert.equal(budget.ratio,1);
  assert.equal(budget.sample(20,5500),1);
  assert.ok(budget.sample(20,7000)<1);
});

test('time in a background tab does not count as stable rendering',()=>{
  const budget=new LowQualityBudget();
  for(let now=2000;now<=6000;now+=2000)budget.sample(20,now);
  const before=budget.ratio;budget.pause(20000);
  assert.equal(budget.ratio,before);
  assert.equal(budget.sample(30,22000),before);
  assert.ok(budget.sample(30,30000)>before);
});

test('frame caps retain their phase across late RAF callbacks without catch-up draws',()=>{
  const cadence=new FrameCadence();let count=0;
  for(let i=0;i<120;i++){const now=i*1000/60+(i%2?2:0);if(cadence.ready(now,30))count++;}
  assert.equal(count,60);
  assert.equal(cadence.ready(5000,30),true);assert.equal(cadence.ready(5000,30),false);
  assert.equal(cadence.ready(5001,60),true);assert.equal(cadence.ready(5002,60),false);
});

test('asset shader warm-up isolates materials and defers GPU disposal until compilation finishes',async()=>{
  const material=new THREE.MeshStandardMaterial(),geometry=new THREE.BoxGeometry(),object=new THREE.Mesh(geometry,material);let complete,disposed=false,proxy;
  const renderer={compileAsync(model){proxy=model;return new Promise(resolve=>complete=resolve);},dispose(){disposed=true;}};
  const job=warmAsset(renderer,object,{},{});
  assert.equal(object.visible,false);assert.equal(object.userData.shadersReady,false);
  assert.notEqual(proxy.material,material);assert.equal(proxy.geometry,geometry);
  material.dispose();const cleanup=disposeAfterWarmups(renderer);assert.equal(disposed,false);
  complete();assert.equal(await job,true);await cleanup;
  assert.equal(disposed,true);assert.equal(object.visible,true);assert.equal(object.userData.shadersReady,true);
  geometry.dispose();
});

test('unsupported/failed shader warm-up restores normal rendering and releases temporary resources',async()=>{
  const object=new THREE.Group(),renderer={compileAsync(){throw new Error('Unavailable');}};
  assert.equal(await warmAsset(renderer,object,{},{}),false);
  assert.equal(object.visible,true);assert.equal(object.userData.shadersReady,true);
  assert.equal(renderer.assetWarmups.size,0);
});

test('logout cancels queued texture uploads before releasing the renderer',async()=>{
  const first=new THREE.Texture(),second=new THREE.Texture(),material=new THREE.MeshStandardMaterial({map:first,normalMap:second}),object=new THREE.Mesh(new THREE.BoxGeometry(),material),uploads=[];
  let compiled=false,disposed=false;
  const renderer={initTexture(texture){uploads.push(texture);},compileAsync(){compiled=true;return Promise.resolve();},dispose(){disposed=true;}};
  const job=warmAsset(renderer,object,{},{}),cleanup=disposeAfterWarmups(renderer);
  assert.equal(await job,false);await cleanup;
  assert.equal(uploads.length,1);assert.equal(compiled,false);assert.equal(disposed,true);
  material.dispose();object.geometry.dispose();first.dispose();second.dispose();
});

test('initial graphics admission waits for the local actor/weapon and stays open for later asset changes',()=>{
  const actor={loaded:[{userData:{shadersReady:false}}],root:{userData:{}}},weapon={userData:{assetReady:false}},state={model:{selfID:'me'},scene:{operator:'ranger'},avatars:new Map([['me',{rig:actor}]]),weaponView:{third:new Map([['me',{model:weapon}]])}};
  const ready=()=>Reflect.get(Renderer.prototype,'ready',state);
  assert.equal(ready(),false);actor.loaded[0].userData.shadersReady=true;assert.equal(ready(),false);
  weapon.userData.assetReady=true;assert.equal(ready(),true);
  actor.loaded[0].userData.shadersReady=false;state.avatars.set('remote',{rig:{loaded:[{userData:{shadersReady:false}}]}});
  assert.equal(ready(),true,'Later wardrobe/remote streaming cannot suspend movement');
});

test('normalized bone lookups are cached separately for each actor',()=>{
  let queries=0;const hand={},first={getObjectByName(name){queries++;return name==='handL'?hand:null;}},second={getObjectByName(){return {};}};
  assert.equal(bone(first,'hand.L'),hand);assert.equal(bone(first,'handL'),hand);assert.equal(queries,1);
  assert.equal(bone(first,'missing'),null);assert.equal(bone(first,'missing'),null);assert.equal(queries,2);
  assert.notEqual(bone(second,'hand.L'),hand);
});

test('Low may reach half-resolution under sustained load while the default quality floor is retained',()=>{
  const low=new LowQualityBudget(.5),medium=new LowQualityBudget();
  for(let now=2000;now<=24000;now+=2000){low.sample(20,now);medium.sample(20,now);}
  assert.equal(low.ratio,.5);assert.equal(medium.ratio,.7);
  low.sample(30,36000);assert.ok(low.ratio>.5);
});
