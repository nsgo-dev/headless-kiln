package meshcar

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

func mcrgpFindPart(built *scenemodel.Built, name string) *scenemodel.Part {
	if built == nil || len(built.Drawables) == 0 {
		return nil
	}
	for i := range built.Drawables[0].Parts {
		if built.Drawables[0].Parts[i].Material.Name == name {
			return &built.Drawables[0].Parts[i]
		}
	}
	return nil
}

func TestMeshCargoPlaneStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		wantMaterial   string
		wantMinSubmesh int
	}{
		{"military", "olive", 11},
		{"bush", "arctic", 11},
		{"dropship", "stealth", 11},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			built, rep, err := mcrgpBuild(mcrgpOptions{
				Style:    tc.style,
				Material: mcrgpMatAuto,
				Open:     0.45,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mcrgpBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Material != tc.wantMaterial {
				t.Fatalf("material = %q, want %q", rep.Material, tc.wantMaterial)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true when Lit=true")
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d", rep.Submeshes, tc.wantMinSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("aircraft not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}

			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < rep.Wingspan*0.90 || spanX > rep.Wingspan*1.12 {
				t.Fatalf("wingspan X = %.2f, expected near %.2f", spanX, rep.Wingspan)
			}
			lenZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if lenZ < rep.Length*0.90 || lenZ > rep.Length*1.15 {
				t.Fatalf("length Z = %.2f, expected near %.2f", lenZ, rep.Length)
			}
			heightY := rep.BoundsMax[1] - rep.BoundsMin[1]
			if heightY < rep.Height*0.85 || heightY > rep.Height*1.25 {
				t.Fatalf("height Y = %.2f, expected near %.2f", heightY, rep.Height)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mcrgpIsFinite(float64(p.X)) || !mcrgpIsFinite(float64(p.Y)) || !mcrgpIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mcrgpIsFinite(float64(uv.X)) || !mcrgpIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite UV %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshCargoPlaneRampOpenAndLitVariation(t *testing.T) {
	builtClosed, repClosed, err := mcrgpBuild(mcrgpOptions{
		Style: "military",
		Open:  0.0,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("build closed: %v", err)
	}
	builtOpen, repOpen, err := mcrgpBuild(mcrgpOptions{
		Style: "military",
		Open:  1.0,
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("build open: %v", err)
	}

	if !repClosed.HasEmissive {
		t.Fatalf("expected HasEmissive=true when Lit=true")
	}
	if repOpen.HasEmissive {
		t.Fatalf("expected HasEmissive=false when Lit=false")
	}
	if math.Abs(repClosed.BoundsMin[1]) > 1e-4 || math.Abs(repOpen.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bounds for both closed (%v) and open (%v)", repClosed.BoundsMin, repOpen.BoundsMin)
	}

	hullA := mcrgpFindPart(builtClosed, "cargoplane_hull")
	hullB := mcrgpFindPart(builtOpen, "cargoplane_hull")
	if hullA == nil || hullB == nil {
		t.Fatalf("expected cargoplane_hull submesh in both builds")
	}
	if len(hullA.Mesh.Positions) != len(hullB.Mesh.Positions) {
		t.Fatalf("expected matching hull vertex counts, got %d vs %d", len(hullA.Mesh.Positions), len(hullB.Mesh.Positions))
	}

	maxDelta := 0.0
	for i := range hullA.Mesh.Positions {
		pa, pb := hullA.Mesh.Positions[i], hullB.Mesh.Positions[i]
		dx := float64(pa.X - pb.X)
		dy := float64(pa.Y - pb.Y)
		dz := float64(pa.Z - pb.Z)
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if d > maxDelta {
			maxDelta = d
		}
	}
	if maxDelta < 1.0 {
		t.Fatalf("expected lowering rear ramp to move hull vertices significantly, maxDelta=%v", maxDelta)
	}
}

func TestMeshCargoPlaneMaterialPresets(t *testing.T) {
	presets := []string{"olive", "arctic", "desert", "stealth", "civilian"}
	seen := make(map[[3]float32]string, len(presets))
	for _, p := range presets {
		built, rep, err := mcrgpBuild(mcrgpOptions{
			Style:    "military",
			Material: p,
			Open:     0.25,
			Lit:      true,
			Seed:     3,
		})
		if err != nil {
			t.Fatalf("material %s failed: %v", p, err)
		}
		if rep.Material != p {
			t.Fatalf("rep.Material = %q, want %q", rep.Material, p)
		}
		hull := mcrgpFindPart(built, "cargoplane_hull")
		if hull == nil {
			t.Fatalf("missing cargoplane_hull for %s", p)
		}
		key := [3]float32{hull.Material.BaseColor.X, hull.Material.BaseColor.Y, hull.Material.BaseColor.Z}
		if prev, ok := seen[key]; ok {
			t.Fatalf("material %s shares identical hull BaseColor with %s", p, prev)
		}
		seen[key] = p
	}
}

func TestMeshCargoPlaneDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "cargoplane",
			"-style", "dropship",
			"-length", "27.5",
			"-wingspan", "31.0",
			"-height", "9.6",
			"-open", "0.75",
			"-lit",
			"-material", "stealth",
			"-seed", "99",
			"-out", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshCargoPlaneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMil := filepath.Join(dir, "military.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cargoplane",
		"-style", "military",
		"-length", "30.0",
		"-wingspan", "40.0",
		"-height", "12.0",
		"-open", "0.60",
		"-material", "desert",
		"-seed", "17",
		"-json",
		"-out", outMil,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcargoplane military exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrgpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMil ||
		doc.Style != "military" || doc.Material != "desert" || !doc.HasEmissive ||
		doc.Submeshes != 11 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outMil)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 11 {
		t.Fatalf("expected 11 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for arctic bush cargo plane.
	outBush := filepath.Join(dir, "bush.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cargoplane",
		"-style", "bush",
		"-open", "1.0",
		"-lit=false",
		"-out", outBush,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcargoplane bush exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outBush) || !strings.Contains(plain, "style=bush") || !strings.Contains(plain, "material=arctic") || !strings.Contains(plain, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshCargoPlaneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cargoplane"},
		{"gen", "mesh", "cargoplane", "extra.glb", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-style", "glider", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-material", "chrome", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-length", "5.0", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-length", "80.0", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-wingspan", "8.0", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-wingspan", "90.0", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-height", "2.0", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-height", "25.0", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-open", "-0.1", "-out", outPath},
		{"gen", "mesh", "cargoplane", "-open", "1.2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
