extends Node3D
const Actor = preload("res://scripts/actor.gd")
const Lighting = preload("res://scripts/lighting.gd")

var model
var stage: Node3D
var actors: Dictionary = {}
var camera: Camera3D
var quality := "low" if OS.has_feature("mobile") else "medium"
var first_person := false
var operator_state: Dictionary = {}
var yaw := 0.0
var pitch := -0.55
var distance := 8.0
var sun: DirectionalLight3D
var environment: Environment
var sky_material: ProceduralSkyMaterial
var windows: Array[StandardMaterial3D] = []
var markers: Dictionary = {}
var _generation := -1
var _zone_id := ""


func _ready() -> void:
	stage = Node3D.new()
	add_child(stage)
	camera = Camera3D.new()
	camera.current = true
	camera.far = 180
	Engine.max_fps = 30 if OS.has_feature("mobile") else 60
	add_child(camera)
	sun = DirectionalLight3D.new()
	sun.rotation_degrees = Vector3(-45, -30, 0)
	sun.light_energy = 1.2
	add_child(sun)
	var ambient := WorldEnvironment.new()
	environment = Environment.new()
	environment.background_mode = Environment.BG_SKY
	var sky := Sky.new()
	sky_material = ProceduralSkyMaterial.new()
	sky.sky_material = sky_material
	environment.sky = sky
	environment.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	environment.ambient_light_color = Color("c8d9e2")
	environment.ambient_light_energy = 0.7
	ambient.environment = environment
	add_child(ambient)


func box(parent: Node, point: Vector3, size: Vector3, color: Color) -> MeshInstance3D:
	var node := MeshInstance3D.new()
	var mesh := BoxMesh.new()
	mesh.size = size
	node.mesh = mesh
	node.position = point
	var material := StandardMaterial3D.new()
	material.albedo_color = color
	material.roughness = 0.9
	node.material_override = material
	parent.add_child(node)
	return node


func _build_stage() -> void:
	windows.clear()
	markers.clear()
	for child in stage.get_children():
		stage.remove_child(child)
		child.queue_free()
	var bounds: Dictionary = model.zone.get(
		"bounds", {"min": {"x": -20, "z": -20}, "max": {"x": 20, "z": 20}}
	)
	var low := Vector2(float(bounds.min.x), float(bounds.min.z))
	var high := Vector2(float(bounds.max.x), float(bounds.max.z))
	var middle := (low + high) / 2
	box(
		stage,
		Vector3(middle.x, -0.2, middle.y),
		Vector3(high.x - low.x, 0.4, high.y - low.y),
		Color("354e51")
	)
	if model.zone_id == "hub":
		box(stage, Vector3(0, 0.01, 0), Vector3(60, 0.02, 8), Color("646d79"))
		box(stage, Vector3(0, 0.015, 0), Vector3(8, 0.02, 60), Color("646d79"))
		var art: Dictionary = JSON.parse_string(
			FileAccess.get_file_as_string("res://data/client_hub.json")
		)
		# Hub facade metadata moved into building content in the browser room phase.
		# Native placeholder geometry reads the same authored dimensions.
		if not art.has("buildings"):
			art.buildings = []
			for id in model.zone.get("building_ids", []):
				var building: Dictionary = JSON.parse_string(
					FileAccess.get_file_as_string("res://data/buildings/" + id + ".json")
				)
				art.buildings.append(
					{
						"position": [building.position.x, building.height / 2, building.position.z],
						"size": [building.footprint.x, building.height, building.footprint.z],
						"color": "#" + str(building.wall_color)
					}
				)
		for building in art.get("buildings", []):
			box(
				stage,
				Vector3(building.position[0], building.position[1], building.position[2]),
				Vector3(building.size[0], building.size[1], building.size[2]),
				Color(building.color)
			)
			for level in range(1, maxi(2, int(building.size[1] / 2))):
				for column in [-1, 0, 1]:
					var window := box(
						stage,
						Vector3(
							building.position[0] + column * 2,
							level * 2,
							building.position[2] + building.size[2] / 2 + 0.02
						),
						Vector3(0.9, 1, 0.04),
						Color("ffc68b")
					)
					var material: StandardMaterial3D = window.material_override
					material.emission_enabled = true
					material.emission = Color("ffd39c")
					windows.append(material)
		if model.home.has("layout"):
			var door: Dictionary = model.home.layout.door.position
			box(stage, Vector3(door.x, 1, door.z - 1.3), Vector3(1.5, 2, 0.2), Color("d3ae68"))
			_sign(stage, "Home door [H]", Vector3(door.x, 2.6, door.z - 1.3))
		var board: Dictionary = art.board
		box(stage, Vector3(board.x, 1, board.z), Vector3(1.8, 2, 0.2), Color("779f8c"))
		_sign(stage, "Mission board [M]", Vector3(board.x, 2.7, board.z))
		for store in model.zone.get("clothing_stores", []):
			_sign(stage, "Clothing store", Vector3(store.position.x, 2.4, store.position.z))
		for point in art.get("trees", []):
			box(stage, Vector3(point[0], 1, point[1]), Vector3(0.5, 2, 0.5), Color("8c6b55"))
			box(stage, Vector3(point[0], 3, point[1]), Vector3(2.5, 3, 2.5), Color("4f956e"))

	elif model.zone_id.begins_with("house:") and model.house.has("layout"):
		var layout: Dictionary = model.house.layout
		var mirror: Dictionary = layout.mirror.position
		box(stage, Vector3(mirror.x, 1, mirror.z + 1), Vector3(1.3, 2, 0.1), Color("9ccbdc"))
		_sign(stage, "Wardrobe mirror [E]", Vector3(mirror.x, 2.6, mirror.z + 1))
		# Visible walls follow the server's actual bounds.
		box(stage, Vector3(low.x, 1.5, middle.y), Vector3(0.2, 3, high.y - low.y), Color("647080"))
		box(stage, Vector3(high.x, 1.5, middle.y), Vector3(0.2, 3, high.y - low.y), Color("647080"))
		box(stage, Vector3(middle.x, 1.5, low.y), Vector3(high.x - low.x, 3, 0.2), Color("647080"))
		var exit: Dictionary = layout.exit.position
		_sign(stage, "Exit [H]", Vector3(exit.x, 0.4, exit.z))


