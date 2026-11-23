extends SubViewportContainer
## Compatibility rendering scales 3D separately from the root HUD and input.
var world_viewport: SubViewport
var measured_fps := 0.0
var stable_seconds := 0.0
var elapsed := 0.0
var frames := 0


func _ready() -> void:
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	stretch = true
	var adapter := RenderingServer.get_video_adapter_name().to_lower()
	stretch_shrink = 2 if "llvmpipe" in adapter or "softpipe" in adapter else 1
	world_viewport = SubViewport.new()
	world_viewport.size = Vector2i(get_viewport_rect().size)
	world_viewport.handle_input_locally = false
	world_viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
	add_child(world_viewport)


func _process(delta: float) -> void:
	elapsed += delta
	frames += 1
	if elapsed >= 2:
		sample(frames / elapsed, elapsed)
		elapsed = 0
		frames = 0


func sample(fps: float, seconds: float) -> void:
	measured_fps = fps
	# Sustain the 30 FPS gameplay floor; avoid blurring a CPU-bound 40 FPS scene.
	var target: float = minf(30, Engine.max_fps if Engine.max_fps > 0 else 30)
	if fps < target * 0.85:
		stretch_shrink = mini(3, stretch_shrink + 1)
		stable_seconds = 0
	elif fps >= target * 0.98:
		stable_seconds += seconds
		if stable_seconds >= 12 and stretch_shrink > 1:
			stretch_shrink -= 1
			stable_seconds = 0
	else:
		stable_seconds = 0
