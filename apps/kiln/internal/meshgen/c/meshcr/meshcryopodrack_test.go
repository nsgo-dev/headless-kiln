package meshcr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshCryoPodRackStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mcrprStyleWallbank, 9},
		{mcrprStyleCarousel, 9},
		{mcrprStyleColony, 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cryopodrack",
				"-style", tc.name,
				"-material", "starship",
				"-width", "3.8",
				"-depth", "2.5",
				"-height", "2.9",
				"-bays", "4",
				"-open", "0.45",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrprResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Bays != 4 || doc.Material != "starship" {
				t.Fatalf("unexpected bays/material in report: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			built, _, err := mcrprBuildScene(mcrprOptions{
				Style:    tc.name,
				Material: mcrprMatStarship,
				Width:    3.8,
				Depth:    2.5,
				Height:   2.9,
				Bays:     4,
				Open:     0.45,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mcrprBuildScene(%s): %v", tc.name, err)
			}

			sawTranslucentCanopy := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "cryorack_frosted_canopy" &&
						p.Material.AlphaMode == render3d.AlphaBlend &&
						p.Material.BaseColor.W < 0.9 {
						sawTranslucentCanopy = true
					}
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
			if !sawTranslucentCanopy {
				t.Fatalf("style %s: expected translucent frosted canopy material", tc.name)
			}
		})
	}
}

func TestMeshCryoPodRackDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "cryopodrack",
			"-style", "colony",
			"-material", "colony",
			"-width", "4.4",
			"-depth", "2.6",
			"-height", "3.0",
			"-bays", "5",
			"-open", "0.5",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("colony run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=colony") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// -open variation: closed (0.0) vs open (1.0) produces distinct geometry in every style.
	for _, style := range []string{mcrprStyleWallbank, mcrprStyleCarousel, mcrprStyleColony} {
		outClosed := filepath.Join(dir, style+"_closed.glb")
		outOpen := filepath.Join(dir, style+"_open.glb")
		if _, err := mcrprWriteGLB(outClosed, mcrprOptions{
			Style: style, Material: mcrprMatStarship, Width: 3.6, Depth: 2.4, Height: 2.8, Bays: 4, Open: 0.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mcrprWriteGLB(%s closed): %v", style, err)
		}
		if _, err := mcrprWriteGLB(outOpen, mcrprOptions{
			Style: style, Material: mcrprMatStarship, Width: 3.6, Depth: 2.4, Height: 2.8, Bays: 4, Open: 1.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mcrprWriteGLB(%s open): %v", style, err)
		}
		bClosed, err := os.ReadFile(outClosed)
		if err != nil {
			t.Fatalf("read %s closed: %v", style, err)
		}
		bOpen, err := os.ReadFile(outOpen)
		if err != nil {
			t.Fatalf("read %s open: %v", style, err)
		}
		if bytes.Equal(bClosed, bOpen) {
			t.Fatalf("style %s: expected -open=0.0 and -open=1.0 to produce distinct geometry", style)
		}
	}

	// -bays variation across 2..6 increases triangle count monotonically for carousel and colony.
	for _, style := range []string{mcrprStyleWallbank, mcrprStyleCarousel, mcrprStyleColony} {
		_, rep2, err := mcrprBuildScene(mcrprOptions{
			Style: style, Material: mcrprMatIndustrial, Width: 4.0, Depth: 2.6, Height: 2.8, Bays: 2, Open: 0.3, Lit: true, Seed: 2,
		})
		if err != nil {
			t.Fatalf("mcrprBuildScene(%s bays=2): %v", style, err)
		}
		_, rep6, err := mcrprBuildScene(mcrprOptions{
			Style: style, Material: mcrprMatIndustrial, Width: 4.0, Depth: 2.6, Height: 2.8, Bays: 6, Open: 0.3, Lit: true, Seed: 2,
		})
		if err != nil {
			t.Fatalf("mcrprBuildScene(%s bays=6): %v", style, err)
		}
		if rep6.Triangles <= rep2.Triangles {
			t.Fatalf("style %s: expected bays=6 (%d tris) > bays=2 (%d tris)", style, rep6.Triangles, rep2.Triangles)
		}
	}

	// Material presets produce distinct GLBs.
	var prevBytes []byte
	for _, mat := range []string{mcrprMatStarship, mcrprMatIndustrial, mcrprMatColony, mcrprMatDerelict} {
		outMat := filepath.Join(dir, "mat_"+mat+".glb")
		if _, err := mcrprWriteGLB(outMat, mcrprOptions{
			Style: mcrprStyleWallbank, Material: mat, Width: 3.6, Depth: 2.4, Height: 2.8, Bays: 4, Open: 0.35, Lit: true, Seed: 1,
		}); err != nil {
			t.Fatalf("mcrprWriteGLB(material=%s): %v", mat, err)
		}
		data, err := os.ReadFile(outMat)
		if err != nil {
			t.Fatalf("read material=%s: %v", mat, err)
		}
		if prevBytes != nil && bytes.Equal(prevBytes, data) {
			t.Fatalf("expected distinct GLB bytes for material preset %s", mat)
		}
		prevBytes = data
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mcrprBuildScene(mcrprOptions{
		Style: mcrprStyleWallbank, Material: mcrprMatDerelict, Width: 3.6, Depth: 2.4, Height: 2.8, Bays: 4, Open: 0.35, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mcrprBuildScene lit: %v", err)
	}
	_, repUnlit, err := mcrprBuildScene(mcrprOptions{
		Style: mcrprStyleWallbank, Material: mcrprMatDerelict, Width: 3.6, Depth: 2.4, Height: 2.8, Bays: 4, Open: 0.35, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mcrprBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
	if repUnlit.Triangles >= repLit.Triangles {
		t.Fatalf("expected fewer triangles when -lit=false: lit=%d unlit=%d", repLit.Triangles, repUnlit.Triangles)
	}
}

func TestMeshCryoPodRackUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cryopodrack"},
		{"gen", "mesh", "cryopodrack", "extra.glb", "-out", out},
		{"gen", "mesh", "cryopodrack", "-style", "unknown", "-out", out},
		{"gen", "mesh", "cryopodrack", "-material", "unknown", "-out", out},
		{"gen", "mesh", "cryopodrack", "-width", "0.5", "-out", out},
		{"gen", "mesh", "cryopodrack", "-width", "20", "-out", out},
		{"gen", "mesh", "cryopodrack", "-depth", "0.4", "-out", out},
		{"gen", "mesh", "cryopodrack", "-depth", "15", "-out", out},
		{"gen", "mesh", "cryopodrack", "-height", "0.5", "-out", out},
		{"gen", "mesh", "cryopodrack", "-height", "12", "-out", out},
		{"gen", "mesh", "cryopodrack", "-bays", "1", "-out", out},
		{"gen", "mesh", "cryopodrack", "-bays", "7", "-out", out},
		{"gen", "mesh", "cryopodrack", "-open", "-0.1", "-out", out},
		{"gen", "mesh", "cryopodrack", "-open", "1.5", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
