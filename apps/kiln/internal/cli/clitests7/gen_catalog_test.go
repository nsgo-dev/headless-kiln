package clitests7

import (
	"cmp"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestGenCatalog holds the catalog to its shape: every family has generators, every kind is unique, and no generator is still a command of kiln's table or shares its old name with one.
func TestGenCatalog(t *testing.T) {
	for _, f := range cligen.Families {
		if cligen.Count(f) == 0 {
			t.Errorf("the %s family has no generators", f)
		}
	}
	seen := map[string]bool{}
	for _, g := range cligen.Catalog {
		if seen[g.ID()] {
			t.Errorf("%s is in the catalog twice", g.ID())
		}
		seen[g.ID()] = true
		if g.OldName() == "" || g.Kind == "" || strings.ContainsAny(g.Kind, " -/") {
			t.Errorf("%s: command %q, kind %q", g.ID(), g.Command.Name, g.Kind)
		}
		if cliassetgraph.Lookup(g.OldName()) != nil {
			t.Errorf("kiln %s is both a command and the generator kiln %s", g.OldName(), g.Name())
		}
		if got := cligen.Lookup(g.Family, g.Kind); got == nil || got.ID() != g.ID() {
			t.Errorf("Lookup(%s, %s) = %v", g.Family, g.Kind, got)
		}
		if g.Command.NoStep != "" {
			t.Errorf("%s cannot be a pipeline step: %s", g.ID(), g.Command.NoStep)
		}
	}
	if !slices.IsSortedFunc(cligen.Catalog, func(a, b cligen.Generator) int {
		return cmp.Or(cmp.Compare(slices.Index(cligen.Families, a.Family), slices.Index(cligen.Families, b.Family)), strings.Compare(a.Kind, b.Kind))
	}) {
		t.Error("the catalog is not sorted by family and kind")
	}
}

// TestGenOverview pins bare kiln gen: a short usage with the families and their counts, exit 0.
func TestGenOverview(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "gen")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, f := range cligen.Families {
		if want := "kiln gen " + f + " <kind>"; !strings.Contains(stdout, want) {
			t.Errorf("kiln gen does not show %q:\n%s", want, stdout)
		}
	}
	if !strings.HasPrefix(stdout, "usage: kiln gen <family> <kind> [flags]\n") || !strings.Contains(stdout, "kiln gen -search") || !strings.Contains(stdout, "kiln gen -list") {
		t.Errorf("kiln gen:\n%s", stdout)
	}
}

