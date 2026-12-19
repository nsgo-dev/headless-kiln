package psd_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/psd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/psd/psdtest"
)

// pattern is a w x h image whose every pixel differs, with alpha falling across it.
func pattern(w, h int, seed uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = seed+uint8(40*x), seed+uint8(70*y), uint8(x*y)+seed, 255-uint8(30*(x+y))
		}
	}
	return img
}

// pattern64 is pattern with 16-bit samples that do not divide by 257, so scaling them to 8 bits rounds.
func pattern64(w, h int) *image.NRGBA64 {
	img := image.NewNRGBA64(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			o := img.PixOffset(x, y)
			for c, v := range []uint16{uint16(1000*x + 129), uint16(20000*y + 128), 65535 - uint16(300*x*y), 65535 - uint16(9000*(x+y))} {
				img.Pix[o+2*c], img.Pix[o+2*c+1] = byte(v>>8), byte(v)
			}
		}
	}
	return img
}

// samePixels reports whether got holds want's pixels at want's bounds moved to at.
func samePixels(t *testing.T, name string, got *image.NRGBA, want *image.NRGBA, at image.Point) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: no image", name)
	}
	wr := want.Rect.Add(at.Sub(want.Rect.Min))
	if got.Rect != wr {
		t.Fatalf("%s: bounds %v, want %v", name, got.Rect, wr)
	}
	for y := range wr.Dy() {
		for x := range wr.Dx() {
			g, w := got.NRGBAAt(wr.Min.X+x, wr.Min.Y+y), want.NRGBAAt(want.Rect.Min.X+x, want.Rect.Min.Y+y)
			if g != w {
				t.Fatalf("%s: pixel (%d,%d) %v, want %v", name, x, y, g, w)
			}
		}
	}
}

// layered is a 6 x 5 document: a raw background, a group holding an RLE layer with a Unicode name and a hidden layer at half opacity, then a multiply layer reaching off the canvas.
func layered(depth int) psdtest.File {
	bg := pattern(6, 5, 10)
	for i := 3; i < len(bg.Pix); i += 4 {
		bg.Pix[i] = 255
	}
	f := psdtest.File{Width: 6, Height: 5, Depth: depth, Lr16: depth == 16, CompositeRLE: true}
	f.Layers = append(f.Layers, psdtest.Layer{Name: "Background", Image: bg, Opacity: 255, NoAlpha: true})
	f.Layers = append(f.Layers, psdtest.Group("arm", false, 200,
		psdtest.Layer{Name: "hand?", Unicode: "手 hand", Left: 1, Top: 2, Image: pattern(3, 2, 50), Opacity: 255, RLE: true},
		psdtest.Layer{Name: "sketch", Left: 0, Top: 0, Image: pattern(2, 2, 90), Opacity: 128, Hidden: true},
	)...)
	f.Layers = append(f.Layers, psdtest.Layer{Name: "shade", Left: 4, Top: -1, Image: pattern(3, 3, 120), Opacity: 255, Blend: "mul ", RLE: true, Fill: 51})
	return f
}

func TestDecodeLayers(t *testing.T) {
	f := layered(8)
	got, err := psd.Decode(psdtest.Encode(f))
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 6 || got.Height != 5 || got.Depth != 8 || got.ColorMode != psd.RGB || len(got.Layers) != 6 {
		t.Fatalf("file %dx%d depth %d mode %v, %d layers", got.Width, got.Height, got.Depth, got.ColorMode, len(got.Layers))
	}
	want := []struct {
		name    string
		section psd.Section
		hidden  bool
		opacity uint8
		blend   string
	}{
		{"Background", psd.SectionNone, false, 255, "norm"},
		{"</Layer group>", psd.SectionDivider, false, 255, "norm"},
		{"手 hand", psd.SectionNone, false, 255, "norm"},
		{"sketch", psd.SectionNone, true, 128, "norm"},
		{"arm", psd.SectionOpen, false, 200, "pass"},
		{"shade", psd.SectionNone, false, 255, "mul "},
	}
	for i, w := range want {
		l := got.Layers[i]
		if l.Name != w.name || l.Section != w.section || l.Hidden != w.hidden || l.Opacity != w.opacity || l.BlendKey != w.blend {
			t.Errorf("layer %d: %q section %v hidden %v opacity %d blend %q, want %+v", i, l.Name, l.Section, l.Hidden, l.Opacity, l.BlendKey, w)
		}
	}
	if got.Layers[5].FillOpacity != 51 || got.Layers[0].FillOpacity != 255 || psd.BlendName(got.Layers[5].BlendKey) != "multiply" {
		t.Errorf("fill opacity %d, %d; blend %q", got.Layers[5].FillOpacity, got.Layers[0].FillOpacity, psd.BlendName(got.Layers[5].BlendKey))
	}
	if got.Layers[1].Image != nil || got.Layers[4].Image != nil {
		t.Error("group records have images")
	}
	samePixels(t, "Background", got.Layers[0].Image, f.Layers[0].Image.(*image.NRGBA), image.Pt(0, 0))
	samePixels(t, "hand", got.Layers[2].Image, f.Layers[2].Image.(*image.NRGBA), image.Pt(1, 2))
	samePixels(t, "sketch", got.Layers[3].Image, f.Layers[3].Image.(*image.NRGBA), image.Pt(0, 0))
	samePixels(t, "shade", got.Layers[5].Image, f.Layers[5].Image.(*image.NRGBA), image.Pt(4, -1))
	if got.Composite == nil || got.Composite.Rect != image.Rect(0, 0, 6, 5) || got.Composite.Pix[0] != 255 || got.Composite.Pix[3] != 255 {
		t.Errorf("composite %v", got.Composite)
	}
}

