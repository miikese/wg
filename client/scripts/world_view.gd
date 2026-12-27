extends Node3D
const Actor = preload("res://scripts/actor.gd")
const TacticalCity = preload("res://scripts/tactical_city.gd")
const ShooterRange = preload("res://scripts/shooter_range.gd")
const Lighting = preload("res://scripts/lighting.gd")
## View modes: first, behind (default third), front, left, right, overhead.
## first_person is derived so existing callers keep working.
const VIEW_MODES := ["first", "behind", "front", "left", "right", "overhead"]

var model
var stage: Node3D
var actors: Dictionary = {}
var city
var practice_range
var combat_state: Dictionary = {}
var combat_ready_at := 0
var camera_focus := Vector3.ZERO
var camera_focus_ready := false
var camera: Camera3D
var quality := "low" if OS.has_feature("mobile") else "medium"
var view_mode := 1
var operator_state: Dictionary = {}
var yaw := 0.0
var pitch := 0.0
var distance := 4.2
var sun: DirectionalLight3D
var environment: Environment
var sky_material: ProceduralSkyMaterial
var windows: Array[StandardMaterial3D] = []
var markers: Dictionary = {}
var lighting_elapsed := 0.25
var _generation := -1
var _zone_id := ""


var first_person: bool:
	get:
		return VIEW_MODES[view_mode] == "first"


## Cycle to the next camera angle (C key).
func cycle_view() -> void:
	view_mode = (view_mode + 1) % VIEW_MODES.size()


func view_name() -> String:
	return VIEW_MODES[view_mode]


func _ready() -> void:
	stage = Node3D.new()
	add_child(stage)
	camera = Camera3D.new()
	camera.current = true
	camera.far = 180
	Engine.max_fps = Settings.frame_limit
	add_child(camera)
	var actor_fill := DirectionalLight3D.new()
	actor_fill.light_energy = float(
		JSON.parse_string(FileAccess.get_file_as_string("res://data/client_hub.json")).art.get(
			"player_fill", 0.55
		)
	)
	actor_fill.light_color = Color("d5e1df")
	camera.add_child(actor_fill)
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
	camera_focus_ready = false
	practice_range = null
	city = null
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
	if model.zone_id == "hub" or model.zone.has("training"):
		practice_range = ShooterRange.new()
		stage.add_child(practice_range)
		var profiles: Dictionary = (
			JSON
			. parse_string(FileAccess.get_file_as_string("res://data/client_hub.json"))
			. weapon_profiles
		)
		practice_range.configure(model.zone, profiles, camera)
	if model.zone_id.begins_with("mission:"):
		for collider in model.zone.get("colliders", []):
			var size := Vector3(collider.size.x, collider.height, collider.size.z)
			var mesh := box(
				stage,
				Vector3(collider.position.x, collider.height / 2.0, collider.position.z),
				size,
				Color(collider.color)
			)
			mesh.rotation.y = -float(collider.get("yaw", 0))
			var body := StaticBody3D.new()
			body.transform = mesh.transform
			var shape := BoxShape3D.new()
			shape.size = size
			var collision_shape := CollisionShape3D.new()
			collision_shape.shape = shape
			body.add_child(collision_shape)
			stage.add_child(body)
	if model.zone_id == "hub":
		city = TacticalCity.new()
		stage.add_child(city)
		city.configure(model.zone)
		if city.materials.has("glass"):
			windows.append(city.materials.glass)
		for id in model.zone.get("building_ids", []):
			var building: Dictionary = JSON.parse_string(
				FileAccess.get_file_as_string("res://data/buildings/" + id + ".json")
			)
			_sign(
				stage,
				building.title,
				Vector3(building.position.x, building.height + 0.7, building.position.z)
			)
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
	label.pixel_size = 0.003
	label.visibility_range_begin = 1.5
	label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	parent.add_child(label)
	return label


