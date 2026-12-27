extends Control
## Each touch index keeps its role until release; actions never cancel other fingers.
signal dodged(direction: Vector2)
signal jumped
signal reloaded
signal combat_action(action: String)
signal looked(relative: Vector2)
var fingers: Dictionary = {}
var movement := Vector2.ZERO
var origin := Vector2.ZERO
var actions: Dictionary = {}
var operator_name := "Operator"
var enabled := false
var touch_enabled := false
var buttons: Dictionary = {}
var combat: Dictionary = {}
var health: Dictionary = {}
var locomotion: Dictionary = {}
var traversal_kind := ""
var arena_controls := true
var feedback_until := 0
var hurt_until := 0
var feedback_text := ""
var feedback_sequence := 0
var feedback_kills := 0
var previous_hp := -1
var health_feedback = preload("res://scripts/health_feedback.gd").new()


func receive_combat(state: Dictionary) -> void:
	var sequence := int(state.get("shots", 0))
	if sequence <= feedback_sequence:
		return
	feedback_sequence = sequence
	if int(state.get("damage", 0)) > 0 and not str(state.get("hit", "")).is_empty():
		var killed := int(state.get("kills", 0)) > feedback_kills
		feedback_kills = int(state.get("kills", 0))
		feedback_text = (
			"%d %s"
			% [
				int(state.damage),
				"ELIMINATED" if killed else str(state.get("hit_zone", "hit")).to_upper()
			]
		)
		feedback_until = Time.get_ticks_msec() + 900


func reset_feedback() -> void:
	feedback_sequence = 0
	feedback_kills = 0
	feedback_until = 0
	feedback_text = ""
	health_feedback.receive({}, Time.get_ticks_msec())
	hurt_until = 0
	previous_hp = -1


func _ready() -> void:
	operator_name = (
		JSON
		. parse_string(FileAccess.get_file_as_string("res://data/client_hub.json"))
		. get("operator_profile", {})
		. get("name", "Operator")
	)
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	touch_enabled = OS.has_feature("mobile")
	get_window().focus_exited.connect(reset)


func reset() -> void:
	fingers.clear()
	actions.clear()
	movement = Vector2.ZERO
	queue_redraw()


func held(action: String) -> bool:
	return actions.get(action, 0) > 0


func _process(delta: float) -> void:
	var screen := get_viewport_rect().size
	var t := Settings.touch_size
	buttons = {
		"fire": Rect2(screen - Vector2(190, 220) * t, Vector2(68, 68) * t),
		"aim": Rect2(screen - Vector2(84, 268) * t, Vector2(54, 54) * t),
		"reload": Rect2(screen - Vector2(255, 134) * t, Vector2(56, 48) * t),
		"crouch": Rect2(screen - Vector2(175, 134) * t, Vector2(56, 48) * t),
		"prone": Rect2(screen - Vector2(330, 74) * t, Vector2(56, 48) * t),
		"jump": Rect2(screen - Vector2(90, 160) * t, Vector2(56, 48) * t),
		"sprint": Rect2(Vector2(48, screen.y - 245 * t), Vector2(56, 48) * t),
		"tactical": Rect2(Vector2(115, screen.y - 245 * t), Vector2(56, 48) * t),
		"dodge_l": Rect2(screen - Vector2(320, 225) * t, Vector2(62, 46) * t),
		"dodge_r": Rect2(screen - Vector2(320, 170) * t, Vector2(62, 46) * t),
		"deploy": Rect2(Vector2(screen.x / 2 - 104, 92), Vector2(64, 36) * t),
		"leave": Rect2(Vector2(screen.x / 2 - 32, 92), Vector2(64, 36) * t),
		"mode": Rect2(Vector2(screen.x / 2 + 40, 92), Vector2(64, 36) * t)
	}
	visible = enabled
	if not arena_controls:
		buttons.erase("deploy")
		buttons.erase("leave")
	if visible:
		var now := Time.get_ticks_msec()
		health_feedback.receive(health, now)
		health_feedback.advance(now, delta)
		hurt_until = health_feedback.hurt_until
		previous_hp = health_feedback.hp
		queue_redraw()


func _input(event: InputEvent) -> void:
	if not enabled:
		reset()
		return
	if event is InputEventScreenTouch:
		touch_enabled = true
		if event.pressed:
			var role := "look"
			for action in buttons:
				if buttons[action].has_point(event.position):
					role = action
					break
			if role == "look" and event.position.x < size.x * 0.42:
				if "move" in fingers.values():
					return
				role = "move"
				origin = event.position
			fingers[event.index] = role
			if role == "jump":
				actions.grab = actions.get("grab", 0) + 1
				jumped.emit()
			elif role in ["dodge_l", "dodge_r"]:
				dodged.emit(Vector2.LEFT if role == "dodge_l" else Vector2.RIGHT)
			elif role == "reload":
				reloaded.emit()
			elif role in ["deploy", "leave", "mode"]:
				combat_action.emit(role)
			elif role in ["sprint", "tactical"]:
				actions[role] = 0 if held(role) else 1
				if held(role):
					actions["tactical" if role == "sprint" else "sprint"] = 0
			elif role != "look" and role != "move":
				actions[role] = actions.get(role, 0) + 1
		elif fingers.has(event.index):
			var role: String = fingers[event.index]
			if role == "jump":
				actions.grab = maxi(0, int(actions.get("grab", 0)) - 1)
			fingers.erase(event.index)
			if role == "move":
				movement = Vector2.ZERO
			elif role not in ["sprint", "tactical"]:
				actions[role] = maxi(0, actions.get(role, 0) - 1)
	elif event is InputEventScreenDrag and fingers.has(event.index):
		if fingers[event.index] == "move":
			movement = ((event.position - origin) / 55.0).limit_length()
		elif fingers[event.index] == "look":
			looked.emit(event.relative)


