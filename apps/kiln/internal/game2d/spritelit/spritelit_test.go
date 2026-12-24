package spritelit

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// disc is a size x size flat grey disc and its texspritelight normal map, green down when greenDown is set.
func disc(t *testing.T, size int, greenDown bool) (*image.NRGBA, *image.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	c := float64(size) / 2
	r := c - 1
	for y := range size {
		for x := range size {
			dx, dy := float64(x)+0.5-c, float64(y)+0.5-c
			if dx*dx+dy*dy <= r*r {
				img.SetNRGBA(x, y, color.NRGBA{200, 200, 200, 255})
			}
		}
	}
	opts := mediasprite.DefaultTexSpriteLightOptions()
	opts.Bevel = float64(size) / 4
	opts.FlipY = greenDown
	maps, _, err := mediasprite.TexSpriteLight(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	return img, maps.Normal
}

// luma reads the Rec. 709 luma of the frame's pixel at sprite pixel x, y.
func luma(r Report, f Frame, x, y int) float64 {
	p := f.Image.RGBAAt(x+r.Margin, y+r.Margin)
	return 0.2126*float64(p.R) + 0.7152*float64(p.G) + 0.0722*float64(p.B)
}

func TestPreviewLightSides(t *testing.T) {
	const size = 24
	diffuse, normal := disc(t, size, true)
	opts := DefaultOptions()
	opts.Frames = 4
	// A low light, so N·L rather than the falloff's distance decides which rim is brighter: a rim facing away from it gets ambient alone.
	opts.LightZ = 4
	r, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Frames) != 6 || r.Frames[4].Kind != "ambient" || r.Frames[5].Kind != "directional" {
		t.Fatalf("frames = %+v", r.Frames)
	}
	right, top, left, bottom := r.Frames[0], r.Frames[1], r.Frames[2], r.Frames[3]
	if left.LightX >= 0 || right.LightX <= size || top.LightY >= 0 || bottom.LightY <= size {
		t.Fatalf("lights at right %v,%v top %v,%v left %v,%v bottom %v,%v", right.LightX, right.LightY, top.LightX, top.LightY, left.LightX, left.LightY, bottom.LightX, bottom.LightY)
	}
	// Rim pixels a pixel inside the disc, where the bevel leans most.
	lx, rx, ty, by, mid := 2, size-3, 2, size-3, size/2
	// A light from the left brightens left-facing normals and darkens right-facing ones: a flipped red channel swaps them.
	if a, b := luma(r, left, lx, mid), luma(r, left, rx, mid); a <= b+20 {
		t.Errorf("light from the left: left rim %.1f, right rim %.1f", a, b)
	}
	if a, b := luma(r, right, rx, mid), luma(r, right, lx, mid); a <= b+20 {
		t.Errorf("light from the right: right rim %.1f, left rim %.1f", a, b)
	}
	// A light from above brightens up-facing normals in the green-down map lights2d decodes: a flipped green channel swaps them.
	if a, b := luma(r, top, mid, ty), luma(r, top, mid, by); a <= b+20 {
		t.Errorf("light from above: top rim %.1f, bottom rim %.1f", a, b)
	}
	if a, b := luma(r, bottom, mid, by), luma(r, bottom, mid, ty); a <= b+20 {
		t.Errorf("light from below: bottom rim %.1f, top rim %.1f", a, b)
	}
	// The directional light travels down and right, so it comes from the top left.
	dir := r.Frames[5]
	if a, b := luma(r, dir, 4, 4), luma(r, dir, size-5, size-5); a <= b+20 {
		t.Errorf("directional light: top-left rim %.1f, bottom-right rim %.1f", a, b)
	}
	// Ambient alone is darker than any lit frame.
	for _, f := range r.Frames[:4] {
		if f.MeanLuma <= r.Frames[4].MeanLuma {
			t.Errorf("frame %s mean luma %v not above ambient's %v", f.Label, f.MeanLuma, r.Frames[4].MeanLuma)
		}
	}

	// The green-up map texspritelight writes by default lights the wrong vertical side in lights2d.
	_, up := disc(t, size, false)
	ru, err := Preview(diffuse, up, opts)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := luma(ru, ru.Frames[1], mid, ty), luma(ru, ru.Frames[1], mid, by); a+20 >= b {
		t.Errorf("green-up map, light from above: top rim %.1f, bottom rim %.1f; want it lit from below", a, b)
	}
}

func TestPreviewOccluderShadows(t *testing.T) {
	const size = 24
	diffuse, normal := disc(t, size, true)
	opts := DefaultOptions()
	opts.Frames = 4
	free, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	// A wall between the left light and the sprite's top half.
	opts.Occluders = []image.Rectangle{image.Rect(-2, -4, 0, size/2)}
	walled, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(walled.Occluders) != 1 || walled.Occluders[0] != [4]int{-2, -4, 2, size/2 + 4} {
		t.Fatalf("occluders = %v", walled.Occluders)
	}
	left, wallLeft := free.Frames[2], walled.Frames[2]
	// The shadowed upper left falls to ambient; the lit lower left is untouched.
	if a, b := luma(walled, wallLeft, 3, 6), luma(free, left, 3, 6); a >= b-20 {
		t.Errorf("shadowed upper left %.1f, unshadowed %.1f", a, b)
	}
	if a, b := luma(walled, wallLeft, 3, size-7), luma(free, left, 3, size-7); a != b {
		t.Errorf("lit lower left %.1f, without the wall %.1f", a, b)
	}
	if wallLeft.MeanLuma >= left.MeanLuma {
		t.Errorf("mean luma with the wall %v, without %v", wallLeft.MeanLuma, left.MeanLuma)
	}
	// The light on the right sees past the wall.
	if walled.Frames[0].MeanLuma != free.Frames[0].MeanLuma {
		t.Errorf("light from the right: mean luma %v with the wall, %v without", walled.Frames[0].MeanLuma, free.Frames[0].MeanLuma)
	}
}

