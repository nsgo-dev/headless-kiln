package render

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/ktx2"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/game/pkg/world3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

func TestFastPreviewNearClip(t *testing.T) {
	for _, w := range []float32{-1, .1, 1} {
		tri := [3]fpClipVert{{clipW: w, clipZ: -1}, {clipW: 3, clipZ: 1, u: 1}, {clipW: 3, clipZ: 1, u: 1}}
		var out [4]fpClipVert
		if n := clipNearFast(tri, &out); n != 4 {
			t.Fatalf("w=%g: got %d vertices", w, n)
		}
		for _, i := range []int{0, 3} {
			v := out[i]
			if v.clipZ != 0 || v.clipW != (w+3)/2 || v.u != .5 {
				t.Fatalf("w=%g: bad intersection %+v", w, v)
			}
		}
	}
}

// The lower half of the viewport sees the plane, even though its back edge lies behind the eye.
func TestFastPreviewNearClipCoverage(t *testing.T) {
	mesh := render3d.Mesh{Positions: []math3d.Vec3{{X: -52, Z: -102}, {X: 52, Z: -102}, {X: 52, Z: 2}, {X: -52, Z: 2}}, Indices: []uint32{0, 2, 1, 0, 3, 2}}
	b := makeBuiltSceneFromMesh(mesh, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, W: 1}, DoubleSided: true})
	// A submerged green quad should never show through the red surface.
	bed := render3d.Mesh{Positions: []math3d.Vec3{{X: -42, Y: -.4, Z: -49}, {X: 42, Y: -.4, Z: -49}, {X: 42, Y: -.4, Z: -5}, {X: -42, Y: -.4, Z: -5}}, Indices: mesh.Indices}
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, scenemodel.Part{Mesh: bed, MeshID: 2, MaterialID: 2, Material: scenemodel.Material{BaseColor: math3d.Vec4{Y: 1, W: 1}, DoubleSided: true}})
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Y: 6}, math.Pi/4, 16.0/9, .15, 380)
	cam.LookAt(math3d.Vec3{X: -2, Z: -38}, math3d.Vec3{Y: 1})
	img, _, err := FastPreview(b, cam, FastPreviewOptions{W: 320, H: 180, Shading: ShadingUnlit, Transparent: true})
	if err != nil {
		t.Fatal(err)
	}
	for y := img.Bounds().Dy() / 2; y < img.Bounds().Dy(); y++ {
		for x := range img.Bounds().Dx() {
			if c := img.RGBAAt(x, y); c.A != 255 || c.G >= c.R {
				t.Fatalf("gap at %d,%d", x, y)
			}
		}
	}
}

// makeTestSphereMesh builds an indexed UV sphere with normals, UVs, and tangents.
// Total triangles = 2 * uSegs * vSegs.
func makeTestSphereMesh(uSegs, vSegs int, radius float32) render3d.Mesh {
	numVerts := (uSegs + 1) * (vSegs + 1)
	positions := make([]math3d.Vec3, 0, numVerts)
	normals := make([]math3d.Vec3, 0, numVerts)
	uvs := make([]math3d.Vec2, 0, numVerts)
	tangents := make([]math3d.Vec4, 0, numVerts)

	for iv := 0; iv <= vSegs; iv++ {
		v := float64(iv) / float64(vSegs)
		theta := v * math.Pi
		sinT, cosT := math.Sin(theta), math.Cos(theta)
		for iu := 0; iu <= uSegs; iu++ {
			u := float64(iu) / float64(uSegs)
			phi := u * 2 * math.Pi
			sinP, cosP := math.Sin(phi), math.Cos(phi)

			nx := float32(sinT * cosP)
			ny := float32(cosT)
			nz := float32(sinT * sinP)
			positions = append(positions, math3d.Vec3{X: nx * radius, Y: ny * radius, Z: nz * radius})
			normals = append(normals, math3d.Vec3{X: nx, Y: ny, Z: nz})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			tangents = append(tangents, math3d.Vec4{X: float32(-sinP), Y: 0, Z: float32(cosP), W: 1})
		}
	}

	indices := make([]uint32, 0, uSegs*vSegs*6)
	stride := uSegs + 1
	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			a := uint32(iv*stride + iu)
			b := uint32((iv+1)*stride + iu)
			c := uint32((iv+1)*stride + iu + 1)
			d := uint32(iv*stride + iu + 1)
			// CCW outward winding
			indices = append(indices, a, d, b, b, d, c)
		}
	}

	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Tangents:  tangents,
		Indices:   indices,
	}
}

func makeBuiltSceneFromMesh(mesh render3d.Mesh, mat scenemodel.Material) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("obj")
	_ = root.AddChild(n)
	part := scenemodel.Part{
		Mesh:     mesh,
		Material: mat,
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: "obj",
		Parts:  []scenemodel.Part{part},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"obj": n},
		Drawables: []*scenemodel.Drawable{d},
	}
}

func makeTestCamera(ortho bool, aspect float32) *scene3d.Camera {
	var cam *scene3d.Camera
	if ortho {
		cam = scene3d.NewOrthographicCamera(math3d.Vec3{X: 0, Y: 0.4, Z: 3.5}, 2.6, aspect, 0.1, 20)
	} else {
		cam = scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0.4, Z: 3.5}, 40*math.Pi/180, aspect, 0.1, 20)
	}
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	return cam
}

func TestFastPreviewDeterminism(t *testing.T) {
	// 20,000-triangle sphere to exercise parallel vertex transform, chunk binning, and tile rasterization.
	mesh := makeTestSphereMesh(100, 100, 1.0)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.7, Y: 0.4, Z: 0.25, W: 1}}
	b := makeBuiltSceneFromMesh(mesh, mat)
	cam := makeTestCamera(false, 16.0/9.0)

	img1, st1, err := FastPreview(b, cam, FastPreviewOptions{W: 240, H: 135, Shading: ShadingMatcap, Matcap: MatcapClay, Workers: 1})
	if err != nil {
		t.Fatalf("FastPreview(workers=1): %v", err)
	}
	h1 := PixelHash(img1)
	if st1.Triangles != 20000 {
		t.Fatalf("triangles = %d, want 20000", st1.Triangles)
	}

	for _, w := range []int{2, 4, 8, 8} {
		imgN, _, err := FastPreview(b, cam, FastPreviewOptions{W: 240, H: 135, Shading: ShadingMatcap, Matcap: MatcapClay, Workers: w})
		if err != nil {
			t.Fatalf("FastPreview(workers=%d): %v", w, err)
		}
		hN := PixelHash(imgN)
		if hN != h1 {
			t.Fatalf("FastPreview(workers=%d) hash %s != workers=1 hash %s", w, hN, h1)
		}
	}
}

