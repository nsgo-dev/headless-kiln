package sceneprojectbake

import (
	"image"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstitch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// gridMesh is a cols x rows grid of quads over [0, w] x [0, h] on the z = 0 plane, with UVs running 0..w along X and 1..0 along Y.
func gridMesh(cols, rows int, w, h float32) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			x, y := w*float32(c)/float32(cols), h*float32(r)/float32(rows)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: x, Y: 1 - y/h})
		}
	}
	for r := range rows {
		for c := range cols {
			i := uint32(r*(cols+1) + c)
			j := i + uint32(cols+1)
			m.Indices = append(m.Indices, i, i+1, j+1, i, j+1, j)
		}
	}
	return m
}

// withLODs gives part p a finest level of its own mesh and a coarser level of coarse.
func withLODs(p *scenemodel.Part, coarse render3d.Mesh) {
	p.LODs = []scenemodel.PartLOD{
		{Mesh: p.Mesh, MeshID: p.MeshID, MinScreenRatio: 0.5, Triangles: uint32(scenecore2.TriangleCount(p.Mesh)), Vertices: uint32(len(p.Mesh.Positions))},
		{Mesh: coarse, MeshID: 9, Triangles: uint32(scenecore2.TriangleCount(coarse)), Vertices: uint32(len(coarse.Positions))},
	}
}

// meshTexelAt returns the texel of img that mesh m samples at point (x, y) of its z = 0 plane.
func meshTexelAt(t *testing.T, m render3d.Mesh, img *image.NRGBA, x, y float64) color.NRGBA {
	t.Helper()
	for _, tri := range sceneuvstitch.MeshTriangles(&m) {
		var px, py [3]float64
		for k, vi := range tri {
			px[k], py[k] = float64(m.Positions[vi].X), float64(m.Positions[vi].Y)
		}
		den := (py[1]-py[2])*(px[0]-px[2]) + (px[2]-px[1])*(py[0]-py[2])
		if den == 0 {
			continue
		}
		l0 := ((py[1]-py[2])*(x-px[2]) + (px[2]-px[1])*(y-py[2])) / den
		l1 := ((py[2]-py[0])*(x-px[2]) + (px[0]-px[2])*(y-py[2])) / den
		l2 := 1 - l0 - l1
		if l0 < -1e-9 || l1 < -1e-9 || l2 < -1e-9 {
			continue
		}
		uv := scenelod.LerpTriUV([3]math3d.Vec2{m.UVs[tri[0]], m.UVs[tri[1]], m.UVs[tri[2]]}, l1, l2)
		s := img.Bounds().Dx()
		return img.NRGBAAt(min(max(int(float64(uv.X)*float64(s)), 0), s-1), min(max(int(float64(uv.Y)*float64(s)), 0), s-1))
	}
	t.Fatalf("mesh does not cover (%v, %v)", x, y)
	return color.NRGBA{}
}

func TestMaterialAtlasRemapCarriesLODs(t *testing.T) {
	root := scene3d.NewNode("root")
	boardN, trimN := scene3d.NewNode("Board"), scene3d.NewNode("Trim")
	_ = root.AddChild(boardN)
	_ = root.AddChild(trimN)
	board := scenemodel.Part{Mesh: gridMesh(2, 2, 1, 1), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "Checker", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: checkerTexture()}}
	withLODs(&board, gridMesh(1, 1, 1, 1))
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: boardN, Object: "Board", Parts: []scenemodel.Part{board}},
			{Node: trimN, Object: "Trim", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(2), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "Gold", BaseColor: math3d.Vec4{X: 1, Y: 0.7, Z: 0.1, W: 1}}}}},
		},
		Meshes: 2, Materials: 2,
	}
	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2})
	if err != nil {
		t.Fatal(err)
	}
	p := b.Drawables[0].Parts[0]
	if len(p.LODs) != 2 {
		t.Fatalf("board has %d levels, want 2", len(p.LODs))
	}
	if !reflect.DeepEqual(p.LODs[0].Mesh.UVs, p.Mesh.UVs) {
		t.Errorf("finest level UVs %v differ from the part's %v", p.LODs[0].Mesh.UVs, p.Mesh.UVs)
	}
	var tile scenelod.AtlasTileRect
	for _, tr := range res.Report.Tiles {
		if tr.Material == "Checker" {
			tile = tr
		}
	}
	for i, uv := range p.LODs[1].Mesh.UVs {
		if float64(uv.X) < tile.UVMin[0]-1e-6 || float64(uv.X) > tile.UVMax[0]+1e-6 || float64(uv.Y) < tile.UVMin[1]-1e-6 || float64(uv.Y) > tile.UVMax[1]+1e-6 {
			t.Errorf("coarse UV %d = %v lies outside the checker tile %v..%v", i, uv, tile.UVMin, tile.UVMax)
		}
	}
	for _, pt := range [][2]float64{{0.3, 0.7}, {0.8, 0.2}, {0.55, 0.45}, {0.1, 0.1}} {
		fine := meshTexelAt(t, p.Mesh, res.BaseColor, pt[0], pt[1])
		coarse := meshTexelAt(t, p.LODs[1].Mesh, res.BaseColor, pt[0], pt[1])
		if fine != coarse {
			t.Errorf("at %v the finest level samples %v but the coarser one %v", pt, fine, coarse)
		}
	}
}

