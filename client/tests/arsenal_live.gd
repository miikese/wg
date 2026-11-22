extends SceneTree
## Exercise the assembled native game's controls against the real gateway.
var game
var net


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
	var name := "Gun" + str(Time.get_unix_time_from_system()).replace(".", "").right(12)
	game.email.text = name.to_lower() + "@example.com"
	game.password.text = "native-gunsmith-acceptance"
	game.address.text = net.base_url
	await game._authenticate(true)
	await game._create_character(name)
	await wait_for(
		func(): return game.model != null and not game.model.social.is_empty(), "Game did not join"
	)
	game._open_modal(game.GunsmithUI)
	await process_frame
	var ui = game.modal
	for index in ui.training.weapons.size():
		var weapon: Dictionary = ui.training.weapons[index]
		ui._select("weapon", index)
		ui._send("configure")
		await wait_for(
			func(): return game.combat_state.get("weapon", "") == weapon.id,
			"Native equip " + weapon.id
		)
		await process_frame
		var node: Node3D = game.view.practice_range.third_views[game.model.self_id].node
		assert(
			node.find_child("muzzle_socket", true, false) != null,
			"Native gameplay GLB " + weapon.id
		)
		await create_timer(maxf(0.4, float(weapon.interval_ms) / 1000)).timeout
		var before := int(game.combat_state.shots)
		net.send("combat", {"combat": {"action": "fire", "yaw": 0.0, "pitch": 0.0}})
		await wait_for(
			func(): return int(game.combat_state.shots) == before + 1, "Native shot " + weapon.id
		)
		net.send("combat", {"combat": {"action": "release"}})
		assert(game.combat_state.ammo == weapon.magazine - 1)
		print("PASS native original GLB equip/fire/ammo ", weapon.id)
	await create_timer(0.4).timeout
	ui._select("weapon", 7)
	await process_frame
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://arsenal-native-preview.png") == OK)
	await net.logout()
	print("PASS thirteen native gameplay firearm models and authoritative shooting")
	quit()