func TestFastPreviewShadingModes(t *testing.T) {
	mesh := makeTestSphereMesh(32, 24, 1.0)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.2, Y: 0.65, Z: 0.85, W: 1}}
	b := makeBuiltSceneFromMesh(mesh, mat)
	cam := makeTestCamera(false, 4.0/3.0)

	modes := []struct {
		shading string
		matcap  string
	}{
		{ShadingLit, ""},
		{ShadingClay, ""},
		{ShadingMatcap, MatcapClay},
		{ShadingMatcap, MatcapPearl},
		{ShadingMatcap, MatcapChrome},
		{ShadingMatcap, MatcapNormal},
		{ShadingNormal, ""},
		{ShadingSilhouette, ""},
		{ShadingUnlit, ""},
		{ShadingDepth, ""},
	}
	seen := map[string]string{}
	for _, m := range modes {
		img, st, err := FastPreview(b, cam, FastPreviewOptions{
			W:       128,
			H:       96,
			Shading: m.shading,
			Matcap:  m.matcap,
		})
		if err != nil {
			t.Fatalf("mode %s/%s failed: %v", m.shading, m.matcap, err)
		}
		if st.Triangles == 0 || st.DrawCalls == 0 {
			t.Fatalf("mode %s/%s reported empty stats: %+v", m.shading, m.matcap, st)
		}
		h := PixelHash(img)
		key := m.shading + ":" + m.matcap
		if prev, dup := seen[h]; dup {
			t.Errorf("mode %s produced identical pixels to %s", key, prev)
		}
		seen[h] = key
	}
}

func TestFastPreviewProjectionsAndTransparent(t *testing.T) {
	mesh := makeTestSphereMesh(32, 24, 0.9)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}}
	b := makeBuiltSceneFromMesh(mesh, mat)

	perspCam := makeTestCamera(false, 1.0)
	orthoCam := makeTestCamera(true, 1.0)

	imgP, _, err := FastPreview(b, perspCam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingClay, Transparent: true})
	if err != nil {
		t.Fatalf("perspective transparent: %v", err)
	}
	imgO, _, err := FastPreview(b, orthoCam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingClay, Transparent: true})
	if err != nil {
		t.Fatalf("ortho transparent: %v", err)
	}
	if PixelHash(imgP) == PixelHash(imgO) {
		t.Fatal("perspective and orthographic projections produced identical pixels")
	}
	// Corner should be transparent background; center should be opaque sphere.
	if a := imgP.RGBAAt(0, 0).A; a != 0 {
		t.Errorf("transparent corner alpha = %d, want 0", a)
	}
	if a := imgP.RGBAAt(64, 64).A; a != 255 {
		t.Errorf("sphere center alpha = %d, want 255", a)
	}
	if a := imgO.RGBAAt(0, 0).A; a != 0 {
		t.Errorf("ortho transparent corner alpha = %d, want 0", a)
	}
	if a := imgO.RGBAAt(64, 64).A; a != 255 {
		t.Errorf("ortho sphere center alpha = %d, want 255", a)
	}
}

func TestFastPreviewNormalMapPerturbation(t *testing.T) {
	mesh := makeTestSphereMesh(24, 16, 1.0)
	matPlain := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}}
	bPlain := makeBuiltSceneFromMesh(mesh, matPlain)

	// Build a strong diagonal ripple tangent-space normal map.
	nmImg := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			nx := 0.5 + 0.45*math.Sin(float64(x+y)*0.5)
			ny := 0.5 + 0.45*math.Cos(float64(x-y)*0.5)
			nmImg.SetRGBA(x, y, color.RGBA{
				R: clampByte(nx * 255),
				G: clampByte(ny * 255),
				B: 220,
				A: 255,
			})
		}
	}
	matMapped := matPlain
	matMapped.NormalTexture = &scenemodel.Texture{Image: nmImg}
	matMapped.NormalScale = 1.0
	bMapped := makeBuiltSceneFromMesh(mesh, matMapped)

	cam := makeTestCamera(false, 1.0)
	imgPlain, _, err := FastPreview(bPlain, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingMatcap, Matcap: MatcapClay})
	if err != nil {
		t.Fatalf("plain: %v", err)
	}
	imgMapped, _, err := FastPreview(bMapped, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingMatcap, Matcap: MatcapClay})
	if err != nil {
		t.Fatalf("mapped: %v", err)
	}
	if PixelHash(imgPlain) == PixelHash(imgMapped) {
		t.Fatal("normal map had no visible effect in FastPreview")
	}
}

func TestFastPreviewSkinnedMesh(t *testing.T) {
	mesh := makeTestSphereMesh(24, 16, 0.7)
	nv := len(mesh.Positions)

	root := scene3d.NewNode("main")
	j0 := scene3d.NewNode("joint0")
	j1 := scene3d.NewNode("joint1")
	_ = root.AddChild(j0)
	_ = j0.AddChild(j1)
	j1.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 0.5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})

	inv0, _ := j0.WorldMatrix().Inverse()
	inv1, _ := j1.WorldMatrix().Inverse()

	skin := &scenemodel.Skin{
		Name:        "rig",
		Joints:      []*scene3d.Node{j0, j1},
		InverseBind: []math3d.Mat4{inv0, inv1},
		WorldSpace:  true,
	}
	joints := make([][4]uint16, nv)
	weights := make([]math3d.Vec4, nv)
	for i, p := range mesh.Positions {
		if p.Y > 0 {
			joints[i] = [4]uint16{1, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1}
		} else {
			joints[i] = [4]uint16{0, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1}
		}
	}

	objNode := scene3d.NewNode("skinned")
	_ = root.AddChild(objNode)
	d := &scenemodel.Drawable{
		Node:   objNode,
		Object: "skinned",
		Skin:   skin,
		Parts: []scenemodel.Part{{
			Mesh:     mesh,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1}},
			Skin:     &scenemodel.PartSkin{Joints: joints, Weights: weights},
		}},
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"skinned": objNode},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
	}

	cam := makeTestCamera(false, 1.0)
	imgRest, _, err := FastPreview(b, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingClay})
	if err != nil {
		t.Fatalf("rest pose: %v", err)
	}

	// Translate joint 1 to the right so the upper hemisphere visibly shifts.
	j1.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 0.7, Y: 0.5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	imgPosed, _, err := FastPreview(b, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingClay})
	if err != nil {
		t.Fatalf("posed: %v", err)
	}
	if PixelHash(imgRest) == PixelHash(imgPosed) {
		t.Fatal("posing skinned joint did not change FastPreview pixels")
	}
	// A posed mesh without a tangent frame still receives its projected normal map.
	tex := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	tex.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 128, B: 255, A: 255})
	part := &d.Parts[0]
	part.Mesh.UVs, part.Mesh.Tangents = nil, nil
	part.Material.Triplanar = true
	part.Material.NormalTexture = &scenemodel.Texture{Image: tex}
	normalHash := func(scale float32) string {
		part.Material.NormalScale = scale
		img, _, err := FastPreview(b, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingNormal})
		if err != nil {
			t.Fatal(err)
		}
		return PixelHash(img)
	}
	if normalHash(1) == normalHash(0) {
		t.Fatal("missing skinned triplanar normals")
	}

}