func prepare_operator() -> void:
	# Compile character materials before a live socket can accumulate snapshots.
	if DisplayServer.get_name() == "headless":
		return
	var scene_tree := get_tree()
	var preview := Actor.new()
	add_child(preview)
	preview.set_process(false)
	preview.label.hide()
	preview.geometry.animate(0, false, {})
	await RenderingServer.frame_post_draw
	await RenderingServer.frame_post_draw
	if is_instance_valid(preview):
		preview.queue_free()
	await scene_tree.process_frame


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
				"flight": model.mission.get("flight", {}),
				"movement": model.mission.get("movement", {})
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
					"flight": person.get("flight", {}),
					"movement": person.get("movement", {})
				}
		for enemy in model.mission.get("enemies", []):
			visible[enemy.id] = enemy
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
	# Changing procedural sky colours rebuilds radiance; daylight needs only 4 Hz.
	lighting_elapsed += delta
	if lighting_elapsed >= 0.25:
		lighting_elapsed = fmod(lighting_elapsed, 0.25)
		update_lighting(model.day_fraction())
	var pads := Input.get_connected_joypads()
	if not pads.is_empty():
		var stick := Vector2(
			Input.get_joy_axis(pads[0], JOY_AXIS_RIGHT_X),
			Input.get_joy_axis(pads[0], JOY_AXIS_RIGHT_Y)
		)
		if stick.length() > 0.18:
			look(
				stick * delta * 300,
				Settings.sensitivity,
				Settings.invert_look
			)
	var traversing: bool = (
		not model.movement.get("traversal", {}).get("route_id", "").is_empty()
		or not model.movement.get("ledge", {}).get("id", "").is_empty()
	)
	var visual_position: Vector2 = model.render_position()
	for id in actors:
		if id == model.self_id:
			actors[id].local_player = true
			var target := Vector3(visual_position.x, model.flight.x, visual_position.y)
			actors[id].position = target
			actors[id].operator_state = operator_state.duplicate()
			actors[id].operator_state.vertical_velocity = model.flight.y
			actors[id].ground_height = model.flight_ground
			actors[id].visible = not first_person or traversing
		else:
			actors[id].interpolate(Time.get_ticks_msec())
		var equipped: String = (
			combat_state.get("weapon", "ar4")
			if id == model.self_id
			else model.entities.get(id, {}).get("equipment", {}).get("weapon", "ar4")
		)
		for weapon in model.world.zones[0].get("training", {}).get("weapons", []):
			if weapon.id == equipped:
				actors[id].operator_state.weapon_class = weapon.class
	var focus := Vector3(
		visual_position.x,
		(
			(0.8 if traversing else 1.5)
			+ model.flight.x
			- (
				1.14
				if operator_state.get("prone", false)
				else 0.7
				if operator_state.get("slide", false)
				else 0.28 if operator_state.get("crouch", false) else 0.0
			)
		),
		visual_position.y
	)
	if not traversing:
		focus += Vector3(cos(yaw) * 0.4, 0, -sin(yaw) * 0.4)
	if not camera_focus_ready:
		camera_focus = focus
		camera_focus_ready = true
	else:
		camera_focus.x = focus.x
		camera_focus.z = focus.z
		camera_focus.y = lerpf(camera_focus.y, focus.y, 1 - exp(-delta * 24))
	focus = camera_focus
	if is_instance_valid(city):
		city.update_player(model.predicted, first_person, model.flight.x)
		city.update_surfaces(model.surfaces)
	if is_instance_valid(practice_range):
		var kind := "rifle"
		for weapon in model.zone.get("training", {}).get("weapons", []):
			if weapon.id == combat_state.get("weapon", "ar4"):
				kind = weapon.class
		practice_range.update_view(
			kind,
			first_person and not traversing,
			operator_state.get("aim", false),
			combat_state.get("loadout", {}),
			maxf(0.0, float(combat_ready_at - Time.get_ticks_msec()))
		)
	if is_instance_valid(practice_range):
		practice_range.update_actors(
			actors, model.entities, model.self_id, combat_state, first_person
		)
	var offset := Vector3(sin(yaw) * cos(pitch), -sin(pitch), cos(yaw) * cos(pitch)) * distance
	var view_angle: String = VIEW_MODES[view_mode]
	match view_angle:
		"behind":
			offset = Vector3(sin(yaw) * cos(pitch), -sin(pitch), cos(yaw) * cos(pitch)) * distance
		"front":
			# Facing the player: reverse the yaw so the operator faces the camera.
			var fy := yaw + PI
			offset = Vector3(sin(fy) * cos(pitch), pitch * .4, cos(fy) * cos(pitch)) * distance
		"left":
			offset = Vector3(cos(yaw) * cos(pitch), -sin(pitch) * .5, -sin(yaw) * cos(pitch)) * distance
		"right":
			offset = Vector3(-cos(yaw) * cos(pitch), -sin(pitch) * .5, sin(yaw) * cos(pitch)) * distance
		"overhead":
			offset = Vector3(sin(yaw) * .2, 14, cos(yaw) * .2)
	var desired := focus + offset
	if desired.y < 0.2:
		desired = focus.lerp(
			desired, clampf((focus.y - 0.2) / maxf(0.001, focus.y - desired.y), 0, 1)
		)
	if is_instance_valid(city):
		var query := PhysicsRayQueryParameters3D.create(focus, desired)
		query.hit_from_inside = true
		var hit := get_world_3d().direct_space_state.intersect_ray(query)
		if not hit.is_empty():
			desired = hit.position + hit.normal * 0.15
	camera.position = desired
	if view_angle == "overhead":
		camera.rotation_degrees = Vector3(-90, 0, 0)
		camera.position.x = focus.x
		camera.position.z = focus.z
	else:
		camera.look_at(focus)
	camera.fov = lerpf(
		camera.fov,
		(
			rad_to_deg(
				(
					2
					* atan(
						(
							tan(deg_to_rad(Settings.fov) / 2)
							/ (1.4 * float(combat_state.get("magnification", 1)))
						)
					)
				)
			)
			if operator_state.get("aim", false)
			else Settings.fov + 8.0 if operator_state.get("sprint", false) else Settings.fov
		),
		1 - exp(-delta * 14)
	)
	if first_person and not traversing:
		camera.position = Vector3(
			visual_position.x,
			(
				1.65
				+ model.flight.x
				- (
					0.7
					if operator_state.get("slide", false)
					else 0.28 if operator_state.get("crouch", false) else 0.0
				)
			),
			visual_position.y
		)
		var view_pitch := pitch
		if is_instance_valid(practice_range):
			view_pitch = clampf(pitch + practice_range.camera_recoil(), -1.4, 1.4)
		camera.look_at(
			camera.position
			+ Vector3(-sin(yaw) * cos(view_pitch), sin(view_pitch), -cos(yaw) * cos(view_pitch))
		)


