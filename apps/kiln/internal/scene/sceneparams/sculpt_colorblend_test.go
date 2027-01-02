package sceneparams

import (
	"image"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetoyshop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// twoToneSculpt is a white and a black sphere joined over a k-wide smooth union, with the document-level colorBlend cb (none when nil); the colour boundary is the plane x = 0.
func twoToneSculpt(k float64, cb *float64) *scenesculpt.SculptDoc {
	return &scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Name: "duo", Resolution: 64, Smoothness: k, ColorBlend: cb, Primitives: []scenesculpt.SculptPrimitive{
		{Shape: "sphere", Pos: [3]float64{-0.25, 0, 0}, Radius: 0.35, Color: "#ffffff"},
		{Shape: "sphere", Pos: [3]float64{0.25, 0, 0}, Radius: 0.35, Color: "#000000"},
	}}
}

// grey is a linear colour's luminance.
func grey(r, g, b float64) float64 { return 0.2126*r + 0.7152*g + 0.0722*b }

// midGrey reports whether a luminance lies strictly between 0.1 and 0.9, neither the white nor the black side of a colour edge.
func midGrey(l float64) bool { return l > 0.1 && l < 0.9 }

// midVertices counts the vertices of sc's part whose colour is mid grey, and reports for each the longest edge it touches.
func midVertices(t *testing.T, sc *sceneclothedit1.Scene) (n int, xs, edges []float64) {
	t.Helper()
	p := &sc.Built.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) {
		t.Fatalf("%d vertex colours for %d vertices", len(p.VertexColors), len(p.Mesh.Positions))
	}
	longest := make([]float64, len(p.Mesh.Positions))
	idx := p.Mesh.Indices
	for t3 := 0; t3+2 < len(idx); t3 += 3 {
		for k := range 3 {
			a, b := idx[t3+k], idx[t3+(k+1)%3]
			l := float64(p.Mesh.Positions[a].Sub(p.Mesh.Positions[b]).Len())
			longest[a], longest[b] = max(longest[a], l), max(longest[b], l)
		}
	}
	for i, c := range p.VertexColors {
		if midGrey(grey(float64(c.X), float64(c.Y), float64(c.Z))) {
			n++
			xs = append(xs, float64(p.Mesh.Positions[i].X))
			edges = append(edges, longest[i])
		}
	}
	return n, xs, edges
}