func TestFastPreviewCavityToggle(t *testing.T) {
	mesh := makeTestSphereMesh(32, 24, 1.0)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.75, Y: 0.75, Z: 0.75, W: 1}}
	b := makeBuiltSceneFromMesh(mesh, mat)
	cam := makeTestCamera(false, 1.0)

	on, off := true, false
	imgOn, _, err := FastPreview(b, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingClay, Cavity: &on})
	if err != nil {
		t.Fatalf("cavity on: %v", err)
	}
	imgOff, _, err := FastPreview(b, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingClay, Cavity: &off})
	if err != nil {
		t.Fatalf("cavity off: %v", err)
	}
	if PixelHash(imgOn) == PixelHash(imgOff) {
		t.Fatal("cavity toggle had no effect")
	}
}

func make200kTestScene() (*scenemodel.Built, *scene3d.Camera) {
	// 320 * 313 * 2 = 200,320 triangles.
	mesh := makeTestSphereMesh(320, 313, 1.0)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.72, Y: 0.58, Z: 0.45, W: 1}}
	b := makeBuiltSceneFromMesh(mesh, mat)
	cam := makeTestCamera(false, 480.0/270.0)
	return b, cam
}

// A receding tiled surface exercises magnification and oblique minification in the same frame.
func BenchmarkFastPreviewTiledAlbedo(b *testing.B) {
	tex := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			u := (x + y/16%2*16) % 32
			c := color.NRGBA{R: 186, G: 107, B: 72, A: 255}
			if (x+y/16%2*16)/32%2 == y/16%2 {
				c = color.NRGBA{R: 226, G: 165, B: 89, A: 255}
			}
			if u < 2 || y%16 < 2 {
				c = color.NRGBA{R: 45, G: 44, B: 51, A: 255}
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	m := render3d.Mesh{Positions: []math3d.Vec3{{X: -16, Z: 2}, {X: 16, Z: 2}, {X: 16, Z: -30}, {X: -16, Z: -30}}, UVs: []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2, 0, 2, 3}}
	for range 4 {
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
	}
	sc := makeBuiltSceneFromMesh(m, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: &scenemodel.Texture{Image: tex, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}, UVTransform: render3d.UVTransform{Scale: [2]float32{42, 42}}})
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 1.4, Z: 3}, .90, 1.8, .05, 60)
	cam.LookAt(math3d.Vec3{X: .87, Z: -.6}, math3d.Vec3{Y: 1})
	var cache TerrainTextureCache

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _, err := FastPreview(sc, cam, FastPreviewOptions{W: 720, H: 400, Shading: ShadingUnlit, Workers: 4, TerrainCache: &cache})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFastPreview200kMatcap(b *testing.B) {
	sc, cam := make200kTestScene()
	opts := FastPreviewOptions{W: 480, H: 270, Shading: ShadingMatcap, Matcap: MatcapClay}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, _, err := FastPreview(sc, cam, opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFastPreview200kLit(b *testing.B) {
	sc, cam := make200kTestScene()
	opts := FastPreviewOptions{W: 480, H: 270, Shading: ShadingLit}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, _, err := FastPreview(sc, cam, opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSessionRender200kLit(b *testing.B) {
	sc, cam := make200kTestScene()
	sess, err := NewSession(sc, Options{W: 480, H: 270, MSAA: 1, Shading: ShadingLit})
	if err != nil {
		b.Fatal(err)
	}
	defer sess.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, _, err := sess.Frame(cam); err != nil {
			b.Fatal(err)
		}
	}
}

func TestFastPreviewAlbedo(t *testing.T) {
	mesh := makeTestSphereMesh(24, 16, 0.8)
	for i := range mesh.UVs {
		mesh.UVs[i] = math3d.Vec2{X: 0.25, Y: 0.5}
	}
	tex := image.NewNRGBA(image.Rect(4, 7, 6, 8))
	tex.SetNRGBA(4, 7, color.NRGBA{R: 128, A: 255})
	tex.SetNRGBA(5, 7, color.NRGBA{G: 255, A: 255})
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 1, Z: 1, W: 1}, BaseColorTexture: &scenemodel.Texture{Image: tex}}
	b := makeBuiltSceneFromMesh(mesh, mat)
	p := &b.Drawables[0].Parts[0]
	p.VertexColors = make([]math3d.Vec4, len(mesh.Positions))
	for i := range p.VertexColors {
		p.VertexColors[i] = math3d.Vec4{X: 0.5, Y: 1, Z: 1, W: 1}
	}
	cam := makeTestCamera(false, 1)
	draw := func(mode string, workers int) *image.RGBA {
		t.Helper()
		img, _, err := FastPreview(b, cam, FastPreviewOptions{W: 96, H: 96, Shading: mode, Workers: workers})
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	if got, want := draw(ShadingUnlit, 1).RGBAAt(48, 48), linearToSRGB8(srgbToLinear(128.0/255)*0.25, 0, 0); got != want {
		t.Errorf("linear texture and factors: got %v want %v", got, want)
	}
	clay := draw(ShadingClay, 1)
	p.Material.UVTransform.Offset[0] = 0.5
	if got := draw(ShadingUnlit, 2).RGBAAt(48, 48); got != (color.RGBA{G: 255, A: 255}) {
		t.Errorf("UV offset: %v", got)
	}
	lit := draw(ShadingLit, 1)
	if c := lit.RGBAAt(48, 48); c.G <= c.R || c.G <= c.B {
		t.Errorf("lit albedo: %v", c)
	}
	if PixelHash(lit) != PixelHash(draw(ShadingLit, 4)) {
		t.Fatal("worker-dependent texture sampling")
	}
	p.Material.BaseColorTexture = nil
	if PixelHash(clay) != PixelHash(draw(ShadingClay, 2)) {
		t.Fatal("clay depends on the base map")
	}
}

func TestFastPreviewTintAndSky(t *testing.T) {
	b := makeBuiltSceneFromMesh(makeTestSphereMesh(16, 12, 0.65), scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	b.Drawables[0].Node.UserData = &sceneformat.ObjectDoc{Tint: "#00ff00"}
	cube, err := render3d.GradientSkyHDRCubemap([3]float32{0, 0, 1}, [3]float32{0, 0.5, 1}, [3]float32{1, 0, 0}, 16)
	if err != nil {
		t.Fatal(err)
	}
	b.Environment.SkyCubemap = cube
	b.Environment.ToneMap = render3d.DefaultToneMapOptions()
	cam := makeTestCamera(false, 1)
	opts := FastPreviewOptions{W: 96, H: 96, Shading: ShadingLit}
	draw := func() *image.RGBA {
		t.Helper()
		img, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	img := draw()
	if c := img.RGBAAt(48, 48); c.G <= c.R || c.G <= c.B {
		t.Fatalf("tint lost: %v", c)
	}
	if c := img.RGBAAt(0, 0); c.B <= c.R || c.B < 100 {
		t.Fatalf("sky lost: %v", c)
	}
	opts.Region = image.Rect(12, 8, 84, 84)
	if got := draw().RGBAAt(0, 0); got != img.RGBAAt(12, 8) {
		t.Fatalf("cropped sky changed: %v", got)
	}
	opts.Transparent = true
	if draw().RGBAAt(0, 0).A != 0 {
		t.Fatal("sky overwrote transparent background")
	}
}

func TestFastPreviewCutoutDepth(t *testing.T) {
	tex := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, W: 0.5}, AlphaMode: render3d.AlphaMask, AlphaCutoff: 0.5, BaseColorTexture: &scenemodel.Texture{Image: tex}}
	b := makeBuiltSceneFromMesh(makeTestSphereMesh(24, 16, 0.8), mat)
	d := b.Drawables[0]
	d.Parts = append(d.Parts, scenemodel.Part{Mesh: makeTestSphereMesh(24, 16, 0.6), Material: scenemodel.Material{BaseColor: math3d.Vec4{Z: 1, W: 1}}})
	draw := func() color.RGBA {
		t.Helper()
		img, _, err := FastPreview(b, makeTestCamera(false, 1), FastPreviewOptions{W: 96, H: 96, Shading: ShadingUnlit})
		if err != nil {
			t.Fatal(err)
		}
		return img.RGBAAt(48, 48)
	}
	if got := draw(); got.B != 255 {
		t.Errorf("hole hid the rear surface: %v", got)
	}
	tex.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	if got := draw(); got.R != 255 {
		t.Errorf("cutoff equality hid the front surface: %v", got)
	}
	d.Parts[0].VertexColors = make([]math3d.Vec4, len(d.Parts[0].Mesh.Positions))
	if got := draw(); got.B != 255 {
		t.Errorf("vertex transparency hid the rear surface: %v", got)
	}
}

func TestSessionAnime(t *testing.T) {
	b := makeBuiltSceneFromMesh(makeTestSphereMesh(24, 16, .8), scenemodel.Material{BaseColor: math3d.Vec4{X: .9, Y: .55, Z: .2, W: 1}})
	cam := makeTestCamera(false, 1)
	opts := Options{W: 96, H: 96, Device: DeviceAuto, Transparent: true, Shading: ShadingAnime}
	s, err := NewSession(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	img, st, err := s.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	if st.Device != DeviceCPU || img.RGBAAt(0, 0).A != 0 || img.RGBAAt(48, 48).A != 255 {
		t.Fatalf("unexpected coverage or device: %+v", st)
	}
	fast := FastPreviewOptions{W: 96, H: 96, Workers: 1, Transparent: true, Shading: ShadingAnime}
	preview, _, err := FastPreview(b, cam, fast)
	if err != nil || PixelHash(img) != PixelHash(preview) {
		t.Fatalf("session and preview differ: %v", err)
	}
	fast.Region = image.Rect(37, 39, 82, 79)
	fast.Workers = 4
	crop, _, err := FastPreview(b, cam, fast)
	if err != nil {
		t.Fatal(err)
	}
	for y := range crop.Rect.Dy() {
		for x := range crop.Rect.Dx() {
			if crop.RGBAAt(x, y) != img.RGBAAt(x+fast.Region.Min.X, y+fast.Region.Min.Y) {
				t.Fatalf("crop differs at %d,%d", x, y)
			}
		}
	}
	opts.Region = fast.Region
	opts.SS = 2
	ss, err := NewSession(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	aa, _, err := ss.Frame(cam)
	if err != nil || aa.Bounds() != crop.Bounds() {
		t.Fatalf("supersampled crop: %v", err)
	}
	opts.Format = FormatHDR
	if _, err := NewSession(b, opts); err == nil {
		t.Fatal("accepted HDR output")
	}
}

func TestAnimeMaterialKinds(t *testing.T) {
	b := makeBuiltSceneFromMesh(makeTestSphereMesh(24, 16, .8), scenemodel.Material{BaseColor: math3d.Vec4{X: .9, Y: .55, Z: .2, W: 1}})
	cam := makeTestCamera(true, 1)
	opts := FastPreviewOptions{W: 80, H: 80, Shading: ShadingAnime}
	doc := &sceneformat.ObjectDoc{Properties: map[string]any{}}
	d := b.Drawables[0]
	d.Node.Parent().UserData = doc
	hashes := map[string]string{}
	for _, kind := range []string{"gouache_arch", "gouache_ground", "gouache_foliage", "cel_subject", "luminous"} {
		doc.Properties["animeKind"] = kind
		img, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		hash := PixelHash(img)
		if first, found := hashes[hash]; found {
			t.Fatalf("%s looks identical to %s", kind, first)
		}
		hashes[hash] = kind
	}
	doc.Properties["animeKind"] = "typo"
	if _, _, err := FastPreview(b, cam, opts); err == nil {
		t.Fatal("accepted invalid animeKind")
	}
	opts.Shading = ShadingLit
	if _, _, err := FastPreview(b, cam, opts); err != nil {
		t.Fatal(err)
	}
}

func TestAnimeShadowCasters(t *testing.T) {
	b := makeBuiltSceneFromMesh(makeTestSphereMesh(24, 16, .8), scenemodel.Material{BaseColor: math3d.Vec4{W: 1}})
	cam := makeTestCamera(false, 1)
	light := render3d.DirectionalLight{Direction: math3d.Vec3{Y: -1}}
	d := b.Drawables[0]
	for _, mode := range []render3d.ShadowMode{render3d.ShadowOn, render3d.ShadowDoubleSided, render3d.ShadowOnly, render3d.ShadowOff} {
		d.Shadow = mode
		target, err := newAnimeShadow(b, cam, light, 2)
		if err != nil {
			t.Fatal(err)
		}
		if mode == render3d.ShadowOff {
			if target != nil {
				t.Fatal("disabled caster draws depth")
			}
			continue
		}
		if target == nil || render3d.EvaluateDirectionalShadow(math3d.Vec3{}, math3d.Vec3{Y: 1}, target.uniforms, target.grid) >= 1 {
			t.Fatalf("no shadow for %s", mode)
		}
	}
	d.Shadow = render3d.ShadowOn
	light.ShadowMask = 2
	if target, err := newAnimeShadow(b, cam, light, 1); err != nil || target != nil {
		t.Fatalf("excluded layer: %v", err)
	}
}

func TestFastPreviewTerrain(t *testing.T) {
	h := world3d.NewHeightmap(17, 17, .2, 1)
	h.Origin = math3d.Vec3{X: -1.6, Z: -1.6}
	ground := scene3d.NewNode("hill")
	ground.SetLocalBounds(h.Bounds())
	grass, path := render3d.DefaultTerrainLayer("grass"), render3d.DefaultTerrainLayer("path")
	grass.BaseColorFactor = [3]float32{0, 1, 0}
	path.BaseColorFactor = [3]float32{1, 0, 0}
	weights := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	weights.SetNRGBA(0, 0, color.NRGBA{R: 255})
	weights.SetNRGBA(1, 0, color.NRGBA{G: 255})
	tr := &scenemodel.Terrain{Node: ground, Object: "hill", Heightmap: h, Material: render3d.TerrainMaterial{Layers: []render3d.TerrainLayer{grass, path}, SplatMap0: weights}}
	tr.LOD = world3d.NewTerrainLOD(h, world3d.TerrainLODConfig{})
	b := &scenemodel.Built{TerrainList: []*scenemodel.Terrain{tr}, Terrains: map[string]*scenemodel.Terrain{"hill": tr}}
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Y: 4}, 3, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Z: -1})
	opts := FastPreviewOptions{W: 96, H: 96, Shading: ShadingUnlit, Workers: 1}
	img, _, err := FastPreview(b, cam, opts)
	if err != nil {
		t.Fatal(err)
	}
	if left, right := img.RGBAAt(10, 48), img.RGBAAt(85, 48); left.G < 240 || right.R < 240 || left.R > 10 || right.G > 10 {
		t.Fatalf("splat weights lost: %v %v", left, right)
	}
	for _, mode := range []string{ShadingAnime, ShadingLit, ShadingNormal, ShadingDepth, ShadingSilhouette} {
		opts.Shading = mode
		opts.Workers = 1
		a, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		opts.Workers = 4
		other, _, err := FastPreview(b, cam, opts)
		if err != nil || PixelHash(a) != PixelHash(other) {
			t.Fatalf("%s worker mismatch: %v", mode, err)
		}
	}
	if len(b.Drawables) != 0 {
		t.Fatal("preview modified scene drawables")
	}
	chunks := tr.LOD.Update(cam.Pos, nil)
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want one", len(chunks))
	}
	coord := chunks[0].Coord
	tr.LOD.SetChunkActive(coord, false)
	if _, _, err := FastPreview(b, cam, opts); err != ErrEmptyRender {
		t.Fatalf("inactive chunk: %v", err)
	}
	tr.LOD.SetChunkActive(coord, true)
	ground.SetVisible(false)
	if _, _, err := FastPreview(b, cam, opts); err != ErrEmptyRender {
		t.Fatalf("hidden terrain: %v", err)
	}
}

