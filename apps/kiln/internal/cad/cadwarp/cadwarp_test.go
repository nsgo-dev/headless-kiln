package cadwarp_test

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func compile(t *testing.T, src string) (*cadcompile.CompiledAssembly, []diag.Diagnostic) {
	t.Helper()
	doc, ds := cadcore.Parse("w.cad.yaml", []byte("version: 1\n"+src))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	asm, ds := cadcompile.Compile(doc)
	return asm, ds
}

func built(t *testing.T, src string) *cadcompile.CompiledAssembly {
	t.Helper()
	asm, ds := compile(t, src)
	for _, d := range ds {
		if d.Severity == diag.Error {
			t.Fatalf("%v", d)
		}
	}
	return asm
}

func part(t *testing.T, asm *cadcompile.CompiledAssembly, name string) *cadcompile.CompiledPart {
	t.Helper()
	for i := range asm.Parts {
		if asm.Parts[i].Name == name {
			return &asm.Parts[i]
		}
	}
	t.Fatalf("no part %s", name)
	return nil
}

func wide(v math3d.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)}
}

// shed is a wall with a hole through it, a door leaf on it with a thin strap on that, a beam, shingles and a gear.
const shed = `
edges: true
parts:
  - name: wall
    primitive: box
    size: [4, 3, 0.3]
    move: [0, 1.5, 0]
    ops: [{op: subtract, part: {primitive: cylinder, radius: 0.4, height: 1, axis: z, move: [1.2, 0.3, 0]}}]
  - {name: leaf, primitive: box, size: [1, 2, 0.06], move: [-0.8, 1.2, 0.19]}
  - {name: strap, primitive: box, size: [0.9, 0.08, 0.02], move: [-0.8, 1.6, 0.235], edges: false}
  - {name: beam, primitive: box, width: 0.15, from: [-2, 2.9, 0.2], to: [2, 2.9, 0.2]}
  - {name: slope, primitive: box, size: [4.2, 0.06, 1.6], rotDeg: [40, 0, 0], move: [0, 3.2, 0.5]}
  - {name: tiles, cover: {on: slope, form: scale, size: [0.3, 0.25]}}
  - {name: wheel, primitive: gear, teeth: 12, module: 0.03, thickness: 0.05, move: [1.2, 2.2, 0.3]}
`

// TestWarpKeepsPartsWhole bends a shed as far as each step goes: every part stays closed and crosses itself nowhere, no triangle turns over, a hole stays open and a thin strap stays as far off the door as it was.
func TestWarpKeepsPartsWhole(t *testing.T) {
	straight := built(t, shed)
	for _, w := range []string{
		"{taper: 2}", "{taper: 0.3}", "{swell: 1.6}", "{swell: 0.4}", "{sag: 1.5}", "{sag: 2, whole: true}", "{sag: 1, axis: z, whole: true}",
		"{bend: 60}", "{bend: -60, dir: z}", "{bend: 90, axis: x, dir: z}", "{twist: 90}", "{twist: -40, axis: x}",
		"{bend: [[0, 0, 0], [0.1, 1.5, 0], [-0.03, 3, 0.08], [0.05, 4, 0]]}",
		"{taper: 1.24}, {swell: 0.94}, {sag: 0.62}, {bend: 8}, {twist: 6}",
	} {
		t.Run(w, func(t *testing.T) {
			asm := built(t, "warp: ["+w+"]"+shed)
			if !asm.Watertight || len(asm.Parts) != len(straight.Parts) {
				t.Fatalf("watertight %v with %d parts of %d", asm.Watertight, len(asm.Parts), len(straight.Parts))
			}
			for i := range asm.Parts {
				p, q := &asm.Parts[i], &straight.Parts[i]
				if p.Topology.Genus != q.Topology.Genus {
					t.Errorf("%s has genus %d, had %d", p.Name, p.Topology.Genus, q.Topology.Genus)
				}
				if p.Straight == nil {
					t.Fatalf("%s is not bent", p.Name)
				}
				was := p.Straight.Triangulate(p.Material)
				for g, tp := range p.Triangulate() {
					for k := 0; k < len(tp.Mesh.Indices); k += 3 {
						a, b, c := tp.Mesh.Indices[k], tp.Mesh.Indices[k+1], tp.Mesh.Indices[k+2]
						var v, o, w [3]cadcore.Vec3
						for e, k := range [3]uint32{a, b, c} {
							v[e], o[e] = wide(tp.Mesh.Positions[k]), wide(was[g].Mesh.Positions[k])
						}
						face := v[1].Sub(v[0]).Cross(v[2].Sub(v[0]))
						// What the warp makes of a little of the triangle round its middle.
						mid := o[0].Add(o[1]).Add(o[2]).Scale(1. / 3)
						for e := range w {
							w[e] = p.Carry(mid.Lerp(o[e], .01))
						}
						want := w[1].Sub(w[0]).Cross(w[2].Sub(w[0]))
						if area := face.Len(); area > 1e-7 && face.Dot(want) < 0 {
							t.Fatalf("a triangle of %s looks the other way: %v %v %v, was %v %v %v", p.Name, v[0], v[1], v[2], o[0], o[1], o[2])
						}
					}
				}
			}
			leaf := cadcore.NewSpatialMesh(part(t, asm, "leaf").Mesh)
			strap := part(t, asm, "strap")
			const thick, sunk = .02, .005
			for _, f := range strap.Straight.Faces {
				for _, v := range f.Verts {
					if p := strap.Straight.Verts[v]; p.Z < .235 {
						q := strap.Mesh.Verts[v]
						if d := leaf.ClosestPoint(q).Sub(q).Len(); d > sunk+thick {
							t.Fatalf("the strap's back is %.4f from the door's face at %v", d, p)
						}
					} else if d := leaf.ClosestPoint(strap.Mesh.Verts[v]).Sub(strap.Mesh.Verts[v]).Len(); d < .2*(thick-sunk) {
						t.Fatalf("the strap's front is %.4f off the door at %v", d, p)
					}
				}
			}
		})
	}
}

