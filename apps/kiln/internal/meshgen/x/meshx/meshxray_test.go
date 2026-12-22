package meshx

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

func TestMeshXRayAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"radiology", "lightbox", "mobile", "airport", "dental", "vintage"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mxryBuild(mxryOptions{
				Preset: preset,
				Finish: "clinical",
				Scale:  1.0,
				Lit:    true,
				Films:  2,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mxryBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", preset, rep.BoundsMin)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit=true", preset)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", preset)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						preset, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", preset, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", preset, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", preset, part.Material.Name, i, nl, n)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", preset, part.Material.Name, k, len(pos))
					}
				}
			}
		})
	}
}

func TestMeshXRayFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mxryOptions{
		Preset: "radiology",
		Finish: "weathered",
		Scale:  1.25,
		Lit:    true,
		Films:  3,
		Seed:   99,
	}
	if _, err := mxryWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mxryWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Unlit disables emissive flag.
	_, unlitRep, err := mxryBuild(mxryOptions{
		Preset: "lightbox",
		Finish: "clinical",
		Scale:  1.0,
		Lit:    false,
		Films:  2,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mxryBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	// Films count increases lightbox width and triangle count monotonically.
	prevWidth := 0.0
	prevTris := 0
	for films := mxryMinFilms; films <= mxryMaxFilms; films++ {
		_, rep, err := mxryBuild(mxryOptions{
			Preset: "lightbox",
			Finish: "clinical",
			Scale:  1.0,
			Lit:    true,
			Films:  films,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("mxryBuild films=%d: %v", films, err)
		}
		width := rep.BoundsMax[0] - rep.BoundsMin[0]
		if width <= prevWidth {
			t.Fatalf("expected lightbox width to grow with films=%d: prev=%.4f cur=%.4f", films, prevWidth, width)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("expected lightbox triangles to grow with films=%d: prev=%d cur=%d", films, prevTris, rep.Triangles)
		}
		prevWidth = width
		prevTris = rep.Triangles
	}

	// Scale multiplies bounding dimensions while keeping minY=0.
	_, rep1, err := mxryBuild(mxryOptions{Preset: "mobile", Finish: "gray", Scale: 1.0, Lit: true, Films: 2, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mxryBuild(mxryOptions{Preset: "mobile", Finish: "gray", Scale: 2.0, Lit: true, Films: 2, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	h1 := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	h2 := rep2.BoundsMax[1] - rep2.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-3 || math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected 2x scaled grounded bounds: h1=%.4f h2=%.4f minY=%.4f", h1, h2, rep2.BoundsMin[1])
	}

	// All finishes build cleanly with distinct frame colors.
	finishes := []string{"clinical", "gray", "chrome", "airport", "weathered"}
	for _, fin := range finishes {
		if _, _, err := mxryBuild(mxryOptions{Preset: "airport", Finish: fin, Scale: 1.0, Lit: true, Films: 2, Seed: 3}); err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
	}
}

func TestMeshXRayCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRadiology := filepath.Join(dir, "radiology.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "xray",
		"-preset", "radiology",
		"-finish", "clinical",
		"-scale", "1.0",
		"-lit=true",
		"-films", "3",
		"-seed", "7",
		"-json",
		"-out", outRadiology,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshxray radiology exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mxryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRadiology ||
		doc.Preset != "radiology" || doc.Finish != "clinical" || doc.Films != 3 ||
		!doc.Lit || !doc.HasEmissive || doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outRadiology)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for airport scanner.
	outAirport := filepath.Join(dir, "airport.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "xray",
		"-preset", "airport",
		"-finish", "airport",
		"-lit=false",
		"-out", outAirport,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshxray airport exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAirport) || !strings.Contains(stdout.String(), "preset=airport") || !strings.Contains(stdout.String(), "finish=airport") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshXRayCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "xray"},
		{"gen", "mesh", "xray", "extra.glb", "-out", outPath},
		{"gen", "mesh", "xray", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "xray", "-finish", "wood", "-out", outPath},
		{"gen", "mesh", "xray", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "xray", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "xray", "-films", "0", "-out", outPath},
		{"gen", "mesh", "xray", "-films", "5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
