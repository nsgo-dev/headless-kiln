// Package sdfnsgo hands kiln sdfbake's signed distance volumes to NSGo Game: a particles3d emitter whose sdf collider holds the volume, written with NSGo Game's own encoder and read back by its strict parser (kiln sdfbake -format nsgo).
package sdfnsgo

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo/core"
)

// Volume is a kiln signed distance volume: Dims voxels over the box Min-Max, voxel (i, j, k) centred at Min + (i+0.5, j+0.5, k+0.5)·(Max-Min)/Dims, Distances in metres with X varying fastest, then Y, then Z, negative inside; MeshMin and MeshMax bound the baked mesh.
type Volume struct {
	Dims             [3]int
	Min, Max         [3]float64
	MeshMin, MeshMax [3]float64
	Distances        []float32
}

// Grid is v as NSGo Game's SDFGrid3D. NSGo Game samples nodes, with node 0 at Min and node Size-1 at Max (features3d.go:316-318 in v0.7.0), while kiln samples voxel centres, so the grid's box runs from the first voxel centre to the last, half a voxel inside v's box; every node then holds its voxel's distance unchanged. Both store X fastest, then Y, then Z.
func Grid(v *Volume) *particles.SDFGrid3D {
	n := v.Dims
	return &particles.SDFGrid3D{
		Min:   math3d.Vec3{X: float32(v.centre(0, 0)), Y: float32(v.centre(1, 0)), Z: float32(v.centre(2, 0))},
		Max:   math3d.Vec3{X: float32(v.centre(0, n[0]-1)), Y: float32(v.centre(1, n[1]-1)), Z: float32(v.centre(2, n[2]-1))},
		SizeX: v.Dims[0], SizeY: v.Dims[1], SizeZ: v.Dims[2],
		Distances: append([]float32(nil), v.Distances...),
	}
}

func (v *Volume) centre(axis, i int) float64 {
	return v.Min[axis] + (float64(i)+0.5)*(v.Max[axis]-v.Min[axis])/float64(v.Dims[axis])
}

// Emitter is a small default emitter that shows the collider: particles drop at rest from a sheet a quarter of the mesh's longest side above it, fall under gravity and bounce off and slide along the mesh. Its sdf collider is the part to keep; copy it into another emitter's colliders.
//
// NSGo Game's grid collider reads the grid in world space and ignores the collider's position and rotation (features3d.go:798-825), so the mesh must stay where it was baked (https://github.com/nsgo-dev/nsgo-game/issues/4235).
func Emitter(v *Volume) (particles.Emitter3DConfig, error) {
	if v.Dims[0] < 2 || v.Dims[1] < 2 || v.Dims[2] < 2 {
		return particles.Emitter3DConfig{}, fmt.Errorf("sdfnsgo: NSGo Game needs at least 2 voxels a side, got %dx%dx%d", v.Dims[0], v.Dims[1], v.Dims[2])
	}
	if len(v.Distances) != v.Dims[0]*v.Dims[1]*v.Dims[2] {
		return particles.Emitter3DConfig{}, fmt.Errorf("sdfnsgo: %d distances for %dx%dx%d voxels", len(v.Distances), v.Dims[0], v.Dims[1], v.Dims[2])
	}
	g := Grid(v)
	voxel := (v.Max[1] - v.Min[1]) / float64(v.Dims[1])
	longest := max(v.MeshMax[0]-v.MeshMin[0], v.MeshMax[1]-v.MeshMin[1], v.MeshMax[2]-v.MeshMin[2])
	// The sheet spans the mesh on X and Z; with Direction +Y a box shape's width, height and depth run along X, Y and Z (emitterBasis, emitter3d.go:3052).
	pos := math3d.Vec3{X: float32((v.MeshMin[0] + v.MeshMax[0]) / 2), Y: float32(v.MeshMax[1] + longest/4), Z: float32((v.MeshMin[2] + v.MeshMax[2]) / 2)}
	return particles.Emitter3DConfig{
		Simulation:      "cpu",
		Position:        pos,
		Direction:       math3d.Vec3Up(),
		Shape:           particles.Box(float32(v.MeshMax[0]-v.MeshMin[0]), 0, float32(v.MeshMax[2]-v.MeshMin[2])),
		Rate:            64,
		MaxParticles:    512,
		LifetimeMin:     3 * time.Second,
		LifetimeMax:     4 * time.Second,
		Gravity:         math3d.Vec3{Y: -9.81},
		SizeMin:         float32(longest / 60),
		SizeMax:         float32(longest / 40),
		Color:           core.Color(0xf2c46dff),
		CollisionRadius: float32(voxel / 4),
		Colliders:       []particles.Collider3D{particles.SDFGridCollider3D(g, 0.3, 0.4)},
		Seed:            1,
	}, nil
}

// Encode writes cfg with NSGo Game's particles3d YAML encoder and parses the bytes back with its strict decoder, failing unless every collider's grid survives bit for bit.
func Encode(cfg particles.Emitter3DConfig) ([]byte, error) {
	data, err := particles.MarshalConfig3DYAML(cfg)
	if err != nil {
		return nil, fmt.Errorf("sdfnsgo: %w", err)
	}
	back, err := particles.UnmarshalConfig3DYAML(data)
	if err != nil {
		return nil, fmt.Errorf("sdfnsgo: NSGo Game rejects its own particles3d file: %w", err)
	}
	if len(back.Colliders) != len(cfg.Colliders) {
		return nil, fmt.Errorf("sdfnsgo: the particles3d file reads back %d colliders, want %d", len(back.Colliders), len(cfg.Colliders))
	}
	for i, c := range cfg.Colliders {
		if err := sameGrid(c.SDF, back.Colliders[i].SDF); err != nil {
			return nil, fmt.Errorf("sdfnsgo: collider %d: %w", i, err)
		}
	}
	return data, nil
}

func sameGrid(want, got *particles.SDFGrid3D) error {
	if (want == nil) != (got == nil) {
		return fmt.Errorf("the distance grid did not read back")
	}
	if want == nil {
		return nil
	}
	if got.Min != want.Min || got.Max != want.Max || got.SizeX != want.SizeX || got.SizeY != want.SizeY || got.SizeZ != want.SizeZ || len(got.Distances) != len(want.Distances) {
		return fmt.Errorf("the distance grid reads back as %dx%dx%d over %v-%v, want %dx%dx%d over %v-%v", got.SizeX, got.SizeY, got.SizeZ, got.Min, got.Max, want.SizeX, want.SizeY, want.SizeZ, want.Min, want.Max)
	}
	for i, d := range want.Distances {
		if got.Distances[i] != d {
			return fmt.Errorf("distance %d reads back as %v, want %v", i, got.Distances[i], d)
		}
	}
	return nil
}
