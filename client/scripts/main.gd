extends Node
const GameState = preload("res://scripts/game_state.gd")
const WorldView = preload("res://scripts/world_view.gd")
const WardrobeUI = preload("res://scripts/wardrobe_ui.gd")
const UI = preload("res://scripts/ui.gd")
const MissionBoard = preload("res://scripts/mission_board.gd")
const MissionHUD = preload("res://scripts/mission_hud.gd")
const MatchHUD = preload("res://scripts/match_hud.gd")
const SocialUI = preload("res://scripts/social_ui.gd")
const ChatUI = preload("res://scripts/chat_ui.gd")
const OperatorControls = preload("res://scripts/operator_controls.gd")
const GunsmithUI = preload("res://scripts/gunsmith_ui.gd")
const HomeUI = preload("res://scripts/home_ui.gd")
const SettingsUI = preload("res://scripts/settings_ui.gd")

var canvas: CanvasLayer
var panel: PanelContainer
var form: VBoxContainer
var message: Label
var email: LineEdit
var password: LineEdit
var address: LineEdit
var busy := false
var jump_queued := false
var dodge_queued := Vector2.ZERO
var model
var view
var world_surface
var hud: Label
var wardrobe_ui
var notice := ""
var modal
var operator_controls
var movement_config: Dictionary = (
	JSON.parse_string(FileAccess.get_file_as_string("res://data/client_hub.json")).movement
)
var combat_state: Dictionary = {}
var combat_next := 0
var combat_reload := 0
var combat_ready := 0
var combat_scope := ""
var mission_shots_seen: Dictionary = {}
var trigger_held := false
var input_cadence = preload("res://scripts/input_cadence.gd").new()
var toolbar: HBoxContainer
var chat_ui
var mission_hud
var match_hud


func _ready() -> void:
	canvas = CanvasLayer.new()
	add_child(canvas)
	operator_controls = OperatorControls.new()
	canvas.add_child(operator_controls)
	operator_controls.jumped.connect(func(): jump_queued = true)
	operator_controls.dodged.connect(func(direction: Vector2): dodge_queued = direction)
	operator_controls.reloaded.connect(
		func(): NetClient.send("combat", {"combat": {"action": "reload"}})
	)
	operator_controls.combat_action.connect(_combat_action)
	operator_controls.looked.connect(
		func(relative: Vector2):
			if is_instance_valid(view):
				view.look(relative, Settings.sensitivity, Settings.invert_look)
	)
	for binding in [
		["move_forward", KEY_W], ["move_back", KEY_S], ["move_left", KEY_A], ["move_right", KEY_D]
	]:
		if not InputMap.has_action(binding[0]):
			InputMap.add_action(binding[0])
			var key := InputEventKey.new()
			key.physical_keycode = binding[1]
			InputMap.action_add_event(binding[0], key)
	for binding in [
		["move_left", JOY_AXIS_LEFT_X, -1.0],
		["move_right", JOY_AXIS_LEFT_X, 1.0],
		["move_forward", JOY_AXIS_LEFT_Y, -1.0],
		["move_back", JOY_AXIS_LEFT_Y, 1.0]
	]:
		var axis := InputEventJoypadMotion.new()
		axis.axis = binding[1]
		axis.axis_value = binding[2]
		InputMap.action_add_event(binding[0], axis)
		InputMap.action_set_deadzone(binding[0], 0.18)
	for binding in [
		["operator_dodge", JOY_BUTTON_LEFT_SHOULDER],
		["operator_sprint", JOY_BUTTON_LEFT_STICK],
		["operator_crouch", JOY_BUTTON_B]
	]:
		if not InputMap.has_action(binding[0]):
			InputMap.add_action(binding[0])
		var button := InputEventJoypadButton.new()
		button.button_index = binding[1]
		InputMap.action_add_event(binding[0], button)
	InputMap.add_action("operator_jump")
	var jump_button := InputEventJoypadButton.new()
	jump_button.button_index = JOY_BUTTON_A
	InputMap.action_add_event("operator_jump", jump_button)
	NetClient.frame_received.connect(_frame)
	NetClient.problem.connect(_show_message)
	NetClient.session_ended.connect(_login_screen)
	NetClient.connection_changed.connect(func(value: String): _show_message("Connection: " + value))
	_login_screen()


