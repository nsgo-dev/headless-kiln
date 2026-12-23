package blendsim

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// RigidSettings are the world's settings kiln rigidbody takes as its flags, in the GLB's frame, whose Y is Blender's Z.
type RigidSettings struct {
	FPS, Frames, Substeps, Iterations int
	Gravity                           [3]float64
}

// toGLB turns a point or direction in Blender's frame into the GLB's.
func toGLB(v [3]float64) [3]float64 { return [3]float64{v[0], v[2], -v[1]} }

// globEscape quotes the characters path.Match treats as patterns, so that a body rule matches the node named name alone.
func globEscape(name string) string {
	var b strings.Builder
	for _, r := range name {
		if strings.ContainsRune(`*?[\`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Spec returns w as the bodies file kiln rigidbody takes, in the frame of the GLB kiln makes of the .blend, whose nodes are named after the objects, with the world's frame rate fps, frame range, substeps, solver iterations and gravity, and what the spec approximates or leaves out. A body shaped as a cylinder or cone is hulled; a disabled body is a passive one that follows its animation; the limits and springs of a generic constraint, which kiln takes along the world's axes, are along its object's axes only when that object is not turned.
func (w *RigidWorld) Spec(fps float64) (sceneboids.RigidBodySpec, RigidSettings, []string) {
	var spec sceneboids.RigidBodySpec
	var notes []string
	note := func(format string, args ...any) { notes = append(notes, fmt.Sprintf(format, args...)) }
	set := RigidSettings{FPS: max(1, int(math.Round(fps))), Frames: max(1, w.End-w.Start), Substeps: max(1, w.Substeps), Iterations: max(1, w.Iterations), Gravity: toGLB(w.Gravity)}
	if math.Abs(fps-math.Round(fps)) > 1e-6 {
		note("the scene's %.6g frames per second are rounded to %d", fps, set.FPS)
	}
	if w.TimeScale != 1 {
		note("the rigid body world's time scale %.6g is left out", w.TimeScale)
	}
	if w.Nested {
		note("the rigid body world's collection holds collections of its own, whose bodies are left out")
	}
	pf := func(v float64) *float64 { return &v }
	pb := func(v bool) *bool { return &v }
	compound := map[*blend.Object]bool{}
	for _, b := range w.Bodies {
		compound[b.Object] = b.Shape == "compound"
	}
	for _, b := range w.Bodies {
		name := b.Object.Name
		if p := b.Object.Parent; p != nil && compound[p] {
			// A compound body's parts shape it; kiln rigidbody hulls each drawing child of a compound body.
			if b.Shape != "convex_hull" {
				note("%s: the part of the compound body %s is hulled", name, p.Name)
			}
			continue
		}
		r := sceneboids.RigidBodyRule{
			Match: globEscape(name), Type: sceneboids.RigidBodyActive,
			Mass: pf(b.Mass), Friction: pf(b.Friction), Bounciness: pf(min(1, b.Restitution)),
			LinearDamping: pf(min(1, b.LinearDamping)), AngularDamping: pf(min(1, b.AngularDamping)),
			Deactivation: pb(b.Deactivation),
		}
		// An animated body follows its action, and one without stays where it is.
		animated := b.Object.Anim != nil && b.Object.Anim.Action != nil
		switch {
		case b.Passive || b.Kinematic:
			r.Type, r.Mass, r.Animated = sceneboids.RigidBodyPassive, nil, pb(b.Kinematic && animated)
		case !b.Enabled:
			r.Type, r.Mass, r.Animated = sceneboids.RigidBodyPassive, nil, pb(animated)
			note("%s: the body's Dynamic setting is off, so it follows its animation throughout instead of until it turns on", name)
		}
		switch b.Shape {
		case "box", "sphere", "capsule", "compound":
			r.Shape = b.Shape
		case "convex_hull":
			r.Shape = sceneboids.RigidShapeConvex
		case "mesh":
			r.Shape = sceneboids.RigidShapeMesh
			if r.Type == sceneboids.RigidBodyActive {
				r.Shape = sceneboids.RigidShapeConvex
				note("%s: kiln rigidbody's mesh shapes are passive, so the moving body's mesh is hulled", name)
			}
		default:
			r.Shape = sceneboids.RigidShapeConvex
			note("%s: kiln rigidbody has no %s shape, so the body is hulled", name, b.Shape)
		}
		for i := range 20 {
			if b.Collections&(1<<i) != 0 {
				r.Collections = append(r.Collections, i+1)
			}
		}
		if b.Restitution > 1 || b.LinearDamping > 1 || b.AngularDamping > 1 {
			note("%s: the body's bounciness and damping are held to 1", name)
		}
		if b.UseMargin {
			note("%s: the body's collision margin %.6g is left out", name, b.Margin)
		}
		if b.StartDeactivated {
			note("%s: the body starts awake rather than asleep", name)
		}
		spec.Bodies = append(spec.Bodies, r)
	}
	for _, c := range w.Constraints {
		name := c.Object.Name
		if !c.Enabled || c.Body1 == nil || c.Body2 == nil {
			note("%s: the constraint is disabled or joins fewer than two bodies, and is left out", name)
			continue
		}
		m := c.Object.World
		p := toGLB([3]float64{m[12], m[13], m[14]})
		axis := func(k int) *[3]float64 {
			a := toGLB([3]float64{m[4*k], m[4*k+1], m[4*k+2]})
			n := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
			a = [3]float64{a[0] / n, a[1] / n, a[2] / n}
			return &a
		}
		r := sceneboids.RigidConstraintRule{Name: name, A: globEscape(c.Body1.Name), B: globEscape(c.Body2.Name), Type: c.Kind, Pivot: &p, DisableCollisions: pb(c.DisableCollisions)}
		rng := func(lo, hi float64) *[2]float64 { return &[2]float64{lo, hi} }
		switch c.Kind {
		case "hinge":
			r.Axis = axis(2)
			if c.LimitAng[2] {
				r.Angle = rng(c.AngLower[2], c.AngUpper[2])
			}
		case "slider", "piston", "motor":
			r.Axis = axis(0)
			if c.Kind != "motor" && c.LimitLin[0] {
				r.Distance = rng(c.LinLower[0], c.LinUpper[0])
			}
			if c.Kind == "piston" && c.LimitAng[0] {
				r.Angle = rng(c.AngLower[0], c.AngUpper[0])
			}
		case "generic", "generic_spring":
			if !axisAligned(m) {
				note("%s: kiln rigidbody limits a generic constraint along the world's axes, and this constraint's object is turned, so its limits and springs are taken along the world's axes", name)
			}
			// Blender's X, Y and Z are the GLB's X, -Z and Y.
			glb := [3]struct {
				k    int
				flip bool
			}{{0, false}, {2, false}, {1, true}}
			lin, ang := &sceneboids.RigidAxisRanges{}, &sceneboids.RigidAxisRanges{}
			var springs sceneboids.RigidSprings
			for i, g := range glb {
				lr, ar := (*[2]float64)(nil), (*[2]float64)(nil)
				if c.LimitLin[g.k] {
					lr = rng(c.LinLower[g.k], c.LinUpper[g.k])
				}
				if c.LimitAng[g.k] {
					ar = rng(c.AngLower[g.k], c.AngUpper[g.k])
				}
				if g.flip {
					for _, v := range []*[2]float64{lr, ar} {
						if v != nil {
							*v = [2]float64{-v[1], -v[0]}
						}
					}
				}
				*[3]**[2]float64{&lin.X, &lin.Y, &lin.Z}[i] = lr
				*[3]**[2]float64{&ang.X, &ang.Y, &ang.Z}[i] = ar
				if c.Kind == "generic_spring" {
					if c.SpringLin[g.k] {
						*[3]**sceneboids.RigidSpring{&springs.Linear.X, &springs.Linear.Y, &springs.Linear.Z}[i] = &sceneboids.RigidSpring{Stiffness: c.StiffnessLin[g.k], Damping: c.DampingLin[g.k]}
					}
					if c.SpringAng[g.k] {
						*[3]**sceneboids.RigidSpring{&springs.Angular.X, &springs.Angular.Y, &springs.Angular.Z}[i] = &sceneboids.RigidSpring{Stiffness: c.StiffnessAng[g.k], Damping: c.DampingAng[g.k]}
					}
				}
			}
			r.Linear, r.Angular = lin, ang
			if c.Kind == "generic_spring" {
				if springs == (sceneboids.RigidSprings{}) {
					// kiln rigidbody wants a spring on a generic spring constraint; one with none holds as a generic one.
					r.Type = sceneboids.RigidConstraintGeneric
				} else {
					r.Springs = &springs
					if c.SpringType == 0 {
						note("%s: the springs follow Blender's newer spring model rather than its first", name)
					}
				}
			}
		}
		if c.Kind == "motor" {
			if c.MotorLin {
				r.Velocity, r.MaxImpulse = pf(c.MotorLinVelocity), pf(c.MotorLinMaxImpulse)
			}
			if c.MotorAng {
				r.AngularVelocity, r.MaxAngularImpulse = pf(c.MotorAngVelocity), pf(c.MotorAngMaxImpulse)
			}
			if !c.MotorLin && !c.MotorAng {
				note("%s: the motor drives neither way and is left out", name)
				continue
			}
		}
		if c.Breaking {
			r.Breakable, r.Threshold = true, pf(c.BreakingThreshold)
		}
		if c.OverrideIterations {
			note("%s: the constraint's own %d solver iterations are left out", name, c.Iterations)
		}
		spec.Constraints = append(spec.Constraints, r)
	}
	return spec, set, notes
}

// axisAligned reports whether transform m keeps the world's axes, up to scale.
func axisAligned(m blend.Mat4) bool {
	for c := range 3 {
		for r := range 3 {
			if r != c && math.Abs(m[4*c+r]) > 1e-6*math.Abs(m[4*c+c]) {
				return false
			}
		}
		if m[4*c+c] <= 0 {
			return false
		}
	}
	return true
}