// TestWarpKeepsGaps lays thin plates on a board and bends both, mildly and hard: each plate stays as far off it as it was, within a tenth of its thickness.
func TestWarpKeepsGaps(t *testing.T) {
	const thick, gap = .03, .01
	board := fmt.Sprintf(`
parts:
  - {name: board, primitive: box, size: [4, 3, 0.1], move: [0, 1.5, 0]}
  - {name: long, primitive: box, size: [3.6, 0.2, %[1]g], move: [0, 2.5, %[2]g]}
  - {name: tall, primitive: box, size: [0.15, 2.7, %[1]g], move: [1.4, 1.5, %[2]g]}
  - {name: small, primitive: box, size: [0.3, 0.3, %[1]g], move: [-1, 1, %[2]g]}
`, thick, .05+gap+thick/2)
	for _, w := range []string{"{sag: 0.6}", "{bend: 25}", "{twist: 20}", "{taper: 1.3}, {swell: 0.9}", "{taper: 1.24}, {swell: 0.94}, {sag: 0.62}, {bend: 8}, {twist: 6}"} {
		asm := built(t, "warp: ["+w+"]"+board)
		on := cadcore.NewSpatialMesh(part(t, asm, "board").Mesh)
		for _, name := range []string{"long", "tall", "small"} {
			p := part(t, asm, name)
			for i, v := range p.Straight.Verts {
				want := v.Z - .05
				// A turn or a taper of the two widens the gap as it widens them.
				x, y, z := at(p, v)
				scale := x.Cross(y).Dot(z) / x.Cross(y).Len()
				if d := on.ClosestPoint(p.Mesh.Verts[i]).Sub(p.Mesh.Verts[i]).Len(); math.Abs(d-want*scale) > .1*thick {
					t.Errorf("%s: %s is %.4f off the board at %v, was %.4f", w, name, d, v, want)
					break
				}
			}
		}
	}
}

func at(p *cadcompile.CompiledPart, v cadcore.Vec3) (x, y, z cadcore.Vec3) {
	const h = 1e-5
	d := func(a cadcore.Vec3) cadcore.Vec3 {
		return p.Carry(v.Add(a.Scale(h))).Sub(p.Carry(v.Sub(a.Scale(h)))).Scale(1 / (2 * h))
	}
	return d(cadcore.Vec3{X: 1}), d(cadcore.Vec3{Y: 1}), d(cadcore.Vec3{Z: 1})
}

