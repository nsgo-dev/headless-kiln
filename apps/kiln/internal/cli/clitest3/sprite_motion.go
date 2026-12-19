package clitest3

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
)

const SlideScene = `version: 4
name: Slide
layers:
  - name: main
    objects:
      - id: sun
        rotX: -0.6
        rotY: 0.4
        light: {kind: directional}
      - id: crate
        "y": 0.3
        csg: {shape: box, size: [0.6, 0.6, 0.6]}
`

// bakeSlide bakes the front of the slide at 4 fps into 48x32 cells at 20 pixels a metre.
func BakeSlide(t *testing.T, scene, cut, out string, extra ...string) clidraw.SpriteResult {
	t.Helper()
	args := append([]string{"sprite", scene, "-anim", cut, "-fps", "4", "-dirs", "1", "-elevation", "0", "-size", "48x32", "-ppm", "20", "-device", "cpu", "-json", "-o", out}, extra...)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc clidraw.SpriteResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc
}