// TestDecode16Bit reads 16-bit layers from the Lr16 block Photoshop writes them in, and from the layer info as other writers do, rounding every sample to 8 bits.
func TestDecode16Bit(t *testing.T) {
	for _, lr16 := range []bool{true, false} {
		src := pattern64(4, 3)
		f := psdtest.File{Width: 5, Height: 4, Depth: 16, Lr16: lr16, Layers: []psdtest.Layer{
			{Name: "raw", Left: 1, Top: 1, Image: src, Opacity: 255},
			{Name: "rle", Image: src, Opacity: 255, RLE: true},
		}}
		got, err := psd.Decode(psdtest.Encode(f))
		if err != nil {
			t.Fatal(err)
		}
		want := image.NewNRGBA(src.Rect)
		for i := range want.Pix {
			v := uint32(src.Pix[2*i])<<8 | uint32(src.Pix[2*i+1])
			want.Pix[i] = uint8((v*255 + 32767) / 65535)
		}
		if got.Depth != 16 || len(got.Layers) != 2 {
			t.Fatalf("Lr16 %v: depth %d, %d layers", lr16, got.Depth, len(got.Layers))
		}
		samePixels(t, "raw", got.Layers[0].Image, want, image.Pt(1, 1))
		samePixels(t, "rle", got.Layers[1].Image, want, image.Pt(0, 0))
	}
}

func TestDecodeGrayscale(t *testing.T) {
	src := pattern(3, 2, 7)
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i+1], src.Pix[i+2] = src.Pix[i], src.Pix[i]
	}
	got, err := psd.Decode(psdtest.Encode(psdtest.File{Width: 3, Height: 2, Gray: true, Layers: []psdtest.Layer{{Name: "ink", Image: src, Opacity: 255, RLE: true}}}))
	if err != nil {
		t.Fatal(err)
	}
	if got.ColorMode != psd.Grayscale {
		t.Fatalf("mode %v", got.ColorMode)
	}
	samePixels(t, "ink", got.Layers[0].Image, src, image.Pt(0, 0))
}

// TestDecodeComposite reads a document without layers from its merged image, and removes the white matte Photoshop composites a transparent document's merged image over.
func TestDecodeComposite(t *testing.T) {
	flat := pattern(4, 3, 20)
	for i := 3; i < len(flat.Pix); i += 4 {
		flat.Pix[i] = 255
	}
	for _, rle := range []bool{false, true} {
		got, err := psd.Decode(psdtest.Encode(psdtest.File{Width: 4, Height: 3, Composite: flat, CompositeRLE: rle, NoLayerSection: true}))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Layers) != 0 {
			t.Fatalf("%d layers", len(got.Layers))
		}
		samePixels(t, "composite", got.Composite, flat, image.Pt(0, 0))
	}

	// A pixel of colour 200 at alpha 102 over white is 200*0.4 + 255*0.6 = 233.
	matted := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	matted.Pix = []byte{233, 233, 233, 102}
	got, err := psd.Decode(psdtest.Encode(psdtest.File{Width: 1, Height: 1, Composite: matted, MergedAlpha: true, Layers: []psdtest.Layer{{Name: "a", Image: matted, Opacity: 255}}}))
	if err != nil {
		t.Fatal(err)
	}
	if c := got.Composite.NRGBAAt(0, 0); c.A != 102 || c.R < 199 || c.R > 201 {
		t.Errorf("unmatted composite %v, want about 200 at alpha 102", c)
	}
}

