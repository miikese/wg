extends Node3D
## Bounded particles and impact marks, created only from server-accepted shots.
## Gun effects (flash, muzzle light, smoke, shell casings) are pooled too:
## no allocation happens while firing, and every pool has a hard size cap.
var particles: Array = []
var marks: Array = []
var flashes: Array = []
var muzzle_lights: Array = []
var puffs: Array = []
var shells: Array = []
var cube := BoxMesh.new()
var disk := CylinderMesh.new()
var shell_mesh := BoxMesh.new()
var flash_mesh := PlaneMesh.new()
var puff_mesh := SphereMesh.new()
var paint := StandardMaterial3D.new()
var ink := StandardMaterial3D.new()
var brass := StandardMaterial3D.new()


func _ready() -> void:
	cube.size = Vector3(0.025, 0.015, 0.055)
	disk.top_radius = 0.028
	disk.bottom_radius = 0.028
	disk.height = 0.003
	disk.radial_segments = 10
	flash_mesh.size = Vector2(0.3, 0.3)
	puff_mesh.radius = 0.035
	puff_mesh.height = 0.07
	puff_mesh.radial_segments = 8
	puff_mesh.rings = 4
	shell_mesh.size = Vector3(0.01, 0.01, 0.024)
	paint.albedo_color = Color("b5cdd2")
	paint.metallic = 0.3
	ink.albedo_color = Color("182021")
	brass.albedo_color = Color("c69a52")
	brass.metallic = 0.85
	brass.roughness = 0.35
	for index in 64:
		var node := MeshInstance3D.new()
		node.mesh = cube
		node.material_override = paint
		node.visible = false
		add_child(node)
		particles.append({"node": node, "remaining": 0.0, "velocity": Vector3.ZERO})
	for index in 8:
		var material := StandardMaterial3D.new()
		material.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		material.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
		material.blend_mode = BaseMaterial3D.BLEND_MODE_ADD
		material.billboard_mode = BaseMaterial3D.BILLBOARD_ENABLED
		material.albedo_color = Color("ffd9a0")
		var node := MeshInstance3D.new()
		node.mesh = flash_mesh
		node.material_override = material
		node.visible = false
		add_child(node)
		flashes.append({"node": node, "remaining": 0.0, "material": material})
	for index in 2:
		var light := OmniLight3D.new()
		light.light_color = Color("ffcf94")
		light.omni_range = 7.0
		light.light_energy = 0.0
		light.visible = false
		add_child(light)
		muzzle_lights.append({"light": light, "remaining": 0.0})
	for index in 20:
		var material := StandardMaterial3D.new()
		material.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		material.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
		material.albedo_color = Color(0.6, 0.64, 0.63, 0.32)
		var node := MeshInstance3D.new()
		node.mesh = puff_mesh
		node.material_override = material
		node.visible = false
		add_child(node)
		puffs.append(
			{"node": node, "remaining": 0.0, "life": 0.7, "velocity": Vector3.ZERO, "material": material}
		)
	for index in 16:
		var node := MeshInstance3D.new()
		node.mesh = shell_mesh
		node.material_override = brass
		node.visible = false
		add_child(node)
		shells.append(
			{"node": node, "remaining": 0.0, "velocity": Vector3.ZERO, "spin": Vector3.ZERO}
		)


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


## Muzzle flash + light + smoke at the baked muzzle socket, oriented along the
## barrel direction. Pooled: a busy shooter reuses the oldest slots.
func muzzle(position: Vector3, forward: Vector3) -> void:
	for entry in flashes:
		if entry.remaining > 0.0:
			continue
		entry.node.position = position
		entry.node.scale = Vector3.ONE * randf_range(0.8, 1.3)
		entry.node.visible = true
		entry.remaining = 0.05
		break
	for entry in muzzle_lights:
		if entry.remaining > 0.0:
			continue
		entry.light.position = position
		entry.light.light_energy = 6.0
		entry.light.visible = true
		entry.remaining = 0.07
		break
	for index in 3:
		for entry in puffs:
			if entry.remaining > 0.0:
				continue
			entry.node.position = position
			entry.node.scale = Vector3.ONE * randf_range(0.7, 1.3)
			entry.material.albedo_color.a = 0.32
			entry.node.visible = true
			entry.life = 0.7
			entry.remaining = entry.life
			entry.velocity = (
				forward * randf_range(0.9, 1.6)
				+ Vector3(
					randf_range(-0.25, 0.25), randf_range(0.3, 0.7), randf_range(-0.25, 0.25)
				)
			)
			break


## Shell casing from the ejection port: camera-right + up impulse, gravity,
## bounce on the ground, tumble and a short shrink-out. Purely cosmetic.
func casing(position: Vector3, right: Vector3) -> void:
	for entry in shells:
		if entry.remaining > 0.0:
			continue
		entry.node.position = position
		entry.node.scale = Vector3.ONE
		entry.node.rotation = Vector3(randf() * TAU, randf() * TAU, randf() * TAU)
		entry.node.visible = true
		entry.remaining = 2.2
		entry.velocity = (
			right * randf_range(1.3, 2.2)
			+ Vector3.UP * randf_range(1.5, 2.4)
			+ Vector3(randf_range(-0.3, 0.3), 0, randf_range(-0.3, 0.3))
		)
		entry.spin = Vector3(randf_range(-9, 9), randf_range(-9, 9), randf_range(-9, 9))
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
	for entry in flashes:
		entry.remaining -= delta
		entry.node.visible = entry.remaining > 0.0
	for entry in muzzle_lights:
		entry.remaining -= delta
		var ratio := maxf(0.0, entry.remaining / 0.07)
		entry.light.light_energy = 6.0 * ratio
		entry.light.visible = ratio > 0.05
	for entry in puffs:
		entry.remaining -= delta
		entry.node.visible = entry.remaining > 0.0
		if entry.remaining <= 0.0:
			continue
		entry.velocity.y += 0.5 * delta
		entry.node.position += entry.velocity * delta
		entry.node.scale *= 1.0 + delta * 0.9
		entry.material.albedo_color.a = 0.32 * maxf(0.0, entry.remaining / entry.life)
	for entry in shells:
		entry.remaining -= delta
		entry.node.visible = entry.remaining > 0.0
		if entry.remaining <= 0.0:
			continue
		entry.velocity.y -= 9.8 * delta
		entry.node.position += entry.velocity * delta
		if entry.node.position.y < 0.01:
			entry.node.position.y = 0.01
			if absf(entry.velocity.y) > 0.5:
				entry.velocity.y = -entry.velocity.y * 0.3
			else:
				entry.velocity.y = 0.0
			entry.velocity.x *= 0.75
			entry.velocity.z *= 0.75
		entry.node.rotation += entry.spin * delta
		if entry.remaining < 0.3:
			entry.node.scale = Vector3.ONE * maxf(0.05, entry.remaining / 0.3)
