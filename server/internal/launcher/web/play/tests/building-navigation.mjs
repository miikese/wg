import {collisionFor} from '../collision.js';
const distance=(a,b)=>Math.hypot(a.x-b.x,a.z-b.z),delay=ms=>new Promise(r=>setTimeout(r,ms));
export function planWalk(zone,start,goal){
 const grid=collisionFor({...zone,player_radius:(zone.player_radius||.4)+.04}),actual=collisionFor(zone),step=.5,key=p=>`${p.x}:${p.z}`;
 // A real wall contact can overlap the planner's extra margin. Escape using
 // the actual player radius before following the route with added clearance.
 const edge=(a,b)=>{const d=distance(a,b);if(d<.001)return true;const solver=grid.clear(a)?grid:actual,end=solver.move(a,{x:(b.x-a.x)/d,z:(b.z-a.z)/d},d,zone.bounds);return distance(end,b)<.002;};
 const candidates=[];for(let x=-2;x<=2;x++)for(let z=-2;z<=2;z++)candidates.push({x:Math.round(start.x/step)*step+x*step,z:Math.round(start.z/step)*step+z*step});
 const seed=candidates.sort((a,b)=>distance(a,start)-distance(b,start)).find(p=>grid.clear(p)&&edge(start,p));if(!seed)throw new Error('No clear navigation start');
 const open=[{p:seed,g:0,f:distance(seed,goal)}],cost=new Map([[key(seed),0]]),previous=new Map(),positions=new Map([[key(seed),seed]]),closed=new Set();let end;
 for(let count=0;open.length&&count<50000;count++){
  open.sort((a,b)=>b.f-a.f);const n=open.pop(),k=key(n.p);if(closed.has(k))continue;closed.add(k);
  if(distance(n.p,goal)<.8&&edge(n.p,goal)){end=k;break;}
  for(const [x,z] of [[1,0],[-1,0],[0,1],[0,-1],[1,1],[1,-1],[-1,1],[-1,-1]]){
   const p={x:n.p.x+x*step,z:n.p.z+z*step},pk=key(p),g=n.g+step*Math.hypot(x,z);
   if(Math.abs(p.x)>60||Math.abs(p.z)>60||closed.has(pk)||g>=(cost.get(pk)??Infinity)||!grid.clear(p)||!edge(n.p,p))continue;
   cost.set(pk,g);previous.set(pk,k);positions.set(pk,p);open.push({p,g,f:g+distance(p,goal)});
  }
 }
 if(!end)throw new Error('No clear route to '+JSON.stringify(goal));const path=[goal];for(let k=end;k;k=previous.get(k))path.unshift(positions.get(k));path.unshift(start);
 const result=[path[0]];for(let i=1;i<path.length-1;i++){const a=result.at(-1),b=path[i],c=path[i+1];if(Math.abs((b.x-a.x)*(c.z-b.z)-(b.z-a.z)*(c.x-b.x))>.001)result.push(b);}result.push(goal);return result;
}
export function navigator(page,zone){
 const position=()=>page.messages.findLast(m=>m.self_position)?.self_position;
 let held=[];
 const setKeys=async keys=>{if(keys.join()===held.join())return;await page.eval(`(()=>{for(const key of ${JSON.stringify(held)})document.dispatchEvent(new KeyboardEvent('keyup',{code:'Key'+key.toUpperCase(),key,bubbles:true}));for(const key of ${JSON.stringify(keys)})document.dispatchEvent(new KeyboardEvent('keydown',{code:'Key'+key.toUpperCase(),key,bubbles:true}));})()`);held=keys;};
 return {position,async moveTo(goal,tolerance=.18){
  await page.eval(`document.getElementById('world').focus()`);const path=planWalk(zone,position(),goal);
  try{for(const target of path.slice(1)){const end=Date.now()+45000;while(distance(position(),target)>(target===goal?tolerance:.18)){if(Date.now()>end)throw new Error('Walk timeout '+JSON.stringify({target,actual:position()}));const p=position(),yaw=Number(await page.eval(`document.getElementById('world').dataset.cameraYaw`))||0,dx=target.x-p.x,dz=target.z-p.z,x=dx*Math.cos(yaw)-dz*Math.sin(yaw),z=dx*Math.sin(yaw)+dz*Math.cos(yaw),keys=[];if(Math.abs(x)>.1)keys.push(x>0?'d':'a');if(Math.abs(z)>.1)keys.push(z>0?'s':'w');await setKeys(keys);await delay(Math.max(35,Math.min(180,(distance(p,target)-.12)/zone.speed*1000)));await setKeys([]);await delay(300);}}
  }finally{await setKeys([]);await delay(300);}
 },async stop(){await setKeys([]);}};
}
