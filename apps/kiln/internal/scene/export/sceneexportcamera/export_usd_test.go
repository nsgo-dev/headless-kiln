package sceneexportcamera

import (
	"archive/zip"
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// usdCubeMesh is a unit cube of six faces with four vertices each, its two triangles per face laid out as author.QuadLayout pairs them: triangle 2k is (a, c, d) and 2k+1 is (c, a, b) for the face's corners a, b, c, d.
func usdCubeMesh() render3d.Mesh {
	type face struct{ n, u, v math3d.Vec3 }
	faces := []face{
		{n: math3d.Vec3{X: 1}, u: math3d.Vec3{Z: -1}, v: math3d.Vec3{Y: 1}},
		{n: math3d.Vec3{X: -1}, u: math3d.Vec3{Z: 1}, v: math3d.Vec3{Y: 1}},
		{n: math3d.Vec3{Y: 1}, u: math3d.Vec3{X: 1}, v: math3d.Vec3{Z: -1}},
		{n: math3d.Vec3{Y: -1}, u: math3d.Vec3{X: 1}, v: math3d.Vec3{Z: 1}},
		{n: math3d.Vec3{Z: 1}, u: math3d.Vec3{X: 1}, v: math3d.Vec3{Y: 1}},
		{n: math3d.Vec3{Z: -1}, u: math3d.Vec3{X: -1}, v: math3d.Vec3{Y: 1}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			p := f.n.Scale(0.5).Add(f.u.Scale(c[0] / 2)).Add(f.v.Scale(c[1] / 2))
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: (c[0] + 1) / 2, Y: (1 - c[1]) / 2})
		}
		a, b, c, d := base, base+1, base+2, base+3
		m.Indices = append(m.Indices, a, c, d, c, a, b)
	}
	return m
}

// usdCubeScene is the textured cube drawn by object "cube" under layer "main", moved off the origin.
func usdCubeScene(m scenemodel.Material) *scenemodel.Built {
	layer := scene3d.NewNode("main")
	n := scene3d.NewNode("cube")
	n.SetPosition(math3d.Vec3{X: 1, Y: 2, Z: 3})
	_ = layer.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: "cube", Parts: []scenemodel.Part{{Mesh: usdCubeMesh(), MeshID: 1, Material: m, MaterialID: 1}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"cube": n},
	}
}

var usdNumber = regexp.MustCompile(`-?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?`)

