package spriteframes

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

var green = color.NRGBA{0, 255, 0, 255}

// synth draws n frames of a character on a green screen whose pose repeats every period frames: a body that bobs, a head and an arm that swings out to arm pixels and back, so no two phases look alike. The whole character also wanders inside the canvas by an amount that does not repeat with the pose, as a video model's subject does, so only anchored frames repeat exactly. fringe adds a one-pixel ring of green spill around the body.
func synth(n, period, arm int, fringe bool) []*image.NRGBA {
	bob := []int{0, 1, 2, 1, 0, -1, -2, -1}
	swing := []int{0, 1, 2, 3, 4, 3, 2, 1}
	out := make([]*image.NRGBA, n)
	for i := range out {
		img := image.NewNRGBA(image.Rect(0, 0, 40, 30))
		for p := 0; p < len(img.Pix); p += 4 {
			copy(img.Pix[p:], []uint8{green.R, green.G, green.B, 255})
		}
		ph := i % period
		jx, jy := (i*i)%5-2, (i*i*i)%3-1
		x0, bottom := 15+jx, 27+jy
		top := bottom - 12 - bob[ph*len(bob)/period]
		fill := func(r image.Rectangle, c color.NRGBA) {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					img.SetNRGBA(x, y, c)
				}
			}
		}
		body := image.Rect(x0, top, x0+8, bottom)
		head := image.Rect(x0+2, top-4, x0+6, top)
		if fringe {
			fill(body.Inset(-1), color.NRGBA{40, 220, 40, 255})
			fill(head.Inset(-1), color.NRGBA{40, 220, 40, 255})
		}
		fill(body, color.NRGBA{200, 60, 40, 255})
		fill(head, color.NRGBA{240, 200, 160, 255})
		if a := (arm*swing[ph*len(swing)/period] + 2) / 4; a > 0 {
			fill(image.Rect(x0+8, top+3, x0+8+a, top+5), color.NRGBA{40, 60, 200, 255})
		}
		out[i] = img
	}
	return out
}

func defaults() Options {
	return Options{Key: KeyAuto, Tolerance: 0.25, Softness: 0.1, Despill: 1, Loop: LoopAuto, Anchor: AnchorBottomCenter, Trim: true}
}

