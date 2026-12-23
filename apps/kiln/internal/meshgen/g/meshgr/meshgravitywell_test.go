package meshgr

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

func TestMeshGravityWellStylesAndMeshValidity(t *testing.T) {
	styles := []string{"core", "lift", "singularity"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mgrwBuild(mgrwOptions{
				Style:  style,
				Rings:  3,
				Pylons: 4,
				Active: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mgrwBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected non-empty mesh, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Materials < 6 || rep.Submeshes != rep.Materials {
				t.Fatalf("%s: expected >= 6 materials, got mats=%d submeshes=%d", style, rep.Materials, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded on y=0, got boundsMinY=%f", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s: expected tall sci-fi assembly height, got boundsMaxY=%f", style, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s/%s: invalid vertex/index counts (%d/%d)", style, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s/%s: mismatched attribute lengths", style, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if !mgrwIsFinite(float64(pos.X)) || !mgrwIsFinite(float64(pos.Y)) || !mgrwIsFinite(float64(pos.Z)) {
							t.Fatalf("%s/%s: non-finite position at %d", style, p.Material.Name, i)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if !mgrwIsFinite(float64(uv.X)) || !mgrwIsFinite(float64(uv.Y)) {
							t.Fatalf("%s/%s: non-finite UV at %d", style, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s/%s: non-unit normal at %d: len=%f", style, p.Material.Name, i, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s/%s: out-of-range index %d >= %d", style, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshGravityWellFlagsAndScaling(t *testing.T) {
	// Non-uniform width/depth/height scaling must match requested bounds, stay grounded, and preserve unit normals.
	built, rep, err := mgrwBuild(mgrwOptions{
		Style:  "core",
		Width:  6.0,
		Depth:  4.5,
		Height: 7.2,
		Rings:  4,
		Pylons: 6,
		Active: true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: boundsMinY=%f", rep.BoundsMin[1])
	}
	if math.Abs(rep.Width-6.0) > 1e-3 || math.Abs(rep.Depth-4.5) > 1e-3 || math.Abs(rep.Height-7.2) > 1e-3 {
		t.Fatalf("expected 6.0x4.5x7.2, got %.4fx%.4fx%.4f", rep.Width, rep.Depth, rep.Height)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale in %s[%d]: %f", p.Material.Name, i, l)
				}
			}
		}
	}

	// Rings count increases geometry across all styles.
	for _, style := range []string{"core", "lift", "singularity"} {
		_, r2, err := mgrwBuild(mgrwOptions{Style: style, Rings: 2, Pylons: 4, Active: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s rings=2: %v", style, err)
		}
		_, r6, err := mgrwBuild(mgrwOptions{Style: style, Rings: 6, Pylons: 4, Active: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s rings=6: %v", style, err)
		}
		if r6.Triangles <= r2.Triangles {
			t.Fatalf("%s: expected more triangles with 6 rings (%d) than 2 rings (%d)", style, r6.Triangles, r2.Triangles)
		}
	}

	// Pylons count increases geometry.
	_, p3, err := mgrwBuild(mgrwOptions{Style: "singularity", Rings: 3, Pylons: 3, Active: true, Seed: 5})
	if err != nil {
		t.Fatalf("pylons=3: %v", err)
	}
	_, p8, err := mgrwBuild(mgrwOptions{Style: "singularity", Rings: 3, Pylons: 8, Active: true, Seed: 5})
	if err != nil {
		t.Fatalf("pylons=8: %v", err)
	}
	if p8.Triangles <= p3.Triangles {
		t.Fatalf("expected more triangles with 8 pylons (%d) than 3 pylons (%d)", p8.Triangles, p3.Triangles)
	}

	// Active=false removes emissive & beam materials.
	_, actRep, err := mgrwBuild(mgrwOptions{Style: "lift", Rings: 3, Pylons: 4, Active: true, Seed: 1})
	if err != nil {
		t.Fatalf("active=true: %v", err)
	}
	_, inactRep, err := mgrwBuild(mgrwOptions{Style: "lift", Rings: 3, Pylons: 4, Active: false, Seed: 1})
	if err != nil {
		t.Fatalf("active=false: %v", err)
	}
	if actRep.Materials <= inactRep.Materials {
		t.Fatalf("expected active=true to have more materials: active=%d inactive=%d", actRep.Materials, inactRep.Materials)
	}

	// Field color presets and custom hex succeed.
	for _, fc := range []string{"violet", "cyan", "amber", "#44ff88"} {
		_, fcRep, err := mgrwBuild(mgrwOptions{Style: "core", FieldColor: fc, Active: true, Seed: 1})
		if err != nil {
			t.Fatalf("field-color %q failed: %v", fc, err)
		}
		if !strings.HasPrefix(fcRep.FieldColor, "#") || len(fcRep.FieldColor) != 7 {
			t.Fatalf("expected resolved #RRGGBB hex for %q, got %q", fc, fcRep.FieldColor)
		}
	}
}

func TestMeshGravityWellDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mgrwOptions{
		Style:      "singularity",
		Width:      5.0,
		Depth:      5.0,
		Height:     6.0,
		Rings:      4,
		Pylons:     6,
		FieldColor: "violet",
		Active:     true,
		Seed:       77,
	}
	if _, err := mgrwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgrwWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	a, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	b, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(a), len(b))
	}
}

func TestMeshGravityWellCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCore := filepath.Join(dir, "core.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gravitywell",
		"-style", "core",
		"-width", "4.8",
		"-depth", "4.8",
		"-height", "5.4",
		"-rings", "4",
		"-pylons", "5",
		"-field-color", "cyan",
		"-active=true",
		"-seed", "9",
		"-json",
		"-o", outCore,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gravitywell core exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "core" {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if doc.Rings != 4 || doc.Pylons != 5 || doc.FieldColor != "#1fe0ff" || !doc.Active {
		t.Fatalf("unexpected report fields: %+v", doc.mgrwReport)
	}

	glbData, err := os.ReadFile(outCore)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(glbData, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) < 6 {
		t.Fatalf("expected valid glTF meshes & materials, got meshes=%d mats=%d", len(parsed.Meshes), len(parsed.Materials))
	}

	// Plain text output mode.
	outLift := filepath.Join(dir, "lift.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "gravitywell", "-style", "lift", "-o", outLift}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gravitywell lift exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=lift") {
		t.Fatalf("expected human summary with style=lift, got %q", stdout.String())
	}

	// Usage error cases.
	badCases := [][]string{
		{"gen", "mesh", "gravitywell"},
		{"gen", "mesh", "gravitywell", "-o", outLift, "extra"},
		{"gen", "mesh", "gravitywell", "-o", outLift, "-style", "unknown"},
		{"gen", "mesh", "gravitywell", "-o", outLift, "-width", "-1"},
		{"gen", "mesh", "gravitywell", "-o", outLift, "-rings", "1"},
		{"gen", "mesh", "gravitywell", "-o", outLift, "-pylons", "12"},
		{"gen", "mesh", "gravitywell", "-o", outLift, "-field-color", "notacolor"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, code, stderr.String())
		}
	}
}