func _new_form(title: String) -> void:
	if is_instance_valid(panel):
		canvas.remove_child(panel)
		panel.queue_free()
	panel = PanelContainer.new()
	panel.set_anchors_and_offsets_preset(Control.PRESET_CENTER)
	panel.position = Vector2(-220, -230)
	panel.custom_minimum_size = Vector2(440, 0)
	canvas.add_child(panel)
	var margin := MarginContainer.new()
	for edge in ["left", "right", "top", "bottom"]:
		margin.add_theme_constant_override("margin_" + edge, 24)
	panel.add_child(margin)
	form = VBoxContainer.new()
	form.add_theme_constant_override("separation", 12)
	margin.add_child(form)
	var heading := Label.new()
	heading.text = title
	heading.add_theme_font_size_override("font_size", 28)
	form.add_child(heading)
	message = Label.new()
	message.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	form.add_child(message)


func _field(placeholder: String, secret: bool = false) -> LineEdit:
	var field := LineEdit.new()
	field.placeholder_text = placeholder
	field.secret = secret
	form.add_child(field)
	return field


func _button(text: String, callback: Callable) -> Button:
	var button := Button.new()
	button.text = text
	button.pressed.connect(callback)
	form.add_child(button)
	return button


func _login_screen() -> void:
	Settings.apply_graphics()
	operator_controls.enabled = false
	operator_controls.reset()
	operator_controls.reset_feedback()
	combat_scope = ""
	combat_state.clear()
	combat_reload = 0
	Input.mouse_mode = Input.MOUSE_MODE_VISIBLE
	_close_modal()
	_close_wardrobe()
	for node in [toolbar, chat_ui, mission_hud, match_hud]:
		if is_instance_valid(node):
			node.queue_free()
	toolbar = null
	chat_ui = null
	mission_hud = null
	match_hud = null
	if is_instance_valid(view):
		world_surface.queue_free()
		view = null
		world_surface = null
	model = null
	if is_instance_valid(hud):
		hud.queue_free()
	_new_form("Project Mission")
	_show_message("Log in or create an account to enter town.")
	address = _field("Gateway address")
	address.text = NetClient.base_url
	email = _field("Email")
	password = _field("Password (12–128 bytes)", true)
	_button("Log in", func(): _authenticate(false))
	_button("Register and log in", func(): _authenticate(true))
	password.text_submitted.connect(func(_text: String): _authenticate(false))


func _authenticate(register: bool) -> void:
	if busy:
		return
	var url := address.text.strip_edges().trim_suffix("/")
	if (
		not (url.begins_with("http://") or url.begins_with("https://"))
		or "?" in url
		or "#" in url
		or "@" in url
	):
		_show_message("Enter an http:// or https:// gateway address.")
		return
	busy = true
	NetClient.base_url = url
	_show_message("Connecting…")
	var result := await NetClient.authenticate(email.text.strip_edges(), password.text, register)
	password.clear()
	if result.ok:
		await _characters()
	else:
		_show_message(result.message)
	busy = false


func _characters() -> void:
	var result := await NetClient.request("/api/v1/characters")
	if not result.ok:
		_show_message(result.message)
		return
	if result.characters.is_empty():
		_new_form("Create your character")
		_show_message("Choose 3–24 letters, digits, underscores or hyphens.")
		var name_field := _field("Character name")
		_button("Enter town", func(): _create_character(name_field.text))
	else:
		NetClient.character = result.characters[0]
		_enter_world()


func _create_character(name: String) -> void:
	if busy:
		return
	busy = true
	var result := await NetClient.request(
		"/api/v1/characters", {"name": name.strip_edges()}, HTTPClient.METHOD_POST
	)
	if result.ok:
		NetClient.character = result
		_enter_world()
	else:
		_show_message(result.message)
	busy = false


