package kiln_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

func TestBuildFSMatchesDiskPixelsAndConfines(t *testing.T) {
	dir := t.TempDir()

	// Create fixtures for every asset kind, including nested dependencies:
	// - scene referencing a material file
	// - glb, gltf, obj (with mtl), stl
	// - sculpt
	// - cad referencing a mesh STL part
	// - assembly referencing sculpt + cad + obj
	matDir := filepath.Join(dir, "materials")
	if err := os.MkdirAll(matDir, 0o755); err != nil {
		t.Fatal(err)
	}
	matYAML := `type: material
version: 1
name: Clay
baseColor: '#b85c38'
roughness: 0.55
`
	if err := os.WriteFile(filepath.Join(matDir, "clay.material.yaml"), []byte(matYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	sceneYAML := `version: 4
name: FSParity
environment:
  sky:
    kind: procedural
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam
        x: 0
        "y": 1.2
        posZ: 3.0
        rotX: -0.25
        camera:
          fov: 40
          current: true
      - id: key
        "y": 4
        rotX: -0.7
        rotY: 0.5
        light:
          kind: directional
          color: "#ffffff"
          intensity: 2.2
      - id: box
        "y": 0.5
        material: materials/clay.material.yaml
        csg:
          shape: box
          size: [1, 1, 1]
`
	scenePath := filepath.Join(dir, "box.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	mtlBody := "newmtl red\nKd 0.8 0.2 0.2\n"
	objWithMTL := "mtllib cube.mtl\nusemtl red\n" + minimalCubeOBJ
	objPath := filepath.Join(dir, "cube.obj")
	if err := os.WriteFile(filepath.Join(dir, "cube.mtl"), []byte(mtlBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(objPath, []byte(objWithMTL), 0o644); err != nil {
		t.Fatal(err)
	}

	stlPath := filepath.Join(dir, "tetra.stl")
	if err := os.WriteFile(stlPath, []byte(testMinimalSTL), 0o644); err != nil {
		t.Fatal(err)
	}

	gltfPath := filepath.Join(dir, "tri.gltf")
	writeMinimalGLTF(t, gltfPath)

	glbPath := filepath.Join(dir, "sphere.glb")
	writeMinimalGLB(t, glbPath)

	sculptPath := filepath.Join(dir, "blob.sculpt.yaml")
	if err := os.WriteFile(sculptPath, []byte(testMinimalSculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	cadPath := filepath.Join(dir, "block.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(testMinimalCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	asmPath := filepath.Join(dir, "hybrid.assembly.yaml")
	asmYAML := `version: 1
name: hybrid_fs
materials:
  metal:
    preset: brushed-metal
    size: 64
parts:
  - id: organic
    sculpt: blob.sculpt.yaml
  - id: plate
    cad: block.cad.yaml
    pos: [0, 0.5, 0]
    material: metal
    texSize: 64
  - id: prop
    model: cube.obj
    pos: [1.5, 0, 0]
    scale: [0.2, 0.2, 0.2]
`
	if err := os.WriteFile(asmPath, []byte(asmYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build an in-memory fstest.MapFS mirroring dir so no disk access is possible during BuildFS.
	memFS := fstest.MapFS{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		memFS[filepath.ToSlash(rel)] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	renderCPU := func(t *testing.T, sc *kiln.Scene) []byte {
		t.Helper()
		sess, err := kiln.NewSession(sc, kiln.SessionOptions{
			Width:  48,
			Height: 36,
			MSAA:   1,
			Device: kiln.DeviceCPU,
		})
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		img, _, err := sess.RenderActive()
		if err != nil {
			t.Fatalf("RenderActive: %v", err)
		}
		return img.Pix
	}

	cases := []struct {
		name string
		rel  string
		opts kiln.BuildOptions
	}{
		{"scene", "box.scene.yaml", kiln.BuildOptions{}},
		{"glb", "sphere.glb", kiln.BuildOptions{AssetOptions: kiln.AssetOptions{StudioLighting: true}}},
		{"gltf", "tri.gltf", kiln.BuildOptions{AssetOptions: kiln.AssetOptions{StudioLighting: true}}},
		{"obj", "cube.obj", kiln.BuildOptions{AssetOptions: kiln.AssetOptions{NormalizeSize: 2.0, StudioLighting: true}}},
		{"stl", "tetra.stl", kiln.BuildOptions{AssetOptions: kiln.AssetOptions{Floor: true}}},
		{"sculpt", "blob.sculpt.yaml", kiln.BuildOptions{AssetOptions: kiln.AssetOptions{NormalizeSize: 1.5, StudioLighting: true}}},
		{"cad", "block.cad.yaml", kiln.BuildOptions{AssetOptions: kiln.AssetOptions{Floor: true, StudioLighting: true}}},
		{"assembly", "hybrid.assembly.yaml", kiln.BuildOptions{AssetOptions: kiln.AssetOptions{StudioLighting: true}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diskRes, err := kiln.Build(context.Background(), filepath.Join(dir, filepath.FromSlash(tc.rel)), tc.opts)
			if err != nil || kiln.HasErrors(diskRes.Diagnostics) {
				t.Fatalf("Build(%s): err=%v diags=%v", tc.rel, err, diskRes.Diagnostics)
			}
			fsRes, err := kiln.BuildFS(context.Background(), memFS, tc.rel, tc.opts)
			if err != nil || kiln.HasErrors(fsRes.Diagnostics) {
				t.Fatalf("BuildFS(%s): err=%v diags=%v", tc.rel, err, fsRes.Diagnostics)
			}
			diskPix := renderCPU(t, diskRes.Scene)
			fsPix := renderCPU(t, fsRes.Scene)
			if !bytes.Equal(diskPix, fsPix) {
				t.Errorf("%s: CPU pixels from BuildFS differ from Build on disk", tc.name)
			}
		})
	}

	// Confinement tests: attempts to escape fsys must fail cleanly without touching the host OS.
	t.Run("confinement", func(t *testing.T) {
		outside := t.TempDir()
		secretSculpt := filepath.Join(outside, "secret.sculpt.yaml")
		if err := os.WriteFile(secretSculpt, []byte(testMinimalSculptYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		secretSTL := filepath.Join(outside, "secret.stl")
		if err := os.WriteFile(secretSTL, []byte(testMinimalSTL), 0o644); err != nil {
			t.Fatal(err)
		}
		subDir := filepath.Join(outside, "sub")
		if err := os.MkdirAll(subDir, 0o755); err != nil {
			t.Fatal(err)
		}
		escapeAsm := fmt.Sprintf("version: 1\nname: esc\nparts:\n  - id: p\n    sculpt: ../secret.sculpt.yaml\n")
		escapeAbsAsm := fmt.Sprintf("version: 1\nname: esc2\nparts:\n  - id: p\n    sculpt: %q\n", filepath.ToSlash(secretSculpt))
		escapeCAD := fmt.Sprintf("version: 1\nname: esccad\nunits: m\nparts:\n  - name: m\n    primitive: mesh\n    file: ../secret.stl\n")
		escapeAbsCAD := fmt.Sprintf("version: 1\nname: esccad2\nunits: m\nparts:\n  - name: m\n    primitive: mesh\n    file: %q\n", filepath.ToSlash(secretSTL))

		confined := fstest.MapFS{
			"escape.assembly.yaml":     {Data: []byte(escapeAsm)},
			"escape_abs.assembly.yaml": {Data: []byte(escapeAbsAsm)},
			"escape.cad.yaml":          {Data: []byte(escapeCAD)},
			"escape_abs.cad.yaml":      {Data: []byte(escapeAbsCAD)},
		}

		for _, badPath := range []string{"../secret.sculpt.yaml", filepath.ToSlash(secretSculpt), "/etc/passwd"} {
			if _, err := kiln.BuildFS(context.Background(), confined, badPath, kiln.BuildOptions{}); err == nil {
				t.Errorf("BuildFS(%q) succeeded, want confinement error", badPath)
			}
			if _, err := kiln.CheckFS(context.Background(), confined, badPath, kiln.CheckOptions{}); err == nil {
				t.Errorf("CheckFS(%q) succeeded, want confinement error", badPath)
			}
		}
		for _, f := range []string{"escape.assembly.yaml", "escape_abs.assembly.yaml"} {
			if _, err := kiln.BuildFS(context.Background(), confined, f, kiln.BuildOptions{}); err == nil {
				t.Errorf("BuildFS(%q) succeeded despite escaping assembly part", f)
			}
		}
		for _, f := range []string{"escape.cad.yaml", "escape_abs.cad.yaml"} {
			res, err := kiln.BuildFS(context.Background(), confined, f, kiln.BuildOptions{})
			if err == nil && !kiln.HasErrors(res.Diagnostics) {
				t.Errorf("BuildFS(%q) succeeded despite escaping CAD mesh part", f)
			}
		}
	})
}

func TestBuildDependenciesAndCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(t.TempDir(), "cache")

	sculptPath := filepath.Join(dir, "part.sculpt.yaml")
	cadPath := filepath.Join(dir, "part.cad.yaml")
	objPath := filepath.Join(dir, "prop.obj")
	mtlPath := filepath.Join(dir, "prop.mtl")
	asmPath := filepath.Join(dir, "unit.assembly.yaml")

	if err := os.WriteFile(sculptPath, []byte(testMinimalSculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cadPath, []byte(testMinimalCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mtlPath, []byte("newmtl mat\nKd 0.8 0.3 0.2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(objPath, []byte("mtllib prop.mtl\nusemtl mat\n"+minimalCubeOBJ), 0o644); err != nil {
		t.Fatal(err)
	}
	asmYAML := `version: 1
name: dep_test
parts:
  - id: organic
    sculpt: part.sculpt.yaml
  - id: hard
    cad: part.cad.yaml
    pos: [0, 0.5, 0]
  - id: prop
    model: prop.obj
    pos: [1.2, 0, 0]
`
	if err := os.WriteFile(asmPath, []byte(asmYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := kiln.BuildOptions{CacheDir: cacheDir}
	res1, err := kiln.Build(context.Background(), asmPath, opts)
	if err != nil {
		t.Fatalf("first Build: %v (diags=%v)", err, res1.Diagnostics)
	}
	if res1.CacheHit {
		t.Fatal("first Build unexpectedly hit cache")
	}
	if res1.CacheKey == "" {
		t.Fatal("first Build returned empty CacheKey")
	}

	// Verify all read and looked-for dependencies are listed.
	for _, want := range []string{asmPath, sculptPath, cadPath, objPath, mtlPath} {
		if !slices.Contains(res1.Dependencies, filepath.Clean(want)) {
			t.Errorf("Dependencies %v missing %q", res1.Dependencies, want)
		}
	}

	// Second build with unchanged files must hit cache, return identical key & deps,
	// and render bit-exact identical pixels on CPU.
	res2, err := kiln.Build(context.Background(), asmPath, opts)
	if err != nil {
		t.Fatalf("second Build: %v", err)
	}
	if !res2.CacheHit {
		t.Fatal("second Build missed cache")
	}
	if res2.CacheKey != res1.CacheKey {
		t.Errorf("cache hit key = %q, want %q", res2.CacheKey, res1.CacheKey)
	}
	if !slices.Equal(res2.Dependencies, res1.Dependencies) {
		t.Errorf("cache hit deps = %v, want %v", res2.Dependencies, res1.Dependencies)
	}
	renderSmall := func(sc *kiln.Scene) []byte {
		sess, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 48, Height: 36, MSAA: 1, Device: kiln.DeviceCPU})
		if err != nil {
			t.Fatalf("NewSession: %v", err)
		}
		defer sess.Close()
		img, _, err := sess.RenderActive()
		if err != nil {
			t.Fatalf("RenderActive: %v", err)
		}
		return img.Pix
	}
	if !bytes.Equal(renderSmall(res1.Scene), renderSmall(res2.Scene)) {
		t.Errorf("cached build rendered different CPU pixels than fresh build")
	}

	// Editing (or creating, for a looked-for sidecar like *.import.yaml) ANY
	// listed dependency must change CacheKey and trigger a cache miss.
	prevKey := res1.CacheKey
	for _, dep := range res1.Dependencies {
		orig, readErr := os.ReadFile(dep)
		var edited []byte
		if errors.Is(readErr, os.ErrNotExist) {
			// A looked-for optional sidecar (e.g. prop.obj.import.yaml) did not exist yet; create it.
			if strings.HasSuffix(dep, ".import.yaml") {
				edited = []byte("version: 1\nmodel:\n  scale: 1\n")
			} else {
				edited = []byte("version: 1\n")
			}
		} else if readErr != nil {
			t.Fatalf("read %s: %v", dep, readErr)
		} else {
			edited = append(slices.Clone(orig), []byte("\n# edited\n")...)
		}
		if err := os.WriteFile(dep, edited, 0o644); err != nil {
			t.Fatalf("edit %s: %v", dep, err)
		}
		resEdit, err := kiln.Build(context.Background(), asmPath, opts)
		if err != nil {
			t.Fatalf("Build after editing %s: %v", dep, err)
		}
		if resEdit.CacheHit {
			t.Errorf("Build after editing %s unexpectedly hit cache", dep)
		}
		if resEdit.CacheKey == prevKey {
			t.Errorf("editing listed dependency %s did not change CacheKey (%q)", dep, resEdit.CacheKey)
		}
		if errors.Is(readErr, os.ErrNotExist) {
			_ = os.Remove(dep)
		} else if err := os.WriteFile(dep, orig, 0o644); err != nil {
			t.Fatalf("restore %s: %v", dep, err)
		}
	}

	// Verify looked-for optional sidecar (<scene>.lightmaps.yaml) is listed in
	// Dependencies and creating it changes CacheKey.
	t.Run("optional_looked_for_dependency", func(t *testing.T) {
		scenePath := filepath.Join(dir, "probe.scene.yaml")
		if err := os.WriteFile(scenePath, []byte(testSphereSceneYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		resA, err := kiln.Build(context.Background(), scenePath, kiln.BuildOptions{})
		if err != nil {
			t.Fatalf("Build scene: %v", err)
		}
		sidecar := filepath.Join(dir, "probe.lightmaps.yaml")
		if !slices.Contains(resA.Dependencies, filepath.Clean(sidecar)) {
			t.Fatalf("scene Dependencies %v missing looked-for sidecar %q", resA.Dependencies, sidecar)
		}
		if err := os.WriteFile(sidecar, []byte("version: 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(sidecar)
		resB, _ := kiln.Build(context.Background(), scenePath, kiln.BuildOptions{})
		if resB.CacheKey == resA.CacheKey {
			t.Errorf("creating looked-for dependency %s did not change CacheKey", sidecar)
		}
	})

	// Changing build options must change CacheKey.
	resStudio, err := kiln.Build(context.Background(), asmPath, kiln.BuildOptions{
		AssetOptions: kiln.AssetOptions{StudioLighting: true},
		CacheDir:     cacheDir,
	})
	if err != nil {
		t.Fatalf("Build(StudioLighting): %v", err)
	}
	if resStudio.CacheKey == prevKey {
		t.Errorf("changing StudioLighting did not change CacheKey")
	}

	resDraft, err := kiln.Build(context.Background(), asmPath, kiln.BuildOptions{
		Quality:  kiln.QualityDraft,
		CacheDir: cacheDir,
	})
	if err != nil {
		t.Fatalf("Build(QualityDraft): %v", err)
	}
	if resDraft.CacheKey == prevKey {
		t.Errorf("changing Quality to draft did not change CacheKey")
	}

	// Dependencies must also be reported when a build fails!
	t.Run("dependencies_on_failure", func(t *testing.T) {
		brokenAsm := filepath.Join(dir, "broken.assembly.yaml")
		brokenBody := `version: 1
name: broken
parts:
  - id: ok_part
    sculpt: part.sculpt.yaml
  - id: missing_part
    cad: missing.cad.yaml
`
		if err := os.WriteFile(brokenAsm, []byte(brokenBody), 0o644); err != nil {
			t.Fatal(err)
		}
		resFail, err := kiln.Build(context.Background(), brokenAsm, kiln.BuildOptions{})
		if err == nil {
			t.Fatal("expected error building broken assembly")
		}
		missingCAD := filepath.Join(dir, "missing.cad.yaml")
		for _, want := range []string{brokenAsm, sculptPath, missingCAD} {
			if !slices.Contains(resFail.Dependencies, filepath.Clean(want)) {
				t.Errorf("failed build Dependencies %v missing %q", resFail.Dependencies, want)
			}
		}

		brokenGLTF := filepath.Join(dir, "broken.gltf")
		gltfJSON := `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0}],
"meshes":[{"primitives":[{"attributes":{"POSITION":0}}]}],
"accessors":[{"bufferView":0,"componentType":5126,"count":3,"type":"VEC3","min":[0,0,0],"max":[1,1,0]}],
"bufferViews":[{"buffer":0,"byteLength":36}],"buffers":[{"uri":"missing.bin","byteLength":36}]}`
		if err := os.WriteFile(brokenGLTF, []byte(gltfJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		resGLTF, err := kiln.Build(context.Background(), brokenGLTF, kiln.BuildOptions{})
		if err == nil {
			t.Fatal("expected error building gltf with missing buffer")
		}
		missingBin := filepath.Join(dir, "missing.bin")
		if !slices.Contains(resGLTF.Dependencies, filepath.Clean(missingBin)) {
			t.Errorf("failed gltf Dependencies %v missing %q", resGLTF.Dependencies, missingBin)
		}

		brokenOBJ := filepath.Join(dir, "broken.obj")
		if err := os.WriteFile(brokenOBJ, []byte("mtllib absent.mtl\n"+minimalCubeOBJ), 0o644); err != nil {
			t.Fatal(err)
		}
		resOBJ, err := kiln.Build(context.Background(), brokenOBJ, kiln.BuildOptions{})
		if err == nil {
			t.Fatal("expected error building obj with missing mtl")
		}
		absentMTL := filepath.Join(dir, "absent.mtl")
		for _, want := range []string{brokenOBJ, absentMTL} {
			if !slices.Contains(resOBJ.Dependencies, filepath.Clean(want)) {
				t.Errorf("failed obj Dependencies %v missing %q", resOBJ.Dependencies, want)
			}
		}
	})
}

func TestBuildCacheBoundedSize(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(t.TempDir(), "bounded-cache")

	// Build 1 model first into an unbounded cache to measure one entry's size.
	writeCAD := func(i int) string {
		p := filepath.Join(dir, fmt.Sprintf("box_%d.cad.yaml", i))
		body := fmt.Sprintf("version: 1\nname: b%d\nunits: m\nparts:\n  - name: body\n    primitive: box\n    size: [%.2f, 0.5, 0.5]\n", i, 0.5+0.1*float64(i))
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	probeCache := filepath.Join(t.TempDir(), "probe")
	p0 := writeCAD(0)
	if _, err := kiln.Build(context.Background(), p0, kiln.BuildOptions{CacheDir: probeCache}); err != nil {
		t.Fatal(err)
	}
	oneSize := dirSizeBytes(t, probeCache)
	if oneSize == 0 {
		t.Fatal("probe cache wrote 0 bytes")
	}

	// Cap cache at ~2.5 entries so 5 distinct builds must evict old entries.
	limit := oneSize*2 + oneSize/2
	var paths []string
	for i := range 5 {
		p := writeCAD(i + 1)
		paths = append(paths, p)
		// Space mtimes slightly so LRU ordering is unambiguous across filesystems.
		if i > 0 {
			time.Sleep(15 * time.Millisecond)
		}
		res, err := kiln.Build(context.Background(), p, kiln.BuildOptions{
			CacheDir:      cacheDir,
			CacheMaxBytes: limit,
		})
		if err != nil {
			t.Fatalf("build %d: %v", i, err)
		}
		if res.CacheHit {
			t.Fatalf("build %d unexpectedly hit cache", i)
		}
	}

	gotSize := dirSizeBytes(t, cacheDir)
	if gotSize > limit {
		t.Errorf("cache size = %d bytes, exceeds CacheMaxBytes = %d", gotSize, limit)
	}

	// The newest entry must still hit cache, while the oldest entry was evicted.
	newest, err := kiln.Build(context.Background(), paths[len(paths)-1], kiln.BuildOptions{
		CacheDir:      cacheDir,
		CacheMaxBytes: limit,
	})
	if err != nil {
		t.Fatalf("newest rebuild: %v", err)
	}
	if !newest.CacheHit {
		t.Errorf("newest entry did not hit cache after LRU pruning")
	}
	oldest, err := kiln.Build(context.Background(), paths[0], kiln.BuildOptions{
		CacheDir:      cacheDir,
		CacheMaxBytes: limit,
	})
	if err != nil {
		t.Fatalf("oldest rebuild: %v", err)
	}
	if oldest.CacheHit {
		t.Errorf("oldest entry unexpectedly still in cache despite size bound")
	}
}

func TestBuildDeathwingCancellation(t *testing.T) {
	dwPath := filepath.Join("..", "..", "examples", "deathwing", "deathwing.sculpt.yaml")
	if _, err := os.Stat(dwPath); err != nil {
		t.Skipf("deathwing example not found: %v", err)
	}

	// Stabilize goroutine count before starting.
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	baseGoroutines := runtime.NumGoroutine()

	ctx, cancel := context.WithCancel(context.Background())
	var cancelAt time.Time
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancelAt = time.Now()
		cancel()
	}()

	res, err := kiln.Build(ctx, dwPath, kiln.BuildOptions{})
	stoppedIn := time.Since(cancelAt)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Build error = %v, want context.Canceled", err)
	}
	if res == nil || res.Scene != nil {
		t.Errorf("cancelled Build returned unexpected result: %+v", res)
	}
	if !slices.Contains(res.Dependencies, filepath.Clean(dwPath)) {
		t.Errorf("cancelled Build Dependencies = %v, want %q", res.Dependencies, dwPath)
	}
	t.Logf("deathwing.sculpt.yaml cancellation returned in %v after cancel()", stoppedIn)
	if stoppedIn > 1500*time.Millisecond {
		t.Errorf("cancellation took %v, want within ~1 s", stoppedIn)
	}

	// Verify no background workers remain running.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baseGoroutines+1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > baseGoroutines+2 {
		t.Errorf("goroutine leak after cancel: before=%d after=%d", baseGoroutines, after)
	}
}

func TestBuildDraftAndCachedExamples(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping heavy example build timing test in -short mode")
	}
	cacheDir := filepath.Join(t.TempDir(), "example-cache")

	examples := []struct {
		name     string
		path     string
		fullInCI bool
	}{
		{"cad_belt_buckle", filepath.Join("..", "..", "examples", "goblin", "cad", "belt_buckle.cad.yaml"), true},
		{"goblin_assembly", filepath.Join("..", "..", "examples", "goblin", "goblin.assembly.yaml"), true},
		{"deathwing_sculpt", filepath.Join("..", "..", "examples", "deathwing", "deathwing.sculpt.yaml"), false},
	}

	for _, ex := range examples {
		t.Run(ex.name, func(t *testing.T) {
			if _, err := os.Stat(ex.path); err != nil {
				t.Skipf("example not found: %v", err)
			}

			// 1. Draft build (always runs in CI).
			t0 := time.Now()
			draftRes, err := kiln.Build(context.Background(), ex.path, kiln.BuildOptions{
				Quality:  kiln.QualityDraft,
				CacheDir: cacheDir,
			})
			draftDur := time.Since(t0)
			if err != nil || kiln.HasErrors(draftRes.Diagnostics) || draftRes.Scene == nil {
				t.Fatalf("draft Build(%s): err=%v diags=%v", ex.name, err, draftRes.Diagnostics)
			}
			draftTris := countSceneTriangles(draftRes.Scene)
			if draftTris == 0 {
				t.Errorf("draft Build(%s) produced 0 triangles", ex.name)
			}

			// Verify draft scene renders non-black on CPU.
			sess, err := kiln.NewSession(draftRes.Scene, kiln.SessionOptions{Width: 48, Height: 36, MSAA: 1, Device: kiln.DeviceCPU})
			if err != nil {
				t.Fatalf("NewSession(draft %s): %v", ex.name, err)
			}
			defer sess.Close()
			img, st, err := sess.RenderActive()
			if err != nil || st.Triangles == 0 {
				t.Fatalf("RenderActive(draft %s): err=%v tris=%d", ex.name, err, st.Triangles)
			}
			if maxRGB, _ := imageBrightness(img); maxRGB == 0 {
				t.Errorf("draft %s rendered black", ex.name)
			}

			if !ex.fullInCI && os.Getenv("KILN_HEAVY_TESTS") == "" {
				// Still verify draft cache hit works even when full build is skipped on CI.
				tC := time.Now()
				draftCached, err := kiln.Build(context.Background(), ex.path, kiln.BuildOptions{
					Quality:  kiln.QualityDraft,
					CacheDir: cacheDir,
				})
				if err != nil || !draftCached.CacheHit || draftCached.CacheKey != draftRes.CacheKey {
					t.Fatalf("cached draft Build(%s): err=%v hit=%v", ex.name, err, draftCached.CacheHit)
				}
				t.Logf("%s: draft=%v (%d tris), draft_cached=%v (set KILN_HEAVY_TESTS=1 for full+cache timing)",
					ex.name, draftDur.Round(time.Millisecond), draftTris, time.Since(tC).Round(time.Millisecond))
				return
			}

			// 2. Full build (cold cache).
			t1 := time.Now()
			fullRes, err := kiln.Build(context.Background(), ex.path, kiln.BuildOptions{
				Quality:  kiln.QualityFull,
				CacheDir: cacheDir,
			})
			fullDur := time.Since(t1)
			if err != nil || kiln.HasErrors(fullRes.Diagnostics) || fullRes.Scene == nil {
				t.Fatalf("full Build(%s): err=%v diags=%v", ex.name, err, fullRes.Diagnostics)
			}
			if fullRes.CacheHit {
				t.Errorf("cold full Build(%s) unexpectedly hit cache", ex.name)
			}
			fullTris := countSceneTriangles(fullRes.Scene)
			if fullTris == 0 {
				t.Errorf("full Build(%s) produced 0 triangles", ex.name)
			}

			// 3. Cached full build (warm cache).
			t2 := time.Now()
			cachedRes, err := kiln.Build(context.Background(), ex.path, kiln.BuildOptions{
				Quality:  kiln.QualityFull,
				CacheDir: cacheDir,
			})
			cachedDur := time.Since(t2)
			if err != nil || kiln.HasErrors(cachedRes.Diagnostics) || cachedRes.Scene == nil {
				t.Fatalf("cached Build(%s): err=%v diags=%v", ex.name, err, cachedRes.Diagnostics)
			}
			if !cachedRes.CacheHit {
				t.Errorf("warm full Build(%s) missed cache", ex.name)
			}
			if cachedRes.CacheKey != fullRes.CacheKey {
				t.Errorf("cached key %q != full key %q", cachedRes.CacheKey, fullRes.CacheKey)
			}
			cachedTris := countSceneTriangles(cachedRes.Scene)
			if cachedTris != fullTris {
				t.Errorf("cached triangles = %d, want %d", cachedTris, fullTris)
			}
			if _, ok, err := cachedRes.Scene.Bounds(""); err != nil || !ok {
				t.Fatalf("Bounds(cached %s): ok=%v err=%v", ex.name, ok, err)
			}
			if _, ok := cachedRes.Scene.ActiveCamera(48.0 / 36.0); !ok {
				t.Fatalf("ActiveCamera(cached %s) returned false", ex.name)
			}

			t.Logf("%s: draft=%v (%d tris), full=%v (%d tris), cached=%v (%d tris), deps=%d",
				ex.name, draftDur.Round(time.Millisecond), draftTris,
				fullDur.Round(time.Millisecond), fullTris,
				cachedDur.Round(time.Millisecond), cachedTris,
				len(fullRes.Dependencies))
		})
	}
}

func TestSpecsAPI(t *testing.T) {
	formats := kiln.Formats()
	if len(formats) < 9 {
		t.Fatalf("Formats() = %v, expected at least 9 formats", formats)
	}
	for _, want := range []string{"cad", "sculpt", "strokes", "localize", "scatter", "soundscape", "curve", "skin", "kitbash", "trim", "pose", "ragdoll", "lattice", "hooks", "rigidbody", "joints", "soundmap", "tween", "rbf", "ikchain", "drivers", "matanim", "roadnet", "hairguides", "texlayer", "surfacetype", "namelint", "budgetfit", "skeleton2d", "scene"} {
		if !slices.Contains(formats, want) {
			t.Errorf("Formats() = %v, lacks %s", formats, want)
		}
	}
	idx, err := kiln.Spec("")
	if err != nil || !strings.Contains(idx, "sculpt:") || !strings.Contains(idx, "cad:") {
		t.Fatalf("Spec(\"\"): err=%v text=%q", err, idx)
	}
	all, err := kiln.Specs()
	if err != nil {
		t.Fatalf("Specs(): %v", err)
	}
	if len(all) != len(formats) {
		t.Fatalf("len(Specs()) = %d, want %d", len(all), len(formats))
	}
	for _, f := range formats {
		s, err := kiln.Spec(f)
		if err != nil || s != all[f] || !strings.HasPrefix(s, "kiln "+f+": ") {
			t.Errorf("Spec(%q): err=%v prefix ok=%v", f, err, strings.HasPrefix(s, "kiln "+f+": "))
		}
		sc, err := kiln.Schema(f)
		if err != nil || len(sc) == 0 {
			t.Errorf("Schema(%q): err=%v len=%d", f, err, len(sc))
		}
	}
	if _, err := kiln.Spec("nonexistent"); err == nil {
		t.Error("Spec(nonexistent) expected error")
	}
	if _, err := kiln.Schema("nonexistent"); err == nil {
		t.Error("Schema(nonexistent) expected error")
	}
}

func TestCheckFS(t *testing.T) {
	fsys := fstest.MapFS{
		"scene.scene.yaml": &fstest.MapFile{Data: []byte(testSphereSceneYAML)},
		"broken.scene.yaml": &fstest.MapFile{Data: []byte(`version: 4
name: Broken
layers:
  - name: main
    objects:
      - id: bad
        unknownField: true
`)},
		"part.cad.yaml":    &fstest.MapFile{Data: []byte(testMinimalCADYAML)},
		"form.sculpt.yaml": &fstest.MapFile{Data: []byte(testMinimalSculptYAML)},
		"hop2d.scene.yaml": &fstest.MapFile{Data: []byte(`version: 3
name: Minimal2D
virtualWidth: 64
virtualHeight: 36
layers:
  - name: main
    space: world
    objects:
      - id: block
        x: 0
        "y": 0
`)},
		"escape.scene.yaml": &fstest.MapFile{Data: []byte(`version: 4
name: Escape
layers:
  - name: main
    objects:
      - id: leaked
        model:
          file: ../outside.glb
`)},
	}

	// Valid scene, CAD, sculpt, and 2D scene pass with zero errors and record dependencies.
	for _, name := range []string{"scene.scene.yaml", "part.cad.yaml", "form.sculpt.yaml", "hop2d.scene.yaml"} {
		res, err := kiln.CheckFS(context.Background(), fsys, name, kiln.CheckOptions{})
		if err != nil {
			t.Errorf("CheckFS(%s) err = %v", name, err)
			continue
		}
		if kiln.HasErrors(res.Diagnostics) {
			t.Errorf("CheckFS(%s) unexpected errors: %v", name, res.Diagnostics)
		}
		if !slices.Contains(res.Dependencies, name) {
			t.Errorf("CheckFS(%s) Dependencies %v missing %q", name, res.Dependencies, name)
		}
	}

	// Broken scene produces structured diagnostics with file and line info without rendering.
	resBroken, err := kiln.CheckFS(context.Background(), fsys, "broken.scene.yaml", kiln.CheckOptions{})
	if err != nil {
		t.Fatalf("CheckFS(broken) returned unexpected err: %v", err)
	}
	if !kiln.HasErrors(resBroken.Diagnostics) {
		t.Fatalf("CheckFS(broken) expected error diagnostics, got %v", resBroken.Diagnostics)
	}
	if resBroken.Diagnostics[0].File == "" {
		t.Errorf("CheckFS(broken) diagnostic missing File: %+v", resBroken.Diagnostics[0])
	}

	// Escaping fs.FS via relative parent traversal fails cleanly.
	resEsc, err := kiln.CheckFS(context.Background(), fsys, "escape.scene.yaml", kiln.CheckOptions{})
	if err == nil && !kiln.HasErrors(resEsc.Diagnostics) {
		t.Errorf("CheckFS(escape) unexpectedly succeeded: diags=%v", resEsc.Diagnostics)
	}
	if _, err := kiln.CheckFS(context.Background(), fsys, "../outside.scene.yaml", kiln.CheckOptions{}); err == nil {
		t.Errorf("CheckFS(../outside.scene.yaml) expected confinement error")
	}
}

func TestBuildParamsAndSeedCacheKey(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	sculptYAML := `version: 1
name: param_blob
resolution: 16
seed: 1
params:
  r: 0.4
primitives:
  - name: core
    shape: sphere
    pos: [0, 0.5, 0]
    radius: "r + rand(0.0, 0.25)"
`
	sculptPath := filepath.Join(dir, "param_blob.sculpt.yaml")
	if err := os.WriteFile(sculptPath, []byte(sculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	seed1 := int64(1)
	seed2 := int64(99)

	// Base build (seed=1, r=0.4)
	rBase, err := kiln.Build(context.Background(), sculptPath, kiln.BuildOptions{
		CacheDir: cacheDir,
		Params:   map[string]float64{"r": 0.4},
		Seed:     &seed1,
	})
	if err != nil || kiln.HasErrors(rBase.Diagnostics) || rBase.Scene == nil {
		t.Fatalf("base Build: err=%v diags=%v", err, rBase.Diagnostics)
	}
	if rBase.CacheHit {
		t.Fatal("first Build unexpectedly hit cache")
	}

	// Same params & seed -> cache hit with identical key.
	rHit, err := kiln.Build(context.Background(), sculptPath, kiln.BuildOptions{
		CacheDir: cacheDir,
		Params:   map[string]float64{"r": 0.4},
		Seed:     &seed1,
	})
	if err != nil || !rHit.CacheHit || rHit.CacheKey != rBase.CacheKey {
		t.Fatalf("repeat Build: err=%v hit=%v key=%q want %q", err, rHit.CacheHit, rHit.CacheKey, rBase.CacheKey)
	}

	// Different param -> different CacheKey, cache miss, different bounds.
	rParam, err := kiln.Build(context.Background(), sculptPath, kiln.BuildOptions{
		CacheDir: cacheDir,
		Params:   map[string]float64{"r": 0.8},
		Seed:     &seed1,
	})
	if err != nil || kiln.HasErrors(rParam.Diagnostics) || rParam.Scene == nil {
		t.Fatalf("param Build: err=%v diags=%v", err, rParam.Diagnostics)
	}
	if rParam.CacheHit || rParam.CacheKey == rBase.CacheKey {
		t.Fatalf("different param did not invalidate cache: hit=%v key=%q base=%q", rParam.CacheHit, rParam.CacheKey, rBase.CacheKey)
	}
	bBase, _, _ := rBase.Scene.Bounds("")
	bParam, _, _ := rParam.Scene.Bounds("")
	if bParam.Max.X-bParam.Min.X <= bBase.Max.X-bBase.Min.X {
		t.Errorf("param r=0.8 did not enlarge sculpt: base width=%v param width=%v", bBase.Max.X-bBase.Min.X, bParam.Max.X-bParam.Min.X)
	}

	// Different seed -> different CacheKey, cache miss, different bounds.
	rSeed, err := kiln.Build(context.Background(), sculptPath, kiln.BuildOptions{
		CacheDir: cacheDir,
		Params:   map[string]float64{"r": 0.4},
		Seed:     &seed2,
	})
	if err != nil || kiln.HasErrors(rSeed.Diagnostics) || rSeed.Scene == nil {
		t.Fatalf("seed Build: err=%v diags=%v", err, rSeed.Diagnostics)
	}
	if rSeed.CacheHit || rSeed.CacheKey == rBase.CacheKey {
		t.Fatalf("different seed did not invalidate cache: hit=%v key=%q base=%q", rSeed.CacheHit, rSeed.CacheKey, rBase.CacheKey)
	}

	// Nil seed (file default) vs explicit seed=1 must also produce distinct keys
	// so changing the file's seed or toggling Seed stays unambiguous.
	rDefaultSeed, err := kiln.Build(context.Background(), sculptPath, kiln.BuildOptions{
		CacheDir: cacheDir,
		Params:   map[string]float64{"r": 0.4},
	})
	if err != nil || kiln.HasErrors(rDefaultSeed.Diagnostics) {
		t.Fatalf("default seed Build: err=%v diags=%v", err, rDefaultSeed.Diagnostics)
	}
	if rDefaultSeed.CacheKey == rBase.CacheKey {
		t.Errorf("nil Seed and explicit Seed=1 produced identical CacheKey %q", rDefaultSeed.CacheKey)
	}
}

func countSceneTriangles(sc *kiln.Scene) int {
	if sc == nil || sc.Built() == nil {
		return 0
	}
	total := 0
	for _, d := range sc.Built().Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			if len(p.Mesh.Indices) >= 3 {
				total += len(p.Mesh.Indices) / 3
			} else {
				total += len(p.Mesh.Positions) / 3
			}
		}
	}
	return total
}

func dirSizeBytes(t *testing.T, root string) int64 {
	t.Helper()
	var total int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return total
}

// TestCheckFSRefusesFilesItCannotRead holds CheckFS to a clear error, not a scene's YAML decode error, for a binary model it does not read, a STEP file and another of kiln's formats.
func TestCheckFSRefusesFilesItCannotRead(t *testing.T) {
	fsys := fstest.MapFS{
		"shelf.fbx":             &fstest.MapFile{Data: []byte("Kaydara FBX Binary  \x00\x1a\x00")},
		"bracket.step":          &fstest.MapFile{Data: []byte("ISO-10303-21;\nHEADER;\n")},
		"staves.texture.yaml":   &fstest.MapFile{Data: []byte("version: 1\nsize: 512\n")},
		"hand.fist-l.pose.yaml": &fstest.MapFile{Data: []byte("version: 1\n")},
	}
	for name, want := range map[string]string{
		"shelf.fbx":             "convert other models to .glb with kiln convert",
		"bracket.step":          "is a STEP file, which kiln writes but does not read",
		"staves.texture.yaml":   "is a texture, not a scene",
		"hand.fist-l.pose.yaml": "kiln spec pose lists its keys",
	} {
		_, err := kiln.CheckFS(context.Background(), fsys, name, kiln.CheckOptions{})
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "yaml:") {
			t.Errorf("CheckFS(%s) err = %v, want one containing %q", name, err, want)
		}
	}
}
