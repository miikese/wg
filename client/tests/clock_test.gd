extends SceneTree
const State = preload("res://scripts/game_state.gd")
const Lighting = preload("res://scripts/lighting.gd")


func _initialize() -> void:
	var state := State.new()
	state.set_clock({"fraction": 0.9, "day_length_ms": 20000, "day": 30, "phase": "night"})
	var received: int = state.clock_received_ms
	assert(absf(state.day_fraction(received + 4000) - 0.1) < 0.00001)
	assert(absf(state.day_fraction(received + 44000) - 0.1) < 0.00001)
	assert(Lighting.daylight(0) == 0 and Lighting.daylight(0.5) == 1)
	assert(Lighting.daylight(0.25) > 0 and Lighting.daylight(0.25) < 1)
	assert(is_equal_approx(Lighting.sun_rotation(0.5), -PI / 2))
	state.set_clock({"fraction": 0.4, "day_length_ms": 1440000})
	assert(absf(state.day_fraction(state.clock_received_ms) - 0.4) < 0.00001)
	print("PASS server clock interpolation/wrap/correction/daylight/sun geometry")
	quit()
