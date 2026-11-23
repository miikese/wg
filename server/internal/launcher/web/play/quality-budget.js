// Adjust only the 3D resolution; HUD text and gameplay input stay independent.
export class LowQualityBudget {
  constructor() {this.reset();}
  reset(now=0) {this.ratio=1;this.checkedAt=now;this.stableSince=now;}
  pause(now) {this.checkedAt=now;this.stableSince=now;}
  sample(fps,now,target=30) {
    if(!Number.isFinite(fps)||fps<0||!Number.isFinite(now)||now-this.checkedAt<2000)return this.ratio;
    this.checkedAt=now;
    if(fps<target*.95){this.ratio=Math.max(.7,this.ratio-.1);this.stableSince=now;}
    else if(fps>=target*(29.5/30)&&now-this.stableSince>=10000){this.ratio=Math.min(1,this.ratio+.05);this.stableSince=now;}
    else if(fps<target*(29.5/30))this.stableSince=now;
    return this.ratio;
  }
}
