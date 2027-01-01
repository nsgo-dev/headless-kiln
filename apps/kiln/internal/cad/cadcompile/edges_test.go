package cadcompile

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func compileFinished(t *testing.T, src string) (*CompiledAssembly, []diag.Diagnostic) {
	t.Helper()
	doc, ds := cadcore.Parse("t.cad.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	asm, ds := Compile(doc)
	if asm == nil {
		t.Fatal(ds)
	}
	return asm, ds
}

const edgesModel = `
parts:
  - name: block
    primitive: box
    size: [4, 1, 3]
    ops:
      - {op: subtract, part: {primitive: cylinder, radius: 0.4, height: 4}}
  - {name: disc, primitive: cylinder, radius: 1, height: 0.5, on: block, pattern: {kind: linear, count: 2, step: [1.2, 0, 0]}}
  - {name: glass, primitive: box, size: [1, 1, 1], pos: [9, 0, 0], edges: false}
  - name: pair
    edges: {width: 0.1, segments: 1}
    parts:
      - {name: a, primitive: box, size: [1, 1, 1], pos: [0, 5, 0]}
      - {name: b, primitive: box, size: [1, 1, 1], pos: [3, 5, 0], edges: 0.01}
`

// TestEdges checks that one line finishes every part of a file and that parts and groups can say otherwise.
func TestEdges(t *testing.T) {
	plain, _ := compileFinished(t, "version: 1"+edgesModel)
	asm, ds := compileFinished(t, "version: 1\nedges: true"+edgesModel)
	if len(ds) > 0 || !asm.Watertight || !asm.FinishedEdges || plain.FinishedEdges {
		t.Fatalf("%v, watertight %v", ds, asm.Watertight)
	}
	faces := map[string]int{}
	for i, p := range asm.Parts {
		faces[p.Name] = len(p.Mesh.Faces)
		if want := p.Name != "glass"; p.Mesh.Finished != want {
			t.Errorf("part %s: finished %v", p.Name, p.Mesh.Finished)
		}
		if want := strings.HasPrefix(p.Name, "pair"); plain.Parts[i].Mesh.Finished != want {
			t.Errorf("part %s without the file's edges: finished %v", p.Name, plain.Parts[i].Mesh.Finished)
		}
		if a, b := p.Bounds, plain.Parts[i].Bounds; a.Max.Sub(b.Max).Len() > 1e-2 || a.Min.Sub(b.Min).Len() > 1e-2 {
			t.Errorf("part %s: bounds %v, want %v", p.Name, a, b)
		}
	}
	// A box of one-segment bevels has 6 faces, 12 strips and 8 corners.
	if faces["glass"] != 6 || faces["pair.a"] != 26 {
		t.Errorf("faces %v", faces)
	}
}

// TestEdgesRoundSegments checks that a file that finishes its edges gives a wide disc more sides than a pin, and one that does not the counts it always had.
func TestEdgesRoundSegments(t *testing.T) {
	const parts = "\nparts:\n  - {name: disc, primitive: cylinder, radius: 1, height: 0.2}\n  - {name: pin, primitive: cylinder, radius: 0.05, height: 1}\n  - {name: six, primitive: cylinder, radius: 0.5, height: 1, segments: 6, pos: [3, 0, 0]}\n"
	count := func(asm *CompiledAssembly, i int) int {
		n := 0
		for _, f := range asm.Parts[i].Mesh.Faces {
			if f.Tag == "sides" {
				n++
			}
		}
		return n
	}
	plain, _ := compileFinished(t, "version: 1"+parts)
	fine, _ := compileFinished(t, "version: 1\nedges: true"+parts)
	if a, b := count(plain, 0), count(plain, 1); a != 32 || b != 32 {
		t.Errorf("without edges: %d and %d sides", a, b)
	}
	if a, b, c := count(fine, 0), count(fine, 1), count(fine, 2); a < 48 || b > 32 || b < 16 || c != 6 {
		t.Errorf("with edges: %d, %d and %d sides", a, b, c)
	}
}

// TestEdgesTooWide asks for bevels wider than a bored plate has room for: they narrow to what fits instead of being given up.
func TestEdgesTooWide(t *testing.T) {
	for _, w := range []string{"0.3", "0.6", "10"} {
		asm, ds := compileFinished(t, "version: 1\nedges: {width: "+w+"}\nparts:\n  - name: plate\n    primitive: box\n    size: [1, 0.2, 1]\n    ops: [{op: subtract, part: {primitive: cylinder, radius: 0.4, height: 2}}]\n")
		if v := asm.Parts[0].Mesh.CheckTopology().Volume; len(ds) > 0 || !asm.Watertight || v > 0.097 {
			t.Errorf("width %s: %v, volume %g", w, ds, v)
		}
	}
}

// TestEdgesOnTool checks that an edges entry on a tool, which no finished part comes from, is reported once however many parts the tool cuts.
func TestEdgesOnTool(t *testing.T) {
	_, ds := compileFinished(t, "version: 1\nedges: true\nparts:\n  - name: pair\n    parts:\n      - {name: a, primitive: box}\n      - {name: b, primitive: box, pos: [3, 0, 0]}\n    ops:\n      - {op: subtract, part: {name: slot, primitive: box, size: [9, 0.2, 0.2], pattern: {kind: linear, count: 2, step: [0, 0.4, 0]}, edges: false}}\n")
	if len(ds) != 1 || ds[0].Code != diag.CodeCADNoEffect || ds[0].Severity != diag.Warning || ds[0].Line != 9 {
		t.Errorf("got %v, want one cad-no-effect warning on line 9", ds)
	}
}

// TestEdgesErrors checks what an edges entry refuses.
func TestEdgesErrors(t *testing.T) {
	for _, v := range []string{"0", "2", "-0.1", "{width: 0}", "{segments: 40}", "{share: 0.1, width: 1}", "[1]", "{size: 1}", "{share: nope}"} {
		doc, ds := cadcore.Parse("t.cad.yaml", []byte("version: 1\nedges: "+v+"\nparts:\n  - {primitive: box}\n"))
		if len(ds) == 0 {
			_, ds = Compile(doc)
		}
		if !diag.HasErrors(ds) || ds[0].Line != 2 {
			t.Errorf("edges: %s gives %v", v, ds)
		}
	}
}

// TestEdgesBareWidth checks that a bare number too large for a share is a width in a file of small units, and that the error about one in metres gives the line that is.
func TestEdgesBareWidth(t *testing.T) {
	const box = "version: 1\nunits: %s\nedges: %s\nparts:\n  - {name: a, primitive: box, size: [40, 20, 30]}\n"
	volume := func(edges string) float64 {
		asm, ds := compileFinished(t, fmt.Sprintf(box, "mm", edges))
		if len(ds) > 0 {
			t.Fatalf("edges: %s gives %v", edges, ds)
		}
		return asm.Parts[0].Mesh.CheckTopology().Volume
	}
	if a, b := volume("0.4"), volume("{width: 0.4}"); a != b {
		t.Errorf("a bare 0.4 leaves %g, a width of 0.4 %g", a, b)
	}
	for _, c := range [][2]string{{"m", "0.4"}, {"mm", "{share: 0.4}"}} {
		doc, ds := cadcore.Parse("t.cad.yaml", fmt.Appendf(nil, box, c[0], c[1]))
		if len(ds) == 0 {
			_, ds = Compile(doc)
		}
		if !diag.HasErrors(ds) || !strings.Contains(ds[0].Fix, "edges: {width: 0.4}") {
			t.Errorf("edges: %s in %s gives %v", c[1], c[0], ds)
		}
	}
}

// TestGearDefaults checks the gear a CAD file gets without asking, and that keys and an own bevel turn its finish off.
func TestGearDefaults(t *testing.T) {
	const gear = "version: 1\nparts:\n  - {name: g, primitive: gear, teeth: 20, module: 2, thickness: 8, bore: 5%s}\n"
	tags := func(extra string) map[string]int {
		asm, ds := compileFinished(t, strings.Replace(gear, "%s", extra, 1))
		if len(ds) > 0 || !asm.Watertight {
			t.Fatalf("%s: %v", extra, ds)
		}
		n := map[string]int{}
		for _, f := range asm.Parts[0].Mesh.Faces {
			n[f.Tag]++
		}
		return n
	}
	if n := tags(""); n["chamfer"] == 0 || n["sides"] < 20*20 {
		t.Errorf("default gear: %v", n)
	}
	for _, off := range []string{", chamfer: 0", ", chamfer: false"} {
		if n := tags(off); n["chamfer"] != 0 {
			t.Errorf("%s: %v", off, n)
		}
	}
	if n := tags(", chamfer: 0, rootFillet: 0, flankSegments: 4"); n["sides"] > 20*12 {
		t.Errorf("plain gear: %v", n)
	}
	tags(", ops: [{op: bevel, edges: [top_rim, bottom_rim], width: 0.35}]")
}

// TestGearChamferUnasked checks where a gear takes a chamfer nobody asked for: not when an op of a group, template or part round it bevels it later or when it cuts as a tool, but whenever nothing else finishes it. An explicit chamfer always wins.
func TestGearChamferUnasked(t *testing.T) {
	const gear = "primitive: gear, teeth: 20, module: 2, thickness: 8.5, bore: 5%s"
	const bevel = "{op: bevel, edges: [top_rim, bottom_rim], width: 0.1}"
	for _, tc := range []struct {
		name, src         string
		chamfer, explicit bool
	}{
		{"subtract", "parts:\n  - {name: p, primitive: box, size: [60, 8, 60], ops: [{op: subtract, part: {" + gear + "}}]}\n", false, true},
		{"intersect", "parts:\n  - {name: p, primitive: box, size: [60, 8, 60], ops: [{op: intersect, part: {" + gear + "}}]}\n", false, true},
		{"in a cutter", "parts:\n  - {name: p, primitive: box, size: [60, 8, 60], ops: [{op: subtract, part: {primitive: cylinder, radius: 8, height: 9, ops: [{op: union, part: {" + gear + "}}]}}]}\n", false, true},
		{"group", "parts:\n  - {name: p, parts: [{" + gear + "}], ops: [" + bevel + "]}\n", false, true},
		{"world", "parts:\n  - {name: p, parts: [{" + gear + "}], ops: [{op: bevel, edges: [top_rim, bottom_rim], width: 0.1, frame: world}]}\n", false, true},
		{"template", "templates:\n  wheel:\n    parts: [{name: g, " + gear + "}]\nparts:\n  - {name: p, use: wheel, ops: [" + bevel + "]}\n", false, true},
		{"union then bevel", "parts:\n  - {name: p, primitive: cylinder, radius: 8, height: 14, ops: [{op: union, part: {" + gear + "}}, " + bevel + "]}\n", false, false},
		{"bevel then union", "parts:\n  - {name: p, primitive: cylinder, radius: 8, height: 14, ops: [" + bevel + ", {op: union, part: {" + gear + "}}]}\n", true, true},
		{"group and its neighbour", "parts:\n  - {name: q, parts: [{primitive: box}], ops: [{op: bevel, width: 0.1}]}\n  - {name: p, parts: [{" + gear + "}]}\n", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			volume := func(chamfer string) (float64, int) {
				asm, ds := compileFinished(t, "version: 1\n"+strings.Replace(tc.src, "%s", chamfer, 1))
				if diag.HasErrors(ds) {
					t.Fatal(ds)
				}
				return asm.Volume, asm.Triangles
			}
			v, n := volume("")
			want, wantN := volume(", chamfer: " + strconv.FormatBool(tc.chamfer))
			if v != want || n != wantN {
				t.Errorf("volume %g of %d triangles, want %g of %d", v, n, want, wantN)
			}
			if tc.explicit {
				if asked, _ := volume(", chamfer: 0.2"); asked == v {
					t.Error("an explicit chamfer changes nothing")
				}
			}
		})
	}
}

