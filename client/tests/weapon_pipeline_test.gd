extends SceneTree
## Checks the data-driven LOD registry and client asset selection without rendering.
const Models = preload("res://scripts/weapon_models.gd")


func _initialize() -> void:
	var hub: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/client_hub.json")
	)
	var world: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/world.json")
	)
	assert(hub.weapon_models.size() == 13)
	var ar4: Dictionary = hub.weapon_models.ar4
	assert(not bool(ar4.approved))
	assert(str(ar4.browser_model) == "weapons/ar4.glb")
	assert(str(ar4.native_model) == "res://assets/weapons/ar4.glb")
	assert(int(ar4.triangles) == 13526)
	assert(str(ar4.source_license) == "CC0-1.0")
	assert(str(ar4.candidate_license) == "CC0-1.0")
	assert(ar4.lods.size() == 3)
	var weapon: Dictionary = {}
	for candidate in world.zones[0].training.weapons:
		if str(candidate.id) == "ar4":
			weapon = candidate
	assert(str(weapon.asset) == "ar4")
	assert(Models.asset_path(ar4) == "res://assets/weapons/ar4.glb")
	assert(Models.asset_path(ar4, "third") == "res://assets/weapons/ar4.glb")
	var approved := ar4.duplicate(true)
	approved.approved = true
	assert(Models.asset_path(approved) == "res://assets/weapons/ar4_lod0.glb")
	assert(Models.asset_path(approved, "third") == "res://assets/weapons/ar4_lod2.glb")
	var candidate_only := {
		"approved": false,
		"lods": ar4.lods,
	}
	assert(Models.asset_path(candidate_only) == "")
	assert(Models.asset_path(candidate_only, "third") == "")
	for lod in ar4.lods:
		var native_path := str(lod.native_model)
		assert(native_path.begins_with("res://assets/weapons/"))
		assert(FileAccess.file_exists(native_path), native_path)
		assert(
			FileAccess.file_exists(
				"res://assets/weapons/" + str(lod.browser_model).trim_prefix("weapons/")
			),
			str(lod.browser_model)
		)
	assert(int(ar4.lods[0].triangles) == 15120)
	assert(int(ar4.lods[1].triangles) == 7498)
	assert(int(ar4.lods[2].triangles) == 2813)
	assert(int(ar4.lods[0].triangles) >= 12000 and int(ar4.lods[0].triangles) <= 18000)
	assert(int(ar4.lods[2].triangles) <= 3000)
	for id in hub.weapon_models:
		var definition: Dictionary = hub.weapon_models[id]
		var active := Models.asset_path(definition)
		assert(active.begins_with("res://assets/weapons/"), id + " active path")
		assert(FileAccess.file_exists(active), id + " active model")
	print("PASS AR-4 candidate LOD registry, unapproved fallback selection and native files")
	quit()
