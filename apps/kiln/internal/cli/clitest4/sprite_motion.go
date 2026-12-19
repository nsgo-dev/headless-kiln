package clitest4

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// writeSlide writes a box that a one-second cutscene slides along x through keys, linearly, and returns the scene and the cutscene.
func WriteSlide(t *testing.T, keys string) (scene, cut string) {
	t.Helper()
	dir := t.TempDir()
	scene = clitest1.WriteTestFile(t, filepath.Join(dir, "slide.scene.yaml"), clitest3.SlideScene)
	clitest1.WriteTestFile(t, filepath.Join(dir, "slide.animation.yaml"), "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: \"x\"\n    keys: "+keys+"\n")
	cut = clitest1.WriteTestFile(t, filepath.Join(dir, "slide.cutscene.yaml"), `version: 2
kind: timeline
scene: slide.scene.yaml
length: 1s
tracks:
  - id: slide
    kind: animation
    target: crate
    clips:
      - {start: 0s, duration: 1s, animation: slide.animation.yaml}
`)
	return scene, cut
}
