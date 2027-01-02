package clitests8

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

const pipelineRockSculpt = `version: 1
resolution: 16
primitives:
  - {name: body, shape: ellipsoid, pos: [0, 0.1, 0], radii: [0.2, 0.1, 0.2]}
`

const pipelinePebbleSculpt = `version: 1
resolution: 12
primitives:
  - {name: body, shape: sphere, pos: [0, 0.05, 0], radius: 0.05}
`

const pipelineYardScene = `version: 4
name: yard
layers:
  - name: main
    objects:
      - id: rock
        model: out/rock_lods.glb
`

// pipelineYAML is sculpt -> weld -> lodgen -> export for a rock, with a pebble beside it that shares nothing.
const pipelineYAML = `steps:
  rock:
    command: sculpt
    args: [rock.sculpt.yaml, -o, out/rock.glb]
    inputs: [rock.sculpt.yaml]
    outputs: [out/rock.glb]
  weld:
    command: weld
    args: [out/rock.glb, --o, out/rock_weld.glb]
    inputs: [out/rock.glb]
    outputs: [out/rock_weld.glb]
  lods:
    command: lodgen
    args: [out/rock_weld.glb, -ratios, '1,0.5', -o, out/rock_lods.glb]
    inputs: [out/rock_weld.glb]
    outputs: [out/rock_lods.glb]
  export:
    command: export
    args: [yard.scene.yaml, -o, out/yard.obj]
    inputs: [yard.scene.yaml, out/rock_lods.glb]
    outputs: [out/yard.obj]
  pebble:
    command: sculpt
    args: [pebble.sculpt.yaml, -o, out/pebble.glb]
    inputs: ['*.pebble.yaml', pebble.sculpt.yaml]
    outputs: [out/pebble.glb]
`

// pipelineDir writes the rock pipeline and its sources to a new directory and makes it the working directory.
func pipelineDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	clitest1.WriteTestFile(t, filepath.Join(dir, "assets.pipeline.yaml"), pipelineYAML)
	clitest1.WriteTestFile(t, filepath.Join(dir, "rock.sculpt.yaml"), pipelineRockSculpt)
	clitest1.WriteTestFile(t, filepath.Join(dir, "pebble.sculpt.yaml"), pipelinePebbleSculpt)
	clitest1.WriteTestFile(t, filepath.Join(dir, "notes.pebble.yaml"), "tint: grey\n")
	clitest1.WriteTestFile(t, filepath.Join(dir, "yard.scene.yaml"), pipelineYardScene)
	t.Chdir(dir)
	return dir
}

// buildPipeline runs kiln pipeline build with args and returns its report, failing the test on an unexpected exit code.
func buildPipeline(t *testing.T, wantCode int, args ...string) clicore.PipelineResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append([]string{"pipeline", "build", "assets.pipeline.yaml", "-json"}, args...)...)
	var doc clicore.PipelineResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != wantCode {
		t.Fatalf("pipeline build %v: exit %d, want %d\n%s\n%s", args, code, wantCode, stdout, stderr)
	}
	return doc
}

// stepStatuses returns each step's status and reason as "status reason".
func stepStatuses(doc clicore.PipelineResult) map[string]string {
	m := map[string]string{}
	for _, s := range doc.Steps {
		m[s.Name] = s.Status + " " + s.Reason
	}
	return m
}

func wantStatuses(t *testing.T, label string, doc clicore.PipelineResult, want map[string]string) {
	t.Helper()
	got := stepStatuses(doc)
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s: step %s is %q, want %q", label, name, got[name], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s: steps %v, want %v", label, got, want)
	}
}

