extends Node3D
## Bone attachments give imported modular meshes stable slot anchors.
const SLOTS := ["head", "top", "bottom", "shoes", "accessory", "full_skin"]
var config: Dictionary = JSON.parse_string(
	FileAccess.get_file_as_string("res://data/client_rig.json")
)
var items: Array = JSON.parse_string(FileAccess.get_file_as_string("res://data/items.json"))
var skeleton: Skeleton3D
var base: Node3D
var anchors: Dictionary = {}
var appearance: Dictionary = {}


func _ready() -> void:
	skeleton = Skeleton3D.new()
	add_child(skeleton)
	skeleton.add_bone("root")
	base = Node3D.new()
	add_child(base)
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
