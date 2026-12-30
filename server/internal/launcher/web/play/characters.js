import * as THREE from './vendor/three.module.js';
import {clone as cloneRig} from './vendor/SkeletonUtils.js';
import {GLTFLoader} from './vendor/GLTFLoader.js';
import {ITEM_STYLES} from './catalog.js';
import {solveWeapon,weaponSocket,solveLedge,restoreAuthoredPose,captureAuthoredPose} from './weapon-pose.js';
import {lerpYaw} from './model.js';
import {plantFeet} from './foot-ik.js';

const RANK={common:0,uncommon:0,rare:1,epic:2,legendary:3,mythic:4};
const RIM={rare:'#38a5ff',epic:'#c354ff',legendary:'#ffc83d',mythic:'#ff334e'};
const PALETTE=['#ff654a','#248feb','#ffc438','#9359ec','#16ba98','#ef438c'];
const SLOTS=['head','top','bottom','shoes','accessory','vest','full_skin'];
// A speed sitting on a gait boundary must not re-cross it every frame: each
// crossing costs a 0.18 s crossfade and an instant playback-rate change.
const GAIT_HYSTERESIS=.14,GAIT_ORDER={idle:0,walk:1,jog:2,run:3},GAIT_FLOOR={run:4*(1-GAIT_HYSTERESIS),jog:2.6*(1-GAIT_HYSTERESIS),walk:.2*(1-GAIT_HYSTERESIS)};
// The capsule rides a centimetre or two above the server ground on stairs and
// ramps; only a real gap commits the rig to the air.
const AIR_ENTRY_CLEARANCE=.12;
// A shipped model may not carry every gait; play the closest one it does so
// playback and rate match the clip that is actually on screen.
const GAIT_FALLBACK={jog:'run',tactical:'sprint',fall:'jump',crouch_idle:'crouch',backward:'walk',strafe_left:'walk',strafe_right:'walk',forward_left:'walk',forward_right:'walk',backward_left:'backward',backward_right:'backward'};
// Godot resolves only gait clips through the fallback chain; action overlays
// (reload, fire, aim) keep the locomotion clip underneath them.
const GAIT_CLIPS=new Set([...Object.keys(GAIT_ORDER),...Object.keys(GAIT_FALLBACK),'jump','land','crouch','sprint','slide','dodge']);
export function hashKey(key='') {let n=2166136261;for(const c of key)n=Math.imul(n^c.charCodeAt(0),16777619);return n>>>0;}
export function styleFor(assetKey,slot,metadata=[]) {
  const item=metadata.find(i=>i.asset_key===assetKey)||ITEM_STYLES.find(i=>i.asset_key===assetKey);
  return {slot,asset_key:assetKey||'',rarity:item?.rarity||'common',color:PALETTE[hashKey(assetKey||slot)%PALETTE.length]};
}
export function outfitStyles(appearance={},metadata=[]) {return Object.fromEntries(SLOTS.map(slot=>[slot,styleFor(appearance[slot],slot,metadata)]));}
export function mascotFor(key='') {
  if(!key||/town_resident$/.test(key))return key?'bear':null;
  if(/fox|courier/.test(key))return 'fox';if(/cat|infiltrator|phantom/.test(key))return 'cat';return 'bear';
}
export function characterAssetURL(key) {
  if(!key||!key.split('/').every(part=>/^[a-zA-Z0-9_-]+$/.test(part)))return null;
  return new URL(`./assets/characters/${key}.glb`,import.meta.url).href;
}
export function triangleCount(root) {let count=0;root.traverseVisible(o=>{if(o.isMesh&&!o.userData.ignoreBudget)count+=(o.geometry.index?.count??o.geometry.attributes.position.count)/3*(o.isInstancedMesh?o.count:1);});return count;}
function disposeLoaded(root) {const geometries=new Set(),materials=new Set(),textures=new Set();root.traverse(o=>{if(o.isMesh){geometries.add(o.geometry);for(const m of Array.isArray(o.material)?o.material:[o.material]){materials.add(m);for(const v of Object.values(m))if(v?.isTexture)textures.add(v);}}});for(const t of textures)t.dispose();for(const m of materials)m.dispose();for(const g of geometries)g.dispose();}

