extends CharacterBody3D
## Simple demo player controlled with WASD + arrow keys, for the standalone
## guard demo scene (client/scenes/demo_guard.tscn). Put this node in the
## "player" group so the demo guard's can_see() finds it.

@export var speed := 5.0

func _physics_process(delta: float) -> void:
	var input := Vector2(
		Input.get_axis("ui_left", "ui_right"),
		Input.get_axis("ui_up", "ui_down")
	)
	var direction := (transform.basis * Vector3(input.x, 0, input.y)).normalized()
	velocity = velocity.move_toward(direction * speed, 16.0 * delta)
	move_and_slide()
