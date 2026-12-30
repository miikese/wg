import * as THREE from './vendor/three.module.js';

const v=a=>new THREE.Vector3(...a);
export const bone=(object,name)=>{const key=(name||'').replace(/[.:]/g,''),cache=object._missionBoneCache??=new Map();if(!cache.has(key))cache.set(key,object.getObjectByName(key));return cache.get(key);};
// three.js only re-applies an animation track when the interpolated value has
// actually changed, so a held clip (idle, aim, crouch_idle) never restores a
// bone that a solver moved. The stale pose is then measured as if the clip had
// produced it: the reach read for the next solve is the answer the previous
// solve gave, so the knee stops bending for a raised foot and the shin ends up
// the wrong length. Snapshot the bones the solvers read and write on the
// authored side of every mixer.update() instead.
const poseBones=(object,profile,legs)=>{
  const names=profile?.bones||{},list=[],add=b=>{if(b&&!list.includes(b))list.push(b);};
  for(const side of ['left','right']){
    add(bone(object,names['arm_'+side]));add(bone(object,names['forearm_'+side]));
    const hand=bone(object,names['hand_'+side]);add(hand);add(hand?.parent);
    const chain=(legs?.[side]||[]).map(name=>bone(object,name));
    for(const b of chain)add(b);
    add(chain[chain.length-1]?.parent);
  }
  return list;
};
const poseSnapshot=(object,profile,legs)=>{
  if(!object._missionPose){const bones=poseBones(object,profile,legs);object._missionPose={saved:bones.map(b=>({b,p:b.position.clone(),q:b.quaternion.clone()}))};}
  return object._missionPose.saved;
};
/** Put the solver-touched bones back to the pose the clip asked for. */
export function restoreAuthoredPose(object,profile,legs){
  if(!object)return;
  for(const s of poseSnapshot(object,profile,legs)){s.b.position.copy(s.p);s.b.quaternion.copy(s.q);}
}
/** Remember the pose the clip just produced, before any solver touches it. */
export function captureAuthoredPose(object,profile,legs){
  if(!object)return;
  for(const s of poseSnapshot(object,profile,legs)){s.p.copy(s.b.position);s.q.copy(s.b.quaternion);}
}
export function gripPoints(rig) {
  const object=rig.loaded[0],names=rig.library.profile.grip_bones||{right:'hand_right',left:'hand_left'};
  if(!object)return null;rig.root.updateMatrixWorld(true);
  const right=bone(object,names.right),left=bone(object,names.left);
  if(!right||!left)return null;
  return {right:rig.root.worldToLocal(right.getWorldPosition(new THREE.Vector3())),left:rig.root.worldToLocal(left.getWorldPosition(new THREE.Vector3()))};
}
// Fit authored receiver grip points to animated palms in character-space units.
export function weaponSocket(rig,grips,kind) {
  if(rig.library.weaponHolds?.[kind]) {
    const object=rig.loaded[0],head=object&&bone(object,rig.library.profile.bones?.head);if(!head)return null;
    rig.root.updateMatrixWorld(true);const state=rig.operatorState||{};
    // Couple the hold to the clip actually playing so the gun sits where the
    // authored pose expects it (e.g. the low-ready tactical clip), instead of
    // snapping to a mode label. reload/fire/aim keep the aim hold hands.
    const clip=rig.actions?.[0]?.current||'';
    const mode=state.aim||state.fire||state.reload?'aim':clip==='tactical'||state.mode==='tactical'?'tactical':state.sprint?'sprint':(state.mode==='idle'?'idle':'carry'),hold=rig.library.weaponHolds[kind][mode]||rig.library.weaponHolds[kind].carry;
    const position=rig.root.worldToLocal(head.getWorldPosition(new THREE.Vector3())).add(v(hold.offset)),quaternion=new THREE.Quaternion().setFromEuler(new THREE.Euler(hold.pitch+(mode==='aim'?(state.pitch||0):0),0,0));
    return {position,quaternion,scale:1};
  }
  const points=gripPoints(rig);if(!points)return null;
  const right=v(grips.right),left=v(grips.left),local=left.clone().sub(right),target=points.left.clone().sub(points.right);
  const frame=direction=>new THREE.Matrix4().lookAt(new THREE.Vector3(),direction,new THREE.Vector3(0,1,0));
  const quaternion=new THREE.Quaternion().setFromRotationMatrix(frame(target).multiply(frame(local).invert()));
  const scale=kind==='pistol'?1:THREE.MathUtils.clamp(target.length()/local.length(),.75,1.3);
  if(kind==='pistol')quaternion.identity();
  const position=points.right.clone().sub(right.multiplyScalar(scale).applyQuaternion(quaternion));
  return {position,quaternion,scale};
}
// The shipped operator hangs the foot off a separate ankle bone under the
// skeleton root, with the toe as a sibling of the foot, so the end effector is
// not always below the mid-joint bone. Writing the foot alone shears it away
// from its toe while the shin points at an ankle that never moved.
const below=(node,ancestor)=>{for(let p=node.parent;p;p=p.parent)if(p===ancestor)return true;return false;};
function rotateWorld(object,delta) {
  const world=object.getWorldQuaternion(new THREE.Quaternion()).premultiply(delta);
  const parent=object.parent.getWorldQuaternion(new THREE.Quaternion()).invert();object.quaternion.copy(parent.multiply(world));object.updateWorldMatrix(false,true);
}
// Two-bone support-arm solve keeps the compact pistol's support hand on its grip.
export function solveWeapon(rig,grips,kind='pistol') {
 const socket=weaponSocket(rig,grips,kind);if(!socket)return;
 const targets=Object.fromEntries(['right','left'].map(side=>[side,rig.root.localToWorld(v(grips[side]).multiplyScalar(socket.scale).applyQuaternion(socket.quaternion).add(socket.position))]));solveTargets(rig,targets);
}
export const solvePistol=(rig,grips)=>solveWeapon(rig,grips,'pistol');
export function solveLedge(rig,ledge) {solveTargets(rig,Object.fromEntries(['right','left'].map(side=>[side,new THREE.Vector3(ledge[side].x,ledge[side].y,ledge[side].z)])));}
export function solveFeet(rig,targets,legs){const mapping={};for(const side of ['left','right']){mapping['arm_'+side]=legs[side][0];mapping['forearm_'+side]=legs[side][1];mapping['hand_'+side]=legs[side][2];}solveTargets(rig,targets,mapping,{left:legs.left[2],right:legs.right[2]},true);}
function solveTargets(rig,targets,mapping=rig.library.profile.bones||{},gripBones=rig.library.profile.grip_bones||{},alignPositions=false) {
 const object=rig.loaded[0];if(!object||!mapping.arm_left)return;
 rig.root.updateMatrixWorld(true);
 for(const side of ['right','left']){
  const upper=bone(object,mapping['arm_'+side]),lower=bone(object,mapping['forearm_'+side]),hand=bone(object,mapping['hand_'+side]),finger=bone(object,gripBones?.[side]);if(!targets[side]||!upper||!lower||!hand||!finger)continue;
  const target=targets[side].clone(),A=upper.getWorldPosition(new THREE.Vector3()),B=lower.getWorldPosition(new THREE.Vector3()),rotation=hand.getWorldQuaternion(new THREE.Quaternion());
  const end=(below(hand,lower)||!hand.parent)?hand:hand.parent,goal=end===hand?finger:hand;
  const C=end.getWorldPosition(new THREE.Vector3()),F=goal.getWorldPosition(new THREE.Vector3());target.sub(F.sub(C));
  const l1=A.distanceTo(B),l2=B.distanceTo(C),direction=target.clone().sub(A),distance=THREE.MathUtils.clamp(direction.length(),Math.abs(l1-l2)+.001,l1+l2-.001);direction.normalize();
  let bend=B.clone().sub(A);bend.addScaledVector(direction,-bend.dot(direction));if(bend.lengthSq()<1e-8)bend.set(side==='left'?-1:1,0,0);bend.normalize();
  const cosine=THREE.MathUtils.clamp((l1*l1+distance*distance-l2*l2)/(2*l1*distance),-1,1),elbow=A.clone().addScaledVector(direction,l1*cosine).addScaledVector(bend,l1*Math.sqrt(1-cosine*cosine));
  rotateWorld(upper,new THREE.Quaternion().setFromUnitVectors(B.sub(A).normalize(),elbow.clone().sub(A).normalize()));if(alignPositions){lower.position.copy(lower.parent.worldToLocal(elbow.clone()));lower.updateWorldMatrix(false,true);}const nextB=lower.getWorldPosition(new THREE.Vector3()),nextC=end.getWorldPosition(new THREE.Vector3());rotateWorld(lower,new THREE.Quaternion().setFromUnitVectors(nextC.sub(nextB).normalize(),target.clone().sub(nextB).normalize()));if(end===hand){hand.quaternion.copy(hand.parent.getWorldQuaternion(new THREE.Quaternion()).invert().multiply(rotation));if(alignPositions)hand.position.copy(hand.parent.worldToLocal(target.clone()));hand.updateWorldMatrix(false,true);}else{if(alignPositions)end.position.copy(end.parent.worldToLocal(target.clone()));end.updateWorldMatrix(false,true);}
 }
}
