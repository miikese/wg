extends Node3D
## Render authoritative obstacle definitions as batched, original town props.
var records: Dictionary = {}
var geometry: Dictionary = {}
var materials: Dictionary = {}
var rooms: Array = []
var blockers: StaticBody3D
var panes: Dictionary = {}
var crack_lines: Dictionary = {}


func configure(zone: Dictionary) -> void:
	blockers = StaticBody3D.new()
	add_child(blockers)
	var cube := BoxMesh.new()
	var cylinder := CylinderMesh.new()
	cylinder.top_radius = 0.5
	cylinder.bottom_radius = 0.5
	cylinder.height = 1
	cylinder.radial_segments = 8
	var leaf := SphereMesh.new()
	leaf.radius = 0.5
	leaf.height = 1
	leaf.radial_segments = 8
	leaf.rings = 4
	geometry = {"box": cube, "cylinder": cylinder, "leaf": leaf}
	for road in zone.get("roads", []):
		var p := Vector3(road.position.x, 0.015, road.position.z)
		_emit("box", p, Vector3(road.size.x, 0.03, road.size.z), Color("43504e"))
		var vertical: bool = road.size.z > road.size.x
		var length: float = road.size.z if vertical else road.size.x
		var width: float = road.size.x if vertical else road.size.z
		for side in [-1, 1]:
			var offset := (
				Vector3(side * (width / 2 + 0.7), 0.06, 0)
				if vertical
				else Vector3(0, 0.06, side * (width / 2 + 0.7))
			)
			_emit(
				"box",
				p + offset,
				Vector3(1.4, 0.15, length) if vertical else Vector3(length, 0.15, 1.4),
				Color("a2a89b")
			)
		for index in range(int(length / 5)):
			var along := -length / 2 + index * 5 + 2
			if absf(along) < 7:
				continue
			_emit(
				"box",
				p + (Vector3(0, 0.025, along) if vertical else Vector3(along, 0.025, 0)),
				Vector3(0.12, 0.02, 2) if vertical else Vector3(2, 0.02, 0.12),
				Color("d7bf73")
			)
	for definition in zone.get("colliders", []):
		if not str(definition.get("source", "")).is_empty():
			continue
		_obstacle(definition)
	for id in zone.get("building_ids", []):
		var definition: Dictionary = JSON.parse_string(
			FileAccess.get_file_as_string("res://data/buildings/" + id + ".json")
		)
		_room(definition)
	_commit()


func _emit(
	kind: String, point: Vector3, size: Vector3, color: Color, yaw: float = 0, tag: String = "solid"
) -> void:
	var key := kind + ":" + tag
	if not records.has(key):
		records[key] = []
	records[key].append({"point": point, "size": size, "color": color, "yaw": yaw})


func _material(tag: String) -> StandardMaterial3D:
	if not materials.has(tag):
		var material := StandardMaterial3D.new()
		material.vertex_color_use_as_albedo = true
		material.roughness = 0.85
		if tag.begins_with("glass"):
			material.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
			material.emission_enabled = true
			material.emission = Color("ffd893")
			material.emission_energy_multiplier = 0
		if tag == "glow":
			material.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		materials[tag] = material
	return materials[tag]


func _commit() -> void:
	for key in records:
		var words: PackedStringArray = key.split(":", true, 1)
		var mesh: PrimitiveMesh = geometry[words[0]].duplicate()
		mesh.material = _material(words[1])
		var batch := MultiMesh.new()
		batch.transform_format = MultiMesh.TRANSFORM_3D
		batch.use_colors = true
		batch.mesh = mesh
		batch.instance_count = records[key].size()
		for index in range(batch.instance_count):
			var item: Dictionary = records[key][index]
			batch.set_instance_transform(
				index, Transform3D(Basis(Vector3.UP, item.yaw).scaled(item.size), item.point)
			)
			batch.set_instance_color(index, item.color)
		var instance := MultiMeshInstance3D.new()
		instance.multimesh = batch
		add_child(instance)
		if words[1].begins_with("glass@"):
			panes[words[1].substr(6)] = instance


func _block(point: Vector3, size: Vector3, yaw: float = 0, radius: float = 0) -> void:
	var collision := CollisionShape3D.new()
	if radius > 0:
		var shape := CylinderShape3D.new()
		shape.radius = radius
		shape.height = size.y
		collision.shape = shape
	else:
		var shape := BoxShape3D.new()
		shape.size = size
		collision.shape = shape
	collision.position = point
	collision.rotation.y = yaw
	blockers.add_child(collision)


