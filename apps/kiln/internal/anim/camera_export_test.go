package anim

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// dollyZoom is a camera track that dollies from 8 m out to 3 m while its lens zooms from 35 mm to 85 mm, looking at a point that rises, followed by a second track that cuts to a shot at 1 s.
const dollyZoom = "  - id: dolly\n    kind: camera\n    clips:\n      - {start: 0s, duration: 2s, action: move, easing: easeInOut, fromPos: [0, 1.5, 8], toPos: [1, 1.2, 3], fromLookAt: [0, 0.5, 0], toLookAt: [0, 0.8, 0], fromFocalLength: 35, focalLength: 85}\n" +
	"  - id: cut\n    kind: camera\n    clips:\n      - {start: 1s, duration: 1s, action: shot, pos: [3, 2, 3], target: crank, fov: 30}\n"

// TestSampleCamerasMatchCutscene samples the dolly-zoom camera and checks every key against the pose and field of view NSGo Game's player gives that camera, the lens against the field of view, and the focus against the look-at point; the second track is sampled on its own, holding its first pose before it starts.
func TestSampleCamerasMatchCutscene(t *testing.T) {
	_, c, ds := loadCutscene(t, header+dollyZoom, nil, Options{FPS: 10})
	if c == nil {
		t.Fatalf("load: %v", ds)
	}
	cams, dropped, err := c.SampleCameras(10, CameraOptions{Clip: "test"})
	if err != nil || len(dropped) != 0 {
		t.Fatalf("SampleCameras: %v, dropped %v", err, dropped)
	}
	if len(cams) != 2 || cams[0].Name != "dolly" || cams[1].Name != "cut" {
		t.Fatalf("cameras %+v, want dolly and cut", cams)
	}
	dolly := cams[0]
	if len(dolly.Keys) != 21 || len(dolly.Times) != 21 || dolly.Clip != "test" {
		t.Fatalf("dolly: %d keys at %d times for clip %q, want 21 for test", len(dolly.Keys), len(dolly.Times), dolly.Clip)
	}
	// The default 36 mm sensor across the 16:9 frame.
	if !near(dolly.FilmWidth, 36, 1e-9) || !near(dolly.FilmHeight, 36/(16.0/9), 1e-5) {
		t.Errorf("gate %v x %v mm, want 36 x 20.25", dolly.FilmWidth, dolly.FilmHeight)
	}
	// The first track holds the view until the second starts, so the player's camera is the dolly's before 1 s.
	for i, k := range dolly.Keys {
		at := time.Duration(math.Round(float64(dolly.Times[i]) * float64(time.Second)))
		if at >= time.Second {
			break
		}
		c.Pose(at)
		want, ok := c.Camera(at)
		if !ok {
			t.Fatalf("no cutscene camera at %v", at)
		}
		if !nearVec(k.Pos, want.Pos, 1e-4) || !nearRot(k.Rot, want.Rot, 1e-4) {
			t.Errorf("key %d: pose %v %v, cutscene %v %v", i, k.Pos, k.Rot, want.Pos, want.Rot)
		}
		if !near(k.FOVY, float64(want.Projection.FOVY), 1e-6) {
			t.Errorf("key %d: fov %v, cutscene %v", i, k.FOVY, want.Projection.FOVY)
		}
		if fov := 2 * math.Atan(dolly.FilmHeight/(2*k.FocalLength)); !near(fov, k.FOVY, 1e-6) {
			t.Errorf("key %d: %v mm on the gate gives %v rad, want %v", i, k.FocalLength, fov, k.FOVY)
		}
		u := float64(dolly.Times[i]) / 2
		e := cutscene.EaseInOut.At(u)
		look := math3d.Vec3{Y: float32(0.5 + 0.3*e)}
		if d := float64(look.Sub(k.Pos).Dot(want.Forward())); !near(k.FocusDistance, d, 1e-4) {
			t.Errorf("key %d: focus %v, want the look-at depth %v", i, k.FocusDistance, d)
		}
	}
	c.Reset()
	if first, last := dolly.Keys[0].FocalLength, dolly.Keys[len(dolly.Keys)-1].FocalLength; !near(first, 35, 1e-3) || !near(last, 85, 1e-3) {
		t.Errorf("focal length %v to %v mm, want 35 to 85", first, last)
	}

	cut := cams[1]
	for i, k := range cut.Keys {
		if !nearVec(k.Pos, math3d.Vec3{X: 3, Y: 2, Z: 3}, 1e-6) || !near(k.FOVY, 30*math.Pi/180, 1e-6) {
			t.Fatalf("cut key %d: %v fov %v, want the shot at (3, 2, 3) with 30 degrees throughout", i, k.Pos, k.FOVY)
		}
	}
	if !cut.Focus || cut.Keys[0].FocusDistance <= 0 {
		t.Errorf("cut: focus %v %v, want the depth of its target", cut.Focus, cut.Keys[0].FocusDistance)
	}

	// A focus target overrides the look-at point; the sidecar's f-stop is kept.
	cams2, _, err := c.SampleCameras(10, CameraOptions{FocusTarget: "pedal_r", Lens: map[string]Lens{"dolly": {FStop: 2.8}}})
	if err != nil {
		t.Fatal(err)
	}
	if cams2[0].FStop != 2.8 || cams2[1].FStop != 0 {
		t.Errorf("f-stops %v and %v, want 2.8 from the sidecar and none", cams2[0].FStop, cams2[1].FStop)
	}
	if near(cams2[0].Keys[0].FocusDistance, dolly.Keys[0].FocusDistance, 1e-3) {
		t.Errorf("focus %v with -focus-target pedal_r is still the look-at depth", cams2[0].Keys[0].FocusDistance)
	}
	if _, _, err := c.SampleCameras(10, CameraOptions{FocusTarget: "nope"}); err == nil {
		t.Error("a focus target naming no object was accepted")
	}

	// Sampling twice gives the same keys.
	again, _, _ := c.SampleCameras(10, CameraOptions{Clip: "test"})
	for i := range again {
		for k := range again[i].Keys {
			if again[i].Keys[k] != cams[i].Keys[k] {
				t.Fatalf("camera %d key %d differs between samplings", i, k)
			}
		}
	}
}

