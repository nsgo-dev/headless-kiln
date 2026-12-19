package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/tooling/credits"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets/assetstest"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/zalando/go-keyring"
)

const (
	knifeID   = "94db219c315742909fee67deeeacae15"
	fishPath  = "/2e6df40d-305c-4ebe-b61a-dcb2df03fb03.glb"
	secretKey = "pp-secret-key-7f3a9c"
)

// fakeTerm is a scripted terminal: answers feed the yes/no questions, secrets feed hidden reads, and opened records the browser.
type fakeTerm struct {
	tty      bool
	answers  []string
	secrets  []string
	asked    int
	opened   []string
	openFail bool
}

func (f *fakeTerm) term(env map[string]string) *assetsTerm {
	pop := func(q *[]string) (string, error) {
		if len(*q) == 0 {
			return "", errors.New("EOF")
		}
		s := (*q)[0]
		*q = (*q)[1:]
		return s, nil
	}
	return &assetsTerm{
		isTTY:      func() bool { return f.tty },
		readLine:   func() (string, error) { f.asked++; return pop(&f.answers) },
		readSecret: func() (string, error) { return pop(&f.secrets) },
		open: func(u string) error {
			f.opened = append(f.opened, u)
			if f.openFail {
				return errors.New("no browser")
			}
			return nil
		},
		getenv: func(k string) string { return env[k] },
	}
}

// assetsRig runs kiln assets against recorded responses with a private cache, config directory and environment.
type assetsRig struct {
	t      *testing.T
	srv    *assetstest.Server
	cache  string
	config string
	env    map[string]string
	term   *fakeTerm
	// out collects everything kiln printed, to check that no key leaks.
	out strings.Builder
}

func newAssetsRig(t *testing.T) *assetsRig {
	keyring.MockInit()
	r := &assetsRig{t: t, srv: assetstest.New(t, filepath.Join("..", "assets", "testdata")), cache: t.TempDir(), config: filepath.Join(t.TempDir(), "kiln"), env: map[string]string{}, term: &fakeTerm{}}
	// Poly Pizza checks a key with a one-result search.
	r.srv.Routes["/polypizza/search/cube"] = "polypizza_search_dog.json"
	return r
}

func (r *assetsRig) run(args ...string) (int, string, string) {
	r.t.Helper()
	c := r.srv.Client(r.cache, nil)
	c.Key = nil
	var out, errOut bytes.Buffer
	a := &app{
		stdin: strings.NewReader(""), stdout: &out, stderr: &errOut,
		assetsClient: c,
		assetsCreds:  &assets.Credentials{Getenv: func(k string) string { return r.env[k] }, ConfigDir: r.config},
		assetsTerm:   r.term.term(r.env),
		clock:        func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) },
	}
	code := run(append([]string{"assets"}, args...), a)
	r.out.WriteString(out.String() + errOut.String())
	return code, out.String(), errOut.String()
}

func (r *assetsRig) runJSON(v any, args ...string) int {
	r.t.Helper()
	code, stdout, _ := r.run(append([]string{"-json"}, args...)...)
	decodeOne(r.t, stdout, v)
	return code
}

// noKeyAnywhere fails if the key appears in kiln's output or in any file under the dirs.
func (r *assetsRig) noKeyAnywhere(key string, dirs ...string) {
	r.t.Helper()
	if strings.Contains(r.out.String(), key) {
		r.t.Errorf("the key appears in kiln's output:\n%s", r.out.String())
	}
	for _, d := range append(dirs, r.cache) {
		_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(key)) {
					r.t.Errorf("the key is written to %s", p)
				}
			}
			return nil
		})
	}
}

