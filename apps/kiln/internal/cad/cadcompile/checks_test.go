package cadcompile

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestShellThickerThanHalfThePart shells solids at walls on both sides of half their width. Past half, the inner wall passes through itself whole and comes out turned inside out or outside the part, crossing nothing, so it used to build as a watertight solid of more volume than the part had. It must be an error whose fix builds.
func TestShellThickerThanHalfThePart(t *testing.T) {
	limit := regexp.MustCompile(`use thickness: ([0-9.]+) or less`)
	for name, part := range map[string]string{
		"box":      "primitive: box\n    size: [1, 1, 1]",
		"bar":      "primitive: box\n    size: [1, 1, 3]",
		"cylinder": "primitive: cylinder\n    radius: 0.5\n    height: 1",
	} {
		solid := mustCompile(t, "version: 1\nparts:\n  - name: a\n    "+part+"\n").Volume
		for _, open := range []string{"", ", openTop: true"} {
			src := func(th string) string {
				return fmt.Sprintf("version: 1\nparts:\n  - name: a\n    %s\n    ops:\n      - {op: shell, thickness: %s%s}\n", part, th, open)
			}
			builds := func(th string) {
				t.Helper()
				asm := mustCompile(t, src(th))
				if v := asm.Parts[0].Topology.Volume; !asm.Parts[0].Topology.Watertight || v <= 0.5*solid || v >= solid {
					t.Errorf("%s%s at %s: volume %g of a part of %g", name, open, th, v, solid)
				}
			}
			builds("0.45")
			for _, th := range []string{"0.6", "0.8", "1.2"} {
				_, ds := compileSrc(t, src(th))
				if len(ds) != 1 || ds[0].Code != diag.CodeCADGeometry || ds[0].Severity != diag.Error || ds[0].Field != "ops[0].thickness" || !strings.Contains(ds[0].Message, "passes through itself") {
					t.Errorf("%s%s at %s: %+v, want one error on the thickness", name, open, th, ds)
					continue
				}
				m := limit.FindStringSubmatch(ds[0].Fix)
				if m == nil {
					t.Errorf("%s%s at %s: fix %q names no thickness", name, open, th, ds[0].Fix)
					continue
				}
				builds(m[1])
			}
		}
	}
}

// TestFaceOpsWithoutAFace gives the ops that work on selected faces a selector that matches none: each must say so, as bevel and draft do, and one that matches must stay silent.
func TestFaceOpsWithoutAFace(t *testing.T) {
	for _, op := range []string{
		"{op: extrude, faces: %s, distance: 0.3}",
		"{op: inset, faces: %s, amount: 0.1, depth: 0.1}",
		"{op: shell, thickness: 0.1, openFaces: %s}",
		"{op: draft, faces: %s, angleDeg: 3}",
	} {
		src := func(sel string) string {
			return "version: 1\nparts:\n  - name: a\n    primitive: box\n    size: [1, 1, 1]\n    ops:\n      - " + fmt.Sprintf(op, sel) + "\n"
		}
		_, ds := compileSrc(t, src("{kind: top, minY: 5}"))
		if len(ds) != 1 || ds[0].Code != diag.CodeCADNoEffect || ds[0].Severity != diag.Warning || !strings.Contains(ds[0].Message, "matches no face") || ds[0].Line != 7 {
			t.Errorf("%s: %+v, want one cad-no-effect warning on line 7", op, ds)
		}
		sel := "top"
		if strings.Contains(op, "draft") {
			sel = "sides"
		}
		if _, ds := compileSrc(t, src(sel)); len(ds) != 0 {
			t.Errorf("%s on %s: %+v", op, sel, ds)
		}
	}
}

// TestSelectorMaterialIsAReference refuses a selector whose material the file does not declare.
func TestSelectorMaterialIsAReference(t *testing.T) {
	for _, op := range []string{
		"{op: inset, faces: {material: nosuch}, amount: 0.1, depth: 0.1}",
		"{op: bevel, edges: {material: nosuch}, width: 0.1}",
	} {
		_, ds := compileSrc(t, "version: 1\nmaterials:\n  steel: {color: '#888888'}\nparts:\n  - name: a\n    primitive: box\n    size: [1, 1, 1]\n    material: steel\n    ops:\n      - "+op+"\n")
		if len(ds) != 1 || ds[0].Code != diag.CodeCADRef || !strings.Contains(ds[0].Message, "nosuch") {
			t.Errorf("%s: %+v, want one cad-ref error", op, ds)
		}
	}
}

