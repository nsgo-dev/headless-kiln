package meshfl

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

func TestMeshFloatingDockAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name      string
		defWidth  float64
		defDepth  float64
		defHeight float64
		defCleats int
		minMats   int
	}{
		{"marina", 2.6, 6.4, 0.52, 4, 8},
		{"barrel", 3.0, 4.4, 0.62, 4, 8},
		{"swim", 3.6, 3.6, 0.48, 2, 8},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "floatingdock",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh floatingdock %s exit %d: stdout=%s stderr=%s", tc.name, code, stdout.String(), stderr.String())
			}

			var doc mfdkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected doc metadata: %+v", doc)
			}
			if doc.Style != tc.name ||
				math.Abs(doc.Width-tc.defWidth) > 1e-6 ||
				math.Abs(doc.Depth-tc.defDepth) > 1e-6 ||
				math.Abs(doc.Height-tc.defHeight) > 1e-6 ||
				doc.Cleats != tc.defCleats {
				t.Fatalf("unexpected defaults for %s: %+v", tc.name, doc)
			}
			if !doc.Props || !doc.Lit || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats for %s: %+v", tc.name, doc)
			}
			if doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("expected >= %d materials for %s, got submeshes=%d mats=%v", tc.minMats, tc.name, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= tc.defHeight {
				t.Fatalf("style %s boundsMax[1] (%.3f) should exceed deck height (%.3f) with props", tc.name, doc.BoundsMax[1], tc.defHeight)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("expected >= %d GLB materials for %s, got %d", tc.minMats, tc.name, len(g.Materials))
			}
		})
	}
}

func mfdkAssertValidBuilt(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 || len(built.Drawables[0].Parts) == 0 {
		t.Fatalf("expected non-empty drawables and parts")
	}
	for _, p := range built.Drawables[0].Parts {
		nVerts := len(p.Mesh.Positions)
		if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
			t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
		}
		if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
			t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
		}
		for i, v := range p.Mesh.Positions {
			if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
				math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
				math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
				t.Fatalf("part %s non-finite position at %d: %v", p.Material.Name, i, v)
			}
		}
		for i, n := range p.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("part %s non-unit normal at %d: %v (len=%v)", p.Material.Name, i, n, l)
			}
		}
		for i, uv := range p.Mesh.UVs {
			if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
				math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
				t.Fatalf("part %s non-finite UV at %d: %v", p.Material.Name, i, uv)
			}
		}
		for _, idx := range p.Mesh.Indices {
			if int(idx) >= nVerts {
				t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
			}
		}
	}
}

func TestMeshFloatingDockFlagsAndValidity(t *testing.T) {
	// Compare props on vs off, lit on vs off, custom dimensions and cleats.
	for _, style := range []string{"marina", "barrel", "swim"} {
		t.Run(style, func(t *testing.T) {
			optsLit := mfdkOptions{
				style:  style,
				width:  4.2,
				depth:  7.5,
				height: 0.70,
				cleats: 6,
				props:  true,
				lit:    true,
				seed:   11,
			}
			builtLit, repLit, err := mfdkBuildScene(optsLit)
			if err != nil {
				t.Fatalf("build lit %s: %v", style, err)
			}
			mfdkAssertValidBuilt(t, builtLit)

			optsUnlit := optsLit
			optsUnlit.lit = false
			builtUnlit, _, err := mfdkBuildScene(optsUnlit)
			if err != nil {
				t.Fatalf("build unlit %s: %v", style, err)
			}

			checkLamp := func(built *scenemodel.Built, wantLit bool) {
				found := false
				for _, p := range built.Drawables[0].Parts {
					if p.Material.Name != "dock_lamp" {
						continue
					}
					found = true
					e := p.Material.Emissive
					mag := e.X + e.Y + e.Z
					if wantLit && mag <= 0 {
						t.Fatalf("%s: expected lit dock_lamp emissive > 0, got %v", style, e)
					}
					if !wantLit && mag != 0 {
						t.Fatalf("%s: expected unlit dock_lamp emissive == 0, got %v", style, e)
					}
				}
				if !found {
					t.Fatalf("%s: dock_lamp material not found when props=true", style)
				}
			}
			checkLamp(builtLit, true)
			checkLamp(builtUnlit, false)

			optsBare := optsLit
			optsBare.props = false
			optsBare.cleats = 0
			builtBare, repBare, err := mfdkBuildScene(optsBare)
			if err != nil {
				t.Fatalf("build bare %s: %v", style, err)
			}
			mfdkAssertValidBuilt(t, builtBare)

			if repLit.Triangles <= repBare.Triangles {
				t.Fatalf("%s: expected props+cleats tris (%d) > bare tris (%d)", style, repLit.Triangles, repBare.Triangles)
			}
			if math.Abs(repBare.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: bare dock not grounded at y=0: %v", style, repBare.BoundsMin)
			}
		})
	}
}

func TestMeshFloatingDockDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "floatingdock",
			"-style", "barrel",
			"-width", "3.4",
			"-depth", "5.2",
			"-height", "0.65",
			"-cleats", "6",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("barrel run failed (exit %d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=barrel") || !strings.Contains(stdout.String(), "cleats=6") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-for-byte deterministic GLB output for same seed")
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "floatingdock",
		"-style", "barrel",
		"-width", "3.4",
		"-depth", "5.2",
		"-height", "0.65",
		"-cleats", "6",
		"-seed", "100",
		"-o", outC,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("barrel seed=100 failed: %s", stderr.String())
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c.glb: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshFloatingDockUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "dock.glb")

	cases := [][]string{
		{"gen", "mesh", "floatingdock"},
		{"gen", "mesh", "floatingdock", "extra.glb", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-o", filepath.Join(dir, "dock.obj")},
		{"gen", "mesh", "floatingdock", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-width", "20", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-depth", "30", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-height", "2.0", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-cleats", "-2", "-o", outPath},
		{"gen", "mesh", "floatingdock", "-cleats", "13", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
