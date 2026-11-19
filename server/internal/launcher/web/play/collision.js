// Shared with world/collision.go. X then Z swept-circle movement, stable content
// order, and the same tolerances/step size keep prediction and server in agreement.
export const PLAYER_RADIUS=.4;
const EPS=1e-8;
const clamp=(v,min,max)=>Math.max(min,Math.min(max,v));
const local=(p,c,yaw=0)=>({x:(p.x-c.x)*Math.cos(yaw)-(p.z-c.z)*Math.sin(yaw),z:(p.x-c.x)*Math.sin(yaw)+(p.z-c.z)*Math.cos(yaw)});
const world=(p,c,yaw=0)=>({x:c.x+p.x*Math.cos(yaw)+p.z*Math.sin(yaw),z:c.z-p.x*Math.sin(yaw)+p.z*Math.cos(yaw)});

export function colliderParts(c) {
  if(!c.gap||c.shape==='circle')return [{position:{...c.position},size:c.size||{x:0,z:0},radius:c.radius||0,yaw:c.yaw||0}];
  const hx=c.size.x/2,hz=c.size.z/2,g=c.gap;
  let x0=g.offset-g.width/2,x1=g.offset+g.width/2,z0=-hz,z1=hz;
  if(g.side==='front')z0=hz-g.depth;
  if(g.side==='back')z1=-hz+g.depth;
  if(g.side==='left'){x0=-hx;x1=-hx+g.depth;z0=g.offset-g.width/2;z1=g.offset+g.width/2;}
  if(g.side==='right'){x0=hx-g.depth;x1=hx;z0=g.offset-g.width/2;z1=g.offset+g.width/2;}
  return [[-hx,x0,-hz,hz],[x1,hx,-hz,hz],[x0,x1,-hz,z0],[x0,x1,z1,hz]].filter(([a,b,c,d])=>b-a>EPS&&d-c>EPS).map(([a,b,d,e])=>({position:world({x:(a+b)/2,z:(d+e)/2},c.position,c.yaw),size:{x:b-a,z:e-d},radius:0,yaw:c.yaw||0}));
}
export function overlaps(part,point,radius=PLAYER_RADIUS) {
  const v=local(point,part.position,part.yaw);
  if(part.radius)return Math.hypot(v.x,v.z)<part.radius+radius-EPS;
  return Math.hypot(v.x-clamp(v.x,-part.size.x/2,part.size.x/2),v.z-clamp(v.z,-part.size.z/2,part.size.z/2))<radius-EPS;
}
function segmentBox(p,d,hx,hz) {
  let entry=-Infinity,exit=Infinity;
  for(const [v,delta,h] of [[p.x,d.x,hx],[p.z,d.z,hz]]){
    if(Math.abs(delta)<1e-15){if(Math.abs(v)>=h-EPS)return 1;continue;}
    let a=(-h-v)/delta,b=(h-v)/delta;if(a>b)[a,b]=[b,a];entry=Math.max(entry,a);exit=Math.min(exit,b);
  }
  return entry>exit||exit<=EPS||entry>=1?1:Math.max(0,entry);
}
function segmentCircle(p,d,radius) {
  const a=d.x*d.x+d.z*d.z;if(a===0)return 1;
  const b=p.x*d.x+p.z*d.z,c=p.x*p.x+p.z*p.z-radius*radius,disc=b*b-a*c;
  if(disc<=1e-12*a*radius*radius||b>=0)return 1;
  const entry=(-b-Math.sqrt(disc))/a;return entry < -EPS||entry>=1?1:Math.max(0,entry);
}
function contact(part,start,end,radius) {
  const v=local(start,part.position,part.yaw),finish=local(end,part.position,part.yaw),d={x:finish.x-v.x,z:finish.z-v.z};
  if(part.radius)return segmentCircle(v,d,part.radius+radius);
  const hx=part.size.x/2,hz=part.size.z/2;
  let t=Math.min(segmentBox(v,d,hx+radius,hz),segmentBox(v,d,hx,hz+radius));
  for(const x of [-hx,hx])for(const z of [-hz,hz])t=Math.min(t,segmentCircle({x:v.x-x,z:v.z-z},d,radius));
  return t;
}
function aabb(part) {
  const c=Math.abs(Math.cos(part.yaw)),s=Math.abs(Math.sin(part.yaw));
  const hx=part.radius||(part.size.x*c+part.size.z*s)/2,hz=part.radius||(part.size.x*s+part.size.z*c)/2;
  return {min:{x:part.position.x-hx,z:part.position.z-hz},max:{x:part.position.x+hx,z:part.position.z+hz}};
}
export class CollisionGrid {
  constructor(colliders=[],radius=PLAYER_RADIUS,cellSize=8){
    this.radius=radius||PLAYER_RADIUS;this.cellSize=cellSize||8;this.parts=colliders.flatMap(colliderParts);this.cells=new Map();
    this.parts.forEach((part,i)=>{const b=aabb(part);for(let x=Math.floor(b.min.x/this.cellSize);x<=Math.floor(b.max.x/this.cellSize);x++)for(let z=Math.floor(b.min.z/this.cellSize);z<=Math.floor(b.max.z/this.cellSize);z++){const key=`${x}:${z}`;if(!this.cells.has(key))this.cells.set(key,[]);this.cells.get(key).push(i);}});
  }
  query(start,end,radius){
    const ids=new Set();for(let x=Math.floor((Math.min(start.x,end.x)-radius)/this.cellSize);x<=Math.floor((Math.max(start.x,end.x)+radius)/this.cellSize);x++)for(let z=Math.floor((Math.min(start.z,end.z)-radius)/this.cellSize);z<=Math.floor((Math.max(start.z,end.z)+radius)/this.cellSize);z++)for(const i of this.cells.get(`${x}:${z}`)||[])ids.add(i);
    return [...ids].sort((a,b)=>a-b);
  }
  clear(p,radius=this.radius){return this.query(p,p,radius).every(i=>!overlaps(this.parts[i],p,radius));}
  axis(start,end){
    let t=1;for(const i of this.query(start,end,this.radius))t=Math.min(t,contact(this.parts[i],start,end,this.radius));
    const dx=end.x-start.x,dz=end.z-start.z;if(t<1)t=Math.max(0,t-EPS/Math.max(Math.hypot(dx,dz),EPS));
    return {x:start.x+dx*t,z:start.z+dz*t};
  }
  move(p,move,distance,bounds){
    const length=Math.hypot(move.x,move.z),scale=length>1?1/length:1,dx=move.x*scale*distance,dz=move.z*scale*distance;
    if(dx===0&&dz===0)return {x:clamp(p.x,bounds.min.x,bounds.max.x),z:clamp(p.z,bounds.min.z,bounds.max.z)};
    if(!this.parts.length)return {x:clamp(p.x+dx,bounds.min.x,bounds.max.x),z:clamp(p.z+dz,bounds.min.z,bounds.max.z)};
    const steps=Math.max(1,Math.ceil(Math.max(Math.abs(dx),Math.abs(dz))/(this.radius*.5)));p={...p};
    for(let i=0;i<steps;i++){p=this.axis(p,{x:clamp(p.x+dx/steps,bounds.min.x,bounds.max.x),z:p.z});p=this.axis(p,{x:p.x,z:clamp(p.z+dz/steps,bounds.min.z,bounds.max.z)});}
    return p;
  }
}
// One immutable index per content zone; no rebuild in prediction/replay loops.
export function collisionFor(zone){return new CollisionGrid(zone.colliders,zone.player_radius,zone.collision_cell_size);}

