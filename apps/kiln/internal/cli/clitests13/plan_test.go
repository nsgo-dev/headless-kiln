package clitests13

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/project"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// planCheckYAML has one item for each finding kiln plan -check reports, and items that are fine.
const planCheckYAML = `version: 1
batches:
  - id: audio
    approval: approved-by-ana
    assets:
      - {id: coin, kind: sound, target: sfx/pickup.wav, priority: high, status: picked, generator: kiln sfx pickup -o sfx}
      - {id: jump, kind: sound, target: sfx/jump.wav, priority: normal, placeholder: sfx/jump-placeholder.wav, generator: kiln sfx jump -o elsewhere}
      - {id: theme, kind: music, target: music/theme.ogg, priority: low, generator: 'plugin suno --prompt "calm theme"'}
  - id: art
    approval: approved-by-ana
    assets:
      - {id: hero, kind: model, target: art/hero.png, priority: high}
      - {id: wood, kind: texture, target: tex/wood.png, priority: normal, status: imported, generator: "kiln gen tex wood -finish 'oak' -width 16 -height 16"}
      - {id: wood2, kind: texture, target: tex/wood.png, priority: low, generator: kiln nosuchcommand}
      - {id: bark, kind: texture, target: tex/bark.png, priority: low, generator: kiln gen tex wood -bogus 1}
      - {id: stone, kind: texture, target: tex/stone.png, priority: low, generator: kiln gen tex wood -o tex/other.png}
      - {id: hud, kind: texture, target: ui/skin/button.png, priority: low, generator: kiln uikit -out-dir ui}
      - {id: menu, kind: texture, target: ui/menu.png, priority: low, generator: kiln uikit -o elsewhere}
`

// planDiag is one finding as the tests match it.
type planDiag struct{ code, field string }

func planDiags(ds []diag.Diagnostic) []planDiag {
	var out []planDiag
	for _, d := range ds {
		out = append(out, planDiag{d.Code, d.Field})
	}
	return out
}

func runPlan(t *testing.T, wantCode int, args ...string) cliassetgraph.PlanResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append([]string{"plan", "-json"}, args...)...)
	var doc cliassetgraph.PlanResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != wantCode {
		t.Fatalf("plan %v: exit %d, want %d\n%s\n%s", args, code, wantCode, stdout, stderr)
	}
	return doc
}