func _enter_world(connect: bool = true) -> void:
	notice = ""
	panel.hide()
	model = GameState.new()
	model.self_id = str(NetClient.character.id)
	model.self_name = str(NetClient.character.name)
	view = WorldView.new()
	view.model = model
	world_surface = preload("res://scripts/world_surface.gd").new()
	add_child(world_surface)
	world_surface.world_viewport.add_child(view)
	hud = Label.new()
	hud.position = Vector2(20, 16)
	hud.text = "Joining town…"
	canvas.add_child(hud)
	toolbar = HBoxContainer.new()
	toolbar.position = Vector2(20, 130)
	canvas.add_child(toolbar)
	UI.button(toolbar, "Missions [M]", func(): _open_modal(MissionBoard))
	UI.button(toolbar, "Friends / party [F]", func(): _open_modal(SocialUI))
	UI.button(toolbar, "Home / visits", func(): _open_modal(HomeUI))
	UI.button(toolbar, "Gunsmith", func(): _open_modal(GunsmithUI))
	UI.button(toolbar, "Settings", func(): _open_modal(SettingsUI))
	UI.button(toolbar, "Log out", NetClient.logout)
	chat_ui = ChatUI.new()
	chat_ui.net = NetClient
	chat_ui.model = model
	canvas.add_child(chat_ui)
	mission_hud = MissionHUD.new()
	mission_hud.net = NetClient
	mission_hud.model = model
	canvas.add_child(mission_hud)
	match_hud = MatchHUD.new()
	canvas.add_child(match_hud)
	_layout()
	if connect:
		var joining_model = model
		var content: Dictionary = await NetClient.request("/api/v1/play/content")
		if model != joining_model:
			return
		if not content.ok:
			_show_message(
				"Could not load world collision: " + str(content.get("message", "retry login"))
			)
			return
		model.world = content.world
		if content.has("missions"):
			model.remember_board({"missions": content.missions})
		hud.text = "Loading character…"
		await view.prepare_operator()
		if model != joining_model or not is_instance_valid(view):
			return
		hud.text = "Joining town…"
		NetClient.connect_world()


func _frame(frame: Dictionary) -> void:
	if is_instance_valid(modal) and modal is GunsmithUI:
		modal.receive(frame)
	if frame.get("type") == "gunsmith":
		if model != null:
			model.gunsmith.presets = frame.gunsmith.presets
		return
	if frame.get("type") == "combat":
		if model != null and combat_scope != model.zone_id:
			combat_scope = model.zone_id
			operator_controls.reset_feedback()
		combat_state = frame.combat
		operator_controls.receive_combat(combat_state)
		if model != null:
			model.gunsmith.equipped = combat_state.loadout
		if is_instance_valid(view):
			view.receive_combat(combat_state)
		combat_reload = Time.get_ticks_msec() + int(combat_state.reload_ms)
		combat_ready = Time.get_ticks_msec() + int(combat_state.get("ready_ms", 0))
		return
	if frame.get("type") == "shot" and model != null:
		model.apply_surfaces(frame.shot.get("surfaces", []))
		if is_instance_valid(view.practice_range):
			view.practice_range.receive_shot(frame.shot)
		return
	if frame.get("type") == "match":
		if is_instance_valid(match_hud):
			match_hud.receive(frame.get("match"))
		return
	if frame.get("type") == "killfeed":
		if is_instance_valid(match_hud):
			match_hud.receive_kill(frame.get("killfeed"))
		return
	if model == null:
		return
	if model.apply(frame):
		if model.public_self.get("health", {}).get("dead", false) and notice == "invalid movement":
			notice = ""
		view.sync_entities()
		if frame.type == "mission" and frame.mission.has("combat"):
			if combat_scope != str(frame.mission.run_id):
				combat_scope = str(frame.mission.run_id)
				operator_controls.reset_feedback()
				combat_next = 0
				mission_shots_seen.clear()
			if (
				notice == "invalid mission state"
				and int(frame.mission.combat.get("shots", 0)) > int(combat_state.get("shots", 0))
			):
				notice = ""
			combat_state = frame.mission.combat
			operator_controls.receive_combat(combat_state)
			view.receive_combat(combat_state)
			combat_reload = Time.get_ticks_msec() + int(combat_state.reload_ms)
			combat_ready = Time.get_ticks_msec() + int(combat_state.get("ready_ms", 0))
			for event in frame.mission.get("shots", []):
				if int(event.sequence) > int(mission_shots_seen.get(event.shooter, 0)):
					mission_shots_seen[event.shooter] = int(event.sequence)
					view.practice_range.receive_shot(event)
		if frame.type == "chat":
			chat_ui.receive(frame.chat)
		if (
			frame.type == "social"
			and is_instance_valid(modal)
			and modal.has_method("refresh")
			and modal is SocialUI
		):
			modal.refresh()
		if frame.type == "house" and is_instance_valid(modal) and modal is HomeUI:
			modal.refresh()
		if frame.type == "snapshot" and model.social.is_empty():
			NetClient.social("list")
		if frame.type == "snapshot" and not model.wardrobe.has("items"):
			# Pull the saved outfit on entry so the rig wears the latest look
			# immediately instead of the fallback body for the first seconds.
			NetClient.send("list_inventory")
		if frame.type == "mission":
			_close_wardrobe()
			if is_instance_valid(modal) and (modal is MissionBoard or modal is HomeUI):
				_close_modal()
		if frame.type == "house" and frame.action == "home":
			view._build_stage()
		if frame.type == "wardrobe" and is_instance_valid(wardrobe_ui):
			wardrobe_ui.refresh()
		if frame.type == "wardrobe" and model != null:
			_apply_self_appearance()
		if frame.type == "snapshot" and not frame.zone_id.begins_with("house:"):
			_close_wardrobe()
		if frame.type == "snapshot" and is_instance_valid(match_hud):
			match_hud.min_players = int(model.zone.get("match", {}).get("min_players", 2))
			match_hud.receive(frame.get("match"), true)
		if frame.type == "mission" and is_instance_valid(match_hud):
			match_hud.receive(null)