// usdAttr returns the numbers of the first value of the attribute declared as decl ("point3f[] points") after the prim header from in layer.
func usdAttr(t *testing.T, layer, from, decl string) []float64 {
	t.Helper()
	i := strings.Index(layer, from)
	if i < 0 {
		t.Fatalf("layer has no %q", from)
	}
	rest := layer[i:]
	j := strings.Index(rest, decl+" = ")
	if j < 0 {
		t.Fatalf("%s has no %q", from, decl)
	}
	line := rest[j+len(decl)+3:]
	line = line[:strings.IndexByte(line, '\n')]
	var out []float64
	for _, s := range usdNumber.FindAllString(line, -1) {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

func TestEncodeUSDATexturedCubeRoundTrip(t *testing.T) {
	tex := solidTexture("base")
	b := usdCubeScene(scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 0.5, Z: 0.25, W: 1}, Roughness: 0.4, Metallic: 0.1, BaseColorTexture: tex})
	data, files, tris, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Name: "crate", Sidecar: "crate"})
	if err != nil {
		t.Fatal(err)
	}
	if tris != 12 {
		t.Fatalf("triangles = %d, want 12", tris)
	}
	layer := string(data)
	for _, want := range []string{"#usda 1.0\n", `defaultPrim = "crate"`, `upAxis = "Y"`, "metersPerUnit = 1", `def Xform "crate"`, `def Xform "main"`, `def Xform "cube"`, `def Mesh "Mesh"`, `uniform token subdivisionScheme = "none"`, "rel material:binding = </crate/Materials/material_1>"} {
		if !strings.Contains(layer, want) {
			t.Fatalf("layer lacks %q:\n%s", want, layer)
		}
	}
	if got := usdAttr(t, layer, `def Xform "cube"`, "matrix4d xformOp:transform"); got[12] != 1 || got[13] != 2 || got[14] != 3 {
		t.Fatalf("cube transform %v, want the translation (1, 2, 3) in the last row", got)
	}
	src := usdCubeMesh()
	pts := usdAttr(t, layer, `def Mesh "Mesh"`, "point3f[] points")
	nrm := usdAttr(t, layer, `def Mesh "Mesh"`, "normal3f[] normals")
	st := usdAttr(t, layer, `def Mesh "Mesh"`, "texCoord2f[] primvars:st")
	if len(pts) != 3*len(src.Positions) || len(nrm) != len(pts) || len(st) != 2*len(src.Positions) {
		t.Fatalf("%d point, %d normal and %d st numbers for %d vertices", len(pts), len(nrm), len(st), len(src.Positions))
	}
	for i, p := range src.Positions {
		if pts[3*i] != float64(p.X) || pts[3*i+1] != float64(p.Y) || pts[3*i+2] != float64(p.Z) {
			t.Fatalf("point %d = %v, want %v", i, pts[3*i:3*i+3], p)
		}
		n := src.Normals[i]
		if nrm[3*i] != float64(n.X) || nrm[3*i+1] != float64(n.Y) || nrm[3*i+2] != float64(n.Z) {
			t.Fatalf("normal %d = %v, want %v", i, nrm[3*i:3*i+3], n)
		}
		uv := src.UVs[i]
		if st[2*i] != float64(uv.X) || st[2*i+1] != float64(1-uv.Y) {
			t.Fatalf("st %d = %v, want %v with V flipped", i, st[2*i:2*i+2], uv)
		}
	}
	counts := usdAttr(t, layer, `def Mesh "Mesh"`, "int[] faceVertexCounts")
	idx := usdAttr(t, layer, `def Mesh "Mesh"`, "int[] faceVertexIndices")
	if len(counts) != 12 || len(idx) != len(src.Indices) {
		t.Fatalf("%d faces and %d indices, want 12 triangles over %d indices", len(counts), len(idx), len(src.Indices))
	}
	for i, v := range src.Indices {
		if idx[i] != float64(v) || counts[i/3] != 3 {
			t.Fatalf("index %d = %v (face of %v), want %d in a triangle", i, idx[i], counts[i/3], v)
		}
	}

	if len(files) != 1 || files[0].Name != "crate_material_1_baseColor.png" {
		t.Fatalf("files %v, want the base colour map", files)
	}
	if _, err := png.Decode(bytes.NewReader(files[0].Data)); err != nil {
		t.Fatalf("base colour map: %v", err)
	}
	for _, want := range []string{
		`uniform token info:id = "UsdPreviewSurface"`,
		"color3f inputs:diffuseColor.connect = </crate/Materials/material_1/baseColorTexture.outputs:rgb>",
		`uniform token info:id = "UsdPrimvarReader_float2"`,
		`string inputs:varname = "st"`,
		"asset inputs:file = @crate_material_1_baseColor.png@",
		`token inputs:sourceColorSpace = "sRGB"`,
		`token inputs:wrapS = "repeat"`,
		"float4 inputs:scale = (1, 0.5, 0.25, 1)",
		"float inputs:roughness = 0.4",
		"float inputs:metallic = 0.1",
	} {
		if !strings.Contains(layer, want) {
			t.Fatalf("material lacks %q:\n%s", want, layer[strings.Index(layer, `def Scope "Materials"`):])
		}
	}
}

