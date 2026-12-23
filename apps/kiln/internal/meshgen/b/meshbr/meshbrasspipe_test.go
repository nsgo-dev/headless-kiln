package meshbr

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

func TestMeshBrassPipeAllStyles(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{
			name:     "manifold",
			wantMats: []string{"brasspipe_brass", "brasspipe_copper", "brasspipe_iron", "brasspipe_enamel", "brasspipe_dial", "brasspipe_glass"},
		},
		{
			name:     "boiler",
			wantMats: []string{"brasspipe_brass", "brasspipe_copper", "brasspipe_iron", "brasspipe_enamel", "brasspipe_dial", "brasspipe_glass"},
		},
		{
			name:     "pneumatic",
			wantMats: []string{"brasspipe_brass", "brasspipe_copper", "brasspipe_iron", "brasspipe_enamel", "brasspipe_dial", "brasspipe_glass"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "brasspipe",
				"-style", tc.name,
				"-width", "2.6",
				"-depth", "0.85",
				"-height", "2.3",
				"-pipes", "4",
				"-segments", "16",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbppResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Pipes != 4 || doc.Segments != 16 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != len(tc.wantMats) {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("style %s height too small: max=%v", tc.name, doc.BoundsMax)
			}

			matSet := make(map[string]bool, len(doc.Materials))
			for _, m := range doc.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("style %s missing material %q in %v", tc.name, want, doc.Materials)
				}
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshBrassPipeGeometryAndToggles(t *testing.T) {
	fullOpts := mbppOptions{
		Style:    "manifold",
		Width:    2.4,
		Depth:    0.75,
		Height:   2.2,
		Pipes:    3,
		Valves:   true,
		Gauges:   true,
		Segments: 16,
		Seed:     7,
	}
	builtFull, repFull, err := mbppBuild(fullOpts)
	if err != nil {
		t.Fatalf("mbppBuild full: %v", err)
	}

	minOpts := fullOpts
	minOpts.Valves = false
	minOpts.Gauges = false
	_, repMinimal, err := mbppBuild(minOpts)
	if err != nil {
		t.Fatalf("mbppBuild minimal: %v", err)
	}
	if repMinimal.Triangles >= repFull.Triangles {
		t.Fatalf("expected disabling valves and gauges to reduce triangles: full=%d minimal=%d", repFull.Triangles, repMinimal.Triangles)
	}

	// Verify vertex attributes, unit normals, and triangle index validity.
	for _, dr := range builtFull.Drawables {
		for _, p := range dr.Parts {
			nPos := len(p.Mesh.Positions)
			if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
				t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("part %s invalid index count: %d", p.Material.Name, len(p.Mesh.Indices))
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nPos {
					t.Fatalf("part %s out-of-range index %d >= %d", p.Material.Name, idx, nPos)
				}
			}
			for i, v := range p.Mesh.Positions {
				if !mbppIsFinite(float64(v.X)) || !mbppIsFinite(float64(v.Y)) || !mbppIsFinite(float64(v.Z)) {
					t.Fatalf("part %s non-finite vertex %d: %+v", p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if !mbppIsFinite(nl) || math.Abs(nl-1.0) > 1e-3 {
					t.Fatalf("part %s non-unit normal %d: %+v (len=%v)", p.Material.Name, i, n, nl)
				}
			}
		}
	}

	// Plain text CLI output check.
	dir := t.TempDir()
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "brasspipe",
		"-style", "pneumatic",
		"-pipes", "3",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh brasspipe plain exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=pneumatic") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBrassPipeDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "brasspipe",
			"-style", "boiler",
			"-width", "2.8",
			"-depth", "0.9",
			"-height", "2.4",
			"-pipes", "4",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %d %s", out, code, stderr.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic identical GLB output (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshBrassPipeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "brasspipe"},
		{"gen", "mesh", "brasspipe", "extra.glb", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-width", "0", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-height", "0", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-pipes", "1", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-pipes", "7", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "brasspipe", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