func _physics_process(_delta: float) -> void:
	if model == null or not is_instance_valid(view):
		return
	if NetClient.status != "online":
		operator_controls.enabled = false
		operator_controls.reset()
		model.stop_prediction()
		jump_queued = false
		return
	var direction: Vector2 = view.direction()
	var pads := Input.get_connected_joypads()
	var pad_fire := (
		not pads.is_empty() and Input.get_joy_axis(pads[0], JOY_AXIS_TRIGGER_RIGHT) > 0.4
	)
	var firing: bool = (
		Input.is_mouse_button_pressed(MOUSE_BUTTON_LEFT)
		or operator_controls.held("fire")
		or pad_fire
	)
	var pad_aim := not pads.is_empty() and Input.get_joy_axis(pads[0], JOY_AXIS_TRIGGER_LEFT) > 0.4
	var crouch: bool = (
		Input.is_physical_key_pressed(KEY_CTRL)
		or operator_controls.held("crouch")
		or Input.is_action_pressed("operator_crouch")
	)
	var prone: bool = (
		Input.is_physical_key_pressed(KEY_V)
		or operator_controls.held("prone")
	)
	var sprint: bool = (
		Input.is_key_pressed(KEY_SHIFT)
		or operator_controls.held("sprint")
		or Input.is_action_pressed("operator_sprint")
	)
	var aim: bool = (
		Input.is_mouse_button_pressed(MOUSE_BUTTON_RIGHT)
		or operator_controls.held("aim")
		or pad_aim
	)
	var move: Vector2 = (direction + operator_controls.movement.rotated(-view.yaw)).limit_length()
	var mode: String = (
		"prone"
		if prone
		else (
			"crouch"
			if crouch
			else (
				"aim"
				if aim
				else "sprint" if sprint else "walk" if Input.is_physical_key_pressed(KEY_ALT) else "run"
			)
		)
	)
	var tactical: bool = Input.is_physical_key_pressed(KEY_Z) or operator_controls.held("tactical")
	var request := {
		"stance":
		(
			"prone"
			if prone
			else (
				"crouch"
				if crouch
				else (
					"tactical"
					if tactical
					else (
						"sprint"
						if sprint
						else "walk" if Input.is_physical_key_pressed(KEY_ALT) else "run"
					)
				)
			)
		),
		"aim": aim,
		"grab":
		(
			Input.is_action_pressed("operator_jump")
			or Input.is_physical_key_pressed(KEY_SPACE)
			or operator_controls.held("grab")
		),
		"fire": firing
	}
	direction = move if model.zone.has("movement") else move * float(movement_config[mode])
	view.operator_state = {
		"dead": model.public_self.get("health", {}).get("dead", false),
		"yaw": view.yaw,
		"view_aligned": view.first_person,
		"pitch": view.pitch,
		"move": move.rotated(view.yaw),
		"fire":
		(
			firing
			or (
				is_instance_valid(view.practice_range)
				and Time.get_ticks_msec() < int(view.practice_range.shot_at) + 140
			)
		),
		"crouch": crouch,
		"prone": prone,
		"aim": aim,
		"sprint": sprint,
		"reload": Time.get_ticks_msec() < combat_reload
	}
	view.operator_state.merge(model.TacticalMovement.presentation(model.movement), true)
	if (
		get_viewport().gui_get_focus_owner() is LineEdit
		or get_viewport().gui_get_focus_owner() is TextEdit
		or is_instance_valid(wardrobe_ui)
		or is_instance_valid(modal)
	):
		direction = Vector2.ZERO
		jump_queued = false
	if not get_window().has_focus():
		direction = Vector2.ZERO
		jump_queued = false
	operator_controls.enabled = (
		not is_instance_valid(modal)
		and not is_instance_valid(wardrobe_ui)
		and get_window().has_focus()
		and not (get_viewport().gui_get_focus_owner() is LineEdit)
	)
	if operator_controls.enabled and Input.is_action_just_pressed("operator_jump"):
		jump_queued = true
	if not operator_controls.enabled:
		dodge_queued = Vector2.ZERO
		request = {}
	elif Input.is_action_just_pressed("operator_dodge"):
		dodge_queued = move.rotated(view.yaw).normalized() if move.length() > 0.1 else Vector2.UP
	if dodge_queued != Vector2.ZERO and model.zone.has("movement"):
		request.dodge = model.TacticalMovement.packed(dodge_queued.rotated(-view.yaw))
	operator_controls.locomotion = model.movement
	operator_controls.arena_controls = model.mission.is_empty()
	operator_controls.combat = combat_state
	operator_controls.health = model.public_self.get("health", {})
	var now := Time.get_ticks_msec()
	if trigger_held and (not firing or not operator_controls.enabled):
		NetClient.send("combat", {"combat": {"action": "release"}})
	trigger_held = firing and operator_controls.enabled
	if (
		operator_controls.enabled
		and (model.zone_id == "hub" or model.mission.has("combat"))
		and (
			model.entities.get(model.self_id, {}).get("pose", {}).get("kind", "")
			not in ["sit", "hang", "climb", "vault", "mantle"]
		)
		and (model.mission.is_empty() or model.mission.get("lifecycle", "") == "running")
		and now >= combat_next
		and now >= combat_reload
		and now >= combat_ready
		and not model.public_self.get("health", {}).get("dead", false)
		and (
			Input.is_mouse_button_pressed(MOUSE_BUTTON_LEFT)
			or operator_controls.held("fire")
			or pad_fire
		)
	):
		var weapons: Array = model.zone.get("training", {}).get("weapons", [])
		var interval := 110
		for weapon in weapons:
			if weapon.id == combat_state.get("weapon", "ar4"):
				interval = int(weapon.interval_ms)
		combat_next = now + interval
		NetClient.send(
			"combat",
			{
				"combat":
				{
					"action": "fire",
					"yaw":
					wrapf(view.yaw - (0.0 if view.first_person else atan2(0.4, 30.0)), -PI, PI),
					"pitch":
					(
						view.pitch
						+ atan2(
							(0.15 if view.first_person else 0.0) - (0.28 if crouch else 0.0), 30.0
						)
					)
				}
			}
		)
		view.operator_state.fire = true
	# Weapon/stance sampling stays responsive even between network movement ticks.
	if not input_cadence.ready(now):
		return
	var traversal_target: Dictionary = model.nearby_traversal() if view.pitch <= 0.2 else {}
	if jump_queued and not traversal_target.is_empty():
		NetClient.send("traverse", {"target_id": traversal_target.id})
		jump_queued = false
	if not model.movement.get("traversal", {}).get("route_id", "").is_empty():
		jump_queued = false
	var intent: Dictionary = model.predict(
		direction, jump_queued, request if model.zone.has("movement") else {}
	)
	if not intent.is_empty():
		jump_queued = false
		dodge_queued = Vector2.ZERO
		intent.view = {"yaw": wrapf(view.yaw, -PI, PI), "pitch": view.pitch}
		NetClient.send("input", intent)


