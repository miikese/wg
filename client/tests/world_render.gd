extends SceneTree
const State = preload("res://scripts/game_state.gd")
const View = preload("res://scripts/world_view.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var state := State.new()
	state.apply(
		{
			"type": "snapshot",
			"zone_id": "hub",
			"self_id": "me",
			"tick": 10,
			"last_seq": 0,
			"entities":
			[
				{"id": "me", "name": "You", "position": {"x": 0, "z": 0}},
				{"id": "other", "name": "Friend", "position": {"x": 2, "z": 0}}
			]
		}
	)
	var view := View.new()
	view.model = state
	root.add_child(view)
	view.sync_entities()
	assert(view.actors.size() == 2)
	assert(view.stage.get_child_count() > 10)
	for index in range(10):
		await process_frame
	view.update_lighting(0.5)
	assert(view.sun.light_energy > 1 and view.windows.size() > 0)
	assert(view.windows[0].emission_energy_multiplier == 0)
	await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://phase9-hub.png")
	state.set_clock({"fraction": 0.0, "day_length_ms": 1440000})
	view.update_lighting(0)
	assert(view.sun.light_energy == 0)
	assert(view.windows[0].emission_energy_multiplier > 2)
	await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://phase9-night.png")
	print("PASS graphical hub/two actors/camera/server-clock sun/sky/window lighting")
	quit()