func TestAssetsGetImportRoundTrip(t *testing.T) {
	r := newAssetsRig(t)
	glb, err := os.ReadFile(filepath.Join("testdata", "assets-tiny.glb"))
	if err != nil {
		t.Fatal(err)
	}
	r.srv.Bodies["/hf/allenai/objaverse/resolve/main/glbs/000-000/"+knifeID+".glb"] = glb
	var found assetsSearchResult
	if code := r.runJSON(&found, "search", "knife", "-source", "objaverse"); code != ExitOK || len(found.Assets) != 1 || found.Assets[0].Ref() != "objaverse:"+knifeID {
		t.Fatalf("search: %d %+v", code, found)
	}
	dir := filepath.Join(t.TempDir(), "assets", "knife")
	var got assetsGetResult
	if code := r.runJSON(&got, "get", "objaverse:"+knifeID, "-o", dir); code != ExitOK || !got.OK || got.Verified || len(got.Warnings) != 0 {
		t.Fatalf("get: %d %+v", code, got)
	}
	if got.Model != filepath.Join(dir, knifeID+".glb") || got.Asset.License != assets.CCBY || !strings.Contains(got.Asset.Attribution, "kinektik") {
		t.Errorf("get result %+v", got)
	}
	sc, err := assets.ReadSidecar(dir)
	if err != nil || sc.Retrieved != "2026-12-09T12:00:00Z" || len(sc.Files) != 1 || sc.Files[0].Size != int64(len(glb)) {
		t.Fatalf("sidecar %+v %v", sc, err)
	}
	scenePath := filepath.Join(filepath.Dir(dir), "knife.scene.yaml")
	var imp importResult
	code, stdout, stderr := runCapture(t, "import", "-json", "-o", scenePath, got.Model)
	if code != ExitOK {
		t.Fatalf("import: %d %s %s", code, stdout, stderr)
	}
	decodeOne(t, stdout, &imp)
	if _, err := os.Stat(scenePath); err != nil {
		t.Fatalf("no scene: %v", err)
	}
	before := len(r.srv.Requests)
	var again assetsGetResult
	if code := r.runJSON(&again, "get", "objaverse:"+knifeID, "-o", dir); code != ExitOK || !again.Verified || len(r.srv.Requests) != before {
		t.Errorf("a second get re-downloaded: %d %+v, %d new requests", code, again, len(r.srv.Requests)-before)
	}
	if err := os.WriteFile(got.Model, []byte("damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	var fixed assetsGetResult
	if code := r.runJSON(&fixed, "get", "objaverse:"+knifeID, "-o", dir); code != ExitOK || fixed.Verified || len(fixed.Warnings) != 1 {
		t.Errorf("a damaged file was not downloaded again: %d %+v", code, fixed)
	}
	if b, _ := os.ReadFile(got.Model); !bytes.Equal(b, glb) {
		t.Error("the damaged file was not replaced")
	}
}

// triangleGLTF is a one-triangle glTF whose buffer is the file named bin.
func triangleGLTF(bin string) (gltf, data []byte) {
	var buf bytes.Buffer
	for _, f := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		_ = binary.Write(&buf, binary.LittleEndian, math.Float32bits(f))
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}}}}},
		"buffers":     []any{map[string]any{"uri": bin, "byteLength": buf.Len()}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": buf.Len()}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}}},
	}
	gltf, _ = json.Marshal(doc)
	return gltf, buf.Bytes()
}

func TestAssetsGetConvertsGLTFToGLB(t *testing.T) {
	r := newAssetsRig(t)
	gltf, bin := triangleGLTF("ArmChair_01.bin")
	r.srv.Bodies["/file/ph-assets/Models/gltf/1k/ArmChair_01/ArmChair_01_1k.gltf"] = gltf
	r.srv.Bodies["/file/ph-assets/Models/gltf/4k/ArmChair_01/ArmChair_01.bin"] = bin
	for _, m := range []string{"arm", "diff", "nor_gl"} {
		r.srv.Bodies["/file/ph-assets/Models/jpg/1k/ArmChair_01/Armchair_01_"+m+"_1k.jpg"] = []byte(m)
	}
	dir := filepath.Join(t.TempDir(), "chair")
	var got assetsGetResult
	if code := r.runJSON(&got, "get", "polyhaven:ArmChair_01", "-o", dir); code != ExitOK || len(got.Warnings) != 0 {
		t.Fatalf("get: %d %+v", code, got)
	}
	if got.Model != filepath.Join(dir, "ArmChair_01.glb") || len(got.Files) != 6 {
		t.Errorf("model %s, files %+v", got.Model, got.Files)
	}
	if b, err := os.ReadFile(got.Model); err != nil || !bytes.HasPrefix(b, []byte("glTF")) {
		t.Errorf("not a .glb: %v", err)
	}
	assertAssetCredited(t, got, "chair")
	keptDir := filepath.Join(t.TempDir(), "gltf")
	var kept assetsGetResult
	if code := r.runJSON(&kept, "get", "polyhaven:ArmChair_01", "-o", keptDir, "-format", "gltf"); code != ExitOK || filepath.Ext(kept.Model) != ".gltf" {
		t.Errorf("-format gltf: %d %+v", code, kept)
	}
	assertAssetCredited(t, kept, "gltf")
}

