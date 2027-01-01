package cadcompile

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// solid compiles a one-part document and returns its mesh's topology, failing unless it is watertight.
func solid(t *testing.T, part string) cadcore.TopologyReport {
	t.Helper()
	asm := mustCompile(t, "version: 1\nparts:\n  - "+part+"\n")
	if len(asm.Parts) != 1 {
		t.Fatalf("got %d parts", len(asm.Parts))
	}
	rep := asm.Parts[0].Mesh.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("%s: not a closed solid: %+v", part, rep)
	}
	return rep
}

func within(t *testing.T, what string, got, want, rel float64) {
	t.Helper()
	if math.Abs(got-want) > rel*math.Abs(want) {
		t.Errorf("%s = %.6g, want %.6g within %.2g%%", what, got, want, rel*100)
	}
}

// TestProfileArcsAndFilletsMatchTheirAreas extrudes rounded and curved profiles one unit high and compares each volume, its area, with the analytic area.
func TestProfileArcsAndFilletsMatchTheirAreas(t *testing.T) {
	roundedPlate := 80*50 - (4-math.Pi)*8*8
	cases := []struct {
		name, profile string
		area          float64
	}{
		{"rect with corner radius", "{rect: [80, 50], radius: 8}", roundedPlate},
		{"filleted corners", "[[-40, -25], {fillet: 8}, [40, -25], {fillet: 8}, [40, 25], {fillet: 8}, [-40, 25], {fillet: 8}]", roundedPlate},
		{"rect", "{rect: [3, 2], center: [5, 5]}", 6},
		{"circle", "{circle: 10}", math.Pi * 100},
		{"slot", "{slot: [30, 5]}", 20*10 + math.Pi*25},
		{"oval", "{oval: [6, 4], segments: 96}", math.Pi * 6},
		{"arch", "{arch: [2, 5]}", 2*4 + math.Pi/2},
		{"low arch", "{arch: [4, 1]}", math.Pi},
		{"hexagon", "{polygon: [6, 2]}", 6 * math.Sqrt(3)},
		{"spiral", "{spiral: [1, 4], turns: 3, width: .2}", .2 * 2 * math.Pi * 3 * 2.5},
		{"arc by radius", "[[-1, 0], [1, 0], {arc: [-1, 0], radius: 1}]", math.Pi / 2},
		{"arc by radius clockwise", "[[1, 0], [-1, 0], {arc: [1, 0], radius: 1, cw: true}]", math.Pi / 2},
		{"arc through a point", "[[-1, 0], [1, 0], {arc: [-1, 0], through: [0, 1]}]", math.Pi / 2},
		{"major arc through a point", "[[0, -1], {arc: [1, 0], through: [-1, 0]}]", 3*math.Pi/4 + 0.5},
		{"arc between straight edges", "[[0, 0], [2, 0], {arc: [2, 2], radius: 1}, [0, 2]]", 4 + math.Pi/2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := solid(t, "{primitive: extrude2d, height: 1, profile: "+tc.profile+"}")
			within(t, "area", rep.Volume, tc.area, 0.005)
		})
	}
}

// TestOpenRevolveProfileMakesRing revolves the outline of a lampshade without repeating its first point, and a turned foot whose ends are far apart.
func TestOpenRevolveProfileMakesRing(t *testing.T) {
	for name, c := range map[string]struct {
		profile string
		genus   int
	}{
		"shade":  {"[[0.10, 0], [0.06, 0.2], [0.05, 0.2], [0.09, 0]]", 1},
		"collar": {"[[0.02, 0], [0.05, 0], [0.05, 0.1], [0.02, 0.1]]", 1},
		"foot":   {"[[0.03, 0], [0.05, 0.05], [0.04, 0.1], [0.02, 0.2]]", 0},
		"solid":  {"[[0, 0], [0.05, 0], [0.05, 0.1], [0, 0.1]]", 0},
	} {
		doc, ds := cadcore.Parse("a.cad.yaml", []byte("version: 1\nparts:\n  - name: a\n    primitive: revolve\n    profile: "+c.profile+"\n"))
		if diag.HasErrors(ds) {
			t.Fatalf("%s: %+v", name, ds)
		}
		asm, ds := Compile(doc)
		if diag.HasErrors(ds) || asm == nil {
			t.Fatalf("%s: %+v", name, ds)
		}
		said := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return strings.Contains(d.Message, "closed onto itself") })
		if said != (c.genus == 1) {
			t.Errorf("%s: findings %+v, want the ring named: %v", name, ds, c.genus == 1)
		}
		if g := asm.Parts[0].Mesh.CheckTopology().Genus; g != c.genus {
			t.Errorf("%s has genus %d, want %d", name, g, c.genus)
		}
	}
}

