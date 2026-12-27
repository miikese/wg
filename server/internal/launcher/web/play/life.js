import * as THREE from './vendor/three.module.js';

// Cosmetic ambient life: birds circling above and slow traffic on authored
// roads. Purely visual — nothing here moves the authoritative world, and the
// server never sees it, matching the existing cosmetic city system.
export class Life {
  constructor(zone) {
    this.root = new THREE.Group(); this.root.name = 'life';
    this.roads = zone.roads || [];
    this.bounds = zone.bounds;
    const cx = (this.bounds.min.x + this.bounds.max.x) / 2;
    const cz = (this.bounds.min.z + this.bounds.max.z) / 2;
    this.center = { x: cx, z: cz };
    this.birds = [];
    this.cars = [];
    this.time = 0;
    const birdGeo = new THREE.ConeGeometry(.28, .18, 4);
    birdGeo.rotateX(Math.PI / 2);
    const birdMat = new THREE.MeshLambertMaterial({ color: '#20262e' });
    for (let i = 0; i < 5; i++) {
      const mesh = new THREE.Mesh(birdGeo, birdMat);
      mesh.name = 'bird';
      // Deterministic placement from index (no Math.random at module load).
      const angle = i * 2.399963229728653;
      const radius = 12 + (i % 3) * 5;
      this.birds.push({
        mesh,
        phase: angle,
        radius,
        speed: .14 + (i % 4) * .03,
        height: 14 + (i % 3) * 4,
        flap: 0
      });
      this.root.add(mesh);
    }
    // One slow car per road lane, moving along the road's long axis.
    let carIndex = 0;
    for (const road of this.roads || []) {
      const vertical = road.size.z > road.size.x;
      const length = (vertical ? road.size.z : road.size.x);
      for (const lane of [-1, 1]) {
        const car = this._car(carIndex);
        carIndex += 1;
        car.vertical = vertical;
        car.lane = lane;
        car.axis = vertical ? 'z' : 'x';
        car.half = length / 2;
        car.reach = length / 2 + 4;
        car.speed = (.9 + (carIndex % 3) * .25) * .35;
        car.offset = (carIndex % 4) * 2.4;
        this.cars.push(car);
        this.root.add(car.mesh);
      }
    }
  }
  _car(index) {
    const group = new THREE.Group();
    const body = new THREE.Mesh(
      new THREE.BoxGeometry(1.1, .5, 2.1),
      new THREE.MeshLambertMaterial({ color: ['#5f86b3', '#a05f5f', '#647d54', '#9b8b57'][index % 4] })
    );
    body.position.y = .55;
    const cabin = new THREE.Mesh(
      new THREE.BoxGeometry(1.0, .42, 1.05),
      new THREE.MeshLambertMaterial({ color: '#33404d' })
    );
    cabin.position.set(0, .9, -.15);
    for (const side of [-1, 1]) {
      const wheel = new THREE.Mesh(
        new THREE.CylinderGeometry(.32, .32, .18, 8),
        new THREE.MeshLambertMaterial({ color: '#14181c' })
      );
      wheel.rotation.z = Math.PI / 2;
      for (const ax of [-.55, .55]) {
        const w = wheel.clone();
        w.position.set(ax * 1.0, .22, side * .74);
        group.add(w);
      }
    }
    group.add(body, cabin);
    return { mesh: group };
  }
  update(dt, now) {
    this.time += dt;
    // Birds: circle around the zone centre, bobbing and flapping.
    for (const bird of this.birds) {
      bird.phase += bird.speed * dt;
      bird.flap += dt * 6;
      const x = this.center.x + Math.cos(bird.phase) * bird.radius;
      const z = this.center.z + Math.sin(bird.phase) * bird.radius;
      const bob = Math.sin(now * .002 + bird.phase) * 1.2;
      bird.mesh.position.set(x, bird.height + bob, z);
      bird.mesh.rotation.y = -bird.phase - Math.PI / 2;
      bird.mesh.rotation.z = Math.sin(bird.flap) * .5;
      bird.mesh.scale.y = 1 + Math.max(0, Math.sin(bird.flap)) * .4;
    }
    // Cars: drive along the road axis, wrapping at the ends.
    for (const car of this.cars) {
      car.offset += car.speed * dt;
      let p = car.offset % (car.reach * 2);
      if (p > car.reach) p = car.reach * 2 - p;
      const along = car.half - (p / car.reach) * car.half * 2;
      const side = car.lane * 1.7;
      if (car.vertical) {
        car.mesh.position.set(this.center.x + side, 0, this.center.z + along);
        car.mesh.rotation.y = Math.PI; // face travel direction on the z axis
      } else {
        car.mesh.position.set(this.center.x + along, 0, this.center.z + side);
        car.mesh.rotation.y = 0;
      }
    }
  }
  dispose() {
    for (const bird of this.birds) bird.mesh.geometry.dispose();
    this.birds.forEach(b => b.mesh.material.dispose());
    this.root.traverse(o => { if (o.isMesh) { o.geometry?.dispose(); } });
    this.root.removeFromParent();
  }
}
