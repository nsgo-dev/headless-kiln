package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tdifTestSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexDiffVisualParseAndList(t *testing.T) {
	visuals := ListTexDiffVisuals()
	if len(visuals) != 5 {
		t.Fatalf("ListTexDiffVisuals len = %d, want 5", len(visuals))
	}
	for _, v := range visuals {
		got, err := ParseTexDiffVisual("  " + strings.ToUpper(string(v)) + " ")
		if err != nil {
			t.Fatalf("ParseTexDiffVisual(%q) error = %v", v, err)
		}
		if got != v {
			t.Fatalf("ParseTexDiffVisual(%q) = %q, want %q", v, got, v)
		}
	}
	if _, err := ParseTexDiffVisual("checker"); err == nil {
		t.Fatalf("expected error for unknown visual mode")
	}
}

// TestTexDiffPanel checks the labelled A | B | DIFF sheet: A and B copied, the DIFF panel in B's dimmed luma where nothing mismatches, heat where pixels do, and a cyan box around them.
func TestTexDiffPanel(t *testing.T) {
	w, h := 40, 30
	a := tdifTestSolid(w, h, color.NRGBA{R: 100, G: 120, B: 140, A: 255})
	b := tdifTestSolid(w, h, color.NRGBA{R: 100, G: 120, B: 140, A: 255})
	for y := 20; y <= 24; y++ {
		for x := 25; x <= 31; x++ {
			b.SetNRGBA(x, y, color.NRGBA{R: 120, G: 130, B: 140, A: 255})
		}
	}
	opts := DefaultTexDiffOptions()
	opts.Visual = TexDiffVisualPanel
	vis, rep, err := DiffTextureImages(a, b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rep.DiffBBox, []int{25, 20, 7, 5}) || rep.MismatchedPixels != 35 {
		t.Fatalf("report = %+v", rep)
	}
	// Three panels with 2 px gaps.
	if vis.Bounds().Dx() != 3*w+4 || vis.Bounds().Dy() != h {
		t.Fatalf("panel bounds = %v", vis.Bounds())
	}
	diffX := 2 * (w + 2)
	for _, tc := range []struct {
		x, y int
		want color.NRGBA
	}{
		{w - 1, h - 1, a.NRGBAAt(w-1, h-1)},
		{w + 2 + 28, 22, b.NRGBAAt(28, 22)},
		// Rec. 601 luma of (100, 120, 140) is 29.
		{diffX + 10, h - 1, color.NRGBA{R: 29, G: 29, B: 29, A: 255}},
		// A changed pixel inside the box: max channel difference 20, so R 4*20+64, G 20, B (4*20+64)/2.
		{diffX + 28, 22, color.NRGBA{R: 144, G: 20, B: 72, A: 255}},
		{diffX + 25, 20, color.NRGBA{R: 0, G: 229, B: 255, A: 255}},
		{diffX + 31, 24, color.NRGBA{R: 0, G: 229, B: 255, A: 255}},
	} {
		if got := vis.NRGBAAt(tc.x, tc.y); got != tc.want {
			t.Errorf("panel pixel (%d,%d) = %+v, want %+v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestTexDiffIdenticalImages(t *testing.T) {
	a := tdifTestSolid(16, 12, color.NRGBA{R: 120, G: 80, B: 200, A: 255})
	b := tdifTestSolid(16, 12, color.NRGBA{R: 120, G: 80, B: 200, A: 255})

	vis, rep, err := DiffTextureImages(a, b, TexDiffOptions{})
	if err != nil {
		t.Fatalf("DiffTextureImages identical: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true for identical images: %+v", rep)
	}
	if rep.DiffBBox != nil {
		t.Fatalf("identical images have DiffBBox %v, want none", rep.DiffBBox)
	}
	if rep.MAE != 0 || rep.RMSE != 0 || rep.PSNR != 99.99 {
		t.Fatalf("expected MAE=0 RMSE=0 PSNR=99.99, got MAE=%v RMSE=%v PSNR=%v", rep.MAE, rep.RMSE, rep.PSNR)
	}
	if rep.MaxChannelDiff != 0 || rep.MismatchedPixels != 0 || rep.MismatchPct != 0 {
		t.Fatalf("expected zero diffs, got %+v", rep)
	}
	if rep.Width != 16 || rep.Height != 12 || rep.TotalPixels != 192 || rep.Visual != "heatmap" {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if vis.Bounds().Dx() != 16 || vis.Bounds().Dy() != 12 {
		t.Fatalf("unexpected visual bounds: %v", vis.Bounds())
	}
	// At zero error, Inferno t=0 is (0, 0, 4, 255).
	got := vis.NRGBAAt(0, 0)
	if got != (color.NRGBA{R: 0, G: 0, B: 4, A: 255}) {
		t.Fatalf("heatmap zero-diff pixel = %+v, want {0 0 4 255}", got)
	}
}

func TestTexDiffWithinTolerancePasses(t *testing.T) {
	a := tdifTestSolid(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	b := tdifTestSolid(10, 10, color.NRGBA{R: 102, G: 99, B: 100, A: 255})

	_, rep, err := DiffTextureImages(a, b, DefaultTexDiffOptions())
	if err != nil {
		t.Fatalf("DiffTextureImages slight diff: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true within tol=3, got %+v", rep)
	}
	if rep.MismatchedPixels != 0 || rep.MismatchPct != 0 {
		t.Fatalf("expected 0 mismatched pixels within tol=3, got %+v", rep)
	}
	if rep.MaxChannelDiff != 2 {
		t.Fatalf("MaxChannelDiff = %d, want 2", rep.MaxChannelDiff)
	}
	if rep.MAE <= 0 || rep.RMSE <= 0 || rep.PSNR >= 99.99 {
		t.Fatalf("expected non-zero MAE/RMSE and finite PSNR < 99.99, got %+v", rep)
	}
}

func TestTexDiffLargeDiffAndThresholds(t *testing.T) {
	a := tdifTestSolid(10, 10, color.NRGBA{R: 50, G: 50, B: 50, A: 255})
	b := tdifTestSolid(10, 10, color.NRGBA{R: 50, G: 50, B: 50, A: 255})
	// Modify 4 pixels (4% of 100 pixels) by +100 on R, +40 on G.
	for x := range 4 {
		b.SetNRGBA(x, 0, color.NRGBA{R: 150, G: 90, B: 50, A: 255})
	}

	_, rep, err := DiffTextureImages(a, b, DefaultTexDiffOptions())
	if err != nil {
		t.Fatalf("DiffTextureImages large diff: %v", err)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false for 4%% mismatch > 0.5%%, got %+v", rep)
	}
	if rep.MaxChannelDiff != 100 {
		t.Fatalf("MaxChannelDiff = %d, want 100", rep.MaxChannelDiff)
	}
	if rep.MismatchedPixels != 4 {
		t.Fatalf("MismatchedPixels = %d, want 4", rep.MismatchedPixels)
	}
	if math.Abs(rep.MismatchPct-4.0) > 1e-9 {
		t.Fatalf("MismatchPct = %v, want 4.0", rep.MismatchPct)
	}
	// Exact MAE = (4 * (100 + 40 + 0)) / (100 * 3) = 560 / 300.
	wantMAE := 560.0 / 300.0
	if math.Abs(rep.MAE-wantMAE) > 1e-9 {
		t.Fatalf("MAE = %v, want %v", rep.MAE, wantMAE)
	}

	// Raising MaxMismatchPct to 10 passes unless MinPSNR fails it.
	opts := DefaultTexDiffOptions()
	opts.MaxMismatchPct = 10.0
	_, repPass, err := DiffTextureImages(a, b, opts)
	if err != nil {
		t.Fatalf("DiffTextureImages relaxed mismatch: %v", err)
	}
	if !repPass.Pass {
		t.Fatalf("expected Pass=true with MaxMismatchPct=10, got %+v", repPass)
	}

	opts.MinPSNR = 60.0
	_, repPSNR, err := DiffTextureImages(a, b, opts)
	if err != nil {
		t.Fatalf("DiffTextureImages min PSNR: %v", err)
	}
	if repPSNR.Pass {
		t.Fatalf("expected Pass=false when PSNR %.2f < MinPSNR 60", repPSNR.PSNR)
	}
}

func TestTexDiffAllVisualModesAndDeterminism(t *testing.T) {
	w, h := 12, 8
	a := tdifTestSolid(w, h, color.NRGBA{R: 100, G: 120, B: 140, A: 255})
	b := tdifTestSolid(w, h, color.NRGBA{R: 100, G: 120, B: 140, A: 255})
	b.SetNRGBA(2, 3, color.NRGBA{R: 120, G: 130, B: 140, A: 255})

	for _, mode := range ListTexDiffVisuals() {
		opts := DefaultTexDiffOptions()
		opts.Visual = mode
		opts.Amplify = 4.0

		vis1, rep1, err := DiffTextureImages(a, b, opts)
		if err != nil {
			t.Fatalf("mode %s run 1: %v", mode, err)
		}
		vis2, rep2, err := DiffTextureImages(a, b, opts)
		if err != nil {
			t.Fatalf("mode %s run 2: %v", mode, err)
		}
		if !reflect.DeepEqual(rep1, rep2) || !bytes.Equal(vis1.Pix, vis2.Pix) {
			t.Fatalf("mode %s is not deterministic", mode)
		}

		wantW := w
		switch mode {
		case TexDiffVisualSideBySide:
			wantW = w * 3
		case TexDiffVisualPanel:
			// Three labelled panels with 2 px gaps.
			wantW = w*3 + 4
		}
		if !slices.Equal(rep1.DiffBBox, []int{2, 3, 1, 1}) {
			t.Fatalf("mode %s DiffBBox = %v, want [2 3 1 1]", mode, rep1.DiffBBox)
		}
		if vis1.Bounds().Dx() != wantW || vis1.Bounds().Dy() != h {
			t.Fatalf("mode %s bounds = %v, want %dx%d", mode, vis1.Bounds(), wantW, h)
		}

		switch mode {
		case TexDiffVisualAbs:
			// At (2,3): dr=20*4=80, dg=10*4=40, db=0.
			got := vis1.NRGBAAt(2, 3)
			if got != (color.NRGBA{R: 80, G: 40, B: 0, A: 255}) {
				t.Fatalf("abs pixel (2,3) = %+v, want {80 40 0 255}", got)
			}
			// Matching pixel (0,0) must be black.
			if z := vis1.NRGBAAt(0, 0); z != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
				t.Fatalf("abs matching pixel (0,0) = %+v, want black", z)
			}
		case TexDiffVisualOverlay:
			// Matching pixel (0,0) is dimmed A: 100*0.35=35, 120*0.35=42, 140*0.35=49.
			dim := vis1.NRGBAAt(0, 0)
			if dim != (color.NRGBA{R: 35, G: 42, B: 49, A: 255}) {
				t.Fatalf("overlay dimmed pixel = %+v, want {35 42 49 255}", dim)
			}
			// Mismatched pixel (2,3) should be magenta-tinted (R high, B high, G low).
			hi := vis1.NRGBAAt(2, 3)
			if hi.R < 150 || hi.B < 120 || hi.G > 40 {
				t.Fatalf("overlay highlight pixel = %+v, expected bright magenta", hi)
			}
		case TexDiffVisualSideBySide:
			// Left panel matches A, middle matches B, right matches heatmap.
			if got := vis1.NRGBAAt(2, 3); got != a.NRGBAAt(2, 3) {
				t.Fatalf("side-by-side panel A = %+v, want %+v", got, a.NRGBAAt(2, 3))
			}
			if got := vis1.NRGBAAt(w+2, 3); got != b.NRGBAAt(2, 3) {
				t.Fatalf("side-by-side panel B = %+v, want %+v", got, b.NRGBAAt(2, 3))
			}
			if got := vis1.NRGBAAt(2*w+0, 0); got != (color.NRGBA{R: 0, G: 0, B: 4, A: 255}) {
				t.Fatalf("side-by-side heatmap zero pixel = %+v, want {0 0 4 255}", got)
			}
			if got := vis1.NRGBAAt(2*w+2, 3); got == (color.NRGBA{R: 0, G: 0, B: 4, A: 255}) {
				t.Fatalf("side-by-side heatmap diff pixel should not be zero-diff color")
			}
		}
	}
}

func TestTexDiffCompareAlpha(t *testing.T) {
	a := tdifTestSolid(8, 8, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
	b := tdifTestSolid(8, 8, color.NRGBA{R: 120, G: 120, B: 120, A: 100})

	// Default CompareAlpha=false ignores alpha differences.
	_, repRGB, err := DiffTextureImages(a, b, DefaultTexDiffOptions())
	if err != nil {
		t.Fatalf("DiffTextureImages RGB only: %v", err)
	}
	if !repRGB.Pass || repRGB.MaxChannelDiff != 0 || repRGB.MismatchedPixels != 0 || repRGB.PSNR != 99.99 {
		t.Fatalf("expected alpha-only diff ignored when CompareAlpha=false, got %+v", repRGB)
	}

	// CompareAlpha=true catches the 155 alpha difference on every pixel.
	opts := DefaultTexDiffOptions()
	opts.CompareAlpha = true
	_, repRGBA, err := DiffTextureImages(a, b, opts)
	if err != nil {
		t.Fatalf("DiffTextureImages RGBA: %v", err)
	}
	if repRGBA.Pass || repRGBA.MaxChannelDiff != 155 || repRGBA.MismatchedPixels != 64 || repRGBA.MismatchPct != 100.0 {
		t.Fatalf("expected alpha diff detected when CompareAlpha=true, got %+v", repRGBA)
	}
}

func TestTexDiffValidationAndDimensionMismatch(t *testing.T) {
	a := tdifTestSolid(8, 8, color.NRGBA{R: 10, G: 10, B: 10, A: 255})
	b := tdifTestSolid(8, 6, color.NRGBA{R: 10, G: 10, B: 10, A: 255})

	if _, _, err := DiffTextureImages(a, b, DefaultTexDiffOptions()); err == nil || !strings.Contains(err.Error(), "dimensions differ") {
		t.Fatalf("expected dimension mismatch error, got %v", err)
	}
	if _, _, err := DiffTextureImages(nil, a, DefaultTexDiffOptions()); err == nil {
		t.Fatalf("expected error for nil image A")
	}
	if _, _, err := DiffTextureImages(a, nil, DefaultTexDiffOptions()); err == nil {
		t.Fatalf("expected error for nil image B")
	}
	if _, _, err := DiffTextureImages(image.NewNRGBA(image.Rect(0, 0, 0, 0)), a, DefaultTexDiffOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexDiffOptions{
		{Visual: "bogus"},
		{ChannelTol: -1, ChannelTolSet: true},
		{ChannelTol: 256, ChannelTolSet: true},
		{MaxMismatchPct: -0.1, MaxMismatchPctSet: true},
		{MaxMismatchPct: 100.1, MaxMismatchPctSet: true},
		{MinPSNR: -1},
		{MinPSNR: math.NaN()},
		{Amplify: 0.5, AmplifySet: true},
		{Amplify: 65.0, AmplifySet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := DiffTextureImages(a, a, opts); err == nil {
			t.Fatalf("case %d (%+v): expected validation error", i, opts)
		}
	}
}

func TestTexDiffFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	a := tdifTestSolid(16, 16, color.NRGBA{R: 80, G: 140, B: 200, A: 255})
	b := tdifTestSolid(16, 16, color.NRGBA{R: 80, G: 140, B: 200, A: 255})
	b.SetNRGBA(4, 4, color.NRGBA{R: 250, G: 20, B: 20, A: 255})

	pathA := filepath.Join(dir, "a.png")
	pathB := filepath.Join(dir, "b.png")
	if err := mediaexr.WritePNG(pathA, a); err != nil {
		t.Fatalf("WritePNG A: %v", err)
	}
	if err := mediaexr.WritePNG(pathB, b); err != nil {
		t.Fatalf("WritePNG B: %v", err)
	}

	// Metrics only (no output file).
	repNoOut, err := DiffTextureFiles(pathA, pathB, "", DefaultTexDiffOptions())
	if err != nil {
		t.Fatalf("DiffTextureFiles no output: %v", err)
	}
	if repNoOut.ImageA != pathA || repNoOut.ImageB != pathB || repNoOut.Output != "" {
		t.Fatalf("unexpected report paths: %+v", repNoOut)
	}
	if repNoOut.MismatchedPixels != 1 || repNoOut.MaxChannelDiff != 180 {
		t.Fatalf("unexpected metrics: %+v", repNoOut)
	}

	// Side-by-side PNG output in nested directory.
	outPath := filepath.Join(dir, "nested", "diff.png")
	opts := DefaultTexDiffOptions()
	opts.Visual = TexDiffVisualSideBySide
	repOut, err := DiffTextureFiles(pathA, pathB, outPath, opts)
	if err != nil {
		t.Fatalf("DiffTextureFiles with output: %v", err)
	}
	if repOut.Output != outPath || repOut.Visual != "side-by-side" {
		t.Fatalf("unexpected output report: %+v", repOut)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, format, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if format != "png" || decoded.Bounds().Dx() != 48 || decoded.Bounds().Dy() != 16 {
		t.Fatalf("decoded format=%q bounds=%v, want png 48x16", format, decoded.Bounds())
	}

	// JPEG input support.
	jpgPath := filepath.Join(dir, "a.jpg")
	jf, err := os.Create(jpgPath)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(jf, a, &jpeg.Options{Quality: 95}); err != nil {
		jf.Close()
		t.Fatalf("encode jpg: %v", err)
	}
	jf.Close()

	repJPG, err := DiffTextureFiles(jpgPath, jpgPath, "", DefaultTexDiffOptions())
	if err != nil {
		t.Fatalf("DiffTextureFiles JPEG: %v", err)
	}
	if !repJPG.Pass || repJPG.PSNR != 99.99 {
		t.Fatalf("expected identical JPEG pass, got %+v", repJPG)
	}
}
