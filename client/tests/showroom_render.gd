extends SceneTree
const State = preload("res://scripts/game_state.gd")
const Showroom = preload("res://scripts/wardrobe_ui.gd")


class RecordingNet:
	extends RefCounted
	var requests: Array = []

	func send(action: String, payload: Dictionary = {}) -> void:
		requests.append({"action": action, "payload": payload})


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var model := State.new()
	var items: Array = JSON.parse_string(FileAccess.get_file_as_string("res://data/items.json"))
	model.wardrobe = {"items": items, "equipped": {}, "presets": [], "appearance_version": 1}
	var net := RecordingNet.new()
	var ui := Showroom.new()
	ui.model = model
	ui.net = net
	root.add_child(ui)
	await process_frame
	ui.position = (root.size - Vector2i(ui.size)) / 2
	for index in 3:
		await process_frame
	var viewport_size := Vector2(ui.viewport.size)
	for height in [0.0, 1.90]:
		var point := ui.camera.unproject_position(ui.rig.global_position + Vector3(0, height, 0))
		assert(Rect2(Vector2.ZERO, viewport_size).has_point(point), "full body clipped")
	ui._select(0)
	var selected: String = ui.selected
	ui._equip()
	assert(
		net.requests.back().action == "equip" and net.requests.back().payload.item_id == selected
	)
	assert(model.wardrobe.equipped.is_empty(), "preview/equip changed local ownership")
	ui.preset_name.text = "Field kit"
	ui._save()
	assert(net.requests.back().action == "save_preset")
	ui.categories.select(1)
	ui.refresh()
	for index in ui.inventory.item_count:
		var id: String = ui.inventory.get_item_metadata(index)
		assert(items.any(func(item: Dictionary): return item.id == id and item.slot == "head"))
	var press := InputEventMouseButton.new()
	press.button_index = MOUSE_BUTTON_LEFT
	press.pressed = true
	ui._inspect(press)
	var motion := InputEventMouseMotion.new()
	motion.button_mask = MOUSE_BUTTON_MASK_LEFT
	motion.relative = Vector2(40, 0)
	var angle: float = ui.rig.rotation.y
	ui._inspect(motion)
	assert(absf(ui.rig.rotation.y - angle) > 0.3)
	ui.zoom.value = 2.4
	assert(absf(ui.camera.position.z - 2.4) < 0.01)
	ui.preview_pose.select(1)
	ui._process(0.05)
	assert(ui.rig.animation == "run")
	ui.preview_pose.select(3)
	ui._process(0.05)
	assert(ui.rig.animation == "aim")
	ui.preview_pose.select(0)
	ui.zoom.value = 3.35
	ui._process(0.05)
	ui.rig.rotation.y = PI
	ui.categories.select(0)
	ui.refresh()
	for index in 5:
		await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://native-showroom.png")
	print("PASS native showroom framing, filters, rotate/zoom, previews and server commands")
	quit()
