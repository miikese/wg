import test from 'node:test';import assert from 'node:assert/strict';
import {stick, PadState, BrowserControls} from '../controls.js';

function pad(axes=[0,0,0,0], pressed=[]) {return {index:0,id:'Test pad',connected:true,mapping:'standard',axes,buttons:Array.from({length:16},(_,i)=>({pressed:pressed.includes(i),value:pressed.includes(i)?1:0}))};}
function armed() {const state=new PadState();state.sample([pad()],true,0);return state;}

test('radial deadzones reject drift, preserve analog speed and bound diagonal intent',()=>{
  assert.deepEqual(stick(.05,-.08),{x:0,z:0});assert.deepEqual(stick(NaN,1),{x:0,z:0});
  const partial=stick(.5,0);assert.ok(partial.x>0&&partial.x<.5);
  const diagonal=stick(1,1);assert.ok(Math.abs(Math.hypot(diagonal.x,diagonal.z)-1)<1e-9);
});
test('standard controllers produce camera and movement vectors; held buttons trigger once',()=>{
  const state=armed(),sample=state.sample([pad([.8,-.8,.7,0],[0])],true,50);
  assert.ok(sample.move.x>0&&sample.move.z<0);assert.ok(sample.look.x>0);assert.ok(sample.actions.includes('confirm'));
  assert.ok(!state.sample([pad([0,0,0,0],[0])],true,100).actions.includes('confirm'));
  state.sample([pad()],true,150);assert.ok(state.sample([pad([0,0,0,0],[0])],true,200).actions.includes('confirm'));
});
test('blur, disconnect and controller changes stop motion until controls return to neutral',()=>{
  const state=armed();state.sample([pad([1,0,0,0],[0])],true,50);
  assert.deepEqual(state.sample([pad([1,0,0,0],[0])],false,100).move,{x:0,z:0});
  assert.deepEqual(state.sample([pad([1,0,0,0],[0])],true,150).move,{x:0,z:0});
  state.sample([pad()],true,200);assert.ok(state.sample([pad([1,0,0,0])],true,250).move.x>0);
  assert.equal(state.sample([],true,300).connected,false);
  assert.deepEqual(state.sample([pad([1,0,0,0])],true,350).move,{x:0,z:0});
  state.sample([pad()],true,400);const other=pad([1,0,0,0]);other.id='Other';assert.deepEqual(state.sample([other],true,450).move,{x:0,z:0});
});
test('D-pad menu navigation repeats with a delay and ignores unmapped controllers',()=>{
  const state=armed();assert.deepEqual(state.sample([pad([0,0,0,0],[13])],true,50).actions,['next']);
  assert.deepEqual(state.sample([pad([0,0,0,0],[13])],true,200).actions,[]);
  assert.deepEqual(state.sample([pad([0,0,0,0],[13])],true,450).actions,['next']);
  const unknown=pad();unknown.mapping='';assert.equal(state.sample([unknown],true,500).connected,false);
});
test('touch capture is independent, cancels cleanly and combined inputs stay normalized',()=>{
  const handlers={},knob={style:{}},captures=new Set();let stopped=0;
  const joystick={querySelector:()=>knob,addEventListener:(n,fn)=>handlers[n]=fn,getBoundingClientRect:()=>({left:0,top:0,width:100,height:100}),setPointerCapture:id=>captures.add(id),hasPointerCapture:id=>captures.has(id),releasePointerCapture:id=>captures.delete(id)};
  const controls=new BrowserControls(joystick,()=>stopped++);
  const event=(id,x,y)=>({pointerId:id,button:0,clientX:x,clientY:y,preventDefault(){}});
  handlers.pointerdown(event(1,82,50));handlers.pointerdown(event(2,18,50));assert.equal(controls.pointer,1);
  assert.equal(controls.touch.x,1);assert.ok(Math.hypot(...Object.values(controls.movement(1,1)))<=1);
  handlers.pointercancel(event(2,0,0));assert.equal(stopped,0);
  handlers.pointercancel(event(1,0,0));assert.equal(stopped,1);assert.deepEqual(controls.touch,{x:0,z:0});assert.equal(captures.size,0);
});