func TestPreviewDeterministic(t *testing.T) {
	diffuse, normal := disc(t, 20, true)
	opts := DefaultOptions()
	opts.Occluders = []image.Rectangle{image.Rect(-3, 2, -1, 12)}
	a, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	sa, sb := Sheet(a), Sheet(b)
	if !bytes.Equal(sa.Pix, sb.Pix) || len(a.Frames) != 10 {
		t.Fatalf("sheets differ or %d frames", len(a.Frames))
	}
	orbit, err := Orbit(diffuse, normal, opts, 8)
	if err != nil {
		t.Fatal(err)
	}
	for i, img := range orbit {
		if !bytes.Equal(img.Pix, a.Frames[i].Image.Pix) {
			t.Fatalf("orbit frame %d differs from the sheet's", i)
		}
	}
	// A sub-image at an offset shades as the same pixels at the origin.
	big := image.NewNRGBA(image.Rect(0, 0, 30, 30))
	draw.Draw(big, image.Rect(5, 7, 25, 27), diffuse, image.Point{}, draw.Src)
	bigN := image.NewNRGBA(big.Rect)
	draw.Draw(bigN, image.Rect(5, 7, 25, 27), normal, image.Point{}, draw.Src)
	c, err := Preview(big.SubImage(image.Rect(5, 7, 25, 27)).(*image.NRGBA), bigN.SubImage(image.Rect(5, 7, 25, 27)).(*image.NRGBA), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(Sheet(c).Pix, sa.Pix) {
		t.Fatal("sub-image preview differs")
	}
}

func TestPreviewErrors(t *testing.T) {
	diffuse, normal := disc(t, 8, true)
	for _, tc := range []struct {
		name string
		edit func(*Options)
	}{
		{"no frames", func(o *Options) { o.Frames = 0 }},
		{"too many frames", func(o *Options) { o.Frames = 65 }},
		{"light z", func(o *Options) { o.LightZ = 0 }},
		{"radius", func(o *Options) { o.LightRadius = -1 }},
		{"occluder", func(o *Options) { o.Occluders = []image.Rectangle{{}} }},
		{"specular size", func(o *Options) { o.Specular = image.NewNRGBA(image.Rect(0, 0, 4, 4)) }},
	} {
		opts := DefaultOptions()
		tc.edit(&opts)
		if _, err := Preview(diffuse, normal, opts); err == nil {
			t.Errorf("%s: no error", tc.name)
		}
	}
	if _, err := Preview(diffuse, image.NewNRGBA(image.Rect(0, 0, 4, 4)), DefaultOptions()); err == nil {
		t.Error("mismatched normal map: no error")
	}
	if _, err := Orbit(diffuse, normal, DefaultOptions(), 0); err == nil {
		t.Error("orbit of 0 frames: no error")
	}
}

// TestPreviewGolden holds the light from the right and from the left on a 16 px disc, 48x24 pixels.
func TestPreviewGolden(t *testing.T) {
	diffuse, normal := disc(t, 16, true)
	opts := DefaultOptions()
	opts.Frames = 2
	r, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	a, b := r.Frames[0].Image, r.Frames[1].Image
	strip := image.NewRGBA(image.Rect(0, 0, a.Rect.Dx()+b.Rect.Dx(), a.Rect.Dy()))
	draw.Draw(strip, a.Rect, a, image.Point{}, draw.Src)
	draw.Draw(strip, b.Rect.Add(image.Pt(a.Rect.Dx(), 0)), b, image.Point{}, draw.Src)
	if w, h := strip.Rect.Dx(), strip.Rect.Dy(); w > 64 || h > 36 {
		t.Fatalf("golden is %dx%d, over 64x36", w, h)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "disc-right-left.png"), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}

// TestPreviewSpecular holds that a specular map adds lights2d's highlight, which it shades normal-mapped sprites with since NSGo Game 4158: a fully specular disc is brighter where the light shines than the same disc without the map, and an all-zero map changes nothing.
func TestPreviewSpecular(t *testing.T) {
	const size = 24
	diffuse, normal := disc(t, size, true)
	opts := DefaultOptions()
	opts.Frames = 4
	plain, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Specular = image.NewNRGBA(diffuse.Rect)
	dark, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	for i := range opts.Specular.Pix {
		opts.Specular.Pix[i] = 255
	}
	shiny, err := Preview(diffuse, normal, opts)
	if err != nil {
		t.Fatal(err)
	}
	for i := range plain.Frames {
		if !bytes.Equal(plain.Frames[i].Image.Pix, dark.Frames[i].Image.Pix) {
			t.Errorf("frame %s: an all-zero specular map changed the shading", plain.Frames[i].Label)
		}
	}
	if s, p := shiny.Frames[0].MeanLuma, plain.Frames[0].MeanLuma; !(s > p) {
		t.Errorf("light from the right: mean luma %v with the specular map, %v without", s, p)
	}
}
