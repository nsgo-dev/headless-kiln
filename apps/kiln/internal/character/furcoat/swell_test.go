package furcoat

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestShellsSwell checks that the shells of a coat rise and dip, each showing the strands at the height it has at a corner, that the corners of a seam rise alike, and that the shell which casts the coat's shadow is even.
func TestShellsSwell(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	st := grow(t, b, Options{Length: 0.05, Shells: 16})
	p := &d.Parts[2]
	n := len(p.Mesh.Positions) / st.Shells
	first, _, coat := Middle(p, len(p.Mesh.Indices)/3)
	if !coat {
		t.Fatal("the coat is none")
	}
	middle := first / st.SkinTriangles
	at := map[[4]float64]float32{}
	for k := range st.Shells {
		lo, hi := float32(1), float32(0)
		for v := k * n; v < (k+1)*n; v++ {
			h := p.Mesh.UV2s[v].Y
			lo, hi = min(lo, h), max(hi, h)
			if want := patternCutoff / (patternCutoff + (1-patternCutoff)*float64(h)); math.Abs(float64(p.VertexColors[v].W)-want) > 1e-5 {
				t.Fatalf("shell %d cuts the strands at %v where it stands at %v", k+1, p.VertexColors[v].W, h)
			}
			r := p.Mesh.Positions[v%n]
			root := [4]float64{float64(r.X), float64(r.Y), float64(r.Z), float64(k)}
			if was, ok := at[root]; ok && k != 0 && was != h {
				t.Fatalf("shell %d stands at %v and at %v at one seam", k+1, was, h)
			}
			at[root] = h
		}
		if k == middle != (lo == hi) {
			t.Errorf("shell %d, the one in the middle being %d, goes from %v to %v", k+1, middle+1, lo, hi)
		}
		if lo < 0 || hi > 1 || hi-lo > 2*swell/16+1e-5 {
			t.Errorf("shell %d goes from %v to %v", k+1, lo, hi)
		}
	}
}

// TestShellsAreFound checks that a coat is known for one by its layers, whatever its shells' heights and whichever corner its triangles start at, and that one whose layers are lost is none.
func TestShellsAreFound(t *testing.T) {
	b := pet(t)
	st := grow(t, b, Options{Length: 0.05, Shells: 12})
	p := &b.Drawables[0].Parts[2]
	idx := p.Mesh.Indices
	for i := 0; i < len(idx); i += 3 * (1 + i%5) {
		idx[i], idx[i+1], idx[i+2] = idx[i+1], idx[i+2], idx[i]
	}
	if got := Shells(p); got != st.Shells {
		t.Errorf("a coat of %d shells has %d", st.Shells, got)
	}
	n, ni := len(p.Mesh.Positions)/st.Shells, len(idx)/st.Shells
	one := *p
	one.Mesh = render3d.Mesh{Positions: p.Mesh.Positions[:n], Indices: idx[:ni]}
	one.VertexColors = p.VertexColors[:n]
	if got := Shells(&one); got != 1 {
		t.Errorf("a single shell counts as %d", got)
	}
	p.Mesh.Indices = idx[:len(idx)-3]
	if got := Shells(p); got != 0 {
		t.Errorf("a coat that lost a triangle still has %d shells", got)
	}
}

// TestFollowsARidge lays a diagonal across a ridge: it turns to run along it.
func TestFollowsARidge(t *testing.T) {
	// The ridge goes from 2 to 3; the slopes fall to 0 and 1.
	pos := [][3]float64{{-1, 0, 0}, {1, 0, 0}, {0, 1, -0.5}, {0, 1, 0.5}}
	out := [][3]float64{{-1, 0.2, 0}, {1, 0.2, 0}, {0, 1, 0}, {0, 1, 0}}
	idx := []uint32{0, 1, 2, 1, 0, 3}
	flipBends(pos, out, idx)
	along := 0
	for i := 0; i < len(idx); i += 3 {
		v := idx[i : i+3]
		has := func(c uint32) bool { return v[0] == c || v[1] == c || v[2] == c }
		if has(2) && has(3) {
			along++
		}
	}
	if along != 2 {
		t.Errorf("the edges are %v", idx)
	}
}

// TestCovers tells skin under an eye from skin beside the opening an eye lies in, whose wall faces away from it as the eye's outside does.
func TestCovers(t *testing.T) {
	up := [3]float64{0, 0, 1}
	over := [3][3]float64{{-1, -1, 0.1}, {1, -1, 0.1}, {0, 1, 0.1}}
	wall := [3][3]float64{{0.1, 1, 0}, {0.1, -1, 0}, {0.1, 0, -1}}
	if !covers(over, [3]float64{}, up) {
		t.Error("skin inside an eye is not covered")
	}
	if covers(wall, [3]float64{}, up) {
		t.Error("the wall of an opening covers the skin beside it")
	}
}
