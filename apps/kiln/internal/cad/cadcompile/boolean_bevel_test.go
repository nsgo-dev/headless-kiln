package cadcompile

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// compileSrc compiles a *.cad.yaml source, failing the test on parse errors.
func compileSrc(t *testing.T, src string) (*CompiledAssembly, []diag.Diagnostic) {
	t.Helper()
	doc, ds := cadcore.Parse("test.cad.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("parse: %+v", ds)
	}
	return Compile(doc)
}

// polygonPrismChamfer is the volume a chamfer of width w removes along the
// rim of a prismatic hole, or adds along the foot of a prismatic post, whose
// cross-section is a regular n-gon of circumradius r: the offset polygon grows
// by perimeter*d + n*tan(pi/n)*d^2.
func polygonPrismChamfer(n int, r, w float64) float64 {
	perim := 2 * float64(n) * r * math.Sin(math.Pi/float64(n))
	return perim*w*w/2 + float64(n)*math.Tan(math.Pi/float64(n))*w*w*w/3
}

// regularPolygonArea is the area of a regular n-gon of circumradius r.
func regularPolygonArea(n int, r float64) float64 {
	return 0.5 * float64(n) * r * r * math.Sin(2*math.Pi/float64(n))
}

// boxTopChamfer is the volume a chamfer of width w removes along the four top
// edges of an a x b box, with mitred corners.
func boxTopChamfer(a, b, w float64) float64 {
	return (a+b)*w*w - 4*w*w*w/3
}

func TestBevelAfterBooleanRemovesTheRightVolume(t *testing.T) {
	cases := []struct {
		name, src string
		want      float64
	}{
		{
			name: "bevel_after_subtract",
			src: `version: 1
parts:
  - name: block
    primitive: box
    size: [2, 1, 2]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.4, height: 2, segments: 16}
      - {op: bevel, edges: top_rim, width: 0.1}
`,
			want: 4 - regularPolygonArea(16, 0.4) - boxTopChamfer(2, 2, 0.1) - polygonPrismChamfer(16, 0.4, 0.1),
		},
		{
			name: "outer_rim_skips_the_bore",
			src: `version: 1
parts:
  - name: block
    primitive: box
    size: [2, 1, 2]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.4, height: 2, segments: 16}
      - {op: bevel, edges: {kind: outer_rim, minY: 0.4}, width: 0.1}
`,
			want: 4 - regularPolygonArea(16, 0.4) - boxTopChamfer(2, 2, 0.1),
		},
		{
			name: "hole_chamfer",
			src: `version: 1
parts:
  - name: plate
    primitive: box
    size: [4, 0.4, 2]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.5, height: 1, segments: 32}
      - {op: bevel, edges: {kind: top_rim, minX: -0.6, maxX: 0.6, minZ: -0.6, maxZ: 0.6}, width: 0.05}
`,
			want: 3.2 - 0.4*regularPolygonArea(32, 0.5) - polygonPrismChamfer(32, 0.5, 0.05),
		},
		{
			// The concave foot of the post gains material and the block's outer top rim loses it.
			name: "bevel_after_union",
			src: `version: 1
parts:
  - name: block
    primitive: box
    size: [2, 1, 2]
    ops:
      - op: union
        part: {primitive: box, size: [0.5, 1, 0.5], move: [0, 0.6, 0]}
      - {op: bevel, edges: {kind: top_rim, minY: 0.45, maxY: 0.55}, width: 0.1}
`,
			want: 4 + 0.5*0.5*0.6 - boxTopChamfer(2, 2, 0.1) + polygonPrismChamfer(4, 0.5/math.Sqrt2, 0.1),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asm, ds := compileSrc(t, tc.src)
			if len(ds) != 0 {
				t.Fatalf("diagnostics: %+v", ds)
			}
			rep := assertWatertight(t, tc.name, asm.Parts[0].Mesh, -1)
			if math.Abs(rep.Volume-tc.want) > 1e-6 {
				t.Fatalf("volume %.6f, want %.6f", rep.Volume, tc.want)
			}
		})
	}
}

