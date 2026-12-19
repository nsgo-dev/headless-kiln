package mediasprite

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// patternSprite is a w x h sprite inside a transparent border of pad pixels whose every pixel differs, so a turned or mirrored copy never matches it.
func patternSprite(w, h, pad int, seed uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w+2*pad, h+2*pad))
	for y := range h {
		for x := range w {
			img.SetNRGBA(pad+x, pad+y, color.NRGBA{R: uint8(x*9) + seed, G: uint8(y*13) + seed, B: uint8(x*y) ^ seed, A: 128 + uint8((x*3+y*5)%128)})
		}
	}
	return img
}

// checkAtlasPixels asserts every entry of res stores its input's trimmed pixels, turned back from res.Rotation when rotated, and that no two packed rectangles overlap.
func checkAtlasPixels(t *testing.T, res *SpriteAtlasResult, inputs []SpriteAtlasInput) {
	t.Helper()
	src := make(map[string]*image.NRGBA, len(inputs))
	for _, in := range inputs {
		src[in.Name] = toNRGBANormalized(in.Image)
	}
	var rects []image.Rectangle
	for _, e := range res.Entries {
		fp := e.Footprint()
		r := image.Rect(fp.X, fp.Y, fp.X+fp.W, fp.Y+fp.H)
		if !r.In(res.Image.Rect) {
			t.Fatalf("%s footprint %v outside %v", e.Name, r, res.Image.Rect)
		}
		if e.AliasOf == "" {
			for _, o := range rects {
				if o.Overlaps(r) {
					t.Fatalf("%s footprint %v overlaps %v", e.Name, r, o)
				}
			}
			rects = append(rects, r)
		}
		var got *image.NRGBA
		if e.Rotated {
			got = UnrotateSpriteFrame(res.Image, fp.X, fp.Y, e.Frame.W, e.Frame.H, res.Rotation)
		} else {
			got = image.NewNRGBA(image.Rect(0, 0, fp.W, fp.H))
			for y := range fp.H {
				copy(got.Pix[y*got.Stride:y*got.Stride+fp.W*4], res.Image.Pix[res.Image.PixOffset(fp.X, fp.Y+y):])
			}
		}
		ss := e.SpriteSourceSize
		want := cropPixels(src[e.Name], ss)
		if ss.W != e.Frame.W || ss.H != e.Frame.H || !bytes.Equal(cropPixels(got, SpriteRect{W: ss.W, H: ss.H}), want) {
			t.Fatalf("%s (rotated %v) does not round-trip its pixels", e.Name, e.Rotated)
		}
	}
}

func barInputs() []SpriteAtlasInput {
	var in []SpriteAtlasInput
	for i := range 3 {
		in = append(in, SpriteAtlasInput{Name: fmt.Sprintf("h%d", i), Image: patternSprite(48, 10, 1, uint8(i*40))})
		in = append(in, SpriteAtlasInput{Name: fmt.Sprintf("v%d", i), Image: patternSprite(10, 48, 2, uint8(i*40+20))})
	}
	return in
}

func TestPackSpriteAtlasRotateReducesAreaAndRoundTrips(t *testing.T) {
	in := barInputs()
	for _, pow2 := range []bool{false, true} {
		for _, extrude := range []int{0, 2} {
			opts := SpriteAtlasOptions{MaxSize: 256, Pad: 1, Extrude: extrude, Trim: true, Pow2: pow2}
			plain, err := PackSpriteAtlas(in, opts)
			if err != nil {
				t.Fatal(err)
			}
			checkAtlasPixels(t, plain, in)
			for _, dir := range []SpriteRotation{SpriteRotateCW, SpriteRotateCCW} {
				opts.Rotate = dir
				turned, err := PackSpriteAtlas(in, opts)
				if err != nil {
					t.Fatal(err)
				}
				// With wide gutters the power-of-two candidates leave rotation nothing to gain; the pixels must still round-trip.
				if extrude == 0 && turned.Width*turned.Height >= plain.Width*plain.Height {
					t.Fatalf("pow2=%v extrude=%d dir=%d: rotated atlas %dx%d is not smaller than %dx%d", pow2, extrude, dir, turned.Width, turned.Height, plain.Width, plain.Height)
				}
				if !slices.ContainsFunc(turned.Entries, func(e SpriteAtlasEntry) bool { return e.Rotated }) || turned.Rotation != dir {
					t.Fatalf("dir=%d: no rotated entry or rotation %d recorded", dir, turned.Rotation)
				}
				checkAtlasPixels(t, turned, in)
			}
		}
	}
}

