package meshsu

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

func TestMeshSubstationAllPresetsAndValidity(t *testing.T) {
	for _, preset := range msbsPresets() {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := msbsBuild(msbsOptions{
				Preset: preset,
				Scale:  1.0,
				Fence:  false,
				Wires:  true,
				Glow:   true,
				Finish: "industrial",
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("msbsBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive material for %s with glow=true", preset)
			}
			if preset == "fenced" && !rep.Fence {
				t.Fatalf("expected fenced preset to report Fence=true")
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("expected %s positive height, got maxY=%v", preset, rep.BoundsMax[1])
			}

			// Validate every submesh's vertices, normals, UVs, and triangle indices.
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("unexpected drawable/parts count for %s", preset)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid mesh counts in part %s", part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("attribute length mismatch in part %s", part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("non-finite position %v at %d in part %s", p, i, part.Material.Name)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("unnormalized normal %v (len=%v) in part %s", n, nLen, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range [0, %d) in part %s", idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshSubstationFinishesAndFlags(t *testing.T) {
	for _, finish := range msbsFinishes() {
		_, rep, err := msbsBuild(msbsOptions{
			Preset: "yard",
			Scale:  1.0,
			Wires:  true,
			Glow:   true,
			Finish: finish,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", finish, err)
		}
		if rep.Finish != finish || rep.Vertices <= 0 {
			t.Fatalf("unexpected report for finish %s: %+v", finish, rep)
		}
	}

	// Verify -fence adds geometry.
	_, noFence, err := msbsBuild(msbsOptions{Preset: "transformer", Scale: 1.0, Fence: false, Wires: true, Glow: true, Finish: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("noFence build: %v", err)
	}
	_, withFence, err := msbsBuild(msbsOptions{Preset: "transformer", Scale: 1.0, Fence: true, Wires: true, Glow: true, Finish: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("withFence build: %v", err)
	}
	if withFence.Triangles <= noFence.Triangles {
		t.Fatalf("expected fence to add triangles: with=%d without=%d", withFence.Triangles, noFence.Triangles)
	}

	// Verify -wires adds geometry.
	_, noWires, err := msbsBuild(msbsOptions{Preset: "yard", Scale: 1.0, Fence: false, Wires: false, Glow: true, Finish: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("noWires build: %v", err)
	}
	_, withWires, err := msbsBuild(msbsOptions{Preset: "yard", Scale: 1.0, Fence: false, Wires: true, Glow: true, Finish: "industrial", Seed: 1})
	if err != nil {
		t.Fatalf("withWires build: %v", err)
	}
	if withWires.Triangles <= noWires.Triangles {
		t.Fatalf("expected wires to add triangles: with=%d without=%d", withWires.Triangles, noWires.Triangles)
	}

	// Verify -glow=false removes emissive material.
	_, noGlow, err := msbsBuild(msbsOptions{Preset: "tesla", Scale: 1.0, Fence: false, Wires: true, Glow: false, Finish: "scifi", Seed: 3})
	if err != nil {
		t.Fatalf("noGlow build: %v", err)
	}
	if noGlow.HasEmissive {
		t.Fatalf("expected HasEmissive=false when glow=false")
	}

	// Verify -scale scales bounding box linearly while keeping y=0 grounded.
	_, s1, err := msbsBuild(msbsOptions{Preset: "padmount", Scale: 1.0, Wires: false, Glow: false, Finish: "green", Seed: 1})
	if err != nil {
		t.Fatalf("scale 1 build: %v", err)
	}
	_, s2, err := msbsBuild(msbsOptions{Preset: "padmount", Scale: 2.5, Wires: false, Glow: false, Finish: "green", Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.5 build: %v", err)
	}
	if math.Abs(s2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled mesh grounded at y=0, got %v", s2.BoundsMin[1])
	}
	if math.Abs(s2.BoundsMax[1]-s1.BoundsMax[1]*2.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", s1.BoundsMax[1]*2.5, s2.BoundsMax[1])
	}
}

func TestMeshSubstationDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msbsOptions{
		Preset: "tesla",
		Scale:  1.25,
		Fence:  true,
		Wires:  true,
		Glow:   true,
		Finish: "scifi",
		Seed:   99,
	}
	if _, err := msbsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msbsWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB output, got len %d vs %d", len(bytesA), len(bytesB))
	}
}

func TestMeshSubstationCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outYard := filepath.Join(dir, "yard.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "substation",
		"-preset", "yard",
		"-scale", "1.5",
		"-fence=true",
		"-wires=true",
		"-glow=true",
		"-finish", "rusted",
		"-seed", "11",
		"-json",
		"-out", outYard,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsubstation yard exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msbsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outYard ||
		doc.Preset != "yard" || doc.Finish != "rusted" || doc.Scale != 1.5 ||
		!doc.Fence || !doc.Wires || !doc.Glow || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 || doc.Bytes <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outYard)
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

	// Plain-text run for padmount preset.
	outPad := filepath.Join(dir, "padmount.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "substation",
		"-preset", "padmount",
		"-finish", "green",
		"-glow=false",
		"-out", outPad,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsubstation padmount exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPad) ||
		!strings.Contains(stdout.String(), "preset=padmount") ||
		!strings.Contains(stdout.String(), "finish=green") ||
		!strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSubstationCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "substation"},
		{"gen", "mesh", "substation", "extra.glb", "-out", outPath},
		{"gen", "mesh", "substation", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "substation", "-finish", "neon", "-out", outPath},
		{"gen", "mesh", "substation", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "substation", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "substation", "-scale", "NaN", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
