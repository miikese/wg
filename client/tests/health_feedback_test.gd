extends SceneTree
const Feedback = preload("res://scripts/health_feedback.gd")
const State = preload("res://scripts/game_state.gd")


func _initialize() -> void:
	var feedback := Feedback.new()
	feedback.receive({"active": true, "hp": 200, "maximum": 200}, 1000)
	feedback.receive({"active": true, "hp": 175, "maximum": 200}, 1100)
	feedback.receive({"active": true, "hp": 125, "maximum": 200}, 1200)
	feedback.advance(1250, 0.1)
	assert(feedback.damage == 75 and feedback.trail == 200 and feedback.hp == 125)
	assert(is_equal_approx(feedback.fraction(), 0.625))
	for frame in range(20):
		feedback.advance(2000 + frame * 100, 0.1)
	assert(absf(feedback.trail - 125) < 0.01 and feedback.hp == 125)
	feedback.receive({"active": true, "hp": 0, "maximum": 200}, 4200)
	assert(feedback.low())
	feedback.receive({"active": true, "hp": 200, "maximum": 200}, 4300)
	assert(feedback.damage_until == 0 and feedback.hurt_until == 0 and feedback.trail == 200)
	feedback.receive({}, 4400)
	assert(feedback.maximum == 100 and not feedback.low())
	feedback.receive({"active": true, "hp": 25}, 4500)
	feedback.receive({"active": true, "hp": 25}, 4600)
	assert(feedback.damage == 0 and feedback.hurt_until == 0)
	var state := State.new()
	state.self_id = "self"
	state.public_self = {"health": {"dead": true}}
	state.pending = [{"seq": 4, "move": Vector2.RIGHT}]
	state.seq = 4
	state._reconcile(0, Vector2.ZERO)
	assert(state.pending.is_empty() and state.seq == 4 and state.predicted == Vector2.ZERO)
	print("PASS authoritative HP loss, damage accumulation, bar decay, respawn and protected joins")
	quit()
