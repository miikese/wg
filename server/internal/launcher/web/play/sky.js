import * as THREE from './vendor/three.module.js';

export class SkyCycle {
  // opts: {goldenHour:'auto'|'always'|'off', timeOverride:number|null} — the
  // time override is a client-side fraction (0..1) used only for review; it is
  // never sent to the server.
  constructor(thresholds={dawn:.25,day:.2916667,dusk:.75,night:.7916667},opts={}) {
    this.thresholds=thresholds;this.root=new THREE.Group();this.root.name='clock_sky';
    this.goldenHour=opts.goldenHour||'auto';this.timeOverride=opts.timeOverride!=null?opts.timeOverride:null;
    this.golden=0;this.sunElevation=0;this.hazeColor=new THREE.Color();
    this.uniforms={top:{value:new THREE.Color()},horizon:{value:new THREE.Color()}};
    this.material=new THREE.ShaderMaterial({uniforms:this.uniforms,side:THREE.BackSide,depthWrite:false,vertexShader:'varying vec3 direction;void main(){direction=normalize(position);gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.0);}',fragmentShader:'uniform vec3 top;uniform vec3 horizon;varying vec3 direction;void main(){float h=smoothstep(-.08,.85,normalize(direction).y);gl_FragColor=vec4(mix(horizon,top,h),1.0);}'});
    this.geometry=new THREE.SphereGeometry(115,16,8);this.dome=new THREE.Mesh(this.geometry,this.material);this.dome.renderOrder=-100;this.dome.frustumCulled=false;this.root.add(this.dome);
    this.orbGeometry=new THREE.SphereGeometry(1,8,6);this.sunMaterial=new THREE.MeshBasicMaterial({color:'#fff1ac'});this.moonMaterial=new THREE.MeshBasicMaterial({color:'#d8e5ff'});this.sun=new THREE.Mesh(this.orbGeometry,this.sunMaterial);this.sun.scale.setScalar(2.4);this.moon=new THREE.Mesh(this.orbGeometry,this.moonMaterial);this.moon.scale.setScalar(1.8);this.root.add(this.sun,this.moon);
    // Soft radial glow behind sun/moon so dawn and dusk read as luminous.
    this.glowMaterial=new THREE.SpriteMaterial({color:'#ffe9b8',transparent:true,opacity:.5,depthWrite:false,blending:THREE.AdditiveBlending});this.sunGlow=new THREE.Sprite(this.glowMaterial);this.sunGlow.scale.set(16,16,1);this.sunGlow.renderOrder=-1;this.root.add(this.sunGlow);
    const positions=[];let seed=731;for(let i=0;i<140;i++){seed=(Math.imul(seed,1664525)+1013904223)>>>0;const a=seed/4294967296*Math.PI*2;seed=(Math.imul(seed,1664525)+1013904223)>>>0;const y=.15+seed/4294967296*.8,r=Math.sqrt(1-y*y);positions.push(Math.cos(a)*r*90,y*90,Math.sin(a)*r*90);}this.starGeometry=new THREE.BufferGeometry();this.starGeometry.setAttribute('position',new THREE.Float32BufferAttribute(positions,3));this.starMaterial=new THREE.PointsMaterial({color:'#edf4ff',size:.28,sizeAttenuation:true,transparent:true,depthWrite:false});this.stars=new THREE.Points(this.starGeometry,this.starMaterial);this.root.add(this.stars);this.fogColor=new THREE.Color();
  }
  update(clock,position={x:0,z:0}) {
    // Client-side time override is review-only and never leaves the browser.
    let f=clock.fraction;
    if(this.timeOverride!=null)f=THREE.MathUtils.clamp(this.timeOverride%1,0,1);
    const t=this.thresholds;
    // Golden hour: sun elevation between ~5 deg and ~15 deg above the horizon.
    const angle=(f-.25)*Math.PI*2;
    const elevation=Math.max(0,Math.asin(Math.sin(angle)));
    const sunDeg=elevation*180/Math.PI;
    const goldenBlend=THREE.MathUtils.smoothstep(sunDeg,5,15);
    this.golden=this.goldenHour==='always'?1:this.goldenHour==='off'?0:goldenBlend;
    this.sunElevation=sunDeg;
    const keys=[{at:0,top:'#101b38',horizon:'#263652'},{at:t.dawn,top:'#574878',horizon:'#dc997b'},{at:t.day,top:'#3b7dbc',horizon:'#b8dfe8'},{at:t.dusk,top:'#655488',horizon:'#eca384'},{at:t.night,top:'#101b38',horizon:'#263652'},{at:1,top:'#101b38',horizon:'#263652'}];
    const b=keys.findIndex(k=>k.at>=f),i=Math.max(1,b),a=keys[i-1],next=keys[i],blend=THREE.MathUtils.clamp((f-a.at)/Math.max(.0001,next.at-a.at),0,1);
    this.uniforms.top.value.set(a.top).lerp(new THREE.Color(next.top),blend);this.uniforms.horizon.value.set(a.horizon).lerp(new THREE.Color(next.horizon),blend);this.fogColor.copy(this.uniforms.horizon.value);
    const angle=(f-.25)*Math.PI*2,light=Math.max(0,Math.sin(angle));this.root.position.set(position.x,0,position.z);
    this.sun.position.set(Math.cos(angle)*75,Math.sin(angle)*75,-20);this.moon.position.set(-Math.cos(angle)*75,-Math.sin(angle)*75,20);this.sun.visible=this.sun.position.y>0;this.moon.visible=this.moon.position.y>0;
    // Hide the glow with the body it follows; modulate by daylight so it brightens at dawn/dusk and dims at noon.
    this.sunGlow.visible=this.sun.visible;this.sunGlow.position.copy(this.sun.position);
    this.glowMaterial.color.set(this.sun.visible?'#fff0c0':this.moon.visible?'#e2ecff':'#000000');
    this.glowMaterial.opacity=.12+.5*(1-Math.min(1,light*2));
    this.stars.visible=clock.phase==='night';this.starMaterial.opacity=.35+(1-light)*.65;
    this.root.userData.daylight=light;this.root.userData.phase=clock.phase;this.root.userData.golden=this.golden;
    // Warming haze: lerp from the current horizon toward a warm peach as the
    // sun drops into the golden window; the renderer feeds this to fog + shafts.
    this.hazeColor.copy(this.fogColor).lerp(new THREE.Color('#e8b27f'),this.golden);
    this.root.userData.hazeColor=this.hazeColor.clone();
    return {daylight:light,fog:this.fogColor,ambient:.7+light*1.7,directional:.15+light*2.4,golden:this.golden,sunElevation:this.sunElevation,haze:this.hazeColor.clone()};
  }
  dispose(){this.root.removeFromParent();for(const g of [this.geometry,this.orbGeometry,this.starGeometry])g.dispose();for(const m of [this.material,this.sunMaterial,this.moonMaterial,this.starMaterial,this.glowMaterial])m.dispose();}
}
