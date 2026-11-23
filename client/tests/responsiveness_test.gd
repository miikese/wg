extends SceneTree
const Cadence = preload("res://scripts/input_cadence.gd")
const State = preload("res://scripts/game_state.gd")
const Surface = preload("res://scripts/world_surface.gd")


func _initialize() -> void:
	var cadence := Cadence.new()
	var sent := 0
	for frame in 60:
		if cadence.ready(roundi(frame * 1000.0 / 60)):
			sent += 1
	assert(sent == 20, "60 Hz controls must not triple authoritative movement")
	assert(cadence.ready(5000))
	assert(not cadence.ready(5000), "Physics catch-up must not burst network inputs")
	assert(not cadence.ready(5049))
	assert(cadence.ready(5050))
	var surface := Surface.new()
	surface.stretch_shrink = 1
	surface.sample(10, 2)
	assert(surface.stretch_shrink == 2)
	for index in 10:
		surface.sample(10, 2)
	assert(surface.stretch_shrink == 3, "Resolution must remain bounded")
	for index in 6:
		surface.sample(60, 2)
	assert(surface.stretch_shrink == 2, "Stable rendering restores resolution gradually")
	surface.sample(40, 2)
	assert(surface.stretch_shrink == 2, "A scene above the gameplay FPS floor must retain clarity")
	surface.free()
	var state := State.new()
	state.zone_id = "hub"
	state.zone = {"speed": 6, "bounds": {"min": {"x": -10, "z": -10}, "max": {"x": 10, "z": 10}}}
	state.collision.configure(state.zone)
	state.movement = {"velocity": {"x": 6, "z": 0}}
	state.predicted_at = 1000
	assert(state.render_position(1000) == Vector2.ZERO)
	assert(state.render_position(1025).distance_to(Vector2(0.15, 0)) < 0.00001)
	assert(state.render_position(1050).distance_to(Vector2(0.3, 0)) < 0.00001)
	assert(state.render_position(9000) == state.render_position(1050))
	assert(state.predicted == Vector2.ZERO and state.seq == 0 and state.pending.is_empty())
	state.zone.colliders = [
		{
			"shape": "box",
			"position": {"x": 0.5, "z": 0},
			"size": {"x": 0.02, "z": 4},
			"height": 2,
			"yaw": 0
		}
	]
	state.collision.configure(state.zone)
	assert(state.render_position(1050).x <= 0.090001, "Visual motion must respect thin walls")
	state.flight.x = 1
	assert(state.render_position(1050) == state.predicted)
	state.flight.x = 0
	state.public_self = {"health": {"dead": true}}
	assert(state.render_position(1050) == state.predicted)
	state.public_self = {}
	state.zone.colliders = []
	state.collision.configure(state.zone)
	var previous := state.render_position()
	state._reconcile(0, Vector2.ZERO, {}, {"mode": "run", "velocity": {"x": 6, "z": 0}})
	assert(state.render_position(state.predicted_at).distance_to(previous) < 0.00001)
	state._reconcile(0, Vector2(5, 0), {}, {"mode": "idle", "velocity": {"x": 0, "z": 0}})
	assert(state.render_position(state.predicted_at) == Vector2(5, 0))
	print("PASS 60 Hz controls, 20 Hz bounded input cadence and collision-safe visual motion")
	quit()
