extends SceneTree
const Net = preload("res://scripts/net_client.gd")
const State = preload("res://scripts/game_state.gd")
var clients: Array = []
var models: Array = []
var errors: Array = []


func _initialize() -> void:
	call_deferred("_run")


func wait_until(predicate: Callable) -> void:
	var deadline := Time.get_ticks_msec() + 10000
	while not predicate.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	assert(predicate.call(), "Timed out awaiting wardrobe state")


func _run() -> void:
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "")
	for index in range(2):
		var net := Net.new()
		root.add_child(net)
		var result: Dictionary = await net.authenticate(
			"dress" + suffix + str(index) + "@example.com", "phase9-client-test-password", true
		)
		assert(result.ok, str(result))
		result = await net.request(
			"/api/v1/characters", {"name": "D" + suffix + str(index)}, HTTPClient.METHOD_POST
		)
		assert(result.ok, str(result))
		net.character = result
		var model := State.new()
		net.frame_received.connect(
			func(frame: Dictionary):
				model.apply(frame)
				if frame.type == "error":
					errors.append(frame.error.code)
		)
		net.connect_world()
		clients.append(net)
		models.append(model)
	await wait_until(
		func(): return not models[0].home.is_empty() and models[1].entities.size() >= 2
	)
	clients[0].send("list_inventory")
	await wait_until(func(): return not models[0].wardrobe.is_empty())
	var item: Dictionary = models[0].wardrobe.items[0]
	clients[0].send("equip", {"item_id": item.id})
	await wait_until(func(): return errors.has("wardrobe_location_required"))
	assert(models[0].wardrobe.equipped.is_empty())
	clients[0].send("enter_house", {"home_id": models[0].home.home_id})
	await wait_until(func(): return models[0].zone_id.begins_with("house:"))
	assert(models[0].entities.size() == 1, "Private house leaked observer")
	clients[0].send("equip", {"item_id": item.id})
	await wait_until(func(): return models[0].wardrobe.equipped.get(item.slot) == item.id)
	var version: int = models[0].wardrobe.appearance_version
	clients[0].send("save_preset", {"preset_id": 1, "name": "Town clothes"})
	await wait_until(func(): return models[0].wardrobe.presets.size() == 1)
	clients[0].send("unequip", {"slot": item.slot})
	await wait_until(func(): return not models[0].wardrobe.equipped.has(item.slot))
	clients[0].send("load_preset", {"preset_id": 1})
	await wait_until(func(): return models[0].wardrobe.equipped.get(item.slot) == item.id)
	assert(models[0].wardrobe.appearance_version > version)
	clients[0].send("exit_house")
	await wait_until(
		func(): return models[0].zone_id == "hub" and models[1].entities.has(models[0].self_id)
	)
	await wait_until(
		func():
			return (
				models[1].entities[models[0].self_id].get("appearance", {}).get(item.slot)
				== item.asset_key
			)
	)
	assert(models[1].wardrobe.is_empty(), "Observer received private wardrobe")
	for net in clients:
		await net.logout()
		net.queue_free()
	print("PASS two native clients: mirror-only equip, preset, private home, observer outfit")
	quit()
