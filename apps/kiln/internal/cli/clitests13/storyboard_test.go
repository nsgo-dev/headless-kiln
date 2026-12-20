package clitests13

import (
	"image"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoryboard"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

const pelicanStoryScene = "../../examples/pelican/pelican.scene.yaml"

// pelicanShots copies the pelican example into a temporary directory, since a cutscene names its scene by a relative path that cannot cross volumes, and writes beside it the pelican cutscene with three camera tracks added: a wide shot, a close-up from 0.8 s and a side view from 1.4 s. It returns the scene and the cutscene.
func pelicanShots(t *testing.T) (scene, anim string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pelican")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "examples", "pelican"))); err != nil {
		t.Fatalf("copy the pelican example: %v", err)
	}
	base, err := os.ReadFile(filepath.Join(dir, "pelican.cutscene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cams := `  - id: wide
    kind: camera
    clips:
      - {start: 0s, duration: 800ms, action: shot, pos: [1.2, 0.95, 2.6], lookAt: [0, 0.6, 0], fov: 33}
  - id: close
    kind: camera
    clips:
      - {start: 800ms, duration: 600ms, action: shot, label: closeup, pos: [0.7, 1.15, 1.2], lookAt: [0.15, 1.0, 0], fov: 30}
  - id: side
    kind: camera
    clips:
      - {start: 1400ms, duration: 600ms, action: shot, pos: [0, 0.8, 3.2], lookAt: [0, 0.6, 0], fov: 35}
`
	anim = filepath.Join(dir, "shots.cutscene.yaml")
	if err := os.WriteFile(anim, append(base, cams...), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "pelican.scene.yaml"), anim
}

func runStoryboard(t *testing.T, args ...string) clidraw.StoryboardResult {
	t.Helper()
	args = append([]string{"storyboard"}, append(args, "-device", "cpu", "-json")...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.StoryboardResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc, stderr)
	}
	return doc
}

type storyShot struct {
	start, end, frame int
	camera            string
}

func storyShots(doc clidraw.StoryboardResult) []storyShot {
	out := make([]storyShot, len(doc.Shots))
	for i, s := range doc.Shots {
		out[i] = storyShot{s.Start, s.End, s.Frame, s.Camera}
	}
	return out
}

// TestStoryboardCuts boards the pelican at its three camera cuts and holds the shot list, the sheet's layout, the first panel to a golden and the animatic's holds.
func TestStoryboardCuts(t *testing.T) {
	scene, anim := pelicanShots(t)
	dir := t.TempDir()
	sheetPath, gifPath := filepath.Join(dir, "board.png"), filepath.Join(dir, "anim", "board.gif")
	doc := runStoryboard(t, scene, "-anim", anim, "-size", "64x36", "-o", sheetPath, "-animatic", gifPath)
	if doc.Split != mediastoryboard.SplitCuts || doc.Frames != 24 || doc.FPS != 12 || doc.Device != "cpu" {
		t.Fatalf("split %q, %d frames at %d fps on %q", doc.Split, doc.Frames, doc.FPS, doc.Device)
	}
	want := []storyShot{{1, 10, 5, "wide"}, {11, 17, 14, "closeup"}, {18, 24, 21, "side"}}
	if got := storyShots(doc); !slices.Equal(got, want) {
		t.Fatalf("shots %+v, want %+v", got, want)
	}
	if s := doc.Shots[1]; s.Track != "close" || s.StartSeconds != 0.833333 || s.EndSeconds != 1.416667 {
		t.Errorf("shot 2: %+v", s)
	}
	sheet := clitest2.DecodePNGFile(t, sheetPath)
	// Three 64x36 panels in a row, each framed by 1 px and captioned below in two 15 px lines, inside a 12 px margin.
	if want := image.Rect(0, 0, 2*12+3*66+2*12, 2*12+38+4+36); sheet.Bounds() != want {
		t.Fatalf("sheet %v, want %v", sheet.Bounds(), want)
	}
	panel := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for y := range 36 {
		for x := range 64 {
			panel.Set(x, y, sheet.At(13+x, 13+y))
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "storyboard-wide.png"), panel, clitest1.PixelTolerance)

	f, err := os.Open(gifPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	// 10, 7 and 7 frames at 12 fps, rounded on the running total: 83, 142 and 200 hundredths.
	if !slices.Equal(g.Delay, []int{83, 59, 58}) || g.Config.Width != 64 || g.Config.Height != 36 {
		t.Errorf("animatic %dx%d holds %v", g.Config.Width, g.Config.Height, g.Delay)
	}
}

// TestStoryboardSingleCamera splits the pelican cutscene, which keeps the scene's camera throughout, into beats and every N frames: four beats of six frames and a panel every six frames are the same storyboard, to the pixel.
func TestStoryboardSingleCamera(t *testing.T) {
	anim := "../../examples/pelican/pelican.cutscene.yaml"
	dir := t.TempDir()
	beats := runStoryboard(t, pelicanStoryScene, "-anim", anim, "-size", "32x18", "-beats", "4", "-cols", "2", "-o", filepath.Join(dir, "beats.png"))
	every := runStoryboard(t, pelicanStoryScene, "-anim", anim, "-size", "32x18", "-every", "6", "-cols", "2", "-o", filepath.Join(dir, "every.png"))
	want := []storyShot{{1, 6, 3, "cam"}, {7, 12, 9, "cam"}, {13, 18, 15, "cam"}, {19, 24, 21, "cam"}}
	for _, doc := range []clidraw.StoryboardResult{beats, every} {
		if got := storyShots(doc); !slices.Equal(got, want) {
			t.Errorf("%s: shots %+v, want %+v", doc.Split, got, want)
		}
	}
	if beats.Split != mediastoryboard.SplitBeats || every.Split != mediastoryboard.SplitEvery {
		t.Errorf("splits %q and %q", beats.Split, every.Split)
	}
	if beats.PixelSHA256 == "" || beats.PixelSHA256 != every.PixelSHA256 {
		t.Errorf("the same panels gave sheets %q and %q", beats.PixelSHA256, every.PixelSHA256)
	}
	if b := clitest2.DecodePNGFile(t, filepath.Join(dir, "beats.png")).Bounds(); b.Dx() != 2*12+2*34+12 || b.Dy() != 2*12+2*(20+4+36)+12 {
		t.Errorf("2x2 sheet is %v", b)
	}
}

func TestStoryboardUsage(t *testing.T) {
	anim := "../../examples/pelican/pelican.cutscene.yaml"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{pelicanStoryScene}, "needs -anim"},
		{[]string{pelicanStoryScene, "-anim", anim, "-cols", "0"}, "-cols"},
		{[]string{pelicanStoryScene, "-anim", anim, "-every", "-1"}, "-every"},
		{[]string{pelicanStoryScene, "-anim", anim, "-beats", "0"}, "-beats"},
		{[]string{pelicanStoryScene, "-anim", anim, "-every", "4", "-beats", "3"}, "mutually exclusive"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"storyboard"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
}
