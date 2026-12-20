package cmda

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/ability"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo-game/pkg/stats"
	"github.com/nsgo-dev/nsgo/core"
)

const abilityiconsSpec = `abilities:
  - id: fireball
    element: fire
    glyph: flame
    action: cast
    costs: [{resource: mana, amount: 20}]
    cooldown: 6s
    effects: [{effect: burn, to: target}]
  - id: guard
    glyph: shield
statuses:
  - id: burn
    kind: debuff
    element: fire
    glyph: flame
    duration: 2500ms
    maxStacks: 3
    stacks: 2
    remaining: 0.5
`

func runAbilityicons(t *testing.T, want int, args ...string) (abilityiconsResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"abilityicons"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("abilityicons %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc abilityiconsResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, out.String()
}

func writeSpec(t *testing.T, dir, src string) string {
	t.Helper()
	p := filepath.Join(dir, "spec.yaml")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAbilityiconsEndToEnd(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpec(t, dir, abilityiconsSpec)
	out := filepath.Join(dir, "art")
	doc, raw := runAbilityicons(t, ExitOK, spec, "-size", "48", "-frame", "hex", "-name", "hud", "-o", out, "-icons", "-step-rate", "30")
	if !doc.OK || doc.Command != "abilityicons" || doc.Size != 48 || doc.Frame != "hex" || doc.Frames != 4+2+1 || len(doc.Abilities) != 2 || len(doc.Statuses) != 1 {
		t.Fatalf("report %s", raw)
	}
	if a := doc.Abilities[0]; !slices.Equal(a.Frames, []string{"fireball", "fireball.cooldown", "fireball.disabled", "fireball.noresource"}) || a.Element != "fire" {
		t.Errorf("fireball %+v", a)
	}
	if g := doc.Abilities[1]; g.Element != "physical" || !slices.Equal(g.Frames, []string{"guard", "guard.disabled"}) {
		t.Errorf("guard %+v", g)
	}
	if s := doc.Statuses[0]; s.Steps != 75 || s.Tag != "status.debuff.burn" || s.Frame != "burn" || s.Stacks != 2 || s.Remaining != 0.5 {
		t.Errorf("burn %+v", s)
	}

	abData, err := os.ReadFile(filepath.Join(out, "hud.abilities.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	set, err := ability.Parse(abData)
	if err != nil {
		t.Fatalf("ability.Parse: %v", err)
	}
	stData, err := os.ReadFile(doc.StatsYAML)
	if err != nil {
		t.Fatal(err)
	}
	file, err := stats.Parse(stData)
	if err != nil {
		t.Fatalf("stats.Parse: %v", err)
	}
	meta, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:hud.png"}, meta)
	if err != nil {
		t.Fatalf("LoadAtlas: %v", err)
	}
	for _, d := range set.Abilities {
		if _, ok := atlas.Frames[d.ID]; !ok {
			t.Errorf("ability %q has no frame", d.ID)
		}
	}
	for _, e := range file.Effects {
		if _, ok := atlas.Frames[e.Name]; !ok {
			t.Errorf("status %q has no frame", e.Name)
		}
	}
	f, err := os.Open(doc.Image)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != doc.Width || cfg.Height != doc.Height || cfg.Width != 4*50-2 || cfg.Height != 3*50-2 {
		t.Errorf("sheet %+v %v, report %dx%d", cfg, err, doc.Width, doc.Height)
	}
	for _, name := range []string{"fireball", "fireball.noresource", "guard.disabled", "burn"} {
		if _, err := os.Stat(filepath.Join(out, "hud", name+".png")); err != nil {
			t.Errorf("icon %s: %v", name, err)
		}
	}

	// The same spec and flags write the same bytes.
	again := filepath.Join(dir, "again")
	runAbilityicons(t, ExitOK, spec, "-size", "48", "-frame", "hex", "-name", "hud", "-o", again, "-icons", "-step-rate", "30")
	for _, name := range []string{"hud.png", "hud.json", "hud.abilities.yaml", "hud.stats.yaml", "hud/burn.png"} {
		a, _ := os.ReadFile(filepath.Join(out, name))
		b, _ := os.ReadFile(filepath.Join(again, name))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", name)
		}
	}
}

func TestAbilityiconsOnlyStatuses(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpec(t, dir, "statuses:\n  - {id: haste, kind: buff, element: lightning, glyph: haste}\n")
	doc, raw := runAbilityicons(t, ExitOK, spec, "-o", dir, "-size", "32", "-frame", "round")
	if doc.AbilitiesYAML != "" || doc.StatsYAML == "" || doc.Frames != 1 {
		t.Errorf("report %s", raw)
	}
	var out bytes.Buffer
	if code := Run([]string{"abilityicons", spec, "-o", dir}, nil, &out, &out); code != ExitOK || !strings.Contains(out.String(), "0 abilities, 1 statuses, square frame, 64 pixels: 1 frames") {
		t.Errorf("exit %d: %s", code, out.String())
	}
}

func TestAbilityiconsUsage(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpec(t, dir, abilityiconsSpec)
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("abilities:\n  - {id: a, glyph: axe}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "takes one spec file"},
		{[]string{spec, spec}, "takes one spec file"},
		{[]string{spec, "-size", "40"}, "-size must be 32, 48, 64 or 128"},
		{[]string{spec, "-frame", "star"}, "-frame must be round, square or hex"},
		{[]string{spec, "-cooldown", "1"}, "-cooldown must be above 0 and below 1"},
		{[]string{spec, "-step-rate", "0"}, "-step-rate must be 1 to 1000"},
		{[]string{spec, "-columns", "-1"}, "-columns must be 0 or more"},
		{[]string{spec, "-name", "a/b"}, "-name must be a plain file name"},
		{[]string{bad}, "glyph must be one of"},
	} {
		var out, errBuf bytes.Buffer
		code := Run(append([]string{"abilityicons", "-o", dir}, tc.args...), nil, &out, &errBuf)
		if code != ExitUsage || !strings.Contains(errBuf.String()+out.String(), tc.want) {
			t.Errorf("%v: exit %d, %s%s, want %q", tc.args, code, out.String(), errBuf.String(), tc.want)
		}
	}
}
