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
	assert(rig.animator.get_animation("walk").loop_mode == Animation.LOOP_LINEAR)
	assert(is_instance_valid(rig.upper_body))
	rig.animate(4.8, false, {"aim": true})
	assert(rig.animation == "aim")
	rig.animate(1.92, false, {"crouch": true})
	assert(rig.animation == "crouch")
	rig.animate(0, false, {"crouch": true})
	assert(rig.animation == "crouch_idle")
	rig.animate(7.2, false, {"sprint": true})
	assert(absf(rig.animator.speed_scale - 7.2 / float(rig.gait_speeds.sprint)) < 0.001)
	rig.animate(0, false, {"slide": true})
	assert(rig.animation == "slide")
	assert(absf(rig.animator.get_animation("slide").length - 0.75) < 0.03)
	rig.animate(4.8, true, {"crouch": true})
	assert(rig.animation == "jump")
	rig.apply({"top": "wardrobe/top/street_tee"})
	var painted := false
	for mesh_node in rig.operator.find_children("*", "MeshInstance3D", true, false):
		for surface in range(mesh_node.mesh.get_surface_count()):
			var source = mesh_node.mesh.surface_get_material(surface)
			if source.resource_name in ["operator_top", "warden_base"]:
				var override = mesh_node.get_surface_override_material(surface)
				assert(override != null and override != source)
				assert(override.albedo_color != source.albedo_color)
				painted = true
	assert(painted, "Owned outfit must recolour the imported operator")
	for index in range(5):
		await process_frame
	rig.queue_free()
	await process_frame
	print(
		"PASS licensed Warden loads, animates and preserves wardrobe textures in the native renderer"
	)
	quit()
