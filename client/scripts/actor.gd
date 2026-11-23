extends Node3D
## Remote interpolation keeps a short sample history and freezes on stalls.
const Rig = preload("res://scripts/character_rig.gd")

var samples: Array = []
var label: Label3D
var appearance_version := -1
var geometry
var operator_state: Dictionary = {}
var ground_height := 0.0
var authoritative_yaw := 0.0
var local_player := false
var _last_position := Vector3.ZERO
var _walk_time := 0.0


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


func receive(entity: Dictionary) -> void:
	operator_state = preload("res://scripts/tactical_movement.gd").presentation(
		entity.get("movement", {})
	)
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
	samples.append({"time": now, "position": point})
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
		return
	var second: Dictionary = samples[1]
	var weight := clampf(
		float(target - int(first.time)) / maxf(1, float(second.time - first.time)), 0, 1
	)
	position = first.position.lerp(second.position, weight)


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
	geometry.position.y = lerpf(geometry.position.y, visual_height, minf(1, delta * 12))
	geometry.animate(
		displacement.length() / maxf(delta, 0.001),
		position.y > ground_height + 0.01,
		operator_state
	)
	_last_position = position
