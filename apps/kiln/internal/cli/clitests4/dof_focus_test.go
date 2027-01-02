package clitests4

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

const (
	dofFocusScene = "testdata/dof.scene.yaml"
	dofOrbit      = "30,20,4"
)

// dofRender renders the dof scene at 64x36 on the CPU with args added and returns the PNG's bytes and the -json document's diagnostics.
func dofRender(t *testing.T, args ...string) ([]byte, []diag.Diagnostic) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.png")
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"render", dofFocusScene, "-device", "cpu", "-size", "64x36", "-json", "-o", out}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("render %v: exit %d\n%s", args, code, stderr)
	}
	var doc struct {
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
	}
	clitest1.DecodeOne(t, stdout, &doc)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data, doc.Diagnostics
}

// crateBlur returns the mean per-channel difference between img and sharp over the red crate's pixels in sharp, shrunk by a pixel so the blurred background bleeding over its silhouette does not count, and over the other pixels on an edge in sharp, such as the ground's against the sky, where blur shows.
func crateBlur(t *testing.T, img, sharp *image.RGBA) (crate, rest float64) {
	t.Helper()
	red := func(x, y int) bool {
		if !image.Pt(x, y).In(sharp.Rect) {
			return false
		}
		c := sharp.RGBAAt(x, y)
		return c.R > 100 && int(c.R) > 3*int(c.G) && int(c.R) > 3*int(c.B)
	}
	luma := func(x, y int) float64 {
		c := sharp.RGBAAt(min(max(x, sharp.Rect.Min.X), sharp.Rect.Max.X-1), min(max(y, sharp.Rect.Min.Y), sharp.Rect.Max.Y-1))
		return (float64(c.R) + float64(c.G) + float64(c.B)) / 3
	}
	edge := func(x, y int) bool {
		gx, gy := luma(x+1, y)-luma(x-1, y), luma(x, y+1)-luma(x, y-1)
		return gx*gx+gy*gy > 15*15
	}
	var cs, rs float64
	var cn, rn int
	for y := sharp.Rect.Min.Y; y < sharp.Rect.Max.Y; y++ {
		for x := sharp.Rect.Min.X; x < sharp.Rect.Max.X; x++ {
			a, b := img.RGBAAt(x, y), sharp.RGBAAt(x, y)
			d := (absxDiff(a.R, b.R) + absxDiff(a.G, b.G) + absxDiff(a.B, b.B)) / 3
			switch {
			case red(x, y) && red(x-1, y) && red(x+1, y) && red(x, y-1) && red(x, y+1):
				cs, cn = cs+d, cn+1
			case !red(x, y) && !red(x-2, y) && !red(x+2, y) && !red(x, y-2) && !red(x, y+2) && edge(x, y):
				rs, rn = rs+d, rn+1
			}
		}
	}
	if cn < 4 || rn < 4 {
		t.Fatalf("the crate covers %d interior pixels and edges %d others", cn, rn)
	}
	return cs / float64(cn), rs / float64(rn)
}

func absxDiff(a, b uint8) float64 {
	if a > b {
		return float64(a - b)
	}
	return float64(b - a)
}

func decodePNGBytes(t *testing.T, data []byte) *image.RGBA {
	t.Helper()
	path := filepath.Join(t.TempDir(), "d.png")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return clitest1.ReadPNG(t, path)
}

