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

// TestPerlinDeterministic holds improved Perlin noise and its fbm and ridged sums to fixed values, and checks every layer's pattern stays within [-1, 1] and its displacement within its amplitude over 1e5 deterministic points.
func TestPerlinDeterministic(t *testing.T) {
	// Values fixed when the noise was written; a change here changes every sculpt with detail.
	for _, c := range []struct {
		p    [3]float64
		seed int64
		want float64
	}{
		{[3]float64{0.25, 0.5, 0.75}, 0, perlinWant0},
		{[3]float64{-3.3, 7.1, 0.05}, 7, perlinWant1},
		{[3]float64{123.456, -78.9, 4.5}, -2, perlinWant2},
	} {
		if got := perlin3(c.p[0], c.p[1], c.p[2], detailSeed(c.seed, 0)); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("perlin3(%v, seed %d) = %.17g, want %.17g", c.p, c.seed, got, c.want)
		}
	}
	if got := perlin3(3, -2, 5, detailSeed(1, 0)); got != 0 {
		t.Errorf("perlin3 at a lattice corner = %v, want 0", got)
	}
	rng := rand.New(rand.NewPCG(3, 9))
	layers := []detailLayer{
		{kind: detailFBM, amp: 0.01, scale: 0.1, inv: 10, octaves: 6},
		{kind: detailRidged, amp: 0.02, scale: 0.05, inv: 20, octaves: 3},
		{kind: detailStripes, amp: 0.005, scale: 0.02, inv: 50, octaves: 1, dir: [3]float64{0, 0.6, 0.8}},
	}
	for i := range layers {
		for o := range sculptDetailMaxOctaves {
			layers[i].seeds[o] = detailSeed(int64(i), o)
		}
	}
	for _, l := range layers {
		c := &compiledDetail{layers: []detailLayer{l}, s: 1, fold: -1, amp: l.amp}
		for range 100000 {
			p := [3]float64{rng.Float64()*20 - 10, rng.Float64()*20 - 10, rng.Float64()*20 - 10}
			v := l.value(p)
			if v < -1 || v > 1 || math.IsNaN(v) {
				t.Fatalf("kind %d at %v = %v, outside [-1, 1]", l.kind, p, v)
			}
			if d := c.displace(0, p[0], p[1], p[2], false); math.Abs(d) > l.amp {
				t.Fatalf("kind %d at %v moves the surface by %v, more than its amplitude %v", l.kind, p, d, l.amp)
			}
		}
	}
}

// Fixed noise values of TestPerlinDeterministic.
const (
	perlinWant0 = -0.20627880096435547
	perlinWant1 = 0.26067367554489096
	perlinWant2 = 0.085528852707979386
)

