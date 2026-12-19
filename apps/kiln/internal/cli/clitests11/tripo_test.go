package clitests11

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/zalando/go-keyring"
)

const (
	tripoKey       = "tsk_tripo-secret-abcdef123456"
	tripoDeviceKey = "tsk_device-approved-secret-987654"
	tripoDevice    = "devcode-secret-0001"
)

// tripoRig runs kiln tripo against a fake Tripo API and console backend in one server, with a private cache, config and environment. Nothing reaches Tripo.
type tripoRig struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	reqs   []string
	bodies map[string][]map[string]any
	env    map[string]string
	config string
	cache  string
	term   *clitest1.FakeTerm
	stdin  string
	model  []byte
	// states are the task statuses the query answers in turn, the last repeated; failure fills a failed task's error.
	states  []string
	polls   int
	failure map[string]any
	// create answers task creation with this status and body when set.
	createStatus int
	createBody   string
	createHeader http.Header
	// device are the console's answers to the token polls in turn, as {HTTP status, JSON body}.
	device     [][2]any
	deviceCode int
	sleeps     []time.Duration
	// block makes the fake sleep wait for the deadline after this many sleeps.
	block int
	out   strings.Builder
}

func newTripoRig(t *testing.T) *tripoRig {
	keyring.MockInit()
	glb, err := os.ReadFile(filepath.Join("testdata", "assets-tiny.glb"))
	if err != nil {
		t.Fatal(err)
	}
	r := &tripoRig{t: t, config: filepath.Join(t.TempDir(), "kiln"), cache: t.TempDir(), term: &clitest1.FakeTerm{}, model: glb,
		states: []string{"queued", "running", "success"}, bodies: map[string][]map[string]any{}, deviceCode: http.StatusOK}
	preview := clitest1.GenPNG(t, color.RGBA{9, 9, 9, 255})
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.reqs = append(r.reqs, req.Method+" "+req.URL.Path)
		var b map[string]any
		if json.Unmarshal(body, &b) == nil {
			r.bodies[req.URL.Path] = append(r.bodies[req.URL.Path], b)
		}
		if strings.HasPrefix(req.URL.Path, "/v3/") && req.Header.Get("Authorization") != "Bearer "+tripoKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":2,"status":"error","message":"Authentication required"}`))
			return
		}
		if !strings.HasPrefix(req.URL.Path, "/v3/") && req.Header.Get("Authorization") != "" {
			t.Errorf("%s %s carries an Authorization header", req.Method, req.URL.Path)
		}
		ok := func(data any) { _ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data}) }
		switch {
		case req.URL.Path == "/v3/files":
			if !strings.HasPrefix(req.Header.Get("Content-Type"), "multipart/form-data") || !bytes.Contains(body, []byte(`name="file"`)) {
				t.Errorf("upload is not a multipart file field: %s", req.Header.Get("Content-Type"))
			}
			ok(map[string]string{"file_token": "file_tok_png"})
		case req.URL.Path == "/v3/files/presign":
			ok(map[string]any{"presigned_url": r.srv.URL + "/storage/up.webp?X-Amz-Signature=s3cr3t", "file_token": "file_tok_webp", "expires_in": 1800})
		case req.URL.Path == "/storage/up.webp":
			if req.Method != http.MethodPut || len(body) == 0 {
				t.Errorf("presigned upload: %s with %d bytes", req.Method, len(body))
			}
		case strings.HasPrefix(req.URL.Path, "/v3/generation/"):
			if r.createStatus < 0 {
				// The connection drops after the request arrived, as when an answer is lost.
				conn, _, _ := w.(http.Hijacker).Hijack()
				conn.Close()
				return
			}
			if r.createStatus != 0 {
				for k, v := range r.createHeader {
					w.Header()[k] = v
				}
				w.WriteHeader(r.createStatus)
				_, _ = w.Write([]byte(r.createBody))
				return
			}
			ok(map[string]string{"task_id": "task-1"})
		case strings.HasPrefix(req.URL.Path, "/v3/tasks/"):
			id := strings.TrimPrefix(req.URL.Path, "/v3/tasks/")
			if id == "missing" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":2001,"status":"error","message":"The task is not found"}`))
				return
			}
			st := r.states[min(r.polls, len(r.states)-1)]
			r.polls++
			d := map[string]any{"task_id": id, "type": "text_to_model", "status": st, "progress": 50, "created_at": "2026-12-10T08:00:00Z"}
			switch st {
			case "success":
				d["progress"] = 100
				d["output"] = map[string]string{"model_url": r.srv.URL + "/out/model.glb?sign=s3cr3t", "rendered_image_url": r.srv.URL + "/out/preview.png?sign=s3cr3t"}
				d["credits_consumed"], d["cost_amount"], d["currency"] = 30.0, "0.30", "USD"
				d["files_expired"], d["files_expire_at"] = false, "2026-12-18T00:00:00Z"
			case "queued":
				d["progress"] = 0
			}
			for k, v := range r.failure {
				d[k] = v
			}
			ok(d)
		case req.URL.Path == "/v3/account/balance":
			ok(map[string]any{"balance": 10000.0, "frozen": 200.0, "currency": "USD", "balance_amount": "100.00", "frozen_amount": "2.00"})
		case req.URL.Path == "/out/model.glb":
			_, _ = w.Write(r.model)
		case req.URL.Path == "/out/preview.png":
			_, _ = w.Write(preview)
		case req.URL.Path == "/cli/device/code":
			if r.deviceCode != http.StatusOK {
				w.WriteHeader(r.deviceCode)
				return
			}
			ok(map[string]any{"device_code": tripoDevice, "user_code": "ABCD-EFGH", "verification_url_complete": "https://developers.tripo3d.ai/en/cli/device?user_code=ABCD-EFGH", "interval": 5, "expires_in": 600})
		case req.URL.Path == "/cli/device/token":
			if b["device_code"] != tripoDevice {
				t.Errorf("token poll with device code %v", b["device_code"])
			}
			ans := [2]any{http.StatusOK, `{"code":0,"data":{"status":"pending"}}`}
			if len(r.device) > 0 {
				ans, r.device = r.device[0], r.device[1:]
			}
			w.WriteHeader(ans[0].(int))
			_, _ = w.Write([]byte(ans[1].(string)))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.srv.Close)
	r.env = map[string]string{"KILN_TRIPO_API_KEY": tripoKey, "KILN_TRIPO_BASE_URL": r.srv.URL, "KILN_TRIPO_CONSOLE_URL": r.srv.URL}
	return r
}

