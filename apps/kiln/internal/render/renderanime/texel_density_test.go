package renderanime

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTDTestCamera(pos, target math3d.Vec3, w, h int) *scene3d.Camera {
	cam := scene3d.NewPerspectiveCamera(pos, math.Pi/3, float32(w)/float32(h), 0.1, 100)
	cam.LookAt(target, math3d.Vec3{Y: 1})
	return cam
}

func makeQuadPart(halfSize float32, z float32, uvs []math3d.Vec2, tex *scenemodel.Texture) scenemodel.Part {
	return scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: -halfSize, Y: -halfSize, Z: z},
				{X: halfSize, Y: -halfSize, Z: z},
				{X: halfSize, Y: halfSize, Z: z},
				{X: -halfSize, Y: halfSize, Z: z},
			},
			Normals: []math3d.Vec3{
				{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
			},
			UVs:     uvs,
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		},
		Material: scenemodel.Material{
			BaseColorTexture: tex,
		},
	}
}

func makeBuiltParts(parts ...scenemodel.Part) *scenemodel.Built {
	node := scene3d.NewNode("quad")
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: node, Parts: parts},
		},
	}
}

func TestTexelDensityExactMath(t *testing.T) {
	unitUV := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	// 2m x 2m quad -> each triangle has A_3d = 2.0 m^2, A_uv = 0.5.
	// With 1024x1024 fallback texture: TD = sqrt(0.5 * 1024 * 1024 / 2.0) = 512 px/m.
	b := makeBuiltParts(makeQuadPart(1.0, 0, unitUV, nil))
	cam := makeTDTestCamera(math3d.Vec3{Z: 3}, math3d.Vec3{}, 64, 64)

	img, stats, empty := renderlookdev.RenderTexelDensity(b, cam, 64, 64, image.Rectangle{}, 512, 1024)
	if empty {
		t.Fatal("expected non-empty render")
	}
	if math.Abs(stats.Min-512) > 1e-3 || math.Abs(stats.Max-512) > 1e-3 || math.Abs(stats.Mean-512) > 1e-3 || math.Abs(stats.Median-512) > 1e-3 {
		t.Fatalf("unexpected TD stats: %+v (want all 512)", stats)
	}
	if stats.OnTargetPct != 100 || stats.UnderBudgetPct != 0 || stats.OverBudgetPct != 0 {
		t.Fatalf("unexpected budget percentages: %+v", stats)
	}
	c := img.RGBAAt(32, 32)
	if !(c.G > c.R+80 && c.G > c.B+80) {
		t.Errorf("center pixel at exact target TD should be green, got %+v", c)
	}
}

func TestTexelDensityMaterialTextureSize(t *testing.T) {
	unitUV := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	cam := makeTDTestCamera(math3d.Vec3{Z: 3}, math3d.Vec3{}, 64, 64)

	// 256x256 texture on 2m x 2m quad -> TD = 128 px/m = 0.25x of 512 -> deep blue.
	lowTex := &scenemodel.Texture{Image: image.NewRGBA(image.Rect(0, 0, 256, 256))}
	bLow := makeBuiltParts(makeQuadPart(1.0, 0, unitUV, lowTex))
	imgLow, stLow, empty := renderlookdev.RenderTexelDensity(bLow, cam, 64, 64, image.Rectangle{}, 512, 1024)
	if empty {
		t.Fatal("expected non-empty low-res render")
	}
	if math.Abs(stLow.Mean-128) > 1e-3 {
		t.Fatalf("expected TD 128 from 256x256 basecolor texture, got %+v", stLow)
	}
	if stLow.UnderBudgetPct != 100 {
		t.Fatalf("expected 100%% under-budget, got %+v", stLow)
	}
	cLow := imgLow.RGBAAt(32, 32)
	if !(cLow.B > cLow.R+80 && cLow.B > cLow.G+80) {
		t.Errorf("center pixel at 0.25x TD should be deep blue, got %+v", cLow)
	}

	// 2048x2048 texture on 2m x 2m quad with target 256 -> TD = 1024 px/m = 4x -> red.
	highTex := &scenemodel.Texture{Image: image.NewRGBA(image.Rect(0, 0, 2048, 2048))}
	bHigh := makeBuiltParts(makeQuadPart(1.0, 0, unitUV, highTex))
	imgHigh, stHigh, empty := renderlookdev.RenderTexelDensity(bHigh, cam, 64, 64, image.Rectangle{}, 256, 1024)
	if empty {
		t.Fatal("expected non-empty high-res render")
	}
	if math.Abs(stHigh.Mean-1024) > 1e-3 {
		t.Fatalf("expected TD 1024 from 2048x2048 basecolor texture, got %+v", stHigh)
	}
	if stHigh.OverBudgetPct != 100 {
		t.Fatalf("expected 100%% over-budget, got %+v", stHigh)
	}
	cHigh := imgHigh.RGBAAt(32, 32)
	if !(cHigh.R > cHigh.G+80 && cHigh.R > cHigh.B+80) {
		t.Errorf("center pixel at 4x TD should be red, got %+v", cHigh)
	}
}