func TestPlanCheck(t *testing.T) {
	dir := t.TempDir()
	clitest1.WriteTestFile(t, filepath.Join(dir, project.AssetsPlanFileName), planCheckYAML)
	// JPEG bytes under a .png name.
	planWrite(t, filepath.Join(dir, "tex", "wood.png"), "\xff\xd8\xff\xe0 not a png")
	clitest1.WriteTestFile(t, filepath.Join(dir, "yard.scene.yaml"), "version: 4\nname: yard\nlayers:\n  - name: main\n    objects: []\n")

	doc := runPlan(t, clicore.ExitFailed, "-check", dir)
	if doc.Mode != "check" || len(doc.Items) != 10 {
		t.Fatalf("mode %q, %d items, want check and 10", doc.Mode, len(doc.Items))
	}
	want := []planDiag{
		{diag.CodePlanTargetMissing, "batches[0].assets[0].target"},
		{diag.CodePlanPlaceholderMissing, "batches[0].assets[1].placeholder"},
		{diag.CodePlanGeneratorOutput, "batches[0].assets[1].generator"},
		{diag.CodePlanKindMismatch, "batches[1].assets[0].target"},
		{diag.CodePlanKindMismatch, "batches[1].assets[1].target"},
		{diag.CodePlanTargetUnused, "batches[1].assets[1].target"},
		{diag.CodePlanDuplicateTarget, "batches[1].assets[2].target"},
		{diag.CodePlanKindMismatch, "batches[1].assets[2].target"},
		{diag.CodePlanGeneratorUnknown, "batches[1].assets[2].generator"},
		{diag.CodePlanGeneratorUnknown, "batches[1].assets[3].generator"},
		{diag.CodePlanGeneratorOutput, "batches[1].assets[4].generator"},
		{diag.CodePlanGeneratorOutput, "batches[1].assets[6].generator"},
	}
	got := planDiags(doc.Diagnostics)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("missing %v", w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("diagnostics %v, want %v", got, want)
	}
	for _, d := range doc.Diagnostics {
		if d.Line == 0 || d.File != filepath.Join(dir, project.AssetsPlanFileName) {
			t.Errorf("%s at %s:%d, want a line of the plan", d.Code, d.File, d.Line)
		}
	}

	// -batch checks one batch, still finding duplicates across the plan.
	doc = runPlan(t, clicore.ExitFailed, "-check", "-batch", "audio", dir)
	if len(doc.Items) != 3 || len(doc.Diagnostics) != 3 {
		t.Errorf("-batch audio: %d items, diagnostics %v, want 3 and 3", len(doc.Items), planDiags(doc.Diagnostics))
	}
	if code, _, _ := clitest1.RunApp(t, nil, "plan", "-check", "-batch", "nosuch", dir); code != clicore.ExitUsage {
		t.Errorf("-batch nosuch: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunApp(t, nil, "plan", dir); code != clicore.ExitUsage {
		t.Errorf("neither -check nor -fulfil: exit %d, want %d", code, clicore.ExitUsage)
	}

	// A plan NSGo Game refuses is a schema error with its line.
	clitest1.WriteTestFile(t, filepath.Join(dir, project.AssetsPlanFileName), "version: 1\nbatches:\n  - id: a\n    approval: x\n    assets:\n      - {id: a, kind: video, target: a.mp4, priority: high}\n")
	doc = runPlan(t, clicore.ExitFailed, "-check", dir)
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeSchema || doc.Diagnostics[0].Line == 0 {
		t.Errorf("unsupported kind: %+v", doc.Diagnostics)
	}
}

// TestPlanTextureFolders checks the generator lines of texture kinds whose -o is a folder, or a folder or the albedo's .png: the folder that holds the target passes, another is a plan-generator-output error, and only a kind that can write a .png gets -o added.
func TestPlanTextureFolders(t *testing.T) {
	for _, tc := range []struct {
		target, line string
		ok           bool
		last         string // the last argument of the line kiln plan -fulfil would run
	}{
		{"sky/skybox.png", "kiln gen tex sky -layout both -o sky", true, "sky"},
		{"sky/skybox.png", "kiln gen tex sky -layout both -o elsewhere", false, ""},
		{"fx/caustic/frame_000.png", "kiln gen tex causticloop", false, ""},
		{"tex/granite/albedo.png", "kiln gen tex granite -o tex/granite", true, "tex/granite"},
		{"tex/granite/albedo.png", "kiln gen tex granite -o tex", false, ""},
		{"tex/granite.png", "kiln gen tex granite -o tex/granite.png", true, "tex/granite.png"},
		{"tex/granite.png", "kiln gen tex granite -o tex/other.png", false, ""},
		{"tex/granite.png", "kiln gen tex granite", true, "tex/granite.png"},
		{"tex/planks/albedo.png", "kiln gen tex wood -pattern timber -o tex/planks", true, "tex/planks"},
		{"toon/matcap.png", "kiln gen tex shader -type pack -o toon", true, "toon"},
		{"toon/godot/x.png", "kiln gen tex shader -type pack -engine godot -o toon", true, "toon"},
	} {
		dir := t.TempDir()
		clitest1.WriteTestFile(t, filepath.Join(dir, project.AssetsPlanFileName), "version: 1\nbatches:\n  - id: art\n    approval: approved-by-ana\n    assets:\n      - {id: a, kind: texture, target: "+tc.target+", priority: low, generator: "+tc.line+"}\n")
		if !tc.ok {
			doc := runPlan(t, clicore.ExitFailed, "-check", dir)
			if got := planDiags(doc.Diagnostics); !slices.Equal(got, []planDiag{{diag.CodePlanGeneratorOutput, "batches[0].assets[0].generator"}}) {
				t.Errorf("%s for %s: diagnostics %v, want one %s", tc.line, tc.target, got, diag.CodePlanGeneratorOutput)
			}
			continue
		}
		doc := runPlan(t, clicore.ExitOK, "-fulfil", "-dry-run", dir)
		if it := doc.Items[0]; it.Action != "would-run" || it.Args[len(it.Args)-1] != tc.last {
			t.Errorf("%s for %s: %+v, want it to end with %s", tc.line, tc.target, it, tc.last)
		}
	}
}

// planFulfilYAML has kiln generators that run, one that fails, items kiln plan -fulfil leaves alone and a person's comment.
const planFulfilYAML = `version: 1
batches:
  - id: audio
    approval: approved-by-ana
    # The coin sound ships first.
    assets:
      - {id: coin, kind: sound, target: sfx/pickup.wav, priority: high, generator: kiln sfx pickup -o sfx}
      - {id: theme, kind: music, target: music/theme.ogg, priority: low, generator: plugin suno --prompt theme}
  - id: art
    approval: approved-by-ana
    assets:
      - {id: wood, kind: texture, target: tex/wood.png, priority: normal, placeholder: tex/wood-placeholder.png, status: placeholder, generator: kiln gen tex wood -width 16 -height 16}
      - {id: broken, kind: texture, target: tex/broken.png, priority: low, maxRetries: 1, generator: kiln gen tex wood -width 16 -height 16 -pattern nosuch}
      - {id: hero, kind: model, target: art/hero.glb, priority: high, generator: kiln tripo hero.png}
      - {id: done, kind: texture, target: tex/done.png, priority: low, status: picked, generator: kiln gen tex wood -width 16 -height 16}
  - id: later
    approval: asked-ana
    approvalState: pending
    assets:
      - {id: bark, kind: texture, target: tex/bark.png, priority: low, generator: kiln gen tex wood -width 16 -height 16}
`

func planActions(doc cliassetgraph.PlanResult) map[string]string {
	m := map[string]string{}
	for _, it := range doc.Items {
		m[it.ID] = it.Action + " " + it.Status
	}
	return m
}

func readPlan(t *testing.T, file string) (*project.AssetsPlan, []byte) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := project.ParseAssetsPlan(data)
	if err != nil {
		t.Fatal(err)
	}
	return plan, data
}

