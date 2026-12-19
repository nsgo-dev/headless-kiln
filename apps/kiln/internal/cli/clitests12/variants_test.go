package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestSculptSeedVariants checks kiln sculpt -seed: the same seed writes the same bytes, another seed another mesh, and -param moves the params computed from it.
func TestSculptSeedVariants(t *testing.T) {
	clitest4.WriteVariantFiles(t)
	build := func(out string, args ...string) clicore.SculptResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"sculpt", "rock.sculpt.yaml", "-o", out, "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("sculpt %v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		var doc clicore.SculptResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc
	}
	a := build("a.glb", "-seed", "3")
	b := build("b.glb", "-seed", "3")
	c := build("c.glb", "-seed", "4")
	if !bytes.Equal(clitest3.ReadFile(t, "a.glb"), clitest3.ReadFile(t, "b.glb")) {
		t.Error("the same seed wrote different files")
	}
	if bytes.Equal(clitest3.ReadFile(t, "a.glb"), clitest3.ReadFile(t, "c.glb")) {
		t.Error("another seed wrote the same file")
	}
	if a.Seed != 3 || c.Seed != 4 || a.Params["squash"] == c.Params["squash"] {
		t.Errorf("reports: seed %d params %v; seed %d params %v", a.Seed, a.Params, c.Seed, c.Params)
	}
	if b.Params["squash"] != a.Params["squash"] {
		t.Errorf("the same seed resolved squash to %v and %v", a.Params["squash"], b.Params["squash"])
	}
	if d := build("d.glb", "-seed", "3", "-param", "size=0.3"); d.Params["size"] != 0.3 || d.Params["squash"] != a.Params["squash"] {
		t.Errorf("-param size=0.3: params %v", d.Params)
	}
	if code, _, _ := clitest1.RunCapture(t, "sculpt", "rock.sculpt.yaml", "-o", "e.glb", "-param", "nope=1"); code != clicore.ExitFailed {
		t.Errorf("an unknown -param: exit %d, want %d", code, clicore.ExitFailed)
	}
}

// TestBatchBuildSweep checks a build job's sweep: one file per variant named by it, a manifest listing each with its params and seed, and the same outputs and manifest whatever the number of workers.
func TestBatchBuildSweep(t *testing.T) {
	clitest4.WriteVariantFiles(t)
	jobs := `buildManifest: out/rocks.json
jobs:
  - name: rock
    build: rock.sculpt.yaml
    seeds: 1..3
    matrix: {size: [0.15, 0.25]}
  - build: rock.sculpt.yaml
    o: 'out/fixed-{seed}.glb'
    seed: 9
    params: {size: 0.2}
`
	if err := os.WriteFile("jobs.yaml", []byte(jobs), 0o644); err != nil {
		t.Fatal(err)
	}
	var manifests [2][]byte
	for i, workers := range []string{"1", "4"} {
		if err := os.RemoveAll("out"); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := clitest1.RunCapture(t, "batch", "-workers", workers, "jobs.yaml", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("batch -workers %s: exit %d\n%s\n%s", workers, code, stdout, stderr)
		}
		var doc clidraw.BatchResult
		clitest1.DecodeOne(t, stdout, &doc)
		if !doc.OK || len(doc.Jobs) != 7 || filepath.ToSlash(doc.BuildManifest) != "out/rocks.json" {
			t.Fatalf("batch result %+v", doc)
		}
		manifests[i] = clitest3.ReadFile(t, doc.BuildManifest)
	}
	if !bytes.Equal(manifests[0], manifests[1]) {
		t.Errorf("-workers 1 and 4 wrote different manifests:\n%s\n%s", manifests[0], manifests[1])
	}
	var man clidraw.BuildManifestDoc
	if err := json.Unmarshal(manifests[0], &man); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		file string
		size float64
		seed int64
	}{
		{"out/rock_size0.15_seed1.glb", 0.15, 1}, {"out/rock_size0.15_seed2.glb", 0.15, 2}, {"out/rock_size0.15_seed3.glb", 0.15, 3},
		{"out/rock_size0.25_seed1.glb", 0.25, 1}, {"out/rock_size0.25_seed2.glb", 0.25, 2}, {"out/rock_size0.25_seed3.glb", 0.25, 3},
		{"out/fixed-9.glb", 0.2, 9},
	}
	if len(man.Outputs) != len(want) {
		t.Fatalf("manifest lists %d outputs, want %d", len(man.Outputs), len(want))
	}
	hashes := map[string]bool{}
	for i, w := range want {
		o := man.Outputs[i]
		if o.File != w.file || o.Params["size"] != w.size || o.Seed == nil || *o.Seed != w.seed || o.SHA256 == "" {
			t.Errorf("output %d: %+v, want %s with size %v and seed %d", i, o, w.file, w.size, w.seed)
		}
		if _, err := os.Stat(o.File); err != nil {
			t.Error(err)
		}
		hashes[o.SHA256] = true
	}
	if len(hashes) != len(want) {
		t.Errorf("%d distinct outputs among %d variants", len(hashes), len(want))
	}
}

