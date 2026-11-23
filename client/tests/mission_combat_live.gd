extends SceneTree
## Actual main scene, combat controls, hostile actors, damage and reward result.
var game


func _initialize() -> void:
	call_deferred("_run")


func wait_for(condition: Callable, description: String) -> void:
	var deadline := Time.get_ticks_msec() + 30000
	while not condition.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	assert(condition.call(), description)


func key(code: Key, down: bool) -> void:
	var event := InputEventKey.new()
	event.keycode = code
	event.physical_keycode = code
	event.pressed = down
	Input.parse_input_event(event)


func fire(down: bool) -> void:
	var event := InputEventMouseButton.new()
	event.button_index = MOUSE_BUTTON_LEFT
	event.position = root.size / 2
	event.pressed = down
	Input.parse_input_event(event)


func enemy_dead(id: String) -> bool:
	for enemy in game.model.mission.get("enemies", []):
		if enemy.id == id:
			return enemy.health.dead
	return false


func _run() -> void:
	game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "").right(10)
	game.email.text = "encounter" + suffix + "@example.com"
	game.password.text = "native-encounter-acceptance"
	await game._authenticate(true)
	await game._create_character("Encounter" + suffix)
	await wait_for(func(): return game.model != null and game.model.zone_id == "hub", "Join")
	root.get_node("NetClient").frame_received.connect(
		func(frame):
			if frame.type == "error":
				print("MISSION ERROR ", frame.error)
	)
	await wait_for(func(): return root.get_node("NetClient").status == "online", "Online")
	root.grab_focus()
	fire(false)
	root.get_node("NetClient").send("mission_start", {"mission_id": "urban_patrol"})
	await wait_for(func(): return not game.model.mission.is_empty(), "Combat lobby")
	root.get_node("NetClient").send("mission_ready")
	await wait_for(func(): return game.model.mission.lifecycle == "running", "Combat running")
	assert(game.model.mission.enemies.size() == 3)
	assert(game.view.practice_range != null)
	key(KEY_W, true)
	fire(true)
	await wait_for(
		func(): return game.model.mission.position.z < 9 and game.combat_state.get("shots", 0) >= 2,
		"Move while mission firing"
	)
	fire(false)
	await wait_for(func(): return game.model.mission.position.z < 0.5, "Approach patrol")
	key(KEY_W, false)
	for enemy in game.model.mission.enemies:
		if enemy.health.dead:
			continue
		var position: Vector2 = game.model.vector(game.model.mission.position)
		var offset: Vector2 = game.model.vector(enemy.position) - position
		game.view.yaw = atan2(-offset.x, -offset.y)
		game.view.pitch = atan2(-0.3, offset.length())
		fire(true)
		await wait_for(func(): return enemy_dead(enemy.id), "Defeat " + enemy.id)
		fire(false)
		assert(not game.operator_controls.feedback_text.is_empty())
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://urban-patrol-native.png") == OK)
	key(KEY_S, true)
	await wait_for(func(): return game.model.mission.lifecycle == "success", "Extract")
	key(KEY_S, false)
	assert(game.model.mission.rewards.xp == 80 and game.model.mission.rewards.coins == 45)
	print("PASS native combat mission movement/fire, hostile deaths and durable rewards")
	root.get_node("NetClient").logout()
	game.queue_free()
	await process_frame
	quit()
