extends SceneTree
const State = preload("res://scripts/game_state.gd")
const UI = preload("res://scripts/wardrobe_ui.gd")
const Rig = preload("res://scripts/character_rig.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var model := State.new()
	var items: Array = JSON.parse_string(FileAccess.get_file_as_string("res://data/items.json"))
	model.wardrobe = {"items": items, "equipped": {}, "presets": [], "appearance_version": 1}
	var ui := UI.new()
	ui.model = model
	ui.net = root.get_node("NetClient")
	root.add_child(ui)
	ui.position = Vector2(150, 40)
	ui._select(0)
	assert(not ui.rig.appearance.is_empty())
	assert(model.wardrobe.equipped.is_empty())
	for slot in Rig.SLOTS:
		for item in items:
			if item.slot == slot:
				ui.rig.apply({slot: item.asset_key})
				assert(ui.rig.anchors[slot].get_child_count() > 0)
				assert(ui.rig.base.visible == (slot != "full_skin"))
				break
	ui._select(0)
	for index in range(10):
		await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://phase9-wardrobe.png")
	print("PASS graphical wardrobe/live preview/six modular slot anchors")
	quit()
