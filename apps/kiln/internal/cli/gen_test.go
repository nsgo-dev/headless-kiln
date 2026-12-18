package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/gen"
)

const genKey = "sk-gen-secret-abcdef123456"

// genRig runs kiln gen and kiln character against a fake OpenAI-compatible images API and a fake TokenHub in one server, with a private cache, config and environment.
type genRig struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	paths  []string
	env    map[string]string
	config string
	cache  string
	term   *fakeTerm
	glb    []byte
	// states are the job states the query endpoint answers in turn.
	states  []string
	polls   int
	uploads []string
	out     strings.Builder
	// ffmpeg makes ffmpeg look installed.
	ffmpeg bool
}

func genPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range 64 {
		img.Set(i%8, i/8, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func newGenRig(t *testing.T) *genRig {
	keyring.MockInit()
	glb, err := os.ReadFile(filepath.Join("testdata", "assets-tiny.glb"))
	if err != nil {
		t.Fatal(err)
	}
	r := &genRig{t: t, config: filepath.Join(t.TempDir(), "kiln"), cache: t.TempDir(), term: &fakeTerm{}, glb: glb, states: []string{"queued", "in_progress", "completed"}}
	front, other := genPNG(t, color.RGBA{200, 60, 60, 255}), genPNG(t, color.RGBA{60, 60, 200, 255})
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.paths = append(r.paths, req.URL.Path)
		r.mu.Unlock()
		if req.URL.Path != "/files/model.glb" && req.Header.Get("Authorization") != "Bearer "+genKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key","code":"invalid_api_key"}}`))
			return
		}
		img := other
		switch req.URL.Path {
		case "/v1/images/generations":
			img = front
			fallthrough
		case "/v1/images/edits":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(img)}}})
		case gen.HunyuanSubmitPath:
			var b map[string]any
			_ = json.Unmarshal(body, &b)
			if b["image_base64"] == nil {
				t.Errorf("submit without the front image: %s", body)
			}
			_, _ = w.Write([]byte(`{"id":"job-7","request_id":"rid-7","status":"queued"}`))
		case gen.HunyuanQueryPath:
			r.mu.Lock()
			st := r.states[min(r.polls, len(r.states)-1)]
			r.polls++
			r.mu.Unlock()
			resp := map[string]any{"status": st}
			if st == "completed" {
				resp["data"] = []map[string]string{{"type": "glb", "url": r.srv.URL + "/files/model.glb?sign=s3cr3t"}}
			}
			_ = json.NewEncoder(w).Encode(resp)
		case "/files/model.glb":
			_, _ = w.Write(r.glb)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.srv.Close)
	r.env = map[string]string{
		"KILN_OPENAI_API_KEY": genKey, "KILN_HUNYUAN_API_KEY": genKey,
		"KILN_OPENAI_BASE_URL": r.srv.URL, "KILN_HUNYUAN_BASE_URL": r.srv.URL,
	}
	return r
}

func (r *genRig) count(path string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, p := range r.paths {
		if path == "" || p == path {
			n++
		}
	}
	return n
}

func (r *genRig) run(args ...string) (int, string, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	a := &app{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut,
		assetsCreds: &assets.Credentials{Getenv: func(k string) string { return r.env[k] }, ConfigDir: r.config},
		assetsTerm:  r.term.term(r.env),
		clock:       func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) },
		genClient:   &gen.Client{HTTP: http.DefaultClient, Sleep: func(context.Context, time.Duration) error { return nil }},
		genCache:    &gen.Cache{Dir: r.cache},
		genUpload: func(ctx context.Context, line string) ([]byte, error) {
			r.uploads = append(r.uploads, line)
			return []byte("https://host.example/" + filepath.Base(strings.Trim(strings.Fields(line)[1], "'")) + "\n"), nil
		},
		lookPath: func(string) (string, error) {
			if r.ffmpeg {
				return "/usr/bin/ffmpeg", nil
			}
			return "", os.ErrNotExist
		},
	}
	code := run(args, a)
	r.out.WriteString(out.String() + errOut.String())
	return code, out.String(), errOut.String()
}

func (r *genRig) runJSON(v any, args ...string) int {
	r.t.Helper()
	code, stdout, stderr := r.run(append(args, "-json")...)
	if err := json.Unmarshal([]byte(stdout), v); err != nil {
		r.t.Fatalf("stdout is not one JSON document: %v\n%s\nstderr: %s", err, stdout, stderr)
	}
	return code
}

