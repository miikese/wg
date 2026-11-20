import test from 'node:test';
import assert from 'node:assert/strict';
import {zone,buildings,interiors} from './room-fixture.mjs';
import {validateFurniture,assembleInteriors,FURNITURE_TYPES,furnitureTargets,furnitureColliders,nearbyFurniture} from '../furniture-layout.js';
import {collisionFor,validateCollisionZone} from '../collision.js';
import {furnitureRecipe,Furnishings} from '../furniture.js';
import {CharacterLibrary} from '../characters.js';
test('all authored interiors and equipment types validate with clear interactions',()=>{
 assert.equal(zone.buildings.length,6);assert.equal(validateCollisionZone(zone),true);const types=new Set();
 for(const b of zone.buildings)for(const f of b.furniture){validateFurniture(f,b);types.add(f.type);}assert.deepEqual([...types].sort(),[...FURNITURE_TYPES].sort());
 const grid=collisionFor(zone);for(const target of furnitureTargets(zone))assert.ok(grid.clear(target.position,target.kind==='seat'?.4:target.radius));assert.equal(zone.clothing_stores.length,1);
});
test('furniture rejects malformed boxes, unsupported equipment, bad roles and blocked seats',()=>{
 const b=zone.buildings.find(b=>b.kind==='cafe'),original=b.furniture.find(f=>f.type==='chair');
 for(const mutate of [f=>f.type='unknown',f=>f.position.x=100,f=>f.size.y=100,f=>f.rotation=NaN,f=>f.collision.size.x=-1,f=>f.collision.offset.x=100,f=>f.collision.solid=false,f=>f.colors.trim='bad',f=>f.interaction.kind='wardrobe']){const f=structuredClone(original);mutate(f);assert.throws(()=>validateFurniture(f,b));}
 const data=structuredClone(interiors);data.find(d=>d.building_id===b.id).furniture.find(f=>f.type==='chair').interaction.seats[0].position={x:0,z:0};
 const walls={...zone,buildings,colliders:zone.colliders.filter(c=>!c.id.includes(':furniture:')),clothing_stores:[],interaction_points:[]};assert.throws(()=>assembleInteriors(walls,data));
});
test('rotated furniture blocks movement using the authored collision box',()=>{
 for(const b of zone.buildings){const f=b.furniture.find(f=>f.type==='sofa'||f.type==='wardrobe'),colliders=furnitureColliders({...b,furniture:[f]}),g=collisionFor({...zone,colliders}),c=colliders[0];let p={x:c.position.x+3,z:c.position.z};if(!g.clear(p))continue;for(let i=0;i<30;i++){p=g.move(p,{x:-1,z:0},.3,zone.bounds);assert.ok(g.clear(p));}assert.ok(p.x>c.position.x);}
});
test('procedural silhouettes remain bounded and use instance batches without extra point lights',()=>{
 for(const type of FURNITURE_TYPES){const recipe=furnitureRecipe(type);assert.ok(recipe.length>1);for(const p of recipe){assert.ok(p.size.every(v=>v>0));assert.ok(Math.abs(p.p[0])+p.size[0]/2<=.54);assert.ok(Math.abs(p.p[2])+p.size[2]/2<=.54);assert.ok(p.p[1]+p.size[1]/2<=1.06);}}
 const scene=new Furnishings(zone),stats=scene.stats();assert.ok(stats.drawCalls<=zone.buildings.length*6);assert.ok(stats.triangles<15000);let lights=0;scene.root.traverse(o=>{if(o.isPointLight)lights++;});assert.equal(lights,0);scene.update({phase:'night'});assert.ok(scene.materials.some(m=>m.emissiveIntensity>.1));scene.dispose();assert.equal(scene.meshes.length,0);
});
test('mirror and briefing targets are usable by both players without a shared lock',()=>{
 for(const kind of ['wardrobe','missions']){const target=furnitureTargets(zone).find(t=>t.kind===kind);assert.ok(nearbyFurniture(zone,target.position).some(t=>t.id===target.id));assert.ok(nearbyFurniture(zone,{x:target.position.x+.2,z:target.position.z}).some(t=>t.id===target.id));}
});
test('sit pose bends legs, lowers the body, preserves waving and resets on stand',()=>{
 const library=new CharacterLibrary(),rig=library.create({},[],'sitting');rig.update(.05,6,0,1000,{kind:'sit'});assert.equal(rig.root.userData.animation,'sit');assert.equal(rig.parts.legs[0].rotation.x,1.35);assert.equal(rig.parts.knees[0].rotation.x,-1.35);assert.ok(rig.body.position.y<0);assert.ok(rig.body.position.z>0);rig.wave(1000);rig.update(.05,0,0,1100,{kind:'sit'});assert.ok(rig.parts.arms[1].rotation.z<-1);rig.update(.05,0,0,3000);assert.equal(rig.body.position.z,0);assert.equal(rig.parts.knees[0].rotation.x,0);assert.equal(rig.parts.calves[0].visible,false);assert.equal(rig.root.userData.animation,'idle');library.dispose();
});
