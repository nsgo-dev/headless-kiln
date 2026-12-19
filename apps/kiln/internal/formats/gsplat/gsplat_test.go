package gsplat

import (
	"bytes"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// testCloud is a seeded cloud of n splats of degree 3 in the unit cube, rotations, scales and opacities random.
func testCloud(n int, seed uint64) *Cloud {
	r := rand.New(rand.NewPCG(seed, 1))
	c := &Cloud{RestPerChannel: 15}
	for range n {
		var s Splat
		for k := range 3 {
			s.Pos[k] = r.Float32()
			s.Scale[k] = 0.005 + 0.02*r.Float32()
			s.DC[k] = r.Float32()*2 - 1
		}
		s.Rot = unitQuat([4]float64{r.NormFloat64(), r.NormFloat64(), r.NormFloat64(), r.NormFloat64()})
		s.Opacity = 0.05 + 0.9*r.Float32()
		c.Splats = append(c.Splats, s)
		for range 45 {
			c.Rest = append(c.Rest, r.Float32()*0.4-0.2)
		}
	}
	return c
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestPLYRoundTrip(t *testing.T) {
	c := testCloud(50, 1)
	var buf bytes.Buffer
	if err := WritePLY(&buf, c); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPLY(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Splats) != 50 || got.Degree() != 3 || len(got.Rest) != len(c.Rest) {
		t.Fatalf("read %d splats of degree %d, %d rest", len(got.Splats), got.Degree(), len(got.Rest))
	}
	for i, s := range c.Splats {
		g := got.Splats[i]
		for k := range 3 {
			if g.Pos[k] != s.Pos[k] || g.DC[k] != s.DC[k] || !near(float64(g.Scale[k]), float64(s.Scale[k]), 1e-6*float64(s.Scale[k])) {
				t.Fatalf("splat %d: %+v, want %+v", i, g, s)
			}
		}
		for k := range 4 {
			if !near(float64(g.Rot[k]), float64(s.Rot[k]), 1e-6) {
				t.Fatalf("splat %d rot %v, want %v", i, g.Rot, s.Rot)
			}
		}
		if !near(float64(g.Opacity), float64(s.Opacity), 1e-6) {
			t.Fatalf("splat %d opacity %v, want %v", i, g.Opacity, s.Opacity)
		}
	}
	if !slices.Equal(got.Rest, c.Rest) {
		t.Fatal("f_rest changed")
	}
}

func TestSplatRoundTrip(t *testing.T) {
	c := testCloud(40, 2)
	var buf bytes.Buffer
	if err := WriteSplat(&buf, c); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 40*32 {
		t.Fatalf("%d bytes", buf.Len())
	}
	data := buf.Bytes()
	got, err := ReadSplat(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if got.Degree() != 0 || len(got.Splats) != 40 {
		t.Fatalf("degree %d, %d splats", got.Degree(), len(got.Splats))
	}
	for i, s := range c.Splats {
		g := got.Splats[i]
		if g.Pos != s.Pos || g.Scale != s.Scale {
			t.Fatalf("splat %d position or scale changed: %+v, want %+v", i, g, s)
		}
		gc, sc := g.Color(), s.Color()
		for k := range 3 {
			if !near(gc[k], sc[k], 0.5/255+1e-9) {
				t.Fatalf("splat %d colour %v, want %v", i, gc, sc)
			}
		}
		if !near(float64(g.Opacity), float64(s.Opacity), 0.5/255+1e-7) {
			t.Fatalf("splat %d opacity %v, want %v", i, g.Opacity, s.Opacity)
		}
		// Each component is quantized to 1/128 before renormalizing; q and -q are one rotation.
		dot := 0.0
		for k := range 4 {
			dot += float64(g.Rot[k]) * float64(s.Rot[k])
		}
		if math.Abs(dot) < 0.999 {
			t.Fatalf("splat %d rotation %v, want %v", i, g.Rot, s.Rot)
		}
	}
	// A second trip through .splat keeps positions, scales, colours and opacity to the bit and moves a rotation byte by at most one, as the read renormalizes it.
	var again bytes.Buffer
	if err := WriteSplat(&again, got); err != nil {
		t.Fatal(err)
	}
	for i, b := range again.Bytes() {
		d := int(b) - int(data[i])
		if (i%32 < 28 && d != 0) || d < -1 || d > 1 {
			t.Fatalf("byte %d of splat %d changed from %d to %d", i%32, i/32, data[i], b)
		}
	}
	if _, err := ReadSplat(bytes.NewReader(data[:33]), 33); err == nil {
		t.Fatal("a truncated .splat read")
	}
}

func TestReadPLYRejects(t *testing.T) {
	for name, src := range map[string]string{
		"mesh":       "ply\nformat ascii 1.0\nelement vertex 1\nproperty float x\nproperty float y\nproperty float z\nend_header\n0 0 0\n",
		"compressed": "ply\nformat ascii 1.0\nelement vertex 1\nproperty uint packed_position\nend_header\n0\n",
		"empty":      "ply\nformat ascii 1.0\nelement vertex 0\nproperty float x\nend_header\n",
	} {
		if _, err := ReadPLY(bytes.NewReader([]byte(src))); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

func TestCrop(t *testing.T) {
	c := testCloud(400, 3)
	want := 0
	for _, s := range c.Splats {
		if s.Pos[0] <= 0.5 && s.Pos[1] >= 0.25 {
			want++
		}
	}
	removed := c.Crop([3]float64{-1, 0.25, -1}, [3]float64{0.5, 2, 2})
	if len(c.Splats) != want || removed != 400-want || len(c.Rest) != want*45 {
		t.Fatalf("kept %d (rest %d), removed %d, want %d kept", len(c.Splats), len(c.Rest), removed, want)
	}
	for _, s := range c.Splats {
		if s.Pos[0] > 0.5 || s.Pos[1] < 0.25 {
			t.Fatalf("kept %v", s.Pos)
		}
	}
}

// floaterCloud is a dense 10x10x10 lattice of splats with a few floaters of each kind marked by DC[0]: 1 transparent, 2 huge, 3 far away.
func floaterCloud() *Cloud {
	c := &Cloud{}
	add := func(p [3]float32, scale, opacity, tag float32) {
		c.Splats = append(c.Splats, Splat{Pos: p, Scale: [3]float32{scale, scale, scale}, Rot: [4]float32{1, 0, 0, 0}, Opacity: opacity, DC: [3]float32{tag, 0, 0}})
	}
	for x := range 10 {
		for y := range 10 {
			for z := range 10 {
				add([3]float32{float32(x) * 0.1, float32(y) * 0.1, float32(z) * 0.1}, 0.05, 0.9, 0)
			}
		}
	}
	for i := range 4 {
		add([3]float32{0.45, 0.45, 0.05 + 0.2*float32(i)}, 0.05, 0.01, 1)
		add([3]float32{0.25 + 0.1*float32(i), 0.55, 0.55}, 2, 0.9, 2)
		add([3]float32{5 + float32(i)*3, -4, 7}, 0.05, 0.9, 3)
	}
	return c
}

func TestFloaterRemoval(t *testing.T) {
	c := floaterCloud()
	tagged := func(tag float32) int {
		n := 0
		for _, s := range c.Splats {
			if s.DC[0] == tag {
				n++
			}
		}
		return n
	}
	if n := c.DropTransparent(0.05); n != 4 || tagged(1) != 0 {
		t.Fatalf("transparent removed %d, %d left", n, tagged(1))
	}
	if n := c.DropLarge(10); n != 4 || tagged(2) != 0 {
		t.Fatalf("large removed %d, %d left", n, tagged(2))
	}
	if n := c.DropIsolated(2); n != 4 || tagged(3) != 0 {
		t.Fatalf("isolated removed %d, %d left", n, tagged(3))
	}
	if len(c.Splats) != 1000 {
		t.Fatalf("%d splats left, want the 1000 of the lattice", len(c.Splats))
	}
}

func TestDecimate(t *testing.T) {
	c := testCloud(300, 4)
	orig := slices.Clone(c.Splats)
	removed, err := c.Decimate(120)
	if err != nil || removed != 180 || len(c.Splats) != 120 || len(c.Rest) != 120*45 {
		t.Fatalf("removed %d, %d left, err %v", removed, len(c.Splats), err)
	}
	kept := map[[3]float32]bool{}
	least := math.Inf(1)
	for _, s := range c.Splats {
		kept[s.Pos] = true
		least = min(least, s.Importance())
	}
	for _, s := range orig {
		if !kept[s.Pos] && s.Importance() > least {
			t.Fatalf("dropped a splat of importance %g above the least kept %g", s.Importance(), least)
		}
	}
	// The survivors keep their order.
	j := 0
	for _, s := range orig {
		if j < len(c.Splats) && c.Splats[j].Pos == s.Pos {
			j++
		}
	}
	if j != len(c.Splats) {
		t.Fatal("decimation reordered the splats")
	}
	if _, err := c.Decimate(0); err == nil {
		t.Fatal("decimating to 0 splats")
	}
}

// shColor evaluates the higher-band colour of channel ch of splat i in direction d.
func shColor(c *Cloud, i, ch int, d [3]float64) float64 {
	r := c.rest(i)[ch*c.RestPerChannel:]
	sum, at := 0.0, 0
	for l := 1; l <= 3; l++ {
		for _, y := range shBasis(l, d) {
			sum += y * float64(r[at])
			at++
		}
	}
	return sum
}

func TestOrient(t *testing.T) {
	for _, up := range Ups {
		c := testCloud(20, 5)
		orig := &Cloud{Splats: slices.Clone(c.Splats), RestPerChannel: c.RestPerChannel, Rest: slices.Clone(c.Rest)}
		m, _, _ := upRotation(up)
		if err := c.Orient(up); err != nil {
			t.Fatal(err)
		}
		axis := map[string][3]float64{"y": {0, 1, 0}, "-y": {0, -1, 0}, "z": {0, 0, 1}, "-z": {0, 0, -1}, "x": {1, 0, 0}, "-x": {-1, 0, 0}}[up]
		if got := mulVec(m, axis); !near(got[1], 1, 1e-12) {
			t.Fatalf("%s: up turns to %v", up, got)
		}
		for i, s := range orig.Splats {
			p := mulVec(m, [3]float64{float64(s.Pos[0]), float64(s.Pos[1]), float64(s.Pos[2])})
			g := c.Splats[i]
			// The splat's axes turn with the cloud: R' = m·R.
			want, got := matMul(m, rotMatrix(s.Rot)), rotMatrix(g.Rot)
			for k := range 3 {
				if !near(float64(g.Pos[k]), p[k], 1e-6) {
					t.Fatalf("%s: splat %d at %v, want %v", up, i, g.Pos, p)
				}
				for j := range 3 {
					if !near(got[k][j], want[k][j], 1e-5) {
						t.Fatalf("%s: splat %d rotation %v, want %v", up, i, got, want)
					}
				}
			}
			// Seen along m·d after the turn, the splat shows the colour it showed along d.
			for _, d := range shSamples[:9] {
				for ch := range 3 {
					if a, b := shColor(orig, i, ch, d), shColor(c, i, ch, mulVec(m, d)); !near(a, b, 1e-5) {
						t.Fatalf("%s: splat %d channel %d along %v: %g, turned %g", up, i, ch, d, a, b)
					}
				}
			}
		}
	}
	if err := testCloud(1, 1).Orient("w"); err == nil {
		t.Fatal("oriented to w")
	}
}

func mulVec(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2], m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2], m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2]}
}

func matMul(a, b [3][3]float64) [3][3]float64 {
	var c [3][3]float64
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				c[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return c
}

func TestCenter(t *testing.T) {
	c := floaterCloud()
	off := c.Center()
	med := c.Stats().Median
	for k := range 3 {
		if !near(med[k], 0, 1e-6) || !near(off[k], -0.45, 0.11) {
			t.Fatalf("offset %v, median after %v", off, med)
		}
	}
}

// ballCloud fills a ball of radius 1 with splats on a 0.1 lattice, reddish.
func ballCloud() *Cloud {
	c := &Cloud{}
	for x := -10; x <= 10; x++ {
		for y := -10; y <= 10; y++ {
			for z := -10; z <= 10; z++ {
				p := [3]float32{float32(x) / 10, float32(y) / 10, float32(z) / 10}
				if p[0]*p[0]+p[1]*p[1]+p[2]*p[2] > 1 {
					continue
				}
				c.Splats = append(c.Splats, Splat{Pos: p, Scale: [3]float32{0.06, 0.06, 0.06}, Rot: [4]float32{1, 0, 0, 0}, Opacity: 0.9, DC: [3]float32{(0.9 - 0.5) / SHC0, (0.2 - 0.5) / SHC0, (0.1 - 0.5) / SHC0}})
			}
		}
	}
	return c
}

func TestMeshBall(t *testing.T) {
	c := ballCloud()
	b, rep, err := c.Mesh(MeshOptions{Resolution: 40})
	if err != nil {
		t.Fatal(err)
	}
	m := b.Drawables[0].Parts[0]
	pos, idx := m.Mesh.Positions, m.Mesh.Indices
	if rep.Triangles < 1000 || rep.Triangles != len(idx)/3 || rep.Vertices != len(pos) || len(m.VertexColors) != len(pos) {
		t.Fatalf("report %+v for %d vertices, %d indices", rep, len(pos), len(idx))
	}
	// Closed: every edge, by vertex position, is used once in each direction.
	key := func(v math3d.Vec3) [3]float32 { return [3]float32{v.X, v.Y, v.Z} }
	edges := map[[2][3]float32]int{}
	vol := 0.0
	for t3 := 0; t3 < len(idx); t3 += 3 {
		a, bb, cc := pos[idx[t3]], pos[idx[t3+1]], pos[idx[t3+2]]
		for _, e := range [][2]math3d.Vec3{{a, bb}, {bb, cc}, {cc, a}} {
			edges[[2][3]float32{key(e[0]), key(e[1])}]++
		}
		vol += float64(a.X*(bb.Y*cc.Z-bb.Z*cc.Y)-a.Y*(bb.X*cc.Z-bb.Z*cc.X)+a.Z*(bb.X*cc.Y-bb.Y*cc.X)) / 6
	}
	for e, n := range edges {
		if n != 1 || edges[[2][3]float32{e[1], e[0]}] != 1 {
			t.Fatalf("edge %v used %d times, reversed %d: the mesh is not closed", e, n, edges[[2][3]float32{e[1], e[0]}])
		}
	}
	// Outward and about the ball's size: the splats reach a little past radius 1.
	if want := 4.0 / 3 * math.Pi; vol < 0.9*want || vol > 1.6*want {
		t.Fatalf("volume %g, want about %g", vol, want)
	}
	for _, p := range pos {
		if r := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)); r < 0.95 || r > 1.2 {
			t.Fatalf("vertex at radius %g", r)
		}
	}
	for _, col := range m.VertexColors {
		if !near(float64(col.X), 0.787, 0.02) || !near(float64(col.Y), 0.033, 0.01) {
			t.Fatalf("vertex colour %v, want the splats' linear (0.787, 0.033, 0.010)", col)
		}
	}
}

