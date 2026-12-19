package sceneclothedit2

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptFrameLookAt checks that lookAt aims the frame's +X from its pos at the point, also when a pose moves the frame or aims it elsewhere.
func TestSculptFrameLookAt(t *testing.T) {
	const src = `version: 1
resolution: 32
frames:
  - name: neck
    pos: [0, 0.4, 0]
    lookAt: [0.3, 0.8, 0.2]
poses:
  low:
    neck: {pos: [0, 0.2, 0]}
  aim:
    neck: {lookAt: [0, 0.4, 1], up: [0, 1, 0]}
  turn:
    neck: {rot: [0, 1.5707963267948966, 0]}
primitives:
  - {shape: sphere, pos: [0, 0.2, 0], radius: 0.25}
  - {shape: capsule, frame: neck, a: [0, 0, 0], b: [0.2, 0, 0], radius: 0.05}
`
	for _, tc := range []struct {
		pose     string
		from, at [3]float64
	}{
		{"", [3]float64{0, 0.4, 0}, [3]float64{0.3, 0.8, 0.2}},
		{"low", [3]float64{0, 0.2, 0}, [3]float64{0.3, 0.8, 0.2}},
		{"aim", [3]float64{0, 0.4, 0}, [3]float64{0, 0.4, 1}},
		{"turn", [3]float64{0, 0.4, 0}, [3]float64{0, 0.4, -1}},
	} {
		doc, ds := sceneparams.ParseSculpt("f.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		doc.Pose = tc.pose
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		cp := &f.Prims[1]
		want := scenecore3.Sub3(tc.at, tc.from)
		want = [3]float64{tc.from[0] + 0.2*scenesculpt.Unit3(want)[0], tc.from[1] + 0.2*scenesculpt.Unit3(want)[1], tc.from[2] + 0.2*scenesculpt.Unit3(want)[2]}
		if scenesculpt.Dist3(cp.A, tc.from) > 1e-12 || scenesculpt.Dist3(cp.B, want) > 1e-12 {
			t.Errorf("pose %q: capsule from %v to %v, want %v to %v", tc.pose, cp.A, cp.B, tc.from, want)
		}
	}
}