func readManifest(t *testing.T, dir string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, ".kiln-pipeline", "assets.pipeline.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPipelineIncremental(t *testing.T) {
	dir := pipelineDir(t)
	upToDate := map[string]string{"rock": "skipped up-to-date", "weld": "skipped up-to-date", "lods": "skipped up-to-date", "export": "skipped up-to-date", "pebble": "skipped up-to-date"}

	first := buildPipeline(t, clicore.ExitOK)
	wantStatuses(t, "first build", first, map[string]string{"rock": "ran new", "weld": "ran new", "lods": "ran new", "export": "ran new", "pebble": "ran new"})
	if first.Ran != 5 || first.Manifest == "" || first.Kiln == "" {
		t.Fatalf("first build: %+v", first)
	}
	for _, s := range first.Steps {
		if s.Process {
			t.Errorf("step %s ran as a process although the working directory is the pipeline's", s.Name)
		}
	}
	// Steps run in dependency order, ties in the file's order.
	if got := strings.Join([]string{first.Steps[0].Name, first.Steps[1].Name, first.Steps[2].Name, first.Steps[3].Name, first.Steps[4].Name}, ","); got != "rock,weld,lods,export,pebble" {
		t.Errorf("order %s", got)
	}
	manifest := readManifest(t, dir)

	second := buildPipeline(t, clicore.ExitOK)
	wantStatuses(t, "second build", second, upToDate)
	if second.Ran != 0 || !bytes.Equal(readManifest(t, dir), manifest) {
		t.Errorf("second build ran %d steps or changed the manifest", second.Ran)
	}

	// A comment changes the sculpt file but not the model it builds: the sculpt reruns, and nothing downstream does.
	clitest1.WriteTestFile(t, filepath.Join(dir, "rock.sculpt.yaml"), pipelineRockSculpt+"# same rock\n")
	same := buildPipeline(t, clicore.ExitOK)
	wantStatuses(t, "comment", same, map[string]string{"rock": "ran input-changed", "weld": "skipped up-to-date", "lods": "skipped up-to-date", "export": "skipped up-to-date", "pebble": "skipped up-to-date"})

	// A real change reruns the rock's chain and leaves the pebble alone; a dry run says so first, running nothing.
	clitest1.WriteTestFile(t, filepath.Join(dir, "rock.sculpt.yaml"), strings.Replace(pipelineRockSculpt, "0.2, 0.1, 0.2", "0.3, 0.1, 0.2", 1))
	before := readManifest(t, dir)
	dry := buildPipeline(t, clicore.ExitOK, "-dry-run")
	wantStatuses(t, "dry run", dry, map[string]string{"rock": "would-run input-changed", "weld": "would-run upstream-reruns", "lods": "would-run upstream-reruns", "export": "would-run upstream-reruns", "pebble": "skipped up-to-date"})
	if dry.Steps[0].Detail != "rock.sculpt.yaml" || dry.Steps[1].Detail != "rock" {
		t.Errorf("dry run details: %+v", dry.Steps)
	}
	if !bytes.Equal(readManifest(t, dir), before) {
		t.Error("the dry run wrote the manifest")
	}
	changed := buildPipeline(t, clicore.ExitOK)
	wantStatuses(t, "changed rock", changed, map[string]string{"rock": "ran input-changed", "weld": "ran input-changed", "lods": "ran input-changed", "export": "ran input-changed", "pebble": "skipped up-to-date"})

	// A deleted output reruns its step only, which writes the same bytes again.
	if err := os.Remove(filepath.Join(dir, "out", "rock_lods.glb")); err != nil {
		t.Fatal(err)
	}
	deleted := buildPipeline(t, clicore.ExitOK)
	wantStatuses(t, "deleted output", deleted, map[string]string{"rock": "skipped up-to-date", "weld": "skipped up-to-date", "lods": "ran output-missing", "export": "skipped up-to-date", "pebble": "skipped up-to-date"})

	// A file a glob input matches is an input like any other.
	clitest1.WriteTestFile(t, filepath.Join(dir, "notes.pebble.yaml"), "tint: brown\n")
	glob := buildPipeline(t, clicore.ExitOK, "-only", "pebble")
	wantStatuses(t, "glob input", glob, map[string]string{"pebble": "ran input-changed"})

	// -force reruns everything, side by side with -j, and writes the same manifest bytes.
	settled := readManifest(t, dir)
	forced := buildPipeline(t, clicore.ExitOK, "-force", "-j", "3")
	wantStatuses(t, "forced", forced, map[string]string{"rock": "ran forced", "weld": "ran forced", "lods": "ran forced", "export": "ran forced", "pebble": "ran forced"})
	if !bytes.Equal(readManifest(t, dir), settled) {
		t.Errorf("a forced rebuild changed the manifest:\n%s\nwant\n%s", readManifest(t, dir), settled)
	}

	// -only runs the named steps and what they depend on.
	only := buildPipeline(t, clicore.ExitOK, "-only", "weld", "-force")
	wantStatuses(t, "only", only, map[string]string{"rock": "ran forced", "weld": "ran forced"})

	// Another kiln build reruns every step.
	defer func(prev func() string) { clicore.PipelineBuildID = prev }(clicore.PipelineBuildID)
	clicore.PipelineBuildID = func() string { return "another kiln" }
	rebuilt := buildPipeline(t, clicore.ExitOK)
	wantStatuses(t, "another kiln", rebuilt, map[string]string{"rock": "ran kiln-changed", "weld": "ran kiln-changed", "lods": "ran kiln-changed", "export": "ran kiln-changed", "pebble": "ran kiln-changed"})

	// Changed args rerun their step.
	clitest1.WriteTestFile(t, filepath.Join(dir, "assets.pipeline.yaml"), strings.Replace(pipelineYAML, "'1,0.5'", "'1,0.4'", 1))
	args := buildPipeline(t, clicore.ExitOK)
	if got := stepStatuses(args)["lods"]; got != "ran args-changed" {
		t.Errorf("changed args: lods is %q", got)
	}
}

