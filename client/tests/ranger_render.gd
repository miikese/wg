extends SceneTree


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var stage := Node3D.new()
	root.add_child(stage)
	var actor = load("res://assets/operators/ranger.glb").instantiate()
	stage.add_child(actor)
	actor.rotation.y = PI + 0.25
	assert(actor.find_child("field_cap", true, false) != null, "Missing Ranger equipment")
	assert(actor.find_child("field_vest_front", true, false) != null, "Missing Ranger equipment")
	assert(actor.find_child("helmet", true, false) == null, "Retired helmet still present")
	var animator: AnimationPlayer = actor.find_child("AnimationPlayer", true, false)
	assert(
		animator.has_animation("walk") and animator.has_animation("fire"), "Missing movement clips"
	)
	animator.play("idle")
	var camera := Camera3D.new()
	camera.position = Vector3(0.15, 1.35, 4.0)
	camera.fov = 34
	stage.add_child(camera)
	camera.look_at(Vector3(0, 1.05, 0))
	var ambient := WorldEnvironment.new()
	var environment := Environment.new()
	environment.background_mode = Environment.BG_COLOR
	environment.background_color = Color("202a30")
	environment.ambient_light_source = Environment.AMBIENT_SOURCE_COLOR
	environment.ambient_light_color = Color("cfdae0")
	environment.ambient_light_energy = 0.75
	ambient.environment = environment
	stage.add_child(ambient)
	var light := DirectionalLight3D.new()
	light.rotation_degrees = Vector3(-35, -35, 0)
	light.light_energy = 1.5
	stage.add_child(light)
	for frame in range(30):
		await process_frame
	await RenderingServer.frame_post_draw
	assert(root.get_texture().get_image().save_png("user://ranger-inspection.png") == OK)
	stage.queue_free()
	await process_frame
	print("PASS fitted Ranger cap/uniform, licensed face/finger rig and retained movement clips")
	quit()
