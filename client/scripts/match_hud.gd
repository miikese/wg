extends Control
## Server-owned team match HUD: score bar, kill feed and scoreboard.
## The server sends `match` state and `killfeed` events; this node only renders.

const UI = preload("res://scripts/ui.gd")

var min_players := 0
var active := false
var state := {}
var last_seq := 0
var bar_box: VBoxContainer
var score_row: HBoxContainer
var alpha_label: Label
var timer_label: Label
var bravo_label: Label
var phase_label: Label
var feed_box: VBoxContainer
var board: PanelContainer
var board_title: Label
var board_rows: VBoxContainer
var scores_button: Button
var _hold := false
var _toggle := false
var _feed: Array = []


func _ready() -> void:
	set_anchors_preset(Control.PRESET_FULL_RECT)
	mouse_filter = Control.MOUSE_FILTER_IGNORE

	bar_box = VBoxContainer.new()
	bar_box.add_theme_constant_override("separation", 4)
	add_child(bar_box)

	var panel := PanelContainer.new()
	var style := StyleBoxFlat.new()
	style.bg_color = Color(0.043, 0.086, 0.176, 0.9)
	style.border_color = Color(0.267, 0.333, 0.45)
	style.set_border_width_all(1)
	style.set_corner_radius_all(10)
	style.set_content_margin_all(8)
	panel.add_theme_stylebox_override("panel", style)
	panel.mouse_filter = Control.MOUSE_FILTER_IGNORE
	bar_box.add_child(panel)

	score_row = HBoxContainer.new()
	score_row.alignment = BoxContainer.ALIGNMENT_CENTER
	score_row.add_theme_constant_override("separation", 14)
	panel.add_child(score_row)

	alpha_label = UI.label(score_row, "0")
	alpha_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	alpha_label.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	alpha_label.add_theme_font_size_override("font_size", 22)
	alpha_label.add_theme_color_override("font_color", Color(0.5, 0.78, 1))

	timer_label = UI.label(score_row, "—")
	timer_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	timer_label.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	timer_label.add_theme_font_size_override("font_size", 16)

	bravo_label = UI.label(score_row, "0")
	bravo_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	bravo_label.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	bravo_label.add_theme_font_size_override("font_size", 22)
	bravo_label.add_theme_color_override("font_color", Color(1, 0.62, 0.54))

	scores_button = UI.button(score_row, "Scores", toggle_scoreboard)
	scores_button.focus_mode = Control.FOCUS_NONE

	phase_label = UI.label(bar_box, "")
	phase_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	phase_label.add_theme_font_size_override("font_size", 9)
	phase_label.add_theme_color_override("font_color", Color(0.79, 0.83, 0.9))

	feed_box = VBoxContainer.new()
	feed_box.set_anchors_preset(Control.PRESET_CENTER_TOP)
	feed_box.offset_left = -170
	feed_box.offset_right = 170
	feed_box.offset_top = 118
	feed_box.offset_bottom = 118
	feed_box.add_theme_constant_override("separation", 4)
	feed_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(feed_box)

	board = PanelContainer.new()
	board.set_anchors_preset(Control.PRESET_CENTER)
	board.offset_left = -200
	board.offset_right = 200
	board.offset_top = -230
	board.offset_bottom = 230
	board.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var board_style := StyleBoxFlat.new()
	board_style.bg_color = Color(0.063, 0.102, 0.165, 0.96)
	board_style.border_color = Color(0.267, 0.333, 0.45)
	board_style.set_border_width_all(1)
	board_style.set_corner_radius_all(12)
	board_style.set_content_margin_all(18)
	board.add_theme_stylebox_override("panel", board_style)
	add_child(board)

	var board_column := UI.column(board)
	board_title = UI.label(board_column, "TEAM DEATHMATCH")
	board_title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	board_title.add_theme_font_size_override("font_size", 15)
	var scroll := UI.scroll_column(board_column, Vector2(0, 360))
	board_rows = scroll
	var hint := UI.label(board_column, "Server-verified scores · Tab to close")
	hint.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	hint.add_theme_font_size_override("font_size", 10)
	hint.add_theme_color_override("font_color", Color(0.6, 0.66, 0.76))

	visible = false
	board.visible = false


func receive(incoming, resync := false) -> void:
	if resync:
		last_seq = 0
	state = incoming if incoming is Dictionary and incoming.has("phase") else {}
	active = not state.is_empty()
	if not active:
		_hold = false
		_toggle = false
		_clear_feed()
	visible = active
	if not active:
		board.visible = false
		return
	_render()
	if _toggle or _hold:
		_render_board()


