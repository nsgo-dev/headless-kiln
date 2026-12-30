package cadcompile

import (
	"strings"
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
	if n := tags(""); n["bevel"] == 0 || n["sides"] < 20*20 {
		t.Errorf("default gear: %v", n)
	}
	for _, off := range []string{", chamfer: 0", ", chamfer: false"} {
		if n := tags(off); n["bevel"] != 0 {
			t.Errorf("%s: %v", off, n)
		}
	}
	if n := tags(", chamfer: 0, rootFillet: 0, flankSegments: 4"); n["sides"] > 20*12 {
		t.Errorf("plain gear: %v", n)
	}
	tags(", ops: [{op: bevel, edges: [top_rim, bottom_rim], width: 0.35}]")
}
