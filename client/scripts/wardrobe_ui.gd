extends PanelContainer
signal closed
const Rig = preload("res://scripts/character_rig.gd")
var net
var model
var rig
var inventory: ItemList
var detail: Label
var preset: SpinBox
var preset_name: LineEdit
var selected := ""
var viewport: SubViewport
var _version := -1


func _ready() -> void:
	custom_minimum_size = Vector2(740, 540)
	var column := VBoxContainer.new()
	column.add_theme_constant_override("separation", 10)
	add_child(column)
	var title := Label.new()
	title.text = "Wardrobe mirror"
	title.add_theme_font_size_override("font_size", 24)
	column.add_child(title)
	var row := HBoxContainer.new()
	row.size_flags_vertical = Control.SIZE_EXPAND_FILL
	column.add_child(row)
	inventory = ItemList.new()
	inventory.custom_minimum_size = Vector2(350, 330)
	inventory.item_selected.connect(_select)
	row.add_child(inventory)
	var container := SubViewportContainer.new()
	container.custom_minimum_size = Vector2(320, 330)
	container.stretch = true
	row.add_child(container)
	viewport = SubViewport.new()
	viewport.size = Vector2i(320, 330)
	viewport.own_world_3d = true
	viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
	container.add_child(viewport)
	rig = Rig.new()
	viewport.add_child(rig)
	var camera := Camera3D.new()
	viewport.add_child(camera)
	camera.position = Vector3(0, 1.3, 3.5)
	camera.look_at(Vector3(0, 1.1, 0))
	var light := DirectionalLight3D.new()
	light.rotation_degrees = Vector3(-35, -30, 0)
	light.light_energy = 1.4
	viewport.add_child(light)
	detail = Label.new()
	detail.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	column.add_child(detail)
	var actions := HBoxContainer.new()
	column.add_child(actions)
	_button(
		actions,
		"Equip selected",
		func():
			if not selected.is_empty():
				net.send("equip", {"item_id": selected})
	)
	var slots := OptionButton.new()
	for slot in Rig.SLOTS:
		slots.add_item(slot)
	actions.add_child(slots)
	_button(
		actions,
		"Unequip slot",
		func(): net.send("unequip", {"slot": slots.get_item_text(slots.selected)})
	)
	var presets := HBoxContainer.new()
	column.add_child(presets)
	preset = SpinBox.new()
	preset.min_value = 1
	preset.max_value = 5
	presets.add_child(preset)
	preset_name = LineEdit.new()
	preset_name.placeholder_text = "Preset name"
	preset_name.max_length = 32
	presets.add_child(preset_name)
	_button(
		presets,
		"Save",
		func():
			var name_text := preset_name.text.strip_edges()
			if not name_text.is_empty():
				net.send("save_preset", {"preset_id": int(preset.value), "name": name_text})
	)
	_button(presets, "Load", func(): net.send("load_preset", {"preset_id": int(preset.value)}))
	_button(presets, "Close", func(): closed.emit())
	refresh()


func _button(parent: Node, text: String, callback: Callable) -> void:
	var button := Button.new()
	button.text = text
	button.pressed.connect(callback)
	parent.add_child(button)


func refresh() -> void:
	if not is_instance_valid(inventory):
		return
	inventory.clear()
	for item in model.wardrobe.get("items", []):
		var equipped: bool = model.wardrobe.get("equipped", {}).get(item.slot, "") == item.id
		inventory.add_item("%s [%s] %s" % [item.name, item.slot, "✓" if equipped else ""])
		inventory.set_item_metadata(inventory.item_count - 1, item.id)
	rig.apply(Rig.preview_outfit(model.wardrobe))
	_version = int(model.wardrobe.get("appearance_version", 0))
	detail.text = "Choose an owned item to preview it. Equip applies after server approval."
	var names: Array = []
	for saved in model.wardrobe.get("presets", []):
		names.append("%s: %s" % [saved.preset_id, saved.name])
	if not names.is_empty():
		detail.text += "\nPresets: " + ", ".join(names)


func _select(index: int) -> void:
	selected = inventory.get_item_metadata(index)
	rig.apply(Rig.preview_outfit(model.wardrobe, selected))
	for item in model.wardrobe.get("items", []):
		if item.id == selected:
			detail.text = (
				"%s · %s · %s\nPreview only — press Equip selected to apply."
				% [item.name, item.slot, item.rarity]
			)


func _process(delta: float) -> void:
	if is_instance_valid(rig):
		rig.rotation.y += delta * 0.35