func run(t *testing.T, seq *Sequence, o Options) *Result {
	t.Helper()
	res, err := Process(seq, o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestKeyRemovesTheBackdrop(t *testing.T) {
	res := run(t, &Sequence{Frames: synth(16, 8, 2, true), Source: SourcePNG}, defaults())
	k := res.Report.Key
	if k.Mode != KeyAuto || k.Color != "#00ff00" || len(k.ResidueFrames) != 0 {
		t.Fatalf("key %+v", k)
	}
	for i, f := range res.Frames {
		for p := 0; p < len(f.Image.Pix); p += 4 {
			px := f.Image.Pix[p : p+4]
			if px[3] > 0 && int(px[1])-int(max(px[0], px[2])) > 100 {
				t.Fatalf("frame %d keeps a green pixel %v", i, px)
			}
		}
		if f.Image.NRGBAAt(0, 0).A != 0 {
			t.Fatalf("frame %d corner is opaque", i)
		}
	}
}

func TestKeyResidueWithoutDespill(t *testing.T) {
	o := defaults()
	o.Despill = 0
	res := run(t, &Sequence{Frames: synth(16, 8, 2, true), Source: SourcePNG}, o)
	if res.Report.Key.Residue <= ResidueLimit || len(res.Report.Key.ResidueFrames) != 16 {
		t.Fatalf("residue %v frames %v", res.Report.Key.Residue, res.Report.Key.ResidueFrames)
	}
	o.Key = "#00ff00"
	o.Despill = 1
	res = run(t, &Sequence{Frames: synth(16, 8, 2, true), Source: SourcePNG}, o)
	if res.Report.Key.Mode != "color" || len(res.Report.Key.ResidueFrames) != 0 {
		t.Fatalf("despilled key %+v", res.Report.Key)
	}
}

func TestKeyAutoSkipsTransparentFrames(t *testing.T) {
	frames := synth(12, 4, 0, false)
	keyed := run(t, &Sequence{Frames: frames, Source: SourcePNG}, Options{Key: KeyAuto, Tolerance: 0.25, Loop: LoopNone, Anchor: AnchorNone})
	again := make([]*image.NRGBA, len(keyed.Frames))
	for i, f := range keyed.Frames {
		again[i] = f.Image
	}
	res := run(t, &Sequence{Frames: again, Source: SourcePNG}, Options{Key: KeyAuto, Tolerance: 0.25, Loop: LoopNone, Anchor: AnchorNone})
	if res.Report.Key.Mode != "transparent" || res.Report.Key.Color != "" {
		t.Fatalf("key %+v", res.Report.Key)
	}
}

func TestLoopFindsTheCycle(t *testing.T) {
	o := defaults()
	o.MaxLoop = 10
	res := run(t, &Sequence{Frames: synth(20, 8, 2, false), Source: SourcePNG}, o)
	l := res.Report.Loop
	if l.Mode != LoopAuto || l.Start != 0 || l.End != 8 || len(res.Frames) != 8 {
		t.Fatalf("loop %+v, %d frames", l, len(res.Frames))
	}
	if l.PoorSeam() || l.SeamRatio != 1 || l.SeamScore == 0 {
		t.Fatalf("seam of an exact cycle %+v", l)
	}
	// Without anchoring the wandering subject never repeats exactly, which the seam measures.
	o.Anchor = AnchorNone
	res = run(t, &Sequence{Frames: synth(20, 8, 2, false), Source: SourcePNG}, o)
	if res.Report.Loop.SeamScore == 0 {
		t.Fatalf("unanchored seam %+v", res.Report.Loop)
	}
}

func TestLoopRangeAndPoorSeam(t *testing.T) {
	// A bar that only grows never returns to its first frame.
	frames := make([]*image.NRGBA, 10)
	for i := range frames {
		img := image.NewNRGBA(image.Rect(0, 0, 24, 8))
		for x := 0; x <= 2*i; x++ {
			for y := 2; y < 6; y++ {
				img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
		frames[i] = img
	}
	o := Options{Key: KeyNone, Loop: "0:10", Anchor: AnchorNone}
	res := run(t, &Sequence{Frames: frames, Source: SourcePNG}, o)
	l := res.Report.Loop
	if l.Mode != "range" || l.Start != 0 || l.End != 10 || !l.PoorSeam() {
		t.Fatalf("loop %+v", l)
	}
	o.Loop = "2:5"
	if res = run(t, &Sequence{Frames: frames, Source: SourcePNG}, o); len(res.Frames) != 3 || res.Frames[0].Source[0] != 2 {
		t.Fatalf("range 2:5 gave %d frames from %v", len(res.Frames), res.Frames[0].Source)
	}
	for _, bad := range []string{"3", "4:5", "-1:4", "a:b"} {
		o.Loop = bad
		if err := o.Validate(); err == nil {
			t.Errorf("-loop %s accepted", bad)
		}
	}
	o.Loop = "0:11"
	if _, err := Process(&Sequence{Frames: frames, Source: SourcePNG}, o); err == nil {
		t.Error("a range past the frames was accepted")
	}
}

func TestAnchorHoldsTheFeet(t *testing.T) {
	o := defaults()
	o.Loop = LoopNone
	res := run(t, &Sequence{Frames: synth(12, 8, 2, false), Source: SourcePNG}, o)
	r := res.Report
	if r.Anchor.Pivot == nil || *r.Anchor.Pivot != [2]float64{0.5, 1} || len(r.Anchor.Offsets) != 12 {
		t.Fatalf("anchor %+v", r.Anchor)
	}
	for i, f := range res.Frames {
		b := alphaBounds(f.Image)
		if b.Max.Y != f.Image.Rect.Dy() {
			t.Errorf("frame %d stands at %d, not the cell's bottom %d", i, b.Max.Y, f.Image.Rect.Dy())
		}
		if c := b.Min.X + b.Max.X; c < f.Image.Rect.Dx()-1 || c > f.Image.Rect.Dx()+1 {
			t.Errorf("frame %d box %v is off centre in %d", i, b, f.Image.Rect.Dx())
		}
	}
	if r.Anchor.Drifts(r.Cell[0]) {
		t.Errorf("a short arm drifts %+v", r.Anchor)
	}
	// Shift moves each source box onto the cell's bottom centre.
	for _, off := range r.Anchor.Offsets {
		if off.Box[1]+off.Box[3]+off.Shift[1] != r.Cell[1]+r.Trim[1] {
			t.Errorf("offset %+v does not land on the bottom of %v", off, r.Cell)
		}
	}
	// Unanchored, the same frames wander.
	o.Anchor = AnchorNone
	if res = run(t, &Sequence{Frames: synth(12, 8, 2, false), Source: SourcePNG}, o); !res.Report.Anchor.Drifts(res.Report.Cell[0]) || len(res.Report.Anchor.DriftFrames) == 0 {
		t.Errorf("unanchored drift %+v in %v", res.Report.Anchor, res.Report.Cell)
	}
}

func TestAnchorDriftFromAReachingArm(t *testing.T) {
	o := defaults()
	o.Loop = LoopNone
	res := run(t, &Sequence{Frames: synth(8, 8, 14, false), Source: SourcePNG}, o)
	if !res.Report.Anchor.Drifts(res.Report.Cell[0]) {
		t.Fatalf("a 14-pixel arm does not drift: %+v in %v", res.Report.Anchor, res.Report.Cell)
	}
}

func TestScaleAndTiming(t *testing.T) {
	o := defaults()
	o.Loop, o.Height = LoopNone, 32
	res := run(t, &Sequence{Frames: synth(12, 8, 2, false), Source: SourcePNG}, o)
	r := res.Report
	if r.Size[1] != 32 || r.Size[0] != max(1, (r.Cell[0]*32+r.Cell[1]/2)/r.Cell[1]) || res.Frames[0].Image.Rect.Dy() != 32 {
		t.Fatalf("size %v from cell %v", r.Size, r.Cell)
	}
	if r.FPS != DefaultFPS || r.DurationMs != 1000 {
		t.Fatalf("fps %v duration %d", r.FPS, r.DurationMs)
	}
	for _, f := range res.Frames {
		if f.DurationMs != 83 && f.DurationMs != 84 {
			t.Fatalf("frame time %d at 12 fps", f.DurationMs)
		}
	}
	// Nearest-neighbour scaling keeps only colours the source has.
	src := map[color.NRGBA]bool{{}: true}
	for _, f := range synth(12, 8, 2, false) {
		for p := 0; p < len(f.Pix); p += 4 {
			src[color.NRGBA{f.Pix[p], f.Pix[p+1], f.Pix[p+2], f.Pix[p+3]}] = true
		}
	}
	for _, f := range res.Frames {
		for p := 0; p < len(f.Image.Pix); p += 4 {
			c := color.NRGBA{f.Image.Pix[p], f.Image.Pix[p+1], f.Image.Pix[p+2], f.Image.Pix[p+3]}
			if c.A == 0 {
				c = color.NRGBA{}
			}
			if !src[c] {
				t.Fatalf("scaled frame has a new colour %v", c)
			}
		}
	}
	o.Height, o.Scale, o.FPS = 0, 0.5, 25
	res = run(t, &Sequence{Frames: synth(12, 8, 2, false), Source: SourcePNG, FPS: 8}, o)
	if res.Report.Size[0] != (res.Report.Cell[0]+1)/2 || res.Report.FPS != 25 || res.Frames[0].DurationMs != 40 {
		t.Fatalf("scale 0.5 at 25 fps: %+v", res.Report)
	}
	o.FPS = 0
	if res = run(t, &Sequence{Frames: synth(12, 8, 2, false), Source: SourcePNG, FPS: 8}, o); res.Frames[0].DurationMs != 125 {
		t.Fatalf("manifest fps 8 gave %d ms", res.Frames[0].DurationMs)
	}
}

func TestDedupeMergesHolds(t *testing.T) {
	base := synth(3, 3, 2, false)
	// Each pose holds for two frames, as video at twice the animation's rate does.
	frames := []*image.NRGBA{base[0], base[0], base[1], base[1], base[2], base[2]}
	seq := &Sequence{Frames: frames, Source: SourceGIF, Durations: []int{100, 100, 50, 50, 70, 30}}
	o := Options{Key: KeyAuto, Tolerance: 0.25, Loop: LoopNone, Anchor: AnchorNone, Dedupe: true}
	res := run(t, seq, o)
	if res.Report.FramesIn != 6 || res.Report.FramesOut != 3 || res.Report.FPS != 0 {
		t.Fatalf("report %+v", res.Report)
	}
	for i, want := range []int{200, 100, 100} {
		if f := res.Frames[i]; f.DurationMs != want || len(f.Source) != 2 || f.Source[0] != 2*i {
			t.Errorf("frame %d: %d ms from %v, want %d ms", i, f.DurationMs, f.Source, want)
		}
	}
	o.Dedupe = false
	if res = run(t, seq, o); res.Report.FramesOut != 6 {
		t.Errorf("without -dedupe %d frames", res.Report.FramesOut)
	}
}

func TestLoadPNGsGlobAndGIF(t *testing.T) {
	dir := t.TempDir()
	frames := synth(10, 5, 2, false)
	for i, f := range frames {
		if err := mediaexr.WritePNG(filepath.Join(dir, fmt.Sprintf("f-%d.png", i)), f); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{dir}, {filepath.Join(dir, "f-*.png")}} {
		seq, err := Load(args)
		if err != nil {
			t.Fatal(err)
		}
		// Natural order puts f-2 before f-10's place, so frame 9 is f-9.
		if len(seq.Frames) != 10 || filepath.Base(seq.Paths[9]) != "f-9.png" || !bytes.Equal(seq.Frames[3].Pix, frames[3].Pix) {
			t.Fatalf("%v: %d frames, paths %v", args, len(seq.Frames), seq.Paths)
		}
	}
	rgba := make([]*image.RGBA, len(frames))
	for i, f := range frames {
		rgba[i] = image.NewRGBA(f.Rect)
		copy(rgba[i].Pix, f.Pix)
	}
	gifPath := filepath.Join(dir, "walk.gif")
	if err := mediacore.WriteGIF(gifPath, rgba, 10, true); err != nil {
		t.Fatal(err)
	}
	seq, err := Load([]string{gifPath})
	if err != nil {
		t.Fatal(err)
	}
	if seq.Source != SourceGIF || len(seq.Frames) != 10 || seq.Durations[0] != 100 {
		t.Fatalf("gif: %s, %d frames, %v", seq.Source, len(seq.Frames), seq.Durations)
	}
	o := defaults()
	o.MaxLoop = 6
	res := run(t, seq, o)
	if res.Report.Key.Color == "" || res.Report.Loop.End-res.Report.Loop.Start != 5 || res.Frames[0].DurationMs != 100 {
		t.Fatalf("gif flipbook %+v", res.Report)
	}
	if _, err := Load([]string{gifPath, dir}); err == nil {
		t.Error("a GIF with other inputs was accepted")
	}
}

func TestLoadRefusesAPNGAndMixedSizes(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(typ string, data []byte) {
		_ = binary.Write(&buf, binary.BigEndian, uint32(len(data)))
		buf.WriteString(typ)
		buf.Write(data)
		_ = binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	}
	chunk("IHDR", []byte{0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0})
	chunk("acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0})
	chunk("IEND", nil)
	apng := filepath.Join(dir, "anim.png")
	if err := os.WriteFile(apng, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load([]string{apng}); err == nil || !bytes.Contains([]byte(err.Error()), []byte("animated PNG")) {
		t.Fatalf("APNG: %v", err)
	}
	_ = mediaexr.WritePNG(filepath.Join(dir, "a.png"), image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	_ = mediaexr.WritePNG(filepath.Join(dir, "b.png"), image.NewNRGBA(image.Rect(0, 0, 5, 4)))
	if _, err := Load([]string{filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")}); err == nil {
		t.Error("frames of two sizes were accepted")
	}
}

func TestProcessIsDeterministic(t *testing.T) {
	o := defaults()
	o.Height, o.Dedupe = 16, true
	a := run(t, &Sequence{Frames: synth(20, 8, 2, true), Source: SourcePNG}, o)
	b := run(t, &Sequence{Frames: synth(20, 8, 2, true), Source: SourcePNG}, o)
	ja, _ := json.Marshal(a.Report)
	jb, _ := json.Marshal(b.Report)
	if !bytes.Equal(ja, jb) || len(a.Frames) != len(b.Frames) {
		t.Fatalf("reports differ:\n%s\n%s", ja, jb)
	}
	for i := range a.Frames {
		if !bytes.Equal(a.Frames[i].Image.Pix, b.Frames[i].Image.Pix) {
			t.Fatalf("frame %d differs", i)
		}
	}
}

func TestAtlasCarriesTiming(t *testing.T) {
	o := defaults()
	o.MaxLoop, o.FPS = 10, 10
	res := run(t, &Sequence{Frames: synth(20, 8, 2, false), Source: SourcePNG}, o)
	dir := t.TempDir()
	at, err := WriteAtlas(res, dir, AtlasOptions{Format: "phaser", Name: "walk", Pad: 2, Loop: true})
	if err != nil {
		t.Fatal(err)
	}
	if !at.Timed || len(at.Frames) != 8 || filepath.Base(at.MetaFile) != "walk.json" {
		t.Fatalf("atlas %+v", at)
	}
	data, _ := os.ReadFile(at.MetaFile)
	png, _ := os.ReadFile(at.Image)
	loaded, err := sprite.LoadAtlas(core.ImageSource{Data: png}, data)
	if err != nil {
		t.Fatal(err)
	}
	anim, ok := loaded.Animations["walk"]
	if !ok || len(anim.Frames) != 8 || !anim.Loop || anim.Frames[0].Duration.Milliseconds() != 100 {
		t.Fatalf("animation %+v", anim)
	}
	if f := loaded.Frames["walk_000"]; f.PivotY != f.Height || f.PivotX != f.Width/2 || int(f.Height) != res.Report.Size[1] {
		t.Fatalf("pivot %v,%v of %vx%v", f.PivotX, f.PivotY, f.Width, f.Height)
	}
	godot, err := WriteAtlas(res, dir, AtlasOptions{Format: "godot", Name: "walk", Loop: false})
	if err != nil {
		t.Fatal(err)
	}
	tres, _ := os.ReadFile(godot.MetaFile)
	if !bytes.Contains(tres, []byte(`"speed": 10.0`)) || !bytes.Contains(tres, []byte(`"loop": false`)) || bytes.Count(tres, []byte(`"duration": 1.0,`)) != 8 {
		t.Fatalf("godot timing:\n%s", tres)
	}
	kj, err := WriteAtlas(res, dir, AtlasOptions{Format: "json", Name: "kiln", Loop: true})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Loop    bool `json:"loop"`
		Sprites []struct {
			Duration int `json:"duration"`
		} `json:"sprites"`
	}
	data, _ = os.ReadFile(kj.MetaFile)
	if err := json.Unmarshal(data, &doc); err != nil || !doc.Loop || len(doc.Sprites) != 8 || doc.Sprites[0].Duration != 100 {
		t.Fatalf("json timing %v: %s", err, data)
	}
	// The default atlas is nearly square and no larger than -pow2's, which rounds its sides up.
	pot, err := WriteAtlas(res, dir, AtlasOptions{Format: "phaser", Name: "pot", Pad: 2, Pow2: true})
	if err != nil || pot.Width&(pot.Width-1) != 0 || pot.Height&(pot.Height-1) != 0 {
		t.Fatalf("pow2 atlas %v %dx%d", err, pot.Width, pot.Height)
	}
	if at.Width*at.Height > pot.Width*pot.Height || max(at.Width, at.Height) > 2*min(at.Width, at.Height) {
		t.Errorf("atlas %dx%d against pow2 %dx%d", at.Width, at.Height, pot.Width, pot.Height)
	}
	if lib, err := WriteAtlas(res, dir, AtlasOptions{Format: "libgdx", Name: "gdx"}); err != nil || lib.Timed {
		t.Fatalf("libgdx %v %+v", err, lib)
	}
}

func TestAsepriteAndGIFOutputs(t *testing.T) {
	o := defaults()
	o.Loop = LoopNone
	res := run(t, &Sequence{Frames: synth(6, 6, 2, false), Source: SourceGIF, Durations: []int{80, 80, 80, 80, 80, 120}}, o)
	f, err := aseprite.Decode(mustEncode(t, Aseprite(res, "walk", false)))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Frames) != 6 || f.Frames[5].Duration != 120 || len(f.Tags) != 1 || f.Tags[0].Repeat != 1 || f.Width != res.Report.Size[0] {
		t.Fatalf("aseprite %dx%d, %d frames, tags %+v", f.Width, f.Height, len(f.Frames), f.Tags)
	}
	path := filepath.Join(t.TempDir(), "p.gif")
	if err := WriteGIF(path, res, false); err != nil {
		t.Fatal(err)
	}
	seq, err := LoadGIF(path)
	if err != nil {
		t.Fatal(err)
	}
	s := PreviewScale(res.Report.Size[1])
	if len(seq.Frames) != 6 || seq.Durations[5] != 120 || seq.Frames[0].Rect.Dy() != res.Report.Size[1]*s {
		t.Fatalf("preview %d frames %v, %v", len(seq.Frames), seq.Durations, seq.Frames[0].Rect)
	}
}

func mustEncode(t *testing.T, f *aseprite.File) []byte {
	t.Helper()
	b, err := aseprite.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestFlipbookGolden holds the keyed, anchored, looped and scaled frames side by side, at most 64x36 pixels.
func TestFlipbookGolden(t *testing.T) {
	o := defaults()
	o.MaxLoop, o.Height = 10, 18
	res := run(t, &Sequence{Frames: synth(20, 8, 2, true), Source: SourcePNG}, o)
	w, h := res.Report.Size[0], res.Report.Size[1]
	cols := min(len(res.Frames), 64/w)
	rows := min((len(res.Frames)+cols-1)/cols, 36/h)
	strip := image.NewNRGBA(image.Rect(0, 0, cols*w, rows*h))
	for i, f := range res.Frames[:min(len(res.Frames), cols*rows)] {
		ox, oy := (i%cols)*w, (i/cols)*h
		for y := range h {
			copy(strip.Pix[strip.PixOffset(ox, oy+y):strip.PixOffset(ox+w, oy+y)], f.Image.Pix[f.Image.PixOffset(0, y):])
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "flipbook.png"), strip, gametest.GoldenTolerance{Channel: 2, MaxRatio: 0.01})
}

// synthAA draws n frames of a round-headed walker anti-aliased into a shaded green screen with 4x4 supersampling, so its edge pixels mix the subject's colours with the backdrop, as a render or a video model's frames do.
func synthAA(n int) []*image.NRGBA {
	out := make([]*image.NRGBA, n)
	for i := range out {
		img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
		swing := 6 * math.Sin(float64(i)/float64(n)*2*math.Pi)
		at := func(x, y float64) ([3]float64, bool) {
			switch {
			case (x-20)*(x-20)+(y-10)*(y-10) <= 25:
				return [3]float64{90, 60, 40}, true
			case math.Abs(x-20) <= 5 && y > 14 && y < 28:
				return [3]float64{200, 70, 50}, true
			case math.Abs(x-(20+swing*(y-28)/10)) <= 1.8 && y >= 28 && y < 38:
				return [3]float64{70, 60, 110}, true
			}
			return [3]float64{}, false
		}
		for y := range 40 {
			for x := range 40 {
				var sum [3]float64
				for j := range 4 {
					for k := range 4 {
						c, ok := at(float64(x)+(float64(k)+0.5)/4, float64(y)+(float64(j)+0.5)/4)
						if !ok {
							s := 0.85 + 0.15*float64(y)/40
							c = [3]float64{30 * s, 200 * s, 60 * s}
						}
						for ch := range 3 {
							sum[ch] += c[ch] / 16
						}
					}
				}
				img.SetNRGBA(x, y, color.NRGBA{uint8(sum[0]), uint8(sum[1]), uint8(sum[2]), 255})
			}
		}
		out[i] = img
	}
	return out
}

// TestKeyNeutralizesAntiAliasedEdges holds that, with the default options, no visible pixel of anti-aliased frames keeps the green screen's lead, partly transparent or not, and transparent pixels carry no colour that filtering could bleed.
func TestKeyNeutralizesAntiAliasedEdges(t *testing.T) {
	o := defaults()
	o.Loop = LoopNone
	res := run(t, &Sequence{Frames: synthAA(6), Source: SourcePNG}, o)
	if len(res.Report.Key.ResidueFrames) != 0 {
		t.Errorf("residue %v in frames %v", res.Report.Key.Residue, res.Report.Key.ResidueFrames)
	}
	for i, f := range res.Frames {
		bad, bleed := 0, 0
		var example string
		for p := 0; p < len(f.Image.Pix); p += 4 {
			px := f.Image.Pix[p : p+4]
			switch {
			case px[3] == 0 && (px[0] != 0 || px[1] != 0 || px[2] != 0):
				bleed++
			case px[3] > 0 && int(px[1])-int(max(px[0], px[2])) > 8:
				if bad == 0 {
					example = fmt.Sprint(px)
				}
				bad++
			}
		}
		if bad > 0 || bleed > 0 {
			t.Errorf("frame %d: %d visible pixels keep the green lead (first %s), %d transparent pixels keep colour", i, bad, example, bleed)
		}
	}
	// A weak despill leaves the tint, which the residue check flags.
	o.Despill = 0.25
	if res = run(t, &Sequence{Frames: synthAA(6), Source: SourcePNG}, o); len(res.Report.Key.ResidueFrames) != 6 {
		t.Errorf("despill 0.25: residue %v in frames %v", res.Report.Key.Residue, res.Report.Key.ResidueFrames)
	}
}