// noKey fails when the key shows in kiln's output or any file under dirs.
func (r *genRig) noKey(dirs ...string) {
	r.t.Helper()
	if strings.Contains(r.out.String(), genKey) {
		r.t.Errorf("the key appears in kiln's output")
	}
	for _, d := range append(dirs, r.cache) {
		_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(genKey)) {
					r.t.Errorf("the key is written to %s", p)
				}
			}
			return nil
		})
	}
}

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
	r := newGenRig(t)
	// The key is set, but a dry run neither reads it nor shows any part of it.
	var doc genResult
	if code := r.runJSON(&doc, "gen", "image", "a", "red", "fox", "-dry-run", "-size", "1024x1024"); code != ExitOK || !doc.OK || !doc.DryRun {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.count("") != 0 {
		t.Errorf("-dry-run sent %d requests", r.count(""))
	}
	p := doc.Requests[0]
	body, _ := p.Body.(map[string]any)
	if p.URL != r.srv.URL+"/v1/images/generations" || p.Authorization != gen.KeyNotRead || body["prompt"] != "a red fox" || body["model"] != "gpt-image-2" || body["size"] != "1024x1024" {
		t.Errorf("preview = %+v", p)
	}
	if strings.Contains(r.out.String(), genKey[len(genKey)-4:]) {
		t.Error("the dry run shows the key's tail")
	}
}