func TestPipelineFailure(t *testing.T) {
	dir := pipelineDir(t)
	buildPipeline(t, clicore.ExitOK, "-only", "lods")
	ok := readManifest(t, dir)

	// A sculpt file that no longer parses fails its step: the build stops, keeps what finished and forgets the failed step.
	clitest1.WriteTestFile(t, filepath.Join(dir, "rock.sculpt.yaml"), "version: 1\nprimitives: 3\n")
	doc := buildPipeline(t, clicore.ExitFailed)
	wantStatuses(t, "failed", doc, map[string]string{"rock": "failed input-changed", "weld": "not-run stopped", "lods": "not-run stopped", "export": "not-run stopped", "pebble": "not-run stopped"})
	if doc.OK || doc.Failed != 1 || doc.Steps[0].Error == "" || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Line != 2 {
		t.Fatalf("failed build: %+v", doc)
	}
	raw := string(readManifest(t, dir))
	if strings.Contains(raw, `"rock"`) || !strings.Contains(raw, `"weld"`) || raw == string(ok) {
		t.Errorf("the manifest after a failed step:\n%s", raw)
	}

	// Fixed, the rock reruns as new, and the steps after it read the same model as before.
	clitest1.WriteTestFile(t, filepath.Join(dir, "rock.sculpt.yaml"), pipelineRockSculpt)
	fixed := buildPipeline(t, clicore.ExitOK)
	wantStatuses(t, "fixed", fixed, map[string]string{"rock": "ran new", "weld": "skipped up-to-date", "lods": "skipped up-to-date", "export": "ran new", "pebble": "ran new"})
}

