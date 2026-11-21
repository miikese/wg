extends RefCounted
## Shared preview/gameplay construction from authored weapon and part contours.


static func create(
	profiles: Dictionary, attachments: Array, kind: String, loadout: Dictionary
) -> Node3D:
	var root := Node3D.new()
	var polygon := PackedVector2Array()
	var length := 0.0
	for point in profiles.get(kind, profiles.rifle):
		polygon.append(Vector2(point[0], point[1]))
		length = maxf(length, point[0])
	var receiver := CSGPolygon3D.new()
	receiver.polygon = polygon
	receiver.depth = 0.065
	receiver.rotation.y = PI / 2
	var metal := StandardMaterial3D.new()
	metal.albedo_color = Color("3e4747")
	metal.metallic = 0.72
	metal.roughness = 0.42
	receiver.material = metal
	root.add_child(receiver)
	for slot in ["optic", "muzzle", "grip"]:
		for part in attachments:
			if part.id != loadout.get(slot, "") or part.slot != slot or not kind in part.classes:
				continue
			var node := MeshInstance3D.new()
			node.name = part.id
			var mesh := BoxMesh.new()
			mesh.size = Vector3(part.size[0], part.size[1], part.size[2])
			node.mesh = mesh
			node.position = Vector3(part.position[0], part.position[1], part.position[2])
			if slot == "muzzle":
				node.position.z = -length - float(part.size[2]) / 2
			if slot == "optic" and kind == "pistol":
				node.position.z = -0.19
			var material := metal.duplicate()
			material.albedo_color = Color("303c43") if slot == "optic" else Color("222d2d")
			node.material_override = material
			root.add_child(node)
	return root
