package spritesheet

import (
	"encoding/json"
	"image"
	"reflect"
	"testing"
)

// TestSliced places sliced frames in one cell with every anchor on the pivot, a raised frame (its anchor below its pixels) included, and encodes their clips as frame tags.
func TestSliced(t *testing.T) {
	frames := []SlicedFrame{
		{Rect: image.Rect(0, 0, 10, 20), AnchorX: 5, AnchorY: 20, Clip: 0},
		{Rect: image.Rect(20, 0, 36, 16), AnchorX: 24, AnchorY: 20, Clip: 0},
		{Rect: image.Rect(0, 30, 8, 40), AnchorX: 4, AnchorY: 40, Clip: 1},
	}
	clips := []ClipInfo{{Name: "idle"}, {Name: "walk", Loop: true}}
	at := Sliced(frames, SlicedOptions{Image: "hero.png", Name: "hero", Width: 40, Height: 40, FPS: 12, Clips: clips})
	if at.CellWidth != 17 || at.CellHeight != 20 || !at.Trimmed || at.FramesPerDir != 2 {
		t.Fatalf("atlas %+v", at)
	}
	if clips[0].Frames != 0 || at.Clips[0].Frames != 2 || at.Clips[1].Frames != 1 {
		t.Fatalf("clip frame counts %+v (caller's %+v)", at.Clips, clips)
	}
	wantTrim := [][]int{{0, 0, 10, 20}, {1, 0, 16, 16}, {1, 10, 8, 10}}
	wantNames := []string{"idle_0001", "idle_0002", "walk_0001"}
	for i, f := range at.Frames {
		if f.Name != wantNames[i] || !reflect.DeepEqual(f.Trim, wantTrim[i]) || f.PivotX != round4(5.0/17) || f.PivotY != 1 {
			t.Errorf("frame %d: %+v", i, f)
		}
		// The anchor on the sheet is where the pivot falls once the trimmed frame is placed in its cell.
		ax := f.X - f.Trim[0] + int(f.PivotX*float64(at.CellWidth)+0.5)
		ay := f.Y - f.Trim[1] + int(f.PivotY*float64(at.CellHeight)+0.5)
		if ax != frames[i].AnchorX || ay != frames[i].AnchorY {
			t.Errorf("frame %d anchors at (%d, %d), want (%d, %d)", i, ax, ay, frames[i].AnchorX, frames[i].AnchorY)
		}
	}

	data, err := Encode(at, FormatTexturePacker)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Frames map[string]struct {
			Trimmed  bool `json:"trimmed"`
			Duration int  `json:"duration"`
		} `json:"frames"`
		Meta struct {
			Image     string `json:"image"`
			FrameTags []struct {
				Name   string `json:"name"`
				From   int    `json:"from"`
				To     int    `json:"to"`
				Repeat string `json:"repeat"`
			} `json:"frameTags"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Meta.Image != "hero.png" || len(doc.Frames) != 3 || !doc.Frames["walk_0001"].Trimmed || doc.Frames["idle_0002"].Duration != 83 {
		t.Fatalf("texturepacker atlas %s", data)
	}
	tags := doc.Meta.FrameTags
	if len(tags) != 2 || tags[0].Name != "idle" || tags[0].From != 0 || tags[0].To != 1 || tags[0].Repeat != "1" || tags[1].Name != "walk" || tags[1].From != 2 || tags[1].Repeat != "" {
		t.Fatalf("frame tags %+v", tags)
	}

	// Frames of no clip are named after the sheet and carry no tags.
	static := Sliced([]SlicedFrame{{Rect: image.Rect(0, 0, 4, 4), AnchorX: 2, AnchorY: 4, Clip: -1}}, SlicedOptions{Image: "p.png", Name: "props", Width: 4, Height: 4, FPS: 12})
	if static.Frames[0].Name != "props_0001" || static.FramesPerDir != 1 || len(static.Clips) != 0 {
		t.Fatalf("static atlas %+v", static)
	}
	data, err = Encode(static, FormatTexturePacker)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Meta struct {
			FrameTags []any `json:"frameTags"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &d); err != nil || len(d.Meta.FrameTags) != 0 {
		t.Fatalf("static atlas tags: %s", data)
	}
}
