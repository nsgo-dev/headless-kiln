package clitests7

import (
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// moodPostScene is a small lit set: a ground plane filling the frame's edges and two coloured boxes in the middle, so a vignette shows at the edges and a grade in the boxes' colours.
const moodPostScene = `version: 4
name: Mood post
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.4
        posZ: 3.4
        rotX: -0.38
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 5
        rotX: -0.9
        rotY: 0.6
        light:
          kind: directional
      - id: ground
        scaleX: 8
        scaleZ: 8
        mesh: plane
        material: ground.material.yaml
      - id: red
        x: -0.45
        "y": 0.35
        material: red.material.yaml
        csg:
          shape: box
          size: [0.7, 0.7, 0.7]
      - id: teal
        x: 0.5
        "y": 0.3
        rotY: 0.5
        material: teal.material.yaml
        csg:
          shape: box
          size: [0.6, 0.6, 0.6]
`

func writeMoodPostScene(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"set.scene.yaml":       moodPostScene,
		"ground.material.yaml": "type: material\nversion: 1\nname: Ground\nbaseColor: '#a09a8c'\nroughness: 0.9\n",
		"red.material.yaml":    "type: material\nversion: 1\nname: Red\nbaseColor: '#c0392b'\nroughness: 0.5\n",
		"teal.material.yaml":   "type: material\nversion: 1\nname: Teal\nbaseColor: '#1fa39a'\nroughness: 0.5\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// moodPostRender applies preset at post level post (none for today's mood) and renders the result on the CPU at size.
func moodPostRender(t *testing.T, dir, preset, post, size string) *image.RGBA {
	t.Helper()
	scene := filepath.Join(dir, preset+"-"+post+".scene.yaml")
	if code, _, stderr := clitest1.RunCapture(t, "mood", filepath.Join(dir, "set.scene.yaml"), "-preset", preset, "-post", post, "-o", scene); code != clicore.ExitOK {
		t.Fatalf("mood %s -post %s exit %d: %s", preset, post, code, stderr)
	}
	out := filepath.Join(dir, preset+"-"+post+"-"+size+".png")
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-device", "cpu", "-size", size, "-o", out); code != clicore.ExitOK {
		t.Fatalf("render %s exit %d: %s", scene, code, stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	rgba := image.NewRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}
	return rgba
}

// moodPostStats returns the mean Rec. 709 luma of the frame's outer band (the outer 12% on every side) over that of its central third, and the frame's saturation as its total chroma (largest minus smallest channel) over its total value (largest channel), which unlike a mean of per-pixel HSV saturation does not blow up in near-black corners.
func moodPostStats(img *image.RGBA) (edgeOverCenter, saturation float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var edge, center, chroma, value float64
	var ne, nc int
	for y := range h {
		for x := range w {
			o := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			r, g, bl := float64(img.Pix[o])/255, float64(img.Pix[o+1])/255, float64(img.Pix[o+2])/255
			luma := 0.2126*r + 0.7152*g + 0.0722*bl
			hi, lo := math.Max(r, math.Max(g, bl)), math.Min(r, math.Min(g, bl))
			chroma += hi - lo
			value += hi
			fx, fy := float64(x)/float64(w-1), float64(y)/float64(h-1)
			switch {
			case fx < 0.12 || fx > 0.88 || fy < 0.12 || fy > 0.88:
				edge += luma
				ne++
			case fx > 1.0/3 && fx < 2.0/3 && fy > 1.0/3 && fy < 2.0/3:
				center += luma
				nc++
			}
		}
	}
	return (edge / float64(ne)) / math.Max(center/float64(nc), 1e-6), chroma / math.Max(value, 1e-6)
}

func TestMoodPostRendersDarkerEdgesAndDrainedColour(t *testing.T) {
	dir := writeMoodPostScene(t)
	for _, tc := range []struct {
		preset     string
		desaturate bool
	}{
		{"horror", true},
		{"sunset", false},
		{"dungeon", false},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			before := moodPostRender(t, dir, tc.preset, "none", "128x72")
			after := moodPostRender(t, dir, tc.preset, "preset", "128x72")
			edgeBefore, satBefore := moodPostStats(before)
			edgeAfter, satAfter := moodPostStats(after)
			t.Logf("%s: edge/center luma %.3f -> %.3f, saturation %.3f -> %.3f", tc.preset, edgeBefore, edgeAfter, satBefore, satAfter)
			if edgeAfter > edgeBefore*0.95 {
				t.Errorf("vignette did not darken the edges: edge/center luma %.3f -> %.3f", edgeBefore, edgeAfter)
			}
			if tc.desaturate && satAfter > satBefore*0.9 {
				t.Errorf("profile did not drain the colour: saturation %.3f -> %.3f", satBefore, satAfter)
			}
		})
	}

	// The colour grade, vignette and glow render the same on every CPU run.
	again := moodPostRender(t, dir, "sunset", "preset", "64x36")
	first := moodPostRender(t, dir, "sunset", "preset", "64x36")
	if !slices.Equal(again.Pix, first.Pix) {
		t.Error("-device cpu render of a post profile is not deterministic")
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "mood", "sunset-post.png"), first, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}

func TestMoodPostJSONReportsWrittenFields(t *testing.T) {
	dir := writeMoodPostScene(t)
	out := filepath.Join(dir, "set-cyberpunk.scene.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "mood", filepath.Join(dir, "set.scene.yaml"), "-preset", "cyberpunk", "-post", "strong", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mood -post strong exit %d: %s", code, stderr)
	}
	var res clicore.MoodApplyResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	if res.Report.Post != "strong" || res.Report.LUT != "set-cyberpunk.grade.cube" {
		t.Fatalf("report = %+v", res.Report)
	}
	for _, want := range []string{"environment.adjustments.lut", "environment.glow.intensity", "environment.screenEffects.vignette", "environment.lens.chromaticAberration", "environment.lens.grain"} {
		if !slices.Contains(res.Report.PostFields, want) {
			t.Errorf("postFields %v missing %s", res.Report.PostFields, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "set-cyberpunk.grade.cube")); err != nil {
		t.Errorf("LUT not written beside the scene: %v", err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", out); code != clicore.ExitOK {
		t.Errorf("check of the post profile scene exit %d: %s%s", code, stdout, stderr)
	}

	code, stdout, _ = clitest1.RunCapture(t, "mood", filepath.Join(dir, "set.scene.yaml"), "-preset", "cyberpunk", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mood exit %d", code)
	}
	var plain map[string]any
	if err := json.Unmarshal([]byte(stdout), &plain); err != nil {
		t.Fatal(err)
	}
	report := plain["report"].(map[string]any)
	for _, k := range []string{"post", "postFields", "lut"} {
		if _, ok := report[k]; ok {
			t.Errorf("default -post none reports %q: %v", k, report)
		}
	}

	for _, args := range [][]string{
		{"mood", filepath.Join(dir, "set.scene.yaml"), "-preset", "horror", "-post", "loud"},
		{"mood", filepath.Join(dir, "set.scene.yaml"), "-preset", "sunset", "-post", "preset", "-o", "-"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v exit %d, want usage", args, code)
		}
	}
}
