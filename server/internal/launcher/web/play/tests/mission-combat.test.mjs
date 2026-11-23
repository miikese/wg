import test from 'node:test';
import assert from 'node:assert/strict';
import {WorldModel} from '../model.js';
import {Shooter} from '../shooter.js';
import {CombatFeedback} from '../combat-feedback.js';

test('combat mission frames replicate hostile actors and authoritative player death',()=>{
  const zone={id:'hub',speed:6,bounds:{min:{x:-20,z:-20},max:{x:20,z:20}}};
  const model=new WorldModel({world:{zones:[zone]}});model.selfID='owned';
  const state={run_id:'run',mission_id:'urban_patrol',lifecycle:'running',last_seq:0,tick:1,role:'operator',zone,position:{x:0,z:4},objectives:[{id:'clear',kind:'eliminate',dependencies:[],roles:['operator'],state:'available',position:{x:0,z:0},radius:2}],health:{active:true,hp:100,dead:false},combat:{loadout:{weapon:'ar4'}},enemies:[{id:'enemy:guard',kind:'guard',name:'Patrol',position:{x:0,z:0},health:{active:true,hp:75},equipment:{weapon:'ar4'}}]};
  model.missionState(state);
  assert.ok(model.entities.has('enemy:guard'));assert.equal(model.entities.get('owned').health.hp,100);assert.ok(model.canMove());
  model.missionState({...state,tick:2,health:{active:true,hp:0,dead:true}});assert.equal(model.canMove(),false);assert.equal(model.input({x:1,z:0}),null);
});

test('authoritative death discards unacknowledged movement without rewinding its input sequence',()=>{
  const zone={id:'hub',speed:6,bounds:{min:{x:-20,z:-20},max:{x:20,z:20}}};
  const model=new WorldModel({world:{zones:[zone]}},()=>1000);
  model.snapshot({self_id:'self',zone_id:'hub',tick:0,last_seq:0,entities:[{id:'self',position:{x:0,z:0},health:{active:true,hp:100,maximum:100}}]});
  model.input({x:1,z:0});assert.equal(model.pending.length,1);
  model.delta({zone_id:'hub',tick:1,last_seq:0,updated:[{id:'self',position:{x:0,z:0},health:{active:true,hp:0,dead:true}}]});
  assert.equal(model.pending.length,0);assert.equal(model.seq,1);assert.deepEqual(model.position,{x:0,z:0});
});

test('a new mission resets damage sequence ownership before its first accepted hit',()=>{
  const shooter={model:{mission:{run_id:'new-run'},zoneID:'mission:new-run'},scope:'hub',state:{shots:20},feedback:new CombatFeedback(),renderer:{},weapon:{recoil:0},flash(){},sound(){},rangeTargets:new Map()};
  Shooter.prototype.receive.call(shooter,{shots:1,damage:25,hit:'enemy:body',hit_zone:'body',reload_ms:0},1000);
  assert.equal(shooter.feedback.text,'25 BODY');assert.equal(shooter.scope,'new-run');
});
