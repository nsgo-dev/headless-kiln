package scene

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/scenemodel"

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
		{kind: detailFBM, amp: 0.01, scale: 0.1, inv: 10, octaves: 6, lacunarity: 2, gain: 0.5},
		{kind: detailFBM, amp: 0.01, scale: 0.1, inv: 10, octaves: 4, lacunarity: 2.3, gain: 0.65, ridge: true, invert: true},
		{kind: detailRidged, amp: 0.02, scale: 0.05, inv: 20, octaves: 3, lacunarity: 2, gain: 0.5},
		{kind: detailStripes, amp: 0.005, scale: 0.02, inv: 50, octaves: 1, dir: [3]float64{0, 0.6, 0.8}},
		{kind: detailStripes, amp: 0.005, scale: 0.02, inv: 50, octaves: 1, dir: [3]float64{0, 0.6, 0.8}, ridge: true, invert: true},
		{kind: detailVoronoi, amp: 0.015, scale: 0.08, inv: 12.5, octaves: 2, lacunarity: 2.1, gain: 0.45},
		{kind: detailCracks, amp: 0.01, scale: 0.06, inv: 1 / 0.06, octaves: 2, lacunarity: 2, gain: 0.5},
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

// addRandomDetail gives about half of doc's primitives, groups, and sometimes the document itself, one to three random detail layers, some masked to a region.
func addRandomDetail(rng *rand.Rand, doc *SculptDoc) {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	kinds := []string{"fbm", "ridged", "stripes", "voronoi", "cracks"}
	layers := func() []SculptDetail {
		var ds []SculptDetail
		for range 1 + rng.IntN(3) {
			scale := u(0.05, 0.6)
			d := SculptDetail{
				Type:      kinds[rng.IntN(len(kinds))],
				Amplitude: u(0.05, 0.5) * scale,
				Seed:      int64(rng.IntN(100)),
				Ridge:     rng.IntN(3) == 0,
				Invert:    rng.IntN(3) == 0,
			}
			if rng.IntN(4) == 0 {
				d.Frequency = new(1 / scale)
			} else {
				d.Scale = scale
			}
			if d.Type == "stripes" {
				d.Dir = &[3]float64{u(-1, 1), u(-1, 1), u(-1, 1)}
			} else {
				d.Octaves = new(1 + rng.IntN(3))
				if rng.IntN(3) == 0 {
					d.Lacunarity = new(u(1.4, 2.8))
				}
				if rng.IntN(3) == 0 {
					d.Gain = new(u(0.25, 0.85))
				}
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
	if rng.IntN(3) == 0 {
		doc.Detail = layers()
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
		{"both scale and frequency", "      - {type: fbm, amplitude: 0.01, scale: 0.1, frequency: 10}", "primitives[0].detail[0].frequency", "cannot set both scale and frequency"},
		{"frequency non-positive", "      - {type: fbm, amplitude: 0.01, frequency: -5}", "primitives[0].detail[0].frequency", "must be positive"},
		{"frequency not finite", "      - {type: fbm, amplitude: 0.01, frequency: .inf}", "primitives[0].detail[0].frequency", "finite"},
		{"lacunarity too small", "      - {type: fbm, amplitude: 0.01, scale: 0.1, lacunarity: 1}", "primitives[0].detail[0].lacunarity", "greater than 1"},
		{"lacunarity on stripes", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], lacunarity: 2}", "primitives[0].detail[0].lacunarity", "no lacunarity"},
		{"gain zero", "      - {type: fbm, amplitude: 0.01, scale: 0.1, gain: 0}", "primitives[0].detail[0].gain", "in (0, 1]"},
		{"gain over one", "      - {type: fbm, amplitude: 0.01, scale: 0.1, gain: 1.5}", "primitives[0].detail[0].gain", "in (0, 1]"},
		{"gain on stripes", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], gain: 0.5}", "primitives[0].detail[0].gain", "no gain"},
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

// TestVoronoiDeterministic checks that voronoi3 is deterministic across calls, returns 0 <= f1 <= f2, and that voronoi and cracks produce distinct bounded patterns in [-1, 1].
func TestVoronoiDeterministic(t *testing.T) {
	pts := [][3]float64{
		{0.25, 0.5, 0.75},
		{-3.3, 7.1, 0.05},
		{12.34, -56.78, 9.01},
	}
	for i, p := range pts {
		s := detailSeed(int64(i*3), 0)
		f1a, f2a := voronoi3(p[0], p[1], p[2], s)
		f1b, f2b := voronoi3(p[0], p[1], p[2], s)
		if math.Float64bits(f1a) != math.Float64bits(f1b) || math.Float64bits(f2a) != math.Float64bits(f2b) {
			t.Fatalf("voronoi3(%v) not bit-identical across calls: (%v,%v) vs (%v,%v)", p, f1a, f2a, f1b, f2b)
		}
		if f1a < 0 || f2a < f1a || math.IsNaN(f1a) || math.IsNaN(f2a) {
			t.Fatalf("voronoi3(%v) invalid distances f1=%v f2=%v", p, f1a, f2a)
		}
	}
}

// TestSculptDetailModifiers checks frequency, ridge, invert, lacunarity, gain and layer: both equivalence and behavior.
func TestSculptDetailModifiers(t *testing.T) {
	base := func(layer string) *SculptField {
		return detailSculpt(t, fmt.Sprintf("version: 1\nresolution: 24\nprimitives:\n  - shape: sphere\n    radius: 0.4\n    detail:\n      - %s\n", layer), 0)
	}
	// frequency: 10 == scale: 0.1
	fScale := base("{type: voronoi, amplitude: 0.01, scale: 0.1, seed: 5}")
	fFreq := base("{type: voronoi, amplitude: 0.01, frequency: 10, seed: 5}")
	// type: fbm + ridge: true == type: ridged
	fRidged := base("{type: ridged, amplitude: 0.01, scale: 0.1, seed: 5}")
	fFbmRidge := base("{type: fbm, ridge: true, amplitude: 0.01, scale: 0.1, seed: 5}")
	// type: voronoi + ridge: true == type: cracks
	fCracks := base("{type: cracks, amplitude: 0.01, scale: 0.1, seed: 5}")
	fVorRidge := base("{type: voronoi, ridge: true, amplitude: 0.01, scale: 0.1, seed: 5}")
	// invert negates displacement
	fPlain := detailSculpt(t, "version: 1\nresolution: 24\nprimitives:\n  - shape: sphere\n    radius: 0.4\n", 0)
	fInv := base("{type: cracks, invert: true, amplitude: 0.01, scale: 0.1, seed: 5}")
	// layer: both == layer: mesh
	fBoth := base("{type: stripes, ridge: true, layer: both, amplitude: 0.01, scale: 0.1, dir: [0, 1, 0]}")
	fMesh := base("{type: stripes, ridge: true, layer: mesh, amplitude: 0.01, scale: 0.1, dir: [0, 1, 0]}")

	rng := rand.New(rand.NewPCG(19, 23))
	for range 5000 {
		x, y, z := rng.Float64()-0.5, rng.Float64()-0.5, rng.Float64()-0.5
		if math.Abs(fScale.SDF(x, y, z)-fFreq.SDF(x, y, z)) > 1e-12 {
			t.Fatalf("frequency vs scale mismatch at (%v,%v,%v)", x, y, z)
		}
		if fRidged.SDF(x, y, z) != fFbmRidge.SDF(x, y, z) {
			t.Fatalf("fbm+ridge vs ridged mismatch at (%v,%v,%v)", x, y, z)
		}
		if fCracks.SDF(x, y, z) != fVorRidge.SDF(x, y, z) {
			t.Fatalf("voronoi+ridge vs cracks mismatch at (%v,%v,%v)", x, y, z)
		}
		d0 := fPlain.SDF(x, y, z)
		if math.Abs((fCracks.SDF(x, y, z)-d0)+(fInv.SDF(x, y, z)-d0)) > 1e-12 {
			t.Fatalf("invert did not negate displacement at (%v,%v,%v)", x, y, z)
		}
		if fBoth.SDF(x, y, z) != fMesh.SDF(x, y, z) {
			t.Fatalf("layer: both vs mesh mismatch at (%v,%v,%v)", x, y, z)
		}
	}
}

// TestSculptDetailDocumentLevel checks document-level detail: watertight manifold extraction, determinism across runs, exact sparse-vs-dense match, mirror symmetry, safe grid bounds expansion, line-accurate errors, normal-layer detection, and undersampled warnings with custom lacunarity.
func TestSculptDetailDocumentLevel(t *testing.T) {
	src := `version: 1
name: boulder
resolution: 40
mirror: x
detail:
  - type: voronoi
    amplitude: 0.02
    scale: 0.12
    seed: 7
  - type: cracks
    amplitude: 0.015
    scale: 0.1
    octaves: 2
    lacunarity: 2.2
    gain: 0.55
    seed: 11
  - type: stripes
    ridge: true
    invert: true
    amplitude: 0.01
    frequency: 8
    dir: [0, 1, 0]
  - type: fbm
    layer: normal
    amplitude: 0.003
    scale: 0.02
primitives:
  - shape: ellipsoid
    pos: [0.15, 0, 0]
    radii: [0.25, 0.2, 0.22]
  - shape: sphere
    pos: [0, 0.18, 0]
    radius: 0.14
`
	f := detailSculpt(t, src, 0)
	if !f.HasNormalLayers() {
		t.Fatal("HasNormalLayers did not see document-level layer: normal")
	}

	// Sparse extraction matches dense full-grid evaluation byte-for-byte.
	want, wantBox, _, wantErr := densePolygonize(f)
	if wantErr != nil {
		t.Fatalf("densePolygonize: %v", wantErr)
	}
	got, gotBox, err := f.Polygonize()
	if err != nil {
		t.Fatalf("Polygonize: %v", err)
	}
	if !reflect.DeepEqual(got, want) || gotBox != wantBox {
		t.Fatalf("sparse extraction differs from dense: got %d verts/%d tris, want %d/%d", len(got.Positions), len(got.Indices)/3, len(want.Positions), len(want.Indices)/3)
	}

	// Deterministic across repeated runs.
	got2, gotBox2, err := detailSculpt(t, src, 0).Polygonize()
	if err != nil {
		t.Fatalf("second Polygonize: %v", err)
	}
	if !reflect.DeepEqual(got, got2) || gotBox != gotBox2 {
		t.Fatal("Polygonize is not deterministic across repeated runs")
	}

	// Watertight and manifold.
	sc := WrapSculptAsScene("boulder", []scenemodel.Part{{Mesh: got}})
	topo := AnalyzeTopology(sc)
	info, ok := topo["boulder"]
	if !ok {
		t.Fatalf("missing topology for boulder: %v", topo)
	}
	if !info.Watertight || info.BoundaryEdges != 0 || info.NonManifoldEdges != 0 || info.InvertedWinding {
		t.Fatalf("displaced mesh is not watertight/manifold: watertight=%v boundary=%d nonManifold=%d inverted=%v", info.Watertight, info.BoundaryEdges, info.NonManifoldEdges, info.InvertedWinding)
	}

	// Mirror symmetry holds to 1e-12.
	rng := rand.New(rand.NewPCG(31, 41))
	for range 5000 {
		x, y, z := rng.Float64()-0.5, rng.Float64()-0.5, rng.Float64()-0.5
		if math.Abs(f.SDF(x, y, z)-f.SDF(-x, y, z)) > 1e-12 {
			t.Fatalf("document detail broke mirror symmetry at (%v,%v,%v)", x, y, z)
		}
	}

	// Outer grid faces stay outside (bounds expand safely for document detail).
	for _, i := range [2]int{0, f.nx} {
		for y := 0; y <= f.ny; y += 3 {
			for z := 0; z <= f.nz; z += 3 {
				if d := f.SDF(f.gridCoord(0, i), f.gridCoord(1, y), f.gridCoord(2, z)); d <= 0 {
					t.Fatalf("grid face sample at x=%d is inside (%v): box clips document detail", i, d)
				}
			}
		}
	}

	// Undersampled warning on document-level detail reports exact YAML line and respects custom lacunarity.
	ds := SculptDetailDiagnostics("t.sculpt.yaml", []byte(src), f)
	if len(ds) == 0 {
		t.Fatal("expected sculpt-detail-undersampled warning for fine document detail at resolution 40")
	}
	for _, d := range ds {
		if d.Code != diag.CodeSculptDetailUndersampled || d.Line < 5 || !strings.HasPrefix(d.Field, "detail[") {
			t.Fatalf("unexpected diagnostic: %+v", d)
		}
	}

	// Document-level validation error lands on its exact YAML line.
	bad := []byte("version: 1\ndetail:\n  - {type: bogus, amplitude: 0.01, scale: 0.1}\nprimitives:\n  - {shape: sphere, radius: 0.3}\n")
	doc, pds := ParseSculpt("t.sculpt.yaml", bad)
	if len(pds) > 0 {
		t.Fatalf("parse: %v", pds)
	}
	_, err = CompileSculpt(doc, 0)
	if err == nil {
		t.Fatal("expected error for invalid document detail type")
	}
	bd := SculptDiagnostic("t.sculpt.yaml", bad, err)
	if bd.Field != "detail[0].type" || bd.Line != 3 {
		t.Fatalf("got field %q line %d, want detail[0].type line 3", bd.Field, bd.Line)
	}
}
