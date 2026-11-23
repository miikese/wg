extends Node3D
## Bone attachments give imported modular meshes stable slot anchors.
const WeaponPose = preload("res://scripts/weapon_pose.gd")
const UpperBody = preload("res://scripts/operator_upper_body.gd")
const FootIK = preload("res://scripts/foot_ik.gd")
const SLOTS := ["head", "top", "bottom", "shoes", "accessory", "full_skin"]
var config: Dictionary = JSON.parse_string(
	FileAccess.get_file_as_string("res://data/client_rig.json")
)
var items: Array = JSON.parse_string(FileAccess.get_file_as_string("res://data/items.json"))
var operator_profile: Dictionary = (
	JSON
	. parse_string(FileAccess.get_file_as_string("res://data/client_hub.json"))
	. get("operator_profile", {})
)
var gait_speeds: Dictionary = (
	JSON
	. parse_string(FileAccess.get_file_as_string("res://data/client_hub.json"))
	. get("animation_speeds", {})
)
var skeleton: Skeleton3D
var base: Node3D
var anchors: Dictionary = {}
var appearance: Dictionary = {}
var operator: Node3D
var animator: AnimationPlayer
var animation := ""
var locomotion := ""
var was_airborne := false
var landing_remaining := 0.0
var operator_skeleton: Skeleton3D
var upper_body
var foot_ik


func _ready() -> void:
	skeleton = Skeleton3D.new()
	add_child(skeleton)
	skeleton.add_bone("root")
	base = Node3D.new()
	add_child(base)
	var imported = load(operator_profile.get("native_model", "res://assets/operators/outrider.glb"))
	if imported is PackedScene:
		operator = imported.instantiate()
		base.add_child(operator)
		animator = operator.find_child("AnimationPlayer", true, false)
		if animator.has_animation_library(""):
			var library = animator.get_animation_library("").duplicate(true)
			animator.remove_animation_library("")
			animator.add_animation_library("", library)
		for clip in [
			"idle",
			"walk",
			"run",
			"sprint",
			"crouch",
			"crouch_idle",
			"jog",
			"tactical",
			"fall",
			"sit",
			"backward",
			"strafe_left",
			"strafe_right",
			"forward_left",
			"forward_right",
			"backward_left",
			"backward_right"
		]:
			if animator.has_animation(clip):
				animator.get_animation(clip).loop_mode = Animation.LOOP_LINEAR
		var rigs := operator.find_children("*", "Skeleton3D", true, false)
		if not rigs.is_empty():
			operator_skeleton = rigs[0]
			upper_body = UpperBody.new()
			upper_body.animator = animator
			upper_body.bone_prefixes = operator_profile.get("upper_body", [])
			upper_body.profile = operator_profile
			upper_body.character = self
			var hub: Dictionary = JSON.parse_string(
				FileAccess.get_file_as_string("res://data/client_hub.json")
			)
			upper_body.grips = hub.get("weapon_grips", {})
			upper_body.holds = hub.get("weapon_holds", {})
			rigs[0].add_child(upper_body)
			foot_ik = FootIK.new()
			foot_ik.character = self
			foot_ik.config = hub.get("foot_ik", {})
			rigs[0].add_child(foot_ik)
		animate(0, false)
	else:
		_make_parts(base, config.base, Color(config.skin_color))
	for slot in SLOTS:
		skeleton.add_bone(slot)
		var bone: int = skeleton.find_bone(slot)
		skeleton.set_bone_parent(bone, 0)
		var attachment := BoneAttachment3D.new()
		attachment.bone_name = slot
		skeleton.add_child(attachment)
		anchors[slot] = attachment


func _make_parts(parent: Node3D, definitions: Array, color: Color) -> void:
	for part in definitions:
		var node := MeshInstance3D.new()
		var mesh := BoxMesh.new()
		mesh.size = Vector3(part.size[0], part.size[1], part.size[2])
		node.mesh = mesh
		node.position = Vector3(part.position[0], part.position[1], part.position[2])
		var material := StandardMaterial3D.new()
		material.albedo_color = color
		material.roughness = 0.9
		node.material_override = material
		parent.add_child(node)