func _sign(parent: Node, text: String, position: Vector3) -> Label3D:
	var label := Label3D.new()
	label.text = text
	label.position = position
	label.font_size = 32
	label.pixel_size = 0.008
	label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	parent.add_child(label)
	return label


func sync_entities() -> void:
	if model.zone_id != _zone_id:
		_zone_id = model.zone_id
		_build_stage()
	var visible: Dictionary = model.entities.duplicate(true)
	if not model.mission.is_empty():
		var own: Dictionary = model.public_self.duplicate(true)
		own.merge(
			{
				"id": model.self_id,
				"name": model.self_name,
				"position": model.mission.position,
				"flight": model.mission.get("flight", {})
			},
			true
		)
		visible[model.self_id] = own
		for person in model.mission.get("participants", []):
			if person.character_id != model.self_id:
				visible[person.character_id] = {
					"id": person.character_id,
					"name": person.role + (" (downed)" if person.downed else ""),
					"position": person.position,
					"flight": person.get("flight", {})
				}
	for id in actors.keys():
		if not visible.has(id) or _generation != model.generation:
			actors[id].queue_free()
			actors.erase(id)
	_generation = model.generation
	for id in visible:
		if not actors.has(id):
			var actor := Actor.new()
			add_child(actor)
			actors[id] = actor
		actors[id].receive(visible[id])
	_sync_markers()


