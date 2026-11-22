import * as THREE from './vendor/three.module.js';

// Reuse original data-authored contours; all compatible parts are visible meshes.
export class WeaponModels {
  constructor(profiles,attachments=[]) {this.profiles=profiles;this.attachments=attachments;this.models=new Map();this.resources=[];}
  create(kind,loadout={}) {
    const key=JSON.stringify([kind,loadout]);if(this.models.has(key))return this.models.get(key).clone(true);
    const profile=this.profiles[kind]||this.profiles.rifle,root=new THREE.Group(),shape=new THREE.Shape();shape.moveTo(...profile[0]);for(const p of profile.slice(1))shape.lineTo(...p);shape.closePath();
    const geometry=new THREE.ExtrudeGeometry(shape,{depth:.065,bevelEnabled:true,bevelSegments:1,bevelSize:.008,bevelThickness:.008,steps:1});
    const material=new THREE.MeshStandardMaterial({color:'#3e4747',metalness:.72,roughness:.42}),receiver=new THREE.Mesh(geometry,material);receiver.rotation.y=Math.PI/2;receiver.position.x=-.0325;root.add(receiver);this.resources.push(geometry,material);
    const length=Math.max(...profile.map(p=>p[0]));
    for(const slot of ['optic','muzzle','grip']) {
      const part=this.attachments.find(a=>a.id===loadout[slot]&&a.slot===slot&&a.classes.includes(kind));if(!part)continue;
      const geo=new THREE.BoxGeometry(...part.size),paint=new THREE.MeshStandardMaterial({color:slot==='optic'?'#303c43':'#222d2d',metalness:.6,roughness:.35}),mesh=new THREE.Mesh(geo,paint);mesh.name=part.id;mesh.position.set(...part.position);
      if(slot==='muzzle')mesh.position.z=-length-part.size[2]/2;
      if(slot==='optic'&&kind==='pistol')mesh.position.z=-.19;
      root.add(mesh);this.resources.push(geo,paint);
      if(slot==='optic'){const lensGeo=new THREE.PlaneGeometry(part.size[0]*.75,part.size[1]*.65),lensMat=new THREE.MeshBasicMaterial({color:'#71c8cb',transparent:true,opacity:.65,side:THREE.DoubleSide}),lens=new THREE.Mesh(lensGeo,lensMat);lens.position.z=part.size[2]/2+.001;mesh.add(lens);this.resources.push(lensGeo,lensMat);}
    }
    root.userData.loadout={...loadout};root.userData.kind=kind;this.models.set(key,root);return root.clone(true);
  }
  dispose(){for(const r of this.resources)r.dispose();this.resources=[];}
}
export class WeaponView {
  constructor(renderer,profiles) {
    this.renderer=renderer;this.factory=new WeaponModels(profiles,renderer.model.content.world.zones[0].training?.attachments);this.third=new Map();this.active=null;this.last=null;renderer.root.add(renderer.camera);renderer.weaponView=this;
  }
  update(kind,first,aiming,now,shotAt,loadout={}) {this.last={kind,first,aiming,now,shotAt,loadout};}
  refresh() {
    if(!this.last)return;const {kind,first,aiming,now,shotAt,loadout}=this.last,key=JSON.stringify([kind,loadout]);
    if(!this.active||this.active.userData.key!==key){this.active?.removeFromParent();this.active=this.factory.create(kind,loadout);this.active.userData.key=key;this.renderer.camera.add(this.active);}
    const recoil=Math.max(0,1-(now-shotAt)/130)*.05;this.active.visible=first&&!this.renderer.topDown&&!(aiming&&(this.renderer.scopeMagnification||1)>1);this.active.position.set(aiming?0:.24,aiming?-.1:-.25,-.48+recoil);
    const seen=new Set(),training=this.renderer.model.content.world.zones[0].training;
    for(const [id,entry] of this.renderer.avatars) {
      seen.add(id);const entity=this.renderer.model.entities.get(id),equipment=id===this.renderer.model.selfID?loadout:entity?.equipment;
      if(!equipment?.weapon)continue;
      const className=training.weapons.find(w=>w.id===equipment.weapon)?.class||'rifle',build=JSON.stringify([className,equipment]);let view=this.third.get(id);
      if(!view||view.key!==build||view.rig!==entry.rig){view?.model.removeFromParent();view={key:build,rig:entry.rig,model:this.factory.create(className,equipment)};entry.rig.root.add(view.model);this.third.set(id,view);}
      const pose=entry.rig.operatorState?.mode,socket=entry.rig.weaponSocket(this.renderer.scene.weapon_grips[className],className);view.model.visible=!!socket&&!['vault','mantle','climb','hang'].includes(pose)&&!(id===this.renderer.model.selfID&&first);
      if(socket){view.model.position.copy(socket.position);view.model.quaternion.copy(socket.quaternion);view.model.scale.setScalar(socket.scale);}
      view.model.userData.ignoreBudget=true;
    }
    for(const [id,view] of this.third)if(!seen.has(id)){view.model.removeFromParent();this.third.delete(id);}
  }
  dispose(){this.active?.removeFromParent();for(const view of this.third.values())view.model.removeFromParent();this.third.clear();this.factory.dispose();this.renderer.weaponView=null;}
}
export class WeaponPreview {
  constructor(canvas,profiles,attachments,kind,loadout) {
    this.canvas=canvas;this.factory=new WeaponModels(profiles,attachments);this.scene=new THREE.Scene();this.scene.background=new THREE.Color('#182326');this.scene.add(new THREE.HemisphereLight('#ffffff','#607078',2.5));const key=new THREE.DirectionalLight('#fff0d2',3);key.position.set(1,3,4);this.scene.add(key);this.camera=new THREE.PerspectiveCamera(35,1,.01,20);this.camera.position.set(1,.45,1);this.camera.lookAt(0,0,-.4);this.renderer=new THREE.WebGLRenderer({canvas,antialias:true});this.renderer.outputColorSpace=THREE.SRGBColorSpace;this.renderer.toneMapping=THREE.ACESFilmicToneMapping;this.events=new AbortController();
    canvas.addEventListener('pointerdown',e=>{this.drag=e.clientX;canvas.setPointerCapture(e.pointerId);},{signal:this.events.signal});canvas.addEventListener('pointermove',e=>{if(this.drag===undefined)return;this.model.rotation.y+=(e.clientX-this.drag)*.01;this.drag=e.clientX;this.draw();},{signal:this.events.signal});canvas.addEventListener('pointerup',()=>{this.drag=undefined;},{signal:this.events.signal});canvas.addEventListener('wheel',e=>{e.preventDefault();this.camera.position.multiplyScalar(e.deltaY>0?1.1:.9);this.camera.position.clampLength(.7,4);this.draw();},{signal:this.events.signal,passive:false});this.set(kind,loadout);
  }
  set(kind,loadout){this.model?.removeFromParent();this.model=this.factory.create(kind,loadout);this.scene.add(this.model);this.draw();this.canvas.dataset.weapon=loadout.weapon;this.canvas.dataset.attachments=['optic','muzzle','grip'].map(s=>loadout[s]).filter(Boolean).join(',');}
  draw(){const r=this.canvas.getBoundingClientRect();this.renderer.setSize(Math.max(1,r.width),Math.max(1,r.height),false);this.camera.aspect=Math.max(1,r.width)/Math.max(1,r.height);this.camera.updateProjectionMatrix();this.renderer.render(this.scene,this.camera);}
  dispose(){this.events.abort();this.factory.dispose();this.renderer.dispose();}
}
