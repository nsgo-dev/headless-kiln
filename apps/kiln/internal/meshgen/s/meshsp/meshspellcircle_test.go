package meshsp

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

func TestMeshSpellCircleStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"arcane", 4},
		{"summoning", 6},
		{"celestial", 4},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mspclBuild(mspclOptions{
				Style:  tc.name,
				Width:  3.0,
				Depth:  3.0,
				Height: 0.85,
				Glow:   true,
				Props:  true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mspclBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: %+v", tc.name, rep)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: got %d submeshes, want >= %d", tc.name, rep.Submeshes, tc.minSubmeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when Glow=true", tc.name)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded on Y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(spanX-3.0) > 1e-2 || math.Abs(spanZ-3.0) > 1e-2 {
				t.Fatalf("%s: expected 3.0x3.0 footprint, got %.3fx%.3f", tc.name, spanX, spanZ)
			}
			if math.Abs(rep.BoundsMax[1]-0.85) > 1e-2 {
				t.Fatalf("%s: expected height ~0.85, got %.3f", tc.name, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("%s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d: %v", tc.name, p.Material.Name, i, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshSpellCircleFlags(t *testing.T) {
	// -props=false removes perimeter props, reducing triangles and keeping low-profile floor seal height.
	_, withProps, err := mspclBuild(mspclOptions{Style: "summoning", Width: 3.0, Depth: 3.0, Height: 0.9, Glow: true, Props: true, Seed: 3})
	if err != nil {
		t.Fatalf("withProps build: %v", err)
	}
	_, noProps, err := mspclBuild(mspclOptions{Style: "summoning", Width: 3.0, Depth: 3.0, Height: 0.9, Glow: true, Props: false, Seed: 3})
	if err != nil {
		t.Fatalf("noProps build: %v", err)
	}
	if noProps.Triangles >= withProps.Triangles || noProps.BoundsMax[1] >= 0.25 {
		t.Fatalf("expected -props=false to reduce triangles and height: with=%+v without=%+v", withProps, noProps)
	}

	// -glow=false disables emissive materials.
	_, noGlow, err := mspclBuild(mspclOptions{Style: "arcane", Width: 3.0, Depth: 3.0, Height: 0.85, Glow: false, Props: true, Seed: 1})
	if err != nil {
		t.Fatalf("noGlow build: %v", err)
	}
	if noGlow.HasEmissive {
		t.Fatalf("expected HasEmissive=false when Glow=false")
	}

	// Non-square width/depth scales cleanly and keeps unit normals.
	built, ellip, err := mspclBuild(mspclOptions{Style: "celestial", Width: 4.0, Depth: 2.5, Height: 1.2, Glow: true, Props: true, Seed: 5})
	if err != nil {
		t.Fatalf("elliptical build: %v", err)
	}
	spanX := ellip.BoundsMax[0] - ellip.BoundsMin[0]
	spanZ := ellip.BoundsMax[2] - ellip.BoundsMin[2]
	if math.Abs(spanX-4.0) > 1e-2 || math.Abs(spanZ-2.5) > 1e-2 || math.Abs(ellip.BoundsMax[1]-1.2) > 1e-2 {
		t.Fatalf("unexpected elliptical bounds: spanX=%.3f spanZ=%.3f maxY=%.3f", spanX, spanZ, ellip.BoundsMax[1])
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			for i, nrm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("elliptical part %s: non-unit normal at %d: len=%v", p.Material.Name, i, l)
				}
			}
		}
	}
}

func TestMeshSpellCircleDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mspclOptions{
		Style:  "summoning",
		Width:  3.2,
		Depth:  3.2,
		Height: 0.95,
		Glow:   true,
		Props:  true,
		Seed:   42,
	}
	if _, err := mspclWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mspclWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLB output for identical seed/options")
	}
}

func TestMeshSpellCircleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "spellcircle.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "spellcircle",
		"-style", "arcane",
		"-width", "3.5",
		"-depth", "3.5",
		"-height", "0.9",
		"-glow=true",
		"-props=true",
		"-seed", "9",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spellcircle exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mspclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "arcane" || !doc.Glow || !doc.Props || !doc.HasEmissive ||
		doc.Submeshes < 4 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected >= 4 materials in GLB, got %d", len(g.Materials))
	}
}

func TestMeshSpellCircleValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing out", []string{"gen", "mesh", "spellcircle"}, "-o"},
		{"non-glb out", []string{"gen", "mesh", "spellcircle", "-o", filepath.Join(dir, "bad.obj")}, ".glb"},
		{"bad style", []string{"gen", "mesh", "spellcircle", "-o", validOut, "-style", "bogus"}, "-style"},
		{"zero width", []string{"gen", "mesh", "spellcircle", "-o", validOut, "-width", "0"}, "-width"},
		{"neg depth", []string{"gen", "mesh", "spellcircle", "-o", validOut, "-depth", "-1"}, "-depth"},
		{"neg height", []string{"gen", "mesh", "spellcircle", "-o", validOut, "-height", "-0.5"}, "-height"},
		{"extra positional", []string{"gen", "mesh", "spellcircle", "-o", validOut, "extra"}, "positional"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%q)", ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
		})
	}
}
