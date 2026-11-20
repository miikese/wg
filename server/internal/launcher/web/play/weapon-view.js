import * as THREE from './vendor/three.module.js';

// Original extruded receiver silhouettes, authored alongside the operator content.
export class WeaponView {
  constructor(renderer,profiles) {
    this.renderer=renderer;this.models=new Map();this.resources=[];this.active=null;renderer.root.add(renderer.camera);
    for(const [kind,profile] of Object.entries(profiles)){
      const shape=new THREE.Shape();shape.moveTo(...profile[0]);for(const point of profile.slice(1))shape.lineTo(...point);shape.closePath();
      const geometry=new THREE.ExtrudeGeometry(shape,{depth:.065,bevelEnabled:true,bevelSegments:1,bevelSize:.008,bevelThickness:.008,steps:1});
      const material=new THREE.MeshStandardMaterial({color:'#3e4747',metalness:.72,roughness:.42});this.resources.push(geometry,material);
      const root=new THREE.Group(),receiver=new THREE.Mesh(geometry,material);receiver.rotation.y=Math.PI/2;receiver.position.x=-.035;root.add(receiver);
      if(kind==='sniper'){
        const lensGeo=new THREE.CylinderGeometry(.028,.028,.22,12);lensGeo.rotateZ(Math.PI/2);lensGeo.rotateY(Math.PI/2);const lens=new THREE.Mesh(lensGeo,material);lens.position.set(0,.12,-.5);root.add(lens);this.resources.push(lensGeo);
      }
      this.models.set(kind,root);
    }
  }
  update(kind,first,aiming,now,shotAt) {
    const model=this.models.get(kind)||this.models.get('rifle');
    if(this.active!==model){this.active?.removeFromParent();this.active=model;}
    const rig=this.renderer.avatars.get(this.renderer.model.selfID)?.rig;
    const hand=rig?.loaded?.[0]?.getObjectByName('hand_right');
    if(!first&&!hand){model.removeFromParent();return;}
    const parent=first?this.renderer.camera:hand;if(model.parent!==parent)parent.add(model);
    for(const asset of rig?.loaded||[])asset.traverse(mesh=>{if(mesh.isMesh&&mesh.material?.name==='weapon steel')mesh.visible=false;});
    const recoil=Math.max(0,1-(now-shotAt)/130)*.05;
    if(first){model.position.set(aiming?0:.24,aiming?-.1:-.25,-.48+recoil);model.rotation.set(0,0,0);model.position.y+=Math.sin(now*.004)*.0025;}
    else{model.position.set(0,-.025,-.08);model.rotation.set(0,0,0);}
    model.visible=!this.renderer.topDown;
  }
  dispose(){for(const model of this.models.values())model.removeFromParent();for(const resource of this.resources)resource.dispose();this.models.clear();}
}