// assertAssetCredited checks, with NSGo Game's own credits.Collect that go tool game release runs, that every file of the asset get downloaded into got.Dir has a credit naming its author, licence and page, both as a model target and as a folder the asset manifest lists.
func assertAssetCredited(t *testing.T, got assetsGetResult, folder string) {
	t.Helper()
	if len(got.Credits) != len(got.Files)+1 {
		t.Errorf("%d credit sidecars for %d files and kiln-asset.yaml", len(got.Credits), len(got.Files))
	}
	root := filepath.Dir(got.Dir)
	model := path.Join(folder, filepath.Base(got.Model))
	entries, err := credits.Collect(root, &project.Assets{
		Models:   []project.ModelTarget{{In: model, Out: "out/model.glb"}},
		Manifest: &project.ManifestTarget{In: folder, Out: "out/assets.go"},
	})
	if err != nil {
		t.Fatalf("credits.Collect: %v", err)
	}
	for _, e := range entries {
		if e.Credit.Author != got.Asset.Author || e.Credit.License != got.Asset.License || e.Credit.Source != got.Asset.Page || e.Credit.Notice != got.Asset.Attribution {
			t.Errorf("%s credit %+v, want %s, %s, %s and the attribution line", e.Asset, e.Credit, got.Asset.Author, got.Asset.License, got.Asset.Page)
		}
	}
	if len(entries) == 0 {
		t.Error("credits.Collect found no assets")
	}
}

func TestAssetsHDRISky(t *testing.T) {
	r := newAssetsRig(t)
	r.srv.Bodies["/file/ph-assets/HDRIs/hdr/1k/abandoned_bakery_1k.hdr"] = []byte("#?RADIANCE\n")
	dir := filepath.Join(t.TempDir(), "sky")
	code, stdout, _ := r.run("get", "polyhaven:abandoned_bakery", "-o", dir)
	if code != ExitOK || !strings.Contains(stdout, "kind: hdr") || !strings.Contains(stdout, "abandoned_bakery_1k.hdr") {
		t.Errorf("%d\n%s", code, stdout)
	}
}

