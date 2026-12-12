package basebody

import (
	"math"
	"testing"
)

// testSpec is an anime head about 25 cm tall with the concept's large eyes, the size kiln's characters come in.
func testSpec() HeadSpec {
	rows := []Row{
		{1.300, 0.006, 0.075, 0.050, 2},
		{1.310, 0.030, 0.085, 0.000, 2.2},
		{1.330, 0.050, 0.093, -0.040, 2.4},
		{1.360, 0.068, 0.098, -0.070, 2.4},
		{1.390, 0.082, 0.100, -0.090, 2.4},
		{1.420, 0.088, 0.100, -0.105, 2.4},
		{1.460, 0.088, 0.094, -0.115, 2.2},
		{1.500, 0.080, 0.078, -0.110, 2},
		{1.530, 0.060, 0.050, -0.085, 2},
		{1.550, 0.025, 0.012, -0.045, 2},
		{1.553, 0.002, -0.012, -0.022, 2},
	}
	eye := func(inner, outer V2, up, down float64) EyeSpec {
		const n = 9
		var e EyeSpec
		for i := range n {
			t := float64(i) / (n - 1)
			x, y := lerp(inner[0], outer[0], t), lerp(inner[1], outer[1], t)
			s := math.Sin(math.Pi * t)
			e.Upper = append(e.Upper, V2{x, y + up*math.Pow(s, 0.7)})
			e.Lower = append(e.Lower, V2{x, y - down*s})
		}
		return e
	}
	return HeadSpec{
		Shape:          Shape{Rows: rows},
		Origin:         V3{0, 1.39, 0},
		FrontHalfAngle: 85 * math.Pi / 180,
		FrontLow:       -0.9,
		FrontHigh:      0.75,
		Eyes: [2]EyeSpec{
			eye(V2{-0.024, 1.381}, V2{-0.058, 1.378}, 0.016, 0.010),
			eye(V2{0.024, 1.381}, V2{0.058, 1.378}, 0.016, 0.010),
		},
		Mouth:      MouthSpec{Seam: []V2{{-0.013, 1.337}, {-0.006, 1.3355}, {0, 1.335}, {0.006, 1.3355}, {0.013, 1.337}}},
		Nose:       V2{0, 1.356},
		NoseHeight: 0.004,
	}
}

func TestNewHeadTopology(t *testing.T) {
	h, err := NewHead(testSpec())
	if err != nil {
		t.Fatal(err)
	}
	// Every edge of the face's front, away from the openings, is shared by two quads; the openings' margins by one.
	edges := map[[2]int]int{}
	for _, q := range h.Quads {
		for k := range 4 {
			a, b := q[k], q[(k+1)%4]
			if a == b {
				t.Fatalf("degenerate quad %v", q)
			}
			if a > b {
				a, b = b, a
			}
			edges[[2]int{a, b}]++
		}
	}
	margin := map[int]bool{}
	for _, l := range append(h.Eyes[:], h.Mouth) {
		for _, v := range l.Rings[0] {
			margin[v] = true
		}
	}
	for e, n := range edges {
		if n > 2 {
			t.Fatalf("edge %v shared by %d quads", e, n)
		}
		if n == 1 && h.Front[e[0]] && h.Front[e[1]] && !(margin[e[0]] && margin[e[1]]) {
			// A front-face edge on the cube's seam is the only other boundary.
			if h.ab[e[0]][0] > -0.999 && h.ab[e[0]][0] < 0.999 && h.ab[e[0]][1] > -0.999 && h.ab[e[0]][1] < 0.999 {
				t.Fatalf("open edge %v inside the face at %v", e, h.Pos[e[0]])
			}
		}
	}
	// The upper lids have three loops and the lower two that follow them, and the rings share a count.
	for k, l := range h.Eyes {
		if len(l.Rings) < 4 {
			t.Fatalf("eye %d has %d rings", k, len(l.Rings))
		}
		for _, r := range l.Rings {
			if len(r) != len(l.Rings[0]) {
				t.Fatalf("eye %d's rings differ in size", k)
			}
		}
	}
}

