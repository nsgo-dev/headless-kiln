package cmdp

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"golang.org/x/image/font/gofont/gomono"
)

func runPrompts(t *testing.T, args ...string) (promptsResult, int, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"prompts"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	var doc promptsResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, code, out.String() + errBuf.String()
}

func promptsReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("%s decodes as %T, want NRGBA", path, img)
	}
	return n
}

func TestPromptsCommandWritesAtlasSidecarGlyphSetAndSplit(t *testing.T) {
	dir := t.TempDir()
	fontPath := filepath.Join(dir, "mono.ttf")
	if err := os.WriteFile(fontPath, gomono.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "ui", "prompts.png")
	split := filepath.Join(dir, "split")
	doc, code, log := runPrompts(t, "-o", out, "-style", "3d", "-size", "20", "-pressed", "-devices", "keyboard,gamepad", "-tokens", "space,KeyW,south,left_shoulder,start", "-fg", "#ffd166", "-bg-color", "1b1f2a", "-outline", "000000", "-font", fontPath, "-split", split)
	if code != ExitOK || !doc.OK {
		t.Fatalf("prompts exited %d: %s", code, log)
	}
	meta := filepath.Join(dir, "ui", "prompts.json")
	glyphs := filepath.Join(dir, "ui", "prompts.glyphs.yaml")
	if doc.Meta != meta || doc.Glyphs != glyphs {
		t.Fatalf("default paths %s and %s", doc.Meta, doc.Glyphs)
	}

	var sheet PromptsSheet
	data, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &sheet); err != nil {
		t.Fatal(err)
	}
	atlas := promptsReadPNG(t, out)
	if sheet.Width != atlas.Rect.Dx() || sheet.Height != atlas.Rect.Dy() || sheet.Image != "prompts.png" || sheet.Glyphs != "prompts.glyphs.yaml" || sheet.Style != "3d" || sheet.Font != "mono.ttf" {
		t.Fatalf("sidecar %+v for a %v atlas", sheet, atlas.Rect)
	}
	if len(sheet.Sprites) != doc.Sprites || doc.Sprites == 0 {
		t.Fatalf("%d sprites in the sidecar, %d reported", len(sheet.Sprites), doc.Sprites)
	}
	names := map[string]bool{}
	for _, s := range sheet.Sprites {
		names[s.Name] = true
		got := promptsReadPNG(t, filepath.Join(split, s.Name+".png"))
		if got.Rect.Dx() != s.W || got.Rect.Dy() != s.H {
			t.Fatalf("%s: split PNG is %v, sidecar %dx%d", s.Name, got.Rect, s.W, s.H)
		}
		for y := range s.H {
			if !bytes.Equal(got.Pix[got.PixOffset(0, y):][:s.W*4], atlas.Pix[atlas.PixOffset(s.X, s.Y+y):][:s.W*4]) {
				t.Fatalf("%s: row %d of its split PNG differs from the atlas under its rect", s.Name, y)
			}
		}
	}

	yaml, err := os.ReadFile(glyphs)
	if err != nil {
		t.Fatal(err)
	}
	set, err := input.ParseGlyphSet(yaml)
	if err != nil {
		t.Fatalf("ParseGlyphSet: %v\n%s", err, yaml)
	}
	want := map[string]string{
		"keyboard/space": "key_space", "keyboard/KeyW": "key_w", "gamepad/south": "gamepad_south", "xbox/south": "gamepad_xbox_a",
		"playstation/left_shoulder": "gamepad_ps_l1", "nintendo/start": "gamepad_nintendo_plus",
	}
	for k, icon := range want {
		fam, tok, _ := strings.Cut(k, "/")
		p, ok := set.Devices[fam][tok]
		if !ok || p.Icon != icon || !names[icon] || !names[icon+"_pressed"] {
			t.Errorf("%s: %+v, want icon %s with its sprites", k, p, icon)
		}
	}
	if _, ok := set.Devices["mouse"]; ok {
		t.Error("-devices keyboard,gamepad wrote mouse entries")
	}

	again := filepath.Join(dir, "again.png")
	if _, code, log := runPrompts(t, "-o", again, "-style", "3d", "-size", "20", "-pressed", "-devices", "keyboard,gamepad", "-tokens", "space,KeyW,south,left_shoulder,start", "-fg", "#ffd166", "-bg-color", "1b1f2a", "-outline", "000000", "-font", fontPath); code != ExitOK {
		t.Fatalf("second run exited %d: %s", code, log)
	}
	if !bytes.Equal(promptsReadPNG(t, again).Pix, atlas.Pix) {
		t.Fatal("a second run drew a different atlas")
	}
}

func TestPromptsCommandRefusesBadFlags(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"-style", "neon"},
		{"-size", "4"},
		{"-devices", "joystick"},
		{"-devices", ""},
		{"-tokens", "nosuchkey"},
		{"-fg", "red"},
		{"-o", filepath.Join(dir, "p.jpg")},
		{"extra"},
	} {
		doc, code, log := runPrompts(t, append([]string{"-o", filepath.Join(dir, "p.png")}, args...)...)
		if code != ExitUsage || doc.OK {
			t.Errorf("%v exited %d: %s", args, code, log)
		}
	}
}
