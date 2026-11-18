extends PanelContainer
signal closed
const UI = preload("res://scripts/ui.gd")
var net
var model
var list: VBoxContainer
var status: Label
var target: LineEdit
var count: SpinBox
var _busy := false


func _ready() -> void:
	custom_minimum_size = Vector2(700, 500)
	var form := UI.column(self)
	UI.label(form, "Mission board — availability follows server level and time")
	status = UI.label(form, "Loading…")
	var controls := UI.row(form)
	target = UI.field(controls, "Partner character ID / group run ID", 64)
	count = SpinBox.new()
	count.min_value = 8
	count.max_value = 20
	count.value = 8
	controls.add_child(count)
	UI.button(
		controls,
		"Join group",
		func():
			if UI.uuid(target.text.strip_edges()):
				net.send("mission_group_join", {"run_id": target.text.strip_edges()})
			else:
				status.text = "Paste the group run ID shared by its leader."
	)
	list = UI.scroll_column(form, Vector2(680, 330))
	var footer := UI.row(form)
	UI.button(footer, "Refresh", refresh)
	UI.button(footer, "Close", func(): closed.emit())
	refresh()


func refresh() -> void:
	if _busy:
		return
	_busy = true
	var board: Dictionary = await net.request("/api/v1/missions")
	_busy = false
	if not is_inside_tree():
		return
	if not board.ok:
		status.text = board.message
		return
	model.remember_board(board)
	UI.clear(list)
	status.text = "%s · %d available missions" % [board.time.phase, board.missions.size()]
	for definition in board.missions:
		var row := UI.row(list)
		UI.label(
			row,
			(
				"%s · %s · %d–%d players\n%d XP · %d coins"
				% [
					definition.title,
					definition.type,
					definition.min_players,
					definition.max_players,
					definition.rewards.xp,
					definition.rewards.coins
				]
			)
		)
		match definition.type:
			"solo":
				UI.button(
					row, "Start", func(): net.send("mission_start", {"mission_id": definition.id})
				)
			"partner":
				UI.button(
					row,
					"Find partner / NPC",
					func(): net.send("mission_queue", {"mission_id": definition.id})
				)
				UI.button(
					row,
					"Invite",
					func():
						if UI.uuid(target.text.strip_edges()):
							net.send(
								"mission_invite",
								{
									"mission_id": definition.id,
									"target_id": target.text.strip_edges()
								}
							)
						else:
							status.text = "Paste your partner's character ID."
				)
			"group":
				UI.button(
					row,
					"Create group",
					func():
						net.send(
							"mission_group_create",
							{"mission_id": definition.id, "player_count": int(count.value)}
						)
				)
	for invitation in board.get("invitations", []):
		var row := UI.row(list)
		UI.label(row, "Partner invitation: " + str(invitation.mission_id))
		UI.button(
			row, "Accept", func(): net.send("mission_accept", {"target_id": invitation.inviter_id})
		)
