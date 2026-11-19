import {toWorld,toLocal,containsBuilding,constrainCamera} from './building-layout.js';
import {collisionFor} from './collision.js';
export const FURNITURE_TYPES=Object.freeze(['clothes_shelf','clothes_rack','counter','cash_register','mannequin','mirror','wardrobe','table','chair','sofa','bed','tv','lamp','plant','rug','crate','kitchen_counter','coffee_machine','briefing_table']);
export function furniturePoint(b,f,p={x:0,z:0}){return toWorld(b,toWorld({position:{x:f.position.x,z:f.position.z},yaw:f.rotation},p));}
export function validateFurniture(f,b){
 const fail=text=>{throw new Error(text+' '+f.id);},num=n=>Number.isFinite(n)&&Math.abs(n)<=1e6,color=c=>/^[a-f0-9]{6}$/i.test(c);
 if(!/^[a-z0-9_-]{1,32}$/.test(f.id)||!FURNITURE_TYPES.includes(f.type)||!f.title||f.title.length>80||![f.position.x,f.position.y,f.position.z,f.rotation,f.size.x,f.size.y,f.size.z,f.collision.offset.x,f.collision.offset.z,f.collision.size.x,f.collision.size.z,f.collision.height].every(num)||f.size.x<.05||f.size.z<.05||f.size.y<.01||f.position.y<0||f.position.y+f.size.y>b.height-.15||f.collision.size.x<=0||f.collision.size.z<=0||Math.abs(f.collision.offset.x)+f.collision.size.x/2>f.size.x/2+.01||Math.abs(f.collision.offset.z)+f.collision.size.z/2>f.size.z/2+.01||f.collision.height<=0||Math.abs(f.collision.height-f.position.y-f.size.y)>.05||![f.colors.body,f.colors.trim,f.colors.detail].every(color)||!f.collision.solid&&f.type!=='rug')fail('Invalid furniture');
 for(const x of [-f.size.x/2,f.size.x/2])for(const z of [-f.size.z/2,f.size.z/2]){const p=toWorld({position:{x:f.position.x,z:f.position.z},yaw:f.rotation},{x,z});if(Math.abs(p.x)>b.footprint.x/2-b.wall_thickness||Math.abs(p.z)>b.footprint.z/2-b.wall_thickness)fail('Furniture outside room');}
 const i=f.interaction;if(!i)return true;if(![i.position.x,i.position.z,i.radius].every(num)||i.radius<.5||i.radius>2)fail('Invalid interaction');
 if(i.kind==='wardrobe'&&(b.kind!=='clothing_store'||!['mirror','wardrobe'].includes(f.type)||(i.seats||[]).length)||i.kind==='missions'&&(b.kind!=='missions_hub'||f.type!=='briefing_table'||(i.seats||[]).length))fail('Invalid interaction role');
 if(!['wardrobe','missions','seat'].includes(i.kind))fail('Unknown interaction');
 if(i.kind==='seat'){if(!(f.type==='chair'&&i.seats.length===1||f.type==='sofa'&&i.seats.length===2))fail('Invalid seat count');const ids=new Set();for(const s of i.seats){if(!/^[a-z0-9_-]{1,64}$/.test(s.id)||b.id.length+f.id.length+s.id.length+2>128||ids.has(s.id)||![s.position.x,s.position.z,s.yaw].every(num))fail('Invalid seat');ids.add(s.id);}}
 return true;
}
export function furnitureColliders(b){return (b.furniture||[]).filter(f=>f.collision.solid).map(f=>({id:`${b.id}:furniture:${f.id}`,source:b.id,kind:'crate',shape:'box',position:furniturePoint(b,f,f.collision.offset),size:f.collision.size,yaw:b.yaw+f.rotation,height:f.collision.height,color:f.colors.body}));}
export function furnitureTargets(zone){
 return (zone.buildings||[]).flatMap(b=>(b.furniture||[]).filter(f=>f.interaction).flatMap(f=>{
  const i=f.interaction;
  if(i.kind==='seat')return i.seats.map(s=>({id:`${b.id}:${f.id}:${s.id}`,kind:'seat',title:`Sit · ${f.title}`,building_id:b.id,position:furniturePoint(b,f,s.position),radius:i.radius,yaw:b.yaw+f.rotation+s.yaw,seatHeight:f.position.y+f.size.y*(f.type==='sofa'?.64:.54),backOffset:Math.max(0,-s.position.z-(f.type==='sofa'?.05*f.size.z:0))}));
  return [{id:`${b.id}:${f.id}`,kind:i.kind,title:i.kind==='wardrobe'?'E · Wardrobe mirror':'E · Mission briefing',building_id:b.id,position:furniturePoint(b,f,i.position),radius:i.radius}];
 }));
}
export function assembleInteriors(zone,definitions){
 const buildings=(zone.buildings||[]).map(b=>{
  if(!b.interior_id)return {...b,furniture:[]};const d=definitions.find(d=>d.id===b.interior_id);
  if(!d||d.building_id!==b.id||!/^[a-f0-9]{6}$/i.test(d.light_color)||d.furniture.length<1||d.furniture.length>64)throw new Error('Invalid interior '+b.id);
  const ids=new Set();for(const f of d.furniture){validateFurniture(f,b);if(ids.has(f.id))throw new Error('Duplicate furniture');ids.add(f.id);}
  return {...b,furniture:d.furniture,interior_light_color:d.light_color};
 });
 const expanded={...zone,buildings,colliders:[...(zone.colliders||[]),...buildings.flatMap(furnitureColliders)],clothing_stores:[...(zone.clothing_stores||[])],interaction_points:[...(zone.interaction_points||[])]},grid=collisionFor(expanded);
 for(const target of furnitureTargets(expanded)){
  const b=buildings.find(b=>b.id===target.building_id);
  if(!containsBuilding(b,target.position,b.wall_thickness+(zone.player_radius||.4))||!grid.clear(target.position,target.kind==='seat'?zone.player_radius||.4:target.radius))throw new Error('Blocked interaction '+target.id);
  if(target.kind==='wardrobe')expanded.clothing_stores.push({position:target.position,radius:target.radius});
  if(target.kind==='missions')expanded.interaction_points.push({position:target.position,radius:target.radius});
 }
 return expanded;
}
export function nearbyFurniture(zone,position,targets=furnitureTargets(zone)){return targets.filter(t=>Math.hypot(t.position.x-position.x,t.position.z-position.z)<=t.radius).sort((a,b)=>Math.hypot(a.position.x-position.x,a.position.z-position.z)-Math.hypot(b.position.x-position.x,b.position.z-position.z));}

export function furnitureView(position,yaw,seat){return seat?{x:position.x+Math.sin(yaw)*seat.backOffset,y:seat.seatHeight+.9,z:position.z+Math.cos(yaw)*seat.backOffset}:{x:position.x,y:1,z:position.z};}

export function furnitureCameraYaw(zone,position,seat,currentYaw,distance,pitch){
 const focus=furnitureView(position,seat.yaw,seat),clearance=yaw=>{const safe=constrainCamera(zone,position,focus,{x:focus.x+Math.sin(yaw)*distance,y:focus.y+Math.tan(pitch)*distance,z:focus.z+Math.cos(yaw)*distance});return Math.hypot(safe.x-focus.x,safe.y-focus.y,safe.z-focus.z);};
 if(clearance(currentYaw)>=2.4)return currentYaw;
 const candidates=[seat.yaw+Math.PI,seat.yaw+Math.PI/2,seat.yaw-Math.PI/2,seat.yaw].map(yaw=>({yaw,clearance:clearance(yaw)}));
 return (candidates.find(c=>c.clearance>=2.4)||candidates.sort((a,b)=>b.clearance-a.clearance)[0]).yaw;
}
