package world

import (
	"fmt"
	"math"
	"sort"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

const traversalBodyHeight = 1.0
const standingBodyHeight = 1.9

type traversalVolume struct { collider Collider; bottom, top float64 }

func (b Building) windowRoutes(radius float64) []locomotion.TraversalRoute {
	var routes []locomotion.TraversalRoute
	for i, o := range b.Windows {
		if !o.Traversable { continue }
		p, normal := protocol.Vector{}, protocol.Vector{}
		switch o.Side {
		case "front": p=protocol.Vector{X:o.Position.Along,Z:(b.Footprint.Z-b.WallThickness)/2}; normal.Z=1
		case "back": p=protocol.Vector{X:o.Position.Along,Z:-(b.Footprint.Z-b.WallThickness)/2}; normal.Z=-1
		case "left": p=protocol.Vector{X:-(b.Footprint.X-b.WallThickness)/2,Z:o.Position.Along}; normal.X=-1
		case "right": p=protocol.Vector{X:(b.Footprint.X-b.WallThickness)/2,Z:o.Position.Along}; normal.X=1
		}
		d := b.WallThickness/2+radius+.3
		a := transformed(protocol.Vector{X:p.X+normal.X*d,Z:p.Z+normal.Z*d},b.Position,b.Yaw)
		z := transformed(protocol.Vector{X:p.X-normal.X*d,Z:p.Z-normal.Z*d},b.Position,b.Yaw)
		for direction:=0; direction<2; direction++ {
			start,end:=a,z; if direction==1 { start,end=z,a }
			routes=append(routes,locomotion.TraversalRoute{ID:fmt.Sprintf("%s:window:%d:%d",b.ID,i,direction),Kind:"vault",Start:locomotion.Vector{X:start.X,Z:start.Z},End:locomotion.Vector{X:end.X,Z:end.Z},Peak:o.Position.Y-o.Size.Height/2+.06,Duration:1.0})
		}
	}
	return routes
}

func (z ZoneConfig) routes() []locomotion.TraversalRoute {
	routes:=append([]locomotion.TraversalRoute(nil),z.Traversal...)
	for _,b:=range z.Buildings { routes=append(routes,b.windowRoutes(radiusFor(z))...) }
	return routes
}

// Window volumes match the real render apertures. Closed glass remains solid.
// Normal ground movement retains the existing sill-blocking horizontal grid.
func (z ZoneConfig) traversalVolumes() []traversalVolume {
	var volumes []traversalVolume
	for _,c:=range z.Colliders {
		generated:=false
		for _,b:=range z.Buildings { if c.Source==b.ID && c.Kind=="building" { generated=true; break } }
		if !generated { volumes=append(volumes,traversalVolume{c,0,c.Height}) }
	}
	for _,b:=range z.Buildings {
		volumes=append(volumes,traversalVolume{Collider{Shape:"box",Position:b.Position,Size:b.Footprint,Yaw:b.Yaw},b.Height,b.Height+b.Roof.Thickness})
		for _,side:=range []string{"front","back","left","right"} {
			xs,ys:=[]float64{-wallLength(b,side)/2,wallLength(b,side)/2},[]float64{0,b.Height}
			var openings []Opening
			for _,o:=range append([]Opening{b.Door},b.Windows...) { if o.Side==side { openings=append(openings,o); xs=append(xs,o.Position.Along-o.Size.Width/2,o.Position.Along+o.Size.Width/2);ys=append(ys,o.Position.Y-o.Size.Height/2,o.Position.Y+o.Size.Height/2) } }
			sort.Float64s(xs);sort.Float64s(ys)
			for i:=1;i<len(xs);i++ { for j:=1;j<len(ys);j++ {
				along,y:=(xs[i-1]+xs[i])/2,(ys[j-1]+ys[j])/2
				hole:=false
				for _,o:=range openings { if math.Abs(along-o.Position.Along)<o.Size.Width/2 && math.Abs(y-o.Position.Y)<o.Size.Height/2 { hole=true;break } }
				if hole || xs[i]-xs[i-1]<collisionEpsilon || ys[j]-ys[j-1]<collisionEpsilon { continue }
				volumes=append(volumes,b.wallVolume(side,along,xs[i]-xs[i-1],ys[j-1],ys[j],b.WallThickness))
			} }
			for _,o:=range b.Windows { if o.Side==side && !o.Traversable { volumes=append(volumes,b.wallVolume(side,o.Position.Along,o.Size.Width,o.Position.Y-o.Size.Height/2,o.Position.Y+o.Size.Height/2,.03)) } }
		}
	}
	return volumes
}

func (b Building) wallVolume(side string,along,width,bottom,top,thickness float64) traversalVolume {
	p,size:=protocol.Vector{},protocol.Vector{}
	switch side {
	case "front","back": p.X=along; p.Z=(b.Footprint.Z-b.WallThickness)/2;if side=="back" { p.Z=-p.Z }; size=protocol.Vector{X:width,Z:thickness}
	case "left","right": p.Z=along;p.X=(b.Footprint.X-b.WallThickness)/2;if side=="left" { p.X=-p.X };size=protocol.Vector{X:thickness,Z:width}
	}
	return traversalVolume{Collider{Shape:"box",Position:transformed(p,b.Position,b.Yaw),Size:size,Yaw:b.Yaw},bottom,top}
}

func (z ZoneConfig) clearVolume(p protocol.Vector,height,body float64,volumes []traversalVolume) bool {
	if !z.contains(p) { return false }
	for _,v:=range volumes {
		if height>=v.top-collisionEpsilon || height+body<=v.bottom+collisionEpsilon { continue }
		for _,part:=range v.collider.parts() { if part.overlaps(p,radiusFor(z)) { return false } }
	}
	return true
}

func (z ZoneConfig) safePath(r locomotion.TraversalRoute,s locomotion.TraversalState,volumes []traversalVolume) bool {
	// Swept horizontal capsule segments and conservative vertical intervals check
	// the entire controlled path; tiny obstacles cannot fall between samples.
	previous,height:=r.Sample(s)
	if !z.clearVolume(protocol.Vector{X:previous.X,Z:previous.Z},height,traversalBodyHeight,volumes) { return false }
	for elapsed:=s.Elapsed;elapsed<r.Duration-collisionEpsilon; {
		elapsed=min(r.Duration,elapsed+.01);s.Elapsed=elapsed
		next,nextHeight:=r.Sample(s)
		a,b:=protocol.Vector{X:previous.X,Z:previous.Z},protocol.Vector{X:next.X,Z:next.Z}
		if !z.contains(b) { return false }
		for _,v:=range volumes {
			if min(height,nextHeight)>=v.top-collisionEpsilon || max(height,nextHeight)+traversalBodyHeight<=v.bottom+collisionEpsilon { continue }
			for _,part:=range v.collider.parts() { if part.overlaps(b,radiusFor(z)) || part.contact(a,b,radiusFor(z))<1 { return false } }
		}
		previous,height=next,nextHeight
	}
	return z.clearVolume(protocol.Vector{X:r.End.X,Z:r.End.Z},r.EndHeight,standingBodyHeight,volumes)
}

func (z ZoneConfig) validateTraversal() error {
	routes:=z.routes();if len(routes)>256 { return fmt.Errorf("too many traversal routes in %q",z.ID) }
	seen:=map[string]bool{};volumes:=z.traversalVolumes()
	for _,r:=range routes {
		if !r.Valid() || seen[r.ID] || !z.safePath(r,locomotion.TraversalState{From:r.Start},volumes) { return fmt.Errorf("unsafe traversal route %q",r.ID) }
		if r.EndHeight>0 && z.groundAt(protocol.Vector{X:r.End.X,Z:r.End.Z},r.EndHeight)!=r.EndHeight { return fmt.Errorf("unsupported traversal landing %q",r.ID) }
		seen[r.ID]=true
	}
	return nil
}

func (z ZoneConfig) groundAt(p protocol.Vector,height float64) float64 {
	ground:=0.0
	for _,c:=range z.Colliders {
		if c.Kind=="building" || c.Height>height+collisionEpsilon || c.Height<=ground { continue }
		for _,part:=range c.parts() { if part.overlaps(p,.01) { ground=c.Height } }
	}
	return ground
}

func (z *zone) movementGrid(height float64) *CollisionGrid {
	if height<=collisionEpsilon { return z.collision }
	var colliders []Collider
	for _,c:=range z.cfg.Colliders { if c.Height>height+collisionEpsilon { colliders=append(colliders,c) } }
	return NewCollisionGrid(colliders,radiusFor(z.cfg),z.cfg.CollisionCellSize)
}

// advanceTraversal starts only an admitted server route, and advances once per
// tick. Lost input lease, removed route or blocked path restores its safe origin.
func (z *zone) advanceTraversal(p *player,lease bool) bool {
	s:=&p.entity.Movement
	s.TraversalCooldown=max(0,s.TraversalCooldown-TickInterval.Seconds())
	routes:=z.cfg.routes()
	if s.Traversal.RouteID=="" && p.movement!=nil && p.movement.Traverse!="" {
		id:=p.movement.Traverse;p.movement.Traverse=""
		if !lease || s.TraversalCooldown>0 || s.Remaining>collisionEpsilon || p.entity.Flight.Height!=p.entity.Flight.Ground || p.entity.Flight.Velocity!=0 { return false }
		for _,r:=range routes { if r.ID==id {
			if math.Hypot(p.entity.Position.X-r.Start.X,p.entity.Position.Z-r.Start.Z)>.55 || math.Abs(p.entity.Flight.Height-r.StartHeight)>collisionEpsilon { break }
			dx,dz:=r.End.X-r.Start.X,r.End.Z-r.Start.Z
			facing:=protocol.Vector{X:-math.Sin(p.entity.Yaw),Z:-math.Cos(p.entity.Yaw)}
			if math.Hypot(p.move.X,p.move.Z)>.1 { facing=p.move }
			if (facing.X*dx+facing.Z*dz)/math.Hypot(dx,dz)<.4 { break }
			candidate:=locomotion.TraversalState{RouteID:id,From:locomotion.Vector{X:p.entity.Position.X,Z:p.entity.Position.Z}}
			if z.cfg.safePath(r,candidate,z.cfg.traversalVolumes()) { s.Traversal=candidate;s.Mode=r.Kind;s.Remaining=0;s.Velocity=locomotion.Vector{};s.TraversalCooldown=r.Duration+.4;p.entity.Yaw=math.Atan2(-dx,-dz) }
			break
		} }
	}
	if s.Traversal.RouteID=="" { return false }
	for _,r:=range routes { if r.ID==s.Traversal.RouteID {
		if !lease || !z.cfg.safePath(r,s.Traversal,z.cfg.traversalVolumes()) {
			p.entity.Position=protocol.Vector{X:s.Traversal.From.X,Z:s.Traversal.From.Z};p.entity.Flight=locomotion.Flight{Height:r.StartHeight,Ground:r.StartHeight};s.Traversal=locomotion.TraversalState{};s.Mode="idle";s.Velocity=locomotion.Vector{};return true
		}
		s.Traversal.Elapsed=min(r.Duration,s.Traversal.Elapsed+TickInterval.Seconds())
		point,height:=r.Sample(s.Traversal);p.entity.Position=protocol.Vector{X:point.X,Z:point.Z};p.entity.Flight=locomotion.Flight{Height:height,Ground:r.StartHeight}
		if s.Traversal.Elapsed>=r.Duration-collisionEpsilon { s.Traversal=locomotion.TraversalState{};s.Mode="idle";p.entity.Flight=locomotion.Flight{Height:r.EndHeight,Ground:r.EndHeight} }
		return true
	} }
	p.entity.Position=protocol.Vector{X:s.Traversal.From.X,Z:s.Traversal.From.Z};p.entity.Flight=locomotion.Flight{};s.Traversal=locomotion.TraversalState{};s.Mode="idle";return true
}