func TestEncodeUSDAMaterialsBindThroughGeomSubsets(t *testing.T) {
	b := usdCubeScene(scenemodel.Material{BaseColor: math3d.Vec4{X: 1, W: 1}})
	d := b.Drawables[0]
	whole := d.Parts[0].Mesh
	half := func(lo, hi int) render3d.Mesh {
		m := whole
		m.Indices = append([]uint32(nil), whole.Indices[lo:hi]...)
		return m
	}
	d.Parts = []scenemodel.Part{
		{Mesh: half(0, 18), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, W: 1}}},
		{Mesh: half(18, 36), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{BaseColor: math3d.Vec4{Z: 1, W: 1}}},
	}
	data, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{MaterialNames: map[uint32]string{1: "red paint", 2: "blue"}})
	if err != nil {
		t.Fatal(err)
	}
	layer := string(data)
	if !strings.Contains(layer, `uniform token subsetFamily:materialBind:familyType = "nonOverlapping"`) {
		t.Fatalf("mesh declares no materialBind family:\n%s", layer)
	}
	for _, sub := range []struct {
		name  string
		faces []float64
	}{{"red_paint", []float64{0, 1, 2, 3, 4, 5}}, {"blue", []float64{6, 7, 8, 9, 10, 11}}} {
		head := `def GeomSubset "` + sub.name + `"`
		if got := usdAttr(t, layer, head, "int[] indices"); !equalFloats(got, sub.faces) {
			t.Fatalf("%s faces %v, want %v", sub.name, got, sub.faces)
		}
		rest := layer[strings.Index(layer, head):]
		if !strings.Contains(rest[:strings.Index(rest, "}")], "rel material:binding = </Root/Materials/"+sub.name+">") {
			t.Fatalf("%s binds no material:\n%s", sub.name, rest)
		}
	}
	if strings.Count(layer, `def Material "`) != 2 {
		t.Fatalf("want two materials:\n%s", layer)
	}
}

func equalFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestEncodeUSDAWritesQuadPairs(t *testing.T) {
	b := usdCubeScene(scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	p := &b.Drawables[0].Parts[0]
	data, _, tris, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Quads: map[*scenemodel.Part]int{p: 6}})
	if err != nil {
		t.Fatal(err)
	}
	if tris != 12 {
		t.Fatalf("triangles = %d, want 12", tris)
	}
	layer := string(data)
	counts := usdAttr(t, layer, `def Mesh "Mesh"`, "int[] faceVertexCounts")
	idx := usdAttr(t, layer, `def Mesh "Mesh"`, "int[] faceVertexIndices")
	if len(counts) != 6 || len(idx) != 24 {
		t.Fatalf("%v faces over %d indices, want six quads", counts, len(idx))
	}
	for f := range 6 {
		base := float64(4 * f)
		if counts[f] != 4 || !equalFloats(idx[4*f:4*f+4], []float64{base, base + 1, base + 2, base + 3}) {
			t.Fatalf("face %d = %v of %v, want the corners a, b, c, d of the cube's face", f, idx[4*f:4*f+4], counts[f])
		}
	}
}

// usdRig is a two-joint rig, root at the origin and tip a metre above it, skinning a quad whose top edge follows the tip; the skin lists tip before root, so the Skeleton has to reorder them. Its clip turns the tip over three keys.
func usdRig() (*scenemodel.Built, *scenemodel.GLBAnimation, *scene3d.Node) {
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("root")
	tip := scene3d.NewNode("tip")
	tip.SetPosition(math3d.Vec3{Y: 1})
	_ = layer.AddChild(root)
	_ = root.AddChild(tip)
	body := scene3d.NewNode("body")
	_ = layer.AddChild(body)
	tipBind := math3d.Mat4Identity()
	tipBind[13] = -1
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{tip, root}, InverseBind: []math3d.Mat4{tipBind, math3d.Mat4Identity()}}
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -0.5}, {X: 0.5}, {X: 0.5, Y: 2}, {X: -0.5, Y: 2}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	d := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{
		Mesh: mesh, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
		Skin: &scenemodel.PartSkin{Joints: [][4]uint16{{1}, {1}, {0}, {0}}, Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}}},
	}}}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"body": body},
	}
	clip := &scenemodel.GLBAnimation{
		Name:  "bend",
		Times: []float32{0, 1.0 / 30, 2.0 / 30},
		Channels: []scenemodel.GLBChannel{
			{Node: tip, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{usdTurn(0), usdTurn(0.3), usdTurn(0.6)}},
		},
	}
	return b, clip, tip
}

