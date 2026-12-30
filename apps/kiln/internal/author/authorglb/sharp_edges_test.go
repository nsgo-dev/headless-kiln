package authorglb

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestSharpEdgesHint checks that a CAD file of bare edges gets the hint, and one that finishes them, says it wants none or has few does not.
func TestSharpEdgesHint(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      int
	}{
		{"bare", "parts: [{name: crate, primitive: box, size: [1, 1, 1]}]", 1},
		{"finished", "edges: true\nparts: [{name: crate, primitive: box, size: [1, 1, 1]}]", 0},
		{"asked for", "edges: false\nparts: [{name: crate, primitive: box, size: [1, 1, 1]}]", 0},
		{"own bevels", "parts: [{name: crate, primitive: box, size: [1, 1, 1], ops: [{op: bevel, edges: all, width: 0.02, segments: 2}]}]", 0},
		{"wedge", "parts: [{name: wedge, primitive: extrude2d, profile: [[0, 0], [1, 0], [0, 1]], height: 1}]", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.cad.yaml")
			if err := os.WriteFile(path, []byte("version: 1\n"+tc.src+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := Check(t.Context(), path, CheckOptions{})
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, d := range res.Diagnostics {
				switch {
				case d.Code == diag.CodeEdgesSharp && d.Severity == diag.Info:
					n++
				case d.Severity == diag.Error:
					t.Error(d)
				}
			}
			if n != tc.want {
				t.Errorf("%d hints, want %d: %v", n, tc.want, res.Diagnostics)
			}
		})
	}
}
