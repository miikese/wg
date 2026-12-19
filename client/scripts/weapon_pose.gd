extends RefCounted
## Fit authored grip points to animated palms, in character coordinates.


static func points(rig: Skeleton3D, profile: Dictionary, owner: Node3D) -> Dictionary:
	var result := {}
	for side in ["right", "left"]:
		var bone := rig.find_bone(profile.get("grip_bones", {}).get(side, "hand_" + side))
		if bone < 0:
			return {}
		result[side] = owner.to_local(rig.to_global(rig.get_bone_global_pose(bone).origin))
	return result


static func socket(palms: Dictionary, grips: Dictionary, kind: String) -> Transform3D:
	var right := Vector3(grips.right[0], grips.right[1], grips.right[2])
	var left := Vector3(grips.left[0], grips.left[1], grips.left[2])
	var source := left - right
	var target: Vector3 = palms.left - palms.right
	var basis := Basis.looking_at(target) * Basis.looking_at(source).inverse()
	var factor := clampf(target.length() / source.length(), 0.75, 1.3)
	if kind == "pistol":
		basis = Basis.IDENTITY
		factor = 1.0
	basis = basis.scaled(Vector3.ONE * factor)
	return Transform3D(basis, palms.right - basis * right)


static func _rotate_world(rig: Skeleton3D, bone: int, rotation: Quaternion) -> void:
	var global_basis := Basis(rotation) * rig.get_bone_global_pose(bone).basis
	var parent := rig.get_bone_parent(bone)
	var local_basis := rig.get_bone_global_pose(parent).basis.inverse() * global_basis
	rig.set_bone_pose_rotation(bone, local_basis.get_rotation_quaternion())
	rig.force_update_all_bone_transforms()


static func solve_weapon(
	rig: Skeleton3D, profile: Dictionary, owner: Node3D, grips: Dictionary, transform: Transform3D
) -> void:
	var palms := points(rig, profile, owner)
	if palms.is_empty():
		return
	for side in ["right", "left"]:
		var point := Vector3(grips[side][0], grips[side][1], grips[side][2])
		_solve_arm(rig, profile, side, rig.to_local(owner.to_global(transform * point)))


## True when `ancestor` sits at or above `bone` in the skeleton hierarchy.
static func _is_ancestor(rig: Skeleton3D, ancestor: int, bone: int) -> bool:
	var node := rig.get_bone_parent(bone)
	while node >= 0:
		if node == ancestor:
			return true
		node = rig.get_bone_parent(node)
	return false


