import {WeaponView} from './weapon-view.js';
import {BallisticEffects} from './ballistic-effects.js';
import {GunEffects} from './gun-effects.js';
import {applyDestruction} from './destruction.js';
import * as THREE from './vendor/three.module.js';
import {HeldActions} from './controls.js';
import {bindPressAction} from './press-action.js';
import {isTextInput,cameraDirection} from './model.js';
import {movementRequest,presentation} from './tactical.js';
import {CombatFeedback} from './combat-feedback.js';
import {recoilRecoveryRate} from './weapon-handling.js';

const $=id=>document.getElementById(id);
export function movementScale(actions,config) {
  return actions.held('crouch')?config.crouch:actions.held('aim')?config.aim:actions.held('sprint')?config.sprint:actions.held('walk')?config.walk:config.run;
}
export function safeSettings(raw={},mobile=false) {
  const number=(key,min,max,fallback)=>Number.isFinite(Number(raw[key]))?Math.max(min,Math.min(max,Number(raw[key]))):fallback;
  return {sensitivity:number('sensitivity',.2,3,1),fov:number('fov',55,100,75),invert:raw.invert===true,perspective:['first','behind','front','left','right','overhead'].includes(raw.perspective)?raw.perspective:'third',quality:['low','medium','high','ultra'].includes(raw.quality)?raw.quality:mobile?'low':'medium',touchSize:number('touchSize',.7,1.4,1),touchLeft:number('touchLeft',0,20,3),touchRight:number('touchRight',0,20,3),frameLimit:[30,60,120].includes(Number(raw.frameLimit))?Number(raw.frameLimit):mobile?30:60,goldenHour:['auto','always','off'].includes(raw.goldenHour)?raw.goldenHour:'auto',overrideTime:raw.overrideTime===true,timeOverride:Number.isFinite(Number(raw.timeOverride))?Math.max(0,Math.min(1,Number(raw.timeOverride))):null};
}

