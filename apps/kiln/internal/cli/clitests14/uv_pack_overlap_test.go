package clitests14

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestUVPackOverlaps packs two squares with the same UVs, which come apart without a word unless -merge-overlapping stacks them, and a strip folded back over itself, which stays folded and is reported.
func TestUVPackOverlaps(t *testing.T) {
	const square = "vt 0 0\nvt 1 0\nvt 1 1\nvt 0 1\n"
	stacked := "v 0 0 0\nv 1 0 0\nv 1 1 0\nv 0 1 0\nv 3 0 0\nv 4 0 0\nv 4 1 0\nv 3 1 0\n" + square + "f 1/1 2/2 3/3 4/4\nf 5/1 6/2 7/3 8/4\n"
	folded := "v 0 0 0\nv 1 0 0\nv 1 1 0\nv 0 1 0\nv 1 0 1\nv 1 1 1\n" + square + "f 1/1 2/2 3/3 4/4\nf 2/2 5/1 6/4 3/3\n"
	for _, tc := range []struct {
		name, obj string
		args      []string
		charts    int
		warns     bool
		overlaps  bool
	}{
		{"stacked", stacked, nil, 2, false, false},
		{"merged", stacked, []string{"-merge-overlapping"}, 1, false, true},
		{"folded", folded, nil, 1, true, true},
		{"folded-udim", folded, []string{"-udim", "1"}, 1, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			in := filepath.Join(dir, "in.obj")
			if err := os.WriteFile(in, []byte(tc.obj), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr := clitest1.RunCapture(t, append([]string{"uv", in, "-pack", "-o", filepath.Join(dir, "out.glb"), "-json"}, tc.args...)...)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr, stdout)
			}
			var doc cliuv.UvResult
			clitest1.DecodeOne(t, stdout, &doc)
			if doc.Charts != tc.charts {
				t.Errorf("packed %d charts, want %d", doc.Charts, tc.charts)
			}
			warned := false
			for _, d := range doc.Diagnostics {
				if d.Code == diag.CodeUVOverlap {
					warned = true
					if d.Severity != diag.Warning || !strings.HasPrefix(d.Message, "2 triangles") {
						t.Errorf("diagnostic %+v, want a warning of 2 triangles", d)
					}
				}
			}
			if warned != tc.warns {
				t.Errorf("uv-overlap reported %t, want %t: %+v", warned, tc.warns, doc.Diagnostics)
			}
			for id, st := range doc.Objects {
				if overlaps := st.OverlapRatio > 0.5; overlaps != tc.overlaps {
					t.Errorf("%s overlaps over %.0f%% of its UVs, want overlap %t", id, st.OverlapRatio*100, tc.overlaps)
				}
			}
		})
	}
}
