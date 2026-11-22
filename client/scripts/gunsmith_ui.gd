extends PanelContainer
signal closed
const UI = preload("res://scripts/ui.gd")
const Models = preload("res://scripts/weapon_models.gd")

var model
var net
var selection := {}
var choices := {}
var slot: SpinBox
var build_name: LineEdit
var status: Label
var saved: Label
var viewport: SubViewport
var camera: Camera3D
var weapon_model: Node3D
var training: Dictionary
var profiles: Dictionary


func _ready() -> void:
	custom_minimum_size = Vector2(720, 590)
	training = model.world.zones[0].training
	profiles = (
		JSON
		. parse_string(FileAccess.get_file_as_string("res://data/client_hub.json"))
		. weapon_profiles
	)
	selection = model.gunsmith.get("equipped", {"weapon": training.weapons[0].id}).duplicate()
	var body := UI.column(self)
	UI.label(body, "GUNSMITH / WEAPON INSPECTION")
	var container := SubViewportContainer.new()
	container.custom_minimum_size = Vector2(700, 220)
	container.stretch = true
	container.gui_input.connect(_inspect)
	body.add_child(container)
	viewport = SubViewport.new()
	viewport.size = Vector2i(700, 220)
	viewport.own_world_3d = true
	viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
	container.add_child(viewport)
	camera = Camera3D.new()
	camera.fov = 28
	camera.position = Vector3(0.65, 0.2, 0.25)
	viewport.add_child(camera)
	camera.look_at(Vector3(0, 0, -0.5))
	var environment := WorldEnvironment.new()
	environment.environment = Environment.new()
	environment.environment.background_mode = Environment.BG_COLOR
	environment.environment.background_color = Color("182326")
	environment.environment.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	environment.environment.ambient_light_color = Color("d2e1e5")
	environment.environment.ambient_light_energy = 1.0
	viewport.add_child(environment)
	var light := DirectionalLight3D.new()
	light.rotation_degrees = Vector3(-35, -30, 0)
	light.light_energy = 2.5
	viewport.add_child(light)
	UI.label(body, "Drag to rotate · scroll to zoom · equip builds in town")
	var fields := GridContainer.new()
	fields.columns = 2
	body.add_child(fields)
	for key in ["weapon", "optic", "muzzle", "grip", "barrel", "stock", "magazine", "ammunition"]:
		var row := UI.row(fields)
		row.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		UI.label(row, key.to_upper())
		var choice := OptionButton.new()
		choice.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		row.add_child(choice)
		choices[key] = choice
		choice.item_selected.connect(func(index: int): _select(key, index))
	for weapon in training.weapons:
		choices.weapon.add_item(weapon.name + " / " + weapon.class)
		choices.weapon.set_item_metadata(choices.weapon.item_count - 1, weapon.id)
	for index in choices.weapon.item_count:
		if choices.weapon.get_item_metadata(index) == selection.weapon:
			choices.weapon.select(index)
	_refresh_parts()
	var row := UI.row(body)
	UI.button(row, "Apply build", func(): _send("configure"))
	slot = SpinBox.new()
	slot.min_value = 1
	slot.max_value = 5
	row.add_child(slot)
	build_name = LineEdit.new()
	build_name.placeholder_text = "Build name"
	build_name.max_length = 40
	row.add_child(build_name)
	UI.button(row, "Save build", func(): _send("save"))
	UI.button(row, "Load build", func(): _send("load"))
	UI.button(row, "Close", func(): closed.emit())
	status = UI.label(body, "Preview build")
	saved = UI.label(body, "")
	_show_saved()
	net.send("gunsmith", {"gunsmith": {"action": "list"}})


func _select(key: String, index: int) -> void:
	selection[key] = choices[key].get_item_metadata(index)
	_refresh_parts()
	status.text = "Preview build"


func _refresh_parts() -> void:
	var kind := "rifle"
	for weapon in training.weapons:
		if weapon.id == selection.weapon:
			kind = weapon.class
	for key in ["optic", "muzzle", "grip", "barrel", "stock", "magazine", "ammunition"]:
		var choice: OptionButton = choices[key]
		choice.clear()
		choice.add_item("None")
		choice.set_item_metadata(0, "")
		for part in training.get("attachments", []):
			if part.slot == key and kind in part.classes:
				choice.add_item(part.name)
				choice.set_item_metadata(choice.item_count - 1, part.id)
		var selected := 0
		for index in choice.item_count:
			if choice.get_item_metadata(index) == selection.get(key, ""):
				selected = index
		choice.select(selected)
		selection[key] = choice.get_item_metadata(selected)
	if is_instance_valid(weapon_model):
		weapon_model.queue_free()
	weapon_model = Models.create(profiles, training.get("attachments", []), kind, selection)
	viewport.add_child(weapon_model)


func _send(action: String) -> void:
	var request := {"action": action}
	if action in ["save", "load"]:
		request.preset_id = int(slot.value)
	if action in ["save", "configure"]:
		request.loadout = selection.duplicate()
	if action == "save":
		request.name = build_name.text
	status.text = "Waiting for server…"
	net.send("gunsmith", {"gunsmith": request})


func receive(frame: Dictionary) -> void:
	if frame.type == "gunsmith":
		model.gunsmith.presets = frame.gunsmith.presets
		status.text = "Server confirmed " + frame.action
		_show_saved()
	elif frame.type == "combat":
		model.gunsmith.equipped = frame.combat.loadout
		selection = frame.combat.loadout.duplicate()
		for index in choices.weapon.item_count:
			if choices.weapon.get_item_metadata(index) == selection.weapon:
				choices.weapon.select(index)
		_refresh_parts()
		status.text = (
			"Equipped · %s× · recoil %.2f · range %s m"
			% [frame.combat.magnification, frame.combat.recoil, frame.combat.range]
		)
	elif frame.type == "error":
		status.text = frame.error.message


func _show_saved() -> void:
	var lines: Array[String] = []
	for preset in model.gunsmith.get("presets", []):
		lines.append("Slot %d: %s" % [preset.preset_id, preset.name])
	saved.text = " · ".join(lines) if not lines.is_empty() else "No saved builds"


func _inspect(event: InputEvent) -> void:
	if event is InputEventMouseMotion and event.button_mask & MOUSE_BUTTON_MASK_LEFT:
		weapon_model.rotation.y += event.relative.x * 0.01
	elif event is InputEventMouseButton and event.pressed:
		if event.button_index in [MOUSE_BUTTON_WHEEL_UP, MOUSE_BUTTON_WHEEL_DOWN]:
			camera.position *= 0.9 if event.button_index == MOUSE_BUTTON_WHEEL_UP else 1.1
			camera.position = camera.position.limit_length(4)
	elif event is InputEventScreenDrag:
		weapon_model.rotation.y += event.relative.x * 0.01
