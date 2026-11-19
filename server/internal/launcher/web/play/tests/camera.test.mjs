import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import * as THREE from '../vendor/three.module.js';
import {Renderer} from '../render.js';

const source=await readFile(new URL('../render.js',import.meta.url),'utf8');
function camera() {
  const handlers={},windowHandlers={},captures=new Set(),renderer=Object.create(Renderer.prototype);
  const canvas={addEventListener:(name,fn)=>handlers[name]=fn,setPointerCapture:id=>captures.add(id),hasPointerCapture:id=>captures.has(id),releasePointerCapture:id=>captures.delete(id)};
  const defaults=source.slice(source.indexOf('this.topDown=false;'),source.indexOf('this.characters='));
  const events=source.slice(source.indexOf('this.events=new AbortController();'),source.indexOf("canvas.addEventListener('webglcontextlost'"));
  vm.runInNewContext(`(function(canvas){${defaults}${events}}).call(renderer,canvas)`,{THREE,AbortController,renderer,canvas,window:{addEventListener:(name,fn)=>windowHandlers[name]=fn}});
  const event=(pointerId,clientX,clientY,button=0)=>({pointerId,clientX,clientY,button,preventDefault(){}});
  return {renderer,handlers,windowHandlers,captures,event};
}
test('default camera sits 5m behind and 2.2m above the ground, aimed at the chest',()=>{
  const {renderer}=camera();renderer.target=new THREE.Vector3(10,1,20);renderer.camera=new THREE.PerspectiveCamera();
  const pose=source.slice(source.indexOf('this.camera.position.set(this.target.x+'),source.indexOf('const camera=this.topDown?'));
  vm.runInNewContext(`(function(){${pose}}).call(renderer)`,{renderer,Math});
  assert.ok(renderer.camera.position.distanceTo(new THREE.Vector3(10,2.2,25))<1e-10);
  const aim=renderer.camera.getWorldDirection(new THREE.Vector3()),expected=renderer.target.clone().sub(renderer.camera.position).normalize();assert.ok(aim.distanceTo(expected)<1e-10);
});
test('mouse and one-finger drag orbit beyond 360°, ignore a second pointer and release capture on blur',()=>{
  for(const pointerId of [1,7]){
    const h=camera();h.handlers.pointerdown(h.event(pointerId,1300,10));h.handlers.pointerdown(h.event(pointerId+1,500,50));
    h.handlers.pointermove(h.event(pointerId+1,0,50));assert.equal(h.renderer.yaw,0);
    h.handlers.pointermove(h.event(pointerId,0,50));assert.ok(h.renderer.yaw>2*Math.PI);assert.ok(h.renderer.pitch>.23);
    h.windowHandlers.blur();assert.equal(h.renderer.drag,null);assert.equal(h.captures.size,0);
    h.handlers.pointermove(h.event(pointerId,100,100));assert.equal(h.renderer.yaw,7.8);
  }
});
test('wheel, buttons and controller zoom share 3–12m bounds',()=>{
  const h=camera();h.handlers.wheel({deltaY:-1000,preventDefault(){}});assert.equal(h.renderer.distance,3);
  h.handlers.wheel({deltaY:1000,preventDefault(){}});assert.equal(h.renderer.distance,12);
  h.renderer.zoom(-100);assert.equal(h.renderer.distance,3);h.renderer.zoom(100);assert.equal(h.renderer.distance,12);
});
test('top-down preserves its north-up controls and returning to 3D preserves yaw',()=>{
  const h=camera();h.renderer.yaw=1.2;h.renderer.topDown=true;
  h.handlers.pointerdown(h.event(1,100,100));h.handlers.pointermove(h.event(1,10,120));assert.equal(h.renderer.yaw,1.2);
  assert.deepEqual(h.renderer.movement(0,-1),{x:0,z:-1});h.renderer.topDown=false;
  assert.ok(Math.abs(h.renderer.movement(0,-1).x+Math.sin(1.2))<1e-10);
});
