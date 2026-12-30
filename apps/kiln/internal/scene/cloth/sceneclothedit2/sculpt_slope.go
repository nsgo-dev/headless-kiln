package sceneclothedit2

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SlopeIn bounds how fast SdfOf(keep) changes per metre in the ball of radius r about (x, y, z), the ball Bound returned keep for, or is +Inf where a kept primitive, detail or seam has no proven bound. A union, subtraction or intersection, smooth or hard, changes no faster than the steeper of its operands, a detail adds its own slope to what it displaces, and a deform multiplies by how much its inverse stretches the ball. A sharpWith seam can step by up to a quarter of the blend radius a hard join is taken from, so it has none.
func (f *SculptField) SlopeIn(keep *scenesculpt.SculptKeep, x, y, z, r float64) float64 {
	scale := 1.0
	if f.deform != nil {
		qx, qy, qz, qr, ok := f.deform.InvBound(x, y, z, r)
		if !ok {
			return math.Inf(1)
		}
		scale = f.deform.Scale * qr / r
		x, y, z, r = qx, qy, qz, qr
	}
	detail := func(c *scenesculpt.CompiledDetail, x, y, z, r float64) float64 {
		if c == nil || f.noDetail {
			return 0
		}
		return c.SlopeIn(x, y, z, r, f.NormalLayers)
	}
	l := 0.0
	n := len(keep.Prims)
	for kn := 0; kn < n; {
		g, gscale := (*scenesculpt.CompiledGroup)(nil), 1.0
		px, py, pz, pr := x, y, z, r
		if gi := f.Prims[keep.Prims[kn]].Group; gi >= 0 {
			if g = &f.Groups[gi]; g.Deform != nil {
				var ok bool
				if px, py, pz, pr, ok = g.Deform.InvBound(x, y, z, r); !ok {
					return math.Inf(1)
				}
				gscale = g.Deform.Scale * pr / r
			}
		}
		// ol is the slope of the next operand of the sculpt's fold: one primitive, or a group's kept members with the group's detail.
		ol := 0.0
		for {
			cp := &f.Prims[keep.Prims[kn]]
			if len(cp.Pairs) > 0 {
				return math.Inf(1)
			}
			segs := keep.TubeSegs(kn)
			pl := cp.SlopeIn(segs, px, py, pz, pr) + detail(cp.Detail, px, py, pz, pr)
			if cp.MirrorAxis != "" {
				m := [3]float64{px, py, pz}
				ax := scenesculpt.AxisIdx(cp.MirrorAxis)
				m[ax] = -m[ax]
				pl = max(pl, cp.SlopeIn(segs, m[0], m[1], m[2], pr)+detail(cp.Detail, m[0], m[1], m[2], pr))
			}
			ol = max(ol, pl)
			kn++
			if g == nil || kn >= n || f.Prims[keep.Prims[kn]].Group != cp.Group {
				break
			}
		}
		if g != nil {
			ol = (ol + detail(g.Detail, px, py, pz, pr)) * gscale
		}
		l = max(l, ol)
	}
	l = (l + detail(f.Detail, x, y, z, r)) * scale
	if f.Clip != 0 {
		// The box a blend shell is cut to changes by at most 1 per metre.
		l = max(l, 1)
	}
	return l * (1 + 1e-6)
}