func TestMeshErrors(t *testing.T) {
	c := ballCloud()
	if _, _, err := c.Mesh(MeshOptions{Resolution: 8}); err == nil {
		t.Fatal("meshed at 8 cells")
	}
	if _, _, err := c.Mesh(MeshOptions{Resolution: 32, Iso: 50}); err == nil {
		t.Fatal("meshed above every density")
	}
	if _, _, err := (&Cloud{}).Mesh(MeshOptions{}); err == nil {
		t.Fatal("meshed nothing")
	}
}

func TestDeterministic(t *testing.T) {
	run := func() ([]byte, []math3d.Vec3) {
		c := testCloud(600, 9)
		c.Splats = append(c.Splats, floaterCloud().Splats...)
		c.Rest = append(c.Rest, make([]float32, 1012*45)...)
		if err := c.Orient("-y"); err != nil {
			t.Fatal(err)
		}
		c.DropTransparent(0.1)
		c.DropLarge(20)
		c.DropIsolated(2)
		if _, err := c.Decimate(700); err != nil {
			t.Fatal(err)
		}
		c.Center()
		var buf bytes.Buffer
		if err := WritePLY(&buf, c); err != nil {
			t.Fatal(err)
		}
		b, _, err := c.Mesh(MeshOptions{Resolution: 32})
		if err != nil {
			t.Fatal(err)
		}
		return buf.Bytes(), b.Drawables[0].Parts[0].Mesh.Positions
	}
	a, am := run()
	b, bm := run()
	if !bytes.Equal(a, b) || !slices.Equal(am, bm) {
		t.Fatal("two runs differ")
	}
}
