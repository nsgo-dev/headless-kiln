package mediatexwear

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tunpSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexUnpackRGBAAndOpaqueAlpha(t *testing.T) {
	src := tunpSolidImage(8, 6, color.NRGBA{R: 40, G: 120, B: 200, A: 255})

	// SkipOpaqueAlpha=true should emit 3 channels: r, g, b.
	opts := DefaultTexUnpackOptions()
	maps, report, err := TexUnpack(src, opts)
	if err != nil {
		t.Fatalf("TexUnpack default: %v", err)
	}
	if report.Width != 8 || report.Height != 6 || report.Preset != TexUnpackPresetRGBA || report.WrittenCount != 3 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if len(maps) != 3 {
		t.Fatalf("got %d maps, want 3", len(maps))
	}
	wantVals := map[string]uint8{"r": 40, "g": 120, "b": 200}
	for role, wantV := range wantVals {
		m, ok := maps[role]
		if !ok {
			t.Fatalf("missing channel map %q", role)
		}
		got := m.NRGBAAt(3, 2)
		if got.R != wantV || got.G != wantV || got.B != wantV || got.A != 255 {
			t.Fatalf("role %q pixel = %+v, want grayscale %d with A=255", role, got, wantV)
		}
	}
	if _, hasA := maps["a"]; hasA {
		t.Fatalf("expected opaque alpha channel to be skipped")
	}

	// SkipOpaqueAlpha=false should emit all 4 channels including a=255.
	opts.SkipOpaqueAlpha = false
	maps4, report4, err := TexUnpack(src, opts)
	if err != nil {
		t.Fatalf("TexUnpack SkipOpaqueAlpha=false: %v", err)
	}
	if report4.WrittenCount != 4 || len(maps4) != 4 {
		t.Fatalf("expected 4 channels, got report=%+v maps=%d", report4, len(maps4))
	}
	gotA := maps4["a"].NRGBAAt(0, 0)
	if gotA != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("alpha channel pixel = %+v, want 255 grayscale", gotA)
	}

	// Non-opaque alpha should not be skipped even when SkipOpaqueAlpha=true.
	semi := tunpSolidImage(4, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 128})
	mapsSemi, reportSemi, err := TexUnpack(semi, DefaultTexUnpackOptions())
	if err != nil {
		t.Fatalf("TexUnpack semi-opaque: %v", err)
	}
	if reportSemi.WrittenCount != 4 || mapsSemi["a"].NRGBAAt(0, 0).R != 128 {
		t.Fatalf("expected 4 channels with a=128, got %+v", reportSemi)
	}
}

func TestTexUnpackORMPresetAndFileIO(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall_orm.png")
	outDir := filepath.Join(dir, "unpacked")

	src := tunpSolidImage(8, 8, color.NRGBA{R: 210, G: 145, B: 30, A: 255})
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexUnpackOptions()
	opts.Preset = TexUnpackPresetORM
	report, err := TexUnpackFile(inPath, outDir, opts)
	if err != nil {
		t.Fatalf("TexUnpackFile orm: %v", err)
	}
	if report.Preset != "orm" || report.WrittenCount != 3 || report.Input != inPath || report.OutDir != outDir {
		t.Fatalf("unexpected report: %+v", report)
	}

	wantFiles := []struct {
		name string
		role string
		val  uint8
	}{
		{"wall_orm_ao.png", "ao", 210},
		{"wall_orm_roughness.png", "roughness", 145},
		{"wall_orm_metallic.png", "metallic", 30},
	}
	for i, wf := range wantFiles {
		ch := report.Channels[i]
		if ch.Role != wf.role || ch.Filename != wf.name {
			t.Fatalf("channel %d = %+v, want role=%q filename=%q", i, ch, wf.role, wf.name)
		}
		p := filepath.Join(outDir, wf.name)
		if ch.Path != p {
			t.Fatalf("channel %d path = %q, want %q", i, ch.Path, p)
		}
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		decoded, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		got := mediatexpack.InternalToNRGBA(decoded).NRGBAAt(4, 4)
		if got != (color.NRGBA{R: wf.val, G: wf.val, B: wf.val, A: 255}) {
			t.Fatalf("%s pixel = %+v, want grayscale %d", wf.name, got, wf.val)
		}
	}
}

