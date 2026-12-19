import {collisionFor} from './collision.js';
import {applyDestruction} from './destruction.js';
import {traversalTargets,sampleTraversal,groundAt} from './traversal.js';
import {movementState,advanceMovement,legMovement,blendLegMovement} from './tactical.js';
export const STEP = 0.05;
export const groundedFlight=()=>({height:0,velocity:0});
export function advanceFlight(flight, jump, config, seconds=STEP) {
  if(!config?.speed)return groundedFlight();
  let {height=0,velocity=0,ground=0}=flight||groundedFlight();
  if(jump&&height===ground&&velocity===0)velocity=config.speed;
  if(height===ground&&velocity===0)return ground?{height:ground,velocity:0,ground}:groundedFlight();
  height+=velocity*seconds-.5*config.gravity*seconds*seconds;
  velocity-=config.gravity*seconds;
  return height<=ground?(ground?{height:ground,velocity:0,ground}:groundedFlight()):{height,velocity,...(ground?{ground}:{})};
}
export const distance = (a, b) => Math.hypot(a.x - b.x, a.z - b.z);
export const inCircle = (p, circle) => !!circle && distance(p, circle.position) <= circle.radius;
export function direction(x, z) { const length = Math.hypot(x, z); return length > 1 ? {x: x / length, z: z / length} : {x, z}; }
export function cameraDirection(x,z,yaw) {
  return direction(x*Math.cos(yaw)+z*Math.sin(yaw),z*Math.cos(yaw)-x*Math.sin(yaw));
}
const MOVEMENT_CODES={KeyW:'w',KeyS:'s',KeyA:'a',KeyD:'d',ArrowUp:'arrowup',ArrowDown:'arrowdown',ArrowLeft:'arrowleft',ArrowRight:'arrowright'};
export function movementKey(event) {return event.code?MOVEMENT_CODES[event.code] || '':event.key?.toLowerCase() || '';}
export function keyboardDirection(keys) {
  return direction(Number(keys.has('d')||keys.has('arrowright'))-Number(keys.has('a')||keys.has('arrowleft')),Number(keys.has('s')||keys.has('arrowdown'))-Number(keys.has('w')||keys.has('arrowup')));
}
export function isTextInput(target) {return ['INPUT','SELECT','TEXTAREA'].includes(target?.tagName)||!!target?.isContentEditable;}
export function movementDebug(keys,move,yaw,predicted,server) {
  const position=p=>p?`${p.x.toFixed(2)}, ${p.z.toFixed(2)}`:'waiting';
  const degrees=((yaw*180/Math.PI)%360+360)%360;
  return `Keys: ${[...keys].sort().join('+')||'none'} · input: (${position(move)}) · yaw: ${degrees.toFixed(1)}° · predicted: (${position(predicted)}) · server: (${position(server)})`;
}
export function facing(move,previous=0) {return Math.hypot(move.x,move.z)>1e-6?Math.atan2(-move.x,-move.z):previous;}
export function lerpYaw(a,b,t) {return a+Math.atan2(Math.sin(b-a),Math.cos(b-a))*t;}
export function advance(p, move, zone, collision=collisionFor(zone)) {
  const m = direction(move.x, move.z);
  return collision.move(p,m,zone.speed*STEP,zone.bounds);
}
export function colorFor(key, fallback = '#7fcab9') {
  if (!key) return fallback;
  let hash = 0;
  for (const c of key) hash = (hash * 31 + c.charCodeAt(0)) | 0;
  return `hsl(${(hash >>> 0) % 360},52%,62%)`;
}
export function clockAt(time, sampledAt, now, thresholds) {
  if (!time || !thresholds) return {fraction: 0.5, phase: 'day', day: 0, label: 'Synchronizing…'};
  const progress = time.fraction + Math.max(0, now - sampledAt) / time.day_length_ms;
  const fraction = progress % 1;
  const phase = fraction < thresholds.dawn || fraction >= thresholds.night ? 'night' : fraction < thresholds.day ? 'dawn' : fraction < thresholds.dusk ? 'day' : 'dusk';
  const minutes = Math.floor(fraction * 1440);
  return {fraction, phase, day: time.day + Math.floor(progress), label: `${String(Math.floor(minutes / 60)).padStart(2,'0')}:${String(minutes % 60).padStart(2,'0')} · ${phase}`};
}
export function objectiveGraph(state, definition) {
  return (state.objectives || []).map(o => ({...(definition?.steps || []).find(s => s.id === o.id), ...o}));
}
export class WorldModel {
  constructor(content, now = () => performance.now()) {
    this.content = content; this.now = now; this.entities = new Map(); this.selfID = ''; this.zoneID = ''; this.seq = 0; this.pending = []; this.position = {x:0,z:0}; this.serverPosition = null; this.movement=movementState(); this.flight=groundedFlight(); this.flightAt=this.now(); this.mission = null; this.zone = content.world.zones[0]; this.tick = -1; this.time = null; this.timeAt = 0; this.updatedAt = 0;
  }
  disconnect() { this.pending = []; this.entities.clear(); this.seq = 0; this.tick = -1; this.zoneID = ''; this.mission = null; this.serverPosition = null; this.flight=groundedFlight(); }
  observeTime(time) { if (time) { this.time = time; this.timeAt = this.now(); } }
  clock() { return clockAt(this.time, this.timeAt, this.now(), this.content.world.clock); }
  sample(e) {
    const previous = this.entities.get(e.id);
    const at = this.now();
    const entity = {...previous, ...e};
    entity.pose = e.pose || null;
    if (previous && (e.appearance_version || 0) < (previous.appearance_version || 0)) {
      entity.appearance = previous.appearance; entity.appearance_version = previous.appearance_version;
    } else if (e.appearance === undefined) entity.appearance = previous?.appearance || {};
    entity.yaw = Number.isFinite(e.yaw)?e.yaw:facing({x:e.position.x-(previous?.position.x??e.position.x),z:e.position.z-(previous?.position.z??e.position.z)},previous?.yaw||0);
    entity.samples = [...(previous?.samples || []), {at, position: {...e.position},yaw:entity.yaw,flight:e.flight||groundedFlight(),movement:legMovement(entity.movement)}].slice(-12);
    this.entities.set(e.id, entity);
  }
  snapshot(m, house) {
    const transfer = this.zoneID && this.zoneID !== m.zone_id, continuing=this.selfID===m.self_id;
    this.entities.clear(); this.pending = []; this.mission = null; this.zoneID = m.zone_id; this.selfID = m.self_id; this.tick = m.tick; this.seq = continuing||transfer ? Math.max(this.seq, m.last_seq) : m.last_seq;
    this.zone = m.zone_id.startsWith('house:') && house ? {bounds:{min:house.layout.min,max:house.layout.max},speed:house.layout.speed,jump:this.content.world.zones.find(z=>z.id===house.layout.zone_id)?.jump,movement:this.content.world.zones.find(z=>z.id===house.layout.zone_id)?.movement} : this.content.world.zones.find(z => z.id === m.zone_id) || this.content.world.zones[0];
    this.zone=structuredClone(this.zone);this.surfaces=applyDestruction(this.zone,m.surfaces,new Map());
    this.collision=collisionFor(this.zone);
    for (const e of m.entities || []) this.sample(e);
    const self = this.entities.get(this.selfID);
    this.serverPosition = self ? {...self.position} : null;
    if (self) this.position = {...self.position};
    this.movement={...(m.self_movement||self?.movement||movementState(this.zone.movement))};
    this.flight={...(m.self_flight||self?.flight||groundedFlight())};this.flightAt=this.now();
    this.updatedAt = this.now();
    this.positionAt = this.now();
    this.correction={x:0,z:0};this.correctionAt=this.positionAt;
  }
  predictStep(input) {
    if(this.movement.ledge?.id){this.movement={...this.movement,mode:'hang',velocity:{x:0,z:0}};this.flightAt=this.now();return;}
    const action=this.movement.traversal;
    if(action?.route_id){
      const route=action.climb_route||traversalTargets(this.zone).find(t=>t.id===action.route_id);
      if(route){const elapsed=action.returning?Math.max(0,action.elapsed-STEP):Math.min(route.duration,action.elapsed+STEP),sample=sampleTraversal(route,{...action,elapsed});this.position=sample.position;this.flight={height:sample.height,velocity:0,ground:elapsed>=route.duration?route.end_height:route.start_height};this.flightAt=this.now();this.movement={...this.movement,traversal:{...action,elapsed},velocity:{x:0,z:0}};if(elapsed>=route.duration||action.returning&&elapsed===0){this.movement.traversal={};this.movement.mode='idle';}return;}
    }
    this.flight={...this.flight,ground:groundAt(this.zone,this.position,this.flight.height)};
    this.flight=advanceFlight(this.flight,input.jump,this.zone.jump);this.flightAt=this.now();
    this.movement=advanceMovement(this.movement,input.move,input.movement,this.zone.speed,this.zone.movement,this.flight.height===(this.flight.ground||0)&&this.flight.velocity===0);
    const velocity=this.movement.velocity,n=Math.hypot(velocity.x,velocity.z),old=this.position;
    const collision=this.flight.height>0?collisionFor({...this.zone,colliders:(this.zone.colliders||[]).filter(c=>c.height>this.flight.height+1e-8)}):this.collision;
    this.position=collision.move(old,n?{x:velocity.x/n,z:velocity.z/n}:{x:0,z:0},n*STEP,this.zone.bounds);
    this.movement.velocity={x:(this.position.x-old.x)/STEP,z:(this.position.z-old.z)/STEP};
  }
  reconcile(position, ack, flight=groundedFlight(), movement=movementState(this.zone.movement)) {
    const previous=this.renderPosition({id:this.selfID});
    this.serverPosition = {...position};this.pending = this.pending.filter(p => p.seq > ack);this.seq = Math.max(this.seq, ack);
    if(this.entities.get(this.selfID)?.health?.dead)this.pending=[];
    this.flight={...flight};this.movement={...movement};this.position={...position};
    for(const input of this.pending)this.predictStep(input);
    this.updatedAt = this.now();
    this.positionAt = this.now();
    this.correction={x:previous.x-this.position.x,z:previous.z-this.position.z};
    if(Math.hypot(this.correction.x,this.correction.z)>.5||!this.canMove()||this.flight.height>1e-5)this.correction={x:0,z:0};
    this.correctionAt=this.positionAt;
  }

