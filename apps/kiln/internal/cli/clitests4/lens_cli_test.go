package clitests4

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// unitCubeScene is a 1 m box centred on the origin, lit, with no camera of its own.
func unitCubeScene(t *testing.T, dir string) string {
	t.Helper()
	return clitest1.WriteTestFile(t, filepath.Join(dir, "cube.scene.yaml"), `version: 4
name: Cube
environment:
  ambientIntensity: 0.6
layers:
  - name: main
    objects:
      - {id: sun, "y": 4, rotX: -0.9, rotY: 0.4, light: {kind: directional, color: '#ffffff', intensity: 1}}
      - {id: cube, mesh: box}
`)
}

// renderAlpha renders scene transparent at w x h and returns its alpha as coverage in [0, 1], row-major.
func renderAlpha(t *testing.T, scene, out string, w, h int, args ...string) []float64 {
	t.Helper()
	full := append([]string{"render", "-device", "cpu", "-size", fmt.Sprintf("%dx%d", w, h), "-ss", "2", "-msaa", "4", "-transparent", "-o", out}, args...)
	if code, _, stderr := clitest1.RunCapture(t, append(full, scene)...); code != clicore.ExitOK {
		t.Fatalf("render %v: exit %d: %s", args, code, stderr)
	}
	img := clitest1.ReadPNG(t, out)
	a := make([]float64, w*h)
	for y := range h {
		for x := range w {
			a[y*w+x] = float64(img.Pix[img.PixOffset(x, y)+3]) / 255
		}
	}
	return a
}

// rowCoverage and colCoverage sum the coverage of a row or column, the subject's width or height there in pixels.
func rowCoverage(a []float64, w, y int) float64 {
	s := 0.0
	for x := range w {
		s += a[y*w+x]
	}
	return s
}

func colCoverage(a []float64, w, h, x int) float64 {
	s := 0.0
	for y := range h {
		s += a[y*w+x]
	}
	return s
}

func TestRenderOrthoScaleAndPresets(t *testing.T) {
	dir := t.TempDir()
	scene := unitCubeScene(t, dir)
	const w, h = 64, 48
	// -ortho-scale 4 across the 64 px side: 16 px per metre.
	const ppm = 16.0

	front := renderAlpha(t, scene, filepath.Join(dir, "front.png"), w, h, "-view", "front", "-ortho-scale", "4")
	if got := rowCoverage(front, w, h/2); math.Abs(got-ppm) > 0.3 {
		t.Errorf("-view front -ortho-scale 4: the 1 m cube is %.3f px wide, want %v", got, ppm)
	}
	if got := colCoverage(front, w, h, w/2); math.Abs(got-ppm) > 0.3 {
		t.Errorf("-view front -ortho-scale 4: the 1 m cube is %.3f px tall, want %v", got, ppm)
	}
	// A perspective camera looking the same way becomes the same orthographic camera.
	orbit := renderAlpha(t, scene, filepath.Join(dir, "orbit.png"), w, h, "-orbit", "0,0", "-ortho-scale", "4")
	if got := rowCoverage(orbit, w, h/2); math.Abs(got-ppm) > 0.3 {
		t.Errorf("-orbit 0,0 -ortho-scale 4: the 1 m cube is %.3f px wide, want %v", got, ppm)
	}

	for _, tc := range []struct {
		view string
		elev float64
		// slope is how far the top face's far edges fall per pixel from the top vertex: 30 degrees for isometric, 1:2 for dimetric.
		slope float64
	}{{scenecore4.ViewIsometric, 35.26438968275465, math.Tan(math.Pi / 6)}, {scenecore4.ViewDimetric, 30, 0.5}} {
		a := renderAlpha(t, scene, filepath.Join(dir, tc.view+".png"), w, h, "-view", tc.view, "-ortho-scale", "4")
		e := tc.elev * math.Pi / 180
		// Seen from 45 degrees around, the cube is a face diagonal wide whatever the elevation.
		if got, want := rowCoverage(a, w, h/2), math.Sqrt2*ppm; math.Abs(got-want) > 0.4 {
			t.Errorf("-view %s: the cube is %.3f px wide, want %.3f", tc.view, got, want)
		}
		// Its height is a vertical edge foreshortened by cos(elevation) plus the top face's diagonal by sin(elevation); the column beside the top and bottom vertices misses half a pixel of the slope of the edges meeting at each.
		want := (math.Cos(e)+math.Sqrt2*math.Sin(e))*ppm - tc.slope
		if got := colCoverage(a, w, h, w/2); math.Abs(got-want) > 0.4 {
			t.Errorf("-view %s: the cube is %.3f px tall at the centre column, want %.3f", tc.view, got, want)
		}
	}
}