// Bevelling before or after the cut must give the same solid.
func TestBevelCommutesWithAnUnrelatedCut(t *testing.T) {
	const head = `version: 1
parts:
  - name: bridge
    primitive: box
    size: [4, 1.6, 1.2]
    ops:
`
	const cut = "      - op: subtract\n        part: {primitive: cylinder, radius: 1.1, height: 2, segments: 48, rotDeg: [90, 0, 0], move: [0, -0.8, 0]}\n"
	const bevel = "      - {op: bevel, edges: top_rim, width: 0.1, segments: 2}\n"
	first, ds := compileSrc(t, head+bevel+cut)
	if len(ds) != 0 {
		t.Fatalf("bevel first: %+v", ds)
	}
	second, ds := compileSrc(t, head+cut+bevel)
	if len(ds) != 0 {
		t.Fatalf("cut first: %+v", ds)
	}
	a := assertWatertight(t, "bevel first", first.Parts[0].Mesh, -1)
	b := assertWatertight(t, "cut first", second.Parts[0].Mesh, -1)
	if math.Abs(a.Volume-b.Volume) > 1e-9 {
		t.Fatalf("bevel then cut %.9f, cut then bevel %.9f", a.Volume, b.Volume)
	}
}

// A bevel that stops partway along a cut edge ends inside a flat region the boolean split into several faces.
func TestBevelEndingInsideASplitFace(t *testing.T) {
	for _, segs := range []int{1, 2} {
		src := `version: 1
parts:
  - name: bridge
    primitive: box
    size: [4, 1.6, 1.2]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 1.1, height: 2, segments: 48, rotDeg: [90, 0, 0], move: [0, -0.8, 0]}
      - {op: bevel, edges: {kind: sharp, maxY: -0.45, minX: -1.15, maxX: 1.15}, width: 0.05, segments: ` + string(rune('0'+segs)) + `}
`
		asm, ds := compileSrc(t, src)
		if len(ds) != 0 {
			t.Fatalf("segments %d: %+v", segs, ds)
		}
		uncut := 4*1.6*1.2 - 1.2*regularPolygonArea(48, 1.1)/2
		rep := assertWatertight(t, "arch", asm.Parts[0].Mesh, -1)
		if rep.Volume >= uncut || rep.Volume < uncut-0.02 {
			t.Fatalf("segments %d: volume %.5f, want a little under %.5f", segs, rep.Volume, uncut)
		}
	}
}

func TestBooleanMergesCoplanarTriangles(t *testing.T) {
	asm, ds := compileSrc(t, `version: 1
parts:
  - name: plate
    primitive: box
    size: [4, 0.4, 2]
    ops:
      - op: subtract
        parts:
          - {primitive: cylinder, radius: 0.5, height: 1, segments: 32}
          - {primitive: cylinder, radius: 0.25, height: 1, segments: 24, move: [-1.4, 0, -0.5], pattern: {kind: linear, count: 2, step: [2.8, 0, 0]}}
          - {primitive: cylinder, radius: 0.25, height: 1, segments: 24, move: [-1.4, 0, 0.5], pattern: {kind: linear, count: 2, step: [2.8, 0, 0]}}
`)
	if len(ds) != 0 {
		t.Fatalf("diagnostics: %+v", ds)
	}
	m := asm.Parts[0].Mesh
	rep := assertWatertight(t, "flange", m, 5)
	// 128 bore vertices on each face of the plate: each cap is a plate with 5 holes (4 + 128 + 2*5 - 2 triangles), each bore wall a quad.
	if want := 2*(4+128+2*5-2) + 2*128 + 2*4; rep.Triangles > want+40 {
		t.Fatalf("%d triangles, want about %d", rep.Triangles, want)
	}
	inner := 0
	for _, f := range m.Faces {
		if f.Tag == "inner" {
			inner++
		}
	}
	if inner != 128 {
		t.Fatalf("%d inner faces, want 128", inner)
	}
	if got := len(m.SelectEdges(cadcore.EdgeSelector{Kind: "outer_rim"})); got != 8 {
		t.Fatalf("outer_rim selected %d edges, want the plate's 8", got)
	}
}

