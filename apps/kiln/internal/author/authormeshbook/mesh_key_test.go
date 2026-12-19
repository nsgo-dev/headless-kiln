package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mkeyVerifyBuilt(t *testing.T, style string, opts MeshKeyOptions) MeshKeyReport {
	t.Helper()
	built, rep, err := BuildMeshKey(opts)
	if err != nil {
		t.Fatalf("BuildMeshKey(%s) failed: %v", style, err)
	}
	if rep.Style != style {
		t.Fatalf("style = %q, want %q", rep.Style, style)
	}
	if rep.Vertices == 0 || rep.Triangles == 0 || rep.Submeshes == 0 {
		t.Fatalf("style %s produced empty geometry: %+v", style, rep)
	}

	// Verify centered origin (0, 0, 0) and exact length along X.
	for axis := range 3 {
		center := (rep.BoundsMin[axis] + rep.BoundsMax[axis]) * 0.5
		if math.Abs(center) > 1e-5 {
			t.Fatalf("style %s axis %d not centered: min=%g max=%g center=%g",
				style, axis, rep.BoundsMin[axis], rep.BoundsMax[axis], center)
		}
	}
	spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
	if math.Abs(spanX-opts.Length) > 1e-5 {
		t.Fatalf("style %s X span = %g, want %g", style, spanX, opts.Length)
	}

	// Verify every part's positions, normals, UVs, indices, and triangle winding.
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
		t.Fatalf("style %s drawable/parts mismatch", style)
	}
	for pi, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
			t.Fatalf("style %s part %d invalid counts: pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
		}
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("style %s part %d attribute length mismatch: pos=%d nrm=%d uv=%d",
				style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		for vi, p := range m.Positions {
			if !mkeyIsFinite(float64(p.X)) || !mkeyIsFinite(float64(p.Y)) || !mkeyIsFinite(float64(p.Z)) {
				t.Fatalf("style %s part %d vert %d non-finite position: %+v", style, pi, vi, p)
			}
			n := m.Normals[vi]
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if !mkeyIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("style %s part %d vert %d non-unit normal: %+v (len=%g)", style, pi, vi, n, nLen)
			}
			uv := m.UVs[vi]
			if !mkeyIsFinite(float64(uv.X)) || !mkeyIsFinite(float64(uv.Y)) {
				t.Fatalf("style %s part %d vert %d non-finite UV: %+v", style, pi, vi, uv)
			}
		}
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("style %s part %d tri %d index out of bounds", style, pi, ti/3)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
			vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
			cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
			area2 := math.Sqrt(cx*cx + cy*cy + cz*cz)
			if area2 < 1e-12 {
				continue
			}
			avgN := m.Normals[i0]
			dot := cx*float64(avgN.X) + cy*float64(avgN.Y) + cz*float64(avgN.Z)
			if dot < -1e-6 {
				t.Fatalf("style %s part %d tri %d inverted winding: dot=%g", style, pi, ti/3, dot)
			}
		}
	}
	return rep
}

func TestMeshKeyAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		wantGem      bool
		wantSubmesh  int
		wantEmissive bool
	}{
		{"skeleton", false, 1, false},
		{"ornate", true, 2, true},
		{"modern", false, 1, false},
		{"arcane", true, 2, true},
		{"keycard", false, 3, true},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshKeyOptions()
			opts.Style = tc.name
			rep := mkeyVerifyBuilt(t, tc.name, opts)
			if rep.Gem != tc.wantGem {
				t.Fatalf("style %s: gem = %t, want %t", tc.name, rep.Gem, tc.wantGem)
			}
			if rep.Submeshes != tc.wantSubmesh {
				t.Fatalf("style %s: submeshes = %d, want %d", tc.name, rep.Submeshes, tc.wantSubmesh)
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			wRep, err := WriteMeshKeyGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshKeyGLB(%s) failed: %v", tc.name, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wRep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read GLB: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(doc.Materials) != tc.wantSubmesh {
				t.Fatalf("style %s: GLB materials = %d, want %d", tc.name, len(doc.Materials), tc.wantSubmesh)
			}
			hasEmissive := false
			for _, mat := range doc.Materials {
				if mat.EmissiveFactor.X > 0 || mat.EmissiveFactor.Y > 0 || mat.EmissiveFactor.Z > 0 {
					hasEmissive = true
				}
			}
			if hasEmissive != tc.wantEmissive {
				t.Fatalf("style %s: hasEmissive = %t, want %t", tc.name, hasEmissive, tc.wantEmissive)
			}
		})
	}
}

