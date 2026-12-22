import * as THREE from './vendor/three.module.js';
import {solveFeet,bone} from './weapon-pose.js';

// A plant target beyond the leg's reach cannot be reached by the solver and
// would only stretch the leg until the plant snaps; drop it instead.
function withinReach(rig,object,names,target) {
  const upper=bone(object,names[0]),lower=bone(object,names[1]),foot=bone(object,names[2]),ankle=foot?.parent;
  if(!upper||!lower||!foot||!ankle)return true;
  const a=upper.getWorldPosition(new THREE.Vector3()),b=lower.getWorldPosition(new THREE.Vector3());
  const c=ankle.getWorldPosition(new THREE.Vector3()),f=foot.getWorldPosition(new THREE.Vector3());
  const adjusted=target.clone().sub(f.sub(c)),reach=a.distanceTo(b)+b.distanceTo(c);
  return a.distanceTo(adjusted)<=reach-.01;
}

// Visual support/planting never supplies a position to the server.
export function plantFeet(rig,config,sampleGround,airborne=false) {
  rig.footPlants??=new Map();
  const state=rig.operatorState||{},object=rig.loaded[0];
  if(!object||!config||!sampleGround||airborne||state.dead||['slide','dodge','hang','climb','vault','mantle'].includes(state.mode)){rig.footPlants.clear();return;}
  // World-locking a moving foot makes it stick through toe-off and then snap
  // forward when the swing threshold releases it. While moving, keep the
  // authored (symmetric) horizontal stride and only correct ground height;
  // stationary feet still lock to one plant.
  const moving=(rig.speed||0)>.3;
  if(moving)rig.footPlants.clear();
  rig.root.updateMatrixWorld(true);const targets={};
  for(const side of ['left','right']) {
    const names=config.legs?.[side];if(!names)continue;
    const foot=bone(object,names[2]);if(!foot)continue;
    const point=foot.getWorldPosition(new THREE.Vector3()),target=point.clone();
    const support=sampleGround(point)+config.sole_height,above=point.y-support;
    if(above>config.lift_height||Math.abs(support-point.y)>config.max_adjust){rig.footPlants.delete(side);continue;}
    // Above the small contact tolerance the foot is swinging: release its
    // plant and leave the authored pose alone instead of pinning it to the
    // ground for the whole stride.
    if(above>config.plant_height){rig.footPlants.delete(side);continue;}
    // Ease the vertical correction to zero as the foot lifts off, so the
    // handoff from support to authored swing has no height pop.
    target.y=above>0?point.y+(support-point.y)*(1-above/Math.max(1e-6,config.plant_height)):support;
    if(moving){target.x=point.x;target.z=point.z;}
    else {
      let plant=rig.footPlants.get(side);if(!plant||point.distanceTo(plant)>config.max_step){plant=target.clone();rig.footPlants.set(side,plant);}
      target.x=plant.x;target.z=plant.z;
    }
    if(!withinReach(rig,object,names,target)){rig.footPlants.delete(side);continue;}
    targets[side]=target;
  }
  solveFeet(rig,targets,config.legs);
}
