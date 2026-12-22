package meshmo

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

func TestMeshMortarAllStylesJSON(t *testing.T) {
	styles := []struct {
		name      string
		minMats   int
		minHeight float64
	}{
		{"infantry", 8, 1.0},
		{"siege", 8, 1.0},
		{"plasma", 8, 1.3},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "mortar",
				"-o", outPath,
				"-style", tc.name,
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK        bool       `json:"ok"`
				Command   string     `json:"command"`
				Output    string     `json:"output"`
				Style     string     `json:"style"`
				Width     float64    `json:"width"`
				Depth     float64    `json:"depth"`
				Height    float64    `json:"height"`
				Elev      float64    `json:"elev"`
				Ammo      bool       `json:"ammo"`
				Lit       bool       `json:"lit"`
				Seed      int64      `json:"seed"`
				Materials int        `json:"materials"`
				Vertices  int        `json:"vertices"`
				Triangles int        `json:"triangles"`
				Submeshes int        `json:"submeshes"`
				MinY      float64    `json:"minY"`
				MaxY      float64    `json:"maxY"`
				BoundsMin [3]float64 `json:"boundsMin"`
				BoundsMax [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style=%q, want %q", doc.Style, tc.name)
			}
			if doc.Elev != mmrtrDefaultElev || !doc.Ammo || !doc.Lit {
				t.Fatalf("unexpected defaults: elev=%v ammo=%v lit=%v", doc.Elev, doc.Ammo, doc.Lit)
			}
			if doc.Materials < tc.minMats || doc.Submeshes != doc.Materials {
				t.Fatalf("materials=%d submeshes=%d, want >= %d", doc.Materials, doc.Submeshes, tc.minMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 || math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded on y=0, got minY=%v boundsMin=%v", doc.MinY, doc.BoundsMin)
			}
			if doc.MaxY < tc.minHeight {
				t.Fatalf("expected height >= %.2fm, got maxY=%v", tc.minHeight, doc.MaxY)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshMortarMeshValidity(t *testing.T) {
	for _, style := range []string{"infantry", "siege", "plasma"} {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mmrtrBuildModel(mmrtrOptions{
				Style: style,
				Elev:  65,
				Ammo:  true,
				Lit:   true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mmrtrBuildModel(%s): %v", style, err)
			}
			if math.Abs(rep.MinY) > 1e-5 {
				t.Fatalf("minY = %v, want 0", rep.MinY)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s non-finite vertex %v", p.Material.Name, pos)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite uv %v", p.Material.Name, uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range [0, %d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshMortarDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outSteep := filepath.Join(dir, "steep.glb")
	outLow := filepath.Join(dir, "low.glb")
	outNoAmmo := filepath.Join(dir, "noammo.glb")
	outTall := filepath.Join(dir, "tall.glb")
	outUnlit := filepath.Join(dir, "unlit.glb")

	opts := mmrtrOptions{
		Style: "plasma",
		Elev:  60,
		Ammo:  true,
		Lit:   true,
		Seed:  99,
	}
	repA, err := mmrtrWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mmrtrWriteGLB(outB, opts)
	if err != nil {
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
	if !bytes.Equal(bytesA, bytesB) || repA.Triangles != repB.Triangles {
		t.Fatalf("expected deterministic byte-identical GLB for same seed")
	}

	// Higher elevation raises muzzle MaxY relative to lower elevation.
	optsLow := opts
	optsLow.Elev = 42
	repLow, err := mmrtrWriteGLB(outLow, optsLow)
	if err != nil {
		t.Fatalf("write low: %v", err)
	}
	optsSteep := opts
	optsSteep.Elev = 78
	repSteep, err := mmrtrWriteGLB(outSteep, optsSteep)
	if err != nil {
		t.Fatalf("write steep: %v", err)
	}
	if repSteep.MaxY <= repLow.MaxY+0.15 {
		t.Fatalf("expected steeper elevation to raise maxY: steep=%v low=%v", repSteep.MaxY, repLow.MaxY)
	}

	// Custom dimensions scale overall height.
	optsTall := opts
	optsTall.Width = 2.4
	optsTall.Depth = 2.5
	optsTall.Height = 2.6
	repTall, err := mmrtrWriteGLB(outTall, optsTall)
	if err != nil {
		t.Fatalf("write tall: %v", err)
	}
	if repTall.MaxY <= repA.MaxY+0.5 {
		t.Fatalf("expected custom height to increase maxY: tall=%v base=%v", repTall.MaxY, repA.MaxY)
	}

	// Disabling ammo reduces triangle count and material slots.
	optsNoAmmo := opts
	optsNoAmmo.Ammo = false
	repNoAmmo, err := mmrtrWriteGLB(outNoAmmo, optsNoAmmo)
	if err != nil {
		t.Fatalf("write noammo: %v", err)
	}
	if repNoAmmo.Triangles >= repA.Triangles {
		t.Fatalf("expected fewer triangles without ammo: noammo=%d full=%d", repNoAmmo.Triangles, repA.Triangles)
	}
	if repNoAmmo.Materials >= repA.Materials {
		t.Fatalf("expected fewer materials without ammo: noammo=%d full=%d", repNoAmmo.Materials, repA.Materials)
	}

	// Disabling lit removes emissive glow (and holographic reticle geometry on plasma).
	optsUnlit := opts
	optsUnlit.Lit = false
	repUnlit, err := mmrtrWriteGLB(outUnlit, optsUnlit)
	if err != nil {
		t.Fatalf("write unlit: %v", err)
	}
	if repUnlit.Triangles >= repA.Triangles {
		t.Fatalf("expected plasma -lit=false to omit holo reticle triangles: unlit=%d lit=%d", repUnlit.Triangles, repA.Triangles)
	}
	builtUnlit, _, err := mmrtrBuildModel(optsUnlit)
	if err != nil {
		t.Fatalf("mmrtrBuildModel unlit: %v", err)
	}
	for _, d := range builtUnlit.Drawables {
		for _, p := range d.Parts {
			if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
				t.Fatalf("expected zero emissive when -lit=false, got %v on %s", p.Material.Emissive, p.Material.Name)
			}
		}
	}
}

func TestMeshMortarTextOutputAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "mortar.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "mortar",
		"-o", outPath,
		"-style", "siege",
		"-width", "2.0",
		"-depth", "2.2",
		"-height", "1.6",
		"-elev", "55",
		"-ammo=false",
		"-lit=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "style=siege") || !strings.Contains(line, "elev=55.0deg") ||
		!strings.Contains(line, "ammo=false") || !strings.Contains(line, "lit=false") {
		t.Fatalf("unexpected text output: %q", line)
	}

	errCases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_out", []string{"gen", "mesh", "mortar"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "mortar", "-o", outPath, "extra"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "mortar", "-o", outPath, "-style", "howitzer"}, ExitUsage},
		{"bad_width_low", []string{"gen", "mesh", "mortar", "-o", outPath, "-width", "0.2"}, ExitUsage},
		{"bad_width_high", []string{"gen", "mesh", "mortar", "-o", outPath, "-width", "9"}, ExitUsage},
		{"bad_depth_low", []string{"gen", "mesh", "mortar", "-o", outPath, "-depth", "0.1"}, ExitUsage},
		{"bad_height_low", []string{"gen", "mesh", "mortar", "-o", outPath, "-height", "0.3"}, ExitUsage},
		{"bad_elev_low", []string{"gen", "mesh", "mortar", "-o", outPath, "-elev", "35"}, ExitUsage},
		{"bad_elev_high", []string{"gen", "mesh", "mortar", "-o", outPath, "-elev", "85"}, ExitUsage},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			got := Run(tc.args, nil, &outBuf, &errBuf)
			if got != tc.wantCode {
				t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", tc.args, got, tc.wantCode, errBuf.String())
			}
		})
	}
}