func TestDecodeKinds(t *testing.T) {
	px := pattern(2, 2, 0)
	f := psdtest.File{Width: 2, Height: 2, Layers: []psdtest.Layer{
		{Name: "glow", Image: px, Opacity: 255, Blocks: []psdtest.Block{{Key: "lfx2", Data: make([]byte, 8)}}},
		{Name: "levels", Opacity: 255, Blocks: []psdtest.Block{{Key: "levl", Data: make([]byte, 4)}}},
		{Name: "logo", Image: px, Opacity: 255, Blocks: []psdtest.Block{{Key: "SoLd", Data: make([]byte, 6)}}},
		{Name: "title", Image: px, Opacity: 255, Blocks: []psdtest.Block{{Key: "TySh", Data: make([]byte, 2)}}},
	}}
	got, err := psd.Decode(psdtest.Encode(f))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Layers[0].Effects || got.Layers[0].Kind != psd.KindPixel || got.Layers[1].Kind != psd.KindAdjustment || got.Layers[2].Kind != psd.KindSmartObject || got.Layers[3].Kind != psd.KindText {
		t.Errorf("kinds %v %v %v %v effects %v", got.Layers[0].Kind, got.Layers[1].Kind, got.Layers[2].Kind, got.Layers[3].Kind, got.Layers[0].Effects)
	}
}

func TestDecodeRejects(t *testing.T) {
	good := psdtest.Encode(psdtest.File{Width: 2, Height: 2, Layers: []psdtest.Layer{{Name: "a", Image: pattern(2, 2, 0), Opacity: 255}}})
	patch := func(off int, v ...byte) []byte {
		b := bytes.Clone(good)
		copy(b[off:], v)
		return b
	}
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"signature", patch(0, 'P', 'K'), "no 8BPS"},
		{"psb", patch(4, 0, 2), ".psb"},
		{"cmyk", patch(24, 0, 4), "cmyk is not supported"},
		{"32-bit", patch(22, 0, 32), "32 bits"},
		{"huge canvas", patch(14, 0x7f, 0xff, 0xff, 0xff), "outside 1 to"},
		{"truncated", good[:len(good)/2], "psd:"},
	} {
		if _, err := psd.Decode(c.data); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.want)
		}
	}
}

// TestDecodeHugeLayerClaim gives a layer the largest bounds a .psd allows with a few bytes of run lengths, which Decode must refuse before allocating its rows.
func TestDecodeHugeLayerClaim(t *testing.T) {
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.BigEndian, v) }
	b.WriteString("8BPS")
	w(uint16(1))
	b.Write(make([]byte, 6))
	w(uint16(3))
	w(uint32(psd.MaxSide))
	w(uint32(psd.MaxSide))
	w(uint16(8))
	w(uint16(3))
	w(uint32(0))
	w(uint32(0))
	var li bytes.Buffer
	lw := func(v any) { _ = binary.Write(&li, binary.BigEndian, v) }
	lw(int16(1))
	lw([4]int32{0, 0, psd.MaxSide, psd.MaxSide})
	lw(uint16(3))
	for c := range 3 {
		lw(int16(c))
		lw(uint32(2 + 2*psd.MaxSide))
	}
	li.WriteString("8BIMnorm")
	li.Write([]byte{255, 0, 0, 0})
	lw(uint32(12))
	lw([3]uint32{0, 0, 0})
	for range 3 {
		lw(uint16(1))
		li.Write(make([]byte, 2*psd.MaxSide))
	}
	w(uint32(4 + li.Len()))
	w(uint32(li.Len()))
	b.Write(li.Bytes())
	if _, err := psd.Decode(b.Bytes()); err == nil {
		t.Fatal("a 30000 x 30000 layer of empty rows decoded")
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(psdtest.Encode(layered(8)))
	f.Add(psdtest.Encode(layered(16)))
	f.Add(psdtest.Encode(psdtest.File{Width: 3, Height: 2, Gray: true, CompositeRLE: true, NoLayerSection: true}))
	f.Add(psdtest.Encode(psdtest.File{Width: 2, Height: 2, MergedAlpha: true, Layers: []psdtest.Layer{{Name: "a", Image: pattern(2, 2, 3), Opacity: 255, RLE: true}}}))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := psd.Decode(data)
		if err != nil {
			return
		}
		for _, l := range got.Layers {
			if l.Image != nil && l.Image.Rect != l.Rect {
				t.Fatalf("layer %q image %v, bounds %v", l.Name, l.Image.Rect, l.Rect)
			}
		}
	})
}
