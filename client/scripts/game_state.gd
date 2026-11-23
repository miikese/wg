extends RefCounted
## Server state plus bounded, disposable prediction. Never sent as position.
const Traversal = preload("res://scripts/traversal.gd")
const TacticalMovement = preload("res://scripts/tactical_movement.gd")
const PredictionCollision = preload("res://scripts/prediction_collision.gd")
const STEP := 0.05
const MAX_PENDING := 32
var collision = PredictionCollision.new()
var movement: Dictionary = {}
var world: Dictionary = JSON.parse_string(FileAccess.get_file_as_string("res://data/world.json"))
var policy: Dictionary = JSON.parse_string(FileAccess.get_file_as_string("res://data/social.json"))
var entities: Dictionary = {}
var house_invites: Dictionary = {}
var definitions: Dictionary = {}
var public_self: Dictionary = {}
var self_id := ""
var self_name := "You"
var zone_id := ""
var tick := -1
var seq := 0
var last_seq := 0
var pending: Array = []
var predicted := Vector2.ZERO
var predicted_at := 0
var correction := Vector2.ZERO
var correction_at := 0
var flight := Vector2.ZERO
var flight_ground := 0.0
var zone: Dictionary = {}
var mission: Dictionary = {}
var home: Dictionary = {}
var house: Dictionary = {}
var wardrobe: Dictionary = {}
var gunsmith: Dictionary = {}
var social: Dictionary = {}
var clock: Dictionary = {}
var clock_received_ms := 0
var mission_received_ms := 0
var generation := 0
var surfaces: Dictionary = {}


func _init() -> void:
	# Local content supports fresh mission reconnect when time-filtered board hides the graph.
	for filename in DirAccess.get_files_at("res://data/missions"):
		if filename.ends_with(".json"):
			var definition: Dictionary = JSON.parse_string(
				FileAccess.get_file_as_string("res://data/missions/" + filename)
			)
			definitions[definition.id] = definition


static func vector(value: Dictionary) -> Vector2:
	return Vector2(float(value.get("x", 0)), float(value.get("z", 0)))


func apply(frame: Dictionary) -> bool:
	match frame.get("type", ""):
		"snapshot":
			var transferring: bool = zone_id != frame.zone_id or not mission.is_empty()
			var joining: bool = zone_id.is_empty() or not mission.is_empty()
			zone_id = frame.zone_id
			self_id = frame.self_id
			mission = {}
			tick = int(frame.tick)
			entities.clear()
			for entity in frame.get("entities", []):
				_merge_entity(entity)
			if zone_id.begins_with("house:"):
				zone = (
					{
						"bounds": {"min": house.layout.min, "max": house.layout.max},
						"speed": house.layout.speed,
						"jump": _house_jump(),
						"movement": world.zones[0].get("movement", {})
					}
					if house.has("layout")
					else {}
				)
			else:
				for definition in world.zones:
					if definition.id == zone_id:
						zone = definition.duplicate(true)
			surfaces.clear()
			apply_surfaces(frame.get("surfaces", []))
			collision.configure(zone)
			pending.clear()
			if transferring:
				generation += 1
				predicted = vector(entities.get(self_id, {}).get("position", {}))
				correction = Vector2.ZERO
			if joining:
				seq = int(frame.last_seq)
			_reconcile(int(frame.last_seq), Vector2.INF, {}, frame.get("self_movement", {}))
		"delta":
			if frame.zone_id != zone_id or int(frame.tick) < tick or not mission.is_empty():
				return false
			tick = int(frame.tick)
			for id in frame.get("removed", []):
				entities.erase(id)
			for entity in frame.get("added", []) + frame.get("updated", []):
				_merge_entity(entity)
			_reconcile(
				int(frame.last_seq),
				vector(frame.get("self_position", entities.get(self_id, {}).get("position", {}))),
				frame.get("self_flight", entities.get(self_id, {}).get("flight", {})),
				frame.get("self_movement", entities.get(self_id, {}).get("movement", {}))
			)
		"world_time", "time_event":
			set_clock(frame.time)
		"wardrobe":
			wardrobe = frame.wardrobe
		"social":
			# Chat acknowledgement is not a complete private snapshot.
			if frame.social.has("self_id"):
				social = frame.social
		"house":
			if (
				frame.action == "home"
				or (not home.is_empty() and frame.house.home_id == home.home_id)
			):
				home = frame.house
			if frame.action == "invited":
				house_invites[frame.house.home_id] = {
					"house": frame.house, "received_ms": Time.get_ticks_msec()
				}
			if frame.action == "entered":
				house_invites.erase(frame.house.home_id)
			if frame.action in ["entered", "exited", "kicked", "owner_left"]:
				house = frame.house if frame.action == "entered" else {}
		"mission":
			var incoming: Dictionary = frame.mission
			if incoming.lifecycle == "cleanup":
				mission = {}
				zone_id = ""
				entities.clear()
				pending.clear()
				generation += 1
				return true
			var new_run: bool = mission.get("run_id", "") != incoming.run_id
			if new_run:
				entities.clear()
				zone_id = "mission:" + str(incoming.run_id)
				pending.clear()
				seq = int(incoming.last_seq)
				generation += 1
			elif int(incoming.tick) < int(mission.tick):
				return false
			var preserved_zone: Dictionary = (
				definitions.get(incoming.mission_id, {}).get("zone", {}) if new_run else zone
			)
			incoming.zone = preserved_zone.merged(incoming.zone, true)
			mission = incoming
			if mission.has("health"):
				public_self.health = mission.health
			if mission.has("combat"):
				public_self.equipment = mission.combat.loadout
			for enemy in mission.get("enemies", []):
				entities[enemy.id] = enemy
			mission_received_ms = Time.get_ticks_msec()
			zone = mission.zone
			collision.configure(zone)
			set_clock(mission.time)
			_reconcile(
				int(mission.last_seq),
				vector(mission.position),
				mission.get("flight", {}),
				mission.get("movement", {})
			)
		"left":
			zone_id = ""
			entities.clear()
			pending.clear()
			generation += 1
	return true


