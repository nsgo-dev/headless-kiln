package renderanime

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// loadBasicLens builds testdata/basic.scene.yaml with lens, the body of an environment.lens block, added to its environment.
func loadBasicLens(t *testing.T, lens string) *scenemodel.Built {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "basic.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	head := []byte("environment:\n")
	if !bytes.Contains(data, head) {
		t.Fatal("basic.scene.yaml has no environment block")
	}
	data = bytes.Replace(data, head, append(head, "  lens:\n"+lens...), 1)
	b := buildScene(t, data, "basic-lens.scene.yaml")
	if !b.Environment.HasLens {
		t.Fatalf("lens block %q enables no lens pass", lens)
	}
	return b
}

func luma(img *image.RGBA, x, y int) int {
	c := img.RGBAAt(x, y)
	return int(c.R) + int(c.G) + int(c.B)
}

// TestLensVignette checks that a scene's environment.lens block is drawn by NSGo Game's own chain: the frame equals the scene rendered without the block and run through Environment.LensChain's CPU reference, its corners darken and its centre keeps its colour.
func TestLensVignette(t *testing.T) {
	o := rendercore.Options{W: 64, H: 36, Device: rendercore.DeviceCPU}
	plain, _ := frame(t, newSession(t, loadBasic(t), o))
	b := loadBasicLens(t, "    vignette: {strength: 0.9, radius: 0.35, softness: 0.3}\n")
	got, _ := frame(t, newSession(t, b, o))
	chain, uniforms := b.Environment.LensChain(0)
	want, err := chain.Reference(plain, 64, 36, uniforms)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Error("lens frame differs from the plain frame drawn through Environment.LensChain")
	}
	for _, p := range []image.Point{{0, 0}, {63, 0}, {0, 35}, {63, 35}} {
		if g, w := luma(got, p.X, p.Y), luma(plain, p.X, p.Y); g*2 > w {
			t.Errorf("corner %v luma %d with the vignette, %d without: want it at most half", p, g, w)
		}
	}
	if g, w := luma(got, 32, 18), luma(plain, 32, 18); g < w-3 {
		t.Errorf("centre luma %d with the vignette, %d without: want it kept", g, w)
	}
}

// TestLensRegion checks that a cropped region is vignetted about the full frame's centre, as the same crop of the full frame is.
func TestLensRegion(t *testing.T) {
	b := loadBasicLens(t, "    vignette: {strength: 0.9, radius: 0.35, softness: 0.3}\n")
	full, _ := frame(t, newSession(t, b, rendercore.Options{W: 64, H: 36, Device: rendercore.DeviceCPU}))
	r := image.Rect(40, 4, 64, 30)
	crop, _ := frame(t, newSession(t, b, rendercore.Options{W: 64, H: 36, Device: rendercore.DeviceCPU, Region: r}))
	if crop.Bounds() != image.Rect(0, 0, r.Dx(), r.Dy()) {
		t.Fatalf("region bounds %v, want %dx%d", crop.Bounds(), r.Dx(), r.Dy())
	}
	for y := range r.Dy() {
		for x := range r.Dx() {
			g, w := crop.RGBAAt(x, y), full.RGBAAt(x+r.Min.X, y+r.Min.Y)
			for _, d := range []int{int(g.R) - int(w.R), int(g.G) - int(w.G), int(g.B) - int(w.B)} {
				if d < -2 || d > 2 {
					t.Fatalf("region pixel (%d,%d) = %v, full frame %v", x, y, g, w)
				}
			}
		}
	}
}

// TestLensGrainFrame checks that film grain is reproducible for one frame index and moves with SetLensFrame.
func TestLensGrainFrame(t *testing.T) {
	b := loadBasicLens(t, "    grain: {strength: 0.3, seed: 7}\n")
	s := newSession(t, b, rendercore.Options{W: 64, H: 36, Device: rendercore.DeviceCPU})
	f0, _ := frame(t, s)
	f0 = clone(f0)
	again, _ := frame(t, s)
	if !bytes.Equal(f0.Pix, again.Pix) {
		t.Error("frame 0 grain differs between two renders")
	}
	s.SetLensFrame(1)
	f1, _ := frame(t, s)
	if bytes.Equal(f0.Pix, f1.Pix) {
		t.Error("SetLensFrame(1) left the grain as it was at frame 0")
	}
}

func clone(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Rect)
	copy(out.Pix, img.Pix)
	return out
}
