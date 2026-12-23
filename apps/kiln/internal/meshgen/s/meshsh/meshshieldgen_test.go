package meshsh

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

func TestMeshShieldGenAllStylesAndValidity(t *testing.T) {
	styles := []string{"dome", "pylon", "portable", "relay"}

	for i, style := range styles {
		opts := msgnOptions{
			Style:  style,
			Active: true,
			Seed:   int64(i + 1),
		}
		built, rep, err := msgnBuild(opts)
		if err != nil {
			t.Fatalf("style=%s: msgnBuild failed: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
			t.Fatalf("style=%s: unexpected counts verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		// Grounded at y = 0 and matching style default dimensions.
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style=%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
		}
		if math.Abs((rep.BoundsMax[0]-rep.BoundsMin[0])-rep.Width) > 1e-2 {
			t.Fatalf("style=%s: width mismatch got %.4f want %.4f", style, rep.BoundsMax[0]-rep.BoundsMin[0], rep.Width)
		}
		if math.Abs((rep.BoundsMax[1]-rep.BoundsMin[1])-rep.Height) > 1e-2 {
			t.Fatalf("style=%s: height mismatch got %.4f want %.4f", style, rep.BoundsMax[1]-rep.BoundsMin[1], rep.Height)
		}
		if math.Abs((rep.BoundsMax[2]-rep.BoundsMin[2])-rep.Depth) > 1e-2 {
			t.Fatalf("style=%s: depth mismatch got %.4f want %.4f", style, rep.BoundsMax[2]-rep.BoundsMin[2], rep.Depth)
		}

		hasEmissive := false
		for _, d := range built.Drawables {
			for pi, part := range d.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style=%s part=%d: invalid mesh counts pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style=%s part=%d: attribute length mismatch", style, pi)
				}
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
				for vi, p := range m.Positions {
					if !msgnIsFinite(float64(p.X)) || !msgnIsFinite(float64(p.Y)) || !msgnIsFinite(float64(p.Z)) {
						t.Fatalf("style=%s part=%d vert=%d: non-finite position %+v", style, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !msgnIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("style=%s part=%d vert=%d: non-unit normal %+v (len=%v)", style, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if !msgnIsFinite(float64(uv.X)) || !msgnIsFinite(float64(uv.Y)) {
						t.Fatalf("style=%s part=%d vert=%d: non-finite uv %+v", style, pi, vi, uv)
					}
				}
				maxIdx := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= maxIdx {
						t.Fatalf("style=%s part=%d idx=%d: out of range %d >= %d", style, pi, ii, idx, maxIdx)
					}
				}
			}
		}
		if !hasEmissive {
			t.Fatalf("style=%s: expected emissive material when active=true", style)
		}
	}
}

func TestMeshShieldGenDeterminismAndInactive(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "dome_a.glb")
	outB := filepath.Join(dir, "dome_b.glb")

	opts := msgnOptions{
		Style:      "dome",
		Width:      5.4,
		Depth:      5.0,
		Height:     6.2,
		Coils:      6,
		Fins:       6,
		Active:     true,
		ArmorColor: "#2d3540",
		CoilColor:  "#d4843a",
		CoreColor:  "#18e8ff",
		Seed:       42,
	}
	if _, err := msgnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msgnWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Inactive mode disables emissive channels.
	optsOff := opts
	optsOff.Active = false
	builtOff, _, err := msgnBuild(optsOff)
	if err != nil {
		t.Fatalf("build inactive: %v", err)
	}
	for _, d := range builtOff.Drawables {
		for _, part := range d.Parts {
			em := part.Material.Emissive
			if em.X > 0 || em.Y > 0 || em.Z > 0 {
				t.Fatalf("expected zero emissive when active=false, got %+v on %s", em, part.Material.Name)
			}
		}
	}
}

func TestMeshShieldGenCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDome := filepath.Join(dir, "shield_dome.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shieldgen",
		"-style", "dome",
		"-width", "5.0",
		"-depth", "5.0",
		"-height", "5.5",
		"-coils", "6",
		"-fins", "4",
		"-seed", "9",
		"-armor-color", "#3d4650",
		"-coil-color", "#c4783e",
		"-core-color", "#24dcff",
		"-json",
		"-o", outDome,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh shieldgen dome exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msgnShieldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDome ||
		doc.Style != "dome" || doc.Coils != 6 || doc.Fins != 4 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-5.5) > 1e-2 {
		t.Fatalf("unexpected Y bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outDome)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for portable style.
	outPortable := filepath.Join(dir, "shield_portable.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shieldgen",
		"-style", "portable",
		"-o", outPortable,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh shieldgen portable exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPortable) || !strings.Contains(stdout.String(), "style=portable") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshShieldGenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "shieldgen"},
		{"gen", "mesh", "shieldgen", "extra.glb", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-coils", "1", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-coils", "13", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-fins", "2", "-o", outPath},
		{"gen", "mesh", "shieldgen", "-fins", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails during build (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "shieldgen", "-core-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad core-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
