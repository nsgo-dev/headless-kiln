package sceneimport

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/collada"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/usdread"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func testImage(c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

// roundTripScene is a body with a box of two materials (a textured one with metallic-roughness and normal maps, and a plain metal) and an arm below it with a triangle, each node turned, scaled and moved.
func roundTripScene() *scenemodel.Built {
	layer := scene3d.NewNode("main")
	body := scene3d.NewNode("body")
	body.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 1, Y: 2, Z: -3}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{X: 0.3, Y: 1, Z: 0.2}.Norm(), 0.7), Scale: math3d.Vec3{X: 2, Y: 1.5, Z: 0.5}})
	arm := scene3d.NewNode("arm")
	arm.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 0.5, Y: -1, Z: 0.25}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, -0.4), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	_ = layer.AddChild(body)
	_ = body.AddChild(arm)
	painted := scenemodel.Material{Name: "painted", BaseColor: math3d.Vec4{X: 0.9, Y: 0.4, Z: 0.2, W: 1}, Metallic: 0.25, Roughness: 0.6, NormalScale: 0.8, OcclusionStrength: 1,
		BaseColorTexture:         &scenemodel.Texture{Name: "albedo", Image: testImage(color.NRGBA{200, 100, 50, 255}), Sampler: render3d.SamplerLinearRepeat()},
		MetallicRoughnessTexture: &scenemodel.Texture{Name: "mr", Image: testImage(color.NRGBA{0, 180, 90, 255}), Sampler: render3d.SamplerLinearRepeat()},
		NormalTexture:            &scenemodel.Texture{Name: "nrm", Image: testImage(color.NRGBA{128, 128, 255, 255}), Sampler: render3d.SamplerLinearRepeat()},
	}
	metal := scenemodel.Material{Name: "metal", BaseColor: math3d.Vec4{X: 0.2, Y: 0.3, Z: 0.9, W: 1}, Metallic: 1, Roughness: 0.15, NormalScale: 1, OcclusionStrength: 1}
	box := render3d.Mesh{}
	// Two faces of a box: one per material.
	for f, n := range []math3d.Vec3{{Z: 1}, {X: 1}} {
		u, v := math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}
		if f == 1 {
			u = math3d.Vec3{Z: -1}
		}
		base := uint32(len(box.Positions))
		for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			box.Positions = append(box.Positions, n.Scale(0.5).Add(u.Scale(c[0]/2)).Add(v.Scale(c[1]/2)))
			box.Normals = append(box.Normals, n)
			box.UVs = append(box.UVs, math3d.Vec2{X: (c[0] + 1) / 2, Y: (1 - c[1]) / 2})
		}
		box.Indices = append(box.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	front := render3d.Mesh{Positions: box.Positions[:4], Normals: box.Normals[:4], UVs: box.UVs[:4], Indices: []uint32{0, 1, 2, 0, 2, 3}}
	side := render3d.Mesh{Positions: box.Positions[4:], Normals: box.Normals[4:], UVs: box.UVs[4:], Indices: []uint32{0, 1, 2, 0, 2, 3}}
	tri := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 0.3}, {Y: 0.4, Z: 0.1}}, Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}, Indices: []uint32{0, 1, 2}}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"body": body},
		Drawables: []*scenemodel.Drawable{
			{Node: body, Object: "body", Parts: []scenemodel.Part{{Mesh: front, MeshID: 1, Material: painted, MaterialID: 1}, {Mesh: side, MeshID: 2, Material: metal, MaterialID: 2}}},
			{Node: arm, Object: "body", Parts: []scenemodel.Part{{Mesh: tri, MeshID: 3, Material: metal, MaterialID: 2}}},
		},
	}
}

func findNode(b *scenemodel.Built, name string) *scene3d.Node {
	for _, l := range b.Layers {
		if n := l.FindByName(name); n != nil {
			return n
		}
	}
	return nil
}

