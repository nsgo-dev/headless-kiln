package meshfi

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

func TestMeshFileCabinetAllStyles(t *testing.T) {
	styles := []string{"steel", "library", "vault"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mflcbBuild(mflcbOptions{
				Style:   style,
				Width:   0.52,
				Depth:   0.64,
				Height:  1.32,
				Drawers: 4,
				Open:    0.50,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mflcbBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if rep.FolderCount <= 0 {
				t.Fatalf("%s expected exposed folders/cards when open=0.50, got %d", style, rep.FolderCount)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.25 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", style, rep.BoundsMax)
			}

			// Validate every part's mesh geometry (finite positions, unit normals, finite UVs, valid indices).
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("%s part %q has 0 vertices", style, p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %q attribute length mismatch: pos=%d norm=%d uv=%d",
							style, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %q invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %q non-finite pos[%d]=%v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %q non-unit normal[%d] len=%v", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %q non-finite uv[%d]=%v", style, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", style, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshFileCabinetOpenAndDrawerVariations(t *testing.T) {
	_, repClosed, err := mflcbBuild(mflcbOptions{
		Style:   "steel",
		Width:   0.48,
		Depth:   0.64,
		Height:  1.32,
		Drawers: 4,
		Open:    0.0,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	if repClosed.FolderCount != 0 {
		t.Fatalf("expected 0 folders when closed, got %d", repClosed.FolderCount)
	}

	_, repOpen, err := mflcbBuild(mflcbOptions{
		Style:   "steel",
		Width:   0.48,
		Depth:   0.64,
		Height:  1.32,
		Drawers: 4,
		Open:    0.65,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if repOpen.FolderCount <= 0 {
		t.Fatalf("expected exposed folders when open=0.65, got %d", repOpen.FolderCount)
	}
	if repOpen.Triangles <= repClosed.Triangles {
		t.Fatalf("expected more triangles when drawer is open: open=%d closed=%d", repOpen.Triangles, repClosed.Triangles)
	}
	if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.15 {
		t.Fatalf("expected open drawer to extend further along +Z: open=%.3f closed=%.3f", repOpen.BoundsMax[2], repClosed.BoundsMax[2])
	}

	_, rep2Drawers, err := mflcbBuild(mflcbOptions{
		Style:   "vault",
		Width:   0.52,
		Depth:   0.66,
		Height:  0.85,
		Drawers: 2,
		Open:    0.0,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("2-drawer vault build: %v", err)
	}
	_, rep6Drawers, err := mflcbBuild(mflcbOptions{
		Style:   "vault",
		Width:   0.52,
		Depth:   0.66,
		Height:  1.65,
		Drawers: 6,
		Open:    0.0,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("6-drawer vault build: %v", err)
	}
	if rep6Drawers.Triangles <= rep2Drawers.Triangles {
		t.Fatalf("expected more triangles for 6 drawers than 2 drawers: d6=%d d2=%d", rep6Drawers.Triangles, rep2Drawers.Triangles)
	}
}

func TestMeshFileCabinetMaterialPresets(t *testing.T) {
	materials := []string{"enamel", "charcoal", "oak", "walnut", "armored"}
	for _, mat := range materials {
		_, rep, err := mflcbBuild(mflcbOptions{
			Style:    "steel",
			Width:    0.48,
			Depth:    0.64,
			Height:   1.32,
			Drawers:  4,
			Open:     0.4,
			Material: mat,
			Seed:     11,
		})
		if err != nil {
			t.Fatalf("material %q build failed: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("material=%q, want %q", rep.Material, mat)
		}
	}
}

func TestMeshFileCabinetDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mflcbOptions{
		Style:    "vault",
		Width:    0.54,
		Depth:    0.68,
		Height:   1.40,
		Drawers:  4,
		Open:     0.55,
		Material: "armored",
		Seed:     99,
	}
	if _, err := mflcbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mflcbWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshFileCabinetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSteel := filepath.Join(dir, "steel.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "filecabinet",
		"-style", "steel",
		"-width", "0.50",
		"-depth", "0.66",
		"-height", "1.34",
		"-drawers", "4",
		"-open", "0.55",
		"-material", "charcoal",
		"-seed", "12",
		"-json",
		"-out", outSteel,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfilecabinet steel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mflcbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSteel ||
		doc.Style != "steel" || doc.Material != "charcoal" || doc.Drawers != 4 ||
		doc.FolderCount <= 0 || doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSteel)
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

	// Plain text run for library style.
	outLib := filepath.Join(dir, "library.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "filecabinet",
		"-style", "library",
		"-drawers", "5",
		"-open", "0.40",
		"-out", outLib,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfilecabinet library exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLib) || !strings.Contains(stdout.String(), "style=library") || !strings.Contains(stdout.String(), "drawers=5") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFileCabinetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "filecabinet"},
		{"gen", "mesh", "filecabinet", "extra.glb", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-width", "0", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-width", "-0.5", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-depth", "0", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-height", "-1", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-drawers", "0", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-drawers", "7", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-open", "-0.1", "-out", outPath},
		{"gen", "mesh", "filecabinet", "-open", "0.95", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
