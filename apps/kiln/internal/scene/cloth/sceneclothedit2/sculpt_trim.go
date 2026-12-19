package sceneclothedit2

import (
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
