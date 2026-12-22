package meshgu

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

func TestMeshGuardBoothAllPresets(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
		defaultGate   bool
		minMaterials  int
	}{
		{name: "military", defaultFinish: "olive", defaultGate: true, minMaterials: 7},
		{name: "parking", defaultFinish: "white", defaultGate: true, minMaterials: 7},
		{name: "sentry", defaultFinish: "wood", defaultGate: false, minMaterials: 6},
		{name: "toll", defaultFinish: "white", defaultGate: true, minMaterials: 7},
		{name: "industrial", defaultFinish: "industrial", defaultGate: true, minMaterials: 7},
		{name: "scifi", defaultFinish: "scifi", defaultGate: true, minMaterials: 7},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "guardbooth",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgdbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish || doc.Gate != tc.defaultGate {
				t.Fatalf("unexpected defaults for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("insufficient geometry for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at Y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.5 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("preset %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			// Verify mesh integrity directly via mgdbBuild.
			built, _, err := mgdbBuild(mgdbOptions{
				preset: tc.name,
				scale:  1.0,
				gate:   tc.defaultGate,
				lit:    true,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("mgdbBuild(%s) failed: %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					nPos := len(part.Mesh.Positions)
					if nPos == 0 || len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s attribute length mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid index count %d", tc.name, part.Material.Name, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %s has non-finite vertex %v", tc.name, part.Material.Name, p)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %s index %d out of range %d", tc.name, part.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshGuardBoothFlagsAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Test scale multiplier.
	_, rep1, err := mgdbBuild(mgdbOptions{preset: "military", scale: 1.0, gate: true, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0 build failed: %v", err)
	}
	_, rep2, err := mgdbBuild(mgdbOptions{preset: "military", scale: 2.0, gate: true, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0 build failed: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Test gate=false vs gate=true.
	_, repNoGate, err := mgdbBuild(mgdbOptions{preset: "military", scale: 1.0, gate: false, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("gate=false build failed: %v", err)
	}
	if repNoGate.Triangles >= rep1.Triangles {
		t.Fatalf("expected gate=false to have fewer triangles than gate=true (%d vs %d)", repNoGate.Triangles, rep1.Triangles)
	}
	if repNoGate.BoundsMax[0] >= rep1.BoundsMax[0]-1.0 {
		t.Fatalf("expected gate=true to extend further in +X (noGate=%.2f, withGate=%.2f)", repNoGate.BoundsMax[0], rep1.BoundsMax[0])
	}

	// Test gate-open raises the barrier arm significantly in +Y.
	_, repClosed, err := mgdbBuild(mgdbOptions{preset: "parking", scale: 1.0, gate: true, gateOpen: false, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("gate closed build failed: %v", err)
	}
	_, repOpen, err := mgdbBuild(mgdbOptions{preset: "parking", scale: 1.0, gate: true, gateOpen: true, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("gate open build failed: %v", err)
	}
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.5 {
		t.Fatalf("expected raised barrier arm to increase max Y (closed=%.2f, open=%.2f)", repClosed.BoundsMax[1], repOpen.BoundsMax[1])
	}

	// Test lit=true vs lit=false emissive beacon material.
	builtLit, _, err := mgdbBuild(mgdbOptions{preset: "military", scale: 1.0, gate: true, lit: true, seed: 1})
	if err != nil {
		t.Fatalf("lit=true build failed: %v", err)
	}
	builtUnlit, _, err := mgdbBuild(mgdbOptions{preset: "military", scale: 1.0, gate: true, lit: false, seed: 1})
	if err != nil {
		t.Fatalf("lit=false build failed: %v", err)
	}
	findBeaconEmissive := func(parts []struct {
		name string
		emX  float32
	}) float32 {
		for _, p := range parts {
			if p.name == "guardbooth_beacon" {
				return p.emX
			}
		}
		return -1
	}
	var litParts, unlitParts []struct {
		name string
		emX  float32
	}
	for _, p := range builtLit.Drawables[0].Parts {
		litParts = append(litParts, struct {
			name string
			emX  float32
		}{p.Material.Name, p.Material.Emissive.X})
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		unlitParts = append(unlitParts, struct {
			name string
			emX  float32
		}{p.Material.Name, p.Material.Emissive.X})
	}
	if findBeaconEmissive(litParts) <= 0 {
		t.Fatalf("expected lit=true beacon to have positive emissive")
	}
	if findBeaconEmissive(unlitParts) != 0 {
		t.Fatalf("expected lit=false beacon to have zero emissive")
	}

	// Test explicit finish overrides and plain text CLI output.
	for _, fin := range []string{"olive", "white", "wood", "industrial", "scifi"} {
		outPath := filepath.Join(dir, "finish_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "guardbooth",
			"-preset", "sentry",
			"-finish", fin,
			"-gate=true",
			"-gate-open=true",
			"-lit=false",
			"-scale", "1.25",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, outPath) || !strings.Contains(out, "finish="+fin) || !strings.Contains(out, "gate=true") {
			t.Fatalf("unexpected plain output for finish %s: %q", fin, out)
		}
	}
}

func TestMeshGuardBoothDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "guardbooth", "-preset", "military", "-gate=true", "-gate-open=false", "-lit=true", "-seed", "123", "-out", outA}
	argsB := []string{"gen", "mesh", "guardbooth", "-preset", "military", "-gate=true", "-gate-open=false", "-lit=true", "-seed", "123", "-out", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("non-deterministic GLB output: len(A)=%d len(B)=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshGuardBoothCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "guardbooth"},
		{"gen", "mesh", "guardbooth", "extra.glb", "-out", outPath},
		{"gen", "mesh", "guardbooth", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "guardbooth", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "guardbooth", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "guardbooth", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "guardbooth", "-scale", "20", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
