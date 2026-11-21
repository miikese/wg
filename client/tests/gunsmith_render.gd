extends SceneTree
const State = preload("res://scripts/game_state.gd")
const Gunsmith = preload("res://scripts/gunsmith_ui.gd")
const Rig = preload("res://scripts/character_rig.gd")
const Pose = preload("res://scripts/weapon_pose.gd")


class FakeNet:
	extends Node
	var commands: Array = []

	func send(type: String, fields: Dictionary = {}) -> bool:
		commands.append({"type": type, "fields": fields})
		return true


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var state := State.new()
	var net := FakeNet.new()
	var ui := Gunsmith.new()
	ui.model = state
	ui.net = net
	root.add_child(ui)
	await process_frame
	assert(ui.choices.weapon.item_count == 7)
	ui._select("weapon", 3)
	ui.selection.optic = "scope8"
	ui.selection.muzzle = "suppressor"
	ui._refresh_parts()
	assert(ui.weapon_model.find_child("scope8", true, false) != null)
	assert(ui.weapon_model.find_child("suppressor", true, false) != null)
	ui.slot.value = 2
	ui.build_name.text = "Native sniper"
	ui._send("save")
	assert(net.commands.back().fields.gunsmith.preset_id == 2)
	assert(net.commands.back().fields.gunsmith.loadout.optic == "scope8")
	ui._select("weapon", 1)
	assert(ui.selection.optic != "scope8", "Pistol must filter incompatible optics")
	ui._send("configure")
	assert(net.commands.back().fields.gunsmith.action == "configure")
	ui._select("weapon", 3)
	ui.selection.optic = "scope8"
	ui._refresh_parts()
	var event := InputEventMouseMotion.new()
	event.button_mask = MOUSE_BUTTON_MASK_LEFT
	event.relative = Vector2(30, 0)
	ui._inspect(event)
	assert(ui.weapon_model.rotation.y > 0.2)
	for index in 8:
		await process_frame
	await RenderingServer.frame_post_draw
	root.get_texture().get_image().save_png("user://warden-native-gunsmith.png")
	ui.queue_free()
	await process_frame
	var rig := Rig.new()
	root.add_child(rig)
	await process_frame
	assert(rig.operator_skeleton.get_bone_count() == 122)
	for side in ["right", "left"]:
		assert(rig.operator_skeleton.find_bone(rig.operator_profile.grip_bones[side]) >= 0)
	rig.animate(0, false, {"aim": true, "weapon_class": "pistol"})
	for index in 20:
		await process_frame
	var palms: Dictionary = rig.upper_body.palms
	print("Native rendered pistol palm gap: ", palms.right.distance_to(palms.left))
	assert(
		palms.right.distance_to(palms.left) < 0.10, "Pistol support hand must reach compact grip"
	)
	rig.queue_free()
	net.free()
	await process_frame
	print(
		"PASS native gunsmith classes/parts/inspection/commands and pistol IK"
	)
	quit()
