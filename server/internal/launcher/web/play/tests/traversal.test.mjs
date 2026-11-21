import test from 'node:test';
import assert from 'node:assert/strict';
import {zone} from './room-fixture.mjs';
import {traversalTargets,nearbyTraversal,traversalRequest,sampleTraversal} from '../traversal.js';
import {WorldModel} from '../model.js';
const targets=traversalTargets(zone),vault=targets.find(t=>t.kind==='vault'),mantle=targets.find(t=>t.id==='traversal_platform');
const yaw=t=>Math.atan2(t.start.x-t.end.x,t.start.z-t.end.z);

test('selected open cafe window yields matching inside/outside target IDs',()=>{
 assert.equal(vault.id,'cafe:window:2:0');assert.equal(targets.filter(t=>t.kind==='vault').length,2);
 assert.equal(nearbyTraversal(zone,vault.start,yaw(vault)).id,vault.id);
 const reverse=targets.find(t=>t.id==='cafe:window:2:1');assert.equal(nearbyTraversal(zone,reverse.start,yaw(reverse)).id,reverse.id);
 assert.deepEqual(traversalRequest(vault),{version:1,type:'traverse',target_id:vault.id});
});
test('hints reject closed/narrow/high-sill windows and blocked landings',()=>{
 for(const mutation of [o=>o.open=false,o=>o.size.width=.79,o=>o.sill_height=1.3]){const changed=structuredClone(zone);mutation(changed.buildings.find(b=>b.id==='cafe').windows[2]);assert.equal(traversalTargets(changed).filter(t=>t.kind==='vault').length,0);}
 const blocked={...zone,colliders:[...zone.colliders,{id:'block',shape:'box',kind:'crate',position:vault.end,size:{x:1,z:1},height:2}]};assert.equal(nearbyTraversal(blocked,vault.start,yaw(vault)),null);
});
test('hints reject distant, airborne and incorrectly facing players',()=>{
 assert.equal(nearbyTraversal(zone,{x:vault.start.x+2,z:vault.start.z},yaw(vault)),null);
 assert.equal(nearbyTraversal(zone,vault.start,yaw(vault)+Math.PI),null);
 assert.equal(nearbyTraversal(zone,vault.start,yaw(vault),.5),null);
});
test('crate mantle detects its raised landing and continuous checked path',()=>{
 assert.equal(nearbyTraversal(zone,mantle.start,yaw(mantle)).id,mantle.id);
 let last={position:mantle.start,height:0};for(let elapsed=.05;elapsed<.71;elapsed+=.05){const next=sampleTraversal(mantle,{from:mantle.start,elapsed});assert.ok(Math.hypot(next.position.x-last.position.x,next.position.z-last.position.z)<=.28);last=next;}
 assert.deepEqual(sampleTraversal(mantle,{from:mantle.start,elapsed:.7}),{position:mantle.end,height:1.2});
});
test('prediction follows the approved route and ignores held inputs until landing',()=>{
 const model=new WorldModel({world:{zones:[zone]}},()=>0);model.zone=zone;model.position={...vault.start};model.movement={mode:'vault',traversal:{route_id:vault.id,from:vault.start,elapsed:0},velocity:{x:0,z:0}};
 for(let i=0;i<18;i++)model.predictStep({move:{x:1,z:0},jump:true,movement:{stance:'sprint'}});
 assert.ok(Math.hypot(model.position.x-vault.end.x,model.position.z-vault.end.z)<1e-8);assert.equal(model.flight.height,0);
});


test('shared operator plays authored vault and mantle poses at replicated progress',async()=>{
 const {readFile}=await import('node:fs/promises');const THREE=await import('../vendor/three.module.js');const {GLTFLoader}=await import('../vendor/GLTFLoader.js');const {CharacterLibrary}=await import('../characters.js');
 const bytes=await readFile(new URL('../assets/characters/operators/outrider.glb',import.meta.url)),loader=new GLTFLoader();loader.register(()=>({name:'TEST_LOCAL_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
 const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');const library=new CharacterLibrary({loadAssets:false,operator:'operators/outrider'});library.asset=async()=>asset;const rig=library.create({},[],'traverser');await new Promise(resolve=>setTimeout(resolve,0));
 for(const kind of ['vault','mantle']){rig.operatorState={traversal:{elapsed:.35}};rig.update(.05,4,0,1000,{kind,target_id:'test'},{height:1.0,velocity:0});assert.equal(rig.root.userData.animation,kind);const action=rig.actions[0].actions[kind];assert.equal(action.getEffectiveTimeScale(),0);assert.ok(action.time>0);assert.ok(action.getClip().tracks.some(t=>t.name.includes('pelvis.position')));}
 library.dispose();const geometry=new Set(),materials=new Set();asset.scene.traverse(mesh=>{if(mesh.isMesh){geometry.add(mesh.geometry);materials.add(mesh.material);mesh.skeleton?.dispose();}});for(const g of geometry)g.dispose();for(const m of materials){m.map?.dispose();m.dispose();}
});


test('raised landing prediction lets the player walk clear of the crate and fall',async()=>{
 const {collisionFor}=await import('../collision.js'),{movementState}=await import('../tactical.js');
 const model=new WorldModel({world:{zones:[zone]}},()=>0);model.zone=zone;model.collision=collisionFor(zone);model.position={x:8,z:-8};model.flight={height:1.2,velocity:0,ground:1.2};model.movement=movementState(zone.movement);
 for(let i=0;i<30;i++)model.predictStep({move:{x:1,z:0},movement:{stance:'walk'}});
 assert.ok(model.position.x>10.5);assert.equal(model.flight.height,0);assert.equal(model.flight.ground||0,0);
});