func _process(_delta: float) -> void:
	_layout()
	if model != null and is_instance_valid(hud):
		hud.text = (
			"%s • %s • %s • %02d:%02d\nWASD move · Space jump · Hold right mouse to orbit · Scroll to zoom"
			% [
				NetClient.character.name,
				model.zone_id,
				NetClient.status,
				int(model.day_fraction() * 24),
				int(model.day_fraction() * 1440) % 60
			]
		)
		hud.text += (
			"\nH home · E mirror/interact · M missions · F friends · Enter chat · Esc close\n"
			+ notice
		)

		var traversal_target: Dictionary = model.nearby_traversal() if view.pitch <= 0.2 else {}
		operator_controls.traversal_kind = (
			"climb"
			if not model.movement.get("ledge", {}).get("id", "").is_empty()
			else str(traversal_target.get("kind", ""))
		)
		if not traversal_target.is_empty():
			hud.text += "\n" + str(traversal_target.kind).to_upper() + " - PRESS SPACE"


func _unhandled_input(event: InputEvent) -> void:
	if (
		is_instance_valid(view)
		and not is_instance_valid(modal)
		and not is_instance_valid(wardrobe_ui)
	):
		view.orbit(event, Settings.sensitivity, Settings.invert_look)
	if event is InputEventKey and event.keycode == KEY_TAB and not event.echo:
		if is_instance_valid(match_hud) and match_hud.active:
			match_hud.hold_scoreboard(event.pressed)
			get_viewport().set_input_as_handled()
			return
	if not event is InputEventKey or not event.pressed or event.echo:
		return
	if event.keycode == KEY_ESCAPE:
		Input.mouse_mode = Input.MOUSE_MODE_VISIBLE
		_close_wardrobe()
		_close_modal()
		var focus := get_viewport().gui_get_focus_owner()
		if focus != null:
			focus.release_focus()
		return
	if (
		model == null
		or get_viewport().gui_get_focus_owner() is LineEdit
		or get_viewport().gui_get_focus_owner() is TextEdit
	):
		return
	if event.keycode == KEY_TAB:
		Input.mouse_mode = (
			Input.MOUSE_MODE_VISIBLE
			if Input.mouse_mode == Input.MOUSE_MODE_CAPTURED
			else Input.MOUSE_MODE_CAPTURED
		)
	if event.keycode == KEY_C:
		view.cycle_view()
	if event.keycode == KEY_R and (model.mission.is_empty() or model.mission.has("combat")):
		NetClient.send("combat", {"combat": {"action": "reload"}})
	if event.keycode == KEY_F8:
		_combat_action("deploy")
	if event.keycode == KEY_F9:
		_combat_action("leave")
	if event.keycode == KEY_F10:
		_combat_action("mode")
	if event.keycode >= KEY_1 and event.keycode <= KEY_7:
		var weapons: Array = model.zone.get("training", {}).get("weapons", [])
		var index := int(event.keycode - KEY_1)
		if index < weapons.size():
			NetClient.send("combat", {"combat": {"action": "switch", "weapon": weapons[index].id}})
	if event.keycode == KEY_F11:
		var window := get_window()
		window.mode = (
			Window.MODE_EXCLUSIVE_FULLSCREEN
			if window.mode == Window.MODE_WINDOWED
			else Window.MODE_WINDOWED
		)
	match event.keycode:
		KEY_SPACE:
			if not is_instance_valid(modal) and not is_instance_valid(wardrobe_ui):
				jump_queued = model.can_move()
				get_viewport().set_input_as_handled()
		KEY_O:
			_open_modal(SettingsUI)
		KEY_Q:
			dodge_queued = Vector2.LEFT
		KEY_G:
			dodge_queued = Vector2.RIGHT
		KEY_X:
			var move: Vector2 = view.direction().rotated(view.yaw)
			dodge_queued = move.normalized() if move.length() > 0.1 else Vector2.UP
		KEY_M:
			_open_modal(MissionBoard)
		KEY_F:
			_open_modal(SocialUI)
		KEY_H:
			if model.zone_id.begins_with("house:"):
				NetClient.send("exit_house")
			elif not model.home.is_empty():
				NetClient.send("enter_house", {"home_id": model.home.home_id})
		KEY_E:
			if not model.mission.is_empty():
				mission_hud.interact_nearby()
			else:
				_open_wardrobe()
		KEY_R:
			if not model.mission.is_empty():
				NetClient.send("mission_revive")
		KEY_P:
			if not model.mission.is_empty():
				NetClient.send("mission_ping")
		KEY_ENTER:
			chat_ui.input.grab_focus()


