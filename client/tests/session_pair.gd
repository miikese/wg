extends SceneTree
## Two independent graphical game processes, coordinated through public-ID files.
var game
var net
var role := ""
var directory := ""
var peer: Dictionary = {}


func _initialize() -> void:
	call_deferred("_run")


func wait_for(condition: Callable, description: String) -> void:
	var deadline := Time.get_ticks_msec() + 60000
	while not condition.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	assert(condition.call(), description)


func publish(name: String, value: Dictionary = {}) -> void:
	var path := directory.path_join(name + ".json")
	var file := FileAccess.open(path + ".tmp", FileAccess.WRITE)
	assert(file != null)
	file.store_string(JSON.stringify(value))
	file.close()
	assert(DirAccess.rename_absolute(path + ".tmp", path) == OK)


func exists(name: String) -> bool:
	return FileAccess.file_exists(directory.path_join(name + ".json"))


func read_public(name: String) -> Dictionary:
	return JSON.parse_string(FileAccess.get_file_as_string(directory.path_join(name + ".json")))


func screenshot(name: String) -> void:
	await process_frame
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://phase9-pair-" + name + ".png") == OK)


func find_button(node: Node, text: String) -> Button:
	if node is Button and node.text == text:
		return node
	for child in node.get_children():
		var found := find_button(child, text)
		if found != null:
			return found
	return null


func _run() -> void:
	role = OS.get_environment("PHASE9_TEST_ROLE")
	directory = OS.get_environment("PHASE9_TEST_PAIR_DIR")
	assert(role in ["A", "B"] and not directory.is_empty())
	net = root.get_node("NetClient")
	game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	game.email.text = OS.get_environment("PHASE9_TEST_NAME") + "@example.com"
	game.password.text = "phase9-ui-acceptance-password"
	game.address.text = net.base_url
	await game._authenticate(true)
	assert(net.access_token.length() > 0)
	assert(game.form.get_child_count() > 0)
	await game._create_character(OS.get_environment("PHASE9_TEST_NAME"))
	await wait_for(
		func(): return game.model != null and not game.model.social.is_empty(), "Game did not join"
	)
	publish(role, {"character_id": game.model.self_id, "social_id": game.model.social.self_id})
	var other := "B" if role == "A" else "A"
	await wait_for(func(): return exists(other), "Peer did not log in")
	peer = read_public(other)
	await wait_for(
		func(): return game.model.entities.has(peer.character_id),
		"Graphical clients cannot see each other"
	)
	if role == "A":
		await _owner()
	else:
		await _observer()
	await net.logout()
	print("PASS graphical game process " + role + " account/visibility/wardrobe/mission acceptance")
	quit()


func _owner() -> void:
	await wait_for(func(): return not game.model.home.is_empty(), "No home metadata")
	net.send("enter_house", {"home_id": game.model.home.home_id})
	await wait_for(func(): return game.model.zone_id.begins_with("house:"), "House entry failed")
	game._open_wardrobe()
	await wait_for(func(): return not game.model.wardrobe.is_empty(), "Mirror inventory failed")
	var item: Dictionary = game.model.wardrobe.items[0]
	game.wardrobe_ui.inventory.select(0)
	game.wardrobe_ui.inventory.item_selected.emit(0)
	var equip := find_button(game.wardrobe_ui, "Equip selection")
	assert(equip != null)
	equip.pressed.emit()
	await wait_for(
		func(): return game.model.wardrobe.equipped.get(item.slot) == item.id,
		"Wardrobe button did not equip"
	)
	await screenshot("mirror")
	game._close_wardrobe()
	net.send("exit_house")
	await wait_for(func(): return game.model.zone_id == "hub", "Home exit failed")
	publish("outfit", {"slot": item.slot, "asset_key": item.asset_key})
	await wait_for(func(): return exists("seen"), "Peer did not see outfit")
	await wait_for(
		func(): return game.model.entities[peer.character_id].position.x > 1,
		"Peer movement was not visible in the owner game"
	)
	game._open_modal(game.MissionBoard)
	await wait_for(
		func(): return is_instance_valid(game.modal) and game.modal.list.get_child_count() > 0,
		"Board did not load"
	)
	var start := find_button(game.modal, "Start")
	assert(start != null)
	start.pressed.emit()
	await wait_for(func(): return not game.model.mission.is_empty(), "Mission did not start")
	game.mission_hud.ready_button.pressed.emit()
	await wait_for(
		func(): return game.model.mission.lifecycle == "running", "Ready did not start briefing/run"
	)
	await screenshot("mission")
	publish("mission", {"run_id": game.model.mission.run_id})
	await wait_for(func(): return exists("private"), "Peer did not observe mission isolation")
	find_button(game.mission_hud, "Leave mission / return to town").pressed.emit()
	await wait_for(
		func(): return game.model.mission.is_empty() and game.model.zone_id == "hub",
		"Cleanup did not return to town"
	)
	publish("done")
	await wait_for(func(): return exists("finished"), "Peer did not finish")


func _observer() -> void:
	await wait_for(func(): return exists("outfit"), "Owner did not change outfit")
	var outfit := read_public("outfit")
	await wait_for(
		func():
			return (
				game.model.entities.get(peer.character_id, {}).get("appearance", {}).get(
					outfit.slot
				)
				== outfit.asset_key
			),
		"Remote outfit missing"
	)
	# Explicitly focus the client that receives keyboard input and warm its renderer.
	root.grab_focus()
	root.gui_release_focus()
	await wait_for(func(): return root.has_focus(), "Observer window did not receive focus")
	for frame in range(4):
		await process_frame
	var start_x: float = game.model.entities[game.model.self_id].position.x
	Input.action_press("move_right")
	await wait_for(
		func(): return game.model.entities[game.model.self_id].position.x > start_x + 2,
		"Held keyboard movement did not reach the server"
	)
	Input.action_release("move_right")
	await wait_for(
		func(): return game.model.entities[game.model.self_id].position.x > 1,
		"Graphical free-roam input did not move the observer"
	)
	await screenshot("observer")
	publish("seen")
	await wait_for(func(): return exists("mission"), "Owner did not start mission")
	await wait_for(
		func(): return not game.model.entities.has(peer.character_id),
		"Mission instance leaked to hub observer"
	)
	publish("private")
	await wait_for(func(): return exists("done"), "Owner did not clean up")
	publish("finished")