func TestCheckTopologyWeldsByPosition(t *testing.T) {
	box, err := cadcore.Box(1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Two boxes sharing a face are each closed over their own vertices, but by position the shared square's edges join four faces.
	pair := box.Clone()
	next := box.Clone()
	next.Translate(cadcore.Vec3{X: 1, Y: 0, Z: 0})
	pair.Merge(next)
	if rep := pair.CheckTopology(); rep.Watertight || rep.NonManifoldEdges != 4 {
		t.Fatalf("boxes sharing a face passed as watertight: %+v", rep)
	}
	// Duplicated vertices that the faces use consistently are the same solid.
	dup := box.Clone()
	for fi, f := range dup.Faces {
		for i, v := range f.Verts {
			if fi%2 == 0 {
				dup.Faces[fi].Verts[i] = len(dup.Verts) + v
			}
		}
	}
	dup.Verts = append(dup.Verts, box.Verts...)
	assertWatertight(t, "duplicated corners", dup, 0)
}

func TestSilentNoOpsReportDiagnostics(t *testing.T) {
	cases := []struct {
		name, src, code, field string
		line                   int
		msg                    []string
	}{
		{
			name: "subtract_miss",
			src: `version: 1
parts:
  - name: plate
    primitive: box
    size: [4, 0.4, 2]
    move: [0, 3, 0]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.5, height: 1, move: [0, 3, 0]}
`,
			code: diag.CodeCADNoEffect, field: "ops[0].parts[0]", line: 9,
			msg: []string{"does not reach part"},
		},
		{
			name: "subtract_touch",
			src: `version: 1
parts:
  - name: plate
    primitive: box
    size: [4, 0.4, 2]
    ops:
      - op: subtract
        part: {primitive: box, size: [1, 1, 1], move: [0, 0.7, 0]}
`,
			code: diag.CodeCADNoEffect, field: "ops[0]", line: 7,
			msg: []string{"removed nothing"},
		},
		{
			name: "bevel_empty",
			src: `version: 1
parts:
  - name: b
    primitive: box
    size: [1, 1, 1]
    ops:
      - {op: bevel, edges: {kind: vertical, minY: 5}, width: 0.1}
`,
			code: diag.CodeCADNoEffect, field: "ops[0].edges", line: 7,
			msg: []string{"matches no edge"},
		},
		{
			name: "bevel_clamp",
			src: `version: 1
parts:
  - name: b
    primitive: box
    size: [1, 1, 1]
    ops:
      - {op: bevel, edges: vertical, width: 0.6, segments: 1}
`,
			code: diag.CodeCADBevelClamped, field: "ops[0].width", line: 7,
			msg: []string{"width 0.6", "applied 0.45"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asm, ds := compileSrc(t, tc.src)
			if asm == nil || diag.HasErrors(ds) {
				t.Fatalf("want a warning only, got %+v", ds)
			}
			if len(ds) != 1 {
				t.Fatalf("want one diagnostic, got %+v", ds)
			}
			d := ds[0]
			if d.Severity != diag.Warning || d.Code != tc.code || d.Field != tc.field || d.Line != tc.line || d.Fix == "" {
				t.Fatalf("got %+v", d)
			}
			for _, s := range tc.msg {
				if !strings.Contains(d.Message, s) {
					t.Fatalf("message %q lacks %q", d.Message, s)
				}
			}
		})
	}
}

// Solids that touch along a shared face, or whose faces lie in one plane, must union into one clean solid.
func TestBooleanTouchingAndCoplanarContacts(t *testing.T) {
	cases := []struct {
		name, src string
		want      float64
	}{
		{
			// A bar resting on a post of the same depth: the post's top lies in the bar's bottom, and their front and back faces share planes.
			name: "tee_on_shared_face",
			src: `version: 1
units: mm
parts:
  - name: tee
    primitive: box
    size: [10, 30, 10]
    ops:
      - op: union
        part: {primitive: box, size: [40, 10, 10], move: [0, 20, 0]}
`,
			want: 10*30*10 + 40*10*10,
		},
		{
			name: "side_by_side_offset",
			src: `version: 1
parts:
  - name: pair
    primitive: box
    size: [1, 1, 1]
    ops:
      - op: union
        part: {primitive: box, size: [1, 1, 1], move: [1, 0.3, 0.2]}
`,
			want: 2,
		},
		{
			// A branch bore whose end face lies on the main bore's axis plane.
			name: "pipe_tee_64",
			src: `version: 1
parts:
  - name: tee
    primitive: cylinder
    radius: 0.6
    height: 4
    segments: 64
    rotDeg: [0, 0, 90]
    ops:
      - op: union
        part: {primitive: cylinder, radius: 0.5, height: 2, segments: 64, rotDeg: [0, 0, -90], move: [1, 0, 0]}
      - op: subtract
        parts:
          - {primitive: cylinder, radius: 0.4, height: 4.4, segments: 64}
          - {primitive: cylinder, radius: 0.32, height: 2.4, segments: 64, rotDeg: [0, 0, -90], move: [1.2, 0, 0]}
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asm, ds := compileSrc(t, tc.src)
			if len(ds) != 0 {
				t.Fatalf("diagnostics: %+v", ds)
			}
			rep := assertWatertight(t, tc.name, asm.Parts[0].Mesh, -1)
			if rep.Shells != 1 {
				t.Fatalf("%d shells, want 1", rep.Shells)
			}
			want := tc.want * math.Pow(asm.UnitScale, 3)
			if want > 0 && math.Abs(rep.Volume-want) > 1e-9*want {
				t.Fatalf("volume %.9g, want %.9g", rep.Volume, want)
			}
		})
	}
}

// TestBooleanToleranceFollowsScale cuts four holes in a plate modelled in metres, one subtract at a time and in one batch, and again in millimetres. The engine's tolerances once were absolute, so the metre plate came out non-manifold while the millimetre one was fine; both must now be watertight with the same volume, and a power-of-two rescale must give exactly the rescaled solid.
func TestBooleanToleranceFollowsScale(t *testing.T) {
	plate := func(units string, s float64, batch bool) string {
		f := func(x float64) string { return strconv.FormatFloat(x*s, 'g', -1, 64) }
		var b strings.Builder
		fmt.Fprintf(&b, "version: 1\nunits: %s\nparts:\n  - name: plate\n    primitive: box\n    size: [%s, %s, %s]\n    ops:\n", units, f(0.08), f(0.002), f(0.05))
		holes := [][2]float64{{-0.03, -0.02}, {0.03, -0.02}, {-0.03, 0.02}, {0.03, 0.02}}
		if batch {
			b.WriteString("      - op: subtract\n        parts:\n")
		}
		for _, h := range holes {
			tool := fmt.Sprintf("{primitive: cylinder, radius: %s, height: %s, move: [%s, 0, %s]}", f(0.004), f(0.02), f(h[0]), f(h[1]))
			if batch {
				fmt.Fprintf(&b, "          - %s\n", tool)
			} else {
				fmt.Fprintf(&b, "      - op: subtract\n        part: %s\n", tool)
			}
		}
		return b.String()
	}
	want := 0.08*0.002*0.05 - 4*0.002*regularPolygonArea(32, 0.004)
	for _, batch := range []bool{false, true} {
		for _, u := range []struct {
			units string
			scale float64
		}{{"m", 1}, {"mm", 1000}} {
			asm, ds := compileSrc(t, plate(u.units, u.scale, batch))
			if diag.HasErrors(ds) || asm == nil {
				t.Fatalf("batch %v, %s: %+v", batch, u.units, ds)
			}
			if got := asm.Volume; math.Abs(got-want) > 1e-9*want {
				t.Errorf("batch %v, %s: volume %.12g m³, want %.12g", batch, u.units, got, want)
			}
		}
	}

	a, _ := cadcore.Box(0.08, 0.002, 0.05)
	b, _ := cadcore.Cylinder(0.004, 0.02, 32)
	b.Translate(cadcore.Vec3{X: 0.03, Y: 0, Z: 0.02})
	small, err := cadcore.Boolean(a, b, cadcore.BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	a.Transform(cadcore.Mat4Scale(cadcore.Vec3{X: 1024, Y: 1024, Z: 1024}))
	b.Transform(cadcore.Mat4Scale(cadcore.Vec3{X: 1024, Y: 1024, Z: 1024}))
	big, err := cadcore.Boolean(a, b, cadcore.BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	if len(small.Verts) != len(big.Verts) {
		t.Fatalf("rescaled operands give %d vertices, not %d", len(big.Verts), len(small.Verts))
	}
	for i, v := range small.Verts {
		if v.Scale(1024) != big.Verts[i] {
			t.Fatalf("vertex %d: %v scaled by 1024 is not %v", i, v, big.Verts[i])
		}
	}
}