// TestWarpTooFar holds what folds a part to an error that names the step and a value that compiles.
func TestWarpTooFar(t *testing.T) {
	post := "\nparts: [{name: post, primitive: box, size: [1, 3, 1], move: [0, 1.5, 0]}]\n"
	for _, c := range []struct{ step, value string }{{"bend", "340"}, {"bend", "-340"}, {"sag", "4"}, {"taper", "-1"}, {"swell", "0"}} {
		_, ds := compile(t, "warp: [{"+c.step+": "+c.value+"}]"+post)
		if len(ds) != 1 || !strings.Contains(ds[0].Message, "folds over itself") || !strings.Contains(ds[0].Fix, c.step+": ") {
			t.Fatalf("%s %s: %v", c.step, c.value, ds)
		}
		_, fix, _ := strings.Cut(ds[0].Fix, c.step+": ")
		fix, _, _ = strings.Cut(fix, ",")
		var v float64
		if _, err := fmt.Sscan(fix, &v); err != nil {
			t.Fatal(err)
		}
		built(t, fmt.Sprintf("warp: [{%s: %g}]%s", c.step, .99*v+.01*map[string]float64{"taper": 1, "swell": 1}[c.step], post))
	}
	_, ds := compile(t, "warp: [{bend: [[0, 0, 0], [3, 1, 0], [-3, 2, 0], [0, 3, 0]]}]"+post)
	if len(ds) != 1 || !strings.Contains(ds[0].Fix, "of their way to the side") {
		t.Errorf("a zigzag: %v", ds)
	}
	for _, c := range []struct{ warp, want string }{
		{"{bend: 400}", "up to 350"}, {"{sag: 1, axis: y}", "span across"}, {"{bend: 9, dir: y}", "other axes"}, {"{bend: [[0, 0, 0], [0, 0, 1]]}", "no further along"},
	} {
		if _, ds := compile(t, "warp: ["+c.warp+"]"+post); len(ds) != 1 || !strings.Contains(ds[0].Message, c.want) {
			t.Errorf("%s: %v, want %q", c.warp, ds, c.want)
		}
	}
}

// TestWarpBendIsSquare bends a chimney by its centre line: the slab on top stays flat and square to the line, and the pot stands upright on it.
func TestWarpBendIsSquare(t *testing.T) {
	asm := built(t, `
edges: false
parts:
  - name: stack
    move: [2, 0, 1]
    warp: [{bend: [[0, 0, 0], [-0.3, 1.4, 0], [0, 2.8, 0], [0.5, 4.2, 0]]}]
    parts:
      - {name: shaft, primitive: box, size: [0.5, 4, 0.5], move: [0, 2, 0]}
      - {name: slab, primitive: box, size: [0.8, 0.1, 0.8], move: [0, 4.05, 0]}
      - {name: pot, primitive: cylinder, radius: 0.1, height: 0.1, move: [0, 4.15, 0]}
  - {name: bird, primitive: box, size: [0.1, 0.1, 0.1], on: stack}
`)
	slab := part(t, asm, "stack.slab")
	corner := func(x, y, z float64) cadcore.Vec3 {
		for i, v := range slab.Straight.Verts {
			if v.Sub(cadcore.Vec3{X: 2 + x, Y: y, Z: 1 + z}).Len() < 1e-9 {
				return slab.Mesh.Verts[i]
			}
		}
		t.Fatalf("no corner %g %g %g", x, y, z)
		return cadcore.Vec3{}
	}
	a, b, c, up := corner(-.4, 4.1, -.4), corner(.4, 4.1, -.4), corner(-.4, 4.1, .4), corner(-.4, 4, -.4)
	across, side, high := b.Sub(a), c.Sub(a), a.Sub(up)
	if math.Abs(across.Len()-.8) > 1e-3 || math.Abs(side.Len()-.8) > 1e-3 || math.Abs(across.Norm().Dot(side.Norm())) > 1e-3 || math.Abs(across.Norm().Dot(high.Norm())) > .05 {
		t.Errorf("the slab is no slab: %v %v %v", across, side, high)
	}
	if across.Norm().Y > -.1 {
		t.Errorf("the slab stays level: %v", across)
	}
	foot := part(t, asm, "stack.shaft").Bounds.Min.Y
	if math.Abs(foot) > 1e-9 {
		t.Errorf("the foot moved to %g", foot)
	}
	top := max(part(t, asm, "stack.pot").Bounds.Max.Y, slab.Bounds.Max.Y)
	if y := part(t, asm, "bird").Bounds.Min.Y; math.Abs(y-top) > .01 {
		t.Errorf("the bird stands at %g on a stack of %g", y, top)
	}
}

