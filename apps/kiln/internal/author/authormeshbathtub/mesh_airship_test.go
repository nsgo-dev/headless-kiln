package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAirshipAllStyles(t *testing.T) {
	for _, style := range AirshipStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultMeshAirshipOptions()
			opts.Style = style
			opts.Length = 0 // exercise per-style default length/height
			opts.Glow = DefaultAirshipGlowForStyle(style)

			built, rep, err := BuildMeshAirship(opts)
			if err != nil {
				t.Fatalf("BuildMeshAirship(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("expected non-empty built scene for %s", style)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-empty mesh, got %d verts / %d tris", rep.Vertices, rep.Triangles)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("expected HasUVs and HasTangents true, got UVs=%v Tangents=%v", rep.HasUVs, rep.HasTangents)
			}

			// Centered at origin (0, 0, 0).
			for axis := 0; axis < 3; axis++ {
				mid := 0.5 * (rep.Bounds.Min[axis] + rep.Bounds.Max[axis])
				if math.Abs(mid) > 1e-3 {
					t.Fatalf("axis %d not centered at 0: min=%.6f max=%.6f mid=%.6f",
						axis, rep.Bounds.Min[axis], rep.Bounds.Max[axis], mid)
				}
			}

			wantLen := DefaultAirshipLengthForStyle(style)
			if math.Abs(rep.Length-wantLen) > 1e-3 {
				t.Fatalf("length = %.6f, want %.6f", rep.Length, wantLen)
			}
			if style == AirshipStyleBalloon {
				spanY := rep.Bounds.Max[1] - rep.Bounds.Min[1]
				if math.Abs(spanY-wantLen) > 1e-3 {
					t.Fatalf("balloon Y span = %.6f, want %.6f", spanY, wantLen)
				}
			} else {
				spanZ := rep.Bounds.Max[2] - rep.Bounds.Min[2]
				if math.Abs(spanZ-wantLen) > 1e-3 {
					t.Fatalf("%s Z span = %.6f, want %.6f", style, spanZ, wantLen)
				}
			}

			if len(rep.Materials) < 4 {
				t.Fatalf("expected multi-material assignment (>=4), got %v", rep.Materials)
			}

			// Verify every vertex has finite position, unit normal, and matching UVs/tangents.
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) || len(m.Positions) != len(m.Tangents) {
						t.Fatalf("attribute length mismatch on %s: pos=%d nrm=%d uv=%d tan=%d",
							part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal on %s[%d]: len=%v (%v)", part.Material.Name, i, nl, n)
						}
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position on %s[%d]: %v", part.Material.Name, i, p)
						}
					}
				}
			}
		})
	}
}

func TestMeshAirshipCustomLength(t *testing.T) {
	for _, style := range AirshipStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultMeshAirshipOptions()
			opts.Style = style
			opts.Length = 22.5

			_, rep, err := BuildMeshAirship(opts)
			if err != nil {
				t.Fatalf("BuildMeshAirship(%s): %v", style, err)
			}
			if math.Abs(rep.Length-22.5) > 1e-3 {
				t.Fatalf("length = %.6f, want 22.5", rep.Length)
			}
		})
	}
}

func TestMeshAirshipGlowToggle(t *testing.T) {
	for _, style := range AirshipStyles() {
		t.Run(string(style), func(t *testing.T) {
			offOpts := DefaultMeshAirshipOptions()
			offOpts.Style = style
			offOpts.Glow = false

			onOpts := offOpts
			onOpts.Glow = true

			builtOff, _, err := BuildMeshAirship(offOpts)
			if err != nil {
				t.Fatalf("glow off: %v", err)
			}
			builtOn, _, err := BuildMeshAirship(onOpts)
			if err != nil {
				t.Fatalf("glow on: %v", err)
			}

			findGlow := func(parts []struct {
				name string
				e    [3]float32
			}) ([3]float32, bool) {
				for _, p := range parts {
					if p.name == "airship_glow" {
						return p.e, true
					}
				}
				return [3]float32{}, false
			}

			var offParts, onParts []struct {
				name string
				e    [3]float32
			}
			for _, p := range builtOff.Drawables[0].Parts {
				offParts = append(offParts, struct {
					name string
					e    [3]float32
				}{p.Material.Name, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}})
			}
			for _, p := range builtOn.Drawables[0].Parts {
				onParts = append(onParts, struct {
					name string
					e    [3]float32
				}{p.Material.Name, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}})
			}

			eOff, okOff := findGlow(offParts)
			eOn, okOn := findGlow(onParts)
			if !okOff || !okOn {
				t.Fatalf("expected airship_glow material part on %s", style)
			}
			if eOff != [3]float32{0, 0, 0} {
				t.Fatalf("expected zero emissive when glow=false, got %v", eOff)
			}
			if eOn[0] <= 0 && eOn[1] <= 0 && eOn[2] <= 0 {
				t.Fatalf("expected positive emissive when glow=true, got %v", eOn)
			}
		})
	}
}

func TestMeshAirshipDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "zeppelin_a.glb")
	outB := filepath.Join(dir, "zeppelin_b.glb")
	outC := filepath.Join(dir, "zeppelin_c.glb")

	opts := DefaultMeshAirshipOptions()
	opts.Style = AirshipStyleZeppelin
	opts.Length = 16.0
	opts.Glow = true
	opts.Seed = 42
	opts.HullColor = "#d8ccb2"
	opts.GondolaColor = "#5e3c24"
	opts.TrimColor = "#d4a23c"

	repA, err := WriteMeshAirshipGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshAirshipGLB A: %v", err)
	}
	repB, err := WriteMeshAirshipGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshAirshipGLB B: %v", err)
	}
	if repA.Bytes <= 0 || repA.Bytes != repB.Bytes {
		t.Fatalf("unexpected byte counts: A=%d B=%d", repA.Bytes, repB.Bytes)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected identical deterministic GLB bytes for identical options")
	}

	doc, err := gltf.Load(rawA, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected loaded GLB to contain meshes")
	}

	// Different seed should produce distinct GLB bytes.
	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshAirshipGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshAirshipGLB C: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different GLB bytes when seed changes")
	}
}

func TestMeshAirshipValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshAirshipOptions)
	}{
		{"bad style", func(o *MeshAirshipOptions) { o.Style = "ornithopter" }},
		{"negative length", func(o *MeshAirshipOptions) { o.Length = -5 }},
		{"too small length", func(o *MeshAirshipOptions) { o.Length = 0.2 }},
		{"too large length", func(o *MeshAirshipOptions) { o.Length = 500 }},
		{"NaN length", func(o *MeshAirshipOptions) { o.Length = math.NaN() }},
		{"Inf length", func(o *MeshAirshipOptions) { o.Length = math.Inf(1) }},
		{"bad hull color", func(o *MeshAirshipOptions) { o.HullColor = "red" }},
		{"bad gondola color", func(o *MeshAirshipOptions) { o.GondolaColor = "#12345" }},
		{"bad trim color", func(o *MeshAirshipOptions) { o.TrimColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshAirshipOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshAirship(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshAirshipGLB("", DefaultMeshAirshipOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