// TestPipelineWarnings builds a CAD part whose cut misses it: the step succeeds, and what kiln cad warns of is in the report, also when a later build skips the step, and in the text report under the step's line.
func TestPipelineWarnings(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	clitest1.WriteTestFile(t, "miss.cad.yaml", "version: 1\nparts:\n  - name: plate\n    primitive: box\n    size: [1, 0.1, 1]\n    ops:\n      - {op: subtract, part: {primitive: cylinder, radius: 0.1, height: 1, pos: [5, 0, 0]}}\n")
	clitest1.WriteTestFile(t, "assets.pipeline.yaml", "steps:\n  plate:\n    command: cad\n    args: [miss.cad.yaml, -o, plate.glb]\n    inputs: [miss.cad.yaml]\n    outputs: [plate.glb]\n")
	for i, status := range []string{"ran new", "skipped up-to-date"} {
		doc := buildPipeline(t, clicore.ExitOK)
		wantStatuses(t, "build", doc, map[string]string{"plate": status})
		if w := doc.Steps[0].Warnings; len(w) == 0 || !strings.Contains(strings.Join(w, "\n"), "cad-no-effect") {
			t.Errorf("build %d reports the warnings %q, want the cut that misses", i, w)
		}
	}
	code, stdout, stderr := clitest1.RunApp(t, nil, "pipeline", "build", "assets.pipeline.yaml", "-force")
	lines := strings.Split(stdout, "\n")
	if code != clicore.ExitOK || len(lines) < 3 || !strings.HasPrefix(lines[0], "ran") || !strings.HasPrefix(lines[1], "    ") || !strings.Contains(lines[1], "cad-no-effect") {
		t.Errorf("exit %d\n%s\n%s", code, stdout, stderr)
	}

	// Commands whose findings are their output list warnings on stdout, in text or in the -json document.
	for _, asJSON := range []string{"", ", -json"} {
		clitest1.WriteTestFile(t, "assets.pipeline.yaml", "steps:\n  nav:\n    command: navmesh\n    args: [plate.glb, -agent-height, 0, -engine, nsgo, -o, nav.json"+asJSON+"]\n    inputs: [plate.glb]\n    outputs: [nav.json]\n")
		doc := buildPipeline(t, clicore.ExitOK)
		if w := doc.Steps[0].Warnings; len(w) != 1 || !strings.Contains(w[0], "warning navmesh-nsgo: ") {
			t.Errorf("kiln navmesh%s warns of an agent height of 0, the build reports %q", asJSON, w)
		}
	}
	const progress = "kiln: the CPU path-traces this picture in about 4 min\nkiln: path-traced 31% of the picture on the CPU, about 2 min left\nkiln frames: a.png (1/8) 12 ms\nkiln fit: sweep 2  evals 3/9\nkiln tripo: task 1a running 40%\nkiln gen: hero.png: text-to image with gpt-image-2 ...\nkiln gen: hero.png: reused the cached result of the same request\nkiln gen: hero.glb: job 7 running\nnote: Godot has no hover pictures\n"
	if got := clicore.StepWarnings("out.glb (warning light, 12 triangles)\n", progress+"kiln tilemap: 3 wall cell(s) fit no tile\n"); len(got) != 1 || !strings.Contains(got[0], "tilemap") {
		t.Errorf("warnings without progress lines and notes: %q", got)
	}
}

// TestPipelineProcess runs a build from another directory, where each step runs as a kiln process started in the pipeline's directory.
func TestPipelineProcess(t *testing.T) {
	dir := pipelineDir(t)
	t.Setenv(clitest2.RunAsKiln, "1")
	t.Chdir(t.TempDir())
	code, stdout, stderr := clitest1.RunApp(t, nil, "pipeline", "build", filepath.Join(dir, "assets.pipeline.yaml"), "-only", "pebble", "-json")
	var doc clicore.PipelineResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || len(doc.Steps) != 1 || !doc.Steps[0].Process || doc.Steps[0].Status != clicore.StepRan {
		t.Fatalf("exit %d: %+v\n%s", code, doc, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "pebble.glb")); err != nil {
		t.Fatal(err)
	}
}