// trianglesByMaterial returns, per material name, the world corners of the triangles drawn with it in order.
func trianglesByMaterial(b *scenemodel.Built) map[string][]math3d.Vec3 {
	out := map[string][]math3d.Vec3{}
	for _, d := range b.Drawables {
		w := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, i := range p.Mesh.Indices {
				out[p.Material.Name] = append(out[p.Material.Name], w.TransformPoint(p.Mesh.Positions[i]))
			}
		}
	}
	return out
}

func near(a, b math3d.Vec3, tol float64) bool {
	return math.Abs(float64(a.X-b.X)) <= tol && math.Abs(float64(a.Y-b.Y)) <= tol && math.Abs(float64(a.Z-b.Z)) <= tol
}

func materialByName(b *scenemodel.Built, name string) *scenemodel.Material {
	for _, d := range b.Drawables {
		for i := range d.Parts {
			if d.Parts[i].Material.Name == name {
				return &d.Parts[i].Material
			}
		}
	}
	return nil
}

// checkRoundTrip holds what ReadUSD read back to the scene it was exported from: triangles per material within 1e-5 m, material factors and map names, and node world transforms.
func checkRoundTrip(t *testing.T, src, got *scenemodel.Built, rep Report, texPrefix string) {
	t.Helper()
	want := trianglesByMaterial(src)
	have := trianglesByMaterial(got)
	for name, w := range want {
		h := have[name]
		if len(h) != len(w) {
			t.Fatalf("material %s: %d corners, want %d", name, len(h), len(w))
		}
		for i := range w {
			if !near(h[i], w[i], 1e-5) {
				t.Fatalf("material %s corner %d at %v, want %v", name, i, h[i], w[i])
			}
		}
	}
	if rep.Triangles != 5 {
		t.Errorf("report %d triangles, want 5", rep.Triangles)
	}
	for _, n := range []string{"body", "arm"} {
		a, b := findNode(src, n), findNode(got, n)
		if b == nil {
			t.Fatalf("no node %s in the import", n)
		}
		if !a.WorldMatrix().ApproxEqual(b.WorldMatrix(), 1e-5) {
			t.Errorf("node %s world\n%v\nwant\n%v", n, b.WorldMatrix(), a.WorldMatrix())
		}
	}
	p := materialByName(got, "painted")
	m := materialByName(got, "metal")
	if p == nil || m == nil {
		t.Fatalf("materials painted %v and metal %v", p, m)
	}
	if p.BaseColor != (math3d.Vec4{X: 0.9, Y: 0.4, Z: 0.2, W: 1}) || p.Metallic != 0.25 || p.Roughness != 0.6 || math.Abs(float64(p.NormalScale-0.8)) > 1e-6 {
		t.Errorf("painted: base %v metallic %v roughness %v normal scale %v", p.BaseColor, p.Metallic, p.Roughness, p.NormalScale)
	}
	for slot, tex := range map[string]*scenemodel.Texture{"baseColor": p.BaseColorTexture, "metallicRoughness": p.MetallicRoughnessTexture, "normal": p.NormalTexture} {
		if want := texPrefix + "painted_" + slot + ".png"; tex == nil || tex.Name != want || tex.Image == nil {
			t.Errorf("painted %s map %v, want %s", slot, tex, want)
		}
	}
	if m.BaseColor != (math3d.Vec4{X: 0.2, Y: 0.3, Z: 0.9, W: 1}) || m.Metallic != 1 || m.Roughness != 0.15 || m.BaseColorTexture != nil {
		t.Errorf("metal: base %v metallic %v roughness %v map %v", m.BaseColor, m.Metallic, m.Roughness, m.BaseColorTexture)
	}
	// The box face's UVs come back as glTF wrote them.
	for _, d := range got.Drawables {
		for _, pt := range d.Parts {
			if pt.Material.Name != "painted" {
				continue
			}
			for i, uv := range pt.Mesh.UVs {
				pos := pt.Mesh.Positions[i]
				if want := (math3d.Vec2{X: pos.X + 0.5, Y: 0.5 - pos.Y}); uv.Sub(want).Len() > 1e-6 {
					t.Errorf("painted vertex %v UV %v, want %v", pos, uv, want)
				}
			}
		}
	}
	if rep.UnitScale != 1 || rep.Up != "+y" || rep.Materials != 2 || rep.Textures != 3 {
		t.Errorf("report %+v", rep)
	}
}