// detailSculpt compiles body, a sculpt file, failing the test on any problem.
func detailSculpt(t *testing.T, body string, res int) *SculptField {
	t.Helper()
	doc, ds := ParseSculpt("t.sculpt.yaml", []byte(body))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	f, err := CompileSculpt(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// addRandomDetail gives about half of doc's primitives, and of its groups, one to three random detail layers, some masked to a region.
func addRandomDetail(rng *rand.Rand, doc *SculptDoc) {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	layers := func() []SculptDetail {
		var ds []SculptDetail
		for range 1 + rng.IntN(3) {
			scale := u(0.05, 0.6)
			d := SculptDetail{Type: []string{"fbm", "ridged", "stripes"}[rng.IntN(3)], Scale: scale, Amplitude: u(0.05, 0.5) * scale, Seed: int64(rng.IntN(100))}
			if d.Type == "stripes" {
				d.Dir = &[3]float64{u(-1, 1), u(-1, 1), u(-1, 1)}
			} else {
				d.Octaves = new(1 + rng.IntN(4))
			}
			if rng.IntN(3) == 0 {
				d.Region = &SculptRegion{Shape: "sphere", Pos: [3]float64{u(-0.5, 0.5), u(-0.5, 0.5), u(-0.5, 0.5)}, Radius: u(0.1, 0.6)}
				if rng.IntN(2) == 0 {
					d.Falloff = new(u(0.01, 0.3))
				}
			}
			ds = append(ds, d)
		}
		return ds
	}
	for i := range doc.Primitives {
		if doc.Primitives[i].Op != "paint" && rng.IntN(2) == 0 {
			doc.Primitives[i].Detail = layers()
		}
	}
	for g := range doc.Groups {
		if rng.IntN(2) == 0 {
			doc.Groups[g].Detail = layers()
		}
	}
}

// TestSculptDetailMatchesDense checks that the sparse extraction of sculpts with mesh detail, on primitives and on groups, mirrored and masked to regions, gives exactly the mesh the dense sweep of the whole grid gives: the bricks it skips and the primitives it drops cannot change a sample.
func TestSculptDetailMatchesDense(t *testing.T) {
	rng := rand.New(rand.NewPCG(71, 3))
	meshes, grouped, mirrored := 0, 0, 0
	for n := range 120 {
		doc := randomSculptDoc(rng, 16+rng.IntN(33))
		if n%2 == 1 {
			addRandomGroups(rng, &doc)
		}
		addRandomDetail(rng, &doc)
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			continue
		}
		want, wantBox, _, wantErr := densePolygonize(f)
		got, gotBox, gotErr := f.Polygonize()
		if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("sculpt %d: error %v, the dense sweep %v", n, gotErr, wantErr)
		}
		if !reflect.DeepEqual(got, want) || gotBox != wantBox {
			t.Fatalf("sculpt %d: %d vertices and %d triangles, the dense sweep %d and %d, or the same counts with different values", n, len(got.Positions), len(got.Indices)/3, len(want.Positions), len(want.Indices)/3)
		}
		if wantErr == nil {
			meshes++
			if len(doc.Groups) > 0 {
				grouped++
			}
			if doc.Mirror != "" {
				mirrored++
			}
		}
	}
	if meshes < 40 || grouped < 15 || mirrored < 10 {
		t.Fatalf("%d sculpts gave a mesh, %d with groups and %d mirrored, too few to compare", meshes, grouped, mirrored)
	}
}

// TestSculptDetailBoundsHoldTheSurface checks that every interval bound a brick takes holds the displaced distance at every sample in its ball, and that the sampled box holds the whole displaced surface: the grid's outer layer stays outside.
func TestSculptDetailBoundsHoldTheSurface(t *testing.T) {
	f := detailSculpt(t, `version: 1
resolution: 40
mirror: x
groups:
  - name: g
    detail:
      - {type: ridged, amplitude: 0.03, scale: 0.12}
primitives:
  - shape: sphere
    pos: [0.2, 0, 0]
    radius: 0.4
    detail:
      - {type: fbm, amplitude: 0.05, scale: 0.15, octaves: 4, seed: 3}
  - shape: box
    pos: [0, 0.5, 0]
    size: [0.3, 0.3, 0.3]
    group: g
    k: 0.05
`, 0)
	rng := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		c := [3]float64{rng.Float64()*1.6 - 0.8, rng.Float64()*1.6 - 0.6, rng.Float64()*1.6 - 0.8}
		r := rng.Float64() * 0.2
		var keep sculptKeep
		lo, hi := f.bound(c[0], c[1], c[2], r, &keep)
		for range 20 {
			p := c
			for k := range 3 {
				p[k] += (rng.Float64()*2 - 1) * r / math.Sqrt(3)
			}
			d := f.SDF(p[0], p[1], p[2])
			if d < lo || d > hi {
				t.Fatalf("SDF %v at %v outside the ball's bound [%v, %v]", d, p, lo, hi)
			}
			if dk := f.sdfOf(&keep, p[0], p[1], p[2]); dk != d {
				t.Fatalf("the kept primitives give %v at %v, the whole field %v", dk, p, d)
			}
		}
	}
	for _, i := range [2]int{0, f.nx} {
		for y := 0; y <= f.ny; y += 3 {
			for z := 0; z <= f.nz; z += 3 {
				if d := f.SDF(f.gridCoord(0, i), f.gridCoord(1, y), f.gridCoord(2, z)); d <= 0 {
					t.Fatalf("grid face sample at x index %d is inside (%v): the box clips the detail", i, d)
				}
			}
		}
	}
}

