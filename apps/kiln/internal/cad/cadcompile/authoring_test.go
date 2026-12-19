package cadcompile

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// mustCompile compiles src and fails the test on any error diagnostic.
func mustCompile(t *testing.T, src string) *CompiledAssembly {
	t.Helper()
	asm, ds := compileSrc(t, src)
	if diag.HasErrors(ds) || asm == nil {
		t.Fatalf("compile: %+v\n%s", ds, src)
	}
	return asm
}

// sortedVerts returns every part's vertices rounded to 1e-9 and sorted, so two builds of one solid compare equal whatever their vertex order.
func sortedVerts(asm *CompiledAssembly) []cadcore.Vec3 {
	var vs []cadcore.Vec3
	r := func(x float64) float64 { return math.Round(x*1e9) / 1e9 }
	for _, p := range asm.Parts {
		for _, v := range p.Mesh.Verts {
			vs = append(vs, cadcore.Vec3{X: r(v.X) + 0, Y: r(v.Y) + 0, Z: r(v.Z) + 0})
		}
	}
	slices.SortFunc(vs, func(a, b cadcore.Vec3) int {
		return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z))
	})
	return vs
}

// TestUpZReadsTheFileStoodUp builds pairs of parts written once with +Z up and once with kiln's +Y up: each pair must give the same solid.
func TestUpZReadsTheFileStoodUp(t *testing.T) {
	cases := []struct{ name, zUp, yUp string }{
		{"box size and move", "{primitive: box, size: [4, 2, 0.4], move: [1, 2, 3]}", "{primitive: box, size: [4, 0.4, 2], move: [1, 3, -2]}"},
		{"rotation about z", "{primitive: box, size: [2, 1, 0.5], rotDeg: [0, 0, 30]}", "{primitive: box, size: [2, 0.5, 1], rotDeg: [0, 30, 0]}"},
		{"rotation about y", "{primitive: box, size: [2, 1, 0.5], rotDeg: [0, 40, 0]}", "{primitive: box, size: [2, 0.5, 1], rotDeg: [0, 0, -40]}"},
		{"cylinder along up", "{primitive: cylinder, radius: 0.5, height: 2, segments: 8}", "{primitive: cylinder, radius: 0.5, height: 2, segments: 8}"},
		{"cylinder along y", "{primitive: cylinder, axis: y, radius: 0.5, height: 2, segments: 8}", "{primitive: cylinder, axis: z, radius: 0.5, height: 2, segments: 8, mirror: z}"},
		{"mirror y", "{primitive: cone, radius: 0.5, height: 1, segments: 6, rotDeg: [90, 0, 0], mirror: y}", "{primitive: cone, radius: 0.5, height: 1, segments: 6, rotDeg: [90, 0, 0], mirror: z}"},
		{"align on y", "{primitive: box, size: [1, 2, 3], align: {y: {anchor: min, to: 1}}}", "{primitive: box, size: [1, 3, 2], align: {z: {anchor: max, to: -1}}}"},
		{"radial pattern about up", "{primitive: box, size: [0.2, 0.2, 0.2], pattern: {kind: radial, count: 3, radius: 1}}", "{primitive: box, size: [0.2, 0.2, 0.2], pattern: {kind: radial, count: 3, radius: 1}}"},
		{"grid pattern", "{primitive: box, size: [0.2, 0.2, 0.2], pattern: {kind: grid, count: [2, 3, 1], step: [1, 1, 0], center: true}}", "{primitive: box, size: [0.2, 0.2, 0.2], pattern: {kind: grid, count: [2, 1, 3], step: [1, 0, -1], center: true}}"},
		{"bevel region", "{primitive: box, size: [2, 2, 1], ops: [{op: bevel, width: 0.1, edges: {select: all, minY: 0.5}}]}", "{primitive: box, size: [2, 1, 2], ops: [{op: bevel, width: 0.1, edges: {select: all, maxZ: -0.5}}]}"},
		{"face selector axis", "{primitive: box, size: [2, 2, 1], ops: [{op: extrude, distance: 0.5, faces: {axis: -y}}]}", "{primitive: box, size: [2, 1, 2], ops: [{op: extrude, distance: 0.5, faces: {axis: +z}}]}"},
		{"loft and sweep keep coordinates", "{primitive: sweep, profile: [[0, 0], [0.1, 0], [0, 0.1]], path: [[0, 0, 0], [0, 1, 0], [0, 1, 1]]}", "{primitive: sweep, profile: [[0, 0], [0.1, 0], [0, 0.1]], path: [[0, 0, 0], [0, 0, -1], [0, 1, -1]]}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			z := mustCompile(t, "version: 1\nup: z\nparts:\n  - "+tc.zUp+"\n")
			y := mustCompile(t, "version: 1\nparts:\n  - "+tc.yUp+"\n")
			if !slices.Equal(sortedVerts(z), sortedVerts(y)) {
				t.Errorf("up: z %s and +Y up %s differ:\n%v\n%v", tc.zUp, tc.yUp, sortedVerts(z), sortedVerts(y))
			}
			if math.Abs(z.Volume-y.Volume) > 1e-9 {
				t.Errorf("volumes differ: %g and %g", z.Volume, y.Volume)
			}
		})
	}
}

