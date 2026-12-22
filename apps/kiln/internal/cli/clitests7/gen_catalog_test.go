package clitests7

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestGenCatalog holds the catalog to its shape: both families have generators, every kind is unique and named after its command, and no generator is still a command of kiln's table or shares its old name with one.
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
		if g.Command.Name != g.OldName() || g.Kind == "" || strings.ContainsAny(g.Kind, " -/") {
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
		return strings.Compare(a.Family+"/"+a.Kind, b.Family+"/"+b.Kind)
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
	if code != clicore.ExitOK || strings.Count(stdout, "\n") != len(cligen.Catalog) || !strings.Contains(stdout, "kiln gen mesh backhoe  ") || !strings.Contains(stdout, "kiln gen tex redclay  ") {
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
		{"red clay texture", "", "tex/redclay"},
		{"clay", "tex", "tex/redclay"},
		{"tree", "mesh", "mesh/tree"},
		{"rug", "", "tex/carpet"},
		{"carpet", "", "tex/carpet"},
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
	if code != clicore.ExitOK || !strings.Contains(stdout, "No generator matches") {
		t.Errorf("a search that matches nothing: exit %d, %q", code, stdout)
	}
}

// TestGenSearchWholeWordsFirst ranks a generator whose kind or summary has the query as a whole word above one whose kind only holds it inside a word, or is held inside it: rug is in corrugated and car in carpet.
func TestGenSearchWholeWordsFirst(t *testing.T) {
	for _, c := range []struct {
		query          string
		whole, partial []string
	}{
		{"rug", []string{"tex/carpet", "tex/carpetpersian"}, []string{"tex/corrugated", "tex/corrugatedtin", "tex/corrugatedrust"}},
		{"carpet", []string{"tex/carpet", "tex/carpetpersian"}, []string{"mesh/car"}},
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

// TestGenRun runs a generator of each family, checking the JSON document names gen and the generator and the help it shows.
func TestGenRun(t *testing.T) {
	dir := t.TempDir()
	runs := []struct {
		args []string
		id   string
		out  string
	}{
		{[]string{"gen", "mesh", "crate", "-o", filepath.Join(dir, "crate.glb"), "-json"}, "mesh/crate", filepath.Join(dir, "crate.glb")},
		{[]string{"gen", "tex", "redclay", "-out", filepath.Join(dir, "clay"), "-size", "32", "-json"}, "tex/redclay", filepath.Join(dir, "clay")},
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
	if _, _, stderr = clitest1.RunCapture(t, "gen", "mesh", "crate", "-bogus"); !strings.Contains(stderr, "usage: kiln gen mesh crate [flags]") || !strings.Contains(stderr, "Run 'kiln gen mesh crate -h' for all its flags.") {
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
		{[]string{"texredclay"}, "kiln texredclay moved to kiln gen tex redclay"},
		{[]string{"gen", "mesh"}, "kiln gen mesh takes a kind"},
		{[]string{"gen", "mesh", "backho"}, `kiln gen has no mesh generator "backho"; did you mean kiln gen mesh backhoe`},
		{[]string{"gen", "mesh", "wall"}, `kiln gen has no mesh generator "wall"; kiln meshwall was merged into kiln arch: `},
		{[]string{"gen", "mesh", "meshbackhoe"}, "did you mean kiln gen mesh backhoe?"},
		{[]string{"gen", "tex", "backhoe"}, `kiln gen has no tex generator "backhoe"`},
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
`)
	t.Chdir(dir)
	code, stdout, stderr := clitest1.RunApp(t, nil, "pipeline", "build", "assets.pipeline.yaml", "-json")
	var doc clicore.PipelineResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("pipeline build: exit %d, %+v\n%s", code, doc, stderr)
	}
	for _, f := range []string{"out/crate.glb", "out/barrel.glb"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("the pipeline wrote no %s: %v", f, err)
		}
	}
}
