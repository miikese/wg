extends PanelContainer
## Per-device settings: sensitivity, invert look, FOV, quality, frame limit and
## touch size. Writes through the Settings autoload and applies live so the new
## values take effect immediately (and are kept for the next session).
signal closed
const UI = preload("res://scripts/ui.gd")
var _sensitivity: HSlider
var _fov: HSlider
var _touch_size: HSlider
var _invert: CheckBox
var _quality: OptionButton
var _frame_limit: OptionButton
var _status: Label


func _ready() -> void:
	custom_minimum_size = Vector2(460, 0)
	var style := StyleBoxFlat.new()
	style.bg_color = Color("172126")
	style.border_color = Color("9c916e")
	style.set_border_width_all(1)
	style.set_corner_radius_all(12)
	style.set_content_margin_all(20)
	add_theme_stylebox_override("panel", style)
	var column := UI.column(self)
	var title := Label.new()
	title.text = "SETTINGS"
	title.add_theme_font_size_override("font_size", 24)
	title.add_theme_color_override("font_color", Color("e9e3ce"))
	column.add_child(title)
	var hint := Label.new()
	hint.text = "Saved on this device · applied immediately"
	hint.add_theme_font_size_override("font_size", 11)
	hint.add_theme_color_override("font_color", Color("a4b6b6"))
	column.add_child(hint)

	_slider_row(
		column, "Look sensitivity", 0.2, 3.0, 0.1, Settings.sensitivity,
		func(v: float): Settings.sensitivity = v
	)
	_slider_row(
		column, "Field of view", 55.0, 100.0, 1.0, Settings.fov,
		func(v: float): Settings.fov = v
	)
	_slider_row(
		column, "Touch button size", 0.7, 1.4, 0.05, Settings.touch_size,
		func(v: float): Settings.touch_size = v
	)

	var invert_row := UI.row(column)
	var invert_label := Label.new()
	invert_label.text = "Invert vertical look"
	invert_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	invert_row.add_child(invert_label)
	_invert = CheckBox.new()
	_invert.button_pressed = Settings.invert_look
	_invert.toggled.connect(func(on: bool): Settings.invert_look = on)
	invert_row.add_child(_invert)

	_quality = _select_row(
		column, "Graphics quality", ["low", "medium", "high"], Settings.quality,
		func(selected: String): Settings.quality = selected
	)
	_frame_limit = _select_row(
		column, "Frame limit", ["30", "60", "120"], str(Settings.frame_limit),
		func(selected: String): Settings.frame_limit = int(selected)
	)

	var actions := UI.row(column)
	UI.button(actions, "Save & close", _save_and_close)
	UI.button(actions, "Cancel", func(): closed.emit())
	_status = UI.label(column, "")
	_status.add_theme_font_size_override("font_size", 11)
	_status.add_theme_color_override("font_color", Color("9dc9a8"))


func _slider_row(
	parent: Node, text: String, min_value: float, max_value: float,
	step: float, initial: float, apply: Callable
) -> void:
	var row := UI.row(parent)
	var label := Label.new()
	label.text = text
	label.custom_minimum_size.x = 200
	row.add_child(label)
	var slider := HSlider.new()
	slider.min_value = min_value
	slider.max_value = max_value
	slider.step = step
	slider.value = initial
	slider.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	slider.value_changed.connect(apply)
	row.add_child(slider)


func _select_row(
	parent: Node, text: String, options: Array, initial: String, apply: Callable
) -> OptionButton:
	var row := UI.row(parent)
	var label := Label.new()
	label.text = text
	label.custom_minimum_size.x = 200
	row.add_child(label)
	var select := OptionButton.new()
	select.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	for option in options:
		select.add_item(option)
		if option == initial:
			select.select(select.item_count - 1)
	select.item_selected.connect(func(index: int): apply.call(select.get_item_text(index)))
	row.add_child(select)
	return select


func _save_and_close() -> void:
	Settings.save_settings()
	Settings.apply_graphics()
	_status.text = "Saved"
	closed.emit()
