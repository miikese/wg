extends PanelContainer
## Native 3D inspection; preview never changes server inventory or equipped data.
signal closed
const Rig = preload("res://scripts/character_rig.gd")
const CATEGORY_NAMES := [
	"All equipment",
	"Headwear",
	"Upper clothing",
	"Trousers",
	"Boots",
	"Accessories",
	"Vests",
	"Operator skins"
]
var net
var model
var rig
var inventory: ItemList
var detail: Label
var preset: SpinBox
var preset_name: LineEdit
var selected := ""
var viewport: SubViewport
var camera: Camera3D
var categories: OptionButton
var preview_pose: OptionButton
var zoom: HSlider
var preview_container: SubViewportContainer
var grid: GridContainer
var equip_button: Button
var _version := -1
var _dragging := false
var _touch := -1
var _window_size := Vector2.ZERO


func _ready() -> void:
	var panel_style := StyleBoxFlat.new()
	panel_style.bg_color = Color("172126")
	panel_style.border_color = Color("9c916e")
	panel_style.set_border_width_all(1)
	panel_style.set_corner_radius_all(12)
	panel_style.set_content_margin_all(18)
	add_theme_stylebox_override("panel", panel_style)
	var scroll := ScrollContainer.new()
	scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	add_child(scroll)
	var column := VBoxContainer.new()
	column.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	column.add_theme_constant_override("separation", 12)
	scroll.add_child(column)
	var title := Label.new()
	title.text = "OPERATOR / LOADOUT"
	title.add_theme_font_size_override("font_size", 25)
	title.add_theme_color_override("font_color", Color("e9e3ce"))
	column.add_child(title)
	grid = GridContainer.new()
	grid.columns = 2
	grid.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	grid.add_theme_constant_override("h_separation", 22)
	grid.add_theme_constant_override("v_separation", 12)
	column.add_child(grid)
	var showroom := VBoxContainer.new()
	showroom.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	grid.add_child(showroom)
	preview_container = SubViewportContainer.new()
	preview_container.stretch = true
	preview_container.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	preview_container.gui_input.connect(_inspect)
	showroom.add_child(preview_container)
	viewport = SubViewport.new()
	viewport.size = Vector2i(480, 420)
	viewport.own_world_3d = true
	viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
	preview_container.add_child(viewport)
	_make_showroom()
	var inspection := HBoxContainer.new()
	showroom.add_child(inspection)
	preview_pose = OptionButton.new()
	for pose in ["Idle", "Run", "Sprint", "Aim"]:
		preview_pose.add_item(pose)
	inspection.add_child(preview_pose)
	zoom = HSlider.new()
	zoom.min_value = 2.2
	zoom.max_value = 4.5
	zoom.step = 0.05
	zoom.value = 3.35
	zoom.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	zoom.value_changed.connect(func(_value: float): _frame_preview())
	inspection.add_child(zoom)
	_button(inspection, "Front", func(): rig.rotation.y = PI)
	_button(inspection, "Rear", func(): rig.rotation.y = 0)
	var hint := Label.new()
	hint.text = "Drag to rotate · scroll or slider to inspect equipment"
	hint.add_theme_font_size_override("font_size", 11)
	hint.add_theme_color_override("font_color", Color("a4b6b6"))
	showroom.add_child(hint)
	var catalog := VBoxContainer.new()
	catalog.custom_minimum_size.x = 270
	grid.add_child(catalog)
	categories = OptionButton.new()
	for category in CATEGORY_NAMES:
		categories.add_item(category)
	categories.item_selected.connect(func(_index: int): refresh())
	catalog.add_child(categories)
	inventory = ItemList.new()
	inventory.max_text_lines = 2
	inventory.custom_minimum_size = Vector2(270, 350)
	inventory.add_theme_constant_override("line_separation", 7)
	inventory.item_selected.connect(_select)
	catalog.add_child(inventory)
	detail = Label.new()
	detail.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	detail.custom_minimum_size.y = 44
	detail.add_theme_color_override("font_color", Color("e9e3ce"))
	column.add_child(detail)
	var actions := HFlowContainer.new()
	column.add_child(actions)
	equip_button = _button(actions, "Equip selection", _equip)
	var slots := OptionButton.new()
	for slot in Rig.SLOTS:
		slots.add_item(slot)
	actions.add_child(slots)
	_button(
		actions,
		"Unequip slot",
		func(): net.send("unequip", {"slot": slots.get_item_text(slots.selected)})
	)
	_button(actions, "Close showroom", func(): closed.emit())
	var set_label := Label.new()
	set_label.text = "OUTFIT SETS"
	column.add_child(set_label)
	for outfit: Dictionary in JSON.parse_string(
		FileAccess.get_file_as_string("res://data/outfits.json")
	):
		_button(
			column,
			"Wear " + outfit.get("name", outfit.get("id", "outfit")),
			func(outfit_id: String := outfit.get("id", "")): net.send(
				"apply_outfit_set", {"outfit_id": outfit_id}
			)
		)
	var presets := HFlowContainer.new()
	column.add_child(presets)
	var label := Label.new()
	label.text = "OUTFIT PRESET"
	presets.add_child(label)
	preset = SpinBox.new()
	preset.min_value = 1
	preset.max_value = 5
	presets.add_child(preset)
	preset_name = LineEdit.new()
	preset_name.placeholder_text = "Outfit name"
	preset_name.max_length = 32
	preset_name.custom_minimum_size.x = 160
	presets.add_child(preset_name)
	_button(presets, "Save outfit", _save)
	_button(
		presets, "Load outfit", func(): net.send("load_preset", {"preset_id": int(preset.value)})
	)
	_resize()
	_frame_preview()
	refresh()


