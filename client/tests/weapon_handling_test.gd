extends SceneTree
## Weapon handling profiles are data-driven per class and bounded safely.
const Handling = preload("res://scripts/weapon_handling.gd")
const ShooterRange = preload("res://scripts/shooter_range.gd")


func _initialize() -> void:
	var defaults := Handling.profile({})
	assert(absf(float(defaults.switch_ms) - 300.0) < 0.0001, "default switch")
	assert(absf(float(defaults.aim_spread_multiplier) - 0.4) < 0.0001, "default aim")
	assert(absf(float(defaults.recoil_recovery_ms) - 120.0) < 0.0001, "default recovery")
	var invalid := Handling.profile(
		{
			"spread": -1,
			"move_spread": "bad",
			"air_spread": 9,
			"aim_spread_multiplier": 4,
			"switch_ms": 10,
			"recoil_recovery_ms": 5000,
			"recoil": -2
		}
	)
	assert(absf(float(invalid.spread) - 0.001) < 0.0001, "invalid spread fallback")
	assert(absf(float(invalid.switch_ms) - 300.0) < 0.0001, "invalid switch fallback")
	var custom := {
		"spread": 0.002,
		"move_spread": 0.008,
		"air_spread": 0.02,
		"aim_spread_multiplier": 0.2,
		"switch_ms": 450,
		"recoil_recovery_ms": 175,
		"recoil": 1.8
	}
	assert(absf(Handling.spread_for(custom, 0.5, false, false) - 0.006) < 0.000001)
	assert(absf(Handling.spread_for(custom, 0.5, true, false) - 0.0012) < 0.000001)
	assert(absf(Handling.spread_for(custom, 2.0, false, true) - 0.03) < 0.000001)
	assert(Handling.switch_lower(0.0, 450.0) == 0.0, "switch idle")
	assert(absf(Handling.switch_lower(225.0, 450.0) - 0.18) < 0.00001, "switch dip")
	assert(Handling.switch_lower(900.0, 450.0) == 0.0, "switch ends")
	assert(
		Handling.recoil_recovery_rate(custom)
		> Handling.recoil_recovery_rate({"recoil_recovery_ms": 300})
	)
	assert(Handling.viewmodel_recoil(custom, 0.0) > Handling.viewmodel_recoil({"recoil": 0.4}, 0.0))
	assert(Handling.viewmodel_recoil(custom, 175.0) == 0.0, "recoil expires")

	var world: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/world.json")
	)
	var weapons: Array = world.zones[0].training.weapons
	assert(weapons.size() == 13, "all weapons present")
	var classes := {}
	for weapon in weapons:
		for key in [
			"spread",
			"move_spread",
			"air_spread",
			"aim_spread_multiplier",
			"switch_ms",
			"recoil_recovery_ms"
		]:
			assert(weapon.has(key) and float(weapon[key]) > 0.0, weapon.id + " " + key)
		var profile := Handling.profile(weapon)
		assert(absf(float(profile.switch_ms) - float(weapon.switch_ms)) < 0.0001)
		var signature := [
			profile.spread,
			profile.move_spread,
			profile.air_spread,
			profile.aim_spread_multiplier,
			profile.switch_ms,
			profile.recoil_recovery_ms
		]
		if not classes.has(weapon.class):
			classes[weapon.class] = {}
		classes[weapon.class][str(signature)] = true
	assert(classes.size() == 7, "seven classes")
	var signatures := {}
	for kind in classes:
		assert(classes[kind].size() >= 1, kind)
		for signature in classes[kind]:
			signatures[signature] = true
	assert(signatures.size() >= 7, "class handling profiles differ")
	var sniper: Dictionary = {}
	var smg: Dictionary = {}
	for weapon in weapons:
		if weapon.class == "sniper" and sniper.is_empty():
			sniper = weapon
		if weapon.class == "smg" and smg.is_empty():
			smg = weapon
	assert(float(sniper.switch_ms) > float(smg.switch_ms), "sniper draws slower than smg")
	assert(
		float(sniper.aim_spread_multiplier) < float(smg.aim_spread_multiplier),
		"sniper aims tighter than smg"
	)
	var range := ShooterRange.new()
	range.weapon_catalog = weapons
	range.profiles = {"rifle": []}
	range.attachments = []
	range.weapon_root = Node3D.new()
	range.add_child(range.weapon_root)
	range.build = JSON.stringify({"weapon": "ar4"})
	range.active_weapon = "rifle"
	range.weapons = {"rifle": Node3D.new()}
	range.weapon_root.add_child(range.weapons.rifle)
	range.receive({"shots": 1, "weapon": "ar4", "recoil": 0.65})
	assert(absf(range.camera_recoil() - 0.0052) < 0.000001, "shot kick uses authored recoil")
	range._process(0.085)
	assert(
		absf(range.camera_recoil() - 0.0052 * exp(-1.0)) < 0.000001,
		"camera recoil recovers over authored window"
	)
	range.update_view("rifle", true, false, {"weapon": "ar4"}, 150.0)
	assert(absf(range.weapon_root.position.y - (-0.43)) < 0.000001, "switch dips viewmodel")
	assert(absf(range.weapon_root.rotation.x - 0.162) < 0.000001, "switch rotates viewmodel")
	range.update_view("rifle", true, false, {"weapon": "ar4"}, 0.0)
	assert(absf(range.weapon_root.position.y - (-0.25)) < 0.000001, "ready restores viewmodel")
	assert(range.weapon_root.rotation.x == 0.0, "ready resets rotation")
	range.free()
	print("PASS weapon handling profiles, spread, switch dip and recoil curves")
	quit()
