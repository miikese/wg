extends SceneTree
## Issue 2: licensed walk/run/backward cycles used to have different left/right
## stride length, phase and offset. The importer bakes an exact half-cycle
## mirror; the native GLB must ship the same symmetric clips as the browser.
const DEG := 180.0 / PI
const MOVES := {
	"walk": Vector2(0, -1),
	"run": Vector2(0, -1),
	"sprint": Vector2(0, -1),
	"jog": Vector2(0, -1),
	"tactical": Vector2(0, -1),
	"crouch": Vector2(0, -1),
	"backward": Vector2(0, 1),
	"strafe_left": Vector2(-1, 0),
	"strafe_right": Vector2(1, 0),
	"forward_left": Vector2(-1, -1),
	"forward_right": Vector2(1, -1),
	"backward_left": Vector2(-1, 1),
	"backward_right": Vector2(1, 1)
}
var failures: Array[String] = []


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var imported: Resource = load("res://assets/operators/ranger.glb")
	if not (imported is PackedScene):
		failures.append("operator GLB must load")
	var model: Node = (imported as PackedScene).instantiate()
	root.add_child(model)
	var rigs: Array = model.find_children("*", "Skeleton3D", true, false)
	if rigs.is_empty():
		failures.append("operator skeleton must load")
	var skeleton: Skeleton3D = rigs[0]
	var animator: AnimationPlayer = model.find_child("AnimationPlayer", true, false)
	if animator == null:
		failures.append("operator animation player must exist")
	var foot_l := skeleton.find_bone("foot.L")
	var foot_r := skeleton.find_bone("foot.R")
	if foot_l < 0 or foot_r < 0:
		failures.append("operator foot bones must exist")
	for clip_name in MOVES:
		if not animator.has_animation(clip_name):
			failures.append("missing clip " + clip_name)
			continue
		var clip: Animation = animator.get_animation(clip_name)
		var axis: Vector2 = (MOVES[clip_name] as Vector2).normalized()
		animator.play(clip_name)
		animator.pause()
		var n := 60
		var along_l: Array[float] = []
		var along_r: Array[float] = []
		var lift_l: Array[float] = []
		var lift_r: Array[float] = []
		for index in n:
			var time: float = clip.length * float(index) / float(n)
			animator.seek(time, true)
			skeleton.force_update_all_bone_transforms()
			# Bone poses are in skeleton space; to_global applies the imported
			# root rotation/scale so axes match the browser and gameplay.
			var left: Vector3 = skeleton.to_global(
				skeleton.get_bone_global_pose(foot_l).origin
			)
			var right: Vector3 = skeleton.to_global(
				skeleton.get_bone_global_pose(foot_r).origin
			)
			along_l.append(left.x * axis.x + left.z * axis.y)
			along_r.append(right.x * axis.x + right.z * axis.y)
			lift_l.append(left.y)
			lift_r.append(right.y)
		_assert_symmetric(clip_name + " stride", along_l, along_r, 2.0, 0.015, 0.015)
		_assert_symmetric(clip_name + " lift", lift_l, lift_r, 2.0, 0.015, 0.01)
	model.free()
	await process_frame
	if not failures.is_empty():
		for failure in failures:
			printerr("FAIL " + failure)
		quit(1)
		return
	print("PASS native locomotion clips keep mirrored left/right foot phase, amplitude and offset")
	quit()


func _harmonic(values: Array[float]) -> Dictionary:
	var n := values.size()
	var total := 0.0
	for value in values:
		total += value
	var mean := total / float(n)
	var cosine := 0.0
	var sine := 0.0
	for index in n:
		var theta := 2.0 * PI * float(index) / float(n)
		cosine += values[index] * cos(theta)
		sine += values[index] * sin(theta)
	return {
		"mean": mean,
		"amp": sqrt(pow(cosine * 2.0 / n, 2.0) + pow(sine * 2.0 / n, 2.0)),
		"phase": atan2(sine, cosine)
	}


func _assert_symmetric(
	label: String,
	left: Array[float],
	right: Array[float],
	phase_tolerance: float,
	ratio_tolerance: float,
	offset_tolerance: float
) -> void:
	var l := _harmonic(left)
	var r := _harmonic(right)
	if float(l.amp) <= 0.001:
		failures.append(label + ": left foot must move")
		return
	var phase := absf(wrapf(float(r.phase) - float(l.phase), -PI, PI)) * DEG
	if absf(180.0 - phase) > phase_tolerance:
		failures.append(
			"%s: right foot is %.1f deg from the left half-cycle phase" % [label, phase]
		)
	var ratio: float = float(r.amp) / float(l.amp)
	if absf(ratio - 1.0) > ratio_tolerance:
		failures.append("%s: left/right stride amplitude ratio %.3f" % [label, ratio])
	var offset: float = float(r.mean) - float(l.mean)
	if absf(offset) > offset_tolerance:
		failures.append("%s: left/right mean foot offset %.3f m" % [label, offset])
