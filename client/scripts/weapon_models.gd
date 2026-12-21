extends RefCounted
## Shared preview/gameplay construction from authored weapon and part contours.


static func asset_path(definition: Dictionary, detail: String = "first") -> String:
	if definition.is_empty():
		return ""
	var lods: Variant = definition.get("lods", [])
	if bool(definition.get("approved", false)) and lods is Array and not lods.is_empty():
		var wanted := 2 if detail == "third" else 0
		for lod in lods:
			if lod is Dictionary and int(lod.get("level", -1)) == wanted:
				return str(lod.get("native_model", ""))
		var first: Variant = lods[0]
		if first is Dictionary:
			return str(first.get("native_model", ""))
	return str(definition.get("native_model", ""))


static func create(
	profiles: Dictionary,
	attachments: Array,
	kind: String,
	loadout: Dictionary,
	detail: String = "first"
) -> Node3D:
	var root := Node3D.new()
	var definitions: Dictionary = (
		JSON
		. parse_string(FileAccess.get_file_as_string("res://data/client_hub.json"))
		. get("weapon_models", {})
	)
	var definition: Dictionary = definitions.get(loadout.get("weapon", ""), {})
	var metal := StandardMaterial3D.new()
	metal.albedo_color = Color("3e4747")
	metal.metallic = 0.72
	metal.roughness = 0.42
	var length := float(definition.get("length", 0))
	var model_path := asset_path(definition, detail)
	var loaded_model := false
	if not model_path.is_empty() and ResourceLoader.exists(model_path):
		var asset = load(model_path)
		if asset is PackedScene:
			root.add_child(asset.instantiate())
			loaded_model = true
	if not loaded_model:
		var polygon := PackedVector2Array()
		for point in profiles.get(kind, profiles.rifle):
			polygon.append(Vector2(point[0], point[1]))
			if definition.is_empty():
				length = maxf(length, point[0])
		var receiver := CSGPolygon3D.new()
		receiver.polygon = polygon
		receiver.depth = 0.065
		receiver.rotation.y = PI / 2
		receiver.material = metal
		root.add_child(receiver)
	for slot in ["optic", "muzzle", "grip", "barrel", "stock", "magazine", "ammunition"]:
		for part in attachments:
			if part.id != loadout.get(slot, "") or part.slot != slot or not kind in part.classes:
				continue
			var node := MeshInstance3D.new()
			node.name = part.id
			var mesh := BoxMesh.new()
			mesh.size = Vector3(part.size[0], part.size[1], part.size[2])
			node.mesh = mesh
			if slot in ["muzzle", "barrel"] or (slot == "optic" and float(part.magnification) > 1):
				var cylinder := CylinderMesh.new()
				cylinder.top_radius = float(part.size[0]) / 2
				cylinder.bottom_radius = cylinder.top_radius
				cylinder.height = float(part.size[2])
				cylinder.radial_segments = 16
				node.mesh = cylinder
				node.rotation.x = PI / 2
			node.position = Vector3(part.position[0], part.position[1], part.position[2])
			if slot == "muzzle":
				node.position.z = -length - float(part.size[2]) / 2
				node.position.y = 0.042
			if slot == "optic" and kind == "pistol":
				node.position.z = -0.19
			if slot == "magazine" and kind == "pistol":
				node.position = Vector3(0, -0.24, -0.08)
			var material := metal.duplicate()
			material.albedo_color = Color("303c43") if slot == "optic" else Color("222d2d")
			node.material_override = material
			root.add_child(node)
	return root


static func animate_parts(root: Node3D, reload_fraction: float, firing: bool) -> void:
	var magazine := root.find_child("magazine", true, false)
	if magazine is Node3D:
		magazine.position.y = -0.18 * sin(PI * clampf(reload_fraction, 0, 1))
	var bolt := root.find_child("slide", true, false)
	if bolt == null:
		bolt = root.find_child("bolt", true, false)
	if bolt is Node3D:
		bolt.position.z = 0.025 if firing else 0.0