func TestRenderLensShift(t *testing.T) {
	dir := t.TempDir()
	scene := unitCubeScene(t, dir)
	const w, h = 64, 36
	base := renderAlpha(t, scene, filepath.Join(dir, "base.png"), w, h, "-orbit", "30,20")
	// 0.0625 of the 64 px side is 4 px: a positive x shift moves the frame right, so the subject moves 4 px left; a positive y shift moves it 4 px down.
	for _, tc := range []struct {
		shift  string
		dx, dy int
	}{{"0.0625,0", -4, 0}, {"0,0.0625", 0, 4}, {"-0.0625,-0.0625", 4, -4}} {
		got := renderAlpha(t, scene, filepath.Join(dir, "shift.png"), w, h, "-orbit", "30,20", "-shift", tc.shift)
		var worst float64
		var total float64
		for y := range h {
			for x := range w {
				sx, sy := x-tc.dx, y-tc.dy
				if sx < 0 || sy < 0 || sx >= w || sy >= h {
					continue
				}
				d := math.Abs(got[y*w+x] - base[sy*w+sx])
				worst = max(worst, d)
				total += got[y*w+x]
			}
		}
		// The image only moves: every pixel matches the unshifted one dx, dy away, so the perspective is unchanged.
		if worst > 2.0/255 || total == 0 {
			t.Errorf("-shift %s: the image differs from the unshifted one moved (%d, %d) px by up to %.4f", tc.shift, tc.dx, tc.dy, worst)
		}
	}
}

func TestRenderSensorFit(t *testing.T) {
	dir := t.TempDir()
	scene := unitCubeScene(t, dir)
	const w, h = 64, 36
	run := func(name string, args ...string) []byte {
		out := filepath.Join(dir, name+".png")
		renderAlpha(t, scene, out, w, h, append([]string{"-orbit", "0,0,6"}, args...)...)
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// -focal-length alone measures against the 24 mm frame height, which a 36x24 sensor fitted vertically matches.
	plain := run("plain", "-focal-length", "50")
	if vert := run("vertical", "-focal-length", "50", "-sensor", "36x24", "-sensor-fit", "vertical"); !bytes.Equal(plain, vert) {
		t.Error("-sensor 36x24 -sensor-fit vertical differs from -focal-length alone")
	}
	// Fitting the 36 mm width to the 64 px side narrows the view, so the cube grows by 24/(36/aspect).
	a := renderAlpha(t, scene, filepath.Join(dir, "p.png"), w, h, "-orbit", "0,0,6", "-focal-length", "50")
	b := renderAlpha(t, scene, filepath.Join(dir, "hz.png"), w, h, "-orbit", "0,0,6", "-focal-length", "50", "-sensor", "36x24", "-sensor-fit", "horizontal")
	ratio := rowCoverage(b, w, h/2) / rowCoverage(a, w, h/2)
	if want := 24 / (36.0 / (float64(w) / float64(h))); math.Abs(ratio-want) > 0.03 {
		t.Errorf("-sensor-fit horizontal grew the cube by %.4f, want %.4f", ratio, want)
	}
	// auto, the default with -sensor, fits the width to the longer side, so it matches horizontal on a wide frame.
	if hz, auto := run("hz2", "-focal-length", "50", "-sensor", "36x24", "-sensor-fit", "horizontal"), run("auto", "-focal-length", "50", "-sensor", "36x24"); !bytes.Equal(hz, auto) {
		t.Error("-sensor without -sensor-fit on a wide frame differs from -sensor-fit horizontal")
	}
}

func TestOrthoHeightForScaleMapsWorldToPixels(t *testing.T) {
	for _, tc := range []struct {
		w, h  int
		scale float32
	}{{64, 36, 4}, {36, 64, 4}, {100, 100, 2.5}} {
		aspect := float32(tc.w) / float32(tc.h)
		cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 10}, climesh.OrthoHeightForScale(tc.scale, aspect), aspect, 0.1, 100)
		cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
		a, _, _ := cam.WorldToScreen(math3d.Vec3{}, float32(tc.w), float32(tc.h))
		b, _, _ := cam.WorldToScreen(math3d.Vec3{X: 1}, float32(tc.w), float32(tc.h))
		c, _, _ := cam.WorldToScreen(math3d.Vec3{Y: 1}, float32(tc.w), float32(tc.h))
		want := float64(max(tc.w, tc.h)) / float64(tc.scale)
		if math.Abs(float64(b.X-a.X)-want) > 1e-3 || math.Abs(float64(a.Y-c.Y)-want) > 1e-3 {
			t.Errorf("%dx%d at scale %v: 1 m is %v x %v px, want %v", tc.w, tc.h, tc.scale, b.X-a.X, a.Y-c.Y, want)
		}
	}
}

