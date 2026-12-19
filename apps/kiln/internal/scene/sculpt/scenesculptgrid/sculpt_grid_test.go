package scenesculptgrid

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// fineDetailSculpt is a 0.3 m head with 4 mm eyes, a beak and a 1.5 mm crease cut across its crown: detail resolution 48 (6.6 mm voxels) loses, and 512 keeps.
func fineDetailSculpt(res int) scenesculpt.SculptDoc {
	k := 0.002
	return scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: res, Smoothness: 0.01, Mirror: "x", Primitives: []scenesculpt.SculptPrimitive{
		{Shape: "ellipsoid", Pos: [3]float64{0, 0.15, 0}, Radii: [3]float64{0.1, 0.12, 0.11}},
		{Shape: "sphere", Pos: [3]float64{0.04, 0.2, 0.105}, Radius: 0.002, K: &k},
		{Shape: "capsule", A: [3]float64{0, 0.15, 0.1}, B: [3]float64{0, 0.14, 0.16}, Radius: 0.012, RadiusB: 0.0015, Mirror: new(false)},
		{Shape: "box", Op: "subtract", Pos: [3]float64{0, 0.27, 0}, Size: [3]float64{0.0015, 0.01, 0.2}, Mirror: new(false), K: &k},
	}}
}

// TestSculptHighResolutionWatertight extracts fine detail at resolution 512: the surface is closed and manifold, the 4 mm eyes and the walls of the 1.5 mm crease are on it (resolution 48 has no vertex around the eyes and 2 in the crease), and the same document gives exactly the same mesh twice.
func TestSculptHighResolutionWatertight(t *testing.T) {
	doc := fineDetailSculpt(512)
	m1, _, err := sceneclothedit2.BuildSculptMesh(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if b, nm := scenesculpt.CountOpenEdges(m1.Indices); b != 0 || nm != 0 {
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
	m2, _, err := sceneclothedit2.BuildSculptMesh(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m1, m2) {
		t.Error("the same sculpt gave two different meshes")
	}
}

// TestSculptShortTaperedCapsuleStaysSparse checks that a tapered capsule much shorter than its taper keeps the grid sparse: its Lipschitz bound grows as 1/length, and without the slope-free bound every brick near it becomes active. It also checks the capsule's interval still holds around it.
func TestSculptShortTaperedCapsuleStaysSparse(t *testing.T) {
	for _, length := range []float64{0.2, 0.01, 1e-4} {
		doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 128, Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "sphere", Radius: 0.5},
			{Shape: "capsule", A: [3]float64{0.6, 0, 0}, B: [3]float64{0.6 + length, 0, 0}, Radius: 0.02, RadiusB: 0.1},
		}}
		f, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		g := NewSculptGrid(f)
		live := 0
		for _, b := range g.Actives {
			if g.IsLive(int(b)) {
				live++
			}
		}
		if len(g.Actives) > 2*live {
			t.Errorf("length %v: %d active bricks for %d live ones, want at most twice as many", length, len(g.Actives), live)
		}
		rng := rand.New(rand.NewPCG(uint64(length*1e6), 7))
		cp := &f.Prims[1]
		for range 2000 {
			c := [3]float64{0.6 + rng.Float64()*0.4 - 0.2, rng.Float64()*0.4 - 0.2, rng.Float64()*0.4 - 0.2}
			r := []float64{0.001, 0.01, 0.05}[rng.IntN(3)]
			lo, hi := scenesculpt.PrimInterval(cp, c[0], c[1], c[2], r)
			d := [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
			l := math.Max(math.Sqrt(d[0]*d[0]+d[1]*d[1]+d[2]*d[2]), 1)
			if v := scenesculpt.EvalPrim(cp, c[0]+d[0]/l*r, c[1]+d[1]/l*r, c[2]+d[2]/l*r); v < lo || v > hi {
				t.Fatalf("length %v: distance %v outside its bound [%v, %v] in the ball of radius %v about %v", length, v, lo, hi, r, c)
			}
		}
	}
}

// TestSculptSampledTrianglesLimited checks that the grid's estimate is the extracted triangle count, that a surface sampling more than the limit is an error on resolution before extraction, and that the resolution its message names fits the limit.
func TestSculptSampledTrianglesLimited(t *testing.T) {
	doc := fineDetailSculpt(96)
	f, err := sceneclothedit2.CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	tris := len(m.Indices) / 3
	if est := NewSculptGrid(f).SampledTriangles(); math.Abs(float64(est-tris)) > 0.01*float64(tris) {
		t.Errorf("estimated %d sampled triangles, extracted %d", est, tris)
	}
	limit := tris / 2
	_, _, err = f.InternalPolygonize(limit)
	fe, ok := err.(*scenesculpt.SculptFieldError)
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
	f2, err := sceneclothedit2.CompileSculpt(&doc, fit)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f2.InternalPolygonize(limit); err != nil {
		t.Errorf("at resolution %d, which the message names: %v", fit, err)
	}
}