// TestSampleCamerasUSDRoundTrip writes the dolly-zoom cameras into a .usda and reads every time sample back: the camera's translate and orient give the cutscene's world matrix, focalLength (tenths of a metre) and the apertures give its field of view, and focusDistance its focus.
func TestSampleCamerasUSDRoundTrip(t *testing.T) {
	sc, c, ds := loadCutscene(t, header+dollyZoom, nil, Options{FPS: 10})
	if c == nil {
		t.Fatalf("load: %v", ds)
	}
	a, err := c.SampleGLTFAnimation(10)
	if err != nil {
		t.Fatal(err)
	}
	a.Name = "test"
	cams, _, err := c.SampleCameras(10, CameraOptions{Clip: "test", Lens: map[string]Lens{"dolly": {FStop: 4}}})
	if err != nil {
		t.Fatal(err)
	}
	data, _, _, err := scene.EncodeUSDA(sc.Built, scene.SolidOptions{Name: "test", Animation: &a, FPS: 10, Cameras: cams})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	block := usdPrim(t, text, `def Camera "dolly"`)
	for _, want := range []string{`token projection = "perspective"`, "float fStop = 4", "float horizontalAperture = 0.36", "float2 clippingRange = ("} {
		if !strings.Contains(block, want) {
			t.Errorf("camera prim has no %q:\n%s", want, block)
		}
	}
	hAp := usdScalar(t, block, "horizontalAperture")
	vAp := usdScalar(t, block, "verticalAperture")
	focal := usdSamples(t, block, "float focalLength")
	focus := usdSamples(t, block, "float focusDistance")
	pos := usdSamples(t, block, "float3 xformOp:translate")
	rot := usdSamples(t, block, "quatf xformOp:orient")
	if len(focal) != 21 || len(pos) != 21 || len(rot) != 21 || len(focus) != 21 {
		t.Fatalf("samples: %d focal, %d focus, %d translate, %d orient, want 21 each", len(focal), len(focus), len(pos), len(rot))
	}
	for i := range 10 { // the dolly holds the view before the cut at 1 s
		at := time.Duration(i) * time.Second / 10
		c.Pose(at)
		want, _ := c.Camera(at)
		q := math3d.Quat{W: float32(rot[i][0]), X: float32(rot[i][1]), Y: float32(rot[i][2]), Z: float32(rot[i][3])}
		got := math3d.TRS(math3d.Vec3{X: float32(pos[i][0]), Y: float32(pos[i][1]), Z: float32(pos[i][2])}, q, math3d.Vec3{X: 1, Y: 1, Z: 1})
		if exp := math3d.TRS(want.Pos, want.Rot, math3d.Vec3{X: 1, Y: 1, Z: 1}); !got.ApproxEqual(exp, 1e-4) {
			t.Errorf("sample %d: world matrix %v, cutscene %v", i, got, exp)
		}
		// focalLength and the apertures share the tenth-of-a-unit, so their ratio gives the field of view.
		if fov := 2 * math.Atan(vAp/(2*focal[i][0])); !near(fov, float64(want.Projection.FOVY), 1e-5) {
			t.Errorf("sample %d: lens gives %v rad, cutscene %v", i, fov, want.Projection.FOVY)
		}
		if !near(hAp/vAp, float64(want.Projection.Aspect), 1e-5) {
			t.Errorf("aperture ratio %v, frame %v", hAp/vAp, want.Projection.Aspect)
		}
		if !near(focus[i][0], cams[0].Keys[i].FocusDistance, 1e-5) {
			t.Errorf("sample %d: focus %v, want %v", i, focus[i][0], cams[0].Keys[i].FocusDistance)
		}
	}
	c.Reset()
	if !near(focal[0][0], 0.35, 1e-6) || !near(focal[20][0], 0.85, 1e-6) {
		t.Errorf("focalLength %v to %v, want 0.35 to 0.85 tenths of a metre (35 to 85 mm)", focal[0][0], focal[20][0])
	}
	again, _, _, _ := scene.EncodeUSDA(sc.Built, scene.SolidOptions{Name: "test", Animation: &a, FPS: 10, Cameras: cams})
	if string(again) != text {
		t.Error("the .usda differs between two encodes")
	}
}