func TestReadUSDRoundTrip(t *testing.T) {
	src := roundTripScene()
	layer, files, tris, err := sceneexportcamera.EncodeUSDA(src, sceneexportsolid.SolidOptions{Sidecar: "model"})
	if err != nil || tris != 5 {
		t.Fatalf("export: %v, %d triangles", err, tris)
	}
	fsys := fstest.MapFS{"art/model.usda": {Data: layer}}
	for _, f := range files {
		fsys["art/"+f.Name] = &fstest.MapFile{Data: f.Data}
	}
	got, _, rep, err := ReadUSD(fsys, "art/model.usda")
	if err != nil {
		t.Fatal(err)
	}
	checkRoundTrip(t, src, got, rep, "art/model_")
	if len(rep.Dropped) != 0 {
		t.Errorf("dropped %+v from Kiln's own export", rep.Dropped)
	}

	// The same stage split into geometry and material sublayers composes to the same scene.
	layer, files, _, err = sceneexportcamera.EncodeUSDA(src, sceneexportsolid.SolidOptions{Sidecar: "model", USDLayers: []string{sceneexportusd.USDLayerGeometry, sceneexportusd.USDLayerMaterials}})
	if err != nil {
		t.Fatal(err)
	}
	split := fstest.MapFS{"model.usda": {Data: layer}}
	for _, f := range files {
		split[f.Name] = &fstest.MapFile{Data: f.Data}
	}
	got, _, rep, err = ReadUSD(split, "model.usda")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Layers) != 3 {
		t.Errorf("layers %v, want the root and two sublayers", rep.Layers)
	}
	checkRoundTrip(t, src, got, rep, "model_")

	// And packaged as a .usdz.
	z, _, err := sceneexportcamera.EncodeUSDZ(src, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, _, rep, err = ReadUSD(fstest.MapFS{"m.usdz": {Data: z}}, "m.usdz")
	if err != nil {
		t.Fatal(err)
	}
	checkRoundTrip(t, src, got, rep, "textures/")

	// The conversion is deterministic.
	a, _, err := ConvertUSD(fsys, "art/model.usda")
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := ConvertUSD(fsys, "art/model.usda")
	if err != nil || !bytes.Equal(a, b) {
		t.Errorf("two conversions differ (%v)", err)
	}
}

