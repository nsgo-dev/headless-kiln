package cadcompile

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

const (
	tray = "{name: w, primitive: cylinder, radius: .6, height: .2, ops: [{op: subtract, part: {primitive: cylinder, radius: .5, height: .2, move: [0, .1, 0]}}]}"
	box  = "{name: w, primitive: box, size: [1.4, .2, .9], ops: [{op: subtract, part: {primitive: box, size: [1.26, .2, .76], move: [0, .1, 0]}}]}"
	slab = "{name: w, primitive: box, size: [2, .1, 2]}"
)

// TestHeapCoversItsGround looks down on heaps in a hollow and on a flat top: each is watertight, keeps to its room and shows pieces alone.
func TestHeapCoversItsGround(t *testing.T) {
	for _, c := range []struct {
		name, parts   string
		radius, deep  float64
		low, high, at float64
		min, max      int
	}{
		{"coal in a tray", tray + ", {name: c, heap: {on: w, size: .06}}", .5, .5, 0, .25, 0, 300, 700},
		{"coal in a long tray", box + ", {name: c, heap: {on: w, size: .09}}", .63, .38, 0, .3, 0, 250, 600},
		{"rubble on a slab", slab + ", {name: c, heap: {on: w, size: .1, width: 1}}", .5, .5, .05, .42, 0, 120, 300},
		{"coal on a paving", slab + ", {name: p, cover: {on: w, face: top, form: stone, size: [.3, .2]}}, {name: c, heap: {on: p, size: .1, width: 1}}", .5, .5, .05, .5, 0, 120, 300},
		{"pebbles beside the middle", slab + ", {name: c, heap: {on: w, form: stone, size: .08, width: .8, at: [.5, 0]}}", .4, .4, .05, .36, .5, 120, 300},
	} {
		t.Run(c.name, func(t *testing.T) {
			ps := compileCover(t, c.parts)
			if len(ps) < c.min || len(ps) > c.max {
				t.Errorf("%d pieces, want %d to %d", len(ps), c.min, c.max)
			}
			bvh, top := make([]*cadcore.TriBVH, len(ps)), math.Inf(-1)
			for i, p := range ps {
				bvh[i] = cadcore.BuildMeshBVH(p.Mesh)
				for _, v := range p.Mesh.Verts {
					top = max(top, v.Y)
					if x, z := v.X-c.at, v.Z; math.Abs(x) > c.radius+.015 || math.Abs(z) > c.deep+.015 || c.deep == c.radius && math.Hypot(x, z) > c.radius+.015 {
						t.Fatalf("%s reaches %.3g, %.3g from the middle, over %.3g, %.3g", p.Name, x, z, c.radius, c.deep)
					}
				}
			}
			if top < c.low || top > c.high {
				t.Errorf("it rises to %.3g, want %.3g to %.3g", top, c.low, c.high)
			}
			core, rays := 0, 0
			for x := -.7; x < .7; x += .031 {
				for z := -.7; z < .7; z += .031 {
					if math.Hypot(x, z) > .7 {
						continue
					}
					best, on := math.Inf(-1), 0
					for i, b := range bvh {
						if h := b.Raycast(cadcore.Vec3{X: c.at + x*c.radius, Y: 2, Z: z * c.deep}, cadcore.Vec3{Y: -1}, 0, 4); h.Hit && h.Point.Y > best {
							best, on = h.Point.Y, i
						}
					}
					if rays++; math.IsInf(best, 0) || strings.HasSuffix(ps[on].Name, "_core") {
						core++
					}
				}
			}
			if share := float64(core) / float64(rays); share > .02 {
				t.Errorf("the core shows through over %.1f %% of the heap", 100*share)
			}
		})
	}
}

// TestHeapMaterials lays a bed of embers: its first material lies in the middle, its last at the edge and under all of it, and the seed alone moves the pieces.
func TestHeapMaterials(t *testing.T) {
	bed := func(rest string) []CompiledPart {
		return compileCover(t, tray+", {name: c, heap: {on: w, size: .06, materials: [a, b, c], order: middle"+rest+"}}")
	}
	ps := bed("")
	sum, n := map[string]float64{}, map[string]float64{}
	for _, p := range ps {
		if strings.HasSuffix(p.Name, "_core") {
			if p.Material != "c" {
				t.Errorf("the core is made of %s", p.Material)
			}
			continue
		}
		m := p.Mesh.Bounds().Center()
		sum[p.Material] += math.Hypot(m.X, m.Z)
		n[p.Material]++
	}
	if a, b, c := sum["a"]/n["a"], sum["b"]/n["b"], sum["c"]/n["c"]; !(a < b-.05 && b < c-.05) {
		t.Errorf("the materials lie %.3g, %.3g and %.3g from the middle", a, b, c)
	}
	again, other := bed(""), bed(", seed: 1")
	for i := range ps {
		if ps[i].Mesh.Verts[0] != again[i].Mesh.Verts[0] {
			t.Fatal("the same heap differs")
		}
	}
	if ps[1].Mesh.Verts[0] == other[1].Mesh.Verts[0] {
		t.Error("another seed gives the same heap")
	}
}

func TestHeapErrors(t *testing.T) {
	for _, c := range []struct{ part, want string }{
		{"{name: c, heap: {on: x, size: .1}}", `"x" not found`},
		{"{name: c, heap: {on: w}}", "heap needs size"},
		{"{name: c, heap: {size: .1}}", "heap needs on"},
		{"{name: c, heap: {on: w, size: 3}}", "no room"},
		{"{name: c, heap: {on: w, size: .001}}", "larger size"},
		{"{name: c, heap: {on: w, size: .1, width: 1, at: [5, 0]}}", "nothing of"},
		{"{name: c, heap: {on: w, size: .1, materials: [z]}}", "unknown material"},
		{"{name: c, heap: {on: w, size: .1, form: coal}}", "chunk, stone"},
		{"{name: c, heap: {on: w, size: .1, jitter: 2}}", "0 to 1"},
	} {
		doc, ds := cadcore.Parse("t.cad.yaml", []byte("version: 1\nparts: ["+slab+", "+c.part+"]\n"))
		if len(ds) == 0 {
			_, ds = Compile(doc)
		}
		if !strings.Contains(diagText(ds), c.want) {
			t.Errorf("%s: want %q, got %s", c.part, c.want, diagText(ds))
		}
	}
}
