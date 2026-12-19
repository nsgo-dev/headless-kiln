package clitest4

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"io"
	"io/fs"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/zalando/go-keyring"
)

// genRig runs kiln gen and kiln character against a fake OpenAI-compatible images API and a fake TokenHub in one server, with a private cache, config and environment.
type genRig struct {
	t      *testing.T
	Srv    *httptest.Server `json:"-" yaml:"-" xml:"-"`
	mu     sync.Mutex
	Paths  []string          `json:"-" yaml:"-" xml:"-"`
	Env    map[string]string `json:"-" yaml:"-" xml:"-"`
	config string
	cache  string
	Term   *clitest1.FakeTerm `json:"-" yaml:"-" xml:"-"`
	Glb    []byte             `json:"-" yaml:"-" xml:"-"`
	// states are the job states the query endpoint answers in turn.
	States  []string `json:"-" yaml:"-" xml:"-"`
	Polls   int      `json:"-" yaml:"-" xml:"-"`
	Uploads []string
	Out     strings.Builder
	// ffmpeg makes ffmpeg look installed.
	Ffmpeg bool `json:"-" yaml:"-" xml:"-"`
}

func NewGenRig(t *testing.T) *genRig {
	keyring.MockInit()
	glb, err := os.ReadFile(filepath.Join("testdata", "assets-tiny.glb"))
	if err != nil {
		t.Fatal(err)
	}
	r := &genRig{t: t, config: filepath.Join(t.TempDir(), "kiln"), cache: t.TempDir(), Term: &clitest1.FakeTerm{}, Glb: glb, States: []string{"queued", "in_progress", "completed"}}
	front, other := clitest1.GenPNG(t, color.RGBA{200, 60, 60, 255}), clitest1.GenPNG(t, color.RGBA{60, 60, 200, 255})
	r.Srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.Paths = append(r.Paths, req.URL.Path)
		r.mu.Unlock()
		if req.URL.Path != "/files/model.glb" && req.Header.Get("Authorization") != "Bearer "+clitest1.GenKey {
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
			st := r.States[min(r.Polls, len(r.States)-1)]
			r.Polls++
			r.mu.Unlock()
			resp := map[string]any{"status": st}
			if st == "completed" {
				resp["data"] = []map[string]string{{"type": "glb", "url": r.Srv.URL + "/files/model.glb?sign=s3cr3t"}}
			}
			_ = json.NewEncoder(w).Encode(resp)
		case "/files/model.glb":
			_, _ = w.Write(r.Glb)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.Srv.Close)
	r.Env = map[string]string{
		"KILN_OPENAI_API_KEY": clitest1.GenKey, "KILN_HUNYUAN_API_KEY": clitest1.GenKey,
		"KILN_OPENAI_BASE_URL": r.Srv.URL, "KILN_HUNYUAN_BASE_URL": r.Srv.URL,
	}
	return r
}

func (r *genRig) Count(path string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, p := range r.Paths {
		if path == "" || p == path {
			n++
		}
	}
	return n
}

func (r *genRig) Run(args ...string) (int, string, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	a := &cliassemble2.App{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut,
		AssetsCreds: &assets.Credentials{Getenv: func(k string) string { return r.Env[k] }, ConfigDir: r.config},
		AssetsTerm:  r.Term.Term(r.Env),
		Clock:       func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) },
		GenClient:   &gen.Client{HTTP: http.DefaultClient, Sleep: func(context.Context, time.Duration) error { return nil }},
		GenCache:    &gen.Cache{Dir: r.cache},
		GenUpload: func(ctx context.Context, line string) ([]byte, error) {
			r.Uploads = append(r.Uploads, line)
			return []byte("https://host.example/" + filepath.Base(strings.Trim(strings.Fields(line)[1], "'")) + "\n"), nil
		},
		LookPath: func(string) (string, error) {
			if r.Ffmpeg {
				return "/usr/bin/ffmpeg", nil
			}
			return "", os.ErrNotExist
		},
	}
	code := cliassetgraph.InternalRun(args, a)
	r.Out.WriteString(out.String() + errOut.String())
	return code, out.String(), errOut.String()
}

func (r *genRig) RunJSON(v any, args ...string) int {
	r.t.Helper()
	code, stdout, stderr := r.Run(append(args, "-json")...)
	if err := json.Unmarshal([]byte(stdout), v); err != nil {
		r.t.Fatalf("stdout is not one JSON document: %v\n%s\nstderr: %s", err, stdout, stderr)
	}
	return code
}

// noKey fails when the key shows in kiln's output or any file under dirs.
func (r *genRig) NoKey(dirs ...string) {
	r.t.Helper()
	if strings.Contains(r.Out.String(), clitest1.GenKey) {
		r.t.Errorf("the key appears in kiln's output")
	}
	for _, d := range append(dirs, r.cache) {
		_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(clitest1.GenKey)) {
					r.t.Errorf("the key is written to %s", p)
				}
			}
			return nil
		})
	}
}
