package clitest3

import (
	"os"
	"testing"
)

// variantSculpt is a small sculpt whose shape follows its params and seed.
const VariantSculpt = `version: 1
resolution: 20
seed: 1
params:
  size: 0.2
  squash: rand(0.5, 1)
primitives:
  - {name: body, shape: ellipsoid, pos: [0, size * squash, 0], radii: [size, size * squash, size]}
  - {name: bump, shape: sphere, pos: ['rand(-0.05, 0.05)', size * squash * 1.8, 0], radius: size / 3}
`

func ReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
