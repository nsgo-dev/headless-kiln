package clitest3

import (
	"os"
	"path/filepath"
	"testing"
)

func WriteTestOBJ(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

const InternalTestTerrainOBJ = `
# Flat walkable floor (y=0, x in [-5,5], z in [-5,5]) plus a vertical cliff at x=5
v -5 0 -5
v -5 0  5
v  5 0  5
v  5 0 -5
f 1 2 3
f 1 3 4

v 5 0 -5
v 5 0  5
v 5 6  5
v 5 6 -5
f 5 7 6
f 5 8 7
`

const InternalTestPropOBJ = `
v -0.2 0 -0.2
v  0.2 0 -0.2
v  0.2 0  0.2
v -0.2 0  0.2
v  0.0 1  0.0
f 1 2 5
f 2 3 5
f 3 4 5
f 4 1 5
f 1 4 3
f 1 3 2
`