// TestUpZPlacesOnAndAligns seats and aligns a part on a signed axis face of a Z-up file.
func TestUpZPlacesOnAndAligns(t *testing.T) {
	asm := mustCompile(t, `version: 1
up: z
parts:
  - {name: base, primitive: box, size: [2, 2, 1]}
  - {name: back, primitive: box, size: [1, 1, 1], on: {target: base, face: +y}}
  - {name: lid, primitive: box, size: [1, 1, 1], on: base}
`)
	// kiln frame: file +y is -Z and file +z is +Y.
	if b := asm.Parts[1].Bounds; math.Abs(b.Max.Z-(-1)) > 1e-9 {
		t.Errorf("part on the base's +y face spans z %g..%g in kiln's frame, want max -1", b.Min.Z, b.Max.Z)
	}
	if b := asm.Parts[2].Bounds; math.Abs(b.Min.Y-0.5) > 1e-9 {
		t.Errorf("part on the base's top spans y %g..%g in kiln's frame, want min 0.5", b.Min.Y, b.Max.Y)
	}
}

// TestPrimitiveAxis lays cylinders, cones and pipes along x and z, with their ends no longer top and bottom faces.
func TestPrimitiveAxis(t *testing.T) {
	for _, prim := range []string{"cylinder", "cone", "pipe"} {
		for _, ax := range []string{"x", "z"} {
			asm := mustCompile(t, fmt.Sprintf("version: 1\nparts:\n  - {primitive: %s, axis: %s, height: 2, segments: 12}\n", prim, ax))
			p := asm.Parts[0]
			size := p.Bounds.Size()
			long := map[string]float64{"x": size.X, "z": size.Z}[ax]
			if math.Abs(long-2) > 1e-9 || math.Abs(size.Y-2) < 1e-9 {
				t.Errorf("%s axis %s: bounds %v, want height 2 along %s", prim, ax, size, ax)
			}
			for _, f := range p.Mesh.Faces {
				if f.Tag == "top" || f.Tag == "bottom" {
					t.Errorf("%s axis %s: an end face is still tagged %s", prim, ax, f.Tag)
					break
				}
			}
		}
	}
	_, ds := compileSrc(t, "version: 1\nparts:\n  - {primitive: sphere, axis: x}\n")
	if !diag.HasErrors(ds) {
		t.Error("axis on a sphere compiles")
	}
}

// TestPatternGridAndPoints repeats a part on a grid and at listed offsets.
func TestPatternGridAndPoints(t *testing.T) {
	grid := mustCompile(t, "version: 1\nparts:\n  - {primitive: box, size: [0.1, 0.1, 0.1], pattern: {kind: grid, count: [3, 1, 2], step: [1, 5, 2], center: true}}\n")
	if len(grid.Parts) != 6 {
		t.Fatalf("grid made %d parts, want 6", len(grid.Parts))
	}
	if b := grid.Bounds; math.Abs(b.Min.X+1.05) > 1e-9 || math.Abs(b.Max.Z-1.05) > 1e-9 || math.Abs(b.Max.Y-0.05) > 1e-9 {
		t.Errorf("grid bounds %v..%v", b.Min, b.Max)
	}
	pts := mustCompile(t, "version: 1\nparts:\n  - {primitive: box, size: [0.1, 0.1, 0.1], pattern: {kind: points, points: [[0, 0, 0], [1, 2, 3], [-1, 0, 0]]}}\n")
	if len(pts.Parts) != 3 || pts.Parts[1].Bounds.Center() != (cadcore.Vec3{X: 1, Y: 2, Z: 3}) {
		t.Errorf("points pattern: %d parts, second at %v", len(pts.Parts), pts.Parts[1].Bounds.Center())
	}
}

// TestSweepCircleAndArcPath sweeps a circle around a full circle (a torus) and half an ellipse.
func TestSweepCircleAndArcPath(t *testing.T) {
	torus := mustCompile(t, "version: 1\nparts:\n  - {primitive: sweep, radius: 0.1, segments: 64, path: {arc: 1, plane: xz, segments: 256}}\n")
	p := torus.Parts[0]
	if !p.Topology.Watertight || p.Topology.Genus != 1 {
		t.Fatalf("circle swept round a full arc: watertight %v genus %d", p.Topology.Watertight, p.Topology.Genus)
	}
	if want := 2 * math.Pi * math.Pi * 0.01; math.Abs(p.Topology.Volume-want)/want > 2e-3 {
		t.Errorf("torus volume %g, want about %g", p.Topology.Volume, want)
	}
	if b := p.Bounds; math.Abs(b.Max.X-1.1) > 1e-3 || math.Abs(b.Max.Y-0.1) > 1e-3 {
		t.Errorf("torus bounds %v..%v", b.Min, b.Max)
	}
	handle := mustCompile(t, "version: 1\nparts:\n  - {primitive: sweep, radius: 0.08, path: {ellipse: [0.42, 0.35], center: [0.55, 0, 0], startDeg: -90, angleDeg: 180, segments: 16}}\n")
	h := handle.Parts[0]
	if !h.Topology.Watertight || math.Abs(h.Bounds.Max.X-(0.55+0.42+0.08)) > 1e-3 || math.Abs(h.Bounds.Max.Y-(0.35+0.08)) > 0.01 {
		t.Errorf("half ellipse: watertight %v bounds %v..%v", h.Topology.Watertight, h.Bounds.Min, h.Bounds.Max)
	}
}

