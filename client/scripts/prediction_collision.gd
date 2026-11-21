extends RefCounted
## Swept-circle X/Z prediction matching Go world/collision.go and browser collision.js.
## Immutable content index. Native physics does not override server positions.
const TacticalMovement = preload("res://scripts/tactical_movement.gd")
const EPS := 0.00000001
var parts: Array[Dictionary] = []
var cells: Dictionary = {}
var radius := 0.4
var cell_size := 8.0


func configure(zone: Dictionary) -> void:
	parts.clear()
	cells.clear()
	radius = float(zone.get("player_radius", 0.4))
	cell_size = float(zone.get("collision_cell_size", 8.0))
	for collider in zone.get("colliders", []):
		_parts(collider)
	for index in parts.size():
		var part := parts[index]
		var extent := Vector2.ONE * float(part.radius)
		if part.radius == 0:
			var cosine := absf(cos(part.yaw))
			var sine := absf(sin(part.yaw))
			extent = (
				Vector2(
					part.size.x * cosine + part.size.y * sine,
					part.size.x * sine + part.size.y * cosine
				)
				/ 2
			)
		var low: Vector2 = (part.position - extent) / cell_size
		var high: Vector2 = (part.position + extent) / cell_size
		for x in range(floori(low.x), floori(high.x) + 1):
			for z in range(floori(low.y), floori(high.y) + 1):
				var key := Vector2i(x, z)
				if not cells.has(key):
					cells[key] = []
				cells[key].append(index)


func _parts(collider: Dictionary) -> void:
	var center := TacticalMovement.vector(collider.position)
	var shape := TacticalMovement.vector(collider.get("size", {}))
	var yaw := float(collider.get("yaw", 0))
	if not collider.has("gap") or collider.shape == "circle":
		parts.append(
			{
				"position": center,
				"size": shape,
				"yaw": yaw,
				"radius": float(collider.get("radius", 0))
			}
		)
		return
	var half := shape / 2
	var gap: Dictionary = collider.gap
	var x0: float = gap.offset - gap.width / 2
	var x1: float = gap.offset + gap.width / 2
	var z0 := -half.y
	var z1 := half.y
	match gap.side:
		"front":
			z0 = half.y - gap.depth
		"back":
			z1 = -half.y + gap.depth
		"left":
			x0 = -half.x
			x1 = -half.x + gap.depth
			z0 = gap.offset - gap.width / 2
			z1 = gap.offset + gap.width / 2
		"right":
			x0 = half.x - gap.depth
			x1 = half.x
			z0 = gap.offset - gap.width / 2
			z1 = gap.offset + gap.width / 2
	for rect in [
		Vector4(-half.x, x0, -half.y, half.y),
		Vector4(x1, half.x, -half.y, half.y),
		Vector4(x0, x1, -half.y, z0),
		Vector4(x0, x1, z1, half.y)
	]:
		if rect.y - rect.x > EPS and rect.w - rect.z > EPS:
			parts.append(
				{
					"position":
					center + Vector2((rect.x + rect.y) / 2, (rect.z + rect.w) / 2).rotated(-yaw),
					"size": Vector2(rect.y - rect.x, rect.w - rect.z),
					"yaw": yaw,
					"radius": 0.0
				}
			)


func _query(start: Vector2, finish: Vector2) -> Array:
	var ids: Dictionary = {}
	var low := (start.min(finish) - Vector2.ONE * radius) / cell_size
	var high := (start.max(finish) + Vector2.ONE * radius) / cell_size
	for x in range(floori(low.x), floori(high.x) + 1):
		for z in range(floori(low.y), floori(high.y) + 1):
			for index in cells.get(Vector2i(x, z), []):
				ids[index] = true
	var result := ids.keys()
	result.sort()
	return result


func clear_at(point: Vector2, size: float = -1.0) -> bool:
	if size < 0:
		size = radius
	for index in _query(point, point):
		var part := parts[index]
		var local: Vector2 = (point - part.position).rotated(part.yaw)
		if part.radius > 0:
			if local.length() < part.radius + size - EPS:
				return false
		else:
			var half: Vector2 = part.size / 2
			if (local - local.clamp(-half, half)).length() < size - EPS:
				return false
	return true


static func _box(point: Vector2, displacement: Vector2, half: Vector2) -> float:
	var entry := -INF
	var exit := INF
	for axis in 2:
		if absf(displacement[axis]) < 0.000000000000001:
			if absf(point[axis]) >= half[axis] - EPS:
				return 1.0
			continue
		var a := (-half[axis] - point[axis]) / displacement[axis]
		var b := (half[axis] - point[axis]) / displacement[axis]
		entry = maxf(entry, minf(a, b))
		exit = minf(exit, maxf(a, b))
	return 1.0 if entry > exit or exit <= EPS or entry >= 1 else maxf(0, entry)


static func _circle(point: Vector2, displacement: Vector2, size: float) -> float:
	var a := displacement.length_squared()
	if a == 0:
		return 1.0
	var b := point.dot(displacement)
	var discriminant := b * b - a * (point.length_squared() - size * size)
	if discriminant <= 0.000000000001 * a * size * size or b >= 0:
		return 1.0
	var entry := (-b - sqrt(discriminant)) / a
	return 1.0 if entry < -EPS or entry >= 1 else maxf(0, entry)


func _axis(start: Vector2, finish: Vector2) -> Vector2:
	var contact := 1.0
	for index in _query(start, finish):
		var part := parts[index]
		var point: Vector2 = (start - part.position).rotated(part.yaw)
		var displacement: Vector2 = (finish - start).rotated(part.yaw)
		if part.radius > 0:
			contact = minf(contact, _circle(point, displacement, part.radius + radius))
		else:
			var half: Vector2 = part.size / 2
			contact = minf(contact, _box(point, displacement, half + Vector2(radius, 0)))
			contact = minf(contact, _box(point, displacement, half + Vector2(0, radius)))
			for x in [-half.x, half.x]:
				for z in [-half.y, half.y]:
					contact = minf(contact, _circle(point - Vector2(x, z), displacement, radius))
	if contact < 1:
		contact = maxf(0, contact - EPS / maxf(start.distance_to(finish), EPS))
	return start.lerp(finish, contact)


func move(position: Vector2, velocity: Vector2, seconds: float, bounds: Dictionary) -> Vector2:
	var displacement := velocity * seconds
	var low := TacticalMovement.vector(bounds.min)
	var high := TacticalMovement.vector(bounds.max)
	var steps := maxi(1, ceili(maxf(absf(displacement.x), absf(displacement.y)) / (radius * 0.5)))
	if parts.is_empty():
		return (position + displacement).clamp(low, high)
	for index in steps:
		position = _axis(
			position,
			Vector2(clampf(position.x + displacement.x / steps, low.x, high.x), position.y)
		)
		position = _axis(
			position,
			Vector2(position.x, clampf(position.y + displacement.y / steps, low.y, high.y))
		)
	return position