  delta(m) {
    if (m.zone_id !== this.zoneID || m.tick < this.tick || this.mission) return;
    this.tick = m.tick;
    for (const id of m.removed || []) this.entities.delete(id);
    for (const e of [...(m.added || []), ...(m.updated || [])]) this.sample(e);
    const self = this.entities.get(this.selfID);
    if (m.self_position || self) this.reconcile(m.self_position || self.position, m.last_seq, m.self_flight || self?.flight,m.self_movement||self?.movement);
  }
  missionState(state, definition) {
    const changed = this.mission?.run_id !== state.run_id;
    if (changed) { this.entities.clear(); this.pending = []; this.seq = state.last_seq; }
    this.mission = {...state, objectives:objectiveGraph(state, definition)}; this.zone = {...(changed?definition?.zone:this.zone),...state.zone}; this.zoneID = `mission:${state.run_id}`;
    this.collision=collisionFor(this.zone);
    this.observeTime(state.time);
    const active=new Set([this.selfID,...(state.participants||[]).map(p=>p.character_id),...(state.enemies||[]).map(e=>e.id)]);
    for(const id of this.entities.keys())if(!active.has(id))this.entities.delete(id);
    for(const enemy of state.enemies||[])this.sample(enemy);
    for (const p of state.participants || []) this.sample({id:p.character_id,name:p.npc?'NPC partner':p.role,position:p.position,flight:p.flight,movement:p.movement,appearance:this.entities.get(p.character_id)?.appearance || {}});
    if(!(state.participants||[]).some(p=>p.character_id===this.selfID))this.sample({id:this.selfID,name:this.entities.get(this.selfID)?.name||'You',position:state.position,flight:state.flight,movement:state.movement,health:state.health,equipment:state.combat?.loadout,appearance:this.entities.get(this.selfID)?.appearance||{}});
    const movable = state.lifecycle === 'running' && !(state.participants || []).find(p => p.character_id === this.selfID)?.downed && !(state.objectives || []).every(o => o.state === 'complete');
    if (!movable) this.pending = [];
    this.reconcile(state.position, state.last_seq, state.flight,state.movement);
  }
  canMove() { return this.zoneID && !this.entities.get(this.selfID)?.health?.dead && (!this.mission || this.mission.lifecycle === 'running' && !this.mission.participants?.find(p => p.character_id === this.selfID)?.downed && !this.mission.objectives.every(o => o.state === 'complete')); }
  input(move, jump=false,movement=null) {
    this.intent=direction(move.x,move.z);
    if (!this.canMove()) return null;
    if(this.pending.length>=8||this.now()-this.updatedAt>1000){
      // Release intent still reaches the server when prediction is suspended.
      if(move.x===0&&move.z===0&&!jump)return {version:1,type:'input',move:{x:0,z:0},seq:++this.seq};
      return null;
    }
    const input = {version:1,type:'input',move:direction(move.x,move.z),seq:++this.seq,...(jump?{jump:true}:{}),...(movement?{movement}:{})};
    this.pending.push(input);this.predictStep(input);this.positionAt=this.now();return input;
  }
  renderFlight(e,delay=100) {
    if(e.id===this.selfID&&(this.movement.traversal?.route_id||this.movement.ledge?.id))return this.flight;
    if(e.id===this.selfID)return advanceFlight(this.flight,false,this.zone.jump,Math.min(STEP,Math.max(0,(this.now()-this.flightAt)/1000)));
    const samples=e.samples||[];if(!samples.length)return e.flight||groundedFlight();
    const target=this.now()-delay;if(target<=samples[0].at)return samples[0].flight;
    for(let i=1;i<samples.length;i++){
      const a=samples[i-1],b=samples[i];if(target<=b.at){const t=(target-a.at)/Math.max(1,b.at-a.at);return {height:a.flight.height+(b.flight.height-a.flight.height)*t,velocity:a.flight.velocity+(b.flight.velocity-a.flight.velocity)*t};}
    }
    return samples.at(-1).flight;
  }
  renderPosition(e, delay = 100) {
    if (e.id === this.selfID) {
      if(!this.canMove()||this.movement.traversal?.route_id||this.movement.ledge?.id||this.flight.height>1e-5)return this.position;
      const elapsed=Math.min(STEP,Math.max(0,(this.now()-(this.positionAt??this.now()))/1000)),velocity=this.movement.velocity||{x:0,z:0},speed=Math.hypot(velocity.x,velocity.z);
      const target=this.collision.move(this.position,speed?{x:velocity.x/speed,z:velocity.z/speed}:{x:0,z:0},speed*elapsed,this.zone.bounds),offset=this.correction||{x:0,z:0},size=Math.hypot(offset.x,offset.z),decay=Math.exp(-Math.max(0,(this.now()-(this.correctionAt??this.now()))/1000)*24);
      return this.collision.move(target,size?{x:offset.x/size,z:offset.z/size}:{x:0,z:0},size*decay,this.zone.bounds);
    }
    const samples = e.samples || []; if (!samples.length) return e.position;
    const target = this.now() - delay;
    if (target <= samples[0].at) return samples[0].position;
    for (let i=1;i<samples.length;i++) {
      const a = samples[i-1], b = samples[i];
      if (target <= b.at) { const t=(target-a.at)/Math.max(1,b.at-a.at); return {x:a.position.x+(b.position.x-a.position.x)*t,z:a.position.z+(b.position.z-a.position.z)*t}; }
    }
    return samples.at(-1).position;
  }
  renderYaw(e,delay=100) {
    if(e.id===this.selfID&&this.movement.traversal?.route_id)return e.yaw||0;
    if(e.id===this.selfID)return this.pending.reduce((yaw,input)=>facing(input.move,yaw),e.yaw||0);
    const samples=e.samples||[];if(!samples.length)return e.yaw||0;
    const target=this.now()-delay;if(target<=samples[0].at)return samples[0].yaw;
    for(let i=1;i<samples.length;i++){
      const a=samples[i-1],b=samples[i];if(target<=b.at)return lerpYaw(a.yaw,b.yaw,(target-a.at)/Math.max(1,b.at-a.at));
    }
    return samples.at(-1).yaw;
  }
  // Stance, gait and local move direction are part of the pose, so they are
  // read off the same delayed ring as position instead of off the newest packet.
  renderMovement(e,delay=100) {
    const samples=e.samples||[];if(!samples.length)return legMovement(e.movement);
    const target=this.now()-delay;
    if(target<=samples[0].at)return samples[0].movement||legMovement(e.movement);
    for(let i=1;i<samples.length;i++){
      const a=samples[i-1],b=samples[i];
      if(target<=b.at)return blendLegMovement(a.movement,b.movement,(target-a.at)/Math.max(1,b.at-a.at));
    }
    return samples.at(-1).movement||legMovement(e.movement);
  }
}
