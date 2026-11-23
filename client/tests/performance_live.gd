extends SceneTree
## Actual main scene, input and accepted shots; never supplies a position.
var game


func _initialize() -> void:
	call_deferred("_run")


func wait_for(condition: Callable, description: String) -> void:
	var deadline := Time.get_ticks_msec() + 60000
	while not condition.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	assert(condition.call(), description)


func key(code: Key, down: bool) -> void:
	var event := InputEventKey.new()
	event.keycode = code
	event.physical_keycode = code
	event.pressed = down
	Input.parse_input_event(event)


func mouse(button: MouseButton, down: bool) -> void:
	var event := InputEventMouseButton.new()
	event.button_index = button
	event.position = root.size / 2
	event.pressed = down
	Input.parse_input_event(event)


func _run() -> void:
	var adapter := RenderingServer.get_video_adapter_name()
	if OS.get_environment("NATIVE_REQUIRE_GPU") == "1":
		assert(not "llvmpipe" in adapter.to_lower(), "Hardware GPU required")
	game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "").right(10)
	game.email.text = "performance" + suffix + "@example.com"
	game.password.text = "native-performance-acceptance"
	await game._authenticate(true)
	await game._create_character("Performance" + suffix)
	await wait_for(func(): return game.model != null and game.model.zone_id == "hub", "Join")
	root.grab_focus()
	game._combat_action("deploy")
	await wait_for(
		func(): return game.model.public_self.get("health", {}).get("active", false), "Deploy"
	)
	await create_timer(4).timeout
	var results: Array = []
	for mode in ["run", "sprint", "fire", "aim"]:
		var direction := KEY_D if mode in ["run", "fire"] else KEY_A
		key(direction, true)
		if mode == "sprint":
			key(KEY_SHIFT, true)
		if mode in ["fire", "aim"]:
			mouse(MOUSE_BUTTON_LEFT if mode == "fire" else MOUSE_BUTTON_RIGHT, true)
		await create_timer(2.5).timeout
		if mode == "fire":
			game._combat_action("reload")
			await create_timer(2.2).timeout
		var started := Time.get_ticks_msec()
		var previous := started
		var intervals: Array = []
		var start: Vector2 = game.model.vector(game.model.public_self.position)
		var shots := int(game.combat_state.get("shots", 0))
		while Time.get_ticks_msec() - started < 5000:
			await process_frame
			var now := Time.get_ticks_msec()
			intervals.append(now - previous)
			previous = now
			if (
				mode == "fire"
				and int(game.combat_state.get("ammo", 30)) <= 3
				and now >= game.combat_reload
			):
				game._combat_action("reload")
		intervals.sort()
		var fps := intervals.size() * 1000.0 / (Time.get_ticks_msec() - started)
		var distance: float = game.model.vector(game.model.public_self.position).distance_to(start)
		var accepted := int(game.combat_state.get("shots", 0)) - shots
		assert(distance > 1, "Movement must remain authoritative during " + mode)
		if mode == "fire":
			assert(accepted >= 15, "Measure real accepted shots and reloads")
		var minimum := float(OS.get_environment("PERFORMANCE_MIN_FPS"))
		assert(fps >= minimum, "%s FPS %.1f below %.1f" % [mode, fps, minimum])
		var result := {
			"mode": mode,
			"average_fps": fps,
			"p95_frame_ms": intervals[int(intervals.size() * 0.95)],
			"distance": distance,
			"shots": accepted,
			"render_divisor": game.world_surface.stretch_shrink
		}
		results.append(result)
		print("MEASURE ", JSON.stringify(result))
		key(direction, false)
		key(KEY_SHIFT, false)
		mouse(MOUSE_BUTTON_LEFT, false)
		mouse(MOUSE_BUTTON_RIGHT, false)
		await create_timer(0.3).timeout
	var output := FileAccess.open("user://performance-native-report.json", FileAccess.WRITE)
	output.store_string(JSON.stringify({"gpu": adapter, "results": results}, "\t"))
	output.close()
	await root.get_node("NetClient").logout()
	print("PASS native GPU performance, movement, sprint, moving fire/reload and aim")
	quit()
