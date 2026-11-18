extends SceneTree


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var net = root.get_node("NetClient")
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "")
	var result: Dictionary = await net.authenticate(
		"godot" + suffix + "@example.com", "phase9-client-test-password", true
	)
	assert(result.ok, str(result))
	result = await net.request("/api/v1/characters")
	assert(result.ok and result.characters.is_empty())
	result = await net.request("/api/v1/characters", {"name": "G" + suffix}, HTTPClient.METHOD_POST)
	assert(result.ok, str(result))
	net.character = result
	assert(await net.refresh_session())
	var frames: Array = []
	net.frame_received.connect(func(frame: Dictionary): frames.append(frame))
	net.connect_world()
	var deadline := Time.get_ticks_msec() + 10000
	while (
		frames.filter(func(frame: Dictionary): return frame.type == "snapshot").is_empty()
		and Time.get_ticks_msec() < deadline
	):
		await process_frame
	assert(
		not frames.filter(func(frame: Dictionary): return frame.type == "snapshot").is_empty(),
		"No authenticated join snapshot"
	)
	assert(net.status == "online")
	await net.logout()
	assert(net.access_token.is_empty() and net.refresh_token.is_empty())
	print("PASS live native register/login/character/refresh/WebSocket/logout")
	quit()
