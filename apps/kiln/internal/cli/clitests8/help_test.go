package clitests8

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// helpOverviewBudget is the most bytes the kiln help overview may take, so an agent harness that cuts tool output short still shows all of it.
const helpOverviewBudget = 8000

// helpEvalTasks are tasks as a user asks an agent for them, each with the commands that do the job; kiln help -search must rank one of them in its top five.
var helpEvalTasks = []struct {
	task string
	want []string
}{
	{"reduce the triangle count of this model for mobile", []string{"lodgen", "budgetfit", "meshdecimate", "mesh"}},
	{"make the texture tile without seams", []string{"texseamless"}},
	{"add a walk cycle to my rigged character", []string{"clip"}},
	{"check the glb fits a web budget", []string{"check"}},
	{"convert an fbx from mixamo to glb", []string{"convert"}},
	{"unwrap the UVs of my mesh", []string{"uv", "unwrap"}},
	{"render a turnaround sheet of my model from every side", []string{"views"}},
	{"make a 360 degree spinning gif of the model", []string{"turntable"}},
	{"rig my character mesh with a humanoid skeleton", []string{"rig", "skinbind"}},
	{"retarget a mocap bvh onto my character", []string{"retarget"}},
	{"export the scene to fbx for unity", []string{"export"}},
	{"bake the high poly detail into a normal map on the low poly mesh", []string{"bakemaps"}},
	{"generate LODs for my game asset", []string{"lodgen"}},
	{"fix holes and non-manifold geometry in a scanned mesh", []string{"meshclean", "manifold", "cap", "mesh"}},
	{"turn concept art into reference images", []string{"reference"}},
	{"compare my model's silhouette to the concept art", []string{"compare"}},
	{"make a sprite sheet of the character for a 2D game", []string{"sprite"}},
	{"create collision hulls for physics", []string{"hull", "collision"}},
	{"bake a navmesh for the level", []string{"navmesh"}},
	{"pack the occlusion roughness metallic maps into one texture", []string{"texpack", "orm"}},
	{"create a tileable procedural PBR material", []string{"texture"}},
	{"preview a material on a shader ball", []string{"material"}},
	{"import an obj file into a scene", []string{"import"}},
	{"smooth a lumpy mesh", []string{"smooth"}},
	{"mirror the left half of the mesh to the right", []string{"mirror"}},
	{"boolean subtract one mesh from another", []string{"boolean"}},
	{"bevel the hard edges of the prop", []string{"bevel"}},
	{"subdivide the mesh for a smoother surface", []string{"subdiv"}},
	{"set the pivot to the bottom center of the model", []string{"pivot"}},
	{"make the model watertight with a uniform remesh", []string{"remesh"}},
	{"retopologize the sculpt into quads", []string{"quadremesh"}},
	{"find free HDRIs and models to download", []string{"assets"}},
	{"check the rig's skin weights for errors", []string{"rigcheck"}},
	{"add lip sync to the character from dialogue", []string{"lip"}},
	{"extract root motion from the run animation", []string{"rootmotion"}},
	{"create blendshapes for facial expressions", []string{"shape", "morph"}},
	{"bake lightmaps for the static level geometry", []string{"bake", "lightbake"}},
	{"give my scene an atmospheric lighting mood", []string{"mood", "lighting"}},
	{"make a physical sky hdr", []string{"sky"}},
	{"generate a procedural tree", []string{"gen mesh tree"}},
	{"scatter rocks across the terrain", []string{"scatter", "ecosystem"}},
	{"make an app icon from my model", []string{"appicon"}},
	{"make inventory item icons for an rpg", []string{"icon"}},
	{"validate a gltf file against the specification", []string{"gltfcheck"}},
	{"measure the wall thickness for 3d printing", []string{"inspect", "check"}},
	{"build a hard-surface part from a cad file", []string{"cad"}},
	{"sculpt an organic creature", []string{"sculpt"}},
	{"combine sculpted and cad parts into one model", []string{"assemble"}},
	{"trim dead frames at the start of an animation clip", []string{"animtrim", "animclip"}},
	{"shrink the textures inside a glb to save memory", []string{"glbopt"}},
	{"make the character's hair swing with spring bones", []string{"spring"}},
	{"render the cutscene's frames to an mp4", []string{"frames"}},
	{"fit the sculpt's numbers to match the reference silhouettes", []string{"fit"}},
	{"paint the concept art onto the model's textures", []string{"project"}},
	{"merge several glb files into one", []string{"merge"}},
	{"reduce draw calls by combining materials into an atlas", []string{"atlas", "matops", "glbopt"}},
	{"paint a noise mask into vertex colours", []string{"vcolor"}},
	{"apply a calibrated gold material preset to a model", []string{"matswap"}},
	{"rename skeleton bones", []string{"animrename", "retargetmap"}},
	{"simulate cloth draping over a character", []string{"clothsim", "garment"}},
	{"break a mesh into voronoi fracture pieces", []string{"destruct"}},
	{"show the yaml format reference for sculpt files", []string{"spec"}},
	{"start a new character project from a template", []string{"init"}},
	{"generate a wooden barrel prop", []string{"gen mesh barrel"}},
	{"generate a red clay texture", []string{"gen tex redclay"}},
	{"rug", []string{"gen tex carpet", "gen tex carpetpersian"}},
	{"carpet", []string{"gen tex carpet", "gen tex carpetpersian"}},
}

