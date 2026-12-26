package meshla

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshCNCLatheStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"manual", 10},
		{"turning-center", 10},
		{"turret", 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "lathe",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcnclResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Open != 0 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("style %s degenerate bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mcnclBuildScene(mcnclOptions{
				Style: map[string]string{"manual": "manual", "turning-center": "cnc", "turret": "turret"}[tc.name], // the builder has its own names
				Open:  0.0,
				Lit:   true,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("mcnclBuildScene(%s): %v", tc.name, err)
			}
			mcnclAssertValidBuilt(t, tc.name, built)
		})
	}
}

func mcnclAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %d mismatched attribute counts", label, part.MeshID)
			}
			if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %d invalid index count %d", label, part.MeshID, len(part.Mesh.Indices))
			}
			for _, p := range part.Mesh.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s non-finite position: %+v", label, p)
				}
			}
			for _, n := range part.Mesh.Normals {
				mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
					t.Fatalf("%s non-unit normal %+v (len=%v)", label, n, mag)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s non-finite UV: %+v", label, uv)
				}
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s index %d out of range [0, %d)", label, idx, nVerts)
				}
			}
		}
	}
}

func mcnclFindPart(built *scenemodel.Built, matName string) *scenemodel.Part {
	for _, d := range built.Drawables {
		for i := range d.Parts {
			if d.Parts[i].Material.Name == matName {
				return &d.Parts[i]
			}
		}
	}
	return nil
}

func mcnclPartStats(p *scenemodel.Part) (meanX, maxY float64) {
	maxY = math.Inf(-1)
	var sumX float64
	for _, v := range p.Mesh.Positions {
		sumX += float64(v.X)
		if float64(v.Y) > maxY {
			maxY = float64(v.Y)
		}
	}
	if len(p.Mesh.Positions) > 0 {
		meanX = sumX / float64(len(p.Mesh.Positions))
	}
	return meanX, maxY
}