func TestAssetsKeyedRunsNeverShowTheKey(t *testing.T) {
	r := newAssetsRig(t)
	r.term.answers = []string{secretKey}
	code, stdout, stderr := r.run("key", "set", "polypizza")
	if code != ExitOK || !strings.Contains(stderr, "Get a Poly Pizza key at https://poly.pizza/settings/api") || !strings.Contains(stderr, "Poly Pizza accepted the key") {
		t.Fatalf("key set: %d %s %s", code, stdout, stderr)
	}
	if len(r.term.opened) != 0 {
		t.Error("a browser opened for a key read from stdin")
	}
	if ck := r.srv.Seen("/polypizza/search/cube"); len(ck) != 1 || ck[0].Header.Get("x-auth-token") != secretKey {
		t.Errorf("the key was not checked: %+v", ck)
	}
	var list keyListResult
	if r.runJSON(&list, "key", "list"); len(list.Keys) != 3 || !list.Keys[1].Set || list.Keys[1].Masked != "****3a9c" {
		t.Errorf("key list %+v", list.Keys)
	}
	if _, stdout, _ := r.run("key", "list"); !strings.Contains(stdout, "****3a9c from keychain") {
		t.Errorf("key list:\n%s", stdout)
	}
	r.srv.Bodies[fishPath] = []byte("not a model")
	var found assetsSearchResult
	if r.runJSON(&found, "search", "dog", "-source", "polypizza"); len(found.Assets) != 3 || len(found.NeedsKey) != 0 {
		t.Errorf("search with the stored key: %+v", found)
	}
	dir := filepath.Join(t.TempDir(), "fish")
	var got assetsGetResult
	if r.runJSON(&got, "get", "polypizza:52s3JpUSjmX", "-o", dir); !got.OK || got.Asset.License != "CC-BY-3.0" {
		t.Errorf("get %+v", got)
	}
	var srcs sourcesResult
	r.runJSON(&srcs, "sources")
	r.run("sources")
	r.srv.Fail["/polypizza/search/fail"] = []int{500, 500, 500, 500}
	r.run("search", "fail", "-source", "polypizza")
	r.noKeyAnywhere(secretKey, dir, r.config)
	if code, _, _ := r.run("key", "remove", "polypizza"); code != ExitOK {
		t.Error("key remove failed")
	}
	if code, _, _ := r.run("key", "set", "polypizza", secretKey); code != ExitUsage {
		t.Errorf("a key on the command line was accepted: %d", code)
	}
}

func TestAssetsKeySetRefusesRejectedKey(t *testing.T) {
	r := newAssetsRig(t)
	r.srv.Fail["/polypizza/search/cube"] = []int{401}
	r.term.answers = []string{secretKey}
	var res result
	if code := r.runJSON(&res, "key", "set", "polypizza"); code == ExitOK || !strings.Contains(res.Error, "refused") {
		t.Errorf("%d %+v", code, res)
	}
	if k := (&assets.Credentials{Getenv: func(string) string { return "" }, ConfigDir: r.config}).Key("polypizza"); k != "" {
		t.Error("a refused key was saved")
	}
}

func TestAssetsKeySetBrowser(t *testing.T) {
	for _, c := range []struct {
		name    string
		tty     bool
		env     map[string]string
		args    []string
		answers []string
		opened  bool
	}{
		{"asks and opens", true, nil, nil, []string{""}, true},
		{"asks, declined", true, nil, nil, []string{"n"}, false},
		{"-open", true, nil, []string{"-open"}, nil, true},
		{"-no-open", true, nil, []string{"-no-open"}, nil, false},
		{"no terminal", false, nil, []string{"-open"}, []string{secretKey}, false},
		{"CI", true, map[string]string{"CI": "true"}, []string{"-open"}, []string{secretKey}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newAssetsRig(t)
			r.term.tty = c.tty
			r.term.answers = c.answers
			r.term.secrets = []string{secretKey}
			for k, v := range c.env {
				r.env[k] = v
			}
			code, _, stderr := r.run(append([]string{"key", "set", "polypizza"}, c.args...)...)
			if code != ExitOK {
				t.Fatalf("%d %s", code, stderr)
			}
			if opened := len(r.term.opened) == 1 && r.term.opened[0] == "https://poly.pizza/settings/api"; opened != c.opened {
				t.Errorf("opened %v, want %v", r.term.opened, c.opened)
			}
			if !strings.Contains(stderr, "https://poly.pizza/settings/api") {
				t.Errorf("no key page in:\n%s", stderr)
			}
			r.noKeyAnywhere(secretKey, r.config)
		})
	}
	t.Run("opener fails", func(t *testing.T) {
		r := newAssetsRig(t)
		r.term.tty, r.term.openFail, r.term.secrets = true, true, []string{secretKey}
		if code, _, stderr := r.run("key", "set", "polypizza", "-open"); code != ExitOK || !strings.Contains(stderr, "open the link above") {
			t.Errorf("%d %s", code, stderr)
		}
	})
}