// TestSculptDetailMirrorSymmetric checks that a mirrored primitive's detail, evaluated in each half's own reflected frame, and a group's, folded at the plane, leave the field exactly symmetric.
func TestSculptDetailMirrorSymmetric(t *testing.T) {
	f := detailSculpt(t, `version: 1
resolution: 32
mirror: x
groups:
  - name: g
    detail:
      - {type: stripes, amplitude: 0.01, scale: 0.05, dir: [1, 1, 0]}
primitives:
  - shape: ellipsoid
    pos: [0.15, 0, 0]
    radii: [0.3, 0.2, 0.25]
    rot: [0.3, 0.5, 0.1]
    detail:
      - {type: fbm, amplitude: 0.02, scale: 0.1, seed: 4}
  - shape: sphere
    pos: [0.2, 0.25, 0]
    radius: 0.1
    group: g
`, 0)
	rng := rand.New(rand.NewPCG(8, 8))
	for range 20000 {
		x, y, z := rng.Float64()*1.2-0.6, rng.Float64()*1.2-0.6, rng.Float64()*1.2-0.6
		a, b := f.SDF(x, y, z), f.SDF(-x, y, z)
		if math.Abs(a-b) > 1e-12 {
			t.Fatalf("SDF at (%v, %v, %v) is %v, at its reflection %v", x, y, z, a, b)
		}
	}
	// The detail does move the surface.
	plain := detailSculpt(t, "version: 1\nresolution: 32\nmirror: x\nprimitives:\n  - shape: ellipsoid\n    pos: [0.15, 0, 0]\n    radii: [0.3, 0.2, 0.25]\n    rot: [0.3, 0.5, 0.1]\n", 0)
	moved := false
	for range 100 {
		x, y, z := rng.Float64()*0.6-0.3, rng.Float64()*0.4-0.2, rng.Float64()*0.4-0.2
		if f.primDistanceOf(0, nil, x, y, z) != plain.primDistanceOf(0, nil, x, y, z) {
			moved = true
		}
	}
	if !moved {
		t.Fatal("the detail does not move the ellipsoid's surface")
	}
}

// TestSculptDetailMirrorCentred checks that a mirrored primitive centred on the plane takes one pattern, its own side's reflected onto the other, rather than the higher of two patterns: on its own side the field is the unmirrored one's, and the stripes still cut into the surface as far as they raise it.
func TestSculptDetailMirrorCentred(t *testing.T) {
	const body = `version: 1
resolution: 32
%sprimitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.1
    detail:
      - {type: stripes, amplitude: 0.01, scale: 0.04, dir: [1, 0, 0]}
`
	plain := detailSculpt(t, fmt.Sprintf(body, ""), 0)
	mir := detailSculpt(t, fmt.Sprintf(body, "mirror: x\n"), 0)
	rng := rand.New(rand.NewPCG(3, 3))
	var lo, hi float64
	for range 20000 {
		x, y, z := rng.Float64()*0.12, rng.Float64()*0.24-0.12, rng.Float64()*0.24-0.12
		a, b := mir.primDistanceOf(0, nil, x, y, z), plain.primDistanceOf(0, nil, x, y, z)
		if a != b {
			t.Fatalf("mirrored field at (%v, %v, %v) is %v, the unmirrored %v", x, y, z, a, b)
		}
		if c := mir.primDistanceOf(0, nil, -x, y, z); c != a {
			t.Fatalf("mirrored field at (%v, %v, %v) is %v, at its reflection %v", x, y, z, a, c)
		}
		// The displacement against the bare sphere.
		dd := math.Sqrt(x*x+y*y+z*z) - 0.1 - a
		lo, hi = min(lo, dd), max(hi, dd)
	}
	if lo > -0.009 || hi < 0.009 {
		t.Fatalf("the stripes move the mirrored surface by [%v, %v], want both ways by about 0.01", lo, hi)
	}
}