// TestLocalFrameAfterWorldFrame refuses an op that asks for the local frame once an op before it has placed the part, leaves one that asks for nothing alone, and tells the tools of a placed part where they are.
func TestLocalFrameAfterWorldFrame(t *testing.T) {
	plate := `version: 1
parts:
  - name: plate
    primitive: box
    size: [1, 1, 0.1]
    pos: [0.3, 0.5, 0]
    ops:
      - {op: union, frame: world, part: {primitive: box, size: [0.2, 0.2, 0.2], pos: [0.3, 1.05, 0]}}
      - {op: subtract, %spart: {primitive: cylinder, axis: z, radius: 0.05, height: 1, pos: [%s, 0.2, 0]}}
`
	_, ds := cadcore.Parse("t.cad.yaml", fmt.Appendf(nil, plate, "frame: local, ", "0"))
	if len(ds) != 1 || ds[0].Line != 9 || !strings.HasSuffix(ds[0].Field, "ops[1].frame") || !strings.Contains(ds[0].Fix, "move this op above") {
		t.Fatalf("frame: local after frame: world: %+v, want one error on its line", ds)
	}
	for _, frame := range []string{"", "frame: world, "} {
		if _, ds := compileSrc(t, fmt.Sprintf(plate, frame, "0")); len(ds) != 0 {
			t.Errorf("%q after frame: world: %+v", frame, ds)
		}
		_, ds := compileSrc(t, fmt.Sprintf(plate, frame, "7"))
		if len(ds) != 1 || ds[0].Code != diag.CodeCADNoEffect || !strings.Contains(ds[0].Fix, "where the part ends up") || strings.Contains(ds[0].Fix, "local space") {
			t.Errorf("a tool that misses the placed part: %+v", ds)
		}
	}
}

// TestBevelWidthFixIsWithinTheLimit follows the width a clamped bevel names, which must then apply in full.
func TestBevelWidthFixIsWithinTheLimit(t *testing.T) {
	src := "version: 1\nparts:\n  - {name: a, primitive: sphere, radius: 1, ops: [{op: bevel, edges: vertical, width: %s}]}\n"
	_, ds := compileSrc(t, fmt.Sprintf(src, "0.1"))
	if len(ds) != 1 || ds[0].Code != diag.CodeCADBevelClamped {
		t.Fatalf("%+v, want one cad-bevel-clamped", ds)
	}
	m := regexp.MustCompile(`use width: ([0-9.]+) or less`).FindStringSubmatch(ds[0].Fix)
	if m == nil {
		t.Fatalf("fix %q names no width", ds[0].Fix)
	}
	if _, ds := compileSrc(t, fmt.Sprintf(src, m[1])); len(ds) != 0 {
		t.Errorf("width %s, as the fix says: %+v", m[1], ds)
	}
}

// TestThinWallNeedsTwoFaces checks that a solid cone and a stock screw thread, which thin out only at their rims, are not called thin, that a thin plate and a shell are, and that only a part with a shell is told to change it.
func TestThinWallNeedsTwoFaces(t *testing.T) {
	for _, c := range []struct {
		name, part  string
		thin, shell bool
	}{
		{name: "cone", part: "{name: a, primitive: cone, radiusBottom: 10, radiusTop: 0, height: 20}"},
		{name: "thread", part: "{name: a, primitive: thread, size: 8, length: 30}"},
		{name: "plate", part: "{name: a, primitive: box, size: [20, 0.3, 20]}", thin: true},
		{name: "wedge plate", part: "{name: a, primitive: extrude2d, height: 20, profile: [[0, 0], [20, 0], [20, 0.4], [0, 0.2]]}", thin: true},
		{name: "shell", part: "{name: a, primitive: box, size: [20, 20, 20], ops: [{op: shell, thickness: 0.3, openTop: true}]}", thin: true, shell: true},
	} {
		asm := mustCompile(t, "version: 1\nunits: mm\nparts:\n  - "+c.part+"\n")
		opts := cadcore.CraftsmanshipOptions{Units: "mm"}
		var fixes []string
		for _, d := range cadcore.CritiqueDiagnostics("t.cad.yaml", AnalyzeCraftsmanship(asm, opts), opts) {
			if strings.Contains(d.Message, "thin wall") {
				fixes = append(fixes, d.Fix)
			}
		}
		if (len(fixes) == 1) != c.thin {
			t.Errorf("%s: thin-wall fixes %q, want any: %v", c.name, fixes, c.thin)
			continue
		}
		if c.thin && strings.Contains(fixes[0], "shell") != c.shell {
			t.Errorf("%s: fix %q", c.name, fixes[0])
		}
	}
}

