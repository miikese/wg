import {collisionFor} from './collision.js';
import {toWorld} from './building-layout.js';

const distance=(a,b)=>Math.hypot(a.x-b.x,a.z-b.z);
const finite=p=>p&&Number.isFinite(p.x)&&Number.isFinite(p.z);
const clamp=t=>Math.max(0,Math.min(1,t));

// Visual hints use public content; admission and every action step belong to Go.
export function traversalTargets(zone) {
 const radius=zone.player_radius||.4,targets=[];
 for(const b of zone.buildings||[])for(const [index,o] of b.windows.entries()) {
  const sill=o.position.y-o.size.height/2;
  if(!o.traversable||!o.open||o.size.width<Math.max(.8,radius*2)||o.size.height<1.15||sill<.6||sill>1.2||Math.abs(sill-o.sill_height)>1e-8||!finite(o.inside_landing)||!finite(o.outside_landing))continue;
  const outside=toWorld(b,o.outside_landing),inside=toWorld(b,o.inside_landing);
  for(let direction=0;direction<2;direction++)targets.push({id:`${b.id}:window:${index}:${direction}`,kind:'vault',start:direction?inside:outside,end:direction?outside:inside,start_height:0,end_height:0,peak:sill+.06,duration:.9});
 }
 for(const c of zone.colliders||[])if(c.mantle){const m=c.mantle;if(m.height!==c.height||m.height<.4||m.height>1.6||m.depth<=0||m.depth>4||!finite(m.start)||!finite(m.landing))continue;targets.push({id:c.id,kind:'mantle',start:m.start,end:m.landing,start_height:0,end_height:m.landing_height,peak:m.height+.06,duration:.7});}
 return targets;
}

export function nearbyTraversal(zone,position,yaw=0,height=0,targets=traversalTargets(zone)) {
 const radius=zone.player_radius||.4;
 return targets.filter(t=>{
  if(Math.abs(height-t.start_height)>1e-8||distance(position,t.start)>.8||distance(position,{x:(t.start.x+t.end.x)/2,z:(t.start.z+t.end.z)/2})>1.6)return false;
  const dx=t.end.x-t.start.x,dz=t.end.z-t.start.z;if((-Math.sin(yaw)*dx-Math.cos(yaw)*dz)/Math.hypot(dx,dz)<.4)return false;
  const landing=collisionFor({...zone,colliders:(zone.colliders||[]).filter(c=>c.height>t.end_height+1e-8)});
  return landing.clear(t.end,radius)&&collisionFor(zone).clear(position,radius);
 }).sort((a,b)=>distance(position,a.start)-distance(position,b.start)||a.id.localeCompare(b.id))[0]||null;
}

export function sampleTraversal(route,state) {
 const t=clamp(state.elapsed/route.duration),from=state.from||route.start;
 if(t<.25)return {position:{...from},height:route.start_height+(route.peak-route.start_height)*clamp(t/.25)};
 if(t>.75)return {position:{...route.end},height:route.peak+(route.end_height-route.peak)*clamp((t-.75)/.25)};
 const blend=clamp((t-.25)/.5);return {position:{x:from.x+(route.end.x-from.x)*blend,z:from.z+(route.end.z-from.z)*blend},height:route.peak};
}

export function traversalRequest(target) {return target?{version:1,type:'traverse',target_id:target.id}:null;}

export function groundAt(zone,position,height) {
 let ground=0;
 for(const c of zone.colliders||[])if(c.kind!=='building'&&c.height<=height+1e-8&&c.height>ground&&!collisionFor({...zone,colliders:[c]}).clear(position,zone.player_radius||.4))ground=c.height;
 for(const b of zone.buildings||[])if(b.roof?.climbable){const dx=position.x-b.position.x,dz=position.z-b.position.z,c=Math.cos(b.yaw),s=Math.sin(b.yaw),x=dx*c-dz*s,z=dx*s+dz*c,top=b.height+b.roof.thickness;if(top<=height+1e-8&&Math.abs(x)<=b.footprint.x/2-(zone.player_radius||.4)&&Math.abs(z)<=b.footprint.z/2-(zone.player_radius||.4))ground=Math.max(ground,top);}
 return ground;
}