// TestMaterialAtlasRemapSkipsEmptyLevel checks that a coarser level that draws nothing but still has a material of its own, which gets no tile, does not stop the remap.
func TestMaterialAtlasRemapSkipsEmptyLevel(t *testing.T) {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("Board")
	_ = root.AddChild(node)
	board := scenemodel.Part{Mesh: gridMesh(2, 2, 1, 1), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "Red", BaseColor: math3d.Vec4{X: 1, W: 1}}}
	withLODs(&board, render3d.Mesh{})
	board.LODs[1].Material, board.LODs[1].MaterialID = &scenemodel.Material{Name: "Blue", BaseColor: math3d.Vec4{Z: 1, W: 1}}, 2
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: node, Object: "Board", Parts: []scenemodel.Part{board}}}, Meshes: 1, Materials: 1}
	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2})
	if err != nil {
		t.Fatal(err)
	}
	if lv := b.Drawables[0].Parts[0].LODs[1]; len(res.Report.Tiles) != 1 || len(lv.Mesh.Positions) != 0 || lv.Material != nil {
		t.Fatalf("%d tiles, empty level %+v; want the red tile alone and a level without a material", len(res.Report.Tiles), lv)
	}
}

// lodPlankScene is tiledPlankScene with the plank cut into eight columns and given a two-triangle coarser level.
func lodPlankScene() *scenemodel.Built {
	b := tiledPlankScene()
	p := &b.Drawables[0].Parts[0]
	p.Mesh = gridMesh(8, 1, 4, 1)
	withLODs(p, gridMesh(1, 1, 4, 1))
	return b
}

// pointInUVTriangle reports whether uv lies in the triangle (a, b, c) within eps.
func pointInUVTriangle(uv, a, b, c math3d.Vec2, eps float64) bool {
	cross := func(o, p, q math3d.Vec2) float64 {
		return float64(p.X-o.X)*float64(q.Y-o.Y) - float64(p.Y-o.Y)*float64(q.X-o.X)
	}
	area := cross(a, b, c)
	if area == 0 {
		return false
	}
	d0, d1, d2 := cross(uv, a, b)/area, cross(uv, b, c)/area, cross(uv, c, a)/area
	return d0 >= -eps && d1 >= -eps && d2 >= -eps
}

func TestMaterialAtlasRebakeCarriesLODs(t *testing.T) {
	b := lodPlankScene()
	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 256, Margin: 4, JoinParts: true, Mode: scenelod.MaterialAtlasRebake})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, "detail level") {
			t.Errorf("unexpected diagnostic %q", d.Message)
		}
	}
	var p *scenemodel.Part
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			if len(d.Parts[pi].LODs) > 0 {
				p = &d.Parts[pi]
			}
		}
	}
	if p == nil || len(p.LODs) != 2 {
		t.Fatal("the plank lost its coarser level")
	}
	if l0 := p.LODs[0]; !reflect.DeepEqual(l0.Mesh.UVs, p.Mesh.UVs) || l0.MeshID != p.MeshID || int(l0.Vertices) != len(p.Mesh.Positions) || l0.MinScreenRatio != 0.5 {
		t.Errorf("finest level does not follow the rebaked part: MeshID %d vs %d, %d vertices vs %d, ratio %v", l0.MeshID, p.MeshID, l0.Vertices, len(p.Mesh.Positions), l0.MinScreenRatio)
	}
	coarse := p.LODs[1].Mesh
	if len(coarse.UVs) != len(coarse.Positions) {
		t.Fatalf("coarse level has %d UVs for %d vertices", len(coarse.UVs), len(coarse.Positions))
	}
	fineTris := sceneuvstitch.MeshTriangles(&p.Mesh)
	for vi, uv := range coarse.UVs {
		inside := false
		for _, tri := range fineTris {
			if pointInUVTriangle(uv, p.Mesh.UVs[tri[0]], p.Mesh.UVs[tri[1]], p.Mesh.UVs[tri[2]], 1e-4) {
				inside = true
				break
			}
		}
		if !inside {
			t.Errorf("coarse UV %d = %v lies outside the plank's atlas islands", vi, uv)
		}
		matched := false
		for fi, pos := range p.Mesh.Positions {
			if pos.Sub(coarse.Positions[vi]).Len() < 1e-6 && scenecore2.UvDistSq(p.Mesh.UVs[fi], uv) < 1e-10 {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("coarse vertex %d at %v has UV %v, which no fine vertex there has", vi, coarse.Positions[vi], uv)
		}
	}
	for _, pt := range [][2]float64{{0.25, 0.75}, {1.75, 0.25}, {3.25, 0.6}} {
		fine := meshTexelAt(t, p.Mesh, res.BaseColor, pt[0], pt[1])
		got := meshTexelAt(t, coarse, res.BaseColor, pt[0], pt[1])
		if atlasAbsDiffU8(fine.R, got.R) > 3 || atlasAbsDiffU8(fine.G, got.G) > 3 || atlasAbsDiffU8(fine.B, got.B) > 3 {
			t.Errorf("at %v the finest level samples %v but the coarser one %v", pt, fine, got)
		}
	}
}

