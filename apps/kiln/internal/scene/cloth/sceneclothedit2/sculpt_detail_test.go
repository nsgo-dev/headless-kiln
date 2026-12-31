package sceneclothedit2

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptDetailErrors checks that every invalid detail layer is a field error on its own line.
func TestSculptDetailErrors(t *testing.T) {
	head := "version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.3\n    detail:\n"
	for _, c := range []struct {
		name, layer, field, msg string
	}{
		{"no type", "      - {amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0]", "needs a type"},
		{"unknown type", "      - {type: waves, amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0].type", "unknown detail type"},
		{"unknown layer", "      - {type: fbm, layer: bump, amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0].layer", "unknown detail layer"},
		{"amplitude zero", "      - {type: fbm, amplitude: 0, scale: 0.1}", "primitives[0].detail[0].amplitude", "must be positive"},
		{"amplitude over half scale", "      - {type: fbm, amplitude: 0.06, scale: 0.1}", "primitives[0].detail[0].amplitude", "more than half the scale"},
		{"scale negative", "      - {type: fbm, amplitude: 0.01, scale: -0.1}", "primitives[0].detail[0].scale", "must be positive"},
		{"octaves on stripes", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], octaves: 2}", "primitives[0].detail[0].octaves", "no octaves"},
		{"octaves out of range", "      - {type: fbm, amplitude: 0.01, scale: 0.1, octaves: 7}", "primitives[0].detail[0].octaves", "between 1 and 6"},
		{"dir on fbm", "      - {type: fbm, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0]}", "primitives[0].detail[0].dir", "only stripes"},
		{"stripes without dir", "      - {type: stripes, amplitude: 0.01, scale: 0.1}", "primitives[0].detail[0]", "needs dir"},
		{"zero dir", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [0, 0, 0]}", "primitives[0].detail[0].dir", "zero length"},
		{"falloff without region", "      - {type: fbm, amplitude: 0.01, scale: 0.1, falloff: 0.1}", "primitives[0].detail[0].falloff", "has no region"},
		{"falloff zero", "      - {type: fbm, amplitude: 0.01, scale: 0.1, falloff: 0, region: {shape: sphere, radius: 0.1}}", "primitives[0].detail[0].falloff", "must be positive"},
		{"region shape", "      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: torus, radius: 0.1}}", "primitives[0].detail[0].region.shape", "sphere, ellipsoid, capsule or box"},
		{"region key of another shape", "      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: sphere, radius: 0.1, size: [1, 1, 1]}}", "primitives[0].detail[0].region.size", "has no size"},
		{"region radius", "      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: sphere}}", "primitives[0].detail[0].region.radius", "must be positive"},
		{"not finite", "      - {type: fbm, amplitude: .nan, scale: 0.1}", "primitives[0].detail[0].amplitude", "finite"},
		{"both scale and frequency", "      - {type: fbm, amplitude: 0.01, scale: 0.1, frequency: 10}", "primitives[0].detail[0].frequency", "cannot set both scale and frequency"},
		{"frequency non-positive", "      - {type: fbm, amplitude: 0.01, frequency: -5}", "primitives[0].detail[0].frequency", "must be positive"},
		{"frequency not finite", "      - {type: fbm, amplitude: 0.01, frequency: .inf}", "primitives[0].detail[0].frequency", "finite"},
		{"lacunarity too small", "      - {type: fbm, amplitude: 0.01, scale: 0.1, lacunarity: 1}", "primitives[0].detail[0].lacunarity", "greater than 1"},
		{"lacunarity on stripes", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], lacunarity: 2}", "primitives[0].detail[0].lacunarity", "no lacunarity"},
		{"gain zero", "      - {type: fbm, amplitude: 0.01, scale: 0.1, gain: 0}", "primitives[0].detail[0].gain", "in (0, 1]"},
		{"gain over one", "      - {type: fbm, amplitude: 0.01, scale: 0.1, gain: 1.5}", "primitives[0].detail[0].gain", "in (0, 1]"},
		{"gain on stripes", "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], gain: 0.5}", "primitives[0].detail[0].gain", "no gain"},
		{"too many", strings.Repeat("      - {type: fbm, amplitude: 0.01, scale: 0.1}\n", 5), "primitives[0].detail", "more than the 4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(head + c.layer + "\n")
			doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			_, err := CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled")
			}
			d := scenesculpt.SculptDiagnostic("t.sculpt.yaml", data, err)
			if d.Field != c.field || !strings.Contains(d.Message, c.msg) || d.Line < 5 {
				t.Fatalf("got %s (field %q, line %d), want field %q mentioning %q", d.Message, d.Field, d.Line, c.field, c.msg)
			}
		})
	}
	// A paint leaves its detail out with a warning, and a region takes no primitive-only key.
	data := []byte("version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.3\n  - shape: sphere\n    op: paint\n    color: '#ff0000'\n    radius: 0.1\n    detail:\n      - {type: fbm, amplitude: 0.01, scale: 0.1}\n")
	doc, _ := sceneparams.ParseSculpt("t.sculpt.yaml", data)
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatalf("a paint with detail: %v", err)
	}
	if ds := SculptNoteDiagnostics("t", data, f); len(ds) != 1 || ds[0].Line != 9 || ds[0].Code != diag.CodeSculptKeyIgnored {
		t.Fatalf("a paint with detail warns %v", ds)
	}
	if _, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(head+"      - {type: fbm, amplitude: 0.01, scale: 0.1, region: {shape: sphere, radius: 0.1, op: union}}\n")); len(ds) != 1 || ds[0].Line != 6 || ds[0].Code != diag.CodeSchema {
		t.Fatalf("a region with op: %v", ds)
	}
}

