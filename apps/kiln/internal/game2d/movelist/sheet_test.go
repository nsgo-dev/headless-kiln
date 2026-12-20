package movelist

import (
	"bytes"
	"encoding/json"
	"image/png"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/framedata"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func encodePNG(t *testing.T, f *File, o SheetOptions) ([]byte, int, int) {
	t.Helper()
	img, err := f.Sheet(o)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), img.Rect.Dx(), img.Rect.Dy()
}

// TestSheetIsDeterministic draws the sample twice in every style and requires the same bytes, a size that grows with -size, and a sheet that differs between styles.
func TestSheetIsDeterministic(t *testing.T) {
	f, _ := mustLoad(t, "sample.movelist.yaml")
	var seen [][]byte
	for _, style := range inputprompts.Styles {
		o := SheetOptions{Size: 20, Style: style, Title: f.Name}
		a, w, h := encodePNG(t, f, o)
		b, _, _ := encodePNG(t, f, o)
		if !bytes.Equal(a, b) {
			t.Errorf("%s: two runs differ", style)
		}
		// Title, two headers and a row a move and a combo.
		if w < 200 || h != 10+32+2*22+12*30+10 {
			t.Errorf("%s: sheet is %dx%d", style, w, h)
		}
		for _, s := range seen {
			if bytes.Equal(s, a) {
				t.Errorf("%s draws the same sheet as another style", style)
			}
		}
		seen = append(seen, a)
	}
	_, w1, h1 := encodePNG(t, f, SheetOptions{Size: 20, Style: inputprompts.StyleFlat})
	_, w2, h2 := encodePNG(t, f, SheetOptions{Size: 40, Style: inputprompts.StyleFlat})
	if w2 <= w1 || h2 <= h1 {
		t.Errorf("size 40 draws %dx%d, size 20 %dx%d", w2, h2, w1, h1)
	}
	for _, o := range []SheetOptions{{Size: MinSize - 1, Style: "flat"}, {Size: 32, Style: "neon"}} {
		if _, err := f.Sheet(o); err == nil {
			t.Errorf("Sheet(%+v) draws", o)
		}
	}
}

// TestStripGolden holds 236P and [4]6P at 12 pixels.
func TestStripGolden(t *testing.T) {
	f, _ := mustLoad(t, "sample.movelist.yaml")
	for _, tt := range []struct{ in, golden string }{{"236P", "fireball.png"}, {"[4]6P", "charge.png"}} {
		n, err := ParseNotation(tt.in)
		if err != nil {
			t.Fatal(err)
		}
		img, err := f.Strip(n, SheetOptions{Size: 12, Style: inputprompts.StyleFlat})
		if err != nil {
			t.Fatal(err)
		}
		if w, h := img.Rect.Dx(), img.Rect.Dy(); w > 64 || h > 36 || w < 40 || h < 12 {
			t.Fatalf("%s strip is %dx%d", tt.in, w, h)
		}
		gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", tt.golden), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.02})
	}
}

// TestCrossCheck matches the sample's moves to a framedata report by clip name and reports the rest both ways, at their lines.
func TestCrossCheck(t *testing.T) {
	for _, file := range []string{"sample.movelist.yaml", "sample.movelist.txt"} {
		f, data := mustLoad(t, file)
		f.Moves[1].Clip = "low-kick"
		rep := framedata.Report{FPS: 60, Moves: []framedata.Move{
			{Clip: "fireball", Frames: 40, Startup: 12, Active: 3, Recovery: 25},
			{Clip: "Dragon_Punch", Frames: 50, Startup: 3, Active: 10, Recovery: 37},
			{Clip: "low_kick", Frames: 20, Startup: 5, Active: 2, Recovery: 13},
			{Clip: "uppercut", Frames: 30, Startup: 6, Active: 4, Recovery: 20},
		}}
		repData, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		back, err := ReadFramedata(repData)
		if err != nil {
			t.Fatal(err)
		}
		frames, ds := f.CrossCheck(back, file, data, "rig.framedata.json", repData)
		if frames[4] == nil || *frames[4] != (Frames{Clip: "fireball", Startup: 12, Active: 3, Recovery: 25}) || frames[3] == nil || frames[3].Clip != "Dragon_Punch" || frames[1] == nil || frames[0] != nil {
			t.Errorf("%s: frames %v", file, frames)
		}
		var missing, unused []string
		for _, d := range ds {
			if d.Severity != diag.Warning || d.Line == 0 {
				t.Errorf("%s: %s", file, d.String())
			}
			switch d.Code {
			case diag.CodeMovelistNoFramedata:
				missing = append(missing, d.Object)
			case diag.CodeMovelistFramedataUnused:
				unused = append(unused, d.Object)
				if d.File != "rig.framedata.json" || d.Field != "moves[3]" {
					t.Errorf("%s: unused clip at %s %s", file, d.File, d.Field)
				}
			}
		}
		if want := []string{"Punch", "Slash", "Super", "Sonic Boom", "Flash Kick", "Forward Dash", "Throw"}; !slices.Equal(missing, want) {
			t.Errorf("%s: moves without frame data %v, want %v", file, missing, want)
		}
		if !slices.Equal(unused, []string{"uppercut"}) {
			t.Errorf("%s: unused clips %v", file, unused)
		}
	}
	if _, err := ReadFramedata([]byte("[1, 2]")); err == nil {
		t.Error("ReadFramedata reads a list")
	}
	for in, want := range map[string]string{"Heavy Punch": "heavy_punch", "heavy-punch": "heavy_punch", " 2K (close) ": "2k_close", "HADOKEN": "hadoken"} {
		if got := ClipKey(in); got != want {
			t.Errorf("ClipKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShadowed(t *testing.T) {
	f, err := Parse("list", []byte("Fireball = 236P\nHadoken = 236P\nShoryuken = 623P\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	set := mustSet(t, f)
	ds := f.Shadowed(set, "list", nil)
	if len(ds) != 1 || ds[0].Code != diag.CodeMovelistShadowed || ds[0].Object != "Hadoken" || ds[0].Line != 2 {
		t.Fatalf("Shadowed = %v", ds)
	}
	set.Moves[1].Priority = 50
	if ds := f.Shadowed(set, "list", nil); len(ds) != 0 {
		t.Errorf("a higher priority is still shadowed: %v", ds)
	}
}
