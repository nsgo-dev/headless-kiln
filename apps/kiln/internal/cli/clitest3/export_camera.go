package clitest3

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeShotScene writes a scene with a camera and a box, and returns its path.
func WriteShotScene(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "shot.scene.yaml")
	clitest2.WriteFile(t, p, `version: 4
name: Shot
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.5
        posZ: 6
        camera: {fov: 45, current: true}
      - id: hero
        "y": 0.5
        csg: {shape: box, size: [1, 1, 1]}
`)
	return p
}