static func _solve_arm(
	rig: Skeleton3D,
	profile: Dictionary,
	side: String,
	desired: Vector3,
	align_positions: bool = false,
	pole: Vector3 = Vector3.ZERO
) -> void:
	var mapping: Dictionary = profile.get("bones", {})
	var upper := rig.find_bone(mapping.get("arm_" + side, ""))
	var lower := rig.find_bone(mapping.get("forearm_" + side, ""))
	var hand := rig.find_bone(mapping.get("hand_" + side, ""))
	var finger := rig.find_bone(profile.get("grip_bones", {}).get(side, ""))
	if mini(mini(upper, lower), mini(hand, finger)) < 0:
		return
	# The shipped operator hangs the foot off a separate ankle bone under the
	# skeleton root instead of under the shin, and the toe is a sibling of the
	# foot under that ankle. `hand` is therefore not always a descendant of
	# `lower`: writing `hand` alone shears the foot away from its toe and IK
	# helper while the shin points somewhere the ankle never goes, which is what
	# snapped the knee and twisted the ankle for a frame. Move the nearest
	# ancestor instead so the whole foot travels as one unit and the shin really
	# meets the ankle. The arm chain is properly nested and keeps the old path.
	var end := hand
	if not _is_ancestor(rig, lower, hand):
		var carrier := rig.get_bone_parent(hand)
		if carrier >= 0:
			end = carrier
	var goal := finger if end == hand else hand
	var a := rig.get_bone_global_pose(upper).origin
	var b := rig.get_bone_global_pose(lower).origin
	var c := rig.get_bone_global_pose(end).origin
	var wrist_basis := rig.get_bone_global_pose(hand).basis
	# `desired` is where `goal` must land, so aim `end` at that point minus the
	# authored offset between them.
	var target := desired - (rig.get_bone_global_pose(goal).origin - c)
	var first := a.distance_to(b)
	var second := b.distance_to(c)
	var direction := (target - a).normalized()
	var distance := clampf(
		a.distance_to(target), absf(first - second) + 0.001, first + second - 0.001
	)
	var bend := b - a - direction * (b - a).dot(direction)
	if bend.length_squared() < 0.000001:
		# Collinear limb: the bend plane is undefined, so fall back to the
		# caller's pole (knee points the way the character faces) instead of a
		# world axis that would flip the knee sideways for a frame.
		if pole != Vector3.ZERO:
			bend = pole - direction * pole.dot(direction)
		else:
			bend = Vector3.LEFT if side == "left" else Vector3.RIGHT
		if bend.length_squared() < 0.000001:
			bend = Vector3.LEFT if side == "left" else Vector3.RIGHT
	var cosine := clampf(
		(first * first + distance * distance - second * second) / (2 * first * distance), -1, 1
	)
	var elbow := (
		a + direction * first * cosine + bend.normalized() * first * sqrt(1 - cosine * cosine)
	)
	_rotate_world(rig, upper, Quaternion((b - a).normalized(), (elbow - a).normalized()))
	if align_positions:
		var lower_parent := rig.get_bone_parent(lower)
		rig.set_bone_pose_position(
			lower, rig.get_bone_global_pose(lower_parent).affine_inverse() * elbow
		)
		rig.force_update_all_bone_transforms()
	b = rig.get_bone_global_pose(lower).origin
	c = rig.get_bone_global_pose(end).origin
	_rotate_world(rig, lower, Quaternion((c - b).normalized(), (target - b).normalized()))
	var parent := rig.get_bone_parent(hand)
	if end == hand:
		# Keep the authored wrist orientation so the weapon stays level.
		var local := rig.get_bone_global_pose(parent).basis.inverse() * wrist_basis
		rig.set_bone_pose_rotation(hand, local.get_rotation_quaternion())
	if align_positions:
		if end == hand:
			rig.set_bone_pose_position(
				hand, rig.get_bone_global_pose(parent).affine_inverse() * target
			)
		else:
			# Translate the ankle so foot, toe and IK helper move together.
			var carrier_parent := rig.get_bone_parent(end)
			rig.set_bone_pose_position(
				end, rig.get_bone_global_pose(carrier_parent).affine_inverse() * target
			)
	rig.force_update_all_bone_transforms()


static func hold(
	rig: Skeleton3D, profile: Dictionary, owner: Node3D, holds: Dictionary, state: Dictionary
) -> Transform3D:
	var head := rig.find_bone(profile.bones.head)
	var mode := (
		"aim"
		if state.get("aim", false) or state.get("fire", false)
		else (
			"tactical"
			if state.get("mode", "") == "tactical"
			else "sprint" if state.get("sprint", false) else "carry"
		)
	)
	var definition: Dictionary = holds[mode]
	var offset: Array = definition.offset
	var point := (
		owner.to_local(rig.to_global(rig.get_bone_global_pose(head).origin))
		+ Vector3(offset[0], offset[1], offset[2])
	)
	var pitch := float(definition.pitch) + (float(state.get("pitch", 0)) if mode == "aim" else 0.0)
	return Transform3D(Basis(Vector3.RIGHT, pitch), point)


static func grip_ledge(rig: Skeleton3D, profile: Dictionary, ledge: Dictionary) -> void:
	for side in ["right", "left"]:
		var contact: Dictionary = ledge[side]
		_solve_arm(rig, profile, side, rig.to_local(Vector3(contact.x, contact.y, contact.z)))
