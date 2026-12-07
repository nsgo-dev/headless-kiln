package scene

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// randomSculptDoc is a random sculpt for the grid tests: every shape and op, tapered capsules, flat ellipsoids, rotations, per-primitive k and a mirror, at resolution res.
func randomSculptDoc(rng *rand.Rand, res int) SculptDoc {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	v3 := func() [3]float64 { return [3]float64{u(-1, 1), u(-1, 1), u(-1, 1)} }
	shapes := []string{"sphere", "ellipsoid", "capsule", "box", "torus", "tube"}
	ops := []string{"union", "union", "subtract", "intersect"}
	doc := SculptDoc{Version: SculptVersion, Resolution: res, Smoothness: []float64{0, 0.01, 0.05, 0.2}[rng.IntN(4)]}
	if rng.Float64() < 0.4 {
		doc.Mirror = []string{"x", "y", "z"}[rng.IntN(3)]
	}
	for i := range 2 + rng.IntN(10) {
		p := SculptPrimitive{Shape: shapes[rng.IntN(len(shapes))], Op: "union"}
		if i > 0 {
			p.Op = ops[rng.IntN(len(ops))]
		}
		switch p.Shape {
		case "sphere":
			p.Pos, p.Radius = v3(), u(0.005, 0.6)
		case "ellipsoid":
			p.Pos, p.Radii = v3(), [3]float64{u(0.005, 0.6), u(0.005, 0.6), u(0.005, 0.6)}
		case "capsule":
			p.A, p.B, p.Radius, p.RadiusB = v3(), v3(), u(0.005, 0.3), u(0, 0.3)
		case "box":
			p.Pos, p.Size, p.Round = v3(), [3]float64{u(0.02, 1), u(0.02, 1), u(0.02, 1)}, u(0, 0.1)
		case "torus":
			p.Pos, p.Radius, p.TubeRadius = v3(), u(0.1, 0.6), u(0.005, 0.2)
		case "tube":
			p = randomTube(rng, p)
		}
		if rng.Float64() < 0.5 {
			p.Rot = [3]float64{u(-math.Pi, math.Pi), u(-math.Pi, math.Pi), u(-math.Pi, math.Pi)}
		}
		if rng.Float64() < 0.3 {
			k := u(0, 0.2)
			p.K = &k
		}
		doc.Primitives = append(doc.Primitives, p)
	}
	return doc
}

// randomTube gives p a random tube: open or closed, round or flat, twisted or not, with 2 to 8 points (3 or more when closed), an open one sometimes tapering to radius 0 at its end, and sometimes an up.
func randomTube(rng *rand.Rand, p SculptPrimitive) SculptPrimitive {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	p.Closed = rng.IntN(4) == 0
	n := 2 + rng.IntN(7)
	if p.Closed {
		n = max(n, 3)
	}
	flat := rng.IntN(2) == 0
	c := [3]float64{u(-0.6, 0.6), u(-0.6, 0.6), u(-0.6, 0.6)}
	// An open tube walks from c in a direction that wanders up to about a radian per point, as a limb or a tail does, rather than folding back on itself, which would only multiply its sub-segments.
	dir := unit3([3]float64{u(-1, 1), u(-1, 1), u(-1, 1)})
	pos := c
	for j := range n {
		if j > 0 {
			dir = unit3([3]float64{dir[0] + u(-0.6, 0.6), dir[1] + u(-0.6, 0.6), dir[2] + u(-0.6, 0.6)})
			pos = [3]float64{pos[0] + 0.25*dir[0], pos[1] + 0.25*dir[1], pos[2] + 0.25*dir[2]}
		}
		pt := SculptTubePoint{Pos: pos, Radius: u(0.005, 0.15)}
		if p.Closed {
			// Round a loop so its points do not fold back on each other.
			a := 2 * math.Pi * float64(j) / float64(n)
			pt.Pos = [3]float64{c[0] + 0.4*math.Cos(a), c[1] + u(-0.1, 0.1), c[2] + 0.4*math.Sin(a)}
		}
		if !p.Closed && j == n-1 && rng.IntN(3) == 0 {
			pt.Radius = 0
		}
		if flat {
			pt.Width = u(0, 0.15)
		}
		if rng.IntN(2) == 0 {
			pt.Twist = u(-1, 1)
		}
		p.Points = append(p.Points, pt)
	}
	if rng.IntN(3) == 0 {
		up := [3]float64{u(-1, 1), u(-1, 1), u(-1, 1)}
		p.Up = &up
	}
	return p
}

