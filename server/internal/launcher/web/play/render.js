import * as THREE from './vendor/three.module.js';
import {colorFor, cameraDirection} from './model.js';

const QUALITY={low:{ratio:1,shadows:false,lamps:0},medium:{ratio:1.5,shadows:false,lamps:2},high:{ratio:2,shadows:true,lamps:4}};

export class Renderer {
  constructor(canvas,minimap,model,scene) {
    this.canvas=canvas;this.map=minimap;this.model=model;this.scene=scene;
    this.topDown=false;this.yaw=0;this.pitch=.52;this.distance=17;this.width=0;this.height=0;this.zoneKey='';this.lastAt=0;this.frames=0;this.fpsAt=0;this.renderFrames=0;
    this.geometries=new Map();this.materials=new Map();this.avatars=new Map();this.markers=new Map();this.lamps=[];
    this.root=new THREE.Scene();this.root.background=new THREE.Color('#547c91');this.root.fog=new THREE.Fog(this.root.background,45,130);
    this.world=new THREE.Group();this.root.add(this.world);
    this.camera=new THREE.PerspectiveCamera(55,1,.1,180);this.overhead=new THREE.OrthographicCamera(-20,20,20,-20,.1,180);
    this.target=new THREE.Vector3();this.projected=new THREE.Vector3();this.follow=new THREE.Vector3();this.sky=new THREE.Color();
    this.ambient=new THREE.HemisphereLight('#d3efff','#384f41',2);this.root.add(this.ambient);
    this.sun=new THREE.DirectionalLight('#ffe4b5',2);this.sun.castShadow=true;this.sun.shadow.mapSize.set(1024,1024);
    Object.assign(this.sun.shadow.camera,{left:-25,right:25,top:25,bottom:-25,near:.5,far:100});this.sun.shadow.bias=-.001;this.root.add(this.sun,this.sun.target);
    this.webgl=new THREE.WebGLRenderer({canvas,antialias:false,powerPreference:'low-power'});
    this.webgl.outputColorSpace=THREE.SRGBColorSpace;this.webgl.toneMapping=THREE.ACESFilmicToneMapping;this.webgl.shadowMap.type=THREE.PCFShadowMap;
    this.labels=document.createElement('div');this.labels.className='world-labels';canvas.after(this.labels);
    this.events=new AbortController();const options={signal:this.events.signal};this.drag=null;
    canvas.addEventListener('pointerdown',e=>{if(e.button!==0&&e.button!==2)return;this.drag={id:e.pointerId,x:e.clientX,y:e.clientY};canvas.setPointerCapture(e.pointerId);},options);
    canvas.addEventListener('pointermove',e=>{if(!this.drag||this.drag.id!==e.pointerId||this.topDown)return;this.yaw-=(e.clientX-this.drag.x)*.006;this.pitch=THREE.MathUtils.clamp(this.pitch+(e.clientY-this.drag.y)*.004,.2,1.15);this.drag.x=e.clientX;this.drag.y=e.clientY;},options);
    for(const type of ['pointerup','pointercancel','lostpointercapture'])canvas.addEventListener(type,()=>{this.drag=null;},options);
    canvas.addEventListener('contextmenu',e=>e.preventDefault(),options);
    canvas.addEventListener('wheel',e=>{e.preventDefault();this.distance=THREE.MathUtils.clamp(this.distance+e.deltaY*.015,8,32);},{...options,passive:false});
    canvas.addEventListener('webglcontextlost',e=>{e.preventDefault();canvas.dataset.context='lost';},options);
    canvas.addEventListener('webglcontextrestored',()=>{canvas.dataset.context='ready';},options);
    this.setQuality('medium');canvas.dataset.context='ready';
  }
  setQuality(value) {
    this.quality=QUALITY[value]?value:'medium';const q=QUALITY[this.quality];
    this.webgl.setPixelRatio(Math.min(globalThis.devicePixelRatio||1,q.ratio));this.webgl.shadowMap.enabled=q.shadows;this.canvas.dataset.quality=this.quality;
    for(const mat of this.materials.values())mat.needsUpdate=true;
  }
  movement(x,z) {return cameraDirection(x,z,this.topDown?0:this.yaw);}
  geometry(kind) {
    if(!this.geometries.has(kind))this.geometries.set(kind,kind==='ring'?new THREE.RingGeometry(.85,1,24):new THREE.BoxGeometry(1,1,1));return this.geometries.get(kind);
  }
  material(color,glow=false) {
    const key=`${color}:${glow}`;if(!this.materials.has(key))this.materials.set(key,new THREE.MeshStandardMaterial({color,roughness:1,...(glow?{emissive:color,emissiveIntensity:.8}:{})}));return this.materials.get(key);
  }
  box(parent,x,y,z,w,h,d,color,glow=false) {
    const mesh=new THREE.Mesh(this.geometry('box'),this.material(color,glow));mesh.position.set(x,y,z);mesh.scale.set(w,h,d);mesh.castShadow=!glow;mesh.receiveShadow=true;parent.add(mesh);return mesh;
  }
  label(parent,text,color='#e5efff') {
    const element=document.createElement('span');element.textContent=text;element.style.color=color;this.labels.append(element);parent.userData.label=element;
  }
  drop(group) {group.traverse(o=>{o.userData.label?.remove();if(o.isLight)o.dispose();});group.removeFromParent();}
  rebuild(house) {
    const interior=this.model.zoneID.startsWith('house:'),mission=this.model.mission,key=JSON.stringify([this.model.zoneID,this.model.zone.bounds,house?.home_id]);if(key===this.zoneKey)return;
    this.zoneKey=key;this.drop(this.world);this.world=new THREE.Group();this.root.add(this.world);this.lamps=[];
    for(const entry of this.avatars.values())this.drop(entry.group);this.avatars.clear();for(const marker of this.markers.values())this.drop(marker);this.markers.clear();
    const b=this.model.zone.bounds,w=b.max.x-b.min.x,d=b.max.z-b.min.z,cx=(b.min.x+b.max.x)/2,cz=(b.min.z+b.max.z)/2;
    this.box(this.world,cx,-.15,cz,w,.3,d,interior?'#494a61':'#426a5b');
    if(interior){this.box(this.world,cx,1.8,b.min.z,w,3.6,.22,'#686279');this.box(this.world,b.min.x,1.8,cz,.22,3.6,d,'#686279');this.box(this.world,b.max.x,1.8,cz,.22,3.6,d,'#686279');}
    else if(!mission){
      this.box(this.world,0,.012,cz,6,.024,d,'#637887');this.box(this.world,cx,.014,0,w,.028,6,'#637887');
      for(const building of this.scene.buildings||[]){
        const [x,y,z]=building.position,[bw,bh,bd]=building.size;this.box(this.world,x,y,z,bw,bh,bd,`#${building.color}`);this.box(this.world,x,y+bh/2+.15,z,bw+.3,.3,bd+.3,'#35495f');
        for(let floor=0;floor<Math.floor(bh/2);floor++)for(let i=-1;i<=1;i++)this.box(this.world,x+i*2,y-bh/2+1+floor*2,z+bd/2+.02,.7,.9,.04,'#ffda8f',true);
      }
      for(const [x,z] of this.scene.trees||[]){this.box(this.world,x,.8,z,.35,1.6,.35,'#77634e');this.box(this.world,x,2.3,z,2,1.8,2,'#548575');}
      for(const [x,z] of this.scene.lamps||[]){this.box(this.world,x,1.3,z,.12,2.6,.12,'#697b8e');this.box(this.world,x,2.65,z,.35,.22,.35,'#ffda8f',true);const light=new THREE.PointLight('#ffda8f',0,9,2);light.position.set(x,2.5,z);this.world.add(light);this.lamps.push(light);}
    }
    this.target.set(this.model.position.x,1,this.model.position.z);
  }
  marker(key,point,title,color,shape='board') {
    let group=this.markers.get(key);
    if(!group){group=new THREE.Group();const ring=new THREE.Mesh(this.geometry('ring'),this.material(color));ring.rotation.x=-Math.PI/2;ring.position.y=.04;group.add(ring);
      if(shape!=='ring')this.box(group,0,shape==='door'?1.1:.75,0,shape==='door'?.85:.7,shape==='door'?2.2:1.5,.2,color);
      this.label(group,title,color);this.markers.set(key,group);this.root.add(group);
    }
    group.userData.seen=true;group.position.set(point.position.x,0,point.position.z);group.children[0].scale.setScalar(point.radius||1);
    for(const child of group.children)child.material=this.material(color);group.userData.label.textContent=title;group.userData.label.style.color=color;
  }
  avatar(entity,position,dt) {
    const appearance=entity.appearance||{},key=JSON.stringify(appearance);let entry=this.avatars.get(entity.id);
    if(!entry||entry.key!==key){
      if(entry)this.drop(entry.group);const group=new THREE.Group(),parts=[],top=colorFor(appearance.full_skin||appearance.top,'#637eab'),bottom=colorFor(appearance.full_skin||appearance.bottom,'#344967');
      parts.push(this.box(group,-.18,.4,0,.25,.7,.32,bottom),this.box(group,.18,.4,0,.25,.7,.32,bottom));
      this.box(group,-.18,.1,-.07,.28,.2,.45,colorFor(appearance.shoes,'#1f2c43'));this.box(group,.18,.1,-.07,.28,.2,.45,colorFor(appearance.shoes,'#1f2c43'));
      this.box(group,0,1.15,0,.68,.8,.4,top);parts.push(this.box(group,-.47,1.14,0,.22,.75,.3,top),this.box(group,.47,1.14,0,.22,.75,.3,top));
      this.box(group,0,1.8,0,.43,.43,.43,'#d9bfa1');this.box(group,0,1.82,-.23,.24,.07,.04,'#344967');
      if(appearance.head)this.box(group,0,2.06,-.03,.6,.18,.54,colorFor(appearance.head));
      if(appearance.accessory){const halo=new THREE.Mesh(this.geometry('ring'),this.material(colorFor(appearance.accessory),true));halo.rotation.x=-Math.PI/2;halo.scale.setScalar(.4);halo.position.y=2.4;group.add(halo);}
      if(appearance.full_skin){this.box(group,-.48,1.15,.12,.15,1.1,.6,top);this.box(group,.48,1.15,.12,.15,1.1,.6,top);}
      this.label(group,entity.name,entity.id===this.model.selfID?'#afffe3':'#edf3ff');this.root.add(group);entry={key,group,parts,last:{...position},stride:0};this.avatars.set(entity.id,entry);
    }
    const speed=Math.hypot(position.x-entry.last.x,position.z-entry.last.z)/Math.max(.001,dt);entry.stride+=Math.min(speed,10)*dt*2;
    entry.parts.forEach((part,i)=>{part.rotation.x=speed>.05?Math.sin(entry.stride+(i%2)*Math.PI)*.35:0;});
    entry.group.position.set(position.x,0,position.z);entry.group.rotation.y=this.model.renderYaw?.(entity)??0;entry.group.userData.label.textContent=`${entity.name}${entity.id===this.model.selfID?' · you':''}`;entry.last={...position};entry.seen=true;
  }
  updateLabels(camera) {
    for(const group of [...this.avatars.values()].map(e=>e.group).concat([...this.markers.values()])){
      const label=group.userData.label;this.projected.copy(group.position);this.projected.y=2.8;this.projected.project(camera);
      const visible=this.projected.z>-1&&this.projected.z<1&&Math.abs(this.projected.x)<1&&Math.abs(this.projected.y)<1;label.hidden=!visible;
      if(visible)label.style.transform=`translate(${(this.projected.x*.5+.5)*this.width}px,${(-this.projected.y*.5+.5)*this.height}px) translate(-50%,-100%)`;
    }
  }
  draw(house,now) {
    if(this.canvas.dataset.context==='lost')return;const rect=this.canvas.getBoundingClientRect();if(!rect.width||!rect.height||!this.model.zoneID)return;
    if(rect.width!==this.width||rect.height!==this.height){this.width=rect.width;this.height=rect.height;this.webgl.setSize(this.width,this.height,false);this.camera.aspect=this.width/this.height;this.camera.updateProjectionMatrix();}
    this.rebuild(house);const dt=Math.min(.1,Math.max(.001,(now-this.lastAt)/1000));this.lastAt=now;
    const clock=this.model.clock(),daylight=Math.max(0,Math.sin((clock.fraction-.25)*Math.PI*2)),interior=this.model.zoneID.startsWith('house:'),mission=this.model.mission;
    this.sky.set('#13233f').lerp(new THREE.Color('#83b8cf'),daylight);if(clock.phase==='dawn'||clock.phase==='dusk')this.sky.lerp(new THREE.Color('#d99e92'),.4);
    this.root.background.copy(this.sky);this.root.fog.color.copy(this.sky);this.canvas.dataset.sky=this.sky.getHexString();this.ambient.intensity=interior?1.7:.7+daylight*1.4;this.sun.intensity=interior?.5:.15+daylight*2.6;
    const p=this.model.position,angle=clock.fraction*Math.PI*2;this.sun.position.set(p.x+Math.cos(angle)*30,8+daylight*35,p.z+Math.sin(angle)*30);this.sun.target.position.set(p.x,0,p.z);this.sun.target.updateMatrixWorld();
    this.lamps.forEach((light,i)=>{light.visible=i<QUALITY[this.quality].lamps&&daylight<.3;light.intensity=6*(1-daylight);});
    for(const material of this.materials.values())if(material.emissive.getHex())material.emissiveIntensity=.08+(1-daylight)*.9;
    this.target.lerp(this.follow.set(p.x,1,p.z),1-Math.exp(-dt*10));const aspect=this.width/this.height,reach=this.distance*1.2;
    Object.assign(this.overhead,{left:-reach*aspect,right:reach*aspect,top:reach,bottom:-reach});this.overhead.updateProjectionMatrix();this.overhead.position.set(this.target.x,60,this.target.z);this.overhead.up.set(0,0,-1);this.overhead.lookAt(this.target);
    this.camera.position.set(this.target.x+Math.sin(this.yaw)*Math.cos(this.pitch)*this.distance,this.target.y+Math.sin(this.pitch)*this.distance,this.target.z+Math.cos(this.yaw)*Math.cos(this.pitch)*this.distance);this.camera.lookAt(this.target);
    const camera=this.topDown?this.overhead:this.camera;camera.updateMatrixWorld();this.canvas.dataset.cameraYaw=String(this.topDown?0:this.yaw);
    for(const marker of this.markers.values())marker.userData.seen=false;
    if(mission){for(const o of mission.objectives||[])if(o.position)this.marker(`objective:${o.id}`,o,o.title||o.id,o.state==='complete'?'#65b69a':o.state==='locked'?'#697b96':'#f8cf8e','ring');for(const [i,ping] of (mission.pings||[]).entries())this.marker(`ping:${i}`,{position:ping.position,radius:1},'Ping','#e4afff','ring');}
    else if(interior&&house){this.marker('exit',house.layout.exit,'Exit · H','#91f1ce','door');this.marker('mirror',house.layout.mirror,'Mirror · E','#cfafff','mirror');}
    else if(!interior){if(house?.layout.zone_id===this.model.zoneID)this.marker('home',house.layout.door,'Home · H','#91f1ce','door');if(this.scene.board)this.marker('board',{position:this.scene.board,radius:1},'Missions · M','#f8ce85');for(const [i,store] of (this.model.zone.clothing_stores||[]).entries())this.marker(`store:${i}`,store,'Clothing store · E','#cfafff');}
    for(const [key,marker] of this.markers)if(!marker.userData.seen){this.drop(marker);this.markers.delete(key);}
    const entities=[...this.model.entities.values()];if(mission&&!this.model.entities.has(this.model.selfID))entities.push({id:this.model.selfID,name:this.playerName||'You',position:p,appearance:this.selfAppearance||{}});
    for(const entry of this.avatars.values())entry.seen=false;for(const entity of entities)this.avatar(entity,this.model.renderPosition(entity),dt);
    for(const [id,entry] of this.avatars)if(!entry.seen){this.drop(entry.group);this.avatars.delete(id);}
    this.webgl.render(this.root,camera);this.updateLabels(camera);this.drawMap(house,entities);
    this.canvas.dataset.drawCalls=String(this.webgl.info.render.calls);this.canvas.dataset.avatars=String(this.avatars.size);this.canvas.dataset.renderFrames=String(++this.renderFrames);this.frames++;
    if(now-this.fpsAt>=1000){this.canvas.dataset.fps=String(Math.round(this.frames*1000/(now-this.fpsAt)));this.frames=0;this.fpsAt=now;}
  }
  drawMap(house,entities) {
    const c=this.map.getContext('2d'),w=this.map.width,h=this.map.height,p=this.model.position,interior=this.model.zoneID.startsWith('house:'),mission=this.model.mission;
    const range=interior?12:mission?Math.max(12,(this.model.zone.bounds.max.x-this.model.zone.bounds.min.x)/2):64;
    c.fillStyle='#0a1425';c.fillRect(0,0,w,h);c.strokeStyle='#2c4260';c.strokeRect(1,1,w-2,h-2);
    const dot=(pos,color,r=3)=>{const x=w/2+(pos.x-p.x)/range*(w/2-7),y=h/2+(pos.z-p.z)/range*(h/2-7);if(x<4||x>w-4||y<4||y>h-4)return;c.fillStyle=color;c.beginPath();c.arc(x,y,r,0,Math.PI*2);c.fill();};
    if(mission){for(const o of mission.objectives||[])if(o.position)dot(o.position,o.state==='complete'?'#65b69a':'#f8ce85');}
    else if(interior&&house){dot(house.layout.exit.position,'#91f1ce',4);dot(house.layout.mirror.position,'#cfafff',4);}
    else{if(house)dot(house.layout.door.position,'#91f1ce',4);if(this.scene.board)dot(this.scene.board,'#f8ce85',4);for(const store of this.model.zone.clothing_stores||[])dot(store.position,'#cfafff',4);}
    for(const e of entities)dot(this.model.renderPosition(e),e.id===this.model.selfID?'#afffe3':'#78a6ec',e.id===this.model.selfID?4:3);c.fillStyle='#829cb9';c.font='9px system-ui';c.fillText(`N ↑ · ±${Math.round(range)}m`,7,12);
  }
  dispose() {
    this.events.abort();this.labels.remove();this.root.traverse(o=>{if(o.isLight)o.dispose();});for(const geometry of this.geometries.values())geometry.dispose();for(const material of this.materials.values())material.dispose();this.webgl.dispose();this.avatars.clear();this.markers.clear();
  }
}
