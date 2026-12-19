package mediatexthatch

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tsptMakeRedSprite(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 4; y < h-4; y++ {
		for x := 4; x < w-4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 220, G: 30, B: 20, A: 255})
		}
	}
	return img
}

func TestTexSpriteTintHitFlashAndSilhouette(t *testing.T) {
	src := tsptMakeRedSprite(16, 16)

	// Hit-flash brightens RGB sharply toward white while keeping transparent background A==0.
	flashOut, flashRep, err := TexSpriteTint(src, TexSpriteTintOptions{Preset: "hit-flash"})
	if err != nil {
		t.Fatalf("hit-flash failed: %v", err)
	}
	if flashRep.Preset != "hit-flash" || flashRep.Blend != "flash" || flashRep.Color != "#ffffff" {
		t.Fatalf("unexpected hit-flash report: %+v", flashRep)
	}
	if flashRep.OpaquePixels != 64 {
		t.Fatalf("expected 64 opaque pixels, got %d", flashRep.OpaquePixels)
	}
	if bg := flashOut.NRGBAAt(0, 0); bg != (color.NRGBA{0, 0, 0, 0}) {
		t.Fatalf("expected transparent background (0,0,0,0), got %+v", bg)
	}
	fg := flashOut.NRGBAAt(8, 8)
	if fg.A != 255 || fg.R < 245 || fg.G < 210 || fg.B < 210 {
		t.Fatalf("expected bright hit-flash pixel, got %+v", fg)
	}
	if flashRep.MeanRGBAfter[1] <= flashRep.MeanRGBBefore[1]+0.5 {
		t.Fatalf("expected mean G to brighten sharply: before=%v after=%v", flashRep.MeanRGBBefore, flashRep.MeanRGBAfter)
	}

	// Silhouette with custom Color="#102030", Strength=1.0 sets every opaque pixel to exact (16, 32, 48).
	silOut, silRep, err := TexSpriteTint(src, TexSpriteTintOptions{
		Preset:   "silhouette",
		Color:    "#102030",
		Strength: 1.0,
	})
	if err != nil {
		t.Fatalf("silhouette failed: %v", err)
	}
	if silRep.Color != "#102030" || silRep.Blend != "silhouette" || silRep.Strength != 1.0 {
		t.Fatalf("unexpected silhouette report: %+v", silRep)
	}
	for y := range 16 {
		for x := range 16 {
			got := silOut.NRGBAAt(x, y)
			if x >= 4 && x < 12 && y >= 4 && y < 12 {
				want := color.NRGBA{R: 16, G: 32, B: 48, A: 255}
				if got != want {
					t.Fatalf("silhouette pixel (%d,%d) = %+v, want %+v", x, y, got, want)
				}
			} else if got != (color.NRGBA{0, 0, 0, 0}) {
				t.Fatalf("transparent pixel (%d,%d) = %+v, want (0,0,0,0)", x, y, got)
			}
		}
	}
}

func TestTexSpriteTintGhostAndPetrified(t *testing.T) {
	src := tsptMakeRedSprite(16, 16)

	// Ghost reduces opaque alpha to ~55%.
	ghostOut, ghostRep, err := TexSpriteTint(src, TexSpriteTintOptions{Preset: "ghost"})
	if err != nil {
		t.Fatalf("ghost failed: %v", err)
	}
	if math.Abs(ghostRep.AlphaScale-0.55) > 1e-9 {
		t.Fatalf("expected ghost alphaScale 0.55, got %v", ghostRep.AlphaScale)
	}
	fg := ghostOut.NRGBAAt(8, 8)
	if fg.A < 135 || fg.A > 145 {
		t.Fatalf("expected ghost alpha ~140 (55%% of 255), got %d", fg.A)
	}
	if bg := ghostOut.NRGBAAt(0, 0); bg.A != 0 {
		t.Fatalf("expected transparent background A==0, got %d", bg.A)
	}

	// Petrified desaturates (R ≈ G ≈ B).
	petOut, _, err := TexSpriteTint(src, TexSpriteTintOptions{Preset: "petrified"})
	if err != nil {
		t.Fatalf("petrified failed: %v", err)
	}
	p := petOut.NRGBAAt(8, 8)
	maxC := max(p.R, max(p.G, p.B))
	minC := min(p.R, min(p.G, p.B))
	if maxC-minC > 12 {
		t.Fatalf("expected petrified pixel to be desaturated (R≈G≈B), got %+v", p)
	}
	if p.A != 255 {
		t.Fatalf("expected petrified alpha 255, got %d", p.A)
	}
}