func _make_showroom() -> void:
	var environment_node := WorldEnvironment.new()
	var environment := Environment.new()
	environment.background_mode = Environment.BG_COLOR
	environment.background_color = Color("1e2b32")
	environment.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	environment.ambient_light_color = Color("a0b9c7")
	environment.ambient_light_energy = 0.6
	environment.tonemap_mode = Environment.TONE_MAPPER_FILMIC
	environment_node.environment = environment
	viewport.add_child(environment_node)
	var platform := MeshInstance3D.new()
	var cylinder := CylinderMesh.new()
	cylinder.top_radius = 1.1
	cylinder.bottom_radius = 1.18
	cylinder.height = 0.12
	cylinder.radial_segments = 48
	platform.mesh = cylinder
	platform.position.y = -0.07
	var material := StandardMaterial3D.new()
	material.albedo_color = Color("405157")
	material.metallic = 0.4
	material.roughness = 0.65
	platform.material_override = material
	viewport.add_child(platform)
	rig = Rig.new()
	viewport.add_child(rig)
	rig.rotation.y = PI
	camera = Camera3D.new()
	camera.fov = 35
	camera.current = true
	viewport.add_child(camera)
	for settings in [
		[Vector3(-32, -25, 0), Color("ffe1b0"), 1.3], [Vector3(-25, 145, 0), Color("9ccbe8"), 1.6]
	]:
		var light := DirectionalLight3D.new()
		light.rotation_degrees = settings[0]
		light.light_color = settings[1]
		light.light_energy = settings[2]
		viewport.add_child(light)


func _button(parent: Node, text: String, callback: Callable) -> Button:
	var button := Button.new()
	button.text = text
	button.pressed.connect(callback)
	parent.add_child(button)
	return button


func _equip() -> void:
	if not selected.is_empty():
		net.send("equip", {"item_id": selected})


func _save() -> void:
	var name_text := preset_name.text.strip_edges()
	if not name_text.is_empty():
		net.send("save_preset", {"preset_id": int(preset.value), "name": name_text})