// TestSeatedParts checks what kiln check warns about between parts: a rivet sunk in a plate and a cap a hair above a post that stands on the plate are how parts are put together and only noted, while a part that nothing touches is reported. kiln cad -critique, which is asked for, warns about each.
func TestSeatedParts(t *testing.T) {
	asm := mustCompile(t, `version: 1
units: mm
parts:
  - {name: plate, primitive: box, size: [40, 4, 40]}
  - {name: rivet, primitive: cylinder, radius: 2, height: 4, pos: [10, 3, 0]}
  - {name: stray, primitive: box, size: [4, 4, 4], pos: [-10, 5, 0]}
`)
	count := func(seated bool) (warnings int, about string) {
		opts := cadcore.CraftsmanshipOptions{Units: "mm", Seated: seated}
		for _, d := range cadcore.CritiqueDiagnostics("t.cad.yaml", AnalyzeCraftsmanship(asm, opts), opts) {
			if d.Severity == diag.Warning {
				warnings++
				about += d.Message + "\n"
			}
		}
		return warnings, about
	}
	if n, about := count(true); n != 1 || !strings.Contains(about, `"stray"`) {
		t.Errorf("seated: %d warnings, want the stray part alone:\n%s", n, about)
	}
	if n, about := count(false); n != 2 {
		t.Errorf("critique: %d warnings, want the rivet and the stray part:\n%s", n, about)
	}
	// A lid that holds a knob still hangs over the jar it does not touch, and a gap between two parts of one body is only noted.
	asm = mustCompile(t, `version: 1
units: mm
parts:
  - {name: jar, primitive: box, size: [40, 20, 40]}
  - {name: foot, primitive: box, size: [30, 4, 30], pos: [0, -11, 0]}
  - {name: lid, primitive: box, size: [40, 4, 40], pos: [0, 13, 0]}
  - {name: knob, primitive: sphere, radius: 4, pos: [0, 17, 0]}
`)
	if n, about := count(true); n != 1 || !strings.Contains(about, `"jar" and "lid"`) {
		t.Errorf("a lid with a knob: %d warnings, want the gap under the lid:\n%s", n, about)
	}
	asm = mustCompile(t, `version: 1
units: mm
parts:
  - {name: base, primitive: box, size: [40, 4, 40]}
  - {name: left, primitive: box, size: [4, 20, 4], pos: [-2.5, 10, 0]}
  - {name: right, primitive: box, size: [4, 20, 4], pos: [2.5, 10, 0]}
`)
	if n, about := count(true); n != 0 {
		t.Errorf("two posts of one base: %d warnings:\n%s", n, about)
	}
}

// TestThreadLeavesNoSliver measures the triangles of ISO threads as written, in single precision: none may have an edge or an area a mesh check counts as none, and the thread stays closed and keeps its volume within a thousandth of the thread's own.
func TestThreadLeavesNoSliver(t *testing.T) {
	for _, src := range []string{
		"{name: a, primitive: thread, size: 8, length: 30}",
		"{name: a, primitive: thread, size: 8, length: 7, internal: true}",
		"{name: a, primitive: thread, size: 3, length: 10, hand: left}",
		"{name: a, primitive: thread, size: 8, length: 30, mirror: x}",
	} {
		asm := mustCompile(t, "version: 1\nunits: mm\nparts:\n  - "+src+"\n")
		assertWatertight(t, src, asm.Parts[0].Mesh, asm.Parts[0].Topology.Genus)
		m := asm.Parts[0].Mesh
		short, flat := 0, 0
		for _, f := range m.Faces {
			for _, tri := range m.TriangulateFace(f.Verts) {
				a, b, c := m.Verts[tri[0]], m.Verts[tri[1]], m.Verts[tri[2]]
				if min(a.Sub(b).Len(), b.Sub(c).Len(), c.Sub(a).Len()) < 1e-5 {
					short++
				}
				if b.Sub(a).Cross(c.Sub(a)).Len()/2 < 1e-10 {
					flat++
				}
			}
		}
		if short > 0 || flat > 0 {
			t.Errorf("%s: %d triangles with a corner on another and %d without area", src, short, flat)
		}
	}
}