func _obstacle(c: Dictionary) -> void:
	var p := Vector3(c.position.x, 0, c.position.z)
	var color := Color("#" + str(c.color))
	var height := float(c.height)
	var yaw := float(c.get("yaw", 0))
	var width := float(c.get("size", {}).get("x", c.get("radius", 0.5) * 2))
	var depth := float(c.get("size", {}).get("z", c.get("radius", 0.5) * 2))
	_block(
		p + Vector3(0, height / 2, 0), Vector3(width, height, depth), yaw, float(c.get("radius", 0))
	)
	match c.kind:
		"tree":
			_emit(
				"cylinder",
				p + Vector3(0, height * 0.32, 0),
				Vector3(width, height * 0.64, width),
				Color("725f46")
			)
			for offset in [-0.65, 0.0, 0.65]:
				_emit(
					"leaf",
					p + Vector3(offset, height * 0.78, offset * 0.2),
					Vector3(2.1, 2.4, 2),
					color
				)
		"lamp":
			_emit(
				"cylinder",
				p + Vector3(0, height / 2, 0),
				Vector3(width, height, width),
				Color("454d49")
			)
			_emit(
				"box",
				p + Vector3(0.2, height, 0),
				Vector3(0.6, 0.12, 0.35),
				Color("dfd5a6"),
				0,
				"glow"
			)
		"car":
			_emit(
				"box",
				p + Vector3(0, height * 0.3, 0),
				Vector3(width, height * 0.4, depth),
				color,
				yaw
			)
			_emit(
				"box",
				p + Vector3(0, height * 0.65, 0),
				Vector3(width * 0.83, height * 0.48, depth * 0.5),
				Color("596c70"),
				yaw
			)
			for x in [-1, 1]:
				for z in [-1, 1]:
					var wheel := Vector2(x * width * 0.4, z * depth * 0.32).rotated(-yaw)
					_emit(
						"leaf",
						p + Vector3(wheel.x, 0.24, wheel.y),
						Vector3(0.36, 0.48, 0.48),
						Color("1c2421"),
						yaw
					)
		"fence":
			for index in range(int(width / 1.5) + 1):
				var local := Vector2(-width / 2 + index * 1.5, 0).rotated(-yaw)
				_emit(
					"box",
					p + Vector3(local.x, height / 2, local.y),
					Vector3(0.09, height, 0.09),
					color,
					yaw
				)
			for y in [height * 0.35, height * 0.8]:
				_emit("box", p + Vector3(0, y, 0), Vector3(width, 0.08, 0.08), color, yaw)
		"bench":
			for y in [0.4, 0.7]:
				_emit(
					"box",
					p + Vector3(0, y, 0.15 if y > 0.5 else 0),
					Vector3(width, 0.09, 0.55 if y < 0.5 else 0.08),
					color
				)
			for x in [-0.6, 0.6]:
				_emit("box", p + Vector3(x, 0.22, 0), Vector3(0.1, 0.44, 0.5), Color("424d43"))
		"crate":
			_emit("box", p + Vector3(0, height / 2, 0), Vector3(width, height, depth), color, yaw)
			for x in [-0.3, 0, 0.3]:
				var local := Vector2(x * width, -depth / 2 - 0.015).rotated(-yaw)
				_emit(
					"box",
					p + Vector3(local.x, height / 2, local.y),
					Vector3(0.035, height, 0.025),
					color.darkened(0.25),
					yaw
				)
		"building":
			_emit("box", p + Vector3(0, height / 2, 0), Vector3(width, height, depth), color, yaw)
			_emit(
				"box",
				p + Vector3(0, height + 0.13, 0),
				Vector3(width + 0.3, 0.26, depth + 0.3),
				Color("444e43"),
				yaw
			)
			for x in [-0.3, 0, 0.3]:
				var local := Vector2(x * width, -depth / 2 - 0.02).rotated(-yaw)
				_emit(
					"box",
					p + Vector3(local.x, 1.6, local.y),
					Vector3(0.8, 1, 0.04),
					Color("799da0"),
					yaw
				)


func _point(b: Dictionary, side: String, along: float, y: float) -> Vector3:
	var local := (
		Vector2(along, b.footprint.z / 2 * (1 if side == "front" else -1))
		if side in ["front", "back"]
		else Vector2(b.footprint.x / 2 * (1 if side == "right" else -1), along)
	)
	local = local.rotated(-float(b.yaw))
	return Vector3(b.position.x + local.x, y, b.position.z + local.y)


