package clitest1

import (
	"os"
	"testing"
)

// disc is a filled circle in world units, for drawing analytic references.
type Disc struct {
	X, Y, R float64 `json:"-" yaml:"-" xml:"-"`
}

func WriteTestFile(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