func _draw() -> void:
	if not enabled:
		return
	var font := ThemeDB.fallback_font
	draw_string(
		font,
		Vector2(22, size.y - 48),
		(
			operator_name
			+ " / %d HP" % int(health.get("hp", 100) if health.get("active", false) else 100)
		),
		HORIZONTAL_ALIGNMENT_LEFT,
		-1,
		14,
		Color("ff8975") if health_feedback.low() else Color("e8e2c8")
	)
	draw_rect(Rect2(22, size.y - 35, 145, 7), Color("364340"))
	draw_rect(
		Rect2(22, size.y - 35, 145 * health_feedback.trail / health_feedback.maximum, 7),
		Color("f3ac66")
	)
	draw_rect(
		Rect2(22, size.y - 35, 145 * health_feedback.fraction(), 7),
		Color("ef6b5e") if health_feedback.low() else Color("d6c997")
	)
	if Time.get_ticks_msec() < health_feedback.damage_until:
		draw_string(
			font,
			Vector2(175, size.y - 31),
			"-%d HP" % health_feedback.damage,
			HORIZONTAL_ALIGNMENT_LEFT,
			-1,
			17,
			Color("ff8975")
		)
	if health.get("dead", false):
		var remaining := maxf(
			0, (float(health.get("respawn_at", 0)) - Time.get_unix_time_from_system() * 1000) / 1000
		)
		draw_string(
			font,
			size / 2 + Vector2(-160, -65),
			"RESPAWNING %.1fs" % remaining if remaining > 0 else "MISSION FAILED",
			HORIZONTAL_ALIGNMENT_CENTER,
			320,
			24,
			Color("ff8975")
		)
	draw_rect(
		Rect2(22, size.y - 24, 145 * float(locomotion.get("stamina", 0)) / 100.0, 3),
		Color("79a9a2")
	)
	draw_string(
		font,
		Vector2(22, size.y - 65),
		(
			"%s / DODGE %.1fs"
			% [
				str(locomotion.get("mode", "idle")).to_upper(),
				float(locomotion.get("dodge_cooldown", 0))
			]
		),
		HORIZONTAL_ALIGNMENT_LEFT,
		-1,
		12,
		Color("cad5d0")
	)
	draw_string(
		font,
		Vector2(size.x - 230, size.y - 48),
		"%s / %02d" % [str(combat.get("weapon", "AR-4")).to_upper(), int(combat.get("ammo", 30))],
		HORIZONTAL_ALIGNMENT_RIGHT,
		210,
		22,
		Color("e8e2c8")
	)
	var reticle := size / 2
	if Time.get_ticks_msec() < feedback_until:
		draw_string(
			font,
			reticle + Vector2(-80, 42),
			feedback_text,
			HORIZONTAL_ALIGNMENT_CENTER,
			160,
			20,
			Color("f7d591")
		)
		for side in [Vector2(-1, -1), Vector2(-1, 1), Vector2(1, -1), Vector2(1, 1)]:
			draw_line(reticle + side * 10, reticle + side * 18, Color("f7d591"), 2, true)
	if Time.get_ticks_msec() < hurt_until:
		draw_rect(Rect2(Vector2(2, 2), size - Vector2(4, 4)), Color(0.85, 0.15, 0.1, 0.6), false, 4)
	elif health_feedback.low():
		draw_rect(Rect2(Vector2(2, 2), size - Vector2(4, 4)), Color(0.85, 0.15, 0.1, 0.2), false, 3)
	if held("aim") and float(combat.get("magnification", 1)) > 1:
		var radius := minf(size.x, size.y) * 0.75
		draw_arc(
			reticle,
			radius,
			0,
			TAU,
			80,
			Color(0.02, 0.03, 0.04, 0.9),
			minf(size.x, size.y) * 0.82,
			true
		)
	for direction in [Vector2.LEFT, Vector2.RIGHT, Vector2.UP, Vector2.DOWN]:
		draw_line(reticle + direction * 5, reticle + direction * 12, Color("e8e2c8"), 1, true)
	if not touch_enabled:
		return
	var center := Vector2(85, size.y - 105)
	draw_arc(center, 52, 0, TAU, 40, Color(0.86, 0.81, 0.63, 0.5), 2, true)
	draw_circle(center + movement * 34, 19, Color(0.9, 0.9, 0.78, 0.5))
	for action in buttons:
		var rect: Rect2 = buttons[action]
		draw_style_box(_button_style(held(action)), rect)
		draw_string(
			font,
			rect.position + Vector2(5, 29),
			(
				(traversal_kind if action == "jump" and not traversal_kind.is_empty() else action)
				. to_upper()
			),
			HORIZONTAL_ALIGNMENT_CENTER,
			rect.size.x - 10,
			11,
			Color("e8e2c8")
		)


func _button_style(pressed: bool) -> StyleBoxFlat:
	var style := StyleBoxFlat.new()
	style.bg_color = Color(0.18, 0.22, 0.16, 0.8 if pressed else 0.4)
	style.border_color = Color("d6c997")
	style.set_border_width_all(1)
	style.set_corner_radius_all(6)
	return style
