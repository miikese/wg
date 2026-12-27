extends CharacterBody3D
## Standalone guard AI demo (Godot 4.3).
##
## This is a LOCAL, in-editor demo of the guard behaviour ideas from the
## mission design (patrol -> investigate -> chase), kept separate from the
## authoritative server AI. The live game runs guards in Go on the server;
## this script exists so the behavior can be watched/played with in the Godot
## editor without connecting to a server.
##
## Requires: a NavigationRegion3D with a baked navigation mesh covering the
## floor, and a NavigationAgent3D child of this guard. Put the player in the
## "player" group.

enum State { PATROL, INVESTIGATE, CHASE }

const LOST_TIME := 3.0  # how long after losing sight before falling back

@export var patrol_points: Array[NodePath] = []
@export var view_distance := 15.0
@export var view_angle := 90.0
@export var chase_speed := 5.0
@export var walk_speed := 2.0

var state := State.PATROL
var point := 0
var target := Vector3.ZERO
var last_seen: Vector3
var lost_timer := 0.0

@onready var nav: NavigationAgent3D = $NavigationAgent3D

func _ready() -> void:
	add_to_group("guards")
	nav.path_desired_distance = 0.4
	nav.target_desired_distance = 0.4


func _physics_process(delta: float) -> void:
	var player := get_tree().get_first_node_in_group("player") as Node3D
	if player and can_see(player):
		state = State.CHASE
		target = player.global_position
		last_seen = player.global_position
		lost_timer = LOST_TIME
	elif state == State.CHASE:
		# Player lost sight: remember last position for a moment, then investigate.
		lost_timer -= delta
		if lost_timer <= 0.0:
			state = State.INVESTIGATE
			target = last_seen
	elif state == State.INVESTIGATE and nav.is_navigation_finished():
		state = State.PATROL
		point = 0  # resume patrol from the top

	# Pick the destination for each state.
	if state == State.PATROL and not patrol_points.is_empty():
		var node := get_node_or_null(patrol_points[point]) as Node3D
		if node:
			target = node.global_position
	elif state == State.CHASE and target.distance_to(global_position) < 1.5:
		# Close enough to the last-known spot: hold, scanning.
		velocity = Vector3.ZERO
		move_and_slide()
		return

	nav.target_position = target
	if nav.is_navigation_finished():
		if state == State.PATROL and not patrol_points.is_empty():
			var node := get_node_or_null(patrol_points[point]) as Node3D
			if node and global_position.distance_to(node.global_position) < 0.5:
				point = (point + 1) % patrol_points.size()
		return

	var dir := global_position.direction_to(nav.get_next_path_position())
	dir.y = 0
	velocity = dir.normalized() * (chase_speed if state == State.CHASE else walk_speed)
	if velocity.length() > 0.1:
		var look_target := global_position + velocity
		look_at(Vector3(look_target.x, global_position.y, look_target.z))
	move_and_slide()


func can_see(player: Node3D) -> bool:
	var to_player := player.global_position - global_position
	if to_player.length() > view_distance:
		return false
	var forward := -global_basis.z
	var angle := rad_to_deg(forward.angle_to(to_player))
	if angle > view_angle / 2.0:
		return false
	var space := get_world_3d().direct_space_state
	var query := PhysicsRayQueryParameters3D.create(
		global_position + Vector3.UP * 1.0,
		player.global_position + Vector3.UP * 1.0
	)
	query.exclude = [get_rid()]
	var hit := space.intersect_ray(query)
	return hit.is_empty() or hit.get("collider") == player


func hear_noise(pos: Vector3, radius: float) -> void:
	if state != State.CHASE and global_position.distance_to(pos) <= radius:
		state = State.INVESTIGATE
		target = pos
		last_seen = pos
