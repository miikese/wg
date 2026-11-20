import {fieldSurface} from './surface.js';
import * as THREE from './vendor/three.module.js';
import {hashKey} from './characters.js';
import {colliderParts} from './collision.js';

// One geometry/material batch per shape/surface, including all decoration colours.
export class City {
  constructor(content,zone,house) {
    this.root=new THREE.Group();this.root.name='instanced_city';this.records=new Map();this.meshes=[];this.geometries={box:new THREE.BoxGeometry(1,1,1),cone:new THREE.ConeGeometry(.5,1,4),leaf:new THREE.IcosahedronGeometry(.5,0),ring:new THREE.RingGeometry(.86,1,24)};
    this.materials={solid:new THREE.MeshLambertMaterial({color:'#ffffff'}),windows:new THREE.MeshLambertMaterial({color:'#759bab',emissive:'#ffd893',emissiveIntensity:0}),lamps:new THREE.MeshBasicMaterial({color:'#889fa4'}),rings:new THREE.MeshBasicMaterial({color:'#ffffff',side:THREE.DoubleSide})};this.windowCount=0;this.lampCount=0;this.anchors=[];
    this.art=content.art;
    if(this.art&&typeof document!=='undefined'){
      this.surface=fieldSurface();this.materials.solid.dispose();this.materials.solid=new THREE.MeshStandardMaterial({color:'#ffffff',map:this.surface,roughness:.9,metalness:.06});
    }
    const add=(shape,tag,p,size,color,rotation=0)=>this.add(shape,tag,p,size,color,rotation);
    const bounds=zone.bounds,w=bounds.max.x-bounds.min.x,d=bounds.max.z-bounds.min.z,cx=(bounds.min.x+bounds.max.x)/2,cz=(bounds.min.z+bounds.max.z)/2;
    add('box','solid',[cx,-.14,cz],[w,.28,d],content.art?.ground||'#548168');
    // Every solid object and each road comes from the authoritative zone data.
    for(const road of zone.roads||[])this.road(road);
    this.colliderObjects=zone.colliders||[];
    for(const c of this.colliderObjects){
      if(c.source)continue;
      const {x,z}=c.position,color='#'+c.color;
      if(c.kind==='building')this.building(c);
      if(c.kind==='tree')this.tree(x,z,c.radius,c.height,color);
      if(c.kind==='lamp')this.lamp(x,z,c.radius,c.height);
      if(c.kind==='bench')this.bench(x,z,c.radius,color);
      if(c.kind==='car')this.car(x,z,c.yaw||0,color,c.size,c.height);
      if(c.kind==='crate')add('box','solid',[x,c.height/2,z],[c.size.x,c.height,c.size.z],color,c.yaw||0);
      if(c.kind==='fence')this.fence(c);
    }
    // Non-solid interaction markers reserve clear access instead of placing
    // opaque kiosk/portal boxes across a road, spawn, or interaction circle.
    for(const store of zone.clothing_stores||[]){const p=store.position;this.anchors.push({kind:'store',position:{...p}});this.ring(p,store.radius||1.5,'#cb8aff');}
    if(content.board){const p=content.board;this.anchors.push({kind:'missions',position:{...p}});this.ring(p,1,'#ffc965');}
    if(house?.layout.zone_id===zone.id){const p=house.layout.door.position;this.anchors.push({kind:'home',position:{...p}});this.ring(p,house.layout.door.radius||1,'#91f1ce');}
    this.commit();
  }
  add(shape,tag,position,size,color,rotation=0) {if(this.art&&tag==='solid'&&color!=='#ffffff'){const tint=new THREE.Color(color);tint.lerp(new THREE.Color('#777c65'),.24);color='#'+tint.getHexString();}const key=shape+':'+tag;if(!this.records.has(key))this.records.set(key,[]);this.records.get(key).push({position,size,color,rotation});}
  ring(p,r,color){this.add('ring','rings',[p.x,.045,p.z],[r,r,r],color,-Math.PI/2);}
  road(road){
    const {x,z}=road.position,w=road.size.x,d=road.size.z,vertical=d>w,reach=(vertical?d:w)/2,half=(vertical?w:d)/2;
    this.add('box','solid',[x,.012,z],[w,.024,d],'#435265');
    for(const side of [-1,1])this.add('box','solid',vertical?[x+side*(half+.7),.09,z]:[x,.09,z+side*(half+.7)],vertical?[1.4,.18,d]:[w,.18,1.4],'#acb4ba');
    for(let n=-reach+5;n<=reach-5;n+=5){if(Math.abs(n)<7)continue;this.add('box','solid',vertical?[x,.03,z+n]:[x+n,.03,z],vertical?[.12,.015,2]:[2,.015,.12],'#f7d45f');}
    for(const side of [-1,1])for(let n=-2.8;n<=2.8;n+=.8)this.add('box','solid',vertical?[x+n,.04,z+side*6]:[x+side*6,.04,z+n],vertical?[.4,.02,1.5]:[1.5,.02,.4],'#e7e8dc');
  }
  building(c){
    const bw=c.size.x,bd=c.size.z,bh=c.height,yaw=c.yaw||0,seed=hashKey(c.id),tint='#'+c.color;
    const add=(shape,tag,p,size,color,rotation=0)=>{const co=Math.cos(yaw),si=Math.sin(yaw);this.add(shape,tag,[c.position.x+p[0]*co+p[2]*si,p[1],c.position.z-p[0]*si+p[2]*co],size,color,yaw+rotation);};
    const low=Math.min(2.2,bh);
    for(const part of colliderParts(c))this.add('box','solid',[part.position.x,low/2,part.position.z],[part.size.x,low,part.size.z],tint,part.yaw);
    if(bh>low)add('box','solid',[0,(bh+low)/2,0],[bw,bh-low,bd],tint);
    add('box','solid',[0,bh+.14,0],[bw+.35,.28,bd+.35],'#394a65');
    if(seed%2)add('cone','solid',[0,bh+1.05,0],[bw+.45,1.8,bd+.45],['#b56160','#43788c','#83708a'][seed%3],Math.PI/4);
    else{add('box','solid',[1,bh+.7,0],[1.3,1.2,1.3],'#74878b');add('box','solid',[-2,bh+.25,-1],[2,.3,1.2],'#bbac88');}
    const floors=Math.min(6,Math.max(1,Math.floor(bh/1.8))),columns=Math.min(5,Math.max(2,Math.floor(bw/2))),rows=Math.min(5,Math.max(2,Math.floor(bd/2)));
    for(let floor=0;floor<floors;floor++){
      const yy=.95+floor*1.8;
      for(let col=0;col<columns;col++)for(const side of [-1,1]){
        const xx=(col-(columns-1)/2)*1.75;if(floor===0&&c.gap&&c.gap.side===(side>0?'front':'back')&&Math.abs(xx-c.gap.offset)<c.gap.width/2+.4)continue;
        add('box','windows',[xx,yy,side*(bd/2+.025)],[.7,.95,.045],'#ffffff');this.windowCount++;
      }
      for(let col=0;col<rows;col++)for(const side of [-1,1]){
        const zz=(col-(rows-1)/2)*1.75;if(floor===0&&c.gap&&c.gap.side===(side>0?'right':'left')&&Math.abs(zz-c.gap.offset)<c.gap.width/2+.4)continue;
        add('box','windows',[side*(bw/2+.025),yy,zz],[.045,.95,.7],'#ffffff');this.windowCount++;
      }
    }
    if(c.gap){
      const g=c.gap,horizontal=g.side==='front'||g.side==='back',sign=g.side==='front'||g.side==='right'?1:-1,edge=(horizontal?bd:bw)/2;
      const at=(along,y,depth)=>horizontal?[along,y,sign*depth]:[sign*depth,y,along];
      for(const side of [-1,1])add('box','solid',at(g.offset+side*(g.width/2+.06),1.1,edge),horizontal?[.12,2.2,.16]:[.16,2.2,.12],'#ddaf76');
      add('box','solid',at(g.offset,2.2,edge),horizontal?[g.width+.24,.16,.16]:[.16,.16,g.width+.24],'#ddaf76');
      add('box','solid',at(g.offset,.95,edge-g.depth+.02),horizontal?[g.width,1.9,.04]:[.04,1.9,g.width],'#273d54');
    }
  }
  tree(x,z,radius,height,color){this.add('box','solid',[x,height*.26,z],[radius*1.4,height*.52,radius*1.4],'#805e4e');this.add('leaf','solid',[x,height*.74,z],[2.6,height*.8,2.6],color);this.add('leaf','solid',[x+.45,height*.7,z+.2],[1.9,height*.6,1.9],'#64ac74');}
  lamp(x,z,radius,height){this.add('box','solid',[x,height/2,z],[radius*1.4,height,radius*1.4],'#4b6170');this.add('box','solid',[x+.3,height,z],[.65,.12,.12],'#4b6170');this.add('leaf','lamps',[x+.55,height-.1,z],[.38,.35,.38],'#ffffff');this.lampCount++;}
  bench(x,z,radius,color){for(const y of [.55,1.05])this.add('box','solid',[x,y,z],[radius*1.7,.13,radius*.55],color);for(const side of [-1,1])this.add('box','solid',[x+side*radius*.6,.3,z],[.12,.6,radius*.45],'#465968');}
  fence(c){const yaw=c.yaw||0;for(let x=-c.size.x/2+.06;x<=c.size.x/2-.06;x+=1.2)this.add('box','solid',[c.position.x+x*Math.cos(yaw),c.height/2,c.position.z-x*Math.sin(yaw)],[.12,c.height,c.size.z],'#'+c.color,yaw);for(const y of [.35,.8])this.add('box','solid',[c.position.x,y,c.position.z],[c.size.x,.1,c.size.z],'#c8bea6',yaw);}
  car(x,z,rotation,color,size,height){this.add('box','solid',[x,height*.39,z],[size.x*.9,height*.46,size.z],color,rotation);this.add('box','solid',[x,height*.68,z],[size.x*.75,height*.46,size.z*.53],color,rotation);this.add('box','windows',[x,height*.74,z],[size.x*.78,height*.29,size.z*.37],'#ffffff',rotation);for(const side of [-1,1])for(const end of [-1,1]){const dx=side*size.x*.38,dz=end*size.z*.3;this.add('leaf','solid',[x+dx*Math.cos(rotation)+dz*Math.sin(rotation),height*.25,z-dx*Math.sin(rotation)+dz*Math.cos(rotation)],[.3,height*.32,.3],'#293748');}}
  commit(){const dummy=new THREE.Object3D(),color=new THREE.Color();for(const [key,records] of this.records){const [shape,tag]=key.split(':'),mesh=new THREE.InstancedMesh(this.geometries[shape],this.materials[tag],records.length);mesh.name=key;mesh.castShadow=tag==='solid';mesh.receiveShadow=tag==='solid';for(let i=0;i<records.length;i++){const r=records[i];dummy.position.set(...r.position);dummy.scale.set(...r.size);dummy.rotation.set(shape==='ring'?r.rotation:0,shape==='ring'?0:r.rotation,0);dummy.updateMatrix();mesh.setMatrixAt(i,dummy.matrix);color.set(r.color);mesh.setColorAt(i,color);}mesh.instanceMatrix.needsUpdate=true;mesh.instanceColor.needsUpdate=true;mesh.computeBoundingSphere();this.root.add(mesh);this.meshes.push(mesh);}}
  update(clock){const on=clock.phase==='dusk'||clock.phase==='night';this.materials.windows.color.set(on?'#ffe3aa':'#779dab');this.materials.windows.emissiveIntensity=on?1.2:0;this.materials.lamps.color.set(on?'#ffd697':'#879fa9');this.root.userData.lampsOn=on;this.root.userData.windowGlow=this.materials.windows.emissiveIntensity;}
  stats(){return {drawCalls:this.meshes.length,instances:this.meshes.reduce((n,m)=>n+m.count,0),triangles:this.meshes.reduce((n,m)=>n+(m.geometry.index?.count??m.geometry.attributes.position.count)/3*m.count,0),materials:Object.keys(this.materials).length};}
  dispose(){this.root.removeFromParent();this.surface?.dispose();for(const mesh of this.meshes)mesh.dispose();for(const g of Object.values(this.geometries))g.dispose();for(const m of Object.values(this.materials))m.dispose();this.meshes=[];this.records.clear();}
}
