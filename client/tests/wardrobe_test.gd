extends SceneTree
const Rig = preload("res://scripts/character_rig.gd")


func _initialize() -> void:
	var wardrobe := {
		"equipped": {"head": "cap"},
		"items":
		[
			{"id": "cap", "slot": "head", "asset_key": "wardrobe/head/cap"},
			{"id": "skin", "slot": "full_skin", "asset_key": "wardrobe/full_skin/skin"},
			{"id": "shirt", "slot": "top", "asset_key": "wardrobe/top/shirt"}
		]
	}
	assert(Rig.preview_outfit(wardrobe).head == "wardrobe/head/cap")
	var preview := Rig.preview_outfit(wardrobe, "skin")
	assert(preview.size() == 1 and preview.has("full_skin"))
	assert(wardrobe.equipped.head == "cap", "Preview mutated confirmed outfit")
	wardrobe.equipped = {"full_skin": "skin"}
	preview = Rig.preview_outfit(wardrobe, "shirt")
	assert(not preview.has("full_skin") and preview.top == "wardrobe/top/shirt")
	assert(Rig.preview_outfit(wardrobe, "foreign") == Rig.preview_outfit(wardrobe))
	print("PASS isolated wardrobe preview/slot/full-skin/unknown-item behavior")
	quit()