func refresh() -> void:
	if not is_instance_valid(inventory):
		return
	inventory.clear()
	var filter := "" if categories.selected == 0 else str(Rig.SLOTS[categories.selected - 1])
	for item in model.wardrobe.get("items", []):
		if not filter.is_empty() and item.slot != filter:
			continue
		var equipped: bool = model.wardrobe.get("equipped", {}).get(item.slot, "") == item.id
		inventory.add_item(
			(
				"%s  %s · %s · %s"
				% ["✓" if equipped else "", item.name, str(item.rarity).to_upper(), item.slot]
			)
		)
		var index := inventory.item_count - 1
		inventory.set_item_metadata(index, item.id)
		inventory.set_item_tooltip(index, item.name + " / " + item.rarity)
		if item.id == selected:
			inventory.select(index)
	rig.apply(Rig.preview_outfit(model.wardrobe, selected))
	_version = int(model.wardrobe.get("appearance_version", 0))
	equip_button.disabled = selected.is_empty()
	detail.text = "Inspect your operator. Select owned equipment to preview it."
	for saved in model.wardrobe.get("presets", []):
		if saved.preset_id == int(preset.value):
			preset_name.text = saved.name
			break
	if not selected.is_empty():
		_describe_selection()


func _select(index: int) -> void:
	selected = str(inventory.get_item_metadata(index))
	rig.apply(Rig.preview_outfit(model.wardrobe, selected))
	equip_button.disabled = false
	_describe_selection()


func _describe_selection() -> void:
	for item in model.wardrobe.get("items", []):
		if item.id == selected:
			var equipped: bool = model.wardrobe.get("equipped", {}).get(item.slot, "") == item.id
			detail.text = (
				"%s / %s / %s\n%s"
				% [
					item.name,
					str(item.rarity).to_upper(),
					item.slot,
					(
						"Equipped — synchronized by the server"
						if equipped
						else "Preview · Equip selection applies through the server"
					)
				]
			)
			return


func _frame_preview() -> void:
	if not is_instance_valid(camera) or not is_instance_valid(zoom):
		return
	var height := 0.97 if zoom.value >= 3 else 1.3
	camera.position = Vector3(0, height, zoom.value)
	camera.look_at(Vector3(0, height, 0))


func _inspect(event: InputEvent) -> void:
	if event is InputEventMouseButton:
		if event.button_index == MOUSE_BUTTON_LEFT:
			_dragging = event.pressed
		elif (
			event.pressed and event.button_index in [MOUSE_BUTTON_WHEEL_UP, MOUSE_BUTTON_WHEEL_DOWN]
		):
			zoom.value += -0.15 if event.button_index == MOUSE_BUTTON_WHEEL_UP else 0.15
	elif (
		event is InputEventMouseMotion and _dragging and event.button_mask & MOUSE_BUTTON_MASK_LEFT
	):
		rig.rotation.y += event.relative.x * 0.01
	elif event is InputEventScreenTouch:
		if event.pressed and _touch == -1:
			_touch = event.index
		elif not event.pressed and event.index == _touch:
			_touch = -1
	elif event is InputEventScreenDrag and event.index == _touch:
		rig.rotation.y += event.relative.x * 0.01


func _resize() -> void:
	var screen := get_viewport_rect().size
	_window_size = screen
	custom_minimum_size = Vector2(minf(1040, screen.x - 32), minf(660, screen.y - 32))
	size = custom_minimum_size
	grid.columns = 1 if screen.x < 640 else 2
	preview_container.custom_minimum_size = Vector2(
		300 if grid.columns == 1 else minf(510, screen.x * 0.48), clampf(screen.y * 0.43, 200, 340)
	)
	inventory.custom_minimum_size.y = (
		180 if grid.columns == 1 else preview_container.custom_minimum_size.y
	)


func _process(_delta: float) -> void:
	if _window_size != get_viewport_rect().size:
		_resize()
	if is_instance_valid(rig):
		var pose := preview_pose.selected
		rig.animate(
			6.0 if pose == 2 else 4.8 if pose == 1 else 0.0,
			false,
			{"sprint": pose == 2, "aim": pose == 3}
		)
