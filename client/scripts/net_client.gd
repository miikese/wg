extends Node
## Native header-capable transport. Tokens live in memory only.
signal frame_received(frame: Dictionary)
signal connection_changed(status: String)
signal problem(message: String)
signal session_ended

const VERSION := 1
var base_url := "http://localhost:8080"
var access_token := ""
var refresh_token := ""
var character: Dictionary = {}
var socket := WebSocketPeer.new()
var status := "offline"
var _http_busy := false
var _expires_at := 0
var _reconnect_at := 0
var _opened_at := 0
var _joined := false
var _want_connection := false
var _refreshing := false
var _generation := 0


func _ready() -> void:
	var configured := OS.get_environment("PROJECT_MISSION_URL")
	if not configured.is_empty():
		base_url = configured.trim_suffix("/")


func request(
	path: String,
	payload: Dictionary = {},
	method: int = HTTPClient.METHOD_GET,
	authenticated: bool = true
) -> Dictionary:
	# Serialize HTTP and refresh rotation, including callers such as the board UI.
	while _http_busy:
		await get_tree().process_frame
	_http_busy = true
	var generation := _generation
	var http := HTTPRequest.new()
	http.timeout = 30.0
	add_child(http)
	var headers := PackedStringArray(["Content-Type: application/json"])
	if authenticated:
		headers.append("Authorization: Bearer " + access_token)
	var body := "" if method == HTTPClient.METHOD_GET else JSON.stringify(payload)
	var error := http.request(base_url + path, headers, method, body)
	var result: Dictionary
	if error != OK:
		result = {"ok": false, "message": "Could not start request."}
	else:
		var response: Array = await http.request_completed
		var parser := JSON.new()
		var raw: String = response[3].get_string_from_utf8()
		var decoded = parser.data if not raw.is_empty() and parser.parse(raw) == OK else {}
		result = decoded if decoded is Dictionary else {}
		result["ok"] = (
			response[0] == HTTPRequest.RESULT_SUCCESS and response[1] >= 200 and response[1] < 300
		)
		result["status"] = response[1]
		if not result.ok:
			result["message"] = result.get("error", {}).get(
				"message", "Gateway unavailable. Check the address and connection."
			)
			if response[1] == 429:
				result["message"] += " Wait before trying again."
	if generation != _generation:
		result = {"ok": false, "message": "Session changed during request."}
	http.queue_free()
	_http_busy = false
	return result


func authenticate(email: String, password: String, register: bool = false) -> Dictionary:
	if register:
		var registration := await request(
			"/api/v1/auth/register",
			{"email": email, "password": password},
			HTTPClient.METHOD_POST,
			false
		)
		if not registration.ok:
			return registration
	var login := await request(
		"/api/v1/auth/login", {"email": email, "password": password}, HTTPClient.METHOD_POST, false
	)
	if login.ok:
		_set_tokens(login)
	return login


func _set_tokens(pair: Dictionary) -> void:
	access_token = pair.access_token
	refresh_token = pair.refresh_token
	_expires_at = Time.get_ticks_msec() + int(pair.expires_in) * 1000


func refresh_session() -> bool:
	if _refreshing:
		while _refreshing:
			await get_tree().process_frame
		return not access_token.is_empty()
	_refreshing = true
	var pair := await request(
		"/api/v1/auth/refresh", {"refresh_token": refresh_token}, HTTPClient.METHOD_POST, false
	)
	if pair.ok:
		_set_tokens(pair)
	else:
		# Never retry an uncertain single-use refresh.
		clear_session()
		problem.emit("Session expired. Log in again.")
	_refreshing = false
	return pair.ok


func connect_world() -> void:
	_want_connection = true
	_joined = false
	_opened_at = 0
	_reconnect_at = 0
	socket = WebSocketPeer.new()
	# Bound startup bursts while native shaders and licensed rigs load.
	socket.inbound_buffer_size = 4194304
	socket.max_queued_packets = 512
	socket.handshake_headers = PackedStringArray(["Authorization: Bearer " + access_token])
	var url := base_url.replace("https://", "wss://").replace("http://", "ws://") + "/api/v1/ws"
	var error := socket.connect_to_url(url)
	_set_status("connecting" if error == OK else "offline")
	if error != OK:
		_reconnect_at = Time.get_ticks_msec() + 2000


func send(type: String, fields: Dictionary = {}) -> bool:
	if socket.get_ready_state() != WebSocketPeer.STATE_OPEN:
		return false
	var frame := fields.duplicate(true)
	frame["version"] = VERSION
	frame["type"] = type
	return socket.send_text(JSON.stringify(frame)) == OK


func social(action: String, fields: Dictionary = {}) -> bool:
	var command := fields.duplicate(true)
	command["action"] = action
	return send("social", {"social": command})


func join_hub() -> void:
	_joined = true
	send("join_zone", {"zone_id": "hub"})


func _process(_delta: float) -> void:
	if not _want_connection:
		return
	socket.poll()
	var ready := socket.get_ready_state()
	var now := Time.get_ticks_msec()
	if ready == WebSocketPeer.STATE_OPEN:
		if _opened_at == 0:
			_opened_at = now
			_set_status("online")
		while socket.get_available_packet_count() > 0:
			var packet := socket.get_packet()
			if not socket.was_string_packet():
				problem.emit("Unsupported binary server frame.")
				clear_session()
				return
			var parser := JSON.new()
			var frame = parser.data if parser.parse(packet.get_string_from_utf8()) == OK else null
			if (
				not frame is Dictionary
				or frame.get("version") != VERSION
				or not frame.get("type") is String
			):
				problem.emit("Unsupported server protocol.")
				clear_session()
				return
			if frame.type == "snapshot" or frame.type == "mission":
				_joined = true
			if frame.type == "error":
				problem.emit(frame.error.message)
			frame_received.emit(frame)
			if (
				frame.type == "left"
				or (frame.type == "mission" and frame.mission.lifecycle == "cleanup")
			):
				join_hub()
		# Retained missions push immediately on reconnect; otherwise join well within 5s.
		if not _joined and now - _opened_at > 500:
			join_hub()
		if now > _expires_at - 30000 and not _refreshing:
			_rotate_connection()
	elif ready == WebSocketPeer.STATE_CLOSED:
		if _reconnect_at == 0:
			_set_status("reconnecting")
			_reconnect_at = now + 2000
		if now >= _reconnect_at and not _refreshing:
			if now > _expires_at - 30000:
				_rotate_connection()
			else:
				connect_world()


func _rotate_connection() -> void:
	if await refresh_session():
		socket.close(1000, "refresh")
		# Allow the old lease to detach before reconnecting.
		await get_tree().create_timer(0.5).timeout
		if _want_connection:
			connect_world()


func _set_status(value: String) -> void:
	if status != value:
		status = value
		connection_changed.emit(value)


func logout() -> void:
	_want_connection = false
	socket.close(1000, "logout")
	if not refresh_token.is_empty():
		await request(
			"/api/v1/auth/logout", {"refresh_token": refresh_token}, HTTPClient.METHOD_POST, false
		)
	clear_session()


func clear_session() -> void:
	_generation += 1
	_want_connection = false
	socket.close()
	access_token = ""
	refresh_token = ""
	character = {}
	_set_status("offline")
	session_ended.emit()
