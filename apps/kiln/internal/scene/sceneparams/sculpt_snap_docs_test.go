package sceneparams

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// docsSculptBlock returns the YAML block under the <!-- kiln: <file> --> marker in docs/public/en/authoring.md.
func docsSculptBlock(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile("../../../../../docs/public/en/authoring.md")
	if err != nil {
		t.Fatal(err)
	}
	marker := "<!-- kiln: " + file + " -->\n```yaml\n"
	_, rest, ok := strings.Cut(string(data), marker)
	if !ok {
		t.Fatalf("docs/public/en/authoring.md has no %s block", file)
	}
	body, _, ok := strings.Cut(rest, "\n```\n")
	if !ok {
		t.Fatalf("docs/public/en/authoring.md: the %s block is not closed", file)
	}
	return body + "\n"
}

// TestSculptSnapDocsFeathersRest checks the claim of the guide's wing example: only the points snap, so the example spaces them closely enough that every feather's centre line, sampled along each straight piece of the tube, stays near its 6 mm gap from the body between the points too, instead of sinking into the convex flank.
func TestSculptSnapDocsFeathersRest(t *testing.T) {
	src := docsSculptBlock(t, "wing.sculpt.yaml")
	f := compileSnapSrc(t, src, 0)
	body := compileSnapSrc(t, src[:strings.Index(src, "  - shape: tube")], 0)
	const gap, tol = 0.006, 0.002
	tubes := 0
	for i, p := range f.Prims {
		if p.Tube == nil {
			continue
		}
		tubes++
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, s := range p.Tube.Segs {
			for _, u := range []float64{0, 0.5, 1} {
				v := scenesculpt.Scale3(s.Ba, u)
				q := [3]float64{s.A[0] + v[0], s.A[1] + v[1], s.A[2] + v[2]}
				d := body.SDF(q[0], q[1], q[2])
				lo, hi = math.Min(lo, d), math.Max(hi, d)
			}
		}
		t.Logf("primitives[%d]: centre line %.4f to %.4f m from the body", i, lo, hi)
		if lo < gap-tol || hi > gap+tol {
			t.Errorf("primitives[%d]: centre line runs %.4f to %.4f m from the body, want within %.3f of %.3f", i, lo, hi, tol, gap)
		}
	}
	if tubes != 3 {
		t.Fatalf("%d tubes, want 3", tubes)
	}
}
