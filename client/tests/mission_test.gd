extends SceneTree
const State = preload("res://scripts/game_state.gd")
const UI = preload("res://scripts/ui.gd")


func _initialize() -> void:
	var state := State.new()
	state.self_id = "me"
	var definition: Dictionary = state.definitions.first_delivery
	var objectives: Array = []
	for step in definition.steps:
		var progress: Dictionary = step.duplicate(true)
		progress.state = "available" if step.id == "collect" else "locked"
		objectives.append(progress)
	state.seq = 99
	state.pending = [{"seq": 99, "move": Vector2.RIGHT}]
	var mission := {
		"run_id": "run",
		"mission_id": definition.id,
		"lifecycle": "running",
		"tick": 1,
		"last_seq": 0,
		"position": {"x": 2, "z": 0},
		"role": "runner",
		"zone": definition.zone,
		"objectives": objectives,
		"remaining_ms": 10000,
		"time": {"fraction": 0.5, "day_length_ms": 20000}
	}
	state.apply({"type": "mission", "mission": mission})
	assert(state.seq == 0 and state.pending.is_empty() and state.entities.is_empty())
	assert(state.nearby_interaction() == "collect")
	state.predicted = Vector2(5, 5)
	assert(state.nearby_interaction().is_empty())
	# Compact group progress resolves the immutable server/content graph.
	var group: Dictionary = state.definitions.operation_blackout
	state.mission.mission_id = group.id
	state.mission.objectives = [{"id": group.steps[0].id, "state": "available", "required": 2}]
	assert(state.resolved_objectives()[0].has("position"))
	assert(state.resolved_objectives()[0].required == 2)
	state.mission = mission.duplicate(true)
	state.mission.participants = [{"character_id": "me", "downed": true}]
	assert(not state.can_move())
	state.apply({"type": "mission", "mission": {"lifecycle": "cleanup"}})
	assert(state.mission.is_empty() and state.zone_id.is_empty())
	assert(UI.uuid("00000000-0000-0000-0000-000000000001"))
	assert(not UI.uuid("bad") and not UI.uuid("00000000-0000-0000-0000-00000000000g"))
	assert(UI.clean_text("  Hello\n\tworld  ") == "Helloworld")
	assert(UI.clean_text("[b]hello[/b]") == "[b]hello[/b]")
	state.apply({"type": "house", "action": "home", "house": {"home_id": "own"}})
	state.apply({"type": "house", "action": "invited", "house": {"home_id": "guest"}})
	assert(state.home.home_id == "own" and state.house_invites.has("guest"))
	state.apply({"type": "house", "action": "entered", "house": {"home_id": "guest"}})
	assert(state.house_invites.is_empty() and state.house.home_id == "guest")
	print("PASS mission graph/role/proximity/downed/cleanup and UI UUID/plain-text validation")
	quit()