func TestLensSidecar(t *testing.T) {
	dir := t.TempDir()
	cut := filepath.Join(dir, "shot.cutscene.yaml")
	if got := LensPath(cut); got != filepath.Join(dir, "shot.lens.yaml") {
		t.Fatalf("LensPath %q", got)
	}
	if l, err := ReadLens(cut); err != nil || l != nil {
		t.Fatalf("no sidecar: %v %v", l, err)
	}
	data, err := EncodeLens("main_camera", Lens{FocusTarget: "hero", FStop: 2.8})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LensPath(cut), data, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := ReadLens(cut)
	if err != nil || l["main_camera"] != (Lens{FocusTarget: "hero", FStop: 2.8}) {
		t.Fatalf("read back %v %v from\n%s", l, err, data)
	}
	if err := os.WriteFile(LensPath(cut), []byte("version: 1\ncameras:\n  cam: {fstop: -1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLens(cut); err == nil {
		t.Error("a negative f-stop was accepted")
	}
}

func nearVec(a, b math3d.Vec3, eps float64) bool {
	return near(float64(a.X), float64(b.X), eps) && near(float64(a.Y), float64(b.Y), eps) && near(float64(a.Z), float64(b.Z), eps)
}

// nearRot compares rotations, either sign of a quaternion naming the same one.
func nearRot(a, b math3d.Quat, eps float64) bool {
	return math.Abs(math.Abs(float64(a.Norm().Dot(b.Norm())))-1) <= eps
}

// usdPrim is the text of the prim that opens with head, to its closing brace.
func usdPrim(t *testing.T, text, head string) string {
	t.Helper()
	i := strings.Index(text, head)
	if i < 0 {
		t.Fatalf("no %s in\n%s", head, text)
	}
	block := text[i:]
	depth := 0
	for j, r := range block {
		switch r {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return block[:j+1]
			}
		}
	}
	t.Fatalf("%s is not closed", head)
	return ""
}

var usdNumber = regexp.MustCompile(`-?[0-9][0-9.e+-]*`)

func usdScalar(t *testing.T, block, name string) float64 {
	t.Helper()
	m := regexp.MustCompile(`float ` + name + ` = (\S+)`).FindStringSubmatch(block)
	if m == nil {
		t.Fatalf("no %s in\n%s", name, block)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// usdSamples parses decl's time samples into the numbers of each value, in time order.
func usdSamples(t *testing.T, block, decl string) [][]float64 {
	t.Helper()
	i := strings.Index(block, decl+".timeSamples = {")
	if i < 0 {
		t.Fatalf("no %s samples in\n%s", decl, block)
	}
	body := block[i+len(decl)+len(".timeSamples = {"):]
	body = body[:strings.Index(body, "}")]
	var out [][]float64
	for line := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
		_, value, ok := strings.Cut(line, ":")
		if !ok {
			t.Fatalf("sample line %q", line)
		}
		var nums []float64
		for _, s := range usdNumber.FindAllString(value, -1) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.Fatal(err)
			}
			nums = append(nums, v)
		}
		out = append(out, nums)
	}
	return out
}
