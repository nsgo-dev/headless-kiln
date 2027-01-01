package clitests2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// useBuildCache points the build cache at a fresh directory for the test and returns it.
func useBuildCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := clicore.BuildCacheDir
	clicore.BuildCacheDir = func() string { return dir }
	t.Cleanup(func() { clicore.BuildCacheDir = old })
	return dir
}

// markCacheEntries adds a warning with message mark to every finished model cached in dir, so a load that returns it came from the cache, and returns how many there are. The surfaces a sculpt's build leaves for the next one are none.
func markCacheEntries(t *testing.T, dir, mark string) int {
	t.Helper()
	metas, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	n := 0
	for _, p := range metas {
		raw := clitest3.ReadFile(t, p)
		if bytes.Contains(raw, []byte(`"meta":`)) {
			continue
		}
		n++
		var e clicore.BuildCacheEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		e.Diagnostics = append(e.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: "cache-mark", Message: mark})
		data, _ := json.Marshal(e)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

func hasMessage(ds []diag.Diagnostic, msg string) bool {
	for _, d := range ds {
		if d.Message == msg {
			return true
		}
	}
	return false
}

// TestBuildCacheReusesModelBuilds checks that loadModelGLB reuses the .glb an earlier load built from the same file and flags, builds afresh with -no-cache, after the file changes and for other flags, and that the cached model is the one the build writes.
func TestBuildCacheReusesModelBuilds(t *testing.T) {
	clitest4.WriteVariantFiles(t)
	dir := useBuildCache(t)
	var use climesh.BuildCacheUse
	load := func(vars clicore.ModelVars) []diag.Diagnostic {
		t.Helper()
		sc, ds, u, err := cliassemble2.LoadModelGLB("rock.sculpt.yaml", vars)
		if err != nil || sc == nil {
			t.Fatalf("loadModelGLB: %v %+v", err, ds)
		}
		use = u
		return ds
	}
	load(clicore.ModelVars{})
	if use != climesh.BuildCacheMiss {
		t.Fatalf("first build used the cache as %q, want %q", use, climesh.BuildCacheMiss)
	}
	if n := markCacheEntries(t, dir, "cached"); n != 1 {
		t.Fatalf("%d cache entries after one build, want 1", n)
	}
	if !hasMessage(load(clicore.ModelVars{}), "cached") || use != climesh.BuildCacheHit {
		t.Fatalf("the second load of an unchanged sculpt rebuilt it (cache %q)", use)
	}
	if hasMessage(load(clicore.ModelVars{NoCache: true}), "cached") || use != climesh.BuildCacheOff {
		t.Fatalf("-no-cache reused the cached build (cache %q)", use)
	}
	var seed clicore.SeedFlag
	if err := seed.Set("7"); err != nil {
		t.Fatal(err)
	}
	if hasMessage(load(clicore.ModelVars{Seed: seed}), "cached") {
		t.Fatal("another -seed reused the build of the file's own seed")
	}
	if err := os.WriteFile("rock.sculpt.yaml", []byte(strings.Replace(clitest3.VariantSculpt, "size: 0.2", "size: 0.25", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if hasMessage(load(clicore.ModelVars{}), "cached") {
		t.Fatal("an edited sculpt reused the build of its old content")
	}

	// The cached .glb is the file kiln sculpt writes.
	if code, out, errOut := clitest1.RunCapture(t, "sculpt", "rock.sculpt.yaml", "-o", "rock.glb"); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s\n%s", code, out, errOut)
	}
	c := clicore.OpenBuildCache("rock.sculpt.yaml", "sculpt", nil)
	glb, _, ok := c.Lookup()
	if !ok || string(glb) != string(clitest3.ReadFile(t, "rock.glb")) {
		t.Fatalf("cached .glb (found %v) differs from the one kiln sculpt writes", ok)
	}
}

// TestBuildCacheFollowsReferences checks that the key of an assembly follows the files it references, through nested YAML, and which of them are missing.
func TestBuildCacheFollowsReferences(t *testing.T) {
	t.Chdir(t.TempDir())
	useBuildCache(t)
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("parts/rock.sculpt.yaml", clitest3.VariantSculpt)
	write("parts/bolt.cad.yaml", "version: 1\nparts:\n  - {name: m, mesh: bolt.obj}\n")
	write("parts/bolt.obj", "mtllib bolt.mtl\nv 0 0 0\n")
	write("parts/bolt.mtl", "newmtl a\nmap_Kd tex/a.png\n")
	write("parts/tex/a.png", "png")
	write("kit.assembly.yaml", "version: 1\nparts:\n  - {id: rock, sculpt: parts/rock.sculpt.yaml, material: steel}\n  - {id: bolt, cad: parts/bolt.cad.yaml}\n  - {id: cap, model: parts/cap.glb}\n")

	abs, _ := filepath.Abs("kit.assembly.yaml")
	deps, ok := clicore.BuildDeps(abs)
	if !ok {
		t.Fatal("buildDeps failed")
	}
	root := filepath.Dir(abs)
	for _, rel := range []string{"kit.assembly.yaml", "parts/rock.sculpt.yaml", "parts/bolt.cad.yaml", "parts/bolt.obj", "parts/bolt.mtl", "parts/tex/a.png"} {
		if deps[filepath.Join(root, filepath.FromSlash(rel))] == "" {
			t.Errorf("%s is not a hashed dependency: %v", rel, deps)
		}
	}
	if h, ok := deps[filepath.Join(root, "parts", "cap.glb")]; !ok || h != "" {
		t.Errorf("the missing parts/cap.glb is not a missing dependency: %v", deps)
	}

	key := func() string { return clicore.OpenBuildCache("kit.assembly.yaml", "assemble", nil).Key }
	before := key()
	write("parts/tex/a.png", "png2")
	afterTexture := key()
	if afterTexture == before {
		t.Error("editing a texture the nested .mtl names kept the key")
	}
	write("parts/cap.glb", "glb")
	if key() == afterTexture {
		t.Error("creating a referenced file that was missing kept the key")
	}
}

// TestBuildCacheReported checks that -json reports whether a model build came from the build cache: a miss, then a hit, and off with -no-cache.
func TestBuildCacheReported(t *testing.T) {
	clitest4.WriteVariantFiles(t)
	useBuildCache(t)
	for _, tc := range []struct {
		args []string
		want climesh.BuildCacheUse
	}{
		{[]string{"inspect", "rock.sculpt.yaml", "-json"}, climesh.BuildCacheMiss},
		{[]string{"check", "rock.sculpt.yaml", "-max-tris", "100000", "-json"}, climesh.BuildCacheHit},
		{[]string{"inspect", "rock.sculpt.yaml", "-json", "-no-cache"}, climesh.BuildCacheOff},
	} {
		code, out, errOut := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", tc.args, code, out, errOut)
		}
		var r clicore.JSONResult
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatalf("%v: %v\n%s", tc.args, err, out)
		}
		if r.BuildCache != tc.want {
			t.Errorf("%v: buildCache %q, want %q", tc.args, r.BuildCache, tc.want)
		}
	}
}
