package clitests6

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const twoMaterialCAD = `version: 1
name: duo
units: mm
materials:
  brass:
    color: '#d4a23e'
    roughness: 0.28
    metallic: 0.88
  leather:
    color: '#3a2214'
    roughness: 0.72
parts:
  - name: plate
    material: brass
    primitive: box
    size: [20, 4, 20]
  - name: pad
    material: leather
    primitive: box
    size: [16, 2, 16]
    pos: [0, 3, 0]
`

// materialsDropped reports whether ds holds an export-attribute-dropped warning about materials.
func materialsDropped(ds []diag.Diagnostic) bool {
	for _, d := range ds {
		if d.Code == diag.CodeExportAttributeDropped && strings.Contains(d.Message, "materials") {
			return true
		}
	}
	return false
}

// TestMaterialsWarningFollowsFormat checks that kiln cad and kiln sculpt warn that several materials are dropped only for the formats that drop them: .fbx and USD write one material per part, as .glb does, and .stl writes none.
func TestMaterialsWarningFollowsFormat(t *testing.T) {
	dir := t.TempDir()
	cadIn := filepath.Join(dir, "duo.cad.yaml")
	clitest2.WriteFile(t, cadIn, twoMaterialCAD)
	sculptIn := filepath.Join(dir, "beetle.sculpt.yaml")
	clitest2.WriteFile(t, sculptIn, clitest3.BeetleSculpt)
	for _, ext := range []string{"fbx", "usda", "usdc", "usdz", "stl"} {
		want := ext == "stl"
		t.Run("cad."+ext, func(t *testing.T) {
			code, st, stderr := clitest1.RunCapture(t, "cad", cadIn, "-o", filepath.Join(dir, "duo."+ext), "-json")
			if code != clicore.ExitOK {
				t.Fatalf("kiln cad: exit %d, stdout=%s stderr=%s", code, st, stderr)
			}
			var r clicore.CadResult
			clitest1.DecodeOne(t, st, &r)
			if got := materialsDropped(r.Diagnostics); got != want {
				t.Errorf("materials warning = %v, want %v; diagnostics = %+v", got, want, r.Diagnostics)
			}
		})
		t.Run("sculpt."+ext, func(t *testing.T) {
			code, st, stderr := clitest1.RunCapture(t, "sculpt", sculptIn, "-o", filepath.Join(dir, "beetle."+ext), "-json")
			if code != clicore.ExitOK {
				t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
			}
			var r clicore.SculptResult
			clitest1.DecodeOne(t, st, &r)
			if got := materialsDropped(r.Diagnostics); got != want {
				t.Errorf("materials warning = %v, want %v; diagnostics = %+v", got, want, r.Diagnostics)
			}
		})
	}
}