export class CharacterLibrary {
  constructor({loadAssets=true,operator='',gaitSpeeds={},profile={}}={}) {
    this.operator=operator;this.gaitSpeeds=gaitSpeeds;this.profile=profile;this.maxTriangles=profile.max_triangles||6000;
    this.loadAssets=loadAssets;this.geometries=new Map();this.materials=new Map();this.requests=new Map();this.rigs=new Set();this.closed=false;
    this.outline=new THREE.MeshBasicMaterial({color:'#172039',side:THREE.BackSide});this.loader=new GLTFLoader(new THREE.LoadingManager());this.loader.register(parser=>{parser.textureLoader=new THREE.TextureLoader(parser.options.manager);return {name:'MISSION_EMBEDDED_TEXTURES'};});
    // External resources inside GLBs are deliberately rejected; assets are self-contained.
    this.loader.manager.setURLModifier(url=>url.startsWith('blob:')||url.startsWith('data:')?url:(url.startsWith(new URL('./assets/characters/',import.meta.url).href)?url:'data:application/octet-stream;base64,'));
  }
  geometry(kind) {
    if(!this.geometries.has(kind))this.geometries.set(kind,kind==='round'?new THREE.SphereGeometry(.5,8,6):kind==='cone'?new THREE.ConeGeometry(.5,1,5):kind==='ring'?new THREE.TorusGeometry(.5,.075,4,12):new THREE.BoxGeometry(1,1,1));
    return this.geometries.get(kind);
  }
  material(color) {if(!this.materials.has(color))this.materials.set(color,new THREE.MeshLambertMaterial({color}));return this.materials.get(color);}
  // Per-part finish drives the PBR response so clothing, accessories and skin
  // read as different materials even though the rig is procedural.
  finish(part,color) {
    const F={skin:{roughness:.68,metalness:0},fabric:{roughness:.95,metalness:0},leather:{roughness:.62,metalness:0},metal:{roughness:.22,metalness:.9},lace:{roughness:1,metalness:0},glass:{roughness:.08,metalness:0,transparent:true,opacity:.42},glow:{emissive:color,emissiveIntensity:.8,roughness:.4,metalness:0}};
    const f=F[part]||F.fabric,opts={color,roughness:f.roughness,metalness:f.metalness};
    if(f.transparent)opts.transparent=true;if(f.opacity)opts.opacity=f.opacity;if(f.emissive)opts.emissive=f.emissive;
    const key=`${color}:${part}`;if(!this.materials.has(key))this.materials.set(key,new THREE.MeshStandardMaterial(opts));return this.materials.get(key);
  }
  part(parent,name,position,size,color,kind='box',outlined=true,finish='fabric') {
    const group=new THREE.Group();group.name=name;group.position.set(...position);parent.add(group);
    const matFinish=this.finish(finish,color),matVisible=finish==='fabric'?this.material(color):matFinish;
    const mesh=new THREE.Mesh(this.geometry(kind),matVisible);mesh.scale.set(...size);mesh.castShadow=true;group.add(mesh);
    if(outlined){const edge=new THREE.Mesh(mesh.geometry,this.outline);edge.scale.copy(mesh.scale).multiplyScalar(1.065);group.add(edge);}return group;
  }
  create(appearance={},metadata=[],seed='runner') {const rig=new CharacterRig(this,appearance,metadata,seed);this.rigs.add(rig);return rig;}
  async asset(key) {
    const url=characterAssetURL(key);if(!url||!this.loadAssets||this.closed)return null;
    if(!this.requests.has(url))this.requests.set(url,(async()=>{
      try {
        const response=await fetch(url,{cache:'no-cache'});if(!response.ok)return null;
        const bytes=await response.arrayBuffer();if(this.closed)return null;
        const asset=await this.loader.parseAsync(bytes,new URL('.',url).href);
        const names=new Set(asset.animations.map(a=>a.name.toLowerCase()));
        if(triangleCount(asset.scene)<1||triangleCount(asset.scene)>=this.maxTriangles||!['idle','walk','run'].every(name=>names.has(name))){disposeLoaded(asset.scene);return null;}
        // Bound source designs so optional art cannot explode visual/resource cost.
        if(this.closed){disposeLoaded(asset.scene);return null;}return asset;
      }catch{return null;}
    })());
    return this.requests.get(url);
  }
  dispose() {
    this.closed=true;for(const rig of [...this.rigs])rig.dispose();
    for(const promise of this.requests.values())promise.then(asset=>{if(asset)disposeLoaded(asset.scene);});this.requests.clear();
    for(const g of this.geometries.values())g.dispose();for(const m of this.materials.values())m.dispose();this.outline.dispose();this.geometries.clear();this.materials.clear();
  }
}