func TestEncodeUSDASkinnedClip(t *testing.T) {
	b, clip, tip := usdRig()
	before := tip.Local
	data, _, tris, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	if tip.Local != before {
		t.Fatalf("export left the tip at %+v, want its pose %+v restored", tip.Local, before)
	}
	if tris != 2 {
		t.Fatalf("triangles = %d, want 2", tris)
	}
	layer := string(data)
	for _, want := range []string{"startTimeCode = 0", "endTimeCode = 2", "timeCodesPerSecond = 30", `def SkelRoot "rig"`, `def Skeleton "Skeleton"`, `def SkelAnimation "Animation"`, `uniform token[] joints = ["root", "root/tip"]`, "rel skel:skeleton = </Root/rig/Skeleton>", "rel skel:animationSource = </Root/rig/Skeleton/Animation>", "elementSize = 4"} {
		if !strings.Contains(layer, want) {
			t.Fatalf("layer lacks %q:\n%s", want, layer)
		}
	}
	if strings.Contains(layer, `def Xform "body"`) {
		t.Fatalf("the skinned body is also written as a rigid Xform:\n%s", layer)
	}
	binds := usdAttr(t, layer, `def Skeleton "Skeleton"`, "uniform matrix4d[] bindTransforms")
	if len(binds) != 32 || binds[16+13] != 1 || binds[13] != 0 {
		t.Fatalf("bindTransforms %v, want root at the origin and tip a metre up", binds)
	}
	rest := usdAttr(t, layer, `def Skeleton "Skeleton"`, "uniform matrix4d[] restTransforms")
	if len(rest) != 32 || rest[16+13] != 1 {
		t.Fatalf("restTransforms %v, want tip a metre above root", rest)
	}
	// Skin joint 1 (root) is Skeleton joint 0 and skin joint 0 (tip) is Skeleton joint 1.
	ji := usdAttr(t, layer, `def Mesh "body"`, "int[] primvars:skel:jointIndices")
	if !equalFloats(ji, []float64{0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}) {
		t.Fatalf("jointIndices %v, want the bottom vertices on root and the top ones on tip", ji)
	}
	jw := usdAttr(t, layer, `def Mesh "body"`, "float[] primvars:skel:jointWeights")
	if len(jw) != 16 || jw[0] != 1 || jw[1] != 0 {
		t.Fatalf("jointWeights %v", jw)
	}
	anim := layer[strings.Index(layer, `def SkelAnimation "Animation"`):]
	for _, decl := range []string{"float3[] translations", "quatf[] rotations", "half3[] scales"} {
		i := strings.Index(anim, decl+".timeSamples = {")
		if i < 0 {
			t.Fatalf("animation has no %s samples:\n%s", decl, anim)
		}
		block := anim[i:]
		block = block[:strings.Index(block, "}")]
		lines := strings.Split(strings.TrimSpace(block), "\n")[1:]
		if len(lines) != len(clip.Times) {
			t.Fatalf("%s has %d samples, want %d:\n%s", decl, len(lines), len(clip.Times), block)
		}
		for k, l := range lines {
			l = strings.TrimSpace(l)
			if !strings.HasPrefix(l, strconv.Itoa(k)+": [") || strings.Count(l, "(") != 2 {
				t.Fatalf("%s sample %d = %q, want time code %d with both joints", decl, k, l, k)
			}
		}
	}
	rot := anim[strings.Index(anim, "quatf[] rotations"):]
	q := usdTurn(0.6)
	if want := "2: [(1, 0, 0, 0), " + sceneexportusd.UsdQuat(q) + "]"; !strings.Contains(rot, want) {
		t.Fatalf("last rotation sample lacks %q (w first):\n%s", want, rot[:strings.Index(rot, "}")])
	}
}

