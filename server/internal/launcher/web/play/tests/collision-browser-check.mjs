import assert from 'node:assert/strict';
import {collisionFor} from '../collision.js';

const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
export async function verifyHubCollision(page,content,check){
  const snapshot=page.messages.findLast(m=>m.type==='snapshot'),zone=content.world.zones.find(z=>z.id===snapshot.zone_id),grid=collisionFor(zone);
  function position(){return page.messages.findLast(m=>m.self_position)?.self_position;}
  async function hold(keys,ms){
    await page.eval(`new Promise(resolve=>{const keys=${JSON.stringify(keys)};for(const key of keys)document.dispatchEvent(new KeyboardEvent('keydown',{code:'Key'+key.toUpperCase(),key,bubbles:true}));setTimeout(()=>{for(const key of keys)document.dispatchEvent(new KeyboardEvent('keyup',{code:'Key'+key.toUpperCase(),key,bubbles:true}));resolve();},${ms});})`);
    await delay(400);assert.ok(grid.clear(position()),'authoritative player penetrated a solid');
  }
  async function moveTo(target){
    const deadline=Date.now()+45000;
    while(Date.now()<deadline){
      const p=position(),dx=target.x-p.x,dz=target.z-p.z,d=Math.hypot(dx,dz);if(d<.24)return;
      const keys=[];if(Math.abs(dx)>.14)keys.push(dx>0?'d':'a');if(Math.abs(dz)>.14)keys.push(dz>0?'s':'w');
      await hold(keys,Math.max(40,Math.min(250,d/zone.speed*700)));
    }
    throw new Error(`Could not reach ${JSON.stringify(target)}; actual ${JSON.stringify(position())}`);
  }
  const room=zone.buildings?.find(c=>c.id==='apartments_west'),b=room?{...room,size:room.footprint}:zone.colliders.find(c=>c.id==='apartments_west');assert.ok(b&&!(b.yaw||0),'axis-aligned acceptance building');
  const {x,z}=b.position,hx=b.size.x/2,hz=b.size.z/2,r=zone.player_radius;
  const near=(actual,expected)=>assert.ok(Math.abs(actual-expected)<.08,`${actual} expected ${expected}`);
  await page.eval(`document.getElementById('colliders-toggle').click()`);assert.equal(await page.eval(`document.getElementById('colliders-toggle').checked`),true);
  await moveTo({x:0,z});await moveTo({x:x+hx+1.5,z});await hold(['a'],600);near(position().x,x+hx+r);
  const east={...position()};await hold(['a','w'],500);near(position().x,east.x);assert.ok(position().z<east.z-1,'slide along east wall');
  await moveTo({x:x+hx+1.5,z:position().z});await moveTo({x:x+hx+1.5,z:z-hz-1.1});await moveTo({x,z:z-hz-1.1});await hold(['s'],600);near(position().z,z-hz-r);
  await moveTo({x,z:z-hz-1.1});await moveTo({x:x-hx-1.1,z:z-hz-1.1});await moveTo({x:x-hx-1.1,z});await hold(['d'],600);near(position().x,x-hx-r);
  await moveTo({x:x-hx-1.1,z});await moveTo({x:x-hx-1.1,z:z+hz+1.1});await moveTo({x:x-2,z:z+hz+1.1});await hold(['w'],600);near(position().z,z+hz+r);
  check('authoritative collision blocks a building from all four sides and slides along its wall');
  await moveTo({x:x-2,z:z+hz+1.1});await moveTo({x,z:z+hz+1.1});await hold(['w'],800);
  assert.ok(position().z<z+hz-.4,'doorway gap permits passage');if(!room)near(position().z,z+hz-b.gap.depth+r);
  const debug=await page.eval(`document.getElementById('fps-panel').textContent`),predicted=debug.match(/predicted: \((-?[\d.]+), (-?[\d.]+)\)/);assert.ok(predicted,'prediction debug');
  assert.ok(Math.hypot(Number(predicted[1])-position().x,Number(predicted[2])-position().z)<.1,'prediction rubber-banded at wall');
  for(const m of page.messages.filter(m=>m.self_position))assert.ok(grid.clear(m.self_position),'server path penetrated collider');
  check('doorway recess is clear, collider overlay works, and prediction settles at the server wall position');
}
