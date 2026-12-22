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
	# World-locking a moving foot makes it stick through toe-off and snap when
	# the swing threshold releases it. While moving, keep the authored
	# (symmetric) horizontal stride and only correct ground height; stationary
	# feet still lock to one plant.
	var moving := float(character.get("current_speed")) > 0.3
	if moving:
		plants.clear()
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
		var support := height + float(config.get("sole_height", 0.08))
		var above := point.y - support
		var lift := float(config.get("lift_height", 0.22))
		var plant_height := float(config.get("plant_height", 0.02))
		if above > lift or absf(support - point.y) > float(config.get("max_adjust", 0.3)):
			plants.erase(side)
			continue
		# Above the small contact tolerance the foot is swinging: release its
		# plant and leave the authored pose alone instead of pinning it down.
		if above > plant_height:
			plants.erase(side)
			continue
		# Ease the vertical correction to zero as the foot lifts off, so the
		# handoff from support to authored swing has no height pop.
		target.y = support
		if above > 0.0:
			target.y = point.y + (support - point.y) * (1.0 - above / maxf(0.0001, plant_height))
		if moving:
			target.x = point.x
			target.z = point.z
		else:
			if (
				not plants.has(side)
				or point.distance_to(plants[side]) > float(config.get("max_step", 0.4))
			):
				plants[side] = target
			target.x = plants[side].x
			target.z = plants[side].z
		var upper := rig.find_bone(legs[0])
		var lower := rig.find_bone(legs[1])
		var ankle := rig.get_bone_parent(foot)
		if upper >= 0 and lower >= 0 and ankle >= 0:
			var a := rig.get_bone_global_pose(upper).origin
			var b := rig.get_bone_global_pose(lower).origin
			var c := rig.get_bone_global_pose(ankle).origin
			var f := rig.get_bone_global_pose(foot).origin
			var adjusted := rig.to_local(target) - (f - c)
			var reach := a.distance_to(b) + b.distance_to(c)
			if a.distance_to(adjusted) > reach - 0.01:
				plants.erase(side)
				continue
		var profile := {
			"bones": {"arm_" + side: legs[0], "forearm_" + side: legs[1], "hand_" + side: legs[2]},
			"grip_bones": {side: legs[2]}
		}
		Pose._solve_arm(rig, profile, side, rig.to_local(target), true, pole)
