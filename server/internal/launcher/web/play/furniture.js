import * as THREE from './vendor/three.module.js';
import {furnitureTargets} from './furniture-layout.js';

// Normalized silhouettes; JSON owns placement, size, palettes and collision.
export function furnitureRecipe(type){
 const parts=[],add=(shape,p,size,color='body',glow=false)=>parts.push({shape,p,size,color,glow}),box=(p,size,color='body',glow=false)=>add('box',p,size,color,glow),cyl=(p,size,color='body')=>add('cylinder',p,size,color);
 const legs=()=>{for(const x of [-.4,.4])for(const z of [-.36,.36])box([x,.4,z],[.08,.8,.08],'trim');};
 switch(type){
 case 'clothes_shelf':
  for(const x of [-.46,.46])box([x,.5,0],[.08,1,1]);box([0,.5,.46],[.94,1,.08]);for(const y of [.08,.4,.76]){box([0,y,0],[.96,.05,1],'trim');for(let i=0;i<4;i++)box([-.33+i*.22,y+.08,-.02],[.19,.1,.76],i%2?'detail':'body');}break;
 case 'clothes_rack':
  for(const x of [-.43,.43]){cyl([x,.45,0],[.045,.9,.08]);box([x,.035,0],[.13,.07,.95],'trim');}box([0,.9,0],[.92,.04,.08]);for(let i=0;i<5;i++){const x=-.3+i*.15;box([x,.59,0],[.11,.4,.15],i%2?'trim':'detail');box([x,.75,0],[.15,.1,.15],i%2?'trim':'detail');}break;
 case 'counter':case 'kitchen_counter':
  box([0,.43,0],[.98,.86,.98]);box([0,.94,0],[1,.12,1],'trim');box([0,.5,-.485],[.85,.2,.025],'detail');if(type==='kitchen_counter'){box([-.22,.995,0],[.4,.01,.64],'detail');cyl([.25,.995,0],[.24,.01,.5]);}break;
 case 'cash_register':
  box([0,.25,.08],[.9,.5,.83]);box([0,.15,-.33],[.9,.1,.3],'trim');box([0,.75,.06],[.65,.5,.18]);box([0,.77,-.035],[.54,.34,.018],'detail',true);for(const x of [-.24,0,.24])box([x,.23,-.32],[.15,.04,.11],'detail');break;
 case 'mannequin':
  cyl([0,.025,0],[.85,.05,.85],'trim');for(const x of [-.18,.18])box([x,.25,0],[.17,.44,.35]);box([0,.58,0],[.62,.35,.6]);for(const x of [-.42,.42])box([x,.57,0],[.12,.36,.25],'detail');add('sphere',[0,.88,0],[.44,.24,.48],'trim');break;
 case 'mirror':box([0,.5,.05],[1,1,.9],'trim');box([0,.5,-.415],[.84,.88,.065],'detail',true);break;
 case 'wardrobe':
  box([0,.5,.03],[1,1,.94]);for(const x of [-.245,.245])box([x,.51,-.46],[.47,.95,.07],'trim');for(const x of [-.07,.07])box([x,.51,-.495],[.035,.12,.01],'detail');break;
 case 'table':case 'briefing_table':
  legs();box([0,.93,0],[1,.14,1]);if(type==='briefing_table'){box([0,1.005,0],[.8,.01,.74],'detail',true);for(const x of [-.22,.22])box([x,1.014,0],[.025,.008,.66],'trim');box([0,1.014,0],[.75,.008,.025],'trim');for(const x of [-.25,.25])for(const z of [-.22,.22])cyl([x,1.027,z],[.06,.03,.07]);}break;
 case 'chair':
  for(const x of [-.38,.38])for(const z of [-.36,.36])box([x,.23,z],[.075,.46,.075],'trim');box([0,.48,0],[.92,.12,.92]);box([0,.76,.42],[.92,.48,.12],'detail');break;
 case 'sofa':
  for(const x of [-.41,.41])for(const z of [-.36,.36])box([x,.065,z],[.075,.13,.075],'trim');box([0,.34,0],[.96,.42,.95]);box([0,.76,.4],[1,.48,.2]);for(const x of [-.44,.44])box([x,.54,0],[.12,.6,.96],'detail');for(const x of [-.22,.22])box([x,.54,-.05],[.41,.2,.78],'trim');break;
 case 'bed':
  box([0,.2,0],[1,.4,1]);box([0,.47,-.02],[.95,.2,.94],'detail');box([0,.595,-.13],[.96,.05,.68],'trim');box([0,.66,.46],[1,.68,.08]);for(const x of [-.24,.24])box([x,.62,.29],[.4,.12,.23],'detail');break;
 case 'tv':box([0,.57,0],[1,.78,.82]);box([0,.58,-.42],[.9,.63,.025],'detail',true);box([0,.08,.08],[.55,.16,.65],'trim');box([0,.22,.08],[.12,.2,.15],'trim');break;
 case 'lamp':cyl([0,.04,0],[.68,.08,.68]);cyl([0,.42,0],[.09,.75,.09],'trim');add('cone',[0,.84,0],[1,.32,1],'detail');add('sphere',[0,.78,0],[.35,.16,.35],'trim',true);break;
 case 'plant':cyl([0,.12,0],[.72,.24,.72]);cyl([0,.45,0],[.075,.5,.075],'trim');add('sphere',[-.18,.71,0],[.6,.55,.65],'detail');add('sphere',[.18,.72,0],[.6,.55,.65],'trim');break;
 case 'rug':box([0,.5,0],[1,1,1]);box([0,.72,0],[.85,.28,.85],'trim');box([0,.88,0],[.58,.08,.58],'detail');break;
 case 'crate':box([0,.5,0],[.94,.94,.94]);for(const x of [-.46,.46])box([x,.5,0],[.08,1,1],'trim');for(const y of [.16,.84])box([0,y,-.46],[.95,.1,.08],'detail');break;
 case 'coffee_machine':
  box([0,.48,.08],[.9,.92,.8]);cyl([.31,.65,.07],[.24,.65,.34],'trim');box([0,.77,-.325],[.5,.15,.02],'detail',true);box([0,.45,-.34],[.1,.1,.25],'trim');box([0,.07,-.25],[.82,.1,.48]);for(const x of [-.21,.21])cyl([x,.26,-.26],[.22,.25,.25],'trim');break;
 default:throw new Error('Unknown furniture silhouette '+type);
 }
 return parts;
}

