import * as THREE from './vendor/three.module.js';
const vector=p=>new THREE.Vector3(p.x,p.y,p.z);
// Bounded effects exist only for accepted server shots and authoritative impacts.
export class BallisticEffects {
 constructor(scene) {
  this.root=new THREE.Group();this.root.name='authoritative_ballistic_effects';scene.add(this.root);this.particles=[];this.decals=[];
  this.geo=new THREE.BoxGeometry(.025,.015,.055);this.hole=new THREE.CircleGeometry(.028,10);
  this.paint=new THREE.MeshStandardMaterial({color:'#b5cdd2',metalness:.3,roughness:.3});this.ink=new THREE.MeshBasicMaterial({color:'#182021',side:THREE.DoubleSide,polygonOffset:true,polygonOffsetFactor:-2,depthWrite:false});
  for(let i=0;i<64;i++){const mesh=new THREE.Mesh(this.geo,this.paint);mesh.visible=false;this.root.add(mesh);this.particles.push({mesh,until:0,velocity:new THREE.Vector3()});}
  for(let i=0;i<96;i++){const mesh=new THREE.Mesh(this.hole,this.ink);mesh.visible=false;this.root.add(mesh);this.decals.push({mesh,until:0});}
 }
 emit(position,now,glass=false) {
  for(let i=0;i<(glass?16:4);i++){const p=this.particles.find(p=>p.until<=now);if(!p)break;p.mesh.position.copy(position);p.mesh.scale.setScalar(glass?2:1);p.mesh.visible=true;p.velocity.set(Math.sin(i*2.4)*1.4,1+(i%4)*.3,Math.cos(i*2.4)*1.4);p.until=now+(glass?1300:700);}
 }
 shot(event,now=performance.now()) {
  this.emit(vector(event.origin),now);
  for(const impact of event.impacts||[]) {
   const position=vector(impact.position),normal=vector(impact.normal).normalize();this.emit(position,now,impact.material==='glass'&&event.surfaces?.some(s=>s.id===impact.id&&s.broken));
   if(impact.material==='glass'||impact.victim)continue;
   const decal=this.decals.find(d=>d.until<=now)||this.decals.reduce((a,b)=>a.until<b.until?a:b);decal.mesh.position.copy(position).addScaledVector(normal,.003);decal.mesh.quaternion.setFromUnitVectors(new THREE.Vector3(0,0,1),normal);decal.mesh.visible=true;decal.until=now+60000;
  }
 }
 update(now,dt) {
  for(const p of this.particles){p.mesh.visible=p.until>now;if(!p.mesh.visible)continue;p.velocity.y-=9.8*dt;p.mesh.position.addScaledVector(p.velocity,dt);p.mesh.rotation.x+=dt*5;p.mesh.rotation.z+=dt*3;}
  for(const d of this.decals)d.mesh.visible=d.until>now;
 }
 dispose(){this.root.removeFromParent();for(const r of [this.geo,this.hole,this.paint,this.ink])r.dispose();}
}
