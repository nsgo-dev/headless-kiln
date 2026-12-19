package authorcore

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdspMakeSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// mdspMakeGridBuilt constructs an open (nx x nz) horizontal XZ grid at Y=0 in [0,1]x[0,1]
// with upward (+Y) normals and matching UVs.
func mdspMakeGridBuilt(nx, nz int, withUVs bool) *scenemodel.Built {
	vertsX := nx + 1
	vertsZ := nz + 1
	positions := make([]math3d.Vec3, 0, vertsX*vertsZ)
	normals := make([]math3d.Vec3, 0, vertsX*vertsZ)
	var uvs []math3d.Vec2
	if withUVs {
		uvs = make([]math3d.Vec2, 0, vertsX*vertsZ)
	}
	for iz := range vertsZ {
		fz := float32(iz) / float32(nz)
		for ix := range vertsX {
			fx := float32(ix) / float32(nx)
			positions = append(positions, math3d.Vec3{X: fx, Y: 0, Z: fz})
			normals = append(normals, math3d.Vec3{Y: 1})
			if withUVs {
				uvs = append(uvs, math3d.Vec2{X: fx, Y: fz})
			}
		}
	}
	indices := make([]uint32, 0, nx*nz*6)
	for iz := range nz {
		for ix := range nx {
			v00 := uint32(iz*vertsX + ix)
			v10 := v00 + 1
			v01 := v00 + uint32(vertsX)
			v11 := v01 + 1
			// CCW winding when viewed from +Y: normal points +Y
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("grid")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grid": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "grid",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "terrain",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.4, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

// mdspMakeHardEdgedCubeBuilt constructs a unit cube [0,1]^3 with 24 split vertices
// (4 per face, hard face normals, distinct per-face UVs).
func mdspMakeHardEdgedCubeBuilt() *scenemodel.Built {
	type face struct {
		n  math3d.Vec3
		v  [4]math3d.Vec3
		uv [4]math3d.Vec2
	}
	faces := []face{
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 0, Z: 0}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}, [4]math3d.Vec2{{X: 0.1, Y: 0.1}, {X: 0.9, Y: 0.1}, {X: 0.9, Y: 0.9}, {X: 0.1, Y: 0.9}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}, [4]math3d.Vec2{{X: 0.2, Y: 0.2}, {X: 0.8, Y: 0.2}, {X: 0.8, Y: 0.8}, {X: 0.2, Y: 0.8}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 0, Z: 1}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)

	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.v[i])
			normals = append(normals, f.n)
			uvs = append(uvs, f.uv[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.6,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshDisplaceWhiteHeightmapExactShift(t *testing.T) {
	white := mdspMakeSolidImage(4, 4, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	for _, dir := range []string{"y", "normal"} {
		t.Run("direction="+dir, func(t *testing.T) {
			built := mdspMakeGridBuilt(2, 2, true)
			opts := DefaultMeshDisplaceOptions()
			opts.Strength = 0.4
			opts.Midlevel = 0.5
			opts.Direction = dir

			rep, err := DisplaceMeshBuilt(built, white, opts)
			if err != nil {
				t.Fatalf("DisplaceMeshBuilt(%s): %v", dir, err)
			}
			if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 9 || rep.VerticesPinned != 0 {
				t.Fatalf("unexpected counts: %+v", rep)
			}
			if math.Abs(rep.MaxDisplacement-0.2) > 1e-5 || math.Abs(rep.MeanDisplacement-0.2) > 1e-5 {
				t.Fatalf("expected displacement 0.2, got max=%v mean=%v", rep.MaxDisplacement, rep.MeanDisplacement)
			}
			for i, p := range built.Drawables[0].Parts[0].Mesh.Positions {
				if math.Abs(float64(p.Y)-0.2) > 1e-5 {
					t.Fatalf("vert %d: expected Y=0.2, got %v", i, p.Y)
				}
			}
		})
	}
}

func TestMeshDisplaceMidlevelZeroShift(t *testing.T) {
	white := mdspMakeSolidImage(4, 4, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	built := mdspMakeGridBuilt(2, 2, true)

	opts := DefaultMeshDisplaceOptions()
	opts.Strength = 0.5
	opts.Midlevel = 1.0
	opts.Direction = "normal"

	rep, err := DisplaceMeshBuilt(built, white, opts)
	if err != nil {
		t.Fatalf("DisplaceMeshBuilt: %v", err)
	}
	if rep.MaxDisplacement != 0 || rep.MeanDisplacement != 0 {
		t.Fatalf("expected zero displacement for white map with midlevel=1.0, got max=%v mean=%v", rep.MaxDisplacement, rep.MeanDisplacement)
	}
	for i, p := range built.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y)) > 1e-6 {
			t.Fatalf("vert %d moved to Y=%v", i, p.Y)
		}
	}
}

func TestMeshDisplaceUVSplitSeamWelding(t *testing.T) {
	// Horizontal gradient image so different UVs at the same geometric corner sample different heights.
	grad := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(x * 255 / 15)
			grad.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	built := mdspMakeHardEdgedCubeBuilt()
	orig := append([]math3d.Vec3(nil), built.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshDisplaceOptions()
	opts.Strength = 0.25
	opts.Midlevel = 0.0
	opts.Direction = "normal"

	rep, err := DisplaceMeshBuilt(built, grad, opts)
	if err != nil {
		t.Fatalf("DisplaceMeshBuilt: %v", err)
	}
	if rep.MaxDisplacement <= 0.01 {
		t.Fatalf("expected non-zero displacement, got %v", rep.MaxDisplacement)
	}

	moved := built.Drawables[0].Parts[0].Mesh.Positions
	groups := make(map[mdspPosKey][]int)
	for i, p := range orig {
		k := mdspQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		groups[k] = append(groups[k], i)
	}
	if len(groups) != 8 {
		t.Fatalf("expected 8 unique corners, got %d", len(groups))
	}
	for k, idxs := range groups {
		ref := moved[idxs[0]]
		for _, idx := range idxs[1:] {
			p := moved[idx]
			dx, dy, dz := float64(p.X-ref.X), float64(p.Y-ref.Y), float64(p.Z-ref.Z)
			if dist := math.Sqrt(dx*dx + dy*dy + dz*dz); dist > 1e-6 {
				t.Fatalf("seam cracked at corner %+v: vert %d=%+v vs vert %d=%+v (dist=%g)", k, idxs[0], ref, idx, p, dist)
			}
		}
	}
}

func TestMeshDisplacePinBorders(t *testing.T) {
	white := mdspMakeSolidImage(4, 4, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	// 4x4 grid has 25 vertices: 16 on the open perimeter, 9 interior.
	built := mdspMakeGridBuilt(4, 4, true)

	opts := DefaultMeshDisplaceOptions()
	opts.Strength = 0.4
	opts.Midlevel = 0.0
	opts.Direction = "y"
	opts.PinBorders = true

	rep, err := DisplaceMeshBuilt(built, white, opts)
	if err != nil {
		t.Fatalf("DisplaceMeshBuilt: %v", err)
	}
	if rep.VerticesPinned != 16 {
		t.Fatalf("expected 16 pinned perimeter vertices, got %d", rep.VerticesPinned)
	}
	if math.Abs(rep.MaxDisplacement-0.4) > 1e-5 {
		t.Fatalf("expected interior max displacement 0.4, got %v", rep.MaxDisplacement)
	}

	for i, p := range built.Drawables[0].Parts[0].Mesh.Positions {
		isBorder := p.X <= 1e-5 || p.X >= 1-1e-5 || p.Z <= 1e-5 || p.Z >= 1-1e-5
		if isBorder {
			if math.Abs(float64(p.Y)) > 1e-6 {
				t.Fatalf("border vert %d (%+v) was not pinned", i, p)
			}
		} else {
			if math.Abs(float64(p.Y)-0.4) > 1e-5 {
				t.Fatalf("interior vert %d expected Y=0.4, got %v", i, p.Y)
			}
		}
	}
}

func TestMeshDisplaceChannels(t *testing.T) {
	// Distinct values per channel: R=255 (1.0), G=128 (~0.502), B=0 (0.0), A=64 (~0.251).
	img := mdspMakeSolidImage(2, 2, color.NRGBA{R: 255, G: 128, B: 0, A: 64})
	cases := []struct {
		ch   string
		want float64
	}{
		{"r", 1.0},
		{"g", 128.0 / 255.0},
		{"b", 0.0},
		{"a", 64.0 / 255.0},
	}

	for _, tc := range cases {
		t.Run("channel="+tc.ch, func(t *testing.T) {
			built := mdspMakeGridBuilt(1, 1, true)
			opts := DefaultMeshDisplaceOptions()
			opts.Strength = 1.0
			opts.Midlevel = 0.0
			opts.Direction = "y"
			opts.Channel = tc.ch

			if _, err := DisplaceMeshBuilt(built, img, opts); err != nil {
				t.Fatalf("DisplaceMeshBuilt(%s): %v", tc.ch, err)
			}
			got := float64(built.Drawables[0].Parts[0].Mesh.Positions[0].Y)
			if math.Abs(got-tc.want) > 1e-4 {
				t.Fatalf("channel %s: expected Y=%.5f, got %.5f", tc.ch, tc.want, got)
			}
		})
	}
}

func TestMeshDisplaceFallbackPlanarUVs(t *testing.T) {
	// Left half black, right half white.
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			if x < 2 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}

	built := mdspMakeGridBuilt(2, 2, false) // no TEXCOORD_0
	opts := DefaultMeshDisplaceOptions()
	opts.Strength = 0.5
	opts.Midlevel = 0.0
	opts.Direction = "y"
	opts.Wrap = false

	rep, err := DisplaceMeshBuilt(built, img, opts)
	if err != nil {
		t.Fatalf("DisplaceMeshBuilt: %v", err)
	}
	if math.Abs(rep.MaxDisplacement-0.5) > 1e-5 {
		t.Fatalf("expected max displacement 0.5 via planar XZ fallback, got %v", rep.MaxDisplacement)
	}
}

func TestMeshDisplaceDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	mapPath := filepath.Join(dir, "height.png")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mdspMakeGridBuilt(3, 3, true), nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			v := uint8((x*31 + y*17) % 256)
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	f, err := os.Create(mapPath)
	if err != nil {
		t.Fatalf("create map png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode map png: %v", err)
	}
	_ = f.Close()

	opts := DefaultMeshDisplaceOptions()
	opts.MapPath = mapPath
	opts.Strength = 0.3
	opts.Midlevel = 0.5
	opts.Direction = "normal"
	opts.PinBorders = true

	rep1, err := DisplaceMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("DisplaceMeshGLB #1: %v", err)
	}
	rep2, err := DisplaceMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("DisplaceMeshGLB #2: %v", err)
	}
	if rep1.MaxDisplacement != rep2.MaxDisplacement || rep1.MeanDisplacement != rep2.MeanDisplacement || rep1.VerticesPinned != rep2.VerticesPinned {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("expected byte-identical GLB outputs, len1=%d len2=%d", len(b1), len(b2))
	}
}