// TestSculptDetailFlowErrors checks every refused flow and stretch key, each on its own line.
func TestSculptDetailFlowErrors(t *testing.T) {
	sphere := "version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.3\n    detail:\n"
	tube := "version: 1\nprimitives:\n  - shape: tube\n    from: [0, 0, 0]\n    to: [0.3, 0, 0]\n    radius: 0.05\n    detail:\n"
	group := "version: 1\ngroups:\n  - name: g\n    detail:\n"
	for _, c := range []struct {
		name, head, layer, field, msg string
	}{
		{"no flow kind", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {}}", "primitives[0].detail[0].flow", "exactly one of tube, axis and toward"},
		{"two flow kinds", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {axis: [0, 1, 0], toward: [0, 1, 0]}}", "primitives[0].detail[0].flow", "exactly one of"},
		{"tube flow off a tube", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {tube: true}}", "primitives[0].detail[0].flow.tube", "only a tube primitive"},
		{"zero axis", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {axis: [0, 0, 0]}}", "primitives[0].detail[0].flow.axis", "zero length"},
		{"stretch without flow", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, stretch: 4}", "primitives[0].detail[0].stretch", "needs a flow"},
		{"stretch on stripes", tube, "      - {type: stripes, amplitude: 0.01, scale: 0.1, flow: {tube: true}, stretch: 4}", "primitives[0].detail[0].stretch", "nothing to stretch"},
		{"stretch out of range", tube, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {tube: true}, stretch: 0.5}", "primitives[0].detail[0].stretch", "between 1 and 16"},
		{"stripes dir and flow", sphere, "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], flow: {axis: [0, 1, 0]}}", "primitives[0].detail[0].dir", "not both"},
		{"cracks dir", sphere, "      - {type: cracks, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0]}", "primitives[0].detail[0].dir", "not cracks"},
		{"group tube flow", group, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {tube: true}}", "groups[0].detail[0].flow.tube", "only a tube primitive"},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := c.head + c.layer + "\n"
			if c.head == group {
				body += "primitives:\n  - {shape: sphere, radius: 0.3, group: g}\n"
			}
			data := []byte(body)
			doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			_, err := CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled")
			}
			d := scenesculpt.SculptDiagnostic("t.sculpt.yaml", data, err)
			if d.Field != c.field || !strings.Contains(d.Message, c.msg) || d.Line < 4 {
				t.Fatalf("got %s (field %q, line %d), want field %q mentioning %q", d.Message, d.Field, d.Line, c.field, c.msg)
			}
		})
	}
}
