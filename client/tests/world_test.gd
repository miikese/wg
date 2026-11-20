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
			"self_id": "me",
			"tick": 10,
			"last_seq": 0,
			"entities":
			[
				{"id": "me", "position": {"x": 0, "z": 0}},
				{
					"id": "other",
					"position": {"x": 2, "z": 0},
					"appearance_version": 1,
					"appearance": {"head": "cap"}
				}
			]
		}
	)
	assert(state.entities.me.pose.is_empty())
	state._merge_entity({"id": "other", "position": {"x": 2, "z": 0}, "pose": {"kind": "sit"}})
	assert(state.entities.other.pose.kind == "sit")
	state._merge_entity({"id": "other", "position": {"x": 2, "z": 0}, "pose": null})
	assert(
		state.entities.other.pose.is_empty(), "null standing pose must be safe for the input loop"
	)
	var direction := Vector2(1, 1)
	assert(state.predict(direction).seq == 1)
	assert(state.predicted.length() <= float(state.zone.speed) * 0.05 + 0.00001)
	state.predict(Vector2.RIGHT)
	state.apply(
		{
			"type": "delta",
			"zone_id": "hub",
			"tick": 14,
			"last_seq": 1,
			"updated":
			[
				{"id": "me", "position": {"x": 0.2, "z": 0}},
				{"id": "other", "position": {"x": 3, "z": 0}, "appearance_version": 1}
			]
		}
	)
	assert(state.pending.size() == 1)
	assert(absf(state.predicted.x - 0.5) < 0.00001)
	assert(state.entities.other.appearance.head == "cap")
	assert(not state.apply({"type": "delta", "zone_id": "hub", "tick": 9, "last_seq": 0}))
	state.apply(
		{
			"type": "delta",
			"zone_id": "hub",
			"tick": 15,
			"last_seq": 2,
			"updated":
			[
				{
					"id": "other",
					"position": {"x": 3, "z": 0},
					"appearance_version": 2,
					"appearance": {}
				}
			]
		}
	)
	assert(state.entities.other.appearance.is_empty())
	state.apply(
		{"type": "delta", "zone_id": "hub", "tick": 16, "last_seq": 2, "removed": ["other"]}
	)
	assert(not state.entities.has("other"))
	var house: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/houses/starter.json")
	)
	state.apply(
		{"type": "house", "action": "entered", "house": {"home_id": "home", "layout": house}}
	)
	state.predict(Vector2.RIGHT)
	var seq_before: int = state.seq
	state.apply(
		{
			"type": "snapshot",
			"zone_id": "house:home",
			"self_id": "me",
			"tick": 18,
			"last_seq": 2,
			"entities": [{"id": "me", "position": {"x": 0, "z": 0}}]
		}
	)
	assert(state.pending.is_empty() and state.seq == seq_before)
	assert(state.zone.speed == house.speed and state.predicted == Vector2.ZERO)
	assert(not state.apply({"type": "delta", "zone_id": "hub", "tick": 999, "last_seq": 3}))
	state.predicted = Vector2(8, 8)
	state.predict(Vector2(1, 1))
	assert(state.predicted == Vector2(8, 8))
	for index in range(100):
		state.predict(Vector2.RIGHT)
	assert(state.pending.size() == State.MAX_PENDING)
	state.stop_prediction()
	assert(state.pending.is_empty())
	var actor := Actor.new()
	actor.samples = [
		{"time": 1000, "position": Vector3.ZERO}, {"time": 1200, "position": Vector3(2, 0, 0)}
	]
	actor.interpolate(1350, 250)
	assert(actor.position.is_equal_approx(Vector3(1, 0, 0)))
	actor.interpolate(2000, 250)
	assert(actor.position == Vector3(2, 0, 0))
	actor.free()
	print("PASS movement bounds/ack replay/transfer/cache/interpolation/stalls")
	quit()
