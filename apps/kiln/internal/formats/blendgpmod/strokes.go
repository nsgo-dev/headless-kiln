package blendgpmod

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// lengthCurvature is the Length modifier's Use Curvature flag; lengthAbsolute its absolute mode.
const (
	lengthCurvature = 1 << 4
	lengthAbsolute  = 1
)

// length is the Length modifier on open strokes: each end grows or shrinks by its factor of the stroke's length, or by that many units in absolute mode. Growing moves the end point straight on along its segment. Shrinking cuts the stroke there, its values interpolated at the cut; without Use Curvature, when the cut falls on the end's own segment, Blender moves the end point towards its neighbour by the square of the part of the segment it keeps, and so does this. A stroke shrunk away entirely is removed. Blender grows a stroke along its curvature with points of its own, which is noted and drawn straight; cyclic strokes, which Blender opens, are noted and left as they are, and the random lengths are left out.
func length(e *Eval, md blend.Modifier) error {
	v := md.Value
	flag := v.Int("flag")
	if flag&^lengthCurvature != 0 {
		e.Note("the Length modifier %s changes every stroke by its factors: its random lengths and inverted curvature are left out", md.Name)
	}
	keep := e.Drawing.Strokes[:0:0]
	in := map[int]bool{}
	for _, i := range e.Strokes(md) {
		in[i] = true
	}
	for i := range e.Drawing.Strokes {
		s := &e.Drawing.Strokes[i]
		if !in[i] || len(s.Positions) < 2 {
			keep = append(keep, *s)
			continue
		}
		ps := points(s)
		total := 0.0
		for k := 1; k < len(ps); k++ {
			total += dist(ps[k-1], ps[k])
		}
		start, end := v.Float("start_fac")*total, v.Float("end_fac")*total
		if v.Int("mode") == lengthAbsolute {
			start, end = v.Float("start_fac"), v.Float("end_fac")
		}
		if s.Cyclic {
			e.Note("the Length modifier %s leaves cyclic strokes as they are; Blender opens them", md.Name)
			keep = append(keep, *s)
			continue
		}
		if (start > 0 || end > 0) && flag&lengthCurvature != 0 {
			e.Note("the Length modifier %s grows strokes straight on from their ends; Blender bends them along their curvature", md.Name)
		}
		if -min(start, 0)-min(end, 0) >= total {
			continue
		}
		square := flag&lengthCurvature == 0
		if start < 0 {
			ps = trim(ps, -start, square)
		}
		if end < 0 {
			reverse(ps)
			ps = trim(ps, -end, square)
			reverse(ps)
		}
		if start > 0 {
			ps[0] = grow(ps[0], ps[1], start)
		}
		if end > 0 {
			n := len(ps)
			ps[n-1] = grow(ps[n-1], ps[n-2], end)
		}
		setPoints(s, ps)
		keep = append(keep, *s)
	}
	e.Drawing.Strokes = keep
	return nil
}

// trim cuts d off the start of the points' path, the cut on the first segment by the square of the part kept when square is set.
func trim(ps []point, d float64, square bool) []point {
	acc := 0.0
	for k := 0; k < len(ps)-1; k++ {
		l := dist(ps[k], ps[k+1])
		if acc+l <= d && k < len(ps)-2 {
			acc += l
			continue
		}
		t := 0.0
		if l > 0 {
			t = min((d-acc)/l, 1)
		}
		cut := lerp(ps[k], ps[k+1], t)
		if k == 0 && square {
			r := (1 - t) * (1 - t)
			for c := range 3 {
				cut.pos[c] = ps[1].pos[c] + (ps[0].pos[c]-ps[1].pos[c])*r
			}
		}
		return append([]point{cut}, ps[k+1:]...)
	}
	return ps
}

// grow moves end point p a distance d further from its neighbour q.
func grow(p, q point, d float64) point {
	l := dist(p, q)
	if l == 0 {
		return p
	}
	for c := range 3 {
		p.pos[c] += (p.pos[c] - q.pos[c]) / l * d
	}
	return p
}

func reverse(ps []point) {
	for i, j := 0, len(ps)-1; i < j; i, j = i+1, j-1 {
		ps[i], ps[j] = ps[j], ps[i]
	}
}
