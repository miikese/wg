// Prediction only. Go locomotion/tactical.go owns validation and world state.
// Keep the common acceptance vectors in tactical.test.mjs/native tactical_test.gd.
const zero=()=>({x:0,z:0});
export const DEFAULT_PRONE=.22,DEFAULT_PRONE_RECOVERY=.45;
const proneScale=config=>{const v=Number(config?.prone);return Number.isFinite(v)&&v>0?v:DEFAULT_PRONE;};
const proneRecovery=config=>{const v=Number(config?.prone_recovery);return Number.isFinite(v)&&v>0?v:DEFAULT_PRONE_RECOVERY;};
const length=v=>Math.hypot(v.x,v.z);
const normalized=v=>{const n=length(v);return n>1?{x:v.x/n,z:v.z/n}:{...v};};
const approach=(v,target,amount)=>{const d={x:target.x-v.x,z:target.z-v.z},n=length(d),t=n>amount?amount/n:1;return {x:v.x+d.x*t,z:v.z+d.z*t};};
export const movementState=config=>({mode:'idle',velocity:zero(),stamina:config?.stamina||0,remaining:0,dodge_cooldown:0,slide_cooldown:0,stance_recovery:0,crouch_held:false,exhausted:false});
export function advanceMovement(state,move,request,speed,config,grounded=true,lease=true,dt=.05){
 if(!config)return {mode:'run',velocity:{x:lease?normalized(move).x*speed:0,z:lease?normalized(move).z*speed:0}};
 const s={...(state?.mode?state:movementState(config)),velocity:{...(state?.velocity||zero())}};
 s.fire_recovery=Math.max(0,(s.fire_recovery||0)-dt);if(request?.fire&&['sprint','tactical'].includes(s.mode))s.fire_recovery=Math.max(s.fire_recovery,config.sprint_to_fire||0);
 s.dodge_cooldown=Math.max(0,s.dodge_cooldown-dt);s.slide_cooldown=Math.max(0,s.slide_cooldown-dt);s.stance_recovery=Math.max(0,(s.stance_recovery||0)-dt);
 if(!lease){s.velocity=zero();s.remaining=0;s.mode='idle';s.crouch_held=false;s.stance_recovery=0;s.stamina=Math.min(config.stamina,s.stamina+config.recovery*dt);return s;}
 move=normalized(move);const intent=request||{stance:'legacy'},crouch=intent.stance==='crouch';
 if(s.exhausted&&(!['sprint','tactical'].includes(intent.stance)&&!(!request&&length(move)>config.run)||s.stamina>=config.stamina*.25))s.exhausted=false;
 if(!grounded&&['slide','dodge'].includes(s.mode))s.remaining=0;
 if(s.remaining<=1e-9){
  if(request?.dodge&&grounded&&s.dodge_cooldown<=1e-9&&s.stamina>=config.dodge_cost){
   const n=length(intent.dodge);s.velocity={x:intent.dodge.x/n*speed*config.dodge_speed,z:intent.dodge.z/n*speed*config.dodge_speed};
   s.mode='dodge';s.remaining=config.dodge_duration;s.dodge_cooldown=config.dodge_cooldown;s.stamina-=config.dodge_cost;
  }else if(crouch&&!s.crouch_held&&grounded&&!intent.aim&&['sprint','tactical'].includes(s.mode)&&length(s.velocity)>=speed*config.run&&s.slide_cooldown<=1e-9&&s.stamina>=config.slide_cost){
   const n=length(s.velocity);s.velocity={x:s.velocity.x*speed*config.slide_speed/n,z:s.velocity.z*speed*config.slide_speed/n};
   s.mode='slide';s.remaining=config.slide_duration;s.slide_cooldown=config.slide_cooldown;s.stamina-=config.slide_cost;
  }else{
   let stance=intent.stance;
   if(!request){stance='run';const n=length(move);if(n>config.run&&grounded&&!s.exhausted&&s.stamina>0)stance='sprint';}
   if(s.mode==='prone'&&stance!=='prone'&&grounded)s.stance_recovery=proneRecovery(config);
   if(['sprint','tactical'].includes(stance)&&s.stance_recovery>1e-9)stance='run';
   if(stance==='prone'&&!grounded&&s.mode!=='prone')stance='run';
   s.mode=stance;
   let scale=stance==='prone'?proneScale(config):(config[stance]??1);
   if(!request){scale=1;const n=length(move);if(n>config.run&&!(grounded&&!s.exhausted&&s.stamina>0))scale=config.run/n;}
   if(['sprint','tactical'].includes(stance)){
    if(s.exhausted||s.stamina<=0||!grounded||intent.aim||intent.fire||s.fire_recovery>0||length(move)<=.1){scale=config.run;s.mode='run';}
    else scale=stance==='tactical'?config.tactical:config.sprint;
   }
   if(intent.aim){scale=Math.min(scale,config.aim);if(!crouch&&s.mode!=='prone')s.mode='aim';}
   const target={x:move.x*speed*scale,z:move.z*speed*scale};
   if(length(move)<.001)s.mode=crouch?'crouch':(stance==='prone'?'prone':'idle');
   let amount=length(target)===0?config.braking:config.acceleration;if(!grounded)amount*=config.air_control;
   s.velocity=request?approach(s.velocity,target,amount*dt):target;
  }
 }
 s.crouch_held=crouch;
 if(s.remaining>1e-9){s.remaining=Math.max(0,s.remaining-dt);if(s.mode==='slide')s.velocity=approach(s.velocity,zero(),config.slide_friction*dt);}
 else if(['sprint','tactical'].includes(s.mode)){s.stamina=Math.max(0,s.stamina-(s.mode==='tactical'?config.tactical_drain:config.sprint_drain)*dt);s.exhausted=s.stamina===0;}
 else s.stamina=Math.min(config.stamina,s.stamina+config.recovery*dt);
 return s;
}
export function movementRequest(actions,dodge){
 const stance=actions.held('prone')?'prone':actions.held('crouch')?'crouch':actions.held('tactical')?'tactical':actions.held('sprint')?'sprint':actions.held('walk')?'walk':'run';
 return {stance,aim:actions.held('aim'),fire:actions.held('fire'),grab:actions.held('grab'),...(dodge?{dodge}:{})};
}
export const presentation=s=>({ledge:s?.ledge||{},traversal:s?.traversal||{},mode:s?.mode||'idle',crouch:['crouch','slide'].includes(s?.mode),prone:s?.mode==='prone',sprint:['sprint','tactical'].includes(s?.mode),slide:s?.mode==='slide',dodge:s?.mode==='dodge',ai_state:s?.ai_state||'',anim_hint:s?.anim_hint||''});
// The fields that drive the legs. They ride the same interpolation delay as
// position, or a remote body turns, strafes and changes stance a tenth of a
// second before it moves and the feet visibly trail. crouch/sprint/slide/dodge
// are pure functions of mode, move is derived from velocity plus the delayed
// yaw and vertical velocity comes from the delayed flight, so these four carry
// everything LEG_FIELDS carries in client/scripts/actor.gd.
export const LEG_FIELDS=['mode','ledge','traversal','velocity'];
export const legMovement=m=>m?Object.fromEntries(LEG_FIELDS.filter(k=>m[k]!==undefined).map(k=>[k,m[k]])):null;
export function blendLegMovement(first,second,t){
  if(!first)return second||null;if(!second)return first;
  const result={...first};
  for(const field of ['mode','ledge','traversal'])if(field in second)result[field]=(t>=.5||!(field in first))?second[field]:first[field];
  if('velocity' in second){
    const a=first.velocity||{x:0,z:0},b=second.velocity;
    result.velocity={x:a.x+(b.x-a.x)*t,z:a.z+(b.z-a.z)*t};
  }
  return result;
}
