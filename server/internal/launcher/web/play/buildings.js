import * as THREE from './vendor/three.module.js';
import {buildingAt,toLocal,wallPoint,wallPanels,doorPosition,cameraObstacles} from './building-layout.js';

// Shared box geometry, per-wall instance batches, and a fixed nearby light pool.
export class BuildingRooms {
  constructor(zone){
    this.zone=zone;this.root=new THREE.Group();this.root.name='shared_buildings';this.geometry=new THREE.BoxGeometry(1,1,1);this.materials=[];this.rooms=[];this.glass=new Map();this.cracks=new Map();this.obstacles=cameraObstacles(zone);
    for(const b of zone.buildings||[])this.rooms.push(this.build(b));
    this.lights=Array.from({length:4},()=>{const light=new THREE.PointLight('#ffd19a',0,13,2);light.castShadow=false;light.visible=false;this.root.add(light);return light;});
  }
  material(color,light,transparent=false){const m=new THREE.MeshStandardMaterial({color:'#'+color,roughness:.85,emissive:'#'+light,emissiveIntensity:.06,transparent,side:THREE.DoubleSide});this.materials.push(m);return m;}
  batch(group,records,material,name){
    if(!records.length)return null;const mesh=new THREE.InstancedMesh(this.geometry,material,records.length),dummy=new THREE.Object3D();mesh.name=name;
    records.forEach((r,i)=>{dummy.position.set(...r.position);dummy.scale.set(...r.size);dummy.rotation.set(0,r.yaw||0,0);dummy.updateMatrix();mesh.setMatrixAt(i,dummy.matrix);});mesh.instanceMatrix.needsUpdate=true;mesh.computeBoundingSphere();mesh.receiveShadow=true;group.add(mesh);return mesh;
  }
  box(group,p,size,material){const m=new THREE.Mesh(this.geometry,material);m.position.set(...p);m.scale.set(...size);m.receiveShadow=true;group.add(m);return m;}
  build(b){
    const group=new THREE.Group();group.name=b.id;group.position.set(b.position.x,0,b.position.z);group.rotation.y=b.yaw;this.root.add(group);
    const walls=new Map(),trim=[],glass=[];
    for(const side of ['front','back','left','right']){
      const horizontal=side==='front'||side==='back',mat=this.material(b.wall_color,b.interior_light_color,true);
      const records=wallPanels(b,side).map(p=>{const point=wallPoint(b,side,p.along);return {position:[point.x,p.y,point.z],size:horizontal?[p.width,p.height,b.wall_thickness]:[b.wall_thickness,p.height,p.width]};});
      walls.set(side,this.batch(group,records,mat,`wall:${side}`));
    }
    for(const o of [b.door,...b.windows]){
      const horizontal=o.side==='front'||o.side==='back',point=wallPoint(b,o.side,o.position.along,0),at=(along,y)=>{const p=wallPoint(b,o.side,along,0);return [p.x,y,p.z];};
      for(const sign of [-1,1])trim.push({position:at(o.position.along+sign*(o.size.width/2+.035),o.position.y),size:horizontal?[.07,o.size.height+.14,.24]:[.24,o.size.height+.14,.07]});
      for(const sign of o===b.door?[1]:[-1,1])trim.push({position:at(o.position.along,o.position.y+sign*(o.size.height/2+.035)),size:horizontal?[o.size.width+.14,.07,.24]:[.24,.07,o.size.width+.14]});
      if(o!==b.door&&!o.open)glass.push({id:`${b.id}:window:${b.windows.indexOf(o)}`,position:[point.x,o.position.y,point.z],size:horizontal?[o.size.width,o.size.height,.025]:[.025,o.size.height,o.size.width]});
    }
    this.batch(group,trim,this.material('dcc8a0',b.interior_light_color),'opening_frames');
    if(b.id==='range_depot'){
      const ribs=[];
      for(const side of ['front','back','left','right'])for(const panel of wallPanels(b,side)){
        for(let along=panel.along-panel.width/2+.25;along<panel.along+panel.width/2;along+=.45){const point=wallPoint(b,side,along,.02);const horizontal=side==='front'||side==='back';ribs.push({position:[point.x,panel.y,point.z],size:horizontal?[.035,panel.height,.045]:[.045,panel.height,.035]});}
      }
      this.batch(group,ribs,this.material('535b4c',b.interior_light_color),'corrugated_siding');
      const door=wallPoint(b,b.door.side,b.door.position.along,.7);
      this.box(group,[door.x,3.2,door.z],[b.door.size.width+1.3,.12,1.5],this.material('414c44',b.interior_light_color));
      const vents=[];for(let n=0;n<12;n++)vents.push({position:[-3+n*.05,b.height+.25,0],size:[.023,.42,1.1]});
      this.batch(group,vents,this.material('74796b',b.interior_light_color),'roof_vent_fins');
    }
    const glassMaterial=new THREE.MeshBasicMaterial({color:'#b4dce9',transparent:true,opacity:.18,depthWrite:false,side:THREE.DoubleSide});this.materials.push(glassMaterial);const glassBatch=this.batch(group,glass,glassMaterial,'window_glass');glass.forEach((g,index)=>this.glass.set(g.id,{mesh:glassBatch,index,definition:b,opening:b.windows[Number(g.id.split(':').at(-1))]}));
    this.box(group,[0,-.025,0],[b.footprint.x,.1,b.footprint.z],this.material(b.floor_color,b.interior_light_color));
    const roof=this.box(group,[0,b.height+b.roof.thickness/2,0],[b.footprint.x+.15,b.roof.thickness,b.footprint.z+.15],this.material(b.roof.color,b.interior_light_color,true));roof.name='roof_and_ceiling';
    const lightPanel=this.box(group,[0,b.height-.09,0],[1.5,.04,.65],this.material('fff1d6',b.interior_light_color));lightPanel.name='ceiling_lamp';
    const doors=[],horizontal=b.door.side==='front'||b.door.side==='back';
    for(const sign of [-1,1]){const p=wallPoint(b,b.door.side,b.door.position.along+sign*b.door.size.width/4,0),door=this.box(group,[p.x,b.door.position.y,p.z],horizontal?[b.door.size.width/2-.025,b.door.size.height,.06]:[.06,b.door.size.height,b.door.size.width/2-.025],this.material('567481',b.interior_light_color));door.name='sliding_door';doors.push({mesh:door,sign});}
    return {definition:b,group,walls,roof,lightPanel,doors,open:0};
  }
  updateSurfaces(states){
    for(const [id,state] of states||[]){
      const pane=this.glass.get(id);if(!pane)continue;
      if(state.broken){const matrix=new THREE.Matrix4().makeScale(0,0,0);pane.mesh.setMatrixAt(pane.index,matrix);pane.mesh.instanceMatrix.needsUpdate=true;this.cracks.get(id)?.removeFromParent();continue;}
      if(this.cracks.get(id)?.userData.hits===state.hits||!state.hits)continue;
      const previous=this.cracks.get(id);previous?.removeFromParent();previous?.geometry.dispose();previous?.material.dispose();
      const vertices=[],b=pane.definition,o=pane.opening,angle=b.yaw+(o.side==='left'||o.side==='right'?Math.PI/2:0),tangent=new THREE.Vector3(Math.cos(angle),0,-Math.sin(angle)),normal=new THREE.Vector3(Math.sin(angle),0,Math.cos(angle));
      for(const point of state.cracks||[]){const origin=new THREE.Vector3(point.x,point.y,point.z).addScaledVector(normal,.02);for(let n=0;n<7;n++){const a=n*Math.PI*2/7,length=.07+(n%3)*.045,end=origin.clone().addScaledVector(tangent,Math.cos(a)*length);end.y+=Math.sin(a)*length;vertices.push(...origin.toArray(),...end.toArray());}}
      const geometry=new THREE.BufferGeometry();geometry.setAttribute('position',new THREE.Float32BufferAttribute(vertices,3));const lines=new THREE.LineSegments(geometry,new THREE.LineBasicMaterial({color:'#e8f7fa',transparent:true,opacity:.9}));lines.userData.hits=state.hits;this.root.add(lines);this.cracks.set(id,lines);
    }
  }
  update(clock,player,entities,camera,dt,quality='low',surfaces,height=0){
    this.updateSurfaces(surfaces);
    const candidate=buildingAt(this.zone,player),inside=candidate&&height<candidate.height?candidate:null,night=clock.phase==='night'||clock.phase==='dusk',blend=1-Math.exp(-dt*12),hints=[];
    for(const room of this.rooms){
      const b=room.definition,door=doorPosition(b),near=entities.some(e=>Math.hypot(e.position.x-door.x,e.position.z-door.z)<2);
      room.open+=(Number(near)-room.open)*blend;
      for(const {mesh,sign} of room.doors){const p=wallPoint(b,b.door.side,b.door.position.along+sign*(b.door.size.width/4+room.open*b.door.size.width*.57),0);mesh.position.x=p.x;mesh.position.z=p.z;}
      const localCamera=toLocal(b,camera),side=Math.abs(localCamera.x/b.footprint.x)>Math.abs(localCamera.z/b.footprint.z)?localCamera.x>0?'right':'left':localCamera.z>0?'front':'back';
      for(const [key,wall] of room.walls){wall.material.opacity+=((inside===b&&key===side?.12:1)-wall.material.opacity)*blend;wall.material.depthWrite=wall.material.opacity>.5;wall.material.emissiveIntensity=night?.08:.02;}
      room.roof.material.opacity+=((inside===b?.035:1)-room.roof.material.opacity)*blend;room.roof.material.depthWrite=room.roof.material.opacity>.5;room.lightPanel.visible=inside!==b;room.lightPanel.material.emissiveIntensity=night?1.6:.5;
      if(Math.hypot(player.x-door.x,player.z-door.z)<3)hints.push({id:b.id,position:door,title:`${b.title} · ${inside===b?'Exit':'Enter'}`});
    }
    const candidates=this.rooms.map(r=>({b:r.definition,d:Math.hypot(player.x-r.definition.position.x,player.z-r.definition.position.z)})).filter(c=>c.d<30).sort((a,b)=>a.d-b.d||a.b.id.localeCompare(b.b.id));
    this.lights.forEach((light,i)=>{const b=candidates[i]?.b;light.visible=!!b&&i<(quality==='low'?2:4);if(b){light.position.set(b.position.x,b.height-.7,b.position.z);light.color.set('#'+b.interior_light_color);light.intensity=night?22:9;}});
    this.root.userData.inside=inside?.id||'';this.root.userData.dynamicLights=this.lights.filter(l=>l.visible).length;
    return hints;
  }
  dispose(){this.root.removeFromParent();this.geometry.dispose();for(const m of this.materials)m.dispose();for(const c of this.cracks.values()){c.geometry.dispose();c.material.dispose();}for(const light of this.lights)light.dispose();this.rooms=[];}
}
