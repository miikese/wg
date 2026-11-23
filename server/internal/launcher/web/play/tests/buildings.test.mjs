import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {assembleBuildings,validateBuilding,wallPanels,wallColliders,doorPosition,toWorld,toLocal,constrainCamera,containsBuilding} from '../building-layout.js';
import {collisionFor,validateCollisionZone} from '../collision.js';
import {BuildingRooms} from '../buildings.js';
import {FrameCadence} from '../quality-budget.js';
const contentRoot=new URL('../../../../../../content/',import.meta.url),raw=JSON.parse(await readFile(new URL('world.json',contentRoot),'utf8'));
const definitions=await Promise.all(raw.zones[0].building_ids.map(async id=>JSON.parse(await readFile(new URL(`buildings/${id}.json`,contentRoot),'utf8'))));
const zone=assembleBuildings(raw.zones[0],definitions);
test('Low schedules 30 frames per second despite normal RAF rounding',()=>{const cadence=new FrameCadence();let count=0;for(let i=1;i<=120;i++){const now=i*1000/60;if(cadence.ready(now,30))count++;}assert.equal(count,60);});
test('six shared ground-floor buildings and generated colliders are valid',()=>{assert.equal(zone.buildings.length,6);assert.equal(validateCollisionZone(zone),true);for(const b of definitions)assert.equal(validateBuilding(b),true);});
for(const b of definitions)test(`${b.id}: door passes and solid windows/walls block`,()=>{
 const grid=collisionFor({...zone,colliders:wallColliders(b)}),start=toWorld(b,{x:0,z:b.footprint.z/2+1}),move=toWorld({...b,position:{x:0,z:0}},{x:0,z:-1});let p=start;
 for(let i=0;i<10;i++){p=grid.move(p,move,.3,zone.bounds);assert.ok(grid.clear(p));}assert.ok(toLocal(b,p).z<b.footprint.z/2-1);assert.ok(containsBuilding(b,p));
 p=toWorld(b,{x:b.footprint.x/2+1,z:-2});const sideways=toWorld({...b,position:{x:0,z:0}},{x:-1,z:0});for(let i=0;i<10;i++)p=grid.move(p,sideways,.3,zone.bounds);assert.ok(toLocal(b,p).x>=b.footprint.x/2+.39);assert.ok(grid.clear(p));
});
test('renderer wall rectangles leave real door and window holes',()=>{
 for(const b of definitions)for(const o of [b.door,...b.windows])for(const panel of wallPanels(b,o.side))assert.ok(!(Math.abs(panel.along-o.position.along)<(panel.width+o.size.width)/2-1e-7&&Math.abs(panel.y-o.position.y)<(panel.height+o.size.height)/2-1e-7),'wall fills an aperture');
});
test('invalid floors, openings, colors and references are rejected',()=>{
 for(const mutate of [b=>b.floors=2,b=>b.door.size.width=.7,b=>b.door.position.y+=.1,b=>b.windows[0]=b.windows[1],b=>b.windows[0].position.y=.2,b=>b.yaw=Infinity,b=>b.interior_light_color='yellow']){const b=structuredClone(definitions[0]);mutate(b);assert.throws(()=>validateBuilding(b));}
 assert.throws(()=>assembleBuildings({...zone,building_ids:['missing']},definitions));
});
test('camera retracts to the player and remains inside at every orbit angle',()=>{
 for(const b of definitions){const player=toWorld(b,{x:0,z:0}),target={...player,y:1};for(let angle=0;angle<Math.PI*2;angle+=.1){const desired={x:player.x+12*Math.sin(angle),y:8,z:player.z+12*Math.cos(angle)},camera=constrainCamera(zone,player,target,desired);assert.ok(containsBuilding(b,camera,b.wall_thickness+.14));assert.ok(camera.y<=b.height-.24);assert.ok(camera.y>1);}}
 const b=definitions[0],player=toWorld(b,{x:b.footprint.x/2+1,z:0}),camera=constrainCamera(zone,player,{...player,y:1},{x:b.position.x,y:1.5,z:b.position.z});assert.ok(toLocal(b,camera).x>b.footprint.x/2);
});
test('shared doors animate for either player and roofs/walls fade with a bounded light pool',()=>{
 const rooms=new BuildingRooms(zone),b=definitions[0],p={...b.position},door=doorPosition(b);for(let i=0;i<20;i++)rooms.update({phase:'night'},p,[{position:p},{position:door}],{...p,y:2},.1,'low');
 const room=rooms.rooms[0];assert.ok(room.open>.99);assert.ok(room.roof.material.opacity<.04);assert.ok([...room.walls.values()].some(w=>w.material.opacity<.13));assert.equal(rooms.lights.length,4);assert.ok(rooms.root.userData.dynamicLights<=2);assert.equal(room.group.getObjectByName('window_glass').material.depthWrite,false);
 rooms.update({phase:'night'},p,[],{...p,y:2},.1,'high');assert.ok(rooms.root.userData.dynamicLights<=4);rooms.dispose();assert.equal(rooms.rooms.length,0);
});
