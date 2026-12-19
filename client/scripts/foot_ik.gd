extends SkeletonModifier3D
## Cosmetic support/planting. The server still owns capsule position and ground.
const Pose = preload("res://scripts/weapon_pose.gd")
var character: Node3D
var config: Dictionary = {}
var enabled_pose := false
var ground := 0.0
var plants: Dictionary = {}


func _process_modification() -> void:
	if not enabled_pose or not is_instance_valid(character):
		plants.clear()
		return
	var rig := get_skeleton()
	# A collinear knee has no bend plane of its own, so hand the solver the
	# direction the character faces (in skeleton space) to keep the knee
	# pointing forward instead of snapping sideways for a frame.
	var pole := rig.global_transform.basis.inverse() * (
		character.global_transform.basis * Vector3.FORWARD
	)
	for side in ["left", "right"]:
		var legs: Array = config.get("legs", {}).get(side, [])
		if legs.size() != 3:
			continue
		var foot := rig.find_bone(legs[2])
		if foot < 0:
			continue
		var point := rig.to_global(rig.get_bone_global_pose(foot).origin)
		var height := ground
		var query := PhysicsRayQueryParameters3D.create(
			point + Vector3.UP * 0.4, point - Vector3.UP * 0.65
		)
		var contact := character.get_world_3d().direct_space_state.intersect_ray(query)
		if not contact.is_empty():
			height = contact.position.y
		var target := point
		target.y = height + float(config.get("sole_height", 0.08))
		if (
			point.y > target.y + float(config.get("lift_height", 0.22))
			or absf(target.y - point.y) > float(config.get("max_adjust", 0.3))
		):
			plants.erase(side)
			continue
		if point.y <= target.y + float(config.get("plant_height", 0.08)):
			if (
				not plants.has(side)
				or point.distance_to(plants[side]) > float(config.get("max_step", 0.4))
			):
				plants[side] = target
			target.x = plants[side].x
			target.z = plants[side].z
		else:
			plants.erase(side)
			target.y = maxf(point.y, target.y)
		var profile := {
			"bones": {"arm_" + side: legs[0], "forearm_" + side: legs[1], "hand_" + side: legs[2]},
			"grip_bones": {side: legs[2]}
		}
		Pose._solve_arm(rig, profile, side, rig.to_local(target), true, pole)
