package sceneinspect

import (
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestCrossingSkipsNothing holds crossing, which leaves out runs of triangles by their boxes, to looking at every triangle.
func TestCrossingSkipsNothing(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	at := func(wide float32) math3d.Vec3 {
		return math3d.Vec3{X: wide * (rnd.Float32() - .5), Y: wide * (rnd.Float32() - .5), Z: wide * (rnd.Float32() - .5)}
	}
	add := func(s *solid, a, b, c math3d.Vec3) {
		s.tris = append(s.tris, surfaceTri{p: [3]math3d.Vec3{a, b, c}, n: b.Sub(a).Cross(c.Sub(a)).Norm(), min: a.Min(b).Min(c), max: a.Max(b).Max(c)})
	}
	crossed := 0
	for range 200 {
		s, o := &solid{}, &solid{}
		// A strip that wanders, so that runs of it are near one another.
		p := at(1)
		for range 20 * runLen {
			q := p.Add(at(.2))
			add(s, p, q, q.Add(at(.1)))
			p = q
		}
		a := at(1)
		add(o, a, a.Add(at(4)), a.Add(at(4)))
		n := o.tris[0].n
		f := &flatFace{n: n, d: n.Dot(a), min: o.tris[0].min, max: o.tris[0].max, tris: []int32{0}}
		shift := at(.3)
		// The box of everything at once leaves nothing out.
		all := math3d.AABBEmpty()
		for i := range s.tris {
			all = all.ExpandPoint(s.tris[i].min).ExpandPoint(s.tris[i].max)
		}
		every := &solid{tris: s.tris, boxes: make([]run, len(s.runs()))}
		big := math3d.Vec3{X: 1e3, Y: 1e3, Z: 1e3}
		for i := range every.boxes {
			every.boxes[i] = run{Min: all.Min.Sub(big), Max: all.Max.Add(big)}
		}
		share, behind, front := s.crossing(o, f, shift)
		wantShare, wantBehind, wantFront := every.crossing(o, f, shift)
		if share != wantShare || behind != wantBehind || front != wantFront {
			t.Fatalf("crossing = %v, %v, %v, want %v, %v, %v", share, behind, front, wantShare, wantBehind, wantFront)
		}
		if share > 0 {
			crossed++
		}
	}
	if crossed < 20 {
		t.Errorf("only %d of 200 strips crossed their face", crossed)
	}
}