// TestDOFFocusFreeCamera renders an orbit camera, which used to lose the scene camera's dof without a word, focused on the crate with -dof-focus: the crate stays sharp while the ground and sky blur, the render repeats byte for byte on the CPU and matches its golden.
func TestDOFFocusFreeCamera(t *testing.T) {
	sharpPNG, _ := dofRender(t, "-orbit", dofOrbit)
	sharp := decodePNGBytes(t, sharpPNG)
	args := []string{"-orbit", dofOrbit, "-dof-focus", "crate_box", "-dof-range", "0.5", "-dof-blur", "3"}
	got, diags := dofRender(t, args...)
	if again, _ := dofRender(t, args...); !bytes.Equal(got, again) {
		t.Fatal("two -device cpu renders with -dof-focus differ")
	}
	if n := clitest2.CodesOf(diags)[diag.CodeDOFDropped]; n != 0 {
		t.Fatalf("-dof-focus still reports %s: %+v", diag.CodeDOFDropped, diags)
	}
	img := decodePNGBytes(t, got)
	crate, rest := crateBlur(t, img, sharp)
	if crate > 4 || rest < 2*crate+1 {
		t.Fatalf("crate differs from the sharp render by %.2f and the rest by %.2f: want the crate sharp and the rest blurred", crate, rest)
	}
	golden := filepath.Join("testdata", "golden", "dof-focus.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, img); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, img, clitest1.PixelTolerance)
}

// TestDOFFocusTracksObject renders frames whose crate swings around the spinner, focused on it with a narrow range: each frame keeps the crate sharp, which a fixed focus distance cannot do for both ends of the swing.
func TestDOFFocusTracksObject(t *testing.T) {
	frames := func(args ...string) []*image.RGBA {
		dir := t.TempDir()
		base := []string{"frames", dofFocusScene, "-anim", clitest1.SpinAnim, "-only", "1,3", "-device", "cpu", "-size", "64x36", "-orbit", dofOrbit, "-o", dir}
		if code, _, stderr := clitest1.RunCapture(t, append(base, args...)...); code != clicore.ExitOK {
			t.Fatalf("frames %v: exit %d\n%s", args, code, stderr)
		}
		return []*image.RGBA{clitest1.ReadPNG(t, filepath.Join(dir, mediaexr.FrameName(1))), clitest1.ReadPNG(t, filepath.Join(dir, mediaexr.FrameName(3)))}
	}
	sharp := frames()
	tracked := frames("-dof-focus", "crate_box", "-dof-range", "0.5", "-dof-blur", "3")
	worst := 0.0
	for i := range tracked {
		crate, rest := crateBlur(t, tracked[i], sharp[i])
		if crate > 4 || rest < 2*crate+1 {
			t.Fatalf("frame %d: crate differs from the sharp frame by %.2f and the rest by %.2f", 2*i+1, crate, rest)
		}
		worst = max(worst, crate)
	}
	// A fixed focus misses the crate on at least one of the two frames.
	for _, focus := range []string{"3.6", "4", "4.4"} {
		fixed := frames("-dof-focus", focus, "-dof-range", "0.5", "-dof-blur", "3")
		missed := 0.0
		for i := range fixed {
			crate, _ := crateBlur(t, fixed[i], sharp[i])
			missed = max(missed, crate)
		}
		t.Logf("fixed %s: worst crate %.2f, tracked %.2f", focus, missed, worst)
		if missed <= worst+2 {
			t.Errorf("a fixed focus at %s m keeps the crate as sharp (%.2f) as tracking it (%.2f): the frames do not test tracking", focus, missed, worst)
		}
	}
}

// TestDOFDroppedWarning checks that a free camera reports the scene camera's dof it renders without, once for a sequence, and stays quiet through the scene camera or with -dof flags; a -dof flag through the scene camera that repeats its dof renders the same bytes.
func TestDOFDroppedWarning(t *testing.T) {
	plain, diags := dofRender(t)
	if n := clitest2.CodesOf(diags)[diag.CodeDOFDropped]; n != 0 {
		t.Fatalf("the scene camera reports %s", diag.CodeDOFDropped)
	}
	if same, _ := dofRender(t, "-dof-focus", "3", "-dof-blur", "8"); !bytes.Equal(plain, same) {
		t.Fatal("-dof-focus 3 -dof-blur 8 through the scene camera that sets them renders different bytes")
	}
	for _, free := range [][]string{{"-orbit", dofOrbit}, {"-cam-pos", "2,1.5,3"}, {"-view", "front"}} {
		_, diags := dofRender(t, free...)
		var found *diag.Diagnostic
		for i := range diags {
			if diags[i].Code == diag.CodeDOFDropped {
				found = &diags[i]
			}
		}
		if found == nil || found.Severity != diag.Warning || found.Object != "cam" || found.Line == 0 {
			t.Fatalf("%v: want a %s warning on cam's dof, got %+v", free, diag.CodeDOFDropped, diags)
		}
		if _, diags := dofRender(t, append(free, "-dof-blur", "4")...); clitest2.CodesOf(diags)[diag.CodeDOFDropped] != 0 {
			t.Fatalf("%v -dof-blur 4 still reports %s", free, diag.CodeDOFDropped)
		}
	}

	dir := t.TempDir()
	code, stdout, stderr := clitest1.RunCapture(t, "frames", dofFocusScene, "-anim", clitest1.SpinAnim, "-device", "cpu", "-size", clitest1.TinySize, "-orbit", dofOrbit, "-json", "-o", dir)
	if code != clicore.ExitOK {
		t.Fatalf("frames: exit %d\n%s", code, stderr)
	}
	var doc struct {
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
	}
	clitest1.DecodeOne(t, stdout, &doc)
	var got []string
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeDOFDropped {
			got = append(got, fmt.Sprint(d.Frames))
		}
	}
	if len(got) != 1 || got[0] != "[[1 3]]" {
		t.Fatalf("frames -orbit reports %s for frames %v, want once for [[1 3]]", diag.CodeDOFDropped, got)
	}

	for _, bad := range [][]string{{"-dof-focus", "nope"}, {"-dof-focus", "-1"}, {"-dof-range", "0"}, {"-dof-blur", "-2"}, {"-dof-blur", "4", "-fast"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"render", dofFocusScene, "-size", clitest1.TinySize, "-o", filepath.Join(t.TempDir(), "x.png")}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("render %v: exit %d, want %d", bad, code, clicore.ExitUsage)
		}
	}
}

