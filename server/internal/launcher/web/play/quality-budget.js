// Adjust only the 3D resolution; HUD text and gameplay input stay independent.
export class LowQualityBudget {
  constructor(minimum=.7) {this.reset(0,minimum);}
  reset(now=0,minimum=this.minimum) {this.minimum=minimum;this.ratio=1;this.checkedAt=now;this.stableSince=now;}
  pause(now) {this.checkedAt=now;this.stableSince=now;}
  sample(fps,now,target=30) {
    if(!Number.isFinite(fps)||fps<0||!Number.isFinite(now)||now-this.checkedAt<2000)return this.ratio;
    this.checkedAt=now;
    if(fps<target*.95){this.ratio=Math.max(this.minimum,this.ratio-(fps<target*.75?.2:.1));this.stableSince=now;}
    else if(fps>=target*(29.5/30)&&now-this.stableSince>=10000){this.ratio=Math.min(1,this.ratio+.05);this.stableSince=now;}
    else if(fps<target*(29.5/30))this.stableSince=now;
    return this.ratio;
  }
}

// Preserve the frame-cap phase through RAF jitter; never catch up in a burst.
export class FrameCadence {
  constructor(){this.reset();}
  reset(){this.next=0;this.cap=0;}
  ready(now,cap){
    if(cap!==this.cap){this.cap=cap;this.next=now;}
    if(now+.5<this.next)return false;
    const period=1000/cap;this.next+=period;
    if(this.next<=now+.5)this.next+=(Math.floor((now+.5-this.next)/period)+1)*period;
    return true;
  }
}

// Compile newly loaded textured actors/weapons before their first visible draw.
export function warmAsset(renderer,object,camera,scene){
  // Temporary material copies survive outfit changes/logout during compilation.
  const proxy=object.clone(true),materials=new Set(),textures=new Set();
  proxy.traverse(node=>{if(!node.material)return;const copy=source=>{const material=source.clone();materials.add(material);for(const value of Object.values(material))if(value?.isTexture)textures.add(value);return material;};node.material=Array.isArray(node.material)?node.material.map(copy):copy(node.material);});
  const visible=object.visible;object.visible=false;object.userData.shadersReady=false;
  let pending;
  const compile=()=>renderer.assetWarmupsClosing?false:renderer.compileAsync(proxy,camera,scene);
  try{pending=textures.size&&renderer.initTexture?(async()=>{
    for(const texture of textures){if(renderer.assetWarmupsClosing)return false;renderer.initTexture(texture);await new Promise(resolve=>setTimeout(resolve,0));}
    return compile();
  })():compile();}catch{pending=Promise.reject();}
  renderer.assetWarmups??=new Set();
  const job=Promise.resolve(pending).then(result=>result!==false,()=>false).finally(()=>{
    for(const material of materials)material.dispose();renderer.assetWarmups.delete(job);
    object.userData.shadersReady=true;object.visible=visible;
  });
  renderer.assetWarmups.add(job);return job;
}

export function disposeAfterWarmups(renderer){
  renderer.assetWarmupsClosing=true;
  if(!renderer.assetWarmups?.size){renderer.dispose();return Promise.resolve();}
  return Promise.allSettled([...renderer.assetWarmups]).then(()=>renderer.dispose());
}