export class Shooter {
  constructor({renderer,model,controls,send,blocked,openSettings}) {
    Object.assign(this,{renderer,model,controls,send,blocked});
    for(const id of ['operator-name','operator-health-name']){const label=$(id);if(label)label.textContent=model.content.hub.operator_profile?.name||'Operator';}
    this.actions=new HeldActions();this.controls.speedProvider=()=>this.model.zone.movement?1:movementScale(this.actions,this.model.content.hub.movement);this.events=new AbortController();this.state=null;this.shotAt=0;this.reloadUntil=0;this.hitUntil=0;this.nextRequest=0;this.effects=[];
    let saved={};try{saved=JSON.parse(localStorage.getItem('mission.shooter.settings')||'{}');}catch{}
    renderer.pitch=0;renderer.distance=4.2;renderer.shoulderOffset=.4;
    this.settings=safeSettings(saved,matchMedia('(pointer:coarse)').matches);this.applySettings(this.settings);
    this.actions.bind($('touch-jump'),'grab');
    for(const action of ['fire','aim','crouch'])this.actions.bind($('touch-'+action),action);
    this.actions.bind($('touch-sprint'),'sprint',{toggle:true});
    this.feedback=new CombatFeedback();
    $('touch-fire').addEventListener('pointerdown',()=>this.input(performance.now()),{signal:this.events.signal});
    bindPressAction($('touch-reload'),()=>this.command('reload'));
    for(const [id,x] of [['touch-dodge-left',-1],['touch-dodge-right',1]])bindPressAction($(id),()=>this.queueDodge({x,z:0}));
    this.actions.bind($('touch-tactical'),'tactical',{toggle:true});
    for(const action of ['sprint','tactical'])$('touch-'+action).addEventListener('pointerdown',()=>{if(this.actions.held(action))this.actions.set(action==='sprint'?'tactical':'sprint','touch-toggle',false);},{signal:this.events.signal});
    $('settings-button').onclick=openSettings;
    $('capture-mouse').onclick=()=>renderer.canvas.requestPointerLock?.();
    $('combat-deploy').onclick=()=>this.command('deploy');$('combat-leave').onclick=()=>this.command('leave');$('combat-mode').onclick=()=>this.changeMode();
    const options={signal:this.events.signal};
    renderer.canvas.addEventListener('pointerdown',event=>{if(event.pointerType==='touch'||![0,2].includes(event.button))return;event.preventDefault();renderer.canvas.focus({preventScroll:true});this.actions.set(event.button===2?'aim':'fire','mouse',true);if(event.button===0)this.input(performance.now());},options);
    window.addEventListener('pointerup',event=>{if(event.pointerType==='touch')return;this.actions.set(event.button===2?'aim':'fire','mouse',false);},options);
    const bindings={Space:'grab',ShiftLeft:'sprint',ShiftRight:'sprint',ControlLeft:'crouch',ControlRight:'crouch',AltLeft:'walk',AltRight:'walk',KeyZ:'tactical',KeyV:'prone'};
    document.addEventListener('keydown',event=>{
      if(this.blocked()||isTextInput(document.activeElement))return;
      const action=bindings[event.code];if(action){event.preventDefault();this.actions.set(action,event.code,true);}
      if(event.repeat)return;
      if(event.code==='KeyQ')this.queueDodge({x:-1,z:0});
      if(event.code==='KeyG')this.queueDodge({x:1,z:0});
      if(event.code==='KeyX')this.queueDodge();
      if(event.code==='KeyR'&&!model.mission){event.preventDefault();this.command('reload');}
      if(event.code==='F8')this.command('deploy');
      if(event.code==='F9')this.command('leave');
      if(event.code==='F10')this.changeMode();
      if(/^Digit[1-7]$/.test(event.code))this.command('switch',this.weapons[Number(event.code.slice(-1))-1]?.id);
      if(event.code==='KeyC'){const MODES=['first','behind','front','left','right','overhead'];const ci=MODES.indexOf(this.settings.perspective);this.settings.perspective=MODES[(ci+1)%MODES.length];this.renderer.topDown=this.settings.perspective==='overhead';this.applySettings(this.settings);}
    },options);
    document.addEventListener('keyup',event=>{if(bindings[event.code])this.actions.set(bindings[event.code],event.code,false);},options);
    for(const event of ['blur'])window.addEventListener(event,()=>this.reset(),options);
    document.addEventListener('visibilitychange',()=>this.reset(),options);
    document.addEventListener('focusin',event=>{if(isTextInput(event.target))this.reset();},options);
    this.weaponView=new WeaponView(renderer,model.content.hub.weapon_profiles);this.ballistics=new BallisticEffects(renderer.root);this.gunEffects=new GunEffects(renderer.root,renderer.camera);this.buildRange();this.command('switch',this.weapons[0]?.id);
  }
  get combatMission(){return !!this.model.mission?.combat;}
  get weapons(){return this.model.zone?.training?.weapons||this.model.content.world.zones[0].training?.weapons||[];}
  get weapon(){return this.weapons.find(w=>w.id===this.state?.weapon)||this.weapons[0];}
  queueDodge(move=null){if(this.blocked())return;this.dodgeQueued=move||this.renderer.operatorState?.move||{x:0,z:-1};if(Math.hypot(this.dodgeQueued.x,this.dodgeQueued.z)<.1)this.dodgeQueued={x:0,z:-1};}
  movementIntent(){return this.model.zone.movement?movementRequest(this.actions,this.dodgeQueued?cameraDirection(this.dodgeQueued.x,this.dodgeQueued.z,this.renderer.yaw):null):null;}
  reset(){if(this.triggerHeld){this.send('combat',{combat:{action:'release'}});this.triggerHeld=false;}this.dodgeQueued=null;this.actions.reset();this.controls.speedScale=1;}
  changeMode(){const modes=this.weapon.fire_modes||['auto'];this.send('combat',{combat:{action:'mode',fire_mode:modes[(modes.indexOf(this.state?.fire_mode)+1)%modes.length]}});}
  command(action,weapon){if(this.blocked()||(this.model.mission&&!this.combatMission)||this.model.zoneID.startsWith('house:'))return;const combat={action};if(action==='switch'){if(!weapon)return;combat.weapon=weapon;}this.send('combat',{combat});}
  receive(state,now=performance.now()) {
    const scope=this.model.mission?.run_id||this.model.zoneID;if(this.scope!==scope){this.scope=scope;this.state=null;this.feedback=new CombatFeedback();this.seenShots=new Map();}
    const previous=this.state;this.state=state;
    this.feedback.receive(state,now);
    this.reloadUntil=now+state.reload_ms;this.readyUntil=now+(state.ready_ms||0);
    if(state.shots>(previous?.shots||0)){this.shotAt=now;this.renderer.recoilKick=(this.renderer.recoilKick||0)+(state.recoil??this.weapon.recoil)*.008;this.renderer.recoilRecovery=recoilRecoveryRate(this.weapon);this.flash(now);this.sound();}
    if(state.hit){this.hitUntil=now+180;const target=this.rangeTargets.get(state.hit);if(target)target.userData.hitUntil=now+180;}
  }
  receiveShot(event) {
    this.seenShots??=new Map();if(event.sequence<=(this.seenShots.get(event.shooter)||0))return;this.seenShots.set(event.shooter,event.sequence);
    this.model.surfaces=applyDestruction(this.model.zone,event.surfaces,this.model.surfaces);
    this.ballistics.shot(event);this.renderer.canvas.dataset.lastImpact=event.impacts?.at(-1)?.material||'miss';
    if(event.shooter!==this.model.selfID){this.sound();this.remoteFlash(event);}
    if(event.surfaces?.some(s=>s.broken))this.glassSound();
  }
  glassSound(){try{this.audio??=new (window.AudioContext||window.webkitAudioContext)();const buffer=this.audio.createBuffer(1,Math.floor(this.audio.sampleRate*.28),this.audio.sampleRate),samples=buffer.getChannelData(0);let seed=71;for(let i=0;i<samples.length;i++){seed=(Math.imul(seed,1664525)+1013904223)>>>0;samples[i]=(seed/4294967296*2-1)*Math.exp(-i/(this.audio.sampleRate*.07));}const source=this.audio.createBufferSource(),filter=this.audio.createBiquadFilter(),gain=this.audio.createGain();filter.type='highpass';filter.frequency.value=1800;gain.gain.value=.16;source.buffer=buffer;source.connect(filter);filter.connect(gain);gain.connect(this.audio.destination);source.start();source.onended=()=>{source.disconnect();filter.disconnect();gain.disconnect();};}catch{}}
  update(now) {
    const dt=Math.min(.1,Math.max(0,(now-(this.effectsAt||now))/1000));this.effectsAt=now;this.ballistics.update(now,dt);this.gunEffects.update(now,dt);
    const blocked=this.blocked();this.renderer.canvas.dataset.combatBlocked=String(blocked);this.renderer.canvas.dataset.combatFire=String(this.actions.held('fire'));
    if(blocked)this.reset();
    // Controller triggers share the same actions without claiming touch pointers.
    const pad=this.controls.pad.previous;
    this.actions.set('fire','pad',!blocked&&!!pad?.has(7));this.actions.set('aim','pad',!blocked&&!!pad?.has(6));this.actions.set('sprint','pad',!blocked&&!!pad?.has(10));
    this.renderer.scopeMagnification=this.state?.magnification||1;
    const aiming=this.actions.held('aim');this.weaponView.update(this.weapon.class,this.settings.perspective==='first',aiming,now,this.shotAt,this.state?.loadout||{weapon:this.weapon.id},this.readyUntil||0);
    this.controls.speedScale=blocked?1:movementScale(this.actions,this.model.content.hub.movement);
    this.renderer.aiming=aiming;
    const intent=this.model.intent||{x:0,z:0};
    const move={x:intent.x*Math.cos(this.renderer.yaw)-intent.z*Math.sin(this.renderer.yaw),z:intent.x*Math.sin(this.renderer.yaw)+intent.z*Math.cos(this.renderer.yaw)};
    this.renderer.operatorState={pitch:-this.renderer.pitch,move,aim:aiming,fire:this.actions.held('fire')||now<this.shotAt+140,viewAligned:this.settings.perspective==='first',reload:now<this.reloadUntil,...presentation(this.model.movement)};
    const health=this.model.entities.get(this.model.selfID)?.health;
    this.feedback.health(health,now);
    const healthFrame=this.feedback.healthFrame(now,dt);
    const revision=[blocked,aiming,this.model.zoneID,this.model.movement?.mode,health?.hp,health?.dead,health?.active,this.state?.shots,this.state?.ammo,this.state?.weapon,this.state?.reserve,this.state?.magnification,now<this.reloadUntil,now<(this.readyUntil||0),this.actions.held('sprint'),this.actions.held('tactical')].join('|');
    if(revision!==this.hudRevision||now>=(this.hudAt||0)){this.hudRevision=revision;this.hudAt=now+100;this.updateHUD(now,blocked,aiming,health,healthFrame);}
    this.range.visible=!this.model.mission&&!this.model.zoneID.startsWith('house:');
    const camera=this.renderer.topDown?this.renderer.overhead:this.renderer.camera;
    for(const target of this.rangeTargets.values()){
      const point=target.position.clone();point.y+=2;point.project(camera);
      target.userData.label.hidden=!this.range.visible||Math.abs(point.x)>1||Math.abs(point.y)>1||point.z>1;
      target.userData.label.style.transform=`translate(${(point.x*.5+.5)*this.renderer.width}px,${(-point.y*.5+.5)*this.renderer.height}px) translate(-50%,-100%)`;
    }
    for(const target of this.rangeTargets.values())target.material.emissive.set(now<(target.userData.hitUntil||0)?'#edb65e':'#000000');
    for(const effect of this.effects)effect.mesh.visible=now<effect.until;
    this.renderer.canvas.dataset.combatShots=String(this.state?.shots||0);this.renderer.canvas.dataset.combatScore=String(this.state?.score||0);this.renderer.canvas.dataset.movementMode=$('combat-status').textContent;
  }
  updateHUD(now,blocked,aiming,health,healthFrame) {
    $('combat-hud').hidden=blocked||(!!this.model.mission&&!this.combatMission)||this.model.zoneID.startsWith('house:');$('crosshair').hidden=blocked;$('crosshair').classList.toggle('aiming',aiming);$('crosshair').classList.toggle('scoped',aiming&&(this.state?.magnification||1)>1);$('crosshair').classList.toggle('hit',now<this.hitUntil);
    $('weapon-name').textContent=this.weapon?.name||'OUTRIDER';$('weapon-class').textContent=this.weapon?.class?.toUpperCase()||'RIFLE';
    $('ammo-count').textContent=String(this.state?.ammo??this.weapon?.magazine??0).padStart(2,'0');$('ammo-max').textContent='/ '+(this.state?.capacity??this.weapon?.magazine??0)+' · '+(this.state?.reserve??this.weapon?.reserve??0);
    $('movement-status').textContent=`${(this.model.movement?.mode||'idle').toUpperCase()} / STAMINA ${Math.round(this.model.movement?.stamina||0)} / DODGE ${(this.model.movement?.dodge_cooldown||0).toFixed(1)}s`;
    $('damage-feedback').hidden=blocked||now>=this.feedback.hitUntil;
    $('damage-feedback').textContent=this.feedback.text;
    $('damage-feedback').classList.toggle('eliminated',this.feedback.killed);
    $('crosshair').classList.toggle('damaging',now<this.feedback.hitUntil);
    $('damage-vignette').hidden=blocked||now>=this.feedback.hurtUntil&&!healthFrame.low;
    $('damage-vignette').classList.toggle('low-health',healthFrame.low&&now>=this.feedback.hurtUntil);
    $('health-loss').hidden=blocked||!healthFrame.damage;
    $('health-loss').textContent=`-${healthFrame.damage} HP`;
    for(const action of ['sprint','tactical'])$('touch-'+action).setAttribute('aria-pressed',String(this.actions.held(action)));
    $('combat-deploy').hidden=this.combatMission||!!health?.active;$('combat-leave').hidden=this.combatMission||!health?.active;
    $('combat-deploy').textContent='Enter combat range (F8)';
    $('health-value').textContent=String(healthFrame.hp);$('health-fill').style.width=(healthFrame.hp/healthFrame.maximum*100)+'%';
    $('health-trail').style.width=(healthFrame.trail/healthFrame.maximum*100)+'%';
    const healthTrack=$('health-fill').parentElement;healthTrack.setAttribute('aria-valuenow',String(healthFrame.hp));healthTrack.setAttribute('aria-valuemax',String(healthFrame.maximum));healthTrack.classList.toggle('low-health',healthFrame.low);
    const respawn=Math.max(0,((health?.respawn_at||0)-Date.now())/1000);
    $('combat-status').textContent=health?.dead?(this.combatMission?'MISSION FAILED':`RESPAWNING · ${respawn.toFixed(1)}s`):now<(this.readyUntil||0)?(this.model.movement?.fire_recovery>0?'LOWERING FROM SPRINT':'WEAPON RECOVERY'):now<this.reloadUntil?'RELOADING · '+((this.reloadUntil-now)/1000).toFixed(1)+'s':`${(this.model.movement?.mode||'idle').toUpperCase()} · ${this.state?.fire_mode||'AUTO'} · ${health?.active?'LIVE FIRE':'PRACTICE'}`;
    $('range-score').textContent=String(this.state?.score||0).padStart(4,'0');
  }
  input(now) {
    const blocked=this.blocked()||(!!this.model.mission&&(!this.combatMission||this.model.mission.lifecycle!=='running'))||this.model.zoneID.startsWith('house:');
    if(this.blocked()){this.reset();return;}
    if(['sit','hang','climb','vault','mantle'].includes(this.model.entities?.get(this.model.selfID)?.pose?.kind)||this.model.entities?.get(this.model.selfID)?.health?.dead){if(this.triggerHeld){this.send('combat',{combat:{action:'release'}});this.triggerHeld=false;}return;}
    let pads=[];try{pads=navigator.getGamepads?.()||[];}catch{}
    const pad=[...pads].find(p=>p?.connected&&p.mapping==='standard');
    this.actions.set('grab','pad',this.controls.pad.armed&&!!pad?.buttons[0]?.pressed);
    this.actions.set('fire','pad',this.controls.pad.armed&&(pad?.buttons[7]?.value||0)>.5);
    this.actions.set('aim','pad',this.controls.pad.armed&&(pad?.buttons[6]?.value||0)>.5);
    this.actions.set('sprint','pad',this.controls.pad.armed&&!!pad?.buttons[10]?.pressed);
    this.actions.set('crouch','pad',this.controls.pad.armed&&!!pad?.buttons[1]?.pressed);
    const dodgeHeld=this.controls.pad.armed&&!!pad?.buttons[4]?.pressed;if(dodgeHeld&&!this.dodgePadHeld)this.queueDodge();this.dodgePadHeld=dodgeHeld;
    const held=!blocked&&this.actions.held('fire');if(this.triggerHeld&&!held)this.send('combat',{combat:{action:'release'}});this.triggerHeld=held;
    if(!blocked&&this.actions.held('fire')&&now>=this.nextRequest&&now>=this.reloadUntil&&now>=(this.readyUntil||0)){
      this.nextRequest=now+(this.weapon?.interval_ms||110);
      const first=this.settings?.perspective==='first';
      const heading=this.renderer.yaw-(first?0:Math.atan2(this.renderer.shoulderOffset||0,30));
      const yaw=Math.atan2(Math.sin(heading),Math.cos(heading));
      const height=(first ? .15 : 0)-(this.actions.held('crouch') ? .28 : 0);
      this.send('combat',{combat:{action:'fire',yaw,pitch:-this.renderer.pitch+Math.atan2(height,30)}});
    }
  }
  applySettings(raw) {
    this.settings=safeSettings(raw,matchMedia('(pointer:coarse)').matches);
    this.renderer.shooterSettings=this.settings;this.renderer.topDown=this.settings.perspective==='overhead';this.renderer.setQuality(this.settings.quality);$('quality').value=this.settings.quality;
    const sky=this.renderer?.skyCycle;if(sky){sky.goldenHour=this.settings.goldenHour||'auto';sky.timeOverride=this.settings.overrideTime&&Number.isFinite(this.settings.timeOverride)?this.settings.timeOverride:null;}
    document.documentElement.style.setProperty('--touch-scale',this.settings.touchSize);
    document.documentElement.style.setProperty('--touch-left',this.settings.touchLeft+'%');document.documentElement.style.setProperty('--touch-right',this.settings.touchRight+'%');
    try{localStorage.setItem('mission.shooter.settings',JSON.stringify(this.settings));}catch{}
  }
  buildRange() {
    this.range=new THREE.Group();this.range.name='Outrider practice range';this.renderer.root.add(this.range);this.rangeTargets=new Map();this.resources=[];
    const silhouette=new THREE.Shape();silhouette.moveTo(-.27,0);for(const [x,y] of [[-.32,.5],[-.42,.9],[-.26,1.05],[-.14,1.14],[-.16,1.37],[-.10,1.48],[.10,1.48],[.16,1.37],[.14,1.14],[.26,1.05],[.42,.9],[.32,.5],[.27,0]])silhouette.lineTo(x,y);silhouette.closePath();
    const geometry=new THREE.ExtrudeGeometry(silhouette,{depth:.035,bevelEnabled:true,bevelSegments:1,steps:1,bevelSize:.008,bevelThickness:.008});this.resources.push(geometry);
    const ring=new THREE.RingGeometry(.10,.115,24);const ringMat=new THREE.MeshBasicMaterial({color:'#d8bc78',side:THREE.DoubleSide});this.resources.push(ring,ringMat);
    for(const [index,t] of (this.model.content.world.zones[0].training?.targets||[]).entries()){
      const material=new THREE.MeshStandardMaterial({color:'#343e3b',metalness:.65,roughness:.67});this.resources.push(material);
      const mesh=new THREE.Mesh(geometry,material);mesh.position.set(t.x,t.y-.78,t.z);mesh.castShadow=true;this.range.add(mesh);this.rangeTargets.set(t.id,mesh);
      for(const r of [1,2,3]){const sight=new THREE.Mesh(ring,ringMat);sight.scale.setScalar(r);sight.position.set(0,.78,.045);mesh.add(sight);}
      const label=document.createElement('span');label.textContent=`${String(index+1).padStart(2,'0')} / ${Math.abs(t.z)} M`;this.renderer.labels.append(label);mesh.userData.label=label;
    }
    const flashGeo=new THREE.SphereGeometry(.065,6,4),flashMat=new THREE.MeshBasicMaterial({color:'#ffe2a3'});this.resources.push(flashGeo,flashMat);
    for(let i=0;i<12;i++){const mesh=new THREE.Mesh(flashGeo,flashMat);mesh.visible=false;this.renderer.root.add(mesh);this.effects.push({mesh,until:0});}
  }
  flash(now) {
    const muzzle=this.weaponPoint('muzzle_socket',[.24,-.208,-1.2]);
    this.gunEffects.muzzle(muzzle.position,muzzle.direction,now);
    this.gunEffects.casing(this.weaponPoint('ejection_port',[.28,-.215,-.85]).position,now);
    if(this.state?.hit){const target=this.rangeTargets.get(this.state.hit),spark=this.effects.find(e=>e.until<now);if(target&&spark){spark.mesh.position.copy(target.position);spark.mesh.position.y+=.78;spark.mesh.scale.setScalar(.7);spark.until=now+100;}}
  }
  weaponPoint(name,fallback) {
    // Prefer the visible third-person weapon (correct in over-the-shoulder
    // view), else the first-person viewmodel; both bake the same GLB sockets.
    // Returns a reused scratch object: callers consume it synchronously.
    const view=this.weaponView?.third?.get(this.model.selfID),model=view&&view.model.visible?view.model:this.weaponView?.active;
    const camera=this.renderer.camera,point=this.weaponPointScratch??={position:new THREE.Vector3(),direction:new THREE.Vector3()};
    point.direction.set(0,0,-1).transformDirection(model?model.matrixWorld:camera.matrixWorld);
    const socket=model?.getObjectByName(name);
    if(socket)socket.getWorldPosition(point.position);
    else point.position.set(...fallback).applyMatrix4(camera.matrixWorld);
    return point;
  }
  remoteFlash(event) {
    const view=this.weaponView?.third?.get(event.shooter);if(!view?.model?.visible)return;
    const now=performance.now(),model=view.model,point=this.remotePointScratch??={position:new THREE.Vector3(),direction:new THREE.Vector3()};
    point.direction.set(0,0,-1).transformDirection(model.matrixWorld);
    const socket=model.getObjectByName('muzzle_socket');
    if(socket){socket.getWorldPosition(point.position);this.gunEffects.muzzle(point.position,point.direction,now);}
    const port=model.getObjectByName('ejection_port');
    if(port){port.getWorldPosition(point.position);this.gunEffects.casing(point.position,now);}
  }
  sound() {
    // Original short synthesized report: no external recording, bounded voices.
    try{
      this.audio??=new (window.AudioContext||window.webkitAudioContext)();if(this.audio.state!=='running'){this.audio.resume();return;}
      const oscillator=this.audio.createOscillator(),gain=this.audio.createGain(),now=this.audio.currentTime;
      oscillator.type='triangle';oscillator.frequency.setValueAtTime(this.weapon.class==='sniper'?90:160,now);oscillator.frequency.exponentialRampToValueAtTime(38,now+.09);
      gain.gain.setValueAtTime(.12,now);gain.gain.exponentialRampToValueAtTime(.001,now+.12);oscillator.connect(gain);gain.connect(this.audio.destination);oscillator.start();oscillator.stop(now+.13);oscillator.onended=()=>{oscillator.disconnect();gain.disconnect();};
    }catch{}
  }
  dispose(){this.ballistics.dispose();this.gunEffects.dispose();this.weaponView.dispose();this.reset();this.controls.speedProvider=null;this.events.abort();this.actions.dispose();for(const target of this.rangeTargets.values())target.userData.label?.remove();this.range.removeFromParent();for(const e of this.effects)e.mesh.removeFromParent();for(const resource of this.resources)resource.dispose();this.audio?.close();}
}
