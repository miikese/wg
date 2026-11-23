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
 for(const clip of gltf.animations){const targets=new Set();for(const channel of clip.channels){const key=channel.target.node+':'+channel.target.path;assert.ok(!targets.has(key),'duplicate animation channel '+clip.name);targets.add(key);}}
 for(const slot of ['head','top','bottom','shoes','accessory'])assert.ok(gltf.materials.some(m=>m.name==='operator_'+slot),'wardrobe material '+slot);
 const names=new Set(gltf.animations.map(a=>a.name));for(const name of ['idle','walk','run','sprint','forward_left','forward_right','backward','strafe_left','strafe_right','jump','land','crouch','crouch_idle','dodge','stand','slide','reload','aim','ads','fire','switch','melee','damage','death','victory'])assert.ok(names.has(name),name);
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
 shooter.actions.set('fire','finger',false);shooter.input(2200);assert.equal(sent.length,8);assert.equal(sent.at(-1).combat.action,'release');assert.equal(sent.filter(m=>m.combat.action==='fire').length,7);
});

test('fast weapon polling follows a 110 ms rifle cadence without 50 ms quantization',async()=>{
 const {Shooter}=await import('../shooter.js'),shooter=Object.create(Shooter.prototype),times=[];
 shooter.model={zoneID:'hub',content:{world:{zones:[{training:{weapons:[{id:'ar4',interval_ms:110,magazine:30}]}}]}}};
 shooter.actions=new HeldActions();shooter.actions.set('fire','mouse',true);shooter.controls={pad:{armed:false}};shooter.renderer={yaw:0,pitch:0};shooter.blocked=()=>false;shooter.nextRequest=0;shooter.reloadUntil=0;
 let now=0;shooter.send=(type,body)=>{assert.equal(body.combat.action,'fire');times.push(now);};
 for(now=0;now<1000;now+=16)shooter.input(now);
 assert.equal(times.length,9);
 for(let i=1;i<times.length;i++){assert.ok(times[i]-times[i-1]>=110);assert.ok(times[i]-times[i-1]<=126);}
});

test('imported operator paints owned slots without mutating other actors and retains the wave action',async()=>{
 const THREE=await import('../vendor/three.module.js'),{GLTFLoader}=await import('../vendor/GLTFLoader.js'),{CharacterLibrary}=await import('../characters.js');
 const bytes=await readFile(new URL('../assets/characters/operators/outrider.glb',import.meta.url));
 const loader=new GLTFLoader();loader.register(()=>({name:'TEST_LOCAL_TEXTURE',loadTexture:async()=>new THREE.Texture()}));
 const asset=await loader.parseAsync(bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength),'');
 const library=new CharacterLibrary({loadAssets:false,operator:'operators/outrider',gaitSpeeds:{sprint:6,walk:2.4,run:4.8,crouch:1.92}});library.asset=async key=>key===library.operator?asset:null;
 const owner=library.create({top:'wardrobe/top/street_tee'},[],'owner'),observer=library.create({},[],'observer');
 await new Promise(resolve=>setTimeout(resolve,0));
 const material=(root,name)=>{let found;root.traverse(mesh=>{if(mesh.material?.name===name)found=mesh.material;});return found;};
 assert.equal(owner.loaded.length,1);assert.equal(observer.loaded.length,1);
 const source=material(asset.scene,'operator_top'),painted=material(owner.loaded[0],'operator_top');
 assert.notEqual(painted,source);assert.equal(material(observer.loaded[0],'operator_top'),source);assert.notEqual(painted.color.getHexString(),source.color.getHexString());
 assert.equal(material(owner.loaded[0],'operator_bottom'),material(observer.loaded[0],'operator_bottom'));
 owner.operatorState={};owner.wave(1000);owner.update(.05,2,0,1100);assert.equal(owner.root.userData.animation,'wave');
 owner.operatorState={crouch:true};owner.speed=0;owner.update(.05,0,0,3100);assert.equal(owner.root.userData.animation,'crouch_idle');
 owner.operatorState={sprint:true};owner.speed=7.2;owner.update(.05,7.2,0,3200);assert.equal(owner.root.userData.animation,'sprint');assert.ok(Math.abs(owner.actions[0].actions.sprint.getEffectiveTimeScale()-1.2)<1e-6);
 owner.operatorState={slide:true};owner.update(.05,5,0,3300);assert.equal(owner.root.userData.animation,'slide');assert.equal(owner.actions[0].actions.slide.getClip().duration,.75);
 library.dispose();const geometries=new Set(),materials=new Set();asset.scene.traverse(mesh=>{if(mesh.isMesh){geometries.add(mesh.geometry);materials.add(mesh.material);mesh.skeleton?.dispose();}});for(const geometry of geometries)geometry.dispose();for(const mat of materials){mat.map?.dispose();mat.dispose();}
});
