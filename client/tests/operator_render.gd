extends SceneTree
const Rig = preload("res://scripts/character_rig.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var rig := Rig.new()
	root.add_child(rig)
	await process_frame
	assert(is_instance_valid(rig.operator) and is_instance_valid(rig.animator))
	assert(rig.animator.has_animation("walk") and rig.animator.has_animation("reload"))
	rig.animate(4.8, false, {"aim": true})
	assert(rig.animation == "aim")
	for index in range(5):
		await process_frame
	rig.queue_free()
	await process_frame
	print("PASS original skinned operator loads with animated aiming in the native renderer")
	quit()
