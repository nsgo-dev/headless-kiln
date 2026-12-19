package clitest4

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeBlockSTL writes a 20 x 20 x 10 mm block standing on Z = 0 as an ASCII STL, leaving out the faces in skip (0 bottom, 1 top, then the four sides).
func WriteBlockSTL(t *testing.T, path string, skip ...int) {
	t.Helper()
	corner := func(i int) [3]float64 {
		return [3]float64{20 * float64(i&1), 20 * float64(i>>1&1), 10 * float64(i>>2&1)}
	}
	faces := [6][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}}
	var b strings.Builder
	b.WriteString("solid block\n")
	for fi, f := range faces {
		if clitest2.ContainsInt(skip, fi) {
			continue
		}
		for _, tri := range [][3]int{{f[0], f[1], f[2]}, {f[0], f[2], f[3]}} {
			b.WriteString(" facet normal 0 0 0\n  outer loop\n")
			for _, c := range tri {
				p := corner(c)
				fmt.Fprintf(&b, "   vertex %g %g %g\n", p[0], p[1], p[2])
			}
			b.WriteString("  endloop\n endfacet\n")
		}
	}
	b.WriteString("endsolid block\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
