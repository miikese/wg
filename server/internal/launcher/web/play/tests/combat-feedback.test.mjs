import test from 'node:test';
import assert from 'node:assert/strict';
import {CombatFeedback,deathInputError} from '../combat-feedback.js';
import {HeldActions} from '../controls.js';
test('damage feedback requires a new accepted damaging shot and expires independently of movement',()=>{
  const feedback=new CombatFeedback();
  assert.equal(feedback.receive({shots:1,damage:25,hit:'target'},1000),true);
  assert.equal(feedback.text,'25 HIT');
  assert.equal(feedback.receive({shots:1,damage:25,hit:'target'},1100),false);
  assert.equal(feedback.hitUntil,1900);
  assert.equal(feedback.receive({shots:2,damage:0,hit:'protected'},1200),false);
  assert.equal(feedback.receive({shots:3,damage:100,hit:'enemy',hit_zone:'head',kills:1},1300),true);
  assert.equal(feedback.text,'100 ELIMINATED');
  feedback.health({active:true,hp:100},1400);feedback.health({active:true,hp:75},1500);
  assert.equal(feedback.hurtUntil,1950);
  feedback.health({active:true,hp:100},1600);assert.equal(feedback.hurtUntil,0);
});
test('tap sprint survives pointer release and does not cancel simultaneous fire',()=>{
  const actions=new HeldActions(),handlers={},element={addEventListener:(name,fn)=>handlers[name]=fn,setPointerCapture(){},setAttribute(){}};
  actions.bind(element,'sprint',{toggle:true});
  const event={button:0,pointerId:1,preventDefault(){}};
  handlers.pointerdown(event);handlers.pointerup(event);
  actions.set('fire',2,true);assert.ok(actions.held('sprint')&&actions.held('fire'));
  handlers.pointerdown(event);assert.ok(!actions.held('sprint')&&actions.held('fire'));
  actions.toggle('sprint');actions.reset();assert.ok(!actions.held('sprint')&&!actions.held('fire'));
});

test('health loss accumulates accepted hits, scales to maximum HP and settles without healing',()=>{
  const feedback=new CombatFeedback();
  feedback.health({active:true,hp:200,maximum:200},1000);
  feedback.health({active:true,hp:175,maximum:200},1100);
  feedback.health({active:true,hp:125,maximum:200},1200);
  let frame=feedback.healthFrame(1250,.1);
  assert.deepEqual(frame,{hp:125,maximum:200,trail:200,damage:75,low:false});
  for(let i=0;i<20;i++)frame=feedback.healthFrame(2000+i*100,.1);
  assert.ok(Math.abs(frame.trail-125)<.01);assert.equal(frame.hp,125);assert.equal(frame.damage,0);
  feedback.health({active:true,hp:0,maximum:200,dead:true},4200);
  assert.ok(feedback.healthFrame(4200,.1).low);
  feedback.health({active:true,hp:200,maximum:200},4300);
  assert.equal(feedback.healthFrame(4300,.1).damage,0);assert.equal(feedback.hurtUntil,0);
  feedback.health({active:false},4400);assert.equal(feedback.healthFrame(4400,.1).maximum,100);
});

test('joining wounded and protected or unchanged health never invents incoming damage',()=>{
  const feedback=new CombatFeedback();
  feedback.health({active:true,hp:25,maximum:100},1000);
  feedback.health({active:true,hp:25,maximum:100},1100);
  assert.equal(feedback.healthFrame(1100,.05).damage,0);assert.equal(feedback.hurtUntil,0);
  feedback.health({active:false},1200);assert.equal(feedback.healthFrame(1200,.05).low,false);
});

test('only in-flight movement rejected after authoritative death is a quiet HUD error',()=>{
  const error={code:'invalid_input',message:'invalid movement'};
  assert.equal(deathInputError(error,{dead:true}),true);
  assert.equal(deathInputError(error,{dead:false}),false);
  assert.equal(deathInputError({code:'invalid_input',message:'invalid combat'}, {dead:true}),false);
  assert.equal(deathInputError({code:'sequence',message:'invalid movement'}, {dead:true}),false);
});
