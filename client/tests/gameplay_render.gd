extends SceneTree
const State = preload("res://scripts/game_state.gd")
const Board = preload("res://scripts/mission_board.gd")
const Social = preload("res://scripts/social_ui.gd")
const Homes = preload("res://scripts/home_ui.gd")


class FakeNet:
	extends Node
	var commands: Array = []
	var board: Dictionary = {}

	func request(_path: String) -> Dictionary:
		return board

	func social(action: String, fields: Dictionary = {}) -> bool:
		commands.append({"action": action, "fields": fields})
		return true

	func send(type: String, fields: Dictionary = {}) -> bool:
		commands.append({"type": type, "fields": fields})
		return true


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var net = root.get_node("NetClient")
	net.character = {"id": "00000000-0000-0000-0000-000000000001", "name": "TestRunner"}
	# Load after autoload initialization, as normal main-scene startup does.
	var game = load("res://scenes/main.tscn").instantiate()
	root.add_child(game)
	await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://phase9-login.png")
	game._enter_world(false)
	game._frame(
		{
			"type": "snapshot",
			"zone_id": "hub",
			"self_id": net.character.id,
			"tick": 10,
			"last_seq": 0,
			"entities":
			[
				{
					"id": net.character.id,
					"name": net.character.name,
					"position": {"x": 0, "z": 0},
					"appearance_version": 1,
					"appearance": {"top": "wardrobe/top/street_tee"}
				}
			]
		}
	)
	var layout: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/houses/starter.json")
	)
	var home := {
		"home_id": "00000000-0000-0000-0000-000000000002",
		"owner_id": net.character.id,
		"layout": layout
	}
	game._frame({"type": "house", "action": "home", "house": home})
	assert(game.view.actors.size() == 1)
	game.chat_ui.receive({"channel": "zone", "name": "Friend", "text": "[b]Literal chat[/b]"})
	assert("[b]Literal chat[/b]" in game.chat_ui.history.text)
	game._frame({"type": "house", "action": "entered", "house": home})
	game._frame(
		{
			"type": "snapshot",
			"zone_id": "house:" + home.home_id,
			"self_id": net.character.id,
			"tick": 11,
			"last_seq": 0,
			"entities": [{"id": net.character.id, "position": {"x": 0, "z": 0}}]
		}
	)
	game._open_wardrobe()
	assert(is_instance_valid(game.wardrobe_ui))
	game._close_wardrobe()
	var definition: Dictionary = game.model.definitions.first_delivery
	var mission := {
		"run_id": "run",
		"mission_id": definition.id,
		"lifecycle": "running",
		"tick": 1,
		"last_seq": 0,
		"position": {"x": 2, "z": 0},
		"role": "runner",
		"zone": definition.zone,
		"objectives": [],
		"remaining_ms": 120000,
		"time": {"fraction": 0.5, "day_length_ms": 20000}
	}
	for step in definition.steps:
		var progress: Dictionary = step.duplicate(true)
		progress.state = "available" if step.id == "collect" else "locked"
		mission.objectives.append(progress)
	game._frame({"type": "mission", "mission": mission})
	await process_frame
	assert(game.mission_hud.visible and not game.mission_hud.interact.disabled)
	assert(game.view.markers.has("collect"))
	for index in range(8):
		await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://phase9-mission.png")
	var fake := FakeNet.new()
	root.add_child(fake)
	fake.board = {
		"ok": true, "time": {"phase": "night"}, "missions": game.model.definitions.values()
	}
	var board := Board.new()
	board.model = game.model
	board.net = fake
	root.add_child(board)
	assert(board.list.get_child_count() == game.model.definitions.size())
	board.list.get_child(0).get_child(1).pressed.emit()
	assert(fake.commands.size() == 1)
	assert(fake.commands[0].fields.mission_id == fake.board.missions[0].id)
	board.queue_free()
	var social := Social.new()
	social.model = game.model
	social.net = fake
	root.add_child(social)
	social.target.text = "bad"
	var previous := fake.commands.size()
	social._target_action("friend_request")
	assert(fake.commands.size() == previous)
	social.target.text = "00000000-0000-0000-0000-000000000003"
	social._target_action("friend_request")
	assert(fake.commands.back().fields.target_id == social.target.text)
	social.queue_free()
	var homes := Homes.new()
	homes.model = game.model
	homes.net = fake
	root.add_child(homes)
	assert(homes.list.get_child_count() > 0)
	homes.queue_free()
	print("PASS assembled login/game/house mirror/mission HUD/markers/social/chat/board controls")
	quit()
