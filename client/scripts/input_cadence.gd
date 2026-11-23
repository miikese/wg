extends RefCounted
## Sample controls at 60 Hz; send at the authoritative 20 Hz without catch-up bursts.
const PERIOD_MS := 50
var next_ms := 0


func ready(now_ms: int = Time.get_ticks_msec()) -> bool:
	if now_ms < next_ms:
		return false
	next_ms += PERIOD_MS
	if next_ms <= now_ms:
		next_ms = now_ms + PERIOD_MS
	return true
