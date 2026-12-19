package clitest2

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// writeBoxesOBJ writes boxes, each a min and max corner, as one .obj file.
func WriteBoxesOBJ(t *testing.T, path string, boxes [][2][3]float64) {
	t.Helper()
	var b strings.Builder
	for n, bx := range boxes {
		for c := range 8 {
			p := bx[0]
			for a := range 3 {
				if c&(1<<a) != 0 {
					p[a] = bx[1][a]
				}
			}
			fmt.Fprintf(&b, "v %g %g %g\n", p[0], p[1], p[2])
		}
		o := n * 8
		for _, f := range [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
			fmt.Fprintf(&b, "f %d %d %d %d\n", o+f[0]+1, o+f[1]+1, o+f[2]+1, o+f[3]+1)
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
