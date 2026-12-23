package blendgen

import (
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestSolidifyUnsupported holds the Solidify settings kiln does not evaluate, Angle Clamp in Complex mode, the Round boundary of Complex mode and an edge of three faces, to errors the importer reports.
func TestSolidifyUnsupported(t *testing.T) {
	data, err := os.ReadFile("testdata/solid_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		if !strings.HasPrefix(o.Name, "Unsupported") {
			continue
		}
		seen++
		if _, err := Solidify(o, o.Mesh, o.Modifiers[0]); err == nil {
			t.Errorf("%s: no error", o.Name)
		}
	}
	if seen != 3 {
		t.Fatalf("%d unsupported objects, want 3", seen)
	}
}
