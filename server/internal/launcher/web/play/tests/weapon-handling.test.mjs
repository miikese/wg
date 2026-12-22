import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import * as THREE from '../vendor/three.module.js';
import {WeaponView} from '../weapon-view.js';
import {
  WEAPON_HANDLING_DEFAULTS,
  recoilRecoveryRate,
  spreadFor,
  switchLower,
  viewmodelRecoil,
  weaponHandling,
} from '../weapon-handling.js';

const world = JSON.parse(
  await readFile(new URL('../../../../../../content/world.json', import.meta.url)),
);
const weapons = world.zones[0].training.weapons;

test('missing or invalid handling fields fall back to bounded defaults', () => {
  assert.deepEqual(weaponHandling(), {...WEAPON_HANDLING_DEFAULTS});
  const invalid = weaponHandling({
    spread: -1,
    move_spread: 'bad',
    air_spread: 9,
    aim_spread_multiplier: 4,
    switch_ms: 10,
    recoil_recovery_ms: 5000,
    recoil: -2,
  });
  assert.deepEqual(invalid, {...WEAPON_HANDLING_DEFAULTS});
});

test('all thirteen weapons author explicit per-class handling profiles', () => {
  assert.equal(weapons.length, 13);
  const classes = new Map();
  for (const weapon of weapons) {
    for (const key of [
      'spread',
      'move_spread',
      'air_spread',
      'aim_spread_multiplier',
      'switch_ms',
      'recoil_recovery_ms',
    ]) {
      assert.ok(Number.isFinite(weapon[key]) && weapon[key] > 0, `${weapon.id} ${key}`);
    }
    const profile = weaponHandling(weapon);
    assert.equal(profile.switchMS, weapon.switch_ms);
    assert.equal(profile.recoilRecoveryMS, weapon.recoil_recovery_ms);
    const signature = JSON.stringify([
      profile.spread,
      profile.moveSpread,
      profile.airSpread,
      profile.aimSpreadMultiplier,
      profile.switchMS,
      profile.recoilRecoveryMS,
    ]);
    if (!classes.has(weapon.class)) classes.set(weapon.class, new Set());
    classes.get(weapon.class).add(signature);
  }
  assert.equal(classes.size, 7);
  for (const [kind, signatures] of classes) {
    assert.ok(signatures.size >= 1, kind);
  }
  const representative = Object.fromEntries(
    [...classes].map(([kind, signatures]) => [kind, [...signatures][0]]),
  );
  assert.equal(new Set(Object.values(representative)).size, 7);
  const sniper = weapons.find((w) => w.class === 'sniper');
  const smg = weapons.find((w) => w.class === 'smg');
  assert.ok(weaponHandling(sniper).switchMS > weaponHandling(smg).switchMS);
  assert.ok(
    weaponHandling(sniper).aimSpreadMultiplier < weaponHandling(smg).aimSpreadMultiplier,
  );
});

test('spread, switch dip and recoil curves are deterministic and class-responsive', () => {
  const rifle = weapons.find((w) => w.id === 'ar4');
  const profile = weaponHandling(rifle);
  const moving = profile.spread + profile.moveSpread;
  assert.ok(Math.abs(spreadFor(rifle, 1, false, false) - moving) < 1e-12);
  assert.ok(
    Math.abs(spreadFor(rifle, 1, true, false) - moving * profile.aimSpreadMultiplier) < 1e-12,
  );
  assert.ok(
    Math.abs(spreadFor(rifle, 1, false, true) - (moving + profile.airSpread)) < 1e-12,
  );
  assert.equal(spreadFor(rifle, 2, false, false), spreadFor(rifle, 1, false, false));

  assert.equal(switchLower(0, profile.switchMS), 0);
  assert.equal(switchLower(-10, profile.switchMS), 0);
  assert.ok(Math.abs(switchLower(profile.switchMS / 2, profile.switchMS) - 0.18) < 1e-9);
  assert.equal(switchLower(profile.switchMS * 2, profile.switchMS), 0);
  assert.ok(switchLower(100, 300) > 0);

  const sniper = weapons.find((w) => w.class === 'sniper');
  assert.ok(recoilRecoveryRate(weapons.find((w) => w.class === 'smg')) > recoilRecoveryRate(sniper));
  assert.ok(viewmodelRecoil(sniper, 0) > viewmodelRecoil(weapons.find((w) => w.id === 'sm9'), 0));
  assert.ok(viewmodelRecoil(sniper, weaponHandling(sniper).recoilRecoveryMS) === 0);
});

test('browser viewmodel uses data-driven switch dip and recoil recovery', async () => {
  const hub = JSON.parse(
    await readFile(new URL('../../../../../../content/client_hub.json', import.meta.url)),
  );
  const renderer = {
    model: {
      content: {world, hub: {...hub, weapon_models: {}}},
      entities: new Map(),
      selfID: 'self',
    },
    root: new THREE.Group(),
    camera: new THREE.PerspectiveCamera(),
    avatars: new Map(),
    topDown: false,
    webgl: null,
  };
  const view = new WeaponView(renderer, hub.weapon_profiles);
  const ar4 = weapons.find((w) => w.id === 'ar4');
  const profile = weaponHandling(ar4);
  view.update('rifle', true, false, 1000, 1000, {weapon: 'ar4'}, 1000 + profile.switchMS / 2);
  view.refresh();
  assert.ok(Math.abs(view.active.position.y - (-0.25 - 0.18)) < 1e-9, 'switch dip lowered');
  assert.ok(Math.abs(view.active.rotation.x - 0.18 * 0.9) < 1e-9, 'switch dip rotated');
  assert.ok(
    Math.abs(view.active.position.z - (-0.48 + viewmodelRecoil(ar4, 0))) < 1e-9,
    'authored recoil amplitude',
  );
  view.update('rifle', true, false, 1000, 1000, {weapon: 'ar4'}, 1000);
  view.refresh();
  assert.equal(view.active.position.y, -0.25, 'ready weapon restored');
  assert.equal(view.active.rotation.x, 0, 'ready rotation restored');
  view.update(
    'rifle',
    true,
    false,
    1000 + profile.recoilRecoveryMS,
    1000,
    {weapon: 'ar4'},
    1000 + profile.recoilRecoveryMS,
  );
  view.refresh();
  assert.equal(view.active.position.z, -0.48, 'recoil recovered after authored window');
  view.dispose();
});