func (r *tripoRig) Count(prefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, q := range r.reqs {
		if strings.HasPrefix(q, prefix) {
			n++
		}
	}
	return n
}

func (r *tripoRig) body(path string, i int) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.bodies[path]) <= i {
		r.t.Fatalf("no request %d to %s: %v", i, path, r.reqs)
	}
	return r.bodies[path][i]
}

func (r *tripoRig) Run(args ...string) (int, string, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	sleeps := 0
	a := &cliassemble2.App{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut,
		AssetsCreds: &assets.Credentials{Getenv: func(k string) string { return r.env[k] }, ConfigDir: r.config},
		AssetsTerm:  r.term.Term(r.env),
		Clock:       func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) },
		GenClient: &gen.Client{HTTP: http.DefaultClient, Sleep: func(ctx context.Context, d time.Duration) error {
			r.mu.Lock()
			r.sleeps = append(r.sleeps, d)
			r.mu.Unlock()
			if sleeps++; r.block > 0 && sleeps > r.block {
				<-ctx.Done()
				return ctx.Err()
			}
			return ctx.Err()
		}},
		GenCache: &gen.Cache{Dir: r.cache},
	}
	if r.stdin != "" {
		r.term.Answers = append(r.term.Answers, r.stdin)
	}
	code := cliassetgraph.InternalRun(args, a)
	r.out.WriteString(out.String() + errOut.String())
	return code, out.String(), errOut.String()
}

func (r *tripoRig) RunJSON(v any, args ...string) int {
	r.t.Helper()
	code, stdout, stderr := r.Run(append(args, "-json")...)
	if err := json.Unmarshal([]byte(stdout), v); err != nil {
		r.t.Fatalf("stdout is not one JSON document: %v\n%s\nstderr: %s", err, stdout, stderr)
	}
	return code
}

