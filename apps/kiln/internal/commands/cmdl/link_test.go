package cmdl

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink/assetlinktest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink/linkbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func runLink(t *testing.T, args ...string) (int, LinkResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"link", "-json"}, args...), bytes.NewReader(nil), &out, &errBuf)
	var doc LinkResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode %q: %v (stderr %s)", out.String(), err, errBuf.String())
	}
	return code, doc, errBuf.String()
}

// statuses maps each link file's base name to its status and reason.
func statuses(doc LinkResult) map[string]string {
	m := map[string]string{}
	for _, e := range doc.Links {
		m[filepath.Base(e.Link)] = strings.TrimSuffix(e.Status+" "+e.Reason, " ")
	}
	return m
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// linkMaterials returns each material of a built link by name: its base colour factor followed by its roughness.
func linkMaterials(t *testing.T, glb []byte) map[string][]float64 {
	t.Helper()
	js, _, err := mediatexpack.SplitGLB("", glb)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Materials []struct {
			Name string `json:"name"`
			PBR  struct {
				Base  []float64 `json:"baseColorFactor"`
				Rough float64   `json:"roughnessFactor"`
			} `json:"pbrMetallicRoughness"`
		} `json:"materials"`
	}
	if err := json.Unmarshal(js, &doc); err != nil {
		t.Fatal(err)
	}
	m := map[string][]float64{}
	for _, mat := range doc.Materials {
		m[mat.Name] = append(slices.Clone(mat.PBR.Base), mat.PBR.Rough)
	}
	return m
}

