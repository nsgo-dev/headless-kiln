package blendsim

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Fluid modifier settings kiln liquidsim reads, as Blender 5.2 writes them: the flow and effector kinds, the flow's types and behaviours, the effector's types, and the flags of a flow, an effector and a domain.
const (
	fluidFlow     = 2
	fluidEffector = 4

	flowLiquid = 4

	flowInflow   = 0
	flowOutflow  = 1
	flowGeometry = 2

	flowInitialVelocity = 1 << 2

	effectorCollision = 0
	effectorEnabled   = 1 << 1

	domainViscosity = 1 << 17
)

// Roles of the objects of a liquid simulation, as kiln liquidsim names them.
const (
	LiquidDomain   = "domain"
	LiquidLiquid   = "liquid"
	LiquidInflow   = "inflow"
	LiquidObstacle = "obstacle"
)

// LiquidScene is a .blend scene's liquid simulation as kiln liquidsim takes it, in the frame of the GLB kiln makes of the .blend, whose Y is Blender's Z.
type LiquidScene struct {
	// Roles gives the role of each object of the simulation by its name: its liquid domain, the Geometry and Inflow liquid flows and the collision effectors.
	Roles map[string]string
	// Resolution is the domain's resolution along its longest side, Frames the frames its cache covers, and FPS the scene's frame rate.
	Resolution, Frames int
	FPS                float64
	Gravity            [3]float64
	// Viscosity is the liquid's kinematic viscosity in m²/s, 0 when the domain does not use viscosity.
	Viscosity float64
	// Velocity is the flows' initial velocity, nil when none has one.
	Velocity *[3]float64
	// Actions names the actions the scene's objects and shape keys play, each once in object order, which move the effectors, and Start is the scene frame the domain's cache starts at.
	Actions []string
	Start   int
}

// lastFluid returns object o's last Fluid modifier on in the viewport, false for none.
func lastFluid(o *blend.Object) (blend.Modifier, bool) {
	var md blend.Modifier
	for _, m := range o.Modifiers {
		if m.Viewport && m.Kind == "fluid" {
			md = m
		}
	}
	return md, md.Kind != ""
}

// ReadLiquid reads scene sc's liquid simulation, nil when it has no liquid domain, and what kiln liquidsim approximates or leaves out of it, force fields among it.
func ReadLiquid(sc *blend.Scene) (*LiquidScene, []string) {
	var notes []string
	note := func(format string, args ...any) { notes = append(notes, fmt.Sprintf(format, args...)) }
	ls := &LiquidScene{Roles: map[string]string{}, FPS: sc.FPS}
	var domain *blend.Object
	var velocities [][3]float64
	for _, o := range sc.Objects {
		md, ok := lastFluid(o)
		if !ok {
			continue
		}
		switch md.Value.Int("type") {
		case fluidDomain:
			d := md.Value.Get("domain")
			if d.Int("type") != domainLiquid {
				note("%s: kiln liquidsim simulates liquid, and the gas domain is left out", o.Name)
				continue
			}
			if domain != nil {
				note("%s: kiln liquidsim simulates one domain, %s, and this one is left out", o.Name, domain.Name)
				continue
			}
			domain = o
			ls.Roles[o.Name] = LiquidDomain
			ls.Resolution = int(d.Int("maxres"))
			ls.Start = int(d.Int("cache_frame_start"))
			ls.Frames = int(d.Int("cache_frame_end") - d.Int("cache_frame_start") + 1)
			if d.Int("flags")&domainViscosity != 0 {
				ls.Viscosity = d.Float("viscosity_base") * math.Pow(10, -float64(d.Int("viscosity_exponent")))
			}
			g := d.Floats("gravity")
			if ps := sc.Value.Sub("physics_settings"); ps.Int("flag")&1 != 0 {
				g = ps.Floats("gravity")
			}
			if len(g) == 3 {
				ls.Gravity = toGLB([3]float64{g[0], g[1], g[2]})
			}
			if d.Int("flags")&domainAdaptive != 0 {
				note("%s: the domain's adaptive bounds are left out; kiln liquidsim simulates the whole domain", o.Name)
			}
		case fluidFlow:
			f := md.Value.Get("flow")
			if f.Int("type") != flowLiquid {
				note("%s: kiln liquidsim simulates liquid, and the smoke or fire flow is left out", o.Name)
				continue
			}
			switch f.Int("behavior") {
			case flowGeometry:
				ls.Roles[o.Name] = LiquidLiquid
			case flowInflow:
				ls.Roles[o.Name] = LiquidInflow
			case flowOutflow:
				note("%s: kiln liquidsim has no outflow, and the flow is left out", o.Name)
				continue
			}
			if f.Int("flags")&flowInitialVelocity != 0 {
				if v := f.Floats("vel_coord"); len(v) == 3 {
					velocities = append(velocities, toGLB([3]float64{v[0], v[1], v[2]}))
				}
				if f.Float("vel_normal") != 0 || f.Float("vel_random") != 0 || (f.Has("vel_multi") && f.Float("vel_multi") != 1) {
					note("%s: the flow's source, normal and random velocities are left out", o.Name)
				}
			}
		case fluidEffector:
			e := md.Value.Get("effector")
			if e.Int("flags")&effectorEnabled == 0 {
				continue
			}
			if e.Int("type") != effectorCollision {
				note("%s: kiln liquidsim has no guide effectors, and the effector is left out", o.Name)
				continue
			}
			ls.Roles[o.Name] = LiquidObstacle
		}
	}
	if domain == nil {
		return nil, notes
	}
	plays := func(d *blend.AnimData) {
		if d != nil && d.Action != nil && !slices.Contains(ls.Actions, d.Action.Name) {
			ls.Actions = append(ls.Actions, d.Action.Name)
		}
	}
	for _, o := range sc.Objects {
		plays(o.Anim)
		if o.Mesh != nil {
			plays(o.Mesh.KeyAnim)
		}
		if pd := o.Value.Get("pd"); pd.Valid() && pd.Int("forcefield") != 0 {
			note("%s: kiln liquidsim has no force fields, and the %s field is left out", o.Name, fieldTypeNames[pd.Int("forcefield")])
		}
	}
	if len(velocities) > 0 {
		v := velocities[0]
		ls.Velocity = &v
		for _, u := range velocities[1:] {
			if u != v {
				note("the flows' initial velocities differ, and kiln liquidsim gives every flow the first, (%.6g, %.6g, %.6g)", v[0], v[1], v[2])
				break
			}
		}
	}
	return ls, notes
}