func TestFastPreviewTerrainLayerMaps(t *testing.T) {
	layers := make([]render3d.TerrainLayer, 5)
	for i := range layers {
		layers[i] = render3d.DefaultTerrainLayer("rock")
	}
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	tex.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	tex.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	layers[4].AlbedoImage = tex
	weights := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	weights.SetNRGBA(0, 0, color.NRGBA{R: 255})
	mat := render3d.TerrainMaterial{Layers: layers, SplatMap1: weights, Triplanar: render3d.DefaultTerrainTriplanar()}
	mat.Triplanar.Scale = 1
	terrain := newPreviewTerrain(mat, math3d.Mat4Identity(), nil)
	uv := math3d.Vec2{X: .25, Y: .5}
	pos := math3d.Vec3{Z: .75}
	flat := terrain.evaluate(uv, math3d.Vec3{Y: 1}, pos, terrainFootprint{})
	steep := terrain.evaluate(uv, math3d.Vec3{X: 1}, pos, terrainFootprint{})
	if flat.BaseColor.X < .99 || flat.BaseColor.Z > .01 || steep.BaseColor.X > .01 || steep.BaseColor.Z < .99 {
		t.Fatalf("fifth layer projections: flat %v, steep %v", flat.BaseColor, steep.BaseColor)
	}
}

