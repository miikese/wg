extends PanelContainer
const UI = preload("res://scripts/ui.gd")
var net
var model
var history: TextEdit
var input: LineEdit
var channel: OptionButton
var target: LineEdit
var status: Label
var lines: Array[String] = []


func _ready() -> void:
	custom_minimum_size = Vector2(510, 220)
	var form := UI.column(self)
	history = TextEdit.new()
	history.editable = false
	history.focus_mode = Control.FOCUS_NONE
	history.custom_minimum_size = Vector2(490, 130)
	history.wrap_mode = TextEdit.LINE_WRAPPING_BOUNDARY
	form.add_child(history)
	var choices := UI.row(form)
	channel = OptionButton.new()
	for name in ["zone", "party", "family", "whisper"]:
		channel.add_item(name)
	choices.add_child(channel)
	target = UI.field(choices, "Whisper social player ID", 36)
	target.visible = false
	channel.item_selected.connect(func(index: int): target.visible = index == 3)
	input = UI.field(form, "Enter chat message", int(model.policy.chat_max_runes))
	input.text_submitted.connect(func(_text: String): send_message())
	var row := UI.row(form)
	status = UI.label(row, "Chat is live; disconnected messages are not replayed.")
	UI.button(row, "Send", send_message)


func send_message() -> void:
	var text := UI.clean_text(input.text)
	if text.is_empty():
		return
	var fields := {"channel": channel.get_item_text(channel.selected), "text": text}
	if fields.channel == "whisper":
		if not UI.uuid(target.text.strip_edges()):
			status.text = "Paste the recipient's social player ID."
			return
		fields["target_id"] = target.text.strip_edges()
	if net.social("chat", fields):
		input.clear()
		input.release_focus()
	else:
		status.text = "Chat unavailable while disconnected."


func receive(chat: Dictionary) -> void:
	# TextEdit displays literal text, including brackets/markup, without BBCode.
	lines.append("[%s] %s: %s" % [chat.channel, chat.name, chat.text])
	while lines.size() > 200:
		lines.pop_front()
	history.text = "\n".join(lines)
	history.set_v_scroll(history.get_line_count())
