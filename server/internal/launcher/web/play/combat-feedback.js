// Feedback follows accepted shot sequences and authoritative health only.
export function deathInputError(error,health) {
  return !!health?.dead&&error?.code==='invalid_input'&&error?.message==='invalid movement';
}
export class CombatFeedback {
  constructor() {this.sequence=0;this.hp=null;this.maximum=100;this.trail=100;this.damage=0;this.damageUntil=0;this.hitUntil=0;this.hurtUntil=0;this.text='';this.killed=false;}
  receive(state,now) {
    if(!(state.shots>this.sequence))return false;
    this.sequence=state.shots;
    if(!(state.damage>0)||!state.hit)return false;
    this.hitUntil=now+900;this.killed=state.kills>(this.kills||0);this.kills=state.kills||0;
    this.text=`${state.damage} ${this.killed?'ELIMINATED':(state.hit_zone||'HIT').toUpperCase()}`;
    return true;
  }
  health(health,now) {
    if(!health?.active){this.hp=null;this.trail=100;this.damage=0;this.damageUntil=0;this.hurtUntil=0;return;}
    this.maximum=Math.max(1,health.maximum||100);
    const hp=Math.max(0,Math.min(this.maximum,health.hp));
    if(this.hp!==null&&hp<this.hp){
      this.damage=(now<this.damageUntil?this.damage:0)+this.hp-hp;
      this.damageUntil=now+1100;this.hurtUntil=now+450;this.trail=Math.max(this.trail,this.hp);
    } else if(this.hp===null||hp>this.hp){this.trail=hp;this.damage=0;this.damageUntil=0;this.hurtUntil=0;}
    this.hp=hp;
  }
  healthFrame(now,seconds) {
    const hp=this.hp??100;
    if(now>=this.hurtUntil)this.trail=hp+(this.trail-hp)*Math.exp(-Math.max(0,seconds)*7);
    return {hp,maximum:this.hp===null?100:this.maximum,trail:this.trail,damage:now<this.damageUntil?this.damage:0,low:this.hp!==null&&hp/this.maximum<=.3};
  }
}
