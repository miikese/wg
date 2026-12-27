extends Node3D
## Remote interpolation keeps a short sample history and freezes on stalls.
const Rig = preload("res://scripts/character_rig.gd")
## Position is rendered 250 ms in the past, so the fields that drive the legs
## have to be rendered there too. Otherwise the body turns, strafes and changes
## stance a quarter second before it moves and the legs visibly trail.
const LEG_FIELDS := [
	"mode",
	"ledge",
	"traversal",
	"crouch",
	"sprint",
	"slide",
	"dodge",
	"move",
	"vertical_velocity"
]

var samples: Array = []
var label: Label3D
var appearance_version := -1
var geometry
var operator_state: Dictionary = {}
var ground_height := 0.0
var authoritative_yaw := 0.0
var local_player := false
var animation_speed := 0.0
var _last_position := Vector3.ZERO
var _walk_time := 0.0
var _last_step_phase := 1.0
var _steps: Array = []
var _step_mark := CylinderMesh.new()
var _step_material := StandardMaterial3D.new()
var _step_audio: AudioStreamPlayer
var _step_audio_buffer := []


func _leg_state(state: Dictionary) -> Dictionary:
	var result := {}
	for field in LEG_FIELDS:
		if state.has(field):
			result[field] = state[field]
	return result


func _apply_leg_state(state: Dictionary) -> void:
	for field in LEG_FIELDS:
		if state.has(field):
			operator_state[field] = state[field]


func _blend_leg_state(first: Dictionary, second: Dictionary, weight: float) -> Dictionary:
	var result := first.duplicate()
	for field in LEG_FIELDS:
		if not second.has(field):
			continue
		if field == "move":
			result[field] = (first.get(field, Vector2.ZERO) as Vector2).lerp(
				second[field] as Vector2, weight
			)
		elif field == "vertical_velocity":
			result[field] = lerpf(float(first.get(field, 0)), float(second[field]), weight)
		elif weight >= 0.5 or not first.has(field):
			result[field] = second[field]
	return result


func _ready() -> void:
	geometry = Rig.new()
	add_child(geometry)
	label = Label3D.new()
	label.position.y = 2.1
	label.font_size = 32
	label.pixel_size = 0.0025
	label.visibility_range_begin = 1.5
	label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	add_child(label)
	_step_mark.top_radius = 0.11
	_step_mark.bottom_radius = 0.11
	_step_mark.height = 0.012
	_step_mark.radial_segments = 10
	_step_material.albedo_color = Color(0.5, 0.45, 0.35, 0.35)
	_step_material.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
	for _i in 10:
		var mark := MeshInstance3D.new()
		mark.mesh = _step_mark
		mark.material_override = _step_material
		mark.visible = false
		add_child(mark)
		_steps.append({"node": mark, "remaining": 0.0})
	_step_audio = AudioStreamPlayer.new()
	_step_audio.max_polyphony = 4
	_step_audio.volume_db = -18
	add_child(_step_audio)


## Procedurally generate a short soft "footstep" burst without shipping audio
## files: amplitude falls off over ~80 ms with a little noise.
func _step_noise() -> AudioStreamWAV:
	var buffer := PackedByteArray()
	buffer.resize(220 * 2)
	for i in 220:
		var envelope := 1.0 - float(i) / 220.0
		var sample := int(clampf(
			(fmod(float(i) * 37.0, 1.0) - 0.5) * 0.9 * envelope, -1.0, 1.0
		) * 16000.0)
		buffer.encode_s16(i * 2, sample)
	var stream := AudioStreamWAV.new()
	stream.format = AudioStreamWAV.FORMAT_16_BITS
	stream.mix_rate = 22050
	stream.stereo = false
	stream.data = buffer
	stream.loop_mode = AudioStreamWAV.LOOP_DISABLED
	return stream


func receive(entity: Dictionary) -> void:
	operator_state = preload("res://scripts/tactical_movement.gd").presentation(
		entity.get("movement", {})
	)
	# Server-published coarse AI state/animation hint for NPCs (guards and
	# civilians). Players never carry these fields, so companion/self rendering
	# is unaffected; NPC rigs use the exact hint so animation is data-driven.
	operator_state.ai_state = entity.get("ai_state", "")
	operator_state.anim_hint = entity.get("anim_hint", "")
	operator_state.pitch = float(entity.get("aim", {}).get("pitch", 0))
	var handling: Dictionary = entity.get("handling", {})
	operator_state.fire_until = int(handling.get("fire_until", 0))
	operator_state.reload_until = int(handling.get("reload_until", 0))
	operator_state.aim = handling.get("aim", false)
	operator_state.fire = (
		int(handling.get("fire_until", 0)) > int(Time.get_unix_time_from_system() * 1000)
	)
	operator_state.reload = (
		int(handling.get("reload_until", 0)) > int(Time.get_unix_time_from_system() * 1000)
	)
	operator_state.vertical_velocity = float(entity.get("flight", {}).get("velocity", 0))
	operator_state.dead = entity.get("health", {}).get("dead", false)
	ground_height = float(entity.get("flight", {}).get("ground", 0))
	authoritative_yaw = float(entity.get("yaw", rotation.y))
	operator_state.yaw = authoritative_yaw
	var velocity: Dictionary = entity.get("movement", {}).get("velocity", {})
	operator_state.move = Vector2(float(velocity.get("x", 0)), float(velocity.get("z", 0))).rotated(
		authoritative_yaw
	)
	label.text = entity.get("name", "Partner")
	label.visible = not local_player
	label.modulate = Color("e2eddf")
	var health: Dictionary = entity.get("health", {})
	if health.get("active", false):
		label.text += " / DOWN" if health.get("dead", false) else " / %d HP" % int(health.hp)
		label.modulate = (
			Color("ff967d")
			if health.get("dead", false)
			else (
				Color("ffc38b")
				if float(health.hp) / maxf(1, health.get("maximum", 100)) <= 0.3
				else Color("e2eddf")
			)
		)
	if entity.has("appearance") and int(entity.get("appearance_version", 0)) != appearance_version:
		appearance_version = int(entity.get("appearance_version", 0))
		geometry.apply(entity.appearance)
	var point := Vector3(
		float(entity.position.x),
		float(entity.get("flight", {}).get("height", 0)),
		float(entity.position.z)
	)
	var now := Time.get_ticks_msec()
	if samples.is_empty():
		position = point
		rotation.y = authoritative_yaw
		_last_position = point
	samples.append({"time": now, "position": point, "legs": _leg_state(operator_state)})
	while samples.size() > 8:
		samples.pop_front()


