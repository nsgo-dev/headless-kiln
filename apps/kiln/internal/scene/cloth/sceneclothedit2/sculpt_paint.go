package sceneclothedit2

import (
	"context"
	"math"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PaintCoverage counts, for every paint primitive, the vertices of positions (in the mesh's space, which inv maps back to sculpt space) where its own share, PaintShare over its colorBlend, is above 0. It skips the paints that reach nowhere near a brick of vertices, and of a tube the sub-segments that cannot be nearest there, which leaves the counts what evaluating every paint at every vertex gives.
func (f *SculptField) PaintCoverage(ctx context.Context, positions []math3d.Vec3, inv math3d.Mat4) ([]scenesculpt.SculptPaintUse, error) {
	var paints []int
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" {
			paints = append(paints, i)
		}
	}
	if len(paints) == 0 {
		return nil, nil
	}
	side := scenesculpt.SculptBrick * f.InternalVoxel
	pts := make([][3]float64, len(positions))
	keys := make([][3]int64, len(positions))
	if err := scenesculpt.ParallelChunksCtx(ctx, len(positions), func(lo, hi int) {
		for vi := lo; vi < hi; vi++ {
			q := inv.TransformPoint(positions[vi])
			x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
			if f.deform != nil {
				x, y, z = f.deform.Inv(x, y, z)
			}
			pts[vi] = [3]float64{x, y, z}
			for a, v := range pts[vi] {
				keys[vi][a] = int64(math.Floor(v / side))
			}
		}
	}); err != nil {
		return nil, err
	}
	bricks := make(map[[3]int64][]int32)
	var order [][3]int64
	for vi, k := range keys {
		if _, ok := bricks[k]; !ok {
			order = append(order, k)
		}
		bricks[k] = append(bricks[k], int32(vi))
	}
	counts := make([]atomic.Int64, len(paints))
	if err := scenesculpt.ParallelCtx(ctx, len(order), func(bi int) {
		k := order[bi]
		var segs []int32
		for pi, i := range paints {
			cp := &f.Prims[i]
			segs = segs[:0]
			// The ball about the brick's centre that holds all of it: half its diagonal, and a little for rounding.
			lo, _ := f.primDistanceInterval(i, (float64(k[0])+0.5)*side, (float64(k[1])+0.5)*side, (float64(k[2])+0.5)*side, 0.87*side, &segs)
			if h := scenesculpt.SminTerm(cp.Cb) / 2; lo > h+scenesculpt.SculptMargin(h) {
				continue
			}
			of := segs
			if len(of) == 0 {
				of = nil
			}
			n := 0
			for _, vi := range bricks[k] {
				q := pts[vi]
				if scenesculpt.PaintShare(f.PrimDistanceOf(i, of, q[0], q[1], q[2]), cp.Cb) > 0 {
					n++
				}
			}
			counts[pi].Add(int64(n))
		}
	}); err != nil {
		return nil, err
	}
	out := make([]scenesculpt.SculptPaintUse, len(paints))
	for pi, i := range paints {
		out[pi] = scenesculpt.SculptPaintUse{Primitive: f.Srcs[i], Field: f.Label(f.Paths[i]), Vertices: int(counts[pi].Load()), Tag: f.Tag(f.Paths[i])}
	}
	return out, nil
}

// hasPaint reports whether any primitive is a paint (op: paint).
func (f *SculptField) HasPaint() bool {
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" {
			return true
		}
	}
	return false
}

// usedMaterials returns the indices of the materials painting primitives use, in material list order.
func (f *SculptField) UsedMaterials() []int {
	seen := make([]bool, len(f.Materials))
	for i := range f.Prims {
		if f.Prims[i].Paints {
			seen[f.Prims[i].Mat] = true
		}
	}
	var used []int
	for m, ok := range seen {
		if ok {
			used = append(used, m)
		}
	}
	return used
}

// uniformColor returns the colour every painting primitive shares, or false when they differ.
func (f *SculptField) UniformColor() (math3d.Vec4, bool) {
	var c math3d.Vec4
	first := true
	for i := range f.Prims {
		if !f.Prims[i].Paints {
			continue
		}
		if t := f.Prims[i].Tube; (t != nil && t.Colors != nil) || f.Prims[i].Trim != nil {
			return math3d.Vec4{}, false
		}
		if first {
			c, first = f.Prims[i].Color, false
			continue
		}
		if f.Prims[i].Color != c {
			return math3d.Vec4{}, false
		}
	}
	return c, true
}

// BaseMaterial is the material the sculpt's single extracted part starts with: the first material its primitives use, with their shared colour as the base colour, or white when the colours differ and PaintSculpt will add vertex colours for glTF to multiply it by.
func (f *SculptField) BaseMaterial() scenemodel.Material {
	mat := f.Materials[f.UsedMaterials()[0]].Mat
	if c, ok := f.UniformColor(); ok {
		mat.BaseColor = scenesculpt.WithAlpha(c, mat.BaseColor)
	} else {
		mat.BaseColor = scenesculpt.WithAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, mat.BaseColor)
	}
	return mat
}
