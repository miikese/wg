import * as THREE from './vendor/three.module.js';

const v=a=>new THREE.Vector3(...a);
const bone=(object,name)=>object.getObjectByName((name||'').replace(/[.:]/g,''));
export function gripPoints(rig) {
  const object=rig.loaded[0],names=rig.library.profile.grip_bones||{right:'hand_right',left:'hand_left'};
  if(!object)return null;rig.root.updateMatrixWorld(true);
  const right=bone(object,names.right),left=bone(object,names.left);
  if(!right||!left)return null;
  return {right:rig.root.worldToLocal(right.getWorldPosition(new THREE.Vector3())),left:rig.root.worldToLocal(left.getWorldPosition(new THREE.Vector3()))};
}
// Fit authored receiver grip points to animated palms in character-space units.
export function weaponSocket(rig,grips,kind) {
  const points=gripPoints(rig);if(!points)return null;
  const right=v(grips.right),left=v(grips.left),local=left.clone().sub(right),target=points.left.clone().sub(points.right);
  const frame=direction=>new THREE.Matrix4().lookAt(new THREE.Vector3(),direction,new THREE.Vector3(0,1,0));
  const quaternion=new THREE.Quaternion().setFromRotationMatrix(frame(target).multiply(frame(local).invert()));
  const scale=kind==='pistol'?1:THREE.MathUtils.clamp(target.length()/local.length(),.75,1.3);
  if(kind==='pistol')quaternion.identity();
  const position=points.right.clone().sub(right.multiplyScalar(scale).applyQuaternion(quaternion));
  return {position,quaternion,scale};
}
function rotateWorld(object,delta) {
  const world=object.getWorldQuaternion(new THREE.Quaternion()).premultiply(delta);
  const parent=object.parent.getWorldQuaternion(new THREE.Quaternion()).invert();object.quaternion.copy(parent.multiply(world));object.updateWorldMatrix(false,true);
}
// Two-bone support-arm solve keeps the compact pistol's support hand on its grip.
export function solvePistol(rig,grips) {
  const object=rig.loaded[0],mapping=rig.library.profile.bones||{},palms=gripPoints(rig);
  if(!object||!mapping.arm_left||!palms)return;
  const center=palms.right.clone();center.x=0;
  for(const side of ['right','left']) {
    const upper=bone(object,mapping['arm_'+side]),lower=bone(object,mapping['forearm_'+side]),hand=bone(object,mapping['hand_'+side]),finger=bone(object,rig.library.profile.grip_bones?.[side]);
    if(!upper||!lower||!hand||!finger)continue;
    const target=rig.root.localToWorld(center.clone().add(side==='left'?v(grips.left).sub(v(grips.right)):new THREE.Vector3()));
    const A=upper.getWorldPosition(new THREE.Vector3()),B=lower.getWorldPosition(new THREE.Vector3()),C=hand.getWorldPosition(new THREE.Vector3()),F=finger.getWorldPosition(new THREE.Vector3());
    const wristRotation=hand.getWorldQuaternion(new THREE.Quaternion());target.sub(F.sub(C));
    const l1=A.distanceTo(B),l2=B.distanceTo(C),direction=target.clone().sub(A),distance=THREE.MathUtils.clamp(direction.length(),Math.abs(l1-l2)+.001,l1+l2-.001);direction.normalize();
    let bend=B.clone().sub(A);bend.addScaledVector(direction,-bend.dot(direction));if(bend.lengthSq()<1e-8)bend.set(side==='left'?-1:1,0,0);bend.normalize();
    const cosine=THREE.MathUtils.clamp((l1*l1+distance*distance-l2*l2)/(2*l1*distance),-1,1),elbow=A.clone().addScaledVector(direction,l1*cosine).addScaledVector(bend,l1*Math.sqrt(1-cosine*cosine));
    rotateWorld(upper,new THREE.Quaternion().setFromUnitVectors(B.sub(A).normalize(),elbow.sub(A).normalize()));
    const nextB=lower.getWorldPosition(new THREE.Vector3()),nextC=hand.getWorldPosition(new THREE.Vector3());
    rotateWorld(lower,new THREE.Quaternion().setFromUnitVectors(nextC.sub(nextB).normalize(),target.sub(nextB).normalize()));
    hand.quaternion.copy(hand.parent.getWorldQuaternion(new THREE.Quaternion()).invert().multiply(wristRotation));hand.updateWorldMatrix(false,true);
  }
}
