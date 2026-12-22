package meshre

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRevolverPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		wantMinMats  int
		wantExtraMat string
	}{
		{name: "western", wantMinMats: 5},
		{name: "snubnose", wantMinMats: 5},
		{name: "magnum", wantMinMats: 5},
		{name: "topbreak", wantMinMats: 5},
		{name: "tactical", wantMinMats: 6, wantExtraMat: "revolver_laser"},
		{name: "holster", wantMinMats: 6, wantExtraMat: "revolver_holster"},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := mrvlOptions{
				Preset:     tc.name,
				Scale:      1.0,
				BarrelLen:  1.0,
				Chambers:   6,
				Cartridges: 4,
				Finish:     "blued",
				Seed:       7,
			}
			built, rep, err := mrvlBuild(opts)
			if err != nil {
				t.Fatalf("mrvlBuild(%s): %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.wantMinMats {
				t.Fatalf("%s: got %d submeshes, want >= %d", tc.name, rep.Submeshes, tc.wantMinMats)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded boundsMin.Y=0, got %v", tc.name, rep.BoundsMin)
			}
			if tc.wantExtraMat != "" {
				found := false
				for _, m := range rep.Materials {
					if m == tc.wantExtraMat {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("%s: expected material %q in %v", tc.name, tc.wantExtraMat, rep.Materials)
				}
			}

			// Validate every vertex, normal, UV, and triangle index.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %d: attribute length mismatch pos=%d norm=%d uv=%d",
							tc.name, p.MeshID, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d: invalid index count %d", tc.name, p.MeshID, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if !mrvlIsFinite(float64(pos.X)) || !mrvlIsFinite(float64(pos.Y)) || !mrvlIsFinite(float64(pos.Z)) {
							t.Fatalf("%s part %d vert %d: non-finite pos %v", tc.name, p.MeshID, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mrvlIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %d vert %d: non-unit normal %v (len=%v)", tc.name, p.MeshID, i, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %d: index %d out of range [0,%d)", tc.name, p.MeshID, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshRevolverFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options produce byte-identical GLB output.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mrvlOptions{
		Preset:     "western",
		Scale:      1.25,
		BarrelLen:  1.4,
		Chambers:   8,
		Cartridges: 6,
		Finish:     "chrome",
		Seed:       42,
	}
	if _, err := mrvlWriteGLB(outA, opts); err != nil {
		t.Fatalf("mrvlWriteGLB A: %v", err)
	}
	if _, err := mrvlWriteGLB(outB, opts); err != nil {
		t.Fatalf("mrvlWriteGLB B: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB bytes for identical options")
	}

	// Barrel length multiplier visibly changes X extent.
	_, repShort, err := mrvlBuild(mrvlOptions{Preset: "western", Scale: 1, BarrelLen: 0.5, Chambers: 6, Finish: "blued", Seed: 1})
	if err != nil {
		t.Fatalf("short barrel: %v", err)
	}
	_, repLong, err := mrvlBuild(mrvlOptions{Preset: "western", Scale: 1, BarrelLen: 2.0, Chambers: 6, Finish: "blued", Seed: 1})
	if err != nil {
		t.Fatalf("long barrel: %v", err)
	}
	if repLong.BoundsMax[0] <= repShort.BoundsMax[0]+0.1 {
		t.Fatalf("expected -barrel-len 2.0 to extend barrel past 0.5: shortMaxX=%.4f longMaxX=%.4f", repShort.BoundsMax[0], repLong.BoundsMax[0])
	}

	// Chamber counts 5, 6, 8 all succeed and produce distinct triangle counts.
	trisByChambers := map[int]int{}
	for _, ch := range []int{5, 6, 8} {
		_, rep, err := mrvlBuild(mrvlOptions{Preset: "magnum", Scale: 1, BarrelLen: 1, Chambers: ch, Finish: "weathered", Seed: 1})
		if err != nil {
			t.Fatalf("chambers=%d: %v", ch, err)
		}
		trisByChambers[ch] = rep.Triangles
	}
	if !(trisByChambers[5] < trisByChambers[6] && trisByChambers[6] < trisByChambers[8]) {
		t.Fatalf("expected strictly increasing triangles for 5 < 6 < 8 chambers, got %v", trisByChambers)
	}

	// All finishes succeed.
	for _, fin := range []string{"blued", "chrome", "brass", "tactical", "weathered"} {
		if _, _, err := mrvlBuild(mrvlOptions{Preset: "topbreak", Scale: 1, BarrelLen: 1, Chambers: 6, Finish: fin, Seed: 1}); err != nil {
			t.Fatalf("finish=%s: %v", fin, err)
		}
	}
}

func TestMeshRevolverCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHolster := filepath.Join(dir, "holster.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "revolver",
		"-preset", "holster",
		"-finish", "brass",
		"-scale", "1.5",
		"-barrel-len", "1.2",
		"-chambers", "6",
		"-cartridges", "6",
		"-seed", "19",
		"-json",
		"-out", outHolster,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshrevolver holster exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrvlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHolster ||
		doc.Preset != "holster" || doc.Finish != "brass" || doc.Chambers != 6 ||
		doc.Cartridges != 6 || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHolster)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in holster GLB, got %d", len(g.Materials))
	}

	// Plain text run for tactical preset.
	outTac := filepath.Join(dir, "tactical.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "revolver",
		"-preset", "tactical",
		"-finish", "tactical",
		"-chambers", "8",
		"-out", outTac,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshrevolver tactical exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTac) || !strings.Contains(stdout.String(), "preset=tactical") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRevolverCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "revolver"},
		{"gen", "mesh", "revolver", "extra.glb", "-out", outPath},
		{"gen", "mesh", "revolver", "-preset", "flintlock", "-out", outPath},
		{"gen", "mesh", "revolver", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "revolver", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "revolver", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "revolver", "-barrel-len", "0.4", "-out", outPath},
		{"gen", "mesh", "revolver", "-barrel-len", "2.1", "-out", outPath},
		{"gen", "mesh", "revolver", "-chambers", "4", "-out", outPath},
		{"gen", "mesh", "revolver", "-chambers", "7", "-out", outPath},
		{"gen", "mesh", "revolver", "-cartridges", "-1", "-out", outPath},
		{"gen", "mesh", "revolver", "-cartridges", "13", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
