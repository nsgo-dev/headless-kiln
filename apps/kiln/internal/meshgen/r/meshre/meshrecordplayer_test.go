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

func TestMeshRecordPlayerAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		wantEmissive bool
		minSubmeshes int
	}{
		{name: "hifi", wantEmissive: false, minSubmeshes: 6},
		{name: "console", wantEmissive: false, minSubmeshes: 8},
		{name: "suitcase", wantEmissive: false, minSubmeshes: 6},
		{name: "dj", wantEmissive: true, minSubmeshes: 7},
		{name: "audiophile", wantEmissive: true, minSubmeshes: 8},
		{name: "crate", wantEmissive: false, minSubmeshes: 8},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "recordplayer",
				"-preset", tc.name,
				"-out", out,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrcpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s unmarshal json: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != tc.name || doc.Output != out {
				t.Fatalf("preset %s unexpected doc header: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("preset %s empty mesh: verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
			}
			if doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("preset %s submeshes=%d, want >= %d (materials=%v)", tc.name, doc.Submeshes, tc.minSubmeshes, doc.Materials)
			}
			if doc.HasEmissive != tc.wantEmissive {
				t.Fatalf("preset %s hasEmissive=%t, want %t", tc.name, doc.HasEmissive, tc.wantEmissive)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid Y bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("preset %s read glb: %v", tc.name, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("preset %s gltf.Load failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s gltf materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshRecordPlayerFlagsAndMeshValidity(t *testing.T) {
	// Verify all finishes, cover/cover-open, scale, and records count.
	finishes := []string{"walnut", "black", "silver", "teal", "red"}
	for _, fin := range finishes {
		built, rep, err := mrcpBuild(mrcpOptions{
			preset:    "hifi",
			scale:     1.5,
			cover:     true,
			coverOpen: true,
			records:   6,
			finish:    fin,
			seed:      42,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		if rep.Finish != fin {
			t.Fatalf("finish %s: got %q", fin, rep.Finish)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("finish %s not grounded: %v", fin, rep.BoundsMin)
		}
		// Validate every vertex, normal, UV, and triangle index.
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nVerts := len(p.Mesh.Positions)
				if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
					t.Fatalf("finish %s part %s attribute length mismatch", fin, p.Material.Name)
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("finish %s part %s invalid index count %d", fin, p.Material.Name, len(p.Mesh.Indices))
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("finish %s part %s non-finite position at %d: %v", fin, p.Material.Name, i, v)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("finish %s part %s non-unit normal at %d: %v (len=%f)", fin, p.Material.Name, i, n, l)
					}
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("finish %s part %s index %d out of range %d", fin, p.Material.Name, idx, nVerts)
					}
				}
			}
		}
	}

	// Cover open increases overall height compared to closed cover.
	_, closedRep, err := mrcpBuild(mrcpOptions{preset: "hifi", scale: 1, cover: true, coverOpen: false, seed: 1})
	if err != nil {
		t.Fatalf("closed cover build: %v", err)
	}
	_, openRep, err := mrcpBuild(mrcpOptions{preset: "hifi", scale: 1, cover: true, coverOpen: true, seed: 1})
	if err != nil {
		t.Fatalf("open cover build: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.05 {
		t.Fatalf("expected open cover height (%.3f) > closed cover height (%.3f)", openRep.BoundsMax[1], closedRep.BoundsMax[1])
	}

	// Cover=false removes acrylic dust cover submesh.
	_, noCoverRep, err := mrcpBuild(mrcpOptions{preset: "hifi", scale: 1, cover: false, seed: 1})
	if err != nil {
		t.Fatalf("no-cover build: %v", err)
	}
	if noCoverRep.Submeshes >= closedRep.Submeshes {
		t.Fatalf("expected fewer submeshes without cover: noCover=%d closed=%d", noCoverRep.Submeshes, closedRep.Submeshes)
	}

	// Records count 0 vs 12 in crate increases triangle count significantly.
	_, crateEmpty, err := mrcpBuild(mrcpOptions{preset: "crate", scale: 1, cover: true, records: 0, seed: 3})
	if err != nil {
		t.Fatalf("empty crate build: %v", err)
	}
	_, crateFull, err := mrcpBuild(mrcpOptions{preset: "crate", scale: 1, cover: true, records: 12, seed: 3})
	if err != nil {
		t.Fatalf("full crate build: %v", err)
	}
	if crateFull.Triangles <= crateEmpty.Triangles {
		t.Fatalf("expected full crate tris (%d) > empty crate tris (%d)", crateFull.Triangles, crateEmpty.Triangles)
	}
}

func TestMeshRecordPlayerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "recordplayer", "-preset", "console", "-records", "10", "-finish", "walnut", "-cover-open", "-seed", "99", "-out", outA}
	argsB := []string{"gen", "mesh", "recordplayer", "-preset", "console", "-records", "10", "-finish", "walnut", "-cover-open", "-seed", "99", "-out", outB}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderrB.String())
	}
	if !strings.Contains(stdoutA.String(), "preset=console") || !strings.Contains(stdoutA.String(), "records=10") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical deterministic GLB outputs (lenA=%d lenB=%d)", len(dataA), len(dataB))
	}
}

func TestMeshRecordPlayerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "recordplayer"},
		{"gen", "mesh", "recordplayer", "extra.glb", "-out", out},
		{"gen", "mesh", "recordplayer", "-preset", "bogus", "-out", out},
		{"gen", "mesh", "recordplayer", "-scale", "0", "-out", out},
		{"gen", "mesh", "recordplayer", "-scale", "-1.5", "-out", out},
		{"gen", "mesh", "recordplayer", "-records", "-1", "-out", out},
		{"gen", "mesh", "recordplayer", "-records", "13", "-out", out},
		{"gen", "mesh", "recordplayer", "-finish", "neon", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
