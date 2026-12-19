package sceneprojectbake

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var (
	setsBodyMat = scenemodel.Material{Name: "body", BaseColor: math3d.Vec4{X: 0.8, Y: 0.1, Z: 0.1, W: 1}, Roughness: 0.6}
	setsHairMat = scenemodel.Material{Name: "hair", BaseColor: math3d.Vec4{X: 0.1, Y: 0.1, Z: 0.8, W: 0.5}, Roughness: 0.4, AlphaMode: render3d.AlphaBlend, DoubleSided: true}
)

// setsBox is a 0.8 m box centred at x = cx whose UVs are squeezed into u0 .. u0+du.
func setsBox(cx, u0, du float32) render3d.Mesh {
	m := makeUnitBoxMesh(0.4, 0.4, 0.4)
	for i := range m.Positions {
		m.Positions[i].X += cx
	}
	for i := range m.UVs {
		m.UVs[i].X = u0 + m.UVs[i].X*du
	}
	return m
}

func joinMeshes(a, b render3d.Mesh) render3d.Mesh {
	base := uint32(len(a.Positions))
	out := render3d.Mesh{
		Positions: append(append([]math3d.Vec3(nil), a.Positions...), b.Positions...),
		Normals:   append(append([]math3d.Vec3(nil), a.Normals...), b.Normals...),
		UVs:       append(append([]math3d.Vec2(nil), a.UVs...), b.UVs...),
		Indices:   append([]uint32(nil), a.Indices...),
	}
	for _, i := range b.Indices {
		out.Indices = append(out.Indices, base+i)
	}
	return out
}

func setsBuilt(name string, parts ...scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: name, Parts: parts}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

// setsHigh is an opaque red body box at x = -1 and a blended, double-sided blue hair box at x = +1.
func setsHigh() *scenemodel.Built {
	return setsBuilt("high",
		scenemodel.Part{Mesh: setsBox(-1, 0, 1), MeshID: 1, Material: setsBodyMat, MaterialID: 1},
		scenemodel.Part{Mesh: setsBox(1, 0, 1), MeshID: 2, Material: setsHairMat, MaterialID: 2},
	)
}

// setsMaterialLow is the low-poly body and hair as two parts, the body's UVs on the left half of the square and the hair's on the right.
func setsMaterialLow() *scenemodel.Built {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	return setsBuilt("low",
		scenemodel.Part{Mesh: setsBox(-1, 0, 0.5), MeshID: 1, Material: scenemodel.Material{Name: "body", BaseColor: white}, MaterialID: 1},
		scenemodel.Part{Mesh: setsBox(1, 0.5, 0.5), MeshID: 2, Material: scenemodel.Material{Name: "hair", BaseColor: white}, MaterialID: 2},
	)
}

func setsOpts(mode sceneassembly.BakeSetMode) sceneassembly.BakeMapsOptions {
	return sceneassembly.BakeMapsOptions{
		Size:      64,
		Maps:      sceneassembly.BakeMapSet{BaseColor: true, Normal: true, MaterialID: true},
		AutoMaps:  true,
		Margin:    0,
		MarginSet: true,
		Sets:      mode,
	}
}

// idCoverage counts the texels a material-id map covers left and right of its middle column.
func idCoverage(img *image.NRGBA) (left, right int) {
	w := img.Bounds().Dx()
	for y := range img.Bounds().Dy() {
		for x := range w {
			p := img.NRGBAAt(x, y)
			if p.R == 0 && p.G == 0 && p.B == 0 {
				continue
			}
			if x < w/2 {
				left++
			} else {
				right++
			}
		}
	}
	return left, right
}