// TestWarpSagLeavesUpright hangs a house with a chimney of its own at the end of its roof: the slab on the chimney stays level, as the sill beside it does not.
func TestWarpSagLeavesUpright(t *testing.T) {
	asm := built(t, `
warp: [{sag: 0.8, axis: x}]
parts:
  - {name: house, primitive: box, size: [5, 4, 3], move: [0, 2, 0]}
  - {name: sill, primitive: box, size: [0.6, 0.1, 0.6], move: [-2, 4.05, 1]}
  - name: stack
    move: [-2, 0, 0]
    warp: [{swell: 0.8}]
    parts: [{name: slab, primitive: box, size: [0.6, 0.1, 0.6], move: [0, 4.05, 0]}, {name: shaft, primitive: box, size: [0.4, 4, 0.4], move: [0, 2, 0]}]
`)
	if s := part(t, asm, "stack.slab").Bounds.Size().Y; s > .101 || s < .08 {
		t.Errorf("the slab is %g high, was .1", s)
	}
	if s := part(t, asm, "sill").Bounds.Size().Y; s < .2 {
		t.Errorf("the sill does not follow the roof: %g high", s)
	}
}

// TestWarpOnlyCutsLongEdges holds small parts to the triangles they have, and the file without a warp to the parts it had.
func TestWarpOnlyCutsLongEdges(t *testing.T) {
	plain, asm := built(t, shed), built(t, "warp: [{sag: 0.5}, {bend: 8}]"+shed)
	for i := range asm.Parts {
		p, q := &asm.Parts[i], &plain.Parts[i]
		if q.Carry != nil || q.Straight != nil {
			t.Errorf("%s is warped without a warp", q.Name)
		}
		size := q.Bounds.Size()
		if small := max(size.X, size.Y, size.Z) < .35; small && p.Topology.Triangles > q.Topology.Triangles+q.Topology.Triangles/20 {
			t.Errorf("%s went from %d triangles to %d", p.Name, q.Topology.Triangles, p.Topology.Triangles)
		}
	}
	if asm.Triangles > 4*plain.Triangles {
		t.Errorf("%d triangles, %d straight", asm.Triangles, plain.Triangles)
	}
	// A gear keeps its shape.
	a, b := part(t, plain, "wheel").Mesh, part(t, asm, "wheel").Mesh
	for i := range a.Verts {
		if d, e := a.Verts[i].Sub(a.Verts[0]).Len(), b.Verts[i].Sub(b.Verts[0]).Len(); math.Abs(d-e) > 1e-9 {
			t.Fatalf("the gear is %g across at a place, was %g", e, d)
		}
	}
}

// TestWarpCarriesPivots turns and repeats a warped group: its copies are alike, its wheel turns on a hub that went along, round, and the same file with +Z up gives the same model.
func TestWarpCarriesPivots(t *testing.T) {
	const cart = `
  - name: cart
    move: [3, 0, 0]
    rotDeg: [0, 90, 0]
    warp: [{sag: 0.4, axis: x, whole: true}, {taper: 1.3}]
    pattern: {kind: linear, count: 2, step: [0, 0, 5]}
    parts:
      - {name: bed, primitive: box, size: [4, 0.2, 1], move: [0, 1, 0]}
      - {name: wheel, primitive: cylinder, radius: 0.5, height: 0.1, axis: z, move: [0, 1, 0.6]}
motion: {tracks: [{part: wheel, spin: z}]}
`
	asm := built(t, "parts:"+cart)
	a, b := part(t, asm, "cart.bed_0"), part(t, asm, "cart.bed_1")
	for i := range a.Mesh.Verts {
		if d := b.Mesh.Verts[i].Sub(a.Mesh.Verts[i]).Sub(cadcore.Vec3{Z: 5}).Len(); d > 1e-9 {
			t.Fatalf("the copies differ by %g", d)
		}
	}
	wheel := part(t, asm, "cart.wheel_0")
	mid := wheel.Bounds.Center()
	// Hung on the side of the cart it leans with that, but stays the wheel it was.
	for i, v := range wheel.Mesh.Verts {
		if a, b := v.Sub(wheel.Mesh.Verts[0]).Len(), wheel.Straight.Verts[i].Sub(wheel.Straight.Verts[0]).Len(); math.Abs(a-b) > 1e-9 {
			t.Fatalf("the wheel is %g across at a place, was %g", a, b)
		}
	}
	if math.Abs(mid.Y-.6) > 1e-3 {
		t.Errorf("the wheel hangs at %g, not .4 lower", mid.Y)
	}
	hub := false
	for _, n := range asm.Nodes.Nodes {
		hub = hub || strings.Contains(n.Name, "wheel") && math.Abs(n.Origin[1]-mid.Y) < 1e-3 && math.Abs(n.Origin[2]-mid.Z) < 1e-3
	}
	if !hub {
		t.Errorf("no node on the hub at %v: %+v", mid, asm.Nodes.Nodes)
	}
}

