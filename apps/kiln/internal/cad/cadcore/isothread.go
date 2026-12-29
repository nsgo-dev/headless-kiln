package cadcore

import (
	"fmt"
	"math"
	"slices"
)

// isoCoarsePitch is the ISO 261 coarse pitch, in millimetres, of each common metric size.
var isoCoarsePitch = map[float64]float64{
	1: 0.25, 1.2: 0.25, 1.4: 0.3, 1.6: 0.35, 2: 0.4, 2.5: 0.45, 3: 0.5, 3.5: 0.6, 4: 0.7, 5: 0.8, 6: 1, 7: 1, 8: 1.25, 10: 1.5, 12: 1.75,
	14: 2, 16: 2, 18: 2.5, 20: 2.5, 22: 2.5, 24: 3, 27: 3, 30: 3.5, 33: 3.5, 36: 4, 39: 4, 42: 4.5, 45: 4.5, 48: 5, 52: 5, 56: 5.5, 60: 5.5, 64: 6,
}

// ISOCoarsePitch returns the coarse pitch in millimetres of a metric thread of nominal diameter mm, and whether ISO 261 lists one.
func ISOCoarsePitch(mm float64) (float64, bool) {
	p, ok := isoCoarsePitch[math.Round(mm*10)/10]
	return p, ok
}

// ISOThreadOptions describes a metric thread with the ISO 68-1 basic profile.
type ISOThreadOptions struct {
	Diameter float64 // nominal (major) diameter
	Pitch    float64
	Length   float64
	// Internal makes the tool that cuts a tapped hole: the same profile reaching half a pitch past each end, countersunk when Chamfer is set, for subtracting from a part Length thick.
	Internal bool
	LeftHand bool
	// Chamfer bevels an external thread's ends at 45 degrees down to the minor diameter, or countersinks an internal one's out to past the major diameter.
	Chamfer bool
	Segs    int // columns per turn
	// Metres is how many metres one of the thread's units is, by which the cut to length leaves no triangle that loses its area once exported (exportGrid). 0 clears triangles under a fortieth of the pitch.
	Metres float64
}