func TestPipelineGraph(t *testing.T) {
	pipelineDir(t)
	code, stdout, stderr := clitest1.RunApp(t, nil, "pipeline", "graph", "assets.pipeline.yaml")
	want := "rock (sculpt)\nweld (weld) <- rock\nlods (lodgen) <- weld\nexport (export) <- lods\npebble (sculpt)\n"
	if code != clicore.ExitOK || stdout != want {
		t.Fatalf("exit %d:\n%s\nwant\n%s\n%s", code, stdout, want, stderr)
	}
	code, stdout, _ = clitest1.RunApp(t, nil, "pipeline", "graph", "assets.pipeline.yaml", "-json")
	var doc clicore.PipelineGraphResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || len(doc.Steps) != 5 || doc.Steps[1].Args[1] != "-o" || strings.Join(doc.Steps[4].Inputs, ",") != "notes.pebble.yaml,pebble.sculpt.yaml" {
		t.Fatalf("graph -json: %+v", doc)
	}
	if code, _, _ := clitest1.RunApp(t, nil, "pipeline", "graph", "assets.pipeline.yaml", "-force"); code != clicore.ExitUsage {
		t.Errorf("graph -force: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunApp(t, nil, "pipeline", "build", "assets.pipeline.yaml", "-only", "nope"); code != clicore.ExitUsage {
		t.Errorf("-only with an unknown step: exit %d, want %d", code, clicore.ExitUsage)
	}
}

func TestPipelineInvalid(t *testing.T) {
	cases := []struct {
		name, yaml string
		line       int
		want       string
	}{
		{"unknown command", "steps:\n  a:\n    command: sculp\n    outputs: [a.glb]\n", 3, `unknown command "sculp"`},
		{"merged command", "steps:\n  a:\n    command: meshtangents\n    outputs: [a.glb]\n", 3, "kiln meshtangents was merged into kiln meshtangent: "},
		{"moved generator", "steps:\n  a:\n    command: meshcrate\n    outputs: [a.glb]\n", 3, "kiln meshcrate moved to kiln gen mesh crate"},
		{"unknown generator", "steps:\n  a:\n    command: gen mesh nosuchkind\n    outputs: [a.glb]\n", 3, `kiln gen has no mesh generator "nosuchkind"`},
		{"server", "steps:\n  a:\n    command: mcp\n    outputs: [a.glb]\n", 3, "mcp cannot be a step"},
		{"cycle", "steps:\n  a:\n    command: sculpt\n    inputs: [b.glb]\n    outputs: [a.glb]\n  b:\n    command: sculpt\n    inputs: [a.glb]\n    outputs: [b.glb]\n", 2, "cycle: a -> b -> a"},
		{"declared cycle", "steps:\n  a:\n    command: sculpt\n    deps: [b]\n    outputs: [a.glb]\n  b:\n    command: sculpt\n    deps: [a]\n    outputs: [b.glb]\n", 2, "cycle: a -> b -> a"},
		{"duplicate output", "steps:\n  a:\n    command: sculpt\n    outputs: [out/a.glb]\n  b:\n    command: sculpt\n    outputs: [out/../out/a.glb]\n", 7, "which step a (line 4) also writes"},
		{"nested output", "steps:\n  a:\n    command: lodgen\n    outputs: [out]\n  b:\n    command: sculpt\n    outputs: [out/b.glb]\n", 7, "which step a (line 4) also writes"},
		{"outside", "steps:\n  a:\n    command: sculpt\n    outputs:\n      - ../a.glb\n", 5, "outside the pipeline's directory"},
		{"state dir", "steps:\n  a:\n    command: sculpt\n    outputs: [.kiln-pipeline/x.json]\n", 4, "where the pipeline keeps its manifests"},
		{"own output", "steps:\n  a:\n    command: sculpt\n    inputs: [a.glb]\n    outputs: [a.glb]\n", 4, "which it writes itself"},
		{"missing input", "steps:\n  a:\n    command: sculpt\n    inputs: [nope.yaml]\n    outputs: [a.glb]\n", 4, "does not exist and no step writes it"},
		{"empty glob", "steps:\n  a:\n    command: sculpt\n    inputs: ['*.nope']\n    outputs: [a.glb]\n", 4, "matches nothing"},
		{"unknown key", "steps:\n  a:\n    command: sculpt\n    output: [a.glb]\n", 4, "unknown key output"},
		{"unknown dep", "steps:\n  a:\n    command: sculpt\n    deps: [z]\n    outputs: [a.glb]\n", 4, "deps names z"},
		{"bad name", "steps:\n  'a,b':\n    command: sculpt\n    outputs: [a.glb]\n", 2, "may hold only"},
		{"syntax", "steps:\n  a: [\n", 2, "yaml:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			file := clitest1.WriteTestFile(t, filepath.Join(dir, "p.pipeline.yaml"), c.yaml)
			code, stdout, stderr := clitest1.RunApp(t, nil, "pipeline", "graph", file, "-json")
			var doc clicore.PipelineGraphResult
			clitest1.DecodeOne(t, stdout, &doc)
			if code != clicore.ExitFailed || len(doc.Diagnostics) == 0 {
				t.Fatalf("exit %d, %+v\n%s", code, doc, stderr)
			}
			found := false
			for _, d := range doc.Diagnostics {
				found = found || d.Line == c.line && strings.Contains(d.Message, c.want) && d.Code == clicore.PipelineCode
			}
			if !found {
				t.Errorf("got %+v, want line %d with %q", doc.Diagnostics, c.line, c.want)
			}
			if code, _, _ := clitest1.RunApp(t, nil, "pipeline", "build", file); code != clicore.ExitFailed {
				t.Errorf("build: exit %d, want %d", code, clicore.ExitFailed)
			}
		})
	}
}