// TestSculptColorBlendKeepsShape checks that colorBlend changes the colours and not the surface: a 0 colorBlend on a 0.05 m smooth union gives byte-identical positions and indices, and its vertex colours are pure white or black where k's colour band greys many vertices; a 4 mm colorBlend greys only vertices within one edge of the boundary plane.
func TestSculptColorBlendKeepsShape(t *testing.T) {
	zero, narrow := 0.0, 0.004
	mesh := func(doc *scenesculpt.SculptDoc) render3d.Mesh {
		f, err := sceneclothedit2.CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		m, _, err := f.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	base, crisp := mesh(twoToneSculpt(0.05, nil)), mesh(twoToneSculpt(0.05, &zero))
	if !slices.Equal(base.Positions, crisp.Positions) || !slices.Equal(base.Indices, crisp.Indices) || !slices.Equal(base.Normals, crisp.Normals) {
		t.Fatal("colorBlend 0 moved the surface: positions, indices or normals differ")
	}
	scBase, _ := paintSculpt(t, twoToneSculpt(0.05, nil), 0)
	scCrisp, _ := paintSculpt(t, twoToneSculpt(0.05, &zero), 0)
	scNarrow, _ := paintSculpt(t, twoToneSculpt(0.05, &narrow), 0)
	nBase, _, _ := midVertices(t, scBase)
	nCrisp, _, _ := midVertices(t, scCrisp)
	nNarrow, xs, edges := midVertices(t, scNarrow)
	t.Logf("mid-grey vertices: k band %d, colorBlend 4 mm %d, colorBlend 0 %d", nBase, nNarrow, nCrisp)
	if nBase < 20 || nCrisp != 0 || nNarrow >= nBase {
		t.Errorf("mid-grey vertices: k band %d (want at least 20), colorBlend 0 %d (want 0), 4 mm %d (want fewer than the k band)", nBase, nCrisp, nNarrow)
	}
	for i, x := range xs {
		if math.Abs(x) > edges[i] {
			t.Errorf("a mid-grey vertex at x = %.4f lies more than its longest edge %.4f from the boundary", x, edges[i])
		}
	}
}

// TestSculptColorBlendWidens checks the other direction: a colorBlend wider than k greys more vertices than k's band, a soft colour gradient over a nearly hard shape join.
func TestSculptColorBlendWidens(t *testing.T) {
	wide := 0.15
	scBase, _ := paintSculpt(t, twoToneSculpt(0.02, nil), 0)
	scWide, _ := paintSculpt(t, twoToneSculpt(0.02, &wide), 0)
	nBase, _, _ := midVertices(t, scBase)
	nWide, _, _ := midVertices(t, scWide)
	t.Logf("mid-grey vertices: k 0.02 band %d, colorBlend 0.15 %d", nBase, nWide)
	if nWide < 3*nBase || nWide == 0 {
		t.Errorf("mid-grey vertices: colorBlend 0.15 %d, k 0.02 band %d; want the wider colour band to grey at least three times as many", nWide, nBase)
	}
}

// TestSculptColorBlendPrimitive checks that a primitive's colorBlend overrides the document's: the document's crisp 0 and the black sphere's own 0.15 grey as many vertices as a document-level 0.15.
func TestSculptColorBlendPrimitive(t *testing.T) {
	zero, wide := 0.0, 0.15
	own := twoToneSculpt(0.02, &zero)
	own.Primitives[1].ColorBlend = &wide
	scOwn, _ := paintSculpt(t, own, 0)
	scDoc, _ := paintSculpt(t, twoToneSculpt(0.02, &wide), 0)
	if a, b := scOwn.Built.Drawables[0].Parts[0].VertexColors, scDoc.Built.Drawables[0].Parts[0].VertexColors; !slices.Equal(a, b) {
		t.Error("a primitive's colorBlend 0.15 over a document colorBlend 0 paints differently from a document colorBlend 0.15")
	}
}

// TestSculptColorBlendKeepsSkin checks that colorBlend leaves the bone weights alone: a three-colour leg skinned with and without a crisp colorBlend has byte-equal joints and weights, while its vertex colours differ.
func TestSculptColorBlendKeepsSkin(t *testing.T) {
	colored := func() *scenesculpt.SculptDoc {
		doc := legSculpt()
		for i, c := range []string{"#ff0000", "#00ff00", "#0000ff"} {
			doc.Primitives[i].Color = c
		}
		return doc
	}
	crisp := colored()
	zero := 0.0
	crisp.ColorBlend = &zero
	a, _ := skinSculpt(t, colored(), math3d.Mat4Identity())
	b, _ := skinSculpt(t, crisp, math3d.Mat4Identity())
	pa, pb := &a.Built.Drawables[0].Parts[0], &b.Built.Drawables[0].Parts[0]
	if len(a.Built.Drawables[0].Parts) != 1 || len(b.Built.Drawables[0].Parts) != 1 {
		t.Fatal("a one-material leg was split")
	}
	if !slices.Equal(pa.Skin.Joints, pb.Skin.Joints) || !slices.Equal(pa.Skin.Weights, pb.Skin.Weights) {
		t.Error("colorBlend changed the joints or weights")
	}
	if slices.Equal(pa.VertexColors, pb.VertexColors) {
		t.Error("colorBlend 0 left the vertex colours unchanged")
	}
}

// TestSculptColorBlendErrors checks that a negative or non-finite colorBlend, on the document or a primitive, is a field error on its key that SculptDiagnostic places on its line.
func TestSculptColorBlendErrors(t *testing.T) {
	for _, c := range []struct {
		name  string
		edit  func(*scenesculpt.SculptDoc)
		field string
	}{
		{"negative document", func(d *scenesculpt.SculptDoc) { d.ColorBlend = new(-0.01) }, "colorBlend"},
		{"NaN document", func(d *scenesculpt.SculptDoc) { d.ColorBlend = new(math.NaN()) }, "colorBlend"},
		{"negative primitive", func(d *scenesculpt.SculptDoc) { d.Primitives[1].ColorBlend = new(-1.0) }, "primitives[1].colorBlend"},
		{"infinite primitive", func(d *scenesculpt.SculptDoc) { d.Primitives[0].ColorBlend = new(math.Inf(1)) }, "primitives[0].colorBlend"},
	} {
		doc := twoToneSculpt(0.05, nil)
		c.edit(doc)
		_, err := sceneclothedit2.CompileSculpt(doc, 0)
		fe, ok := err.(*scenesculpt.SculptFieldError)
		if !ok || fe.Field != c.field {
			t.Errorf("%s: err = %v, want a field error on %s", c.name, err, c.field)
		}
	}
	src := "version: 1\nname: duo\ncolorBlend: 0.01\nprimitives:\n  - shape: sphere\n    radius: 0.3\n  - shape: sphere\n    pos: [0.3, 0, 0]\n    radius: 0.3\n    colorBlend: -0.02\n"
	doc, diags := ParseSculpt("duo.sculpt.yaml", []byte(src))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	_, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err == nil {
		t.Fatal("a negative colorBlend compiled")
	}
	if d := scenesculpt.SculptDiagnostic("duo.sculpt.yaml", []byte(src), err); d.Line != 10 || d.Field != "primitives[1].colorBlend" {
		t.Errorf("diagnostic = %+v, want line 10 on primitives[1].colorBlend", d)
	}
}

// TestSculptColorBlendIgnored checks that a colorBlend with no colour edge to apply to, on the first primitive or on a cut that does not paint, paints exactly as without it and is a sculpt-color-blend-ignored warning on its line, while one on a later union, a painting cut or the document is not reported.
func TestSculptColorBlendIgnored(t *testing.T) {
	src := `version: 1
name: duo
smoothness: 0.05
colorBlend: 0.01
primitives:
  - shape: sphere
    pos: [-0.25, 0, 0]
    radius: 0.35
    color: '#ffffff'
    colorBlend: 0
  - shape: sphere
    pos: [0.25, 0, 0]
    radius: 0.35
    color: '#000000'
    colorBlend: 0.02
  - shape: sphere
    op: subtract
    pos: [0, 0.4, 0]
    radius: 0.1
    colorBlend: 0
  - shape: sphere
    op: subtract
    pos: [0, -0.4, 0]
    radius: 0.1
    color: '#ff0000'
    colorBlend: 0
`
	doc, ds := ParseSculpt("duo.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := sceneclothedit2.SculptColorBlendDiagnostics("duo.sculpt.yaml", []byte(src), f)
	want := []struct {
		field string
		line  int
	}{{"primitives[0].colorBlend", 10}, {"primitives[2].colorBlend", 20}}
	if len(got) != len(want) {
		t.Fatalf("got %d diagnostics, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		d := got[i]
		if d.Code != diag.CodeSculptColorBlendIgnored || d.Severity != diag.Warning || d.Field != w.field || d.Line != w.line || d.Fix == "" {
			t.Errorf("diagnostic %d = %+v, want a sculpt-color-blend-ignored warning on %s at line %d", i, d, w.field, w.line)
		}
	}

	// The ignored colorBlends paint exactly as if they were absent.
	without := *doc
	without.Primitives = slices.Clone(doc.Primitives)
	without.Primitives[0].ColorBlend, without.Primitives[2].ColorBlend = nil, nil
	scWith, _ := paintSculpt(t, doc, 0)
	scWithout, _ := paintSculpt(t, &without, 0)
	if a, b := scWith.Built.Drawables[0].Parts[0].VertexColors, scWithout.Built.Drawables[0].Parts[0].VertexColors; !slices.Equal(a, b) {
		t.Error("an ignored colorBlend changed the vertex colours")
	}
	f2, err := sceneclothedit2.CompileSculpt(&without, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds := sceneclothedit2.SculptColorBlendDiagnostics("duo.sculpt.yaml", nil, f2); len(ds) != 0 {
		t.Errorf("a document colorBlend and colorBlends with an edge were reported: %+v", ds)
	}
}

// paintForBake runs doc through kiln sculpt's steps up to the colour bake: it compiles, polygonises and wraps it, applies opts with UVs unwrapped, and paints it split by material.
func paintForBake(t *testing.T, doc *scenesculpt.SculptDoc, opts scenemesh.MeshProcessOptions) (*sceneclothedit1.Scene, *sceneclothedit2.SculptField, scenemesh.MeshProcessReport) {
	t.Helper()
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc := sceneclothedit2.WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	opts.UnwrapUV = true
	rep, err := scenemeshops.ApplyMeshModifiers(sc.Built, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sceneclinic.PaintSculpt(sc, f, rep.Transform, true); err != nil {
		t.Fatal(err)
	}
	return sc, f, rep
}

// partMeshes copies the meshes and vertex colours of sc's parts, which BakeSculptColors replaces.
func partMeshes(sc *sceneclothedit1.Scene) ([]render3d.Mesh, [][]math3d.Vec4) {
	var meshes []render3d.Mesh
	var colors [][]math3d.Vec4
	for _, p := range sc.Built.Drawables[0].Parts {
		meshes = append(meshes, scenecore2.CloneMesh(p.Mesh))
		colors = append(colors, slices.Clone(p.VertexColors))
	}
	return meshes, colors
}

// midTexels is the fraction of the texels owner marks covered whose colour in img is mid grey.
func midTexels(img *image.NRGBA, owner []int32) float64 {
	mid, covered := 0, 0
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		covered++
		p := img.Pix[4*o:]
		if midGrey(grey(float64(scenesculpt.SrgbByteToLinear(p[0])), float64(scenesculpt.SrgbByteToLinear(p[1])), float64(scenesculpt.SrgbByteToLinear(p[2])))) {
			mid++
		}
	}
	return float64(mid) / float64(covered)
}

// TestSculptFieldBakeSharperThanVertexBake decimates the white and black spheres, with a 5 mm colorBlend, to 500 triangles and bakes them into 256 texels. Interpolating the vertex colours greys every texel of the large triangles the colour edge crosses, while sampling the field per texel greys only the texels within the 5 mm band: at least five times fewer.
func TestSculptFieldBakeSharperThanVertexBake(t *testing.T) {
	cb := 0.005
	sc, f, rep := paintForBake(t, twoToneSculpt(0.05, &cb), scenemesh.MeshProcessOptions{TargetTriangles: 500, Organic: scenemesh.OrganicDeformOptions{SmoothIterations: 2}, UnwrapAtlasSize: 256, UnwrapAtlasMax: 256})
	meshes, colors := partMeshes(sc)
	vertexImg, _ := bakeVertexColorAtlas(rep.UVAtlasSize, meshes, colors)
	owner, _ := scenesculpt.RasterizeAtlas(rep.UVAtlasSize, meshes)
	if _, err := scenetoyshop.BakeSculptColors(sc, f, rep.Transform, rep.UVAtlasSize); err != nil {
		t.Fatal(err)
	}
	fieldImg := sc.Built.Drawables[0].Parts[0].Material.BaseColorTexture.Image.(*image.NRGBA)
	vMid, fMid := midTexels(vertexImg, owner), midTexels(fieldImg, owner)
	t.Logf("%d triangles, %d texels: mid-grey covered texels %.4f from vertex colours, %.4f from the field", len(meshes[0].Indices)/3, rep.UVAtlasSize, vMid, fMid)
	if vMid < 0.01 || fMid*5 > vMid {
		t.Errorf("mid-grey covered texels: vertex bake %.4f, field bake %.4f; want the field bake at least five times sharper", vMid, fMid)
	}
}

// fieldBakeSculpt is a ring of 48 spheres in four colours with a 2 cm document colorBlend, mirrored across x, with a painting subtract, a painting intersect, a coloured tube and one sphere's own wide colorBlend, sampled finely enough that the bricks' candidate lists drop most primitives near the surface.
func fieldBakeSculpt(t *testing.T) *scenesculpt.SculptDoc {
	t.Helper()
	doc, diags := ParseSculpt("blob.sculpt.yaml", []byte(ringBlobYAML()))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc.Resolution = 128
	doc.ColorBlend = new(0.02)
	doc.Mirror = "x"
	doc.Primitives[5].ColorBlend = new(0.2)
	doc.Primitives = append(doc.Primitives,
		scenesculpt.SculptPrimitive{Shape: "sphere", Op: "subtract", Pos: [3]float64{0.4, 0.4, 0.1}, Radius: 0.12, K: new(0.03), Color: "#ffffff"},
		scenesculpt.SculptPrimitive{Shape: "tube", Color: "#802080", K: new(0.05), Points: []scenesculpt.SculptTubePoint{{Pos: [3]float64{0, 0.9, 0}, Radius: 0.05}, {Pos: [3]float64{0.2, 1.1, 0.2}, Radius: 0.04}, {Pos: [3]float64{0.5, 1.0, 0.3}, Radius: 0.03}}},
		scenesculpt.SculptPrimitive{Shape: "box", Op: "intersect", Size: [3]float64{1.4, 1.6, 1.4}, Pos: [3]float64{0, 0.4, 0}, K: new(0.02), Color: "#20a0a0", ColorBlend: new(0.04)},
	)
	return doc
}

// TestSculptFieldBakeMatchesBlend checks the per-texel bake against Blend itself. For random covered texels, the texel holds the colour Blend gives over every primitive at the texel's point, mapped back through the modifiers' transform, within 1/255; and at random points of the sampled box and around it, the colour weights over a brick's candidate list equal Blend's exactly, while the lists drop most primitives.
func TestSculptFieldBakeMatchesBlend(t *testing.T) {
	sc, f, rep := paintForBake(t, fieldBakeSculpt(t), scenemesh.MeshProcessOptions{TargetTriangles: 3000, Organic: scenemesh.OrganicDeformOptions{SmoothIterations: 2}, UnwrapAtlasSize: 512, UnwrapAtlasMax: 2048, Center: true, NormalizeSize: 2})
	meshes, _ := partMeshes(sc)
	size := rep.UVAtlasSize
	owner, tris := scenesculpt.RasterizeAtlas(size, meshes)
	if _, err := scenetoyshop.BakeSculptColors(sc, f, rep.Transform, size); err != nil {
		t.Fatal(err)
	}
	img := sc.Built.Drawables[0].Parts[0].Material.BaseColorTexture.Image.(*image.NRGBA)
	inv, ok := rep.Transform.Inverse()
	if !ok {
		t.Fatal("the transform is not invertible")
	}
	var covered []int
	for o, own := range owner {
		if own != scenesculpt.AtlasUncovered {
			covered = append(covered, o)
		}
	}
	rng := rand.New(rand.NewPCG(7, 11))
	w := make([]float64, f.Primitives())
	var surface [][3]float64
	for range 3000 {
		o := covered[rng.IntN(len(covered))]
		x, y := o%size, o/size
		bw, tri, _ := scenesculpt.AtlasTexelBary(size, meshes, tris, owner[o], x, y)
		var wp [3]float64
		for k := range 3 {
			p := meshes[tri.Mesh].Positions[tri.Idx[k]]
			wp[0] += bw[k] * float64(p.X)
			wp[1] += bw[k] * float64(p.Y)
			wp[2] += bw[k] * float64(p.Z)
		}
		var sp [3]float64
		for r := range 3 {
			sp[r] = float64(inv[r])*wp[0] + float64(inv[4+r])*wp[1] + float64(inv[8+r])*wp[2] + float64(inv[12+r])
		}
		surface = append(surface, sp)
		// A map keeps a cut's colour behind the round rim of a wall too thin for the grid, where vertices run into each other.
		f.BlendOf(nil, sp[0], sp[1], sp[2], 0, w, nil, scenesculpt.BlendTexel)
		c := f.BlendColorAt(w, sp[0], sp[1], sp[2])
		px := img.Pix[4*o:]
		for ch := range 3 {
			if d := int(px[ch]) - int(scenesculpt.LinearToSRGBByte(c[ch])); d > 1 || d < -1 {
				t.Fatalf("texel %d,%d channel %d = %d, want Blend's %d at %v", x, y, ch, px[ch], scenesculpt.LinearToSRGBByte(c[ch]), sp)
			}
		}
	}

	full := make([]float64, f.Primitives())
	side := scenesculpt.SculptBrick * f.InternalVoxel
	reach := (scenesculpt.SculptBrickReach*math.Sqrt(3) + 0.01) * f.InternalVoxel
	kept, total := 0, 0
	var keep scenesculpt.SculptKeep
	dims := [3]int{f.Nx, f.Ny, f.Nz}
	for n := range 20000 {
		// Even samples lie within two voxels of a texel's point, where the bake evaluates, odd ones anywhere in and around the sampled box.
		var p [3]float64
		near := n%2 == 0
		for a := range 3 {
			if near {
				p[a] = surface[n/2%len(surface)][a] + (rng.Float64()*4-2)*f.InternalVoxel
			} else {
				p[a] = f.MinB[a] - 2*side + rng.Float64()*(float64(dims[a])*f.InternalVoxel+4*side)
			}
		}
		var c [3]float64
		for a := range 3 {
			c[a] = f.MinB[a] + (math.Floor((p[a]-f.MinB[a])/side)+0.5)*side
		}
		keep.Reset()
		f.ColorBound(c[0], c[1], c[2], reach, &keep)
		f.BlendOf(&keep, p[0], p[1], p[2], 0, w, nil, scenesculpt.BlendColour)
		f.Blend(p[0], p[1], p[2], 0, full, nil, false)
		if !slices.Equal(w, full) {
			t.Fatalf("at %v the colour weights over the brick's %d candidates differ from Blend's over all %d primitives", p, len(keep.Prims), f.Primitives())
		}
		if near {
			kept += len(keep.Prims)
			total += f.Primitives()
		}
	}
	t.Logf("near the surface, bricks kept %.1f%% of the primitives", 100*float64(kept)/float64(total))
	if kept*2 > total {
		t.Errorf("bricks kept %d of %d primitive evaluations; want the candidate lists to drop most", kept, total)
	}
}

// TestSculptFieldBakeDeterministic checks that baking the same sculpt twice gives the same texture bytes, whatever order the rows ran in.
func TestSculptFieldBakeDeterministic(t *testing.T) {
	var pix [][]byte
	for range 2 {
		sc, f, rep := paintForBake(t, fieldBakeSculpt(t), scenemesh.MeshProcessOptions{TargetTriangles: 2000, UnwrapAtlasSize: 512, UnwrapAtlasMax: 2048})
		if _, err := scenetoyshop.BakeSculptColors(sc, f, rep.Transform, rep.UVAtlasSize); err != nil {
			t.Fatal(err)
		}
		pix = append(pix, sc.Built.Drawables[0].Parts[0].Material.BaseColorTexture.Image.(*image.NRGBA).Pix)
	}
	if !slices.Equal(pix[0], pix[1]) {
		t.Error("two bakes of the same sculpt differ")
	}
}