// TestBevelRoundChamferedGear bevels the rims of a hub that a gear with a chamfer of its own is part of: the hub's rims and feet are bevelled, the gear's chamfer stays as it was built, and a warning says so.
func TestBevelRoundChamferedGear(t *testing.T) {
	const segments = 48
	build := func(bevel string) (tags map[string]int, ds []diag.Diagnostic) {
		asm, ds := compileFinished(t, "version: 1\nparts:\n  - {name: p, primitive: cylinder, radius: 8, height: 14, segments: "+strconv.Itoa(segments)+", ops: [{op: union, part: {primitive: gear, teeth: 20, module: 2, thickness: 8.5, bore: 5, chamfer: 0.2}}"+bevel+"]}\n")
		if asm == nil || !asm.Watertight {
			t.Fatalf("not a closed solid: %v", ds)
		}
		tags = map[string]int{}
		for _, f := range asm.Parts[0].Mesh.Faces {
			tags[f.Tag]++
		}
		return tags, ds
	}
	plain, ds := build("")
	if len(ds) > 0 || plain["chamfer"] == 0 || plain["bevel"] != 0 {
		t.Fatalf("faces %v with %v before the bevel", plain, ds)
	}
	got, ds := build(", {op: bevel, edges: [top_rim, bottom_rim], width: 0.3}")
	if len(ds) != 1 || ds[0].Code != diag.CodeCADEdgesSkipped {
		t.Errorf("diagnostics %v, want one that names the edges left out", ds)
	}
	// Both ends of the hub and both circles where it leaves the gear.
	if got["chamfer"] != plain["chamfer"] || got["bevel"] < 4*segments {
		t.Errorf("%d faces of the gear's chamfer and %d of the bevel, want %d and at least %d", got["chamfer"], got["bevel"], plain["chamfer"], 4*segments)
	}
}