// TestWarpUpZ writes one model with either axis up.
func TestWarpUpZ(t *testing.T) {
	y := built(t, "warp: [{taper: 1.2}, {sag: 0.3, axis: x}, {bend: 10, dir: x}, {twist: 15}]\nparts: [{name: a, primitive: box, size: [3, 2, 1], move: [0, 1, 0.5]}]\n")
	z := built(t, "up: z\nwarp: [{taper: 1.2}, {sag: 0.3, axis: x}, {bend: 10, dir: x}, {twist: 15}]\nparts: [{name: a, primitive: box, size: [3, 1, 2], move: [0, -0.5, 1]}]\n")
	a, b := y.Parts[0], z.Parts[0]
	for i := range a.Straight.Verts {
		best := math.Inf(1)
		for k := range b.Straight.Verts {
			if a.Straight.Verts[i].Sub(b.Straight.Verts[k]).Len() < 1e-9 {
				best = min(best, a.Mesh.Verts[i].Sub(b.Mesh.Verts[k]).Len())
			}
		}
		if best > 1e-9 {
			t.Fatalf("they differ by %g at %v", best, a.Straight.Verts[i])
		}
	}
}

// TestWarpGoesBack takes every corner of a bent shed with a chimney of its own back to where it was, by the warp as a file carries it.
func TestWarpGoesBack(t *testing.T) {
	asm := built(t, "warp: [{taper: 1.24}, {swell: 0.94}, {sag: 0.62}, {bend: 8}, {twist: 6}]"+shed+`
  - name: stack
    move: [-1.9, 0, -0.5]
    warp: [{swell: 0.8}, {bend: [[0, 0, 0], [-0.2, 1.5, 0], [0, 3, 0], [0.2, 4.2, 0]]}]
    parts: [{name: shaft, primitive: box, size: [0.5, 4.2, 0.5], move: [0, 2.1, 0]}]
`)
	for i := range asm.Parts {
		p := &asm.Parts[i]
		if p.Name == "wheel" {
			if p.Warp != nil {
				t.Error("the gear, which keeps its shape, carries a warp")
			}
			continue
		}
		raw, err := json.Marshal(p.Warp)
		if err != nil {
			t.Fatal(err)
		}
		var path cadwarp.Path
		if err := json.Unmarshal(raw, &path); err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
		for k, v := range p.Mesh.Verts {
			if got, ok := path.Back(v); !ok || got.Sub(p.Straight.Verts[k]).Len() > 1e-4 {
				t.Fatalf("%s: %v goes back to %v, %t, was at %v", p.Name, v, got, ok, p.Straight.Verts[k])
			}
		}
	}
	for _, raw := range []string{`[{}]`, `[{"frame":[[0,0,0],[1,0,0],[0,1,0],[0,0,1]],"up":7,"steps":[{}]}]`, `[{"frame":[[0,0,0],[1,0,0],[0,1,0],[0,0,0]],"up":1,"steps":[{}]}]`} {
		var path cadwarp.Path
		if json.Unmarshal([]byte(raw), &path) == nil {
			t.Errorf("%s is taken for a warp", raw)
		}
	}
}

