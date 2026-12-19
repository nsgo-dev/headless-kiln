package aseprite

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"image"
	"image/color"
	"os"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/written.aseprite from Encode")

// TestWrittenFixture pins the writer's bytes: testdata/written.aseprite is what Encode wrote for grayscaleFile (go test -run TestWrittenFixture -update rewrites it), and it decodes to that file again.
func TestWrittenFixture(t *testing.T) {
	data, err := Encode(grayscaleFile())
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile("testdata/written.aseprite", data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := readFixture(t, "written.aseprite")
	if !bytes.Equal(data, want) {
		t.Errorf("Encode wrote %d bytes that differ from testdata/written.aseprite (%d bytes); rerun with -update if the change is intended", len(data), len(want))
	}
	f, err := Decode(want)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f, grayscaleFile()) {
		t.Errorf("testdata/written.aseprite decodes to %+v", f)
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decodeFixture(t *testing.T, name string) *File {
	t.Helper()
	f, err := Decode(readFixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func px(img *image.NRGBA, x, y int) color.NRGBA { return img.NRGBAAt(x, y) }

// rgba.aseprite was assembled byte by byte from the specification, independently of Encode: a 4x3 RGBA sprite of two frames (100 and 150 ms) with a palette and the sprite's user data; a background layer "bg" whose first cel is raw red pixels and whose second links to it; a visible layer "top" at opacity 128 with user data, holding a compressed blue 2x2 cel at (1,1) and then a white pixel at (3,2); a hidden layer "hidden" with a green pixel at the origin; a ping-pong tag "walk" over both frames repeated twice whose user data overrides its deprecated colour; and a 9-slice "hit" with a pivot.
func TestDecodeRGBAFixture(t *testing.T) {
	f := decodeFixture(t, "rgba.aseprite")
	if f.Width != 4 || f.Height != 3 || f.Mode != ModeRGBA || len(f.Frames) != 2 || f.Flags != FlagLayerOpacity {
		t.Fatalf("header %dx%d mode %v frames %d flags %d", f.Width, f.Height, f.Mode, len(f.Frames), f.Flags)
	}
	if f.Frames[0].Duration != 100 || f.Frames[1].Duration != 150 {
		t.Errorf("durations %d, %d", f.Frames[0].Duration, f.Frames[1].Duration)
	}
	if len(f.Palette) != 2 || f.Palette[1] != (color.NRGBA{0, 0, 255, 255}) || f.UserData.Text != "sprite note" {
		t.Errorf("palette %v, sprite user data %+v", f.Palette, f.UserData)
	}
	if len(f.Layers) != 3 || f.Layers[0].Name != "bg" || f.Layers[0].Flags&LayerBackground == 0 || f.Layers[1].Opacity != 128 || f.Layers[2].Visible() {
		t.Fatalf("layers %+v", f.Layers)
	}
	if u := f.Layers[1].UserData; u.Text != "note" || *u.Color != (color.NRGBA{1, 2, 3, 4}) {
		t.Errorf("layer user data %+v", u)
	}
	if c := f.Frames[1].Cels[0]; c.Link != 0 || c.Layer != 0 {
		t.Errorf("linked cel %+v", c)
	}
	want := []Tag{{Name: "walk", From: 0, To: 1, Dir: PingPong, Repeat: 2, UserData: UserData{Color: &color.NRGBA{10, 20, 30, 255}}}}
	if !reflect.DeepEqual(f.Tags, want) {
		t.Errorf("tags %+v", f.Tags)
	}
	center, pivot := image.Rect(1, 1, 3, 2), image.Pt(2, 3)
	wantSlices := []Slice{{Name: "hit", Keys: []SliceKey{{Frame: 0, Bounds: image.Rect(0, 0, 4, 3), Center: &center, Pivot: &pivot}}}}
	if !reflect.DeepEqual(f.Slices, wantSlices) {
		t.Errorf("slices %+v", f.Slices)
	}

	red, purple := color.NRGBA{255, 0, 0, 255}, color.NRGBA{127, 0, 128, 255}
	img, err := f.Render(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	for y := range 3 {
		for x := range 4 {
			want := red
			if x >= 1 && x <= 2 && y >= 1 {
				want = purple
			}
			if got := px(img, x, y); got != want {
				t.Errorf("frame 0 (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
	img, err = f.Render(1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := px(img, 1, 1); got != red {
		t.Errorf("frame 1 linked background (1,1) = %v", got)
	}
	if got := px(img, 3, 2); got != (color.NRGBA{255, 128, 128, 255}) {
		t.Errorf("frame 1 (3,2) = %v", got)
	}

	// Every layer, the hidden one included.
	img, err = f.Render(0, []bool{true, true, true})
	if err != nil {
		t.Fatal(err)
	}
	if got := px(img, 0, 0); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("all layers (0,0) = %v", got)
	}
	// The half-opaque layer alone keeps its opacity as alpha.
	img, err = f.Render(0, []bool{false, true, false})
	if err != nil {
		t.Fatal(err)
	}
	if got, empty := px(img, 1, 1), px(img, 0, 0); got != (color.NRGBA{0, 0, 255, 128}) || empty.A != 0 {
		t.Errorf("top alone (1,1) = %v, (0,0) = %v", got, empty)
	}
}

// indexed.aseprite was assembled from the specification: a 3x2 indexed sprite whose transparent index is 0, palette black, red, green and half-transparent blue, and one layer of indices 0 1 2 / 3 0 1.
func TestDecodeIndexedFixture(t *testing.T) {
	f := decodeFixture(t, "indexed.aseprite")
	if f.Mode != ModeIndexed || f.TransparentIndex != 0 || len(f.Palette) != 4 || f.Frames[0].Duration != 80 {
		t.Fatalf("file %+v", f)
	}
	img, err := f.Render(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]color.NRGBA{
		{{}, {255, 0, 0, 255}, {0, 255, 0, 255}},
		{{0, 0, 255, 128}, {}, {255, 0, 0, 255}},
	}
	for y, row := range want {
		for x, c := range row {
			if got := px(img, x, y); got != c {
				t.Errorf("(%d,%d) = %v, want %v", x, y, got, c)
			}
		}
	}
	// On a background layer the transparent index is an opaque colour.
	f.Layers[0].Flags |= LayerBackground
	img, _ = f.Render(0, nil)
	if got := px(img, 0, 0); got != (color.NRGBA{0, 0, 0, 255}) {
		t.Errorf("background (0,0) = %v", got)
	}
}

// grayscaleFile is a sprite of every feature the writer writes: grayscale pixels, a group composited on its own, a tilemap with a flipped tile, z-index, cel and tileset user data with properties, and several tags and slices.
func grayscaleFile() *File {
	props := []byte{1, 0, 0, 0 /* one map */, 0, 0, 0, 0 /* user */, 1, 0, 0, 0 /* one property */, 1, 0, 'k', 0x0D, 0, 2, 0, 'h', 'i'}
	center := image.Rect(1, 1, 2, 2)
	return &File{
		Width: 4, Height: 4, Mode: ModeGrayscale, Flags: FlagLayerOpacity | FlagGroupBlend,
		Palette:  []color.NRGBA{{0, 0, 0, 255}, {255, 255, 255, 255}},
		UserData: UserData{Text: "sprite"},
		Layers: []Layer{
			{Name: "group", Type: LayerGroup, Flags: LayerVisible, Opacity: 128},
			{Name: "a", ChildLevel: 1, Flags: LayerVisible, Opacity: 255},
			{Name: "b", ChildLevel: 1, Flags: LayerVisible, Opacity: 255, BlendMode: BlendMultiply},
			{Name: "tiles", Type: LayerTilemap, Flags: LayerVisible, Opacity: 255, Tileset: 0, UserData: UserData{Properties: props}},
		},
		Tilesets: []Tileset{{ID: 0, Flags: TilesetEmptyZero | 2, Tiles: 2, TileW: 2, TileH: 2, Name: "ts", Pix: []byte{0, 0, 0, 0, 0, 0, 0, 0, 10, 255, 20, 255, 30, 255, 40, 0}, UserData: UserData{Text: "tileset"}}},
		Frames: []Frame{
			{Duration: 50, Cels: []Cel{
				{Layer: 1, Opacity: 255, Link: -1, W: 2, H: 2, Pix: []byte{200, 255, 200, 255, 200, 255, 200, 255}},
				{Layer: 2, X: 1, Y: 1, Opacity: 255, Link: -1, W: 1, H: 1, Pix: []byte{128, 255}, ZIndex: -1, UserData: UserData{Text: "cel", Properties: props}},
				{Layer: 3, X: 2, Y: 2, Opacity: 255, Link: -1, W: 1, H: 1, Tilemap: &Tilemap{BitsPerTile: 32, IDMask: 0x1fffffff, XFlip: 0x80000000, YFlip: 0x40000000, DiagFlip: 0x20000000, Tiles: []uint32{1 | 0x80000000}}},
			}},
			{Duration: 70, Cels: []Cel{{Layer: 1, Opacity: 255, Link: 0}}},
			{Duration: 90},
		},
		Tags: []Tag{
			{Name: "all", From: 0, To: 2, Dir: Reverse},
			{Name: "end", From: 1, To: 2, Dir: PingPongReverse, Repeat: 3, UserData: UserData{Text: "t", Color: &color.NRGBA{1, 2, 3, 255}}},
		},
		Slices: []Slice{
			{Name: "nine", Keys: []SliceKey{{Frame: 0, Bounds: image.Rect(0, 0, 3, 3), Center: &center}, {Frame: 2, Bounds: image.Rect(1, 1, 4, 4), Center: &center}}, UserData: UserData{Text: "s"}},
			{Name: "plain", Keys: []SliceKey{{Frame: 1, Bounds: image.Rect(-1, -2, 1, 0)}}},
		},
	}
}

// TestRoundTrip holds the writer to the reader: what it writes decodes to the file it was given, byte fixtures read back after rewriting decode to what they decoded to, and the same file always writes the same bytes.
func TestRoundTrip(t *testing.T) {
	files := map[string]*File{"grayscale": grayscaleFile()}
	for _, name := range []string{"rgba.aseprite", "indexed.aseprite"} {
		files[name] = decodeFixture(t, name)
	}
	for name, f := range files {
		data, err := Encode(f)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := Encode(f)
		if err != nil || !bytes.Equal(data, again) {
			t.Fatalf("%s: encoding is not deterministic", name)
		}
		if got := binary.LittleEndian.Uint32(data); int(got) != len(data) {
			t.Errorf("%s: header file size %d, file %d", name, got, len(data))
		}
		back, err := Decode(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(back, f) {
			t.Errorf("%s: decoded %+v\nwant %+v", name, back, f)
		}
		for fr := range f.Frames {
			a, errA := f.Render(fr, nil)
			b, errB := back.Render(fr, nil)
			if errA != nil || errB != nil || !bytes.Equal(a.Pix, b.Pix) {
				t.Errorf("%s: frame %d renders differently after rewriting (%v, %v)", name, fr, errA, errB)
			}
		}
	}
}

// TestRenderGrayscaleGroupTilemap composites a group on its own at half opacity, a multiply cel moved below its sibling by z-index, and an x-flipped tile.
func TestRenderGrayscaleGroupTilemap(t *testing.T) {
	f := grayscaleFile()
	img, err := f.Render(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	// z-index -1 draws b before a, so (1,1) is a's 200 alone; the group then lays it at half opacity over nothing.
	if got := px(img, 1, 1); got != (color.NRGBA{200, 200, 200, 128}) {
		t.Errorf("(1,1) = %v", got)
	}
	// Tile 1 is 10 20 / 30 40(clear), x-flipped: 20 10 / clear 30 at (2,2).
	want := map[image.Point]color.NRGBA{{2, 2}: {20, 20, 20, 255}, {3, 2}: {10, 10, 10, 255}, {2, 3}: {}, {3, 3}: {30, 30, 30, 255}}
	for p, c := range want {
		if got := px(img, p.X, p.Y); got != c {
			t.Errorf("tile (%d,%d) = %v, want %v", p.X, p.Y, got, c)
		}
	}
	// Without z-index b multiplies a: 200*128/255 rounded.
	f.Frames[0].Cels[1].ZIndex = 0
	img, _ = f.Render(0, nil)
	if got := px(img, 1, 1); got != (color.NRGBA{100, 100, 100, 128}) {
		t.Errorf("multiplied (1,1) = %v", got)
	}
	// Without group blending the group's opacity is ignored and its children draw straight onto the canvas.
	f.Flags &^= FlagGroupBlend
	img, _ = f.Render(0, nil)
	if got := px(img, 0, 0); got != (color.NRGBA{200, 200, 200, 255}) {
		t.Errorf("ungrouped (0,0) = %v", got)
	}
	// A hidden group hides its children.
	f.Layers[0].Flags = 0
	if vis := f.VisibleLayers(); vis[1] || vis[2] || !vis[3] || vis[0] {
		t.Errorf("visible layers %v", vis)
	}
}

func TestBlendModes(t *testing.T) {
	b, s := rgba{100, 200, 250, 255}, rgba{200, 100, 50, 255}
	cases := map[BlendMode]rgba{
		BlendNormal:     {200, 100, 50, 255},
		BlendMultiply:   {78, 78, 49, 255},
		BlendScreen:     {222, 222, 251, 255},
		BlendDarken:     {100, 100, 50, 255},
		BlendLighten:    {200, 200, 250, 255},
		BlendDifference: {100, 100, 200, 255},
		BlendAddition:   {255, 255, 255, 255},
		BlendSubtract:   {0, 100, 200, 255},
	}
	for mode, want := range cases {
		if got := blend(mode, b, s, 255); got != want {
			t.Errorf("%v: %v, want %v", mode, got, want)
		}
	}
	// Over a clear backdrop every mode is normal.
	for mode := BlendNormal; mode <= BlendDivide; mode++ {
		if got := blend(mode, rgba{}, s, 128); got != (rgba{200, 100, 50, 128}) {
			t.Errorf("%v over nothing: %v", mode, got)
		}
		if mode.String() == "unknown" {
			t.Errorf("mode %d has no name", mode)
		}
		if m, ok := ParseBlendMode(mode.String()); !ok || m != mode {
			t.Errorf("ParseBlendMode(%q) = %v", mode.String(), m)
		}
		// The non-separable and remaining modes stay within a byte and opaque over an opaque backdrop.
		got := blend(mode, b, s, 255)
		for _, v := range got {
			if v < 0 || v > 255 {
				t.Errorf("%v: %v out of range", mode, got)
			}
		}
		if got[3] != 255 {
			t.Errorf("%v: alpha %d", mode, got[3])
		}
	}
}

// TestDecodeMalformed feeds every truncation of the fixtures, every single-byte corruption of them and a set of targeted breakages to Decode, and renders whatever decodes: each must return an error or a usable file, never panic.
func TestDecodeMalformed(t *testing.T) {
	for _, name := range []string{"rgba.aseprite", "indexed.aseprite", "written.aseprite"} {
		data := readFixture(t, name)
		for n := range len(data) {
			if _, err := Decode(data[:n]); err == nil {
				t.Errorf("%s truncated to %d bytes decoded", name, n)
			} else if !errors.Is(err, ErrFormat) {
				t.Errorf("%s truncated to %d bytes: %v does not wrap ErrFormat", name, n, err)
			}
		}
		for i := range data {
			for _, v := range []byte{0x00, 0xFF, data[i] ^ 0x5A} {
				bad := bytes.Clone(data)
				bad[i] = v
				f, err := Decode(bad)
				if err != nil {
					continue
				}
				for fr := range f.Frames {
					_, _ = f.Render(fr, nil)
				}
			}
		}
	}
	data := readFixture(t, "rgba.aseprite")
	patch := func(off int, b ...byte) []byte {
		bad := bytes.Clone(data)
		copy(bad[off:], b)
		return bad
	}
	cases := map[string][]byte{
		"empty":      nil,
		"magic":      patch(4, 0, 0),
		"depth":      patch(12, 24, 0),
		"no frames":  patch(6, 0, 0),
		"zero width": patch(8, 0, 0),
	}
	for name, bad := range cases {
		if _, err := Decode(bad); err == nil {
			t.Errorf("%s: decoded", name)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, name := range []string{"rgba.aseprite", "indexed.aseprite", "written.aseprite"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := Decode(data)
		if err != nil {
			return
		}
		for fr := range file.Frames {
			_, _ = file.Render(fr, nil)
		}
	})
}

func TestEncodeRefuses(t *testing.T) {
	cases := map[string]func(f *File){
		"short cel":       func(f *File) { f.Frames[0].Cels[0].Pix = f.Frames[0].Cels[0].Pix[:1] },
		"layer":           func(f *File) { f.Frames[0].Cels[0].Layer = 9 },
		"tag":             func(f *File) { f.Tags[0].To = 3 },
		"slice":           func(f *File) { f.Slices[0].Keys[0].Frame = 5 },
		"link":            func(f *File) { f.Frames[1].Cels[0].Link = 7 },
		"no frames":       func(f *File) { f.Frames = nil },
		"width":           func(f *File) { f.Width = 70000 },
		"duration":        func(f *File) { f.Frames[0].Duration = 70000 },
		"user data":       func(f *File) { f.Palette = nil },
		"tiles":           func(f *File) { f.Frames[0].Cels[2].Tilemap.Tiles = nil },
		"tileset":         func(f *File) { f.Tilesets[0].Pix = f.Tilesets[0].Pix[:3] },
		"bits per tile":   func(f *File) { f.Frames[0].Cels[2].Tilemap.BitsPerTile = 12 },
		"position":        func(f *File) { f.Frames[0].Cels[0].X = 40000 },
		"mode":            func(f *File) { f.Mode = 24 },
		"tag repeat":      func(f *File) { f.Tags[0].Repeat = -1 },
		"empty canvas":    func(f *File) { f.Height = 0 },
		"palette entries": func(f *File) { f.Palette = make([]color.NRGBA, 70000) },
	}
	for name, mutate := range cases {
		f := grayscaleFile()
		mutate(f)
		if _, err := Encode(f); err == nil {
			t.Errorf("%s: encoded", name)
		}
	}
}

// TestDecodeLinkErrors refuses links that lead nowhere or in a circle.
func TestDecodeLinkErrors(t *testing.T) {
	f := grayscaleFile()
	f.Frames[1].Cels[0].Link = 2 // frame 2 has no cel on that layer
	data, err := Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(data); err == nil {
		t.Error("a link to a frame without the cel decoded")
	}
	f = grayscaleFile()
	f.Frames[0].Cels[0] = Cel{Layer: 1, Opacity: 255, Link: 1}
	data, err = Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(data); err == nil {
		t.Error("linked cels in a cycle decoded")
	}
}
