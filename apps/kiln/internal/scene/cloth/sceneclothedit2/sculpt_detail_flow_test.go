package sceneclothedit2

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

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
