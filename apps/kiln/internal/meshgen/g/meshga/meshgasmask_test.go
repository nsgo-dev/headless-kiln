package meshga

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

func TestMeshGasMaskAllPresetsAndValidity(t *testing.T) {
	presets := []string{"tactical", "vintage", "industrial", "plague", "scifi", "stand"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, "gasmask-"+preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gasmask",
				"-preset", preset,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshgasmask %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mgsmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected report header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 || len(doc.Materials) < 5 {
				t.Fatalf("expected rich multi-material mesh for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					preset, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("%s invalid Y bounds: min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}

			if preset == "vintage" {
				if doc.Filters != 1 || !doc.Hose {
					t.Fatalf("expected vintage defaults filters=1 hose=true, got filters=%d hose=%v", doc.Filters, doc.Hose)
				}
			} else {
				if doc.Filters != 2 || doc.Hose {
					t.Fatalf("expected %s defaults filters=2 hose=false, got filters=%d hose=%v", preset, doc.Filters, doc.Hose)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output GLB: %v", err)
			}
			if len(raw) != doc.Bytes {
				t.Fatalf("file size %d != report bytes %d", len(raw), doc.Bytes)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) < 5 {
				t.Fatalf("%s expected >= 5 materials in GLB, got %d", preset, len(g.Materials))
			}

			// Validate mesh buffers directly via mgsmBuild.
			built, _, err := mgsmBuild(mgsmOptions{
				Preset:  preset,
				Scale:   doc.Scale,
				Filters: doc.Filters,
				Hose:    doc.Hose,
				Tint:    doc.Tint,
				Seed:    doc.Seed,
			})
			if err != nil {
				t.Fatalf("mgsmBuild(%s): %v", preset, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: verts=%d indices=%d", preset, part.MeshID, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %d mismatched attribute lengths", preset, part.MeshID)
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %d non-finite position at %d: %+v", preset, part.MeshID, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d non-unit normal at %d: %+v (len=%v)", preset, part.MeshID, i, n, l)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %d index[%d]=%d out of range [0,%d)", preset, part.MeshID, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshGasMaskFlagsAndTints(t *testing.T) {
	dir := t.TempDir()

	// Scale 2.0 doubles height while keeping Y grounded at 0.
	_, rep1, err := mgsmBuild(mgsmOptions{Preset: "tactical", Scale: 1.0, Filters: 2, Hose: false, Tint: "smoke", Seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mgsmBuild(mgsmOptions{Preset: "tactical", Scale: 2.0, Filters: 2, Hose: false, Tint: "smoke", Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	h1 := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	h2 := rep2.BoundsMax[1] - rep2.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-4 {
		t.Fatalf("expected scale 2 height %.5f == 2 * %.5f", h2, h1)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled mesh not grounded at Y=0: %v", rep2.BoundsMin)
	}

	// Filters 1 vs 2 and hose toggle change triangle counts.
	_, repF1, err := mgsmBuild(mgsmOptions{Preset: "tactical", Scale: 1.0, Filters: 1, Hose: false, Tint: "smoke", Seed: 1})
	if err != nil {
		t.Fatalf("build filters 1: %v", err)
	}
	if repF1.Triangles >= rep1.Triangles {
		t.Fatalf("expected 1 filter (%d tris) < 2 filters (%d tris)", repF1.Triangles, rep1.Triangles)
	}

	_, repHose, err := mgsmBuild(mgsmOptions{Preset: "tactical", Scale: 1.0, Filters: 2, Hose: true, Tint: "smoke", Seed: 1})
	if err != nil {
		t.Fatalf("build hose: %v", err)
	}
	if repHose.Triangles <= rep1.Triangles {
		t.Fatalf("expected hose=true (%d tris) > hose=false (%d tris)", repHose.Triangles, rep1.Triangles)
	}

	// All tint variants succeed via CLI.
	for _, tint := range []string{"clear", "amber", "smoke", "green", "cyber"} {
		outPath := filepath.Join(dir, "tint-"+tint+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gasmask",
			"-preset", "scifi",
			"-tint", tint,
			"-filters", "1",
			"-hose=true",
			"-scale", "1.5",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("tint %s failed: exit=%d stderr=%s", tint, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=scifi") ||
			!strings.Contains(stdout.String(), "tint="+tint) ||
			!strings.Contains(stdout.String(), "filters=1") ||
			!strings.Contains(stdout.String(), "hose=true") {
			t.Fatalf("unexpected plain text output for tint %s: %q", tint, stdout.String())
		}
	}

	// Explicit override on vintage defaults (-filters 2 -hose=false).
	outVintage := filepath.Join(dir, "vintage-override.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gasmask",
		"-preset", "vintage",
		"-filters", "2",
		"-hose=false",
		"-json",
		"-out", outVintage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("vintage override exit %d, stderr=%s", code, stderr.String())
	}
	var vdoc mgsmResult
	if err := json.Unmarshal(stdout.Bytes(), &vdoc); err != nil {
		t.Fatalf("unmarshal vintage json: %v", err)
	}
	if vdoc.Filters != 2 || vdoc.Hose {
		t.Fatalf("expected vintage override filters=2 hose=false, got %+v", vdoc)
	}
}

func TestMeshGasMaskDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mgsmOptions{Preset: "stand", Scale: 1.0, Filters: 2, Hose: true, Tint: "amber", Seed: 99}
	if _, err := mgsmWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgsmWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 100
	if _, err := mgsmWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical GLB for identical options and seed")
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}
}

func TestMeshGasMaskUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "gasmask"}},
		{"extra_positional", []string{"gen", "mesh", "gasmask", "-out", out, "extra"}},
		{"bad_preset", []string{"gen", "mesh", "gasmask", "-preset", "medieval", "-out", out}},
		{"scale_zero", []string{"gen", "mesh", "gasmask", "-scale", "0", "-out", out}},
		{"scale_negative", []string{"gen", "mesh", "gasmask", "-scale", "-1.5", "-out", out}},
		{"scale_too_large", []string{"gen", "mesh", "gasmask", "-scale", "101", "-out", out}},
		{"filters_zero", []string{"gen", "mesh", "gasmask", "-filters", "0", "-out", out}},
		{"filters_three", []string{"gen", "mesh", "gasmask", "-filters", "3", "-out", out}},
		{"bad_tint", []string{"gen", "mesh", "gasmask", "-tint", "purple", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s stdout=%s",
					tc.name, code, ExitUsage, stderr.String(), stdout.String())
			}
		})
	}
}
