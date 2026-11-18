import test from 'node:test';import assert from 'node:assert/strict';import {City} from '../city.js';import {SkyCycle} from '../sky.js';import {fixture} from './city-fixture.js';
test('city instances preserve content anchors and bound triangle/material batches',()=>{
 const before=JSON.stringify(fixture),city=new City(fixture.content,fixture.zone,fixture.house),stats=city.stats();assert.ok(stats.instances>500);assert.ok(stats.drawCalls<10);assert.ok(stats.triangles<50000);assert.equal(stats.materials,4);
 assert.deepEqual(city.anchors.find(a=>a.kind==='store').position,fixture.zone.clothing_stores[0].position);assert.deepEqual(city.anchors.find(a=>a.kind==='home').position,fixture.house.layout.door.position);assert.deepEqual(city.anchors.find(a=>a.kind==='missions').position,fixture.content.board);assert.equal(JSON.stringify(fixture),before);assert.ok(city.windowCount>100);assert.equal(city.lampCount,4);city.dispose();assert.equal(city.meshes.length,0);
});
test('windows glow at night and lamps turn on at dusk without per-prop lights',()=>{
 const city=new City(fixture.content,fixture.zone,fixture.house);city.update({phase:'day'});const day=city.materials.windows.emissiveIntensity;assert.equal(city.root.userData.lampsOn,false);city.update({phase:'dusk'});assert.equal(city.root.userData.lampsOn,true);city.update({phase:'night'});assert.ok(city.materials.windows.emissiveIntensity>day);assert.equal(city.root.userData.lampsOn,true);city.update({phase:'dawn'});assert.equal(city.root.userData.lampsOn,false);city.dispose();
});
test('sky follows server phase/fraction, matches fog and shows night stars/moon',()=>{
 const sky=new SkyCycle(),colours=new Set();for(const [phase,fraction] of [['dawn',.27],['day',.5],['dusk',.77],['night',.9]]){const lighting=sky.update({phase,fraction},{x:4,z:8});colours.add(lighting.fog.getHexString());assert.equal(lighting.fog.getHexString(),sky.uniforms.horizon.value.getHexString());assert.equal(sky.root.position.x,4);assert.equal(sky.stars.visible,phase==='night');if(phase==='night'){assert.equal(sky.moon.visible,true);assert.equal(sky.sun.visible,false);}if(phase==='day')assert.ok(lighting.ambient>2);}
 assert.equal(colours.size,4);assert.equal(sky.starGeometry.attributes.position.count,140);sky.dispose();
});