// TestPartialRevolveOfRing revolves a wall, whose outline does not touch the axis, part of the way round: a slice of the ring and not of a solid down to the axis, whether the outline repeats its first point or leaves that to the builder.
func TestPartialRevolveOfRing(t *testing.T) {
	const wall = "[9, 0], [5, 4], [1, 6], [1, 5.8], [5, 3.8], [8.8, 0]"
	slice := func(profile, angle string) float64 {
		return solid(t, "{primitive: revolve, segments: 64, "+angle+"profile: ["+profile+"]}").Volume
	}
	want := slice(wall+", [9, 0]", "") / 16
	within(t, "a closed outline's slice", slice(wall+", [9, 0]", "angleDeg: 22.5, "), want, 0.01)
	within(t, "an open outline's slice", slice(wall, "angleDeg: 22.5, "), want, 0.01)
}

// TestProfileShapesPlaceHolesAndRevolve cuts shape holes at their centres and revolves an off-axis circle into a torus.
func TestProfileShapesPlaceHolesAndRevolve(t *testing.T) {
	rep := solid(t, "{primitive: extrude2d, height: 2, profile: {rect: [60, 30], radius: 4}, holes: [{slot: [16, 3], center: [-15, 0]}, {circle: 4, center: [15, 0]}]}")
	want := (60*30 - (4-math.Pi)*16 - (10*6 + math.Pi*9) - math.Pi*16) * 2
	within(t, "slotted bracket volume", rep.Volume, want, 0.005)
	if rep.Genus != 2 {
		t.Errorf("slotted bracket genus = %d, want 2 (two through holes)", rep.Genus)
	}
	torus := solid(t, "{primitive: revolve, segments: 96, profile: {circle: 1, center: [3, 0]}}")
	within(t, "revolved circle volume", torus.Volume, 2*math.Pi*math.Pi*3, 0.01)
	cup := solid(t, "{primitive: revolve, profile: [[0, 0], [2, 0], {fillet: 0.5}, [2, 3], [0, 3]]}")
	if cup.Volume >= math.Pi*4*3 {
		t.Errorf("filleted revolve volume %g is not below the unfilleted cylinder's %g", cup.Volume, math.Pi*12)
	}
}

// TestProfileSweepTakesAShape sweeps a circle shape along a straight path: a cylinder.
func TestProfileSweepTakesAShape(t *testing.T) {
	rep := solid(t, "{primitive: sweep, profile: {circle: 0.5}, path: [[0, 0, 0], [0, 2, 0]]}")
	within(t, "swept circle volume", rep.Volume, math.Pi*0.25*2, 0.005)
}

// TestProfileErrors reports profiles that cannot be drawn at the entry that breaks them.
func TestProfileErrors(t *testing.T) {
	cases := []struct{ name, profile, want string }{
		{"fillet too large", "[[0, 0], {fillet: 3}, [4, 0], {fillet: 3}, [4, 1], [0, 1]]", "fillets need"},
		{"arc radius too short", "[[0, 0], [2, 0], {arc: [0, 0], radius: 0.5}]", "shorter than half"},
		{"fillet beside an arc", "[[0, 0], [2, 0], {fillet: 0.1}, {arc: [0, 0], radius: 1}]", "between two straight edges"},
		{"arc first", "[{arc: [1, 0], radius: 1}, [0, 1], [0, 0]]", "cannot start with an arc"},
		{"collinear through", "[[0, 0], [2, 0], {arc: [4, 0], through: [3, 0]}, [2, 2]]", "lies on the line"},
		{"rect radius too large", "{rect: [2, 1], radius: 0.6}", "half the shorter side"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ds := compileSrc(t, "version: 1\nparts:\n  - {primitive: extrude2d, profile: "+tc.profile+"}\n")
			if !diag.HasErrors(ds) {
				t.Fatalf("compiled without error")
			}
			var msgs []string
			for _, d := range ds {
				msgs = append(msgs, d.Message)
				if d.Line == 0 {
					t.Errorf("diagnostic %q has no line", d.Message)
				}
			}
			if !strings.Contains(strings.Join(msgs, "\n"), tc.want) {
				t.Errorf("got %v, want a message containing %q", msgs, tc.want)
			}
		})
	}
	for _, src := range []string{
		"{primitive: extrude2d, profile: [[0, 0], {arc: [1, 1]}]}",
		"{primitive: extrude2d, profile: [[0, 0], {arc: [1, 1], radius: 1, through: [0, 1]}]}",
		"{primitive: extrude2d, profile: {rect: [1, 1], circle: 1}}",
		"{primitive: extrude2d, profile: {slot: [4, 1], radius: 1}}",
		"{primitive: extrude2d, profile: [[0, 0], {fillet: 1, cw: true}]}",
		"{primitive: extrude2d, profile: {square: 1}}",
		"{primitive: extrude2d, profile: {oval: [2, 1], radius: .1}}",
		"{primitive: extrude2d, profile: {oval: [2, 1], turns: 2}}",
		"{primitive: extrude2d, profile: {spiral: [1, 2], turns: 2}}",
	} {
		if _, ds := cadcore.Parse("t.cad.yaml", []byte("version: 1\nparts:\n  - "+src+"\n")); !diag.HasErrors(ds) {
			t.Errorf("%s parses without error", src)
		}
	}
}

