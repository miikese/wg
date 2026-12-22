import * as THREE from './vendor/three.module.js';
import {GLTFLoader} from './vendor/GLTFLoader.js';
import {warmAsset} from './quality-budget.js';
import {switchLower,viewmodelRecoil,weaponHandling} from './weapon-handling.js';

// Select an active model path. Imported candidates stay dormant behind their
// shipped fallback (or procedural contour) until the asset is approved; once
// approved, first-person/preview uses LOD0 and avatars use LOD2.
export function weaponAssetPath(definition,detail='first') {
  if(!definition)return null;
  const lods=Array.isArray(definition.lods)?definition.lods:[];
  if(definition.approved===true&&lods.length){
    const wanted=detail==='third'?2:0;
    const lod=lods.find(entry=>Number(entry.level)===wanted)||lods[0];
    return lod?.browser_model||definition.browser_model||null;
  }
  return definition.browser_model||null;
}
// Reuse original data-authored contours; all compatible parts are visible meshes.
export class WeaponModels {
  constructor(profiles,attachments=[],assets={},prepareAsset=null) {this.profiles=profiles;this.attachments=attachments;this.assets=assets;this.prepareAsset=prepareAsset;this.loads=new Map();this.models=new Map();this.resources=[];this.assetResources=new Set();this.loader=new GLTFLoader();}
  finish(root,weapon,detail='first'){const definition=this.assets[weapon],path=weaponAssetPath(definition,detail);if(!definition||!path){root.userData.assetReady=true;return root;}root.userData.assetReady=false;if(!this.loads.has(path))this.loads.set(path,this.loader.loadAsync(new URL('./assets/'+path,import.meta.url).href).then(asset=>{asset.scene.traverse(o=>{if(o.isMesh){this.assetResources.add(o.geometry);for(const material of Array.isArray(o.material)?o.material:[o.material]){this.assetResources.add(material);if(material.map)this.assetResources.add(material.map);}}});return asset.scene;}));this.loads.get(path).then(scene=>{if(!this.disposed){const model=scene.clone(true);root.add(model);root.userData.detailedAsset=path;Promise.resolve(this.prepareAsset?.(model)).finally(()=>{root.userData.assetReady=true;});}}).catch(error=>{root.userData.assetError=String(error);});return root;}
  create(kind,loadout={},detail='first') {
    const key=JSON.stringify([kind,loadout,detail]);if(this.models.has(key))return this.finish(this.models.get(key).clone(true),loadout.weapon,detail);
    const profile=this.profiles[kind]||this.profiles.rifle,root=new THREE.Group(),shape=new THREE.Shape();shape.moveTo(...profile[0]);for(const p of profile.slice(1))shape.lineTo(...p);shape.closePath();
    const definition=this.assets[loadout.weapon];if(!weaponAssetPath(definition,detail)){const geometry=new THREE.ExtrudeGeometry(shape,{depth:.065,bevelEnabled:true,bevelSegments:1,bevelSize:.008,bevelThickness:.008,steps:1});
    const material=new THREE.MeshStandardMaterial({color:'#3e4747',metalness:.72,roughness:.42}),receiver=new THREE.Mesh(geometry,material);receiver.rotation.y=Math.PI/2;receiver.position.x=-.0325;root.add(receiver);this.resources.push(geometry,material);}
    const length=definition?.length||Math.max(...profile.map(p=>p[0]));
    for(const slot of ['optic','muzzle','grip','barrel','stock','magazine','ammunition']) {
      const part=this.attachments.find(a=>a.id===loadout[slot]&&a.slot===slot&&a.classes.includes(kind));if(!part)continue;
      const round=['muzzle','barrel'].includes(slot)||slot==='optic'&&(part.magnification||1)>1,geo=round?new THREE.CylinderGeometry(part.size[0]/2,part.size[0]/2,part.size[2],16):new THREE.BoxGeometry(...part.size),paint=new THREE.MeshStandardMaterial({color:slot==='optic'?'#303c43':'#222d2d',metalness:.6,roughness:.35}),mesh=new THREE.Mesh(geo,paint);if(round)mesh.rotation.x=Math.PI/2;mesh.name=part.id;mesh.position.set(...part.position);
      if(slot==='muzzle')mesh.position.z=-length-part.size[2]/2;
      if(slot==='muzzle')mesh.position.y=.042;
      if(slot==='optic'&&kind==='pistol')mesh.position.z=-.19;
      if(slot==='magazine'&&kind==='pistol')mesh.position.set(0,-.24,-.08);
      root.add(mesh);this.resources.push(geo,paint);
      if(slot==='optic'){const lensGeo=new THREE.PlaneGeometry(part.size[0]*.75,part.size[1]*.65),lensMat=new THREE.MeshBasicMaterial({color:'#71c8cb',transparent:true,opacity:.65,side:THREE.DoubleSide}),lens=new THREE.Mesh(lensGeo,lensMat);lens.position.z=part.size[2]/2+.001;if(round){lens.rotation.x=-Math.PI/2;lens.position.set(0,part.size[2]/2+.001,0);}mesh.add(lens);this.resources.push(lensGeo,lensMat);}
    }
    root.userData.loadout={...loadout};root.userData.kind=kind;this.models.set(key,root);return this.finish(root.clone(true),loadout.weapon,detail);
  }
  dispose(){this.disposed=true;for(const r of this.resources)r.dispose();for(const r of this.assetResources)r.dispose();this.resources=[];}
}
export class WeaponView {
  constructor(renderer,profiles) {
    this.renderer=renderer;this.factory=new WeaponModels(profiles,renderer.model.content.world.zones[0].training?.attachments,renderer.model.content.hub.weapon_models,object=>warmAsset(renderer.webgl,object,renderer.camera,renderer.root));this.third=new Map();this.active=null;this.last=null;renderer.root.add(renderer.camera);renderer.weaponView=this;
  }
  update(kind,first,aiming,now,shotAt,loadout={},readyUntil=0) {this.last={kind,first,aiming,now,shotAt,loadout,readyUntil};}
  refresh() {
    if(!this.last)return;const {kind,first,aiming,now,shotAt,loadout,readyUntil}=this.last,key=JSON.stringify([kind,loadout]);
    if(!this.active||this.active.userData.key!==key){this.active?.removeFromParent();this.active=this.factory.create(kind,loadout,'first');this.active.userData.key=key;this.renderer.camera.add(this.active);}
    const training=this.renderer.model.content.world.zones[0].training,definition=training?.weapons.find(w=>w.id===loadout.weapon),handling=weaponHandling(definition),recoil=viewmodelRecoil(definition,now-shotAt),lower=switchLower((readyUntil||0)-now,handling.switchMS);
    this.active.visible=first&&!this.renderer.model.entities.get(this.renderer.model.selfID)?.health?.dead&&!this.renderer.topDown&&!(aiming&&(this.renderer.scopeMagnification||1)>1);this.active.position.set(aiming?0:.24,(aiming?-.1:-.25)-lower,-.48+recoil);this.active.rotation.x=lower*.9;
    const seen=new Set();
    for(const [id,entry] of this.renderer.avatars) {
      seen.add(id);const entity=this.renderer.model.entities.get(id),equipment=id===this.renderer.model.selfID?loadout:entity?.equipment;
      if(!equipment?.weapon)continue;
      const className=training.weapons.find(w=>w.id===equipment.weapon)?.class||'rifle',build=JSON.stringify([className,equipment]);let view=this.third.get(id);
      if(!view||view.key!==build||view.rig!==entry.rig){view?.model.removeFromParent();view={key:build,rig:entry.rig,model:this.factory.create(className,equipment,'third')};entry.rig.root.add(view.model);this.third.set(id,view);}
      const pose=entry.rig.operatorState?.mode,socket=entry.rig.weaponSocket(this.renderer.scene.weapon_grips[className],className);view.model.visible=!!socket&&!entity?.health?.dead&&!['vault','mantle','climb','hang'].includes(pose)&&!(id===this.renderer.model.selfID&&first);
      if(socket){view.model.position.copy(socket.position);view.model.quaternion.copy(socket.quaternion);view.model.scale.setScalar(socket.scale);}
      const weapon=training.weapons.find(w=>w.id===equipment.weapon),remaining=Math.max(0,(entity?.handling?.reload_until||0)-Date.now()),progress=remaining>0?1-remaining/(weapon?.reload_ms||2000):0,magazine=view.model.getObjectByName('magazine'),slide=view.model.getObjectByName('slide')||view.model.getObjectByName('bolt');if(magazine)magazine.position.y=remaining>0?-.18*Math.sin(Math.PI*Math.max(0,progress)):0;if(slide)slide.position.z=(entity?.handling?.fire_until||0)>Date.now()?.025:0;
      view.model.userData.ignoreBudget=true;
      if(id===this.renderer.model.selfID)this.renderer.canvas.dataset.weaponAsset=view.model.userData.detailedAsset||view.model.userData.assetError||'loading';
    }
    for(const [id,view] of this.third)if(!seen.has(id)){view.model.removeFromParent();this.third.delete(id);}
  }
  dispose(){this.active?.removeFromParent();for(const view of this.third.values())view.model.removeFromParent();this.third.clear();this.factory.dispose();this.renderer.weaponView=null;}
}
export class WeaponPreview {
  constructor(canvas,profiles,attachments,kind,loadout,assets={}) {
    this.canvas=canvas;this.factory=new WeaponModels(profiles,attachments,assets);this.scene=new THREE.Scene();this.scene.background=new THREE.Color('#182326');this.scene.add(new THREE.HemisphereLight('#ffffff','#607078',2.5));const key=new THREE.DirectionalLight('#fff0d2',3);key.position.set(1,3,4);this.scene.add(key);this.camera=new THREE.PerspectiveCamera(35,1,.01,20);this.camera.position.set(1,.45,1);this.camera.lookAt(0,0,-.4);this.renderer=new THREE.WebGLRenderer({canvas,antialias:true});this.renderer.outputColorSpace=THREE.SRGBColorSpace;this.renderer.toneMapping=THREE.ACESFilmicToneMapping;this.events=new AbortController();
    canvas.addEventListener('pointerdown',e=>{this.drag=e.clientX;canvas.setPointerCapture(e.pointerId);},{signal:this.events.signal});canvas.addEventListener('pointermove',e=>{if(this.drag===undefined)return;this.model.rotation.y+=(e.clientX-this.drag)*.01;this.drag=e.clientX;this.draw();},{signal:this.events.signal});canvas.addEventListener('pointerup',()=>{this.drag=undefined;},{signal:this.events.signal});canvas.addEventListener('wheel',e=>{e.preventDefault();this.camera.position.multiplyScalar(e.deltaY>0?1.1:.9);this.camera.position.clampLength(.7,4);this.draw();},{signal:this.events.signal,passive:false});this.set(kind,loadout);this.poll=()=>{if(this.disposed)return;this.draw();this.frame=requestAnimationFrame(this.poll);};this.frame=requestAnimationFrame(this.poll);
  }
  set(kind,loadout){this.model?.removeFromParent();this.model=this.factory.create(kind,loadout);this.scene.add(this.model);this.draw();this.canvas.dataset.weapon=loadout.weapon;this.canvas.dataset.attachments=['optic','muzzle','grip'].map(s=>loadout[s]).filter(Boolean).join(',');}
  draw(){this.canvas.dataset.asset=this.model?.userData.detailedAsset||"loading";const r=this.canvas.getBoundingClientRect();this.renderer.setSize(Math.max(1,r.width),Math.max(1,r.height),false);this.camera.aspect=Math.max(1,r.width)/Math.max(1,r.height);this.camera.updateProjectionMatrix();this.renderer.render(this.scene,this.camera);}
  dispose(){this.disposed=true;cancelAnimationFrame(this.frame);this.events.abort();this.factory.dispose();this.renderer.dispose();}
}
