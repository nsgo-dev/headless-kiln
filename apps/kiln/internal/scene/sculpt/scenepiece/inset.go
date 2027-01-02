package scenepiece

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Measure finds the middles of the pieces cut from an outline whose material mat tells, which Inset then places points by.
func (s *Set) Measure(mat func(int) bool) {
	if s == nil {
		return
	}
	for i, k := range s.of {
		if k >= 0 && mat(s.prims[i].Mat) {
			s.list[k].wide = s.prims[i].Inradius()
		}
	}
}

// Inset is where the point p of primitive i, a piece, lies within its outline: nothing where that was not measured.
func (s *Set) Inset(i int, p [3]float64) scenelook.Inset {
	pc, cp := &s.list[s.of[i]], &s.prims[i]
	if pc.wide <= 0 {
		return scenelook.Inset{}
	}
	flip := -1
	if a := pc.mirror; a >= 0 {
		r := p
		r[a] = -r[a]
		if scenesculpt.EvalPrim(cp, r[0], r[1], r[2]) < scenesculpt.EvalPrim(cp, p[0], p[1], p[2]) {
			p, flip = r, a
		}
	}
	at, _ := cp.Inset(p)
	h := 1e-3 * pc.wide
	in := scenelook.Inset{At: at / pc.wide, Wide: pc.wide}
	for a := range in.Toward {
		b := p
		b[a] += h
		on, _ := cp.Inset(b)
		in.Toward[a] = (on - at) / (h * pc.wide)
	}
	if flip >= 0 {
		in.Toward[flip] = -in.Toward[flip]
	}
	return in
}
