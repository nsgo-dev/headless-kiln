package meshdo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshDovecoteAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name           string
		minSubmeshes   int
		expectMaterial string
	}{
		{name: "stone", minSubmeshes: 6, expectMaterial: "dovecote_limestone"},
		{name: "post", minSubmeshes: 6, expectMaterial: "dovecote_painted_timber"},
		{name: "rookery", minSubmeshes: 7, expectMaterial: "dovecote_lantern_glow"},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dovecote",
				"-style", tc.name,
				"-birds=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dovecote %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdvcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("expected rich multi-material mesh, got verts=%d tris=%d submeshes=%d",
					doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if !slices.Contains(doc.Materials, tc.expectMaterial) {
				t.Fatalf("expected material %q in %v", tc.expectMaterial, doc.Materials)
			}
			if !slices.Contains(doc.Materials, "dovecote_bird") {
				t.Fatalf("expected dovecote_bird material when birds=true, got %v", doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
			}

			defW, defD, defH := mdvcDefaultDims(tc.name)
			if math.Abs(doc.Width-defW) > 1e-2 || math.Abs(doc.Depth-defD) > 1e-2 || math.Abs(doc.Height-defH) > 1e-2 {
				t.Fatalf("expected default dims (%.2f, %.2f, %.2f), got (%.2f, %.2f, %.2f)",
					defW, defD, defH, doc.Width, doc.Depth, doc.Height)
			}

			// Validate exported GLB loads cleanly and matches material count.
			data, err := os.ReadFile(outPath)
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

			// Validate geometry attributes: finite positions & UVs, unit normals, valid indices.
			built, _, err := mdvcBuildModel(mdvcOptions{
				Style: tc.name,
				Birds: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mdvcBuildModel: %v", err)
			}
			mdvcAssertBuiltMeshValid(t, built)
		})
	}
}

func TestMeshDovecoteFlagsDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical seed & flags produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dovecote",
			"-style", "stone",
			"-width", "4.2",
			"-depth", "3.8",
			"-height", "7.5",
			"-birds=true",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=stone") || !strings.Contains(stdout.String(), "birds=true") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("expected byte-identical deterministic GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Custom non-uniform dimensions scale accurately and preserve unit normals.
	builtScaled, repScaled, err := mdvcBuildModel(mdvcOptions{
		Style:  "post",
		Width:  2.0,
		Depth:  1.6,
		Height: 4.5,
		Birds:  true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(repScaled.Width-2.0) > 1e-2 || math.Abs(repScaled.Depth-1.6) > 1e-2 || math.Abs(repScaled.Height-4.5) > 1e-2 {
		t.Fatalf("expected scaled dims (2.0, 1.6, 4.5), got (%.3f, %.3f, %.3f)", repScaled.Width, repScaled.Depth, repScaled.Height)
	}
	mdvcAssertBuiltMeshValid(t, builtScaled)

	// Disabling birds reduces vertex count and omits dovecote_bird material slot.
	_, repOn, err := mdvcBuildModel(mdvcOptions{Style: "rookery", Birds: true, Seed: 11})
	if err != nil {
		t.Fatalf("build birds on: %v", err)
	}
	_, repOff, err := mdvcBuildModel(mdvcOptions{Style: "rookery", Birds: false, Seed: 11})
	if err != nil {
		t.Fatalf("build birds off: %v", err)
	}
	if repOff.Vertices >= repOn.Vertices {
		t.Fatalf("expected fewer vertices with birds=false, got off=%d on=%d", repOff.Vertices, repOn.Vertices)
	}
	if slices.Contains(repOff.Materials, "dovecote_bird") {
		t.Fatalf("expected dovecote_bird omitted when birds=false, got %v", repOff.Materials)
	}
}

func TestMeshDovecoteCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dovecote"},
		{"gen", "mesh", "dovecote", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dovecote", "-style", "castle", "-o", outPath},
		{"gen", "mesh", "dovecote", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "dovecote", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "dovecote", "-depth", "50", "-o", outPath},
		{"gen", "mesh", "dovecote", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "dovecote", "-height", "99", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mdvcAssertBuiltMeshValid(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 {
		t.Fatalf("expected at least one drawable")
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("part %s mismatched attribute lengths (pos=%d norm=%d uv=%d)",
					p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
			}
			for _, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
					math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("part %s non-finite position %v", p.Material.Name, pos)
				}
			}
			for _, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("part %s non-finite UV %v", p.Material.Name, uv)
				}
			}
			for _, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
				}
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
				}
			}
		}
	}
}