func TestMeshDisplaceInvalidOptions(t *testing.T) {
	white := mdspMakeSolidImage(2, 2, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	built := mdspMakeGridBuilt(1, 1, true)

	if _, err := DisplaceMeshBuilt(nil, white, DefaultMeshDisplaceOptions()); err == nil {
		t.Fatal("expected error for nil built")
	}
	if _, err := DisplaceMeshBuilt(built, nil, DefaultMeshDisplaceOptions()); err == nil {
		t.Fatal("expected error for nil heightmap")
	}

	badCases := []struct {
		name   string
		mutate func(*MeshDisplaceOptions)
	}{
		{"nan-strength", func(o *MeshDisplaceOptions) { o.Strength = math.NaN() }},
		{"inf-strength", func(o *MeshDisplaceOptions) { o.Strength = math.Inf(1) }},
		{"midlevel-neg", func(o *MeshDisplaceOptions) { o.Midlevel = -0.1 }},
		{"midlevel-gt1", func(o *MeshDisplaceOptions) { o.Midlevel = 1.2 }},
		{"bad-direction", func(o *MeshDisplaceOptions) { o.Direction = "radial" }},
		{"bad-channel", func(o *MeshDisplaceOptions) { o.Channel = "xyz" }},
		{"zero-uv-scale", func(o *MeshDisplaceOptions) { o.UVScale = 0 }},
		{"neg-uv-scale", func(o *MeshDisplaceOptions) { o.UVScale = -2 }},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDisplaceOptions()
			tc.mutate(&opts)
			if _, err := DisplaceMeshBuilt(built, white, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
