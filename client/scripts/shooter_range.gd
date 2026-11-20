extends Node3D
## Original practice silhouettes and weapon contours share authoritative content.
var targets: Dictionary = {}
var weapons: Dictionary = {}
var weapon_root: Node3D
var active_weapon := ""
var last_shots := 0
var shot_at := -1000
var report_audio: AudioStreamPlayer
var reports: Dictionary = {}


func configure(zone: Dictionary, profiles: Dictionary, camera: Camera3D) -> void:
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
		var profile := PackedVector2Array()
		for point in profiles[kind]:
			profile.append(Vector2(point[0], point[1]))
		var shape := CSGPolygon3D.new()
		shape.polygon = profile
		shape.depth = 0.065
		shape.rotation.y = PI / 2
		shape.material = _material(Color("3e4747"))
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


func receive(state: Dictionary) -> void:
	if int(state.shots) > last_shots:
		shot_at = Time.get_ticks_msec()
		if reports.has(state.weapon):
			report_audio.stream = reports[state.weapon]
			report_audio.play()
	last_shots = int(state.shots)
	for id in targets:
		var material: StandardMaterial3D = targets[id].material
		material.emission_enabled = id == state.get("hit", "")
		material.emission = Color("d6aa68")


func update_view(kind: String, first: bool, aiming: bool) -> void:
	if not weapons.has(kind):
		kind = "rifle"
	weapon_root.visible = first
	if active_weapon != kind:
		for key in weapons:
			weapons[key].visible = key == kind
		active_weapon = kind
	var recoil := maxf(0, 1 - float(Time.get_ticks_msec() - shot_at) / 130.0) * 0.05
	weapon_root.position = Vector3(0 if aiming else 0.24, -0.1 if aiming else -0.25, -0.48 + recoil)


func _exit_tree() -> void:
	if is_instance_valid(weapon_root):
		weapon_root.queue_free()
