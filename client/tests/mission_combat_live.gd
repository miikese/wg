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
	root.grab_focus()
	var focus := root.get_viewport().gui_get_focus_owner()
	if focus != null:
		focus.release_focus()
	var event := InputEventScreenTouch.new()
	event.index = 3
	event.position = game.operator_controls.buttons.fire.get_center()
	event.pressed = down
	game.operator_controls._input(event)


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
	await wait_for(
		func():
			return (
				game.model != null
				and game.model.zone_id == "hub"
				and not game.model.self_id.is_empty()
				and game.model.entities.has(game.model.self_id)
			),
		"Joined authoritative hub snapshot"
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
		var deadline := Time.get_ticks_msec() + 18000
		fire(true)
		while not enemy_dead(enemy.id) and Time.get_ticks_msec() < deadline:
			assert(not game.model.mission.is_empty(), "Mission ended before guard defeat")
			if game.combat_state.get("ammo", 0) == 0:
				fire(false)
				key(KEY_R, true)
				await process_frame
				key(KEY_R, false)
				await wait_for(func(): return game.combat_state.get("ammo", 0) > 0, "Reload")
				fire(true)
			for current in game.model.mission.get("enemies", []):
				if current.id != enemy.id:
					continue
				var position: Vector2 = game.model.vector(game.model.mission.position)
				var offset: Vector2 = game.model.vector(current.position) - position
				# Follow authoritative guard movement while the production trigger is held.
				game.view.yaw = atan2(-offset.x, -offset.y) + atan2(0.4, 30.0)
				game.view.pitch = atan2(-0.38, offset.length())
			await process_frame
		assert(enemy_dead(enemy.id), "Defeat " + enemy.id)
		fire(false)
		assert(not game.operator_controls.feedback_text.is_empty())
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://urban-patrol-native.png") == OK)
	var extraction: Vector2 = game.model.vector(game.model.zone.spawn)
	var deadline := Time.get_ticks_msec() + 30000
	key(KEY_W, true)
	while game.model.mission.lifecycle != "success" and Time.get_ticks_msec() < deadline:
		var offset: Vector2 = extraction - game.model.vector(game.model.mission.position)
		game.view.yaw = atan2(-offset.x, -offset.y)
		await process_frame
	key(KEY_W, false)
	assert(game.model.mission.lifecycle == "success", "Extract")
	assert(game.model.mission.rewards.xp == 80 and game.model.mission.rewards.coins == 45)
	print("PASS native combat mission movement/fire, hostile deaths and durable rewards")
	await root.get_node("NetClient").logout()
	game.queue_free()
	await process_frame
	quit()
