extends RefCounted
## Disposable prediction of Go locomotion/tactical.go; never sends a position.


static func initial(config: Dictionary = {}) -> Dictionary:
	return {
		"mode": "idle",
		"velocity": {"x": 0.0, "z": 0.0},
		"stamina": float(config.get("stamina", 0)),
		"remaining": 0.0,
		"dodge_cooldown": 0.0,
		"slide_cooldown": 0.0,
		"stance_recovery": 0.0,
		"crouch_held": false,
		"exhausted": false
	}


static func vector(value: Dictionary) -> Vector2:
	return Vector2(float(value.get("x", 0)), float(value.get("z", 0)))


static func packed(value: Vector2) -> Dictionary:
	return {"x": value.x, "z": value.y}


## Go locomotion/tactical.go defaults these when a zone authored no value.
static func _prone_scale(config: Dictionary) -> float:
	var value := float(config.get("prone", 0))
	return value if value > 0.0 else 0.22


static func _prone_recovery(config: Dictionary) -> float:
	var value := float(config.get("prone_recovery", 0))
	return value if value > 0.0 else 0.45


static func presentation(state: Dictionary) -> Dictionary:
	var mode: String = state.get("mode", "idle")
	return {
		"mode": mode,
		"ledge": state.get("ledge", {}),
		"traversal": state.get("traversal", {}),
		"crouch": mode in ["crouch", "slide"],
		"prone": mode == "prone",
		"sprint": mode in ["sprint", "tactical"],
		"slide": mode == "slide",
		"dodge": mode == "dodge"
	}


static func advance(
	state: Dictionary,
	move: Vector2,
	request: Dictionary,
	speed: float,
	config: Dictionary,
	grounded: bool = true,
	lease: bool = true,
	dt: float = 0.05
) -> Dictionary:
	if config.is_empty():
		return {
			"mode": "run",
			"velocity": packed(move.limit_length() * speed if lease else Vector2.ZERO)
		}
	var result := state.duplicate(true) if not state.get("mode", "").is_empty() else initial(config)
	var velocity := vector(result.get("velocity", {}))
	result.fire_recovery = maxf(0, float(result.get("fire_recovery", 0)) - dt)
	if request.get("fire", false) and result.mode in ["sprint", "tactical"]:
		result.fire_recovery = maxf(result.fire_recovery, float(config.get("sprint_to_fire", 0)))
	result.dodge_cooldown = maxf(0, float(result.dodge_cooldown) - dt)
	result.slide_cooldown = maxf(0, float(result.slide_cooldown) - dt)
	result.stance_recovery = maxf(0, float(result.get("stance_recovery", 0)) - dt)
	if not lease:
		result.velocity = packed(Vector2.ZERO)
		result.remaining = 0.0
		result.mode = "idle"
		result.crouch_held = false
		result.stance_recovery = 0.0
		result.stamina = minf(config.stamina, result.stamina + config.recovery * dt)
		return result
	move = move.limit_length()
	var intent := request if not request.is_empty() else {"stance": "legacy"}
	var crouch: bool = intent.stance == "crouch"
	var aiming: bool = intent.get("aim", false)
	if (
		result.exhausted
		and (
			(
				intent.stance not in ["sprint", "tactical"]
				and not (request.is_empty() and move.length() > config.run)
			)
			or result.stamina >= config.stamina * 0.25
		)
	):
		result.exhausted = false
	if not grounded and result.mode in ["slide", "dodge"]:
		result.remaining = 0.0
	if result.remaining <= 0.000000001:
		if (
			intent.has("dodge")
			and grounded
			and result.dodge_cooldown <= 0.000000001
			and result.stamina >= config.dodge_cost
		):
			velocity = vector(intent.dodge).normalized() * speed * config.dodge_speed
			result.mode = "dodge"
			result.remaining = config.dodge_duration
			result.dodge_cooldown = config.dodge_cooldown
			result.stamina -= config.dodge_cost
		elif (
			crouch
			and not result.crouch_held
			and grounded
			and not aiming
			and result.mode in ["sprint", "tactical"]
			and velocity.length() >= speed * config.run
			and result.slide_cooldown <= 0.000000001
			and result.stamina >= config.slide_cost
		):
			velocity = velocity.normalized() * speed * config.slide_speed
			result.mode = "slide"
			result.remaining = config.slide_duration
			result.slide_cooldown = config.slide_cooldown
			result.stamina -= config.slide_cost
		else:
			var stance: String = intent.stance
			if request.is_empty():
				stance = "run"
				if move.length() > config.run:
					if grounded and not result.exhausted and result.stamina > 0:
						stance = "sprint"
			# Standing up out of prone briefly denies sprinting, and prone can
			# never be entered mid-air unless it was already held.
			if result.mode == "prone" and stance != "prone" and grounded:
				result.stance_recovery = _prone_recovery(config)
			if stance in ["sprint", "tactical"] and float(result.stance_recovery) > 0.000000001:
				stance = "run"
			if stance == "prone" and not grounded and result.mode != "prone":
				stance = "run"
			result.mode = stance
			# Scale comes from the stance that survived the gating above, exactly
			# like the Go switch, so a denied sprint falls back to run speed.
			var scale: float = (
				_prone_scale(config) if stance == "prone" else float(config.get(stance, 1.0))
			)
			if request.is_empty():
				scale = 1.0
				var n := move.length()
				if n > config.run and not (grounded and not result.exhausted and result.stamina > 0):
					scale = config.run / n
			if stance in ["sprint", "tactical"] and (
				result.exhausted
				or result.stamina <= 0
				or not grounded
				or aiming
				or intent.get("fire", false)
				or result.fire_recovery > 0
				or move.length() <= 0.1
			):
				scale = config.run
				result.mode = "run"
			if aiming:
				scale = minf(scale, config.aim)
				if not crouch and result.mode != "prone":
					result.mode = "aim"
			var target := move * speed * scale
			if move.length() < 0.001:
				result.mode = "crouch" if crouch else "idle"
				if stance == "prone":
					result.mode = "prone"
			var amount: float = config.braking if target == Vector2.ZERO else config.acceleration
			if not grounded:
				amount *= config.air_control
			velocity = (
				velocity.move_toward(target, amount * dt) if not request.is_empty() else target
			)
	result.crouch_held = crouch
	if result.remaining > 0.000000001:
		result.remaining = maxf(0, result.remaining - dt)
		if result.mode == "slide":
			velocity = velocity.move_toward(Vector2.ZERO, config.slide_friction * dt)
	elif result.mode in ["sprint", "tactical"]:
		var drain: float = (
			config.tactical_drain if result.mode == "tactical" else config.sprint_drain
		)
		result.stamina = maxf(0, result.stamina - drain * dt)
		result.exhausted = result.stamina == 0
	else:
		result.stamina = minf(config.stamina, result.stamina + config.recovery * dt)
	result.velocity = packed(velocity)
	return result
