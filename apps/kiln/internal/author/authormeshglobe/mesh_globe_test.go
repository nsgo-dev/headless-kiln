package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGlobeAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style         string
		defaultRadius float64
		defaultGlow   bool
	}{
		{"desk", 0.16, false},
		{"floor", 0.28, false},
		{"armillary", 0.16, false},
		{"orrery", 0.28, true},
		{"holo", 0.28, true},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshGlobeOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshGlobe(opts)
			if err != nil {
				t.Fatalf("BuildMeshGlobe(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Radius-tc.defaultRadius) > 1e-6 {
				t.Fatalf("radius = %v, want %v", rep.Radius, tc.defaultRadius)
			}
			if math.Abs(rep.Tilt-23.5) > 1e-6 {
				t.Fatalf("tilt = %v, want 23.5", rep.Tilt)
			}
			if rep.Glow != tc.defaultGlow {
				t.Fatalf("glow = %v, want %v", rep.Glow, tc.defaultGlow)
			}
			if rep.Submeshes != 3 {
				t.Fatalf("submeshes = %d, want 3", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.Radius {
				t.Fatalf("BoundsMax[1] = %v too small for radius %v", rep.BoundsMax[1], rep.Radius)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("expected 1 drawable with 3 parts, got %d drawables", len(built.Drawables))
			}

			parts := built.Drawables[0].Parts
			if parts[0].Material.Name != "globe_sphere" ||
				parts[1].Material.Name != "globe_metal" ||
				parts[2].Material.Name != "globe_stand" {
				t.Fatalf("unexpected material names: %q, %q, %q",
					parts[0].Material.Name, parts[1].Material.Name, parts[2].Material.Name)
			}

			em := parts[0].Material.Emissive
			hasEmissive := em.X > 0 || em.Y > 0 || em.Z > 0
			if hasEmissive != tc.defaultGlow {
				t.Fatalf("emissive active = %v (em=%+v), want %v", hasEmissive, em, tc.defaultGlow)
			}

			// Verify unit normals, outward winding, valid indices, and clean UVs on every submesh.
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: len=%v n=%+v", pi, ni, l, n)
					}
				}
				for ui, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
						t.Fatalf("part %d uv %d out of [0,1]^2: %+v", pi, ui, uv)
					}
				}
				for ti := 0; ti < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
						t.Fatalf("part %d tri %d index out of range", pi, ti/3)
					}
					p0 := [3]float64{float64(m.Positions[i0].X), float64(m.Positions[i0].Y), float64(m.Positions[i0].Z)}
					p1 := [3]float64{float64(m.Positions[i1].X), float64(m.Positions[i1].Y), float64(m.Positions[i1].Z)}
					p2 := [3]float64{float64(m.Positions[i2].X), float64(m.Positions[i2].Y), float64(m.Positions[i2].Z)}
					faceN := mglbVecCross(mglbVecSub(p1, p0), mglbVecSub(p2, p0))
					if mglbVecLen(faceN) < 1e-10 {
						continue
					}
					avgN := [3]float64{
						float64(m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X),
						float64(m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y),
						float64(m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z),
					}
					if mglbVecDot(faceN, avgN) <= 0 {
						t.Fatalf("part %d tri %d has inward winding: faceN=%v avgN=%v", pi, ti/3, faceN, avgN)
					}
				}
			}

			// Verify globe_sphere covers full equirectangular [0,1]^2 UV range.
			sphereUVs := parts[0].Mesh.UVs
			minU, maxU := 1.0, 0.0
			minV, maxV := 1.0, 0.0
			for _, uv := range sphereUVs {
				if float64(uv.X) < minU {
					minU = float64(uv.X)
				}
				if float64(uv.X) > maxU {
					maxU = float64(uv.X)
				}
				if float64(uv.Y) < minV {
					minV = float64(uv.Y)
				}
				if float64(uv.Y) > maxV {
					maxV = float64(uv.Y)
				}
			}
			if minU > 0.01 || maxU < 0.99 || minV > 0.01 || maxV < 0.99 {
				t.Fatalf("globe_sphere UVs do not span [0,1]^2: u=[%v,%v] v=[%v,%v]", minU, maxU, minV, maxV)
			}

			// Round-trip through WriteMeshGlobeGLB and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshGlobeGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshGlobeGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(doc.Materials) != 3 {
				t.Fatalf("gltf materials = %d, want 3", len(doc.Materials))
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
		})
	}
}

