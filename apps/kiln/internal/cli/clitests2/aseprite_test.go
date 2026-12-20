package clitests2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/animclip"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/assetcheck"
)

const asepriteFixture = "../formats/aseprite/testdata/rgba.aseprite"

// TestAsepriteImport imports the specification-built fixture and reads the atlas back as its consumers do: NSGo Game's sprite.LoadAtlas finds the ping-pong tag with the frames' durations, the 9-slice's insets and the slice pivot as a point; texspritelight -atlas and spritephysics -atlas take its frames; a second run writes the same bytes.
func TestAsepriteImport(t *testing.T) {
	dir := t.TempDir()
	atlasPath := filepath.Join(dir, "out", "hero.json")
	code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", atlasPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.AsepriteImportResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	sheetPath := filepath.Join(dir, "out", "hero.png")
	if doc.Sheet != sheetPath || doc.Frames != 2 || doc.Mode != "rgba" || !reflect.DeepEqual(doc.Layers, []string{"bg", "top"}) || !reflect.DeepEqual(doc.Tags, []string{"walk"}) || !reflect.DeepEqual(doc.Slices, []string{"hit"}) {
		t.Fatalf("result %+v", doc)
	}
	data, err := os.ReadFile(atlasPath)
	if err != nil {
		t.Fatal(err)
	}
	png, err := os.ReadFile(sheetPath)
	if err != nil {
		t.Fatal(err)
	}
	at := clitest3.LoadAtlas(t, png, data)
	an, ok := at.Animations["walk"]
	if !ok || an.Loop || len(an.Frames) < 2 {
		t.Fatalf("walk animation %+v", an)
	}
	if an.Frames[0].Duration != 100*time.Millisecond || an.Frames[1].Duration != 150*time.Millisecond {
		t.Errorf("durations %v, %v", an.Frames[0].Duration, an.Frames[1].Duration)
	}
	if in, ok := at.Slices["hit"]; !ok || in.Left != 1 || in.Top != 1 || in.Right != 1 || in.Bottom != 1 {
		t.Errorf("9-slice insets %+v", at.Slices)
	}
	if p := at.Frames["rgba_0001"].Points["hit"]; p.X != 2 || p.Y != 3 {
		t.Errorf("slice pivot point %+v", at.Frames["rgba_0001"].Points)
	}
	if rects, err := mediasprite.SpriteFrameRects(data, at.PageWidth, at.PageHeight); err != nil || len(rects) != 2 {
		t.Errorf("SpriteFrameRects %v (%v)", rects, err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "texspritelight", "-in", sheetPath, "-atlas", atlasPath, "-out-dir", filepath.Join(dir, "lit")); code != clicore.ExitOK {
		t.Fatalf("texspritelight -atlas: exit %d: %s %s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "spritephysics", "-in", sheetPath, "-atlas", atlasPath, "-o", filepath.Join(dir, "shapes.json")); code != clicore.ExitOK {
		t.Fatalf("spritephysics -atlas: exit %d: %s %s", code, stdout, stderr)
	}

	again := filepath.Join(dir, "again", "hero.json")
	if code, _, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", again); code != clicore.ExitOK {
		t.Fatalf("second run: exit %d: %s", code, stderr)
	}
	data2, _ := os.ReadFile(again)
	png2, _ := os.ReadFile(filepath.Join(dir, "again", "hero.png"))
	if !bytes.Equal(data, data2) || !bytes.Equal(png, png2) {
		t.Fatal("a second run wrote different bytes")
	}
}

// TestAsepriteExport writes imported atlases, in both formats and with split layers, back as .aseprite files that draw what the original drew, and a kiln sprite-style atlas of whole cells as one.
func TestAsepriteExport(t *testing.T) {
	dir := t.TempDir()
	orig, err := os.ReadFile(asepriteFixture)
	if err != nil {
		t.Fatal(err)
	}
	src, err := aseprite.Decode(orig)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"texturepacker", "kiln"} {
		atlasPath := filepath.Join(dir, format, "hero.json")
		if code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", atlasPath, "-atlas-format", format, "-pot"); code != clicore.ExitOK {
			t.Fatalf("%s import: exit %d: %s %s", format, code, stdout, stderr)
		}
		code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "export", atlasPath, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s export: exit %d: %s %s", format, code, stdout, stderr)
		}
		var doc clidraw.AsepriteExportResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, format, "hero.aseprite")
		if doc.Output != out || doc.Frames != 2 || doc.Width != 4 || doc.Height != 3 || !reflect.DeepEqual(doc.Tags, []string{"walk"}) || !reflect.DeepEqual(doc.Slices, []string{"hit"}) {
			t.Fatalf("%s result %+v", format, doc)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		back, err := aseprite.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		for i := range src.Frames {
			want, _ := src.Render(i, nil)
			got, err := back.Render(i, nil)
			if err != nil || !bytes.Equal(got.Pix, want.Pix) || back.Frames[i].Duration != src.Frames[i].Duration {
				t.Errorf("%s frame %d: %v %v (%d ms), want %v (%d ms)", format, i, err, got.Pix, back.Frames[i].Duration, want.Pix, src.Frames[i].Duration)
			}
		}
		if back.Tags[0].Dir != aseprite.PingPong || back.Tags[0].Repeat != 2 {
			t.Errorf("%s tag %+v", format, back.Tags[0])
		}
	}

	split := filepath.Join(dir, "split", "hero.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", split, "-split-layers", "-layers", "all", "-trim=false"); code != clicore.ExitOK {
		t.Fatalf("split import: exit %d: %s %s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "export", split, "-o", filepath.Join(dir, "split.aseprite")); code != clicore.ExitOK {
		t.Fatalf("split export: exit %d: %s %s", code, stdout, stderr)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "split.aseprite"))
	if back, err := aseprite.Decode(data); err != nil || len(back.Frames) != 6 || len(back.Tags) != 3 || back.Tags[2].Name != "walk_hidden" {
		t.Fatalf("split file: %v %+v", err, back)
	}
}

func TestAsepriteErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.aseprite")
	if err := os.WriteFile(bad, []byte("not an aseprite file at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	usage := [][]string{
		{"aseprite"},
		{"aseprite", "open", asepriteFixture},
		{"aseprite", "import"},
		{"aseprite", "export", "a.json", "-layers", "all"},
		{"aseprite", "import", asepriteFixture, "-atlas-format", "godot"},
		{"aseprite", "import", asepriteFixture, "-pivot", "2,1"},
		{"aseprite", "import", asepriteFixture, "-o", asepriteFixture},
	}
	for _, args := range usage {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d: %s", args, code, clicore.ExitUsage, stderr)
		}
	}
	failed := [][]string{
		{"aseprite", "import", bad, "-o", filepath.Join(dir, "bad.json")},
		{"aseprite", "import", asepriteFixture, "-o", filepath.Join(dir, "x.json"), "-layers", "nope"},
		{"aseprite", "export", filepath.Join(dir, "missing.json")},
	}
	for _, args := range failed {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitFailed {
			t.Errorf("%v: exit %d, want %d: %s", args, code, clicore.ExitFailed, stderr)
		}
	}
}

// statesAseprite writes an Aseprite file of 4x4 frames 100 ms long, a frame per tag unless the tag gives its length, with the tags of a platformer hero and one tag no role matches.
func statesAseprite(t *testing.T, path string) {
	t.Helper()
	type tag struct {
		name   string
		frames int
		repeat int
		dir    aseprite.Direction
	}
	tags := []tag{{"Idle", 2, 0, aseprite.PingPong}, {"walk", 2, 0, 0}, {"run", 2, 0, 0}, {"Jump Start", 1, 0, 0}, {"fall", 1, 0, 0}, {"land", 1, 0, 0}, {"attack1", 2, 1, 0}, {"attack2", 2, 1, aseprite.Reverse}, {"hit", 1, 1, 0}, {"death", 2, 1, 0}, {"crouch", 1, 0, 0}, {"dash", 1, 1, 0}, {"climb", 2, 0, 0}, {"Taunt", 1, 0, 0}}
	f := &aseprite.File{Width: 4, Height: 4, Mode: aseprite.ModeRGBA, Flags: aseprite.FlagLayerOpacity, Layers: []aseprite.Layer{{Name: "body", Flags: aseprite.LayerEditable | aseprite.LayerVisible, Opacity: 255}}}
	for _, tg := range tags {
		at := len(f.Frames)
		for range tg.frames {
			n := len(f.Frames)
			pix := make([]byte, 4*4*4)
			for i := 0; i < len(pix); i += 4 {
				pix[i], pix[i+1], pix[i+2], pix[i+3] = byte(10*n), byte(255-10*n), byte(i), 255
			}
			f.Frames = append(f.Frames, aseprite.Frame{Duration: 100, Cels: []aseprite.Cel{{Layer: 0, Opacity: 255, Link: -1, W: 4, H: 4, Pix: pix}}})
		}
		f.Tags = append(f.Tags, aseprite.Tag{Name: tg.name, From: at, To: len(f.Frames) - 1, Dir: tg.dir, Repeat: tg.repeat})
	}
	data, err := aseprite.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAsepriteStates writes a state machine and a clip per tag from an Aseprite file's tags, which NSGo Game's parser and game check accept, plays the scripted run through every mapped state, and writes the same bytes again.
func TestAsepriteStates(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hero.aseprite")
	statesAseprite(t, in)
	game := filepath.Join(dir, "game")
	states := filepath.Join(game, "hero.states.yaml")
	base := []string{"aseprite", "import", in, "-o", filepath.Join(dir, "sprites", "hero.json"), "-states", states}
	code, stdout, stderr := clitest1.RunCapture(t, append(slices.Clone(base), "-states-sim", "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.AsepriteImportResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	st := doc.States
	if st == nil || st.Entry != "Idle" || len(st.States) != 14 || len(st.Clips) != 14 || !reflect.DeepEqual(st.Unmapped, []string{"Taunt"}) {
		t.Fatalf("states %+v", st)
	}
	if st.States[3].Role != "jump" || st.States[3].Clip != "hero_jump_start.animation.yaml" || st.States[8].Role != "hurt" || st.States[9].Role != "die" {
		t.Errorf("states %+v", st.States)
	}
	// The one-shot attack keeps Aseprite's repeat count, land loops in Aseprite but must end, Idle loops.
	if st.States[6].Loop || st.States[5].Loop || !st.States[0].Loop {
		t.Errorf("loops attack1 %v land %v idle %v", st.States[6].Loop, st.States[5].Loop, st.States[0].Loop)
	}
	var got []string
	for _, d := range doc.Diagnostics {
		got = append(got, d.Code+" "+d.Field)
	}
	if want := []string{"aseprite-states-one-shot tags.land", "aseprite-states-unmapped-tag tags.Taunt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("diagnostics %v, want %v", got, want)
	}
	wantTrace := []string{"Idle", "walk", "run", "Jump Start", "fall", "land", "run", "Idle", "attack1", "attack2", "Idle", "hit", "Idle", "crouch", "Idle", "dash", "Idle", "climb", "Idle", "death"}
	if st.Sim == nil || !reflect.DeepEqual(st.Sim.Trace, wantTrace) {
		t.Errorf("trace %v", st.Sim)
	}

	data, err := os.ReadFile(states)
	if err != nil {
		t.Fatal(err)
	}
	sm, err := animclip.ParseStateMachine(data)
	if err != nil {
		t.Fatal(err)
	}
	if sm.Entry != "Idle" || len(sm.States) != 14 || sm.State("Idle").Clip != "hero_idle.animation.yaml" {
		t.Errorf("parsed %+v", sm)
	}
	clip, err := resource.ParseAs[*resource.Animation](mustRead(t, filepath.Join(game, "hero_attack2.animation.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	// attack2 plays its two frames in reverse, once.
	if clip.Loop || len(clip.Tracks) != 1 || len(clip.Tracks[0].Frames) != 2 || clip.Tracks[0].Frames[0].Frame != "hero_0013" || clip.Length != 0.2 {
		t.Errorf("attack2 clip %+v", clip)
	}
	rep, err := assetcheck.Check(os.DirFS(game))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || rep.States != 1 {
		t.Errorf("game check: %d states, problems %+v", rep.States, rep.Problems)
	}

	// The map renames roles and thresholds; a second run writes the same bytes.
	smap := filepath.Join(dir, "hero.statesmap.yaml")
	if err := os.WriteFile(smap, []byte("roles: {Taunt: idle, Idle: none}\nrun: 0.8\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, append(slices.Clone(base), "-states-map", smap, "-json")...); code != clicore.ExitOK {
		t.Fatalf("-states-map: exit %d: %s %s", code, stdout, stderr)
	} else {
		var mapped clidraw.AsepriteImportResult
		if err := json.Unmarshal([]byte(stdout), &mapped); err != nil || mapped.States.Entry != "Taunt" || mapped.States.Run != 0.8 || !reflect.DeepEqual(mapped.States.Unmapped, []string{"Idle"}) {
			t.Errorf("-states-map: %+v (%v)", mapped.States, err)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, base...); code != clicore.ExitOK {
		t.Fatalf("second run: exit %d: %s", code, stderr)
	}
	if again := mustRead(t, states); !bytes.Equal(again, data) {
		t.Error("a second run wrote different bytes")
	}

	for _, bad := range [][]string{
		{"aseprite", "import", in, "-states", filepath.Join(dir, "hero.yaml")},
		{"aseprite", "import", in, "-states", states, "-split-layers"},
		{"aseprite", "import", in, "-states-sim"},
		{"aseprite", "import", in, "-states-map", smap},
		{"aseprite", "export", "a.json", "-states", states},
	} {
		if code, _, stderr := clitest1.RunCapture(t, bad...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d: %s", bad, code, clicore.ExitUsage, stderr)
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
