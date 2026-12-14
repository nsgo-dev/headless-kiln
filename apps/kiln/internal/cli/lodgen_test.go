package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLILODSphereMesh(rings, segs int, radius float32) render3d.Mesh {
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			nx := float32(sinPhi * math.Cos(theta))
			ny := float32(cosPhi)
			nz := float32(sinPhi * math.Sin(theta))
			pos = append(pos, math3d.Vec3{X: nx * radius, Y: ny * radius, Z: nz * radius})
			nrm = append(nrm, math3d.Vec3{X: nx, Y: ny, Z: nz})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := segs + 1
	var idx []uint32
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := uint32(r*stride + s)
			b := uint32((r+1)*stride + s)
			c := uint32((r+1)*stride + s + 1)
			d := uint32(r*stride + s + 1)
			if r > 0 {
				idx = append(idx, a, b, d)
			}
			if r < rings-1 {
				idx = append(idx, b, c, d)
			}
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestLODGenCLIOutDirAndManifest(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero_orb.glb")
	outDir := filepath.Join(dir, "lods")

	writeTransformedTestGLB(t, inPath, "orb", makeCLILODSphereMesh(16, 24, 1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"lodgen", inPath, "-out-dir", outDir, "-preset", "hero", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln lodgen exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc lodgenResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "lodgen" || doc.Preset != "hero" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if len(doc.Levels) != 4 {
		t.Fatalf("expected 4 levels for hero preset, got %d", len(doc.Levels))
	}

	// Verify manifest file and per-level GLB files.
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "lods.json"))
	if err != nil {
		t.Fatalf("read lods.json: %v", err)
	}
	var manifest lodgenManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("unmarshal lods.json: %v", err)
	}
	if len(manifest.Levels) != 4 {
		t.Fatalf("manifest levels = %d, want 4", len(manifest.Levels))
	}

	wantFiles := []string{"hero_orb_LOD0.glb", "hero_orb_LOD1.glb", "hero_orb_LOD2.glb", "hero_orb_LOD3.glb"}
	for i, lv := range manifest.Levels {
		if lv.File != wantFiles[i] {
			t.Fatalf("manifest level %d file = %q, want %q", i, lv.File, wantFiles[i])
		}
		if _, err := os.Stat(filepath.Join(outDir, lv.File)); err != nil {
			t.Fatalf("missing exported file %s: %v", lv.File, err)
		}
		if i > 0 {
			prev := manifest.Levels[i-1]
			if lv.Triangles >= prev.Triangles {
				t.Fatalf("LOD%d tris (%d) >= LOD%d tris (%d)", i, lv.Triangles, i-1, prev.Triangles)
			}
			if lv.ScreenSize <= 0 || lv.ScreenSize >= prev.ScreenSize {
				t.Fatalf("LOD%d screenSize (%g) not strictly < LOD%d (%g)", i, lv.ScreenSize, i-1, prev.ScreenSize)
			}
			if lv.MaxError <= 0 || lv.MeanError <= 0 {
				t.Fatalf("LOD%d expected positive error, got max=%g mean=%g", i, lv.MaxError, lv.MeanError)
			}
		}
	}
}

func TestLODGenCLICombinedGLBAndCustomRatios(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "barrel.glb")
	combinedPath := filepath.Join(dir, "barrel_lods.glb")

	writeTransformedTestGLB(t, inPath, "barrel", makeCLILODSphereMesh(14, 20, 0.75), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"lodgen", inPath, "-o", combinedPath, "-ratios", "1.0,0.5,0.2", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln lodgen -o exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc lodgenResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.CombinedFile != combinedPath || doc.CombinedBytes == 0 {
		t.Fatalf("unexpected combined result: %+v", doc)
	}
	if len(doc.Levels) != 3 {
		t.Fatalf("expected 3 levels, got %d", len(doc.Levels))
	}

	raw, err := os.ReadFile(combinedPath)
	if err != nil {
		t.Fatalf("read combined glb: %v", err)
	}
	gdoc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	found := map[string]bool{}
	for _, n := range gdoc.Nodes {
		found[n.Name] = true
	}
	for _, want := range []string{"barrel_LOD0", "barrel_LOD1", "barrel_LOD2"} {
		if !found[want] {
			t.Fatalf("combined GLB missing node %q; got %v", want, found)
		}
	}
}

func TestLODGenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	writeTransformedTestGLB(t, inPath, "box", makeCLILODSphereMesh(8, 12, 0.5), math3d.TransformIdentity())

	cases := [][]string{
		{"lodgen", "-json"},
		{"lodgen", inPath, "-preset", "ultra", "-json"},
		{"lodgen", inPath, "-ratios", "0.5,0.8", "-json"},
		{"lodgen", inPath, "-o", filepath.Join(dir, "bad.obj"), "-json"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
		var env result
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Fatalf("args %v: invalid json error envelope: %v\n%s", args, err, stdout.String())
		}
		if env.OK || env.Command != "lodgen" || env.Error == "" {
			t.Fatalf("args %v: unexpected envelope %+v", args, env)
		}
	}
}