func _room(b: Dictionary) -> void:
	var color := Color("#" + str(b.wall_color))
	for side in ["front", "back", "left", "right"]:
		var width: float = b.footprint.x if side in ["front", "back"] else b.footprint.z
		var openings: Array = []
		var xs: Array = [-width / 2, width / 2]
		var ys: Array = [0.0, float(b.height)]
		for opening in b.windows + [b.door]:
			if opening.side != side:
				continue
			openings.append(opening)
			xs.append(opening.position.along - opening.size.width / 2)
			xs.append(opening.position.along + opening.size.width / 2)
			ys.append(opening.position.y - opening.size.height / 2)
			ys.append(opening.position.y + opening.size.height / 2)
			if opening != b.door and not opening.get("open", false):
				var glass := Color("a7c9cd")
				glass.a = 0.25
				_emit(
					"box",
					_point(b, side, opening.position.along, opening.position.y),
					(
						Vector3(opening.size.width, opening.size.height, 0.03)
						if side in ["front", "back"]
						else Vector3(0.03, opening.size.height, opening.size.width)
					),
					glass,
					b.yaw,
					"glass@%s:window:%d" % [b.id, b.windows.find(opening)]
				)
		xs.sort()
		ys.sort()
		for x in range(xs.size() - 1):
			for y in range(ys.size() - 1):
				var center := Vector2((xs[x] + xs[x + 1]) / 2, (ys[y] + ys[y + 1]) / 2)
				var hole := false
				for opening in openings:
					if (
						absf(center.x - opening.position.along) < opening.size.width / 2
						and absf(center.y - opening.position.y) < opening.size.height / 2
					):
						hole = true
				var w: float = xs[x + 1] - xs[x]
				var h: float = ys[y + 1] - ys[y]
				if hole or w <= 0 or h <= 0:
					continue
				var size := (
					Vector3(w, h, b.wall_thickness)
					if side in ["front", "back"]
					else Vector3(b.wall_thickness, h, w)
				)
				_emit("box", _point(b, side, center.x, center.y), size, color, b.yaw)
				_block(_point(b, side, center.x, center.y), size, b.yaw)
	_emit(
		"box",
		Vector3(b.position.x, -0.03, b.position.z),
		Vector3(b.footprint.x, 0.06, b.footprint.z),
		Color("#" + str(b.floor_color)),
		b.yaw
	)
	var roof := MeshInstance3D.new()
	var roof_mesh := BoxMesh.new()
	roof_mesh.size = Vector3(b.footprint.x + 0.15, b.roof.thickness, b.footprint.z + 0.15)
	roof.mesh = roof_mesh
	var paint := StandardMaterial3D.new()
	paint.albedo_color = Color("#" + str(b.roof.color))
	roof.material_override = paint
	roof.position = Vector3(b.position.x, b.height + b.roof.thickness / 2, b.position.z)
	roof.rotation.y = b.yaw
	add_child(roof)
	rooms.append({"definition": b, "roof": roof})


func update_player(position: Vector2, first: bool, height: float = 0) -> void:
	for room in rooms:
		var b: Dictionary = room.definition
		var local := (position - Vector2(b.position.x, b.position.z)).rotated(b.yaw)
		room.roof.visible = (
			first
			or height >= float(b.height)
			or absf(local.x) > b.footprint.x / 2
			or absf(local.y) > b.footprint.z / 2
		)


func update_surfaces(states: Dictionary) -> void:
	for id in states:
		if not panes.has(id):
			continue
		var state: Dictionary = states[id]
		panes[id].visible = not state.broken
		if state.broken:
			if crack_lines.has(id):
				crack_lines[id].visible = false
			continue
		if int(state.hits) == 0:
			continue
		if crack_lines.has(id) and crack_lines[id].get_meta("hits") == state.hits:
			continue
		if crack_lines.has(id):
			crack_lines[id].queue_free()
		var surface := SurfaceTool.new()
		surface.begin(Mesh.PRIMITIVE_LINES)
		var basis: Basis = panes[id].multimesh.get_instance_transform(0).basis.orthonormalized()
		var pane_size: Vector3 = panes[id].multimesh.get_instance_transform(0).basis.get_scale()
		var tangent: Vector3 = basis.z if pane_size.x < pane_size.z else basis.x
		var normal: Vector3 = basis.x if pane_size.x < pane_size.z else basis.z
		for contact in state.get("cracks", []):
			var origin := Vector3(contact.x, contact.y, contact.z) + normal * 0.02
			for index in 7:
				var angle := index * TAU / 7
				var length := 0.07 + (index % 3) * 0.045
				surface.add_vertex(origin)
				surface.add_vertex(
					origin + (tangent * cos(angle) + Vector3.UP * sin(angle)) * length
				)
		var line := MeshInstance3D.new()
		line.mesh = surface.commit()
		var paint := StandardMaterial3D.new()
		paint.albedo_color = Color("e8f7fa")
		paint.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		line.material_override = paint
		line.set_meta("hits", state.hits)
		add_child(line)
		crack_lines[id] = line