func TestFastPreviewFoliage(t *testing.T) {
	h := world3d.NewHeightmap(17, 17, .25, 1)
	h.Origin = math3d.Vec3{X: -2, Z: -2}
	node := scene3d.NewNode("meadow")
	node.SetLocalBounds(h.Bounds())
	node.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 3}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	doc := &sceneformat.ObjectDoc{}
	node.UserData = doc
	leaf := scenemodel.FoliagePart{Part: scenemodel.Part{Mesh: makeTestSphereMesh(16, 10, .25), Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, W: 1}}}, LocalMatrix: math3d.Translate(math3d.Vec3{Y: 1.5})}
	spec := world3d.FoliageLayer{Instances: []world3d.FoliageInstanceDoc{{Position: [2]float32{.5, 0}, Scale: 2}}}
	layer := &scenemodel.TerrainFoliage{Field: world3d.Scatter(h, spec, math3d.AABB{}), Parts: []scenemodel.FoliagePart{leaf}}
	meadow := &scenemodel.Terrain{Node: node, Object: "meadow", Heightmap: h, Foliage: []*scenemodel.TerrainFoliage{layer}, Material: render3d.TerrainMaterial{Layers: []render3d.TerrainLayer{render3d.DefaultTerrainLayer("grass")}}}
	b := &scenemodel.Built{TerrainList: []*scenemodel.Terrain{meadow}, Terrains: map[string]*scenemodel.Terrain{"meadow": meadow}}
	// The ground is entirely outside this camera. Only the scaled crown is visible.
	center := math3d.Vec3{X: 3.5, Y: 3}
	cam := scene3d.NewOrthographicCamera(center.Add(math3d.Vec3{Z: 4}), 2, 1, .1, 10)
	cam.LookAt(center, math3d.Vec3Up())
	opts := FastPreviewOptions{W: 96, H: 96, Transparent: true, Shading: ShadingUnlit}
	img, _, err := FastPreview(b, cam, opts)
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(48, 48); c.R < 240 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("foliage inherited terrain material or wrong transform: %v", c)
	}
	light := render3d.DirectionalLight{Direction: math3d.Vec3{Y: -1}}
	target, err := newAnimeShadow(b, cam, light, 2)
	if err != nil || target == nil {
		t.Fatalf("missing shadow: %v", err)
	}
	if v := render3d.EvaluateDirectionalShadow(math3d.Vec3{X: 3.5}, math3d.Vec3Up(), target.uniforms, target.grid); v >= 1 {
		t.Fatal("crown outside shadow volume")
	}
	doc.CastShadow = sceneformat.CastShadowOff
	if target, err := newAnimeShadow(b, cam, light, 2); err != nil || target != nil {
		t.Fatalf("disabled shadows: %v", err)
	}
	doc.CastShadow = sceneformat.CastShadowOnly
	opts.Shading = ShadingAnime
	if _, _, err := FastPreview(b, cam, opts); err != ErrEmptyRender {
		t.Fatalf("shadow-only tree: %v", err)
	}
	doc.CastShadow = sceneformat.CastShadowOn
	spec = world3d.FoliageLayer{Density: 2, Seed: 43, BoundingRadius: 2}
	layer.Field = world3d.Scatter(h, spec, math3d.AABB{})
	cam = scene3d.NewOrthographicCamera(math3d.Vec3{X: 3, Y: 6}, 5, 1, .1, 20)
	cam.LookAt(math3d.Vec3{X: 3}, math3d.Vec3{Z: -1})
	draw := func(workers int) string {
		t.Helper()
		opts.Workers = workers
		img, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		return PixelHash(img)
	}
	full := draw(1)
	if draw(4) != full {
		t.Fatal("scatter changed with worker count")
	}
	layer.Quality = world3d.QualityProfile{DensityScale: 1, MaxDistance: .1}
	distant := draw(2)
	meadow.Foliage = nil
	if distant == full || distant != draw(2) {
		t.Fatal("scatter distance culling mismatch")
	}
	meadow.Foliage = []*scenemodel.TerrainFoliage{layer}
	node.SetVisible(false)
	if _, _, err := FastPreview(b, cam, opts); err != ErrEmptyRender {
		t.Fatalf("hidden terrain: %v", err)
	}
}

