// Package vectorfieldnsgo hands kiln vectorfield's baked grids to NSGo Game: a particles3d emitter whose only force is a vectorField attractor holding the grid, written with NSGo Game's own encoder and read back by its strict parser (kiln vectorfield -format nsgo).
package vectorfieldnsgo

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/vectorfield"
)

// DefaultTightness is how fast, in 1/s, the emitter's particles take up the field's velocity unless the caller says otherwise.
const DefaultTightness = 4

// Field is g as NSGo Game's VectorField3D. NSGo Game samples nodes, with node 0 at Min and node Size-1 at Max (features3d.go:962-964 in v0.7.0), while kiln samples cell centres, so the field's box runs from the first cell centre to the last, half a cell inside g's bounds; every node then holds its cell's velocity unchanged and the two interpolate the same way between them. Both store X fastest, then Y, then Z.
func Field(g *vectorfield.Grid) *particles.VectorField3D {
	lo, hi := g.Centre(0, 0, 0), g.Centre(g.Dims[0]-1, g.Dims[1]-1, g.Dims[2]-1)
	f := &particles.VectorField3D{
		Min: vec3(lo), Max: vec3(hi),
		SizeX: g.Dims[0], SizeY: g.Dims[1], SizeZ: g.Dims[2],
		Vectors: make([]math3d.Vec3, len(g.Vel)),
	}
	for i, v := range g.Vel {
		f.Vectors[i] = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
	}
	return f
}

// Emitter is a small default emitter that shows g: particles spawn at rest throughout the field's box, live about as long as the fastest flow takes to cross it (1 to 10 s), and fade in and out as stretched billboards.
//
// NSGo Game's vector-field attractor adds its sample times Strength as an acceleration (features3d.go:1156), and it has no tightness that pulls a particle's velocity toward the field as Unreal's and VFX Graph's do. Strength and Drag both set to tightness stand in for it: with exponential drag k (emitter3d.go:1276-1277, 1582-1586) a particle's velocity relaxes toward the field's at rate k, so tightness is the inverse of that time constant, and at 60 steps a second it settles about tightness/120 slower than the field (3% at the default 4) (https://github.com/nsgo-dev/nsgo-game/issues/4235).
func Emitter(g *vectorfield.Grid, maxMag, tightness float64) (particles.Emitter3DConfig, error) {
	if g.Dims[0] < 2 || g.Dims[1] < 2 || g.Dims[2] < 2 {
		return particles.Emitter3DConfig{}, fmt.Errorf("vectorfieldnsgo: NSGo Game needs at least 2 cells a side, got %dx%dx%d", g.Dims[0], g.Dims[1], g.Dims[2])
	}
	if !(tightness > 0) || math.IsInf(tightness, 0) {
		return particles.Emitter3DConfig{}, fmt.Errorf("vectorfieldnsgo: tightness must be positive, got %v", tightness)
	}
	f := Field(g)
	centre := f.Min.Add(f.Max).Scale(0.5)
	size := f.Max.Sub(f.Min)
	longest := max(size.X, size.Y, size.Z)
	life := 10.0
	if maxMag > 0 {
		life = min(10, max(1, float64(longest)/maxMag))
	}
	// With Direction +Y the spawn box's width, height and depth run along X, Y and Z (emitterBasis, emitter3d.go:3052). The attractor's Size is the field's box, so moving or rotating the attractor carries the field with it: without a Size, NSGo Game samples the unrotated world position but still rotates the sample (features3d.go:1123-1150, where only the Size branch moves the sample point into the attractor's frame) (https://github.com/nsgo-dev/nsgo-game/issues/4235).
	return particles.Emitter3DConfig{
		Simulation:   "cpu",
		Position:     centre,
		Direction:    math3d.Vec3Up(),
		Shape:        particles.Box(size.X, size.Y, size.Z),
		Billboard:    particles.BillboardStretched,
		Blend:        particles.BlendAdditive,
		Rate:         64,
		MaxParticles: 1024,
		LifetimeMin:  time.Duration(life * 0.8 * float64(time.Second)).Round(time.Millisecond),
		LifetimeMax:  time.Duration(life * float64(time.Second)).Round(time.Millisecond),
		Drag:         float32(tightness),
		SizeMin:      longest / 80,
		SizeMax:      longest / 50,
		AlphaCurve:   particles.FloatCurve{{T: 0, Value: 0}, {T: 0.15, Value: 1}, {T: 0.8, Value: 1}, {T: 1, Value: 0}},
		Color:        core.Color(0x8fd3ffff),
		Attractors:   []particles.Attractor3D{particles.VectorFieldAttractor3D(centre, size, f, float32(tightness))},
		Seed:         1,
	}, nil
}

// Encode writes cfg with NSGo Game's particles3d YAML encoder and parses the bytes back with its strict decoder, failing unless the attractor's field survives bit for bit.
func Encode(cfg particles.Emitter3DConfig) ([]byte, error) {
	data, err := particles.MarshalConfig3DYAML(cfg)
	if err != nil {
		return nil, fmt.Errorf("vectorfieldnsgo: %w", err)
	}
	back, err := particles.UnmarshalConfig3DYAML(data)
	if err != nil {
		return nil, fmt.Errorf("vectorfieldnsgo: NSGo Game rejects its own particles3d file: %w", err)
	}
	if len(back.Attractors) != len(cfg.Attractors) {
		return nil, fmt.Errorf("vectorfieldnsgo: the particles3d file reads back %d attractors, want %d", len(back.Attractors), len(cfg.Attractors))
	}
	for i, a := range cfg.Attractors {
		if err := sameField(a.VectorField, back.Attractors[i].VectorField); err != nil {
			return nil, fmt.Errorf("vectorfieldnsgo: attractor %d: %w", i, err)
		}
	}
	return data, nil
}

func sameField(want, got *particles.VectorField3D) error {
	if (want == nil) != (got == nil) {
		return fmt.Errorf("the vector field did not read back")
	}
	if want == nil {
		return nil
	}
	if got.Min != want.Min || got.Max != want.Max || got.SizeX != want.SizeX || got.SizeY != want.SizeY || got.SizeZ != want.SizeZ || len(got.Vectors) != len(want.Vectors) {
		return fmt.Errorf("the vector field reads back as %dx%dx%d over %v-%v, want %dx%dx%d over %v-%v", got.SizeX, got.SizeY, got.SizeZ, got.Min, got.Max, want.SizeX, want.SizeY, want.SizeZ, want.Min, want.Max)
	}
	for i, v := range want.Vectors {
		if got.Vectors[i] != v {
			return fmt.Errorf("vector %d reads back as %v, want %v", i, got.Vectors[i], v)
		}
	}
	return nil
}

func vec3(v vectorfield.Vec) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}
