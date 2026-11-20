extends SceneTree
const Controls = preload("res://scripts/operator_controls.gd")


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var controls := Controls.new()
	root.add_child(controls)
	controls.set_anchors_and_offsets_preset(Control.PRESET_TOP_LEFT)
	controls.size = Vector2(844, 390)
	controls.enabled = true
	controls._process(0)
	var touch := InputEventScreenTouch.new()
	touch.index = 1
	touch.position = Vector2(85, 280)
	touch.pressed = true
	controls._input(touch)
	var drag := InputEventScreenDrag.new()
	drag.index = 1
	drag.position = Vector2(85, 225)
	controls._input(drag)
	assert(controls.movement == Vector2(0, -1))
	touch.index = 2
	touch.position = controls.buttons.fire.get_center()
	controls._input(touch)
	touch.index = 3
	touch.position = controls.buttons.aim.get_center()
	controls._input(touch)
	assert(controls.held("fire") and controls.held("aim"))
	touch.pressed = false
	controls._input(touch)
	assert(controls.held("fire") and controls.movement == Vector2(0, -1))
	var evasions: Array = []
	controls.dodged.connect(func(value: Vector2): evasions.append(value))
	touch.index = 4
	touch.position = controls.buttons.dodge_l.get_center()
	touch.pressed = true
	controls._input(touch)
	assert(evasions == [Vector2.LEFT])
	assert(controls.held("fire") and controls.movement == Vector2(0, -1))
	touch.pressed = false
	controls._input(touch)
	touch.index = 1
	controls._input(touch)
	assert(controls.movement == Vector2.ZERO and controls.held("fire"))
	controls.reset()
	assert(not controls.held("fire"))
	controls.queue_free()
	await process_frame
	print("PASS independent native multitouch movement/fire/aim and release ownership")
	quit()