// TestMaterialAtlasRebakeKeepsCard checks that a rigid level of a skinned part, a far card with an image of its own, keeps its material and UVs through a rebake, which bakes the part's surface alone.
func TestMaterialAtlasRebakeKeepsCard(t *testing.T) {
	b := lodPlankScene()
	d := b.Drawables[0]
	p := &d.Parts[0]
	d.Skin = &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{d.Node}, InverseBind: []math3d.Mat4{math3d.Mat4Identity()}}
	p.Skin = &scenemodel.PartSkin{Joints: make([][4]uint16, len(p.Mesh.Positions)), Weights: slices.Repeat([]math3d.Vec4{{X: 1}}, len(p.Mesh.Positions))}
	p.LODs[0].Skin = p.Skin
	card := scenemodel.Material{Name: "Card", BaseColor: math3d.Vec4{X: 1, W: 1}}
	p.LODs[1].Material, p.LODs[1].MaterialID = &card, p.MaterialID+1
	want := slices.Clone(p.LODs[1].Mesh.UVs)
	if _, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 64, Margin: 2, Mode: scenelod.MaterialAtlasRebake}); err != nil {
		t.Fatal(err)
	}
	p = &b.Drawables[0].Parts[0]
	if len(p.LODs) != 2 {
		t.Fatalf("the plank has %d levels, want 2", len(p.LODs))
	}
	if lv := p.LODs[1]; lv.Material == nil || lv.Material.Name != "Card" || lv.MaterialID == p.MaterialID || !slices.Equal(lv.Mesh.UVs, want) {
		t.Errorf("card draws %v with UVs %v, want its own Card and %v", lv.Material, lv.Mesh.UVs, want)
	}
}

func TestMaterialAtlasRebakeLODsDeterministic(t *testing.T) {
	run := func() (*image.NRGBA, []math3d.Vec2) {
		b := lodPlankScene()
		res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, Mode: scenelod.MaterialAtlasRebake})
		if err != nil {
			t.Fatal(err)
		}
		return res.BaseColor, b.Drawables[0].Parts[0].LODs[1].Mesh.UVs
	}
	img1, uv1 := run()
	img2, uv2 := run()
	if !reflect.DeepEqual(img1.Pix, img2.Pix) || !reflect.DeepEqual(uv1, uv2) {
		t.Fatal("two rebakes of the same model differ")
	}
}

// TestMaterialAtlasRebakeMorphLODs checks that a part with morph targets keeps them, fitted to its rebaked mesh, and drops its coarser levels with a warning rather than keep a finest level whose morph targets no longer fit it.
func TestMaterialAtlasRebakeMorphLODs(t *testing.T) {
	b := lodPlankScene()
	d := b.Drawables[0]
	n := len(d.Parts[0].Mesh.Positions)
	deltas := make([]math3d.Vec3, n)
	for i := range deltas {
		deltas[i] = math3d.Vec3{Z: 0.1}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: deltas}}); err != nil {
		t.Fatal(err)
	}
	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, Mode: scenelod.MaterialAtlasRebake})
	if err != nil {
		t.Fatal(err)
	}
	warned := false
	for _, dg := range res.Diagnostics {
		warned = warned || strings.Contains(dg.Message, "Plank") && strings.Contains(dg.Message, "morph targets")
	}
	if !warned {
		t.Errorf("no warning names the plank's dropped levels: %+v", res.Diagnostics)
	}
	p := d.Parts[0]
	if len(p.LODs) != 0 {
		t.Errorf("the morphed plank kept %d levels", len(p.LODs))
	}
	mt := d.MorphTargets(0)
	if len(mt) != 1 || len(mt[0].Positions) != len(p.Mesh.Positions) {
		t.Fatalf("morph targets do not fit the rebaked mesh of %d vertices", len(p.Mesh.Positions))
	}
}