func interpolate(now_ms: int, delay_ms: int = 250) -> void:
	if samples.is_empty():
		return
	var target := now_ms - delay_ms
	while samples.size() > 2 and int(samples[1].time) <= target:
		samples.pop_front()
	var first: Dictionary = samples[0]
	if samples.size() == 1 or target <= int(first.time):
		position = first.position
		_apply_leg_state(first.get("legs", {}))
		return
	var second: Dictionary = samples[1]
	var weight := clampf(
		float(target - int(first.time)) / maxf(1, float(second.time - first.time)), 0, 1
	)
	position = first.position.lerp(second.position, weight)
	_apply_leg_state(_blend_leg_state(first.get("legs", {}), second.get("legs", {}), weight))


func _process(delta: float) -> void:
	geometry.rotation.z = lerpf(
		geometry.rotation.z,
		-PI / 2 if operator_state.get("dead", false) else 0.0,
		minf(1, delta * 9)
	)
	if operator_state.has("fire_until"):
		var now := int(Time.get_unix_time_from_system() * 1000)
		operator_state.fire = int(operator_state.fire_until) > now
		operator_state.reload = int(operator_state.reload_until) > now
	var displacement := position - _last_position
	displacement.y = 0
	var visual_height := 0.0
	var target_yaw := rotation.y if local_player else authoritative_yaw
	if displacement.length() > 0.001:
		target_yaw = atan2(-displacement.x, -displacement.z)
		_walk_time += delta * 9
		visual_height = absf(sin(_walk_time)) * 0.05
	if (
		operator_state.get("aim", false)
		or operator_state.get("fire", false)
		or operator_state.get("view_aligned", false)
	):
		target_yaw = float(operator_state.get("yaw", target_yaw))
	var traversal: bool = operator_state.get("mode", "") in ["vault", "mantle", "climb", "hang"]
	if traversal:
		target_yaw = authoritative_yaw
	# One whole-body turn per frame; strafing never pulls a shot away from its aim.
	rotation.y = (
		target_yaw
		if traversal or operator_state.get("fire", false)
		else lerp_angle(rotation.y, target_yaw, 1 - exp(-delta * 16))
	)
	if not geometry.operator_profile.get("procedural_offsets", true):
		visual_height = 0.0
	if (
		geometry.operator_profile.get("procedural_offsets", true)
		and operator_state.get("crouch", false)
		and position.y <= 0.01
	):
		visual_height -= 0.2 if operator_state.get("slide", false) else 0.22
	elif (
		geometry.operator_profile.get("procedural_offsets", true)
		and operator_state.get("prone", false)
		and position.y <= 0.01
	):
		# Prone lies flat: the server eye height is 0.36 m, so the visible body
		# drops almost to the ground rather than lowering a standing mesh.
		visual_height -= 1.14
	geometry.position.y = lerpf(geometry.position.y, visual_height, minf(1, delta * 12))
	# Snapshots arrive at 5 Hz behind a 250 ms interpolation delay, so raw frame
	# displacement flaps the gait thresholds and playback rate. Smooth and clamp
	# exactly like the browser client so both agree on the presented speed.
	var measured := displacement.length() / maxf(delta, 0.001)
	animation_speed += (minf(12.0, measured) - animation_speed) * (1.0 - exp(-delta * 12.0))
	geometry.animate(
		animation_speed,
		position.y > ground_height + 0.01,
		operator_state,
		position.y - ground_height
	)
	_footsteps(delta, measured)
	_last_position = position


## Emit a soft ground mark and step sound once per footfall while walking.
## Distance-limited and pooled so it stays cheap even in a busy town.
func _footsteps(delta: float, speed: float) -> void:
	var phase := sin(_walk_time)
	# Only while moving on the ground near the world floor.
	var grounded := position.y <= ground_height + 0.01
	if speed < 0.6 or not grounded or operator_state.get("dead", false):
		_last_step_phase = phase
		return
	if _last_step_phase >= 0.0 and phase < 0.0:
		for entry in _steps:
			if entry.remaining > 0.0:
				continue
			entry.node.position = position + Vector3(0, 0.012, 0)
			entry.node.rotation.y = randf() * TAU
			entry.node.visible = true
			entry.remaining = 1.4
			break
		var distance := 0.0
		if is_instance_valid(get_viewport()):
			var camera := get_viewport().get_camera_3d()
			if camera != null:
				distance = global_position.distance_to(camera.global_position)
		if distance < 28.0 or local_player:
			if _step_audio_buffer.is_empty():
				_step_audio_buffer.append(_step_noise())
			_step_audio.stream = _step_audio_buffer[0]
			_step_audio.play()
	_last_step_phase = phase
	for entry in _steps:
		entry.remaining -= delta
		if entry.remaining <= 0.0:
			entry.node.visible = false
