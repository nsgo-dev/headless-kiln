package spritesheet

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
)

func asepriteFixture(t *testing.T, name string) *aseprite.File {
	t.Helper()
	data, err := os.ReadFile("../../formats/aseprite/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	f, err := aseprite.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// cellOf rebuilds frame i of a packed atlas as its untrimmed cell.
func cellOf(a *Atlas, sheet *image.NRGBA, i int) *image.NRGBA {
	f := a.Frames[i]
	cell := image.NewNRGBA(image.Rect(0, 0, a.CellWidth, a.CellHeight))
	ox, oy := 0, 0
	if a.Trimmed {
		ox, oy = f.Trim[0], f.Trim[1]
	}
	for y := range f.H {
		for x := range f.W {
			cell.SetNRGBA(ox+x, oy+y, sheet.NRGBAAt(f.X+x, f.Y+y))
		}
	}
	return cell
}

// TestFromAseprite packs the specification-built RGBA fixture: one composite per frame, trimmed, with its durations, ping-pong tag, 9-slice and layers carried into both atlas formats, and every packed frame the composite Aseprite draws.
func TestFromAseprite(t *testing.T) {
	f := asepriteFixture(t, "rgba.aseprite")
	at, sheet, err := FromAseprite(f, AsepriteOptions{Image: "hero.png", Name: "hero", Trim: true, PivotX: 0.5, PivotY: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(at.Frames) != 2 || at.CellWidth != 4 || at.CellHeight != 3 || at.FPS != 0 {
		t.Fatalf("atlas %+v", at)
	}
	if at.Frames[0].Name != "hero_0001" || at.Frames[1].Duration != 150 || at.Frames[0].Clip != "walk" {
		t.Errorf("frames %+v", at.Frames)
	}
	for i := range f.Frames {
		want, _ := f.Render(i, nil)
		if got := cellOf(at, sheet, i); !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("frame %d packs %v, want %v", i, got.Pix, want.Pix)
		}
	}
	wantTags := []TagInfo{{Name: "walk", From: 0, To: 1, Direction: "pingpong", Repeat: 2, Color: "#0a141eff"}}
	if !reflect.DeepEqual(at.Tags, wantTags) || len(at.Clips) != 1 || at.Clips[0].Loop {
		t.Errorf("tags %+v clips %+v", at.Tags, at.Clips)
	}
	wantSlices := []SliceInfo{{Name: "hit", Keys: []SliceKey{{Frame: 0, Bounds: [4]int{0, 0, 4, 3}, Center: &[4]int{1, 1, 2, 1}, Pivot: &[2]int{2, 3}}}}}
	if !reflect.DeepEqual(at.Slices, wantSlices) {
		t.Errorf("slices %+v", at.Slices)
	}
	if len(at.Layers) != 3 || at.Layers[1] != (LayerInfo{Name: "top", Opacity: 128, BlendMode: "normal", Color: "#01020304", Data: "note"}) {
		t.Errorf("layers %+v", at.Layers)
	}

	data, err := Encode(at, FormatTexturePacker)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Frames map[string]struct {
			Duration int `json:"duration"`
		} `json:"frames"`
		Meta struct {
			FrameTags []map[string]any `json:"frameTags"`
			Slices    []map[string]any `json:"slices"`
			Layers    []map[string]any `json:"layers"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Frames["hero_0001"].Duration != 100 || doc.Frames["hero_0002"].Duration != 150 {
		t.Errorf("durations %+v", doc.Frames)
	}
	if tag := doc.Meta.FrameTags; len(tag) != 1 || tag[0]["direction"] != "pingpong" || tag[0]["repeat"] != "2" || tag[0]["color"] != "#0a141eff" {
		t.Errorf("frame tags %v", tag)
	}
	if s := doc.Meta.Slices; len(s) != 1 || !reflect.DeepEqual(s[0]["keys"], []any{map[string]any{"frame": 0.0, "bounds": map[string]any{"x": 0.0, "y": 0.0, "w": 4.0, "h": 3.0}, "center": map[string]any{"x": 1.0, "y": 1.0, "w": 2.0, "h": 1.0}, "pivot": map[string]any{"x": 2.0, "y": 3.0}}}) {
		t.Errorf("slices %v", s)
	}
	if l := doc.Meta.Layers; len(l) != 3 || l[1]["blendMode"] != "normal" || l[1]["opacity"] != 128.0 {
		t.Errorf("layers %v", l)
	}

	// The same file packs to the same bytes.
	again, sheet2, err := FromAseprite(f, AsepriteOptions{Image: "hero.png", Name: "hero", Trim: true, PivotX: 0.5, PivotY: 1})
	if err != nil {
		t.Fatal(err)
	}
	data2, _ := Encode(again, FormatTexturePacker)
	if !bytes.Equal(data, data2) || !bytes.Equal(sheet.Pix, sheet2.Pix) {
		t.Error("packing is not deterministic")
	}
}

// TestFromAsepriteLayers splits the fixture's visible layers into frames of their own, with a tag and slice key per layer, and picks layers by name or all of them.
func TestFromAsepriteLayers(t *testing.T) {
	f := asepriteFixture(t, "rgba.aseprite")
	at, sheet, err := FromAseprite(f, AsepriteOptions{Name: "hero", SplitLayers: true})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, fr := range at.Frames {
		names = append(names, fr.Name)
	}
	if want := []string{"hero_bg_0001", "hero_bg_0002", "hero_top_0001", "hero_top_0002"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("frames %v", names)
	}
	if len(at.Tags) != 2 || at.Tags[1].Name != "walk_top" || at.Tags[1].From != 2 || at.Tags[1].To != 3 {
		t.Errorf("tags %+v", at.Tags)
	}
	if k := at.Slices[0].Keys; len(k) != 2 || k[1].Frame != 2 {
		t.Errorf("slice keys %+v", k)
	}
	// The top layer alone keeps its half opacity.
	if got := cellOf(at, sheet, 2).NRGBAAt(1, 1); got != (color.NRGBA{0, 0, 255, 128}) {
		t.Errorf("top layer (1,1) = %v", got)
	}

	at, sheet, err = FromAseprite(f, AsepriteOptions{Layers: []string{"hidden"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := cellOf(at, sheet, 0); got.NRGBAAt(0, 0) != (color.NRGBA{0, 255, 0, 255}) || got.NRGBAAt(1, 1).A != 0 {
		t.Errorf("hidden layer alone: %v", got.Pix)
	}
	at, sheet, _ = FromAseprite(f, AsepriteOptions{AllLayers: true})
	if got := cellOf(at, sheet, 0).NRGBAAt(0, 0); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("all layers (0,0) = %v", got)
	}
	if _, _, err := FromAseprite(f, AsepriteOptions{Layers: []string{"nope"}}); err == nil {
		t.Error("an unknown layer name packed")
	}
}

// TestAsepriteRoundTrip takes the fixture through an atlas in each format and back to an .aseprite file, which must draw the same frames with the same durations, tags and slices.
func TestAsepriteRoundTrip(t *testing.T) {
	for _, name := range []string{"rgba.aseprite", "indexed.aseprite"} {
		f := asepriteFixture(t, name)
		at, sheet, err := FromAseprite(f, AsepriteOptions{Name: "s", Trim: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, format := range []string{FormatTexturePacker, FormatKiln} {
			data, err := Encode(at, format)
			if err != nil {
				t.Fatal(err)
			}
			back, err := DecodeAtlas(data)
			if err != nil {
				t.Fatalf("%s %s: %v", name, format, err)
			}
			out, err := ToAseprite(back, sheet)
			if err != nil {
				t.Fatalf("%s %s: %v", name, format, err)
			}
			enc, err := aseprite.Encode(out)
			if err != nil {
				t.Fatal(err)
			}
			re, err := aseprite.Decode(enc)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(re, out) {
				t.Errorf("%s %s: the written file decodes differently", name, format)
			}
			if re.Width != f.Width || re.Height != f.Height || len(re.Frames) != len(f.Frames) {
				t.Fatalf("%s %s: %dx%d with %d frames", name, format, re.Width, re.Height, len(re.Frames))
			}
			for i := range f.Frames {
				want, _ := f.Render(i, nil)
				got, err := re.Render(i, nil)
				if err != nil || !bytes.Equal(got.Pix, want.Pix) {
					t.Errorf("%s %s frame %d: %v %v, want %v", name, format, i, err, got.Pix, want.Pix)
				}
				if re.Frames[i].Duration != f.Frames[i].Duration {
					t.Errorf("%s %s frame %d lasts %d ms, want %d", name, format, i, re.Frames[i].Duration, f.Frames[i].Duration)
				}
			}
			for i := range f.Tags {
				g, w := re.Tags[i], f.Tags[i]
				if g.Name != w.Name || g.From != w.From || g.To != w.To || g.Dir != w.Dir || g.Repeat != w.Repeat || !reflect.DeepEqual(g.UserData.Color, w.UserData.Color) {
					t.Errorf("%s %s tag %+v, want %+v", name, format, g, w)
				}
			}
			if len(re.Tags) != len(f.Tags) {
				t.Errorf("%s %s: %d tags, want %d", name, format, len(re.Tags), len(f.Tags))
			}
			for i := range f.Slices {
				if !reflect.DeepEqual(re.Slices[i].Keys, f.Slices[i].Keys) || re.Slices[i].Name != f.Slices[i].Name {
					t.Errorf("%s %s slice %+v, want %+v", name, format, re.Slices[i], f.Slices[i])
				}
			}
		}
	}
}

// TestToAsepriteFromSprite writes a kiln-style atlas, with a mirrored frame, repeated pictures, a clip, a point and a hitbox, as an .aseprite file: the mirrored frame drawn mirrored, a repeated picture as a linked cel, the clip a tag played once, the point a one-pixel slice and the hitbox a slice of its bounds.
func TestToAsepriteFromSprite(t *testing.T) {
	sheet := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	sheet.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	sheet.SetNRGBA(2, 0, color.NRGBA{0, 255, 0, 200})
	at := &Atlas{
		Version: 1, CellWidth: 2, CellHeight: 2, Directions: 1, FPS: 10,
		Clips:    []ClipInfo{{Name: "idle", Frames: 3}},
		Points:   []string{"hand"},
		Hitboxes: []string{"body"},
		Frames: []Frame{
			{Name: "idle_0001", Clip: "idle", X: 0, Y: 0, W: 2, H: 2, Points: map[string][2]float64{"hand": {1.5, 0.25}}, Boxes: map[string][4]float64{"body": {0, 0, 1.5, 2}}},
			{Name: "idle_0002", Clip: "idle", X: 2, Y: 0, W: 2, H: 2},
			{Name: "idle_0003", Clip: "idle", X: 0, Y: 0, W: 2, H: 2, FlipX: true, Points: map[string][2]float64{"hand": {0, 1}}},
			{Name: "still", X: 0, Y: 0, W: 2, H: 2},
		},
	}
	f, err := ToAseprite(at, sheet)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Frames) != 4 || f.Frames[0].Duration != 100 || len(f.Palette) != 2 {
		t.Fatalf("file %+v", f)
	}
	if c := f.Frames[3].Cels[0]; c.Link != 0 {
		t.Errorf("a repeated picture is not linked: %+v", c)
	}
	img, _ := f.Render(2, nil)
	if img.NRGBAAt(1, 0) != (color.NRGBA{255, 0, 0, 255}) || img.NRGBAAt(0, 0).A != 0 {
		t.Errorf("mirrored frame %v", img.Pix)
	}
	if want := []aseprite.Tag{{Name: "idle", From: 0, To: 2, Dir: aseprite.Forward, Repeat: 1, UserData: aseprite.UserData{}}}; !reflect.DeepEqual(f.Tags, want) {
		t.Errorf("tags %+v", f.Tags)
	}
	if len(f.Slices) != 2 {
		t.Fatalf("slices %+v", f.Slices)
	}
	hand, body := f.Slices[0], f.Slices[1]
	if hand.Name != "hand" || len(hand.Keys) != 4 || hand.Keys[3].Frame != 3 || hand.Keys[0].Bounds != image.Rect(1, 0, 2, 1) || hand.Keys[1].Bounds != (image.Rectangle{}) || hand.Keys[2].Bounds != image.Rect(0, 1, 1, 2) {
		t.Errorf("point slice %+v", hand)
	}
	if body.Name != "body" || len(body.Keys) != 2 || body.Keys[0].Bounds != image.Rect(0, 0, 2, 2) || body.Keys[1].Frame != 1 {
		t.Errorf("hitbox slice %+v", body)
	}
	if _, err := aseprite.Encode(f); err != nil {
		t.Fatal(err)
	}

	at.Frames[1].X = 3
	if _, err := ToAseprite(at, sheet); err == nil {
		t.Error("a frame outside the sheet converted")
	}
}

// TestDecodeAtlasHashOrder keeps a TexturePacker hash's frames in the file's order, not sorted by name, and reads Aseprite's string repeat.
func TestDecodeAtlasHashOrder(t *testing.T) {
	data := []byte(`{"frames": {"b": {"frame": {"x": 0, "y": 0, "w": 1, "h": 1}, "sourceSize": {"w": 2, "h": 3}, "duration": 40}, "a": {"frame": {"x": 1, "y": 0, "w": 1, "h": 1}, "trimmed": true, "spriteSourceSize": {"x": 1, "y": 2, "w": 1, "h": 1}, "sourceSize": {"w": 2, "h": 3}}},
"meta": {"image": "s.png", "size": {"w": 2, "h": 1}, "frameTags": [{"name": "t", "from": 0, "to": 1, "direction": "reverse", "repeat": "3"}]}}`)
	a, err := DecodeAtlas(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Frames) != 2 || a.Frames[0].Name != "b" || a.Frames[1].Name != "a" || a.Frames[0].Duration != 40 || !a.Trimmed || !reflect.DeepEqual(a.Frames[1].Trim, []int{1, 2, 1, 1}) || a.CellWidth != 2 || a.CellHeight != 3 {
		t.Errorf("atlas %+v", a)
	}
	if len(a.Tags) != 1 || a.Tags[0].Repeat != 3 || a.Tags[0].Direction != "reverse" {
		t.Errorf("tags %+v", a.Tags)
	}
	if _, err := DecodeAtlas([]byte(`{"frames": {"x": {"frame": {"x": 0, "y": 0, "w": 1, "h": 1}, "rotated": true}}, "meta": {}}`)); err == nil {
		t.Error("a rotated frame decoded")
	}
}
