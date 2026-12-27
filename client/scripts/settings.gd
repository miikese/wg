extends Node
## Persistent per-device user settings. Values are plain floats/strings/bools
## written to a ConfigFile under user://; absent keys fall back to defaults so
## a fresh or wiped profile still opens with sane values.
const PATH := "user://mission_settings.cfg"

var sensitivity := 1.0
var invert_look := false
var fov := 75.0
var quality := "medium"
var frame_limit := 60
var touch_size := 1.0


func _ready() -> void:
	load_settings()


func load_settings() -> void:
	var file := ConfigFile.new()
	if file.load(PATH) != OK:
		# Missing profile: keep defaults, then persist them once.
		save_settings()
		return
	sensitivity = clampf(float(file.get_value("controls", "sensitivity", 1.0)), 0.2, 3.0)
	invert_look = bool(file.get_value("controls", "invert_look", false))
	fov = clampf(float(file.get_value("view", "fov", 75.0)), 55.0, 100.0)
	quality = str(file.get_value("graphics", "quality", "medium"))
	if quality not in ["low", "medium", "high"]:
		quality = "medium"
	frame_limit = int(file.get_value("graphics", "frame_limit", 60))
	if frame_limit not in [30, 60, 120]:
		frame_limit = 60
	touch_size = clampf(float(file.get_value("controls", "touch_size", 1.0)), 0.7, 1.4)


func save_settings() -> void:
	var file := ConfigFile.new()
	file.set_value("controls", "sensitivity", sensitivity)
	file.set_value("controls", "invert_look", invert_look)
	file.set_value("controls", "touch_size", touch_size)
	file.set_value("view", "fov", fov)
	file.set_value("graphics", "quality", quality)
	file.set_value("graphics", "frame_limit", frame_limit)
	file.save(PATH)


## Apply engine-wide graphics options; called by the settings UI and on login.
func apply_graphics() -> void:
	Engine.max_fps = frame_limit
	match quality:
		"low":
			ProjectSettings.set_setting("rendering/anti_aliasing/quality/msaa_3d", 0)
			ProjectSettings.set_setting("rendering/scaling_3d/scale", 0.75)
			ProjectSettings.set_setting("rendering/shadows/quality/shadows_scale", 0.5)
		"medium":
			ProjectSettings.set_setting("rendering/anti_aliasing/quality/msaa_3d", 1)
			ProjectSettings.set_setting("rendering/scaling_3d/scale", 1.0)
			ProjectSettings.set_setting("rendering/shadows/quality/shadows_scale", 1.0)
		_:
			ProjectSettings.set_setting("rendering/anti_aliasing/quality/msaa_3d", 2)
			ProjectSettings.set_setting("rendering/scaling_3d/scale", 1.0)
			ProjectSettings.set_setting("rendering/shadows/quality/shadows_scale", 1.0)