func receive_kill(entry) -> void:
	if not (entry is Dictionary):
		return
	var seq := int(entry.get("seq", 0))
	if seq <= last_seq:
		return
	last_seq = seq
	if active and entry.get("scores") is Dictionary:
		state["scores"] = entry["scores"]
		_render()
	var line := Label.new()
	var killer := str(entry.get("killer_name", ""))
	var victim := str(entry.get("victim_name", entry.get("victim", "")))
	if entry.get("headshot", false):
		line.text = "%s ▸ %s · HEADSHOT" % [killer, victim]
	else:
		line.text = "%s ▸ %s" % [killer, victim]
	line.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	line.add_theme_font_size_override("font_size", 11)
	var team := str(entry.get("team", ""))
	if team == "alpha":
		line.add_theme_color_override("font_color", Color(0.5, 0.78, 1))
	elif team == "bravo":
		line.add_theme_color_override("font_color", Color(1, 0.62, 0.54))
	if entry.get("headshot", false):
		line.add_theme_color_override("font_color", Color(1, 0.89, 0.63))
	feed_box.add_child(line)
	_feed.append({"node": line, "until": Time.get_ticks_msec() + 6000})
	while _feed.size() > 6:
		_expire_oldest()


func hold_scoreboard(on: bool) -> void:
	_hold = on
	_refresh_board_visibility()


func toggle_scoreboard() -> void:
	_toggle = not _toggle
	_refresh_board_visibility()


func _refresh_board_visibility() -> void:
	var show := active and (_hold or _toggle)
	board.visible = show
	if show:
		_render_board()


func _process(_delta: float) -> void:
	if _feed.is_empty():
		return
	var now := Time.get_ticks_msec()
	while not _feed.is_empty() and int(_feed[0].until) <= now:
		_expire_oldest()


func _expire_oldest() -> void:
	var entry: Dictionary = _feed.pop_front()
	var node = entry.node
	if is_instance_valid(node):
		node.queue_free()


func _clear_feed() -> void:
	for entry in _feed:
		var node = entry.node
		if is_instance_valid(node):
			node.queue_free()
	_feed.clear()
	last_seq = 0


func _timer_text() -> String:
	match str(state.get("phase", "")):
		"countdown":
			return str(maxi(0, ceili(float(state.get("countdown_ms", 0)) / 1000.0)))
		"live":
			var total := maxi(0, ceili(float(state.get("time_remaining_ms", 0)) / 1000.0))
			return "%d:%02d" % [total / 60, total % 60]
		"complete":
			var winner := str(state.get("winner", ""))
			if winner == "draw":
				return "DRAW"
			return winner.to_upper() + " WINS"
	return "—"


func _phase_text() -> String:
	match str(state.get("phase", "")):
		"waiting":
			var deployed := 0
			for player in state.get("players", []):
				if player.get("deployed", false):
					deployed += 1
			if min_players > 0:
				return "WAITING · %d/%d DEPLOYED" % [deployed, min_players]
			return "WAITING FOR PLAYERS"
		"countdown":
			return "MATCH STARTS"
		"live":
			return "FIRST TO %d" % int(state.get("score_limit", 0))
		"complete":
			return "MATCH OVER"
	return ""


func _render() -> void:
	var scores: Dictionary = state.get("scores", {})
	alpha_label.text = str(int(scores.get("alpha", 0)))
	bravo_label.text = str(int(scores.get("bravo", 0)))
	timer_label.text = _timer_text()
	phase_label.text = _phase_text()


func _render_board() -> void:
	board_title.text = "TEAM DEATHMATCH · FIRST TO %d" % int(state.get("score_limit", 0))
	UI.clear(board_rows)
	var scores: Dictionary = state.get("scores", {})
	for team in ["alpha", "bravo"]:
		var members: Array = []
		for player in state.get("players", []):
			if str(player.get("team", "")) == team:
				members.append(player)
		if members.is_empty():
			continue
		var header := UI.label(board_rows, "%s · %d" % [team.to_upper(), int(scores.get(team, 0))])
		header.add_theme_font_size_override("font_size", 10)
		header.add_theme_color_override(
			"font_color", Color(0.5, 0.78, 1) if team == "alpha" else Color(1, 0.62, 0.54)
		)
		for player in members:
			var prefix := "" if player.get("deployed", false) else "(out) "
			var text := (
				"%s%s  %d/%d"
				% [
					prefix,
					str(player.get("name", player.get("id", "?"))),
					int(player.get("kills", 0)),
					int(player.get("deaths", 0)),
				]
			)
			var row := UI.label(board_rows, text)
			row.add_theme_font_size_override("font_size", 13)
