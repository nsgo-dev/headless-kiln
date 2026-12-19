package clitest3

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeUSDScene writes a scene with one box and a cutscene that raises it over a second, and returns their paths.
func WriteUSDScene(t *testing.T) (scenePath, cutPath string) {
	t.Helper()
	dir := t.TempDir()
	scenePath = filepath.Join(dir, "lift.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Lift
layers:
  - name: main
    objects:
      - id: box
        "y": 1
        csg: {shape: box, size: [0.5, 0.5, 0.5]}
`)
	clitest2.WriteFile(t, filepath.Join(dir, "rise.animation.yaml"), `type: animation
version: 1
length: 1
tracks:
  - property: "y"
    keys: [{time: 0, value: 1}, {time: 1, value: 2}]
`)
	cutPath = filepath.Join(dir, "lift.cutscene.yaml")
	clitest2.WriteFile(t, cutPath, `version: 2
kind: timeline
scene: lift.scene.yaml
length: 1s
tracks:
  - id: rise
    kind: animation
    target: box
    clips:
      - {start: 0s, duration: 1s, animation: rise.animation.yaml}
`)
	return scenePath, cutPath
}
