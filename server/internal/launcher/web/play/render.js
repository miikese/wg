import {presentation} from './tactical.js';
import * as THREE from './vendor/three.module.js';
import {City} from './city.js';
import {Life} from './life.js';
import {SkyCycle} from './sky.js';
import {CharacterLibrary} from './characters.js';
import {colorFor, cameraDirection} from './model.js';
import {colliderParts} from './collision.js';
import {BuildingRooms} from './buildings.js';
import {groundAt} from './traversal.js';
import {buildingAt,constrainCamera} from './building-layout.js';
import {Furnishings} from './furniture.js';
import {LowQualityBudget,FrameCadence,warmAsset,disposeAfterWarmups} from './quality-budget.js';
import {furnitureView,furnitureCameraYaw} from './furniture-layout.js';

const QUALITY={low:{ratio:1,shadows:false,lamps:0,haze:false,rim:false,shafts:false},medium:{ratio:1,shadows:false,lamps:2,haze:true,rim:true,shafts:false},high:{ratio:2,shadows:true,lamps:4,haze:true,rim:true,shafts:true},ultra:{ratio:3,shadows:true,lamps:5,haze:true,rim:true,shafts:true}};
export class Renderer {
  constructor(canvas,minimap,model,scene) {
    this.canvas=canvas;this.map=minimap;this.model=model;this.scene=scene;
    this.topDown=false;this.yaw=0;this.pitch=Math.atan2(1.2,5);this.distance=5;this.width=0;this.height=0;this.zoneKey='';this.lastAt=0;this.frames=0;this.fpsAt=0;this.renderFrames=0;
    this.characters=new CharacterLibrary({operator:scene.operator,gaitSpeeds:scene.animation_speeds,profile:scene.operator_profile});this.characters.footIK=scene.foot_ik;this.characters.groundSampler=point=>groundAt(this.model.zone,{x:point.x,z:point.z},point.y+.3);this.characters.weaponGrips=scene.weapon_grips;this.characters.weaponHolds=scene.weapon_holds;this.geometries=new Map();this.materials=new Map();this.avatars=new Map();this.markers=new Map();this.lamps=[];this.qualityBudget=new LowQualityBudget();
    this.root=new THREE.Scene();this.root.background=null;this.root.fog=new THREE.Fog('#b8dfe8',45,115);this.skyCycle=new SkyCycle(model.content.world.clock);this.root.add(this.skyCycle.root);this.city=null;this.life=null;
    this.world=new THREE.Group();this.root.add(this.world);
    this.camera=new THREE.PerspectiveCamera(55,1,.1,180);this.overhead=new THREE.OrthographicCamera(-20,20,20,-20,.1,180);
    this.target=new THREE.Vector3();this.projected=new THREE.Vector3();this.follow=new THREE.Vector3();this.sky=new THREE.Color();
    this.ambient=new THREE.HemisphereLight('#d3efff','#384f41',2);this.root.add(this.ambient);
    this.actorFill=new THREE.DirectionalLight('#d5e1df',scene.art.player_fill||.55);this.root.add(this.actorFill,this.actorFill.target);
    this.sun=new THREE.DirectionalLight('#ffe4b5',2);this.sun.castShadow=true;this.sun.shadow.mapSize.set(1024,1024);
    Object.assign(this.sun.shadow.camera,{left:-25,right:25,top:25,bottom:-25,near:.5,far:100});this.sun.shadow.bias=-.001;this.root.add(this.sun,this.sun.target);
    // Warm key/rim used for the golden-hour look: the key blends the sun toward
    // ~3400 K and the rim back-lights characters for a soft silhouette edge.
    this.sunColor=this.sun.color.getHex();this.rimLight=new THREE.DirectionalLight('#ffd9b0',0);this.rimLight.castShadow=false;this.root.add(this.rimLight,this.rimLight.target);
    // Pooled additive light-shaft quads (sun beams + window shafts), tier-gated;
    // the shared pool is reused every frame with zero per-frame allocations.
    this.shafts=[];const shaftMaterial=new THREE.MeshBasicMaterial({color:'#ffd9a0',transparent:true,opacity:0,blending:THREE.AdditiveBlending,depthWrite:false});for(let i=0;i<5;i++){const m=new THREE.Mesh(new THREE.PlaneGeometry(1,1),shaftMaterial.clone());m.renderOrder=-2;m.frustumCulled=false;m.visible=false;this.shafts.push(m);this.root.add(m);}this.shaftMaterial=shaftMaterial;
    this.webgl=new THREE.WebGLRenderer({canvas,antialias:false,powerPreference:'high-performance'});
    this.frameCadence=new FrameCadence();this.characters.prepareAsset=object=>warmAsset(this.webgl,object,this.camera,this.root);
    this.webgl.outputColorSpace=THREE.SRGBColorSpace;this.webgl.toneMapping=THREE.ACESFilmicToneMapping;this.webgl.shadowMap.type=THREE.PCFShadowMap;
    this.labels=document.createElement('div');this.labels.className='world-labels';canvas.after(this.labels);
    this.events=new AbortController();const options={signal:this.events.signal};this.drag=null;
    canvas.addEventListener('pointerdown',e=>{if(this.drag||e.button!==0&&e.button!==2)return;this.drag={id:e.pointerId,x:e.clientX,y:e.clientY};canvas.setPointerCapture(e.pointerId);},options);
    canvas.addEventListener('dblclick',()=>{if(this.shooterSettings)canvas.requestPointerLock?.();},options);
    globalThis.document?.addEventListener('mousemove',e=>{if(globalThis.document?.pointerLockElement===canvas)this.orbit(e.movementX*.0025,e.movementY*.0025,1);},options);
    canvas.addEventListener('pointermove',e=>{if(globalThis.document?.pointerLockElement===canvas||!this.drag||this.drag.id!==e.pointerId)return;this.orbit((e.clientX-this.drag.x)*.0025,(e.clientY-this.drag.y)*.0025,1);this.drag.x=e.clientX;this.drag.y=e.clientY;},options);
    const endDrag=()=>{const drag=this.drag;this.drag=null;if(drag&&canvas.hasPointerCapture(drag.id))canvas.releasePointerCapture(drag.id);};
    for(const type of ['pointerup','pointercancel','lostpointercapture'])canvas.addEventListener(type,e=>{if(this.drag?.id===e.pointerId)endDrag();},options);
    window.addEventListener('blur',endDrag,options);
    canvas.addEventListener('contextmenu',e=>e.preventDefault(),options);
    canvas.addEventListener('wheel',e=>{e.preventDefault();this.zoom(e.deltaY*.015);},{...options,passive:false});
    canvas.addEventListener('webglcontextlost',e=>{e.preventDefault();canvas.dataset.context='lost';},options);
    canvas.addEventListener('webglcontextrestored',()=>{canvas.dataset.context='ready';},options);
    document.addEventListener('visibilitychange',()=>{this.frames=0;this.fpsAt=performance.now();this.qualityBudget.pause(this.fpsAt);},options);
    this.setQuality('medium');canvas.dataset.context='ready';
  }
  setQuality(value) {
    this.quality=QUALITY[value]?value:'medium';const q=QUALITY[this.quality];
    this.frameCadence.reset();
    this.qualityBudget.reset(this.lastAt,this.quality==='low'?.5:.7);this.webgl.setPixelRatio(Math.min(globalThis.devicePixelRatio||1,q.ratio));this.webgl.shadowMap.enabled=q.shadows;this.canvas.dataset.quality=this.quality;this.canvas.dataset.renderScale=String(this.webgl.getPixelRatio());
    for(const mat of this.materials.values())mat.needsUpdate=true;
  }
  movement(x,z) {return cameraDirection(x,z,this.topDown?0:this.yaw);}
  get ready(){
    if(this.bootReady)return true;
    const rig=this.avatars.get(this.model.selfID)?.rig,weapon=this.weaponView?.third.get(this.model.selfID)?.model;
    const operatorReady=rig&&(rig.loaded[0]?.userData.shadersReady!==false&&(rig.loaded.length>0||rig.root.userData.assetError||!this.scene.operator));
    this.bootReady=!!(operatorReady&&(weapon?.userData.assetReady||weapon?.userData.assetError));return this.bootReady;
  }
  orbit(x,z,seconds) {if(this.topDown)return;const sensitivity=this.shooterSettings?.sensitivity||1;this.yaw-=x*seconds*2.4*sensitivity;this.pitch=THREE.MathUtils.clamp(this.pitch+z*seconds*1.6*sensitivity*(this.shooterSettings?.invert?-1:1),this.shooterSettings?-.6:.2,1.15);}
  zoom(amount) {this.distance=THREE.MathUtils.clamp(this.distance+amount,3,12);}
  setColliderDebug(visible){this.showColliders=visible;if(this.colliderWire)this.colliderWire.visible=visible;}
  rebuildColliderDebug(){
    this.colliderWire?.removeFromParent();this.colliderGeometry?.dispose();this.colliderMaterial?.dispose();
    const points=[];
    for(const c of this.model.zone.colliders||[])for(const part of colliderParts(c)){
      const shape=[];
      if(part.radius){for(let i=0;i<24;i++)shape.push([Math.cos(i*Math.PI/12)*part.radius,Math.sin(i*Math.PI/12)*part.radius]);}
      else shape.push([-part.size.x/2,-part.size.z/2],[part.size.x/2,-part.size.z/2],[part.size.x/2,part.size.z/2],[-part.size.x/2,part.size.z/2]);
      const at=(p,y)=>[part.position.x+p[0]*Math.cos(part.yaw)+p[1]*Math.sin(part.yaw),y,part.position.z-p[0]*Math.sin(part.yaw)+p[1]*Math.cos(part.yaw)];
      for(let i=0;i<shape.length;i++){
        const a=shape[i],b=shape[(i+1)%shape.length];points.push(...at(a,.035),...at(b,.035),...at(a,c.height),...at(b,c.height),...at(a,.035),...at(a,c.height));
      }
    }
    this.colliderGeometry=new THREE.BufferGeometry();this.colliderGeometry.setAttribute('position',new THREE.Float32BufferAttribute(points,3));
    this.colliderMaterial=new THREE.LineBasicMaterial({color:'#ff647c',depthTest:false,transparent:true,opacity:.8});
    this.colliderWire=new THREE.LineSegments(this.colliderGeometry,this.colliderMaterial);this.colliderWire.name='collider_wireframes';this.colliderWire.visible=!!this.showColliders;this.colliderWire.renderOrder=10;this.root.add(this.colliderWire);
  }
  geometry(kind) {
    if(!this.geometries.has(kind))this.geometries.set(kind,kind==='ring'?new THREE.RingGeometry(.85,1,24):new THREE.BoxGeometry(1,1,1));return this.geometries.get(kind);
  }
  material(color,glow=false) {
    // Three r160 accepts comma-separated HSL; CSS labels also accept spaces.
    const tint=color.startsWith('hsl(')?color.replace(/\s+/g,','):color;
    const key=`${tint}:${glow}`;if(!this.materials.has(key))this.materials.set(key,new THREE.MeshStandardMaterial({color:tint,roughness:1,...(glow?{emissive:tint,emissiveIntensity:.8}:{})}));return this.materials.get(key);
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
    this.zoneKey=key;this.seatViewID='';this.furnishings?.dispose();this.furnishings=null;this.rooms?.dispose();this.rooms=null;this.city?.dispose();this.city=null;this.life?.dispose();this.life=null;this.drop(this.world);this.world=new THREE.Group();this.root.add(this.world);this.lamps=[];
    this.rebuildColliderDebug();
    for(const entry of this.avatars.values()){entry.rig.dispose();this.drop(entry.group);}this.avatars.clear();for(const marker of this.markers.values())this.drop(marker);this.markers.clear();
    const b=this.model.zone.bounds,w=b.max.x-b.min.x,d=b.max.z-b.min.z,cx=(b.min.x+b.max.x)/2,cz=(b.min.z+b.max.z)/2;
    if(interior||mission)this.box(this.world,cx,-.15,cz,w,.3,d,interior?'#494a61':'#426a5b');
    if(interior){this.box(this.world,cx,1.8,b.min.z,w,3.6,.22,'#686279');this.box(this.world,b.min.x,1.8,cz,.22,3.6,d,'#686279');this.box(this.world,b.max.x,1.8,cz,.22,3.6,d,'#686279');}
    else if(!mission){this.city=new City(this.scene,this.model.zone,house);this.world.add(this.city.root);this.rooms=new BuildingRooms(this.model.zone);this.world.add(this.rooms.root);this.furnishings=new Furnishings(this.model.zone);this.world.add(this.furnishings.root);this.life=new Life(this.model.zone);this.world.add(this.life.root);}
    if(mission)for(const c of this.model.zone.colliders||[]){const wall=this.box(this.world,c.position.x,c.height/2,c.position.z,c.size.x,c.height,c.size.z,'#'+c.color);if(wall)wall.rotation.y=-(c.yaw||0);}
    this.target.set(this.model.position.x,1,this.model.position.z);
  }
  marker(key,point,title,color,shape='board') {
    let group=this.markers.get(key);
    if(!group){group=new THREE.Group();const ring=new THREE.Mesh(this.geometry('ring'),this.material(color));ring.rotation.x=-Math.PI/2;ring.position.y=.04;group.add(ring);
      if(shape!=='ring'&&!(this.city&&['home','board'].includes(key)||this.city&&key.startsWith('store:')))this.box(group,0,shape==='door'?1.1:.75,0,shape==='door'?.85:.7,shape==='door'?2.2:1.5,.2,color);
      this.label(group,title,color);this.markers.set(key,group);this.root.add(group);
    }
    group.children[0].visible=!this.city||shape==='ring';group.userData.seen=true;group.position.set(point.position.x,0,point.position.z);group.children[0].scale.setScalar(point.radius||1);
    for(const child of group.children)child.material=this.material(color);group.userData.label.textContent=title;group.userData.label.style.color=color;
  }
  avatar(entity,position,dt,now) {
    const appearance=entity.appearance||{},key=JSON.stringify([appearance,this.itemMetadata]);let entry=this.avatars.get(entity.id);
    if(!entry||entry.key!==key){
      if(entry){entry.rig.dispose();this.drop(entry.group);}
      const rig=this.characters.create(appearance,this.itemMetadata||[],entity.id),group=rig.root;
      this.label(group,entity.name,entity.id===this.model.selfID?'#afffe3':'#edf3ff');this.root.add(group);
      entry={key,group,rig,last:{...position}};this.avatars.set(entity.id,entry);
    }
    const speed=Math.hypot(position.x-entry.last.x,position.z-entry.last.z)/Math.max(.001,dt);
    const seat=entity.pose&&this.furnishings?.targets.find(t=>t.id===entity.pose.target_id);
    const flight=this.model.renderFlight?.(entity)||{height:0,velocity:0};
    const movement=entity.id===this.model.selfID?entity.movement:(this.model.renderMovement?.(entity)??entity.movement);
    entry.rig.operatorState=entity.id===this.model.selfID?this.operatorState:{...presentation(movement),aim:entity.handling?.aim,fire:(entity.handling?.fire_until||0)>Date.now(),reload:(entity.handling?.reload_until||0)>Date.now(),ai_state:entity.ai_state||'',anim_hint:entity.anim_hint||''};
    if(entity.id!==this.model.selfID){const velocity=movement?.velocity||{x:0,z:0},yaw=(this.model.renderYaw?.(entity)??entity.yaw)||0;entry.rig.operatorState.move={x:velocity.x*Math.cos(yaw)-velocity.z*Math.sin(yaw),z:velocity.x*Math.sin(yaw)+velocity.z*Math.cos(yaw)};}
    entry.rig.operatorState={...entry.rig.operatorState,dead:!!entity.health?.dead,ground:entity.flight?.ground||flight.ground||0,pitch:entity.id===this.model.selfID?-this.pitch:(entity.aim?.pitch||0),weaponClass:this.model.content.world.zones[0].training?.weapons.find(w=>w.id===(entity.equipment?.weapon||''))?.class||''};
    const aligned=entry.rig.operatorState.aim||entry.rig.operatorState.fire||entry.rig.operatorState.viewAligned;
    const yaw=['hang','climb','vault','mantle'].includes(entity.pose?.kind)?entity.yaw:aligned?(entity.id===this.model.selfID?this.yaw:entity.aim?.yaw??entity.yaw??0):this.model.renderYaw?.(entity)??0;
    entry.group.position.set(position.x,flight.height,position.z);entry.rig.update(dt,speed,yaw,now,entity.pose?{...entity.pose,seatHeight:seat?.seatHeight,backOffset:seat?.backOffset}:null,flight);
    const name=entity.id===this.model.selfID?'You':/^Guest_[a-f0-9]{16}$/i.test(entity.name)?`Guest ${entity.name.slice(6,10)}`:entity.name;
    const text=name+(entity.health?.active?(entity.health.dead?' · DOWN':` · ${entity.health.hp} HP`):''),color=entity.health?.active?(entity.health.dead?'#ff967d':entity.health.hp/Math.max(1,entity.health.maximum||100)<=.3?'#ffc38b':'#e2eddf'):entity.id===this.model.selfID?'#afffe3':'#edf3ff';
    if(entry.group.userData.label.textContent!==text)entry.group.userData.label.textContent=text;
    if(entry.group.userData.labelColor!==color){entry.group.userData.label.style.color=color;entry.group.userData.labelColor=color;}
    entry.last={...position};entry.seen=true;
  }
  wave(now) {this.avatars.get(this.model.selfID)?.rig.wave(now);}
  updateLabels(camera) {
    for(const group of [...this.avatars.values()].map(e=>e.group).concat([...this.markers.values()])){
      const label=group.userData.label;this.projected.copy(group.position);this.projected.y+=2.8;this.projected.project(camera);
      const visible=this.projected.z>-1&&this.projected.z<1&&Math.abs(this.projected.x)<1&&Math.abs(this.projected.y)<1;label.hidden=!visible||group.visible===false;
      if(visible)label.style.transform=`translate(${(this.projected.x*.5+.5)*this.width}px,${(-this.projected.y*.5+.5)*this.height}px) translate(-50%,-100%)`;
    }
  }
  draw(house,now) {
    const cap=this.quality==='low'?Math.min(30,this.shooterSettings?.frameLimit||30):this.shooterSettings?.frameLimit||60;
    if(this.canvas.dataset.context==='lost'||!this.frameCadence.ready(now,cap))return;const rect=this.canvas.getBoundingClientRect();if(!rect.width||!rect.height||!this.model.zoneID)return;
    if(rect.width!==this.width||rect.height!==this.height){this.width=rect.width;this.height=rect.height;this.webgl.setSize(this.width,this.height,false);this.camera.aspect=this.width/this.height;this.camera.updateProjectionMatrix();}
    this.rebuild(house);const elapsed=Math.max(.001,(now-this.lastAt)/1000),dt=Math.min(.1,elapsed);this.lastAt=now;
    const clock=this.model.clock(),daylight=Math.max(0,Math.sin((clock.fraction-.25)*Math.PI*2)),interior=this.model.zoneID.startsWith('house:'),mission=this.model.mission;
    const lighting=this.skyCycle.update(clock,this.model.position);this.root.fog.color.copy(lighting.fog);this.canvas.dataset.sky=lighting.fog.getHexString();this.ambient.intensity=interior?1.7:lighting.ambient;this.sun.intensity=interior?.5:lighting.directional;this.city?.update(clock);this.life?.update(dt,now);this.skyCycle.root.visible=!interior;
    const p=this.model.renderPosition({id:this.model.selfID}),angle=(clock.fraction-.25)*Math.PI*2;
    // Golden hour: warm the key light, add a rim, stretch/soften shadows (Medium+),
    // push proportional height-fog haze, and drive the pooled light shafts.
    const tier=QUALITY[this.quality]||QUALITY.medium,golden=interior?0:lighting.golden;
    this.sun.color.setHex(this.sunColor).lerp(new THREE.Color('#ffb27a'),golden);
    this.rimLight.intensity=golden*1.2*(interior?0:1)*(tier.rim?1:0);this.rimLight.color.copy(this.sun.color);this.rimLight.position.set(p.x-Math.cos(angle)*20,6+daylight*12,p.z-Math.sin(angle)*18);this.rimLight.target.position.set(p.x,0,p.z);this.rimLight.target.updateMatrixWorld();
    if(golden>0&&tier.shadows&&this.quality!=='low'){const spread=25+6*golden;Object.assign(this.sun.shadow.camera,{left:-spread,right:spread,top:spread,bottom:-spread});this.sun.shadow.camera.updateProjectionMatrix?.();}else{Object.assign(this.sun.shadow.camera,{left:-25,right:25,top:25,bottom:-25});this.sun.shadow.camera.updateProjectionMatrix?.();}
    if(this.quality==='low'||!tier.haze){this.root.fog.type='Fog';this.root.fog.color.copy(lighting.haze);this.root.fog.near=45;this.root.fog.far=115;this.canvas.dataset.fog='flat';
    }else{this.root.fog.type='FogExp2';this.root.fog.color.copy(lighting.haze);this.root.fog.density=.0045*(1-lighting.daylight*.5)+.0022*golden;this.canvas.dataset.fog='exp2';}
    const beamCount=golden>0&&tier.shafts? (this.quality==='ultra'?5:4) : 0;
    for(let i=0;i<this.shafts.length;i++){const m=this.shafts[i];if(i<beamCount){m.visible=true;m.position.set(p.x+Math.cos(angle)*28+i*2-4,10+Math.sin(angle)*22+i*1.5,p.z+Math.sin(angle)*28);m.lookAt(this.sun.position.x,this.sun.position.y,this.sun.position.z);m.material.opacity=.05+.03*Math.sin(now*.001+i);}else m.visible=false;}
    this.sun.position.set(p.x+Math.cos(angle)*30,8+daylight*35,p.z+Math.sin(angle)*30);this.sun.target.position.set(p.x,0,p.z);this.sun.target.updateMatrixWorld();
    this.lamps.forEach((light,i)=>{light.visible=i<QUALITY[this.quality].lamps&&daylight<.3;light.intensity=6*(1-daylight);});
    for(const material of this.materials.values())if(material.emissive.getHex())material.emissiveIntensity=.08+(1-daylight)*.9;
    const self=this.model.entities.get(this.model.selfID),seat=self?.pose&&this.furnishings?.targets.find(t=>t.id===self.pose.target_id),focus=furnitureView(p,self?.yaw||0,seat);
    if(this.shooterSettings&&!seat&&!this.topDown){focus.y=(this.model.movement.traversal?.route_id ? .8 : 1.5)+(this.model.flight?.height||0)-(this.operatorState?.prone ? 1.14 : this.operatorState?.slide ? .7 : this.operatorState?.crouch ? .28 : 0);const shoulder=this.model.movement.traversal?.route_id?0:(this.shoulderOffset||0);focus.x+=Math.cos(this.yaw)*shoulder;focus.z-=Math.sin(this.yaw)*shoulder;}
    if((seat?.id||'')!==this.seatViewID){this.seatViewID=seat?.id||'';if(seat)this.yaw=furnitureCameraYaw(this.model.zone,p,seat,this.yaw,this.distance,this.pitch);}
    this.target.x=focus.x;this.target.z=focus.z;this.target.y=THREE.MathUtils.lerp(this.target.y,focus.y,1-Math.exp(-dt*24));const aspect=this.width/this.height,reach=this.distance*1.2;
    Object.assign(this.overhead,{left:-reach*aspect,right:reach*aspect,top:reach,bottom:-reach});this.overhead.updateProjectionMatrix();this.overhead.position.set(this.target.x,60,this.target.z);this.overhead.up.set(0,0,-1);this.overhead.lookAt(this.target);
    let ox=Math.sin(this.yaw)*this.distance,oz=Math.cos(this.yaw)*this.distance,oy=Math.tan(this.pitch)*this.distance;
    const camMode=this.shooterSettings?.perspective||'behind';
    if(camMode==='front'){ox=-Math.sin(this.yaw)*this.distance;oz=-Math.cos(this.yaw)*this.distance;oy=this.pitch*.4;}
    else if(camMode==='left'){ox=Math.cos(this.yaw)*this.distance;oz=-Math.sin(this.yaw)*this.distance;oy=Math.tan(this.pitch)*this.distance*.5;}
    else if(camMode==='right'){ox=-Math.cos(this.yaw)*this.distance;oz=Math.sin(this.yaw)*this.distance;oy=Math.tan(this.pitch)*this.distance*.5;}
    else if(camMode==='overhead'){ox=Math.sin(this.yaw)*.2;oz=Math.cos(this.yaw)*.2;oy=14;}
    this.camera.position.set(this.target.x+ox,this.target.y+oy,this.target.z+oz);this.camera.lookAt(this.target);
    const room=buildingAt(this.model.zone,p);
    if(room){this.target.set(focus.x,focus.y,focus.z);this.camera.position.set(focus.x+Math.sin(this.yaw)*this.distance,focus.y+Math.tan(this.pitch)*this.distance,focus.z+Math.cos(this.yaw)*this.distance);}
    if(this.rooms){const safe=constrainCamera(this.model.zone,p,this.target,this.camera.position,this.rooms.obstacles);this.camera.position.set(safe.x,safe.y,safe.z);this.camera.lookAt(this.target);}
    const camera=this.topDown&&!room?this.overhead:this.camera;camera.updateMatrixWorld();this.canvas.dataset.cameraYaw=String(this.topDown?0:this.yaw);this.canvas.dataset.insideBuilding=room?.id||'';
    this.canvas.dataset.cameraPosition=JSON.stringify({x:camera.position.x,y:camera.position.y,z:camera.position.z});
    for(const marker of this.markers.values())marker.userData.seen=false;
    this.furnishings?.update(clock);
    for(const target of this.furnishings?.targets||[])if(!(target.kind==='seat'&&self?.pose?.kind==='sit')&&Math.hypot(p.x-target.position.x,p.z-target.position.z)<target.radius+1)this.marker(`furniture:${target.id}`,{position:target.position,radius:.2},target.kind==='seat'?'E · Sit':target.title,'#f9ddae','ring');
    const doorEntities=[...this.model.entities.values()].map(e=>({position:e.id===this.model.selfID?p:this.model.renderPosition(e)}));
    for(const hint of this.rooms?.update(clock,p,doorEntities,camera.position,elapsed,this.quality,this.model.surfaces,this.model.flight?.height||0)||[])this.marker(`building:${hint.id}`,{position:hint.position,radius:.25},hint.title,'#ffe1a0','ring');
    this.canvas.dataset.dynamicPointLights=String(this.rooms?.root.userData.dynamicLights||0);this.canvas.dataset.roofOpacity=String(this.rooms?.rooms.find(r=>r.definition===room)?.roof.material.opacity??1);
    if(mission){for(const o of mission.objectives||[])if(o.position)this.marker(`objective:${o.id}`,o,o.title||o.id,o.state==='complete'?'#65b69a':o.state==='locked'?'#697b96':'#f8cf8e','ring');for(const g of mission.pickups||[])if(!g.collected&&g.position)this.marker(`pickup:${g.id}`,{position:g.position,radius:.3},g.title||g.id,'#cfe9ff','ring');for(const [i,ping] of (mission.pings||[]).entries())this.marker(`ping:${i}`,{position:ping.position,radius:1},'Ping','#e4afff','ring');}
    else if(interior&&house){this.marker('exit',house.layout.exit,'Exit · H','#91f1ce','door');this.marker('mirror',house.layout.mirror,'Mirror · E','#cfafff','mirror');}
    else if(!interior){if(house?.layout.zone_id===this.model.zoneID)this.marker('home',house.layout.door,'Home · H','#91f1ce','door');if(this.scene.board)this.marker('board',{position:this.scene.board,radius:1},'Missions · M','#f8ce85');for(const [i,store] of (this.model.zone.clothing_stores||[]).entries())this.marker(`store:${i}`,store,'Clothing store · E','#cfafff');}
    for(const [key,marker] of this.markers)if(!marker.userData.seen){this.drop(marker);this.markers.delete(key);}
    const entities=[...this.model.entities.values()];if(mission&&!this.model.entities.has(this.model.selfID))entities.push({id:this.model.selfID,name:this.playerName||'You',position:p,appearance:this.selfAppearance||{}});
    for(const entry of this.avatars.values())entry.seen=false;for(const entity of entities)this.avatar(entity,this.model.renderPosition(entity),dt,now);
    for(const [id,entry] of this.avatars)if(!entry.seen){entry.rig.dispose();this.drop(entry.group);this.avatars.delete(id);}
    if(this.shooterSettings){
      const settings=this.shooterSettings;this.recoilKick=(this.recoilKick||0)*Math.exp(-dt*(this.recoilRecovery||17));
      this.camera.fov=THREE.MathUtils.lerp(this.camera.fov,this.aiming?(2*Math.atan(Math.tan(settings.fov*Math.PI/360)/(1.4*(this.scopeMagnification||1)))*180/Math.PI):this.operatorState?.sprint?Math.min(100,settings.fov+8):settings.fov,1-Math.exp(-dt*14));this.camera.updateProjectionMatrix();
      const first=settings.perspective==='first'&&!this.topDown&&!this.model.movement.traversal?.route_id&&!this.model.movement.ledge?.id;const local=this.avatars.get(this.model.selfID);if(local)local.group.visible=!first;
      if(first){this.camera.position.set(p.x,1.65+(this.model.flight?.height||0)-(this.operatorState?.prone ? 1.14 : this.operatorState?.slide ? .7 : this.operatorState?.crouch ? .28 : 0),p.z);this.camera.lookAt(p.x-Math.sin(this.yaw)*10,this.camera.position.y-Math.tan(this.pitch-this.recoilKick)*10,p.z-Math.cos(this.yaw)*10);}
      else if(this.recoilKick)this.camera.rotateX(this.recoilKick);
      this.canvas.dataset.magnification=String(this.aiming?(this.scopeMagnification||1):1);this.canvas.dataset.perspective=first?'first':'third';
    }
    camera.updateMatrixWorld();this.canvas.dataset.cameraFOV=String(camera.fov||0);this.canvas.dataset.cameraDirection=JSON.stringify(camera.getWorldDirection(new THREE.Vector3()));this.canvas.dataset.cameraPosition=JSON.stringify(camera.position);this.weaponView?.refresh();this.actorFill.position.copy(this.camera.position);this.actorFill.target.position.set(p.x,1.2+(this.model.flight?.height||0),p.z);this.webgl.render(this.root,camera);this.updateLabels(camera);this.drawMap(house,entities);
    this.canvas.dataset.graphicsReady=String(this.ready);this.canvas.dataset.drawCalls=String(this.webgl.info.render.calls);this.canvas.dataset.triangles=String(this.webgl.info.render.triangles);this.canvas.dataset.cityInstances=String(this.city?.stats().instances||0);this.canvas.dataset.lampsOn=String(this.city?.root.userData.lampsOn||false);this.canvas.dataset.avatars=String(this.avatars.size);this.canvas.dataset.characterAsset=this.avatars.get(this.model.selfID)?.rig.root.userData.asset||'';this.canvas.dataset.characterTriangles=String(Math.max(0,...[...this.avatars.values()].map(e=>e.rig.root.userData.triangles)));this.canvas.dataset.jumpHeight=String(this.model.renderFlight?.(this.model.entities.get(this.model.selfID)||{id:this.model.selfID})?.height||0);this.canvas.dataset.animation=this.avatars.get(this.model.selfID)?.rig.root.userData.animation||'idle';this.canvas.dataset.renderFrames=String(++this.renderFrames);this.frames++;
    if(now-this.fpsAt>=1000){
      const elapsed=now-this.fpsAt,fps=this.frames*1000/elapsed;this.canvas.dataset.fps=String(Math.round(fps));
      if(elapsed<2500){const base=Math.min(globalThis.devicePixelRatio||1,QUALITY[this.quality].ratio),ratio=base*this.qualityBudget.sample(fps,now,cap);if(Math.abs(this.webgl.getPixelRatio()-ratio)>.001)this.webgl.setPixelRatio(ratio);}
      else this.qualityBudget.pause(now);
      this.canvas.dataset.renderScale=String(this.webgl.getPixelRatio());this.frames=0;this.fpsAt=now;
    }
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
    this.colliderGeometry?.dispose();this.colliderMaterial?.dispose();this.colliderWire?.removeFromParent();
    this.furnishings?.dispose();this.rooms?.dispose();this.city?.dispose();this.life?.dispose();this.skyCycle.dispose();this.characters.dispose();this.events.abort();this.labels.remove();this.root.traverse(o=>{if(o.isLight)o.dispose();});for(const geometry of this.geometries.values())geometry.dispose();for(const material of this.materials.values())material.dispose();disposeAfterWarmups(this.webgl);this.avatars.clear();this.markers.clear();
  }
}
