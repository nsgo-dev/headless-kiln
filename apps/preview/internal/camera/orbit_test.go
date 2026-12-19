package camera

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func dot3(a, b [3]float32) float64 {
	return float64(a[0])*float64(b[0]) + float64(a[1])*float64(b[1]) + float64(a[2])*float64(b[2])
}

func len3(a [3]float32) float64 {
	return math.Sqrt(dot3(a, a))
}

func TestBasisOrthonormal(t *testing.T) {
	angles := [][2]float32{
		{0, 0},
		{DefaultYaw, DefaultPitch},
		{1.5, -0.8},
		{-2.3, MaxPitch},
		{0.7, -MaxPitch},
		{0, float32(math.Pi / 2)},
		{0, -float32(math.Pi / 2)},
	}
	for _, a := range angles {
		cam := Default()
		cam.Yaw, cam.Pitch = a[0], a[1]
		r, u, f := cam.Basis()

		if !almostEqual(len3(r), 1, 1e-5) || !almostEqual(len3(u), 1, 1e-5) || !almostEqual(len3(f), 1, 1e-5) {
			t.Fatalf("non-unit basis at yaw=%v pitch=%v: r=%v u=%v f=%v", a[0], a[1], r, u, f)
		}
		if math.Abs(dot3(r, u)) > 1e-5 || math.Abs(dot3(r, f)) > 1e-5 || math.Abs(dot3(u, f)) > 1e-5 {
			t.Fatalf("non-orthogonal basis at yaw=%v pitch=%v: r·u=%v r·f=%v u·f=%v", a[0], a[1], dot3(r, u), dot3(r, f), dot3(u, f))
		}
	}
}

func TestEyeDistanceAndDirection(t *testing.T) {
	cam := OrbitCamera{
		Target:   [3]float32{1, 2, 3},
		Yaw:      0,
		Pitch:    0,
		Distance: 5,
		FOV:      DefaultFOV,
		Near:     0.01,
		Far:      100,
	}
	eye := cam.Eye()
	if !almostEqual(float64(eye[0]), 1, 1e-5) || !almostEqual(float64(eye[1]), 2, 1e-5) || !almostEqual(float64(eye[2]), 8, 1e-5) {
		t.Fatalf("Eye() = %v, want [1 2 8]", eye)
	}
	_, _, fwd := cam.Basis()
	if !almostEqual(float64(fwd[0]), 0, 1e-5) || !almostEqual(float64(fwd[1]), 0, 1e-5) || !almostEqual(float64(fwd[2]), -1, 1e-5) {
		t.Fatalf("forward = %v, want [0 0 -1]", fwd)
	}
}

func TestOrbitClampsPitch(t *testing.T) {
	cam := Default()
	cam.Orbit(0.5, 10)
	if cam.Pitch != MaxPitch {
		t.Fatalf("pitch = %v, want MaxPitch (%v)", cam.Pitch, MaxPitch)
	}
	cam.Orbit(-0.5, -20)
	if cam.Pitch != -MaxPitch {
		t.Fatalf("pitch = %v, want -MaxPitch (%v)", cam.Pitch, -MaxPitch)
	}

	yawBefore := cam.Yaw
	cam.Orbit(float32(math.NaN()), float32(math.Inf(1)))
	if cam.Yaw != yawBefore || math.IsNaN(float64(cam.Pitch)) {
		t.Fatalf("NaN/Inf orbit corrupted camera: %+v", cam)
	}
}

func TestPanMovesTargetInImagePlane(t *testing.T) {
	cam := OrbitCamera{
		Target:   [3]float32{0, 0, 0},
		Yaw:      0,
		Pitch:    0,
		Distance: 10,
		FOV:      DefaultFOV,
	}
	cam.Pan(2, -1)
	if !almostEqual(float64(cam.Target[0]), 2, 1e-5) || !almostEqual(float64(cam.Target[1]), -1, 1e-5) || !almostEqual(float64(cam.Target[2]), 0, 1e-5) {
		t.Fatalf("Target after Pan(2,-1) = %v, want [2 -1 0]", cam.Target)
	}

	cam2 := OrbitCamera{
		Target:   [3]float32{0, 0, 0},
		Yaw:      0,
		Pitch:    0,
		Distance: 10,
		FOV:      DefaultFOV,
	}
	// Dragging right by half the viewport height should shift target left by half OrthoHeight.
	cam2.PanPixels(300, 0, 600)
	wantX := -float64(cam2.OrthoHeight()) * 0.5
	if !almostEqual(float64(cam2.Target[0]), wantX, 1e-4) {
		t.Fatalf("Target.X after PanPixels = %v, want %v", cam2.Target[0], wantX)
	}
}