export class Furnishings {
 constructor(zone){
  this.root=new THREE.Group();this.root.name='room_furniture';this.targets=furnitureTargets(zone);this.materials=[];this.meshes=[];
  this.geometries={box:new THREE.BoxGeometry(1,1,1),cylinder:new THREE.CylinderGeometry(.5,.5,1,6),cone:new THREE.ConeGeometry(.5,1,6),sphere:new THREE.SphereGeometry(.5,8,6)};
  for(const b of zone.buildings||[]){
   const room=new THREE.Group();room.position.set(b.position.x,0,b.position.z);room.rotation.y=b.yaw;this.root.add(room);const batches=new Map();
   for(const f of b.furniture||[])for(const part of furnitureRecipe(f.type)){
    const key=part.shape+':'+part.glow;if(!batches.has(key))batches.set(key,[]);const x=part.p[0]*f.size.x,z=part.p[2]*f.size.z,c=Math.cos(f.rotation),s=Math.sin(f.rotation);
    batches.get(key).push({position:[f.position.x+x*c+z*s,f.position.y+part.p[1]*f.size.y,f.position.z-x*s+z*c],size:[part.size[0]*f.size.x,part.size[1]*f.size.y,part.size[2]*f.size.z],yaw:f.rotation,color:f.colors[part.color]});
   }
   const body=new THREE.MeshStandardMaterial({color:'#ffffff',roughness:1,emissive:'#'+b.interior_light_color,emissiveIntensity:.04}),glow=new THREE.MeshBasicMaterial({color:'#ffffff'});this.materials.push(body,glow);
   for(const [key,records] of batches){const [shape,emission]=key.split(':'),mesh=new THREE.InstancedMesh(this.geometries[shape],emission==='true'?glow:body,records.length),dummy=new THREE.Object3D(),color=new THREE.Color();mesh.name=`${b.id}:${key}`;
    records.forEach((r,i)=>{dummy.position.set(...r.position);dummy.scale.set(...r.size);dummy.rotation.set(0,r.yaw,0);dummy.updateMatrix();mesh.setMatrixAt(i,dummy.matrix);color.set('#'+r.color);mesh.setColorAt(i,color);});mesh.instanceMatrix.needsUpdate=true;mesh.instanceColor.needsUpdate=true;mesh.computeBoundingSphere();mesh.receiveShadow=true;room.add(mesh);this.meshes.push(mesh);
   }
  }
 }
 update(clock){for(const m of this.materials)if(m.isMeshStandardMaterial)m.emissiveIntensity=clock.phase==='night'||clock.phase==='dusk'?.16:.035;}
 stats(){return {drawCalls:this.meshes.length,instances:this.meshes.reduce((n,m)=>n+m.count,0),triangles:this.meshes.reduce((n,m)=>n+m.count*(m.geometry.index.count/3),0),pointLights:0};}
 dispose(){this.root.removeFromParent();for(const g of Object.values(this.geometries))g.dispose();for(const m of this.materials)m.dispose();this.meshes=[];}
}
