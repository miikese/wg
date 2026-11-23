extends SceneTree
## Drive the actual main-scene input path, not a standalone transport.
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


func _run() -> void:
	game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "").right(10)
	game.email.text = "handling" + suffix + "@example.com"
	game.password.text = "native-handling-acceptance"
	await game._authenticate(true)
	await game._create_character("Handling" + suffix)
	await wait_for(func(): return game.model != null and not game.model.zone_id.is_empty(), "Join")
	root.grab_focus()
	game._combat_action("deploy")
	await wait_for(
		func(): return game.model.public_self.get("health", {}).get("active", false), "Deploy"
	)
	await create_timer(0.4).timeout
	var start: Vector2 = game.model.vector(game.model.public_self.position)
	key(KEY_D, true)
	await wait_for(
		func(): return game.model.vector(game.model.public_self.position).distance_to(start) > 1.0,
		"Run moves"
	)
	assert(game.model.movement.mode == "run", "Expected run: " + str(game.model.movement))
	var run_speed: float = game.model.TacticalMovement.vector(game.model.movement.velocity).length()
	key(KEY_SHIFT, true)
	await wait_for(func(): return game.model.movement.mode == "sprint", "Shift enters sprint")
	await create_timer(0.4).timeout
	var sprint_speed: float = (
		game.model.TacticalMovement.vector(game.model.movement.velocity).length()
	)
	assert(
		sprint_speed > run_speed * 1.15,
		"Run %f sprint %f: %s" % [run_speed, sprint_speed, game.model.movement]
	)
	key(KEY_SHIFT, false)
	var mouse := InputEventMouseButton.new()
	mouse.button_index = MOUSE_BUTTON_LEFT
	mouse.position = root.size / 2
	mouse.pressed = true
	Input.parse_input_event(mouse)
	start = game.model.vector(game.model.public_self.position)
	var shots := int(game.combat_state.get("shots", 0))
	await wait_for(
		func():
			return (
				int(game.combat_state.get("shots", 0)) > shots + 1
				and game.model.vector(game.model.public_self.position).distance_to(start) > 1.0
			),
		"Move while shooting"
	)
	mouse.pressed = false
	Input.parse_input_event(mouse)
	key(KEY_D, false)
	await wait_for(
		func():
			return game.model.TacticalMovement.vector(game.model.movement.velocity).length() < 0.001,
		"Release stops"
	)
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://handling-native-gameplay.png") == OK)
	print("PASS actual native Shift sprint, server displacement while mouse firing, and release")
	print(
		(
			"MEASURE native run %.2f m/s sprint %.2f m/s FPS %d draw calls %d scale 1/%d"
			% [
				run_speed,
				sprint_speed,
				Engine.get_frames_per_second(),
				Performance.get_monitor(Performance.RENDER_TOTAL_DRAW_CALLS_IN_FRAME),
				game.world_surface.stretch_shrink
			]
		)
	)
	await root.get_node("NetClient").logout()
	await process_frame
	quit()
