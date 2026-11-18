extends SceneTree
const Net = preload("res://scripts/net_client.gd")
const State = preload("res://scripts/game_state.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var clients: Array = []
	var states: Array = []
	var clocks: Array = []
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "")
	for index in range(2):
		var net := Net.new()
		root.add_child(net)
		var result: Dictionary = await net.authenticate(
			"roam" + suffix + str(index) + "@example.com", "phase9-client-test-password", true
		)
		assert(result.ok, str(result))
		result = await net.request(
			"/api/v1/characters", {"name": "R" + suffix + str(index)}, HTTPClient.METHOD_POST
		)
		assert(result.ok, str(result))
		net.character = result
		var state := State.new()
		var count := {"samples": 0}
		net.frame_received.connect(
			func(frame: Dictionary):
				state.apply(frame)
				if frame.type in ["world_time", "time_event"]:
					count.samples += 1
		)
		clocks.append(count)
		net.connect_world()
		clients.append(net)
		states.append(state)
	var deadline := Time.get_ticks_msec() + 10000
	while (
		(states[0].entities.size() < 2 or states[1].entities.size() < 2)
		and Time.get_ticks_msec() < deadline
	):
		await process_frame
	assert(
		states[0].entities.has(states[1].self_id) and states[1].entities.has(states[0].self_id),
		"Clients cannot see each other"
	)
	for index in range(25):
		for player in range(2):
			var intent: Dictionary = states[player].predict(
				Vector2.RIGHT if player == 0 else Vector2.ZERO
			)
			assert(not intent.is_empty())
			clients[player].send("input", intent)
		await create_timer(0.05).timeout
	await create_timer(0.3).timeout
	assert(states[0].last_seq > 0 and states[1].last_seq > 0)
	assert(states[0].entities[states[0].self_id].position.x > 4)
	assert(
		states[1].entities[states[0].self_id].position.x > 4, "Observer did not receive movement"
	)
	assert(not states[0].clock.is_empty() and not states[1].clock.is_empty())
	var fraction: float = states[0].day_fraction()
	var began := Time.get_ticks_msec()
	await create_timer(5.3).timeout
	var elapsed := float(Time.get_ticks_msec() - began) / 20000
	var expected := fposmod(fraction + elapsed, 1)
	assert(absf(states[0].day_fraction() - expected) < 0.03)
	assert(absf(states[0].day_fraction() - states[1].day_fraction()) < 0.03)
	assert(clocks[0].samples >= 2 and clocks[1].samples >= 2)
	for net in clients:
		await net.logout()
		net.queue_free()
	print("PASS two native clients see each other and authoritative movement/clock")
	quit()
