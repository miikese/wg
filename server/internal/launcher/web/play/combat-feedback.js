// Feedback follows accepted shot sequences and authoritative health only.
export class CombatFeedback {
  constructor() {this.sequence=0;this.hp=null;this.hitUntil=0;this.hurtUntil=0;this.text='';this.killed=false;}
  receive(state,now) {
    if(!(state.shots>this.sequence))return false;
    this.sequence=state.shots;
    if(!(state.damage>0)||!state.hit)return false;
    this.hitUntil=now+900;this.killed=state.kills>(this.kills||0);this.kills=state.kills||0;
    this.text=`${state.damage} ${this.killed?'ELIMINATED':(state.hit_zone||'HIT').toUpperCase()}`;
    return true;
  }
  health(health,now) {
    if(!health?.active){this.hp=null;return;}
    if(this.hp!==null&&health.hp<this.hp)this.hurtUntil=now+450;
    this.hp=health.hp;
  }
}
