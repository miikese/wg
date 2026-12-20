import * as THREE from './vendor/three.module.js';
// Local gun presentation spawned only from server-accepted shots: a muzzle
// flash pinned to the baked muzzle_socket, a decaying muzzle light, smoke and
// tumbling shell casings from ejection_port. Pooled and bounded for mobile;
// nothing here feeds back into simulation.
export class GunEffects {
  constructor(scene,camera) {
    this.camera=camera;
    this.root=new THREE.Group();this.root.name='gun_effects';scene.add(this.root);
    this.flashes=[];this.lights=[];this.puffs=[];this.casings=[];this.materials=[];
    this.flashGeo=new THREE.PlaneGeometry(.3,.3);
    for(let i=0;i<8;i++){
      const material=new THREE.MeshBasicMaterial({color:'#ffd9a0',transparent:true,opacity:1,blending:THREE.AdditiveBlending,depthWrite:false,side:THREE.DoubleSide});
      this.materials.push(material);
      const mesh=new THREE.Mesh(this.flashGeo,material);mesh.visible=false;this.root.add(mesh);
      this.flashes.push({mesh,until:0,spin:(Math.random()-.5)*10});
    }
    for(let i=0;i<3;i++){const light=new THREE.PointLight('#ffcf94',0,7,2);light.visible=false;this.root.add(light);this.lights.push({light,until:0});}
    this.puffGeo=new THREE.SphereGeometry(.035,6,4);
    for(let i=0;i<20;i++){
      const material=new THREE.MeshBasicMaterial({color:'#9aa4a3',transparent:true,opacity:.32,depthWrite:false});
      this.materials.push(material);
      const mesh=new THREE.Mesh(this.puffGeo,material);mesh.visible=false;this.root.add(mesh);
      this.puffs.push({mesh,until:0,life:700,velocity:new THREE.Vector3()});
    }
    this.casingGeo=new THREE.BoxGeometry(.01,.01,.024);
    this.casingMat=new THREE.MeshStandardMaterial({color:'#c69a52',metalness:.85,roughness:.35});
    for(let i=0;i<16;i++){const mesh=new THREE.Mesh(this.casingGeo,this.casingMat);mesh.visible=false;this.root.add(mesh);this.casings.push({mesh,until:0,velocity:new THREE.Vector3(),spin:new THREE.Vector3()});}
    this.resources=[this.flashGeo,this.puffGeo,this.casingGeo,this.casingMat,...this.materials];
  }
  muzzle(position,direction,now) {
    const flash=this.flashes.find(f=>f.until<=now)||this.flashes[0];
    flash.mesh.position.copy(position);flash.mesh.scale.setScalar(.8+Math.random()*.5);
    flash.mesh.material.opacity=1;flash.mesh.rotation.z=Math.random()*Math.PI;flash.mesh.visible=true;flash.until=now+50;
    const slot=this.lights.find(l=>l.light.intensity<=0)||this.lights[0];
    slot.light.position.copy(position);slot.light.intensity=6;slot.light.visible=true;slot.until=now+70;
    for(let i=0;i<3;i++){
      const puff=this.puffs.find(p=>p.until<=now);if(!puff)break;
      puff.mesh.position.copy(position);puff.mesh.scale.setScalar(.7+Math.random()*.6);
      puff.mesh.material.opacity=.32;puff.mesh.visible=true;
      puff.velocity.copy(direction).multiplyScalar(.9+Math.random()*.7);
      puff.velocity.x+=(Math.random()-.5)*.5;puff.velocity.y+=.3+Math.random()*.4;puff.velocity.z+=(Math.random()-.5)*.5;
      puff.life=700;puff.until=now+puff.life;
    }
  }
  casing(position,now) {
    const shell=this.casings.find(c=>c.until<=now)||this.casings[0],matrix=this.camera.matrixWorld;
    const right=new THREE.Vector3(1,0,0).transformDirection(matrix),back=new THREE.Vector3(0,0,1).transformDirection(matrix);
    shell.mesh.position.copy(position);shell.mesh.scale.setScalar(1);shell.mesh.visible=true;
    shell.velocity.copy(right).multiplyScalar(1.3+Math.random()*.9);
    shell.velocity.y=1.5+Math.random()*.9;
    shell.velocity.addScaledVector(back,.3+Math.random()*.3);
    shell.spin.set((Math.random()-.5)*18,(Math.random()-.5)*18,(Math.random()-.5)*18);
    shell.until=now+2200;
  }
  update(now,dt) {
    for(const f of this.flashes){
      f.mesh.visible=f.until>now;
      if(!f.mesh.visible)continue;
      f.mesh.material.opacity=Math.max(0,(f.until-now)/50);
      f.mesh.quaternion.copy(this.camera.quaternion);
      f.mesh.rotation.z+=f.spin*dt;
    }
    for(const l of this.lights){
      const remaining=Math.max(0,(l.until-now)/70);
      l.light.intensity=6*remaining;
      l.light.visible=remaining>.05;
    }
    for(const p of this.puffs){
      p.mesh.visible=p.until>now;
      if(!p.mesh.visible)continue;
      p.velocity.y+=.5*dt;
      p.mesh.position.addScaledVector(p.velocity,dt);
      p.mesh.material.opacity=.32*Math.max(0,(p.until-now)/p.life);
      p.mesh.scale.multiplyScalar(1+dt*.9);
    }
    for(const c of this.casings){
      c.mesh.visible=c.until>now;
      if(!c.mesh.visible)continue;
      c.velocity.y-=9.8*dt;
      c.mesh.position.addScaledVector(c.velocity,dt);
      if(c.mesh.position.y<.01){
        c.mesh.position.y=.01;
        c.velocity.y=Math.abs(c.velocity.y)>.5?-c.velocity.y*.3:0;
        c.velocity.x*=.75;c.velocity.z*=.75;
      }
      c.mesh.rotation.x+=c.spin.x*dt;c.mesh.rotation.y+=c.spin.y*dt;c.mesh.rotation.z+=c.spin.z*dt;
      if(c.until-now<300)c.mesh.scale.setScalar(Math.max(.05,(c.until-now)/300));
    }
  }
  dispose(){this.root.removeFromParent();for(const r of this.resources)r.dispose();}
}
