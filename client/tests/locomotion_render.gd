extends SceneTree
const Rig = preload("res://scripts/character_rig.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var rig := Rig.new()
	root.add_child(rig)
	await process_frame
	var skeleton: Skeleton3D = rig.operator_skeleton
	var indices: Array = []
	for index in skeleton.get_bone_count():
		for prefix in rig.operator_profile.lower_body:
			if prefix in skeleton.get_bone_name(index):
				indices.append(index)
	assert(indices.size() > 2)
	rig.animate(4.8, false, {"fire": true, "move": Vector2.UP, "weapon_class": "rifle"})
	var changed := false
	var previous: Array = []
	for frame in 20:
		rig.animator.advance(0.05)
		await process_frame
		var pose: Array = []
		for index in indices:
			pose.append(skeleton.get_bone_pose_rotation(index))
		if not previous.is_empty():
			for index in pose.size():
				if pose[index].angle_to(previous[index]) > 0.025:
					changed = true
		previous = pose
	assert(changed, "Native firing froze licensed leg animation")
	rig.queue_free()
	print("PASS native licensed lower-body movement remains animated while firing")
	quit()
