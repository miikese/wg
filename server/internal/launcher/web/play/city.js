import * as THREE from './vendor/three.module.js';
import {hashKey} from './characters.js';

// One geometry/material batch per shape/surface, including all decoration colours.
export class City {
  constructor(content,zone,house) {
    this.root=new THREE.Group();this.root.name='instanced_city';this.records=new Map();this.meshes=[];this.geometries={box:new THREE.BoxGeometry(1,1,1),cone:new THREE.ConeGeometry(.5,1,4),leaf:new THREE.IcosahedronGeometry(.5,0),ring:new THREE.RingGeometry(.86,1,24)};
    this.materials={solid:new THREE.MeshLambertMaterial({color:'#ffffff'}),windows:new THREE.MeshLambertMaterial({color:'#759bab',emissive:'#ffd893',emissiveIntensity:0}),lamps:new THREE.MeshBasicMaterial({color:'#889fa4'}),rings:new THREE.MeshBasicMaterial({color:'#ffffff',side:THREE.DoubleSide})};this.windowCount=0;this.lampCount=0;this.anchors=[];
    const add=(shape,tag,p,size,color,rotation=0)=>this.add(shape,tag,p,size,color,rotation);
    const bounds=zone.bounds,w=bounds.max.x-bounds.min.x,d=bounds.max.z-bounds.min.z,cx=(bounds.min.x+bounds.max.x)/2,cz=(bounds.min.z+bounds.max.z)/2;
    add('box','solid',[cx,-.14,cz],[w,.28,d],'#548168');
    // Streets are bounded decoration near the existing hub, without changing collision.
    add('box','solid',[0,.012,0],[7,.024,110],'#435265');add('box','solid',[0,.014,0],[110,.028,7],'#435265');
    for(const side of [-1,1]){add('box','solid',[side*4.2,.09,0],[1.4,.18,110],'#acb4ba');add('box','solid',[0,.095,side*4.2],[110,.19,1.4],'#acb4ba');}
    for(let n=-50;n<=50;n+=5){if(Math.abs(n)<7)continue;add('box','solid',[0,.03,n],[.12,.015,2],'#f7d45f');add('box','solid',[n,.032,0],[2,.015,.12],'#f7d45f');}
    for(const side of [-1,1])for(let n=-2.8;n<=2.8;n+=.8){add('box','solid',[n,.04,side*6],[.4,.02,1.5],'#e7e8dc');add('box','solid',[side*6,.04,n],[1.5,.02,.4],'#e7e8dc');}
    const buildings=content.buildings||[];
    for(const [i,b] of buildings.entries()) {
      const [x,y,z]=b.position,[bw,bh,bd]=b.size,seed=hashKey(`${x}:${z}`),tint=new THREE.Color(`#${b.color||'7388a0'}`).lerp(new THREE.Color(['#e78d65','#6591bb','#8d79ae','#62a597'][i%4]),.35).getHexString();
      add('box','solid',[x,y,z],[bw,bh,bd],'#'+tint);add('box','solid',[x,y+bh/2+.14,z],[bw+.35,.28,bd+.35],'#394a65');
      if(seed%2)add('cone','solid',[x,y+bh/2+1.05,z],[bw+.45,1.8,bd+.45],['#b56160','#43788c','#83708a'][i%3],Math.PI/4);
      else{add('box','solid',[x+1,y+bh/2+.7,z],[1.3,1.2,1.3],'#74878b');add('box','solid',[x-2,y+bh/2+.25,z-1],[2,.3,1.2],'#bbac88');}
      const floors=Math.min(6,Math.max(1,Math.floor(bh/1.8))),columns=Math.min(5,Math.max(2,Math.floor(bw/2))),rows=Math.min(5,Math.max(2,Math.floor(bd/2)));
      for(let floor=0;floor<floors;floor++){
        const yy=y-bh/2+.95+floor*1.8;
        for(let c=0;c<columns;c++)for(const side of [-1,1]){const xx=x+(c-(columns-1)/2)*1.75;add('box','windows',[xx,yy,z+side*(bd/2+.025)],[.7,.95,.045],'#ffffff');this.windowCount++;}
        for(let c=0;c<rows;c++)for(const side of [-1,1]){const zz=z+(c-(rows-1)/2)*1.75;add('box','windows',[x+side*(bw/2+.025),yy,zz],[.045,.95,.7],'#ffffff');this.windowCount++;}
      }
      add('box','solid',[x,.9,z+bd/2+.05],[1.1,1.8,.1],'#273d54');add('box','solid',[x,1.95,z+bd/2+.25],[1.7,.16,.7],'#ddaf76');
      add('ring','rings',[x,.04,z+bd/2+.75],[.7,.7,.7],'#78d2bc',-Math.PI/2);
      // Props stay outside each supplied building footprint and the street lanes.
      this.bench(x-bw/2-.9,z+bd/2+1.4);this.fence(x,z-bd/2-1.2,bw);
      add('box','solid',[x+bw/2+.8,.4,z+bd/2+.7],[.8,.8,.8],'#b78a59');add('box','solid',[x+bw/2+.8,.8,z+bd/2+.7],[.86,.07,.86],'#7e654e');
    }
    for(const [x,z] of content.trees||[])this.tree(x,z);
    for(const [x,z] of content.lamps||[])this.lamp(x,z);
    for(const [x,z,rotation,color] of [[-2.2,17,0,'#e87458'],[2.2,-25,0,'#568fc0'],[17,2.2,Math.PI/2,'#e9c04e'],[-28,-2.2,Math.PI/2,'#9a81bf']])this.car(x,z,rotation,color);
    for(const store of zone.clothing_stores||[]){const p=store.position;this.anchors.push({kind:'store',position:{...p}});add('box','solid',[p.x,1.1,p.z+1.9],[3.5,2.2,1.3],'#d59bba');add('box','solid',[p.x,2.4,p.z+1.5],[3.9,.22,2],'#744885');for(let i=0;i<7;i++)add('box','solid',[p.x+(i-3)*.52,2.1,p.z+.65],[.52,.18,1.6],i%2?'#fff0d6':'#dd6a89');add('box','solid',[p.x,1.6,p.z+1.22],[2.5,.4,.06],'#633a72');this.ring(p,store.radius||1.5,'#cb8aff');}
    if(content.board){const p=content.board;this.anchors.push({kind:'missions',position:{...p}});for(const side of [-1,1])add('box','solid',[p.x+side*.7,.9,p.z+.2],[.15,1.8,.15],'#805e4d');add('box','solid',[p.x,1.3,p.z+.2],[1.8,1.3,.22],'#805e4d');add('box','solid',[p.x,1.32,p.z+.07],[1.6,1.12,.07],'#eed99b');for(let i=-1;i<=1;i++)add('box','solid',[p.x+i*.4,1.35,p.z+.02],[.28,.58,.04],'#c18757');add('cone','solid',[p.x,2.2,p.z+.2],[2.1,.5,1.3],'#407d80',Math.PI/4);this.ring(p,1,'#ffc965');}
    if(house?.layout.zone_id===zone.id){const p=house.layout.door.position;this.anchors.push({kind:'home',position:{...p}});add('box','solid',[p.x,1.25,p.z-.6],[2.4,2.5,.35],'#74a698');add('box','solid',[p.x,1.1,p.z-.38],[1,2.2,.08],'#315f64');add('box','solid',[p.x+.28,1.1,p.z-.31],[.09,.12,.09],'#e0c47b');add('box','solid',[p.x,2.55,p.z-.45],[2.7,.2,1.1],'#49697a');this.ring(p,house.layout.door.radius||1,'#91f1ce');}
    this.commit();
  }
  add(shape,tag,position,size,color,rotation=0) {const key=shape+':'+tag;if(!this.records.has(key))this.records.set(key,[]);this.records.get(key).push({position,size,color,rotation});}
  ring(p,r,color){this.add('ring','rings',[p.x,.045,p.z],[r,r,r],color,-Math.PI/2);}
  tree(x,z){this.add('box','solid',[x,.9,z],[.3,1.8,.3],'#805e4e');this.add('leaf','solid',[x,2.5,z],[2.6,2.8,2.6],'#4d9875');this.add('leaf','solid',[x+.45,2.4,z+.2],[1.9,2,1.9],'#64ac74');}
  lamp(x,z){this.add('box','solid',[x,1.5,z],[.12,3,.12],'#4b6170');this.add('box','solid',[x+.3,3,z],[.65,.12,.12],'#4b6170');this.add('leaf','lamps',[x+.55,2.9,z],[.38,.35,.38],'#ffffff');this.lampCount++;}
  bench(x,z){for(const y of [.55,1.05])this.add('box','solid',[x,y,z],[1.7,.13,.55],'#b9865d');for(const side of [-1,1])this.add('box','solid',[x+side*.6,.3,z],[.12,.6,.45],'#465968');}
  fence(x,z,width){for(let i=-width/2;i<=width/2;i+=1.2)this.add('box','solid',[x+i,.55,z],[.12,1.1,.12],'#ddd2b9');for(const y of [.35,.8])this.add('box','solid',[x,y,z],[width,.1,.1],'#c8bea6');}
  car(x,z,rotation,color){this.add('box','solid',[x,.55,z],[1.5,.65,3],color,rotation);this.add('box','solid',[x,.95,z],[1.3,.65,1.6],color,rotation);this.add('box','windows',[x,1.04,z],[1.35,.4,1.1],'#ffffff',rotation);for(const side of [-1,1])for(const end of [-1,1]){const dx=side*.74,dz=end*.9;this.add('leaf','solid',[x+dx*Math.cos(rotation)+dz*Math.sin(rotation),.35,z-dx*Math.sin(rotation)+dz*Math.cos(rotation)],[.4,.45,.4],'#293748');}}
  commit(){const dummy=new THREE.Object3D(),color=new THREE.Color();for(const [key,records] of this.records){const [shape,tag]=key.split(':'),mesh=new THREE.InstancedMesh(this.geometries[shape],this.materials[tag],records.length);mesh.name=key;mesh.castShadow=tag==='solid';mesh.receiveShadow=tag==='solid';for(let i=0;i<records.length;i++){const r=records[i];dummy.position.set(...r.position);dummy.scale.set(...r.size);dummy.rotation.set(shape==='ring'?r.rotation:0,shape==='ring'?0:r.rotation,0);dummy.updateMatrix();mesh.setMatrixAt(i,dummy.matrix);color.set(r.color);mesh.setColorAt(i,color);}mesh.instanceMatrix.needsUpdate=true;mesh.instanceColor.needsUpdate=true;mesh.computeBoundingSphere();this.root.add(mesh);this.meshes.push(mesh);}}
  update(clock){const on=clock.phase==='dusk'||clock.phase==='night';this.materials.windows.color.set(on?'#ffe3aa':'#779dab');this.materials.windows.emissiveIntensity=on?1.2:0;this.materials.lamps.color.set(on?'#ffd697':'#879fa9');this.root.userData.lampsOn=on;this.root.userData.windowGlow=this.materials.windows.emissiveIntensity;}
  stats(){return {drawCalls:this.meshes.length,instances:this.meshes.reduce((n,m)=>n+m.count,0),triangles:this.meshes.reduce((n,m)=>n+(m.geometry.index?.count??m.geometry.attributes.position.count)/3*m.count,0),materials:Object.keys(this.materials).length};}
  dispose(){this.root.removeFromParent();for(const mesh of this.meshes)mesh.dispose();for(const g of Object.values(this.geometries))g.dispose();for(const m of Object.values(this.materials))m.dispose();this.meshes=[];this.records.clear();}
}