// zUpStage is a hand-written stage in centimetres with Z up: a concave hexagon and a quad with indexed face-varying UVs, two GeomSubsets, a mesh referenced from a layer in a subdirectory, a payload, a variant set and arcs and prims the reader leaves out.
const zUpStage = `#usda 1.0
(
    defaultPrim = "World"
    metersPerUnit = 0.01
    upAxis = "Z"
)

def Xform "World"
{
    double3 xformOp:translate = (100, 0, 50)
    float3 xformOp:rotateXYZ = (0, 0, 90)
    uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:rotateXYZ"]

    def Mesh "shape" (
        prepend apiSchemas = ["MaterialBindingAPI"]
    )
    {
        int[] faceVertexCounts = [6, 4]
        int[] faceVertexIndices = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9]
        point3f[] points = [(0, 0, 0), (200, 0, 0), (200, 100, 0), (100, 100, 0), (100, 200, 0), (0, 200, 0), (300, 0, 0), (400, 0, 0), (400, 100, 0), (300, 100, 0)]
        texCoord2f[] primvars:st = [(0, 0), (1, 0), (1, 1), (0, 1)] (
            interpolation = "faceVarying"
        )
        int[] primvars:st:indices = [0, 1, 2, 2, 3, 3, 0, 1, 2, 3]
        rel material:binding = </World/Looks/Red>
        uniform token subdivisionScheme = "none"

        def GeomSubset "second" (
            prepend apiSchemas = ["MaterialBindingAPI"]
        )
        {
            uniform token elementType = "face"
            uniform token familyName = "materialBind"
            int[] indices = [1]
            rel material:binding = </World/Looks/Glow>
        }
    }

    def "prop" (
        prepend references = @props/crate.usda@</Crate>
    )
    {
        double3 xformOp:translate = (0, 0, 10)
        uniform token[] xformOpOrder = ["xformOp:translate"]
    }

    def "loaded" (
        payload = @props/crate.usda@
        variants = {
            string size = "big"
        }
        prepend variantSets = "size"
    )
    {
        variantSet "size" = {
            "big" {
                float3 xformOp:scale = (2, 2, 2)
                uniform token[] xformOpOrder = ["xformOp:scale"]
            }
            "small" {
                float3 xformOp:scale = (0.5, 0.5, 0.5)
                uniform token[] xformOpOrder = ["xformOp:scale"]
            }
        }
    }

    def Xform "hidden" (
        inherits = </_class_thing>
    )
    {
        token visibility = "invisible"
    }

    def Skeleton "Rig"
    {
    }

    def Scope "Looks"
    {
        def Material "Red"
        {
            token outputs:surface.connect = </World/Looks/Red/Surface.outputs:surface>
            def Shader "Surface"
            {
                uniform token info:id = "UsdPreviewSurface"
                color3f inputs:diffuseColor = (1, 0, 0)
                float inputs:roughness = 0.3
                float inputs:metallic = 0
                float inputs:opacity = 0.5
                token outputs:surface
            }
        }
        def Material "Glow"
        {
            color3f inputs:tint = (0, 0.5, 1)
            token outputs:surface.connect = </World/Looks/Glow/Surface.outputs:surface>
            def Shader "Surface"
            {
                uniform token info:id = "UsdPreviewSurface"
                color3f inputs:diffuseColor.connect = </World/Looks/Glow.inputs:tint>
                color3f inputs:emissiveColor = (2, 1, 0)
                token outputs:surface
            }
        }
    }
}
`

const crateLayer = `#usda 1.0
(
    defaultPrim = "Crate"
    metersPerUnit = 0.01
    upAxis = "Z"
)

def Xform "Crate" (
    kind = "component"
)
{
    def Mesh "box" (
        prepend apiSchemas = ["MaterialBindingAPI"]
    )
    {
        int[] faceVertexCounts = [3]
        int[] faceVertexIndices = [0, 1, 2]
        point3f[] points = [(0, 0, 0), (10, 0, 0), (0, 10, 0)]
        uniform token orientation = "leftHanded"
        rel material:binding = </Crate/Wood>
    }
    def Material "Wood"
    {
        token outputs:surface.connect = </Crate/Wood/S.outputs:surface>
        def Shader "S"
        {
            uniform token info:id = "UsdPreviewSurface"
            color3f inputs:diffuseColor = (0.5, 0.25, 0)
            token outputs:surface
        }
    }
}
`

func dropKinds(rep Report) []string {
	var out []string
	for _, d := range rep.Dropped {
		out = append(out, d.Kind)
	}
	return out
}

