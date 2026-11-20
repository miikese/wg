import test from 'node:test';
import assert from 'node:assert/strict';
import {HeldActions} from '../controls.js';
import {movementScale,safeSettings} from '../shooter.js';
import {readFile} from 'node:fs/promises';

test('four independent fingers hold movement actions, look, fire and aim without cancelling each other',()=>{
 const actions=new HeldActions();actions.set('fire',3,true);actions.set('aim',4,true);actions.set('sprint',1,true);actions.set('crouch',5,true);
 actions.set('aim',4,false);assert.equal(actions.held('fire'),true);assert.equal(actions.held('sprint'),true);assert.equal(actions.held('crouch'),true);
 actions.set('fire','mouse',true);actions.set('fire',3,false);assert.equal(actions.held('fire'),true);actions.reset();assert.equal(actions.held('fire'),false);
});
test('movement modes remain under the authoritative cap and aim and crouch override sprint',()=>{
 const actions=new HeldActions(),config={walk:.45,run:.8,sprint:1,crouch:.32,aim:.48};assert.equal(movementScale(actions,config),.8);
 actions.set('sprint',1,true);assert.equal(movementScale(actions,config),1);actions.set('aim',2,true);assert.equal(movementScale(actions,config),.48);actions.set('crouch',3,true);assert.equal(movementScale(actions,config),.32);
});
test('settings bound graphics, sensitivity, frame caps and mobile control placement',()=>{
 const settings=safeSettings({fov:500,sensitivity:-1,touchSize:9,touchLeft:40,quality:'ultra',frameLimit:999},true);
 assert.equal(settings.fov,100);assert.equal(settings.sensitivity,.2);assert.equal(settings.touchSize,1.4);assert.equal(settings.touchLeft,20);assert.equal(settings.quality,'low');assert.equal(settings.frameLimit,30);
});
test('original operator is a self contained skinned glTF with all authored action clips inside the mobile triangle budget',async()=>{
 const bytes=await readFile(new URL('../assets/characters/operators/outrider.glb',import.meta.url));assert.equal(bytes.readUInt32LE(0),0x46546c67);
 const gltf=JSON.parse(bytes.subarray(20,20+bytes.readUInt32LE(12)).toString());assert.equal(gltf.skins[0].joints.length,16);
 const names=new Set(gltf.animations.map(a=>a.name));for(const name of ['idle','walk','run','sprint','forward_left','forward_right','backward','strafe_left','strafe_right','jump','land','crouch','stand','slide','reload','aim','ads','fire','switch','melee','damage','death','victory'])assert.ok(names.has(name),name);
 assert.ok(gltf.meshes[0].primitives.every(p=>p.attributes.JOINTS_0!==undefined&&p.attributes.WEIGHTS_0!==undefined));
 const triangles=gltf.meshes[0].primitives.reduce((sum,p)=>sum+gltf.accessors[p.indices].count/3,0);assert.ok(triangles>4000&&triangles<6000);assert.equal(gltf.images[0].mimeType,'image/png');
 const native=await readFile(new URL('../../../../../../client/assets/operators/outrider.glb',import.meta.url));assert.deepEqual(native,bytes);
});

test('held fire runs on the input clock without render frames and respects client request pacing',async()=>{
 const {Shooter}=await import('../shooter.js');const shooter=Object.create(Shooter.prototype),sent=[];
 shooter.model={zoneID:'hub',content:{world:{zones:[{training:{weapons:[{id:'ar4',interval_ms:110,magazine:30}]}}]}}};
 shooter.actions=new HeldActions();shooter.actions.set('fire','finger',true);shooter.controls={pad:{armed:false}};shooter.renderer={yaw:0,pitch:0};shooter.blocked=()=>false;shooter.nextRequest=0;shooter.reloadUntil=0;shooter.send=(type,body)=>sent.push({type,...body});
 for(let now=1000;now<=2000;now+=50)shooter.input(now);
 assert.equal(sent.length,7);assert.ok(sent.every(m=>m.type==='combat'&&m.combat.action==='fire'));
 shooter.actions.set('fire','finger',false);shooter.input(2200);assert.equal(sent.length,7);
});
