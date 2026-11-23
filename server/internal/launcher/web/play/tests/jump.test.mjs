import test from 'node:test';
import assert from 'node:assert/strict';
import {advanceFlight,groundedFlight,WorldModel} from '../model.js';
import {PadState} from '../controls.js';
import {Renderer} from '../render.js';
import {CharacterLibrary} from '../characters.js';
import {zone} from './room-fixture.mjs';

const config={speed:6,gravity:20};
function modelAt() {
  let now=1000;
  const model=new WorldModel({world:{zones:[{...zone,jump:config}],clock:{}}},()=>now);
  model.snapshot({zone_id:'hub',self_id:'self',last_seq:0,tick:0,entities:[{id:'self',position:{x:0,z:0},flight:groundedFlight()}]});
  return {model,time:value=>now=value};
}
test('jump follows the authored arc, lands, and airborne presses cannot boost height',()=>{
  let f=advanceFlight(groundedFlight(),true,config);
  assert.equal(f.height,.275);assert.equal(f.velocity,5);
  for(let tick=2;tick<=6;tick++)f=advanceFlight(f,true,config);
  assert.ok(Math.abs(f.height-.9)<1e-9);assert.equal(f.velocity,0);
  for(let tick=7;tick<=13;tick++)f=advanceFlight(f,false,config);
  assert.deepEqual(f,groundedFlight());
  assert.deepEqual(advanceFlight(f,true,undefined),groundedFlight());
});
test('jump uses input intent and reconciles flight with unacknowledged movement',()=>{
  const {model,time}=modelAt();
  const jump=model.input({x:1,z:0},true);
  assert.deepEqual(Object.keys(jump).sort(),['jump','move','seq','type','version']);
  assert.equal(jump.jump,true);assert.equal(model.flight.height,.275);
  model.input({x:1,z:0});
  model.delta({zone_id:'hub',tick:1,last_seq:jump.seq,self_position:{x:.3,z:0},self_flight:{height:.275,velocity:5}});
  assert.equal(model.pending.length,1);assert.ok(Math.abs(model.flight.height-.5)<1e-9);
  // Enabled tactical zones restrict airborne legacy movement to the run cap.
  assert.ok(Math.abs(model.position.x-.54)<1e-9);
  time(1025);assert.ok(model.renderFlight(model.entities.get('self')).height>model.flight.height);
  model.delta({zone_id:'hub',tick:2,last_seq:model.seq,self_position:{x:.6,z:0},self_flight:groundedFlight()});
  assert.deepEqual(model.flight,groundedFlight());
  model.input({x:0,z:0},true);model.disconnect();assert.deepEqual(model.flight,groundedFlight());
});
test('remote heights interpolate and freeze; mission state publishes each participant flight',()=>{
  const {model,time}=modelAt();
  model.sample({id:'remote',position:{x:0,z:0},flight:{height:.2,velocity:5}});
  time(1200);model.sample({id:'remote',position:{x:1,z:0},flight:{height:.8,velocity:1}});
  time(1200);assert.equal(model.renderFlight(model.entities.get('remote')).height,.5);
  time(2500);assert.equal(model.renderFlight(model.entities.get('remote')).height,.8);
  model.missionState({run_id:'run',zone,position:{x:0,z:0},flight:{height:.5,velocity:4},last_seq:0,lifecycle:'running',objectives:[{state:'available'}],participants:[{character_id:'remote',position:{x:1,z:0},flight:{height:.6,velocity:3},role:'partner'}]});
  assert.equal(model.flight.height,.5);assert.equal(model.entities.get('remote').flight.height,.6);
  model.missionState({...model.mission,flight:groundedFlight(),participants:[],lifecycle:'success'});
  assert.deepEqual(model.flight,groundedFlight());assert.equal(model.input({x:0,z:0},true),null);
});
test('jump control is edge-triggered on R3 and requires neutral after inactive sampling',()=>{
  const pad=pressed=>({index:0,id:'Jump pad',mapping:'standard',connected:true,axes:[0,0,0,0],buttons:Array.from({length:16},(_,i)=>({pressed:pressed&&i===11,value:pressed&&i===11?1:0}))});
  const state=new PadState();state.sample([pad(false)],true,0);
  assert.deepEqual(state.sample([pad(true)],true,50).actions,['jump']);
  assert.deepEqual(state.sample([pad(true)],true,100).actions,[]);
  state.sample([pad(true)],false,150);assert.deepEqual(state.sample([pad(true)],true,200).actions,[]);
  state.sample([pad(false)],true,250);assert.deepEqual(state.sample([pad(true)],true,300).actions,['jump']);
});
test('renderer lifts the whole rig and its label without affecting horizontal speed',()=>{
  const library={create(){return {root:{},update(){},dispose(){}};}};
  const rig={update(...args){this.args=args;}};
  const position={set(x,y,z){Object.assign(this,{x,y,z});}};
  const entry={key:'[{},null]',group:{position,userData:{label:{style:{}}}},rig,last:{x:1,z:2}};
  const renderer={model:{selfID:'self',content:{world:{zones:[zone]}},renderFlight:()=>({height:.8,velocity:2}),renderYaw:()=>0},itemMetadata:null,avatars:new Map([['self',entry]]),characters:library};
  Renderer.prototype.avatar.call(renderer,{id:'self',name:'Jumper'}, {x:1,z:2},.05,1000);
  assert.equal(position.y,.8);assert.equal(rig.args[1],0);assert.equal(entry.group.userData.label.textContent,'You');
});

test('airborne rigs use a jump pose and restore their normal stance on landing',()=>{
  const library=new CharacterLibrary(),rig=library.create({});
  rig.update(.05,0,0,1000,null,{height:.8,velocity:2});
  assert.equal(rig.root.userData.animation,'jump');assert.equal(rig.body.position.y,0);
  assert.equal(rig.parts.legs[0].rotation.x,.25);assert.equal(rig.parts.arms[0].rotation.x,-.5);
  rig.update(.05,0,0,2000,null,groundedFlight());
  assert.equal(rig.root.userData.animation,'idle');assert.ok(Math.abs(rig.parts.legs[0].rotation.x)<1e-9);
  library.dispose();
});