func TestZoomClampingAndWheel(t *testing.T) {
	cam := Default()
	cam.Distance = 10

	cam.ZoomBy(2)
	if !almostEqual(float64(cam.Distance), 5, 1e-5) {
		t.Fatalf("Distance after ZoomBy(2) = %v, want 5", cam.Distance)
	}
	cam.ZoomBy(1e9)
	if cam.Distance != MinDistance {
		t.Fatalf("Distance = %v, want MinDistance (%v)", cam.Distance, MinDistance)
	}
	cam.ZoomBy(1e-9)
	if cam.Distance != MaxDistance {
		t.Fatalf("Distance = %v, want MaxDistance (%v)", cam.Distance, MaxDistance)
	}

	// Invalid factors should be ignored.
	before := cam.Distance
	cam.ZoomBy(0)
	cam.ZoomBy(-2)
	cam.ZoomBy(float32(math.NaN()))
	if cam.Distance != before {
		t.Fatalf("invalid ZoomBy mutated Distance from %v to %v", before, cam.Distance)
	}

	// Negative wheel delta zooms in (smaller distance), positive zooms out.
	cam.Distance = 10
	cam.ZoomWheel(-100)
	if !(cam.Distance < 10) {
		t.Fatalf("ZoomWheel(-100) should zoom in, got Distance=%v", cam.Distance)
	}
	zoomedIn := cam.Distance
	cam.ZoomWheel(100)
	if !almostEqual(float64(cam.Distance), 10, 1e-4) || !(cam.Distance > zoomedIn) {
		t.Fatalf("ZoomWheel(+100) should restore Distance≈10, got %v", cam.Distance)
	}
}

func TestFrameBounds(t *testing.T) {
	bounds := math3d.AABB{
		Min: math3d.Vec3{X: 2, Y: 0, Z: -1},
		Max: math3d.Vec3{X: 6, Y: 4, Z: 3},
	}
	cam := FrameBounds(bounds)
	wantCenter := [3]float32{4, 2, 1}
	for i := 0; i < 3; i++ {
		if !almostEqual(float64(cam.Target[i]), float64(wantCenter[i]), 1e-5) {
			t.Fatalf("Target[%d] = %v, want %v", i, cam.Target[i], wantCenter[i])
		}
	}
	radius := 0.5 * math.Sqrt(4*4+4*4+4*4)
	minVisibleDist := radius / math.Sin(float64(cam.FOV)*0.5)
	if float64(cam.Distance) < minVisibleDist {
		t.Fatalf("Distance %v is too close to fit sphere of radius %v (min %v)", cam.Distance, radius, minVisibleDist)
	}
	if !(cam.Near > 0 && cam.Near < cam.Distance && cam.Far > cam.Distance+float32(radius)) {
		t.Fatalf("invalid clip range: near=%v dist=%v far=%v", cam.Near, cam.Distance, cam.Far)
	}

	// A 2 mm part is framed as closely as a 2 m one, with its near plane in front of it.
	tiny := FrameBounds(math3d.AABB{Max: math3d.Vec3{X: 0.002, Y: 0.002, Z: 0.002}})
	tinyRadius := 0.5 * math.Sqrt(3*0.002*0.002)
	if want := tinyRadius / math.Sin(float64(tiny.FOV)*0.5) * 1.15; !almostEqual(float64(tiny.Distance), want, want*1e-4) {
		t.Fatalf("2 mm part framed at %v, want %v", tiny.Distance, want)
	}
	if _, _, near, far := tiny.effectiveParams(); !(near > 0 && near < float64(tiny.Distance)-tinyRadius && far > float64(tiny.Distance)+tinyRadius) {
		t.Fatalf("2 mm part clip range near=%v far=%v at distance %v", near, far, tiny.Distance)
	}

	// Degenerate zero-size bounds should still produce a valid finite camera.
	zeroCam := FrameBounds(math3d.AABB{})
	if zeroCam.Distance <= 0 || math.IsNaN(float64(zeroCam.Distance)) {
		t.Fatalf("FrameBounds(zero) produced invalid Distance=%v", zeroCam.Distance)
	}
}

