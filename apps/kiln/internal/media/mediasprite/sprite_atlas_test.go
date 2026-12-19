package mediasprite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

func makeSolidSprite(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func makePaddedSprite(srcW, srcH, padL, padT, innerW, innerH int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, srcW, srcH))
	for y := padT; y < padT+innerH; y++ {
		for x := padL; x < padL+innerW; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func isPowerOfTwo(n int) bool {
	return n > 0 && (n&(n-1)) == 0
}

func TestPackSpriteAtlasZeroOverlapMixedSizes(t *testing.T) {
	dims := [][2]int{
		{64, 64}, {32, 96}, {120, 40}, {48, 48},
		{24, 24}, {80, 30}, {16, 64}, {55, 70},
		{90, 90}, {18, 22}, {44, 28}, {36, 52},
		{100, 20}, {12, 12},
	}
	inputs := make([]SpriteAtlasInput, len(dims))
	for i, d := range dims {
		c := color.NRGBA{
			R: uint8(40 + i*15),
			G: uint8(80 + i*11),
			B: uint8(120 + i*7),
			A: 255,
		}
		inputs[i] = SpriteAtlasInput{
			Name:  fmt.Sprintf("sprite_%02d", i),
			Image: makeSolidSprite(d[0], d[1], c),
		}
	}

	opts := DefaultSpriteAtlasOptions()
	res, err := PackSpriteAtlas(inputs, opts)
	if err != nil {
		t.Fatalf("PackSpriteAtlas failed: %v", err)
	}
	if len(res.Entries) != len(inputs) {
		t.Fatalf("got %d entries, want %d", len(res.Entries), len(inputs))
	}
	if !isPowerOfTwo(res.Width) || !isPowerOfTwo(res.Height) {
		t.Fatalf("expected power-of-two atlas dimensions, got %dx%d", res.Width, res.Height)
	}
	if res.Efficiency <= 0 || res.Efficiency > 100 {
		t.Fatalf("unexpected packing efficiency: %v", res.Efficiency)
	}

	// Verify all frames + extruded regions are in bounds and pairwise disjoint with >= Pad separation.
	for i, a := range res.Entries {
		ax0 := a.Frame.X - opts.Extrude
		ay0 := a.Frame.Y - opts.Extrude
		ax1 := a.Frame.X + a.Frame.W + opts.Extrude
		ay1 := a.Frame.Y + a.Frame.H + opts.Extrude
		if ax0 < 0 || ay0 < 0 || ax1 > res.Width || ay1 > res.Height {
			t.Fatalf("entry %q extruded rect [%d,%d,%d,%d] out of atlas bounds %dx%d",
				a.Name, ax0, ay0, ax1, ay1, res.Width, res.Height)
		}
		for j := i + 1; j < len(res.Entries); j++ {
			b := res.Entries[j]
			bx0 := b.Frame.X - opts.Extrude
			by0 := b.Frame.Y - opts.Extrude
			bx1 := b.Frame.X + b.Frame.W + opts.Extrude
			by1 := b.Frame.Y + b.Frame.H + opts.Extrude
			// Expand A by opts.Pad on right/bottom (or check separation >= opts.Pad on at least one axis).
			sepX := max(bx0-ax1, ax0-bx1)
			sepY := max(by0-ay1, ay0-by1)
			if sepX < opts.Pad && sepY < opts.Pad {
				t.Fatalf("entries %q and %q overlap or violate pad=%d (sepX=%d, sepY=%d)",
					a.Name, b.Name, opts.Pad, sepX, sepY)
			}
		}
	}
}

func TestPackSpriteAtlasTrimPreservesOffsetsAndSavesArea(t *testing.T) {
	// 64x64 sprites with only a 20x16 opaque region offset at (14, 22).
	inputs := []SpriteAtlasInput{
		{Name: "icon_a", Image: makePaddedSprite(64, 64, 14, 22, 20, 16, color.NRGBA{R: 255, G: 0, B: 0, A: 255})},
		{Name: "icon_b", Image: makePaddedSprite(64, 64, 4, 8, 12, 18, color.NRGBA{R: 0, G: 255, B: 0, A: 255})},
		{Name: "empty", Image: image.NewNRGBA(image.Rect(0, 0, 32, 32))},
	}

	resTrim, err := PackSpriteAtlas(inputs, SpriteAtlasOptions{
		MaxSize: 512,
		Pad:     2,
		Extrude: 1,
		Trim:    true,
		Pow2:    true,
	})
	if err != nil {
		t.Fatalf("PackSpriteAtlas(trim=true) failed: %v", err)
	}

	resNoTrim, err := PackSpriteAtlas(inputs, SpriteAtlasOptions{
		MaxSize: 512,
		Pad:     2,
		Extrude: 1,
		Trim:    false,
		Pow2:    true,
	})
	if err != nil {
		t.Fatalf("PackSpriteAtlas(trim=false) failed: %v", err)
	}

	if resTrim.Width*resTrim.Height >= resNoTrim.Width*resNoTrim.Height {
		t.Fatalf("expected trimmed atlas (%dx%d) to use strictly less area than untrimmed (%dx%d)",
			resTrim.Width, resTrim.Height, resNoTrim.Width, resNoTrim.Height)
	}
	if resTrim.TrimSavedPct <= 80 {
		t.Fatalf("expected high trim savings, got %.2f%%", resTrim.TrimSavedPct)
	}

	byName := map[string]SpriteAtlasEntry{}
	for _, e := range resTrim.Entries {
		byName[e.Name] = e
	}
	a := byName["icon_a"]
	if !a.Trimmed {
		t.Fatalf("expected icon_a to be trimmed")
	}
	if a.SourceSize != (SpriteSize{W: 64, H: 64}) {
		t.Fatalf("icon_a SourceSize = %+v, want {64 64}", a.SourceSize)
	}
	if a.SpriteSourceSize != (SpriteRect{X: 14, Y: 22, W: 20, H: 16}) {
		t.Fatalf("icon_a SpriteSourceSize = %+v, want {14 22 20 16}", a.SpriteSourceSize)
	}
	if a.Frame.W != 20 || a.Frame.H != 16 {
		t.Fatalf("icon_a Frame size = %dx%d, want 20x16", a.Frame.W, a.Frame.H)
	}

	emp := byName["empty"]
	if !emp.Trimmed || emp.Frame.W != 1 || emp.Frame.H != 1 || emp.SourceSize != (SpriteSize{W: 32, H: 32}) {
		t.Fatalf("unexpected empty sprite entry: %+v", emp)
	}
}

func TestPackSpriteAtlasExtrudeCopiesEdgeAndCornerPixels(t *testing.T) {
	// 4x4 sprite with distinct corner and edge colors.
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(10 + x*60),
				G: uint8(20 + y*60),
				B: 200,
				A: 255,
			})
		}
	}

	const extrude = 2
	res, err := PackSpriteAtlas([]SpriteAtlasInput{{Name: "tile", Image: img}}, SpriteAtlasOptions{
		MaxSize: 64,
		Pad:     2,
		Extrude: extrude,
		Trim:    false,
		Pow2:    false,
	})
	if err != nil {
		t.Fatalf("PackSpriteAtlas failed: %v", err)
	}
	f := res.Entries[0].Frame
	if f.X != extrude || f.Y != extrude || f.W != 4 || f.H != 4 {
		t.Fatalf("unexpected frame %+v", f)
	}

	// Verify interior pixels match exactly.
	for y := range 4 {
		for x := range 4 {
			got := res.Image.NRGBAAt(f.X+x, f.Y+y)
			want := img.NRGBAAt(x, y)
			if got != want {
				t.Fatalf("interior (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}

	// Verify top, bottom, left, right extruded strips and corners.
	for e := 1; e <= extrude; e++ {
		for x := range 4 {
			if got, want := res.Image.NRGBAAt(f.X+x, f.Y-e), img.NRGBAAt(x, 0); got != want {
				t.Fatalf("top extrude (x=%d,e=%d) = %v, want %v", x, e, got, want)
			}
			if got, want := res.Image.NRGBAAt(f.X+x, f.Y+3+e), img.NRGBAAt(x, 3); got != want {
				t.Fatalf("bottom extrude (x=%d,e=%d) = %v, want %v", x, e, got, want)
			}
		}
		for y := range 4 {
			if got, want := res.Image.NRGBAAt(f.X-e, f.Y+y), img.NRGBAAt(0, y); got != want {
				t.Fatalf("left extrude (y=%d,e=%d) = %v, want %v", y, e, got, want)
			}
			if got, want := res.Image.NRGBAAt(f.X+3+e, f.Y+y), img.NRGBAAt(3, y); got != want {
				t.Fatalf("right extrude (y=%d,e=%d) = %v, want %v", y, e, got, want)
			}
		}
		// 4 corners
		if got, want := res.Image.NRGBAAt(f.X-e, f.Y-e), img.NRGBAAt(0, 0); got != want {
			t.Fatalf("top-left corner extrude = %v, want %v", got, want)
		}
		if got, want := res.Image.NRGBAAt(f.X+3+e, f.Y-e), img.NRGBAAt(3, 0); got != want {
			t.Fatalf("top-right corner extrude = %v, want %v", got, want)
		}
		if got, want := res.Image.NRGBAAt(f.X-e, f.Y+3+e), img.NRGBAAt(0, 3); got != want {
			t.Fatalf("bottom-left corner extrude = %v, want %v", got, want)
		}
		if got, want := res.Image.NRGBAAt(f.X+3+e, f.Y+3+e), img.NRGBAAt(3, 3); got != want {
			t.Fatalf("bottom-right corner extrude = %v, want %v", got, want)
		}
	}
}

func TestPackSpriteAtlasPow2VsTight(t *testing.T) {
	inputs := []SpriteAtlasInput{
		{Name: "a", Image: makeSolidSprite(30, 30, color.NRGBA{R: 255, A: 255})},
		{Name: "b", Image: makeSolidSprite(30, 30, color.NRGBA{G: 255, A: 255})},
	}
	resPow2, err := PackSpriteAtlas(inputs, SpriteAtlasOptions{MaxSize: 256, Pad: 2, Extrude: 1, Trim: false, Pow2: true})
	if err != nil {
		t.Fatalf("pow2 failed: %v", err)
	}
	if !isPowerOfTwo(resPow2.Width) || !isPowerOfTwo(resPow2.Height) {
		t.Fatalf("expected pow2 dims, got %dx%d", resPow2.Width, resPow2.Height)
	}
	// Two 32x32 extruded sprites + 2px pad = 66x32 -> pow2 should pick 128x32 (area 4096) or 64x64 (area 4096, prefers square 64x64!).
	if resPow2.Width*resPow2.Height > 128*64 {
		t.Fatalf("unexpectedly large pow2 atlas: %dx%d", resPow2.Width, resPow2.Height)
	}

	resTight, err := PackSpriteAtlas(inputs, SpriteAtlasOptions{MaxSize: 256, Pad: 2, Extrude: 1, Trim: false, Pow2: false})
	if err != nil {
		t.Fatalf("tight failed: %v", err)
	}
	if resTight.Width*resTight.Height >= resPow2.Width*resPow2.Height {
		t.Fatalf("expected tight atlas (%dx%d) smaller than pow2 (%dx%d)",
			resTight.Width, resTight.Height, resPow2.Width, resPow2.Height)
	}
}

func TestPackSpriteAtlasOverflowError(t *testing.T) {
	inputs := []SpriteAtlasInput{
		{Name: "a", Image: makeSolidSprite(40, 40, color.NRGBA{R: 255, A: 255})},
		{Name: "b", Image: makeSolidSprite(40, 40, color.NRGBA{G: 255, A: 255})},
		{Name: "c", Image: makeSolidSprite(40, 40, color.NRGBA{B: 255, A: 255})},
	}
	if _, err := PackSpriteAtlas(inputs, SpriteAtlasOptions{MaxSize: 64, Pad: 2, Extrude: 1, Trim: false, Pow2: true}); err == nil {
		t.Fatalf("expected overflow error when sprites exceed max-size 64")
	}

	// Single sprite larger than max-size
	big := []SpriteAtlasInput{{Name: "huge", Image: makeSolidSprite(70, 20, color.NRGBA{R: 255, A: 255})}}
	if _, err := PackSpriteAtlas(big, SpriteAtlasOptions{MaxSize: 64, Pad: 0, Extrude: 0, Trim: false, Pow2: true}); err == nil {
		t.Fatalf("expected overflow error for single oversized sprite")
	}
}

func TestEncodeSpriteAtlasMetadataAllFormats(t *testing.T) {
	inputs := []SpriteAtlasInput{
		{Name: "potion", Image: makePaddedSprite(64, 64, 8, 12, 24, 32, color.NRGBA{R: 220, G: 40, B: 80, A: 255})},
		{Name: "sword", Image: makeSolidSprite(32, 48, color.NRGBA{R: 180, G: 200, B: 220, A: 255})},
	}
	res, err := PackSpriteAtlas(inputs, SpriteAtlasOptions{MaxSize: 256, Pad: 2, Extrude: 1, Trim: true, Pow2: true})
	if err != nil {
		t.Fatalf("PackSpriteAtlas failed: %v", err)
	}

	// 1. JSON format
	jsonBytes, ext, err := EncodeSpriteAtlasMetadata(res, SpriteAtlasFormatJSON, "ui.png")
	if err != nil || ext != ".json" {
		t.Fatalf("json format failed: ext=%q err=%v", ext, err)
	}
	var jsonDoc struct {
		Image      string             `json:"image"`
		Width      int                `json:"width"`
		Height     int                `json:"height"`
		Efficiency float64            `json:"efficiency"`
		Sprites    []SpriteAtlasEntry `json:"sprites"`
	}
	if err := json.Unmarshal(jsonBytes, &jsonDoc); err != nil {
		t.Fatalf("unmarshal json format: %v", err)
	}
	if jsonDoc.Image != "ui.png" || jsonDoc.Width != res.Width || jsonDoc.Height != res.Height || len(jsonDoc.Sprites) != 2 {
		t.Fatalf("unexpected json manifest: %+v", jsonDoc)
	}
	for _, s := range jsonDoc.Sprites {
		if s.UV[0] < 0 || s.UV[1] < 0 || s.UV[2] > 1 || s.UV[3] > 1 || s.UV[2] <= s.UV[0] || s.UV[3] <= s.UV[1] {
			t.Fatalf("invalid normalized UV for %q: %v", s.Name, s.UV)
		}
	}

	// 2. Phaser (TexturePacker JSON Hash) format
	phaserBytes, ext, err := EncodeSpriteAtlasMetadata(res, SpriteAtlasFormatPhaser, "ui.png")
	if err != nil || ext != ".json" {
		t.Fatalf("phaser format failed: ext=%q err=%v", ext, err)
	}
	var phaserDoc struct {
		Frames map[string]struct {
			Frame            SpriteRect `json:"frame"`
			Trimmed          bool       `json:"trimmed"`
			SpriteSourceSize SpriteRect `json:"spriteSourceSize"`
			SourceSize       SpriteSize `json:"sourceSize"`
		} `json:"frames"`
		Meta struct {
			Image string     `json:"image"`
			Size  SpriteSize `json:"size"`
			Scale string     `json:"scale"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(phaserBytes, &phaserDoc); err != nil {
		t.Fatalf("unmarshal phaser format: %v", err)
	}
	if phaserDoc.Meta.Image != "ui.png" || phaserDoc.Meta.Size.W != res.Width || phaserDoc.Meta.Scale != "1" {
		t.Fatalf("unexpected phaser meta: %+v", phaserDoc.Meta)
	}
	if _, ok := phaserDoc.Frames["potion"]; !ok {
		t.Fatalf("phaser frames missing potion")
	}
	if !phaserDoc.Frames["potion"].Trimmed {
		t.Fatalf("expected potion trimmed=true in phaser format")
	}

	// 3. Godot .tres format
	godotBytes, ext, err := EncodeSpriteAtlasMetadata(res, SpriteAtlasFormatGodot, "ui.png")
	if err != nil || ext != ".tres" {
		t.Fatalf("godot format failed: ext=%q err=%v", ext, err)
	}
	godotText := string(godotBytes)
	for _, needle := range []string{
		`[gd_resource type="SpriteFrames"`,
		`path="res://ui.png"`,
		`[sub_resource type="AtlasTexture"`,
		`region = Rect2(`,
		`margin = Rect2(8, 12, 40, 32)`,
	} {
		if !strings.Contains(godotText, needle) {
			t.Fatalf("godot .tres missing %q:\n%s", needle, godotText)
		}
	}

	// 4. Unity format (bottom-left Y-up origin)
	unityBytes, ext, err := EncodeSpriteAtlasMetadata(res, SpriteAtlasFormatUnity, "ui.png")
	if err != nil || ext != ".json" {
		t.Fatalf("unity format failed: ext=%q err=%v", ext, err)
	}
	var unityDoc struct {
		Texture string `json:"texture"`
		Width   int    `json:"width"`
		Height  int    `json:"height"`
		Origin  string `json:"origin"`
		Sprites []struct {
			Name  string `json:"name"`
			Rect  struct{ X, Y, Width, Height int }
			Pivot struct{ X, Y float64 }
		} `json:"sprites"`
	}
	if err := json.Unmarshal(unityBytes, &unityDoc); err != nil {
		t.Fatalf("unmarshal unity format: %v", err)
	}
	if unityDoc.Origin != "bottom-left" || unityDoc.Texture != "ui.png" || len(unityDoc.Sprites) != 2 {
		t.Fatalf("unexpected unity manifest: %+v", unityDoc)
	}
	for i, us := range unityDoc.Sprites {
		e := res.Entries[i]
		wantY := res.Height - (e.Frame.Y + e.Frame.H)
		if us.Rect.X != e.Frame.X || us.Rect.Y != wantY || us.Rect.Width != e.Frame.W || us.Rect.Height != e.Frame.H {
			t.Fatalf("unity rect for %q = %+v, want x=%d y=%d w=%d h=%d", us.Name, us.Rect, e.Frame.X, wantY, e.Frame.W, e.Frame.H)
		}
		if us.Name == "sword" && (math.Abs(us.Pivot.X-0.5) > 1e-6 || math.Abs(us.Pivot.Y-0.5) > 1e-6) {
			t.Fatalf("untrimmed sword should have center pivot (0.5, 0.5), got %+v", us.Pivot)
		}
	}
}

func TestPackSpriteAtlasDeterminismAcrossInputOrders(t *testing.T) {
	a := SpriteAtlasInput{Name: "alpha", Image: makeSolidSprite(24, 36, color.NRGBA{R: 255, G: 0, B: 0, A: 255})}
	b := SpriteAtlasInput{Name: "beta", Image: makePaddedSprite(48, 48, 6, 4, 28, 30, color.NRGBA{R: 0, G: 255, B: 0, A: 255})}
	c := SpriteAtlasInput{Name: "gamma", Image: makeSolidSprite(40, 16, color.NRGBA{R: 0, G: 0, B: 255, A: 255})}
	d := SpriteAtlasInput{Name: "delta", Image: makeSolidSprite(24, 36, color.NRGBA{R: 255, G: 255, B: 0, A: 255})}

	opts := DefaultSpriteAtlasOptions()
	res1, err := PackSpriteAtlas([]SpriteAtlasInput{a, b, c, d}, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	res2, err := PackSpriteAtlas([]SpriteAtlasInput{d, c, b, a}, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}

	if res1.Width != res2.Width || res1.Height != res2.Height {
		t.Fatalf("dimensions differ: %dx%d vs %dx%d", res1.Width, res1.Height, res2.Width, res2.Height)
	}
	if !bytes.Equal(res1.Image.Pix, res2.Image.Pix) {
		t.Fatalf("packed atlas pixels are not deterministic across input orderings")
	}

	for _, format := range []string{SpriteAtlasFormatJSON, SpriteAtlasFormatPhaser, SpriteAtlasFormatGodot, SpriteAtlasFormatUnity} {
		m1, _, err1 := EncodeSpriteAtlasMetadata(res1, format, "atlas.png")
		m2, _, err2 := EncodeSpriteAtlasMetadata(res2, format, "atlas.png")
		if err1 != nil || err2 != nil {
			t.Fatalf("format %s encode errors: %v, %v", format, err1, err2)
		}
		if !bytes.Equal(m1, m2) {
			t.Fatalf("metadata for format %s is not deterministic", format)
		}
	}
}
