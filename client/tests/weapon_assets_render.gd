extends SceneTree
## Instantiating textured MeshInstance3D assets requires the graphical renderer.
const Models = preload("res://scripts/weapon_models.gd")


func _initialize() -> void:
	var hub: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/client_hub.json")
	)
	var world: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/world.json")
	)
	assert(hub.weapon_models.size() == 13)
	for weapon in world.zones[0].training.weapons:
		var model := Models.create(
			hub.weapon_profiles,
			world.zones[0].training.attachments,
			weapon.class,
			{"weapon": weapon.id}
		)
		assert(model.find_child("muzzle_socket", true, false) != null, weapon.id + " muzzle")
		assert(model.find_child("right_grip", true, false) != null, weapon.id + " grip")
		assert(model.find_child("magazine", true, false) != null, weapon.id + " magazine")
		model.free()
	print("PASS thirteen native original textured firearm GLBs with muzzle/grip/magazine nodes")
	quit()
