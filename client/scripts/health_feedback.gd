extends RefCounted
## Display only server health; keep recent loss visible while the bar settles.
var hp := -1
var maximum := 100
var trail := 100.0
var damage := 0
var damage_until := 0
var hurt_until := 0


func receive(health: Dictionary, now: int) -> void:
	if not health.get("active", false):
		hp = -1
		maximum = 100
		trail = 100.0
		damage = 0
		damage_until = 0
		hurt_until = 0
		return
	maximum = maxi(1, int(health.get("maximum", 100)))
	var incoming := clampi(int(health.get("hp", maximum)), 0, maximum)
	if hp >= 0 and incoming < hp:
		damage = (damage if now < damage_until else 0) + hp - incoming
		damage_until = now + 1100
		hurt_until = now + 450
		trail = maxf(trail, hp)
	elif hp < 0 or incoming > hp:
		trail = incoming
		damage = 0
		damage_until = 0
		hurt_until = 0
	hp = incoming


func advance(now: int, delta: float) -> void:
	if now >= hurt_until:
		trail = lerpf(float(maxi(0, hp)), trail, exp(-maxf(0, delta) * 7))


func fraction() -> float:
	return float(hp) / maximum if hp >= 0 else 1.0


func low() -> bool:
	return hp >= 0 and fraction() <= 0.3