// TestDOFStereo renders the scene camera, which sets dof, in side-by-side stereo: both eyes stand off the camera, where its dof used to go missing, so they render as if the same dof were given with -dof flags, blurred against a near-sharp pair, and match the golden.
func TestDOFStereo(t *testing.T) {
	stereo := []string{"-stereo", "sbs", "-size", "32x36"}
	got, diags := dofRender(t, stereo...)
	if n := clitest2.CodesOf(diags)[diag.CodeDOFDropped]; n != 0 {
		t.Fatalf("stereo through the scene camera reports %s: %+v", diag.CodeDOFDropped, diags)
	}
	if flagged, _ := dofRender(t, append(stereo, "-dof-focus", "3", "-dof-blur", "8")...); !bytes.Equal(got, flagged) {
		t.Fatal("stereo through the scene camera renders differently from the same dof given with -dof-focus 3 -dof-blur 8")
	}
	img := decodePNGBytes(t, got)
	if img.Rect.Dx() != 64 || img.Rect.Dy() != 36 {
		t.Fatalf("stereo sbs at 32x36 is %v, want 64x36", img.Rect)
	}
	sharpPNG, _ := dofRender(t, append(stereo, "-dof-range", "1000")...)
	sharp := decodePNGBytes(t, sharpPNG)
	for _, eye := range []image.Rectangle{image.Rect(0, 0, 32, 36), image.Rect(32, 0, 64, 36)} {
		if d := eyeDiff(img, sharp, eye); d < 1 {
			t.Errorf("eye %v differs from the near-sharp pair by %.2f: its dof is missing", eye, d)
		}
	}
	golden := filepath.Join("testdata", "golden", "dof-stereo.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, img); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, img, clitest1.PixelTolerance)
}

// eyeDiff is the mean per-channel difference between a and b over r.
func eyeDiff(a, b *image.RGBA, r image.Rectangle) float64 {
	var sum float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			sum += (absxDiff(p.R, q.R) + absxDiff(p.G, q.G) + absxDiff(p.B, q.B)) / 3
		}
	}
	return sum / float64(r.Dx()*r.Dy())
}

// TestDOFTurntable gives the turntable's orbit camera -dof flags with render's meaning: focused on the crate, every frame keeps it sharp while the ground and sky blur, repeats byte for byte on the CPU and matches the golden; an unknown focus object is a usage error.
func TestDOFTurntable(t *testing.T) {
	turntable := func(args ...string) []*image.RGBA {
		dir := t.TempDir()
		base := []string{"turntable", dofFocusScene, "-fit", "box", "-frames", "2", "-sheet=false", "-device", "cpu", "-size", "64x36", "-o", dir}
		if code, _, stderr := clitest1.RunCapture(t, append(base, args...)...); code != clicore.ExitOK {
			t.Fatalf("turntable %v: exit %d\n%s", args, code, stderr)
		}
		return []*image.RGBA{clitest1.ReadPNG(t, filepath.Join(dir, mediaexr.FrameName(1))), clitest1.ReadPNG(t, filepath.Join(dir, mediaexr.FrameName(2)))}
	}
	sharp := turntable()
	args := []string{"-dof-focus", "crate_box", "-dof-range", "0.5", "-dof-blur", "3"}
	got := turntable(args...)
	again := turntable(args...)
	for i := range got {
		if !bytes.Equal(got[i].Pix, again[i].Pix) {
			t.Fatalf("frame %d: two -device cpu turntables with -dof-focus differ", i+1)
		}
		crate, rest := crateBlur(t, got[i], sharp[i])
		if crate > 4 || rest < 2*crate+1 {
			t.Fatalf("frame %d: crate differs from the sharp frame by %.2f and the rest by %.2f: want the crate sharp and the rest blurred", i+1, crate, rest)
		}
	}
	golden := filepath.Join("testdata", "golden", "dof-turntable.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, got[0]); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, got[0], clitest1.PixelTolerance)

	for _, bad := range [][]string{{"-dof-focus", "nope"}, {"-dof-range", "0"}, {"-dof-blur", "-2"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"turntable", dofFocusScene, "-frames", "2", "-size", clitest1.TinySize, "-o", t.TempDir()}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("turntable %v: exit %d, want %d", bad, code, clicore.ExitUsage)
		}
	}
}

// TestSamplesToSpare checks that a denoised picture of many samples is told what fewer would do, and that one without the denoiser, which needs them, is not.
func TestSamplesToSpare(t *testing.T) {
	for _, c := range []struct {
		args string
		want int
	}{
		{"-spp 256 -denoise", 1},
		{"-spp 255 -denoise", 0},
		{"-spp 256", 0},
		{"-spp 256 -denoise -denoise-filter atrous", 0},
	} {
		_, diags := dofRender(t, append(strings.Fields(c.args), "-renderer", "pathtrace", "-size", "16x9", "-bounces", "1")...)
		if n := clitest2.CodesOf(diags)[diag.CodeSamplesToSpare]; n != c.want {
			t.Errorf("%s reports %s %d times, want %d: %+v", c.args, diag.CodeSamplesToSpare, n, c.want, diags)
		}
	}
}
