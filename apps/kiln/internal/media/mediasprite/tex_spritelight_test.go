package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
)

// tslDisc draws an opaque disc of radius r centred at (cx, cy) on a transparent w x h image.
func tslDisc(w, h int, cx, cy, r float64, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy <= r*r {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

func tslRun(t *testing.T, src image.Image, opts TexSpriteLightOptions) *TexSpriteLightMaps {
	t.Helper()
	maps, _, err := TexSpriteLight(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	return maps
}

func tslNormal(img *image.NRGBA, x, y int) (nx, ny, nz float64) {
	c := img.NRGBAAt(x, y)
	return float64(c.R)/127.5 - 1, float64(c.G)/127.5 - 1, float64(c.B)/127.5 - 1
}

func TestTexSpriteLightDiscNormals(t *testing.T) {
	const size, r = 48, 18.0
	src := tslDisc(size, size, 24, 24, r, color.NRGBA{200, 120, 60, 255})
	opts := DefaultTexSpriteLightOptions()
	opts.Bevel = 5
	maps, report, err := TexSpriteLight(src, opts)
	if err != nil {
		t.Fatal(err)
	}

	// Beyond the bevel the disc is a plateau: flat normals and nothing occludes it.
	for y := 16; y < 32; y++ {
		for x := 16; x < 32; x++ {
			if c := maps.Normal.NRGBAAt(x, y); absDiffU8(c.R, 128) > 1 || absDiffU8(c.G, 128) > 1 || c.B < 254 {
				t.Fatalf("plateau normal at (%d,%d) = %v, want (128,128,255)", x, y, c)
			}
			if c := maps.AO.NRGBAAt(x, y); c.R != 255 {
				t.Fatalf("plateau AO at (%d,%d) = %d, want 255", x, y, c.R)
			}
		}
	}

	// Every rim pixel leans outward: OpenGL tangent space has +Y up, image rows go down.
	rim := 0
	for y := range size {
		for x := range size {
			dx, dy := float64(x)+0.5-24, float64(y)+0.5-24
			d := math.Hypot(dx, dy)
			if d > r || d < r-2 {
				continue
			}
			rim++
			nx, ny, _ := tslNormal(maps.Normal, x, y)
			if dot := (nx*dx - ny*dy) / d; dot < 0.3 {
				t.Fatalf("rim normal at (%d,%d) = (%.2f,%.2f), outward dot %.2f", x, y, nx, ny, dot)
			}
		}
	}
	if rim == 0 {
		t.Fatal("no rim pixels sampled")
	}
	if nx, _, _ := tslNormal(maps.Normal, 41, 23); nx < 0.5 {
		t.Fatalf("right rim nx = %.2f, want strongly +X", nx)
	}
	if _, ny, _ := tslNormal(maps.Normal, 23, 6); ny < 0.5 {
		t.Fatalf("top rim ny = %.2f, want strongly +Y (OpenGL)", ny)
	}

	// Outside the sprite every map is neutral.
	if c := maps.Normal.NRGBAAt(0, 0); c != (color.NRGBA{128, 128, 255, 255}) {
		t.Fatalf("outside normal = %v", c)
	}
	if c := maps.Specular.NRGBAAt(0, 0); c != (color.NRGBA{0, 0, 0, 0}) {
		t.Fatalf("outside specular = %v", c)
	}
	if report.MeanAO < 0.98 {
		t.Fatalf("convex disc mean AO = %v, want near 1", report.MeanAO)
	}
	if math.Abs(report.MaxHeight-5) > 1e-9 {
		t.Fatalf("max height = %v, want the bevel's 5", report.MaxHeight)
	}
}

func TestTexSpriteLightFlipY(t *testing.T) {
	src := tslDisc(32, 32, 16, 16, 12, color.NRGBA{255, 255, 255, 255})
	opts := DefaultTexSpriteLightOptions()
	gl := tslRun(t, src, opts)
	opts.FlipY = true
	dx := tslRun(t, src, opts)
	for y := range 32 {
		for x := range 32 {
			a, b := gl.Normal.NRGBAAt(x, y), dx.Normal.NRGBAAt(x, y)
			if a.R != b.R || a.B != b.B || absDiffU8(b.G, 255-a.G) > 1 {
				t.Fatalf("(%d,%d): OpenGL %v, DirectX %v; want only green mirrored", x, y, a, b)
			}
		}
	}
	if !bytes.Equal(gl.AO.Pix, dx.AO.Pix) {
		t.Fatal("-directx changed the AO")
	}
}

func TestTexSpriteLightFramesDoNotBleed(t *testing.T) {
	// Frame A is a disc touching nothing; frame B, right beside it, is solid and busy up to the shared border.
	const fw, fh = 32, 32
	a := tslDisc(fw, fh, 16, 16, 15, color.NRGBA{90, 160, 220, 255})
	sheet := image.NewNRGBA(image.Rect(0, 0, 2*fw, fh))
	for y := range fh {
		for x := range fw {
			sheet.SetNRGBA(x, y, a.NRGBAAt(x, y))
			v := uint8((x*37 + y*91) % 256)
			sheet.SetNRGBA(fw+x, y, color.NRGBA{v, 255 - v, v / 2, 255})
		}
	}
	// A pixel of A on the border, so the sheet without frames reaches B from it.
	sheet.SetNRGBA(fw-1, 16, color.NRGBA{255, 255, 255, 255})
	a.SetNRGBA(fw-1, 16, color.NRGBA{255, 255, 255, 255})

	opts := DefaultTexSpriteLightOptions()
	opts.Relief = 3
	alone := tslRun(t, a, opts)
	opts.Frames = []image.Rectangle{image.Rect(0, 0, fw, fh), image.Rect(fw, 0, 2*fw, fh)}
	framed := tslRun(t, sheet, opts)
	opts.Frames = nil
	whole := tslRun(t, sheet, opts)

	crop := func(img *image.NRGBA) []byte {
		var pix []byte
		for y := range fh {
			pix = append(pix, img.Pix[y*img.Stride:y*img.Stride+fw*4]...)
		}
		return pix
	}
	for _, m := range []struct {
		name          string
		alone, framed *image.NRGBA
	}{
		{"normal", alone.Normal, framed.Normal},
		{"specular", alone.Specular, framed.Specular},
		{"roughness", alone.Roughness, framed.Roughness},
		{"ao", alone.AO, framed.AO},
	} {
		if !bytes.Equal(crop(m.alone), crop(m.framed)) {
			t.Fatalf("%s: frame A on the sheet differs from frame A alone", m.name)
		}
	}
	if bytes.Equal(crop(alone.Normal), crop(whole.Normal)) {
		t.Fatal("without frames the sheet should reach across the frame border; the test sees no bleed to prevent")
	}
}

func TestTexSpriteLightReliefOnlyWhereDetailed(t *testing.T) {
	// A square whose left half is one flat colour and right half vertical stripes.
	src := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	for y := 4; y < 28; y++ {
		for x := 4; x < 44; x++ {
			c := color.NRGBA{120, 120, 120, 255}
			if x >= 24 && x%4 < 2 {
				c = color.NRGBA{230, 230, 230, 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	opts := DefaultTexSpriteLightOptions()
	opts.Bevel = 3
	plain := tslRun(t, src, opts)
	opts.Relief = 4
	relief := tslRun(t, src, opts)

	for y := 10; y < 22; y++ {
		for x := 8; x <= 16; x++ {
			if plain.Normal.NRGBAAt(x, y) != relief.Normal.NRGBAAt(x, y) {
				t.Fatalf("flat-coloured pixel (%d,%d) changed with -relief", x, y)
			}
		}
	}
	changed := 0
	for y := 10; y < 22; y++ {
		for x := 28; x < 40; x++ {
			if absDiffU8(plain.Normal.NRGBAAt(x, y).R, relief.Normal.NRGBAAt(x, y).R) > 20 {
				changed++
			}
		}
	}
	if changed < 12*12/2 {
		t.Fatalf("only %d striped pixels gained relief", changed)
	}
	for _, p := range []image.Point{{0, 0}, {2, 16}, {46, 30}} {
		if plain.Normal.NRGBAAt(p.X, p.Y) != relief.Normal.NRGBAAt(p.X, p.Y) {
			t.Fatalf("transparent pixel %v changed with -relief", p)
		}
	}
}

func TestTexSpriteLightHeightMaskCarvesOcclusion(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	mask := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			src.SetNRGBA(x, y, color.NRGBA{200, 200, 200, 255})
			mask.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
			if x >= 14 && x < 18 && y >= 14 && y < 18 {
				mask.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	opts := DefaultTexSpriteLightOptions()
	opts.Mask = mask
	opts.MaskStrength = -4
	maps := tslRun(t, src, opts)
	if ao := maps.AO.NRGBAAt(15, 15).R; ao > 200 {
		t.Fatalf("pit AO = %d, want occluded", ao)
	}
	if ao := maps.AO.NRGBAAt(8, 8).R; ao != 255 {
		t.Fatalf("plateau AO = %d, want 255", ao)
	}
	if r := maps.Roughness.NRGBAAt(15, 15).R; r <= maps.Roughness.NRGBAAt(8, 8).R {
		t.Fatalf("pit roughness %d not above plateau's", r)
	}
	// The pit's left wall faces +X.
	if nx, _, _ := tslNormal(maps.Normal, 13, 15); nx < 0.3 {
		t.Fatalf("pit wall nx = %.2f, want facing +X", nx)
	}

	opts.Mask = image.NewNRGBA(image.Rect(0, 0, 8, 8))
	if _, _, err := TexSpriteLight(src, opts); err == nil {
		t.Fatal("a height mask of another size was accepted")
	}
}

func TestTexSpriteLightProfiles(t *testing.T) {
	src := tslDisc(48, 48, 24, 24, 20, color.NRGBA{255, 255, 255, 255})
	seen := map[string][]byte{}
	for _, p := range []string{TexSpriteLightProfileRound, TexSpriteLightProfileLinear, TexSpriteLightProfileFlatTop, TexSpriteLightProfilePillow} {
		opts := DefaultTexSpriteLightOptions()
		opts.Profile = p
		maps := tslRun(t, src, opts)
		for q, pix := range seen {
			if bytes.Equal(pix, maps.Normal.Pix) {
				t.Fatalf("profiles %s and %s give the same normals", p, q)
			}
		}
		seen[p] = maps.Normal.Pix
		// Away from the centre the pillow still slopes outward; the bevelled profiles are flat there.
		nx, _, _ := tslNormal(maps.Normal, 33, 23)
		if p == TexSpriteLightProfilePillow && nx < 0.05 {
			t.Fatalf("pillow at (33,23) nx = %.2f, want sloping outward", nx)
		}
		if p != TexSpriteLightProfilePillow && math.Abs(nx) > 0.01 {
			t.Fatalf("%s at (33,23) nx = %.2f, want flat", p, nx)
		}
	}
	opts := DefaultTexSpriteLightOptions()
	opts.Profile = "cone"
	if _, _, err := TexSpriteLight(src, opts); err == nil {
		t.Fatal("unknown profile accepted")
	}
}

func TestTexSpriteLightDeterministic(t *testing.T) {
	src := tslDisc(40, 40, 20, 20, 16, color.NRGBA{30, 200, 90, 255})
	for y := range 40 {
		for x := range 40 {
			if c := src.NRGBAAt(x, y); c.A != 0 {
				src.SetNRGBA(x, y, color.NRGBA{uint8(x * 6), uint8(y * 6), 90, 255})
			}
		}
	}
	opts := DefaultTexSpriteLightOptions()
	opts.Relief = 2
	a := tslRun(t, src, opts)
	b := tslRun(t, src, opts)
	for _, pair := range [][2]*image.NRGBA{{a.Normal, b.Normal}, {a.Specular, b.Specular}, {a.Roughness, b.Roughness}, {a.AO, b.AO}, {a.Height, b.Height}} {
		if !bytes.Equal(pair[0].Pix, pair[1].Pix) {
			t.Fatal("two runs differ")
		}
	}
}

func TestSpriteFrameRects(t *testing.T) {
	want := []image.Rectangle{image.Rect(0, 0, 16, 16), image.Rect(16, 0, 32, 16)}

	kiln := `{"version":1,"width":32,"height":16,"frames":[
		{"name":"a","frame":0,"x":0,"y":0,"w":16,"h":16},
		{"name":"b","frame":1,"x":16,"y":0,"w":16,"h":16},
		{"name":"b_mirror","frame":1,"x":16,"y":0,"w":16,"h":16,"flipX":true,"source":"b"}]}`
	tpHash := `{"frames":{"b":{"frame":{"x":16,"y":0,"w":16,"h":16},"rotated":false},"a":{"frame":{"x":0,"y":0,"w":16,"h":16},"rotated":false}},"meta":{"image":"s.png"}}`
	tpArray := `{"frames":[{"filename":"a","frame":{"x":0,"y":0,"w":16,"h":16}},{"filename":"b","frame":{"x":16,"y":0,"w":16,"h":16}}]}`
	unity := `{"texture":"s.png","width":32,"height":16,"origin":"bottom-left","sprites":[{"name":"a","rect":{"x":0,"y":0,"width":16,"height":16}},{"name":"b","rect":{"x":16,"y":0,"width":16,"height":16}}]}`
	for name, doc := range map[string]string{"kiln": kiln, "texturepacker hash": tpHash, "texturepacker array": tpArray, "unity": unity} {
		got, err := SpriteFrameRects([]byte(doc), 32, 16)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: frames %v, want %v", name, got, want)
		}
	}

	// kiln texatlas's own metadata, written by its encoder.
	inputs := []SpriteAtlasInput{
		{Name: "a", Image: tslDisc(10, 12, 5, 6, 4, color.NRGBA{255, 0, 0, 255})},
		{Name: "b", Image: tslDisc(14, 8, 7, 4, 3, color.NRGBA{0, 255, 0, 255})},
	}
	res, err := PackSpriteAtlas(inputs, DefaultSpriteAtlasOptions())
	if err != nil {
		t.Fatal(err)
	}
	var packed []image.Rectangle
	for _, e := range res.Entries {
		packed = append(packed, image.Rect(e.Frame.X, e.Frame.Y, e.Frame.X+e.Frame.W, e.Frame.Y+e.Frame.H))
	}
	for _, format := range []string{SpriteAtlasFormatJSON, SpriteAtlasFormatPhaser, SpriteAtlasFormatUnity} {
		doc, _, err := EncodeSpriteAtlasMetadata(res, format, "atlas.png")
		if err != nil {
			t.Fatal(err)
		}
		got, err := SpriteFrameRects(doc, res.Width, res.Height)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		slices.SortFunc(got, tslRectCmp)
		sorted := slices.Clone(packed)
		slices.SortFunc(sorted, tslRectCmp)
		if !slices.Equal(got, sorted) {
			t.Fatalf("%s: frames %v, want %v", format, got, sorted)
		}
	}

	for name, doc := range map[string]string{
		"rotated": `{"frames":{"a":{"frame":{"x":0,"y":0,"w":16,"h":16},"rotated":true}}}`,
		"overlap": `{"frames":[{"frame":{"x":0,"y":0,"w":16,"h":16}},{"frame":{"x":8,"y":0,"w":16,"h":16}}]}`,
		"outside": `{"frames":[{"frame":{"x":20,"y":0,"w":16,"h":16}}]}`,
		"empty":   `{"meta":{}}`,
	} {
		if _, err := SpriteFrameRects([]byte(doc), 32, 16); err == nil {
			t.Fatalf("%s atlas accepted", name)
		}
	}
}

func tslRectCmp(a, b image.Rectangle) int {
	if a.Min.Y != b.Min.Y {
		return a.Min.Y - b.Min.Y
	}
	return a.Min.X - b.Min.X
}

func TestSpriteAtlasFrames(t *testing.T) {
	tp := `{"frames":{"b":{"frame":{"x":16,"y":0,"w":10,"h":12},"rotated":false,"trimmed":true,"spriteSourceSize":{"x":3,"y":2,"w":10,"h":12},"sourceSize":{"w":16,"h":16},"pivot":{"x":0.5,"y":1}},
		"a":{"frame":{"x":0,"y":0,"w":16,"h":16},"rotated":false,"spriteSourceSize":{"x":0,"y":0,"w":16,"h":16},"sourceSize":{"w":16,"h":16}}}}`
	kiln := `{"version":1,"width":32,"height":16,"cellWidth":16,"cellHeight":16,"trimmed":true,"frames":[
		{"name":"a","frame":0,"x":0,"y":0,"w":16,"h":16,"pivotX":0.5,"pivotY":0.5,"trim":[0,0,16,16]},
		{"name":"b","frame":1,"x":16,"y":0,"w":10,"h":12,"pivotX":0.5,"pivotY":1,"trim":[3,2,10,12]}]}`
	want := []SpriteAtlasFrame{
		{Name: "a", Rect: image.Rect(0, 0, 16, 16), SourceW: 16, SourceH: 16},
		{Name: "b", Rect: image.Rect(16, 0, 26, 12), OffsetX: 3, OffsetY: 2, SourceW: 16, SourceH: 16, PivotX: 0.5, PivotY: 1, HasPivot: true},
	}
	got, err := SpriteAtlasFrames([]byte(tp), 32, 16)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("texturepacker: %+v %v", got, err)
	}
	want[0].PivotX, want[0].PivotY, want[0].HasPivot = 0.5, 0.5, true
	if got, err := SpriteAtlasFrames([]byte(kiln), 32, 16); err != nil || !slices.Equal(got, want) {
		t.Fatalf("kiln: %+v %v", got, err)
	}
	// kiln texatlas's unity metadata: the sprite is its rectangle, the pivot a fraction of it from the bottom left.
	unity := `{"texture":"s.png","width":32,"height":16,"origin":"bottom-left","sprites":[{"name":"a","rect":{"x":0,"y":4,"width":16,"height":12},"pivot":{"x":0.25,"y":0}}]}`
	got, err = SpriteAtlasFrames([]byte(unity), 32, 16)
	if err != nil || len(got) != 1 || got[0] != (SpriteAtlasFrame{Name: "a", Rect: image.Rect(0, 0, 16, 12), SourceW: 16, SourceH: 12, PivotX: 0.25, PivotY: 1, HasPivot: true}) {
		t.Fatalf("unity: %+v %v", got, err)
	}
}