func TestAssetsUnderMCPNeverTouchKeys(t *testing.T) {
	r := newAssetsRig(t)
	r.env[mcpEnv] = "1"
	r.term.tty = true
	r.term.secrets = []string{secretKey}
	for _, args := range [][]string{{"key", "set", "polypizza", "-open"}, {"key", "list"}, {"key", "remove", "polypizza"}, {"setup"}} {
		if code, _, stderr := r.run(args...); code == ExitOK || !strings.Contains(stderr, "kiln mcp") {
			t.Errorf("%v under kiln mcp: %d %s", args, code, stderr)
		}
	}
	var found assetsSearchResult
	r.runJSON(&found, "search", "dog", "-source", "polypizza")
	if len(found.NeedsKey) != 1 || found.NeedsKey[0].Command != "kiln assets key set polypizza" || found.NeedsKey[0].KeyPage != "https://poly.pizza/settings/api" {
		t.Errorf("needsKey %+v", found.NeedsKey)
	}
	r.run("search", "dog", "-source", "polypizza")
	if r.term.asked != 0 || len(r.term.opened) != 0 {
		t.Errorf("kiln mcp prompted %d times and opened %v", r.term.asked, r.term.opened)
	}
}

func TestAssetsOffersKeyJustInTime(t *testing.T) {
	t.Run("accept", func(t *testing.T) {
		r := newAssetsRig(t)
		r.term.tty = true
		r.term.answers = []string{"", "n"} // set it up: yes; open the browser: no
		r.term.secrets = []string{secretKey}
		code, stdout, stderr := r.run("search", "dog", "-source", "polypizza")
		if code != ExitOK || !strings.Contains(stderr, "Poly Pizza needs a free API key (adds ") || !strings.Contains(stdout, "polypizza:52s3JpUSjmX") {
			t.Errorf("%d\n%s\n%s", code, stdout, stderr)
		}
		r.noKeyAnywhere(secretKey, r.config)
	})
	t.Run("decline is remembered", func(t *testing.T) {
		r := newAssetsRig(t)
		r.term.tty = true
		r.term.answers = []string{"n"}
		_, _, stderr := r.run("get", "polypizza:52s3JpUSjmX", "-o", t.TempDir())
		if !strings.Contains(stderr, "will not ask again") || r.term.asked != 1 {
			t.Fatalf("asked %d:\n%s", r.term.asked, stderr)
		}
		code, _, stderr := r.run("search", "dog", "-source", "polypizza")
		if r.term.asked != 1 || code == ExitOK || !strings.Contains(stderr, "run kiln assets key set polypizza") {
			t.Errorf("asked again (%d) or no hint: %d\n%s", r.term.asked, code, stderr)
		}
	})
	t.Run("non-interactive", func(t *testing.T) {
		for name, setup := range map[string]func(r *assetsRig) []string{
			"json":        func(r *assetsRig) []string { r.term.tty = true; return []string{"-json"} },
			"no terminal": func(r *assetsRig) []string { return nil },
			"CI":          func(r *assetsRig) []string { r.term.tty = true; r.env["CI"] = "1"; return nil },
		} {
			r := newAssetsRig(t)
			args := setup(r)
			r.run(append(args, "search", "skull", "-source", "smithsonian")...)
			r.run(append(args, "get", "smithsonian:ld1-1643414915206-1643414943973-1", "-o", t.TempDir())...)
			if r.term.asked != 0 || len(r.term.opened) != 0 {
				t.Errorf("%s: prompted %d times, opened %v", name, r.term.asked, r.term.opened)
			}
		}
		r := newAssetsRig(t)
		var got assetsGetResult
		if code := r.runJSON(&got, "get", "smithsonian:ld1-1643414915206-1643414943973-1", "-o", t.TempDir()); code == ExitOK || len(got.NeedsKey) != 1 || got.NeedsKey[0].KeyPage != "https://api.data.gov/signup/" {
			t.Errorf("get without a key: %d %+v", code, got)
		}
	})
	t.Run("all skips keyed sources", func(t *testing.T) {
		r := newAssetsRig(t)
		var found assetsSearchResult
		r.runJSON(&found, "search", "mug", "-limit", "3")
		var names []string
		for _, n := range found.NeedsKey {
			names = append(names, n.Source)
		}
		if strings.Join(names, ",") != "polypizza,smithsonian" || len(found.Assets) != 3 {
			t.Errorf("needsKey %v, %d assets", names, len(found.Assets))
		}
		if len(r.srv.Seen("/polypizza/"))+len(r.srv.Seen("/smithsonian/")) != 0 {
			t.Error("keyed sources were queried without keys")
		}
	})
}

