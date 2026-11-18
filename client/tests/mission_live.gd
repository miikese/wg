extends SceneTree
const Net = preload("res://scripts/net_client.gd")
const State = preload("res://scripts/game_state.gd")
var net
var model
var errors: Array = []
var run := ""


func _initialize() -> void:
	call_deferred("_run")


func wait_until(predicate: Callable) -> void:
	var deadline := Time.get_ticks_msec() + 10000
	while not predicate.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	assert(predicate.call(), "Timed out awaiting mission state")


func _run() -> void:
	net = Net.new()
	root.add_child(net)
	model = State.new()
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "")
	var result: Dictionary = await net.authenticate(
		"mission" + suffix + "@example.com", "phase9-client-test-password", true
	)
	assert(result.ok, str(result))
	result = await net.request("/api/v1/characters", {"name": "M" + suffix}, HTTPClient.METHOD_POST)
	assert(result.ok, str(result))
	net.character = result
	net.frame_received.connect(
		func(frame: Dictionary):
			model.apply(frame)
			if frame.type == "error":
				errors.append(
					{
						"code": frame.error.code,
						"lifecycle": model.mission.get("lifecycle", "none"),
						"received_ms": Time.get_ticks_msec()
					}
				)
	)
	net.connection_changed.connect(
		func(status: String):
			if status != "online":
				model.stop_prediction()
	)
	net.connect_world()
	await wait_until(func(): return model.zone_id == "hub")
	var board: Dictionary = await net.request("/api/v1/missions")
	assert(board.ok and board.missions.size() > 0)
	model.remember_board(board)
	var solo: Dictionary = {}
	for definition in board.missions:
		if definition.type == "solo":
			solo = definition
	assert(not solo.is_empty())
	net.send("mission_start", {"mission_id": solo.id})
	await wait_until(func(): return not model.mission.is_empty())
	run = model.mission.run_id
	net.send("mission_ready")
	await wait_until(func(): return model.mission.lifecycle == "running")
	var reconnected := false
	var deadline := Time.get_ticks_msec() + 60000
	while model.mission.lifecycle == "running" and Time.get_ticks_msec() < deadline:
		var direction := Vector2.ZERO
		for objective in model.resolved_objectives():
			if objective.state != "available":
				continue
			var offset: Vector2 = (
				model.vector(objective.position) - model.vector(model.mission.position)
			)
			if offset.length() > float(objective.radius) * 0.5:
				direction = offset.normalized()
			elif objective.kind == "interact":
				net.send("mission_interact", {"step_id": objective.id})
			break
		var intent: Dictionary = model.predict(direction)
		if not intent.is_empty():
			net.send("input", intent)
		await create_timer(0.05).timeout
		if not reconnected and model.mission.objectives[0].state == "complete":
			var ack: int = model.mission.last_seq
			net.socket.close(1000, "resume test")
			await wait_until(func(): return net.status == "reconnecting")
			await wait_until(func(): return net.status == "online")
			await create_timer(0.3).timeout
			assert(model.mission.run_id == run and model.mission.last_seq >= ack)
			assert(model.mission.objectives[0].state == "complete")
			reconnected = true
	assert(model.mission.lifecycle == "success", str(model.mission))
	assert(reconnected and model.mission.rewards == solo.rewards)
	var success_received: int = model.mission_received_ms
	for error in errors:
		assert(error.code == "mission_state", str(errors))
		assert(error.lifecycle in ["running", "success"], str(errors))
		assert(abs(success_received - int(error.received_ms)) <= 500, str(errors))
	net.send("mission_leave")
	await wait_until(func(): return model.mission.is_empty() and model.zone_id == "hub")
	result = await net.request("/api/v1/characters")
	assert(
		(
			result.characters[0].xp == solo.rewards.xp
			and result.characters[0].coins == solo.rewards.coins
		)
	)
	await net.logout()
	net.queue_free()
	print("PASS native mission board/start/ready/objectives/reconnect/rewards/cleanup")
	quit()
