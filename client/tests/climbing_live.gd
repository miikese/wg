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
	var name := "Climb" + str(Time.get_unix_time_from_system()).replace(".", "").right(10)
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
	Input.action_press("move_right")
	await wait_for(
		func(): return game.model.predicted.x > 17.75,
		"Native held movement did not reach climb object"
	)
	Input.action_release("move_right")
	await create_timer(0.3).timeout
	Input.action_press("move_forward")
	await wait_for(func(): return game.model.predicted.y < -4.5, "Native approach failed")
	jump_key(true)
	await wait_for(
		func(): return not game.model.movement.get("ledge", {}).get("id", "").is_empty(),
		"Airborne native grip failed"
	)
	Input.action_release("move_forward")
	jump_key(false)
	game.view.yaw = PI / 2
	game.view.distance = 2.8
	await create_timer(0.4).timeout
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://climb-native-hang.png") == OK)
	var rig = game.view.actors[game.model.self_id].geometry
	var ledge: Dictionary = game.model.movement.ledge
	var right: Vector3 = rig.to_global(rig.upper_body.palms.right)
	var target := Vector3(ledge.right.x, ledge.right.y, ledge.right.z)
	assert(right.distance_to(target) < 0.035, "Native right palm missed ledge")
	var left: Vector3 = rig.to_global(rig.upper_body.palms.left)
	assert(
		left.distance_to(Vector3(ledge.left.x, ledge.left.y, ledge.left.z)) < 0.035,
		"Native left palm missed ledge"
	)
	root.grab_focus()
	var focus := root.gui_get_focus_owner()
	if focus != null:
		focus.release_focus()
	await process_frame
	jump_key(true)
	await wait_for(
		func():
			return (
				game.model.movement.mode == "climb" or absf(game.model.flight_ground - 2.2) < 0.01
			),
		"Native climb request failed"
	)
	jump_key(false)
	await wait_for(
		func(): return absf(game.model.flight_ground - 2.2) < 0.01,
		"Native climb landing lost support"
	)
	await create_timer(0.3).timeout
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://climb-native-top.png") == OK)
	await net.logout()
	print("PASS actual native movement/jump/grip contacts/climb/raised landing")
	quit()


func jump_key(pressed: bool) -> void:
	var event := InputEventKey.new()
	event.keycode = KEY_SPACE
	event.physical_keycode = KEY_SPACE
	event.pressed = pressed
	Input.parse_input_event(event)