// TestDraftTiltsSidesByTheAngle drafts a box's sides 5 degrees: each side's normal rises by the angle, the bottom (the neutral plane) keeps its size and the top shrinks by 2h·tan(5°) on each axis.
func TestDraftTiltsSidesByTheAngle(t *testing.T) {
	asm := mustCompile(t, "version: 1\nparts:\n  - {primitive: box, size: [4, 2, 3], ops: [{op: draft, angleDeg: 5}]}\n")
	m := asm.Parts[0].Mesh
	ang := 5 * math.Pi / 180
	sides := 0
	for _, f := range m.Faces {
		n := m.FaceNormalArea(f.Verts).Norm()
		if math.Abs(n.Y) > 0.99 {
			continue
		}
		sides++
		if math.Abs(n.Y-math.Sin(ang)) > 1e-9 {
			t.Errorf("side normal %v rises %g, want sin(5°) = %g", n, n.Y, math.Sin(ang))
		}
	}
	if sides != 4 {
		t.Fatalf("got %d side faces, want 4", sides)
	}
	b := m.Bounds()
	within(t, "bottom width", b.Max.X-b.Min.X, 4, 1e-9)
	shrink := 2 * 2 * math.Tan(ang)
	top, bot := 0.0, 0.0
	for _, v := range m.Verts {
		if v.Y > 0.5 {
			top = math.Max(top, v.X)
		} else {
			bot = math.Max(bot, v.X)
		}
	}
	within(t, "top width", 2*top, 4-shrink, 1e-9)
	rep := m.CheckTopology()
	h := 2.0
	a1, am, a2 := 4.0*3.0, (4-shrink/2)*(3-shrink/2), (4-shrink)*(3-shrink)
	within(t, "drafted volume", rep.Volume, h/6*(a1+4*am+a2), 1e-9)

	// A neutral plane at the top widens the part below it, and a hole's wall drafts with faces: inner.
	asm = mustCompile(t, "version: 1\nparts:\n  - {primitive: box, size: [4, 2, 4], ops: [{op: subtract, part: {primitive: cylinder, radius: 1, height: 3}}, {op: draft, angleDeg: 3, neutral: 1, faces: [sides, inner]}]}\n")
	m = asm.Parts[0].Mesh
	if b := m.Bounds(); b.Max.X <= 2+1e-9 {
		t.Errorf("draft with neutral at the top left the bottom at width %g, want wider than 4", b.Max.X-b.Min.X)
	}
	if rep := m.CheckTopology(); !rep.Watertight || rep.Genus != 1 {
		t.Errorf("drafted plate with hole: %+v", rep)
	}

	_, ds := compileSrc(t, "version: 1\nparts:\n  - {primitive: box, ops: [{op: draft, angleDeg: 5, faces: all}]}\n")
	if !diag.HasErrors(ds) {
		t.Errorf("draft of the top face compiled without error")
	}
}

