extends SceneTree
## Real main scene, real direction/jump actions, authoritative climbing state.
var game
var net


func _initialize() -> void:
	call_deferred("_run")


func wait_for(condition: Callable, description: String) -> void:
	var deadline := Time.get_ticks_msec() + 30000
	while not condition.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	if not condition.call():
		print(
			description,
			" state: ",
			game.model.movement.mode,
			" ground ",
			game.model.flight_ground,
			" position ",
			game.model.predicted
		)
	assert(condition.call(), description)


func _run() -> void:
	net = root.get_node("NetClient")
	net.problem.connect(func(text): print("Native problem: ", text))
	net.frame_received.connect(
		func(frame):
			if frame.get("type", "") == "error":
				print("Native server rejection: ", frame.error)
	)
	game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	var name := "Roof" + str(Time.get_unix_time_from_system()).replace(".", "").right(10)
	game.email.text = name.to_lower() + "@example.com"
	game.password.text = "climbing-live-acceptance"
	game.address.text = net.base_url
	await game._authenticate(true)
	await game._create_character(name)
	await wait_for(
		func(): return game.model != null and not game.model.social.is_empty(), "Native join failed"
	)
	root.grab_focus()
	await process_frame
	var cafe: Dictionary = {}
	for building in game.model.zone.buildings:
		if building.id == "cafe":
			cafe = building
	var point := Vector2(
		cafe.position.x + 4.5 * cos(cafe.yaw), cafe.position.z - 4.5 * sin(cafe.yaw)
	)
	for axis in [1, 0]:
		var deadline := Time.get_ticks_msec() + 45000
		while (
			absf(game.model.predicted[axis] - point[axis]) > 0.15
			and Time.get_ticks_msec() < deadline
		):
			var delta: float = point[axis] - game.model.predicted[axis]
			game.operator_controls.movement = (
				Vector2(0, signf(delta)) if axis else Vector2(signf(delta), 0)
			)
			if absf(delta) < 3:
				game.operator_controls.movement *= 0.15
			await process_frame
		game.operator_controls.movement = Vector2.ZERO
		await create_timer(0.3).timeout
		assert(absf(game.model.predicted[axis] - point[axis]) < 0.8, "Native roof approach")
	game.view.pitch = 0.4
	Input.action_press("move_left")
	jump_key(true)
	await wait_for(
		func():
			return game.model.movement.get("ledge", {}).get("id", "").begins_with("cafe:ledge:"),
		"Native real roof grip"
	)
	Input.action_release("move_left")
	jump_key(false)
	await create_timer(0.3).timeout
	root.grab_focus()
	var focus := root.gui_get_focus_owner()
	if focus != null:
		focus.release_focus()
	jump_key(true)
	await wait_for(
		func():
			return (
				absf(game.model.flight_ground - float(cafe.height) - float(cafe.roof.thickness))
				< 0.01
			),
		"Native real roof landing"
	)
	jump_key(false)
	game.view.pitch = -0.15
	game.view.yaw = PI / 2
	await create_timer(0.4).timeout
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://roof-native-top.png") == OK)
	await net.logout()
	print("PASS native main-scene reachable building roof grip/climb/support")
	quit()


func jump_key(pressed: bool) -> void:
	var event := InputEventKey.new()
	event.keycode = KEY_SPACE
	event.physical_keycode = KEY_SPACE
	event.pressed = pressed
	Input.parse_input_event(event)
