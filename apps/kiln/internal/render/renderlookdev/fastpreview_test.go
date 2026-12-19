package renderlookdev

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

func TestFastPreviewNearClip(t *testing.T) {
	for _, w := range []float32{-1, .1, 1} {
		tri := [3]FpClipVert{{ClipW: w, ClipZ: -1}, {ClipW: 3, ClipZ: 1, U: 1}, {ClipW: 3, ClipZ: 1, U: 1}}
		var out [4]FpClipVert
		if n := ClipNearFast(tri, &out); n != 4 {
			t.Fatalf("w=%g: got %d vertices", w, n)
		}
		for _, i := range []int{0, 3} {
			v := out[i]
			if v.ClipZ != 0 || v.ClipW != (w+3)/2 || v.U != .5 {
				t.Fatalf("w=%g: bad intersection %+v", w, v)
			}
		}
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
	terrain := NewPreviewTerrain(mat, math3d.Mat4Identity(), nil)
	uv := math3d.Vec2{X: .25, Y: .5}
	pos := math3d.Vec3{Z: .75}
	flat := terrain.Evaluate(uv, math3d.Vec3{Y: 1}, pos, terrainFootprint{})
	steep := terrain.Evaluate(uv, math3d.Vec3{X: 1}, pos, terrainFootprint{})
	if flat.BaseColor.X < .99 || flat.BaseColor.Z > .01 || steep.BaseColor.X > .01 || steep.BaseColor.Z < .99 {
		t.Fatalf("fifth layer projections: flat %v, steep %v", flat.BaseColor, steep.BaseColor)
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
	cache.Begin()
	a := cache.texture(tex, gpu.AddressRepeat, true)
	if got := a.Sample(.5/64, .5/64, math3d.Vec2{}, math3d.Vec2{}); got[0] != 0 || a.levels != nil {
		t.Fatal("magnification must read the original texel")
	}
	dx, dy := math3d.Vec2{X: .125}, math3d.Vec2{Y: .125}
	for i := range 32 {
		got := a.Sample(float64(i)/93, .2, dx, dy)
		if math.Abs(got[0]-.5) > .01 || got[3] != 1 {
			t.Fatalf("checker average in linear light: %v", got)
		}
	}
	cache.Begin()
	if cache.texture(tex, gpu.AddressRepeat, true) != a {
		t.Fatal("identical frame rebuilt mip chain")
	}
	if cache.texture(tex, gpu.AddressRepeat, false) == a {
		t.Fatal("splat data must not share sRGB levels")
	}
	clear(tex.Pix)
	cache.Begin()
	fresh := cache.texture(tex, gpu.AddressRepeat, true)
	if fresh == a || fresh.Sample(.4, .4, dx, dy)[0] != 0 || a.Sample(1.5/64, .5/64, math3d.Vec2{}, math3d.Vec2{})[0] != 1 {
		t.Fatal("in-place edits reused stale or aliased levels")
	}
	cache.Begin()
	if len(cache.previous) != 1 || len(cache.current) != 0 {
		t.Fatal("stale entries retained")
	}
}

func TestFastPreviewTerrainGradients(t *testing.T) {
	tri := FpTri{X1: 100, Y2: 50, Area: 5000, InvW0: 1, InvW1: .5, InvW2: .25, U1: 1, V2: 1, Z0: .2, Z1: .4, Z2: .6}
	uv := func(x, y float32) math3d.Vec2 {
		_, u, v := tri.Perspective(1-x/100-y/50, x/100, y/50)
		return math3d.Vec2{X: u, Y: v}
	}
	fp := tri.TerrainFootprint(uv(20, 15), .5, .2, .3, 100, 50)
	x, y := uv(20.01, 15).Sub(uv(19.99, 15)).Scale(50), uv(20, 15.01).Sub(uv(20, 14.99)).Scale(50)
	if fp.dx.Sub(x).Len() > 1e-5 || fp.dy.Sub(y).Len() > 1e-5 || math.Abs(float64(fp.ndcX.Z-.002)) > 1e-6 || math.Abs(float64(fp.ndcY.Z-.008)) > 1e-6 {
		t.Fatalf("footprint %+v, finite differences %v %v", fp, x, y)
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
		cache.Begin()
		a, err := cache.Albedo(tex, false)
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
	if first.Sample(0, 0, dx, dy)[0] != 1 || second.Sample(0, 0, dx, dy)[1] != 1 {
		t.Fatal("lost authored levels or missed an edit below the base level")
	}
}

func TestPreviewColorRounding(t *testing.T) {
	check := func(x float32) {
		want := ClampByte(math.Pow(math.Max(0, math.Min(1, float64(x))), 1/2.2) * 255)
		if c := LinearToSRGB8(x, x, x); c != (color.RGBA{R: want, G: want, B: want, A: 255}) {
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

func TestTriplanarAxes(t *testing.T) {
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	tex.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 255})
	tex.SetNRGBA(0, 1, color.NRGBA{G: 255, A: 255})
	tex.SetNRGBA(0, 0, color.NRGBA{B: 255, A: 255})
	var cache *TerrainTextureCache
	a, err := cache.Albedo(&scenemodel.Texture{Image: tex}, false)
	if err != nil {
		t.Fatal(err)
	}
	p := FpPartInfo{Projection: &MeshProjection{}, Albedo: a, UvTransform: render3d.UVTransform{Scale: [2]float32{1, 1}}}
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
		tri := FpTri{U0: .25, V0: -.25, Tx0: .75, Ty0: tc.n.X, Tz0: tc.n.Y, Tw0: tc.n.Z}
		c := p.SampleAlbedo(&tri, 1, 0, 0, 1, 0, 0)
		for i, v := range tc.want {
			if math.Abs(c[i]-v) > 1e-6 {
				t.Fatalf("normal %v: got %v want %v", tc.n, c, tc.want)
			}
		}
	}
}