func TestTexUnpackMaskMapInvertAlpha(t *testing.T) {
	// Even with A=255, unity-mask keeps alpha because alpha is smoothness data.
	src := tunpSolidImage(4, 4, color.NRGBA{R: 200, G: 180, B: 50, A: 200})

	opts := DefaultTexUnpackOptions()
	opts.Preset = TexUnpackPresetUnityMask
	opts.Invert = "a"

	maps, report, err := TexUnpack(src, opts)
	if err != nil {
		t.Fatalf("TexUnpack unity-mask: %v", err)
	}
	if report.WrittenCount != 4 {
		t.Fatalf("expected 4 channels for unity-mask, got %d", report.WrittenCount)
	}
	rough, ok := maps["roughness"]
	if !ok {
		t.Fatalf("expected inverted alpha in unity-mask to be named 'roughness', got channels %+v", report.Channels)
	}
	if got := rough.NRGBAAt(0, 0).R; got != 55 {
		t.Fatalf("inverted alpha = %d, want 55 (255-200)", got)
	}
	if !report.Channels[3].Inverted || report.Channels[3].Role != "roughness" {
		t.Fatalf("unexpected alpha channel report: %+v", report.Channels[3])
	}

	// Without Invert="a", alpha role is "smoothness" and kept even when A=255.
	opaque := tunpSolidImage(4, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	optsNoInv := DefaultTexUnpackOptions()
	optsNoInv.Preset = TexUnpackPresetUnityMask
	maps2, report2, err := TexUnpack(opaque, optsNoInv)
	if err != nil {
		t.Fatalf("TexUnpack unity-mask opaque: %v", err)
	}
	if report2.WrittenCount != 4 || maps2["smoothness"].NRGBAAt(0, 0).R != 255 {
		t.Fatalf("expected smoothness channel kept on unity-mask, got %+v", report2)
	}
}

func TestTexUnpackChannelsSubsetAndMRA(t *testing.T) {
	src := tunpSolidImage(4, 4, color.NRGBA{R: 15, G: 95, B: 175, A: 255})

	// Subset "rg" writes only R and G.
	opts := DefaultTexUnpackOptions()
	opts.Preset = TexUnpackPresetMRA
	opts.Channels = "rg"
	maps, report, err := TexUnpack(src, opts)
	if err != nil {
		t.Fatalf("TexUnpack rg: %v", err)
	}
	if report.WrittenCount != 2 || len(maps) != 2 {
		t.Fatalf("expected 2 channels, got %+v", report)
	}
	if report.Channels[0].Role != "metallic" || report.Channels[1].Role != "roughness" {
		t.Fatalf("unexpected MRA roles: %+v", report.Channels)
	}
	if maps["metallic"].NRGBAAt(0, 0).R != 15 || maps["roughness"].NRGBAAt(0, 0).R != 95 {
		t.Fatalf("unexpected MRA pixel values")
	}

	// Explicitly requesting "a" overrides SkipOpaqueAlpha.
	optsA := DefaultTexUnpackOptions()
	optsA.Channels = "a"
	mapsA, reportA, err := TexUnpack(src, optsA)
	if err != nil {
		t.Fatalf("TexUnpack explicit a: %v", err)
	}
	if reportA.WrittenCount != 1 || mapsA["a"].NRGBAAt(0, 0).R != 255 {
		t.Fatalf("expected explicit alpha channel, got %+v", reportA)
	}
}

func TestTexUnpackDeterministic(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 12, 10))
	for y := range 10 {
		for x := range 12 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 19) % 256),
				G: uint8((y * 23) % 256),
				B: uint8(((x + y) * 17) % 256),
				A: uint8(200 + (x % 50)),
			})
		}
	}
	opts := DefaultTexUnpackOptions()
	opts.Preset = TexUnpackPresetORM
	opts.Invert = "g"

	m1, r1, err := TexUnpack(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	m2, r2, err := TexUnpack(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if r1.WrittenCount != r2.WrittenCount {
		t.Fatalf("written count mismatch: %d vs %d", r1.WrittenCount, r2.WrittenCount)
	}
	for role, img1 := range m1 {
		img2 := m2[role]
		if !bytes.Equal(img1.Pix, img2.Pix) {
			t.Fatalf("non-deterministic output for role %q", role)
		}
	}
}

func TestTexUnpackErrors(t *testing.T) {
	valid := tunpSolidImage(4, 4, color.NRGBA{R: 1, G: 2, B: 3, A: 255})

	if _, _, err := TexUnpack(nil, DefaultTexUnpackOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexUnpack(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexUnpackOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexUnpackOptions{
		{Preset: "unknown"},
		{Preset: "rgba", Channels: "rgbx"},
		{Preset: "rgba", Invert: "z"},
		{Preset: "rgba", Prefix: "../../escape"},
		{Preset: "rgba", Prefix: "sub/dir"},
	}
	for _, o := range badOpts {
		if _, _, err := TexUnpack(valid, o); err == nil {
			t.Fatalf("expected error for invalid opts %+v", o)
		}
	}

	if _, err := TexUnpackFile("", t.TempDir(), DefaultTexUnpackOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexUnpackFile("in.png", "", DefaultTexUnpackOptions()); err == nil {
		t.Fatalf("expected error for empty outDir")
	}
}
