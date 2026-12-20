package cmdm

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

func runMatchset(t *testing.T, want int, args ...string) (matchsetResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"matchset"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("matchset %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc matchsetResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, out.String()
}

// writeMatchsetLevel writes a 6x6 level of four colours and a four-hit ice block, whose moves and red to collect set how hard it is.
func writeMatchsetLevel(t *testing.T, dir, name string, moves, target int) string {
	t.Helper()
	p := filepath.Join(dir, name)
	data := "version: 1\nwidth: 6\nheight: 6\ncolors: [red, blue, green, yellow]\nmoves: " + strconv.Itoa(moves) +
		"\nblockers:\n  - {x: 2, \"y\": 2, kind: ice, hp: 4}\ngoals:\n  - kind: collect\n    color: red\n    target: " + strconv.Itoa(target) + "\n"
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMatchsetEndToEnd(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "art")
	args := []string{"-colors", "5", "-style", "pixel", "-size", "32", "-pop-frames", "4", "-hint-frames", "6", "-o", out, "-preview", filepath.Join(dir, "board.png")}
	doc, raw := runMatchset(t, ExitOK, args...)
	if !doc.OK || doc.Command != "matchset" || len(doc.Colors) != 5 || doc.Style != "pixel" || doc.Size != 32 {
		t.Fatalf("report %s", raw)
	}
	if len(doc.Pieces) != 5*4+2 || len(doc.Blockers) != 4*3 || len(doc.Animations) != 2*(5*4+2) || doc.Frames != 22+12+22*10 {
		t.Errorf("%d pieces, %d blockers, %d animations, %d frames", len(doc.Pieces), len(doc.Blockers), len(doc.Animations), doc.Frames)
	}
	if doc.Pieces[5].Name != "red:line_h" || doc.Pieces[5].Piece.Color != 1 || doc.Pieces[5].Piece.Special != "line_h" || doc.Pieces[20].Name != "special:color" || !doc.Pieces[21].Piece.Item {
		t.Errorf("pieces %+v", doc.Pieces)
	}
	if !doc.Blockers[0].Underlay || doc.Blockers[0].Name != "jelly:1" || doc.Blockers[3].Underlay || doc.Blockers[3].Name != "ice:1" {
		t.Errorf("blockers %+v", doc.Blockers)
	}
	if a := doc.Animations[0]; a.Name != "red:pop" || a.Frames != 4 || a.Loop || a.Duration != 40 {
		t.Errorf("animation %+v", a)
	}
	if doc.Vision == nil || len(doc.Vision.Closest) != 4 || len(doc.Vision.Confusable) != 0 || len(doc.Diagnostics) != 0 || doc.Level != nil {
		t.Errorf("vision %+v, diagnostics %+v", doc.Vision, doc.Diagnostics)
	}
	meta, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:matchset.png"}, meta)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the atlas: %v", err)
	}
	if len(atlas.Frames) != doc.Frames || len(atlas.Animations) != len(doc.Animations) || !atlas.Animations["blue:area:hint"].Loop {
		t.Errorf("atlas: %d frames, %d animations", len(atlas.Frames), len(atlas.Animations))
	}
	f, err := os.Open(filepath.Join(dir, "board.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != 8*32+32 || doc.Preview == "" {
		t.Errorf("preview %+v %v", cfg, err)
	}
	sheet, _ := os.ReadFile(doc.Image)
	again := t.TempDir()
	runMatchset(t, ExitOK, append(args[:len(args)-4], "-o", again)...)
	if second, _ := os.ReadFile(filepath.Join(again, "matchset.png")); !bytes.Equal(sheet, second) {
		t.Error("two runs wrote different sheets")
	}
}

func TestMatchsetConfusableColors(t *testing.T) {
	dir := t.TempDir()
	doc, _ := runMatchset(t, ExitOK, "-colors", "3", "-palette", "brick=#b5452f,olive=#6f8a2a,sky=#3366cc", "-pop-frames", "0", "-hint-frames", "0", "-size", "16", "-o", dir)
	if len(doc.Diagnostics) != 1 {
		t.Fatalf("diagnostics %+v", doc.Diagnostics)
	}
	d := doc.Diagnostics[0]
	if d.Code != diag.CodeMatchsetColorsConfusable || d.Severity != diag.Warning || !strings.Contains(d.Message, "deuteranopia") || !strings.Contains(d.Message, "circle and square") {
		t.Errorf("diagnostic %+v", d)
	}
	if doc.Colors[0].Name != "brick" || len(doc.Animations) != 0 || doc.Vision.Confusable[0].Vision != "deuteranopia" {
		t.Errorf("colours %+v", doc.Colors)
	}
	if doc, _ := runMatchset(t, ExitOK, "-colors", "3", "-palette", "brick=#b5452f,olive=#6f8a2a,sky=#3366cc", "-threshold", "15", "-size", "16", "-o", dir); len(doc.Diagnostics) != 0 {
		t.Errorf("-threshold 15: %+v", doc.Diagnostics)
	}
}