func TestSceneCameraPerspectiveAndOrtho(t *testing.T) {
	cam := FrameBounds(math3d.AABB{
		Min: math3d.Vec3{X: -1, Y: 0, Z: -1},
		Max: math3d.Vec3{X: 1, Y: 2, Z: 1},
	})
	scPersp := cam.SceneCamera(1280, 720)
	if scPersp == nil {
		t.Fatal("SceneCamera(perspective) returned nil")
	}
	if !almostEqual(float64(scPersp.Projection.Aspect), 1280.0/720.0, 1e-5) {
		t.Fatalf("Aspect = %v, want %v", scPersp.Projection.Aspect, 1280.0/720.0)
	}

	cam.Orthographic = true
	scOrtho := cam.SceneCamera(800, 600)
	if scOrtho == nil {
		t.Fatal("SceneCamera(orthographic) returned nil")
	}
	if !almostEqual(float64(scOrtho.Projection.Aspect), 800.0/600.0, 1e-5) {
		t.Fatalf("Ortho Aspect = %v, want %v", scOrtho.Projection.Aspect, 800.0/600.0)
	}
}

func TestPresetsAndOrthographicToggle(t *testing.T) {
	home := FrameBounds(math3d.AABB{
		Min: math3d.Vec3{X: -1, Y: 0, Z: -1},
		Max: math3d.Vec3{X: 1, Y: 2, Z: 1},
	})
	cases := []struct {
		preset  Preset
		key     string
		label   string
		wantFwd [3]float32
	}{
		{PresetFront, "1", "Front", [3]float32{0, 0, -1}},
		{PresetBack, "2", "Back", [3]float32{0, 0, 1}},
		{PresetLeft, "3", "Left", [3]float32{1, 0, 0}},
		{PresetRight, "4", "Right", [3]float32{-1, 0, 0}},
		{PresetTop, "5", "Top", [3]float32{0, -1, 0}},
		{PresetThreeQuarter, "6", "3/4", [3]float32{}},
		{PresetBottom, "7", "Bottom", [3]float32{0, 1, 0}},
	}
	if len(AllPresets) != len(cases) {
		t.Fatalf("AllPresets len = %d, want %d", len(AllPresets), len(cases))
	}
	for i, tc := range cases {
		if AllPresets[i] != tc.preset {
			t.Fatalf("AllPresets[%d] = %v, want %v", i, AllPresets[i], tc.preset)
		}
		if tc.preset.Key() != tc.key || tc.preset.Label() != tc.label {
			t.Fatalf("preset %v: key=%q label=%q, want %q/%q", tc.preset, tc.preset.Key(), tc.preset.Label(), tc.key, tc.label)
		}
		cam := home
		cam.Orbit(1.2, -0.4)
		cam.Pan(3, 2)
		cam.ZoomBy(2)
		cam.Orthographic = true

		cam.ApplyPreset(tc.preset, home)
		if !cam.Orthographic {
			t.Fatalf("preset %s dropped Orthographic state", tc.label)
		}
		if cam.Target != home.Target || cam.Distance != home.Distance {
			t.Fatalf("preset %s did not restore home framing: got target=%v dist=%v, want %v %v", tc.label, cam.Target, cam.Distance, home.Target, home.Distance)
		}
		r, u, f := cam.Basis()
		if !almostEqual(len3(r), 1, 1e-5) || !almostEqual(len3(u), 1, 1e-5) || !almostEqual(len3(f), 1, 1e-5) {
			t.Fatalf("preset %s produced non-unit basis: r=%v u=%v f=%v", tc.label, r, u, f)
		}
		if tc.preset != PresetThreeQuarter {
			for axis := 0; axis < 3; axis++ {
				if !almostEqual(float64(f[axis]), float64(tc.wantFwd[axis]), 1e-4) {
					t.Fatalf("preset %s forward = %v, want %v", tc.label, f, tc.wantFwd)
				}
			}
		} else if cam.Yaw != DefaultYaw || cam.Pitch != DefaultPitch {
			t.Fatalf("3/4 preset yaw/pitch = (%v, %v), want (%v, %v)", cam.Yaw, cam.Pitch, DefaultYaw, DefaultPitch)
		}
	}

	cam := home
	if cam.Orthographic {
		t.Fatal("home camera should start perspective")
	}
	if !cam.ToggleOrthographic() || !cam.Orthographic {
		t.Fatal("first ToggleOrthographic should enable orthographic")
	}
	if cam.ToggleOrthographic() || cam.Orthographic {
		t.Fatal("second ToggleOrthographic should restore perspective")
	}
}
