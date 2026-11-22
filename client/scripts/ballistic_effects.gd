extends Node3D
## Bounded particles and impact marks, created only from server-accepted shots.
var particles: Array = []
var marks: Array = []
var cube := BoxMesh.new()
var disk := CylinderMesh.new()
var paint := StandardMaterial3D.new()
var ink := StandardMaterial3D.new()


func _ready() -> void:
	cube.size = Vector3(0.025, 0.015, 0.055)
	disk.top_radius = 0.028
	disk.bottom_radius = 0.028
	disk.height = 0.003
	disk.radial_segments = 10
	paint.albedo_color = Color("b5cdd2")
	paint.metallic = 0.3
	ink.albedo_color = Color("182021")
	for index in 64:
		var node := MeshInstance3D.new()
		node.mesh = cube
		node.material_override = paint
		node.visible = false
		add_child(node)
		particles.append({"node": node, "remaining": 0.0, "velocity": Vector3.ZERO})


static func point(value: Dictionary) -> Vector3:
	return Vector3(value.x, value.y, value.z)


func burst(position: Vector3, glass: bool = false) -> void:
	for index in 16 if glass else 4:
		for particle in particles:
			if particle.remaining > 0:
				continue
			particle.node.position = position
			particle.node.scale = Vector3.ONE * (2 if glass else 1)
			particle.node.visible = true
			particle.remaining = 1.3 if glass else 0.7
			particle.velocity = Vector3(
				sin(index * 2.4) * 1.4, 1 + (index % 4) * 0.3, cos(index * 2.4) * 1.4
			)
			break


func shot(event: Dictionary) -> void:
	burst(point(event.origin))
	var impacts: Array = event.impacts if event.get("impacts") is Array else []
	for impact in impacts:
		var position := point(impact.position)
		var broken := false
		for state in event.get("surfaces", []):
			if state.id == impact.id and state.broken:
				broken = true
		burst(position, broken and impact.material == "glass")
		if impact.material == "glass" or impact.has("victim"):
			continue
		if marks.size() >= 96:
			marks.pop_front().queue_free()
		var mark := MeshInstance3D.new()
		mark.mesh = disk
		mark.material_override = ink
		var normal := point(impact.normal).normalized()
		mark.position = position + normal * 0.003
		mark.basis = Basis(Quaternion(Vector3.UP, normal))
		add_child(mark)
		marks.append(mark)
		mark.set_meta("expires", Time.get_ticks_msec() + 60000)


func _process(delta: float) -> void:
	for mark in marks.duplicate():
		if Time.get_ticks_msec() > int(mark.get_meta("expires")):
			marks.erase(mark)
			mark.queue_free()
	for particle in particles:
		particle.remaining -= delta
		particle.node.visible = particle.remaining > 0
		if particle.remaining <= 0:
			continue
		particle.velocity.y -= 9.8 * delta
		particle.node.position += particle.velocity * delta
		particle.node.rotation.x += delta * 5