func TestGenImageAndCache(t *testing.T) {
	r := newGenRig(t)
	t.Chdir(t.TempDir())
	ref := "ref.png"
	if err := os.WriteFile(ref, genPNG(t, color.RGBA{1, 2, 3, 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	var doc genResult
	if code := r.runJSON(&doc, "gen", "image", "a fox", "-ref", ref, "-o", "fox.png"); code != ExitOK || len(doc.Outputs) != 1 || doc.Outputs[0].State != gen.StateGenerated {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.count("/v1/images/edits") != 1 {
		t.Errorf("-ref did not edit: %v", r.paths)
	}
	for _, f := range []string{"fox.png", "fox.png.gen.yaml", "fox.png.import.yaml", "fox.png.gen.yaml.import.yaml"} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
	var again genResult
	if r.runJSON(&again, "gen", "image", "a fox", "-ref", ref, "-o", "fox.png"); again.Outputs[0].State != gen.StateReused || r.count("") != 1 {
		t.Errorf("rerun: %+v after %d requests", again.Outputs, r.count(""))
	}
	r.noKey(".")
}

func TestGenNeedsKey(t *testing.T) {
	r := newGenRig(t)
	delete(r.env, "KILN_OPENAI_API_KEY")
	t.Chdir(t.TempDir())
	var doc genResult
	if code := r.runJSON(&doc, "gen", "image", "x"); code != ExitFailed || doc.NeedsKey == nil || doc.NeedsKey.Command != "kiln gen keys set openai" || r.count("") != 0 {
		t.Errorf("exit %d: %+v", code, doc)
	}
	r.env["KILN_OPENAI_API_KEY"] = "sk-wrong-key-000000"
	if code := r.runJSON(&doc, "gen", "image", "x"); code != ExitFailed || !strings.Contains(doc.Error, "the key was refused (HTTP 401)") {
		t.Errorf("exit %d: %+v", code, doc)
	}
}

func TestGenTurnaroundAndModel(t *testing.T) {
	r := newGenRig(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("healer.character.yaml", []byte(testCharacter), 0o644); err != nil {
		t.Fatal(err)
	}
	var doc genResult
	if code := r.runJSON(&doc, "gen", "turnaround", "healer.character.yaml"); code != ExitOK || len(doc.Views) != 3 {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.count("/v1/images/generations") != 1 || r.count("/v1/images/edits") != 2 {
		t.Errorf("requests %v", r.paths)
	}
	dir := filepath.Join("out", "tide-healer-views")
	for _, v := range []string{"front", "back", "right"} {
		if _, err := os.Stat(gen.ViewPath(dir, v)); err != nil {
			t.Error(err)
		}
	}
	// Without an uploader only the front goes, with a warning naming the others.
	var m genResult
	if code := r.runJSON(&m, "gen", "model", dir, "-o", "healer.glb"); code != ExitOK || len(m.Outputs) != 1 || m.Outputs[0].JobID != "job-7" {
		t.Fatalf("exit %d: %+v", code, m)
	}
	if len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], "back, right") || len(r.uploads) != 0 {
		t.Errorf("warnings %q, uploads %q", m.Warnings, r.uploads)
	}
	// With an uploader the other views are published and sent; a different request, so a new job.
	r.env[gen.UploadEnv] = "up {file}"
	r.states = []string{"completed"}
	r.polls = 0
	var m2 genResult
	if code := r.runJSON(&m2, "gen", "model", dir, "-o", "healer2.glb"); code != ExitOK || len(r.uploads) != 2 || r.count(gen.HunyuanSubmitPath) != 2 {
		t.Fatalf("exit %d: %+v uploads %q", code, m2, r.uploads)
	}
	// A dry run of the same request shows it without uploading or sending.
	before := r.count("")
	var dry genResult
	if code := r.runJSON(&dry, "gen", "model", dir, "-dry-run", "-faces", "100000"); code != ExitOK || r.count("") != before || len(r.uploads) != 2 {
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
	var m3 genResult
	if code := r.runJSON(&m3, "gen", "model", moved+string(filepath.Separator)); code != ExitOK || len(m3.Outputs) != 1 || m3.Outputs[0].Path != moved+".glb" {
		t.Fatalf("exit %d: %+v", code, m3)
	}
	r.noKey(".")
}

func TestGenKeys(t *testing.T) {
	r := newGenRig(t)
	delete(r.env, "KILN_HUNYUAN_API_KEY")
	r.term.answers = []string{"th-stored-secret-4321"}
	if code, _, stderr := r.run("gen", "keys", "set", "hunyuan"); code != ExitOK || !strings.Contains(stderr, "****4321") {
		t.Fatalf("set: exit %d\n%s", code, stderr)
	}
	var list genKeysResult
	if code := r.runJSON(&list, "gen", "keys", "list"); code != ExitOK || len(list.Keys) != len(gen.Providers) {
		t.Fatalf("list: exit %d %+v", code, list)
	}
	if h := list.Keys[1]; h.Provider != "hunyuan" || !h.Set || h.From != assets.FromKeychain || h.Masked != "****4321" {
		t.Errorf("hunyuan = %+v", h)
	}
	delete(r.env, "KILN_OPENAI_BASE_URL")
	if code, stdout, _ := r.run("gen", "keys", "base", "openai", "https://gw.example/v1"); code != ExitOK || !strings.Contains(stdout, "https://gw.example (") {
		t.Errorf("base: exit %d %s", code, stdout)
	}
	if strings.Contains(r.out.String(), "th-stored-secret-4321") {
		t.Error("the key was printed")
	}
	if code, _, _ := r.run("gen", "keys", "remove", "hunyuan"); code != ExitOK {
		t.Errorf("remove: exit %d", code)
	}
	r.env["KILN_MCP"] = "1"
	if code, _, stderr := r.run("gen", "keys", "list"); code != ExitFailed || !strings.Contains(stderr, "not kiln mcp") {
		t.Errorf("under kiln mcp: exit %d %s", code, stderr)
	}
	delete(r.env, "KILN_MCP")
	if code, _, _ := r.run("gen", "keys", "set", "hunyuan", "secret"); code != ExitUsage {
		t.Errorf("a key as an argument: exit %d", code)
	}
}

func TestGenFlagsPerOperation(t *testing.T) {
	r := newGenRig(t)
	if code, _, stderr := r.run("gen", "image", "x", "-pbr=false"); code != ExitUsage || !strings.Contains(stderr, "gen image does not take -pbr") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if code, _, stderr := r.run("gen", "model", "front.png", "-view", "behind=https://x/b.png"); code != ExitUsage || !strings.Contains(stderr, "the type must be") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestCharacterPipeline(t *testing.T) {
	r := newGenRig(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("healer.character.yaml", []byte(testCharacter), 0o644); err != nil {
		t.Fatal(err)
	}
	var plan characterResult
	if code := r.runJSON(&plan, "character", "healer.character.yaml", "-dry-run"); code != ExitOK || len(plan.Steps) != 6 || r.count("") != 0 {
		t.Fatalf("dry run: exit %d %+v; %d requests", code, plan, r.count(""))
	}
	for _, s := range plan.Steps {
		if s.State != "planned" {
			t.Errorf("planned step %+v", s)
		}
	}
	if len(plan.Requests) != 3 {
		t.Errorf("dry run lists %d requests, want the front and two edits", len(plan.Requests))
	}
	var doc characterResult
	args := []string{"character", "healer.character.yaml", "-size", "48x64", "-frames", "2", "-device", "cpu"}
	if code := r.runJSON(&doc, args...); code != ExitOK {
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
	before := r.count("")
	var again characterResult
	if code := r.runJSON(&again, args...); code != ExitOK || r.count("") != before {
		t.Fatalf("rerun: exit %d, %d new requests", code, r.count("")-before)
	}
	for _, s := range again.Steps {
		if s.State != "skipped" {
			t.Errorf("rerun step %+v", s)
		}
	}
	r.noKey(".")
}

// stepStates is a kiln character document's steps as name=state.
func stepStates(doc characterResult) string {
	var states []string
	for _, s := range doc.Steps {
		states = append(states, s.Name+"="+s.State)
	}
	return strings.Join(states, " ")
}

func TestCharacterRedoesStaleSteps(t *testing.T) {
	r := newGenRig(t)
	human, err := filepath.Abs(rigHuman)
	if err != nil {
		t.Fatal(err)
	}
	tiny, err := os.ReadFile(filepath.Join("testdata", "assets-tiny.glb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	// Hunyuan answers with a humanoid, so the rig step has something to rig.
	if _, err := convertToGLB(human, "human.glb"); err != nil {
		t.Fatal(err)
	}
	if r.glb, err = os.ReadFile("human.glb"); err != nil {
		t.Fatal(err)
	}
	write := func(c string) {
		if err := os.WriteFile("healer.character.yaml", []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(testCharacter)
	args := []string{"character", "healer.character.yaml", "-size", "48x64", "-frames", "2", "-device", "cpu"}
	step := func(want string, extra ...string) characterResult {
		t.Helper()
		var doc characterResult
		if code := r.runJSON(&doc, append(slices.Clone(args), extra...)...); code != ExitOK {
			t.Fatalf("exit %d: %+v", code, doc)
		}
		if got := stepStates(doc); got != want {
			t.Errorf("%v: steps %s, want %s", extra, got, want)
		}
		return doc
	}
	step("views=ran model=ran mesh=ran scene=ran turntable=ran review=ran")
	paid := r.count("")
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
	if r.count("") != paid {
		t.Errorf("the reruns sent %d requests", r.count("")-paid)
	}
	r.noKey(".")
}

func TestCharacterKeepsHandFixedViews(t *testing.T) {
	r := newGenRig(t)
	t.Chdir(t.TempDir())
	write := func(c string) {
		if err := os.WriteFile("healer.character.yaml", []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(testCharacter)
	args := []string{"character", "healer.character.yaml", "-size", "48x64", "-frames", "2", "-device", "cpu"}
	var doc characterResult
	if code := r.runJSON(&doc, args...); code != ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	// The back is fixed by hand, then the character asks for one more view.
	const back = "out/tide-healer/views/back.png"
	fixed := genPNG(t, color.RGBA{10, 200, 10, 255})
	if err := os.WriteFile(back, fixed, 0o644); err != nil {
		t.Fatal(err)
	}
	write(strings.Replace(testCharacter, "views: [front, back, right]", "views: [front, back, right, left]", 1))
	var plan characterResult
	if code := r.runJSON(&plan, append(slices.Clone(args), "-dry-run")...); code != ExitOK || len(plan.Requests) != 1 {
		t.Fatalf("dry run: exit %d, %d requests, want the new view's only", code, len(plan.Requests))
	}
	generations, edits := r.count("/v1/images/generations"), r.count("/v1/images/edits")
	doc = characterResult{}
	if code := r.runJSON(&doc, args...); code != ExitOK || doc.Steps[0].State != "ran" {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if got, _ := os.ReadFile(back); !bytes.Equal(got, fixed) {
		t.Error("the hand-fixed back view was drawn again")
	}
	if _, err := os.Stat("out/tide-healer/views/left.png"); err != nil {
		t.Error(err)
	}
	if n, m := r.count("/v1/images/generations")-generations, r.count("/v1/images/edits")-edits; n != 0 || m != 1 {
		t.Errorf("the run sent %d generations and %d edits, want the new view's edit only", n, m)
	}
	r.noKey(".")
}

func TestCharacterPlansAnMP4WithFFmpeg(t *testing.T) {
	r := newGenRig(t)
	r.ffmpeg = true
	t.Chdir(t.TempDir())
	if err := os.WriteFile("healer.character.yaml", []byte(testCharacter), 0o644); err != nil {
		t.Fatal(err)
	}
	var plan characterResult
	if code := r.runJSON(&plan, "character", "healer.character.yaml", "-dry-run"); code != ExitOK {
		t.Fatalf("exit %d: %+v", code, plan)
	}
	tt := plan.Steps[slices.IndexFunc(plan.Steps, func(s characterStep) bool { return s.Name == stepTurntable })]
	if tt.Name != stepTurntable || len(tt.Outputs) == 0 || filepath.Base(tt.Outputs[0]) != "anim.mp4" || tt.Note != "" {
		t.Errorf("turntable step %+v", tt)
	}
	for _, p := range plan.Requests {
		if p.Authorization != gen.KeyNotRead {
			t.Errorf("a dry run read the key: %+v", p)
		}
	}
	var gif characterResult
	if r.runJSON(&gif, "character", "healer.character.yaml", "-dry-run", "-mp4=false", "-until", stepTurntable); filepath.Base(gif.Steps[len(gif.Steps)-1].Outputs[0]) != "anim.gif" {
		t.Errorf("-mp4=false plans %+v", gif.Steps[len(gif.Steps)-1])
	}
}
