package meshma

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

func TestMeshMailTruckStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{"llv", 11},
		{"royal", 11},
		{"vintage", 11},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mmltkBuild(mmltkOptions{
				Style: tc.name,
				Open:  false,
				Lit:   false,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("mmltkBuild(%s) error: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style mismatch: got %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMats {
				t.Fatalf("expected >= %d material submeshes for %s, got %d (%v)", tc.minMats, tc.name, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("expected realistic truck height for %s, got maxY=%v", tc.name, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("%s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV at %d: %+v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nVerts || int(b) >= nVerts || int(c) >= nVerts {
							t.Fatalf("%s part %s out-of-range index (%d,%d,%d) >= %d", tc.name, p.Material.Name, a, b, c, nVerts)
						}
						if a == b || b == c || a == c {
							t.Fatalf("%s part %s degenerate triangle (%d,%d,%d)", tc.name, p.Material.Name, a, b, c)
						}
					}
				}
			}
		})
	}
}

func TestMeshMailTruckOpenLitAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mmltkOptions{
		Style:  "llv",
		Width:  2.0,
		Depth:  4.6,
		Height: 2.25,
		Open:   true,
		Lit:    true,
		Seed:   42,
	}

	if _, err := mmltkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmltkWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB bytes for identical options")
	}

	// Verify -open adds interior cargo geometry and parcel submesh across all styles.
	for _, st := range []string{"llv", "royal", "vintage"} {
		_, closedRep, err := mmltkBuild(mmltkOptions{Style: st, Open: false, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("closed %s: %v", st, err)
		}
		openBuilt, openRep, err := mmltkBuild(mmltkOptions{Style: st, Open: true, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("open %s: %v", st, err)
		}
		if openRep.Triangles <= closedRep.Triangles {
			t.Fatalf("expected %s -open to have more triangles than closed (%d <= %d)", st, openRep.Triangles, closedRep.Triangles)
		}
		if openRep.Submeshes <= closedRep.Submeshes {
			t.Fatalf("expected %s -open to add parcel submesh (%d <= %d)", st, openRep.Submeshes, closedRep.Submeshes)
		}
		if closedRep.HasEmissive || !openRep.HasEmissive {
			t.Fatalf("expected HasEmissive false when unlit and true when lit for %s", st)
		}
		emissiveParts := 0
		for _, d := range openBuilt.Drawables {
			for _, p := range d.Parts {
				if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
					emissiveParts++
				}
			}
		}
		if emissiveParts < 3 {
			t.Fatalf("expected >= 3 emissive light parts (headlights, taillights, beacon) for lit %s, got %d", st, emissiveParts)
		}
	}
}

func TestMeshMailTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRoyal := filepath.Join(dir, "royal.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mailtruck",
		"-style", "royal",
		"-width", "2.1",
		"-depth", "5.2",
		"-height", "2.6",
		"-open", "1",
		"-lit",
		"-seed", "99",
		"-json",
		"-o", outRoyal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mailtruck royal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmltkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRoyal ||
		doc.Style != "royal" || doc.Width != 2.1 || doc.Depth != 5.2 || doc.Height != 2.6 ||
		!doc.Open || !doc.Lit || !doc.HasEmissive || doc.Seed != 99 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outRoyal)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected loaded glTF to contain meshes")
	}

	// Text output mode smoke test for vintage style.
	outVintage := filepath.Join(dir, "vintage.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mailtruck",
		"-style", "vintage",
		"-o", outVintage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mailtruck vintage exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=vintage") {
		t.Fatalf("expected text summary to mention style=vintage, got %q", stdout.String())
	}
}

func TestMeshMailTruckCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "mailtruck", "-style", "llv"}},
		{"invalid style", []string{"gen", "mesh", "mailtruck", "-style", "hovervan", "-o", out}},
		{"negative width", []string{"gen", "mesh", "mailtruck", "-width", "-1", "-o", out}},
		{"negative depth", []string{"gen", "mesh", "mailtruck", "-depth", "-2", "-o", out}},
		{"negative height", []string{"gen", "mesh", "mailtruck", "-height", "-0.5", "-o", out}},
		{"extra positional arg", []string{"gen", "mesh", "mailtruck", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected failure for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
