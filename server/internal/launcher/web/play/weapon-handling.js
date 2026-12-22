// Shared data-driven weapon feel. Server content owns handling values; these
// helpers only apply safe presentation fallbacks and deterministic curves.
export const WEAPON_HANDLING_DEFAULTS = Object.freeze({
  spread: 0.001,
  moveSpread: 0.009,
  airSpread: 0.022,
  aimSpreadMultiplier: 0.4,
  switchMS: 300,
  recoilRecoveryMS: 120,
  recoil: 1,
});

function bounded(value, min, max, fallback) {
  const number = Number(value);
  return Number.isFinite(number) && number >= min && number <= max ? number : fallback;
}

export function weaponHandling(weapon = {}) {
  const source = weapon || {};
  return {
    spread: bounded(source.spread, 0, 0.15, WEAPON_HANDLING_DEFAULTS.spread),
    moveSpread: bounded(source.move_spread, 0, 0.15, WEAPON_HANDLING_DEFAULTS.moveSpread),
    airSpread: bounded(source.air_spread, 0, 0.15, WEAPON_HANDLING_DEFAULTS.airSpread),
    aimSpreadMultiplier: bounded(
      source.aim_spread_multiplier,
      0.05,
      1,
      WEAPON_HANDLING_DEFAULTS.aimSpreadMultiplier,
    ),
    switchMS: bounded(source.switch_ms, 100, 1500, WEAPON_HANDLING_DEFAULTS.switchMS),
    recoilRecoveryMS: bounded(
      source.recoil_recovery_ms,
      40,
      1000,
      WEAPON_HANDLING_DEFAULTS.recoilRecoveryMS,
    ),
    recoil: bounded(source.recoil, 0, 10, WEAPON_HANDLING_DEFAULTS.recoil),
  };
}

// Mirrors server combat.Weapon.SpreadFor so client previews/tests agree.
export function spreadFor(weapon, speedFraction = 0, aiming = false, airborne = false) {
  const profile = weaponHandling(weapon);
  const speed = Math.max(0, Math.min(1, Number(speedFraction) || 0));
  let spread = profile.spread + speed * profile.moveSpread;
  if (aiming) spread *= profile.aimSpreadMultiplier;
  if (airborne) spread += profile.airSpread;
  return spread;
}

// Viewmodel dips while the server-enforced switch delay elapses.
export function switchLower(remainingMS, switchMS) {
  const duration = bounded(switchMS, 100, 1500, WEAPON_HANDLING_DEFAULTS.switchMS);
  const remaining = Math.max(0, Number(remainingMS) || 0);
  if (remaining <= 0) return 0;
  const progress = Math.min(1, remaining / duration);
  if (progress >= 1) return 0;
  return Math.sin(Math.PI * progress) * 0.18;
}

export function recoilRecoveryRate(weapon) {
  return 1000 / weaponHandling(weapon).recoilRecoveryMS;
}

export function viewmodelRecoil(weapon, elapsedMS) {
  const profile = weaponHandling(weapon);
  const elapsed = Math.max(0, Number(elapsedMS) || 0);
  const amplitude = Math.min(0.09, 0.03 + profile.recoil * 0.025);
  return Math.max(0, 1 - elapsed / profile.recoilRecoveryMS) * amplitude;
}
