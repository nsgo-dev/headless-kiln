package clitests4

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestDisplaceCLI(t *testing.T) {
	dir := t.TempDir()
	gridPath := filepath.Join(dir, "plane.glb")
	spherePath := filepath.Join(dir, "sphere.glb")

	grid := clitest3.MakeShrinkwrapGrid(-1, 1, -1, 1, 0, 10, 10)
	for i := range grid.UVs {
		grid.UVs[i].X = 0.1 + 0.8*grid.UVs[i].X
	}
	clitest3.WriteTestGLB(t, gridPath, "plane", grid, nil)
	clitest3.WriteTestGLB(t, spherePath, "sphere", clitest3.MakeShrinkwrapSphere(1.0, 12, 16), nil)

	// 1. Procedural noise mode + JSON report + byte determinism.
	outA := filepath.Join(dir, "noise-a.glb")
	outB := filepath.Join(dir, "noise-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "displace", spherePath, "-noise", "ridged", "-strength", "0.12", "-scale", "2.5", "-octaves", "4", "-seed", "5", "-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("displace noise A: exit %d, stderr=%s", code, stderr)
	}
	var resA clidraw.DisplaceResult
	clitest1.DecodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "displace" || resA.Source != "ridged" || resA.Direction != "normal" {
		t.Fatalf("unexpected noise result: %+v", resA)
	}
	if resA.VerticesTotal == 0 || resA.VerticesMoved == 0 || resA.MeanAbsOffset <= 0 {
		t.Fatalf("expected moved vertices, got %+v", resA)
	}
	if resA.Bounds.Size[0] <= 0 || resA.Bounds.Size[1] <= 0 || resA.Bounds.Size[2] <= 0 {
		t.Fatalf("expected non-empty bounds, got %+v", resA.Bounds)
	}

	code, _, stderr = clitest1.RunCapture(t, "displace", spherePath, "-noise", "ridged", "-strength", "0.12", "-scale", "2.5", "-octaves", "4", "-seed", "5", "-o", outB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("displace noise B: exit %d, stderr=%s", code, stderr)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("displace GLB output not deterministic")
	}

	// 2. Heightmap PNG texture mode.
	pngPath := filepath.Join(dir, "height.png")
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if x < 8 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatalf("create height.png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode height.png: %v", err)
	}
	_ = f.Close()

	outTex := filepath.Join(dir, "tex.glb")
	code, stTex, stderr := clitest1.RunCapture(t, "displace", gridPath, "-texture", pngPath, "-midlevel", "0.5", "-strength", "0.2", "-direction", "y", "-o", outTex, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("displace texture: exit %d, stderr=%s", code, stderr)
	}
	var resTex clidraw.DisplaceResult
	clitest1.DecodeOne(t, stTex, &resTex)
	if !resTex.OK || resTex.Source != "texture" || resTex.Direction != "y" {
		t.Fatalf("unexpected texture result: %+v", resTex)
	}
	if math.Abs(resTex.MaxOffset-0.1) > 1e-5 || math.Abs(resTex.MinOffset-(-0.1)) > 1e-5 {
		t.Fatalf("expected offsets [-0.1, +0.1], got [%v, %v]", resTex.MinOffset, resTex.MaxOffset)
	}

	// 3. Pin-boundaries + text output.
	outPin := filepath.Join(dir, "pin.glb")
	code, stPin, stderr := clitest1.RunCapture(t, "displace", gridPath, "-noise", "wave", "-pin-boundaries", "-direction", "y", "-o", outPin)
	if code != clicore.ExitOK {
		t.Fatalf("displace pin-boundaries: exit %d, stderr=%s", code, stderr)
	}
	if stPin == "" {
		t.Fatalf("expected text summary on stdout")
	}

	// 4. Channel, clamped UVs, turbulence and a grounded base.
	redPath := filepath.Join(dir, "red.png")
	red := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			red.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	rf, err := os.Create(redPath)
	if err != nil {
		t.Fatalf("create red.png: %v", err)
	}
	if err := png.Encode(rf, red); err != nil {
		_ = rf.Close()
		t.Fatalf("encode red.png: %v", err)
	}
	_ = rf.Close()
	for _, tc := range []struct {
		channel string
		want    float64
	}{{"r", 0.2}, {"g", 0}, {"luma", 0.2 * 0.2126}} {
		code, st, stderr := clitest1.RunCapture(t, "displace", gridPath, "-texture", redPath, "-channel", tc.channel, "-midlevel", "0", "-strength", "0.2", "-direction", "y", "-o", filepath.Join(dir, "red-"+tc.channel+".glb"), "-json")
		if code != clicore.ExitOK {
			t.Fatalf("displace -channel %s: exit %d, stderr=%s", tc.channel, code, stderr)
		}
		var res clidraw.DisplaceResult
		clitest1.DecodeOne(t, st, &res)
		if math.Abs(res.MaxOffset-tc.want) > 1e-4 || math.Abs(res.MinOffset-tc.want) > 1e-4 {
			t.Fatalf("-channel %s: offsets [%v, %v], want %v", tc.channel, res.MinOffset, res.MaxOffset, tc.want)
		}
	}
	// With -uv-scale 2 the grid's right side runs past U=1: tiling brings back the black half, clamping keeps the white edge.
	for _, wrap := range []string{"true", "false"} {
		code, st, stderr := clitest1.RunCapture(t, "displace", gridPath, "-texture", pngPath, "-uv-scale", "2", "-wrap="+wrap, "-midlevel", "0", "-strength", "1", "-direction", "y", "-o", filepath.Join(dir, "wrap-"+wrap+".glb"), "-json")
		if code != clicore.ExitOK {
			t.Fatalf("displace -wrap=%s: exit %d, stderr=%s", wrap, code, stderr)
		}
		var res clidraw.DisplaceResult
		clitest1.DecodeOne(t, st, &res)
		if wrap == "false" && res.MaxOffset < 1-1e-5 {
			t.Fatalf("-wrap=false: max offset %v, want the white edge 1", res.MaxOffset)
		}
		if wrap == "true" && res.MinOffset > 1e-5 {
			t.Fatalf("-wrap=true: min offset %v, want the tiled black half 0", res.MinOffset)
		}
	}
	code, stTurb, stderr := clitest1.RunCapture(t, "displace", spherePath, "-noise", "turbulence", "-strength", "0.3", "-midlevel", "0.2", "-direction", "y", "-pin-bottom", "-pin-margin", "0.2", "-seed", "3", "-o", filepath.Join(dir, "turb.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("displace turbulence pin-bottom: exit %d, stderr=%s", code, stderr)
	}
	var resTurb clidraw.DisplaceResult
	clitest1.DecodeOne(t, stTurb, &resTurb)
	if resTurb.Source != "turbulence" || resTurb.VerticesMoved == 0 {
		t.Fatalf("unexpected turbulence result: %+v", resTurb)
	}
	if math.Abs(resTurb.Bounds.Min[1]-(-1)) > 1e-4 {
		t.Fatalf("-pin-bottom moved the base to %v", resTurb.Bounds.Min[1])
	}

	// 5. Usage errors.
	badCases := [][]string{
		{"displace"},
		{"displace", gridPath, spherePath},
		{"displace", gridPath, "-noise", "bogus", "-o", outA},
		{"displace", gridPath, "-direction", "sideways", "-o", outA},
		{"displace", gridPath, "-noise", "fbm", "-texture", pngPath, "-o", outA},
		{"displace", gridPath, "-midlevel", "1.5", "-o", outA},
		{"displace", gridPath, "-scale", "0", "-o", outA},
		{"displace", gridPath, "-octaves", "0", "-o", outA},
		{"displace", gridPath, "-uv-scale", "-1", "-o", outA},
		{"displace", gridPath, "-o", filepath.Join(dir, "bad.txt")},
		{"displace", gridPath, "-texture", pngPath, "-channel", "rgb", "-o", outA},
		{"displace", gridPath, "-channel", "r", "-o", outA},
		{"displace", gridPath, "-wrap=false", "-o", outA},
		{"displace", gridPath, "-pin-bottom", "-pin-margin", "0.9", "-o", outA},
	}
	for _, tc := range badCases {
		code, _, _ := clitest1.RunCapture(t, tc...)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d", tc, clicore.ExitUsage, code)
		}
	}
}
