package ora_test

import (
	"archive/zip"
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ora"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ora/oratest"
)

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

// stack is a 6 x 5 document, top to bottom: a multiply layer, a hidden stack offset by (1, 1) holding two layers, and a background.
func stack() []oratest.Node {
	return []oratest.Node{
		{Name: "shade", X: 3, Y: 2, Image: pattern(2, 2, 100), Op: "svg:multiply"},
		{Name: "arm", Stack: true, Hidden: true, X: 1, Y: 1, Opacity: 0.5, Children: []oratest.Node{
			{Name: "hand & <fingers>", X: 1, Image: pattern(3, 2, 50)},
			{Name: "sleeve", Image: pattern(2, 3, 70), Opacity: 0.25},
		}},
		{Name: "bg", Image: pattern(6, 5, 10)},
	}
}

func TestDecode(t *testing.T) {
	data, err := oratest.Encode(6, 5, stack(), pattern(6, 5, 1))
	if err != nil {
		t.Fatal(err)
	}
	f, err := ora.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.Width != 6 || f.Height != 5 || len(f.Root.Children) != 3 || f.Merged == nil {
		t.Fatalf("%dx%d, %d children, merged %v", f.Width, f.Height, len(f.Root.Children), f.Merged != nil)
	}
	shade, arm, bg := f.Root.Children[0], f.Root.Children[1], f.Root.Children[2]
	if shade.Name != "shade" || shade.CompositeOp != "svg:multiply" || shade.Opacity != 1 || shade.Hidden {
		t.Errorf("shade %+v", shade)
	}
	if !arm.Stack || !arm.Hidden || arm.Opacity != 0.5 || len(arm.Children) != 2 || arm.Children[0].Name != "hand & <fingers>" || arm.Children[1].Opacity != 0.25 {
		t.Fatalf("arm %+v", arm)
	}
	if bg.CompositeOp != "svg:src-over" {
		t.Errorf("bg op %q", bg.CompositeOp)
	}
	for _, c := range []struct {
		n    ora.Node
		want *image.NRGBA
		at   image.Point
	}{
		{shade, pattern(2, 2, 100), image.Pt(3, 2)},
		{arm.Children[0], pattern(3, 2, 50), image.Pt(2, 1)},
		{arm.Children[1], pattern(2, 3, 70), image.Pt(1, 1)},
		{bg, pattern(6, 5, 10), image.Pt(0, 0)},
	} {
		got := c.n.Image
		if got == nil || got.Rect != c.want.Rect.Add(c.at) {
			t.Fatalf("%s: image %v, want at %v", c.n.Name, got, c.at)
		}
		for y := range c.want.Rect.Dy() {
			for x := range c.want.Rect.Dx() {
				if g, w := got.NRGBAAt(c.at.X+x, c.at.Y+y), c.want.NRGBAAt(x, y); g != w {
					t.Fatalf("%s: pixel (%d,%d) %v, want %v", c.n.Name, x, y, g, w)
				}
			}
		}
	}
}

func TestDecodeRejects(t *testing.T) {
	zipOf := func(files map[string]string) []byte {
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		for _, name := range []string{"mimetype", "stack.xml", "data/a.png"} {
			if s, ok := files[name]; ok {
				w, _ := zw.Create(name)
				w.Write([]byte(s))
			}
		}
		zw.Close()
		return b.Bytes()
	}
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"not zip", []byte("8BPS"), "not an OpenRaster"},
		{"mimetype", zipOf(map[string]string{"mimetype": "image/png", "stack.xml": "<image/>"}), "not image/openraster"},
		{"no stack", zipOf(map[string]string{"mimetype": "image/openraster"}), "no stack.xml"},
		{"size", zipOf(map[string]string{"stack.xml": `<image w="0" h="5"><stack/></image>`}), "outside 1 to"},
		{"huge", zipOf(map[string]string{"stack.xml": `<image w="100000" h="5"><stack/></image>`}), "outside 1 to"},
		{"missing png", zipOf(map[string]string{"stack.xml": `<image w="4" h="4"><stack><layer name="a" src="data/b.png"/></stack></image>`}), "no data/b.png"},
		{"bad png", zipOf(map[string]string{"stack.xml": `<image w="4" h="4"><stack><layer name="a" src="data/a.png"/></stack></image>`, "data/a.png": "nope"}), `layer "a"`},
		{"opacity", zipOf(map[string]string{"stack.xml": `<image w="4" h="4"><stack><layer name="a" opacity="x"/></stack></image>`}), "opacity"},
		{"deep", zipOf(map[string]string{"stack.xml": `<image w="4" h="4"><stack>` + strings.Repeat("<stack>", 70) + strings.Repeat("</stack>", 70) + `</stack></image>`}), "deeper"},
	} {
		if _, err := ora.Decode(c.data); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.want)
		}
	}
}

func FuzzDecode(f *testing.F) {
	data, err := oratest.Encode(6, 5, stack(), pattern(6, 5, 1))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	small, err := oratest.Encode(2, 2, []oratest.Node{{Name: "a", Image: pattern(2, 2, 0)}}, nil)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(small)
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := ora.Decode(data)
		if err != nil {
			return
		}
		if got.Width < 1 || got.Height < 1 || got.Width > ora.MaxSide || got.Height > ora.MaxSide {
			t.Fatalf("size %dx%d", got.Width, got.Height)
		}
	})
}