func TestReadUSDHandWritten(t *testing.T) {
	fsys := fstest.MapFS{"scene.usda": {Data: []byte(zUpStage)}, "props/crate.usda": {Data: []byte(crateLayer)}}
	b, _, rep, err := ReadUSD(fsys, "scene.usda")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Up != "+z" || rep.UnitScale != 0.01 {
		t.Errorf("up %s unit %v, want +z and 0.01", rep.Up, rep.UnitScale)
	}
	// The hexagon (area 3 m² once in metres) gives 4 triangles, the quad 2, each crate a triangle.
	if rep.Triangles != 4+2+1+1 || rep.Polygons != 2+1+1 {
		t.Errorf("%d triangles from %d polygons, want 8 from 4", rep.Triangles, rep.Polygons)
	}
	kinds := dropKinds(rep)
	for _, k := range []string{"invisible", "skeleton"} {
		if !slices.Contains(kinds, k) {
			t.Errorf("dropped %v, want %s reported", kinds, k)
		}
	}
	for _, k := range []string{"inherits", "variant"} {
		if !slices.Contains(kinds, k) {
			t.Errorf("dropped %v, want the %s arc reported", kinds, k)
		}
	}
	red, glow := materialByName(b, "Red"), materialByName(b, "Glow")
	if red == nil || glow == nil {
		t.Fatalf("materials Red %v Glow %v", red, glow)
	}
	if red.BaseColor != (math3d.Vec4{X: 1, W: 0.5}) || red.AlphaMode != render3d.AlphaBlend || red.Roughness != 0.3 {
		t.Errorf("Red %v alpha %v roughness %v", red.BaseColor, red.AlphaMode, red.Roughness)
	}
	if glow.BaseColor != (math3d.Vec4{Y: 0.5, Z: 1, W: 1}) || glow.Emissive != (math3d.Vec3{X: 2, Y: 1}) {
		t.Errorf("Glow base %v emissive %v, want the interface tint and its emission", glow.BaseColor, glow.Emissive)
	}
	// In the file, (x, y, z) cm → glTF (x, z, -y) m. World turns 90° about the file's Z, then moves by (100, 0, 50) cm: the quad's corner (400, 0, 0) lands at (100, 400, 50) cm, glTF (1, 0.5, -4).
	tris := trianglesByMaterial(b)
	found := false
	for _, p := range tris["Glow"] {
		found = found || near(p, math3d.Vec3{X: 1, Y: 0.5, Z: -4}, 1e-5)
	}
	if !found {
		t.Errorf("Glow corners %v, want one at (1, 0.5, -4)", tris["Glow"])
	}
	area := 0.0
	for i := 0; i+2 < len(tris["Red"]); i += 3 {
		a, b, c := tris["Red"][i], tris["Red"][i+1], tris["Red"][i+2]
		n := b.Sub(a).Cross(c.Sub(a))
		area += float64(n.Len()) / 2
		// The file's +Z face normal becomes glTF's +Y.
		if n.Y <= 0 {
			t.Errorf("hexagon triangle %v %v %v faces %v, want +Y", a, b, c, n)
		}
	}
	if math.Abs(area-3) > 1e-4 {
		t.Errorf("hexagon area %v m², want 3", area)
	}
	// The referenced crate keeps its own material and its left-handed face faces up once rewound; the payload's variant scales it by 2.
	wood := tris["Wood"]
	if len(wood) != 6 {
		t.Fatalf("Wood corners %v, want two crates", wood)
	}
	for i := 0; i < 6; i += 3 {
		n := wood[i+1].Sub(wood[i]).Cross(wood[i+2].Sub(wood[i]))
		if n.Y >= 0 {
			t.Errorf("crate triangle faces %v; leftHanded faces wind clockwise, so the file's +Z side is the back", n)
		}
	}
	loaded := findNode(b, "loaded")
	if loaded == nil || loaded.Local.Scale != (math3d.Vec3{X: 2, Y: 2, Z: 2}) {
		t.Errorf("loaded node %v, want the big variant's scale", loaded)
	}
	if n := findNode(b, "prop"); n == nil || len(n.Children()) != 1 || n.Children()[0].Name != "box" {
		t.Errorf("prop %v, want the referenced crate's box under it", n)
	}
	var uvs []math3d.Vec2
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "Glow" {
				uvs = p.Mesh.UVs
			}
		}
	}
	if len(uvs) != 4 || !slices.Contains(uvs, math3d.Vec2{X: 1, Y: 0}) || !slices.Contains(uvs, math3d.Vec2{X: 0, Y: 0}) {
		t.Errorf("quad UVs %v, want the indexed face-varying st flipped", uvs)
	}
}