func TestMeshGlobeTiltGlowAndColors(t *testing.T) {
	// Desk globe with glow enabled and custom tilt/radius/colors.
	opts := MeshGlobeOptions{
		Style:      "desk",
		Radius:     0.22,
		Tilt:       40.0,
		Glow:       true,
		GlowSet:    true,
		GlobeColor: "#22aacc",
		MetalColor: "#dde0e5",
		StandColor: "#332211",
	}
	built, rep, err := BuildMeshGlobe(opts)
	if err != nil {
		t.Fatalf("BuildMeshGlobe: %v", err)
	}
	if !rep.Glow || rep.Tilt != 40.0 || rep.Radius != 0.22 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.GlobeColor != "#22aacc" || rep.MetalColor != "#dde0e5" || rep.StandColor != "#332211" {
		t.Fatalf("unexpected colors: %+v", rep)
	}
	em := built.Drawables[0].Parts[0].Material.Emissive
	if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
		t.Fatalf("expected positive emissive when Glow=true, got %+v", em)
	}

	// Holo with Glow explicitly disabled via GlowSet=true, Glow=false.
	holoNoGlow := MeshGlobeOptions{
		Style:   "holo",
		Tilt:    0,
		Glow:    false,
		GlowSet: true,
	}
	builtHolo, repHolo, err := BuildMeshGlobe(holoNoGlow)
	if err != nil {
		t.Fatalf("BuildMeshGlobe(holo no glow): %v", err)
	}
	if repHolo.Glow {
		t.Fatalf("expected glow=false when explicitly disabled")
	}
	emHolo := builtHolo.Drawables[0].Parts[0].Material.Emissive
	if emHolo.X != 0 || emHolo.Y != 0 || emHolo.Z != 0 {
		t.Fatalf("expected zero emissive when glow disabled, got %+v", emHolo)
	}

	// Verify different tilt changes geometry bounds/positions.
	optsZero := DefaultMeshGlobeOptions()
	optsZero.Style = "armillary"
	optsZero.Tilt = 0
	built0, _, err := BuildMeshGlobe(optsZero)
	if err != nil {
		t.Fatalf("BuildMeshGlobe(tilt=0): %v", err)
	}
	opts45 := optsZero
	opts45.Tilt = 45
	built45, _, err := BuildMeshGlobe(opts45)
	if err != nil {
		t.Fatalf("BuildMeshGlobe(tilt=45): %v", err)
	}
	p0 := built0.Drawables[0].Parts[0].Mesh.Positions[0]
	p45 := built45.Drawables[0].Parts[0].Mesh.Positions[0]
	if p0 == p45 {
		t.Fatalf("expected different north pole position between tilt=0 and tilt=45, both %+v", p0)
	}
}

func TestMeshGlobeDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := MeshGlobeOptions{
		Style:  "orrery",
		Radius: 0.30,
		Tilt:   23.5,
	}
	if _, err := WriteMeshGlobeGLB(outA, opts); err != nil {
		t.Fatalf("WriteMeshGlobeGLB A: %v", err)
	}
	if _, err := WriteMeshGlobeGLB(outB, opts); err != nil {
		t.Fatalf("WriteMeshGlobeGLB B: %v", err)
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
		t.Fatalf("expected deterministic GLB output, files differ (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshGlobeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshGlobeOptions
	}{
		{"bad style", MeshGlobeOptions{Style: "astrolabe", Tilt: 23.5}},
		{"negative radius", MeshGlobeOptions{Style: "desk", Radius: -0.1, Tilt: 23.5}},
		{"nan radius", MeshGlobeOptions{Style: "desk", Radius: math.NaN(), Tilt: 23.5}},
		{"tilt negative", MeshGlobeOptions{Style: "desk", Tilt: -1}},
		{"tilt over 45", MeshGlobeOptions{Style: "desk", Tilt: 46}},
		{"nan tilt", MeshGlobeOptions{Style: "desk", Tilt: math.NaN()}},
		{"bad globe color", MeshGlobeOptions{Style: "desk", Tilt: 23.5, GlobeColor: "blue"}},
		{"bad metal color", MeshGlobeOptions{Style: "desk", Tilt: 23.5, MetalColor: "#12345"}},
		{"bad stand color", MeshGlobeOptions{Style: "desk", Tilt: 23.5, StandColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshGlobe(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshGlobeGLB("", DefaultMeshGlobeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
