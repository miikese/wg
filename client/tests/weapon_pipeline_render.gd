extends SceneTree
## Loads the imported AR-4 candidate LODs through Godot's glTF importer.
const SOCKETS = [
	"muzzle_socket",
	"ejection_port",
	"optic_socket",
	"right_grip",
	"left_grip",
	"magazine",
	"underbarrel",
]


func _count_triangles(node: Node, total: Array, textured: Array) -> void:
	if node is MeshInstance3D:
		var mesh: Mesh = node.mesh
		assert(mesh != null)
		total[0] += int(mesh.get_faces().size() / 3)
		var material: Material = mesh.surface_get_material(0)
		assert(material is StandardMaterial3D)
		assert((material as StandardMaterial3D).albedo_texture != null)
		textured[0] += 1
	for child in node.get_children():
		_count_triangles(child, total, textured)


func _initialize() -> void:
	var hub: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://data/client_hub.json")
	)
	var ar4: Dictionary = hub.weapon_models.ar4
	assert(ar4.lods.size() == 3)
	for lod in ar4.lods:
		var scene: PackedScene = load(str(lod.native_model))
		assert(scene != null, str(lod.native_model))
		var model: Node = scene.instantiate()
		get_root().add_child(model)
		for socket in SOCKETS:
			assert(
				model.find_child(socket, true, false) != null,
				str(lod.native_model) + " missing " + socket
			)
		var total := [0]
		var textured := [0]
		_count_triangles(model, total, textured)
		assert(total[0] == int(lod.triangles), str(lod.native_model) + " triangles")
		assert(textured[0] > 0)
		model.queue_free()
		await process_frame
	print("PASS imported AR-4 LOD0/LOD1/LOD2 render with seven sockets and one textured material")
	quit()
