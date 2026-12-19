package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTrainAllStylesAndGeometry(t *testing.T) {
	dir := t.TempDir()

	for _, style := range MeshTrainStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshTrainOptions()
			opts.Style = style

			built, rep, err := BuildMeshTrain(opts)
			if err != nil {
				t.Fatalf("BuildMeshTrain(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("report.Style = %q, want %q", rep.Style, style)
			}
			if rep.Length < 8.0 || rep.Length > 15.0 {
				t.Fatalf("default length for %s = %.2f, want realistic ~10-13m", style, rep.Length)
			}
			if !rep.Lit || !rep.HasEmissive {
				t.Fatalf("%s: expected Lit=true and HasEmissive=true by default, got %+v", style, rep)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 || rep.Submeshes < 4 {
				t.Fatalf("%s: unexpected geometry counts: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: not grounded at Y=0: BoundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 3.0 {
				t.Fatalf("%s: train height too short: BoundsMax=%v", style, rep.BoundsMax)
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanZ < rep.Length*0.85 || spanZ > rep.Length*1.25 {
				t.Fatalf("%s: Z span %.2f out of expected range for length %.2f", style, spanZ, rep.Length)
			}

			// Verify every vertex normal is unit-length, finite, and UVs are finite, and winding matches normals.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s: mismatched attribute lengths", style, part.Material.Name)
					}
					for i, n := range m.Normals {
						if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) {
							t.Fatalf("%s part %s vert %d: NaN normal", style, part.Material.Name, i)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s vert %d: non-unit normal length %v", style, part.Material.Name, i, l)
						}
					}
					for i, uv := range m.UVs {
						if !mtrnTrainIsFinite(float64(uv.X)) || !mtrnTrainIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s vert %d: non-finite UV %v", style, part.Material.Name, i, uv)
						}
					}
					for tIdx := 0; tIdx+2 < len(m.Indices); tIdx += 3 {
						i0, i1, i2 := m.Indices[tIdx], m.Indices[tIdx+1], m.Indices[tIdx+2]
						p0 := mtrnTrainV3(float64(m.Positions[i0].X), float64(m.Positions[i0].Y), float64(m.Positions[i0].Z))
						p1 := mtrnTrainV3(float64(m.Positions[i1].X), float64(m.Positions[i1].Y), float64(m.Positions[i1].Z))
						p2 := mtrnTrainV3(float64(m.Positions[i2].X), float64(m.Positions[i2].Y), float64(m.Positions[i2].Z))
						fn := p1.Sub(p0).Cross(p2.Sub(p0))
						if fn.Len() < 1e-10 {
							continue
						}
						fn = fn.Norm()
						vn := mtrnTrainV3(float64(m.Normals[i0].X), float64(m.Normals[i0].Y), float64(m.Normals[i0].Z))
						dot := fn.x*vn.x + fn.y*vn.y + fn.z*vn.z
						if dot < 0.0 {
							t.Fatalf("%s part %s tri %d: inverted winding (dot=%.4f)", style, part.Material.Name, tIdx/3, dot)
						}
					}
				}
			}

			// GLB round-trip verification via gltf.Load
			outPath := filepath.Join(dir, style+".glb")
			wRep, err := WriteMeshTrainGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshTrainGLB(%s): %v", style, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wRep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read GLB: %v", err)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != wRep.Submeshes {
				t.Fatalf("%s: gltf meshes=%d materials=%d (want %d)", style, len(doc.Meshes), len(doc.Materials), wRep.Submeshes)
			}
		})
	}
}

func TestMeshTrainLitAndLengthOptions(t *testing.T) {
	// Test -lit=false disables emissive materials
	opts := DefaultMeshTrainOptions()
	opts.Style = MeshTrainStyleMetro
	opts.Lit = false
	built, rep, err := BuildMeshTrain(opts)
	if err != nil {
		t.Fatalf("BuildMeshTrain unlit: %v", err)
	}
	if rep.Lit || rep.HasEmissive {
		t.Fatalf("expected Lit=false, HasEmissive=false; got %+v", rep)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("unlit part %s still has emissive %v", part.Material.Name, e)
			}
		}
	}

	// Test custom -length scales longitudinal extent cleanly
	shortOpts := DefaultMeshTrainOptions()
	shortOpts.Style = MeshTrainStyleBullet
	shortOpts.Length = 8.0
	_, shortRep, err := BuildMeshTrain(shortOpts)
	if err != nil {
		t.Fatalf("BuildMeshTrain short: %v", err)
	}
	longOpts := DefaultMeshTrainOptions()
	longOpts.Style = MeshTrainStyleBullet
	longOpts.Length = 16.0
	_, longRep, err := BuildMeshTrain(longOpts)
	if err != nil {
		t.Fatalf("BuildMeshTrain long: %v", err)
	}
	shortSpan := shortRep.BoundsMax[2] - shortRep.BoundsMin[2]
	longSpan := longRep.BoundsMax[2] - longRep.BoundsMin[2]
	if longSpan <= shortSpan*1.7 {
		t.Fatalf("expected long span (%.2f) to be substantially larger than short span (%.2f)", longSpan, shortSpan)
	}
	if math.Abs(shortRep.BoundsMin[1]) > 1e-5 || math.Abs(longRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom length models not grounded: short=%v long=%v", shortRep.BoundsMin, longRep.BoundsMin)
	}
}

func TestMeshTrainDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshTrainOptions()
	opts.Style = MeshTrainStyleSteam
	opts.BodyColor = "#14181e"
	opts.TrimColor = "#d4a84f"
	opts.WheelColor = "#2a2e34"

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshTrainGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshTrainGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read first: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output: %d vs %d bytes", len(b1), len(b2))
	}
}

func TestMeshTrainValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshTrainOptions
	}{
		{"unknown style", MeshTrainOptions{Style: "monorail", Lit: true}},
		{"negative length", MeshTrainOptions{Style: "steam", Length: -2.0}},
		{"nan length", MeshTrainOptions{Style: "steam", Length: math.NaN()}},
		{"inf length", MeshTrainOptions{Style: "steam", Length: math.Inf(1)}},
		{"bad body color", MeshTrainOptions{Style: "steam", BodyColor: "black"}},
		{"bad trim color", MeshTrainOptions{Style: "steam", TrimColor: "#12345"}},
		{"bad wheel color", MeshTrainOptions{Style: "steam", WheelColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshTrain(tc.opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshTrainGLB("", DefaultMeshTrainOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
