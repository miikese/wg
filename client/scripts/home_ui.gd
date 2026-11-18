extends PanelContainer
signal closed
const UI = preload("res://scripts/ui.gd")
var net
var model
var list: VBoxContainer
var target: LineEdit
var status: Label


func _ready() -> void:
	custom_minimum_size = Vector2(640, 440)
	var form := UI.column(self)
	status = UI.label(form, "Home and visits — walk to the door before entering")
	var row := UI.row(form)
	UI.button(
		row,
		"Enter my home",
		func():
			if not model.home.is_empty():
				net.send("enter_house", {"home_id": model.home.home_id})
	)
	UI.button(row, "Exit home", func(): net.send("exit_house"))
	var actions := UI.row(form)
	target = UI.field(actions, "Online visitor character ID", 36)
	UI.button(actions, "Invite", func(): _target_action("invite_house"))
	UI.button(actions, "Kick visitor", func(): _target_action("kick_house"))
	list = UI.scroll_column(form, Vector2(620, 270))
	UI.button(form, "Close", func(): closed.emit())
	refresh()


func _target_action(action: String) -> void:
	if UI.uuid(target.text.strip_edges()):
		net.send(action, {"target_id": target.text.strip_edges()})
	else:
		status.text = "Paste the visitor's character ID from Friends or their HUD."


func refresh() -> void:
	if not is_instance_valid(list):
		return
	UI.clear(list)
	if not model.home.is_empty():
		UI.label(list, "My home: " + str(model.home.layout.name))
		for visitor in model.home.get("visitors", []):
			UI.label(list, "Visitor: " + str(visitor))
	for invitation in model.house_invites.values():
		if Time.get_ticks_msec() > int(invitation.received_ms) + 300000:
			continue
		var row := UI.row(list)
		UI.label(row, "Invited by character " + str(invitation.house.owner_id))
		UI.button(
			row,
			"Visit home",
			func(): net.send("enter_house", {"home_id": invitation.house.home_id})
		)
