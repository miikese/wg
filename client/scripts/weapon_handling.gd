extends RefCounted
## Shared data-driven weapon handling helpers; mirrors server combat.Weapon.
const DEFAULTS := {
	"spread": 0.001,
	"move_spread": 0.009,
	"air_spread": 0.022,
	"aim_spread_multiplier": 0.4,
	"switch_ms": 300,
	"recoil_recovery_ms": 120,
	"recoil": 1.0
}


static func _number(value, fallback: float, minimum: float, maximum: float) -> float:
	if typeof(value) not in [TYPE_INT, TYPE_FLOAT]:
		return fallback
	var number := float(value)
	if is_nan(number) or is_inf(number) or number < minimum or number > maximum:
		return fallback
	return number


static func profile(weapon: Dictionary = {}) -> Dictionary:
	return {
		"spread": _number(weapon.get("spread"), DEFAULTS.spread, 0.0, 0.15),
		"move_spread": _number(weapon.get("move_spread"), DEFAULTS.move_spread, 0.0, 0.15),
		"air_spread": _number(weapon.get("air_spread"), DEFAULTS.air_spread, 0.0, 0.15),
		"aim_spread_multiplier":
		_number(
			weapon.get("aim_spread_multiplier"),
			DEFAULTS.aim_spread_multiplier,
			0.05,
			1.0
		),
		"switch_ms": _number(weapon.get("switch_ms"), DEFAULTS.switch_ms, 100.0, 1500.0),
		"recoil_recovery_ms":
		_number(weapon.get("recoil_recovery_ms"), DEFAULTS.recoil_recovery_ms, 40.0, 1000.0),
		"recoil": _number(weapon.get("recoil"), DEFAULTS.recoil, 0.0, 10.0)
	}


static func spread_for(
	weapon: Dictionary, speed_fraction: float, aiming: bool = false, airborne: bool = false
) -> float:
	var handling := profile(weapon)
	var speed := clampf(speed_fraction, 0.0, 1.0)
	var spread := float(handling.spread) + speed * float(handling.move_spread)
	if aiming:
		spread *= float(handling.aim_spread_multiplier)
	if airborne:
		spread += float(handling.air_spread)
	return spread


static func switch_lower(remaining_ms: float, switch_ms: float) -> float:
	var duration := _number(switch_ms, DEFAULTS.switch_ms, 100.0, 1500.0)
	var remaining := maxf(0.0, remaining_ms)
	if remaining <= 0.0:
		return 0.0
	var progress := minf(1.0, remaining / duration)
	if progress >= 1.0:
		return 0.0
	return sin(PI * progress) * 0.18


static func viewmodel_recoil(weapon: Dictionary, elapsed_ms: float) -> float:
	var handling := profile(weapon)
	var elapsed := maxf(0.0, elapsed_ms)
	var amplitude := minf(0.09, 0.03 + float(handling.recoil) * 0.025)
	return maxf(0.0, 1.0 - elapsed / float(handling.recoil_recovery_ms)) * amplitude


static func recoil_recovery_rate(weapon: Dictionary) -> float:
	return 1000.0 / float(profile(weapon).recoil_recovery_ms)