func TestRenderLensUsage(t *testing.T) {
	dir := t.TempDir()
	scene := unitCubeScene(t, dir)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-view", "front", "-sensor", "36x24"}, "need -focal-length"},
		{[]string{"-view", "front", "-sensor-fit", "vertical"}, "need -focal-length"},
		{[]string{"-view", "front", "-focal-length", "50", "-sensor", "36"}, "-sensor expects"},
		{[]string{"-view", "front", "-focal-length", "50", "-sensor-fit", "diagonal"}, "-sensor-fit must be"},
		{[]string{"-view", "front", "-shift", "11,0"}, "-shift expects"},
		{[]string{"-view", "front", "-shift", "0.1"}, "-shift expects"},
		{[]string{"-view", "front", "-ortho-scale", "0"}, "-ortho-scale must be from"},
		{[]string{"-view", "front", "-ortho-scale", "1e39"}, "-ortho-scale must be from"},
		{[]string{"-view", "front", "-ortho-scale", "1e-50"}, "-ortho-scale must be from"},
		{[]string{"-view", "front", "-focal-length", "50", "-sensor", "1e39x24"}, "-sensor expects"},
		{[]string{"-view", "front", "-focal-length", "50", "-sensor", "36x1e-50"}, "-sensor expects"},
		{[]string{"-size", "64x32", "-panorama", "equirect", "-shift", "0.2,0"}, "-shift cannot be used with -panorama"},
		{[]string{"-size", "64x32", "-panorama", "equirect", "-focal-length", "50", "-sensor", "36x24"}, "cannot be used with -panorama"},
		{[]string{"-view", "trimetric"}, "isometric or dimetric"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(append([]string{"render", "-device", "cpu", "-size", "32x18", "-o", filepath.Join(dir, "x.png")}, tc.args...), scene)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q; want usage error containing %q", tc.args, code, stderr, tc.want)
		}
	}
}

func TestSpriteProjectionPreset(t *testing.T) {
	dir := t.TempDir()
	scene := unitCubeScene(t, dir)
	sprite := func(name string, args ...string) []byte {
		out := filepath.Join(dir, name+".png")
		full := append([]string{"sprite", "-device", "cpu", "-size", "32x32", "-dirs", "1", "-start-angle", "45", "-o", out}, args...)
		if code, _, stderr := clitest1.RunCapture(t, append(full, scene)...); code != clicore.ExitOK {
			t.Fatalf("sprite %v: exit %d: %s", args, code, stderr)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if !bytes.Equal(sprite("iso", "-projection", "isometric"), sprite("iso-elev", "-elevation", "35.26438968275465")) {
		t.Error("sprite -projection isometric differs from -elevation 35.264")
	}
	if !bytes.Equal(sprite("di", "-projection", "dimetric"), sprite("di-elev", "-elevation", "30")) {
		t.Error("sprite -projection dimetric differs from -elevation 30")
	}
	if bytes.Equal(sprite("iso2", "-projection", "isometric"), sprite("di2", "-projection", "dimetric")) {
		t.Error("sprite -projection isometric and dimetric render the same")
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-projection", "isometric", "-elevation", "20"}, "give one or the other"},
		{[]string{"-projection", "trimetric"}, "must be isometric or dimetric"},
		{[]string{"-projection", "dimetric", "-ortho=false"}, "-ortho=false"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(append([]string{"sprite", "-size", "16x16", "-o", filepath.Join(dir, "x.png")}, tc.args...), scene)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("sprite %v: exit %d, stderr %q; want usage error containing %q", tc.args, code, stderr, tc.want)
		}
	}
}