// TestWarpLeansWithoutSlant widens a house upward: the chimney at its end leans out with the wall, its slab square on it and its foot flat on the ground.
func TestWarpLeansWithoutSlant(t *testing.T) {
	asm := built(t, `
warp: [{taper: 1.5}]
parts:
  - {name: house, primitive: box, size: [5, 4, 3], move: [0, 2, 0]}
  - name: stack
    move: [-2, 0, 0]
    warp: [{swell: 0.9}]
    parts: [{name: slab, primitive: box, size: [0.6, 0.1, 0.6], move: [0, 4.05, 0]}, {name: shaft, primitive: box, size: [0.4, 4, 0.4], move: [0, 2, 0]}]
`)
	slab, shaft := part(t, asm, "stack.slab"), part(t, asm, "stack.shaft")
	x, y, _ := at(slab, cadcore.Vec3{X: -2, Y: 4.05})
	if c := x.Norm().Dot(y.Norm()); math.Abs(c) > .02 {
		t.Errorf("the slab is slanted: %v %v", x, y)
	}
	if x.Norm().Y < .1 {
		t.Errorf("the slab does not lean with the wall: %v", x)
	}
	for k, v := range shaft.Straight.Verts {
		if v.Y < 1e-9 && math.Abs(shaft.Mesh.Verts[k].Y) > 1e-9 {
			t.Errorf("the foot leaves the ground by %g", shaft.Mesh.Verts[k].Y)
		}
	}
}

// TestWarpAgrees holds a few corners of a warped box to their place on every architecture.
func TestWarpAgrees(t *testing.T) {
	asm := built(t, "warp: [{taper: 1.24}, {swell: 0.94}, {sag: 0.62}, {bend: 8}, {twist: 6}]\nparts: [{name: a, primitive: box, size: [4, 3, 2], move: [0, 1.5, 0]}]\n")
	p := asm.Parts[0]
	got := p.Carry(cadcore.Vec3{X: 1, Y: 2, Z: .5})
	want := cadcore.Vec3{X: 1.185588, Y: 1.580884, Z: .501237}
	if got.Sub(want).Len() > 1e-4 {
		t.Errorf("%.6f %.6f %.6f", got.X, got.Y, got.Z)
	}
	if p.Topology.Triangles != 1960 {
		t.Errorf("%d triangles", p.Topology.Triangles)
	}
}

// TestWarpLeavesRoomRound lays shingles round a bent chimney: none of them is in it, and the roof is covered up to it on the hollow side as well.
func TestWarpLeavesRoomRound(t *testing.T) {
	asm := built(t, `
parts:
  - {name: roof, primitive: box, size: [4, 0.1, 3], move: [0, 2, 0]}
  - name: stack
    warp: [{bend: [[0, 0, 0], [-0.5, 2, 0], [0, 4, 0]]}]
    parts: [{name: shaft, primitive: box, size: [0.4, 4, 0.4], move: [0, 2, 0]}]
  - {name: tiles, cover: {on: roof, form: plate, size: [0.2, 0.2], except: [stack]}}
`)
	shaft := cadcore.NewSpatialMesh(part(t, asm, "stack.shaft").Mesh)
	near := math.Inf(1)
	for i := range asm.Parts {
		p := &asm.Parts[i]
		if !strings.HasPrefix(p.Name, "tiles") {
			continue
		}
		mid := p.Bounds.Center()
		if d := mid.Sub(shaft.ClosestPoint(mid)).Len(); mid.X > -.3 && math.Abs(mid.Z) < .15 {
			near = min(near, d-p.Bounds.Size().X/2)
		}
	}
	if near > .05 {
		t.Errorf("the nearest tile on the hollow side is %.3f off the chimney", near)
	}
}