func TestReadUSDRefuses(t *testing.T) {
	cases := map[string]struct {
		files fstest.MapFS
		want  string
	}{
		"crate":         {fstest.MapFS{"a.usd": {Data: []byte("PXR-USDC\x00\x00\x00\x00")}}, "not supported yet"},
		"usdz crate":    {fstest.MapFS{"a.usdz": {Data: usdzOf(t, "scene.usdc", []byte("PXR-USDC"))}}, "not supported yet"},
		"no mesh":       {fstest.MapFS{"a.usda": {Data: []byte("#usda 1.0\ndef Xform \"x\"\n{\n}\n")}}, "no triangles"},
		"unterminated":  {fstest.MapFS{"a.usda": {Data: []byte("#usda 1.0\ndef Xform \"x\"\n{\n")}}, "not closed"},
		"cycle":         {fstest.MapFS{"a.usda": {Data: []byte("#usda 1.0\n(\n subLayers = [@a.usda@]\n)\n")}}, "reaches itself"},
		"not usd":       {fstest.MapFS{"a.usda": {Data: []byte("hello")}}, "not a USD text layer"},
		"outside":       {fstest.MapFS{"a.usda": {Data: []byte("#usda 1.0\ndef \"x\" (\n references = @../b.usda@\n)\n{\n}\n")}}, "no triangles"},
		"bad attribute": {fstest.MapFS{"a.usda": {Data: []byte("#usda 1.0\ndef Mesh \"x\"\n{\n point3f[] points = [(0, 0, 0), (1, 0]\n}\n")}}, "want"},
	}
	for name, c := range cases {
		names := []string{}
		for n := range c.files {
			names = append(names, n)
		}
		_, _, _, err := ReadUSD(c.files, names[0])
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error saying %q", name, err, c.want)
		}
		if name == "crate" && !errors.Is(err, usdread.ErrCrate) {
			t.Errorf("crate: %v is not ErrCrate", err)
		}
	}
	// Every truncation and corruption of a real layer fails cleanly or reads; none may panic.
	src := roundTripScene()
	layer, _, _, err := sceneexportcamera.EncodeUSDA(src, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(layer); n += 97 {
		_, _, _, _ = ReadUSD(fstest.MapFS{"a.usda": {Data: layer[:n]}}, "a.usda")
	}
	rng := rand.New(rand.NewPCG(5, 6))
	for range 200 {
		bad := bytes.Clone(layer)
		for range 1 + rng.IntN(4) {
			const junk = "()[]{}=,:;\"@<>#0x-."
			bad[10+rng.IntN(len(bad)-10)] = junk[rng.IntN(len(junk))]
		}
		_, _, _, _ = ReadUSD(fstest.MapFS{"a.usda": {Data: bad}}, "a.usda")
	}
}

// TestReadUSDReferenceCycles holds that a prim referencing itself or an ancestor in its own layer is reported and composed once instead of copying itself in without end.
func TestReadUSDReferenceCycles(t *testing.T) {
	const tri = "  def Mesh \"m\"\n  {\n   int[] faceVertexCounts = [3]\n   int[] faceVertexIndices = [0, 1, 2]\n   point3f[] points = [(0, 0, 0), (1, 0, 0), (0, 1, 0)]\n  }\n"
	layers := map[string]string{
		"self":     "#usda 1.0\ndef Xform \"a\" (\n references = </a>\n)\n{\n" + tri + "}\n",
		"ancestor": "#usda 1.0\ndef Xform \"a\"\n{\n" + tri + " def Xform \"b\" (\n  references = </a>\n )\n {\n }\n}\n",
		"mutual":   "#usda 1.0\ndef Xform \"a\" (\n references = </b>\n)\n{\n" + tri + "}\ndef Xform \"b\" (\n references = </a>\n)\n{\n}\n",
	}
	for name, layer := range layers {
		_, _, rep, err := ReadUSD(fstest.MapFS{"a.usda": {Data: []byte(layer)}}, "a.usda")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !slices.ContainsFunc(rep.Dropped, func(d Drop) bool { return strings.Contains(d.Detail, "reaches itself") }) {
			t.Errorf("%s: drops %v, want the cycle reported", name, rep.Dropped)
		}
		if rep.Triangles == 0 || rep.Triangles > 4 {
			t.Errorf("%s: %d triangles, want the mesh composed a bounded number of times", name, rep.Triangles)
		}
	}
}

func usdzOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	z, err := sceneexportusd.PackUSDZ([]sceneexportmesh.MeshFile{{Name: name, Data: data}})
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func FuzzReadUSDA(f *testing.F) {
	layer, _, _, err := sceneexportcamera.EncodeUSDA(roundTripScene(), sceneexportsolid.SolidOptions{})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(layer)
	f.Add([]byte(zUpStage))
	f.Add([]byte(skelStage))
	skinned, clip := skinnedScene()
	if layer, _, _, err = sceneexportcamera.EncodeUSDA(skinned, sceneexportsolid.SolidOptions{Animation: clip, FPS: 30}); err != nil {
		f.Fatal(err)
	}
	f.Add(layer)
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _, _ = ReadUSD(fstest.MapFS{"a.usda": {Data: data}, "props/crate.usda": {Data: []byte(crateLayer)}}, "a.usda")
	})
}

// checkUVSets holds got, a unit square whose UV set k is k times its place, to a material that reads its base colour at base times the place and its normal map at norm times it.
func checkUVSets(t *testing.T, what string, d *scenemodel.Drawable, base, norm float32) {
	t.Helper()
	p := &d.Parts[0]
	if p.Material.BaseColorTexture == nil || p.Material.NormalTexture == nil {
		t.Fatalf("%s: base colour map %v, normal map %v", what, p.Material.BaseColorTexture, p.Material.NormalTexture)
	}
	for v, pos := range p.Mesh.Positions {
		for s, k := range map[sceneuvsets.Map]float32{sceneuvsets.BaseColor: base, sceneuvsets.Normal: norm} {
			if got, want := sceneuvsets.Of(&p.Mesh, &p.Material, s)[v], (math3d.Vec2{X: k * pos.X, Y: 1 - k*pos.Y}); got.Sub(want).Len() > 1e-5 {
				t.Errorf("%s: vertex %v reads the %s map at %v, want %v", what, pos, s, got, want)
			}
		}
	}
}

// A mesh keeps the UV primvars its material's maps name, up to two, and a material drawn on a mesh that has them in another order becomes another.
func TestReadUSDUVSets(t *testing.T) {
	mesh := func(name string, sets ...string) string {
		out := `
    def Mesh "` + name + `" (
        prepend apiSchemas = ["MaterialBindingAPI"]
    )
    {
        int[] faceVertexCounts = [4]
        int[] faceVertexIndices = [0, 1, 2, 3]
        point3f[] points = [(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0)]
        uniform token subdivisionScheme = "none"
        rel material:binding = </Root/Skin>
`
		for _, s := range sets {
			k := map[string]string{"st": "1", "st1": "2", "st2": "3"}[s]
			out += "        texCoord2f[] primvars:" + s + " = [(0, 0), (" + k + ", 0), (" + k + ", " + k + "), (0, " + k + ")] (\n            interpolation = \"vertex\"\n        )\n"
		}
		return out + "    }\n"
	}
	texture := func(name, set string) string {
		return `
        def Shader "` + name + `Reader"
        {
            uniform token info:id = "UsdPrimvarReader_float2"
            string inputs:varname = "` + set + `"
            float2 outputs:result
        }
        def Shader "` + name + `"
        {
            uniform token info:id = "UsdUVTexture"
            asset inputs:file = @m.png@
            float2 inputs:st.connect = </Root/Skin/` + name + `Reader.outputs:result>
            float3 outputs:rgb
        }
`
	}
	layer := `#usda 1.0
(
    defaultPrim = "Root"
    metersPerUnit = 1
    upAxis = "Y"
)
def Xform "Root"
{` + mesh("Two", "st", "st1") + mesh("Swapped", "st1", "st") + mesh("Three", "st2", "st", "st1") + `
    def Material "Skin"
    {
        token outputs:surface.connect = </Root/Skin/Surface.outputs:surface>
        def Shader "Surface"
        {
            uniform token info:id = "UsdPreviewSurface"
            color3f inputs:diffuseColor.connect = </Root/Skin/Color.outputs:rgb>
            normal3f inputs:normal.connect = </Root/Skin/Bump.outputs:rgb>
            token outputs:surface
        }` + texture("Color", "st") + texture("Bump", "st1") + `    }
}
`
	b, _, rep, err := ReadUSD(fstest.MapFS{"m.usda": {Data: []byte(layer)}, "m.png": {Data: pngBytes(t, color.NRGBA{200, 100, 50, 255})}}, "m.usda")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Two", "Swapped", "Three"} {
		checkUVSets(t, name, b.Drawables[i], 1, 2)
	}
	if a, c := b.Drawables[0].Parts[0].MaterialID, b.Drawables[2].Parts[0].MaterialID; a != c || a == b.Drawables[1].Parts[0].MaterialID {
		t.Errorf("materials %d, %d and %d", a, b.Drawables[1].Parts[0].MaterialID, c)
	}
	if got := dropKinds(rep); !slices.Equal(got, []string{"uv_set"}) {
		t.Errorf("reported %+v", rep.Dropped)
	}
}

