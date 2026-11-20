extends SceneTree
const Movement = preload("res://scripts/tactical_movement.gd")
const Collision = preload("res://scripts/prediction_collision.gd")


func _initialize() -> void:
	var fixture: Dictionary = JSON.parse_string(
		FileAccess.get_file_as_string("res://tests/fixtures/tactical.json")
	)
	for scenario in fixture.cases:
		var state := Movement.initial(fixture.config)
		var input := {
			"move": {"x": 0, "z": 0}, "request": {"stance": "run"}, "grounded": true, "lease": true
		}
		var position := Vector2.ZERO
		for tick in int(scenario.ticks):
			input.merge(scenario.changes.get(str(tick), {}), true)
			state = Movement.advance(
				state,
				Movement.vector(input.move),
				input.request,
				6,
				fixture.config,
				input.grounded,
				input.lease
			)
			position += Movement.vector(state.velocity) * 0.05
			for sample in scenario.samples:
				if sample.tick != tick:
					continue
				assert(state.mode == sample.state.mode, scenario.name + " mode at " + str(tick))
				assert(state.exhausted == sample.state.exhausted)
				assert(
					position.distance_to(Movement.vector(sample.position)) < 0.001,
					scenario.name + " position"
				)
				assert(
					(
						Movement.vector(state.velocity).distance_to(
							Movement.vector(sample.state.velocity)
						)
						< 0.001
					)
				)
				for key in ["stamina", "remaining", "dodge_cooldown", "slide_cooldown"]:
					assert(absf(float(state[key]) - float(sample.state[key])) < 0.001, key)
	var collision := Collision.new()
	var bounds := {"min": {"x": -20, "z": -20}, "max": {"x": 20, "z": 20}}
	collision.configure(
		{
			"colliders":
			[{"shape": "box", "position": {"x": 0.6, "z": 0}, "size": {"x": 0.02, "z": 8}}]
		}
	)
	var point := collision.move(Vector2.ZERO, Vector2(10.2, 0), 0.05, bounds)
	assert(point.x <= 0.190001 and point.x > 0.18, "dodge crossed thin wall")
	print("PASS native/Go/browser tactical trajectories, stamina, expiry, collision and braking")
	quit()