func usdTurn(a float32) math3d.Quat { return math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, a) }

func TestEncodeUSDARigidClipAndBlendShapes(t *testing.T) {
	b := usdCubeScene(scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	d := b.Drawables[0]
	n := len(d.Parts[0].Mesh.Positions)
	grow := make([]math3d.Vec3, n)
	for i, p := range d.Parts[0].Mesh.Positions {
		grow[i] = p.Scale(0.5)
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "grow", Positions: grow}}); err != nil {
		t.Fatal(err)
	}
	clip := &scenemodel.GLBAnimation{
		Name:  "pulse",
		Times: []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{
			{Node: d.Node, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{X: 1, Y: 2, Z: 3}, {X: 1, Y: 3, Z: 3}, {X: 1, Y: 2, Z: 3}}},
			{Node: d.Node, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {1}, {0}}},
		},
	}
	data, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, FPS: 24})
	if err != nil {
		t.Fatal(err)
	}
	layer := string(data)
	for _, want := range []string{
		"endTimeCode = 24",
		"float3 xformOp:translate.timeSamples = {",
		"12: (1, 3, 3),",
		`uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:orient", "xformOp:scale"]`,
		`def SkelRoot "Mesh_skel"`,
		`uniform token[] skel:blendShapes = ["Mesh_grow"]`,
		"rel skel:blendShapeTargets = [</Root/main/cube/Mesh_skel/Mesh/grow>]",
		`def BlendShape "grow"`,
		`uniform token[] blendShapes = ["Mesh_grow"]`,
		"float[] blendShapeWeights.timeSamples = {",
		"12: [1],",
	} {
		if !strings.Contains(layer, want) {
			t.Fatalf("layer lacks %q:\n%s", want, layer)
		}
	}
	if off := usdAttr(t, layer, `def BlendShape "grow"`, "uniform vector3f[] offsets"); len(off) != 3*n || off[0] != float64(grow[0].X) {
		t.Fatalf("offsets %v, want the grow target", off)
	}
	if got := d.MorphWeights(); got[0] != 0 {
		t.Fatalf("export left the morph weights at %v", got)
	}
}

func TestEncodeUSDZAlignedStoredArchive(t *testing.T) {
	b := usdCubeScene(scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: solidTexture("base"), NormalTexture: solidTexture("normal"), NormalScale: 1})
	data, tris, err := EncodeUSDZ(b, sceneexportsolid.SolidOptions{Name: "crate", Sidecar: "crate"})
	if err != nil {
		t.Fatal(err)
	}
	if tris != 12 {
		t.Fatalf("triangles = %d", tris)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Method != zip.Store || f.Flags&0x8 != 0 {
			t.Fatalf("%s: method %d flags %#x, want stored without a data descriptor", f.Name, f.Method, f.Flags)
		}
		off, err := f.DataOffset()
		if err != nil {
			t.Fatal(err)
		}
		if off%64 != 0 {
			t.Fatalf("%s: data at %d, want 64-byte aligned", f.Name, off)
		}
		if int64(len(data)) < off+int64(f.UncompressedSize64) {
			t.Fatalf("%s overruns the archive", f.Name)
		}
	}
	if want := []string{"crate.usdc", "textures/material_1_baseColor.png", "textures/material_1_normal.png"}; strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("entries %v, want %v", names, want)
	}
	r, _ := zr.File[0].Open()
	var layer bytes.Buffer
	_, _ = layer.ReadFrom(r)
	for _, want := range []string{"asset inputs:file = @textures/material_1_baseColor.png@", `token inputs:sourceColorSpace = "raw"`, "float4 inputs:bias = (-1, -1, -1, 0)", "float4 inputs:scale = (2, 2, 2, 1)"} {
		if !strings.Contains(usdzText(t, b, sceneexportsolid.SolidOptions{Name: "crate", Sidecar: "crate"}, layer.Bytes()), want) {
			t.Fatalf("layer lacks %q", want)
		}
	}
	again, _, err := EncodeUSDZ(b, sceneexportsolid.SolidOptions{Name: "crate", Sidecar: "crate"})
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("a second export differs (err %v)", err)
	}
}