func TestTexelDensityMissingAndZeroUV(t *testing.T) {
	cam := makeTDTestCamera(math3d.Vec3{Z: 3}, math3d.Vec3{}, 64, 64)

	// Missing UVs.
	bMissing := makeBuiltParts(makeQuadPart(1.0, 0, nil, nil))
	img, st, empty := renderlookdev.RenderTexelDensity(bMissing, cam, 64, 64, image.Rectangle{}, 512, 1024)
	if empty {
		t.Fatal("expected non-empty render for missing UVs")
	}
	if st.UnderBudgetPct != 100 || st.Min != 0 || st.Max != 0 {
		t.Fatalf("unexpected stats for missing UVs: %+v", st)
	}
	c := img.RGBAAt(32, 32)
	if !(c.R > 120 && c.B > 100 && c.G == 0) {
		t.Errorf("missing UV pixel should be magenta, got %+v", c)
	}

	// Zero-area UVs (all vertices collapsed to same UV point).
	zeroUV := []math3d.Vec2{{X: 0.5, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 0.5}}
	bZero := makeBuiltParts(makeQuadPart(1.0, 0, zeroUV, nil))
	imgZ, stZ, empty := renderlookdev.RenderTexelDensity(bZero, cam, 64, 64, image.Rectangle{}, 512, 1024)
	if empty {
		t.Fatal("expected non-empty render for zero-area UVs")
	}
	if stZ.UnderBudgetPct != 100 {
		t.Fatalf("expected 100%% under-budget for zero-area UVs, got %+v", stZ)
	}
	cZ := imgZ.RGBAAt(32, 32)
	if !(cZ.R > 120 && cZ.B > 100 && cZ.G == 0) {
		t.Errorf("zero-area UV pixel should be magenta, got %+v", cZ)
	}
}