func TestBakeMapsMaterialSets(t *testing.T) {
	low := setsMaterialLow()
	res, err := sceneassembly.BakeMaps(setsHigh(), low, setsOpts(sceneassembly.BakeSetsMaterial))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sets) != 2 || res.Sets[0].Name != "body" || res.Sets[1].Name != "hair" {
		t.Fatalf("sets = %+v, want body and hair", res.Sets)
	}
	if res.Images != nil {
		t.Error("a set bake left images outside its sets")
	}
	body, hair := res.Sets[0], res.Sets[1]
	if body.AlphaMode != "opaque" || body.DoubleSided {
		t.Errorf("body set alpha %s doubleSided %v, want opaque single-sided", body.AlphaMode, body.DoubleSided)
	}
	if hair.AlphaMode != "blend" || !hair.DoubleSided {
		t.Errorf("hair set alpha %s doubleSided %v, want blend double-sided", hair.AlphaMode, hair.DoubleSided)
	}
	for _, s := range res.Sets {
		for _, m := range []string{"basecolor", "normal", "material-id", "opacity"} {
			if s.Images[m] == nil {
				t.Errorf("set %s has no %s map", s.Name, m)
			}
		}
	}
	if l, r := idCoverage(body.Images["material-id"]); l == 0 || r != 0 {
		t.Errorf("body set covers %d texels left and %d right, want only the left half", l, r)
	}
	if l, r := idCoverage(hair.Images["material-id"]); r == 0 || l != 0 {
		t.Errorf("hair set covers %d texels left and %d right, want only the right half", l, r)
	}
	if body.Covered+hair.Covered != res.Covered || res.LowTriangles != 24 {
		t.Errorf("totals covered %d triangles %d do not sum the sets", res.Covered, res.LowTriangles)
	}

	p0, p1 := &low.Drawables[0].Parts[0], &low.Drawables[0].Parts[1]
	if p0.Material.AlphaMode != render3d.AlphaOpaque || p1.Material.AlphaMode != render3d.AlphaBlend || p0.Material.DoubleSided || !p1.Material.DoubleSided {
		t.Errorf("low-poly materials: body %v/%v hair %v/%v", p0.Material.AlphaMode, p0.Material.DoubleSided, p1.Material.AlphaMode, p1.Material.DoubleSided)
	}
	if p0.Material.BaseColorTexture == nil || p0.Material.BaseColorTexture.Name != "baked_body_baseColor" || p1.Material.BaseColorTexture.Name != "baked_hair_baseColor" {
		t.Errorf("base color textures not bound per set")
	}
	if p0.MaterialID == p1.MaterialID || p0.Material.Name != "body" || p1.Material.Name != "hair" {
		t.Errorf("sets share material %d/%d (%s/%s)", p0.MaterialID, p1.MaterialID, p0.Material.Name, p1.Material.Name)
	}

	again, err := sceneassembly.BakeMaps(setsHigh(), setsMaterialLow(), setsOpts(sceneassembly.BakeSetsMaterial))
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range res.Sets {
		for m, img := range s.Images {
			if !bytes.Equal(img.Pix, again.Sets[i].Images[m].Pix) {
				t.Errorf("set %s map %s is not deterministic", s.Name, m)
			}
		}
	}

	// Golden: the body and hair material-id maps side by side at half size, black where a set covers no texel.
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for i, s := range res.Sets {
		img := s.Images["material-id"]
		for y := range 32 {
			for x := range 32 {
				var sum [4]int
				for _, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					o := img.PixOffset(2*x+d[0], 2*y+d[1])
					for k := range 4 {
						sum[k] += int(img.Pix[o+k])
					}
				}
				o := sheet.PixOffset(32*i+x, y)
				for k := range 4 {
					sheet.Pix[o+k] = uint8((sum[k] + 2) / 4)
				}
			}
		}
	}
	path := filepath.Join("testdata", "golden", "bake-sets-material.png")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := gametest.WritePNG(path, sheet); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, path, sheet, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

func TestBakeMapsUDIMSets(t *testing.T) {
	// One low-poly part: the body in tile 1001, the hair in 1002.
	low := setsBuilt("low", scenemodel.Part{
		Mesh:       joinMeshes(setsBox(-1, 0, 1), setsBox(1, 1, 1)),
		MeshID:     1,
		Material:   scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
		MaterialID: 1,
	})
	opts := setsOpts(sceneassembly.BakeSetsUDIM)
	opts.SetSizes = map[string]int{"1002": 128}
	res, err := sceneassembly.BakeMaps(setsHigh(), low, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sets) != 2 || res.Sets[0].Name != "1001" || res.Sets[1].Name != "1002" {
		t.Fatalf("sets = %+v, want 1001 and 1002", res.Sets)
	}
	if res.Sets[0].AlphaMode != "opaque" || res.Sets[1].AlphaMode != "blend" {
		t.Errorf("tile alpha modes %s/%s, want opaque/blend", res.Sets[0].AlphaMode, res.Sets[1].AlphaMode)
	}
	if res.Sets[0].Size != 64 || res.Sets[1].Size != 128 || res.Sets[1].Images["basecolor"].Bounds().Dx() != 128 || res.Sets[0].Images["basecolor"].Bounds().Dx() != 64 {
		t.Errorf("set sizes %d/%d, want -size 64 and -set-size 128", res.Sets[0].Size, res.Sets[1].Size)
	}
	parts := low.Drawables[0].Parts
	if len(parts) != 2 || len(parts[0].Mesh.Indices) != 36 || len(parts[1].Mesh.Indices) != 36 {
		t.Fatalf("the part spanning two tiles split into %d parts", len(parts))
	}
	if parts[0].MeshID == parts[1].MeshID || parts[0].MaterialID == parts[1].MaterialID {
		t.Errorf("split parts share mesh %d/%d or material %d/%d", parts[0].MeshID, parts[1].MeshID, parts[0].MaterialID, parts[1].MaterialID)
	}
	if parts[0].Material.Name != "baked_1001" || parts[1].Material.Name != "baked_1002" {
		t.Errorf("tile materials named %s/%s", parts[0].Material.Name, parts[1].Material.Name)
	}
	for _, uv := range parts[1].Mesh.UVs {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("tile 1002 UV %v was not moved into 0..1", uv)
		}
	}
	for _, s := range res.Sets {
		if l, r := idCoverage(s.Images["material-id"]); l == 0 || r == 0 {
			t.Errorf("tile %s covers %d/%d texels, want its whole square", s.Name, l, r)
		}
	}
}

