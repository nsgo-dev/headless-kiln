package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SymmetrySnapOptions configures SnapBuiltSymmetry.
type SymmetrySnapOptions struct {
	Axis        MirrorAxis
	Side        MirrorSide
	PlaneOffset float64
	// Tolerance is how far, in metres, a target vertex's mirrored position may sit from a source vertex to snap onto it, and the half-width of the centre line.
	Tolerance float64
}

func (o *SymmetrySnapOptions) Normalize() error {
	axis, err := ParseMirrorAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("mirror snap: %w", err)
	}
	o.Axis = axis
	side, err := ParseMirrorSide(string(o.Side))
	if err != nil {
		return fmt.Errorf("mirror snap: %w", err)
	}
	o.Side = side
	if math.IsNaN(o.PlaneOffset) || math.IsInf(o.PlaneOffset, 0) {
		return fmt.Errorf("mirror snap: invalid plane-offset %v", o.PlaneOffset)
	}
	if math.IsNaN(o.Tolerance) || math.IsInf(o.Tolerance, 0) || o.Tolerance < 0 {
		return fmt.Errorf("mirror snap: tolerance must be >= 0, got %v", o.Tolerance)
	}
	return nil
}

// SymmetrySnapReport counts the vertices Snap to Symmetry moved.
type SymmetrySnapReport struct {
	Parts       int        `json:"parts"`
	Axis        MirrorAxis `json:"axis"`
	Side        MirrorSide `json:"side"`
	PlaneOffset float64    `json:"planeOffset"`
	Tolerance   float64    `json:"tolerance"`
	Vertices    int        `json:"vertices"`
	// Snapped counts target-side vertices moved onto the mirror of their source partner, Centered the vertices moved onto the plane.
	Snapped  int `json:"snapped"`
	Centered int `json:"centered"`
	// Unmatched counts target-side vertices with no source vertex within Tolerance of their mirrored position; they keep their positions.
	Unmatched int `json:"unmatched"`
	// MaxMove is the largest distance a vertex moved, in metres.
	MaxMove float64 `json:"maxMove"`
}

// SnapBuiltSymmetry is Blender's Snap to Symmetry on every visible part of b in its own space: each vertex on the target side moves onto the exact mirror of the nearest source-side vertex within opts.Tolerance, and vertices within opts.Tolerance of the plane move onto it. Topology and every other attribute are left as they are, so a near-symmetric mesh becomes exactly symmetric without reseaming.
func SnapBuiltSymmetry(b *scenemodel.Built, opts SymmetrySnapOptions) (SymmetrySnapReport, error) {
	if b == nil {
		return SymmetrySnapReport{}, errors.New("mirror snap: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return SymmetrySnapReport{}, err
	}
	rep := SymmetrySnapReport{Axis: opts.Axis, Side: opts.Side, PlaneOffset: opts.PlaneOffset, Tolerance: opts.Tolerance}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			// Parts drawing one glTF primitive share its slices; snap a copy so each part moves once.
			pos := slices.Clone(m.Positions)
			m.Positions = pos
			rep.Parts++
			snapPositionsSymmetry(pos, opts, &rep)
		}
	}
	return rep, nil
}

func snapPositionsSymmetry(pos []math3d.Vec3, opts SymmetrySnapOptions, rep *SymmetrySnapReport) {
	axisIdx := MirrorAxisIndex(opts.Axis)
	sideSign := 1.0
	if opts.Side == MirrorSideNegative {
		sideSign = -1.0
	}
	tol, off := opts.Tolerance, opts.PlaneOffset
	rep.Vertices += len(pos)

	var src [][3]float64
	var srcIdx []int
	for i, p := range pos {
		if sideSign*(Vec3Axis64(p, axisIdx)-off) > tol {
			src = append(src, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			srcIdx = append(srcIdx, i)
		}
	}
	tree := buildMirrorKDTree(src)
	tolSq := tol * tol

	// Targets read only source vertices, which never move, so the result does not depend on vertex order.
	for i, p := range pos {
		s := sideSign * (Vec3Axis64(p, axisIdx) - off)
		var np math3d.Vec3
		switch {
		case s > tol:
			continue
		case s >= -tol:
			np = SetVec3Axis(p, axisIdx, float32(off))
			if np == p {
				continue
			}
			rep.Centered++
		default:
			q := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			q[axisIdx] = 2*off - q[axisIdx]
			k, dSq := tree.Nearest(q)
			if k < 0 || dSq > tolSq {
				rep.Unmatched++
				continue
			}
			sp := pos[srcIdx[k]]
			np = SetVec3Axis(sp, axisIdx, float32(2*off-Vec3Axis64(sp, axisIdx)))
			if np == p {
				continue
			}
			rep.Snapped++
		}
		rep.MaxMove = max(rep.MaxMove, math.Sqrt(Vec3DistSq64(p, np)))
		pos[i] = np
	}
}
