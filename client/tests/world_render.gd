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
	assert(view.stage.get_child_count() > 2)
	assert(view.city.rooms.size() == state.zone.building_ids.size())
	assert(view.city.records.has("box:solid"))
	assert(view.practice_range.targets.size() == state.zone.training.targets.size())
	for index in range(10):
		await process_frame
	view.update_lighting(0.5)
	assert(view.sun.light_energy > 1)
	assert(view.sky_material.sky_top_color.is_equal_approx(Color("4388b5")))
	await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://phase9-hub.png")
	state.set_clock({"fraction": 0.0, "day_length_ms": 1440000})
	view.update_lighting(0)
	assert(view.sun.light_energy == 0)
	assert(view.sky_material.sky_top_color.is_equal_approx(Color("081329")))
	await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://phase9-night.png")
	state.apply(
		{
			"type": "delta",
			"zone_id": "hub",
			"tick": 11,
			"last_seq": 0,
			"self_position": {"x": 0, "z": 0},
			"self_flight": {"height": 0.9, "velocity": 0},
			"updated":
			[
				{
					"id": "me",
					"position": {"x": 0, "z": 0},
					"flight": {"height": 0.9, "velocity": 0}
				},
				{
					"id": "other",
					"position": {"x": 2, "z": 0},
					"flight": {"height": 0.9, "velocity": 0}
				}
			]
		}
	)
	view.sync_entities()
	for index in range(10):
		await process_frame
	view.actors.other.interpolate(Time.get_ticks_msec(), 0)
	assert(view.actors.me.position.y > 0.6)
	assert(absf(view.actors.other.position.y - 0.9) < 0.00001)
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://jump-hub.png")
	print("PASS graphical hub/two actors/camera/server-clock lighting/local and remote jumps")
	quit()
