package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// useBuildCache points the build cache at a fresh directory for the test and returns it.
func useBuildCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := buildCacheDir
	buildCacheDir = func() string { return dir }
	t.Cleanup(func() { buildCacheDir = old })
	return dir
}

// markCacheEntries adds a warning with message mark to every cached entry in dir, so a load that returns it came from the cache.
func markCacheEntries(t *testing.T, dir, mark string) int {
	t.Helper()
	metas, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, p := range metas {
		var e buildCacheEntry
		if err := json.Unmarshal(readFile(t, p), &e); err != nil {
			t.Fatal(err)
		}
		e.Diagnostics = append(e.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: "cache-mark", Message: mark})
		data, _ := json.Marshal(e)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return len(metas)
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
	writeVariantFiles(t)
	dir := useBuildCache(t)
	var use buildCacheUse
	load := func(vars modelVars) []diag.Diagnostic {
		t.Helper()
		sc, ds, u, err := loadModelGLB("rock.sculpt.yaml", vars)
		if err != nil || sc == nil {
			t.Fatalf("loadModelGLB: %v %+v", err, ds)
		}
		use = u
		return ds
	}
	load(modelVars{})
	if use != buildCacheMiss {
		t.Fatalf("first build used the cache as %q, want %q", use, buildCacheMiss)
	}
	if n := markCacheEntries(t, dir, "cached"); n != 1 {
		t.Fatalf("%d cache entries after one build, want 1", n)
	}
	if !hasMessage(load(modelVars{}), "cached") || use != buildCacheHit {
		t.Fatalf("the second load of an unchanged sculpt rebuilt it (cache %q)", use)
	}
	if hasMessage(load(modelVars{noCache: true}), "cached") || use != buildCacheOff {
		t.Fatalf("-no-cache reused the cached build (cache %q)", use)
	}
	var seed seedFlag
	if err := seed.Set("7"); err != nil {
		t.Fatal(err)
	}
	if hasMessage(load(modelVars{seed: seed}), "cached") {
		t.Fatal("another -seed reused the build of the file's own seed")
	}
	if err := os.WriteFile("rock.sculpt.yaml", []byte(strings.Replace(variantSculpt, "size: 0.2", "size: 0.25", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if hasMessage(load(modelVars{}), "cached") {
		t.Fatal("an edited sculpt reused the build of its old content")
	}

	// The cached .glb is the file kiln sculpt writes.
	if code, out, errOut := runCapture(t, "sculpt", "rock.sculpt.yaml", "-o", "rock.glb"); code != ExitOK {
		t.Fatalf("sculpt: exit %d\n%s\n%s", code, out, errOut)
	}
	c := openBuildCache("rock.sculpt.yaml", "sculpt", nil)
	glb, _, ok := c.lookup()
	if !ok || string(glb) != string(readFile(t, "rock.glb")) {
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
	write("parts/rock.sculpt.yaml", variantSculpt)
	write("parts/bolt.cad.yaml", "version: 1\nparts:\n  - {name: m, mesh: bolt.obj}\n")
	write("parts/bolt.obj", "mtllib bolt.mtl\nv 0 0 0\n")
	write("parts/bolt.mtl", "newmtl a\nmap_Kd tex/a.png\n")
	write("parts/tex/a.png", "png")
	write("kit.assembly.yaml", "version: 1\nparts:\n  - {id: rock, sculpt: parts/rock.sculpt.yaml, material: steel}\n  - {id: bolt, cad: parts/bolt.cad.yaml}\n  - {id: cap, model: parts/cap.glb}\n")

	abs, _ := filepath.Abs("kit.assembly.yaml")
	deps, ok := buildDeps(abs)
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

	key := func() string { return openBuildCache("kit.assembly.yaml", "assemble", nil).key }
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
	writeVariantFiles(t)
	useBuildCache(t)
	for _, tc := range []struct {
		args []string
		want buildCacheUse
	}{
		{[]string{"inspect", "rock.sculpt.yaml", "-json"}, buildCacheMiss},
		{[]string{"check", "rock.sculpt.yaml", "-max-tris", "100000", "-json"}, buildCacheHit},
		{[]string{"inspect", "rock.sculpt.yaml", "-json", "-no-cache"}, buildCacheOff},
	} {
		code, out, errOut := runCapture(t, tc.args...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", tc.args, code, out, errOut)
		}
		var r result
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatalf("%v: %v\n%s", tc.args, err, out)
		}
		if r.BuildCache != tc.want {
			t.Errorf("%v: buildCache %q, want %q", tc.args, r.BuildCache, tc.want)
		}
	}
}
