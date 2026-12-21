extends SceneTree
## Reload must not spin the operator around. Retargeted clips used to carry the
## rest-bind root rotation — 180 degrees away from every authored clip — so the
## whole character turned his back while reloading and snapped back afterwards.
## Check the shipped Godot asset's reload root track against idle over time.
const TOLERANCE_DEG := 1.5


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var imported: Resource = load("res://assets/operators/ranger.glb")
	assert(imported is PackedScene, "operator GLB must load")
	var model: Node = (imported as PackedScene).instantiate()
	root.add_child(model)
	var animator: AnimationPlayer = model.find_child("AnimationPlayer", true, false)
	assert(animator != null, "operator animation player must exist")
	for clip_name in ["idle", "reload"]:
		assert(animator.has_animation(clip_name), "missing clip " + clip_name)
	var idle: Animation = animator.get_animation("idle")
	var reload: Animation = animator.get_animation("reload")
	var idle_track := _origin_track(idle)
	var reload_track := _origin_track(reload)
	assert(idle_track >= 0 and reload_track >= 0, "origin rotation track must exist")
	var reference: Quaternion = idle.rotation_track_interpolate(idle_track, 0.0)
	for index in range(25):
		var time: float = reload.length * float(index) / 24.0
		var value: Quaternion = reload.rotation_track_interpolate(reload_track, time)
		var angle := rad_to_deg(2.0 * acos(absf(clampf(reference.dot(value), -1.0, 1.0))))
		assert(
			angle <= TOLERANCE_DEG,
			"reload root turns %.1f deg from idle at t=%.2f" % [angle, time]
		)
	model.free()
	await process_frame
	print("PASS reload root rotation stays aligned with idle (%.1f deg tolerance)" % TOLERANCE_DEG)
	quit()


func _origin_track(clip: Animation) -> int:
	for track in range(clip.get_track_count()):
		if clip.track_get_type(track) != Animation.TYPE_ROTATION_3D:
			continue
		var path := clip.track_get_path(track)
		if path.get_subname_count() > 0 and path.get_subname(0) == "origin":
			return track
	return -1