// TestLinkPropagatesSourceChangesIncrementally walks the issue's acceptance: two scenes' instances of one crate, each with its own overrides, plus a link of a link. A rerun rebuilds nothing; changing the source rebuilds every instance, which takes the change and keeps its overrides; editing one link rebuilds it and what links it; the outputs are the same bytes in another directory.
func TestLinkPropagatesSourceChangesIncrementally(t *testing.T) {
	build := func(dir string) {
		writeFile(t, filepath.Join(dir, "props", "crate.glb"), assetlinktest.Source(t, 0.3))
		writeFile(t, filepath.Join(dir, "levels", "dock", "crate_blue.link.yaml"), []byte("version: 1\nsource: ../../props/crate.glb\nmaterials:\n  - {slot: Paint, color: '#0000ff'}\n"))
		writeFile(t, filepath.Join(dir, "levels", "mine", "crate_rusty.link.yaml"), []byte("version: 1\nsource: ../../props/crate.glb\nvariant: rusty\nmorphs: {lid_open: 0.5}\ntransform: {pos: [2, 0, 0]}\n"))
		writeFile(t, filepath.Join(dir, "levels", "mine", "crate_rusty_big.link.yaml"), []byte("version: 1\nsource: crate_rusty.glb\ntransform: {scale: [3, 3, 3]}\n"))
	}
	dir := t.TempDir()
	build(dir)
	t.Chdir(dir)
	outputs := []string{"levels/dock/crate_blue.glb", "levels/mine/crate_rusty.glb", "levels/mine/crate_rusty_big.glb"}

	code, doc, stderr := runLink(t, ".")
	if code != ExitOK || doc.Built != 3 || doc.Failed != 0 {
		t.Fatalf("first build: exit %d %+v %s", code, doc, stderr)
	}
	want := map[string]string{"crate_blue.link.yaml": "built output-missing", "crate_rusty.link.yaml": "built output-missing", "crate_rusty_big.link.yaml": "built output-missing"}
	if got := statuses(doc); !mapsEqual(got, want) {
		t.Fatalf("first build: %v, want %v", got, want)
	}
	if doc.Links[2].Upstream != filepath.Join("levels", "mine", "crate_rusty.link.yaml") {
		t.Errorf("the link of a link names upstream %q", doc.Links[2].Upstream)
	}
	first := map[string][]byte{}
	for _, o := range outputs {
		first[o] = readFile(t, o)
	}

	code, doc, _ = runLink(t, ".")
	if code != ExitOK || doc.Built != 0 || doc.UpToDate != 3 {
		t.Fatalf("a rerun with nothing changed rebuilt: %+v", doc)
	}

	writeFile(t, filepath.Join("props", "crate.glb"), assetlinktest.Source(t, 0.8))
	code, doc, _ = runLink(t, "levels")
	want = map[string]string{"crate_blue.link.yaml": "built source-changed", "crate_rusty.link.yaml": "built source-changed", "crate_rusty_big.link.yaml": "built source-changed"}
	if got := statuses(doc); code != ExitOK || !mapsEqual(got, want) {
		t.Fatalf("after the source changed: %v, want %v", got, want)
	}
	for _, o := range outputs {
		mats := linkMaterials(t, readFile(t, o))
		if mats["Metal"][4] != 0.8 {
			t.Errorf("%s: Metal roughness %v, want the source's new 0.8", o, mats["Metal"][4])
		}
	}
	if blue := linkMaterials(t, readFile(t, outputs[0]))["Paint"]; blue[2] != 1 || blue[0] != 0 {
		t.Errorf("crate_blue lost its Paint override: %v", blue)
	}
	for _, o := range outputs[1:] {
		if s, _ := linkbuild.ReadStamp(readFile(t, o)); s.Schema != linkbuild.Schema {
			t.Errorf("%s: no stamp", o)
		}
	}

	writeFile(t, filepath.Join("levels", "mine", "crate_rusty.link.yaml"), []byte("version: 1\nsource: ../../props/crate.glb\nvariant: rusty\nmorphs: {lid_open: 1}\ntransform: {pos: [2, 0, 0]}\n"))
	_, doc, _ = runLink(t, ".", "-dry-run")
	want = map[string]string{"crate_blue.link.yaml": "up-to-date", "crate_rusty.link.yaml": "would-build link-changed", "crate_rusty_big.link.yaml": "would-build upstream-rebuilds"}
	if got := statuses(doc); !mapsEqual(got, want) || !doc.DryRun {
		t.Fatalf("dry run after editing one link: %v, want %v", got, want)
	}
	if big := doc.Links[2]; big.SHA256 != "" || big.Bytes != 0 {
		t.Errorf("the dry run reports %s built from its upstream's stale output: %s, %d bytes", big.Link, big.SHA256, big.Bytes)
	}
	_, doc, _ = runLink(t, ".")
	want = map[string]string{"crate_blue.link.yaml": "up-to-date", "crate_rusty.link.yaml": "built link-changed", "crate_rusty_big.link.yaml": "built source-changed"}
	if got := statuses(doc); !mapsEqual(got, want) {
		t.Fatalf("after editing one link: %v, want %v", got, want)
	}

	// The same files build the same bytes anywhere.
	other := t.TempDir()
	build(other)
	t.Chdir(other)
	if code, _, stderr := runLink(t, "."); code != ExitOK {
		t.Fatalf("build in another directory: %s", stderr)
	}
	for _, o := range outputs {
		if !bytes.Equal(readFile(t, o), first[o]) {
			t.Errorf("%s differs between two directories built from the same files", o)
		}
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestLinkForceAndOutput(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, "crate.glb", assetlinktest.Source(t, 0.3))
	writeFile(t, "red.link.yaml", []byte("version: 1\nsource: crate.glb\nmaterials: [{slot: '*', tint: '#ff0000'}]\n"))
	code, doc, stderr := runLink(t, "red.link.yaml", "-o", "out/red_crate.glb")
	if code != ExitOK || doc.Links[0].Output != filepath.Join("out", "red_crate.glb") || doc.Links[0].Bytes == 0 || len(doc.Links[0].Materials) != 3 {
		t.Fatalf("-o: exit %d %+v %s", code, doc, stderr)
	}
	_, doc, _ = runLink(t, "red.link.yaml", "-o", "out/red_crate.glb", "-force")
	if got := statuses(doc)["red.link.yaml"]; got != "built forced" {
		t.Errorf("-force: %s", got)
	}
	var out, errBuf bytes.Buffer
	if code := Run([]string{"link", "red.link.yaml", "./red.link.yaml"}, nil, &out, &errBuf); code != ExitOK || strings.Count(out.String(), "red.glb") != 1 || !strings.HasSuffix(out.String(), "1 built, 0 up to date, 0 failed\n") {
		t.Errorf("a file given twice: exit %d %q %s", code, out.String(), errBuf.String())
	}
	writeFile(t, "blue.link.yaml", []byte("version: 1\nsource: crate.glb\nmaterials: [{slot: Paint, color: '#0000ff'}]\n"))
	for _, args := range [][]string{
		{"link"},
		{"link", "red.link.yaml", "blue.link.yaml", "-o", "x.glb"},
		{"link", "red.link.yaml", "-o", "x.gltf"},
		{"link", "crate.glb"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := Run(args, nil, &out, &errBuf); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

func TestLinkFailures(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, "crate.glb", assetlinktest.Source(t, 0.3))
	writeFile(t, "a/loop_a.link.yaml", []byte("version: 1\nsource: loop_b.glb\n"))
	writeFile(t, "a/loop_b.link.yaml", []byte("version: 1\nsource: loop_a.glb\n"))
	writeFile(t, "a/after_loop.link.yaml", []byte("version: 1\nsource: loop_a.glb\n"))
	writeFile(t, "b/gone.link.yaml", []byte("version: 1\nsource: ../nothing.glb\n"))
	writeFile(t, "b/shiny.link.yaml", []byte("version: 1\nsource: ../crate.glb\n\nvariant: shiny\n"))
	writeFile(t, "b/broken.link.yaml", []byte("version: 1\nsource: ../crate.glb\nmorph: {}\n"))
	writeFile(t, "b/fine.link.yaml", []byte("version: 1\nsource: ../crate.glb\n"))
	code, doc, _ := runLink(t, ".")
	if code != ExitFailed || doc.OK {
		t.Fatalf("exit %d, ok %v", code, doc.OK)
	}
	want := map[string]string{
		"loop_a.link.yaml":     "failed",
		"loop_b.link.yaml":     "failed",
		"after_loop.link.yaml": "not-run upstream-failed",
		"gone.link.yaml":       "failed",
		"shiny.link.yaml":      "failed",
		"broken.link.yaml":     "failed",
		"fine.link.yaml":       "built output-missing",
	}
	if got := statuses(doc); !mapsEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	var codes []string
	for _, d := range doc.Diagnostics {
		codes = append(codes, filepath.Base(d.File)+":"+d.Code)
		if filepath.Base(d.File) == "shiny.link.yaml" && (d.Line != 4 || d.Field != "variant") {
			t.Errorf("the unknown variant is reported at line %d field %q, want line 4", d.Line, d.Field)
		}
	}
	slices.Sort(codes)
	wantCodes := []string{"broken.link.yaml:parse", "gone.link.yaml:missing-asset", "loop_a.link.yaml:link-cycle", "loop_b.link.yaml:link-cycle", "shiny.link.yaml:link-override"}
	if !slices.Equal(codes, wantCodes) {
		t.Errorf("diagnostics %v, want %v", codes, wantCodes)
	}
	if doc.Built != 1 || doc.Failed != 6 {
		t.Errorf("counts built %d failed %d", doc.Built, doc.Failed)
	}
}

// TestLinkRefusesToOverwriteSource holds that a link whose output is its own source fails instead of writing over the shared model: named after it, or given in other case by -o, which is the same file where the file system ignores case.
func TestLinkRefusesToOverwriteSource(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	source := assetlinktest.Source(t, 0.3)
	writeFile(t, "crate.glb", source)
	writeFile(t, "crate.link.yaml", []byte("version: 1\nsource: crate.glb\ntransform: {pos: [1, 0, 0]}\n"))
	code, doc, _ := runLink(t, "crate.link.yaml")
	if code != ExitFailed || statuses(doc)["crate.link.yaml"] != "failed" || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != "link-cycle" || !strings.Contains(doc.Diagnostics[0].Message, "overwrite the shared source") {
		t.Fatalf("a link named after its source: exit %d %+v", code, doc)
	}

	writeFile(t, "moved.link.yaml", []byte("version: 1\nsource: crate.glb\ntransform: {pos: [1, 0, 0]}\n"))
	_, ignoresCase := os.Stat("CRATE.GLB")
	for range 2 {
		code, doc, _ = runLink(t, "moved.link.yaml", "-o", "Crate.glb")
		if ignoresCase == nil {
			if code != ExitFailed || statuses(doc)["moved.link.yaml"] != "failed" || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != "link-cycle" {
				t.Fatalf("-o naming the source in other case: exit %d %+v", code, doc)
			}
		} else if code != ExitOK {
			t.Fatalf("-o naming another file on a case-sensitive file system: exit %d %+v", code, doc)
		}
	}
	if !bytes.Equal(readFile(t, "crate.glb"), source) {
		t.Error("the shared source was overwritten")
	}
}