// TestSculptDetailFollowsRepeatCopies checks that a repeat copy's detail is the authored primitive's moved, turned and scaled with the copy, region and stripe direction included, and that noise copies differ by their seeds.
func TestSculptDetailFollowsRepeatCopies(t *testing.T) {
	src := `version: 1
resolution: 32
primitives:
  - shape: box
    pos: [0.3, 0, 0]
    size: [0.2, 0.3, 0.1]
    repeat: {count: 3, rot: [0, 0, 1.2], pivot: [0, 0, 0], scale: 0.6, offset: [0, 0.1, 0]}
    detail:
      - type: %s
        amplitude: 0.01
        scale: 0.04
        %s
        region: {shape: sphere, pos: [0.05, 0.1, 0], radius: 0.08}
        falloff: 0.02
`
	f := detailSculpt(t, fmt.Sprintf(src, "stripes", "dir: [0, 1, 0]"), 0)
	if len(f.prims) != 3 {
		t.Fatalf("%d primitives, want 3 copies", len(f.prims))
	}
	rng := rand.New(rand.NewPCG(5, 5))
	disp := func(f *SculptField, i int, p [3]float64) float64 {
		return f.primDistanceOf(i, nil, p[0], p[1], p[2]) - evalPrim(&f.prims[i], p[0], p[1], p[2])
	}
	xf2 := &repeatXform{t: 1, geom: true, s: 0.6, rotated: true, r: sculptRotation([3]float64{0, 0, 1.2}), off: [3]float64{0, 0.1, 0}}
	nonzero := 0
	for range 2000 {
		p := [3]float64{0.3 + rng.Float64()*0.3 - 0.15, rng.Float64()*0.4 - 0.2, rng.Float64()*0.2 - 0.1}
		d0 := disp(f, 0, p)
		d2 := disp(f, 2, xf2.point(p))
		if math.Abs(d2-0.6*d0) > 1e-12 {
			t.Fatalf("copy 2's displacement at the mapped point is %v, want 0.6 x copy 0's %v", d2, d0)
		}
		if d0 != 0 {
			nonzero++
		}
	}
	if nonzero < 100 {
		t.Fatalf("only %d points inside the region moved", nonzero)
	}
	g := detailSculpt(t, fmt.Sprintf(src, "fbm", ""), 0)
	same, moved := 0, 0
	for range 200 {
		p := [3]float64{0.35 + rng.Float64()*0.04 - 0.02, 0.1 + rng.Float64()*0.04 - 0.02, rng.Float64()*0.04 - 0.02}
		d0 := disp(g, 0, p)
		if d0 == 0 {
			continue
		}
		moved++
		if math.Abs(d0-disp(g, 2, xf2.point(p))/0.6) < 1e-12 {
			same++
		}
	}
	if moved < 150 || same > 0 {
		t.Fatalf("%d of %d moved points carry the same noise on copies 0 and 2; the copies' seeds should differ", same, moved)
	}
}

// TestSculptSnapIgnoresDetail checks that a snap targets the base surface: the anchor lands where it lands without the target's detail.
func TestSculptSnapIgnoresDetail(t *testing.T) {
	body := `version: 1
resolution: 32
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
%s  - shape: sphere
    pos: [0, 0.6, 0]
    radius: 0.05
    snap: {}
`
	with := detailSculpt(t, fmt.Sprintf(body, "    detail:\n      - {type: ridged, amplitude: 0.02, scale: 0.06}\n"), 0)
	without := detailSculpt(t, fmt.Sprintf(body, ""), 0)
	if with.prims[1].pos != without.prims[1].pos {
		t.Fatalf("the snapped sphere sits at %v with the target's detail and %v without", with.prims[1].pos, without.prims[1].pos)
	}
	if math.Abs(with.prims[1].pos[1]-0.3) > 1e-6 {
		t.Fatalf("the snapped sphere sits at %v, want on the base sphere at y 0.3", with.prims[1].pos)
	}
}

