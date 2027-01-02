package sceneclothedit2

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// trimDepth is how far (x, y, z) lies in from the edge prim i's trim runs along, on the primitive or, mirrored, on whichever of it and its reflection is nearer.
func (f *SculptField) trimDepth(i int, x, y, z float64) float64 {
	cp := &f.Prims[i]
	depth, d := cp.EdgeDepth(x, y, z)
	if cp.MirrorAxis != "" {
		q := [3]float64{x, y, z}
		ax := scenesculpt.AxisIdx(cp.MirrorAxis)
		q[ax] = -q[ax]
		if dm, ddm := cp.EdgeDepth(q[0], q[1], q[2]); ddm < d {
			depth = dm
		}
	}
	return depth
}

// fineTexels is how many texels a map needs across a thread for its round to show.
const fineTexels = 2.5

// hasFine reports whether primitive i has relief only the maps carry: a beard's strands, a stitched edge, a raised ornament or the shafts and barbs of feathers.
func (f *SculptField) hasFine(i int) bool {
	cp := &f.Prims[i]
	if in := cp.Inlay(); in != nil {
		return in.Raised()
	}
	return cp.Shape == "beard" || cp.Lay != nil && cp.OwnMesh() && cp.Shape != "eye" || cp.Trim != nil && cp.Trim.Stitch != nil
}

// fineDensity is the texels per metre the stitches ask of the maps.
func (f *SculptField) fineDensity() float64 {
	need := 0.0
	for i := range f.Prims {
		if tr := f.Prims[i].Trim; tr != nil && tr.Stitch != nil {
			need = max(need, fineTexels/tr.Stitch.Width)
		}
		if in := f.Prims[i].Inlay(); in != nil && in.Raised() {
			need = max(need, fineTexels/in.Stroke())
		}
		if pl, ok := f.Prims[i].Lay.(*sceneplume.Plumage); ok {
			need = max(need, shaftTexels/pl.Detail())
		}
	}
	return need
}

// shaftTexels is how many texels auto wants across the shaft of a feather.
const shaftTexels = 1.5

// fineAt is the relief of primitive i at p, on the surface with unit normal n: its share of thread or hair, how much it darkens there, and the slope to take from the normal.
func (f *SculptField) fineAt(i int, p, n [3]float64, texel float64) (scenelay.Fine, [3]float64) {
	cp := &f.Prims[i]
	flip := f.reflected(i, p)
	if flip >= 0 {
		p[flip], n[flip] = -p[flip], -n[flip]
	}
	at := func(p [3]float64) scenelay.Fine {
		if cp.Trim != nil && cp.Trim.Stitch != nil {
			s, _ := cp.Seam(p[0], p[1], p[2])
			return cp.Trim.Stitch.At(s)
		}
		return cp.Lay.Fine(p, texel)
	}
	c := at(p)
	var slope [3]float64
	if c == (scenelay.Fine{}) {
		return c, slope
	}
	step := max(.5*texel, 1e-5)
	u := scenesculpt.Unit3(scenecore3.Cross3(n, [3]float64{1, 0, 0}))
	if math.Abs(n[0]) > .8 {
		u = scenesculpt.Unit3(scenecore3.Cross3(n, [3]float64{0, 1, 0}))
	}
	for _, t := range [][3]float64{u, scenecore3.Cross3(n, u)} {
		d := scenesculpt.Scale3(t, step)
		rise := (at(scenecore3.Vec3Add(p, d)).Height - at(scenecore3.Sub3(p, d)).Height) / (2 * step)
		slope = scenecore3.Vec3Add(slope, scenesculpt.Scale3(t, max(-2, min(2, rise))))
	}
	if flip >= 0 {
		slope[flip] = -slope[flip]
	}
	return c, slope
}