func orbit(event: InputEvent, sensitivity: float = 1.0, invert: bool = false) -> void:
	if (
		event is InputEventMouseMotion
		and (
			Input.mouse_mode == Input.MOUSE_MODE_CAPTURED
			or Input.is_mouse_button_pressed(MOUSE_BUTTON_RIGHT)
		)
	):
		look(event.relative, sensitivity, invert)
	if event is InputEventMouseButton and event.pressed:
		if event.button_index == MOUSE_BUTTON_WHEEL_UP:
			distance = maxf(3, distance - 1)
		if event.button_index == MOUSE_BUTTON_WHEEL_DOWN:
			distance = minf(18, distance + 1)


func direction() -> Vector2:
	var move := Input.get_vector("move_left", "move_right", "move_forward", "move_back")
	# Physical movement stays available with Shift, aiming and mouse capture.
	var keyboard := Vector2(
		(
			float(Input.is_physical_key_pressed(KEY_D) or Input.is_physical_key_pressed(KEY_RIGHT))
			- float(Input.is_physical_key_pressed(KEY_A) or Input.is_physical_key_pressed(KEY_LEFT))
		),
		(
			float(Input.is_physical_key_pressed(KEY_S) or Input.is_physical_key_pressed(KEY_DOWN))
			- float(Input.is_physical_key_pressed(KEY_W) or Input.is_physical_key_pressed(KEY_UP))
		)
	)
	if keyboard.length() > 0:
		move = keyboard.limit_length()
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


func look(relative: Vector2, sensitivity: float = 1.0, invert: bool = false) -> void:
	var invert_y := -1.0 if invert else 1.0
	yaw -= relative.x * 0.005 * sensitivity
	pitch = clampf(pitch + relative.y * 0.005 * sensitivity * invert_y, -1.25, 0.6)


func receive_combat(state: Dictionary) -> void:
	combat_state = state
	combat_ready_at = Time.get_ticks_msec() + int(state.get("ready_ms", 0))
	if is_instance_valid(practice_range):
		practice_range.receive(state)