function intersectsRoad(part,road,margin){
  const hx=road.size.x/2+margin,hz=road.size.z/2+margin;
  if(part.radius)return overlaps({position:road.position,size:{x:hx*2,z:hz*2},yaw:0},part.position,part.radius);
  const dx=part.position.x-road.position.x,dz=part.position.z-road.position.z,c=Math.cos(part.yaw),s=Math.sin(part.yaw);
  for(const [x,z] of [[1,0],[0,1],[c,-s],[s,c]]){
    const gap=Math.abs(dx*x+dz*z),a=hx*Math.abs(x)+hz*Math.abs(z),b=part.size.x/2*Math.abs(x*c-z*s)+part.size.z/2*Math.abs(x*s+z*c);
    if(gap>=a+b-EPS)return false;
  }
  return true;
}
// Offline authoring validation mirrors the server checks; network metadata is
// already validated by the server before it becomes an active world.
export function validateCollisionZone(zone){
  const colliders=zone.colliders||[],radius=zone.player_radius||PLAYER_RADIUS;
  const validNumber=v=>Number.isFinite(v)&&Math.abs(v)<=1e6;
  const inside=p=>p.x>=zone.bounds.min.x&&p.x<=zone.bounds.max.x&&p.z>=zone.bounds.min.z&&p.z<=zone.bounds.max.z;
  const fail=message=>{throw new Error(message);};
  if(colliders.length>4096||!validNumber(zone.player_radius??0)||radius<.1||radius>2||!validNumber(zone.collision_cell_size??0)||!validNumber(zone.speed)||(colliders.length&&((zone.collision_cell_size||0)<1||zone.collision_cell_size>64||zone.speed>40)))fail('Invalid collision settings');
  const ids=new Set();
  for(const c of colliders){
    if(!c.id||c.id.length>128||ids.has(c.id)||![c.position.x,c.position.z,c.size?.x??0,c.size?.z??0,c.radius??0,c.yaw??0,c.height].every(validNumber)||c.height<=0||c.height>100||!/^[0-9a-f]{6}$/i.test(c.color))fail('Invalid collider '+c.id);
    ids.add(c.id);if(!['building','tree','lamp','bench','car','crate','fence'].includes(c.kind))fail('Invalid collider kind');
    if(!(c.shape==='circle'&&c.radius>0&&c.radius<=32&&!(c.size?.x||c.size?.z)||c.shape==='box'&&c.size.x>0&&c.size.x<=64&&c.size.z>0&&c.size.z<=64&&!c.radius))fail('Invalid collider shape');
    if(['building','car','crate','fence'].includes(c.kind)!==(c.shape==='box'))fail('Collider shape does not match kind');
    if(c.gap){const g=c.gap,horizontal=g.side==='front'||g.side==='back',width=horizontal?c.size.x:c.size.z,depth=horizontal?c.size.z:c.size.x;
      if(c.shape!=='box'||c.kind!=='building'||!['front','back','left','right'].includes(g.side)||![g.offset,g.width,g.depth].every(validNumber)||g.width<radius*2+.1||g.depth<=0||g.depth>depth||Math.abs(g.offset)+g.width/2>width/2)fail('Invalid doorway');
    }
    for(const part of colliderParts(c)){const b=aabb(part);if(!inside(b.min)||!inside(b.max))fail('Collider outside bounds');}
  }
  const grid=collisionFor(zone);
  for(const p of [{position:zone.spawn,radius},...(zone.interaction_points||[]),...(zone.clothing_stores||[])])if(!p.position||![p.position.x,p.position.z,p.radius].every(validNumber)||p.radius<=0||p.radius>100||!inside(p.position)||!grid.clear(p.position,p.radius))fail('Blocked spawn or interaction');
  for(const road of zone.roads||[]){
    if(![road.position.x,road.position.z,road.size.x,road.size.z].every(validNumber)||road.size.x<=0||road.size.z<=0||!inside({x:road.position.x-road.size.x/2,z:road.position.z-road.size.z/2})||!inside({x:road.position.x+road.size.x/2,z:road.position.z+road.size.z/2}))fail('Invalid road');
    if(grid.parts.some(part=>intersectsRoad(part,road,radius)))fail('Blocked road');
  }
  return true;
}