// TestGenList lists one family and every family, as text and as JSON.
func TestGenList(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "gen", "-list", "tex", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var doc cligen.CatalogResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.Command != "gen" || doc.Family != "tex" || len(doc.Generators) != cligen.Count(cligen.Tex) {
		t.Fatalf("kiln gen -list tex: %+v", doc.JSONResult)
	}
	for _, e := range doc.Generators {
		if e.Family != "tex" || e.Run != "kiln gen tex "+e.Kind || e.Summary == "" || e.Score != 0 {
			t.Errorf("entry %+v", e)
		}
	}
	code, stdout, _ = clitest1.RunCapture(t, "gen", "-list")
	if code != clicore.ExitOK || strings.Count(stdout, "\n") != len(cligen.Catalog) || !strings.Contains(stdout, "kiln gen mesh backhoe  ") || !strings.Contains(stdout, "kiln gen tex linen  ") {
		t.Errorf("kiln gen -list: exit %d, %d lines", code, strings.Count(stdout, "\n"))
	}
	for _, args := range [][]string{{"-list", "wood"}, {"-list", "mesh", "tex"}, {"-list", "-search", "wood"}, {"-list", "-o", "x.png"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"gen"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("kiln gen %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// TestGenSearch ranks generators by their kind before their summary, the same way on every run.
func TestGenSearch(t *testing.T) {
	cases := []struct{ query, family, top string }{
		{"wooden barrel", "", "mesh/barrel"},
		{"barrels", "", "mesh/barrel"},
		{"backhoe", "", "mesh/backhoe"},
		{"red clay texture", "", "tex/dirt"},
		{"dirt", "tex", "tex/dirt"},
		{"tree", "mesh", "mesh/tree"},
		{"rug", "", "mesh/rug"},
		{"carpet", "", "tex/carpet"},
		{"dentist chair", "", "kit/dentist"},
		{"dungeon kit", "", "kit/dungeon"},
	}
	for _, c := range cases {
		args := []string{"gen", "-search", c.query, "-json"}
		if c.family != "" {
			args = append(args, c.family)
		}
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
		var doc cligen.CatalogResult
		clitest1.DecodeOne(t, stdout, &doc)
		if len(doc.Generators) == 0 || doc.Generators[0].Family+"/"+doc.Generators[0].Kind != c.top {
			t.Errorf("kiln gen -search %q %s: %+v, want %s first", c.query, c.family, doc.Generators, c.top)
			continue
		}
		if doc.Search != c.query || len(doc.Generators) > 20 || !slices.IsSortedFunc(doc.Generators, func(a, b cligen.CatalogEntry) int { return b.Score - a.Score }) {
			t.Errorf("kiln gen -search %q: %+v", c.query, doc)
		}
		_, again, _ := clitest1.RunCapture(t, args...)
		if again != stdout {
			t.Errorf("kiln gen -search %q differs between runs", c.query)
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "gen", "-search", "zzzqqq")
	if code != clicore.ExitOK || !strings.Contains(stdout, "No generator matches") || !strings.Contains(stdout, `kiln help -search "zzzqqq"`) {
		t.Errorf("a search that matches nothing: exit %d, %q", code, stdout)
	}
}

// TestGenSearchMakers finds the commands outside the catalog that make what kiln gen has no family for, each as kiln runs it and only in a search of every family, and reads Chinese.
func TestGenSearchMakers(t *testing.T) {
	for _, c := range []struct{ query, want string }{
		{"ui buttons", "kiln uikit"}, {"mouse cursor", "kiln cursor"}, {"sound effect", "kiln sfx"}, {"game music", "kiln music"}, {"engine sound", "kiln enginesound"}, {"gamepad button prompts", "kiln prompts"},
		{"cube", "kiln cad"}, {"modular level kit", "kiln modular"}, {"modular level kit", "kiln gen kit arch"}, {"make a sword", "kiln gen mesh sword"}, {"street lamp", "kiln gen mesh streetlamp"},
		{"make a wooden crate prop with beveled edges", "kiln gen mesh crate"}, {"剑", "kiln gen mesh sword"}, {"草地", "kiln gen tex grass"}, {"音乐", "kiln music"}, {"texture", "kiln texture"}, {"prop", "kiln gen mesh prop"},
		{"road", "kiln road"}, {"spline", "kiln curve"},
	} {
		code, stdout, _ := clitest1.RunCapture(t, "gen", "-search", c.query, "-json")
		var doc cligen.CatalogResult
		clitest1.DecodeOne(t, stdout, &doc)
		var top []string
		for _, e := range doc.Generators[:min(3, len(doc.Generators))] {
			top = append(top, e.Run)
		}
		if code != clicore.ExitOK || !slices.Contains(top, c.want) {
			t.Errorf("kiln gen -search %q: exit %d, the top three are %q, want %s among them", c.query, code, top, c.want)
		}
	}
	for _, m := range cligen.Search("ui buttons", cligen.Mesh) {
		if m.Family != cligen.Mesh {
			t.Errorf("kiln gen -search \"ui buttons\" mesh lists %s", m.Name())
		}
	}
	makers := map[string]bool{}
	for _, m := range cligen.Makers {
		makers[m.Kind] = true
	}
	for _, name := range notCatalog["it makes 2D or UI art or sound, which the catalog has no family for"] {
		if !makers[name] {
			t.Errorf("kiln gen -search does not rank %s; add it to cligen's makerNames", name)
		}
	}
}

// TestGenSearchWholeWordsFirst ranks a generator whose kind or summary has the query as a whole word above one whose kind only holds it inside a word, or is held inside it: rug is in corrugated and car in carpet.
func TestGenSearchWholeWordsFirst(t *testing.T) {
	for _, c := range []struct {
		query          string
		whole, partial []string
	}{
		{"rug", []string{"tex/carpet"}, []string{"tex/corrugated", "tex/corrugatedtin", "tex/corrugatedrust"}},
		{"carpet", []string{"tex/carpet"}, []string{"mesh/car"}},
	} {
		score := map[string]int{}
		for _, m := range cligen.Search(c.query, "") {
			score[m.Family+"/"+m.Kind] = m.Score
		}
		for _, w := range c.whole {
			if score[w] == 0 {
				t.Errorf("kiln gen -search %s does not find %s: %v", c.query, w, score)
			}
			for _, p := range c.partial {
				if score[p] >= score[w] {
					t.Errorf("kiln gen -search %s scores %s %d, not below %s %d", c.query, p, score[p], w, score[w])
				}
			}
		}
		// A whole word of a summary alone scores 10; a match inside a word scores less.
		for _, p := range c.partial {
			if score[p] >= 10 {
				t.Errorf("kiln gen -search %s scores %s %d, a whole summary word's score or more", c.query, p, score[p])
			}
		}
	}
}

// TestGenSearchHomes leads whoever asks for a house, a home or a village to the generators that make houses, above the kennels, coops and bird boxes whose kinds only hold the word.
func TestGenSearchHomes(t *testing.T) {
	for _, query := range []string{"house", "home", "village", "dwelling", "village house", "houses", "房子", "村庄"} {
		var names []string
		for _, m := range cligen.Search(query, "") {
			names = append(names, m.Name())
		}
		top := names[:min(3, len(names))]
		for _, want := range []string{"gen mesh cabin", "gen mesh building"} {
			if !slices.Contains(top, want) {
				t.Errorf("kiln gen -search %q: the top three are %q, want %s among them", query, top, want)
			}
		}
	}
	var village []string
	for _, m := range cligen.Search("village", "") {
		village = append(village, m.Name())
	}
	if !slices.Contains(village[:min(5, len(village))], "gen kit viking") {
		t.Errorf("kiln gen -search village: the top five are %q, want gen kit viking among them", village[:min(5, len(village))])
	}
}

// TestGenRun runs a generator of each family, checking the JSON document names gen and the generator and the help it shows.
func TestGenRun(t *testing.T) {
	dir := t.TempDir()
	runs := []struct {
		args []string
		id   string
		out  string
	}{
		{[]string{"gen", "mesh", "crate", "-o", filepath.Join(dir, "crate.glb"), "-json"}, "mesh/crate", filepath.Join(dir, "crate.glb")},
		{[]string{"gen", "kit", "tavern", "-o", filepath.Join(dir, "tavern.glb"), "-json"}, "kit/tavern", filepath.Join(dir, "tavern.glb")},
		{[]string{"gen", "tex", "linen", "-o", filepath.Join(dir, "linen"), "-size", "32", "-json"}, "tex/linen", filepath.Join(dir, "linen")},
	}
	for _, r := range runs {
		code, stdout, stderr := clitest1.RunCapture(t, r.args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d: %s", r.args, code, stderr)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatal(err)
		}
		if doc["command"] != "gen" || doc["generator"] != r.id || doc["ok"] != true {
			t.Errorf("kiln %v: %v", r.args, doc)
		}
		if _, err := os.Stat(r.out); err != nil {
			t.Errorf("kiln %v wrote no %s: %v", r.args, r.out, err)
		}
	}
	// A usage mistake keeps the -json promise and names the generator.
	code, stdout, stderr := clitest1.RunCapture(t, "gen", "mesh", "crate", "-bogus", "-json")
	var fail map[string]any
	if err := json.Unmarshal([]byte(stdout), &fail); err != nil || code != clicore.ExitUsage || fail["command"] != "gen" || fail["generator"] != "mesh/crate" || fail["ok"] != false {
		t.Errorf("kiln gen mesh crate -bogus -json: exit %d, %q, %v", code, stdout, err)
	}
	if _, _, stderr = clitest1.RunCapture(t, "gen", "mesh", "crate", "-bogus"); !strings.Contains(stderr, "usage: kiln gen mesh crate [flags]") || !strings.Contains(stderr, "Run 'kiln gen mesh crate -h' for its flags.") {
		t.Errorf("kiln gen mesh crate -bogus: %q", stderr)
	}
	code, _, help := clitest1.RunCapture(t, "gen", "mesh", "crate", "-h")
	if code != clicore.ExitOK || !strings.HasPrefix(help, "usage: kiln gen mesh crate [flags]\n\n") || !strings.Contains(help, "  -style style") {
		t.Errorf("kiln gen mesh crate -h: exit %d, %q", code, help)
	}
	if code, again, _ := clitest1.RunCapture(t, "help", "gen", "mesh", "crate"); code != clicore.ExitOK || again != help {
		t.Errorf("kiln help gen mesh crate: exit %d, %q, want %q", code, again, help)
	}
}

// TestGenMoved holds the removed generator names and the mistakes kiln gen catches to exit 2 with what to run instead.
func TestGenMoved(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"meshbackhoe", "-o", "x.glb"}, "kiln meshbackhoe moved to kiln gen mesh backhoe"},
		{[]string{"help", "meshbackhoe"}, "kiln meshbackhoe moved to kiln gen mesh backhoe"},
		{[]string{"texlinen"}, "kiln texlinen moved to kiln gen tex linen"},
		{[]string{"tavern", "-o", "t.glb"}, "kiln tavern moved to kiln gen kit tavern"},
		{[]string{"weapon"}, "kiln weapon moved to kiln gen mesh weapon"},
		{[]string{"track"}, "kiln track moved to kiln gen mesh racetrack"},
		{[]string{"caustic"}, "kiln caustic moved to kiln gen tex causticloop"},
		{[]string{"stairs", "-type", "spiral"}, "kiln stairs moved to kiln gen mesh stairs"},
		{[]string{"mech"}, "kiln mech moved to kiln gen mesh mech"},
		{[]string{"noise"}, "kiln noise moved to kiln gen tex noise"},
		{[]string{"flipbook"}, "kiln flipbook moved to kiln gen tex flipbook"},
		{[]string{"tree", "-style", "oak"}, "kiln tree moved to kiln gen mesh tree"},
		{[]string{"rock"}, "kiln rock moved to kiln gen mesh rock"},
		{[]string{"fence"}, "kiln fence moved to kiln gen mesh fence"},
		{[]string{"sign"}, "kiln sign moved to kiln gen mesh sign"},
		{[]string{"turret"}, "kiln turret moved to kiln gen mesh turret"},
		{[]string{"train"}, "kiln train moved to kiln gen mesh train"},
		{[]string{"meshtree"}, "kiln meshtree was merged into kiln gen mesh tree: "},
		{[]string{"gen", "mesh", "tree", "-species", "pine"}, "-species is now -style; "},
		{[]string{"gen", "mesh", "rock", "-style", "crystal"}, "-style is now -type; "},
		{[]string{"gen", "mesh", "sign", "-style", "roadsign"}, "-style is now -type; "},
		{[]string{"gen", "mesh", "train", "-style", "tram"}, "-style is now -type; "},
		{[]string{"gen", "mesh", "turret", "-style", "sentry"}, "-style is now -type"},
		{[]string{"skybox"}, "kiln skybox was merged into kiln gen tex sky: "},
		{[]string{"gen", "tex", "skybox", "-o", "x"}, `kiln gen has no tex generator "skybox"; kiln skybox was merged into kiln gen tex sky: `},
		{[]string{"meshterrain"}, "kiln meshterrain was merged into kiln terrain: "},
		{[]string{"gen", "mesh", "terrain", "-o", "x.glb"}, `kiln gen has no mesh generator "terrain"; kiln meshterrain was merged into kiln terrain: `},
		{[]string{"gen", "mesh", "road", "-o", "x.glb"}, `kiln gen has no mesh generator "road"; kiln meshroad was merged into kiln road: `},
		{[]string{"spline"}, "kiln spline was merged into kiln curve: "},
		{[]string{"gen", "mesh", "spline", "-o", "x.glb"}, `kiln gen has no mesh generator "spline"; kiln spline was merged into kiln curve: `},
		{[]string{"meshstairs"}, "kiln meshstairs was merged into kiln gen mesh stairs: "},
		{[]string{"gen", "mesh", "stairs", "-layout", "l-turn"}, "-layout is now -type; l-turn and u-turn are l-shaped and u-shaped with -turn left, and a spiral takes its width W as -radius 1.18*W"},
		{[]string{"gen", "mesh", "stairs", "-railings", "-o", "x.glb"}, "-railings takes both, left, right or none"},
		{[]string{"gen", "mesh", "stairs", "-radius", "0", "-o", "x.glb"}, "-radius must be above 0"},
		{[]string{"gen", "mesh", "stairs", "-type", "u-turn", "-o", "x.glb"}, "stairs type u-turn is now u-shaped"},
		{[]string{"gen", "mesh", "mech", "-style", "loader"}, "-style is now -type; loader is industrial and spider is spider-walker"},
		{[]string{"gen", "mesh", "mech", "-type", "spider", "-o", "x.glb"}, "mech type spider is now spider-walker"},
		{[]string{"gen", "tex", "noise", "-type", "voronoi-f1", "-o", "x.png"}, "noise type voronoi-f1 is now voronoi"},
		{[]string{"gen", "tex", "flipbook", "-effect", "flame", "-o", "x.png"}, "flipbook effect flame is now fire"},
		{[]string{"gen", "tex", "flipbook", "-cols", "4"}, "-cols is now -grid; write the columns and rows as -grid CxR"},
		{[]string{"gen", "tex", "flipbook", "-cell-size", "0", "-o", "x.png"}, "-cell-size must be between"},
		{[]string{"gen", "mesh"}, "kiln gen mesh takes a kind"},
		{[]string{"gen", "mesh", "dentist"}, `kiln gen has no mesh generator "dentist"; did you mean kiln gen kit dentist?`},
		{[]string{"gen", "tex", "tavern"}, "did you mean kiln gen mesh tavern or kiln gen kit tavern?"},
		{[]string{"gen", "kit", "harbor"}, `kiln gen has no kit generator "harbor"; kiln harbor was merged into kiln gen kit lighthouse: `},
		{[]string{"gen", "mesh", "backho"}, `kiln gen has no mesh generator "backho"; did you mean kiln gen mesh backhoe`},
		{[]string{"gen", "mesh", "wall"}, `kiln gen has no mesh generator "wall"; kiln meshwall was merged into kiln gen kit arch: `},
		{[]string{"gen", "mesh", "meshbackhoe"}, "did you mean kiln gen mesh backhoe?"},
		{[]string{"gen", "tex", "backhoe"}, `kiln gen has no tex generator "backhoe"; did you mean kiln gen mesh backhoe?`},
		{[]string{"gen", "-json", "mesh", "backhoe"}, "put the generator's flags after its kind"},
		{[]string{"help", "gen", "mesh", "nosuch"}, `kiln gen has no mesh generator "nosuch"`},
	}
	for _, c := range cases {
		code, _, stderr := clitest1.RunCapture(t, c.args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("kiln %v: exit %d, stderr %q lacks %q", c.args, code, stderr, c.want)
		}
	}
	// Tools of the mesh and texture families stay commands.
	for _, name := range []string{"meshclean", "meshdecimate", "texblur", "texquantize"} {
		if cliassetgraph.Lookup(name) == nil {
			t.Errorf("kiln %s is no longer a command", name)
		}
	}
}

// TestGenPipelineAndPlan runs generators as pipeline steps, named either way, and from a plan's generator line.
func TestGenPipelineAndPlan(t *testing.T) {
	dir := t.TempDir()
	clitest1.WriteTestFile(t, filepath.Join(dir, "assets.pipeline.yaml"), `steps:
  crate:
    command: gen mesh crate
    args: [-o, out/crate.glb]
    outputs: [out/crate.glb]
  barrel:
    command: gen
    args: [mesh, barrel, -o, out/barrel.glb]
    outputs: [out/barrel.glb]
  tavern:
    command: gen kit tavern
    args: [-o, out/tavern.glb]
    outputs: [out/tavern.glb]
`)
	t.Chdir(dir)
	code, stdout, stderr := clitest1.RunApp(t, nil, "pipeline", "build", "assets.pipeline.yaml", "-json")
	var doc clicore.PipelineResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("pipeline build: exit %d, %+v\n%s", code, doc, stderr)
	}
	for _, f := range []string{"out/crate.glb", "out/barrel.glb", "out/tavern.glb"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("the pipeline wrote no %s: %v", f, err)
		}
	}
}