func TestFastPreviewTerrainMinification(t *testing.T) {
	tex := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			c := uint8((x + y) % 2 * 255)
			tex.SetNRGBA(x, y, color.NRGBA{R: c, G: c, B: c, A: 255})
		}
	}
	var cache TerrainTextureCache
	cache.begin()
	a := cache.texture(tex, gpu.AddressRepeat, true)
	if got := a.sample(.5/64, .5/64, math3d.Vec2{}, math3d.Vec2{}); got[0] != 0 || a.levels != nil {
		t.Fatal("magnification must read the original texel")
	}
	dx, dy := math3d.Vec2{X: .125}, math3d.Vec2{Y: .125}
	for i := range 32 {
		got := a.sample(float64(i)/93, .2, dx, dy)
		if math.Abs(got[0]-.5) > .01 || got[3] != 1 {
			t.Fatalf("checker average in linear light: %v", got)
		}
	}
	cache.begin()
	if cache.texture(tex, gpu.AddressRepeat, true) != a {
		t.Fatal("identical frame rebuilt mip chain")
	}
	if cache.texture(tex, gpu.AddressRepeat, false) == a {
		t.Fatal("splat data must not share sRGB levels")
	}
	clear(tex.Pix)
	cache.begin()
	fresh := cache.texture(tex, gpu.AddressRepeat, true)
	if fresh == a || fresh.sample(.4, .4, dx, dy)[0] != 0 || a.sample(1.5/64, .5/64, math3d.Vec2{}, math3d.Vec2{})[0] != 1 {
		t.Fatal("in-place edits reused stale or aliased levels")
	}
	cache.begin()
	if len(cache.previous) != 1 || len(cache.current) != 0 {
		t.Fatal("stale entries retained")
	}
}

func TestFastPreviewTerrainGradients(t *testing.T) {
	tri := fpTri{x1: 100, y2: 50, area: 5000, invW0: 1, invW1: .5, invW2: .25, u1: 1, v2: 1, z0: .2, z1: .4, z2: .6}
	uv := func(x, y float32) math3d.Vec2 {
		_, u, v := tri.perspective(1-x/100-y/50, x/100, y/50)
		return math3d.Vec2{X: u, Y: v}
	}
	fp := tri.terrainFootprint(uv(20, 15), .5, .2, .3, 100, 50)
	x, y := uv(20.01, 15).Sub(uv(19.99, 15)).Scale(50), uv(20, 15.01).Sub(uv(20, 14.99)).Scale(50)
	if fp.dx.Sub(x).Len() > 1e-5 || fp.dy.Sub(y).Len() > 1e-5 || math.Abs(float64(fp.ndcX.Z-.002)) > 1e-6 || math.Abs(float64(fp.ndcY.Z-.008)) > 1e-6 {
		t.Fatalf("footprint %+v, finite differences %v %v", fp, x, y)
	}
}