func TestPackSpriteAtlasRotateKeepsSquaresUpright(t *testing.T) {
	in := []SpriteAtlasInput{{Name: "a", Image: patternSprite(16, 16, 0, 1)}, {Name: "b", Image: patternSprite(16, 16, 0, 2)}}
	res, err := PackSpriteAtlas(in, SpriteAtlasOptions{MaxSize: 64, Rotate: SpriteRotateCW})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rotation != SpriteRotateNone || slices.ContainsFunc(res.Entries, func(e SpriteAtlasEntry) bool { return e.Rotated }) {
		t.Fatalf("squares were rotated: %+v", res.Entries)
	}
}

func multipackInputs() []SpriteAtlasInput {
	var in []SpriteAtlasInput
	for i := range 23 {
		w, h := 12+(i*7)%40, 10+(i*11)%36
		in = append(in, SpriteAtlasInput{Name: fmt.Sprintf("s%02d", i), Image: patternSprite(w, h, i%3, uint8(i*11))})
	}
	return in
}

func TestPackSpriteAtlasPagesSplitsDeterministically(t *testing.T) {
	in := multipackInputs()
	opts := SpriteAtlasOptions{MaxSize: 96, Pad: 2, Extrude: 1, Trim: true, Pow2: true, Rotate: SpriteRotateCW}
	if _, err := PackSpriteAtlas(in, opts); err == nil {
		t.Fatal("fixture fits one page; it must overflow to test multipack")
	}
	pages, err := PackSpriteAtlasPages(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 2 {
		t.Fatalf("got %d pages, want several", len(pages))
	}
	seen := map[string]int{}
	for i, p := range pages {
		if p.Width > opts.MaxSize || p.Height > opts.MaxSize {
			t.Fatalf("page %d is %dx%d", i, p.Width, p.Height)
		}
		checkAtlasPixels(t, p, in)
		for _, e := range p.Entries {
			seen[e.Name]++
		}
	}
	for _, s := range in {
		if seen[s.Name] != 1 {
			t.Fatalf("%s is on %d pages", s.Name, seen[s.Name])
		}
	}

	rev := slices.Clone(in)
	slices.Reverse(rev)
	again, err := PackSpriteAtlasPages(rev, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(pages) {
		t.Fatalf("reordered inputs gave %d pages, want %d", len(again), len(pages))
	}
	for i := range pages {
		if !reflect.DeepEqual(again[i].Entries, pages[i].Entries) || !bytes.Equal(again[i].Image.Pix, pages[i].Image.Pix) {
			t.Fatalf("page %d differs when the inputs are reordered", i)
		}
	}

	// Sprites that fit one page give the single atlas PackSpriteAtlas packs.
	one, err := PackSpriteAtlasPages(in[:3], opts)
	if err != nil {
		t.Fatal(err)
	}
	single, err := PackSpriteAtlas(in[:3], opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || !reflect.DeepEqual(one[0].Entries, single.Entries) || !bytes.Equal(one[0].Image.Pix, single.Image.Pix) {
		t.Fatal("one-page multipack differs from PackSpriteAtlas")
	}
}

func TestPackSpriteAtlasAliasStoresIdenticalSpritesOnce(t *testing.T) {
	shape := patternSprite(12, 9, 0, 7)
	padded := func(l, top, w, h int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range 9 {
			copy(img.Pix[img.PixOffset(l, top+y):], shape.Pix[shape.PixOffset(0, y):shape.PixOffset(12, y)])
		}
		return img
	}
	in := []SpriteAtlasInput{
		{Name: "walk_2", Image: padded(3, 4, 20, 20)},
		{Name: "walk_0", Image: padded(0, 0, 12, 9)},
		{Name: "walk_1", Image: padded(5, 1, 24, 16)},
		{Name: "other", Image: patternSprite(12, 9, 0, 8)},
	}
	opts := SpriteAtlasOptions{MaxSize: 128, Pad: 2, Extrude: 1, Trim: true}
	plain, err := PackSpriteAtlas(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Alias = true
	res, err := PackSpriteAtlas(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	checkAtlasPixels(t, res, in)
	if res.Aliases != 2 || res.PackedArea != 2*12*9 || res.Width*res.Height > plain.Width*plain.Height {
		t.Fatalf("aliases=%d packedArea=%d %dx%d (plain %dx%d)", res.Aliases, res.PackedArea, res.Width, res.Height, plain.Width, plain.Height)
	}
	byName := map[string]SpriteAtlasEntry{}
	for _, e := range res.Entries {
		byName[e.Name] = e
	}
	w0 := byName["walk_0"]
	if w0.AliasOf != "" {
		t.Fatalf("walk_0 is the first of its group by name, got aliasOf %q", w0.AliasOf)
	}
	for name, off := range map[string][2]int{"walk_1": {5, 1}, "walk_2": {3, 4}} {
		e := byName[name]
		if e.AliasOf != "walk_0" || e.Frame != w0.Frame || e.UV != w0.UV {
			t.Fatalf("%s = %+v, want an alias of walk_0 at %+v", name, e, w0.Frame)
		}
		if e.SpriteSourceSize.X != off[0] || e.SpriteSourceSize.Y != off[1] {
			t.Fatalf("%s keeps trim %+v, want offset %v", name, e.SpriteSourceSize, off)
		}
	}
	if byName["other"].AliasOf != "" || byName["other"].Frame == w0.Frame {
		t.Fatal("a different sprite was aliased")
	}
}

func TestScaleSpriteImageKeepsEdgesUndarkened(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	// The square starts on an odd pixel, so every edge pixel of the half-size sprite averages it with transparent black.
	for y := 3; y < 7; y++ {
		for x := 3; x < 7; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	half := ScaleSpriteImage(img, 0.5)
	if half.Rect.Dx() != 4 || half.Rect.Dy() != 4 {
		t.Fatalf("scaled to %v", half.Rect)
	}
	for i := 0; i < len(half.Pix); i += 4 {
		if a := half.Pix[i+3]; a > 0 && half.Pix[i] != 255 {
			t.Fatalf("pixel %d is %v: transparent black bled into the colour", i/4, half.Pix[i:i+4])
		}
	}
	if odd := ScaleSpriteImage(image.NewNRGBA(image.Rect(0, 0, 3, 1)), 0.25); odd.Rect.Dx() != 1 || odd.Rect.Dy() != 1 {
		t.Fatalf("tiny sprite scaled to %v, want at least 1x1", odd.Rect)
	}
}

// goldenAtlas is a hand-built page with a rotated, trimmed frame, an alias trimmed differently and one trimmed alike, and an upright untrimmed tile.
func goldenAtlas(rotation SpriteRotation) *SpriteAtlasResult {
	rot := rotation != SpriteRotateNone
	return &SpriteAtlasResult{
		Width: 64, Height: 32, Efficiency: 25.78, TrimSavedPct: 12.5, Trimmed: true, Pow2: true, Pad: 2, Extrude: 1,
		Rotation: rotation, Aliases: 2, Scale: 0.5,
		Entries: []SpriteAtlasEntry{
			{Name: "hero_01", Frame: SpriteRect{X: 3, Y: 3, W: 10, H: 20}, Rotated: rot, Trimmed: true, SpriteSourceSize: SpriteRect{X: 3, Y: 1, W: 10, H: 20}, SourceSize: SpriteSize{W: 16, H: 24}, UV: [4]float64{0.046875, 0.09375, 0.359375, 0.40625}},
			{Name: "hero_02", Frame: SpriteRect{X: 3, Y: 3, W: 10, H: 20}, Rotated: rot, Trimmed: true, SpriteSourceSize: SpriteRect{X: 2, Y: 2, W: 10, H: 20}, SourceSize: SpriteSize{W: 16, H: 24}, UV: [4]float64{0.046875, 0.09375, 0.359375, 0.40625}, AliasOf: "hero_01"},
			{Name: "hero_03", Frame: SpriteRect{X: 3, Y: 3, W: 10, H: 20}, Rotated: rot, Trimmed: true, SpriteSourceSize: SpriteRect{X: 3, Y: 1, W: 10, H: 20}, SourceSize: SpriteSize{W: 16, H: 24}, UV: [4]float64{0.046875, 0.09375, 0.359375, 0.40625}, AliasOf: "hero_01"},
			{Name: "tile & co", Frame: SpriteRect{X: 27, Y: 3, W: 16, H: 16}, SpriteSourceSize: SpriteRect{W: 16, H: 16}, SourceSize: SpriteSize{W: 16, H: 16}, UV: [4]float64{0.421875, 0.09375, 0.671875, 0.59375}},
		},
	}
}

func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from its golden:\n%s", name, got)
	}
}

func TestEncodeSpriteAtlasFormatGoldens(t *testing.T) {
	for _, format := range SpriteAtlasFormats {
		t.Run(format, func(t *testing.T) {
			rotation, err := SpriteAtlasFormatRotation(format)
			if err != nil {
				rotErr := checkSpriteAtlasRotation(goldenAtlas(SpriteRotateCW), format)
				if rotErr == nil {
					t.Fatalf("%s accepted rotated sprites", format)
				}
				if _, _, err := EncodeSpriteAtlasMetadata(goldenAtlas(SpriteRotateCW), format, "hud@0.5x.png"); err == nil {
					t.Fatalf("%s encoded rotated sprites", format)
				}
			} else {
				other := SpriteRotateCW + SpriteRotateCCW - rotation
				if _, _, err := EncodeSpriteAtlasMetadata(goldenAtlas(other), format, "hud@0.5x.png"); err == nil {
					t.Fatalf("%s encoded sprites rotated the other way", format)
				}
			}
			b, ext, err := EncodeSpriteAtlasMetadata(goldenAtlas(rotation), format, "hud@0.5x.png")
			if err != nil {
				t.Fatal(err)
			}
			checkGolden(t, "spriteatlas."+format+ext, b)
		})
	}
	for _, format := range []string{SpriteAtlasFormatLibGDX, SpriteAtlasFormatGodot} {
		rotation, _ := SpriteAtlasFormatRotation(format)
		second := goldenAtlas(rotation)
		second.Entries = second.Entries[3:]
		second.Entries[0].Name = "tile_7"
		b, ext, err := EncodeSpriteAtlasPages([]*SpriteAtlasResult{goldenAtlas(rotation), second}, format, []string{"hud-0.png", "hud-1.png"})
		if err != nil {
			t.Fatal(err)
		}
		checkGolden(t, "spriteatlas.pages."+format+ext, b)
	}
	if _, _, err := EncodeSpriteAtlasPages([]*SpriteAtlasResult{goldenAtlas(SpriteRotateNone)}, SpriteAtlasFormatPhaser, []string{"a.png"}); err == nil {
		t.Fatal("phaser encoded several pages in one file")
	}
}

func TestEncodeLibGDXAtlasRefusesCollidingIndexes(t *testing.T) {
	res := goldenAtlas(SpriteRotateNone)
	res.Entries[0].Name, res.Entries[1].Name = "walk_1", "walk_01"
	if _, _, err := EncodeSpriteAtlasMetadata(res, SpriteAtlasFormatLibGDX, "a.png"); err == nil || !strings.Contains(err.Error(), "walk") {
		t.Fatalf("colliding libgdx indexes: %v", err)
	}
	if _, _, err := EncodeSpriteAtlasMetadata(res, SpriteAtlasFormatSpine, "a.png"); err != nil {
		t.Fatalf("spine keeps whole names: %v", err)
	}
}

func TestSpriteAtlasFramesReadsRotatedFrames(t *testing.T) {
	in := barInputs()
	res, err := PackSpriteAtlas(in, SpriteAtlasOptions{MaxSize: 256, Pad: 1, Trim: true, Rotate: SpriteRotateCW})
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{SpriteAtlasFormatJSON, SpriteAtlasFormatPhaser} {
		data, _, err := EncodeSpriteAtlasMetadata(res, format, "a.png")
		if err != nil {
			t.Fatal(err)
		}
		frames, err := SpriteAtlasFrames(data, res.Width, res.Height)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if len(frames) != len(res.Entries) {
			t.Fatalf("%s: read %d frames, want %d", format, len(frames), len(res.Entries))
		}
		for _, f := range frames {
			i := slices.IndexFunc(res.Entries, func(e SpriteAtlasEntry) bool { return e.Name == f.Name })
			e := res.Entries[i]
			fp := e.Footprint()
			w, h := f.UprightSize()
			if f.Rotated != e.Rotated || f.Rect != image.Rect(fp.X, fp.Y, fp.X+fp.W, fp.Y+fp.H) || w != e.Frame.W || h != e.Frame.H {
				t.Fatalf("%s: %s read as %+v, want %+v", format, f.Name, f, e)
			}
			if f.OffsetX != e.SpriteSourceSize.X || f.OffsetY != e.SpriteSourceSize.Y || f.SourceW != e.SourceSize.W || f.SourceH != e.SourceSize.H {
				t.Fatalf("%s: %s trim %+v, want %+v in %+v", format, f.Name, f, e.SpriteSourceSize, e.SourceSize)
			}
		}
		if _, err := SpriteFrameRects(data, res.Width, res.Height); err == nil || !strings.Contains(err.Error(), "rotated") {
			t.Fatalf("%s: SpriteFrameRects lit rotated frames: %v", format, err)
		}
	}
}