export class CharacterRig {
  constructor(library,appearance,metadata,seed) {
    this.library=library;this.appearance={...appearance};this.styles=outfitStyles(appearance,metadata);this.root=new THREE.Group();this.root.name='character';this.body=new THREE.Group();this.root.add(this.body);
    this.parts={};this.mounts={};this.seed=hashKey(seed);this.speed=0;this.gaitBand='idle';this.stride=0;this.hopAge=1;this.moving=false;this.waveUntil=0;this.disposed=false;this.ownedMaterials=new Set();this.actions=[];this.loaded=[];this.rarity=Object.values(this.styles).reduce((best,s)=>(RANK[s.rarity]||0)>(RANK[best]||0)?s.rarity:best,'common');
    this.build();this.root.userData.triangles=triangleCount(this.root);this.root.userData.mascot=this.mascot||'human';this.root.userData.rarity=this.rarity;
    for(const slot of SLOTS)if(appearance[slot])this.attachAsset(slot,appearance[slot]);
    if(!appearance.full_skin&&library.operator)this.attachAsset('full_skin',library.operator);
  }
  build() {
    const lib=this.library,p=(...args)=>lib.part(...args),styles=this.styles;this.mascot=mascotFor(this.appearance.full_skin);
    const skin=this.mascot==='fox'?'#f4772e':this.mascot==='cat'?'#9b82dd':this.mascot?'#bf834b':'#ffb68c';
    const top=this.appearance.full_skin?skin:styles.top.color,bottom=this.appearance.full_skin?skin:styles.bottom.color;
    this.parts.torso=p(this.body,'torso',[0,1.04,0],[.85,.76,.55],top);
    this.parts.head=p(this.body,'head',[0,1.94,-.02],[1.15,1.1,1.04],skin,'round',true,'skin');
    this.parts.arms=[];this.parts.legs=[];this.parts.feet=[];this.parts.knees=[];this.parts.calves=[];
    for(const [i,side] of [-1,1].entries()) {
      const arm=new THREE.Group();arm.name=i?'arm_right':'arm_left';arm.position.set(side*.56,1.35,0);this.body.add(arm);p(arm,'arm',[0,-.24,0],[.3,.54,.32],top,'round');p(arm,'hand',[0,-.47,-.015],[.3,.28,.3],skin,'round',true,'skin');this.parts.arms.push(arm);
      const leg=new THREE.Group();leg.name=i?'leg_right':'leg_left';leg.position.set(side*.23,.65,0);this.body.add(leg);p(leg,'leg',[0,-.22,0],[.35,.46,.4],bottom);this.parts.legs.push(leg);
      const knee=new THREE.Group();knee.position.set(0,-.35,0);leg.add(knee);this.parts.knees.push(knee);
      const calf=p(knee,'calf',[0,-.13,0],[.3,.26,.35],bottom);calf.visible=false;this.parts.calves.push(calf);
      const foot=p(knee,i?'foot_right':'foot_left',[0,-.16,-.1],[.43,.26,.62],styles.shoes.color,'box',true,'leather');p(foot,'sole',[0,-.13,0],[.44,.08,.64],'#f4f1db');this.parts.feet.push(foot);
    }
    this.eyes=[];this.brows=[];
    for(const side of [-1,1]) {
      const eye=p(this.parts.head,side<0?'eye_left':'eye_right',[side*.23,.04,-.47],[.2,.25,.11],'#fff9eb','round',false,'skin');
      p(eye,'pupil',[0,-.01,-.06],[.085,.14,.035],'#172039','round',false,'glass');this.eyes.push(eye);
      this.brows.push(p(this.parts.head,side<0?'brow_left':'brow_right',[side*.23,.25,-.48],[.24,.055,.065],'#382b40','box',false));
    }
    p(this.parts.head,'nose',[0,-.13,-.51],[.15,.13,.14],this.mascot?'#273048':'#eb866e','round',true,'skin');
    p(this.parts.head,'smile',[0,-.28,-.46],[.24,.055,.045],'#733e50','box',false);
    if(this.mascot) {
      const pointed=this.mascot!=='bear';
      for(const side of [-1,1])p(this.parts.head,'ear_'+side,[side*.43,.5,.025],[.38,pointed?.55:.37,.29],skin,pointed?'cone':'round',true,'skin');
      p(this.parts.head,'snout',[0,-.18,-.46],[.5,.35,.26],'#ffe2b3','round',true,'skin');
      p(this.parts.head,'snout_nose',[0,-.1,-.62],[.16,.12,.1],'#263048','round',true,'skin');
      this.tail=p(this.body,'tail',[0,.88,.43],[this.mascot==='fox'?.4:.22,this.mascot==='bear'?.25:.8,.32],skin,this.mascot==='bear'?'round':'cone',true,'skin');this.tail.rotation.x=-.6;
      if(this.mascot==='fox')p(this.tail,'tail_tip',[0,.3,0],[.28,.24,.24],'#fff0d7','round',true,'skin');
    }
    for(const slot of SLOTS){const mount=new THREE.Group();mount.name='wardrobe_'+slot;this.mounts[slot]=mount;(slot==='head'?this.parts.head:slot==='shoes'?this.body:this.parts.torso).add(mount);}
    const hat=this.mounts.head,key=this.appearance.head||'';
    if(key) {
      if(/goggles|glasses/.test(key))for(const side of [-1,1]){p(hat,'glasses_frame',[side*.23,.05,-.54],[.38,.3,.08],styles.head.color,'box',false,'metal');p(hat,'glasses_lens',[side*.23,.05,-.595],[.27,.2,.035],'#84dfec','box',false,'glass');}
      else if(/halo/.test(key)){const halo=p(hat,'halo',[0,.68,0],[1.4,1.4,1.4],styles.head.color,'ring',true,'glow');halo.rotation.x=Math.PI/2;}
      else if(/visor|headband/.test(key))p(hat,'headband',[0,.33,-.015],[1.09,.16,1.04],styles.head.color,'box',false,'metal');
      else {p(hat,'hat',[0,.46,0],[1.12,.4,1.04],styles.head.color,/beanie/.test(key)?'round':'box',true, /beanie/.test(key)?'leather':undefined);if(/cap/.test(key))p(hat,'cap_brim',[0,.32,-.53],[.88,.09,.4],styles.head.color);}
    }
    if(/hoodie/.test(this.appearance.top||''))p(this.mounts.top,'hood',[0,.65,.1],[1.14,1.15,.94],top,'round');
    if(/jacket|coat|mantle/.test(this.appearance.top||'')) {
      for(const side of [-1,1])p(this.mounts.top,'lapel',[side*.22,.13,-.3],[.2,.5,.075],'#ffe9a9');p(this.mounts.top,'zip',[0,-.05,-.31],[.05,.68,.045],'#202c48');
    }
    const accessory=this.appearance.accessory||'';
    if(/bag|pack/.test(accessory))p(this.mounts.accessory,'backpack',[0,.05,.4],[.65,.65,.3],styles.accessory.color,'box',true,'leather');
    else if(/compass|watch/.test(accessory))p(this.parts.arms[1],'wristband',[0,-.35,0],[.34,.13,.36],styles.accessory.color,'box',false,'metal');
    else if(/hologram|pack/.test(accessory))p(this.mounts.accessory,'holo',[0,.05,.4],[.65,.65,.3],styles.accessory.color,'box',false,'glow');
    else if(/glasses/.test(accessory))for(const side of [-1,1])p(this.parts.head,'glasses',[side*.23,.05,-.55],[.35,.25,.08],styles.accessory.color,'box',false,'glass');
    else if(accessory)p(this.parts.arms[1],'wristband',[0,-.35,0],[.34,.13,.36],styles.accessory.color);
    const vest=this.appearance.vest||'';
    if(vest) {
      const v=p(this.mounts.vest,'vest',[0,.08,.06],[.72,.5,.36],styles.vest.color,'box',true,'leather');
      if(/plate|steel|armor/.test(vest))p(v,'vest_plate',[0,-.02,-.2],[.5,.36,.08],'#9aa7b4','box',false,'metal');
      if(/tactical|pouch/.test(vest))p(v,'pouch',[0,.1,-.18],[.4,.14,.08],'#4a514f','box',false,'leather');
    }
    this.effects();
  }
  effects() {
    const color=RIM[this.rarity];if(!color)return;
    const material=new THREE.ShaderMaterial({uniforms:{tint:{value:new THREE.Color(color)}},transparent:true,depthWrite:false,side:THREE.BackSide,vertexShader:'varying vec3 n; varying vec3 v; void main(){vec4 p=modelViewMatrix*vec4(position,1.0);n=normalize(normalMatrix*normal);v=normalize(-p.xyz);gl_Position=projectionMatrix*p;}',fragmentShader:'uniform vec3 tint;varying vec3 n;varying vec3 v;void main(){float rim=pow(1.0-abs(dot(normalize(n),normalize(v))),2.0);gl_FragColor=vec4(tint,rim*.75);}'});
    this.effectMaterial=material;const rim=new THREE.Mesh(this.library.geometry('round'),material);rim.scale.set(1.55,2.7,1.4);rim.position.y=1.3;this.body.add(rim);this.rim=rim;
    if(this.rarity==='legendary'){this.particles=new THREE.InstancedMesh(this.library.geometry('round'),this.library.material('#ffce3e'),12);this.particles.frustumCulled=false;this.root.add(this.particles);this.matrix=new THREE.Matrix4();}
  }
  async attachAsset(slot,key) {
    const asset=await this.library.asset(key);if(!asset||this.disposed){if(!asset)this.root.userData.assetError=key;return;}
    // Each clone keeps immutable geometry/materials; mixers are per character.
    const object=cloneRig(asset.scene);object.updateMatrixWorld(true);object.traverse(o=>{if(o.isSkinnedMesh)o.skeleton.update();});const replacing=slot==='full_skin';
    if(triangleCount(object)+(replacing?0:triangleCount(this.root))>=this.library.maxTriangles)return;
    if(slot==='full_skin') {const box=new THREE.Box3().setFromObject(object),size=box.getSize(new THREE.Vector3());if(!Number.isFinite(size.y)||size.y<.001)return;this.body.visible=false;if(this.particles)this.particles.visible=false;this.root.add(object);object.scale.setScalar((key===this.library.operator?(this.library.profile.height||1.9):2.6)/size.y);object.position.y=-box.min.y*object.scale.y;}
    else {const mount=this.mounts[slot];mount.clear();mount.add(object);}
    if(key===this.library.operator)this.paintOperator(object);
    this.loaded.push(object);const mixer=new THREE.AnimationMixer(object);const actions=Object.fromEntries(asset.animations.map(clip=>[clip.name.toLowerCase(),mixer.clipAction(clip)]));
    const carryPrefixes=this.library.profile.carry_prefixes||[],isCarry=track=>carryPrefixes.some(prefix=>track.name.startsWith(prefix.replace(/[.:]/g,'')));
    const carryClip=asset.animations.find(c=>c.name==='idle');const carryAction=carryClip&&carryPrefixes.length?mixer.clipAction(new THREE.AnimationClip('carry_idle',carryClip.duration,carryClip.tracks.filter(isCarry))):null;
    if(carryAction)for(const name of ['slide','dodge']){const clip=asset.animations.find(c=>c.name===name);if(clip)actions[name]=mixer.clipAction(new THREE.AnimationClip(name,clip.duration,clip.tracks.filter(track=>!isCarry(track))));}
    const lowerActions=Object.fromEntries(asset.animations.filter(clip=>['idle','walk','jog','run','sprint','tactical','crouch','crouch_idle','backward','strafe_left','strafe_right','forward_left','forward_right','backward_left','backward_right'].includes(clip.name)).map(clip=>[clip.name,mixer.clipAction(new THREE.AnimationClip('lower_'+clip.name,clip.duration,clip.tracks.filter(track=>(this.library.profile.lower_body||['thigh_','calf_','foot_']).some(name=>track.name.includes(name.replace(/[.:]/g,''))))))]));
    // Layered actions (aim/fire/reload/wave) must not carry lower-body tracks
    // while a gait clip is underneath them: two full-weight clips on the same
    // leg bones normalize to a 50/50 blend, halving the stride and pulling the
    // legs into the static aim stance. Keep only upper-body tracks here.
    const isLowerTrack=track=>(this.library.profile.lower_body||['thigh_','calf_','foot_']).some(name=>track.name.includes(name.replace(/[.:]/g,'')));
    const upperActions=Object.fromEntries(asset.animations.filter(clip=>['aim','fire','reload','wave'].includes(clip.name)).map(clip=>[clip.name,mixer.clipAction(new THREE.AnimationClip('upper_'+clip.name,clip.duration,clip.tracks.filter(track=>!isLowerTrack(track))))]));
    for(const name of ['jump','land','vault','mantle','slide','dodge','reload','switch'])if(actions[name]){actions[name].setLoop(THREE.LoopOnce,1);actions[name].clampWhenFinished=true;}
    if(upperActions.reload){upperActions.reload.setLoop(THREE.LoopOnce,1);upperActions.reload.clampWhenFinished=true;}
    actions.idle?.play();this.actions.push({mixer,actions,upperActions,lowerActions,carryAction,carrying:false,lowerCurrent:'',current:'idle',playKey:'idle',playingAction:actions.idle,fullBody:slot==='full_skin',operator:key===this.library.operator,object,bindPosition:object.position.clone(),arm:object.getObjectByName('arm_right'),armBindZ:object.getObjectByName('arm_right')?.rotation.z||0});this.root.userData.asset=key;this.root.userData.triangles=triangleCount(this.root);
    this.library.prepareAsset?.(object);
  }
  paintOperator(object) {
    const materials=new Map();
    object.traverse(mesh=>{if(!mesh.isMesh)return;
      const paint=source=>{
        const meshSlot=Object.entries(this.library.profile.mesh_slots||{}).find(([,names])=>names.some(name=>name.replace(/[.:]/g,'')===mesh.name))?.[0];
        const slot=this.library.profile.material_slots?.[source.name]||meshSlot||(source.name?.startsWith('operator_')?source.name.slice(9):'');
        if(!this.appearance[slot]||!this.styles[slot])return source;
        const cacheKey=source.uuid+slot;if(!materials.has(cacheKey)){const material=source.clone();(this.library.profile.preserve_finish||this.library.profile.id==='warden')?material.color.lerp(new THREE.Color(this.styles[slot].color),.16):material.color.set(this.styles[slot].color).lerp(new THREE.Color('#9a9f83'),.4);materials.set(cacheKey,material);this.ownedMaterials.add(material);}
        return materials.get(cacheKey);
      };
      mesh.material=Array.isArray(mesh.material)?mesh.material.map(paint):paint(mesh.material);
    });
  }
  wave(now=performance.now()) {this.waveUntil=now+1800;}
  // Speed band with hysteresis so a capsule hovering on a threshold cannot
  // re-cross it every frame and pay a crossfade plus a rate pop each time.
  speedGait(speed) {
    const next=speed>4?'run':speed>2.6?'jog':speed>.2?'walk':'idle';
    if(next===this.gaitBand)return next;
    const floor=GAIT_FLOOR[this.gaitBand];
    if(GAIT_ORDER[next]<(GAIT_ORDER[this.gaitBand]??0)&&floor!==undefined&&speed>floor)return this.gaitBand;
    this.gaitBand=next;return next;
  }
  // A shipped model may not carry every gait; play the closest one it does so
  // playback and the rate scale both follow the clip that is on screen.
  resolveGait(gait,actions) {
    let candidate=gait;
    for(let attempt=0;attempt<4;attempt++){
      if(actions[candidate])return candidate;
      candidate=GAIT_FALLBACK[candidate]||'';
      if(!candidate)break;
    }
    return actions.idle?'idle':gait;
  }
  update(dt,speed,yaw,now,pose=null,flight=null) {
    this.root.rotation.z=THREE.MathUtils.lerp(this.root.rotation.z,this.operatorState?.dead?-Math.PI/2:0,1-Math.exp(-dt*9));
    dt=Math.min(.1,Math.max(0,dt));this.speed+= (Math.min(12,speed)-this.speed)*(1-Math.exp(-dt*12));
    const hanging=this.operatorState?.ledge?.id;const traversal=['vault','mantle','climb'].includes(pose?.kind)?pose.kind:'';
    // Stairs and ramps wobble the capsule by a centimetre; a centimetre gap must
    // not commit the rig to the air or the land pose restarts every frame and
    // the legs stay stuck in it.
    const clearance=(flight?.height||0)-(flight?.ground||0),airborne=(flight?.height||0)>(flight?.ground||0)||(flight?.velocity||0)>0;
    const jumping=!traversal&&airborne&&(clearance<0||this.wasAirborne||clearance>AIR_ENTRY_CLEARANCE);
    if(this.wasAirborne&&!jumping&&!traversal)this.landUntil=now+200;this.wasAirborne=jumping;const landing=!traversal&&this.actions.some(entry=>entry.actions.land)&&now<(this.landUntil||0);
    const sitting=!jumping&&pose?.kind==='sit';if(sitting)this.speed=0;
    const moving=this.speed>.3;if(moving!==this.moving){this.hopAge=0;this.moving=moving;}this.hopAge+=dt;
    this.stride+=this.speed*dt*(this.speed>4?3:2.3);const swing=Math.sin(this.stride)*(this.speed>4?.7:.45)*Math.min(1,this.speed);
    this.root.rotation.y=this.operatorState?.fire||hanging||traversal?yaw:lerpYaw(this.root.rotation.y,yaw,1-Math.exp(-dt*16));
    this.body.position.y=Math.sin(now*.0025+this.seed%9)*.025+(this.hopAge<.22?Math.sin(this.hopAge/.22*Math.PI)*.13:0);
    this.parts.head.rotation.z=Math.sin(now*.0014+this.seed%5)*.035;this.parts.torso.scale.y=1+Math.sin(now*.0025)*.02;
    for(let i=0;i<2;i++){this.parts.legs[i].rotation.x=swing*(i?1:-1);this.parts.arms[i].rotation.x=swing*(i?-1:1);this.parts.arms[i].rotation.z=(i?-1:1)*.08;}
    this.body.position.z=sitting?(pose.backOffset??.84):0;
    for(let i=0;i<2;i++){this.parts.knees[i].rotation.x=sitting?-1.35:0;this.parts.calves[i].visible=sitting;}
    if(sitting){this.body.position.y=(pose.seatHeight??.6)-.65+Math.sin(now*.0025)*.015;for(let i=0;i<2;i++){this.parts.legs[i].rotation.x=1.35;this.parts.arms[i].rotation.x=.5;}}
    if(jumping){this.body.position.y=0;for(let i=0;i<2;i++){this.parts.legs[i].rotation.x=.25;this.parts.arms[i].rotation.x=-.5;}}
    const wave=now<this.waveUntil;if(wave){this.parts.arms[1].rotation.z=-2.25+Math.sin(now*.018)*.25;this.parts.arms[1].rotation.x=-.25;}
    const blink=(now+this.seed%3100)%4300;for(const eye of this.eyes)eye.scale.y=blink<130?Math.max(.08,Math.abs(blink-65)/65):1;
    for(let i=0;i<2;i++)this.brows[i].rotation.z=(wave?.18:moving?-.13:.07)*(i?1:-1);
    if(this.tail)this.tail.rotation.z=Math.sin(now*.005)*.18;
    if(this.rim&&this.rarity==='mythic')this.rim.scale.set(1.6+Math.sin(now*.005)*.08,2.75,1.45);
    if(this.particles){for(let i=0;i<12;i++){const t=now*.001+i*Math.PI/6;this.matrix.makeScale(.07,.07,.07);this.matrix.setPosition(Math.cos(t)*.75,1.1+Math.sin(t*1.7)*1.05,Math.sin(t)*.75);this.particles.setMatrixAt(i,this.matrix);}this.particles.instanceMatrix.needsUpdate=true;}
    const basicGait=sitting?'sit':jumping?((flight?.velocity||0)<0?'fall':'jump'):landing?'land':moving?this.speedGait(this.speed):'idle';let gait=moving&&this.operatorState?.mode==='walk'?'walk':basicGait;
    const move=this.operatorState?.move;if(moving&&!sitting&&!jumping&&move&&(this.operatorState.aim||this.operatorState.fire)){const side=move.x<-.2?'left':move.x>.2?'right':'';gait=move.z>.2?(side?'backward_'+side:'backward'):Math.abs(move.z)<.2&&side?'strafe_'+side:move.z<-.2&&side?'forward_'+side:basicGait;}
    for(const entry of this.actions){restoreAuthoredPose(entry.object,this.library.profile,this.library.footIK?.legs);let name=sitting?(entry.actions.sit?'sit':'idle'):wave&&entry.actions.wave?'wave':jumping&&!entry.actions.jump?'idle':gait;
      if(!sitting&&!jumping&&this.operatorState){const state=this.operatorState;
        // Server-published coarse animation hint for NPCs (guards/civilians):
        // idle/walk/alert/death. Players never carry anim_hint (the server only
        // sets it on replicated non-player agents), so player rigs keep the
        // tuned gait logic below untouched. "alert" maps to the aim overlay for
        // a ready pose; idle/walk/death use their matching clips.
        let hinted=state.anim_hint==='alert'?'aim':state.anim_hint;
        if(state.anim_hint&&hinted&&entry.actions[hinted])name=hinted;
        // Sprinting with a drawn weapon should read as a natural gun carry, not
        // a free-swinging sprint. The authored tactical clip is the low-ready
        // gun sprint: use it when the operator is actually carrying a weapon
        // (weapon class maps to grip sockets), is in a real sprint/tactical mode
        // (never plain run), and is not aiming, firing, crouching, reloading or
        // dodging. Reload/fire/aim always win over the carry, and plain run with
        // a weapon keeps the ordinary run gait (clip contract unchanged).
        else if(moving&&!state.aim&&!state.fire&&!state.reload&&!state.crouch&&!state.slide&&!state.dodge&&
          state.sprint&&
          this.library.weaponGrips?.[state.weaponClass]&&entry.actions.tactical)name='tactical';
        else name=state.slide?'slide':state.dodge?'dodge':state.reload?'reload':state.fire?'fire':state.aim?'aim':state.crouch?(moving?'crouch':'crouch_idle'):moving&&state.mode==='tactical'?'tactical':moving&&state.sprint?'sprint':wave&&entry.actions.wave?'wave':gait;}
      if(traversal)name=traversal==='climb'?'mantle':traversal;else if(hanging)name='fall';else if(landing)name='land';
      if(this.operatorState?.dead)name=entry.actions.death?'death':entry.actions.fall?'fall':'idle';
      if(!entry.actions[name])name=this.resolveGait(GAIT_CLIPS.has(name)?name:basicGait,entry.actions);
      if(entry.fullBody){const fallback=sitting&&!entry.actions.sit||wave&&!entry.actions.wave&&!entry.arm||entry.object.userData.shadersReady===false;entry.object.visible=!fallback;this.body.visible=fallback;if(entry.arm&&!wave)entry.arm.rotation.z=entry.armBindZ;}
      const layered=entry.fullBody&&this.operatorState&&!sitting&&!jumping&&['aim','fire','reload','wave'].includes(name)&&!!entry.upperActions?.[name];
      const lower=layered?(this.operatorState.crouch?(moving?'crouch':'crouch_idle'):gait):'';
      const playKey=layered?'upper:'+name:name,playing=layered?entry.upperActions[name]:entry.actions[name];
      if(entry.playKey!==playKey){entry.playingAction?.fadeOut(.18);playing?.reset().fadeIn(.18).play();entry.playKey=playKey;entry.playingAction=playing;}
      entry.current=name;
      if(entry.lowerCurrent!==lower){entry.lowerActions[entry.lowerCurrent]?.fadeOut(.18);entry.lowerActions[lower]?.reset().fadeIn(.18).play();entry.lowerCurrent=lower;}
      const active=entry.lowerActions[lower]||playing;const nominal=this.library.gaitSpeeds?.[lower||name];if(nominal)active?.setEffectiveTimeScale(Math.max(.35,Math.min(this.library.profile.max_animation_rate||1.8,this.speed/nominal)));
      if(hanging){entry.actions[name]?.setEffectiveTimeScale(0);entry.actions[name].time=.08;}else if(traversal){const progress=this.operatorState?.traversal?.elapsed;const routeDuration=traversal==='vault'||traversal==='climb'?.9:.7;entry.actions[name]?.setEffectiveTimeScale(0);if(Number.isFinite(progress))entry.actions[name].time=Math.min(entry.actions[name].getClip().duration-.001,progress/routeDuration*entry.actions[name].getClip().duration);}else if(!nominal)active?.setEffectiveTimeScale(1);
      const carrying=!!entry.carryAction&&['slide','dodge'].includes(name);if(carrying!==entry.carrying){carrying?entry.carryAction.reset().fadeIn(.18).play():entry.carryAction.fadeOut(.18);entry.carrying=carrying;}
      entry.mixer.update(dt);captureAuthoredPose(entry.object,this.library.profile,this.library.footIK?.legs);if(hanging)solveLedge(this,this.operatorState.ledge);else if(!traversal&&this.library.weaponGrips?.[this.operatorState?.weaponClass])solveWeapon(this,this.library.weaponGrips[this.operatorState.weaponClass],this.operatorState.weaponClass);if(entry.fullBody){entry.object.position.z=entry.bindPosition.z+(sitting?this.body.position.z:0);entry.object.position.y=entry.bindPosition.y+(sitting?this.body.position.y-(entry.operator ? .29 : 0):0)-(this.library.profile.procedural_offsets===false?0:this.operatorState?.prone ? 1.14 : this.operatorState?.slide ? .2 : this.operatorState?.crouch ? .22 : 0);}if(wave&&entry.fullBody&&!entry.actions.wave&&entry.arm)entry.arm.rotation.z=entry.armBindZ-2.25+Math.sin(now*.018)*.25;}
    plantFeet(this,this.library.footIK,this.library.groundSampler,jumping||sitting);
    this.root.userData.animation=this.operatorState?.dead?'death':hanging?'hang':traversal==='climb'?'climb':this.operatorState&&this.actions.length?this.actions[0].current:sitting?'sit':jumping?'jump':wave?'wave':gait;
  }
  weaponSocket(grips,kind) {return weaponSocket(this,grips,kind);}
  dispose() {if(this.disposed)return;this.disposed=true;for(const entry of this.actions){entry.mixer.stopAllAction();entry.mixer.uncacheRoot(entry.mixer.getRoot());}for(const material of this.ownedMaterials)material.dispose();const skeletons=new Set();for(const object of this.loaded)object.traverse(mesh=>{if(mesh.isSkinnedMesh&&!skeletons.has(mesh.skeleton)){skeletons.add(mesh.skeleton);mesh.skeleton.dispose();}});this.effectMaterial?.dispose();this.root.removeFromParent();this.library.rigs.delete(this);}
}