func TestAssetsSetup(t *testing.T) {
	r := newAssetsRig(t)
	if code, _, _ := r.run("setup"); code != ExitUsage {
		t.Errorf("setup without a terminal: %d", code)
	}
	r.term.tty = true
	r.env["SKETCHFAB_API_TOKEN"] = "sf-env-token-123456"
	r.term.answers = []string{"", "n", "n"} // Poly Pizza: yes, no browser; Smithsonian: no
	r.term.secrets = []string{secretKey}
	code, _, stderr := r.run("setup")
	if code != ExitOK || !strings.Contains(stderr, "****3456 from env") || !strings.Contains(stderr, "Saved polypizza key") || strings.Contains(stderr, "Saved smithsonian") {
		t.Errorf("%d\n%s", code, stderr)
	}
	r.noKeyAnywhere(secretKey, r.config)
	r.noKeyAnywhere("sf-env-token-123456", r.config)
}

func TestAssetsSourcesListsKeyPages(t *testing.T) {
	r := newAssetsRig(t)
	var doc sourcesResult
	r.runJSON(&doc, "sources")
	if len(doc.Sources) != len(assets.Sources()) {
		t.Fatalf("%d sources", len(doc.Sources))
	}
	for _, s := range doc.Sources {
		if !strings.HasPrefix(s.Terms, "https://") || s.KeyEnv != "" && !strings.HasPrefix(s.KeyPage, "https://") {
			t.Errorf("%+v", s)
		}
	}
	_, stdout, _ := r.run("sources")
	for _, want := range []string{"https://sketchfab.com/settings/password", "https://poly.pizza/settings/api", "https://api.data.gov/signup/"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("sources lacks %s:\n%s", want, stdout)
		}
	}
}

func TestAssetsThumb(t *testing.T) {
	r := newAssetsRig(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	r.srv.Bodies["/asset_img/thumbs/ArmChair_01.png"] = buf.Bytes()
	out := filepath.Join(t.TempDir(), "chair.png")
	if code, stdout, stderr := r.run("thumb", "polyhaven:ArmChair_01", "-o", out); code != ExitOK {
		t.Fatalf("%d %s %s", code, stdout, stderr)
	}
	if img := readPNG(t, out); img.Bounds().Dx() != 4 {
		t.Errorf("thumb %v", img.Bounds())
	}
	if q := r.srv.Seen("/asset_img/thumbs/"); len(q) != 1 || q[0].Query.Get("format") != "png" {
		t.Errorf("thumb requests %+v", q)
	}
}

// TestSkyForHDRI checks which downloaded panoramas become an hdr sky: Radiance .hdr and readable OpenEXR, but not an OpenEXR the sky cannot decode or another format.
func TestSkyForHDRI(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.exr")
	img := &mediaexr.LinearImage{Width: 4, Height: 2, Pix: make([]float32, 4*2*4)}
	if err := mediaexr.WriteEXR(good, img); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.exr")
	if err := os.WriteFile(bad, []byte("not an exr"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, warn string
	}{
		{filepath.Join(dir, "sky.hdr"), ""},
		{good, ""},
		{bad, "cannot read this OpenEXR panorama"},
		{filepath.Join(dir, "sky.png"), "this HDRI is .png"},
	} {
		sky, warn := skyForHDRI(tc.path)
		if tc.warn == "" && (sky == nil || sky.HDR != filepath.ToSlash(tc.path) || warn != "") {
			t.Errorf("%s: sky %+v, warning %q; want an hdr sky", filepath.Base(tc.path), sky, warn)
		}
		if tc.warn != "" && (sky != nil || !strings.Contains(warn, tc.warn)) {
			t.Errorf("%s: sky %+v, warning %q; want a warning containing %q", filepath.Base(tc.path), sky, warn, tc.warn)
		}
	}
}
