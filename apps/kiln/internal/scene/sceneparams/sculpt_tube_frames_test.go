package sceneparams

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const tubeFramesSrc = `version: 1
resolution: 48
smoothness: 0.02
frames:
  - {name: body, pos: [0, 0.3, 0]}
  - {name: head, parent: body, pos: [0, 0.3, 0.2], scale: 0.5}
poses:
  look:
    head: {pos: [0.1, 0.25, 0.25]}
primitives:
  - {shape: ellipsoid, frame: body, pos: [0, 0, 0], radii: [0.15, 0.12, 0.2]}
  - {shape: sphere, frame: head, pos: [0, 0, 0], radius: 0.16}
  - shape: tube
    frame: body
    points:
      - {pos: [0, 0.05, 0.1], radius: 0.06}
      - {pos: [0, 0.18, 0.12], radius: 0.05}
      - {pos: [0, -0.1, -0.05], radius: 0.08, frame: head}
`

// TestSculptTubePointFrames checks that a tube point naming a frame is placed by that frame, its radius scaled by it, while the other points follow the tube's frame: the same field and mesh as the tube written out in sculpt space.
func TestSculptTubePointFrames(t *testing.T) {
	got := compileSnapSrc(t, tubeFramesSrc, 0)
	want := strings.Replace(tubeFramesSrc, `  - shape: tube
    frame: body
    points:
      - {pos: [0, 0.05, 0.1], radius: 0.06}
      - {pos: [0, 0.18, 0.12], radius: 0.05}
      - {pos: [0, -0.1, -0.05], radius: 0.08, frame: head}
`, `  - shape: tube
    points:
      - {pos: [0, 0.35, 0.1], radius: 0.06}
      - {pos: [0, 0.48, 0.12], radius: 0.05}
      - {pos: [0, 0.55, 0.175], radius: 0.04}
`, 1)
	compareSculpts(t, got, compileSnapSrc(t, want, 0))
}

// TestSculptTubePointFramePose checks that posing the frame a point names moves that end of the tube and bends it, while the end in the body's frame stays put.
func TestSculptTubePointFramePose(t *testing.T) {
	doc, ds := ParseSculpt("t.sculpt.yaml", []byte(tubeFramesSrc))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	doc.Pose = "look"
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	tube := f.Prims[2].Tube
	first, last := tube.Segs[0].A, tube.Segs[len(tube.Segs)-1].B
	if want := [3]float64{0, 0.35, 0.1}; scenesculpt.Dist3(first, want) > 1e-12 {
		t.Errorf("the body end moved to %v, want %v", first, want)
	}
	if want := [3]float64{0.1, 0.5, 0.225}; scenesculpt.Dist3(last, want) > 1e-12 {
		t.Errorf("the head end is at %v, want %v where the posed head frame puts it", last, want)
	}
}

// TestSculptTubePointFrameErrors checks the errors of point frames, each on its line.
func TestSculptTubePointFrameErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src, lineHas, msgHas string
	}{
		{"unknown frame", strings.Replace(tubeFramesSrc, "frame: head}", "frame: hed}", 1), "frame: hed}", `unknown frame "hed"`},
		{"rot", strings.Replace(tubeFramesSrc, "    frame: body\n    points:", "    frame: body\n    rot: [0, 0.2, 0]\n    points:", 1), "frame: head}", "cannot turn all its points by rot"},
		{"repeat", strings.Replace(tubeFramesSrc, "    frame: body\n    points:", "    frame: body\n    repeat: {count: 2, offset: [0.1, 0, 0]}\n    points:", 1), "frame: head}", "cannot repeat"},
		{"placed together", strings.Replace(tubeFramesSrc, "{pos: [0, 0.18, 0.12], radius: 0.05}", "{pos: [0, 0.25, 0.175], radius: 0.05}", 1), "radius: 0.08, frame: head}", "is placed within"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line, msg, _ := snapErr(t, tc.src)
			if want := paintLineOf(t, tc.src, tc.lineHas); line != want {
				t.Errorf("line %d, want %d (%s)", line, want, msg)
			}
			if !strings.Contains(msg, tc.msgHas) {
				t.Errorf("message %q lacks %q", msg, tc.msgHas)
			}
		})
	}
}