// askedContext counts how often it is asked whether it is done, which it is after left times.
type askedContext struct {
	context.Context
	left, asked atomic.Int64
}

func (c *askedContext) Err() error {
	if c.asked.Add(1) > c.left.Load() {
		return context.Canceled
	}
	return nil
}

// TestEdgesCancelled checks that a compile cancelled while it finishes its one part stops there and returns nothing.
func TestEdgesCancelled(t *testing.T) {
	doc, ds := cadcore.Parse("t.cad.yaml", []byte("version: 1\nedges: true\nparts:\n  - name: plate\n    primitive: box\n    size: [1, 0.2, 1]\n    ops: [{op: subtract, part: {primitive: cylinder, radius: 0.3, height: 2}}]\n"))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	run := func(left int64) (*CompiledAssembly, int64) {
		ctx := &askedContext{Context: t.Context()}
		ctx.left.Store(left)
		asm, _ := CompileWith(doc, CompileOptions{Context: ctx})
		return asm, ctx.asked.Load()
	}
	asm, all := run(1 << 40)
	if asm == nil {
		t.Fatal("no model")
	}
	// The last few questions come after finishing.
	for left := all / 2; left < all-6; left++ {
		if asm, asked := run(left); asm != nil || asked > left+6 {
			t.Errorf("cancelled after %d of %d: %v, asked %d times", left, all, asm != nil, asked)
		}
	}
}
