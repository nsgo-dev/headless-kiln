package clitest2

import (
	"fmt"
	"os"
	"testing"
)

func WriteOpenQuadOBJ(t *testing.T, path string, y float64) {
	t.Helper()
	obj := fmt.Sprintf(`v 0 %g 0
v 0 %g 1
v 1 %g 1
v 1 %g 0
f 1 2 3
f 1 3 4
`, y, y, y, y)
	if err := os.WriteFile(path, []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}
}

func WriteSharedCubeOBJ(t *testing.T, path string) {
	t.Helper()
	obj := `v -0.5 -0.5 -0.5
v 0.5 -0.5 -0.5
v 0.5 0.5 -0.5
v -0.5 0.5 -0.5
v -0.5 -0.5 0.5
v 0.5 -0.5 0.5
v 0.5 0.5 0.5
v -0.5 0.5 0.5
f 1 3 2
f 1 4 3
f 5 6 7
f 5 7 8
f 1 2 6
f 1 6 5
f 4 8 7
f 4 7 3
f 1 5 8
f 1 8 4
f 2 3 7
f 2 7 6
`
	if err := os.WriteFile(path, []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}
}