func TestTexelDensitySessionDeterminism(t *testing.T) {
	unitUV := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	b := makeBuiltParts(makeQuadPart(1.0, 0, unitUV, nil))
	cam := makeTDTestCamera(math3d.Vec3{Z: 3}, math3d.Vec3{}, 48, 48)

	sess, err := NewSession(b, rendercore.Options{
		W:                   48,
		H:                   48,
		Shading:             rendercore.ShadingTexelDensity,
		TargetTexelDensity:  512,
		TexelDensityTexSize: 1024,
		Device:              rendercore.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()

	img1, st1, err := sess.Frame(cam)
	if err != nil {
		t.Fatalf("Frame 1: %v", err)
	}
	img2, st2, err := sess.Frame(cam)
	if err != nil {
		t.Fatalf("Frame 2: %v", err)
	}
	if PixelHashImage(img1) != PixelHashImage(img2) {
		t.Fatalf("texel-density render is not deterministic")
	}
	if st1.TexelDensity == nil || st2.TexelDensity == nil || *st1.TexelDensity != *st2.TexelDensity {
		t.Fatalf("texel-density stats mismatch: %+v vs %+v", st1.TexelDensity, st2.TexelDensity)
	}
}

func TestOverdrawSingleAndStacked(t *testing.T) {
	cam := makeTDTestCamera(math3d.Vec3{Z: 3}, math3d.Vec3{}, 64, 64)

	// Single quad: overdraw == 1 everywhere it covers, 0 in corners.
	bSingle := makeBuiltParts(makeQuadPart(1.0, 0, nil, nil))
	img1, st1, empty := renderlookdev.RenderOverdraw(bSingle, cam, 64, 64, image.Rectangle{})
	if empty {
		t.Fatal("expected non-empty overdraw render")
	}
	if st1.MaxOverdraw != 1 || math.Abs(st1.MeanOverdraw-1.0) > 1e-6 || st1.OverdrawPct4Plus != 0 {
		t.Fatalf("single quad overdraw stats: %+v (want max=1, mean=1, pct4+=0)", st1)
	}
	if got := img1.RGBAAt(0, 0); got != (color.RGBA{0, 0, 0, 255}) {
		t.Errorf("uncovered pixel should be black, got %+v", got)
	}
	if got := img1.RGBAAt(32, 32); got != renderlookdev.OverdrawColor(1) {
		t.Errorf("overdraw=1 pixel should be dark blue %+v, got %+v", renderlookdev.OverdrawColor(1), got)
	}

	// 5 stacked quads at different depths along Z: depth-rejection is off so center hits overdraw=5.
	parts := make([]scenemodel.Part, 5)
	for i := range 5 {
		parts[i] = makeQuadPart(1.0, -float32(i)*0.2, nil, nil)
	}
	bStacked := makeBuiltParts(parts...)
	img5, st5, empty := renderlookdev.RenderOverdraw(bStacked, cam, 64, 64, image.Rectangle{})
	if empty {
		t.Fatal("expected non-empty stacked overdraw render")
	}
	if st5.MaxOverdraw != 5 {
		t.Fatalf("expected maxOverdraw=5 for 5 stacked quads, got %d", st5.MaxOverdraw)
	}
	if st5.OverdrawPct4Plus <= 0 {
		t.Fatalf("expected overdrawPct4Plus > 0 for 5 stacked quads, got %+v", st5)
	}
	if got := img5.RGBAAt(32, 32); got != renderlookdev.OverdrawColor(5) {
		t.Errorf("center pixel at overdraw=5 should be %+v, got %+v", renderlookdev.OverdrawColor(5), got)
	}

	// 8 stacked quads -> bright red at center.
	parts8 := make([]scenemodel.Part, 8)
	for i := range 8 {
		parts8[i] = makeQuadPart(1.0, -float32(i)*0.05, nil, nil)
	}
	img8, st8, _ := renderlookdev.RenderOverdraw(makeBuiltParts(parts8...), cam, 64, 64, image.Rectangle{})
	if st8.MaxOverdraw != 8 {
		t.Fatalf("expected maxOverdraw=8, got %d", st8.MaxOverdraw)
	}
	c8 := img8.RGBAAt(32, 32)
	if !(c8.R > 220 && c8.G < 60 && c8.B < 60) {
		t.Errorf("center pixel at overdraw=8 should be bright red, got %+v", c8)
	}
}

func TestOverdrawSessionAndDeterminism(t *testing.T) {
	b := makeBuiltParts(
		makeQuadPart(1.0, 0, nil, nil),
		makeQuadPart(1.0, -0.1, nil, nil),
	)
	cam := makeTDTestCamera(math3d.Vec3{Z: 3}, math3d.Vec3{}, 48, 48)

	sess, err := NewSession(b, rendercore.Options{
		W:       48,
		H:       48,
		Shading: rendercore.ShadingOverdraw,
		Device:  rendercore.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()

	img1, st1, err := sess.Frame(cam)
	if err != nil {
		t.Fatalf("Frame 1: %v", err)
	}
	img2, st2, err := sess.Frame(cam)
	if err != nil {
		t.Fatalf("Frame 2: %v", err)
	}
	if PixelHashImage(img1) != PixelHashImage(img2) {
		t.Fatalf("overdraw render is not deterministic")
	}
	if st1.Overdraw == nil || st2.Overdraw == nil || *st1.Overdraw != *st2.Overdraw {
		t.Fatalf("overdraw stats mismatch: %+v vs %+v", st1.Overdraw, st2.Overdraw)
	}
	if st1.Overdraw.MaxOverdraw != 2 {
		t.Fatalf("expected maxOverdraw=2, got %+v", st1.Overdraw)
	}
}