// TestSculptBoundHolds checks the interval bounds the sparse grid relies on: at random points of random balls, every primitive's distance lies within primInterval, the field lies within bound, and folding only the primitives bound keeps gives exactly the float64 SDF gives, so a brick sampled with its kept primitives matches the whole field bit for bit.
func TestSculptBoundHolds(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	pruned, prunedSegs := 0, 0
	for n := range 200 {
		doc := randomSculptDoc(rng, 48)
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		for range 20 {
			c := [3]float64{rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5}
			r := []float64{0.002, 0.02, 0.1, 0.5}[rng.IntN(4)]
			keep := &sculptKeep{}
			lo, hi := f.bound(c[0], c[1], c[2], r, keep)
			pruned += len(f.prims) - len(keep.prims)
			for k, i := range keep.prims {
				if cp := &f.prims[i]; cp.tube != nil {
					if segs := keep.tubeSegs(k); len(segs) == 0 {
						t.Fatalf("sculpt %d: kept tube %d keeps no sub-segment", n, i)
					} else {
						prunedSegs += len(cp.tube.segs) - len(segs)
					}
				}
			}
			for range 30 {
				// A random point in the ball, some on its sphere.
				var d [3]float64
				for {
					d = [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
					if l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]); l <= 1 && l > 1e-9 {
						if rng.IntN(4) == 0 {
							d = [3]float64{d[0] / l, d[1] / l, d[2] / l}
						}
						break
					}
				}
				x, y, z := c[0]+d[0]*r, c[1]+d[1]*r, c[2]+d[2]*r
				for i := range f.prims {
					plo, phi := primInterval(&f.prims[i], c[0], c[1], c[2], r)
					if v := evalPrim(&f.prims[i], x, y, z); v < plo || v > phi {
						t.Fatalf("sculpt %d primitive %d (%s): distance %v outside its bound [%v, %v] in the ball of radius %v about %v", n, i, f.prims[i].shape, v, plo, phi, r, c)
					}
				}
				whole := f.SDF(x, y, z)
				if whole < lo || whole > hi {
					t.Fatalf("sculpt %d: field %v outside its bound [%v, %v]", n, whole, lo, hi)
				}
				if got := f.sdfOf(keep, x, y, z); got != whole {
					t.Fatalf("sculpt %d: the %d kept of %d primitives give %v, the whole fold %v", n, len(keep.prims), len(f.prims), got, whole)
				}
			}
		}
	}
	if pruned == 0 || prunedSegs == 0 {
		t.Errorf("balls dropped %d primitives and %d tube sub-segments, so the pruning was not exercised", pruned, prunedSegs)
	}
}

// TestSculptGridCoversEverySignChange samples random sculpts on the whole grid and checks the sparse grid against it: every corner it sampled holds the whole grid's value, and every cell whose corners have both signs lies in a live brick, so extraction sees every cell the whole grid would.
func TestSculptGridCoversEverySignChange(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 2))
	mixedCells := 0
	for n := range 40 {
		doc := randomSculptDoc(rng, []int{24, 48, 80}[rng.IntN(3)])
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		g := newSculptGrid(f)
		sx, sy := f.nx+1, f.ny+1
		dense := make([]float64, sx*sy*(f.nz+1))
		for z := range f.nz + 1 {
			for y := range sy {
				for x := range sx {
					dense[(z*sy+y)*sx+x] = f.SDF(f.gridCoord(0, x), f.gridCoord(1, y), f.gridCoord(2, z))
				}
			}
		}
		sampled := func(x, y, z int) bool {
			p := g.page[g.brick(x>>sculptBrickShift, y>>sculptBrickShift, z>>sculptBrickShift)]
			if p < 0 {
				return false
			}
			onFace := x&sculptBrickMask == 0 || y&sculptBrickMask == 0 || z&sculptBrickMask == 0
			return g.level[p] == pageFull || onFace
		}
		for z := range f.nz + 1 {
			for y := range sy {
				for x := range sx {
					if sampled(x, y, z) && *g.at(x, y, z) != dense[(z*sy+y)*sx+x] {
						t.Fatalf("sculpt %d: corner (%d, %d, %d) sampled %v, the whole grid %v", n, x, y, z, *g.at(x, y, z), dense[(z*sy+y)*sx+x])
					}
				}
			}
		}
		for z := range f.nz {
			for y := range f.ny {
				for x := range f.nx {
					neg, pos := false, false
					for c := range 8 {
						dx, dy, dz := c&1, (c>>1)&1, (c>>2)&1
						if dense[((z+dz)*sy+y+dy)*sx+x+dx] < 0 {
							neg = true
						} else {
							pos = true
						}
					}
					if !neg || !pos {
						continue
					}
					mixedCells++
					b := g.brick(x>>sculptBrickShift, y>>sculptBrickShift, z>>sculptBrickShift)
					if g.slot[b] < 0 || !g.isLive(b) {
						t.Fatalf("sculpt %d: cell (%d, %d, %d) changes sign but its brick is not live", n, x, y, z)
					}
					for c := range 8 {
						if cx, cy, cz := x+c&1, y+(c>>1)&1, z+(c>>2)&1; !sampled(cx, cy, cz) {
							t.Fatalf("sculpt %d: cell (%d, %d, %d) changes sign but its corner (%d, %d, %d) is not sampled", n, x, y, z, cx, cy, cz)
						}
					}
				}
			}
		}
	}
	if mixedCells == 0 {
		t.Fatal("no random sculpt had a surface")
	}
}

