import test from 'node:test';
import assert from 'node:assert/strict';
import {CombatFeedback} from '../combat-feedback.js';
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
  feedback.health({active:true,hp:100},1600);assert.equal(feedback.hurtUntil,1950);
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
