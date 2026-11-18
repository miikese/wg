extends RefCounted


## Small plain-text widgets shared by the gameplay panels.
static func column(parent: Node) -> VBoxContainer:
	var node := VBoxContainer.new()
	node.add_theme_constant_override("separation", 8)
	parent.add_child(node)
	return node


static func row(parent: Node) -> HBoxContainer:
	var node := HBoxContainer.new()
	parent.add_child(node)
	return node


static func label(parent: Node, text: String) -> Label:
	var node := Label.new()
	node.text = text
	node.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	node.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	parent.add_child(node)
	return node


static func button(parent: Node, text: String, callback: Callable) -> Button:
	var node := Button.new()
	node.text = text
	node.pressed.connect(callback)
	parent.add_child(node)
	return node


static func field(parent: Node, placeholder: String, maximum: int = 64) -> LineEdit:
	var node := LineEdit.new()
	node.placeholder_text = placeholder
	node.max_length = maximum
	node.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	parent.add_child(node)
	return node


static func clear(parent: Node) -> void:
	for child in parent.get_children():
		parent.remove_child(child)
		child.queue_free()


static func scroll_column(parent: Node, minimum: Vector2) -> VBoxContainer:
	var scroll := ScrollContainer.new()
	scroll.custom_minimum_size = minimum
	scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
	parent.add_child(scroll)
	var result := column(scroll)
	result.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	return result


static func uuid(value: String) -> bool:
	var pattern := RegEx.new()
	pattern.compile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
	return pattern.search(value) != null


static func clean_text(value: String) -> String:
	var result := ""
	for character in value:
		var code := character.unicode_at(0)
		if code >= 32 and code != 127 and not (code >= 128 and code <= 159):
			result += character
	return result.strip_edges()