// fineDetailSculpt is a 0.3 m head with 4 mm eyes, a beak and a 1.5 mm crease cut across its crown: detail resolution 48 (6.6 mm voxels) loses, and 512 keeps.
func fineDetailSculpt(res int) SculptDoc {
	k := 0.002
	return SculptDoc{Version: SculptVersion, Resolution: res, Smoothness: 0.01, Mirror: "x", Primitives: []SculptPrimitive{
		{Shape: "ellipsoid", Pos: [3]float64{0, 0.15, 0}, Radii: [3]float64{0.1, 0.12, 0.11}},
		{Shape: "sphere", Pos: [3]float64{0.04, 0.2, 0.105}, Radius: 0.002, K: &k},
		{Shape: "capsule", A: [3]float64{0, 0.15, 0.1}, B: [3]float64{0, 0.14, 0.16}, Radius: 0.012, RadiusB: 0.0015, Mirror: new(false)},
		{Shape: "box", Op: "subtract", Pos: [3]float64{0, 0.27, 0}, Size: [3]float64{0.0015, 0.01, 0.2}, Mirror: new(false), K: &k},
	}}
}

// TestSculptHighResolutionWatertight extracts fine detail at resolution 512: the surface is closed and manifold, the 4 mm eyes and the walls of the 1.5 mm crease are on it (resolution 48 has no vertex around the eyes and 2 in the crease), and the same document gives exactly the same mesh twice.
func TestSculptHighResolutionWatertight(t *testing.T) {
	doc := fineDetailSculpt(512)
	m1, _, err := BuildSculptMesh(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if b, nm := countOpenEdges(m1.Indices); b != 0 || nm != 0 {
		t.Fatalf("%d boundary and %d non-manifold edges", b, nm)
	}
	near := func(p [3]float64, r float64) int {
		n := 0
		for _, v := range m1.Positions {
			if math.Hypot(math.Hypot(float64(v.X)-p[0], float64(v.Y)-p[1]), float64(v.Z)-p[2]) < r {
				n++
			}
		}
		return n
	}
	// The eye sticks out of the head by about its radius; vertices on its far side, beyond the head, are the eye's own.
	for _, eye := range [][3]float64{{0.04, 0.2, 0.107}, {-0.04, 0.2, 0.107}} {
		if near(eye, 0.0015) < 3 {
			t.Errorf("no surface around the eye at %v", eye)
		}
	}
	crease := 0
	for _, v := range m1.Positions {
		if math.Abs(float64(v.X)) < 0.0008 && v.Y > 0.255 && v.Y < 0.268 {
			crease++
		}
	}
	if crease < 100 {
		t.Errorf("%d vertices inside the crease, want the walls of the cut", crease)
	}
	m2, _, err := BuildSculptMesh(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m1, m2) {
		t.Error("the same sculpt gave two different meshes")
	}
}

// TestSculptThinDiagnostics checks that every primitive thinner than two voxels is reported on its line with the resolution that samples it, and that at that resolution it is no longer reported.
func TestSculptThinDiagnostics(t *testing.T) {
	src := []byte(`version: 1
resolution: 48
primitives:
  - shape: ellipsoid
    pos: [0, 0.15, 0]
    radii: [0.1, 0.12, 0.11]
  - shape: sphere
    pos: [0.04, 0.2, 0.105]
    radius: 0.002
`)
	doc, ds := ParseSculpt("head.sculpt.yaml", src)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := SculptThinDiagnostics("head.sculpt.yaml", src, f)
	if len(got) != 1 {
		t.Fatalf("got %d diagnostics, want one for the eye: %+v", len(got), got)
	}
	d := got[0]
	if d.Code != diag.CodeSculptThinFeature || d.Severity != diag.Warning || d.Field != "primitives[1]" || d.Line != 7 {
		t.Fatalf("diagnostic = %+v, want a sculpt-thin-feature warning on primitives[1] at line 7", d)
	}
	var res int
	i := strings.Index(d.Fix, "set resolution to ")
	if i < 0 {
		t.Fatalf("fix %q names no resolution", d.Fix)
	}
	if _, err := fmt.Sscanf(d.Fix[i+len("set resolution to "):], "%d", &res); err != nil {
		t.Fatalf("fix %q: %v", d.Fix, err)
	}
	f2, err := CompileSculpt(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	if again := SculptThinDiagnostics("head.sculpt.yaml", src, f2); len(again) != 0 {
		t.Errorf("at the resolution %d the fix names, still %+v", res, again)
	}
	f3, err := CompileSculpt(doc, res-1)
	if err != nil {
		t.Fatal(err)
	}
	if below := SculptThinDiagnostics("head.sculpt.yaml", src, f3); len(below) != 1 {
		t.Errorf("at resolution %d, one below the fix, got %d diagnostics, want 1", res-1, len(below))
	}

	// A primitive too thin even at the finest resolution names the thickness it needs instead.
	doc.Primitives[1].Radius = 0.0001
	f4, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds := SculptThinDiagnostics("head.sculpt.yaml", src, f4); len(ds) != 1 || !strings.Contains(ds[0].Fix, "even resolution 1024") {
		t.Errorf("diagnostics = %+v, want one whose fix names the thickness resolution 1024 needs", ds)
	}
}

// TestSculptResolutionAndTrianglesChecked checks that a resolution outside SculptMinResolution..SculptMaxResolution and a negative triangles are errors naming their key.
func TestSculptResolutionAndTrianglesChecked(t *testing.T) {
	for _, c := range []struct {
		doc   SculptDoc
		field string
	}{
		{SculptDoc{Version: 1, Resolution: SculptMaxResolution + 1}, "resolution"},
		{SculptDoc{Version: 1, Resolution: SculptMinResolution - 1}, "resolution"},
		{SculptDoc{Version: 1, Triangles: -1}, "triangles"},
	} {
		c.doc.Primitives = []SculptPrimitive{{Shape: "sphere", Radius: 0.1}}
		_, err := CompileSculpt(&c.doc, 0)
		fe, ok := err.(*SculptFieldError)
		if !ok || fe.Field != c.field {
			t.Errorf("%+v: error %v, want one on %s", c.doc, err, c.field)
		}
	}
	doc := SculptDoc{Version: 1, Resolution: SculptMaxResolution, Primitives: []SculptPrimitive{{Shape: "sphere", Radius: 0.1}}}
	if _, err := CompileSculpt(&doc, 0); err != nil {
		t.Errorf("resolution %d: %v", SculptMaxResolution, err)
	}
}

// TestSculptShortTaperedCapsuleStaysSparse checks that a tapered capsule much shorter than its taper keeps the grid sparse: its Lipschitz bound grows as 1/length, and without the slope-free bound every brick near it becomes active. It also checks the capsule's interval still holds around it.
func TestSculptShortTaperedCapsuleStaysSparse(t *testing.T) {
	for _, length := range []float64{0.2, 0.01, 1e-4} {
		doc := SculptDoc{Version: SculptVersion, Resolution: 128, Primitives: []SculptPrimitive{
			{Shape: "sphere", Radius: 0.5},
			{Shape: "capsule", A: [3]float64{0.6, 0, 0}, B: [3]float64{0.6 + length, 0, 0}, Radius: 0.02, RadiusB: 0.1},
		}}
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		g := newSculptGrid(f)
		live := 0
		for _, b := range g.actives {
			if g.isLive(int(b)) {
				live++
			}
		}
		if len(g.actives) > 2*live {
			t.Errorf("length %v: %d active bricks for %d live ones, want at most twice as many", length, len(g.actives), live)
		}
		rng := rand.New(rand.NewPCG(uint64(length*1e6), 7))
		cp := &f.prims[1]
		for range 2000 {
			c := [3]float64{0.6 + rng.Float64()*0.4 - 0.2, rng.Float64()*0.4 - 0.2, rng.Float64()*0.4 - 0.2}
			r := []float64{0.001, 0.01, 0.05}[rng.IntN(3)]
			lo, hi := primInterval(cp, c[0], c[1], c[2], r)
			d := [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
			l := math.Max(math.Sqrt(d[0]*d[0]+d[1]*d[1]+d[2]*d[2]), 1)
			if v := evalPrim(cp, c[0]+d[0]/l*r, c[1]+d[1]/l*r, c[2]+d[2]/l*r); v < lo || v > hi {
				t.Fatalf("length %v: distance %v outside its bound [%v, %v] in the ball of radius %v about %v", length, v, lo, hi, r, c)
			}
		}
	}
}

// TestSculptSampledTrianglesLimited checks that the grid's estimate is the extracted triangle count, that a surface sampling more than the limit is an error on resolution before extraction, and that the resolution its message names fits the limit.
func TestSculptSampledTrianglesLimited(t *testing.T) {
	doc := fineDetailSculpt(96)
	f, err := CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	tris := len(m.Indices) / 3
	if est := newSculptGrid(f).sampledTriangles(); math.Abs(float64(est-tris)) > 0.01*float64(tris) {
		t.Errorf("estimated %d sampled triangles, extracted %d", est, tris)
	}
	limit := tris / 2
	_, _, err = f.polygonize(limit)
	fe, ok := err.(*SculptFieldError)
	if !ok || fe.Field != "resolution" {
		t.Fatalf("error %v, want one on resolution", err)
	}
	var fit int
	i := strings.Index(fe.Msg, "set resolution to about ")
	if i < 0 {
		t.Fatalf("message %q names no resolution", fe.Msg)
	}
	if _, err := fmt.Sscanf(fe.Msg[i+len("set resolution to about "):], "%d", &fit); err != nil {
		t.Fatalf("message %q: %v", fe.Msg, err)
	}
	f2, err := CompileSculpt(&doc, fit)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f2.polygonize(limit); err != nil {
		t.Errorf("at resolution %d, which the message names: %v", fit, err)
	}
}

// TestSculptPrimThickness checks the width every shape is measured by, and that a horn tapering to a point from a well-sampled base is not reported thin while a capsule thin at both ends still is.
func TestSculptPrimThickness(t *testing.T) {
	doc := SculptDoc{Version: SculptVersion, Resolution: 64, Primitives: []SculptPrimitive{
		{Shape: "sphere", Radius: 0.3},
		{Shape: "capsule", A: [3]float64{0, 0.25, 0}, B: [3]float64{0, 0.6, 0}, Radius: 0.08, RadiusB: 0.001},
		{Shape: "capsule", A: [3]float64{0.2, 0, 0}, B: [3]float64{0.4, 0, 0}, Radius: 0.001, RadiusB: 0.002},
		{Shape: "box", Pos: [3]float64{0, -0.3, 0}, Size: [3]float64{0.3, 0.04, 0.2}, Round: 0.005},
		{Shape: "torus", Pos: [3]float64{0, 0, 0.3}, Radius: 0.1, TubeRadius: 0.004},
		{Shape: "ellipsoid", Pos: [3]float64{0, 0, -0.3}, Radii: [3]float64{0.1, 0.03, 0.05}},
	}}
	f, err := CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{0.6, 0.16, 0.004, 0.05, 0.008, 0.06} {
		if got := primThickness(&f.prims[i]); math.Abs(got-want) > 1e-12 {
			t.Errorf("primitives[%d] (%s) is %v thick, want %v", i, f.prims[i].shape, got, want)
		}
	}
	var thin []string
	for _, d := range SculptThinDiagnostics("horn.sculpt.yaml", nil, f) {
		thin = append(thin, d.Field)
	}
	if want := []string{"primitives[2]", "primitives[4]"}; !reflect.DeepEqual(thin, want) {
		t.Errorf("thin primitives %v, want %v (voxel %v)", thin, want, f.voxel)
	}
}
