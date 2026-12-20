package cuekit

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// burstInterval is the spacing of the repeated bursts that carry a one-shot emitter's rate.
const burstInterval = 50 * time.Millisecond

// emitterOptions are how a kiln emitter becomes a 2D NSGo Game emitter. once makes a one-shot emitter: NSGo Game's cuefx runner turns off a one-shot's rate and stops it after its last burst, so the initial burst and emit of the rate become bursts.
type emitterOptions struct {
	unitsPerMetre, spriteSize float64
	once                      bool
	emit                      time.Duration
}

// emitter2D converts a kiln emitter definition, which simulates in 3D metres with Y up, into NSGo Game's 2D emitter configuration in world units with Y down, seen from the front: X and Y keep their meaning and Z is dropped. It returns the notes on what the 2D emitter approximates or leaves out.
func emitter2D(def scenevfx.EmitterDefinition, o emitterOptions) (particles.Config, []string) {
	var notes []string
	note := func(format string, a ...any) { notes = append(notes, fmt.Sprintf(format, a...)) }
	u := o.unitsPerMetre
	f := func(v float64) float32 { return float32(v) }
	mean := func(r [2]float64) float64 { return 0.5 * (r[0] + r[1]) }
	s := def.Shape

	cfg := particles.Config{
		X:            f(s.Offset[0] * u),
		Y:            f(-s.Offset[1] * u),
		Space:        particles.SpaceWorld,
		MaxParticles: def.Emission.MaxParticles,
		LifetimeMin:  seconds(def.Lifetime[0]),
		LifetimeMax:  seconds(def.Lifetime[1]),
		SpeedMin:     f(def.InitialSpeed[0] * u),
		SpeedMax:     f(def.InitialSpeed[1] * u),
		GravityX:     f(def.Physics.Gravity[0] * u),
		GravityY:     f(-def.Physics.Gravity[1] * u),
		Seed:         uint64(def.Seed),
	}
	// The emission direction seen from the front, clockwise from +X on a Y-down screen; a direction straight into the screen emits up.
	dx, dy := s.Direction[0], -s.Direction[1]
	if math.Hypot(dx, dy) < 1e-6 {
		dx, dy = 0, -1
		note("the emission direction points into the screen, so the 2D emitter emits up")
	}
	angle := math.Atan2(dy, dx)
	spread := math.Min(180, def.SpreadDeg) * math.Pi / 180
	cfg.AngleMin, cfg.AngleMax = f(angle-spread), f(angle+spread)

	switch s.Type {
	case scenevfx.EmitterShapeRing:
		cfg.Shape = particles.Ring(f(s.Radius * u))
	case scenevfx.EmitterShapeSphere, scenevfx.EmitterShapeCone:
		cfg.Shape = particles.Circle(f(s.Radius * u))
	case scenevfx.EmitterShapeBox:
		cfg.Shape = particles.Rect(f(2*s.Extents[0]*u), f(2*s.Extents[1]*u))
	default:
		cfg.Shape = particles.Point()
	}
	// Kiln's drag takes a share of the speed each second; NSGo Game's damping takes a fixed amount, matched at the mean initial speed.
	if d := def.Physics.Drag; d > 0 {
		v := f(d * mean(def.InitialSpeed) * u)
		cfg.DampingMin, cfg.DampingMax = v, v
		note("drag of %s a second becomes damping of %s world units/s² at the mean speed", fnum(d), fnum(float64(v)))
	}
	if def.Physics.Turbulence > 0 {
		note("NSGo Game's 2D emitter has no turbulence; the particles fly straighter than Kiln's")
	}
	if sw := def.Physics.Swirl; sw != 0 {
		v := f(sw * u)
		cfg.TangentialAccelMin, cfg.TangentialAccelMax = v, v
		note("the swirl becomes a tangential acceleration about the emitter's position")
	}
	if def.Alignment == scenevfx.EmitterAlignVelocity || def.Stretch > 1 {
		note("NSGo Game's 2D particles draw unstretched frames; the %s-long streaks are not carried", fnum(def.Stretch))
	}
	if def.BlendMode == scenevfx.EmitterBlendAdditive {
		note("the additive blend is the game's: NSGo Game's 2D particles draw with the sprite batch's blend")
	}
	cfg.InitialRotationMax = f(2 * math.Pi)

	// A particle's Size scales its frame, so the curve carries the mean initial size in frames of spriteSize world units.
	size := mean(def.InitialSize) * u / o.spriteSize
	for _, st := range def.SizeOverLife {
		cfg.SizeCurve = append(cfg.SizeCurve, particles.FloatStop{T: f(st.T), Value: f(round4(st.Scale * size))})
	}
	if len(cfg.SizeCurve) == 0 {
		cfg.SizeCurve = particles.FloatCurve{{T: 0, Value: f(round4(size))}}
	}
	for _, st := range def.ColorOverLife {
		cfg.ColorCurve = append(cfg.ColorCurve, particles.ColorStop{T: f(st.T), Color: rgba8(st.RGBA)})
	}

	rate := def.Emission.Rate
	if o.once {
		if b := def.Emission.Burst; b > 0 {
			cfg.Bursts = append(cfg.Bursts, particles.Burst{Count: min(b, max(1, cfg.MaxParticles))})
		}
		if rate > 0 && o.emit > 0 {
			count := max(1, int(math.Round(rate*burstInterval.Seconds())))
			cycles := max(1, int(math.Round(o.emit.Seconds()/burstInterval.Seconds())))
			cfg.Bursts = append(cfg.Bursts, particles.Burst{Count: count, Cycles: cycles, Interval: burstInterval})
		}
	} else {
		cfg.Rate = f(rate)
		if b := def.Emission.Burst; b > 0 {
			cfg.Bursts = append(cfg.Bursts, particles.Burst{Count: min(b, max(1, cfg.MaxParticles))})
		}
	}
	return cfg, notes
}

func seconds(s float64) time.Duration { return time.Duration(math.Round(s * float64(time.Second))) }

// rgba8 packs sRGB [0, 1] RGBA into core.Color's 0xRRGGBBAA.
func rgba8(c [4]float64) core.Color {
	b := func(v float64) uint32 { return uint32(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return core.Color(b(c[0])<<24 | b(c[1])<<16 | b(c[2])<<8 | b(c[3]))
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

func fnum(v float64) string { return fmt.Sprintf("%g", math.Round(v*1e4)/1e4) }
