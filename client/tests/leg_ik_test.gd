extends SceneTree
## The shipped leg chain hangs the foot off an ankle bone under the skeleton
## root, with the toe as a sibling of the foot. Solving only the foot therefore
## shears it away from its toe and leaves the shin pointing at an ankle that never
## moved. This drives the solver to a raised target and requires the whole foot
## unit to travel together with the shin still connected to the ankle.
##
## The model is loaded straight from the shipped GLB rather than through
## CharacterRig: the solver is what is under test, and tearing a rig wrapper
## down under the headless dummy renderer emits an unrelated mesh teardown
## error that the check harness treats as a failure.
const Pose = preload("res://scripts/weapon_pose.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var imported: Resource = load("res://assets/operators/ranger.glb")
	assert(imported is PackedScene, "operator GLB must load")
	var model: Node = (imported as PackedScene).instantiate()
	root.add_child(model)
	var rigs: Array = model.find_children("*", "Skeleton3D", true, false)
	assert(not rigs.is_empty(), "operator skeleton must load")
	var skeleton: Skeleton3D = rigs[0]
	var profile := {
		"bones": {
			"arm_left": "thigh.L",
			"forearm_left": "shin.L",
			"hand_left": "foot.L"
		},
		"grip_bones": {"left": "foot.L"}
	}
	var foot := skeleton.find_bone("foot.L")
	var ankle := skeleton.find_bone("ankle.L")
	var toe := skeleton.find_bone("toe.L")
	var shin := skeleton.find_bone("shin.L")
	assert(
		foot >= 0 and ankle >= 0 and toe >= 0 and shin >= 0,
		"leg chain bones must exist"
	)
	skeleton.force_update_all_bone_transforms()
	var foot_before: Vector3 = skeleton.get_bone_global_pose(foot).origin
	var ankle_before: Vector3 = skeleton.get_bone_global_pose(ankle).origin
	var toe_before: Vector3 = skeleton.get_bone_global_pose(toe).origin
	var knee_before: Vector3 = skeleton.get_bone_global_pose(shin).origin
	var reach: float = knee_before.distance_to(ankle_before)
	assert(reach > 0.2, "lower leg reach %f must be a real limb length" % reach)
	# Raise and push the foot forward, staying inside the limb's reach.
	var delta := Vector3(0.0, 0.14, 0.08)
	Pose._solve_arm(skeleton, profile, "left", foot_before + delta, true, Vector3.FORWARD)
	var foot_after: Vector3 = skeleton.get_bone_global_pose(foot).origin
	var ankle_after: Vector3 = skeleton.get_bone_global_pose(ankle).origin
	var toe_after: Vector3 = skeleton.get_bone_global_pose(toe).origin
	var knee_after: Vector3 = skeleton.get_bone_global_pose(shin).origin
	var tolerance := 0.01
	assert(
		(foot_after - foot_before).distance_to(delta) < tolerance,
		"foot must reach the target, moved %s wanted %s"
		% [str(foot_after - foot_before), str(delta)]
	)
	assert(
		(ankle_after - ankle_before).distance_to(delta) < tolerance,
		"ankle must travel with the foot, moved %s wanted %s"
		% [str(ankle_after - ankle_before), str(delta)]
	)
	assert(
		(toe_after - toe_before).distance_to(delta) < tolerance,
		"toe must stay attached to the foot, moved %s wanted %s"
		% [str(toe_after - toe_before), str(delta)]
	)
	var connected: float = knee_after.distance_to(ankle_after)
	assert(
		absf(connected - reach) < tolerance,
		"shin must still meet the ankle: %f vs authored %f" % [connected, reach]
	)
	model.free()
	await process_frame
	print(
		"PASS native leg IK moves foot, toe and ankle as one unit with the shin connected"
	)
	quit()