// TestHullIsConvex hulls a part with a tool and checks every vertex lies behind every face plane, the result is closed, and its volume is the analytic stadium prism's.
func TestHullIsConvex(t *testing.T) {
	asm := mustCompile(t, "version: 1\nparts:\n  - {primitive: cylinder, radius: 1, height: 1, segments: 64, ops: [{op: hull, part: {primitive: cylinder, radius: 1, height: 1, segments: 64, move: [4, 0, 0]}}]}\n")
	m := asm.Parts[0].Mesh
	rep := m.CheckTopology()
	if !rep.Watertight {
		t.Fatalf("hull is not closed: %+v", rep)
	}
	for fi, f := range m.Faces {
		n := m.FaceNormalArea(f.Verts).Norm()
		off := n.Dot(m.Verts[f.Verts[0]])
		for _, v := range m.Verts {
			if n.Dot(v)-off > 1e-9 {
				t.Fatalf("vertex %v lies outside face %d", v, fi)
			}
		}
	}
	poly := 64 * math.Sin(2*math.Pi/64) / 2
	within(t, "hull volume", rep.Volume, poly+4*2, 1e-9)
	tags := map[string]int{}
	for _, f := range m.Faces {
		tags[f.Tag]++
	}
	if tags["top"] != 1 || tags["bottom"] != 1 {
		t.Errorf("hull face tags %v, want one top and one bottom", tags)
	}
}

// TestClearanceGrowsTools subtracts a cylinder with a clearance: the hole is the n-gon whose apothem grew by the clearance.
func TestClearanceGrowsTools(t *testing.T) {
	plain := solid(t, "{primitive: box, size: [10, 1, 10]}")
	cut := solid(t, "{primitive: box, size: [10, 1, 10], ops: [{op: subtract, clearance: 0.2, part: {primitive: cylinder, radius: 2, height: 4, segments: 32}}]}")
	n := 32.0
	apothem := 2*math.Cos(math.Pi/n) + 0.2
	within(t, "removed volume", plain.Volume-cut.Volume, n*apothem*apothem*math.Tan(math.Pi/n), 1e-9)
	if _, ds := cadcore.Parse("t.cad.yaml", []byte("version: 1\nparts:\n  - {primitive: box, ops: [{op: bevel, width: 0.1, clearance: 0.1}]}\n")); !diag.HasErrors(ds) {
		t.Errorf("clearance on bevel parses without error")
	}
}

// TestAnchors reads a file that names a value once with & and takes it again with * and <<, like the same file written out, and refuses anchors that hold themselves or multiply past what a file may hold.
func TestAnchors(t *testing.T) {
	volumes := func(src string) []float64 {
		t.Helper()
		var out []float64
		for _, p := range mustCompile(t, src).Parts {
			out = append(out, p.Mesh.CheckTopology().Volume)
		}
		return out
	}
	named := volumes(`version: 1
parts:
  - &ring {name: a, primitive: revolve, profile: &wall [[2, 0], [3, 0], [3, 1], [2, 1]], ops: &bored [{op: subtract, part: {primitive: cylinder, radius: 0.1, height: 9, move: [2.5, 0, 0]}}]}
  - {name: b, primitive: revolve, segments: 48, profile: *wall, ops: *bored}
  - {<<: *ring, name: c, segments: 16}
`)
	written := volumes(`version: 1
parts:
  - {name: a, primitive: revolve, profile: [[2, 0], [3, 0], [3, 1], [2, 1]], ops: [{op: subtract, part: {primitive: cylinder, radius: 0.1, height: 9, move: [2.5, 0, 0]}}]}
  - {name: b, primitive: revolve, segments: 48, profile: [[2, 0], [3, 0], [3, 1], [2, 1]], ops: [{op: subtract, part: {primitive: cylinder, radius: 0.1, height: 9, move: [2.5, 0, 0]}}]}
  - {name: c, primitive: revolve, segments: 16, profile: [[2, 0], [3, 0], [3, 1], [2, 1]], ops: [{op: subtract, part: {primitive: cylinder, radius: 0.1, height: 9, move: [2.5, 0, 0]}}]}
`)
	if !slices.Equal(named, written) {
		t.Errorf("with anchors the parts hold %v, written out %v", named, written)
	}
	bomb := "version: 1\nparams:\n  a0: &a0 [1, 1, 1, 1, 1, 1, 1, 1, 1, 1]\n"
	for i := range 9 {
		bomb += fmt.Sprintf("  a%d: &a%d [%s]\n", i+1, i+1, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*a%d, ", i), 10), ", "))
	}
	for name, src := range map[string]string{
		"a bomb":               bomb + "parts: [{primitive: box}]\n",
		"an anchor in its own": "version: 1\nparts: &p [{parts: *p}]\n",
	} {
		if _, ds := cadcore.Parse("t.cad.yaml", []byte(src)); !diag.HasErrors(ds) {
			t.Errorf("%s was read", name)
		}
	}
}
