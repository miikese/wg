extends SceneTree
## Actual native main scene: show incoming authoritative damage and respawn.
const Net = preload("res://scripts/net_client.gd")
const State = preload("res://scripts/game_state.gd")
var game
var net
var observer
var remote := State.new()
var shots: Array = []
var server_url := "http://127.0.0.1:8080"


func _initialize() -> void:
	call_deferred("_run")


func wait_for(condition: Callable, description: String) -> void:
	var deadline := Time.get_ticks_msec() + 60000
	while not condition.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	if not condition.call():
		print("FAILED ", description, " STATUS ", net.status, " NOTICE ", game.notice)
	assert(condition.call(), description)


func _run() -> void:
	net = root.get_node("NetClient")
	game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	# This combat fixture sends discrete shots; ignore external desktop buttons.
	game.set_physics_process(false)
	game.set_process_input(false)
	if not OS.get_environment("NATIVE_PLAY_URL").is_empty():
		server_url = OS.get_environment("NATIVE_PLAY_URL")
	game.address.text = server_url
	game.operator_controls.enabled = true
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "").right(10)
	game.email.text = "combat" + suffix + "@example.com"
	game.password.text = "native-ballistic-acceptance"
	await game._authenticate(true)
	await game._create_character("Ballistic" + suffix)
	await wait_for(func(): return game.model != null and game.model.zone_id == "hub", "Native join")
	observer = Net.new()
	observer.base_url = server_url
	root.add_child(observer)
	var result: Dictionary = await observer.authenticate(
		"observer" + suffix + "@example.com", "native-ballistic-acceptance", true
	)
	assert(result.ok, str(result))
	result = await observer.request(
		"/api/v1/characters", {"name": "Observer" + suffix}, HTTPClient.METHOD_POST
	)
	assert(result.ok, str(result))
	observer.character = result
	observer.frame_received.connect(func(frame): remote.apply(frame))
	net.frame_received.connect(
		func(frame):
			if frame.type == "shot":
				shots.append(frame.shot)
	)
	observer.connect_world()
	await wait_for(func(): return not remote.self_id.is_empty(), "Second native join")
	game._combat_action("deploy")
	observer.send("combat", {"combat": {"action": "deploy"}})
	await wait_for(
		func():
			return (
				game.model.public_self.get("health", {}).get("active", false)
				and remote.public_self.get("health", {}).get("active", false)
			),
		"Native live fire"
	)
	await create_timer(2.3).timeout

	root.grab_focus()
	game._physics_process(0)
	await wait_for(func(): return game.operator_controls.health_feedback.hp == 100, "Full HUD HP")
	var a: Vector2 = State.vector(game.model.public_self.position)
	var b: Vector2 = State.vector(remote.public_self.position)
	var offset := a - b
	var yaw := atan2(-offset.x, -offset.y)
	observer.send("combat", {"combat": {"action": "fire", "yaw": yaw, "pitch": 0}})
	await wait_for(
		func(): return game.model.public_self.health.hp == 75, "Accepted incoming damage"
	)
	game._physics_process(0)
	await wait_for(
		func(): return game.operator_controls.health_feedback.damage == 25, "Visible -25 HP"
	)
	assert(game.operator_controls.health_feedback.hp == 75)
	assert(game.operator_controls.health_feedback.trail > 75)
	game._layout()
	assert(game.chat_ui.position.y + game.chat_ui.size.y <= root.size.y - 65, "Chat covers health")
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://health-native-hit.png") == OK)
	observer.send("combat", {"combat": {"action": "switch", "weapon": "sr7"}})
	await create_timer(1.2).timeout
	observer.send("combat", {"combat": {"action": "fire", "yaw": yaw, "pitch": 0}})
	await wait_for(func(): return game.model.public_self.health.dead, "Native death")
	game._physics_process(0)
	await wait_for(func(): return game.operator_controls.health_feedback.hp == 0, "Zero HUD HP")
	assert(game.operator_controls.health_feedback.low())
	assert(int(game.operator_controls.health.respawn_at) > 0)
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://health-native-death.png") == OK)
	await wait_for(func(): return not game.model.public_self.health.dead, "Server respawn")
	game._physics_process(0)
	await wait_for(
		func(): return game.operator_controls.health_feedback.hp == 100, "Restored HUD HP"
	)
	assert(game.operator_controls.health_feedback.damage_until == 0)
	assert(not game.operator_controls.health_feedback.low())
	print(
		"PASS native incoming 100-to-75 HP, -25 HP trail, zero-health death and restored respawn HUD"
	)
	await observer.logout()
	await net.logout()
	game.queue_free()
	observer.queue_free()
	await process_frame
	quit()