func TestMeshCNCLatheOpenAndLitVariations(t *testing.T) {
	// CNC: sliding door glass shifts along +X when -open increases from 0 to 1.
	cncClosed, _, err := mcnclBuildScene(mcnclOptions{Style: "cnc", Open: 0.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("cnc closed build: %v", err)
	}
	cncOpen, _, err := mcnclBuildScene(mcnclOptions{Style: "cnc", Open: 1.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("cnc open build: %v", err)
	}
	glassClosed := mcnclFindPart(cncClosed, "lathe_safety_glass")
	glassOpen := mcnclFindPart(cncOpen, "lathe_safety_glass")
	if glassClosed == nil || glassOpen == nil {
		t.Fatalf("missing lathe_safety_glass part in cnc")
	}
	closedX, _ := mcnclPartStats(glassClosed)
	openX, _ := mcnclPartStats(glassOpen)
	if openX <= closedX+0.25 {
		t.Fatalf("expected cnc sliding door glass to shift +X when open: closedX=%.3f openX=%.3f", closedX, openX)
	}

	// Manual & Turret: hinged chuck guard swings upward (higher maxY) when -open increases.
	for _, st := range []string{"manual", "turret"} {
		b0, _, err := mcnclBuildScene(mcnclOptions{Style: st, Open: 0.0, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s closed build: %v", st, err)
		}
		b1, _, err := mcnclBuildScene(mcnclOptions{Style: st, Open: 1.0, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s open build: %v", st, err)
		}
		g0 := mcnclFindPart(b0, "lathe_safety_glass")
		g1 := mcnclFindPart(b1, "lathe_safety_glass")
		if g0 == nil || g1 == nil {
			t.Fatalf("missing lathe_safety_glass part in %s", st)
		}
		_, y0 := mcnclPartStats(g0)
		_, y1 := mcnclPartStats(g1)
		if y1 <= y0+0.10 {
			t.Fatalf("%s chuck guard did not lift when open: y0=%.3f y1=%.3f", st, y0, y1)
		}
	}

	// Lit vs unlit: emissive toggles on DRO screen and worklamp.
	litScene, _, err := mcnclBuildScene(mcnclOptions{Style: "cnc", Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitScene, _, err := mcnclBuildScene(mcnclOptions{Style: "cnc", Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	for _, matName := range []string{"lathe_dro_screen", "lathe_worklamp_glow"} {
		pl := mcnclFindPart(litScene, matName)
		pu := mcnclFindPart(unlitScene, matName)
		if pl == nil || pu == nil {
			t.Fatalf("missing %s part", matName)
		}
		if pl.Material.Emissive.X+pl.Material.Emissive.Y+pl.Material.Emissive.Z <= 0.1 {
			t.Fatalf("expected non-zero emissive for %s when lit=true, got %+v", matName, pl.Material.Emissive)
		}
		if pu.Material.Emissive.X != 0 || pu.Material.Emissive.Y != 0 || pu.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive for %s when lit=false, got %+v", matName, pu.Material.Emissive)
		}
	}
}

func TestMeshCNCLatheDimensionsMaterialsAndDeterminism(t *testing.T) {
	// Non-uniform custom dimensions preserve unit normals and scale bounds cleanly.
	built, rep, err := mcnclBuildScene(mcnclOptions{
		Style:    "manual",
		Material: "cobalt-blue",
		Length:   3.30,
		Width:    1.40,
		Height:   1.90,
		Open:     0.25,
		Lit:      true,
		Seed:     9,
	})
	if err != nil {
		t.Fatalf("custom dimension build: %v", err)
	}
	mcnclAssertValidBuilt(t, "manual-scaled", built)
	if rep.Material != "cobalt-blue" {
		t.Fatalf("expected material cobalt-blue, got %q", rep.Material)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled manual lathe not grounded: boundsMin=%v", rep.BoundsMin)
	}

	// All material presets build cleanly.
	for _, preset := range []string{"machine-gray", "machinery-green", "haas-white", "oilfield-yellow", "cobalt-blue", "weathered"} {
		_, r, err := mcnclBuildScene(mcnclOptions{Style: "turret", Material: preset, Lit: true, Seed: 2})
		if err != nil || r.Material != preset {
			t.Fatalf("preset %s failed: err=%v rep=%+v", preset, err, r)
		}
	}

	// Determinism: identical seeds yield byte-identical GLBs.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mcnclOptions{Style: "cnc", Material: "machine-gray", Open: 0.4, Lit: true, Seed: 42}
	if _, err := mcnclWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcnclWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output for identical seed")
	}
}

func TestMeshCNCLatheUsageErrorsAndHelp(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing out", []string{"gen", "mesh", "lathe", "-style", "turning-center"}, "-o"},
		{"extra positional", []string{"gen", "mesh", "lathe", "-style", "turning-center", "-o", validOut, "extra"}, "no positional"},
		{"bad style", []string{"gen", "mesh", "lathe", "-o", validOut, "-style", "unknown"}, "-style"},
		{"bad material", []string{"gen", "mesh", "lathe", "-style", "turning-center", "-o", validOut, "-material", "neon"}, "-material"},
		{"bad length", []string{"gen", "mesh", "lathe", "-style", "turning-center", "-o", validOut, "-length", "-1"}, "-length"},
		{"bad width", []string{"gen", "mesh", "lathe", "-style", "turning-center", "-o", validOut, "-width", "0"}, "-width"},
		{"bad height", []string{"gen", "mesh", "lathe", "-style", "turning-center", "-o", validOut, "-height", "-2"}, "-height"},
		{"open negative", []string{"gen", "mesh", "lathe", "-style", "turning-center", "-o", validOut, "-open", "-0.1"}, "-open"},
		{"open above one", []string{"gen", "mesh", "lathe", "-style", "turning-center", "-o", validOut, "-open", "1.5"}, "-open"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: want ExitUsage (%d), got %d (stderr=%q)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("case %s: stderr %q does not contain %q", tc.name, stderr.String(), tc.want)
			}
		})
	}

	// Verify -h works cleanly as help and is never redefined.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "lathe", "-style", "turning-center", "-h"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen mesh lathe -h returned %d, stderr=%s", code, stderr.String())
	}
}