// notCatalog are the commands that can make an asset from flags alone yet are not kiln gen generators, by why.
var notCatalog = map[string][]string{
	"it works on inputs its flags name":                                   {"interiormap", "settle", "splat", "terraintile", "vectorfield", "wfc"},
	"it lays out a level or world, or lights one, for a game engine":      {"daylight", "fantasymap", "road", "sky", "terrain", "tilemap", "world"},
	"it simulates or bakes":                                               {"boids", "ocean", "smokesim"},
	"it makes 2D or UI art or sound, which the catalog has no family for": {"cropset", "enginesound", "matchset", "mergeset", "music", "prompts", "uikit", "uiscreens"},
	"it is a tool that also has presets":                                  {"emitter", "extrude", "matlib", "modular"},
}

// TestGeneratorsAreInCatalog holds every command that writes an output, takes no argument and has no -in to notCatalog: any other makes an asset from its flags alone, so it belongs in the catalog.
func TestGeneratorsAreInCatalog(t *testing.T) {
	reviewed := map[string]bool{}
	for _, names := range notCatalog {
		for _, name := range names {
			reviewed[name] = false
		}
	}
	for _, c := range cliassetgraph.Commands {
		fs := cliassemble2.NewFlagSet(c, io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		if c.Args != "" || fs.Lookup("in") != nil || fs.Lookup("o") == nil && fs.Lookup("out-dir") == nil {
			continue
		}
		if _, ok := reviewed[c.Name]; !ok {
			t.Errorf("kiln %s makes an asset from its flags alone: %s; list it in cligen as a generator, or in notCatalog with why not", c.Name, c.Summary)
		}
		reviewed[c.Name] = true
	}
	for name, found := range reviewed {
		if !found {
			t.Errorf("notCatalog lists %s, which is no such command", name)
		}
	}
}

// TestUnknownNameJSON holds a name that is no command or generator to exit 2, one failure document with -json that says what to run instead, and the same words on stderr.
func TestUnknownNameJSON(t *testing.T) {
	cases := []struct {
		args        []string
		command     string
		replacement string
		// suggestion is one the document must list, "" when it must list none.
		suggestion string
		want       string
	}{
		{[]string{"zzqqzz", "-json"}, "zzqqzz", "", "", `unknown command "zzqqzz"; find one with kiln help -search`},
		{[]string{"meshremesh", "-json", "a.glb", "-o", "b.glb"}, "meshremesh", "remesh", "", "kiln meshremesh was merged into kiln remesh: "},
		{[]string{"meshbackhoe", "-json"}, "meshbackhoe", "gen mesh backhoe", "", "kiln meshbackhoe moved to kiln gen mesh backhoe"},
		{[]string{"barrel", "-json"}, "barrel", "gen mesh barrel", "", `unknown command "barrel"; did you mean kiln gen mesh barrel?`},
		{[]string{"barrel", "-style", "oak", "-json=true"}, "barrel", "gen mesh barrel", "", "did you mean kiln gen mesh barrel?"},
		{[]string{"meshbarel", "-json"}, "meshbarel", "", "gen mesh barrel", "did you mean kiln gen mesh barrel"},
		{[]string{"turntabel", "-json"}, "turntabel", "", "turntable", "did you mean kiln turntable"},
		{[]string{"decimate", "-json"}, "decimate", "mesh", "", `unknown command "decimate"; for fewer triangles run kiln mesh in.glb -target-tris 15000 -o small.glb`},
		{[]string{"build", "a.cad.yaml", "-json"}, "build", "cad", "", `unknown command "build"; did you mean kiln cad?`},
		{[]string{"build", "-json"}, "build", "", "cad", `unknown command "build"; did you mean kiln cad or kiln sculpt or kiln assemble?`},
		{[]string{"info", "a.glb", "-json"}, "info", "inspect", "", `unknown command "info"; did you mean kiln inspect?`},
		// These words are in summaries and in no name or everyday phrase, so they suggest nothing.
		{[]string{"provenance", "-json"}, "provenance", "", "", `unknown command "provenance"; find one with kiln help -search`},
		{[]string{"sidecar", "-json"}, "sidecar", "", "", `unknown command "sidecar"; find one with kiln help -search`},
		{[]string{"marble", "-json"}, "marble", "gen tex marble", "", "did you mean kiln gen tex marble?"},
		{[]string{"help", "barrel", "-json"}, "help", "gen mesh barrel", "", "did you mean kiln gen mesh barrel?"},
		{[]string{"help", "gen", "barrel", "-json"}, "help", "gen mesh barrel", "", "did you mean kiln gen mesh barrel?"},
		{[]string{"gen", "barrel", "-json"}, "gen", "gen mesh barrel", "", `unknown gen operation "barrel"; did you mean kiln gen mesh barrel?`},
		{[]string{"gen", "barrel", "-style", "oak", "-json"}, "gen", "gen mesh barrel", "", "did you mean kiln gen mesh barrel?"},
		{[]string{"gen", "-json", "barrel"}, "gen", "gen mesh barrel", "", "did you mean kiln gen mesh barrel?"},
		{[]string{"gen", "zzqqzz", "-json"}, "gen", "", "", "want mesh <kind>, kit <kind>, tex <kind>"},
		{[]string{"gen", "mesh", "barel", "-json"}, "gen", "", "gen mesh barrel", "did you mean kiln gen mesh barrel"},
		{[]string{"gen", "tex", "barrel", "-json"}, "gen", "gen mesh barrel", "", "did you mean kiln gen mesh barrel?"},
		{[]string{"gen", "mesh", "zzqqzz", "-json"}, "gen", "", "", `kiln gen has no mesh generator "zzqqzz"`},
		{[]string{"gen", "mesh", "wall", "-json"}, "gen", "gen kit arch", "", "kiln meshwall was merged into kiln gen kit arch"},
		{[]string{"gen", "kit", "harbor", "-json"}, "gen", "gen kit lighthouse", "", "kiln harbor was merged into kiln gen kit lighthouse"},
		{[]string{"tavern", "-json"}, "tavern", "gen kit tavern", "", "kiln tavern moved to kiln gen kit tavern"},
		{[]string{"gen", "tavern", "-json"}, "gen", "", "gen kit tavern", "did you mean kiln gen mesh tavern or kiln gen kit tavern?"},
		{[]string{"gen", "mesh", "-json"}, "gen", "", "", "kiln gen mesh takes a kind"},
	}
	for _, c := range cases {
		code, stdout, stderr := clitest1.RunCapture(t, c.args...)
		var doc struct {
			Version     int      `json:"version"`
			Command     string   `json:"command"`
			OK          *bool    `json:"ok"`
			Error       string   `json:"error"`
			Replacement string   `json:"replacement"`
			Suggestions []string `json:"suggestions"`
		}
		clitest1.DecodeOne(t, stdout, &doc)
		if code != clicore.ExitUsage || doc.Version != 1 || doc.Command != c.command || doc.OK == nil || *doc.OK {
			t.Errorf("kiln %v: exit %d, %s", c.args, code, stdout)
		}
		if !strings.Contains(doc.Error, c.want) || !strings.Contains(stderr, doc.Error) {
			t.Errorf("kiln %v: error %q lacks %q, or stderr %q lacks the error", c.args, doc.Error, c.want, stderr)
		}
		if doc.Replacement != c.replacement || (c.suggestion == "") != (len(doc.Suggestions) == 0) || c.suggestion != "" && !slices.Contains(doc.Suggestions, c.suggestion) {
			t.Errorf("kiln %v: replacement %q and suggestions %q, want %q and %q", c.args, doc.Replacement, doc.Suggestions, c.replacement, c.suggestion)
		}
		for _, name := range append(doc.Suggestions, doc.Replacement) {
			if name == "" {
				continue
			}
			if code, _, stderr := clitest1.RunCapture(t, append([]string{"help"}, strings.Fields(name)...)...); code != clicore.ExitOK {
				t.Errorf("kiln %v names %q, which kiln help does not know: %s", c.args, name, stderr)
			}
		}
	}
	// Without -json stdout stays empty.
	if code, stdout, stderr := clitest1.RunCapture(t, "gen", "mesh", "barel"); code != clicore.ExitUsage || stdout != "" || !strings.HasPrefix(stderr, "kiln gen: ") {
		t.Errorf("kiln gen mesh barel: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