func TestPlanFulfil(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, project.AssetsPlanFileName)
	clitest1.WriteTestFile(t, file, planFulfilYAML)
	planWrite(t, filepath.Join(dir, "tex", "wood-placeholder.png"), "\x89PNG\r\n\x1a\n")
	planWrite(t, filepath.Join(dir, "tex", "done.png"), "\x89PNG\r\n\x1a\n")
	t.Chdir(dir)

	doc := runPlan(t, clicore.ExitOK, "-fulfil", "-dry-run")
	if got, want := planActions(doc), map[string]string{
		"coin": "would-run planned", "theme": "skipped planned", "wood": "would-run placeholder",
		"broken": "would-run planned", "hero": "skipped planned", "done": "skipped picked", "bark": "skipped planned",
	}; !maps.Equal(got, want) {
		t.Errorf("-dry-run: %v, want %v", got, want)
	}
	if doc.Written || doc.Items[2].Args[len(doc.Items[2].Args)-1] != "tex/wood.png" {
		t.Errorf("-dry-run wrote the plan or added no -o: %+v", doc.Items[2])
	}
	if _, data := readPlan(t, file); string(data) != planFulfilYAML {
		t.Error("-dry-run changed the plan")
	}

	doc = runPlan(t, clicore.ExitOK, "-fulfil", "-batch", "audio")
	if got, want := planActions(doc), map[string]string{"coin": "ran picked", "theme": "skipped planned"}; !maps.Equal(got, want) {
		t.Errorf("-batch audio: %v, want %v", got, want)
	}
	plan, data := readPlan(t, file)
	if !doc.Written || plan.Batches[0].Assets[0].Status != "picked" || plan.Batches[1].Assets[0].Status != "placeholder" {
		t.Errorf("-batch audio wrote %s", data)
	}
	// NSGo Game's UpdateAssetsPlanItem keeps a person's comments and the file's layout, which EncodeAssetsPlan's canonical form drops.
	if !bytes.Contains(data, []byte("# The coin sound ships first.")) || !bytes.Contains(data, []byte("{id: theme, kind: music")) {
		t.Errorf("the written plan lost its comment or layout:\n%s", data)
	}

	doc = runPlan(t, clicore.ExitFailed, "-fulfil")
	if got, want := planActions(doc), map[string]string{
		"coin": "skipped picked", "theme": "skipped planned", "wood": "ran picked",
		"broken": "failed planned", "hero": "skipped planned", "done": "skipped picked", "bark": "skipped planned",
	}; !maps.Equal(got, want) {
		t.Errorf("-fulfil: %v, want %v", got, want)
	}
	if doc.Items[3].Attempts != 2 || !strings.Contains(doc.Items[4].Reason, "paid") {
		t.Errorf("broken ran %d times, want 2; hero skipped because %q", doc.Items[3].Attempts, doc.Items[4].Reason)
	}
	if got := planDiags(doc.Diagnostics); !slices.Equal(got, []planDiag{{diag.CodePlanFulfilFailed, "batches[1].assets[1].generator"}}) {
		t.Errorf("-fulfil diagnostics %v", got)
	}
	plan, _ = readPlan(t, file)
	broken := plan.Batches[1].Assets[1]
	if plan.Batches[1].Assets[0].Status != "picked" || broken.Status != "" || broken.Attempts != 2 || !strings.Contains(broken.FallbackReason, "2 attempts") {
		t.Errorf("after -fulfil: wood %q, broken %+v", plan.Batches[1].Assets[0].Status, broken)
	}
	if info, err := os.Stat(filepath.Join(dir, "tex", "wood.png")); err != nil || info.Size() < 100 {
		t.Errorf("tex/wood.png: %v", err)
	}

	// An item that used its attempts has given up, in later runs too, until its attempts are lowered; a pending batch waits for its approval.
	doc = runPlan(t, clicore.ExitOK, "-fulfil")
	if it := doc.Items[6]; it.ID != "bark" || !strings.Contains(it.Reason, "approvalState is pending") {
		t.Errorf("rerun: bark %+v", it)
	}
	if it := doc.Items[3]; it.Action != "skipped" || !strings.Contains(it.Reason, "gave up after 2 attempts") || doc.Written {
		t.Errorf("rerun: broken %+v, written %v", it, doc.Written)
	}
	runPlan(t, clicore.ExitOK, "-check")
}

// TestPlanFulfilElsewhere runs the generators as kiln processes started in the project, since their paths are relative to it.
func TestPlanFulfilElsewhere(t *testing.T) {
	dir := t.TempDir()
	clitest1.WriteTestFile(t, filepath.Join(dir, project.AssetsPlanFileName), "version: 1\nbatches:\n  - id: audio\n    approval: approved-by-ana\n    assets:\n      - {id: coin, kind: sound, target: sfx/pickup.wav, priority: high, generator: kiln sfx pickup -o sfx}\n")
	t.Setenv(clitest2.RunAsKiln, "1")
	t.Chdir(t.TempDir())
	doc := runPlan(t, clicore.ExitOK, "-fulfil", dir)
	if got := planActions(doc); got["coin"] != "ran picked" {
		t.Errorf("coin: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "sfx", "pickup.wav")); err != nil {
		t.Error(err)
	}
}

// planWrite writes body to file, making its folder first.
func planWrite(t *testing.T, file, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, file, body)
}