func _process(delta: float) -> void:
	if model == null:
		return
	update_lighting(model.day_fraction())
	var pads := Input.get_connected_joypads()
	if not pads.is_empty():
		var stick := Vector2(
			Input.get_joy_axis(pads[0], JOY_AXIS_RIGHT_X),
			Input.get_joy_axis(pads[0], JOY_AXIS_RIGHT_Y)
		)
		if stick.length() > 0.18:
			look(stick * delta * 300)
	for id in actors:
		if id == model.self_id:
			var target := Vector3(model.predicted.x, model.flight.x, model.predicted.y)
			actors[id].position = actors[id].position.lerp(target, 1 - exp(-18 * delta))
			actors[id].operator_state = operator_state
			actors[id].visible = not first_person
		else:
			actors[id].interpolate(Time.get_ticks_msec())
	var focus := Vector3(model.predicted.x, 1.2, model.predicted.y)
	var offset := Vector3(sin(yaw) * cos(pitch), -sin(pitch), cos(yaw) * cos(pitch)) * distance
	camera.position = focus + offset
	camera.look_at(focus)
	camera.fov = lerpf(
		camera.fov, 55.0 if operator_state.get("aim", false) else 75.0, 1 - exp(-delta * 14)
	)
	if first_person:
		camera.position = Vector3(model.predicted.x, 1.65 + model.flight.x, model.predicted.y)
		camera.look_at(
			camera.position + Vector3(-sin(yaw) * cos(pitch), sin(pitch), -cos(yaw) * cos(pitch))
		)


func orbit(event: InputEvent) -> void:
	if (
		event is InputEventMouseMotion
		and (
			Input.mouse_mode == Input.MOUSE_MODE_CAPTURED
			or Input.is_mouse_button_pressed(MOUSE_BUTTON_RIGHT)
		)
	):
		look(event.relative)
	if event is InputEventMouseButton and event.pressed:
		if event.button_index == MOUSE_BUTTON_WHEEL_UP:
			distance = maxf(3, distance - 1)
		if event.button_index == MOUSE_BUTTON_WHEEL_DOWN:
			distance = minf(18, distance + 1)


func direction() -> Vector2:
	var move := Input.get_vector("move_left", "move_right", "move_forward", "move_back")
	return move.rotated(-yaw)


func update_lighting(fraction: float) -> void:
	var lightness := Lighting.daylight(fraction)
	sun.rotation.x = Lighting.sun_rotation(fraction)
	sun.light_energy = lerpf(0.0, 1.4, lightness)
	sun.light_color = Color("ffc99b").lerp(Color("fff2df"), lightness)
	environment.ambient_light_color = Color("8fa2bf").lerp(Color("c8d9e2"), lightness)
	environment.ambient_light_energy = lerpf(0.55, 0.65, lightness)
	sky_material.sky_top_color = Color("081329").lerp(Color("4388b5"), lightness)
	sky_material.sky_horizon_color = Color("253c5c").lerp(Color("b8d2de"), lightness)
	sky_material.ground_horizon_color = sky_material.sky_horizon_color
	sky_material.ground_bottom_color = Color("182434").lerp(Color("647c7d"), lightness)
	for material in windows:
		material.emission_energy_multiplier = lerpf(2.4, 0, lightness)


func _sync_markers() -> void:
	var wanted: Dictionary = {}
	for objective in model.resolved_objectives():
		if not objective.has("position") or objective.state == "locked":
			continue
		wanted[objective.id] = {
			"position": objective.position,
			"radius": objective.radius,
			"title": objective.get("title", objective.id),
			"state": objective.state
		}
	if not model.mission.is_empty():
		for ping in model.mission.get("pings", []):
			wanted["ping:" + str(ping.character_id)] = {
				"position": ping.position,
				"radius": 0.4,
				"title": "Partner ping",
				"state": "available"
			}
	for id in markers.keys():
		if not wanted.has(id):
			markers[id].queue_free()
			markers.erase(id)
	for id in wanted:
		var info: Dictionary = wanted[id]
		if not markers.has(id):
			var node := Node3D.new()
			stage.add_child(node)
			var radius := float(info.radius)
			box(node, Vector3(0, 0.04, 0), Vector3(radius * 2, 0.08, radius * 2), Color("e7b866"))
			_sign(node, info.title, Vector3(0, 1.1, 0))
			markers[id] = node
		var marker: Node3D = markers[id]
		marker.position = Vector3(info.position.x, 0, info.position.z)
		var material: StandardMaterial3D = marker.get_child(0).material_override
		material.albedo_color = (
			Color("70b38b") if info.state in ["complete", "contributed"] else Color("e7b866")
		)


func look(relative: Vector2) -> void:
	yaw -= relative.x * 0.005
	pitch = clampf(pitch - relative.y * 0.005, -1.25, 0.6)
