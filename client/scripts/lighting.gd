extends RefCounted


## Fraction comes from the server observation plus monotonic elapsed time.
static func daylight(fraction: float) -> float:
	return smoothstep(-0.15, 0.3, -cos(fraction * TAU))


static func sun_rotation(fraction: float) -> float:
	return fraction * TAU - 1.5 * PI