func TestMeshKeyGemOption(t *testing.T) {
	// Enabling gem on skeleton adds the accent submesh and increases triangles.
	baseOpts := DefaultMeshKeyOptions()
	baseOpts.Style = "skeleton"
	baseRep := mkeyVerifyBuilt(t, "skeleton", baseOpts)

	gemOpts := baseOpts
	gemOpts.Gem = true
	gemOpts.GemSet = true
	gemRep := mkeyVerifyBuilt(t, "skeleton", gemOpts)
	if !gemRep.Gem || gemRep.Submeshes != 2 || gemRep.Triangles <= baseRep.Triangles {
		t.Fatalf("skeleton -gem expected 2 submeshes and more tris: base=%+v gem=%+v", baseRep, gemRep)
	}

	// Explicitly disabling gem on ornate removes the accent submesh.
	ornateNoGem := DefaultMeshKeyOptions()
	ornateNoGem.Style = "ornate"
	ornateNoGem.Gem = false
	ornateNoGem.GemSet = true
	ornateRep := mkeyVerifyBuilt(t, "ornate", ornateNoGem)
	if ornateRep.Gem || ornateRep.Submeshes != 1 {
		t.Fatalf("ornate -gem=false expected 1 submesh: %+v", ornateRep)
	}

	// Enabling gem on modern and keycard adds gem triangles.
	for _, st := range []string{"modern", "keycard"} {
		o0 := DefaultMeshKeyOptions()
		o0.Style = st
		r0 := mkeyVerifyBuilt(t, st, o0)
		o1 := o0
		o1.Gem = true
		o1.GemSet = true
		r1 := mkeyVerifyBuilt(t, st, o1)
		if r1.Triangles <= r0.Triangles {
			t.Fatalf("style %s -gem did not add geometry: %d <= %d", st, r1.Triangles, r0.Triangles)
		}
	}
}

func TestMeshKeyTeethAndSeedDeterminism(t *testing.T) {
	dir := t.TempDir()
	// Increasing teeth increases triangle count across styles.
	for _, st := range []string{"skeleton", "ornate", "modern", "arcane", "keycard"} {
		o2 := DefaultMeshKeyOptions()
		o2.Style = st
		o2.Teeth = 2
		r2 := mkeyVerifyBuilt(t, st, o2)

		o6 := o2
		o6.Teeth = 6
		r6 := mkeyVerifyBuilt(t, st, o6)
		if r6.Triangles <= r2.Triangles {
			t.Fatalf("style %s: 6 teeth (%d tris) should exceed 2 teeth (%d tris)", st, r6.Triangles, r2.Triangles)
		}
	}

	// Same seed produces byte-identical GLB; different seed produces different GLB.
	optsA := DefaultMeshKeyOptions()
	optsA.Style = "modern"
	optsA.Teeth = 5
	optsA.Seed = 42
	p1 := filepath.Join(dir, "a1.glb")
	p2 := filepath.Join(dir, "a2.glb")
	if _, err := WriteMeshKeyGLB(p1, optsA); err != nil {
		t.Fatalf("write a1: %v", err)
	}
	if _, err := WriteMeshKeyGLB(p2, optsA); err != nil {
		t.Fatalf("write a2: %v", err)
	}
	b1, _ := os.ReadFile(p1)
	b2, _ := os.ReadFile(p2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB for same seed")
	}

	optsB := optsA
	optsB.Seed = 999
	p3 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshKeyGLB(p3, optsB); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b3, _ := os.ReadFile(p3)
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different GLB bytes for different seed")
	}
}

func TestMeshKeyValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshKeyOptions)
	}{
		{"unknown style", func(o *MeshKeyOptions) { o.Style = "masterlock" }},
		{"zero length", func(o *MeshKeyOptions) { o.Length = 0 }},
		{"negative length", func(o *MeshKeyOptions) { o.Length = -0.1 }},
		{"nan length", func(o *MeshKeyOptions) { o.Length = math.NaN() }},
		{"inf length", func(o *MeshKeyOptions) { o.Length = math.Inf(1) }},
		{"too few teeth", func(o *MeshKeyOptions) { o.Teeth = 1 }},
		{"too many teeth", func(o *MeshKeyOptions) { o.Teeth = 7 }},
		{"bad metal color", func(o *MeshKeyOptions) { o.MetalColor = "gold" }},
		{"bad accent color", func(o *MeshKeyOptions) { o.AccentColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshKeyOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshKey(opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshKeyGLB("", DefaultMeshKeyOptions()); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}