// TestBatchBuildJobErrors checks a build job refuses render keys, outputs two variants would share and a seed on a CAD file.
func TestBatchBuildJobErrors(t *testing.T) {
	clitest4.WriteVariantFiles(t)
	for name, tc := range map[string]struct {
		jobs string
		code int
	}{
		"render key": {"jobs:\n  - {build: rock.sculpt.yaml, camera: cam}\n", clicore.ExitFailed},
		"shared out": {"jobs:\n  - {build: rock.sculpt.yaml, seeds: [1, 2], o: out/r.glb}\n  - {build: rock.sculpt.yaml, o: out/r_seed2.glb}\n", clicore.ExitUsage},
		"cad seed":   {"jobs:\n  - {build: part.cad.yaml, seed: 2}\n", clicore.ExitFailed},
		"misspelt":   {"jobs:\n  - {build: rock.sculpt.yaml, sedes: 2}\n", clicore.ExitFailed},
		"no build":   {"jobs:\n  - {scene: a.scene.yaml, seeds: 1..2}\n", clicore.ExitFailed},
	} {
		if err := os.WriteFile("bad.yaml", []byte(tc.jobs), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, stdout, stderr := clitest1.RunCapture(t, "batch", "bad.yaml"); code != tc.code {
			t.Errorf("%s: exit %d, want %d\n%s\n%s", name, code, tc.code, stdout, stderr)
		}
	}
}

// TestCheckDirectory checks kiln check over a directory: every scene and model file under it is checked, the report names each file's outcome, and an error in one file fails the run.
func TestCheckDirectory(t *testing.T) {
	clitest4.WriteVariantFiles(t)
	if err := os.MkdirAll(filepath.Join("lods", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("lods", "good.sculpt.yaml"), []byte(clitest3.VariantSculpt), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("lods", "sub", "notes.txt"), []byte("not a model"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", "lods", "-seed", "2"); code != clicore.ExitOK {
		t.Fatalf("check lods: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if err := os.WriteFile(filepath.Join("lods", "sub", "bad.sculpt.yaml"), []byte("version: 1\nprimitives: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "check", "lods", "rock.sculpt.yaml", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("check with a broken file: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc clispatial.CheckManyResult
	clitest1.DecodeOne(t, stdout, &doc)
	want := []struct {
		file string
		ok   bool
	}{{filepath.Join("lods", "good.sculpt.yaml"), true}, {filepath.Join("lods", "sub", "bad.sculpt.yaml"), false}, {"rock.sculpt.yaml", true}}
	if doc.OK || len(doc.Files) != len(want) {
		t.Fatalf("report %+v", doc)
	}
	for i, w := range want {
		if f := doc.Files[i]; f.File != w.file || f.OK != w.ok {
			t.Errorf("file %d: %+v, want %s ok=%v", i, f, w.file, w.ok)
		}
	}
	if len(doc.Diagnostics) == 0 || doc.Diagnostics[0].File != filepath.Join("lods", "sub", "bad.sculpt.yaml") {
		t.Errorf("diagnostics %+v, want the broken file's error", doc.Diagnostics)
	}
	if code, _, _ := clitest1.RunCapture(t, "check", filepath.Join("lods", "sub", "empty")); code == clicore.ExitOK {
		t.Error("check of a missing path passed")
	}
}

// TestAssemblyVariants checks kiln assemble -param and -seed: the assembly's params reach its sculpt part's params, and its seed replaces the part's own.
func TestAssemblyVariants(t *testing.T) {
	clitest4.WriteVariantFiles(t)
	asm := "version: 1\nparams: {s: 0.2}\nparts:\n  - {id: rock, sculpt: rock.sculpt.yaml, params: {size: s}}\n"
	if err := os.WriteFile("pile.assembly.yaml", []byte(asm), 0o644); err != nil {
		t.Fatal(err)
	}
	build := func(out string, args ...string) []byte {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"assemble", "pile.assembly.yaml", "-o", out, "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("assemble %v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		return clitest3.ReadFile(t, out)
	}
	base := build("a.glb")
	if bytes.Equal(base, build("b.glb", "-param", "s=0.3")) {
		t.Error("-param s=0.3 left the sculpt part as it was")
	}
	if bytes.Equal(base, build("c.glb", "-seed", "5")) {
		t.Error("-seed 5 left the sculpt part as it was")
	}
	if !bytes.Equal(build("d.glb", "-seed", "1"), base) {
		t.Error("-seed 1, the part's own seed, changed the output")
	}
}
