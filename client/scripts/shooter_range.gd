extends Node3D
const WeaponModels = preload("res://scripts/weapon_models.gd")
const WeaponHandling = preload("res://scripts/weapon_handling.gd")
## Original practice silhouettes and weapon contours share authoritative content.
var targets: Dictionary = {}
var last_state: Dictionary = {}
var weapons: Dictionary = {}
var weapon_root: Node3D
var active_weapon := ""
var last_shots := 0
var shot_at := -1000
var report_audio: AudioStreamPlayer
var reports: Dictionary = {}
var profiles: Dictionary = {}
var attachments: Array = []
var build := ""
var third_views: Dictionary = {}
var grip_profiles: Dictionary = {}
var weapon_catalog: Array = []
var view_camera: Camera3D
var own_id := ""
var recoil_kick := 0.0
var recoil_recovery_ms := 120.0


func configure(zone: Dictionary, definitions: Dictionary, camera: Camera3D) -> void:
	view_camera = camera
	profiles = definitions
	attachments = zone.get("training", {}).get("attachments", [])
	weapon_catalog = zone.get("training", {}).get("weapons", [])
	grip_profiles = (
		JSON.parse_string(FileAccess.get_file_as_string("res://data/client_hub.json")).weapon_grips
	)
	var silhouette := PackedVector2Array(
		[
			Vector2(-0.035, -0.72),
			Vector2(-0.035, 0),
			Vector2(-0.27, 0),
			Vector2(-0.32, 0.5),
			Vector2(-0.42, 0.9),
			Vector2(-0.26, 1.05),
			Vector2(-0.14, 1.14),
			Vector2(-0.16, 1.37),
			Vector2(-0.1, 1.48),
			Vector2(0.1, 1.48),
			Vector2(0.16, 1.37),
			Vector2(0.14, 1.14),
			Vector2(0.26, 1.05),
			Vector2(0.42, 0.9),
			Vector2(0.32, 0.5),
			Vector2(0.27, 0),
			Vector2(0.035, 0),
			Vector2(0.035, -0.72)
		]
	)
	for target in zone.get("training", {}).get("targets", []):
		var shape := CSGPolygon3D.new()
		shape.polygon = silhouette
		shape.depth = 0.035
		shape.position = Vector3(target.x, target.y - 0.78, target.z)
		shape.material = _material(Color("343e3b"))
		add_child(shape)
		targets[target.id] = shape
		var label := Label3D.new()
		label.text = "%s / %d M" % [str(target.id).to_upper(), absf(target.z)]
		label.position.y = 1.7
		label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
		label.font_size = 24
		label.pixel_size = 0.006
		shape.add_child(label)
		var surface := SurfaceTool.new()
		surface.begin(Mesh.PRIMITIVE_LINES)
		for radius in [0.11, 0.22, 0.33]:
			for index in range(32):
				for angle in [index * TAU / 32.0, (index + 1) * TAU / 32.0]:
					surface.add_vertex(
						Vector3(cos(angle) * radius, sin(angle) * radius + 0.78, 0.05)
					)
		var sight := MeshInstance3D.new()
		sight.mesh = surface.commit()
		var paint := _material(Color("d8bc78"))
		paint.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		sight.material_override = paint
		shape.add_child(sight)
	weapon_root = Node3D.new()
	camera.add_child(weapon_root)
	for kind in profiles:
		var shape: Node3D = WeaponModels.create(profiles, attachments, kind, {})
		shape.visible = false
		weapon_root.add_child(shape)
		weapons[kind] = shape
	report_audio = AudioStreamPlayer.new()
	report_audio.volume_db = -20
	report_audio.max_polyphony = 4
	add_child(report_audio)
	for weapon in zone.get("training", {}).get("weapons", []):
		reports[weapon.id] = _report(weapon)


func _material(color: Color) -> StandardMaterial3D:
	var material := StandardMaterial3D.new()
	material.albedo_color = color
	material.metallic = 0.65
	material.roughness = 0.65
	return material


