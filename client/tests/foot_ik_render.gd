extends SceneTree
const Rig = preload("res://scripts/character_rig.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var rig := Rig.new()
	root.add_child(rig)
	var ground := StaticBody3D.new()
	var collider := CollisionShape3D.new()
	var box := BoxShape3D.new()
	box.size = Vector3(3, 0.1, 3)
	collider.shape = box
	ground.add_child(collider)
	ground.position.y = 0.05
	root.add_child(ground)
	rig.animate(0, false, {"ground": 0.0})
	for frame in range(15):
		await process_frame
	rig.foot_ik._process_modification()
	for side in ["left", "right"]:
		var foot: int = rig.operator_skeleton.find_bone(rig.foot_ik.config.legs[side][2])
		var point: Vector3 = rig.operator_skeleton.to_global(
			rig.operator_skeleton.get_bone_global_pose(foot).origin
		)
		assert(absf(point.y - 0.18) < 0.035, "%s foot support %f" % [side, point.y])
		assert(rig.foot_ik.plants.has(side))
	rig.animate(4, true)
	rig.foot_ik._process_modification()
	assert(rig.foot_ik.plants.is_empty())
	rig.queue_free()
	ground.queue_free()
	await process_frame
	print("PASS native two-bone foot support/planting on raised collision and airborne release")
	quit()
