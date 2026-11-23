extends SceneTree
## Actual native main scene plus an independent native multiplayer transport.
const Net = preload("res://scripts/net_client.gd")
const State = preload("res://scripts/game_state.gd")
var game
var net
var observer
var remote := State.new()
var shots: Array = []


func _initialize() -> void:
	call_deferred("_run")


func wait_for(condition: Callable, description: String) -> void:
	var deadline := Time.get_ticks_msec() + 30000
	while not condition.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	assert(condition.call(), description)


func _run() -> void:
	net = root.get_node("NetClient")
	game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	# This combat fixture sends discrete shots; ignore external desktop buttons.
	game.set_physics_process(false)
	game.set_process_input(false)
	game.operator_controls.enabled = true
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "").right(10)
	game.email.text = "combat" + suffix + "@example.com"
	game.password.text = "native-ballistic-acceptance"
	await game._authenticate(true)
	await game._create_character("Ballistic" + suffix)
	await wait_for(
		func(): return game.model != null and not game.model.social.is_empty(), "Native join"
	)
	observer = Net.new()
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
	var a: Vector2 = State.vector(game.model.public_self.position)
	var b: Vector2 = State.vector(remote.public_self.position)
	var direction := b - a
	var yaw := atan2(-direction.x, -direction.y)
	game.view.yaw = yaw
	net.send("combat", {"combat": {"action": "fire", "yaw": yaw, "pitch": 0}})
	await wait_for(func(): return game.combat_state.get("shots", 0) >= 1, "Shot acknowledged")
	await wait_for(func(): return remote.public_self.health.hp == 75, "Native body damage")
	await wait_for(
		func():
			return (
				game.model.entities.get(remote.self_id, {}).get("health", {}).get("hp", 100) == 75
			),
		"Native replicated HP"
	)
	await wait_for(
		func(): return game.combat_state.get("ammo", 30) == 29 and shots.size() > 0,
		"Private damage acknowledgment"
	)
	assert(game.combat_state.ammo == 29, "Ammo acknowledgment")
	assert(
		game.operator_controls.feedback_text == "25 BODY",
		"Damage feedback: " + game.operator_controls.feedback_text
	)
	assert(shots.size() > 0, "Accepted shot event")
	assert(
		game.view.practice_range.get_node_or_null("BallisticEffects") != null,
		"Native impact effects"
	)
	net.send(
		"gunsmith",
		{"gunsmith": {"action": "configure", "loadout": {"weapon": "sr7", "optic": "scope8"}}}
	)
	await wait_for(func(): return game.combat_state.get("weapon", "") == "sr7", "Native sniper")
	await create_timer(1.1).timeout
	net.send("combat", {"combat": {"action": "fire", "yaw": yaw, "pitch": 0}})
	await wait_for(func(): return remote.public_self.health.dead, "Native death")
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://combat-native-gameplay.png") == OK)
	await wait_for(
		func(): return not remote.public_self.health.dead and remote.public_self.health.hp == 100,
		"Native respawn"
	)
	game._combat_action("leave")
	await wait_for(func(): return not game.model.public_self.health.active, "Native town return")
	# Snapshot destruction from the running world reaches native geometry and hints.
	var broken := ""
	for id in game.model.surfaces:
		if game.model.surfaces[id].broken:
			broken = id
	if not broken.is_empty():
		await process_frame
		assert(not game.view.city.panes[broken].visible, "Native broken pane stayed visible")
	print("PASS native combat gameplay assertions")
	await observer.logout()
	await net.logout()
	print("PASS native gameplay shots/ammo/sniper/damage/death/respawn/replication")
	quit()
