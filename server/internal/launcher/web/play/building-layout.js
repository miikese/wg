const EPS=1e-8;
const SIDES=['front','back','left','right'];
const clamp=(v,a,b)=>Math.max(a,Math.min(b,v));
export const toLocal=(b,p)=>({x:(p.x-b.position.x)*Math.cos(b.yaw)-(p.z-b.position.z)*Math.sin(b.yaw),z:(p.x-b.position.x)*Math.sin(b.yaw)+(p.z-b.position.z)*Math.cos(b.yaw)});
export const toWorld=(b,p)=>({x:b.position.x+p.x*Math.cos(b.yaw)+p.z*Math.sin(b.yaw),z:b.position.z-p.x*Math.sin(b.yaw)+p.z*Math.cos(b.yaw)});
export const wallLength=(b,side)=>side==='front'||side==='back'?b.footprint.x:b.footprint.z;
export function wallPoint(b,side,along,inset=b.wall_thickness/2){
  if(side==='front'||side==='back')return {x:along,z:(side==='front'?1:-1)*(b.footprint.z/2-inset)};
  return {x:(side==='right'?1:-1)*(b.footprint.x/2-inset),z:along};
}
export function doorPosition(b){return toWorld(b,wallPoint(b,b.door.side,b.door.position.along));}
export function containsBuilding(b,p,margin=0){const v=toLocal(b,p);return Math.abs(v.x)<b.footprint.x/2-margin&&Math.abs(v.z)<b.footprint.z/2-margin;}
export function buildingAt(zone,p){return (zone.buildings||[]).find(b=>containsBuilding(b,p,b.wall_thickness));}
export function validateBuilding(b,radius=.4){
  const number=n=>Number.isFinite(n)&&Math.abs(n)<=1e6,color=c=>/^[0-9a-f]{6}$/i.test(c),fail=message=>{throw new Error(message+' in '+b.id);};
  if(!/^[a-z0-9_-]{1,64}$/.test(b.id)||!b.title||b.title.length>80||!['clothing_store','missions_hub','cafe','apartment'].includes(b.kind)||b.floors!==1||![b.position.x,b.position.z,b.footprint.x,b.footprint.z,b.yaw,b.height,b.wall_thickness,b.roof.thickness].every(number)||b.footprint.x<5||b.footprint.z<5||b.footprint.x>24||b.footprint.z>24||b.height<2.8||b.height>5||b.wall_thickness<.12||b.wall_thickness>.4||b.roof.thickness<.1||b.roof.thickness>.5||b.windows.length>16||![b.wall_color,b.floor_color,b.roof.color,b.interior_light_color].every(color))fail('Invalid building');
  const openings=[b.door,...b.windows];
  for(const [i,o] of openings.entries()){
    if(!SIDES.includes(o.side)||![o.position.along,o.position.y,o.size.width,o.size.height].every(number)||o.size.width<=0||o.size.height<=0)fail('Invalid opening');
    const bottom=o.position.y-o.size.height/2,top=o.position.y+o.size.height/2;
    if(Math.abs(o.position.along)+o.size.width/2>wallLength(b,o.side)/2-b.wall_thickness||bottom<0||top>b.height-.15||i===0&&(bottom!==0||o.size.width<2*radius+.1||o.size.height<2.2)||i>0&&bottom<.55)fail('Unsafe opening');
    for(const other of openings.slice(0,i))if(other.side===o.side&&Math.abs(other.position.along-o.position.along)<(other.size.width+o.size.width)/2+.08&&Math.abs(other.position.y-o.position.y)<(other.size.height+o.size.height)/2+.08)fail('Overlapping openings');
  }
  return true;
}
export function wallColliders(b){
  const colliders=[];
  for(const side of SIDES){
    const length=wallLength(b,side),spans=b.door.side===side?[[-length/2,b.door.position.along-b.door.size.width/2],[b.door.position.along+b.door.size.width/2,length/2]]:[[-length/2,length/2]];
    spans.forEach(([lo,hi],i)=>colliders.push({id:`${b.id}:wall:${side}:${i}`,source:b.id,kind:'building',shape:'box',position:toWorld(b,wallPoint(b,side,(lo+hi)/2)),size:side==='front'||side==='back'?{x:hi-lo,z:b.wall_thickness}:{x:b.wall_thickness,z:hi-lo},yaw:b.yaw,height:b.height,color:b.wall_color}));
  }
  return colliders;
}
// Offline fixtures use the same expansion that world.LoadContent publishes.
export function assembleBuildings(zone,definitions){
  const buildings=(zone.building_ids||[]).map(id=>{const b=definitions.find(b=>b.id===id);if(!b)throw new Error('Missing building '+id);validateBuilding(b,zone.player_radius||.4);return b;});
  if(new Set(buildings.map(b=>b.id)).size!==buildings.length)throw new Error('Duplicate building');
  return {...zone,buildings,colliders:[...(zone.colliders||[]),...buildings.flatMap(wallColliders)]};
}
// Cut a wall into rectangles around both door and window apertures; merge each row.
export function wallPanels(b,side){
  const openings=[b.door,...b.windows].filter(o=>o.side===side),length=wallLength(b,side);
  const xs=[-length/2,length/2],ys=[0,b.height];
  for(const o of openings){xs.push(o.position.along-o.size.width/2,o.position.along+o.size.width/2);ys.push(o.position.y-o.size.height/2,o.position.y+o.size.height/2);}
  const ordered=v=>[...new Set(v)].sort((a,b)=>a-b),xx=ordered(xs),yy=ordered(ys),panels=[];
  for(let j=0;j<yy.length-1;j++){
    let start=null;
    for(let i=0;i<xx.length-1;i++){
      const x=(xx[i]+xx[i+1])/2,y=(yy[j]+yy[j+1])/2,hole=openings.some(o=>Math.abs(x-o.position.along)<o.size.width/2&&Math.abs(y-o.position.y)<o.size.height/2);
      if(!hole&&start===null)start=xx[i];
      if(start!==null&&(hole||i===xx.length-2)){const end=hole?xx[i]:xx[i+1];if(end-start>EPS)panels.push({along:(start+end)/2,y,width:end-start,height:yy[j+1]-yy[j]});start=null;}
    }
  }
  return panels;
}
export function cameraObstacles(zone){return [...(zone.colliders||[]).map(c=>({position:c.position,yaw:c.yaw||0,size:c.shape==='circle'?{x:c.radius*2,z:c.radius*2}:c.size,height:c.height})),...(zone.buildings||[]).map(b=>({position:b.position,yaw:b.yaw,size:b.footprint,min_y:b.height,height:b.height+b.roof.thickness}))];}
function firstContact(target,desired,box,margin){
  const start=toLocal({position:box.position,yaw:box.yaw},target),end=toLocal({position:box.position,yaw:box.yaw},desired);
  let entry=-Infinity,exit=Infinity;
  for(const [v,d,lo,hi] of [[start.x,end.x-start.x,-box.size.x/2-margin,box.size.x/2+margin],[target.y,desired.y-target.y,(box.min_y||0)-margin,box.height+margin],[start.z,end.z-start.z,-box.size.z/2-margin,box.size.z/2+margin]]){
    if(Math.abs(d)<EPS){if(v<lo||v>hi)return 1;continue;}
    let a=(lo-v)/d,b=(hi-v)/d;if(a>b)[a,b]=[b,a];entry=Math.max(entry,a);exit=Math.min(exit,b);
  }
  return entry>exit||exit<=0||entry>=1?1:Math.max(0,entry);
}
export function constrainCamera(zone,player,target,desired,boxes=cameraObstacles(zone)){
  const room=buildingAt(zone,player);let scale=1;
  if(room){
    const a=toLocal(room,target),b=toLocal(room,desired),margin=room.wall_thickness+.2;
    for(const [value,delta,lo,hi] of [[a.x,b.x-a.x,-room.footprint.x/2+margin,room.footprint.x/2-margin],[a.z,b.z-a.z,-room.footprint.z/2+margin,room.footprint.z/2-margin],[target.y,desired.y-target.y,.2,room.height-.25]])if(Math.abs(delta)>EPS)scale=Math.min(scale,((delta>0?hi:lo)-value)/delta);
  }
  for(const box of boxes)scale=Math.min(scale,firstContact(target,desired,box,.14));
  const length=Math.hypot(desired.x-target.x,desired.y-target.y,desired.z-target.z);
  scale=clamp(scale-(scale<1?.03/Math.max(length,.03):0),0,1);
  return {x:target.x+(desired.x-target.x)*scale,y:target.y+(desired.y-target.y)*scale,z:target.z+(desired.z-target.z)*scale};
}
