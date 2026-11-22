extends SceneTree
const State = preload("res://scripts/game_state.gd")
const Actor = preload("res://scripts/actor.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var state := State.new()
	state.apply(
		{
			"type": "snapshot",
			"zone_id": "hub",
			"self_id": "self",
			"tick": 0,
			"last_seq": 0,
			"entities": [{"id": "self", "position": {"x": 0, "z": 0}}]
		}
	)
	var intent := state.predict(Vector2.RIGHT, true)
	assert(intent.jump and intent.seq == 1)
	assert(absf(state.flight.x - 0.3775) < 0.00001)
	state.predict(Vector2.RIGHT)
	state.apply(
		{
			"type": "delta",
			"zone_id": "hub",
			"tick": 1,
			"last_seq": 1,
			"self_position": {"x": 0.3, "z": 0},
			"self_flight": {"height": 0.275, "velocity": 5}
		}
	)
	assert(state.pending.size() == 1)
	assert(absf(state.flight.x - 0.5025) < 0.00001)
	var flight := Vector2.ZERO
	for tick in range(20):
		flight = state.advance_flight(flight, tick < 10)
		if tick == 5:
			assert(absf(flight.x - 1.59) < 0.00001)
	assert(flight == Vector2.ZERO)
	var actor := Actor.new()
	actor.samples = [
		{"time": 1000, "position": Vector3(0, 0.2, 0)},
		{"time": 1200, "position": Vector3(0, 0.8, 0)}
	]
	actor.interpolate(1350, 250)
	assert(absf(actor.position.y - 0.5) < 0.00001)
	actor.free()
	state.apply(
		{
			"type": "snapshot",
			"zone_id": "hub",
			"self_id": "self",
			"tick": 20,
			"last_seq": 2,
			"entities": [{"id": "self", "position": {"x": 0, "z": 0}}]
		}
	)
	assert(state.flight == Vector2.ZERO and state.pending.is_empty())
	print("PASS jump input/arc/landing/ack replay/remote height/transfer")
	quit()
