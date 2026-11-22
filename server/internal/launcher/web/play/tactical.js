// Prediction only. Go locomotion/tactical.go owns validation and world state.
// Keep the common acceptance vectors in tactical.test.mjs/native tactical_test.gd.
const zero=()=>({x:0,z:0});
const length=v=>Math.hypot(v.x,v.z);
const normalized=v=>{const n=length(v);return n>1?{x:v.x/n,z:v.z/n}:{...v};};
const approach=(v,target,amount)=>{const d={x:target.x-v.x,z:target.z-v.z},n=length(d),t=n>amount?amount/n:1;return {x:v.x+d.x*t,z:v.z+d.z*t};};
export const movementState=config=>({mode:'idle',velocity:zero(),stamina:config?.stamina||0,remaining:0,dodge_cooldown:0,slide_cooldown:0,crouch_held:false,exhausted:false});
export function advanceMovement(state,move,request,speed,config,grounded=true,lease=true,dt=.05){
 if(!config)return {mode:'run',velocity:{x:lease?normalized(move).x*speed:0,z:lease?normalized(move).z*speed:0}};
 const s={...(state?.mode?state:movementState(config)),velocity:{...(state?.velocity||zero())}};
 s.fire_recovery=Math.max(0,(s.fire_recovery||0)-dt);if(request?.fire&&['sprint','tactical'].includes(s.mode))s.fire_recovery=Math.max(s.fire_recovery,config.sprint_to_fire||0);
 s.dodge_cooldown=Math.max(0,s.dodge_cooldown-dt);s.slide_cooldown=Math.max(0,s.slide_cooldown-dt);
 if(!lease){s.velocity=zero();s.remaining=0;s.mode='idle';s.crouch_held=false;s.stamina=Math.min(config.stamina,s.stamina+config.recovery*dt);return s;}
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
   s.mode=intent.stance;let scale=config[intent.stance]??1;
   if(!request){s.mode='run';const n=length(move);if(n>config.run){if(grounded&&!s.exhausted&&s.stamina>0)s.mode='sprint';else scale=config.run/n;}}
   if(['sprint','tactical'].includes(intent.stance)){
    if(s.exhausted||s.stamina<=0||!grounded||intent.aim||intent.fire||s.fire_recovery>0||length(move)<=.1){scale=config.run;s.mode='run';}
   }
   if(intent.aim){scale=Math.min(scale,config.aim);if(!crouch)s.mode='aim';}
   const target={x:move.x*speed*scale,z:move.z*speed*scale};
   if(length(move)<.001)s.mode=crouch?'crouch':'idle';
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
 const stance=actions.held('crouch')?'crouch':actions.held('tactical')?'tactical':actions.held('sprint')?'sprint':actions.held('walk')?'walk':'run';
 return {stance,aim:actions.held('aim'),fire:actions.held('fire'),grab:actions.held('grab'),...(dodge?{dodge}:{})};
}
export const presentation=s=>({ledge:s?.ledge||{},traversal:s?.traversal||{},mode:s?.mode||'idle',crouch:['crouch','slide'].includes(s?.mode),sprint:['sprint','tactical'].includes(s?.mode),slide:s?.mode==='slide',dodge:s?.mode==='dodge'});
