package meshcas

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

func TestMeshCashRegisterAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name           string
		wantOpen       bool
		wantScanner    bool
		minSubmeshes   int
		wantDefaultFin string
	}{
		{name: "antique", wantOpen: false, wantScanner: false, minSubmeshes: 5, wantDefaultFin: "brass"},
		{name: "retro", wantOpen: false, wantScanner: false, minSubmeshes: 5, wantDefaultFin: "beige"},
		{name: "pos", wantOpen: false, wantScanner: true, minSubmeshes: 5, wantDefaultFin: "black"},
		{name: "cafe", wantOpen: false, wantScanner: false, minSubmeshes: 7, wantDefaultFin: "chrome"},
		{name: "open", wantOpen: true, wantScanner: false, minSubmeshes: 7, wantDefaultFin: "brass"},
		{name: "scifi", wantOpen: false, wantScanner: true, minSubmeshes: 5, wantDefaultFin: "scifi"},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cashregister",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrgrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.wantDefaultFin ||
				doc.DrawerOpen != tc.wantOpen || doc.Scanner != tc.wantScanner || !doc.Lit {
				t.Fatalf("unexpected preset metadata: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d (min %d)",
					doc.Vertices, doc.Triangles, doc.Submeshes, tc.minSubmeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.15 {
				t.Fatalf("expected positive register height, got boundsMax=%v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshCashRegisterFlagsAndGeometryValidity(t *testing.T) {
	// Verify mesh validity (finite vertices, unit normals, valid indices) on full-featured build.
	opts := mcrgrOptions{
		preset:  "retro",
		scale:   1.5,
		open:    true,
		lit:     true,
		scanner: true,
		finish:  "chrome",
		seed:    99,
	}
	built, rep, err := mcrgrBuildScene(opts)
	if err != nil {
		t.Fatalf("mcrgrBuildScene failed: %v", err)
	}
	if !rep.DrawerOpen || !rep.Scanner || !rep.Lit || rep.Finish != "chrome" || rep.Submeshes != 7 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded y=0, got %v", rep.BoundsMin)
	}

	for _, dr := range built.Drawables {
		for pi, part := range dr.Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("part %d has invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
					pi, len(m.Positions), len(m.Normals), len(m.UVs))
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("part %d vertex %d non-finite position: %+v", pi, i, p)
				}
			}
			for i, n := range m.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("part %d vertex %d non-unit normal: %+v (len=%v)", pi, i, n, l)
				}
			}
			for i, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("part %d index %d out of range: %d >= %d", pi, i, idx, len(m.Positions))
				}
			}
		}
	}

	// Verify -lit=false turns off screen emissive.
	unlitOpts := opts
	unlitOpts.lit = false
	unlitBuilt, unlitRep, err := mcrgrBuildScene(unlitOpts)
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	if unlitRep.Lit {
		t.Fatalf("expected Lit=false")
	}
	litEmissive := built.Drawables[0].Parts[3].Material.Emissive
	unlitEmissive := unlitBuilt.Drawables[0].Parts[3].Material.Emissive
	if litEmissive.X+litEmissive.Y+litEmissive.Z <= 0 {
		t.Fatalf("expected positive emissive when lit=true, got %+v", litEmissive)
	}
	if unlitEmissive.X != 0 || unlitEmissive.Y != 0 || unlitEmissive.Z != 0 {
		t.Fatalf("expected zero emissive when lit=false, got %+v", unlitEmissive)
	}

	// Verify -scale scales bounds proportionally.
	baseOpts := mcrgrOptions{preset: "antique", scale: 1.0, lit: true, seed: 1}
	doubleOpts := mcrgrOptions{preset: "antique", scale: 2.0, lit: true, seed: 1}
	_, rep1, err := mcrgrBuildScene(baseOpts)
	if err != nil {
		t.Fatalf("scale 1 build failed: %v", err)
	}
	_, rep2, err := mcrgrBuildScene(doubleOpts)
	if err != nil {
		t.Fatalf("scale 2 build failed: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-4 {
		t.Fatalf("scale 2 height mismatch: got %.5f, want %.5f", rep2.BoundsMax[1], 2.0*rep1.BoundsMax[1])
	}

	// Verify all finish overrides apply cleanly.
	for _, fin := range []string{"brass", "beige", "black", "chrome", "scifi"} {
		_, r, err := mcrgrBuildScene(mcrgrOptions{preset: "antique", scale: 1.0, finish: fin, lit: true, seed: 1})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if r.Finish != fin {
			t.Fatalf("finish override mismatch: got %q want %q", r.Finish, fin)
		}
	}
}

func TestMeshCashRegisterDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	var stdoutA, stderrA bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cashregister",
		"-preset", "open",
		"-scanner",
		"-finish", "brass",
		"-seed", "1234",
		"-out", outA,
	}, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed: code=%d stderr=%s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "preset=open") || !strings.Contains(stdoutA.String(), "open=true") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cashregister",
		"-preset", "open",
		"-scanner",
		"-finish", "brass",
		"-seed", "1234",
		"-out", outB,
	}, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed: code=%d stderr=%s", code, stderrB.String())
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
		t.Fatalf("expected deterministic byte-identical GLB outputs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshCashRegisterUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cashregister"},
		{"gen", "mesh", "cashregister", "extra.glb", "-out", outPath},
		{"gen", "mesh", "cashregister", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "cashregister", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "cashregister", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "cashregister", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