// A Collada mesh keeps the TEXCOORD sets that its instance binds the semantics of its material's maps to, up to two.
func TestReadColladaUVSets(t *testing.T) {
	square := &collada.Mesh{Name: "square", UVSet: 0, Points: []int{0, 1, 2, 3}, Groups: []collada.Group{{Indices: []uint32{0, 1, 2, 0, 2, 3}}}}
	square.Positions = [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}}
	uvs := func(k float64) (out [][2]float64) {
		for _, p := range square.Positions {
			out = append(out, [2]float64{k * p[0], k * p[1]})
		}
		return out
	}
	square.UVs, square.MoreUVs = uvs(1), []collada.UVSet{{Set: 1, UVs: uvs(2)}, {Set: 4, UVs: uvs(3)}}
	skin := &collada.Material{Name: "Skin", BaseColor: [4]float64{1, 1, 1, 1}, Roughness: 1, BaseColorMap: &collada.Texture{File: "m.png", UVSet: "colour"}, NormalMap: &collada.Texture{File: "n.png", UVSet: "bump"}}
	turned := &collada.Material{Name: "Turned", BaseColor: [4]float64{1, 1, 1, 1}, Roughness: 1, BaseColorMap: &collada.Texture{File: "m.png", UVSet: "colour"},
		NormalMap: &collada.Texture{File: "n.png", UVSet: "bump", Placement: &collada.Placement{Scale: [2]float64{1, -1}, Rotation: 180, Offset: [2]float64{2, 0.5}}}}
	node := func(name string, mat, colour, bump int) *collada.Node {
		return &collada.Node{Name: name, Matrix: polymesh.Identity(), Instances: []*collada.Instance{{Mesh: square, Materials: []int{mat}, UVSets: []map[string]int{{"colour": colour, "bump": bump}}}}}
	}
	data, err := collada.Write(&collada.Scene{Meter: 1, UpAxis: "Y", Materials: []*collada.Material{skin, turned}, Roots: []*collada.Node{node("a", 0, 0, 1), node("b", 0, 4, 1), node("c", 1, 1, 0)}})
	if err != nil {
		t.Fatal(err)
	}
	png := pngBytes(t, color.NRGBA{200, 100, 50, 255})
	b, _, rep, err := ReadCollada(data, fstest.MapFS{"m.png": {Data: png}, "n.png": {Data: png}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	checkUVSets(t, "a", b.Drawables[0], 1, 2)
	checkUVSets(t, "b", b.Drawables[1], 3, 2)
	p := &b.Drawables[2].Parts[0]
	for v, pos := range p.Mesh.Positions {
		if got, want := sceneuvsets.Of(&p.Mesh, &p.Material, sceneuvsets.Normal)[v], (math3d.Vec2{X: 2 - pos.X, Y: 1 - (0.5 + pos.Y)}); got.Sub(want).Len() > 1e-5 {
			t.Errorf("vertex %v reads the turned normal map at %v, want %v", pos, got, want)
		}
	}
	if len(b.Drawables[0].Parts[0].Mesh.UV2s) != 4 || !slices.Contains(dropKinds(rep), "uv_set") {
		t.Errorf("second set %v, reported %+v", b.Drawables[0].Parts[0].Mesh.UV2s, rep.Dropped)
	}
}
