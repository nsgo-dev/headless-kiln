package sceneclothedit2

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptTubeLensRimInfo checks that a lens whose rim is thinner than two voxels gets a sculpt-thin-feature info, and a stadium of the same size none.
func TestSculptTubeLensRimInfo(t *testing.T) {
	src := `version: 1
resolution: 48
primitives:
  - {shape: tube, closed: true, section: %s, points: [{pos: [0, 0, 0], radius: 0.05, width: 0.1}, {pos: [1, 0, 0], radius: 0.05, width: 0.1}, {pos: [0.5, 0, 0.8], radius: 0.05, width: 0.1}]}
`
	for _, sec := range []string{"lens", "stadium"} {
		data := []byte(fmt.Sprintf(src, sec))
		doc, ds := sceneparams.ParseSculpt("r.sculpt.yaml", data)
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		ds = SculptThinDiagnostics("r.sculpt.yaml", data, f)
		if sec == "stadium" {
			if len(ds) != 0 {
				t.Errorf("stadium: %v, want no diagnostic", ds)
			}
			continue
		}
		if len(ds) != 1 || ds[0].Severity != diag.Info || ds[0].Code != diag.CodeSculptThinFeature || !strings.Contains(ds[0].Message, "lens rim") {
			t.Fatalf("lens: %v, want one sculpt-thin-feature info about its rim", ds)
		}
	}
}

// TestSculptTubeGeneratedErrors checks that every misuse of the generated tube's keys is an error on its field.
func TestSculptTubeGeneratedErrors(t *testing.T) {
	cases := []struct {
		prim, field, msg string
	}{
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, points: [{pos: [0, 0, 0], radius: 0.1}, {pos: [0, 1, 0], radius: 0.1}]}`, "primitives[1].points", "not both"},
		{`{shape: tube, from: [0, 0, 0], dir: [0, 1, 0], radius: 0.1}`, "primitives[1].dir", "needs a length"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], dir: [0, 1, 0], length: 1, radius: 0.1}`, "primitives[1].dir", "not both"},
		{`{shape: tube, from: [0, 0, 0], radius: 0.1}`, "primitives[1].from", "needs where it goes"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: [[0, 0.1], [1.5, 0]]}`, "primitives[1].radius[1]", "between 0 and 1"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: [[0.5, 0.1], [0.5, 0]]}`, "primitives[1].radius[1]", "does not come after"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: -0.1}`, "primitives[1].radius", "non-negative"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, width: [[0, 0.1], [1, -0.1]]}`, "primitives[1].width[1]", "non-negative"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], profile: feather}`, "primitives[1].profile", "unknown profile"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, section: diamond}`, "primitives[1].section", "unknown section"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, section: lens, edge: 1.5}`, "primitives[1].edge", "between 0 and 1"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, section: stadium, edge: 0.5}`, "primitives[1].edge", "no edge"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0], radius: 0.1, segments: 2}`, "primitives[1].segments", "between 3 and 64"},
		{`{shape: tube, from: [0, 0, 0], to: [0, 1, 0]}`, "primitives[1].radius", "needs a radius"},
		{`{shape: tube, width: 0.1, points: [{pos: [0, 0, 0], radius: 0.1}, {pos: [0, 1, 0], radius: 0.1}]}`, "primitives[1].width", "from each point"},
		{`{shape: tube, to: [0, 1, 0], points: [{pos: [0, 0, 0], radius: 0.1}, {pos: [0, 1, 0], radius: 0.1}]}`, "primitives[1].to", "has none"},
		{`{shape: sphere, pos: [0, 0, 0], radius: [[0, 0.1], [1, 0.2]]}`, "primitives[1].radius", "[t, value] keys"},
		{`{shape: capsule, a: [0, 0, 0], b: [0, 1, 0], radius: 0.1, from: [0, 0, 0]}`, "primitives[1].from", "only a tube"},
		{`{shape: sphere, pos: [0, 0, 0], radius: 0.1, section: lens}`, "primitives[1].section", "only a tube"},
	}
	for _, c := range cases {
		data := []byte("version: 1\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n  - " + c.prim + "\n")
		doc, ds := sceneparams.ParseSculpt("e.sculpt.yaml", data)
		if len(ds) > 0 {
			t.Fatalf("%s: %v", c.prim, ds)
		}
		_, err := CompileSculpt(doc, 0)
		if err == nil {
			t.Fatalf("%s: no error", c.prim)
		}
		d := scenesculpt.SculptDiagnostic("e.sculpt.yaml", data, err)
		if d.Field != c.field || !strings.Contains(d.Message, c.msg) {
			t.Errorf("%s: %s: %s, want %s and %q", c.prim, d.Field, d.Message, c.field, c.msg)
		}
	}
	for _, src := range []string{
		"version: 1\nprofiles:\n  - {name: a, radius: 0.1}\n  - {name: a, radius: 0.2}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n",
		"version: 1\nprofiles:\n  - {name: a, radius: 0.1, section: blob}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n",
	} {
		doc, ds := sceneparams.ParseSculpt("e.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		if _, err := CompileSculpt(doc, 0); err == nil || !strings.Contains(err.Error(), "profiles[1]") && !strings.Contains(err.Error(), "profiles[0].section") {
			t.Errorf("%q: error %v, want one on the profile", src, err)
		}
	}
	// A radius of another shape is a schema error on its line.
	_, ds := sceneparams.ParseSculpt("e.sculpt.yaml", []byte("version: 1\nprimitives:\n  - shape: tube\n    radius: {a: 1}\n"))
	if len(ds) != 1 || ds[0].Code != diag.CodeSchema || ds[0].Line != 4 {
		t.Errorf("radius mapping: %v, want one schema error on line 4", ds)
	}
}
