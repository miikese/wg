extends SceneTree
const Net = preload("res://scripts/net_client.gd")
const State = preload("res://scripts/game_state.gd")
var clients: Array = []
var states: Array = []
var observed: Array = []


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "")
	for index in 2:
		var net := Net.new()
		root.add_child(net)
		var result: Dictionary = await net.authenticate(
			"tactical" + suffix + str(index) + "@example.com", "tactical-native-test-password", true
		)
		assert(result.ok, str(result))
		result = await net.request(
			"/api/v1/characters", {"name": "T" + suffix + str(index)}, HTTPClient.METHOD_POST
		)
		assert(result.ok, str(result))
		net.character = result
		var state := State.new()
		net.frame_received.connect(
			func(frame: Dictionary):
				state.apply(frame)
				if frame.get("type", "") == "delta":
					for entity in frame.get("added", []) + frame.get("updated", []):
						observed.append(
							{"id": entity.id, "mode": entity.get("movement", {}).get("mode", "")}
						)
		)
		clients.append(net)
		states.append(state)
		var content: Dictionary = await net.request("/api/v1/play/content")
		assert(content.ok)
		state.world = content.world
		net.connect_world()
	var deadline := Time.get_ticks_msec() + 10000
	while (
		(states[0].entities.size() < 2 or states[1].entities.size() < 2)
		and Time.get_ticks_msec() < deadline
	):
		await process_frame
	assert(states[1].entities.has(states[0].self_id))
	print("NATIVE_CHARACTER " + states[0].self_id)
	await _hold(Vector2.UP, {"stance": "run"}, 40)
	assert(float(states[0].entities[states[0].self_id].position.z) < -7)
	await _hold(Vector2.ZERO, {"stance": "run"}, 12)
	assert(State.vector(states[0].movement.velocity).length() < 0.001)
	await _hold(Vector2.UP, {"stance": "sprint"}, 20)
	await _hold(Vector2.UP, {"stance": "crouch"}, 20)
	await _hold(Vector2.ZERO, {"stance": "run"}, 10)
	for direction in [Vector2.LEFT, Vector2.RIGHT]:
		await _hold(
			Vector2.ZERO, {"stance": "run", "dodge": State.TacticalMovement.packed(direction)}, 1
		)
		await _hold(Vector2.ZERO, {"stance": "run"}, 28)
	for mode in ["run", "sprint", "slide", "dodge"]:
		var seen := false
		for sample in observed:
			if sample.id == states[0].self_id and sample.mode == mode:
				seen = true
		assert(seen, "missing replicated " + mode)

	assert(states[1].entities[states[0].self_id].movement.stamina >= 0)
	for net in clients:
		net.socket.close()
		net.queue_free()
	await process_frame
	print(
		"PASS native live continuous run/release/sprint/slide/dodges and authoritative observer state"
	)
	quit()


func _hold(move: Vector2, request: Dictionary, ticks: int) -> void:
	for index in ticks:
		var input: Dictionary = states[0].predict(move, false, request)
		assert(not input.is_empty(), "input prediction stalled")
		clients[0].send("input", input)
		await create_timer(0.05).timeout