func TestTexSpriteTintAllPresetsAndBlends(t *testing.T) {
	src := tsptMakeRedSprite(12, 12)

	presets := []string{
		"hit-flash", "poison", "frozen", "burn", "petrified",
		"ghost", "gold", "shadow", "silhouette", "custom",
	}
	for _, preset := range presets {
		out, rep, err := TexSpriteTint(src, TexSpriteTintOptions{Preset: preset})
		if err != nil {
			t.Fatalf("preset %q failed: %v", preset, err)
		}
		if rep.Preset != preset || rep.Width != 12 || rep.Height != 12 || rep.OpaquePixels != 16 {
			t.Fatalf("preset %q unexpected report: %+v", preset, rep)
		}
		if bg := out.NRGBAAt(0, 0); bg != (color.NRGBA{0, 0, 0, 0}) {
			t.Fatalf("preset %q leaked into transparent pixel: %+v", preset, bg)
		}
	}

	blends := []string{"tint", "flash", "multiply", "screen", "silhouette"}
	for _, blend := range blends {
		out, rep, err := TexSpriteTint(src, TexSpriteTintOptions{
			Preset:   "custom",
			Blend:    blend,
			Color:    "#33aaee",
			Strength: 0.7,
		})
		if err != nil {
			t.Fatalf("blend %q failed: %v", blend, err)
		}
		if rep.Blend != blend || rep.Color != "#33aaee" {
			t.Fatalf("blend %q unexpected report: %+v", blend, rep)
		}
		if bg := out.NRGBAAt(0, 0); bg != (color.NRGBA{0, 0, 0, 0}) {
			t.Fatalf("blend %q leaked into transparent pixel: %+v", blend, bg)
		}
	}
}

func TestTexSpriteTintDeterminismAndFileRoundTrip(t *testing.T) {
	src := tsptMakeRedSprite(16, 16)
	opts := TexSpriteTintOptions{Preset: "gold"}

	outA, repA, err := TexSpriteTint(src, opts)
	if err != nil {
		t.Fatalf("run A failed: %v", err)
	}
	outB, repB, err := TexSpriteTint(src, opts)
	if err != nil {
		t.Fatalf("run B failed: %v", err)
	}
	if !bytes.Equal(outA.Pix, outB.Pix) || repA != repB {
		t.Fatalf("TexSpriteTint is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath := filepath.Join(dir, "gold.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	fileRep, err := TexSpriteTintFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexSpriteTintFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.MeanRGBAfter != repA.MeanRGBAfter {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
}

func TestTexSpriteTintInvalidOptions(t *testing.T) {
	src := tsptMakeRedSprite(8, 8)

	if _, _, err := TexSpriteTint(nil, DefaultTexSpriteTintOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexSpriteTint(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexSpriteTintOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexSpriteTintOptions{
		{Preset: "unknown-preset"},
		{Preset: "custom", Blend: "unknown-blend"},
		{Preset: "custom", Color: "bad-hex"},
		{Preset: "custom", Color: "#12345"},
		{Preset: "custom", Strength: -0.1},
		{Preset: "custom", Strength: 1.1},
		{Preset: "custom", Strength: math.NaN()},
		{Preset: "custom", AlphaScale: -0.2},
		{Preset: "custom", AlphaScale: 1.5},
		{Preset: "custom", AlphaScale: math.Inf(1)},
	}
	for _, opts := range badOpts {
		if _, _, err := TexSpriteTint(src, opts); err == nil {
			t.Fatalf("expected error for opts %+v", opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TexSpriteTintFile("", filepath.Join(dir, "out.png"), DefaultTexSpriteTintOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexSpriteTintFile(inPath, "", DefaultTexSpriteTintOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexSpriteTintFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexSpriteTintOptions()); err == nil {
		t.Fatalf("expected error for non-png extension")
	}
}