func TestFastPreviewMeshMinification(t *testing.T) {
	mesh := makeTestSphereMesh(48, 32, .8)
	tex := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			v := uint8((x + y) % 2 * 255)
			tex.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	albedo := &scenemodel.Texture{Image: tex, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	b := makeBuiltSceneFromMesh(mesh, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: albedo})
	uv := &b.Drawables[0].Parts[0].Material.UVTransform
	uv.Scale = [2]float32{32, 32}
	var cache TerrainTextureCache
	mode := ShadingUnlit
	draw := func(workers int) *image.RGBA {
		t.Helper()
		img, _, err := FastPreview(b, makeTestCamera(false, 1), FastPreviewOptions{W: 96, H: 96, Shading: mode, Workers: workers, TerrainCache: &cache})
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	a := draw(4)
	if PixelHash(a) != PixelHash(draw(1)) {
		t.Fatal("mesh filtering changed across workers")
	}
	for y := 36; y < 60; y++ {
		for x := 36; x < 60; x++ {
			if c := a.RGBAAt(x, y); c.R < 186 || c.R > 190 {
				t.Fatalf("minified checker at %d,%d = %v, want linear-light gray", x, y, c)
			}
		}
	}
	uv.Offset[0] = .5 / 64
	if PixelHash(a) != PixelHash(draw(2)) {
		t.Fatal("subtexel shift changed a fully minified checker")
	}
	for _, mode = range []string{ShadingLit, ShadingAnime} {
		shifted := draw(1)
		uv.Offset[0] = 0
		if PixelHash(shifted) != PixelHash(draw(4)) {
			t.Fatalf("%s minification changed with subtexel motion", mode)
		}
		uv.Offset[0] = .5 / 64
	}
	mode = ShadingUnlit
	albedo.Mipmaps = false
	if PixelHash(a) == PixelHash(draw(2)) {
		t.Fatal("ignored disabled mipmaps")
	}
	albedo.Mipmaps = true
	albedo.Sampler.MinFilter = gpu.FilterNearest
	if PixelHash(a) == PixelHash(draw(2)) {
		t.Fatal("nearest preview lost texel detail")
	}
	albedo.Sampler.MinFilter = gpu.FilterLinear
	if PixelHash(a) != PixelHash(draw(4)) {
		t.Fatal("did not restore trilinear filtering")
	}
	for i := 0; i < len(tex.Pix); i += 4 {
		tex.Pix[i], tex.Pix[i+1], tex.Pix[i+2] = 255, 0, 0
	}
	if got := draw(2).RGBAAt(48, 48); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("repaint reused stale mesh mipmaps: %v", got)
	}
	mat := &b.Drawables[0].Parts[0].Material
	mat.AlphaMode, mat.AlphaCutoff = render3d.AlphaMask, .5
	for y := range 64 {
		for x := range 64 {
			if (x+y)%2 == 0 {
				tex.SetNRGBA(x, y, color.NRGBA{})
			}
		}
	}
	masked := draw(1)
	albedo.Mipmaps = false
	if PixelHash(masked) != PixelHash(draw(4)) {
		t.Fatal("filtering changed cutout coverage or color")
	}
}

