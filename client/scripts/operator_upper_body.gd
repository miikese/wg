extends SkeletonModifier3D
const WeaponPose = preload("res://scripts/weapon_pose.gd")
## Apply imported arm/torso tracks after locomotion, without replacing leg poses.
var animator: AnimationPlayer
var action := ""
var elapsed := 0.0
var weight := 0.0
var desired := 0.0
var bone_prefixes: Array = []
var profile: Dictionary = {}
var character: Node3D
var weapon_class := ""
var palms: Dictionary = {}
var carrying := false
var grips: Dictionary = {}
var holds: Dictionary = {}
var state: Dictionary = {}
var weapon_socket: Dictionary = {}


func select(value: String) -> void:
	if action != value and not value.is_empty():
		elapsed = 0.0
	if not value.is_empty():
		action = value
	desired = 0.0 if value.is_empty() else 1.0


func _process(delta: float) -> void:
	elapsed += delta
	weight = lerpf(weight, desired, 1.0 - exp(-delta * 15.0))


func _process_modification() -> void:
	_apply_action()
	if not state.get("ledge", {}).get("id", "").is_empty():
		WeaponPose.grip_ledge(get_skeleton(), profile, state.ledge)
		weapon_socket = {}
	elif state.get("mode", "") in ["climb", "vault", "mantle"]:
		weapon_socket = {}
	elif grips.has(weapon_class) and holds.has(weapon_class) and is_instance_valid(character):
		var transform := WeaponPose.hold(
			get_skeleton(), profile, character, holds[weapon_class], state
		)
		WeaponPose.solve_weapon(get_skeleton(), profile, character, grips[weapon_class], transform)
		weapon_socket = {"transform": transform}
	if is_instance_valid(character):
		palms = WeaponPose.points(get_skeleton(), profile, character)


func _apply_action() -> void:
	if weight < 0.001 or not is_instance_valid(animator) or not animator.has_animation(action):
		return
	var rig := get_skeleton()
	var clip := animator.get_animation(action)
	var sample := minf(elapsed, maxf(0.0, clip.length - 0.001))
	if action in ["aim", "ads", "fire"]:
		sample = fmod(elapsed, maxf(0.01, clip.length))
	for track in range(clip.get_track_count()):
		if clip.track_get_type(track) != Animation.TYPE_ROTATION_3D:
			continue
		var path := clip.track_get_path(track)
		if path.get_subname_count() == 0:
			continue
		var bone_name: String = path.get_subname(0)
		if not (
			bone_prefixes.any(func(prefix): return bone_name.begins_with(prefix))
			or bone_name in ["spine", "head"]
			or bone_name.begins_with("arm_")
			or bone_name.begins_with("forearm_")
			or bone_name.begins_with("hand_")
		):
			continue
		if (
			carrying
			and not profile.get("carry_prefixes", []).any(
				func(prefix): return bone_name.begins_with(prefix)
			)
		):
			continue
		var bone := rig.find_bone(bone_name)
		if bone < 0:
			continue
		var target := clip.rotation_track_interpolate(track, sample)
		rig.set_bone_pose_rotation(bone, rig.get_bone_pose_rotation(bone).slerp(target, weight))
