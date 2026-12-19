package scenefactory

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

func TestSculptSharpUnused(t *testing.T) {
	check := func(name, src string, want int, wantLine int, wantText string) {
		t.Helper()
		doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		f, err := sceneclothedit2.CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, _, ext, err := f.PolygonizeStats()
		if err != nil {
			t.Fatal(err)
		}
		got := SculptSharpDiagnostics("t.sculpt.yaml", []byte(src), f, ext)
		if len(got) != want {
			t.Fatalf("%s: %d diagnostics %v, want %d", name, len(got), got, want)
		}
		if want == 0 {
			return
		}
		d := got[0]
		if d.Code != diag.CodeSculptSharpUnused || d.Severity != diag.Info || d.Line != wantLine || !strings.Contains(d.Message, wantText) {
			t.Errorf("%s: %+v, want sculpt-sharp-unused on line %d mentioning %q", name, d, wantLine, wantText)
		}
	}
	// A sharp sphere that blends into another over k 0.05 rounds the crease it would make, while k 0 keeps it.
	twoSpheres := "version: 1\nresolution: 64\nprimitives:\n  - shape: sphere\n    radius: 0.5\n  - shape: sphere\n    pos: [0.5, 0, 0]\n    radius: 0.3\n    k: %s\n    sharp: true\n"
	check("sharp sphere with k", fmt.Sprintf(twoSpheres, "0.05"), 1, 10, "k 0.05 m")
	check("sharp sphere with k 0", fmt.Sprintf(twoSpheres, "0"), 0, 0, "")
	// A lone smooth sphere has no crease to keep.
	check("sphere", "version: 1\nresolution: 24\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    sharp: true\n", 1, 6, "no vertex near it")
	// A box whose round spans several voxels has rounded edges.
	check("round box", "version: 1\nresolution: 24\nprimitives:\n  - shape: box\n    size: [1, 1, 1]\n    round: 0.2\n    sharp: true\n", 1, 7, "round of 0.2 m")
	// A box with a thin bevel keeps its creases, and copies of a repeated sharp box report once when none creases and not at all when one does.
	check("bevelled box", "version: 1\nresolution: 24\nprimitives:\n  - shape: box\n    size: [1, 1, 1]\n    round: 0.01\n    sharp: true\n", 0, 0, "")
	check("repeated spheres", "version: 1\nresolution: 48\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    sharp: true\n    repeat: {count: 2, offset: [1.2, 0, 0]}\n", 1, 6, "primitives[0]#0")
}
