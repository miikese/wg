extends PanelContainer
signal closed
const UI = preload("res://scripts/ui.gd")
var net
var model
var status: Label
var list: VBoxContainer
var target: LineEdit
var _poll := 0.0


func _ready() -> void:
	custom_minimum_size = Vector2(730, 520)
	var form := UI.column(self)
	status = UI.label(form, "Friends and parties")
	var ids := UI.row(form)
	UI.button(
		ids,
		"Copy my social ID",
		func(): DisplayServer.clipboard_set(str(model.social.get("self_id", "")))
	)
	UI.button(ids, "Copy my character ID", func(): DisplayServer.clipboard_set(str(model.self_id)))
	var actions := UI.row(form)
	target = UI.field(actions, "Target social player ID", 36)
	UI.button(actions, "Add friend", func(): _target_action("friend_request"))
	UI.button(actions, "Block", func(): _target_action("block"))
	UI.button(actions, "Mute", func(): _target_action("mute"))
	var parties := UI.row(form)
	UI.button(parties, "Create party (max 4)", func(): net.social("party_create"))
	UI.button(parties, "Invite to party", func(): _target_action("party_invite"))
	UI.button(parties, "Leave party", func(): net.social("party_leave"))
	list = UI.scroll_column(form, Vector2(710, 330))
	var footer := UI.row(form)
	UI.button(footer, "Refresh", func(): net.social("list"))
	UI.button(footer, "Close", func(): closed.emit())
	refresh()
	net.social("list")


func _target_action(action: String) -> void:
	var id := target.text.strip_edges()
	if not UI.uuid(id):
		status.text = "Paste a player's social ID; character IDs are used for houses and missions."
		return
	net.social(action, {"target_id": id})


func refresh() -> void:
	if not is_instance_valid(list):
		return
	UI.clear(list)
	status.text = "My social ID: " + str(model.social.get("self_id", "loading…"))
	if not model.social.get("presence_available", true):
		status.text += " · Presence temporarily unavailable"
	for friend in model.social.get("friends", []):
		var row := UI.row(list)
		UI.label(
			row,
			"%s · %s · %s" % [friend.name, friend.status, "online" if friend.online else "offline"]
		)
		UI.button(row, "Copy social ID", func(): DisplayServer.clipboard_set(friend.player_id))
		UI.button(
			row, "Copy character ID", func(): DisplayServer.clipboard_set(friend.character_id)
		)
		if friend.status == "incoming":
			UI.button(
				row, "Accept", func(): net.social("friend_accept", {"target_id": friend.player_id})
			)
		UI.button(
			row,
			"Remove / decline",
			func(): net.social("friend_remove", {"target_id": friend.player_id})
		)
	for preference in model.social.get("preferences", []):
		var row := UI.row(list)
		UI.label(row, preference.target_id)
		if preference.blocked:
			UI.button(
				row, "Unblock", func(): net.social("unblock", {"target_id": preference.target_id})
			)
		if preference.muted:
			UI.button(
				row, "Unmute", func(): net.social("unmute", {"target_id": preference.target_id})
			)
	var party: Dictionary = model.social.get("party", {})
	if not party.is_empty():
		UI.label(list, "Party: " + str(party.id))
		for member in party.members:
			var row := UI.row(list)
			UI.label(row, member.name + " · " + member.rank)
			if party.leader_id == model.social.self_id and member.player_id != model.social.self_id:
				UI.button(
					row, "Kick", func(): net.social("party_kick", {"target_id": member.player_id})
				)
	for invitation in model.social.get("party_invites", []):
		var row := UI.row(list)
		UI.label(row, "Party invitation from " + str(invitation.inviter))
		UI.button(
			row, "Accept", func(): net.social("party_accept", {"group_id": invitation.group_id})
		)
		UI.button(
			row, "Decline", func(): net.social("party_decline", {"group_id": invitation.group_id})
		)
	if model.social.has("family"):
		UI.label(
			list,
			(
				"Family: "
				+ str(model.social.family.name)
				+ " · "
				+ str(model.social.family.members.size())
				+ " members"
			)
		)


func _process(delta: float) -> void:
	_poll += delta
	if _poll >= 15:
		_poll = 0
		net.social("list")
