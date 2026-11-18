extends SceneTree
const Net = preload("res://scripts/net_client.gd")
const State = preload("res://scripts/game_state.gd")
var clients: Array = []
var models: Array = []
var chats := [[], []]
var errors: Array = []


func _initialize() -> void:
	call_deferred("_run")


func wait_until(predicate: Callable) -> void:
	var deadline := Time.get_ticks_msec() + 10000
	while not predicate.call() and Time.get_ticks_msec() < deadline:
		await process_frame
	assert(predicate.call(), "Timed out awaiting social state")


func command(player: int, action: String, fields: Dictionary = {}) -> void:
	assert(clients[player].social(action, fields))
	await create_timer(0.15).timeout


func _run() -> void:
	var suffix := str(Time.get_unix_time_from_system()).replace(".", "")
	for index in range(2):
		var net := Net.new()
		root.add_child(net)
		var result: Dictionary = await net.authenticate(
			"social" + suffix + str(index) + "@example.com", "phase9-client-test-password", true
		)
		assert(result.ok, str(result))
		result = await net.request(
			"/api/v1/characters", {"name": "S" + suffix + str(index)}, HTTPClient.METHOD_POST
		)
		assert(result.ok, str(result))
		net.character = result
		var model := State.new()
		net.frame_received.connect(
			func(frame: Dictionary):
				model.apply(frame)
				if frame.type == "chat":
					chats[index].append(frame.chat)
				if frame.type == "error":
					errors.append(frame.error.code)
		)
		net.connect_world()
		clients.append(net)
		models.append(model)
	await wait_until(func(): return models[0].zone_id == "hub" and models[1].zone_id == "hub")
	await command(0, "list")
	await command(1, "list")
	await wait_until(
		func(): return not models[0].social.is_empty() and not models[1].social.is_empty()
	)
	var first: String = models[0].social.self_id
	var second: String = models[1].social.self_id
	assert(first != models[0].self_id and second != models[1].self_id)
	await command(0, "friend_request", {"target_id": second})
	await command(1, "list")
	await wait_until(func(): return models[1].social.friends.size() == 1)
	assert(models[1].social.friends[0].status == "incoming")
	await command(1, "friend_accept", {"target_id": first})
	await command(0, "list")
	assert(models[0].social.friends[0].status == "accepted" and models[0].social.friends[0].online)
	await command(0, "party_create")
	await wait_until(func(): return models[0].social.has("party"))
	await command(0, "party_invite", {"target_id": second})
	await command(1, "list")
	await wait_until(func(): return models[1].social.party_invites.size() == 1)
	await command(1, "party_accept", {"group_id": models[1].social.party_invites[0].group_id})
	await command(0, "list")
	assert(models[0].social.party.members.size() == 2)
	var text := "[b]Meet at home[/b]"
	await command(0, "chat", {"channel": "party", "text": text})
	await wait_until(func(): return chats[1].size() > 0)
	assert(chats[1][0].text == text and chats[1][0].sender_id == first)
	await command(0, "chat", {"channel": "whisper", "text": "Private hello", "target_id": second})
	await wait_until(func(): return chats[1].size() == 2)
	assert(chats[1][1].channel == "whisper")
	# House invitation/visit/kick uses character IDs on the same client transport.
	clients[0].send("invite_house", {"target_id": models[1].self_id})
	await wait_until(func(): return models[1].house_invites.size() == 1)
	var home_id: String = models[1].house_invites.keys()[0]
	clients[1].send("enter_house", {"home_id": home_id})
	await wait_until(func(): return models[1].zone_id.begins_with("house:"))
	assert(models[1].house_invites.is_empty())
	clients[0].send("kick_house", {"target_id": models[1].self_id})
	await wait_until(func(): return models[1].zone_id == "hub")
	assert(errors.is_empty(), str(errors))
	await command(1, "party_leave")
	await command(0, "friend_remove", {"target_id": second})
	for net in clients:
		await net.logout()
		net.queue_free()
	print("PASS two native clients friends/presence/party/plain chat/whisper/house invite/kick")
	quit()
