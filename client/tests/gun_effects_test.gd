extends SceneTree
## Gun effects must be pooled and bounded: the flash pins to the muzzle point
## and decays inside 50 ms, smoke drifts, and shell casings fall, rest on the
## ground and expire so sustained fire cannot grow memory on mobile.
const Effects = preload("res://scripts/ballistic_effects.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var effects: Node3D = Effects.new()
	root.add_child(effects)
	var muzzle := Vector3(0.24, 1.5, -1.2)
	effects.muzzle(muzzle, Vector3(0, 0, -1))
	assert(effects.flashes.any(func(entry): return entry.remaining > 0.0), "flash spawns")
	assert(effects.muzzle_lights.any(func(entry): return entry.remaining > 0.0), "light spawns")
	assert(effects.puffs.any(func(entry): return entry.remaining > 0.0), "smoke spawns")
	for index in 40:
		effects.casing(muzzle + Vector3(index * 0.01, 0, 0), Vector3.RIGHT)
	var live: int = effects.shells.filter(func(entry): return entry.remaining > 0.0).size()
	assert(live == 16, "casing pool caps at 16 under sustained fire, got %d" % live)
	var shell: Dictionary = effects.shells.filter(
		func(entry): return entry.remaining > 0.0
	)[0]
	var start_y: float = shell.node.position.y
	for index in 60:
		effects._process(0.016)
	assert(not effects.flashes.any(func(entry): return entry.node.visible), "flash decays")
	assert(not effects.muzzle_lights.any(func(entry): return entry.light.visible), "light decays")
	assert(shell.node.visible, "casing still alive at 1 s")
	assert(shell.node.position.y < start_y, "casing fell")
	assert(
		shell.node.position.y >= 0.0099 and shell.node.position.y < 0.35,
		"casing is on the ground plane (bouncing low), got %f" % shell.node.position.y
	)
	for index in 200:
		effects._process(0.016)
	assert(not effects.shells.any(func(entry): return entry.node.visible), "casings expire")
	effects.queue_free()
	print("PASS gun muzzle flash, muzzle light, smoke and pooled shell casings")
	quit()
