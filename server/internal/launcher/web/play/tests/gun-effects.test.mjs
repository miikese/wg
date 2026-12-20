import test from 'node:test';
import assert from 'node:assert/strict';
import * as THREE from '../vendor/three.module.js';
import {GunEffects} from '../gun-effects.js';

test('muzzle flash pins to the muzzle point, light decays, smoke drifts',()=>{
  const scene=new THREE.Scene(),camera=new THREE.PerspectiveCamera();
  const fx=new GunEffects(scene,camera);
  const origin=new THREE.Vector3(1,1.5,-2),forward=new THREE.Vector3(0,0,-1);
  fx.muzzle(origin,forward,1000);
  const flash=fx.flashes.find(f=>f.mesh.visible);
  assert.ok(flash,'flash spawns');
  assert.ok(flash.mesh.position.distanceTo(origin)<1e-9,'flash pinned to socket, not player centre');
  assert.ok(fx.puffs.some(p=>p.mesh.visible),'muzzle smoke spawns');
  const light=fx.lights.find(l=>l.light.visible);
  assert.ok(light&&light.light.intensity>0,'muzzle light on');
  const puff=fx.puffs.find(p=>p.mesh.visible);
  fx.update(1016,.016);
  assert.ok(puff.mesh.position.distanceTo(origin)>0,'smoke drifts away from the muzzle');
  fx.update(1060,.01);
  assert.ok(fx.flashes.every(f=>!f.mesh.visible),'flash expires within 50 ms');
  fx.update(1080,.01);
  assert.ok(fx.lights.every(l=>!l.light.visible),'light decays to nothing by 70 ms');
  fx.dispose();
  assert.equal(scene.children.length,0,'pool root removed on dispose');
});

test('shell casings eject, fall, rest on the ground and expire in the pool',()=>{
  const scene=new THREE.Scene(),camera=new THREE.PerspectiveCamera();
  const fx=new GunEffects(scene,camera);
  for(let i=0;i<40;i++)fx.casing(new THREE.Vector3(0,1.5,0),1000+i);
  const live=fx.casings.filter(c=>c.mesh.visible);
  assert.equal(live.length,16,'pool caps at 16 casings under sustained fire');
  const shell=live[0],y0=shell.mesh.position.y;
  for(let t=1016;t<=2100;t+=16)fx.update(t,.016);
  assert.ok(shell.mesh.position.y<y0,'casing falls under gravity');
  assert.ok(shell.mesh.position.y>=.0099&&shell.mesh.position.y<.35,'casing is on the ground plane (bouncing low), got '+shell.mesh.position.y);
  fx.update(3400,.016);
  assert.ok(fx.casings.every(c=>!c.mesh.visible),'casings expire after their lifetime');
  fx.dispose();
});
