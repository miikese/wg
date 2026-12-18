extends SceneTree
## Regression cover for the leg-glitch root causes: land-pose flapping, a stale
## playback clip when the model does not ship the requested gait, and the
## 250 ms position/state time-base split that makes the legs trail the body.
const Rig = preload("res://scripts/character_rig.gd")
const Actor = preload("res://scripts/actor.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	await _check_land_hysteresis()
	await _check_missing_clip_fallback()
	await _check_leg_state_delay()
	print("PASS native land-pose hysteresis, gait fallback and delayed leg state")
	quit()


func _check_land_hysteresis() -> void:
	var rig := Rig.new()
	root.add_child(rig)
	await process_frame
	rig.animate(4.8, false, {})
	assert(rig.landing_remaining == 0.0)
	# The capsule rides a centimetre above the server ground on stairs and
	# ramps; that wobble must not arm the land pose or the legs freeze in it.
	for _frame in 40:
		rig.animate(4.8, true, {}, 0.01)
		rig.animate(4.8, false, {}, 0.01)
		assert(rig.landing_remaining == 0.0, "A 1 cm wobble restarted the land pose")
		assert(rig.animation != "land", "Legs stuck in the land pose on stairs")
	# A real departure from the ground still selects the air clips...
	rig.animate(0, true, {}, 0.6)
	assert(rig.animation == "jump", "A real jump must play the jump clip")
	rig.animate(0, true, {"vertical_velocity": -3.0}, 0.6)
	assert(rig.animation == "fall", "A real fall must play the fall clip")
	# ...and a real touchdown still arms the landing pose exactly once.
	rig.animate(0, false, {}, 0.0)
	assert(rig.landing_remaining > 0.0, "A real landing must arm the land pose")
	assert(rig.animation == "land")
	rig.queue_free()
	await process_frame


func _check_missing_clip_fallback() -> void:
	var rig := Rig.new()
	root.add_child(rig)
	await process_frame
	var library: AnimationLibrary = rig.animator.get_animation_library("")
	for clip in ["jog", "tactical", "fall"]:
		assert(library.has_animation(clip))
		library.remove_animation(clip)
	# outrider.glb ships no jog/tactical/fall; the rig must fall back to a clip
	# it does ship and rate-scale that clip, not whatever was playing before.
	assert(rig._resolve_gait("jog") == "run")
	assert(rig._resolve_gait("tactical") == "sprint")
	assert(rig._resolve_gait("fall") == "jump")
	rig.speed_gait = "walk"
	rig.animate(3.0, false, {})
	assert(rig.animation == "run", "A missing jog clip must fall back to run")
	assert(rig.locomotion == rig.animation, "Reported gait must match the playing clip")
	assert(rig.animator.current_animation == "run")
	assert(absf(rig.animator.speed_scale - 3.0 / float(rig.gait_speeds.run)) < 0.001)
	rig.animate(7.2, false, {"sprint": true, "mode": "tactical"})
	assert(rig.animation == "sprint", "A missing tactical clip must fall back to sprint")
	rig.animate(0, true, {"vertical_velocity": -2.0}, 0.6)
	assert(rig.animation == "jump", "A missing fall clip must fall back to jump")
	# Death without a fall clip must still find a pose instead of raising.
	rig.animate(0, false, {"dead": true})
	assert(rig.animation == "death")
	assert(rig.animator.is_playing() == false)
	rig.animate(0, false, {})
	assert(rig.animation != "death", "Revive must leave the death pose")
	rig.queue_free()
	await process_frame


func _check_leg_state_delay() -> void:
	var actor := Actor.new()
	root.add_child(actor)
	await process_frame
	var now := Time.get_ticks_msec()
	# Position is rendered 250 ms in the past; the fields that drive the legs
	# have to be rendered there too, or the body turns and changes stance a
	# quarter second before it moves.
	actor.samples = [
		{
			"time": now - 300,
			"position": Vector3.ZERO,
			"legs": {"mode": "crouch", "move": Vector2(0, -1)}
		},
		{
			"time": now - 100,
			"position": Vector3(0, 0, -8),
			"legs": {"mode": "sprint", "move": Vector2(0, -4)}
		}
	]
	actor.operator_state = {"mode": "sprint", "move": Vector2(0, -4), "aim": true}
	actor.interpolate(now, 250)
	assert(
		actor.operator_state.get("mode", "") == "crouch",
		"Leg state must follow the delayed position, not the newest packet"
	)
	var delayed_move: Vector2 = actor.operator_state.get("move", Vector2.ZERO)
	assert(absf(delayed_move.y - -1.75) < 0.001, "Leg direction must blend with position")
	# Aim stays immediate: it is the upper body and must not lag the shot.
	assert(actor.operator_state.get("aim", false) == true)
	actor.queue_free()
	await process_frame
