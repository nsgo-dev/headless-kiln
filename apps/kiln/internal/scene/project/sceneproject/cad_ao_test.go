package sceneproject

import (
	"context"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeBoxBuilt(parts []struct {
	name string
	pos  math3d.Vec3
	sz   math3d.Vec3
	mat  scenemodel.Material
	mid  uint32
}) *scenemodel.Built {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node, len(parts)),
	}
	for i, spec := range parts {
		mesh, err := scenemodel.PrimitiveMesh("box")
		if err != nil {
			panic(err)
		}
		mesh.UVs = nil
		mesh.UV2s = nil
		for vi := range mesh.Positions {
			p := mesh.Positions[vi]
			mesh.Positions[vi] = math3d.Vec3{
				X: p.X*spec.sz.X + spec.pos.X,
				Y: p.Y*spec.sz.Y + spec.pos.Y,
				Z: p.Z*spec.sz.Z + spec.pos.Z,
			}
		}
		n := scene3d.NewNode(spec.name)
		_ = root.AddChild(n)
		b.Objects[spec.name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   n,
			Object: spec.name,
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     uint32(i + 1),
				Material:   spec.mat,
				MaterialID: spec.mid,
			}},
		})
	}
	b.Meshes = len(parts)
	b.Materials = len(parts)
	return b
}

func uniformNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for o := 0; o < len(img.Pix); o += 4 {
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func TestBakeCADAOCompositeAndSplitMaterials(t *testing.T) {
	// Two parts sharing MaterialID 1 with a procedural ORM texture (R=200 micro-AO, G=120 rough, B=240 metal),
	// positioned so the lower shelf sits directly beneath an overhanging roof to cast crevice AO.
	procORMImg := uniformNRGBA(64, 64, color.NRGBA{R: 200, G: 120, B: 240, A: 255})
	procORM := &scenemodel.Texture{Name: "metal_orm", Image: procORMImg, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	procMat := scenemodel.Material{
		Name:                     "metal",
		BaseColor:                math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:                1,
		Metallic:                 1,
		MetallicRoughnessTexture: procORM,
		OcclusionTexture:         procORM,
		OcclusionStrength:        1,
	}
	plainMat := scenemodel.Material{
		Name:      "trim",
		BaseColor: math3d.Vec4{X: 0.6, Y: 0.5, Z: 0.4, W: 1},
		Roughness: 0.37,
		Metallic:  0.85,
	}

	b := makeBoxBuilt([]struct {
		name string
		pos  math3d.Vec3
		sz   math3d.Vec3
		mat  scenemodel.Material
		mid  uint32
	}{
		{name: "shelf", pos: math3d.Vec3{X: 0, Y: 0, Z: 0}, sz: math3d.Vec3{X: 0.6, Y: 0.1, Z: 0.6}, mat: procMat, mid: 1},
		{name: "roof", pos: math3d.Vec3{X: 0, Y: 0.12, Z: 0}, sz: math3d.Vec3{X: 1.0, Y: 0.1, Z: 1.0}, mat: procMat, mid: 1},
		{name: "spacer", pos: math3d.Vec3{X: 0, Y: 0.06, Z: 0}, sz: math3d.Vec3{X: 0.15, Y: 0.02, Z: 0.15}, mat: plainMat, mid: 2},
	})
	if _, err := scenemeshops.UnwrapCADUVs(b); err != nil {
		t.Fatalf("UnwrapCADUVs: %v", err)
	}

	res, err := BakeCADAO(context.Background(), b, CADBakeAOOptions{
		Size:        128, // larger than 64x64 procORM to exercise cross-size compositing
		Samples:     16,
		Distance:    0.3,
		Strength:    0.85,
		SetStrength: true,
	})
	if err != nil {
		t.Fatalf("BakeCADAO: %v", err)
	}
	if res.Parts != 3 || res.Size != 128 || res.Samples != 16 {
		t.Fatalf("unexpected bake summary: %+v", res)
	}
	if res.MinAO >= 0.6 || res.MeanAO <= res.MinAO {
		t.Fatalf("expected measurable crevice darkening, got minAO=%v meanAO=%v", res.MinAO, res.MeanAO)
	}

	// Verify shelf and roof received distinct MaterialIDs and distinct composited ORM textures.
	shelfPart := &b.Drawables[0].Parts[0]
	roofPart := &b.Drawables[1].Parts[0]
	spacerPart := &b.Drawables[2].Parts[0]

	if shelfPart.MaterialID == roofPart.MaterialID {
		t.Fatalf("shared CAD material was not split into distinct MaterialIDs: both %d", shelfPart.MaterialID)
	}
	if b.Materials != 3 {
		t.Fatalf("b.Materials = %d, want 3", b.Materials)
	}
	if shelfPart.Material.MetallicRoughnessTexture == nil || shelfPart.Material.OcclusionTexture != shelfPart.Material.MetallicRoughnessTexture {
		t.Fatalf("textured part should share its composited ORM texture across MR and Occlusion slots")
	}
	if shelfPart.Material.OcclusionTexture == procORM || shelfPart.Material.OcclusionTexture == roofPart.Material.OcclusionTexture {
		t.Fatalf("expected unique per-part composited ORM texture")
	}
	if shelfPart.Material.OcclusionStrength != 0.85 {
		t.Fatalf("OcclusionStrength = %v, want 0.85", shelfPart.Material.OcclusionStrength)
	}
	// Check ORM compositing preserved G=120 and B=240 while multiplying R by procAO (200/255) and geomAO.
	shelfORM := shelfPart.Material.OcclusionTexture.Image.(*image.NRGBA)
	if shelfORM.Bounds().Dx() != 128 || shelfORM.Bounds().Dy() != 128 {
		t.Fatalf("composited ORM size = %v, want 128x128", shelfORM.Bounds())
	}
	var minR, maxR uint8 = 255, 0
	for o := 0; o < len(shelfORM.Pix); o += 4 {
		r, g, bl := shelfORM.Pix[o], shelfORM.Pix[o+1], shelfORM.Pix[o+2]
		if g != 120 || bl != 240 {
			t.Fatalf("composited ORM corrupted G/B channels: got (%d, %d), want (120, 240)", g, bl)
		}
		if r > 201 {
			t.Fatalf("composited ORM R=%d exceeds procedural micro-AO 200", r)
		}
		minR = min(minR, r)
		maxR = max(maxR, r)
	}
	if minR >= 110 || maxR < 190 {
		t.Fatalf("expected shelf ORM R to span crevice to exposed (procAO=200), got %d..%d", minR, maxR)
	}

	// Verify untextured spacer keeps scalar roughness/metallic intact and gets standalone OcclusionTexture.
	if spacerPart.Material.MetallicRoughnessTexture != nil {
		t.Fatalf("untextured part should not invent MetallicRoughnessTexture")
	}
	if spacerPart.Material.OcclusionTexture == nil || spacerPart.Material.OcclusionTexture.Image == nil {
		t.Fatalf("untextured part missing OcclusionTexture")
	}
	if spacerPart.Material.Roughness != 0.37 || spacerPart.Material.Metallic != 0.85 {
		t.Fatalf("untextured scalar PBR factors changed: rough=%v metal=%v", spacerPart.Material.Roughness, spacerPart.Material.Metallic)
	}
}

func TestBakeCADAOValidation(t *testing.T) {
	if _, err := BakeCADAO(context.Background(), nil, CADBakeAOOptions{}); err == nil {
		t.Fatal("expected error for nil scene")
	}
	b := makeBoxBuilt([]struct {
		name string
		pos  math3d.Vec3
		sz   math3d.Vec3
		mat  scenemodel.Material
		mid  uint32
	}{
		{name: "box", pos: math3d.Vec3{}, sz: math3d.Vec3{X: 1, Y: 1, Z: 1}, mat: scenemodel.Material{Roughness: 0.5}, mid: 1},
	})
	for _, tc := range []CADBakeAOOptions{
		{Size: 100},
		{Samples: 300},
		{Distance: -1},
		{Strength: 1.5, SetStrength: true},
	} {
		if _, err := BakeCADAO(context.Background(), b, tc); err == nil {
			t.Errorf("expected error for invalid options %+v", tc)
		}
	}
}
