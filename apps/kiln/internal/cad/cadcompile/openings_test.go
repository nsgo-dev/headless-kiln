package cadcompile

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestSwitchedOffKeys writes false, none, off and null for keys that take a description: each reads as if the key were not there.
func TestSwitchedOffKeys(t *testing.T) {
	const part = "version: 1\nparts:\n  - {name: block, primitive: box, size: [0.2, 0.1, 0.1], pos: [0.3, 0, 0]%s}\n"
	want := mustCompile(t, strings.Replace(part, "%s", "", 1)).Parts[0].Mesh
	for _, key := range []string{"mirror: false", "mirror: none", "mirror: off", "mirror: ~", "pattern: false", "pattern: none", "ops: none", "edges: false", "move: none", "rot: false"} {
		got := mustCompile(t, strings.Replace(part, "%s", ", "+key, 1)).Parts
		if len(got) != 1 || len(got[0].Mesh.Verts) != len(want.Verts) || got[0].Mesh.Bounds() != want.Bounds() {
			t.Errorf("%s: %d parts, not the plain block", key, len(got))
		}
	}
	// What must be given, and what is no switch, is still reported.
	for _, bad := range []string{"primitive: false", "size: [0.2, 0.1, 0.1], primitive: box, mirror: w"} {
		if _, ds := cadcore.Parse("test.cad.yaml", []byte("version: 1\nparts:\n  - {name: block, "+bad+"}\n")); !diag.HasErrors(ds) {
			t.Errorf("%s was accepted", bad)
		}
	}
}

// TestHolesOverTheOutline cuts holes that reach over the edge of a plate or into each other: each is the opening it draws.
func TestHolesOverTheOutline(t *testing.T) {
	plate := func(holes string) string {
		return "version: 1\nparts:\n  - {name: plate, primitive: extrude2d, profile: {rect: [0.4, 0.2]}, height: 0.01, holes: [" + holes + "]}\n"
	}
	for _, c := range []struct {
		name, holes string
		area        float64
	}{
		{"inside", "{rect: [0.1, 0.1]}", 0.08 - 0.01},
		{"a notch", "{rect: [0.1, 0.1], center: [0, 0.1]}", 0.08 - 0.005},
		{"a corner", "{rect: [0.1, 0.1], center: [0.2, 0.1]}", 0.08 - 0.0025},
		{"flush with the edge", "{rect: [0.1, 0.1], center: [0, 0.05]}", 0.08 - 0.01},
		{"side by side", "{rect: [0.1, 0.1]}, {rect: [0.1, 0.05], center: [0.1, 0]}", 0.08 - 0.01 - 0.005},
		{"two in one", "{rect: [0.1, 0.1]}, {rect: [0.1, 0.05], center: [0.075, 0]}", 0.08 - 0.01 - 0.00375},
		{"a notch and a hole", "{rect: [0.05, 0.05], center: [-0.1, 0]}, {rect: [0.1, 0.1], center: [0.1, 0.1]}", 0.08 - 0.0025 - 0.005},
	} {
		p := mustCompile(t, plate(c.holes)).Parts[0]
		if !p.Topology.Watertight || p.Topology.Shells != 1 {
			t.Errorf("%s: watertight %t, %d shells", c.name, p.Topology.Watertight, p.Topology.Shells)
		}
		if v := p.Topology.Volume; math.Abs(v-c.area*0.01) > 1e-7 {
			t.Errorf("%s: volume %g, want %g", c.name, v, c.area*0.01)
		}
	}
}

// TestMisplacedHole reports a hole that cannot be cut by its part and its number, with the line that makes it fit.
func TestMisplacedHole(t *testing.T) {
	for _, c := range []struct{ name, profile, hole, want, fix string }{
		{"beside", "{rect: [0.4, 0.2]}", "{rect: [0.05, 0.05], center: [0.5, 0]}", `hole 1 of "arm"`, "center: [0.1"},
		{"the wrong way round", "{rect: [0.02, 0.4]}", "{rect: [0.3, 0.01]}", "cuts through the whole", "rect: [0.01, 0.3]"},
		{"as large as the part", "{rect: [0.1, 0.1]}", "{rect: [0.2, 0.2]}", "cuts through the whole", "smaller"},
	} {
		_, ds := compileSrc(t, "version: 1\nparts:\n  - {name: arm, primitive: extrude2d, height: 0.01, profile: "+c.profile+", holes: ["+c.hole+"]}\n")
		if len(ds) == 0 || !strings.Contains(ds[0].Message, c.want) || !strings.Contains(ds[0].Fix, c.fix) || ds[0].Line != 3 {
			t.Errorf("%s: %+v, want %q and the fix %q", c.name, ds, c.want, c.fix)
		}
	}
}
