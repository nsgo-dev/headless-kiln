package clitests13

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// lfsFixture is the absolute path of a Git LFS pointer file under testdata/lfs: text standing in for a model, image or sound whose content was not fetched.
func lfsFixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("testdata", "lfs", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestLFSPointerInputsFailClearly runs commands that load models, images and sounds on unfetched Git LFS pointers: each fails with exit 1 and says which file it is, its oid and size and the git lfs pull that fetches it, instead of a decode error, whichever loader read it.
func TestLFSPointerInputsFailClearly(t *testing.T) {
	glb, png, wav := lfsFixture(t, "hero.glb"), lfsFixture(t, "albedo.png"), lfsFixture(t, "step.wav")
	tmp := t.TempDir()
	sounds := filepath.Join(tmp, "sounds")
	copyFile(t, wav, filepath.Join(sounds, "step.wav"))
	tests := []struct {
		name string
		args []string
		file string
		oid  string
		size string
	}{
		{"model, load error", []string{"animaudit", glb}, glb, "4d7a214614ab", "482113 bytes"},
		{"model, reported diagnostics", []string{"inspect", glb}, glb, "4d7a214614ab", "482113 bytes"},
		{"model, validator", []string{"gltfcheck", glb}, glb, "4d7a214614ab", "482113 bytes"},
		{"image", []string{"texdiff", png, png}, png, "b5bb9d8014a0", "20480 bytes"},
		{"image, own decoder", []string{"gen", "mesh", "grid", "-o", filepath.Join(tmp, "h.glb"), "-heightmap", png}, png, "b5bb9d8014a0", "20480 bytes"},
		{"sound, was a usage error", []string{"rumble", wav}, wav, "7d865e959b24", "88244 bytes"},
		{"sound in a directory", []string{"rumble", sounds}, filepath.Join(sounds, "step.wav"), "7d865e959b24", "88244 bytes"},
		{"sound, audiopack", []string{"audiopack", "-o", filepath.Join(tmp, "out"), wav}, wav, "7d865e959b24", "88244 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr := clitest1.RunCapture(t, tt.args...)
			if code != clicore.ExitFailed {
				t.Errorf("exit %d, want %d; stderr:\n%s", code, clicore.ExitFailed, stderr)
			}
			name := tt.args[0]
			if name == "gen" {
				// A generator names itself by its kiln gen form, such as gen mesh grid.
				name = strings.Join(tt.args[:3], " ")
			}
			want := "kiln " + name + ": " + tt.file + " is a Git LFS pointer, content not fetched (oid sha256:" + tt.oid + ", " + tt.size + "); fix: git lfs pull --include "
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr lacks %q:\n%s", want, stderr)
			}
			if strings.Contains(stderr, "usage:") {
				t.Errorf("an unfetched input is not a usage mistake:\n%s", stderr)
			}
		})
	}
}

// TestLFSPointerInputJSONEnvelope checks that the -json failure envelope carries the pointer error too.
func TestLFSPointerInputJSONEnvelope(t *testing.T) {
	png := lfsFixture(t, "albedo.png")
	code, stdout, stderr := clitest1.RunCapture(t, "texdiff", "-json", png, png)
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d; stderr:\n%s", code, stderr)
	}
	var doc clicore.JSONResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, stdout)
	}
	if doc.OK || !strings.Contains(doc.Error, "Git LFS pointer") || !strings.Contains(doc.Error, "git lfs pull --include") {
		t.Errorf("envelope = %+v", doc)
	}
}