// ISOThread builds a metric thread along Y, centred on the origin. Its surface follows the basic profile exactly: one row of vertices at each corner of the profile, every row a helix, so flanks are flat and crests and roots keep their ISO widths (P/8 and P/4). A helical sheet longer than the thread is closed at its ends and cut to length by an intersect, so the result is a watertight solid ready for booleans.
func ISOThread(o ISOThreadOptions) (*PolyMesh, error) {
	if !(o.Diameter > 0) || !(o.Pitch > 0) || !(o.Length > 0) {
		return nil, fmt.Errorf("thread size, pitch and length must be positive, got %g, %g and %g", o.Diameter, o.Pitch, o.Length)
	}
	p := o.Pitch
	h := math.Sqrt(3) / 2 * p
	rMaj := o.Diameter / 2
	rMin := rMaj - 5*h/8
	if rMin <= 0.1*rMaj {
		return nil, fmt.Errorf("thread pitch %g is too coarse for size %g: its minor diameter would be %g", p, o.Diameter, 2*rMin)
	}
	segs := o.Segs
	if segs < 8 || segs > 512 {
		return nil, fmt.Errorf("thread segments must be 8 to 512, got %d", segs)
	}
	ext := 0.0 // how far the solid reaches past each end of Length
	if o.Internal {
		ext = p / 2
	}
	half := o.Length/2 + ext

	// Rows at the four corners of the basic profile within one pitch: root flat, flank up, crest flat, flank down.
	rowU := [4]float64{0, p / 4, 9 * p / 16, 11 * p / 16}
	rowR := [4]float64{rMin, rMin, rMaj, rMaj}
	turns := int(math.Ceil((2*half+4*p)/p)) + 1
	rows := 4*turns + 1
	y0 := -half - 2*p
	m := NewPolyMesh()
	idx := make([][]int, segs)
	for i := range segs {
		th := 2 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(th), math.Sin(th)
		idx[i] = make([]int, rows)
		for k := range rows {
			r := rowR[k%4]
			y := y0 + float64(k/4)*p + rowU[k%4] + p*th/(2*math.Pi)
			idx[i][k] = m.AddVert(Vec3{r * c, y, -r * s})
		}
	}
	// Column segs-1 joins column 0 one pitch (four rows) higher.
	for i := range segs {
		for k := 0; k+1 < rows; k++ {
			ni, nk := i+1, k
			if i == segs-1 {
				ni, nk = 0, k+4
				if nk+1 >= rows {
					break
				}
			}
			m.AddFace([]int{idx[i][k], idx[i][k+1], idx[ni][nk+1], idx[ni][nk]}, "thread", false)
		}
	}
	// Close each end with a fan from a point on the axis beyond it.
	var bottom, top []int
	for i := range segs {
		bottom = append(bottom, idx[i][0])
	}
	for k := 4; k >= 1; k-- {
		bottom = append(bottom, idx[0][k])
	}
	for i := range segs {
		top = append(top, idx[i][rows-1])
	}
	for k := rows - 2; k >= rows-5; k-- {
		top = append(top, idx[segs-1][k])
	}
	cb := m.AddVert(Vec3{0, y0 - p, 0})
	ct := m.AddVert(Vec3{0, y0 + float64(rows/4)*p + 2*p, 0})
	for j := range bottom {
		m.AddFace([]int{cb, bottom[j], bottom[(j+1)%len(bottom)]}, "cap", false)
	}
	for j := range top {
		m.AddFace([]int{ct, top[(j+1)%len(top)], top[j]}, "cap", false)
	}
	m.EnsureOutwardWinding()

	// The cutter keeps -half..half; its own facets sit between the thread's columns so no edge of one lies in a column plane of the other.
	// Chamfers end an eighth of a pitch inside the root, so no cutter edge lies on the root's helix.
	rBig, rIn := rMaj+p, rMin-p/8
	prof := [][2]float64{{0, -half}, {rBig, -half}, {rBig, half}, {0, half}}
	cham := rBig - rIn
	if o.Chamfer && !o.Internal {
		if o.Length < 2*cham {
			return nil, fmt.Errorf("thread length %g is too short for its chamfers, which need %g", o.Length, 2*cham)
		}
		prof = [][2]float64{{0, -half}, {rIn, -half}, {rBig, -half + cham}, {rBig, half - cham}, {rIn, half}, {0, half}}
	}
	cutter, err := revolveTurned(prof, segs)
	if err != nil {
		return nil, err
	}
	out, err := Boolean(m, cutter, BoolIntersect)
	if err != nil {
		return nil, fmt.Errorf("thread: cutting to length: %w", err)
	}
	if o.Chamfer && o.Internal {
		// A 45 degree countersink from a quarter pitch past the major diameter at each face down to inside the root, carried on to the tool's ends.
		rCS := rMaj + p/4
		for _, sgn := range []float64{-1, 1} {
			face := sgn * o.Length / 2
			in := face - sgn*(rCS-rIn)
			end := face + sgn*ext
			cs := [][2]float64{{0, in}, {rIn, in}, {rCS + ext, end}, {0, end}}
			if sgn < 0 {
				slices.Reverse(cs)
			}
			cone, err := revolveTurned(cs, segs)
			if err != nil {
				return nil, err
			}
			if out, err = Boolean(out, cone, BoolUnion); err != nil {
				return nil, fmt.Errorf("thread: countersink: %w", err)
			}
		}
	}
	// The cuts graze the helix's edges and leave triangles far thinner than the exported mesh can tell apart.
	if o.Metres > 0 {
		// A little over two cells is the shortest side of a triangle whose area a check of the exported mesh still sees. A thread too fine for that is left as it was cut when only then it exports closed.
		clean := out.withoutSlivers(min(2.2*exportGrid/o.Metres, p/20))
		if clean.exportsClosed(o.Metres) || !out.exportsClosed(o.Metres) {
			out = clean
		}
	} else {
		out = out.withoutSlivers(p / 40)
	}
	// The mirror comes last, so a left-hand thread is the exact image of the right-hand one.
	if o.LeftHand {
		out.Transform(Mat4Scale(Vec3{-1, 1, 1}))
	}
	return out, nil
}

// revolveTurned revolves an [r, y] profile, listed from the bottom pole up, with segs facets turned half a facet from +X.
func revolveTurned(prof [][2]float64, segs int) (*PolyMesh, error) {
	pts := make([]Vec2, len(prof))
	for i, q := range prof {
		pts[i] = Vec2{q[0], q[1]}
	}
	r, err := Revolve(pts, segs, 0)
	if err != nil {
		return nil, err
	}
	r.Transform(Mat4RotateY(math.Pi / float64(segs)))
	return r, nil
}