func apply(outfit: Dictionary) -> void:
	appearance = outfit.duplicate(true)
	_paint_operator(outfit)
	base.visible = not outfit.has("full_skin")
	for slot in SLOTS:
		var anchor: Node3D = anchors[slot]
		for child in anchor.get_children():
			anchor.remove_child(child)
			child.queue_free()
		if not outfit.has(slot) or str(outfit[slot]).is_empty():
			continue
		if outfit.has("full_skin") and slot != "full_skin":
			continue
		var key: String = outfit[slot]
		# Resolve catalog keys only; server keys never become arbitrary paths.
		var item: Dictionary = {}
		for candidate in items:
			if candidate.asset_key == key and candidate.slot == slot:
				item = candidate
				break
		if item.is_empty():
			_make_parts(anchor, config.slots[slot], Color("c8c8c8"))
			continue
		var path := "res://assets/" + key + ".tscn"
		if ResourceLoader.exists(path):
			var asset = load(path)
			if asset is PackedScene:
				anchor.add_child(asset.instantiate())
		else:
			if is_instance_valid(operator) and slot != "full_skin":
				var marker := Node3D.new()
				marker.name = "wardrobe_color_" + slot
				anchor.add_child(marker)
				continue
			var tint := Color(config.rarity_colors.get(item.rarity, "c8c8c8"))
			# Different owned items remain visually distinguishable as primitives.
			tint = tint.lightened(float(posmod(key.hash(), 5)) * 0.07)
			_make_parts(anchor, config.slots[slot], tint)


static func preview_outfit(wardrobe: Dictionary, chosen_id: String = "") -> Dictionary:
	var outfit: Dictionary = wardrobe.get("equipped", {}).duplicate(true)
	if not chosen_id.is_empty():
		for item in wardrobe.get("items", []):
			if item.id == chosen_id:
				if item.slot == "full_skin":
					outfit.clear()
				else:
					outfit.erase("full_skin")
				outfit[item.slot] = item.id
	var public: Dictionary = {}
	for slot in outfit:
		for item in wardrobe.get("items", []):
			if item.id == outfit[slot]:
				public[slot] = item.asset_key
	return public


func _process(delta: float) -> void:
	landing_remaining = maxf(0, landing_remaining - delta)


func animate(speed: float, airborne: bool, state: Dictionary = {}) -> void:
	if not is_instance_valid(animator):
		return
	if is_instance_valid(foot_ik):
		foot_ik.enabled_pose = (
			not airborne
			and not state.get("dead", false)
			and (
				state.get("mode", "")
				not in ["slide", "dodge", "hang", "climb", "vault", "mantle", "sit"]
			)
		)
		foot_ik.ground = float(state.get("ground", global_position.y))
	if state.get("dead", false):
		if locomotion != "death":
			animator.play("fall")
			animator.seek(0.2, true)
			animator.pause()
			locomotion = "death"
		if is_instance_valid(upper_body):
			upper_body.select("")
		animation = "death"
		return
	var traversal_active: bool = state.get("mode", "") in ["vault", "mantle"]
	if was_airborne and not airborne and not traversal_active:
		landing_remaining = 0.2
	was_airborne = airborne
	var gait := (
		"jump"
		if airborne
		else "run" if speed > 4 else "jog" if speed > 2.6 else "walk" if speed > 0.2 else "idle"
	)
	if airborne and float(state.get("vertical_velocity", 0)) < 0 and animator.has_animation("fall"):
		gait = "fall"
	elif not airborne and landing_remaining > 0 and animator.has_animation("land"):
		gait = "land"
	if not airborne and state.get("mode", "") == "walk" and speed > 0.2:
		gait = "walk"
	if not airborne and state.get("crouch", false):
		gait = "crouch" if speed > 0.2 else "crouch_idle"
	var action := ""
	if not airborne:
		action = (
			"reload"
			if state.get("reload", false)
			else "fire" if state.get("fire", false) else "aim" if state.get("aim", false) else ""
		)
		if state.get("sprint", false) and speed > 0.2 and action.is_empty():
			gait = "tactical" if state.get("mode", "") == "tactical" else "sprint"
	var movement: Vector2 = state.get("move", Vector2.ZERO)
	if (
		speed > 0.2
		and not airborne
		and not state.get("crouch", false)
		and (state.get("aim", false) or state.get("fire", false))
	):
		var side := "left" if movement.x < -0.2 else "right" if movement.x > 0.2 else ""
		if movement.y > 0.2:
			gait = "backward_" + side if not side.is_empty() else "backward"
		elif absf(movement.y) < 0.2 and not side.is_empty():
			gait = "strafe_" + side
		elif movement.y < -0.2 and not side.is_empty():
			gait = "forward_" + side
	if not airborne and state.get("slide", false):
		gait = "slide"
		action = ""
	elif not airborne and state.get("dodge", false):
		gait = "dodge"
		action = ""
	if not airborne and landing_remaining > 0 and not traversal_active:
		gait = "land"
		action = ""
	var traversal_mode: String = state.get("mode", "")
	if traversal_mode in ["vault", "mantle", "climb", "hang"]:
		gait = (
			"fall"
			if traversal_mode == "hang"
			else "mantle" if traversal_mode == "climb" else traversal_mode
		)
		action = ""
	if locomotion != gait and animator.has_animation(gait):
		animator.play(gait, 0.18)
		locomotion = gait
	animator.speed_scale = (
		clampf(
			speed / float(gait_speeds[gait]),
			0.35,
			float(operator_profile.get("max_animation_rate", 1.8))
		)
		if gait_speeds.has(gait) and float(gait_speeds[gait]) > 0
		else 1.0
	)
	if gait in ["vault", "mantle"] and animator.has_animation(gait):
		var duration := 0.9 if gait == "vault" else 0.7
		var progress := float(state.get("traversal", {}).get("elapsed", 0)) / duration
		animator.pause()
		animator.seek(
			clampf(
				progress * animator.get_animation(gait).length,
				0,
				animator.get_animation(gait).length - 0.001
			),
			true
		)
	if is_instance_valid(upper_body):
		upper_body.state = state
		upper_body.weapon_class = state.get("weapon_class", "")
		upper_body.carrying = gait in ["slide", "dodge"] and operator_profile.has("carry_prefixes")
		upper_body.select("idle" if upper_body.carrying else action)
	if traversal_mode == "hang":
		animator.pause()
		animator.seek(0.08, true)
		if is_instance_valid(upper_body):
			upper_body._process_modification()
	elif traversal_mode == "climb":
		animator.pause()
		animator.seek(
			(
				clampf(float(state.get("traversal", {}).get("elapsed", 0)) / .9, 0, .999)
				* animator.get_animation("mantle").length
			),
			true
		)
	animation = (
		traversal_mode
		if traversal_mode in ["hang", "climb"]
		else action if not action.is_empty() else gait
	)


