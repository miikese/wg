import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {applyDestruction} from '../destruction.js';
import {BuildingRooms} from '../buildings.js';
import {BallisticEffects} from '../ballistic-effects.js';
import {traversalTargets} from '../traversal.js';
const cafe=JSON.parse(await readFile(new URL('../../../../../../content/buildings/cafe.json',import.meta.url)));
test('server destruction opens only the approved window and removes its rendered glass',()=>{
 const zone={buildings:[structuredClone(cafe)]},rooms=new BuildingRooms(zone),known=new Map(),id='cafe:window:5',point={x:-5,y:1.5,z:-28};
 const before=traversalTargets(zone).length;
 applyDestruction(zone,[{id,health:45,maximum:70,hits:1,broken:false,cracks:[point]}],known);rooms.updateSurfaces(known);assert.equal(traversalTargets(zone).length,before);assert.equal(rooms.cracks.size,1);
 applyDestruction(zone,[{id,health:0,maximum:70,hits:3,broken:true,cracks:[point]}],known);rooms.updateSurfaces(known);assert.equal(traversalTargets(zone).length,before+2);assert.equal(cafe.windows[5].open,false);
 const pane=rooms.glass.get(id),matrix=new THREE.Matrix4();pane.mesh.getMatrixAt(pane.index,matrix);assert.equal(matrix.elements[0],0);assert.equal(matrix.elements[5],0);assert.equal(matrix.elements[10],0);assert.equal(rooms.cracks.get(id).parent,null);rooms.dispose();
});
test('accepted shot impacts have bounded oriented marks and fragments',()=>{
 const scene=new THREE.Scene(),effects=new BallisticEffects(scene),shot={origin:{x:0,y:1.5,z:0},impacts:[{id:'wall',material:'concrete',position:{x:0,y:1.5,z:-3},normal:{x:0,y:0,z:1}}]};
 for(let i=0;i<150;i++)effects.shot(shot,1000+i);assert.equal(effects.decals.length,96);assert.equal(effects.particles.length,64);assert.ok(effects.decals.some(d=>d.mesh.position.z>-3));effects.update(80000,.05);assert.ok(effects.decals.every(d=>!d.mesh.visible));effects.dispose();assert.equal(scene.children.length,0);
});