func _open_modal(scene) -> void:
	_close_wardrobe()
	_close_modal()
	modal = scene.new()
	modal.net = NetClient
	modal.model = model
	modal.closed.connect(_close_modal)
	canvas.add_child(modal)
	_layout()


func _close_modal() -> void:
	if is_instance_valid(modal):
		modal.queue_free()
		modal = null


func _layout() -> void:
	var size := get_viewport().get_visible_rect().size
	if is_instance_valid(chat_ui):
		chat_ui.position = Vector2(20, maxf(0, size.y - maxf(chat_ui.size.y, 230) - 90))
	if is_instance_valid(mission_hud):
		mission_hud.position = Vector2(size.x - 415, 20)
	if is_instance_valid(modal):
		modal.position = (size - modal.custom_minimum_size) / 2
	if is_instance_valid(wardrobe_ui):
		wardrobe_ui.position = (size - wardrobe_ui.custom_minimum_size) / 2


func _open_wardrobe() -> void:
	_close_modal()
	if is_instance_valid(wardrobe_ui) or model.house.is_empty():
		return
	var mirror: Dictionary = model.house.layout.mirror
	if model.predicted.distance_to(GameState.vector(mirror.position)) > float(mirror.radius):
		_show_message("Walk closer to the wardrobe mirror.")
		return
	wardrobe_ui = WardrobeUI.new()
	wardrobe_ui.net = NetClient
	wardrobe_ui.model = model
	wardrobe_ui.position = Vector2(250, 80)
	wardrobe_ui.closed.connect(_close_wardrobe)
	canvas.add_child(wardrobe_ui)
	_layout()
	NetClient.send("list_inventory")


