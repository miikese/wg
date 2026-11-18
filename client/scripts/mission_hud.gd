extends PanelContainer
const UI = preload("res://scripts/ui.gd")
var net
var model
var status: Label
var objectives: Label
var partners: Label
var ready_button: Button
var interact: Button
var revive: Button
var ping: Button
var _step_id := ""


func _ready() -> void:
	custom_minimum_size = Vector2(380, 0)
	var form := UI.column(self)
	status = UI.label(form, "")
	objectives = UI.label(form, "")
	partners = UI.label(form, "")
	var actions := UI.row(form)
	ready_button = UI.button(actions, "Ready", func(): net.send("mission_ready"))
	interact = UI.button(actions, "Interact [E]", interact_nearby)
	revive = UI.button(actions, "Revive [R]", func(): net.send("mission_revive"))
	ping = UI.button(actions, "Ping [P]", func(): net.send("mission_ping"))
	UI.button(form, "Leave mission / return to town", func(): net.send("mission_leave"))


func interact_nearby() -> void:
	if not _step_id.is_empty():
		net.send("mission_interact", {"step_id": _step_id})


func _process(_delta: float) -> void:
	visible = model != null and not model.mission.is_empty()
	if not visible:
		return
	var mission: Dictionary = model.mission
	var elapsed := Time.get_ticks_msec() - int(model.mission_received_ms)
	var remaining := maxi(0, int(mission.remaining_ms) - elapsed)
	status.text = (
		"%s · %s · %02d:%02d\nRole: %s"
		% [
			mission.mission_id,
			mission.lifecycle,
			remaining / 60000,
			(remaining / 1000) % 60,
			mission.role
		]
	)
	if mission.has("group"):
		status.text += " · Squad operation: " + str(mission.group.stage)
		status.text += "\nGroup ID: " + str(mission.run_id)
		status.text += (
			"\nHold: %d / %d ms" % [mission.group.hold_progress_ms, mission.group.hold_required_ms]
		)
	if mission.has("match_remaining_ms"):
		status.text += (
			"\nPartner match / NPC in %d s"
			% maxi(0, (int(mission.match_remaining_ms) - elapsed) / 1000)
		)
	if mission.has("rewards"):
		status.text += "\nAwarded: %d XP · %d coins" % [mission.rewards.xp, mission.rewards.coins]
	if mission.has("failure"):
		status.text += "\n" + str(mission.failure)
	_step_id = model.nearby_interaction()
	var lines: Array[String] = []
	for objective in model.resolved_objectives():
		var line := "%s: %s" % [objective.get("title", objective.id), objective.state]
		if objective.has("position"):
			line += " · %.1f m" % model.predicted.distance_to(model.vector(objective.position))
		if objective.has("required"):
			line += " · %d/%d" % [objective.get("contributors", 0), objective.required]
		lines.append(line)
	objectives.text = "\n".join(lines)
	lines.clear()
	for person in mission.get("participants", []):
		if person.character_id == model.self_id:
			continue
		lines.append(
			(
				"%s%s · %.1f m · %s"
				% [
					person.role,
					" (NPC)" if person.npc else "",
					model.predicted.distance_to(model.vector(person.position)),
					(
						"downed"
						if person.downed
						else ("online" if person.connected else "disconnected")
					)
				]
			)
		)
	partners.text = "\n".join(lines)
	if mission.has("downed_remaining_ms"):
		partners.text += (
			"\nShared revive deadline: %d s"
			% maxi(0, (int(mission.downed_remaining_ms) - elapsed) / 1000)
		)
	ready_button.disabled = mission.lifecycle != "lobby"
	interact.disabled = _step_id.is_empty() or mission.lifecycle != "running"
	revive.visible = mission.has("participants")
	ping.visible = mission.has("participants")
