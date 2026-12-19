package sceneclothedit2

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

// TestSculptPBRFieldValidation checks invalid AO/ORM YAML field values fail cleanly with field paths.
func TestSculptPBRFieldValidation(t *testing.T) {
	cases := []struct {
		name  string
		extra string
	}{
		{"negative aoRadius", "aoRadius: -0.1"},
		{"zero aoRadius", "aoRadius: 0"},
		{"aoStrength > 1", "aoStrength: 1.5"},
		{"aoDarken < 0", "aoDarken: -0.2"},
		{"curvatureRoughness > 1", "curvatureRoughness: 1.2"},
		{"material aoDarken > 1", "materials:\n  - name: m\n    aoDarken: 1.1"},
		{"material curvatureRoughness < -1", "materials:\n  - name: m\n    curvatureRoughness: -1.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			yml := "version: 1\n" + tc.extra + "\nprimitives:\n  - shape: sphere\n    radius: 0.2\n"
			doc, diags := sceneparams.ParseSculpt("bad.sculpt.yaml", []byte(yml))
			if len(diags) > 0 {
				t.Fatalf("unexpected parse diag: %v", diags)
			}
			if _, err := CompileSculpt(doc, 0); err == nil {
				t.Fatalf("expected CompileSculpt error for %s", tc.name)
			}
		})
	}
}