func TestNewHeadFollowsSpec(t *testing.T) {
	s := testSpec()
	h, err := NewHead(s)
	if err != nil {
		t.Fatal(err)
	}
	// The eye's margin points sit on the lids' lines seen from the front.
	for k, l := range h.Eyes {
		up, lo := polyline(s.Eyes[k].Upper), polyline(s.Eyes[k].Lower)
		for j, v := range l.Rings[0] {
			want := lo(l.U[j])
			if l.Upper[j] {
				want = up(l.U[j])
			}
			p := h.Pos[v]
			if d := math.Hypot(p[0]-want[0], p[1]-want[1]); d > 0.0003 {
				t.Fatalf("eye %d margin point %d is %.2f mm off its lid", k, j, d*1000)
			}
		}
		// The eyeball is behind the margin.
		c := h.EyeCenter[k]
		for _, v := range l.Rings[0] {
			if math.Sqrt(sq(h.Pos[v][0]-c[0])+sq(h.Pos[v][1]-c[1])+sq(h.Pos[v][2]-c[2])) < h.EyeRadius[k] {
				t.Fatalf("eye %d's margin is inside its eyeball", k)
			}
		}
	}
	// The jaw holds the lower lip and not the upper, nor the eyes.
	for j, v := range h.Mouth.Rings[0] {
		if j == h.Mouth.Corner[0] || j == h.Mouth.Corner[1] {
			continue
		}
		if h.Mouth.Upper[j] && h.Jaw[v] > 0.01 || !h.Mouth.Upper[j] && h.Jaw[v] < 0.99 {
			t.Fatalf("lip point %d (upper %v) has jaw weight %.2f", j, h.Mouth.Upper[j], h.Jaw[v])
		}
	}
	for _, v := range h.Eyes[0].Rings[0] {
		if h.Jaw[v] != 0 {
			t.Fatal("the jaw moves the eye")
		}
	}
	// The front island maps into UV [0, 0.5].
	for v, f := range h.Front {
		if f && (h.UV[v][0] < 0 || h.UV[v][0] > 0.5 || h.UV[v][1] < 0 || h.UV[v][1] > 0.5) {
			t.Fatalf("front vertex %d has UV %v", v, h.UV[v])
		}
	}
	// Quads face outward.
	for _, q := range h.Quads {
		a, b, c := h.Pos[q[0]], h.Pos[q[1]], h.Pos[q[2]]
		n := cross(sub(b, a), sub(c, a))
		if length(n) < 1e-12 {
			continue
		}
		if dot(n, h.Nrm[q[0]]) < 0 && dot(n, sub(a, s.Origin)) < 0 {
			t.Fatalf("quad %v faces inward", q)
		}
	}
}

func TestPosedBlink(t *testing.T) {
	s := testSpec()
	h, err := NewHead(s)
	if err != nil {
		t.Fatal(err)
	}
	var p Pose
	for k := range 2 {
		lo := polyline(s.Eyes[k].Lower)
		p.Lids[k].Upper = func(u float64) V2 { return lo(u) }
	}
	pos := h.Posed(p)
	for k, l := range h.Eyes {
		lo := polyline(s.Eyes[k].Lower)
		for j, v := range l.Rings[0] {
			if !l.Upper[j] || j == l.Corner[0] || j == l.Corner[1] {
				continue
			}
			want := lo(l.U[j])
			if d := math.Hypot(pos[v][0]-want[0], pos[v][1]-want[1]); d > 0.0005 {
				t.Fatalf("closed eye %d upper margin point %d (U %.3f) is %.2f mm from the lower lid: %v want %v rest %v", k, j, l.U[j], d*1000, pos[v], want, h.Pos[v])
			}
		}
	}
	// Nothing outside the eyes moves.
	for v := range h.Pos {
		if math.Abs(h.Pos[v][1]-1.38) > 0.04 && pos[v] != h.Pos[v] {
			t.Fatalf("vertex %d at %v moved in a blink", v, h.Pos[v])
		}
	}
}

func TestPosedJaw(t *testing.T) {
	h, err := NewHead(testSpec())
	if err != nil {
		t.Fatal(err)
	}
	pos := h.Posed(Pose{Jaw: 0.15})
	for j, v := range h.Mouth.Rings[0] {
		if j == h.Mouth.Corner[0] || j == h.Mouth.Corner[1] {
			continue
		}
		dy := pos[v][1] - h.Pos[v][1]
		if h.Mouth.Upper[j] && math.Abs(dy) > 1e-4 || !h.Mouth.Upper[j] && dy > -0.003 {
			t.Fatalf("lip point %d (upper %v) moved %.2f mm with the jaw open", j, h.Mouth.Upper[j], dy*1000)
		}
	}
}

func TestMeshDropsOrphans(t *testing.T) {
	h, err := NewHead(testSpec())
	if err != nil {
		t.Fatal(err)
	}
	m := h.Mesh()
	used := make([]bool, len(m.Pos))
	for _, q := range m.Quads {
		for _, v := range q {
			used[v] = true
		}
	}
	for v, u := range used {
		if !u {
			t.Fatalf("vertex %d is unused", v)
		}
	}
	if len(m.From) != len(m.Pos) {
		t.Fatal("From doesn't cover the mesh")
	}
}