// TestLFSGuardLeavesRealFiles runs the same loaders on real files, which no pointer check touches.
func TestLFSGuardLeavesRealFiles(t *testing.T) {
	ref := filepath.Join("testdata", "gltf-compare-ref.png")
	if code, _, stderr := clitest1.RunCapture(t, "texdiff", ref, ref); code != clicore.ExitOK {
		t.Errorf("texdiff of a real PNG: exit %d\n%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "inspect", filepath.Join("testdata", "assets-tiny.glb")); code != clicore.ExitOK || strings.Contains(stderr, "LFS") {
		t.Errorf("inspect of a real GLB: exit %d\n%s", code, stderr)
	}
	wav := filepath.Join(t.TempDir(), "tone.wav")
	writeCaptionTone(t, wav, 0.2, 220, false)
	if code, _, stderr := clitest1.RunCapture(t, "rumble", "-o", filepath.Join(t.TempDir(), "rumble"), wav); code != clicore.ExitOK || strings.Contains(stderr, "LFS") {
		t.Errorf("rumble of a real WAV: exit %d\n%s", code, stderr)
	}
}

// lfsProject writes a project whose scene names a model and whose pipeline reads a sound that are both unfetched Git LFS pointers, with an unreferenced pointer texture beside them.
func lfsProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyFile(t, lfsFixture(t, "hero.glb"), filepath.Join(dir, "models", "hero.glb"))
	copyFile(t, lfsFixture(t, "step.wav"), filepath.Join(dir, "raw", "step.wav"))
	copyFile(t, lfsFixture(t, "albedo.png"), filepath.Join(dir, "textures", "old.png"))
	for name, data := range map[string]string{
		"level.scene.yaml":     "version: 4\nlayers:\n  - name: main\n    objects:\n      - id: hero\n        model: models/hero.glb\n",
		"audio.pipeline.yaml":  "steps:\n  step:\n    command: audiopack\n    args: [raw/step.wav, -o, audio]\n    inputs: [raw/step.wav]\n    outputs: [audio/step.wav]\n",
		"textures/README.yaml": "note: kept\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAssetgraphListsLFSPointers(t *testing.T) {
	dir := lfsProject(t)
	code, out, stderr := clitest1.RunCapture(t, "assetgraph", "-json", dir)
	if code != clicore.ExitOK {
		t.Fatalf("without -lfs: exit %d, stderr %s, stdout %s", code, stderr, out)
	}
	var doc cliassetgraph.AssetgraphResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	ptrs := doc.LFSPointers
	if len(ptrs) != 3 {
		t.Fatalf("lfsPointers = %+v, want 3", ptrs)
	}
	byPath := map[string]int{}
	for i, p := range ptrs {
		byPath[p.Path] = i
	}
	hero := ptrs[byPath["models/hero.glb"]]
	if hero.OID != "4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393" || hero.Size != 482113 || !slices.Equal(hero.ReferencedBy, []string{"level.scene.yaml"}) || !slices.Equal(hero.Roots, []string{"level.scene.yaml"}) {
		t.Errorf("hero.glb = %+v", hero)
	}
	if step := ptrs[byPath["raw/step.wav"]]; !slices.Contains(step.ReferencedBy, "audio.pipeline.yaml") {
		t.Errorf("raw/step.wav = %+v, want the pipeline among its referrers", step)
	}
	if old := ptrs[byPath["textures/old.png"]]; len(old.ReferencedBy) != 0 || len(old.Roots) != 0 {
		t.Errorf("textures/old.png = %+v, want no references", old)
	}
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeParse && strings.Contains(d.File, "hero.glb") {
			t.Errorf("a pointer is not parsed as a model: %+v", d)
		}
		if d.Code == diag.CodeLFSPointer && d.Severity != diag.Warning {
			t.Errorf("without -lfs every pointer is a warning: %+v", d)
		}
	}

	code, out, stderr = clitest1.RunCapture(t, "assetgraph", "-lfs", "-json", dir)
	if code != clicore.ExitFailed {
		t.Fatalf("-lfs: exit %d, stderr %s", code, stderr)
	}
	doc = cliassetgraph.AssetgraphResult{}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	sev := map[string]string{}
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeLFSPointer {
			rel, _ := filepath.Rel(dir, d.File)
			sev[filepath.ToSlash(rel)] = d.Severity
			if !strings.HasPrefix(d.Fix, "git lfs pull --include ") {
				t.Errorf("fix = %q", d.Fix)
			}
		}
	}
	want := map[string]string{"models/hero.glb": diag.Error, "raw/step.wav": diag.Error, "textures/old.png": diag.Warning}
	for p, s := range want {
		if sev[p] != s {
			t.Errorf("-lfs severity of %s = %q, want %q (all: %v)", p, sev[p], s, sev)
		}
	}

	code, out, _ = clitest1.RunCapture(t, "assetgraph", "-lfs", dir)
	if code != clicore.ExitFailed || !strings.Contains(out, "git lfs pointers (content not fetched):\n  models/hero.glb (oid 4d7a214614ab, ") || !strings.Contains(out, "needed by level.scene.yaml") || !strings.Contains(out, "error lfs-pointer") {
		t.Errorf("-lfs text: exit %d, stdout:\n%s", code, out)
	}

	sarif := filepath.Join(t.TempDir(), "lfs.sarif")
	if code, _, stderr := clitest1.RunCapture(t, "assetgraph", "-lfs", "-report", "sarif", "-report-out", sarif, dir); code != clicore.ExitFailed {
		t.Fatalf("-report sarif: exit %d, stderr %s", code, stderr)
	}
	data, err := os.ReadFile(sarif)
	if err != nil || !strings.Contains(string(data), `"ruleId": "lfs-pointer"`) {
		t.Errorf("SARIF report: %v\n%s", err, data)
	}
}
