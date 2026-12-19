package authormeshfiretruck

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDroneAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range DroneStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultDroneOptions()
			opts.Style = style
			built, rep, err := BuildMeshDrone(opts)
			if err != nil {
				t.Fatalf("BuildMeshDrone(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("expected non-empty built scene for %s", style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry for %s: %+v", style, rep)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("expected UVs and tangents for %s: hasUVs=%v hasTangents=%v", style, rep.HasUVs, rep.HasTangents)
			}
			if len(rep.Materials) != 3 {
				t.Fatalf("expected 3 materials (hull, trim, glow) for %s, got %v", style, rep.Materials)
			}
			// Centered at (0, 0, 0).
			for axis := range 3 {
				mid := (rep.Bounds.Min[axis] + rep.Bounds.Max[axis]) * 0.5
				if math.Abs(mid) > 1e-4 {
					t.Fatalf("%s not centered on axis %d: min=%v max=%v mid=%v", style, axis, rep.Bounds.Min[axis], rep.Bounds.Max[axis], mid)
				}
			}
			// Overall X span should closely match requested span.
			gotSpan := rep.Bounds.Max[0] - rep.Bounds.Min[0]
			if math.Abs(gotSpan-opts.Span) > opts.Span*0.08 {
				t.Fatalf("%s span mismatch: got %.4f want ~%.4f", style, gotSpan, opts.Span)
			}

			// Verify finite positions and unit outward normals on every part.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %s normal count mismatch", style, p.Material.Name)
					}
					for i, n := range p.Mesh.Normals {
						if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) {
							t.Fatalf("%s part %s normal %d has NaN", style, p.Material.Name, i)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s normal %d not unit length: %v", style, p.Material.Name, i, l)
						}
					}
					if p.Material.Name == "drone_glow" {
						em := p.Material.Emissive
						if em.X+em.Y+em.Z <= 0 {
							t.Fatalf("%s expected positive emissive on drone_glow when glow=true", style)
						}
					}
				}
			}

			// GLB write & gltf.Load round-trip.
			out := filepath.Join(dir, string(style)+".glb")
			wrep, err := WriteMeshDroneGLB(out, opts)
			if err != nil {
				t.Fatalf("WriteMeshDroneGLB(%s): %v", style, err)
			}
			if wrep.Bytes == 0 || wrep.File != out {
				t.Fatalf("unexpected write report: %+v", wrep)
			}
			raw, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			gdoc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(gdoc.Meshes) == 0 {
				t.Fatalf("expected glTF meshes in %s", out)
			}
		})
	}
}

func TestMeshDroneRotorAngleAndGlow(t *testing.T) {
	// RotorAngle must visibly rotate vertices for every style.
	for _, style := range DroneStyles() {
		o0 := DefaultDroneOptions()
		o0.Style = style
		o0.RotorAngle = 0
		b0, _, err := BuildMeshDrone(o0)
		if err != nil {
			t.Fatalf("BuildMeshDrone(%s, 0): %v", style, err)
		}

		o1 := o0
		o1.RotorAngle = 37.5
		b1, _, err := BuildMeshDrone(o1)
		if err != nil {
			t.Fatalf("BuildMeshDrone(%s, 37.5): %v", style, err)
		}

		// Compare trim part vertices (where rotors/impellers live).
		p0 := b0.Drawables[0].Parts[1].Mesh.Positions
		p1 := b1.Drawables[0].Parts[1].Mesh.Positions
		if len(p0) != len(p1) {
			t.Fatalf("%s trim vertex count changed with rotor-angle", style)
		}
		moved := 0
		for i := range p0 {
			dx := float64(p0[i].X - p1[i].X)
			dy := float64(p0[i].Y - p1[i].Y)
			dz := float64(p0[i].Z - p1[i].Z)
			if dx*dx+dy*dy+dz*dz > 1e-8 {
				moved++
			}
		}
		if moved == 0 {
			t.Fatalf("%s rotor-angle had no effect on trim vertices", style)
		}
	}

	// Glow=false must zero out emissive factor on drone_glow.
	opts := DefaultDroneOptions()
	opts.Style = DroneStyleCombat
	opts.Glow = false
	built, rep, err := BuildMeshDrone(opts)
	if err != nil {
		t.Fatalf("BuildMeshDrone(glow=false): %v", err)
	}
	if rep.Glow {
		t.Fatalf("expected report.Glow=false")
	}
	for _, p := range built.Drawables[0].Parts {
		if p.Material.Name == "drone_glow" {
			em := p.Material.Emissive
			if em.X != 0 || em.Y != 0 || em.Z != 0 {
				t.Fatalf("expected zero emissive when glow=false, got %+v", em)
			}
		}
	}
}

func TestMeshDroneDeterminism(t *testing.T) {
	opts := DefaultDroneOptions()
	opts.Style = DroneStyleHex
	opts.Span = 1.2
	opts.RotorAngle = 25
	opts.Seed = 42

	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.glb")
	f2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshDroneGLB(f1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshDroneGLB(f2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(f1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(f2)
	if err != nil {
		t.Fatal(err)
	}
	if len(b1) != len(b2) {
		t.Fatalf("non-deterministic byte length: %d vs %d", len(b1), len(b2))
	}
	for i := range b1 {
		if b1[i] != b2[i] {
			t.Fatalf("non-deterministic byte at offset %d", i)
		}
	}
}

func TestMeshDroneValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts DroneOptions
	}{
		{"bad-style", DroneOptions{Style: "zeppelin"}},
		{"span-too-small", DroneOptions{Span: 0.01}},
		{"span-too-large", DroneOptions{Span: 50.0}},
		{"span-nan", DroneOptions{Span: math.NaN()}},
		{"rotor-inf", DroneOptions{RotorAngle: math.Inf(1)}},
		{"bad-hull-color", DroneOptions{HullColor: "xyz"}},
		{"bad-trim-color", DroneOptions{TrimColor: "#12345"}},
		{"bad-glow-color", DroneOptions{GlowColor: "#gggggg"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshDrone(tc.opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
	if _, err := WriteMeshDroneGLB("", DefaultDroneOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
