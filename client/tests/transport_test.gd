extends SceneTree


func _initialize() -> void:
	call_deferred("_run")


func _run() -> void:
	var net = root.get_node("NetClient")
	assert(not net.send("input", {"move": {"x": 0, "z": 0}, "seq": 1}))
	assert(net.access_token.is_empty())
	assert(net.refresh_token.is_empty())
	net.clear_session()
	assert(net.status == "offline")
	print("PASS transport offline/session checks")
	quit()