func _report(weapon: Dictionary) -> AudioStreamWAV:
	var stream := AudioStreamWAV.new()
	stream.format = AudioStreamWAV.FORMAT_16_BITS
	stream.mix_rate = 22050
	var duration := clampf(0.1 + weapon.interval_ms * 0.0001, 0.1, 0.25)
	var samples := int(duration * stream.mix_rate)
	var bytes := PackedByteArray()
	bytes.resize(samples * 2)
	var random := RandomNumberGenerator.new()
	random.seed = str(weapon.id).hash()
	var noise := 0.0
	for index in range(samples):
		var time := float(index) / stream.mix_rate
		noise = noise * 0.5 + random.randf_range(-1, 1) * 0.5
		var signal_value := (
			(sin(TAU * (160 - weapon.recoil * 25) * time) * 0.4 + noise * 0.6) * exp(-time * 32)
		)
		bytes.encode_s16(index * 2, int(signal_value * 16000))
	stream.data = bytes
	return stream


func _weapon_definition(id: String) -> Dictionary:
	for weapon in weapon_catalog:
		if str(weapon.get("id", "")) == id:
			return weapon
	return {}


func _process(delta: float) -> void:
	if recoil_kick == 0.0:
		return
	recoil_kick *= exp(-delta * 1000.0 / maxf(40.0, recoil_recovery_ms))
	if absf(recoil_kick) < 0.00001:
		recoil_kick = 0.0


func camera_recoil() -> float:
	return recoil_kick


func receive(state: Dictionary) -> void:
	last_state = state
	if int(state.shots) > last_shots:
		shot_at = Time.get_ticks_msec()
		var definition := _weapon_definition(str(state.get("weapon", "")))
		var handling := WeaponHandling.profile(definition)
		recoil_recovery_ms = float(handling.recoil_recovery_ms)
		recoil_kick = float(state.get("recoil", definition.get("recoil", 1.0))) * 0.008
		if reports.has(state.weapon):
			report_audio.stream = reports[state.weapon]
			report_audio.play()
		_own_fire_fx()
	last_shots = int(state.shots)
	for id in targets:
		var material: StandardMaterial3D = targets[id].material
		material.emission_enabled = id == state.get("hit", "")
		material.emission = Color("d6aa68")


func update_view(
	kind: String,
	first: bool,
	aiming: bool,
	loadout: Dictionary = {},
	ready_remaining_ms: float = 0.0
) -> void:
	if not profiles.has(kind):
		kind = "rifle"
	var build_key := JSON.stringify(loadout)
	if build_key != build:
		for child in weapon_root.get_children():
			child.queue_free()
		weapons.clear()
		weapons[kind] = WeaponModels.create(profiles, attachments, kind, loadout)
		weapon_root.add_child(weapons[kind])
		active_weapon = ""
		build = build_key
	weapon_root.visible = first and not (aiming and float(last_state.get("magnification", 1)) > 1)
	if active_weapon != kind:
		for key in weapons:
			weapons[key].visible = key == kind
		active_weapon = kind
	var definition := _weapon_definition(str(loadout.get("weapon", "")))
	var handling := WeaponHandling.profile(definition)
	var recoil := WeaponHandling.viewmodel_recoil(
		definition, float(Time.get_ticks_msec() - shot_at)
	)
	var lower := WeaponHandling.switch_lower(ready_remaining_ms, float(handling.switch_ms))
	weapon_root.position = Vector3(
		0.0 if aiming else 0.24, (-0.1 if aiming else -0.25) - lower, -0.48 + recoil
	)
	weapon_root.rotation.x = lower * 0.9


func _exit_tree() -> void:
	if is_instance_valid(weapon_root):
		weapon_root.queue_free()


