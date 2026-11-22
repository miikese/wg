extends RefCounted
## Contextual hints and disposable playback of content approved by the Go world.
const Collision = preload("res://scripts/prediction_collision.gd")
const Movement = preload("res://scripts/tactical_movement.gd")


static func world_point(building: Dictionary, point: Dictionary) -> Vector2:
	return Movement.vector(building.position) + Movement.vector(point).rotated(-building.yaw)


static func targets(zone: Dictionary) -> Array[Dictionary]:
	var result: Array[Dictionary] = []
	var radius := float(zone.get("player_radius", 0.4))
	for building in zone.get("buildings", []):
		for index in building.windows.size():
			var opening: Dictionary = building.windows[index]
			var sill: float = opening.position.y - opening.size.height / 2
			if (
				not opening.get("traversable", false)
				or not opening.get("open", false)
				or opening.size.width < maxf(0.8, radius * 2)
				or opening.size.height < 1.15
				or sill < 0.6
				or sill > 1.2
				or absf(sill - float(opening.get("sill_height", -1))) > 0.00000001
				or not opening.has("inside_landing")
				or not opening.has("outside_landing")
			):
				continue
			var inside := world_point(building, opening.inside_landing)
			var outside := world_point(building, opening.outside_landing)
			for direction in 2:
				result.append(
					{
						"id": "%s:window:%d:%d" % [building.id, index, direction],
						"kind": "vault",
						"start": inside if direction else outside,
						"end": outside if direction else inside,
						"start_height": 0.0,
						"end_height": 0.0,
						"peak": sill + 0.06,
						"duration": 0.9
					}
				)
	for collider in zone.get("colliders", []):
		if not collider.has("mantle"):
			continue
		var target: Dictionary = collider.mantle
		result.append(
			{
				"id": collider.id,
				"kind": "mantle",
				"start": Movement.vector(target.start),
				"end": Movement.vector(target.landing),
				"start_height": 0.0,
				"end_height": float(target.landing_height),
				"peak": target.height + 0.06,
				"duration": 0.7
			}
		)
	return result


static func at_height(zone: Dictionary, height: float):
	var collision := Collision.new()
	var metadata := zone.duplicate()
	metadata.colliders = zone.get("colliders", []).filter(
		func(c: Dictionary): return float(c.height) > height + 0.00000001
	)
	collision.configure(metadata)
	return collision


static func nearby(zone: Dictionary, position: Vector2, yaw: float, height: float) -> Dictionary:
	var closest: Dictionary = {}
	var best := INF
	var facing := Vector2(-sin(yaw), -cos(yaw))
	for target in targets(zone):
		var approach: Vector2 = target.start
		var landing: Vector2 = target.end
		var distance := position.distance_to(approach)
		if (
			absf(height - target.start_height) > 0.00000001
			or distance > 0.8
			or position.distance_to((approach + landing) / 2) > 1.6
			or facing.dot((landing - approach).normalized()) < 0.4
			or distance >= best
		):
			continue
		if not at_height(zone, target.end_height).clear_at(landing):
			continue
		if not at_height(zone, 0).clear_at(position):
			continue
		closest = target
		best = distance
	return closest


static func sample(target: Dictionary, action: Dictionary) -> Dictionary:
	var progress := clampf(float(action.elapsed) / target.duration, 0, 1)
	var origin := Movement.vector(action.get("from", Movement.packed(target.start)))
	if progress < 0.25:
		return {
			"position": origin, "height": lerpf(target.start_height, target.peak, progress / 0.25)
		}
	if progress > 0.75:
		return {
			"position": target.end,
			"height": lerpf(target.peak, target.end_height, (progress - 0.75) / 0.25)
		}
	return {"position": origin.lerp(target.end, (progress - 0.25) / 0.5), "height": target.peak}


static func ground_at(zone: Dictionary, position: Vector2, height: float) -> float:
	var ground := 0.0
	for collider in zone.get("colliders", []):
		if collider.kind == "building" or collider.height > height + 0.00000001:
			continue
		var collision := Collision.new()
		collision.configure({"colliders": [collider]})
		if not collision.clear_at(position, float(zone.get("player_radius", 0.4))):
			ground = maxf(ground, collider.height)
	for building in zone.get("buildings", []):
		if not building.roof.get("climbable", false):
			continue
		var point := (position - Movement.vector(building.position)).rotated(building.yaw)
		var radius := float(zone.get("player_radius", 0.4))
		var top := float(building.height) + float(building.roof.thickness)
		if (
			top <= height + 0.00000001
			and absf(point.x) <= float(building.footprint.x) / 2 - radius
			and absf(point.y) <= float(building.footprint.z) / 2 - radius
		):
			ground = maxf(ground, top)
	return ground