func _close_wardrobe() -> void:
	if is_instance_valid(wardrobe_ui):
		wardrobe_ui.queue_free()
		wardrobe_ui = null


## Push the current equipped outfit onto the local entity so the rig renders
## the saved appearance immediately after login, not the fallback body.
func _apply_self_appearance() -> void:
	if model == null or not model.wardrobe.has("items"):
		return
	var outfit: Dictionary = model.wardrobe.get("equipped", {})
	var appearance: Dictionary = {}
	for slot in outfit:
		for item in model.wardrobe.get("items", []):
			if item.id == outfit[slot]:
				appearance[slot] = item.asset_key
				break
	if appearance.is_empty():
		return
	if model.entities.has(model.self_id):
		var self_entity: Dictionary = model.entities[model.self_id]
		var version: int = int(model.wardrobe.get("appearance_version", 0))
		if int(self_entity.get("appearance_version", 0)) < version:
			self_entity["appearance"] = appearance.duplicate(true)
			self_entity["appearance_version"] = version
			model.entities[model.self_id] = self_entity
			if is_instance_valid(view):
				view.sync_entities()


func _show_message(text: String) -> void:
	if model != null and model.public_self.get("health", {}).get("dead", false):
		if text == "invalid movement":
			return
	notice = text
	if is_instance_valid(message):
		message.text = text


func _combat_action(action: String) -> void:
	if (
		model == null
		or (model.zone_id != "hub" and not (model.mission.has("combat") and action == "mode"))
	):
		return
	var intent := {"action": action}
	if action == "mode":
		for weapon in model.zone.get("training", {}).get("weapons", []):
			if weapon.id != combat_state.get("weapon", "ar4"):
				continue
			var modes: Array = weapon.get("fire_modes", ["auto"])
			intent.fire_mode = modes[
				(modes.find(combat_state.get("fire_mode", "auto")) + 1) % modes.size()
			]
	NetClient.send("combat", {"combat": intent})