func update_actors(
	actors: Dictionary, entities: Dictionary, self_id: String, state: Dictionary, first: bool
) -> void:
	own_id = self_id
	for id in actors:
		var equipment: Dictionary = (
			state.get("loadout", {"weapon": "ar4"})
			if id == self_id
			else entities.get(id, {}).get("equipment", {})
		)
		if equipment.is_empty():
			continue
		var kind := "rifle"
		for weapon in weapon_catalog:
			if weapon.id == equipment.weapon:
				kind = weapon.class
		var rig = actors[id].geometry
		if entities.get(id, {}).get("health", {}).get("dead", false):
			if third_views.has(id):
				third_views[id].node.visible = false
			continue
		var key := JSON.stringify(equipment)
		if not third_views.has(id) or third_views[id].key != key or third_views[id].rig != rig:
			if third_views.has(id) and is_instance_valid(third_views[id].node):
				third_views[id].node.queue_free()
			var node := WeaponModels.create(profiles, attachments, kind, equipment, "third")
			rig.add_child(node)
			third_views[id] = {"key": key, "rig": rig, "node": node}
		var node: Node3D = third_views[id].node
		var socket: Dictionary = rig.weapon_transform(grip_profiles[kind], kind)
		node.visible = (
			not socket.is_empty()
			and not (
				actors[id].operator_state.get("mode", "") in ["vault", "mantle", "climb", "hang"]
			)
			and not (id == self_id and first)
		)
		if not socket.is_empty():
			node.transform = socket.transform
		var handling: Dictionary = entities.get(id, {}).get("handling", {})
		var remaining := maxf(
			0, float(handling.get("reload_until", 0)) - Time.get_unix_time_from_system() * 1000
		)
		var duration := 2000.0
		for weapon in weapon_catalog:
			if weapon.id == equipment.weapon:
				duration = float(weapon.reload_ms)
		WeaponModels.animate_parts(
			node,
			1 - remaining / duration if remaining > 0 else 0.0,
			int(handling.get("fire_until", 0)) > int(Time.get_unix_time_from_system() * 1000)
		)
	for id in third_views.keys():
		if not actors.has(id):
			if is_instance_valid(third_views[id].node):
				third_views[id].node.queue_free()
			third_views.erase(id)


func receive_shot(event: Dictionary) -> void:
	var effects := _effects()
	effects.shot(event)
	var shooter := str(event.get("shooter", ""))
	if shooter != "" and shooter != own_id and third_views.has(shooter):
		var view: Dictionary = third_views[shooter]
		var model: Node3D = view.node
		if is_instance_valid(model) and model.visible:
			var socket := model.find_child("muzzle_socket", true, false)
			if socket != null:
				effects.muzzle(socket.global_position, -model.global_transform.basis.z)
			var port := model.find_child("ejection_port", true, false)
			if port != null and view_camera != null:
				effects.casing(port.global_position, view_camera.global_transform.basis.x)
	for surface in event.get("surfaces", []):
		if surface.get("broken", false):
			report_audio.stream = _report({"id": "glass", "interval_ms": 300, "recoil": -20})
			report_audio.play()
			break


func _effects() -> Node3D:
	var effects := get_node_or_null("BallisticEffects")
	if effects == null:
		effects = preload("res://scripts/ballistic_effects.gd").new()
		effects.name = "BallisticEffects"
		add_child(effects)
	return effects


## Self shot: flash and casing from the real sockets of whichever weapon model
## is on screen (third-person rig when visible, else the first-person
## viewmodel), with authored camera-space offsets before the GLB loads.
func _own_fire_fx() -> void:
	if view_camera == null:
		return
	var effects := _effects()
	var model := _self_weapon_model()
	var forward := -view_camera.global_transform.basis.z
	var muzzle := view_camera.global_transform * Vector3(0.24, -0.208, -1.2)
	var shell := view_camera.global_transform * Vector3(0.28, -0.215, -0.85)
	if model != null:
		var socket := model.find_child("muzzle_socket", true, false)
		if socket != null:
			muzzle = socket.global_position
			forward = -model.global_transform.basis.z
		var port := model.find_child("ejection_port", true, false)
		if port != null:
			shell = port.global_position
	effects.muzzle(muzzle, forward)
	effects.casing(shell, view_camera.global_transform.basis.x)


func _self_weapon_model() -> Node3D:
	if third_views.has(own_id):
		var view: Dictionary = third_views[own_id]
		var rig_view: Node3D = view.node
		if is_instance_valid(rig_view) and rig_view.visible:
			return rig_view
	if weapon_root != null and weapon_root.visible and weapons.has(active_weapon):
		var model: Node3D = weapons[active_weapon]
		if is_instance_valid(model):
			return model
	return null
