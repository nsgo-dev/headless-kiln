package animrootmotion

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

func TestDriverEulerAndSwingTwist(t *testing.T) {
	for _, order := range DriverRotationModes[1:7] {
		for _, e := range [][3]float64{{0.3, -1.1, 2.4}, {-2.9, 0.2, 0.7}, {0.4, math.Pi / 2, -0.8}, {1, -math.Pi / 2, 0.5}} {
			q := EulerToQuat(e, order)
			back := EulerToQuat(QuatToEuler(q, order), order)
			if math.Abs(math.Abs(q.Dot(back))-1) > 1e-9 {
				t.Errorf("%s %v: round trip gives %v, want %v", order, e, back, q)
			}
		}
	}
	q := QuatMul64(AxisQuat(0, 0.3), AxisQuat(1, 0.7))
	if tw := rotationChannel(q, "swing_twist_y", 1); math.Abs(tw-0.7) > 1e-9 {
		t.Errorf("twist = %v, want 0.7", tw)
	}
	if sw := rotationChannel(q, "swing_twist_y", 0); math.Abs(sw-0.3) > 1e-9 {
		t.Errorf("swing x = %v, want 0.3", sw)
	}
}

// driverFmodGolden is testdata/driver_fmod_golden.json, written by driver_fmod_golden.py from Blender.
type driverFmodGolden struct {
	SwingTwist []struct {
		Quat [4]float64 // w, x, y, z
		Mode string
		Want [3]float64
	}
	FmodWeight []struct {
		Influence, Start, End *float64
		BlendIn, BlendOut     float64
		Frames                [][2]float64
	}
}

func loadDriverFmodGolden(t *testing.T) driverFmodGolden {
	t.Helper()
	data, err := os.ReadFile("testdata/driver_fmod_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g driverFmodGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestSwingTwistMatchesBlender(t *testing.T) {
	worst := 0.0
	for _, c := range loadDriverFmodGolden(t).SwingTwist {
		q := animcore.Quat64{W: c.Quat[0], X: c.Quat[1], Y: c.Quat[2], Z: c.Quat[3]}
		for axis := range 3 {
			got := rotationChannel(q, c.Mode, axis)
			worst = max(worst, math.Abs(got-c.Want[axis]))
			if math.Abs(got-c.Want[axis]) > 1e-5 {
				t.Errorf("%s of %v, axis %d: %g, Blender gives %g", c.Mode, c.Quat, axis, got, c.Want[axis])
			}
		}
	}
	t.Logf("max error %.3g rad", worst)
}
