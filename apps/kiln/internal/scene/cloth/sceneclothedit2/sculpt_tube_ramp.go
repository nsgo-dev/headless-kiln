package sceneclothedit2

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// tubeParam is the fraction of prim i's tube length nearest (x, y, z), on the tube or, for a mirrored primitive, on whichever of it and its reflection is nearer.
func (f *SculptField) tubeParam(i int, x, y, z float64) float64 {
	p := &f.Prims[i]
	t, d := p.Tube.ParamAt(x, y, z)
	if p.MirrorAxis != "" {
		q := [3]float64{x, y, z}
		ax := scenesculpt.AxisIdx(p.MirrorAxis)
		q[ax] = -q[ax]
		if tm, dm := p.Tube.ParamAt(q[0], q[1], q[2]); dm < d {
			t = tm
		}
	}
	return t
}

// primColorAt is primitive i's own linear colour at (x, y, z): its colour, or its ramp's or trim's there.
func (f *SculptField) primColorAt(i int, x, y, z float64) [3]float64 {
	pc := f.Prims[i].Color
	if tb := f.Prims[i].Tube; tb != nil && tb.Colors != nil {
		pc = tb.Colors.At(f.tubeParam(i, x, y, z))
	}
	if tr := f.Prims[i].Trim; tr != nil {
		if s := float32(tr.Share(f.trimDepth(i, x, y, z))); s > 0 {
			pc = math3d.Vec4{X: pc.X + (tr.Color.X-pc.X)*s, Y: pc.Y + (tr.Color.Y-pc.Y)*s, Z: pc.Z + (tr.Color.Z-pc.Z)*s, W: 1}
		}
	}
	return [3]float64{float64(pc.X), float64(pc.Y), float64(pc.Z)}
}

// blendColorAt is blendColor at (x, y, z) in sculpt space, where a tube with a colour ramp gives the ramp's colour at the nearest point of its length.
func (f *SculptField) BlendColorAt(w []float64, x, y, z float64) [3]float64 {
	var c [3]float64
	for i, wi := range w {
		if wi == 0 {
			continue
		}
		pc := f.primColorAt(i, x, y, z)
		c[0] += wi * pc[0]
		c[1] += wi * pc[1]
		c[2] += wi * pc[2]
	}
	return c
}
