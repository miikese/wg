// Poll controls independently of rendering; missed ticks never send a burst.
export class InputCadence {
  constructor(period=50){this.period=period;this.next=0;}
  ready(now){
    if(now+.5<this.next)return false;
    this.next+=this.period;
    if(this.next<=now+.5)this.next=now+this.period;
    return true;
  }
}
