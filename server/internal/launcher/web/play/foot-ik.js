import * as THREE from './vendor/three.module.js';
import {solveFeet} from './weapon-pose.js';

// Visual support/planting never supplies a position to the server.
export function plantFeet(rig,config,sampleGround,airborne=false) {
  rig.footPlants??=new Map();
  const state=rig.operatorState||{},object=rig.loaded[0];
  if(!object||!config||!sampleGround||airborne||state.dead||['slide','dodge','hang','climb','vault','mantle'].includes(state.mode)){rig.footPlants.clear();return;}
  rig.root.updateMatrixWorld(true);const targets={};
  for(const side of ['left','right']) {
    const names=config.legs?.[side];if(!names)continue;
    const foot=object.getObjectByName(names[2].replace(/[.:]/g,''));if(!foot)continue;
    const point=foot.getWorldPosition(new THREE.Vector3()),target=point.clone();target.y=sampleGround(point)+config.sole_height;
    if(point.y>target.y+config.lift_height||Math.abs(target.y-point.y)>config.max_adjust){rig.footPlants.delete(side);continue;}
    if(point.y<=target.y+config.plant_height){let plant=rig.footPlants.get(side);if(!plant||point.distanceTo(plant)>config.max_step){plant=target.clone();rig.footPlants.set(side,plant);}target.x=plant.x;target.z=plant.z;}
    else {rig.footPlants.delete(side);target.y=Math.max(point.y,target.y);}
    targets[side]=target;
  }
  solveFeet(rig,targets,config.legs);
}
