package cmde

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/particleexport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo/core"
)

// emitterEffect is def as particleexport's engine-neutral effect: everything NSGo Game's emitter has a field for in its configuration, the burst, cycle, glow, billboard aspect, ring inner radius and preview bounds beside it, and notes on what Kiln's simulation does that no engine's emitter repeats.
func emitterEffect(def scenevfx.EmitterDefinition) *particleexport.Effect {
	var notes []string
	note := func(format string, a ...any) { notes = append(notes, def.Name+": "+fmt.Sprintf(format, a...)) }
	s := def.Shape
	dir := s.Direction
	f := func(v float64) float32 { return float32(v) }
	v3 := func(v [3]float64) math3d.Vec3 { return math3d.Vec3{X: f(v[0]), Y: f(v[1]), Z: f(v[2])} }
	mean := func(r [2]float64) float64 { return 0.5 * (r[0] + r[1]) }

	cfg := particles.Emitter3DConfig{
		Position:     v3(s.Offset),
		Direction:    v3(dir),
		Space:        particles.SpaceWorld,
		Rate:         f(def.Emission.Rate),
		MaxParticles: def.Emission.MaxParticles,
		LifetimeMin:  seconds(def.Lifetime[0]),
		LifetimeMax:  seconds(def.Lifetime[1]),
		SpeedMin:     f(def.InitialSpeed[0]),
		SpeedMax:     f(def.InitialSpeed[1]),
		Spread:       f(math.Min(180, def.SpreadDeg) * math.Pi / 180),
		Drag:         f(def.Physics.Drag),
		Gravity:      v3(def.Physics.Gravity),
		SizeMin:      f(def.InitialSize[0]),
		SizeMax:      f(def.InitialSize[1]),
		Seed:         uint64(def.Seed),
	}
	eff := &particleexport.Effect{Name: def.Name, Burst: def.Emission.Burst, Duration: def.Duration, Looping: def.Looping, Emissive: def.EmissiveStrength}

	switch s.Type {
	case scenevfx.EmitterShapeCone:
		// Kiln's cone is a base disk with directions picked within the spread, NSGo Game's cone with no outward fan.
		cfg.Shape = particles.Cone(f(s.Radius), 0)
		eff.Shape = particleexport.Shape{Kind: "cone", Radius: float64(f(s.Radius))}
	case scenevfx.EmitterShapeSphere:
		cfg.Shape = particles.Sphere(f(s.Radius))
		eff.Shape = particleexport.Shape{Kind: "sphere", Radius: float64(f(s.Radius))}
		if def.SpreadDeg >= 179.9 {
			note("the sphere's particles fly outward from its centre in Kiln and Unity, but in random directions in Godot and NSGo Game")
		}
	case scenevfx.EmitterShapeRing:
		cfg.Shape = particles.RingThick3D(f(s.Radius), f(s.InnerRadius))
		eff.Shape = particleexport.Shape{Kind: "ring", Radius: float64(f(s.Radius)), InnerRadius: float64(f(s.InnerRadius))}
		note("the ring's tangential kick at launch is not carried")
	case scenevfx.EmitterShapeBox:
		// Kiln's box is half extents along the world axes; NSGo Game's full sizes across, along and in front of the direction, which for a vertical direction are X, Y and Z.
		w, h, d := 2*s.Extents[0], 2*s.Extents[1], 2*s.Extents[2]
		cfg.Shape = particles.Box(f(w), f(h), f(d))
		eff.Shape = particleexport.Shape{Kind: "box", Width: float64(f(w)), Height: float64(f(h)), Depth: float64(f(d))}
		if math.Abs(math.Abs(dir[1])-1) > 1e-6 {
			note("the box's sides follow the emission direction in the engines, not the world axes")
		}
	default:
		cfg.Shape = particles.Point3D()
		eff.Shape = particleexport.Shape{Kind: "point"}
	}

	switch def.BlendMode {
	case scenevfx.EmitterBlendAdditive:
		cfg.Blend = particles.BlendAdditive
	default:
		cfg.Blend = particles.BlendAlpha
	}
	if def.Alignment == scenevfx.EmitterAlignVelocity {
		// Kiln's preview streak is stretch widths long; NSGo Game's is size + speed * StretchFactor, matched at the mean size and speed.
		cfg.Billboard = particles.BillboardStretched
		if sp := mean(def.InitialSpeed); sp > 1e-6 {
			cfg.StretchFactor = f(mean(def.InitialSize) * math.Max(0, def.Stretch-1) / sp)
		}
	} else {
		cfg.Billboard = particles.BillboardSpherical
		cfg.InitialRotationMax = f(2 * math.Pi)
		if def.Stretch > 1 {
			eff.Aspect = def.Stretch
		}
	}

	// Kiln's swirl pushes particles counterclockwise about world +Y (seen from above) and pulls them in at a quarter of its strength; NSGo Game's tangential acceleration turns about the emission axis, axis x offset, and its radial acceleration pushes from the emitter's origin in 3D.
	if sw := def.Physics.Swirl; sw != 0 {
		sign := math.Copysign(1, dir[1])
		cfg.TangentialAccel = particles.FloatCurve{{T: 0, Value: f(-sw * sign)}, {T: 1, Value: f(-sw * sign)}}
		cfg.RadialAccel = particles.FloatCurve{{T: 0, Value: f(-0.25 * math.Abs(sw))}, {T: 1, Value: f(-0.25 * math.Abs(sw))}}
		note("the swirl's inward pull of %s m/s² becomes a radial acceleration from the emitter's origin in 3D, where Kiln pulls toward the vertical axis", fmtNum(0.25*math.Abs(sw)))
	}
	if t := def.Physics.Turbulence; t > 0 {
		cfg.Turbulence = particles.Turbulence3D{Strength: f(0.5 * t), Scale: f(def.Physics.TurbulenceFreq)}
		note("the turbulence becomes each engine's own noise, so particles wander alike but not along the same paths")
	}

	for _, st := range def.SizeOverLife {
		cfg.SizeCurve = append(cfg.SizeCurve, particles.FloatStop{T: f(st.T), Value: f(st.Scale)})
	}
	for _, st := range def.ColorOverLife {
		cfg.ColorCurve = append(cfg.ColorCurve, particles.ColorStop{T: f(st.T), Color: rgba8(st.RGBA)})
	}

	b := def.Bounds
	pad := 0.0
	for k := range 3 {
		pad = math.Max(pad, 0.1*(b.Max[k]-b.Min[k]))
	}
	eff.Bounds = &particleexport.Bounds{}
	for k := range 3 {
		eff.Bounds.Min[k] = b.Min[k] - s.Offset[k] - pad
		eff.Bounds.Max[k] = b.Max[k] - s.Offset[k] + pad
	}
	eff.Config = cfg
	eff.Notes = notes
	return eff
}

func seconds(s float64) time.Duration { return time.Duration(math.Round(s * float64(time.Second))) }

// rgba8 packs sRGB [0, 1] RGBA into core.Color's 0xRRGGBBAA.
func rgba8(c [4]float64) core.Color {
	b := func(v float64) uint32 { return uint32(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return core.Color(b(c[0])<<24 | b(c[1])<<16 | b(c[2])<<8 | b(c[3]))
}

func fmtNum(v float64) string { return fmt.Sprintf("%g", math.Round(v*1e6)/1e6) }