func TestFastPreviewAuthoredMeshLevels(t *testing.T) {
	data, err := ktx2.Encode(image.NewNRGBA(image.Rect(0, 0, 4, 4)), ktx2.Options{Format: ktx2.FormatRGBA8, SRGB: true, Mipmaps: true})
	if err != nil {
		t.Fatal(err)
	}
	_, levels, err := ktx2.DecodeHeader(data)
	if err != nil || len(levels) != 3 || levels[2].ByteLength != 4 {
		t.Fatalf("expected raw RGBA mip chain: %v %v", levels, err)
	}
	tex := &scenemodel.Texture{KTX2: &scenemodel.KTX2Data{Bytes: data}, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	var cache TerrainTextureCache
	read := func() *terrainTexture {
		cache.begin()
		a, err := cache.albedo(tex, false)
		if err != nil || a.filtered == nil {
			t.Fatalf("filtered KTX2: %v", err)
		}
		return a.filtered
	}
	copy(data[levels[2].ByteOffset:], []byte{255, 0, 0, 255})
	first := read()
	if first != read() {
		t.Fatal("missed unchanged KTX2")
	}
	tex.Sampler.AddressV = gpu.AddressClampToEdge
	wrapped := read()
	if first == wrapped {
		t.Fatal("shared different vertical wrap modes")
	}
	copy(data[levels[2].ByteOffset:], []byte{0, 255, 0, 255})
	second := read()
	if second == wrapped {
		t.Fatal("missed a change to the final mip")
	}
	dx, dy := math3d.Vec2{X: 1}, math3d.Vec2{Y: 1}
	if first.sample(0, 0, dx, dy)[0] != 1 || second.sample(0, 0, dx, dy)[1] != 1 {
		t.Fatal("lost authored levels or missed an edit below the base level")
	}
}

func TestPreviewColorRounding(t *testing.T) {
	check := func(x float32) {
		want := clampByte(math.Pow(math.Max(0, math.Min(1, float64(x))), 1/2.2) * 255)
		if c := linearToSRGB8(x, x, x); c != (color.RGBA{R: want, G: want, B: want, A: 255}) {
			t.Fatalf("channel %g: got %v want %d", x, c, want)
		}
	}
	for i := -1; i <= 65537; i++ {
		check(float32(i) / 65536)
	}
	for i := range 255 {
		x := float32(math.Pow((float64(i)+.5)/255, 2.2))
		check(math.Nextafter32(x, 0))
		check(x)
		check(math.Nextafter32(x, 1))
	}
}

func TestFastPreviewTriplanar(t *testing.T) {
	mesh := makeTestSphereMesh(32, 24, .8)
	mesh.UVs, mesh.Tangents = nil, nil
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	tex.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	tex.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	tex.SetNRGBA(0, 1, color.NRGBA{B: 255, A: 255})
	tex.SetNRGBA(1, 1, color.NRGBA{A: 255})
	mat := scenemodel.Material{Triplanar: true, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: &scenemodel.Texture{Image: tex}, UVTransform: render3d.UVTransform{Scale: [2]float32{.1, .1}, Offset: [2]float32{.25, .25}}}
	b := makeBuiltSceneFromMesh(mesh, mat)
	part := &b.Drawables[0].Parts[0]
	cam := makeTestCamera(false, 1)
	draw := func(mode string, workers int) *image.RGBA {
		t.Helper()
		img, _, err := FastPreview(b, cam, FastPreviewOptions{W: 96, H: 96, Shading: mode, Workers: workers, Transparent: true})
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	if c := draw(ShadingUnlit, 1).RGBAAt(48, 48); c.R != 255 || c.G != 0 || c.B != 0 {
		t.Errorf("missing UV-free projection: %v", c)
	}
	part.Material.UVTransform.Offset[0] += .5
	if c := draw(ShadingUnlit, 1).RGBAAt(48, 48); c.G != 255 || c.R != 0 || c.B != 0 {
		t.Errorf("projected offset: %v", c)
	}
	part.Material.AlphaMode, part.Material.AlphaCutoff = render3d.AlphaMask, .5
	tex.SetNRGBA(1, 0, color.NRGBA{})
	if _, _, err := FastPreview(b, cam, FastPreviewOptions{W: 96, H: 96, Shading: ShadingUnlit}); err != ErrEmptyRender {
		t.Fatalf("fully masked projection: %v", err)
	}
	b.Drawables[0].Shadow = render3d.ShadowOn
	light := render3d.DirectionalLight{Direction: math3d.Vec3{Y: -1}}
	if target, err := newAnimeShadow(b, cam, light, 2); err != nil || target != nil {
		t.Fatalf("fully masked surface cast a shadow: %v", err)
	}
	tex.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	if target, err := newAnimeShadow(b, cam, light, 2); err != nil || target == nil {
		t.Fatalf("missing opaque projection shadow: %v", err)
	}
	part.Material = mat
	part.Material.BaseColorTexture.Sampler = render3d.SamplerLinearRepeat()
	part.Material.BaseColorTexture.Mipmaps = true
	part.Material.UVTransform.Scale = [2]float32{8, 8}
	for _, mode := range []string{ShadingLit, ShadingAnime, ShadingUnlit} {
		a := draw(mode, 1)
		if PixelHash(a) != PixelHash(draw(mode, 4)) {
			t.Errorf("%s worker-dependent projection", mode)
		}
		part.Material.Triplanar = false
		if PixelHash(a) == PixelHash(draw(mode, 1)) {
			t.Errorf("%s omitted projection", mode)
		}
		part.Material.Triplanar = true
	}
}

func TestTriplanarAxes(t *testing.T) {
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	tex.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 255})
	tex.SetNRGBA(0, 1, color.NRGBA{G: 255, A: 255})
	tex.SetNRGBA(0, 0, color.NRGBA{B: 255, A: 255})
	var cache *TerrainTextureCache
	a, err := cache.albedo(&scenemodel.Texture{Image: tex}, false)
	if err != nil {
		t.Fatal(err)
	}
	p := fpPartInfo{projection: &meshProjection{}, albedo: a, uvTransform: render3d.UVTransform{Scale: [2]float32{1, 1}}}
	// Position (.25,-.25,.75) samples (.75,.25), (.25,.75), (.25,.25).
	for _, tc := range []struct {
		n    math3d.Vec3
		want [3]float64
	}{
		{math3d.Vec3{X: -1}, [3]float64{1, 0, 0}},
		{math3d.Vec3{Y: 1}, [3]float64{0, 1, 0}},
		{math3d.Vec3{Z: 1}, [3]float64{0, 0, 1}},
		{math3d.Vec3{X: 1, Z: 2}, [3]float64{1. / 17, 0, 16. / 17}},
	} {
		tri := fpTri{u0: .25, v0: -.25, tx0: .75, ty0: tc.n.X, tz0: tc.n.Y, tw0: tc.n.Z}
		c := p.sampleAlbedo(&tri, 1, 0, 0, 1, 0, 0)
		for i, v := range tc.want {
			if math.Abs(c[i]-v) > 1e-6 {
				t.Fatalf("normal %v: got %v want %v", tc.n, c, tc.want)
			}
		}
	}
}

func TestFastPreviewTriplanarNormals(t *testing.T) {
	mesh := makeTestSphereMesh(32, 24, .8)
	mesh.UVs, mesh.Tangents = nil, nil
	tex := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	tex.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 128, B: 255, A: 255})
	b := makeBuiltSceneFromMesh(mesh, scenemodel.Material{Triplanar: true, NormalTexture: &scenemodel.Texture{Image: tex}, NormalScale: 1, BaseColor: math3d.Vec4{W: 1}})
	for _, u := range []float32{1, -1} {
		b.Drawables[0].Parts[0].Material.UVTransform.Scale = [2]float32{u, 1}
		img, _, err := FastPreview(b, makeTestCamera(false, 1), FastPreviewOptions{W: 96, H: 96, Shading: ShadingNormal})
		if err != nil {
			t.Fatal(err)
		}
		if c := img.RGBAAt(48, 48); (float32(c.R)-128)*u < 65 {
			t.Errorf("U scale %g: normal %v", u, c)
		}
	}
}

func TestTriplanarClippedLocalPlane(t *testing.T) {
	m := render3d.Mesh{Positions: []math3d.Vec3{{X: -10, Z: -30}, {X: 10, Z: -30}, {X: 10, Z: 4}, {X: -10, Z: 4}}, Indices: []uint32{0, 2, 1, 0, 3, 2}}
	tex := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := range tex.Pix {
		tex.Pix[i] = byte(i*37 + 45)
	}
	b := makeBuiltSceneFromMesh(m, scenemodel.Material{Triplanar: true, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: &scenemodel.Texture{Image: tex, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}, DoubleSided: true})
	d := b.Drawables[0]
	d.Node.SetPosition(math3d.Vec3{X: .32})
	d.Node.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, .15))
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Y: 2}, .9, 1, .1, 60)
	cam.LookAt(math3d.Vec3{Z: -5}, math3d.Vec3{Y: 1})
	draw := func() string {
		img, _, err := FastPreview(b, cam, FastPreviewOptions{W: 128, H: 128, Shading: ShadingUnlit})
		if err != nil {
			t.Fatal(err)
		}
		return PixelHash(img)
	}
	projected := draw()
	d.Parts[0].Material.Triplanar = false
	for _, p := range m.Positions {
		d.Parts[0].Mesh.UVs = append(d.Parts[0].Mesh.UVs, math3d.Vec2{X: p.X, Y: p.Z})
	}
	if projected != draw() {
		t.Fatal("clipped projection differs from explicit local XZ mapping")
	}
}
