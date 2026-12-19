package sceneclothedit2

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptSharpWithErrors checks every refused sharpWith, on its entry's line.
func TestSculptSharpWithErrors(t *testing.T) {
	head := "version: 1\ngroups:\n  - name: g\nprimitives:\n  - {name: a, shape: sphere, radius: 0.3}\n  - {name: p, shape: sphere, op: paint, color: '#ff0000', radius: 0.1}\n  - {name: m, shape: sphere, radius: 0.1, group: g}\n"
	for _, c := range []struct {
		name, prim, field, msg string
	}{
		{"unknown", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [nope]}", "primitives[3].sharpWith[0]", "no primitive is named"},
		{"itself", "  - {name: b, shape: box, size: [0.1, 0.1, 0.1], sharpWith: [b]}", "primitives[3].sharpWith[0]", "join itself"},
		{"later", "  - {name: b, shape: box, size: [0.1, 0.1, 0.1], sharpWith: [c]}\n  - {name: c, shape: sphere, radius: 0.1}", "primitives[3].sharpWith[0]", "written after"},
		{"paint", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [p]}", "primitives[3].sharpWith[0]", "is a paint"},
		{"other group", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [m]}", "primitives[3].sharpWith[0]", "another blend group"},
		{"on a paint", "  - {shape: box, op: paint, color: '#00ff00', size: [0.1, 0.1, 0.1], sharpWith: [a]}", "primitives[3].sharpWith", "no seam"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(head + c.prim + "\n")
			doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			_, err := CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled")
			}
			d := scenesculpt.SculptDiagnostic("t.sculpt.yaml", data, err)
			if d.Field != c.field || !strings.Contains(d.Message, c.msg) || d.Line != 8 {
				t.Fatalf("got %s (field %q, line %d), want field %q on line 8 mentioning %q", d.Message, d.Field, d.Line, c.field, c.msg)
			}
		})
	}
}