func TestMatchsetLevel(t *testing.T) {
	dir := t.TempDir()
	easy := writeMatchsetLevel(t, dir, "easy.yaml", 30, 3)
	doc, _ := runMatchset(t, ExitFailed, "-level", easy, "-trials", "8", "-size", "16", "-o", filepath.Join(dir, "a"), "-preview", filepath.Join(dir, "easy.png"))
	if doc.Level == nil || doc.Level.Wins != 8 || doc.Level.WinRate != 1 || doc.Level.MeanMovesLeft <= 0 || len(doc.Diagnostics) != 1 {
		t.Fatalf("level %+v, diagnostics %+v", doc.Level, doc.Diagnostics)
	}
	if d := doc.Diagnostics[0]; d.Code != diag.CodeMatchsetLevelTooEasy || d.Line != 5 || d.Field != "moves" || !strings.Contains(d.Message, "moves left") {
		t.Errorf("diagnostic %+v", d)
	}
	if doc.Colors[1].Name != "blue" || doc.Colors[1].Shape != "diamond" || len(doc.Colors) != 4 {
		t.Errorf("the level's colours %+v", doc.Colors)
	}
	if !slices.ContainsFunc(doc.Blockers, func(b matchsetBlocker) bool { return b.Name == "ice:4" }) || slices.ContainsFunc(doc.Blockers, func(b matchsetBlocker) bool { return b.Name == "chain:4" }) {
		t.Errorf("ice stages: %+v", doc.Blockers)
	}
	again, _ := runMatchset(t, ExitFailed, "-level", easy, "-trials", "8", "-size", "16", "-o", filepath.Join(dir, "b"))
	if *again.Level.PlayReport != *doc.Level.PlayReport {
		t.Errorf("one seed, two play-tests:\n%+v\n%+v", again.Level.PlayReport, doc.Level.PlayReport)
	}

	hard := writeMatchsetLevel(t, dir, "hard.yaml", 2, 60)
	doc, _ = runMatchset(t, ExitFailed, "-level", hard, "-trials", "4", "-size", "16", "-o", filepath.Join(dir, "c"))
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeMatchsetLevelTooHard || doc.Level.Wins != 0 {
		t.Errorf("hard level %+v", doc.Diagnostics)
	}
	doc, _ = runMatchset(t, ExitOK, "-level", hard, "-trials", "4", "-min-win", "0", "-size", "16", "-o", filepath.Join(dir, "c"))
	if len(doc.Diagnostics) != 0 {
		t.Errorf("-min-win 0: %+v", doc.Diagnostics)
	}

	var out, errBuf bytes.Buffer
	if code := Run([]string{"matchset", "-level", easy, "-trials", "8", "-size", "16", "-o", filepath.Join(dir, "d"), "-report", "sarif"}, bytes.NewReader(nil), &out, &errBuf); code != ExitFailed {
		t.Fatalf("-report sarif exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"ruleId": "matchset-level-too-easy"`) && !strings.Contains(out.String(), `"ruleId":"matchset-level-too-easy"`) {
		t.Errorf("SARIF %s", out.String())
	}
	if !strings.Contains(errBuf.String(), "won 8 of 8") {
		t.Errorf("the text report should go to stderr:\n%s", errBuf.String())
	}
}

func TestMatchsetParseError(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(p, []byte("version: 1\nwidth: 2\nheight: 6\ncolors: [a, b, c]\nmoves: 5\ngoals: [{kind: score, target: 10}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := runMatchset(t, ExitFailed, "-level", p, "-o", dir)
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 2 || doc.Image != "" {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}
}

func TestMatchsetUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-colors", "9"},
		{"-colors", "2"},
		{"-style", "vector"},
		{"-size", "8"},
		{"-pop-frames", "1"},
		{"-trials", "5"},
		{"-palette", "#ff0000,#00ff00"},
		{"-palette", "red=#ff0000,x:y=#00ff00,#0000ff", "-colors", "3"},
		{"-preview", "board.gif"},
		{"extra"},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"matchset"}, args...), bytes.NewReader(nil), &out, &errBuf); code != ExitUsage {
			t.Errorf("matchset %v exited %d: %s", args, code, errBuf.String())
		}
	}
	dir := t.TempDir()
	lvl := writeMatchsetLevel(t, dir, "l.yaml", 10, 5)
	for _, args := range [][]string{
		{"-level", lvl, "-colors", "4"},
		{"-level", lvl, "-policy", "greedy"},
		{"-level", lvl, "-min-win", "0.9", "-max-win", "0.5"},
		{"-level", lvl, "-palette", "red=#ff0000,green=#00ff00,#0000ff,#ffff00"},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"matchset", "-o", dir}, args...), bytes.NewReader(nil), &out, &errBuf); code != ExitUsage {
			t.Errorf("matchset %v exited %d: %s", args, code, errBuf.String())
		}
	}
}
