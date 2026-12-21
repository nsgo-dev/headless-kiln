package cmdl

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/loottable"
	"github.com/nsgo-dev/nsgo-game/pkg/loot"
)

func runLoottable(t *testing.T, want int, args ...string) (LoottableResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"loottable"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("loottable %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc LoottableResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, out.String()
}

func copySample(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "game2d", "loottable", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoottable(t *testing.T) {
	dir := t.TempDir()
	in := copySample(t, dir, "dungeon.loottable.yaml")
	items := copySample(t, dir, "dungeon.items.yaml")
	chart := filepath.Join(dir, "out", "chest.png")
	doc, first := runLoottable(t, ExitOK, in, "-items", items, "-simulate", "20000", "-seed", "7", "-chart", chart)
	if !doc.OK || doc.Output != filepath.Join(dir, "dungeon.loot.yaml") || doc.Chart != chart || len(doc.Tables) != 3 || doc.Tables[0].Mode != "percent" {
		t.Fatalf("result %+v", doc)
	}
	data, err := os.ReadFile(doc.Output)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loot.Parse(data); err != nil {
		t.Errorf("the written document does not parse: %v", err)
	}
	sim := doc.Simulation
	if sim == nil || sim.Table != "chest" || sim.Seed != 7 || len(sim.Picks) != 3 || len(sim.Pity) != 1 || sim.FirstLegendary == nil {
		t.Fatalf("simulation %+v", sim)
	}
	f, err := os.Open(chart)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(f)
	// Close before the next run renames its output over this file, which Windows refuses while the file is open.
	f.Close()
	if err != nil || cfg.Width != loottable.DefaultChart.W || cfg.Height != loottable.DefaultChart.H {
		t.Errorf("chart %+v, %v", cfg, err)
	}
	if _, again := runLoottable(t, ExitOK, in, "-items", items, "-simulate", "20000", "-seed", "7", "-chart", chart); again != first {
		t.Error("two runs with one seed print different documents")
	}

	var text bytes.Buffer
	if code := Run([]string{"loottable", in, "-simulate", "5000"}, nil, &text, &text); code != ExitOK || !strings.Contains(text.String(), "3 table(s) -> ") || !strings.Contains(text.String(), "simulated 5000 rolls of chest, seed 1") || !strings.Contains(text.String(), "first legendary") {
		t.Errorf("exit %d, text:\n%s", code, text.String())
	}
}

func TestLoottableDiagnostics(t *testing.T) {
	dir := t.TempDir()
	items := copySample(t, dir, "dungeon.items.yaml")
	bad := filepath.Join(dir, "bad.loottable.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\ntables:\n  - name: t\n    entries:\n      - item: sword\n        percent: 40\n      - item: potion\n        percent: 50\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := runLoottable(t, ExitFailed, bad, "-items", items)
	codes := map[string]bool{}
	for _, d := range doc.Diagnostics {
		codes[d.Code] = true
	}
	if doc.OK || !codes[diag.CodeLoottableItemUnknown] || !codes[diag.CodeLoottableWeight] || doc.Output != "" {
		t.Errorf("result %+v", doc)
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.loot.yaml")); !os.IsNotExist(err) {
		t.Errorf("an invalid table was written: %v", err)
	}
	broken := filepath.Join(dir, "broken.loottable.yaml")
	if err := os.WriteFile(broken, []byte("version: 1\ntables:\n  - name: t\n    odds: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if doc, _ := runLoottable(t, ExitFailed, broken); len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 4 {
		t.Errorf("parse error %+v", doc.Diagnostics)
	}
}

func TestLoottableUsage(t *testing.T) {
	dir := t.TempDir()
	in := copySample(t, dir, "dungeon.loottable.yaml")
	for _, args := range [][]string{
		{},
		{in, in},
		{filepath.Join(dir, "x.txt")},
		{in, "-chart", "c.png"},
		{in, "-seed", "3"},
		{in, "-table", "chest"},
		{in, "-simulate", "-1"},
		{in, "-simulate", "20000000"},
		{in, "-simulate", "10", "-chart", "c.jpg"},
		{in, "-o", in},
		{in, "-o", "x.json"},
		{in, "-simulate", "10", "-table", "nope"},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"loottable"}, args...), nil, &out, &errBuf); code != ExitUsage {
			t.Errorf("loottable %v exited %d, want %d: %s", args, code, ExitUsage, errBuf.String())
		}
	}
}