export class CharacterPreview {
  constructor(canvas,library,appearance,metadata) {
    this.canvas=canvas;this.library=library;this.rig=library.create(appearance,metadata,'preview');this.scene=new THREE.Scene();this.scene.background=new THREE.Color('#213154');this.scene.add(this.rig.root,new THREE.HemisphereLight('#ffffff','#384164',2.5));const light=new THREE.DirectionalLight('#fff0d2',2);light.position.set(3,5,4);this.scene.add(light);this.camera=new THREE.PerspectiveCamera(38,1,.1,30);this.camera.position.set(0,1.7,5.8);this.camera.lookAt(0,1.3,0);this.webgl=new THREE.WebGLRenderer({canvas,antialias:false,powerPreference:'low-power'});this.webgl.outputColorSpace=THREE.SRGBColorSpace;this.last=0;this.yaw=Math.PI;this.closed=false;
  }
  draw(now) {if(this.closed||now-this.last<1000/30)return;const dt=Math.min(.1,(now-this.last)/1000);this.last=now;const rect=this.canvas.getBoundingClientRect();if(!rect.width)return;this.webgl.setPixelRatio(Math.min(devicePixelRatio||1,1.5));this.webgl.setSize(rect.width,rect.height,false);this.camera.aspect=rect.width/rect.height;this.camera.updateProjectionMatrix();this.yaw+=dt*.5;this.rig.update(dt,0,this.yaw,now);this.webgl.render(this.scene,this.camera);this.canvas.dataset.previewFrames=String((Number(this.canvas.dataset.previewFrames)||0)+1);this.canvas.dataset.triangles=String(triangleCount(this.rig.root));}
  dispose(){this.closed=true;this.rig.dispose();this.webgl.dispose();this.webgl.forceContextLoss();}
}