// TestWarpKeepsJoints bends a frame with what holds it together, drawn true and made by hand: every nail stays on the board it holds, whole.
func TestWarpKeepsJoints(t *testing.T) {
	const frame = `
joints: true
materials: {oak_wood: {texture: wood}, steel: {color: '#9a9ca0', metallic: 1, roughness: 0.4}}
parts:
  - {name: beam, material: oak_wood, primitive: box, size: [4, 0.3, 0.1], move: [0, 2, 0]}
  - {name: boards, material: oak_wood, primitive: box, size: [0.25, 2.2, 0.04], move: [0, 1.1, 0.07], pattern: {kind: linear, count: 7, step: [0.55, 0, 0], center: true}}
  - {name: plate, material: steel, primitive: box, size: [0.3, 0.3, 0.02], move: [0, 0.3, 0.1]}
`
	for _, by := range []string{"", "handmade: 2\n"} {
		plain, asm := built(t, by+frame), built(t, "warp: [{sag: 0.5}, {bend: 15}, {twist: 20}]\n"+by+frame)
		found := false
		for i := range plain.Parts {
			p, q := &plain.Parts[i], &asm.Parts[i]
			if !strings.Contains(p.Name, "nails") && !strings.Contains(p.Name, "screws") {
				continue
			}
			found = true
			off := func(asm *cadcompile.CompiledAssembly, v cadcore.Vec3) float64 {
				best := math.Inf(1)
				for k := range asm.Parts {
					if o := &asm.Parts[k]; o.Material == "oak_wood" {
						best = min(best, cadcore.NewSpatialMesh(o.Mesh).ClosestPoint(v).Sub(v).Len())
					}
				}
				return best
			}
			for v := 0; v < len(p.Mesh.Verts); v += 7 {
				if a, b := off(plain, p.Mesh.Verts[v]), off(asm, q.Mesh.Verts[v]); math.Abs(a-b) > .003 {
					t.Fatalf("%q: a corner of %s is %.4f off the wood, was %.4f", by, p.Name, b, a)
				}
				w := (v + 1) % len(p.Mesh.Verts)
				if a, b := p.Mesh.Verts[v].Sub(p.Mesh.Verts[w]).Len(), q.Mesh.Verts[v].Sub(q.Mesh.Verts[w]).Len(); a < .02 && math.Abs(a-b) > 1e-6 {
					t.Fatalf("%q: a nail of %s changed its shape", by, p.Name)
				}
			}
		}
		if !found {
			t.Fatalf("no nails or screws in %d parts", len(plain.Parts))
		}
	}
}

// TestWarpSaysWhatItCovers lifts a wall behind the board that hangs off its eave: the window in it, in view before, is named, and nothing is while it stays clear.
func TestWarpSaysWhatItCovers(t *testing.T) {
	const wall = `
parts:
  - {name: wall, primitive: box, size: [4, 3.2, 0.2], move: [0, 1.6, 0]}
  - {name: window, primitive: box, size: [1, 0.6, 0.06], move: [0, 2.3, 0.1]}
  - {name: eave, primitive: box, size: [4, 0.6, 0.05], move: [0, 3, 0.6]}
  - {name: back, primitive: box, size: [4, 0.1, 0.5], move: [0, 3.2, -0.35]}
`
	for sag, want := range map[string]int{"-1": 1, "-0.1": 0} {
		_, ds := compile(t, "warp: [{sag: "+sag+", axis: z}]"+wall)
		n := 0
		for _, d := range ds {
			if d.Code == diag.CodeCADCovered && d.Object == "window" && strings.Contains(d.Message, `"eave"`) {
				n++
			} else {
				t.Errorf("sag %s: %v", sag, d)
			}
		}
		if n != want {
			t.Errorf("sag %s: %d warnings of the window, want %d: %v", sag, n, want, ds)
		}
	}
}

// TestWarpCoversOneSide sags a narrow post between two blocks, which then stand beside it: it is still in view from the front and the back, so nothing is said.
func TestWarpCoversOneSide(t *testing.T) {
	_, ds := compile(t, `
warp: [{sag: 0.5, axis: x}]
parts:
  - {name: floor, primitive: box, size: [2, 0.1, 0.5], move: [0, 0.05, 0]}
  - {name: post, primitive: box, size: [0.06, 0.4, 0.1], move: [0, 1.25, 0]}
  - {name: left, primitive: box, size: [0.4, 0.9, 0.4], move: [-0.8, 0.55, 0]}
  - {name: right, primitive: box, size: [0.4, 0.9, 0.4], move: [0.8, 0.55, 0]}
`)
	for _, d := range ds {
		if d.Code == diag.CodeCADCovered {
			t.Error(d)
		}
	}
}