func _merge_entity(incoming: Dictionary) -> void:
	var id: String = incoming.id
	var merged: Dictionary = entities.get(id, {}).duplicate(true)
	# Appearance omission preserves cache; explicit {} clears it.
	for key in incoming:
		merged[key] = incoming[key]
	# Standing is an explicit null on the wire; legacy frames may omit pose.
	merged.pose = incoming.get("pose", {}) if incoming.get("pose") is Dictionary else {}
	entities[id] = merged
	if id == self_id:
		public_self = merged.duplicate(true)


func _house_jump() -> Dictionary:
	for definition in world.zones:
		if definition.id == house.layout.zone_id:
			return definition.get("jump", {})
	return {}


static func flight_vector(value: Dictionary) -> Vector2:
	return Vector2(float(value.get("height", 0)), float(value.get("velocity", 0)))


func advance_flight(value: Vector2, jump: bool = false) -> Vector2:
	var config: Dictionary = zone.get("jump", {})
	if config.is_empty() or float(config.speed) <= 0:
		return Vector2.ZERO
	if jump and absf(value.x - flight_ground) <= 0.00001 and value.y == 0:
		value.y = float(config.speed)
	if absf(value.x - flight_ground) <= 0.00001 and value.y == 0:
		return value
	value.x += value.y * STEP - 0.5 * float(config.gravity) * STEP * STEP
	value.y -= float(config.gravity) * STEP
	return Vector2(flight_ground, 0) if value.x <= flight_ground + 0.00001 else value


func _reconcile(
	ack: int,
	authoritative: Vector2 = Vector2.INF,
	observed_flight: Dictionary = {},
	observed_movement: Dictionary = {}
) -> void:
	var previous_visual := render_position() if not zone.is_empty() else predicted
	last_seq = ack
	seq = maxi(seq, ack)
	pending = pending.filter(func(entry: Dictionary): return int(entry.seq) > ack)
	if public_self.get("health", {}).get("dead", false):
		pending.clear()
	if authoritative == Vector2.INF:
		if not entities.has(self_id):
			return
		authoritative = vector(entities[self_id].position)
		observed_flight = entities[self_id].get("flight", {})
	if observed_movement.is_empty():
		observed_movement = entities.get(self_id, {}).get("movement", {})
	movement = observed_movement.duplicate(true)
	flight = flight_vector(observed_flight)
	flight_ground = float(observed_flight.get("ground", 0))
	predicted = authoritative
	for entry in pending:
		_predict_step(entry)
	predicted_at = Time.get_ticks_msec()
	correction = previous_visual - predicted
	if correction.length() > 0.5 or not can_move() or flight.x > 0.00001:
		correction = Vector2.ZERO
	correction_at = predicted_at


func advance(position: Vector2, direction: Vector2) -> Vector2:
	if zone.is_empty():
		return position
	return collision.move(position, direction.limit_length() * float(zone.speed), STEP, zone.bounds)


func can_move() -> bool:
	if public_self.get("health", {}).get("dead", false):
		return false
	if zone_id.is_empty() or zone.is_empty():
		return false
	if not mission.is_empty():
		if mission.lifecycle != "running":
			return false
		if (
			not mission.objectives.is_empty()
			and mission.objectives.all(
				func(objective: Dictionary): return objective.state == "complete"
			)
		):
			return false
		for person in mission.get("participants", []):
			if person.character_id == self_id and person.downed:
				return false
	return true


