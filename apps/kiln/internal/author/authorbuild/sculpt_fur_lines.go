package authorbuild

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// faceRoom is how far beyond its eyes and its nose a face reaches, and lineWidth the widest a painted line on it may be, both as shares of the diagonal of the box round those.
	faceRoom  = 0.5
	lineWidth = 0.09
)

// faceLines are the thin lines and dots painted on the face of a furry figure, such as a mouth, brows and freckles, which hair would fray: is says of each primitive of a field whether it is one, and far how many metres of the written model each vertex of each part is from the nearest, nil without any.
type faceLines struct {
	is  []bool
	far [][]float64
}

// newFaceLines finds the lines of field on sc, its mesh in the space inv leads back from, scale metres of which make one of the sculpt's.
func newFaceLines(sc *sceneclothedit1.Scene, field *sceneclothedit2.SculptField, look *furLook, inv math3d.Mat4, scale float64) *faceLines {
	l := &faceLines{is: make([]bool, len(field.Prims))}
	var features, lines []int
	for i := range field.Prims {
		cp := &field.Prims[i]
		// A nose can be painted, but a stroke in its colour is a mouth.
		stroke := cp.Op == "paint" && (cp.Tube != nil || cp.Shape == "capsule")
		if f := look.feature[cp.Mat]; (f[1] || f[2]) && !stroke {
			features = append(features, i)
			continue
		}
		if f := field.Materials[cp.Mat].Fur; cp.Op == "paint" && (cp.Mat == 0 || f == nil || f.Named || f.Bare) && thinness(cp) > 0 {
			lines = append(lines, i)
		}
	}
	if len(features) == 0 || len(lines) == 0 {
		return l
	}
	parts := sc.Built.Drawables[0].Parts
	at := make([][][3]float64, len(parts))
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for pi := range parts {
		at[pi] = make([][3]float64, len(parts[pi].Mesh.Positions))
		for v, p := range parts[pi].Mesh.Positions {
			q := inv.TransformPoint(p)
			at[pi][v] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
		}
	}
	for _, i := range features {
		near := 0.1 * max(field.Prims[i].R1, field.Prims[i].Radii[0], 1e-4)
		for pi := range at {
			for _, q := range at[pi] {
				if d, _ := field.PrimDistance(i, q[0], q[1], q[2]); d < near {
					for k := range 3 {
						lo[k], hi[k] = min(lo[k], q[k]), max(hi[k], q[k])
					}
				}
			}
		}
	}
	across := math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	if !(across > 0) || math.IsInf(across, 0) {
		return l
	}
	n := 0
	for _, i := range lines {
		if thinness(&field.Prims[i]) <= lineWidth*across {
			l.is[i] = true
			lines[n] = i
			n++
		}
	}
	if lines = lines[:n]; n == 0 {
		return l
	}
	l.far = make([][]float64, len(parts))
	for pi := range at {
		l.far[pi] = make([]float64, len(at[pi]))
		for v, q := range at[pi] {
			far := math.Inf(1)
			inside := true
			for k := range 3 {
				inside = inside && q[k] > lo[k]-faceRoom*across && q[k] < hi[k]+faceRoom*across
			}
			if inside {
				for _, i := range lines {
					d, _ := field.PrimDistance(i, q[0], q[1], q[2])
					far = min(far, d)
				}
			}
			l.far[pi][v] = far * scale
		}
	}
	return l
}

// near is how near vertex v of part pi is to a line, as furcoat.Cover says it, in fur of a length.
func (l *faceLines) near(pi, v int, length float64) float64 {
	if l.far == nil {
		return 0
	}
	return min(max(1-l.far[pi][v]/length, 0), 2)
}

// thinness is how wide the stroke or dot a paint draws is, or 0 for a shape that draws an area.
func thinness(cp *scenesculpt.CompiledPrim) float64 {
	switch {
	case cp.Tube != nil:
		wide := 0.0
		for i := range cp.Tube.Segs {
			wide = max(wide, cp.Tube.Segs[i].Wa, cp.Tube.Segs[i].Wb)
		}
		return 2 * (cp.Tube.Rmax + wide)
	case cp.Shape == "capsule":
		return 2 * max(cp.R1, cp.R2)
	case cp.Shape == "sphere":
		return 2 * cp.R1
	case cp.Shape == "ellipsoid":
		// Seen from where it is flattest, an ellipse is as wide as its middle radius says.
		r := cp.Radii
		return 2 * (r[0] + r[1] + r[2] - min(r[0], r[1], r[2]) - max(r[0], r[1], r[2]))
	}
	return 0
}