// noSecrets fails when a key, the device code or a link's signature shows in kiln's output or any file under dirs.
func (r *tripoRig) noSecrets(dirs ...string) {
	r.t.Helper()
	for _, s := range []string{tripoKey, tripoDeviceKey, tripoDevice, "s3cr3t"} {
		if strings.Contains(r.out.String(), s) {
			r.t.Errorf("%q appears in kiln's output", s)
		}
	}
	for _, d := range append(dirs, r.cache) {
		_ = filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				b, _ := os.ReadFile(p)
				for _, s := range []string{tripoKey, tripoDeviceKey, "s3cr3t"} {
					if bytes.Contains(b, []byte(s)) {
						r.t.Errorf("%q is written to %s", s, p)
					}
				}
			}
			return nil
		})
	}
}

func TestTripoTextGeneratesChecksAndCaches(t *testing.T) {
	r := newTripoRig(t)
	t.Chdir(t.TempDir())
	var doc clicore.TripoResult
	code := r.RunJSON(&doc, "tripo", "text", "a", "wooden", "chair", "-negative", "blurry", "-seed", "7", "-face-limit", "30000", "-texture-quality", "detailed", "-o", "chair.glb")
	if code != clicore.ExitOK || !doc.OK || doc.Output == nil || doc.Output.State != gen.StateGenerated || doc.TaskID != "task-1" || doc.Region != "ov" {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	b := r.body("/v3/generation/text-to-model", 0)
	want := map[string]any{"prompt": "a wooden chair", "model": gen.TripoH31, "negative_prompt": "blurry", "model_seed": 7.0, "face_limit": 30000.0, "texture_quality": "detailed"}
	for k, v := range want {
		if b[k] != v {
			t.Errorf("create body %s = %v, want %v (%v)", k, b[k], v, b)
		}
	}
	for _, k := range []string{"texture", "pbr", "quad", "texture_seed"} {
		if _, ok := b[k]; ok {
			t.Errorf("create body sends %s, which was left to Tripo: %v", k, b)
		}
	}
	if r.polls != 3 || r.Count("GET /out/model.glb") != 1 {
		t.Errorf("polls %d, requests %v", r.polls, r.reqs)
	}
	if doc.Mesh == nil || doc.Mesh.Triangles == 0 || doc.Mesh.Vertices == 0 {
		t.Errorf("mesh = %+v", doc.Mesh)
	}
	if doc.Task == nil || doc.Task.Cost() != "30 credits (0.30 USD)" || doc.Task.FilesExpireAt == "" {
		t.Errorf("task = %+v", doc.Task)
	}
	p, err := gen.ReadProvenance("chair.glb")
	if err != nil || p == nil {
		t.Fatal(p, err)
	}
	if p.Provider != gen.Tripo || p.Model != gen.TripoH31 || p.JobID != "task-1" || p.Prompt != "a wooden chair" || p.Generated != "2026-12-10T08:00:00Z" ||
		p.Cost != "30 credits (0.30 USD)" || p.Operation != gen.TripoText || p.Params["negative_prompt"] != "blurry" || p.Params["model_seed"] != "7" || p.License != assets.Generated {
		t.Errorf("provenance = %+v", p)
	}
	for _, f := range []string{"chair.glb.import.yaml", "chair.preview.png", "chair.preview.png.gen.yaml"} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
	var again clicore.TripoResult
	if r.RunJSON(&again, "tripo", "text", "a wooden chair", "-negative", "blurry", "-seed", "7", "-face-limit", "30000", "-texture-quality", "detailed", "-o", "chair.glb"); again.Output == nil || again.Output.State != gen.StateReused {
		t.Errorf("rerun: %+v", again)
	}
	var cached clicore.TripoResult
	if r.RunJSON(&cached, "tripo", "text", "a wooden chair", "-negative", "blurry", "-seed", "7", "-face-limit", "30000", "-texture-quality", "detailed", "-o", "other.glb"); cached.Output == nil || cached.Output.State != gen.StateCached {
		t.Errorf("same request to a new file: %+v", cached)
	}
	if n := r.Count("POST /v3/generation/"); n != 1 {
		t.Errorf("%d tasks created for one request", n)
	}
	r.noSecrets(".")
}

func TestTripoImageUploadsLocalFilesFirst(t *testing.T) {
	r := newTripoRig(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("cat.png", clitest1.GenPNG(t, color.RGBA{200, 10, 10, 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "image", "cat.png", "-model", gen.TripoP1, "-face-limit", "3000", "-autofix", "-texture=false", "-o", "cat.glb"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.reqs[0] != "POST /v3/files" || r.reqs[1] != "POST /v3/generation/image-to-model" {
		t.Errorf("requests %v", r.reqs)
	}
	b := r.body("/v3/generation/image-to-model", 0)
	if b["input"] != "file_tok_png" || b["model"] != gen.TripoP1 || b["enable_image_autofix"] != true || b["texture"] != false || b["pbr"] != false {
		t.Errorf("create body = %v", b)
	}
	p, _ := gen.ReadProvenance("cat.glb")
	if p == nil || len(p.Inputs) != 1 || p.Inputs[0].Role != "image" || p.Inputs[0].SHA256 != gen.SHA256Hex(clitest1.GenPNG(t, color.RGBA{200, 10, 10, 255})) {
		t.Errorf("provenance = %+v", p)
	}

	// WebP goes through the presigned upload, which /v3/files does not list; the signed PUT carries no key.
	webp := append([]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), make([]byte, 32)...)
	if err := os.WriteFile("cat.webp", webp, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := r.RunJSON(&doc, "tripo", "image", "cat.webp", "-o", "cat2.glb"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if r.Count("POST /v3/files/presign") != 1 || r.Count("PUT /storage/up.webp") != 1 || r.body("/v3/generation/image-to-model", 1)["input"] != "file_tok_webp" {
		t.Errorf("requests %v", r.reqs)
	}
	if r.body("/v3/files/presign", 0)["format"] != "webp" {
		t.Errorf("presign body = %v", r.body("/v3/files/presign", 0))
	}

	// A URL is passed as it is.
	if code := r.RunJSON(&doc, "tripo", "image", "https://img.example/cat.png", "-o", "cat3.glb"); code != clicore.ExitOK || r.body("/v3/generation/image-to-model", 2)["input"] != "https://img.example/cat.png" {
		t.Errorf("exit %d: %v", code, r.reqs)
	}
	r.noSecrets(".")
}

func TestTripoMultiviewKeepsTheViewOrder(t *testing.T) {
	r := newTripoRig(t)
	t.Chdir(t.TempDir())
	for _, f := range []string{"front.png", "back.png"} {
		if err := os.WriteFile(f, clitest1.GenPNG(t, color.RGBA{uint8(len(f)), 1, 1, 255}), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "multiview", "front.png", "-", "back.png", "https://img.example/right.png", "-o", "mv.glb"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	got, _ := json.Marshal(r.body("/v3/generation/multiview-to-model", 0)["inputs"])
	if want := `[{"front":"file_tok_png"},{"back":"file_tok_png"},{"right":"https://img.example/right.png"}]`; string(got) != want {
		t.Errorf("inputs = %s, want %s", got, want)
	}
	if r.Count("POST /v3/files") != 2 {
		t.Errorf("requests %v", r.reqs)
	}
	before := len(r.reqs)
	for _, args := range [][]string{{"-", "front.png"}, {"front.png"}, {"front.png", "-", "-", "-"}, {"a.png", "b.png", "c.png", "d.png", "e.png"}} {
		if code, _, _ := r.Run(append([]string{"tripo", "multiview"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if len(r.reqs) != before {
		t.Errorf("a refused multiview sent requests: %v", r.reqs[before:])
	}
}

func TestTripoTaskFailuresAreReported(t *testing.T) {
	for _, st := range []string{"failed", "cancelled", "banned", "expired"} {
		t.Run(st, func(t *testing.T) {
			r := newTripoRig(t)
			t.Chdir(t.TempDir())
			r.states = []string{"running", st}
			r.failure = map[string]any{"error_code": 1234, "error_message": "the model broke"}
			var doc clicore.TripoResult
			if code := r.RunJSON(&doc, "tripo", "text", "a lamp", "-o", "lamp.glb"); code != clicore.ExitFailed || doc.OK || doc.TaskID != "task-1" ||
				!strings.Contains(doc.Error, "task "+st) || !strings.Contains(doc.Error, "the model broke [1234]") {
				t.Fatalf("exit %d: %+v", code, doc)
			}
			if _, err := os.Stat("lamp.glb"); err == nil {
				t.Error("a failed task wrote a model")
			}
			// The failed task released its credits, so the next run creates a new one instead of resuming it.
			r.states, r.polls, r.failure = []string{"success"}, 0, nil
			if code := r.RunJSON(&doc, "tripo", "text", "a lamp", "-o", "lamp.glb"); code != clicore.ExitOK || r.Count("POST /v3/generation/") != 2 {
				t.Errorf("exit %d after %v", code, r.reqs)
			}
		})
	}
}

func TestTripoUnknownStatusKeepsWaiting(t *testing.T) {
	r := newTripoRig(t)
	t.Chdir(t.TempDir())
	r.states = []string{"unknown", "running", "running", "running", "success"}
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "text", "a lamp", "-o", "lamp.glb"); code != clicore.ExitOK || r.polls != 5 {
		t.Fatalf("exit %d after %d polls: %+v", code, r.polls, doc)
	}
	// Unchanged answers back off from -poll, and a change starts over.
	want := []time.Duration{2 * time.Second, 2 * time.Second, 3 * time.Second, 4500 * time.Millisecond}
	if fmt.Sprint(r.sleeps) != fmt.Sprint(want) {
		t.Errorf("sleeps %v, want %v", r.sleeps, want)
	}
}

func TestTripoTimeoutLeavesAResumableTask(t *testing.T) {
	r := newTripoRig(t)
	t.Chdir(t.TempDir())
	r.states = []string{"running"}
	r.block = 2
	var doc clicore.TripoResult
	code := r.RunJSON(&doc, "tripo", "text", "a boat", "-o", "boat.glb", "-timeout", "200ms")
	if code != clicore.ExitFailed || doc.TaskID != "task-1" || !strings.Contains(doc.Error, "kiln tripo task task-1 -wait -o boat.glb") {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	r.block, r.states, r.polls = 0, []string{"running", "success"}, 0
	var again clicore.TripoResult
	if code := r.RunJSON(&again, "tripo", "text", "a boat", "-o", "boat.glb"); code != clicore.ExitOK || again.TaskID != "task-1" || r.Count("POST /v3/generation/") != 1 {
		t.Errorf("rerun exit %d: %+v after %v", code, again, r.reqs)
	}

	// kiln tripo task fetches the same task by id, without creating one.
	r.states, r.polls = []string{"success"}, 0
	var fetched clicore.TripoResult
	if code := r.RunJSON(&fetched, "tripo", "task", "task-1", "-wait", "-o", "fetched.glb"); code != clicore.ExitOK || fetched.Output == nil || fetched.Mesh == nil || r.Count("POST /v3/generation/") != 1 {
		t.Errorf("task exit %d: %+v", code, fetched)
	}
	if p, _ := gen.ReadProvenance("fetched.glb"); p == nil || p.JobID != "task-1" || p.Operation != "text-to-model" {
		t.Errorf("provenance = %+v", p)
	}
	r.noSecrets(".")
}

func TestTripoTaskQueryAndBalance(t *testing.T) {
	r := newTripoRig(t)
	r.states = []string{"running"}
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "task", "task-9"); code != clicore.ExitOK || doc.Task == nil || doc.Task.Status != "running" || doc.Task.Progress != 50 || doc.Output != nil {
		t.Errorf("exit %d: %+v", code, doc)
	}
	if code := r.RunJSON(&doc, "tripo", "task", "missing", "-wait"); code != clicore.ExitFailed || !strings.Contains(doc.Error, "no such task") || strings.Contains(doc.Error, "rerun") {
		t.Errorf("exit %d: %+v", code, doc)
	}
	var bal clicore.TripoResult
	if code := r.RunJSON(&bal, "tripo", "balance"); code != clicore.ExitOK || bal.Balance == nil || bal.Balance.Balance != 10000 || bal.Balance.BalanceAmount != "100.00" {
		t.Errorf("exit %d: %+v", code, bal)
	}
	if _, out, _ := r.Run("tripo", "balance"); !strings.Contains(out, "balance 10000 credits (100.00 USD), frozen 200 credits (2.00 USD)") {
		t.Errorf("balance prints %q", out)
	}
}

func TestTripoCreateIsNeverRetried(t *testing.T) {
	for _, c := range []struct {
		status int
		header http.Header
		body   string
		want   string
	}{
		{http.StatusInternalServerError, nil, `{"code":1000,"message":"Unknown error on server side","request_id":"req_9"}`, "the provider failed (HTTP 500): Unknown error on server side [1000] (request id req_9)"},
		{http.StatusForbidden, nil, `{"code":2010,"status":"error","message":"Insufficient balance","suggestion":"Please top up your balance"}`, "tripo: the balance is too low (HTTP 403): Insufficient balance [2010]; Please top up your balance"},
		{http.StatusBadRequest, nil, `{"code":2008,"message":"The input is rejected due to violation of content policy"}`, "the input was rejected by the content policy"},
		{http.StatusTooManyRequests, nil, `{"code":2000,"message":"You have exceeded the limit of generation"}`, "the concurrency limit is reached"},
		{http.StatusOK, nil, `{"code":2015,"message":"The version has been deprecated, please try higher version"}`, "the model version is retired"},
		{-1, nil, "", "may have reached Tripo and created a task anyway: check the frozen credits with kiln tripo balance"},
	} {
		t.Run(fmt.Sprint(c.status), func(t *testing.T) {
			r := newTripoRig(t)
			t.Chdir(t.TempDir())
			r.createStatus, r.createBody, r.createHeader = c.status, c.body, c.header
			var doc clicore.TripoResult
			if code := r.RunJSON(&doc, "tripo", "text", "a lamp"); code != clicore.ExitFailed || !strings.Contains(doc.Error, c.want) || doc.NeedsKey != nil {
				t.Errorf("exit %d: %+v", code, doc)
			}
			if n := r.Count("POST /v3/generation/"); n != 1 {
				t.Errorf("task creation sent %d times", n)
			}
		})
	}
}

func TestTripoKey(t *testing.T) {
	r := newTripoRig(t)
	t.Chdir(t.TempDir())
	delete(r.env, "KILN_TRIPO_API_KEY")
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "text", "a lamp"); code != clicore.ExitFailed || doc.NeedsKey == nil || doc.NeedsKey.Command != "kiln tripo login" ||
		doc.NeedsKey.KeyPage != "https://developers.tripo3d.ai/en/keys" || len(r.reqs) != 0 {
		t.Errorf("exit %d: %+v, %v", code, doc, r.reqs)
	}
	r.env["TRIPO_API_KEY"] = "tsk_wrong-key-0000000"
	if code := r.RunJSON(&doc, "tripo", "balance"); code != clicore.ExitFailed || !strings.Contains(doc.Error, "the key was refused (HTTP 401)") || strings.Contains(r.out.String(), "tsk_wrong") {
		t.Errorf("exit %d: %+v", code, doc)
	}
}

func TestTripoDryRunAndRegions(t *testing.T) {
	r := newTripoRig(t)
	delete(r.env, "KILN_TRIPO_BASE_URL")
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "text", "a lamp", "-dry-run", "-region", "cn", "-quad", "-model", gen.TripoP2, "-face-limit", "5000"); code != clicore.ExitOK || !doc.DryRun || doc.Request == nil || doc.Region != "cn" {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	body, _ := doc.Request.Body.(map[string]any)
	if doc.Request.URL != "https://openapi.tripo3d.com/v3/generation/text-to-model" || doc.Request.Authorization != gen.KeyNotRead || body["quad"] != true || body["model"] != gen.TripoP2 {
		t.Errorf("request = %+v", doc.Request)
	}
	r.env["TRIPO_REGION"] = "cn"
	if r.RunJSON(&doc, "tripo", "text", "a lamp", "-dry-run", "-region", "ov"); doc.Request.URL != "https://openapi.tripo3d.ai/v3/generation/text-to-model" {
		t.Errorf("-region ov: %s", doc.Request.URL)
	}
	if r.RunJSON(&doc, "tripo", "text", "a lamp", "-dry-run"); doc.Region != "cn" {
		t.Errorf("TRIPO_REGION: %s", doc.Region)
	}
	if len(r.reqs) != 0 {
		t.Errorf("dry runs sent %v", r.reqs)
	}
}

func TestTripoRefusesWhatTheAPIWould(t *testing.T) {
	r := newTripoRig(t)
	for _, args := range [][]string{
		{"text"},
		{"text", strings.Repeat("x", 1025)},
		{"text", "a", "-negative", strings.Repeat("x", 256)},
		{"text", "a", "-model", "v2.5-20250123"},
		{"text", "a", "-model", gen.TripoP1, "-geometry-quality", "detailed"},
		{"text", "a", "-model", gen.TripoP1, "-quad"},
		{"text", "a", "-model", gen.TripoP1, "-face-limit", "30000"},
		{"text", "a", "-smart-low-poly", "-face-limit", "30000"},
		{"text", "a", "-texture-quality", "ultra"},
		{"text", "a", "-texture=false", "-pbr"},
		{"text", "a", "-autofix"},
		{"text", "a", "-region", "eu"},
		{"text", "a", "-o", "a.obj"},
		{"image", "a.png", "-negative", "x"},
		{"multiview", "a.png", "b.png", "-image-seed", "1"},
		{"task"},
		{"balance", "x"},
		{"login", "tsk_inline"},
		{"nope"},
	} {
		if code, _, _ := r.Run(append([]string{"tripo"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if len(r.reqs) != 0 {
		t.Errorf("refused runs sent %v", r.reqs)
	}
}

func TestTripoQuadFBXKeepsItsFormat(t *testing.T) {
	r := newTripoRig(t)
	t.Chdir(t.TempDir())
	r.model = append([]byte("Kaydara FBX Binary  \x00\x1a\x00"), make([]byte, 64)...)
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "text", "a crate", "-quad", "-o", "crate.glb"); code != clicore.ExitOK || doc.Output == nil || doc.Output.Path != "crate.fbx" || doc.Mesh != nil {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if _, err := os.Stat("crate.fbx.gen.yaml"); err != nil {
		t.Error(err)
	}
}

func TestTripoLoginInTheBrowser(t *testing.T) {
	r := newTripoRig(t)
	approved := [2]any{http.StatusOK, `{"code":0,"data":{"status":"approved","apikey":"` + tripoDeviceKey + `","name":"kiln"}}`}
	r.device = [][2]any{{http.StatusOK, `{"code":0,"data":{"status":"pending"}}`}, {http.StatusTooManyRequests, `{"code":4291,"message":"slow down"}`}, approved}
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "login", "-region", "cn"); code != clicore.ExitOK || doc.Login == nil || doc.Login.Status != gen.TripoApproved || doc.Login.UserCode != "ABCD-EFGH" || doc.Region != "cn" {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	// The console's /en link is moved to the region's locale.
	if doc.Login.VerificationURL != "https://developers.tripo3d.ai/zh/cli/device?user_code=ABCD-EFGH" || doc.Login.Masked != assets.Mask(tripoDeviceKey) {
		t.Errorf("login = %+v", doc.Login)
	}
	name, _ := r.body("/cli/device/code", 0)["name"].(string)
	if !strings.HasPrefix(name, "kiln - ") || len(name) > 32 {
		t.Errorf("key name %q", name)
	}
	if fmt.Sprint(r.sleeps) != "[5s 5s 10s]" {
		t.Errorf("polled after %v; slow_down should add 5s", r.sleeps)
	}
	delete(r.env, "KILN_TRIPO_API_KEY")
	st := &gen.Settings{Creds: &assets.Credentials{Getenv: func(k string) string { return r.env[k] }, ConfigDir: r.config}, Getenv: func(k string) string { return r.env[k] }}
	if k, _ := st.Key(gen.LookupProvider(gen.Tripo)); k != tripoDeviceKey {
		t.Error("the approved key was not stored")
	}
	if region, from, _ := st.TripoRegion(); region != "cn" || from != "config" {
		t.Errorf("stored region %s from %s", region, from)
	}
	if again := st.TripoKeyName("host"); again != st.TripoKeyName("host") || !strings.HasPrefix(again, "kiln - host ") {
		t.Errorf("key name %q is not stable", again)
	}
	r.noSecrets(r.config)
}

func TestTripoLoginOutcomes(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer [2]any
		status string
		err    string
	}{
		{"denied", [2]any{http.StatusBadRequest, `{"code":4292,"message":"denied"}`}, gen.TripoDenied, "denied"},
		{"expired", [2]any{http.StatusBadRequest, `{"code":4290,"message":"expired"}`}, gen.TripoExpired, "expired"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newTripoRig(t)
			r.device = [][2]any{c.answer}
			var doc clicore.TripoResult
			if code := r.RunJSON(&doc, "tripo", "login"); code != clicore.ExitFailed || doc.Login.Status != c.status || !strings.Contains(doc.Error, c.err) || doc.Login.Masked != "" {
				t.Errorf("exit %d: %+v", code, doc)
			}
		})
	}
	t.Run("not deployed", func(t *testing.T) {
		r := newTripoRig(t)
		r.deviceCode = http.StatusNotFound
		var doc clicore.TripoResult
		if code := r.RunJSON(&doc, "tripo", "login"); code != clicore.ExitFailed || doc.Login.Status != "unavailable" || !strings.Contains(doc.Error, "kiln tripo login -key") || !strings.Contains(doc.Error, "https://developers.tripo3d.ai/en/keys") {
			t.Errorf("exit %d: %+v", code, doc)
		}
	})
}

func TestTripoLoginNoWaitResumes(t *testing.T) {
	r := newTripoRig(t)
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "login", "-no-wait"); code != clicore.ExitOK || doc.Login.Status != gen.TripoPending || r.Count("POST /cli/device/token") != 0 {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if code := r.RunJSON(&doc, "tripo", "login", "-no-wait"); code != clicore.ExitOK || doc.Login.Status != gen.TripoPending || r.Count("POST /cli/device/code") != 1 || r.Count("POST /cli/device/token") != 1 {
		t.Fatalf("second -no-wait exit %d: %+v", code, doc)
	}
	r.device = [][2]any{{http.StatusOK, `{"code":0,"data":{"status":"approved","apikey":"` + tripoDeviceKey + `"}}`}}
	if code := r.RunJSON(&doc, "tripo", "login"); code != clicore.ExitOK || doc.Login.Status != gen.TripoApproved || r.Count("POST /cli/device/code") != 1 {
		t.Fatalf("resume exit %d: %+v", code, doc)
	}
	if _, err := os.Stat(filepath.Join(r.config, "tripo-login.json")); err == nil {
		t.Error("the redeemed sign-in is still kept")
	}
	r.noSecrets(r.config)
}

func TestTripoLoginKeyAndLogout(t *testing.T) {
	r := newTripoRig(t)
	delete(r.env, "KILN_TRIPO_API_KEY")
	r.stdin = "tsk_pasted-secret-key-555\n"
	var doc clicore.TripoResult
	if code := r.RunJSON(&doc, "tripo", "login", "-key", "-region", "cn"); code != clicore.ExitOK || doc.Login.Status != "stored" || doc.Login.KeyPage != "https://developers.tripo3d.com/zh/keys" {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if strings.Contains(r.out.String(), "tsk_pasted-secret") {
		t.Error("the pasted key is printed")
	}
	r.stdin = ""
	var lo clicore.TripoResult
	if code := r.RunJSON(&lo, "tripo", "logout"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, lo)
	}
	if code := r.RunJSON(&doc, "tripo", "balance"); code != clicore.ExitFailed || doc.NeedsKey == nil || doc.Region != "ov" {
		t.Errorf("after logout exit %d: %+v", code, doc)
	}
}