func _predict_step(entry: Dictionary) -> void:
	if not movement.get("ledge", {}).get("id", "").is_empty():
		movement.velocity = {"x": 0.0, "z": 0.0}
		return
	var action: Dictionary = movement.get("traversal", {})
	if not action.get("route_id", "").is_empty():
		var routes: Array = Traversal.targets(zone)
		if action.has("climb_route"):
			var route: Dictionary = action.climb_route.duplicate(true)
			route.start = vector(route.start)
			route.end = vector(route.end)
			routes.append(route)
		for target in routes:
			if target.id == action.route_id:
				var duration: float = target.duration
				action = action.duplicate(true)
				action.elapsed = clampf(
					float(action.elapsed) + (-STEP if action.get("returning", false) else STEP),
					0,
					duration
				)
				var sample: Dictionary = Traversal.sample(target, action)
				predicted = sample.position
				flight = Vector2(float(sample.height), 0)
				movement.traversal = action
				movement.velocity = {"x": 0.0, "z": 0.0}
				if (
					action.elapsed >= duration
					or (action.get("returning", false) and action.elapsed <= 0)
				):
					flight_ground = (
						float(target.end_height)
						if action.elapsed >= duration
						else float(target.start_height)
					)
					movement.traversal = {}
					movement.mode = "idle"
				return
	flight_ground = Traversal.ground_at(zone, predicted, flight.x)
	flight = advance_flight(flight, entry.get("jump", false))
	movement = TacticalMovement.advance(
		movement,
		entry.move,
		entry.get("movement", {}),
		float(zone.speed),
		zone.get("movement", {}),
		absf(flight.x - flight_ground) <= 0.00001 and flight.y == 0
	)
	var previous := predicted
	var grid = Traversal.at_height(zone, flight.x) if flight.x > 0 else collision
	predicted = grid.move(predicted, vector(movement.velocity), STEP, zone.bounds)
	movement.velocity = TacticalMovement.packed((predicted - previous) / STEP)


func predict(direction: Vector2, jump: bool = false, request: Dictionary = {}) -> Dictionary:
	if not can_move():
		return {}
	if pending.size() >= MAX_PENDING:
		if direction == Vector2.ZERO and not jump:
			seq += 1
			return {"move": {"x": 0, "z": 0}, "seq": seq}
		return {}
	seq += 1
	var move := direction.limit_length(1.0)
	var entry := {"seq": seq, "move": move, "jump": jump, "movement": request.duplicate(true)}
	pending.append(entry)
	_predict_step(entry)
	predicted_at = Time.get_ticks_msec()
	var intent := {"move": {"x": move.x, "z": move.y}, "seq": seq}
	if not request.is_empty():
		intent.movement = request
	if jump:
		intent.jump = true
	return intent


func render_position(now_ms: int = Time.get_ticks_msec()) -> Vector2:
	# Fill sub-tick gaps cosmetically, with collision and a one-tick horizon.
	if (
		not can_move()
		or not movement.get("traversal", {}).get("route_id", "").is_empty()
		or not movement.get("ledge", {}).get("id", "").is_empty()
		or flight.x > 0.00001
	):
		return predicted
	var elapsed := clampf(float(now_ms - predicted_at) / 1000, 0, STEP)
	var target := collision.move(
		predicted, vector(movement.get("velocity", {})), elapsed, zone.bounds
	)
	var decay := exp(-maxf(0, float(now_ms - correction_at) / 1000) * 24)
	return collision.move(target, correction * decay, 1.0, zone.bounds)


func stop_prediction() -> void:
	pending.clear()


func set_clock(observation: Dictionary) -> void:
	clock = observation
	clock_received_ms = Time.get_ticks_msec()


func day_fraction(now_ms: int = -1) -> float:
	if clock.is_empty():
		return 0.5
	if now_ms < 0:
		now_ms = Time.get_ticks_msec()
	return fposmod(
		float(clock.fraction) + float(now_ms - clock_received_ms) / float(clock.day_length_ms), 1.0
	)


func remember_board(board: Dictionary) -> void:
	for definition in board.get("missions", []):
		definitions[definition.id] = definition


func resolved_objectives() -> Array:
	var result: Array = []
	var definition: Dictionary = definitions.get(mission.get("mission_id", ""), {})
	for progress in mission.get("objectives", []):
		var objective: Dictionary = {}
		for step in definition.get("steps", []):
			if step.id == progress.id:
				objective = step.duplicate(true)
		for key in progress:
			objective[key] = progress[key]
		result.append(objective)
	return result


func nearby_interaction() -> String:
	if mission.is_empty() or mission.lifecycle != "running":
		return ""
	for objective in resolved_objectives():
		if (
			objective.state != "available"
			or objective.get("kind", "") != "interact"
			or not objective.has("position")
		):
			continue
		if mission.role not in objective.get("roles", []):
			continue
		if predicted.distance_to(vector(objective.position)) <= float(objective.radius):
			return objective.id
	return ""


func nearby_traversal() -> Dictionary:
	if not can_move() or not mission.is_empty() or flight.y != 0:
		return {}
	if (
		not movement.get("traversal", {}).get("route_id", "").is_empty()
		or float(movement.get("traversal_cooldown", 0)) > 0
	):
		return {}
	var entity: Dictionary = entities.get(self_id, {})
	if not entity.get("pose", {}).is_empty():
		return {}
	return Traversal.nearby(zone, predicted, float(entity.get("yaw", 0)), flight.x)


func apply_surfaces(updates: Array) -> void:
	for state in updates:
		surfaces[state.id] = state
		if not state.get("broken", false):
			continue
		for building in zone.get("buildings", []):
			for index in building.windows.size():
				if state.id == "%s:window:%d" % [building.id, index]:
					building.windows[index].open = true