// helpCommandExists reports whether kiln help -search may list name: a command of the table, or a generator of kiln gen such as gen mesh barrel.
func helpCommandExists(name string) bool {
	if f := strings.Fields(name); len(f) == 3 && f[0] == "gen" {
		return cligen.Lookup(f[1], f[2]) != nil
	}
	return cliassetgraph.Lookup(name) != nil
}

// helpSearchMatches runs kiln help -search query -json and returns the names it ranks, best first.
func helpSearchMatches(t *testing.T, query string) []string {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, "help", "-search", query, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln help -search %q: exit %d, stderr %q", query, code, stderr)
	}
	var doc struct {
		OK      bool   `json:"ok"`
		Command string `json:"command"`
		Query   string `json:"query"`
		Matches []struct {
			Name  string  `json:"name"`
			Score float64 `json:"score"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Command != "help" || doc.Query != query {
		t.Fatalf("kiln help -search %q -json: %v\n%s", query, err, stdout)
	}
	names := make([]string, len(doc.Matches))
	for i, m := range doc.Matches {
		names[i] = m.Name
		if i > 0 && m.Score > doc.Matches[i-1].Score {
			t.Errorf("kiln help -search %q ranks %s (%g) below %s (%g)", query, m.Name, m.Score, names[i-1], doc.Matches[i-1].Score)
		}
	}
	return names
}

// TestHelpSearchEval holds kiln help -search to realistic tasks: for at least 90% of them, a command that does the job is in the top five. It logs the top-1 and top-5 hit rates and the tasks that miss.
func TestHelpSearchEval(t *testing.T) {
	if len(helpEvalTasks) < 40 {
		t.Fatalf("%d tasks; the eval needs at least 40", len(helpEvalTasks))
	}
	top1, top5 := 0, 0
	for _, task := range helpEvalTasks {
		for _, w := range task.want {
			if !helpCommandExists(w) {
				t.Errorf("task %q expects kiln %s, which is no command", task.task, w)
			}
		}
		got := helpSearchMatches(t, task.task)
		for _, name := range got {
			if _, merged := clicore.MergedInto(name); merged {
				t.Errorf("kiln help -search %q lists %s, which was merged", task.task, name)
			}
		}
		top := got[:min(5, len(got))]
		if len(top) > 0 && slices.Contains(task.want, top[0]) {
			top1++
		}
		if slices.ContainsFunc(top, func(n string) bool { return slices.Contains(task.want, n) }) {
			top5++
		} else {
			t.Logf("miss: %q wants %v, top five %v", task.task, task.want, top)
		}
	}
	n := len(helpEvalTasks)
	t.Logf("kiln help -search eval: top-1 %d/%d (%.1f%%), top-5 %d/%d (%.1f%%)", top1, n, 100*float64(top1)/float64(n), top5, n, 100*float64(top5)/float64(n))
	if top5*10 < n*9 {
		t.Errorf("top-5 hit rate %d/%d is below 90%%", top5, n)
	}
}

// TestHelpSearchWholeWordsFirst ranks a topic whose name or summary has the query as a whole word above one whose name only holds it inside a word: rug finds the carpets before corrugated.
func TestHelpSearchWholeWordsFirst(t *testing.T) {
	got := helpSearchMatches(t, "rug")
	carpet := slices.Index(got, "gen tex carpet")
	if carpet < 0 {
		t.Fatalf("kiln help -search rug: %v lacks gen tex carpet", got)
	}
	for i, name := range got {
		if strings.HasPrefix(name, "gen tex corrugated") && i < carpet {
			t.Errorf("kiln help -search rug ranks %s above gen tex carpet: %v", name, got)
		}
	}
}

// TestHelpSearchTasks holds the tasks worded in none of the words of the right command's summary to rank it in the top three.
func TestHelpSearchTasks(t *testing.T) {
	for _, c := range []struct {
		task string
		want []string
	}{
		{"recolour a material", []string{"matswap"}},
		{"recolor a material", []string{"matswap"}},
		{"change the colour of a model", []string{"matswap"}},
		{"change the car's paint color", []string{"matswap"}},
		{"human body", []string{"gen mesh mannequin"}},
		{"a base mesh to sculpt", []string{"gen mesh mannequin"}},
		{"drop shadow", []string{"texshadow"}},
		{"unwrap", []string{"uv"}},
	} {
		got := helpSearchMatches(t, c.task)
		if top := got[:min(3, len(got))]; !slices.ContainsFunc(top, func(n string) bool { return slices.Contains(c.want, n) }) {
			t.Errorf("kiln help -search %q: the top three are %v, want one of %v", c.task, top, c.want)
		}
	}
}

// TestHelpGroups holds kiln help -all to a group for every command: none is left under other, no mesh or tex tool is listed as a generator, and the commands whose summaries misled the word rules are where an agent looks for them. A name another command has since taken over is skipped.
func TestHelpGroups(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "help", "-all", "-json")
	var doc struct {
		Groups []struct {
			ID       string `json:"id"`
			Commands []struct {
				Name string `json:"name"`
			} `json:"commands"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); code != clicore.ExitOK || err != nil {
		t.Fatalf("kiln help -all -json: exit %d, %v, stderr %q", code, err, stderr)
	}
	group := map[string]string{}
	for _, g := range doc.Groups {
		for _, c := range g.Commands {
			group[c.Name] = g.ID
			if g.ID == "other" {
				t.Errorf("%s is in no group; place it in clicore's helpGroupPlaces", c.Name)
			}
			if g.ID == "generate" && (strings.HasPrefix(c.Name, "mesh") || strings.HasPrefix(c.Name, "tex")) {
				t.Errorf("%s works on an input and is listed under the generators", c.Name)
			}
		}
	}
	for name, want := range map[string]string{
		"texmip": "material", "texshadow": "material", "meshoutline": "mesh", "matchset": "game", "score": "reference", "rig2d": "game", "vehiclerig": "rig", "settle": "scene", "occluder": "scene",
		"pathexport": "scene", "interact": "game", "physprop": "game", "spawnwaves": "game", "maskextract": "mesh", "camtrack": "animate", "triplanar": "uv", "help": "automate", "skinbind": "rig",
	} {
		if got := group[name]; got != want && (got != "" || cliassetgraph.RemovedMessage(name) == "") {
			t.Errorf("%s is under %q, want %q", name, got, want)
		}
	}
}

