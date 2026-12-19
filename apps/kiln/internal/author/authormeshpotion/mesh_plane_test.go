package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPlaneAllStylesAndGLBRoundTrip(t *testing.T) {
	for _, style := range MeshPlaneStyles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshPlaneOptions()
			opts.Style = style

			built, rep, err := BuildMeshPlane(opts)
			if err != nil {
				t.Fatalf("BuildMeshPlane(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
			}
			wantSpan := MeshPlaneDefaultWingspan(style)
			if math.Abs(rep.Wingspan-wantSpan) > 1e-6 {
				t.Fatalf("%s: rep.Wingspan = %v, want %v", style, rep.Wingspan, wantSpan)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("%s: empty mesh verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}

			// Verify centered origin (0, 0, 0)
			for axis := 0; axis < 3; axis++ {
				center := 0.5 * (rep.BoundsMin[axis] + rep.BoundsMax[axis])
				if math.Abs(center) > 1e-3 {
					t.Fatalf("%s: axis %d center = %v, want 0 (min=%v max=%v)", style, axis, center, rep.BoundsMin[axis], rep.BoundsMax[axis])
				}
			}

			// Verify actual X wingspan matches requested wingspan closely
			actualSpan := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(actualSpan-wantSpan) > wantSpan*0.03 {
				t.Fatalf("%s: actual X span = %.3f, want ~%.3f", style, actualSpan, wantSpan)
			}

			// Verify outward unit normals, finite positions & UVs, valid indices
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d: invalid counts", style, pi)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d: attribute mismatch", style, pi)
				}
				for vi, pos := range m.Positions {
					if !mplnIsFinite(float64(pos.X)) || !mplnIsFinite(float64(pos.Y)) || !mplnIsFinite(float64(pos.Z)) {
						t.Fatalf("%s part %d vert %d: non-finite pos", style, pi, vi)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !mplnIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d: non-unit normal len=%v", style, pi, vi, nLen)
					}
					uv := m.UVs[vi]
					if !mplnIsFinite(float64(uv.X)) || !mplnIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d vert %d: non-finite UV", style, pi, vi)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %d index[%d]=%d >= %d", style, pi, ii, idx, nVerts)
					}
				}
			}

			// Verify GLB export and gltf.Load round-trip
			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			parsed, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(rep.Materials) {
				t.Fatalf("%s: decoded glb meshes=%d mats=%d, want mats=%d",
					style, len(parsed.Meshes), len(parsed.Materials), len(rep.Materials))
			}
		})
	}
}

func TestMeshPlaneWingspanAndLitOptions(t *testing.T) {
	// Custom wingspan scales geometry proportionally
	optsSmall := DefaultMeshPlaneOptions()
	optsSmall.Style = "jet"
	optsSmall.Wingspan = 8.0
	optsSmall.Lit = true

	builtLit, repSmall, err := BuildMeshPlane(optsSmall)
	if err != nil {
		t.Fatalf("BuildMeshPlane(jet lit): %v", err)
	}
	actualSmall := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	if math.Abs(actualSmall-8.0) > 0.3 {
		t.Fatalf("jet custom wingspan = %.3f, want ~8.0", actualSmall)
	}

	// Verify jet has glowing afterburner and nav lights when lit=true
	hasAfterburnerLit := false
	hasNavLit := false
	for _, part := range builtLit.Drawables[0].Parts {
		if part.Material.Name == "plane_afterburner" && part.Material.Emissive.X > 1.0 {
			hasAfterburnerLit = true
		}
		if part.Material.Name == "plane_nav_port" && part.Material.Emissive.X > 1.0 {
			hasNavLit = true
		}
	}
	if !hasAfterburnerLit || !hasNavLit {
		t.Fatalf("jet lit=true expected emissive afterburner (%v) and nav lights (%v)", hasAfterburnerLit, hasNavLit)
	}

	// Verify lit=false zeroes emissive channels
	optsUnlit := optsSmall
	optsUnlit.Lit = false
	builtUnlit, repUnlit, err := BuildMeshPlane(optsUnlit)
	if err != nil {
		t.Fatalf("BuildMeshPlane(jet unlit): %v", err)
	}
	if repUnlit.Lit {
		t.Fatalf("expected repUnlit.Lit = false")
	}
	for _, part := range builtUnlit.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X != 0 || e.Y != 0 || e.Z != 0 {
			t.Fatalf("unlit material %q has non-zero emissive %+v", part.Material.Name, e)
		}
	}
}

func TestMeshPlaneDeterminism(t *testing.T) {
	opts := MeshPlaneOptions{
		Style:      "airliner",
		Wingspan:   22.0,
		Lit:        true,
		HullColor:  "#FFFFFF",
		TrimColor:  "#003388",
		GlassColor: "#112233",
	}
	b1, _, err := BuildMeshPlane(opts)
	if err != nil {
		t.Fatalf("BuildMeshPlane 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, _, err := BuildMeshPlane(opts)
	if err != nil {
		t.Fatalf("BuildMeshPlane 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildMeshPlane is not byte-for-byte deterministic")
	}
}

func TestMeshPlaneValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshPlaneOptions
	}{
		{"unknown style", MeshPlaneOptions{Style: "helicopter"}},
		{"negative wingspan", MeshPlaneOptions{Style: "fighter", Wingspan: -2}},
		{"nan wingspan", MeshPlaneOptions{Style: "fighter", Wingspan: math.NaN()}},
		{"inf wingspan", MeshPlaneOptions{Style: "fighter", Wingspan: math.Inf(1)}},
		{"bad hull color", MeshPlaneOptions{Style: "biplane", HullColor: "red"}},
		{"bad trim color", MeshPlaneOptions{Style: "biplane", TrimColor: "#123"}},
		{"bad glass color", MeshPlaneOptions{Style: "biplane", GlassColor: "#ZZZZZZ"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshPlane(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshPlaneGLB("", DefaultMeshPlaneOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func TestWriteMeshPlaneGLB(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "seaplane.glb")
	opts := DefaultMeshPlaneOptions()
	opts.Style = "seaplane"
	rep, err := WriteMeshPlaneGLB(outPath, opts)
	if err != nil {
		t.Fatalf("WriteMeshPlaneGLB: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("rep.Output = %q, want %q", rep.Output, outPath)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
}