// TestBooleanToolsInTheWorldFrame cuts a turned, moved part with tools written where the part ends up.
func TestBooleanToolsInTheWorldFrame(t *testing.T) {
	world := mustCompile(t, `version: 1
parts:
  - primitive: box
    size: [4, 1, 2]
    rotDeg: [0, 90, 0]
    move: [10, 0, 0]
    ops:
      - op: subtract
        frame: world
        part: {primitive: cylinder, radius: 0.3, height: 2, move: [10, 0, 1]}
      - {op: bevel, edges: top_rim, width: 0.05}
`)
	local := mustCompile(t, `version: 1
parts:
  - primitive: box
    size: [4, 1, 2]
    rotDeg: [0, 90, 0]
    move: [10, 0, 0]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.3, height: 2, move: [-1, 0, 0]}
      - {op: bevel, edges: top_rim, width: 0.05}
`)
	if math.Abs(world.Volume-local.Volume) > 1e-9 || world.Bounds != local.Bounds {
		t.Errorf("world-frame tool: volume %g bounds %v, local tool: volume %g bounds %v", world.Volume, world.Bounds, local.Volume, local.Bounds)
	}
	// A world-frame tool that misses names the fix in the file's frame.
	_, ds := compileSrc(t, `version: 1
parts:
  - primitive: box
    move: [10, 0, 0]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.3, height: 2, move: [10, 0, 0]}
`)
	if len(ds) != 1 || !strings.Contains(ds[0].Fix, "frame: world") {
		t.Errorf("missing tool: %+v", ds)
	}
}

// TestAuthoringSchemaErrors refuses malformed new keys with a diagnostic on their line.
func TestAuthoringSchemaErrors(t *testing.T) {
	for name, src := range map[string]string{
		"up x":            "version: 1\nup: x\nparts:\n  - {primitive: box}\n",
		"frame":           "version: 1\nparts:\n  - {primitive: box, ops: [{op: subtract, frame: global, part: {primitive: box}}]}\n",
		"axis":            "version: 1\nparts:\n  - {primitive: cylinder, axis: w}\n",
		"points count":    "version: 1\nparts:\n  - {primitive: box, pattern: {kind: points, count: 2, points: [[0, 0, 0]]}}\n",
		"points missing":  "version: 1\nparts:\n  - {primitive: box, pattern: {kind: points}}\n",
		"grid scalar":     "version: 1\nparts:\n  - {primitive: box, pattern: {kind: grid, count: 2}}\n",
		"linear list":     "version: 1\nparts:\n  - {primitive: box, pattern: {kind: linear, count: [2, 1, 1]}}\n",
		"path no radius":  "version: 1\nparts:\n  - {primitive: sweep, radius: 0.1, path: {plane: xy}}\n",
		"path both radii": "version: 1\nparts:\n  - {primitive: sweep, radius: 0.1, path: {arc: 1, ellipse: [1, 2]}}\n",
		"path plane":      "version: 1\nparts:\n  - {primitive: sweep, radius: 0.1, path: {arc: 1, plane: xx}}\n",
	} {
		if _, ds := cadcore.Parse("t.cad.yaml", []byte(src)); len(ds) == 0 {
			t.Errorf("%s: parses", name)
		}
	}
	for name, src := range map[string]string{
		"profile and radius": "version: 1\nparts:\n  - {primitive: sweep, radius: 0.1, profile: [[0, 0], [1, 0], [0, 1]], path: [[0, 0, 0], [0, 1, 0]]}\n",
		"neither":            "version: 1\nparts:\n  - {primitive: sweep, path: [[0, 0, 0], [0, 1, 0]]}\n",
		"zero angle":         "version: 1\nparts:\n  - {primitive: sweep, radius: 0.1, path: {arc: 1, angle: 0}}\n",
		"fractional grid":    "version: 1\nparts:\n  - {primitive: box, pattern: {kind: grid, count: [1.5, 1, 1]}}\n",
	} {
		if _, ds := compileSrc(t, src); !diag.HasErrors(ds) {
			t.Errorf("%s: compiles", name)
		}
	}
}