// TestHelpSearchNeverListsMergedCommands searches for every merged command by its old name: the results hold only commands that exist.
func TestHelpSearchNeverListsMergedCommands(t *testing.T) {
	for _, m := range clicore.MergedCommands {
		for _, name := range helpSearchMatches(t, m.Name) {
			if name != "help" && !helpCommandExists(name) {
				t.Errorf("kiln help -search %s lists %s, which is no command", m.Name, name)
			}
		}
	}
}

// TestHelpSearchText checks the text form of kiln help -search: -s is short for it, words after it join the query, the same query always gives the same output, and no more than 20 commands are listed.
func TestHelpSearchText(t *testing.T) {
	code, long, stderr := clitest1.RunCapture(t, "help", "-search", "decimate a mesh")
	if code != clicore.ExitOK || !strings.HasPrefix(long, `Commands for "decimate a mesh", best first:`) {
		t.Fatalf("kiln help -search: exit %d, stderr %q, stdout:\n%s", code, stderr, long)
	}
	if _, short, _ := clitest1.RunCapture(t, "help", "-s", "decimate a mesh"); short != long {
		t.Errorf("kiln help -s differs from -search:\n%s", short)
	}
	if _, split, _ := clitest1.RunCapture(t, "help", "-s", "decimate", "a", "mesh"); split != long {
		t.Errorf("kiln help -s with the query in several arguments differs:\n%s", split)
	}
	if _, again, _ := clitest1.RunCapture(t, "help", "-search", "decimate a mesh"); again != long {
		t.Errorf("kiln help -search is not deterministic")
	}
	if n := len(regexp.MustCompile(`(?m)^  \S`).FindAllString(long, -1)); n == 0 || n > 20 {
		t.Errorf("kiln help -search lists %d commands:\n%s", n, long)
	}
	if code, _, stderr := clitest1.RunCapture(t, "help", "-search", "x", "-all"); code != clicore.ExitUsage {
		t.Errorf("kiln help -search -all: exit %d, stderr %q", code, stderr)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "help", "-search", "zzzzqqq"); code != clicore.ExitOK || !strings.HasPrefix(stdout, "No command matches") {
		t.Errorf("kiln help -search with no match: exit %d, stdout %q", code, stdout)
	}
}

