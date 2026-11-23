extends SceneTree
const Actor = preload("res://scripts/actor.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var actor := Actor.new()
	root.add_child(actor)
	actor.set_process(false)
	actor.local_player = true
	for angle in [-PI, -PI / 2, 0.0, PI / 2, PI - 0.01]:
		actor.rotation.y = 0.5
		actor.position.x += 0.1
		actor.operator_state = {"fire": true, "yaw": angle, "move": Vector2.RIGHT}
		actor._process(1.0 / 60)
		assert(absf(angle_difference(actor.rotation.y, angle)) < 0.0001, "Strafe pulled shot angle")
		actor.operator_state = {}
		actor._process(1.0 / 60)
		assert(absf(angle_difference(actor.rotation.y, angle)) < 0.0001, "Idle lost shooting angle")
	actor.operator_state = {"view_aligned": true, "yaw": PI - 0.01}
	actor.rotation.y = -PI + 0.01
	actor._process(1.0 / 60)
	assert(absf(angle_difference(actor.rotation.y, PI - 0.01)) < 0.02, "Turn crossed long arc")
	actor.authoritative_yaw = 0.2
	actor.operator_state = {"mode": "hang", "fire": true, "yaw": -2.0}
	actor._process(1.0 / 60)
	assert(is_equal_approx(actor.rotation.y, 0.2), "Aim overrode ledge-facing authority")
	actor.queue_free()
	await process_frame
	print(
		"PASS native full-body 360-degree shooting/strafe, idle retention and traversal-facing priority"
	)
	quit()
