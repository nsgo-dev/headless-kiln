package clitests5

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
)

const testCharacter = `version: 1
name: Tide Healer
description: a young healer of the tides
style: anime game character, cel shaded
height: 1.5
palette: ["#2b6f9e", "#f4efe6"]
outfit: [white robe]
views: [front, back, right]
game: {project: false, rig: false, export: [], look: pbr}
`

func TestGenImageDryRunSendsNothing(t *testing.T) {
	r := clitest4.NewGenRig(t)
	// The key is set, but a dry run neither reads it nor shows any part of it.
	var doc clicore.GenResult
	if code := r.RunJSON(&doc, "gen", "image", "a", "red", "fox", "-dry-run", "-size", "1024x1024"); code != clicore.ExitOK || !doc.OK || !doc.DryRun {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.Count("") != 0 {
		t.Errorf("-dry-run sent %d requests", r.Count(""))
	}
	p := doc.Requests[0]
	body, _ := p.Body.(map[string]any)
	if p.URL != r.Srv.URL+"/v1/images/generations" || p.Authorization != gen.KeyNotRead || body["prompt"] != "a red fox" || body["model"] != "gpt-image-2" || body["size"] != "1024x1024" {
		t.Errorf("preview = %+v", p)
	}
	if strings.Contains(r.Out.String(), clitest1.GenKey[len(clitest1.GenKey)-4:]) {
		t.Error("the dry run shows the key's tail")
	}
}

func TestGenImageAndCache(t *testing.T) {
	r := clitest4.NewGenRig(t)
	t.Chdir(t.TempDir())
	ref := "ref.png"
	if err := os.WriteFile(ref, clitest1.GenPNG(t, color.RGBA{1, 2, 3, 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	var doc clicore.GenResult
	if code := r.RunJSON(&doc, "gen", "image", "a fox", "-ref", ref, "-o", "fox.png"); code != clicore.ExitOK || len(doc.Outputs) != 1 || doc.Outputs[0].State != gen.StateGenerated {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.Count("/v1/images/edits") != 1 {
		t.Errorf("-ref did not edit: %v", r.Paths)
	}
	for _, f := range []string{"fox.png", "fox.png.gen.yaml", "fox.png.import.yaml", "fox.png.gen.yaml.import.yaml"} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
	var again clicore.GenResult
	if r.RunJSON(&again, "gen", "image", "a fox", "-ref", ref, "-o", "fox.png"); again.Outputs[0].State != gen.StateReused || r.Count("") != 1 {
		t.Errorf("rerun: %+v after %d requests", again.Outputs, r.Count(""))
	}
	r.NoKey(".")
}

func TestGenNeedsKey(t *testing.T) {
	r := clitest4.NewGenRig(t)
	delete(r.Env, "KILN_OPENAI_API_KEY")
	t.Chdir(t.TempDir())
	var doc clicore.GenResult
	if code := r.RunJSON(&doc, "gen", "image", "x"); code != clicore.ExitFailed || doc.NeedsKey == nil || doc.NeedsKey.Command != "kiln gen keys set openai" || r.Count("") != 0 {
		t.Errorf("exit %d: %+v", code, doc)
	}
	r.Env["KILN_OPENAI_API_KEY"] = "sk-wrong-key-000000"
	if code := r.RunJSON(&doc, "gen", "image", "x"); code != clicore.ExitFailed || !strings.Contains(doc.Error, "the key was refused (HTTP 401)") {
		t.Errorf("exit %d: %+v", code, doc)
	}
}

func TestGenTurnaroundAndModel(t *testing.T) {
	r := clitest4.NewGenRig(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("healer.character.yaml", []byte(testCharacter), 0o644); err != nil {
		t.Fatal(err)
	}
	var doc clicore.GenResult
	if code := r.RunJSON(&doc, "gen", "turnaround", "healer.character.yaml"); code != clicore.ExitOK || len(doc.Views) != 3 {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.Count("/v1/images/generations") != 1 || r.Count("/v1/images/edits") != 2 {
		t.Errorf("requests %v", r.Paths)
	}
	dir := filepath.Join("out", "tide-healer-views")
	for _, v := range []string{"front", "back", "right"} {
		if _, err := os.Stat(gen.ViewPath(dir, v)); err != nil {
			t.Error(err)
		}
	}
	// Without an uploader only the front goes, with a warning naming the others.
	var m clicore.GenResult
	if code := r.RunJSON(&m, "gen", "model", dir, "-o", "healer.glb"); code != clicore.ExitOK || len(m.Outputs) != 1 || m.Outputs[0].JobID != "job-7" {
		t.Fatalf("exit %d: %+v", code, m)
	}
	if len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], "back, right") || len(r.Uploads) != 0 {
		t.Errorf("warnings %q, uploads %q", m.Warnings, r.Uploads)
	}
	// With an uploader the other views are published and sent; a different request, so a new job.
	r.Env[gen.UploadEnv] = "up {file}"
	r.States = []string{"completed"}
	r.Polls = 0
	var m2 clicore.GenResult
	if code := r.RunJSON(&m2, "gen", "model", dir, "-o", "healer2.glb"); code != clicore.ExitOK || len(r.Uploads) != 2 || r.Count(gen.HunyuanSubmitPath) != 2 {
		t.Fatalf("exit %d: %+v uploads %q", code, m2, r.Uploads)
	}
	// A dry run of the same request shows it without uploading or sending.
	before := r.Count("")
	var dry clicore.GenResult
	if code := r.RunJSON(&dry, "gen", "model", dir, "-dry-run", "-faces", "100000"); code != clicore.ExitOK || r.Count("") != before || len(r.Uploads) != 2 {
		t.Fatalf("exit %d: %+v", code, dry)
	}
	raw, _ := json.Marshal(dry.Requests)
	if !bytes.Contains(raw, []byte(`"face_count":100000`)) || !bytes.Contains(raw, []byte(`"view_type":"back"`)) {
		t.Errorf("dry run = %s", raw)
	}
	// Without -o the model goes beside the directory, whose dots are not an extension.
	moved := filepath.Join("out", "healer.v2")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	var m3 clicore.GenResult
	if code := r.RunJSON(&m3, "gen", "model", moved+string(filepath.Separator)); code != clicore.ExitOK || len(m3.Outputs) != 1 || m3.Outputs[0].Path != moved+".glb" {
		t.Fatalf("exit %d: %+v", code, m3)
	}
	r.NoKey(".")
}

func TestGenKeys(t *testing.T) {
	r := clitest4.NewGenRig(t)
	delete(r.Env, "KILN_HUNYUAN_API_KEY")
	r.Term.Answers = []string{"th-stored-secret-4321"}
	if code, _, stderr := r.Run("gen", "keys", "set", "hunyuan"); code != clicore.ExitOK || !strings.Contains(stderr, "****4321") {
		t.Fatalf("set: exit %d\n%s", code, stderr)
	}
	var list clicore.GenKeysResult
	if code := r.RunJSON(&list, "gen", "keys", "list"); code != clicore.ExitOK || len(list.Keys) != len(gen.Providers) {
		t.Fatalf("list: exit %d %+v", code, list)
	}
	if h := list.Keys[1]; h.Provider != "hunyuan" || !h.Set || h.From != assets.FromKeychain || h.Masked != "****4321" {
		t.Errorf("hunyuan = %+v", h)
	}
	delete(r.Env, "KILN_OPENAI_BASE_URL")
	if code, stdout, _ := r.Run("gen", "keys", "base", "openai", "https://gw.example/v1"); code != clicore.ExitOK || !strings.Contains(stdout, "https://gw.example (") {
		t.Errorf("base: exit %d %s", code, stdout)
	}
	if strings.Contains(r.Out.String(), "th-stored-secret-4321") {
		t.Error("the key was printed")
	}
	if code, _, _ := r.Run("gen", "keys", "remove", "hunyuan"); code != clicore.ExitOK {
		t.Errorf("remove: exit %d", code)
	}
	r.Env["KILN_MCP"] = "1"
	if code, _, stderr := r.Run("gen", "keys", "list"); code != clicore.ExitFailed || !strings.Contains(stderr, "not kiln mcp") {
		t.Errorf("under kiln mcp: exit %d %s", code, stderr)
	}
	delete(r.Env, "KILN_MCP")
	if code, _, _ := r.Run("gen", "keys", "set", "hunyuan", "secret"); code != clicore.ExitUsage {
		t.Errorf("a key as an argument: exit %d", code)
	}
}

func TestGenFlagsPerOperation(t *testing.T) {
	r := clitest4.NewGenRig(t)
	if code, _, stderr := r.Run("gen", "image", "x", "-pbr=false"); code != clicore.ExitUsage || !strings.Contains(stderr, "gen image does not take -pbr") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if code, _, stderr := r.Run("gen", "model", "front.png", "-view", "behind=https://x/b.png"); code != clicore.ExitUsage || !strings.Contains(stderr, "the type must be") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestCharacterPipeline(t *testing.T) {
	r := clitest4.NewGenRig(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("healer.character.yaml", []byte(testCharacter), 0o644); err != nil {
		t.Fatal(err)
	}
	var plan clicore.CharacterResult
	if code := r.RunJSON(&plan, "character", "healer.character.yaml", "-dry-run"); code != clicore.ExitOK || len(plan.Steps) != 6 || r.Count("") != 0 {
		t.Fatalf("dry run: exit %d %+v; %d requests", code, plan, r.Count(""))
	}
	for _, s := range plan.Steps {
		if s.State != "planned" {
			t.Errorf("planned step %+v", s)
		}
	}
	if len(plan.Requests) != 3 {
		t.Errorf("dry run lists %d requests, want the front and two edits", len(plan.Requests))
	}
	var doc clicore.CharacterResult
	args := []string{"character", "healer.character.yaml", "-size", "48x64", "-frames", "2", "-device", "cpu"}
	if code := r.RunJSON(&doc, args...); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	var states []string
	for _, s := range doc.Steps {
		states = append(states, s.Name+"="+s.State)
	}
	if strings.Join(states, " ") != "views=ran model=ran mesh=ran scene=ran turntable=ran review=ran" {
		t.Errorf("steps %v", states)
	}
	for _, f := range []string{"out/tide-healer/views/front.png", "out/tide-healer/tide-healer.glb", "out/tide-healer/tide-healer-mesh.glb", "out/tide-healer/tide-healer.scene.yaml", "out/tide-healer/turntable/anim.gif", "out/tide-healer/review/views.png", "out/tide-healer/review/face.png"} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
	// Resumable: a rerun skips every step and sends nothing.
	before := r.Count("")
	var again clicore.CharacterResult
	if code := r.RunJSON(&again, args...); code != clicore.ExitOK || r.Count("") != before {
		t.Fatalf("rerun: exit %d, %d new requests", code, r.Count("")-before)
	}
	for _, s := range again.Steps {
		if s.State != "skipped" {
			t.Errorf("rerun step %+v", s)
		}
	}
	r.NoKey(".")
}

func TestCharacterRedoesStaleSteps(t *testing.T) {
	r := clitest4.NewGenRig(t)
	human, err := filepath.Abs(clitest2.RigHuman)
	if err != nil {
		t.Fatal(err)
	}
	tiny, err := os.ReadFile(filepath.Join("testdata", "assets-tiny.glb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	// Hunyuan answers with a humanoid, so the rig step has something to rig.
	if _, err := climesh.ConvertToGLB(human, "human.glb"); err != nil {
		t.Fatal(err)
	}
	if r.Glb, err = os.ReadFile("human.glb"); err != nil {
		t.Fatal(err)
	}
	write := func(c string) {
		if err := os.WriteFile("healer.character.yaml", []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(testCharacter)
	args := []string{"character", "healer.character.yaml", "-size", "48x64", "-frames", "2", "-device", "cpu"}
	step := func(want string, extra ...string) clicore.CharacterResult {
		t.Helper()
		var doc clicore.CharacterResult
		if code := r.RunJSON(&doc, append(slices.Clone(args), extra...)...); code != clicore.ExitOK {
			t.Fatalf("exit %d: %+v", code, doc)
		}
		if got := clitest1.StepStates(doc); got != want {
			t.Errorf("%v: steps %s, want %s", extra, got, want)
		}
		return doc
	}
	step("views=ran model=ran mesh=ran scene=ran turntable=ran review=ran")
	paid := r.Count("")
	const sceneFile = "out/tide-healer/tide-healer.scene.yaml"

	// Turning the rig on rigs the scaled mesh and puts the rigged one in the scene, the turntable and the review.
	rigged := strings.Replace(testCharacter, "rig: false", "rig: true, expressions: [], clips: []", 1)
	write(rigged)
	step("views=skipped model=skipped mesh=skipped rig=ran scene=ran turntable=ran review=ran")
	if b, _ := os.ReadFile(sceneFile); !strings.Contains(string(b), "tide-healer-rigged.glb") {
		t.Errorf("the scene does not show the rigged model:\n%s", b)
	}
	step("views=skipped model=skipped mesh=skipped rig=skipped scene=skipped turntable=skipped review=skipped")

	// A new height rescales the mesh, which is upstream of the rig, so every local step after it runs again.
	before, _ := os.ReadFile("out/tide-healer/tide-healer-mesh.glb")
	taller := strings.Replace(rigged, "height: 1.5", "height: 1.7", 1)
	write(taller)
	doc := step("views=skipped model=skipped mesh=ran rig=ran scene=ran turntable=ran review=ran")
	if after, _ := os.ReadFile("out/tide-healer/tide-healer-mesh.glb"); bytes.Equal(before, after) {
		t.Error("the mesh is not scaled to the new height")
	}
	if len(doc.Warnings) != 0 {
		t.Errorf("warnings %v", doc.Warnings)
	}

	// -force redoes every step, taking the views and the model from what was paid for.
	step("views=skipped model=skipped mesh=ran rig=ran scene=ran turntable=ran review=ran", "-force")

	// -until stops after the step it names.
	step("views=skipped model=skipped mesh=skipped", "-until", "mesh")

	// A model replaced by hand is kept, and the steps after it follow it.
	write(testCharacter)
	if err := os.WriteFile("out/tide-healer/tide-healer.glb", tiny, 0o644); err != nil {
		t.Fatal(err)
	}
	doc = step("views=skipped model=skipped mesh=ran scene=ran turntable=ran review=ran")
	if !strings.Contains(doc.Steps[1].Note, "kept") {
		t.Errorf("model note %q", doc.Steps[1].Note)
	}

	// A changed character keeps its views but says they are stale.
	write(strings.Replace(testCharacter, "a young healer", "an old healer", 1))
	doc = step("views=skipped model=skipped mesh=skipped scene=skipped turntable=skipped review=skipped")
	if len(doc.Warnings) != 1 || !strings.Contains(doc.Warnings[0], "not drawn from this character's current prompt") {
		t.Errorf("warnings %v", doc.Warnings)
	}
	if r.Count("") != paid {
		t.Errorf("the reruns sent %d requests", r.Count("")-paid)
	}
	r.NoKey(".")
}

func TestCharacterKeepsHandFixedViews(t *testing.T) {
	r := clitest4.NewGenRig(t)
	t.Chdir(t.TempDir())
	write := func(c string) {
		if err := os.WriteFile("healer.character.yaml", []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(testCharacter)
	args := []string{"character", "healer.character.yaml", "-size", "48x64", "-frames", "2", "-device", "cpu"}
	var doc clicore.CharacterResult
	if code := r.RunJSON(&doc, args...); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	// The back is fixed by hand, then the character asks for one more view.
	const back = "out/tide-healer/views/back.png"
	fixed := clitest1.GenPNG(t, color.RGBA{10, 200, 10, 255})
	if err := os.WriteFile(back, fixed, 0o644); err != nil {
		t.Fatal(err)
	}
	write(strings.Replace(testCharacter, "views: [front, back, right]", "views: [front, back, right, left]", 1))
	var plan clicore.CharacterResult
	if code := r.RunJSON(&plan, append(slices.Clone(args), "-dry-run")...); code != clicore.ExitOK || len(plan.Requests) != 1 {
		t.Fatalf("dry run: exit %d, %d requests, want the new view's only", code, len(plan.Requests))
	}
	generations, edits := r.Count("/v1/images/generations"), r.Count("/v1/images/edits")
	doc = clicore.CharacterResult{}
	if code := r.RunJSON(&doc, args...); code != clicore.ExitOK || doc.Steps[0].State != "ran" {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if got, _ := os.ReadFile(back); !bytes.Equal(got, fixed) {
		t.Error("the hand-fixed back view was drawn again")
	}
	if _, err := os.Stat("out/tide-healer/views/left.png"); err != nil {
		t.Error(err)
	}
	if n, m := r.Count("/v1/images/generations")-generations, r.Count("/v1/images/edits")-edits; n != 0 || m != 1 {
		t.Errorf("the run sent %d generations and %d edits, want the new view's edit only", n, m)
	}
	r.NoKey(".")
}

func TestCharacterPlansAnMP4WithFFmpeg(t *testing.T) {
	r := clitest4.NewGenRig(t)
	r.Ffmpeg = true
	t.Chdir(t.TempDir())
	if err := os.WriteFile("healer.character.yaml", []byte(testCharacter), 0o644); err != nil {
		t.Fatal(err)
	}
	var plan clicore.CharacterResult
	if code := r.RunJSON(&plan, "character", "healer.character.yaml", "-dry-run"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, plan)
	}
	tt := plan.Steps[slices.IndexFunc(plan.Steps, func(s clicore.CharacterStep) bool { return s.Name == clicore.StepTurntable })]
	if tt.Name != clicore.StepTurntable || len(tt.Outputs) == 0 || filepath.Base(tt.Outputs[0]) != "anim.mp4" || tt.Note != "" {
		t.Errorf("turntable step %+v", tt)
	}
	for _, p := range plan.Requests {
		if p.Authorization != gen.KeyNotRead {
			t.Errorf("a dry run read the key: %+v", p)
		}
	}
	var gif clicore.CharacterResult
	if r.RunJSON(&gif, "character", "healer.character.yaml", "-dry-run", "-mp4=false", "-until", clicore.StepTurntable); filepath.Base(gif.Steps[len(gif.Steps)-1].Outputs[0]) != "anim.gif" {
		t.Errorf("-mp4=false plans %+v", gif.Steps[len(gif.Steps)-1])
	}
}
