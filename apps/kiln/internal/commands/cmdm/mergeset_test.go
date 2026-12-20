package cmdm

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/mergegame"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

func runMergeset(t *testing.T, want int, args ...string) (mergesetResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"mergeset"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("mergeset %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc mergesetResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, out.String()
}

func TestMergesetEndToEnd(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "art")
	args := []string{"-chains", "plant,herb=plant:3,coin:6", "-tiers", "4", "-gen-levels", "3", "-charges", "2", "-recharge", "90s", "-extras", "order,crate", "-size", "24", "-name", "garden", "-o", out, "-preview", filepath.Join(dir, "board.png")}
	doc, raw := runMergeset(t, ExitOK, args...)
	if !doc.OK || doc.Command != "mergeset" || doc.Style != "flat" || doc.Size != 24 || len(doc.Chains) != 3 || len(doc.Generators) != 9 {
		t.Fatalf("report %s", raw)
	}
	if c := doc.Chains[1]; c.ID != "herb" || c.Theme != "plant" || c.Tiers != 3 || c.Items[2].Name != "herb_3" || c.Items[2].Label != "bud" || c.Items[2].Value != 7 {
		t.Errorf("herb %+v", c)
	}
	if g := doc.Generators[2]; g.Name != "plant_gen_3" || g.Chain != "plant_gen" || g.Level != 3 || g.Charges != 6 || g.Recharge != "1m30s" || !slices.Equal(g.Outputs, []string{"plant_1", "plant_2", "plant_3"}) {
		t.Errorf("generator %+v", g)
	}
	if doc.Frames != 4+3+6+9+2 || !slices.Equal(doc.Extras, []string{"order", "crate"}) {
		t.Errorf("%d frames, extras %v", doc.Frames, doc.Extras)
	}

	chainsData, err := os.ReadFile(filepath.Join(out, "garden.merge.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	chains, err := mergegame.Parse(chainsData)
	if err != nil {
		t.Fatalf("mergegame.Parse: %v", err)
	}
	gensData, err := os.ReadFile(doc.GeneratorsYAML)
	if err != nil {
		t.Fatal(err)
	}
	gens, err := mergegame.ParseGenerators(gensData)
	if err != nil {
		t.Fatalf("mergegame.ParseGenerators: %v", err)
	}
	if err := gens.Check(chains); err != nil {
		t.Errorf("Generators.Check: %v", err)
	}

	meta, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:garden.png"}, meta)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the atlas: %v", err)
	}
	var want []string
	for _, c := range chains.Chains {
		for _, tier := range c.Tiers {
			want = append(want, tier.ID)
		}
	}
	want = append(want, "order", "crate")
	var got []string
	for name := range atlas.Frames {
		got = append(got, name)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("atlas frames %v, want the tier IDs and extras %v", got, want)
	}

	f, err := os.Open(filepath.Join(dir, "board.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if cfg, err := png.DecodeConfig(f); err != nil || cfg.Width != 6*24+24 || cfg.Height != 5*24+24 {
		t.Errorf("preview %+v %v", cfg, err)
	}

	files := []string{"garden.png", "garden.json", "garden.merge.yaml", "garden.generators.yaml"}
	again := filepath.Join(dir, "again")
	runMergeset(t, ExitOK, append(args[:len(args)-4], "-o", again, "-preview", filepath.Join(dir, "board2.png"))...)
	for _, name := range files {
		a, _ := os.ReadFile(filepath.Join(out, name))
		b, _ := os.ReadFile(filepath.Join(again, name))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("two runs wrote different %s", name)
		}
	}
	p1, _ := os.ReadFile(filepath.Join(dir, "board.png"))
	p2, _ := os.ReadFile(filepath.Join(dir, "board2.png"))
	if !bytes.Equal(p1, p2) {
		t.Error("one seed, two previews")
	}
}

func TestMergesetNoGenerators(t *testing.T) {
	dir := t.TempDir()
	doc, _ := runMergeset(t, ExitOK, "-gen-levels", "0", "-style", "pixel", "-size", "16", "-o", dir)
	if doc.GeneratorsYAML != "" || len(doc.Generators) != 0 || doc.Frames != 15 {
		t.Errorf("report %+v", doc)
	}
	if _, err := os.Stat(filepath.Join(dir, "mergeset.generators.yaml")); !os.IsNotExist(err) {
		t.Errorf("generators file: %v", err)
	}
	var out, errBuf bytes.Buffer
	if code := Run([]string{"mergeset", "-size", "16", "-o", dir}, bytes.NewReader(nil), &out, &errBuf); code != ExitOK || !strings.Contains(out.String(), "3 chains (plant (plant) 5 tiers") {
		t.Errorf("text report %d: %s %s", code, out.String(), errBuf.String())
	}
}

func TestMergesetUsage(t *testing.T) {
	for _, args := range [][]string{
		{"extra"},
		{"-chains", "wood"},
		{"-chains", "plant:1"},
		{"-chains", "plant,plant"},
		{"-chains", "crate=coin"},
		{"-chains", "a=coin,a_gen=gem"},
		{"-tiers", "9"},
		{"-gen-levels", "1"},
		{"-gen-levels", "5"},
		{"-energy", "-1"},
		{"-charges", "0"},
		{"-recharge", "1500ms"},
		{"-extras", "chest"},
		{"-extras", "order,order"},
		{"-style", "vector"},
		{"-size", "8"},
		{"-columns", "-1"},
		{"-name", "a/b"},
		{"-preview", "board.gif"},
		{"-preview", "board.png", "-gen-levels", "0"},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"mergeset", "-o", t.TempDir()}, args...), bytes.NewReader(nil), &out, &errBuf); code != ExitUsage {
			t.Errorf("mergeset %v exited %d: %s", args, code, errBuf.String())
		}
	}
}
