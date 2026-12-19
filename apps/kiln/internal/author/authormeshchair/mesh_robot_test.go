package authormeshchair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func mrbtCheckMeshIntegrity(t *testing.T, label string, m *render3d.Mesh) {
	t.Helper()
	n := len(m.Positions)
	if n == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
		t.Fatalf("%s: invalid vertex/index counts: verts=%d indices=%d", label, n, len(m.Indices))
	}
	if len(m.Normals) != n || len(m.UVs) != n || len(m.Tangents) != n {
		t.Fatalf("%s: attribute mismatch: pos=%d norm=%d uv=%d tan=%d", label, n, len(m.Normals), len(m.UVs), len(m.Tangents))
	}
	for i := 0; i < n; i++ {
		p := m.Positions[i]
		if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
			math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
			t.Fatalf("%s: non-finite position at %d: %+v", label, i, p)
		}
		no := m.Normals[i]
		l := math.Sqrt(float64(no.X*no.X + no.Y*no.Y + no.Z*no.Z))
		if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("%s: non-unit normal at %d: %+v (len=%v)", label, i, no, l)
		}
		uv := m.UVs[i]
		if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
			math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
			t.Fatalf("%s: non-finite UV at %d: %+v", label, i, uv)
		}
	}

	// Verify positive signed volume (outward CCW winding).
	var vol6 float64
	for i := 0; i < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			t.Fatalf("%s: index out of range at tri %d", label, i/3)
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		cx := float64(p1.Y)*float64(p2.Z) - float64(p1.Z)*float64(p2.Y)
		cy := float64(p1.Z)*float64(p2.X) - float64(p1.X)*float64(p2.Z)
		cz := float64(p1.X)*float64(p2.Y) - float64(p1.Y)*float64(p2.X)
		vol6 += float64(p0.X)*cx + float64(p0.Y)*cy + float64(p0.Z)*cz
	}
	if vol6 <= 0 {
		t.Fatalf("%s: expected positive outward signed volume, got %v", label, vol6/6.0)
	}
}

func TestMeshRobotAllStylesAndGrounding(t *testing.T) {
	wantHeights := map[string]float64{
		"helper":    1.2,
		"mech":      2.4,
		"rover":     0.9,
		"retro":     1.2,
		"automaton": 1.8,
	}

	for _, style := range MeshRobotStyles() {
		t.Run(style, func(t *testing.T) {
			opts := MeshRobotOptions{
				Style: style,
				Glow:  true,
				Seed:  1,
			}
			built, rep, err := BuildMeshRobotBuilt(opts)
			if err != nil {
				t.Fatalf("BuildMeshRobotBuilt(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("unexpected built structure for %s", style)
			}
			if rep.Style != style || rep.Submeshes != 3 || rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			wantH := wantHeights[style]
			if math.Abs(rep.Height-wantH) > 1e-6 {
				t.Fatalf("%s default height=%v, want %v", style, rep.Height, wantH)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: minY=%v", style, rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-wantH) > 1e-3 {
				t.Fatalf("%s maxY=%v, want %v", style, rep.BoundsMax[1], wantH)
			}

			parts := built.Drawables[0].Parts
			wantNames := []string{"robot_body", "robot_joint", "robot_glow"}
			for i, wantName := range wantNames {
				if parts[i].Material.Name != wantName {
					t.Fatalf("%s part %d material=%q, want %q", style, i, parts[i].Material.Name, wantName)
				}
				mrbtCheckMeshIntegrity(t, style+"-"+wantName, &parts[i].Mesh)
			}
			// Glow submesh should have positive emissive when Glow=true.
			em := parts[2].Material.Emissive
			if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
				t.Fatalf("%s expected positive emissive on robot_glow, got %+v", style, em)
			}
		})
	}
}

func TestMeshRobotGlowAndHeightOptions(t *testing.T) {
	optsOn := MeshRobotOptions{
		Style:  "mech",
		Height: 3.2,
		Glow:   true,
		Seed:   7,
	}
	builtOn, repOn, err := BuildMeshRobotBuilt(optsOn)
	if err != nil {
		t.Fatalf("BuildMeshRobotBuilt(glow=true): %v", err)
	}
	if math.Abs(repOn.BoundsMax[1]-3.2) > 1e-3 || math.Abs(repOn.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom height bounds mismatch: minY=%v maxY=%v", repOn.BoundsMin[1], repOn.BoundsMax[1])
	}
	emOn := builtOn.Drawables[0].Parts[2].Material.Emissive
	if emOn.X <= 0 && emOn.Y <= 0 && emOn.Z <= 0 {
		t.Fatalf("expected emissive > 0 when Glow=true, got %+v", emOn)
	}

	optsOff := optsOn
	optsOff.Glow = false
	builtOff, _, err := BuildMeshRobotBuilt(optsOff)
	if err != nil {
		t.Fatalf("BuildMeshRobotBuilt(glow=false): %v", err)
	}
	emOff := builtOff.Drawables[0].Parts[2].Material.Emissive
	if emOff.X != 0 || emOff.Y != 0 || emOff.Z != 0 {
		t.Fatalf("expected zero emissive when Glow=false, got %+v", emOff)
	}
}

func TestMeshRobotDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "r1.glb")
	out2 := filepath.Join(dir, "r2.glb")
	outDiff := filepath.Join(dir, "r3.glb")

	opts := MeshRobotOptions{
		Style:      "automaton",
		Height:     1.95,
		Glow:       true,
		BodyColor:  "#c48d44",
		JointColor: "#332920",
		GlowColor:  "#ffaa22",
		Seed:       42,
	}

	rep1, err := BuildMeshRobotGLB(out1, opts)
	if err != nil {
		t.Fatalf("BuildMeshRobotGLB 1: %v", err)
	}
	rep2, err := BuildMeshRobotGLB(out2, opts)
	if err != nil {
		t.Fatalf("BuildMeshRobotGLB 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
	if rep1.Bytes != len(b1) || rep2.Bytes != len(b2) {
		t.Fatalf("report bytes mismatch: rep=%d actual=%d", rep1.Bytes, len(b1))
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected gltf doc: meshes=%d materials=%d", len(doc.Meshes), len(doc.Materials))
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := BuildMeshRobotGLB(outDiff, optsDiff); err != nil {
		t.Fatalf("BuildMeshRobotGLB diff seed: %v", err)
	}
	bDiff, err := os.ReadFile(outDiff)
	if err != nil {
		t.Fatalf("read outDiff: %v", err)
	}
	if bytes.Equal(b1, bDiff) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshRobotValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshRobotOptions
	}{
		{"unknown style", MeshRobotOptions{Style: "dragon"}},
		{"negative height", MeshRobotOptions{Style: "helper", Height: -1}},
		{"too small height", MeshRobotOptions{Style: "helper", Height: 0.05}},
		{"too large height", MeshRobotOptions{Style: "helper", Height: 99}},
		{"nan height", MeshRobotOptions{Style: "helper", Height: math.NaN()}},
		{"bad body color", MeshRobotOptions{Style: "helper", BodyColor: "nothex"}},
		{"bad joint color", MeshRobotOptions{Style: "helper", JointColor: "#123"}},
		{"bad glow color", MeshRobotOptions{Style: "helper", GlowColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshRobotBuilt(tc.opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
	if _, err := BuildMeshRobotGLB("", DefaultMeshRobotOptions()); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}
