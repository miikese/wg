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
	ui._select("weapon", 3)
	ui.selection.optic = "scope8"
	ui.selection.muzzle = "suppressor"
	ui._refresh_parts()
	ui.slot.value = 2
	ui.build_name.text = "Native precision"
	ui._send("save")
	await wait_for(
		func(): return game.model.gunsmith.get("presets", []).size() == 1,
		"Server did not save native build"
	)
	ui._send("configure")
	await wait_for(
		func(): return game.combat_state.get("magnification", 1) == 8,
		"Scope handling did not equip"
	)
	assert(game.combat_state.loadout.muzzle == "suppressor")
	await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://warden-native-gunsmith-live.png")
	await create_timer(0.4).timeout
	ui._select("weapon", 1)
	ui._send("configure")
	await wait_for(func(): return game.combat_state.weapon == "p9", "Pistol did not equip")
	await create_timer(0.4).timeout
	ui._send("load")
	await wait_for(
		func(): return game.combat_state.magnification == 8, "Native saved scope did not load"
	)
	game._close_modal()
	game.view.first_person = true
	game.operator_controls.actions.aim = 1
	await wait_for(func(): return game.view.camera.fov < 12, "Scope failed to magnify world")
	await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://warden-native-scope-live.png")
	game.operator_controls.actions.clear()
	game.view.first_person = false
	net.send("combat", {"combat": {"action": "switch", "weapon": "ar4"}})
	await wait_for(func(): return game.combat_state.weapon == "ar4", "Rifle did not equip")
	game.view.yaw = PI / 2
	game.view.distance = 2.6
	await create_timer(0.5).timeout
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://warden-native-weapon-gameplay.png")
	await net.logout()
	print("PASS connected native gunsmith save/apply/load, weapon and scope")
	quit()
