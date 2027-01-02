package renderpasses

import (
	"image"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestGBufferIsDrawnInOrder holds that drawing a mesh in bands on every processor gives each pixel what drawing its triangles one after another gives it: among them coincident ones, ones without normals and ones the camera stands in, behind a card with holes.
func TestGBufferIsDrawnInOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	soup := func(n int, size float32) render3d.Mesh {
		var m render3d.Mesh
		f := func(s float32) float32 { return s * (r.Float32() - .5) }
		for i := range n {
			c := math3d.Vec3{X: f(6), Y: f(6), Z: f(9)}
			for range 3 {
				m.Indices = append(m.Indices, uint32(len(m.Positions)))
				m.Positions = append(m.Positions, c.Add(math3d.Vec3{X: f(size), Y: f(size), Z: f(size)}))
				n := math3d.Vec3{X: f(1), Y: f(1), Z: f(1)}
				if i%7 == 0 {
					n = math3d.Vec3{}
				}
				m.Normals = append(m.Normals, n)
				m.UVs, m.UV2s = append(m.UVs, math3d.Vec2{X: f(4), Y: f(4)}), append(m.UV2s, math3d.Vec2{X: f(4), Y: f(4)})
			}
			if i%5 == 0 {
				m.Indices = append(m.Indices, m.Indices[len(m.Indices)-3:]...)
			}
		}
		return m
	}
	tex := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range tex.Pix {
		tex.Pix[i] = uint8(r.UintN(256))
	}
	holed := scenemodel.Material{Name: "holed", BaseColor: math3d.Vec4{X: .9, Y: .8, Z: .7, W: 1}, BaseColorTexture: &scenemodel.Texture{Image: tex}, AlphaMode: render3d.AlphaMask, AlphaCutoff: .5}
	plain := scenemodel.Material{Name: "plain", BaseColor: math3d.Vec4{X: .2, Y: .5, Z: .7, W: 1}, Roughness: .4, EmissiveTexture: &scenemodel.Texture{Image: tex}, Emissive: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "soup", Node: scene3d.NewNode("soup"), Parts: []scenemodel.Part{{Mesh: soup(12000, .4), Material: plain}, {Mesh: soup(300, 3), Material: holed, MaterialID: 1}}}}}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: .3, Y: .2, Z: 2}, math3d.DegToRad(60), 1.5, .05, 50)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	const w, h = 150, 100
	region := image.Rect(10, 7, 140, 95)

	got := RenderGBuffer(b, cam, w, h, region)
	want := RenderGBuffer(&scenemodel.Built{}, cam, w, h, region)
	want.part = make([]uint32, len(want.Hit))
	for pi := range b.Drawables[0].Parts {
		part := &b.Drawables[0].Parts[pi]
		m, wm := b.Drawables[0].PosedMesh(pi)
		mvp, nMat := cam.ViewProj().Mul(wm), renderlookdev.LookdevNormalMatrix(wm)
		p := &gbPart{gbPartMaterial: gbPartMaterial{baseCol: part.Material.BaseColor, roughness: part.Material.Roughness, emissive: part.Material.Emissive, masked: pi == 1, cutoff: .5}, objID: 1, matID: part.MaterialID + 1, hasUV: true, objCol: rendercore.Rgba8(scenemodel.ObjectIDColor("soup")), matCol: MaterialIDColor(part.Material.Name)}
		if pi == 1 {
			p.baseTex = tex
		} else {
			p.emissiveTex = tex
		}
		want.parts = append(want.parts, p)
		for ti := 0; ti < len(m.Indices); ti += 3 {
			var tri [3]renderlookdev.ClipVertex
			for k := range tri {
				i := m.Indices[ti+k]
				tri[k] = renderlookdev.ClipVertex{Clip: mvp.MulVec4(m.Positions[i].Vec4(1)), Pos: wm.TransformPoint(m.Positions[i]), Uv: m.UVs[i]}
			}
			face, ok := renderlookdev.TriNormal(tri[0].Pos, tri[1].Pos, tri[2].Pos)
			if !ok {
				continue
			}
			for k := range tri {
				if tri[k].Norm = face.Norm(); m.Normals[m.Indices[ti+k]] != (math3d.Vec3{}) {
					tri[k].Norm = renderlookdev.MulNormMat(nMat, m.Normals[m.Indices[ti+k]]).Norm()
				}
			}
			poly := renderlookdev.ClipNearPlaneVerts(tri, 1e-4)
			for k := 1; k+1 < len(poly); k++ {
				want.rasterizeTri(cam.ViewMatrix(), w, h, float32(region.Min.X), float32(region.Min.Y), &poly[0], &poly[k], &poly[k+1], p, uint32(pi+1), 0, want.H)
			}
		}
	}
	want.shade(0, len(want.Hit))
	want.part, want.parts = nil, nil

	hits := [3]int{}
	for i := range want.Hit {
		hits[want.MatID[i]]++
	}
	if min(hits[1], hits[2]) < 100 {
		t.Fatalf("%v pixels of nothing and of each part: the picture tests too little", hits)
	}
	same := func(what string, got, want *GBuffer) {
		g, w := reflect.ValueOf(*got), reflect.ValueOf(*want)
		for i := range g.NumField() {
			if f := g.Type().Field(i); f.IsExported() && !reflect.DeepEqual(g.Field(i).Interface(), w.Field(i).Interface()) {
				t.Errorf("%s: %s differs", what, f.Name)
			}
		}
	}
	same("in bands", got, want)
	shape := renderShape(b, cam, w, h, region)
	same("the shape alone", shape, &GBuffer{W: want.W, H: want.H, Depth: want.Depth, ViewZ: want.ViewZ, Pos: want.Pos, Normal: want.Normal, Hit: want.Hit})
}