// TestHelpOverview holds the overview to its budget and to clicore.HelpGroups: it lists every group's core commands, each core command exists, is in one group only and is not merged, and the overview points at -search and -all.
func TestHelpOverview(t *testing.T) {
	code, stdout, _ := clitest1.RunCapture(t, "help")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d", code)
	}
	t.Logf("kiln help overview: %d bytes, %d lines", len(stdout), strings.Count(stdout, "\n"))
	if len(stdout) > helpOverviewBudget {
		t.Errorf("the overview takes %d bytes, over its budget of %d", len(stdout), helpOverviewBudget)
	}
	seen := map[string]string{}
	for _, g := range clicore.HelpGroups {
		for _, name := range g.Core {
			if cliassetgraph.Lookup(name) == nil {
				t.Errorf("group %s lists %s as core, which is no command", g.ID, name)
			}
			if other, ok := seen[name]; ok {
				t.Errorf("%s is core in groups %s and %s", name, other, g.ID)
			}
			seen[name] = g.ID
			if !regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(name) + `\s`).MatchString(stdout) {
				t.Errorf("the overview does not list %s", name)
			}
		}
	}
	for _, want := range []string{"kiln help -search", "kiln help -all", "kiln help <command>", "kiln gen -search"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the overview does not mention %s", want)
		}
	}
}

// TestHelpJSON checks that every form of kiln help writes one JSON document with -json: the overview, the full listing, which holds every command once, and one command's usage.
func TestHelpJSON(t *testing.T) {
	type list struct {
		OK     bool `json:"ok"`
		All    bool `json:"all"`
		Total  int  `json:"total"`
		Groups []struct {
			ID       string `json:"id"`
			Count    int    `json:"count"`
			Commands []struct {
				Name string `json:"name"`
			} `json:"commands"`
		} `json:"groups"`
	}
	for _, all := range []bool{false, true} {
		args := []string{"help", "-json"}
		if all {
			args = append(args, "-all")
		}
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		var doc list
		if err := json.Unmarshal([]byte(stdout), &doc); code != clicore.ExitOK || err != nil || !doc.OK || doc.All != all {
			t.Fatalf("kiln %v: exit %d, %v, stderr %q\n%.400s", args, code, err, stderr, stdout)
		}
		if doc.Total != len(cliassetgraph.Commands)+1 {
			t.Errorf("kiln %v: total %d, want %d", args, doc.Total, len(cliassetgraph.Commands)+1)
		}
		listed := map[string]int{}
		counted := 0
		for _, g := range doc.Groups {
			counted += g.Count
			for _, c := range g.Commands {
				listed[c.Name]++
			}
		}
		if counted != doc.Total {
			t.Errorf("kiln %v: the group counts add up to %d, not %d", args, counted, doc.Total)
		}
		if all {
			for _, c := range cliassetgraph.Commands {
				if listed[c.Name] != 1 {
					t.Errorf("kiln help -all -json lists %s %d times", c.Name, listed[c.Name])
				}
			}
			if listed["help"] != 1 {
				t.Errorf("kiln help -all -json does not list help")
			}
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "help", "render", "-json")
	var usage struct {
		OK    bool   `json:"ok"`
		Name  string `json:"name"`
		Usage string `json:"usage"`
		Flags []struct {
			Name string `json:"name"`
		} `json:"flags"`
	}
	if err := json.Unmarshal([]byte(stdout), &usage); code != clicore.ExitOK || err != nil || !usage.OK || usage.Name != "render" || !strings.HasPrefix(usage.Usage, "kiln render ") || len(usage.Flags) == 0 {
		t.Errorf("kiln help render -json: exit %d, %v\n%.400s", code, err, stdout)
	}
	usage.Name, usage.Usage, usage.Flags = "", "", nil
	code, stdout, _ = clitest1.RunCapture(t, "help", "gen", "mesh", "barrel", "-json")
	if err := json.Unmarshal([]byte(stdout), &usage); code != clicore.ExitOK || err != nil || !usage.OK || usage.Name != "gen mesh barrel" || !strings.HasPrefix(usage.Usage, "kiln gen mesh barrel ") || len(usage.Flags) == 0 {
		t.Errorf("kiln help gen mesh barrel -json: exit %d, %v\n%.400s", code, err, stdout)
	}
	code, stdout, _ = clitest1.RunCapture(t, "help", "bogus", "-json")
	var failure struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failure); code != clicore.ExitUsage || err != nil || failure.OK || !strings.Contains(failure.Error, `"bogus"`) {
		t.Errorf("kiln help bogus -json: exit %d, %v\n%s", code, err, stdout)
	}
}