// TestSculptDetailErrors checks that every invalid detail layer is a field error on its own line.
func TestSculptDetailErrors(t *testing.T) {
	head := "version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.3\n    detail:\n"
	for _, c := range []struct {
		name, layer, field, msg string
	}{
		{"no type", "      - {amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0]", "needs a type"},
		{"unknown type", "      - {type: waves, amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0].type", "unknown detail type"},
		{"unknown layer", "      - {type: fbm, layer: bump, amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0].layer", "unknown detail layer"},
		{"amplitude zero", "      - {type: fbm, amplitude: 0, scale: 0.1}", "primitives[0].detail[0].amplitude", "must be positive"},
		{"amplitude over half scale", "      - {type: fbm, amplitude: 0.06, scale: 0.1}", "primitives[0].detail[0].amplitude", "more than half the scale"},
		{"scale negative", "      - {type: fbm, amplitude: 0.01, scale: -0.1}", "primitives[0].detail[0].scale", "must be positive"},
		{"octaves on stripes", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], octaves: 2}", "primitives[0].detail[0].octaves", "no octaves"},
		{"octaves out of range", "      - {type: fbm, amplitude: 0.01, scale: 0.1, octaves: 7}", "primitives[0].detail[0].octaves", "between 1 and 6"},
		{"dir on fbm", "      - {type: fbm, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0]}", "primitives[0].detail[0].dir", "only stripes"},
		{"stripes without dir", "      - {type: stripes, amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0]", "needs dir"},
		{"zero dir", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [0, 0, 0]}", "primitives[0].detail[0].dir", "zero length"},
		{"falloff without region", "      - {type: fbm, amplitude: 0.01, scale: 0.1, falloff: 0.1}", "primitives[0].detail[0].falloff", "has no region"},
		{"falloff zero", "      - {type: fbm, amplitude: 0.01, scale: 0.1, falloff: 0, region: {shape: sphere, radius: 0.1}}", "primitives[0].detail[0].falloff", "must be positive"},
		{"region shape", "      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: torus, radius: 0.1}}", "primitives[0].detail[0].region.shape", "sphere, ellipsoid, capsule or box"},
		{"region key of another shape", "      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: sphere, radius: 0.1, size: [1, 1, 1]}}", "primitives[0].detail[0].region.size", "has no size"},
		{"region radius", "      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: sphere}}", "primitives[0].detail[0].region.radius", "must be positive"},
		{"not finite", "      - {type: fbm, amplitude: .nan, scale: 0.1}", "primitives[0].detail[0].amplitude", "finite"},
		{"too many", strings.Repeat("      - {type: fbm, amplitude: 0.01, scale: 0.1}\n", 5), "primitives[0].detail", "more than the 4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(head + c.layer + "\n")
			doc, ds := ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			_, err := CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled")
			}
			d := SculptDiagnostic("t.sculpt.yaml", data, err)
			if d.Field != c.field || !strings.Contains(d.Message, c.msg) || d.Line < 5 {
				t.Fatalf("got %s (field %q, line %d), want field %q mentioning %q", d.Message, d.Field, d.Line, c.field, c.msg)
			}
		})
	}
	// A paint has no detail, and a region takes no primitive-only key.
	data := []byte("version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.3\n  - shape: sphere\n    op: paint\n    color: '#ff0000'\n    radius: 0.1\n    detail:\n      - {type: fbm, amplitude: 0.01, scale: 0.1}\n")
	doc, _ := ParseSculpt("t.sculpt.yaml", data)
	if _, err := CompileSculpt(doc, 0); err == nil || SculptDiagnostic("t", data, err).Line != 9 {
		t.Fatalf("a paint with detail: %v", err)
	}
	if _, ds := ParseSculpt("t.sculpt.yaml", []byte(head+"      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: sphere, radius: 0.1, op: union}}\n")); len(ds) != 1 || ds[0].Line != 6 || ds[0].Code != diag.CodeSchema {
		t.Fatalf("a region with op: %v", ds)
	}
}

// TestSculptDetailUndersampled checks the warning about a mesh layer the grid cannot sample, on the layer's line, reported once for a repeated primitive, and its absence at a resolution that samples it.
func TestSculptDetailUndersampled(t *testing.T) {
	body := `version: 1
resolution: %d
primitives:
  - shape: sphere
    radius: 0.5
    repeat: {count: 3, offset: [0.2, 0, 0]}
    detail:
      - {type: fbm, amplitude: 0.004, scale: 0.04, octaves: 2}
`
	data := []byte(fmt.Sprintf(body, 48))
	f := detailSculpt(t, string(data), 0)
	ds := SculptDetailDiagnostics("t.sculpt.yaml", data, f)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptDetailUndersampled || ds[0].Line != 8 || !strings.Contains(ds[0].Fix, "set resolution to") {
		t.Fatalf("got %v, want one undersampled warning on line 8 naming a resolution", ds)
	}
	var res int
	if _, err := fmt.Sscanf(ds[0].Fix, "set resolution to %d", &res); err != nil {
		t.Fatal(err)
	}
	data = []byte(fmt.Sprintf(body, res))
	if ds := SculptDetailDiagnostics("t.sculpt.yaml", data, detailSculpt(t, string(data), 0)); len(ds) != 0 {
		t.Fatalf("at the resolution its fix names: %v", ds)
	}
}