func TestBakeMapsSetsRejectsBadOptions(t *testing.T) {
	for name, mut := range map[string]func(*sceneassembly.BakeMapsOptions){
		"unknown mode":       func(o *sceneassembly.BakeMapsOptions) { o.Sets = "object" },
		"unknown set":        func(o *sceneassembly.BakeMapsOptions) { o.SetSizes = map[string]int{"gear": 128} },
		"bad size":           func(o *sceneassembly.BakeMapsOptions) { o.SetSizes = map[string]int{"body": 100} },
		"sizes without sets": func(o *sceneassembly.BakeMapsOptions) { o.Sets = ""; o.SetSizes = map[string]int{"body": 128} },
	} {
		opts := setsOpts(sceneassembly.BakeSetsMaterial)
		mut(&opts)
		if _, err := sceneassembly.BakeMaps(setsHigh(), setsMaterialLow(), opts); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := sceneassembly.ParseBakeSetSizes("body=2048,hair=1024,1001=512"); err != nil {
		t.Errorf("ParseBakeSetSizes: %v", err)
	}
	for _, spec := range []string{"body", "body=3", "=64", "body=64,body=128"} {
		if _, err := sceneassembly.ParseBakeSetSizes(spec); err == nil {
			t.Errorf("ParseBakeSetSizes(%q): expected an error", spec)
		}
	}
}

// udimMorphLODLow is one low-poly part with the body box in tile 1001 and the hair box in 1002, a "blink" morph target whose deltas follow each vertex's position, and a coarser LOD level that keeps half of each box's triangles; and a second part, a box wholly in tile 1003, with the same target and level.
func udimMorphLODLow(t *testing.T) *scenemodel.Built {
	t.Helper()
	white := scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	span := joinMeshes(setsBox(-1, 0, 1), setsBox(1, 1, 1))
	far := setsBox(3, 2, 1)
	coarse := func(m render3d.Mesh, boxes int) render3d.Mesh {
		c := m
		c.Indices = nil
		for b := range boxes {
			c.Indices = append(c.Indices, m.Indices[36*b:36*b+18]...)
		}
		return c
	}
	parts := []scenemodel.Part{
		{Mesh: span, MeshID: 1, Material: white, MaterialID: 1},
		{Mesh: far, MeshID: 2, Material: white, MaterialID: 1},
	}
	for pi, boxes := range []int{2, 1} {
		p := &parts[pi]
		c := coarse(p.Mesh, boxes)
		p.LODs = []scenemodel.PartLOD{
			{Mesh: p.Mesh, MeshID: p.MeshID, MinScreenRatio: 0.25, Triangles: uint32(len(p.Mesh.Indices) / 3), Vertices: uint32(len(p.Mesh.Positions))},
			{Mesh: c, MeshID: 3 + uint32(pi), MinScreenRatio: 0, Triangles: uint32(len(c.Indices) / 3), Vertices: uint32(len(c.Positions))},
		}
	}
	b := setsBuilt("low", parts...)
	b.Meshes = 5
	d := b.Drawables[0]
	for pi := range d.Parts {
		pos := d.Parts[pi].Mesh.Positions
		dp, dn := make([]math3d.Vec3, len(pos)), make([]math3d.Vec3, len(pos))
		for i, p := range pos {
			dp[i] = math3d.Vec3{Y: 0.1 * p.X}
			dn[i] = math3d.Vec3{Z: 0.01 * p.X}
		}
		if err := d.SetMorphTargets(pi, []scenemodel.MorphTarget{{Name: "blink", Positions: dp, Normals: dn}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.SetMorphWeights([]float32{0.25}); err != nil {
		t.Fatal(err)
	}
	return b
}

// TestBakeMapsUDIMSetsCarryMorphsAndLODs splits a morphing part with a coarser LOD level across two UDIM tiles and moves another out of its tile: every piece keeps the morph target on its own vertices and a coarser level cut from the source level in the same tile.
func TestBakeMapsUDIMSetsCarryMorphsAndLODs(t *testing.T) {
	low := udimMorphLODLow(t)
	res, err := sceneassembly.BakeMaps(setsHigh(), low, setsOpts(sceneassembly.BakeSetsUDIM))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sets) != 3 || res.Sets[0].Name != "1001" || res.Sets[1].Name != "1002" || res.Sets[2].Name != "1003" {
		t.Fatalf("sets = %+v, want 1001, 1002 and 1003", res.Sets)
	}
	d := low.Drawables[0]
	if len(d.Parts) != 3 {
		t.Fatalf("got %d parts, want the split body and hair and the moved box", len(d.Parts))
	}
	if names, w := d.MorphTargetNames(), d.MorphWeights(); len(names) != 1 || names[0] != "blink" || len(w) != 1 || w[0] != 0.25 {
		t.Fatalf("drawable morphs %v weights %v, want blink at 0.25", names, w)
	}
	ids := map[uint32]bool{}
	for pi, p := range d.Parts {
		targets := d.MorphTargets(pi)
		if len(targets) != 1 || len(targets[0].Positions) != len(p.Mesh.Positions) || len(targets[0].Normals) != len(p.Mesh.Positions) {
			t.Fatalf("part %d lost its morph target: %+v", pi, targets)
		}
		for i, pos := range p.Mesh.Positions {
			if want := (math3d.Vec3{Y: 0.1 * pos.X}); targets[0].Positions[i] != want {
				t.Fatalf("part %d vertex %d morph delta %v, want %v from its own position", pi, i, targets[0].Positions[i], want)
			}
			if want := (math3d.Vec3{Z: 0.01 * pos.X}); targets[0].Normals[i] != want {
				t.Fatalf("part %d vertex %d normal delta %v, want %v", pi, i, targets[0].Normals[i], want)
			}
		}
		if len(p.LODs) != 2 {
			t.Fatalf("part %d has %d LOD levels, want 2", pi, len(p.LODs))
		}
		lv0, lv1 := p.LODs[0], p.LODs[1]
		if lv0.MeshID != p.MeshID || len(lv0.Mesh.Positions) != len(p.Mesh.Positions) || lv0.MinScreenRatio != 0.25 {
			t.Errorf("part %d level 0 does not match its part: mesh %d/%d", pi, lv0.MeshID, p.MeshID)
		}
		if lv1.Triangles != 6 || len(lv1.Mesh.Indices) != 18 || int(lv1.Vertices) != len(lv1.Mesh.Positions) {
			t.Errorf("part %d level 1 has %d triangles (%d indices), want half its box", pi, lv1.Triangles, len(lv1.Mesh.Indices))
		}
		for _, uv := range lv1.Mesh.UVs {
			if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
				t.Fatalf("part %d level 1 UV %v was not moved into 0..1", pi, uv)
			}
		}
		for _, id := range []uint32{p.MeshID, lv1.MeshID} {
			if ids[id] {
				t.Errorf("part %d reuses mesh ID %d", pi, id)
			}
			ids[id] = true
		}
	}
	// The pieces of a level lie where the source level drew them: the body piece's level on the left box, the hair's on the right.
	if x := d.Parts[0].LODs[1].Mesh.Positions[0].X; x > 0 {
		t.Errorf("tile 1001 level 1 lies at x = %v, want the body box", x)
	}
	if x := d.Parts[1].LODs[1].Mesh.Positions[0].X; x < 0 {
		t.Errorf("tile 1002 level 1 lies at x = %v, want the hair box", x)
	}

	data, _, err := sceneexportglb.ExportGLB(low, nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	prims := 0
	for _, m := range g.Meshes {
		for _, prim := range m.Primitives {
			prims++
			if len(prim.Targets) != 1 || len(prim.Targets[0].Positions) != len(prim.Positions) {
				t.Errorf("exported primitive has %d morph targets, want blink on its own vertices", len(prim.Targets))
			}
		}
	}
	if prims != 3 {
		t.Errorf("exported %d primitives, want 3", prims)
	}

	again, err := sceneassembly.BakeMaps(setsHigh(), udimMorphLODLow(t), setsOpts(sceneassembly.BakeSetsUDIM))
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range res.Sets {
		for m, img := range s.Images {
			if !bytes.Equal(img.Pix, again.Sets[i].Images[m].Pix) {
				t.Errorf("set %s map %s is not deterministic", s.Name, m)
			}
		}
	}
}