func _paint_operator(outfit: Dictionary) -> void:
	if not is_instance_valid(operator):
		return
	for mesh_node in operator.find_children("*", "MeshInstance3D", true, false):
		for surface in range(mesh_node.mesh.get_surface_count()):
			var source = mesh_node.mesh.surface_get_material(surface)
			if (
				not source is StandardMaterial3D
				or not (
					source.resource_name.begins_with("operator_")
					or operator_profile.get("material_slots", {}).has(source.resource_name)
				)
			):
				continue
			var slot: String = operator_profile.get("material_slots", {}).get(
				source.resource_name, source.resource_name.trim_prefix("operator_")
			)
			for mesh_slot in operator_profile.get("mesh_slots", {}):
				if mesh_node.name in operator_profile.mesh_slots[mesh_slot]:
					slot = mesh_slot
			if not outfit.has(slot):
				mesh_node.set_surface_override_material(surface, null)
				continue
			var key: String = outfit[slot]
			var rarity := "common"
			for item in items:
				if item.asset_key == key and item.slot == slot:
					rarity = item.rarity
			var material = source.duplicate()
			var tint := Color(config.rarity_colors.get(rarity, "c8c8c8")).lightened(
				float(posmod(key.hash(), 5)) * 0.07
			)
			material.albedo_color = (
				source.albedo_color.lerp(tint, 0.16)
				if (
					operator_profile.get("preserve_finish", false)
					or operator_profile.get("id", "") == "warden"
				)
				else tint
			)
			mesh_node.set_surface_override_material(surface, material)


func weapon_transform(grips: Dictionary, kind: String) -> Dictionary:
	if is_instance_valid(upper_body) and not upper_body.weapon_socket.is_empty():
		return upper_body.weapon_socket
	if not is_instance_valid(operator_skeleton):
		return {}
	var palms: Dictionary = WeaponPose.points(operator_skeleton, operator_profile, self)
	if is_instance_valid(upper_body) and not upper_body.palms.is_empty():
		palms = upper_body.palms
	if palms.is_empty():
		return {}
	return {"transform": WeaponPose.socket(palms, grips, kind)}
