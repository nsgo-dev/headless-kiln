package renderanime

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func writeTestMatcapPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

func TestMatCap_ValidateAndCustomTexture(t *testing.T) {
	for _, p := range []string{"", renderlookdev.MatcapClay, renderlookdev.MatcapPearl, renderlookdev.MatcapChrome, renderlookdev.MatcapNormal, "CLAY"} {
		if err := renderlookdev.ValidateMatcap(p); err != nil {
			t.Errorf("ValidateMatcap(%q) = %v, want nil", p, err)
		}
	}
	dir := t.TempDir()
	if err := renderlookdev.ValidateMatcap(filepath.Join(dir, "missing.png")); err == nil {
		t.Error("ValidateMatcap on missing file succeeded, want error")
	}
	badPath := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(badPath, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := renderlookdev.ValidateMatcap(badPath); err == nil {
		t.Error("ValidateMatcap on invalid image succeeded, want error")
	}

	// Build a 16x16 custom green/cyan gradient MatCap PNG and JPEG.
	mc := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			mc.SetNRGBA(x, y, color.NRGBA{
				R: uint8(10 + x*4),
				G: uint8(220 - y*4),
				B: uint8(40 + y*8),
				A: 255,
			})
		}
	}
	pngPath := filepath.Join(dir, "CustomMatCap.PNG")
	writeTestMatcapPNG(t, pngPath, mc)
	if err := renderlookdev.ValidateMatcap(pngPath); err != nil {
		t.Fatalf("ValidateMatcap(png) = %v, want nil", err)
	}

	jpgPath := filepath.Join(dir, "CustomMatCap.jpg")
	jf, err := os.Create(jpgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(jf, mc, &jpeg.Options{Quality: 95}); err != nil {
		_ = jf.Close()
		t.Fatal(err)
	}
	_ = jf.Close()
	if err := renderlookdev.ValidateMatcap(jpgPath); err != nil {
		t.Fatalf("ValidateMatcap(jpg) = %v, want nil", err)
	}

	// Verify bilinear sampling orientation: (-1, +1) -> top-left (u=0, v=0); (+1, -1) -> bottom-right (u=1, v=1).
	tex, err := renderlookdev.LoadMatcapTexture(pngPath)
	if err != nil {
		t.Fatalf("loadMatcapTexture: %v", err)
	}
	tl := tex.Sample(math3d.Vec3{X: -1, Y: 1, Z: 0})
	if tl.R != 10 || tl.G != 220 || tl.B != 40 || tl.A != 255 {
		t.Errorf("top-left sample = %+v, want {10 220 40 255}", tl)
	}
	br := tex.Sample(math3d.Vec3{X: 1, Y: -1, Z: 0})
	if br.R != 70 || br.G != 160 || br.B != 160 || br.A != 255 {
		t.Errorf("bottom-right sample = %+v, want {70 160 160 255}", br)
	}

	// Render basic scene with custom MatCap via both RenderMatcap and FastPreview.
	b := loadBasic(t)
	cam, ok := b.ActiveCamera(64.0 / 48.0)
	if !ok {
		t.Fatal("basic scene has no active camera")
	}
	clayImg, empty := renderlookdev.RenderMatcap(b, cam, 64, 48, image.Rectangle{}, renderlookdev.MatcapClay)
	if empty {
		t.Fatal("clay matcap render was empty")
	}
	customImg1, empty := renderlookdev.RenderMatcap(b, cam, 64, 48, image.Rectangle{}, pngPath)
	if empty {
		t.Fatal("custom matcap render was empty")
	}
	customImg2, _ := renderlookdev.RenderMatcap(b, cam, 64, 48, image.Rectangle{}, pngPath)
	if PixelHashImage(customImg1) != PixelHashImage(customImg2) {
		t.Error("custom RenderMatcap is not deterministic")
	}
	if PixelHashImage(customImg1) == PixelHashImage(clayImg) {
		t.Error("custom MatCap output unexpectedly matches clay preset")
	}

	// Verify green channel dominates on rendered subject pixels (vs clear background).
	bg := rendercore.Rgba8(rendercore.ClearColor)
	greenDominant := 0
	for i := 0; i < len(customImg1.Pix); i += 4 {
		r, g, bl := customImg1.Pix[i], customImg1.Pix[i+1], customImg1.Pix[i+2]
		if r == bg.R && g == bg.G && bl == bg.B {
			continue
		}
		if g > r && g >= bl {
			greenDominant++
		}
	}
	if greenDominant == 0 {
		t.Error("expected custom green MatCap to produce green-dominant shaded pixels")
	}

	// Verify FastPreview also supports custom MatCap image path deterministically.
	fast1, st, err := FastPreview(b, cam, renderlookdev.FastPreviewOptions{W: 64, H: 48, Shading: rendercore.ShadingMatcap, Matcap: pngPath})
	if err != nil {
		t.Fatalf("FastPreview custom matcap failed: %v", err)
	}
	if st.Triangles == 0 {
		t.Fatalf("FastPreview custom matcap drew 0 triangles")
	}
	fast2, _, err := FastPreview(b, cam, renderlookdev.FastPreviewOptions{W: 64, H: 48, Shading: rendercore.ShadingMatcap, Matcap: pngPath})
	if err != nil {
		t.Fatalf("FastPreview custom matcap second run failed: %v", err)
	}
	if PixelHashImage(fast1) != PixelHashImage(fast2) {
		t.Error("FastPreview custom matcap is not deterministic")
	}
}