// usdzText returns the text of the layer that the .usdz of b has in binary, which it holds layer to.
func usdzText(t *testing.T, b *scenemodel.Built, opts sceneexportsolid.SolidOptions, layer []byte) string {
	t.Helper()
	text, _, _, err := encodeUSD(b, opts, "textures/", ".usdc")
	if err != nil {
		t.Fatal(err)
	}
	want, err := crateLayer(text)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(layer, want) {
		t.Fatalf("the package's layer of %d bytes is not the text layer in binary, %d bytes", len(layer), len(want))
	}
	return string(text)
}

func TestEncodeUSDADeterministic(t *testing.T) {
	b, clip, _ := usdRig()
	b.Drawables[0].Parts[0].Material.BaseColorTexture = solidTexture("base")
	first, files1, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, FPS: 30, Sidecar: "rig"})
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		again, files, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, FPS: 30, Sidecar: "rig"})
		if err != nil || !bytes.Equal(first, again) || len(files) != len(files1) || !bytes.Equal(files[0].Data, files1[0].Data) {
			t.Fatalf("export differs between runs (err %v)", err)
		}
	}
}

// TestUSDOptionsLeaveOtherFormats holds that the options only the USD encoders read change nothing the OBJ and STL encoders write.
func TestUSDOptionsLeaveOtherFormats(t *testing.T) {
	b, clip, _ := usdRig()
	plain := sceneexportsolid.SolidOptions{MTL: "rig"}
	usd := sceneexportsolid.SolidOptions{MTL: "rig", Animation: clip, FPS: 24, Sidecar: "other"}
	o1, f1, _, err1 := sceneexportmesh.EncodeOBJ(b, plain)
	o2, f2, _, err2 := sceneexportmesh.EncodeOBJ(b, usd)
	if err1 != nil || err2 != nil || !bytes.Equal(o1, o2) || len(f1) != len(f2) || !bytes.Equal(f1[0].Data, f2[0].Data) {
		t.Fatalf("OBJ output changed with the USD options (%v, %v)", err1, err2)
	}
	s1, _, err1 := sceneexportmesh.EncodeSTL(b, plain)
	s2, _, err2 := sceneexportmesh.EncodeSTL(b, usd)
	if err1 != nil || err2 != nil || !bytes.Equal(s1, s2) {
		t.Fatalf("STL output changed with the USD options (%v, %v)", err1, err2)
	}
}

// TestUSDCheckerAcceptsExports runs OpenUSD's usdchecker, where it is installed, over a textured skinned layer, as text and binary, and its USDZ package.
func TestUSDCheckerAcceptsExports(t *testing.T) {
	checker, err := exec.LookPath("usdchecker")
	if err != nil {
		t.Skip("usdchecker is not installed")
	}
	b, clip, _ := usdRig()
	b.Drawables[0].Parts[0].Mesh.UVs = []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}}
	b.Drawables[0].Parts[0].Material.BaseColorTexture = solidTexture("base")
	dir := t.TempDir()
	layer, files, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, Sidecar: "rig"})
	if err != nil {
		t.Fatal(err)
	}
	pkg, _, err := EncodeUSDZ(b, sceneexportsolid.SolidOptions{Animation: clip, Sidecar: "rig"})
	if err != nil {
		t.Fatal(err)
	}
	crate, _, _, err := EncodeUSDC(b, sceneexportsolid.SolidOptions{Animation: clip, Sidecar: "rig"})
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, f := range files {
		write(f.Name, f.Data)
	}
	for _, args := range [][]string{{write("rig.usda", layer)}, {write("rig.usdc", crate)}, {"--arkit", write("rig.usdz", pkg)}} {
		out, err := exec.Command(checker, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("usdchecker %v: %v\n%s", args, err, out)
		}
	}
}
