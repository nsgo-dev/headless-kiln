package sceneprojectbake

import (
	"context"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestRepairHairSkin mends hair colour on skin and skin colour on hair, and leaves kept texels and cloth alone.
func TestRepairHairSkin(t *testing.T) {
	cls := sceneproject.NewPartClassifier(scenecore3.LinearToOklab(testHair), scenecore3.LinearToOklab(testSkin))
	set := func(b []float32, o int, c [3]float64) {
		b[3*o], b[3*o+1], b[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
	}
	base := make([]float32, 3*6)
	set(base, 0, testHair)                           // hair colour on skin: mended
	set(base, 1, testSkin)                           // skin on hair: mended
	set(base, 2, testHair)                           // hair colour on skin, kept (an iris)
	set(base, 3, testHair)                           // hair colour on cloth: left
	set(base, 4, testSkin)                           // skin on skin: left
	set(base, 5, scenesculpt.Scale3(testHair, 0.12)) // the hair's deep shadow on skin, darker than hairLike reads: mended, not left as a stain
	group := []int8{sceneproject.GroupSkin, sceneproject.GroupHair, sceneproject.GroupSkin, sceneproject.GroupCloth, sceneproject.GroupSkin, sceneproject.GroupSkin}
	keep := []bool{false, false, true, false, false, false}
	if dark := scenecore3.LinearToOklab(scenesculpt.Scale3(testHair, 0.12)); cls.HairLike(dark) || !cls.HairHue(dark) {
		t.Fatalf("the hair's shadow should fall outside hairLike but match hairHue")
	}
	if n := sceneproject.RepairHairSkin(base, group, keep, cls); n != 3 {
		t.Fatalf("changed %d texels, want 3", n)
	}
	if scenesculpt.Dist3(got5(base), testSkin) > 0.02 {
		t.Errorf("the hair's shadow on skin became %v, want skin", got5(base))
	}
	got := func(o int) [3]float64 {
		return [3]float64{float64(base[3*o]), float64(base[3*o+1]), float64(base[3*o+2])}
	}
	if scenesculpt.Dist3(got(0), testSkin) > 0.02 || scenesculpt.Dist3(got(1), testHair) > 0.02 {
		t.Errorf("mended %v and %v, want skin and hair", got(0), got(1))
	}
	for _, o := range []int{2, 3} {
		if scenesculpt.Dist3(got(o), testHair) > 1e-6 {
			t.Errorf("texel %d changed to %v", o, got(o))
		}
	}
}

func got5(b []float32) [3]float64 { return [3]float64{float64(b[15]), float64(b[16]), float64(b[17])} }

// TestProjectFillTextureKeepsDetail paints a cube from a front view only, over an unwrap: with -fill texture the back face, which no view sees, keeps its own texture's checker texel by texel, which the per-vertex original fill blurs, and the seam does not darken though the texture's gutter is black.
func TestProjectFillTextureKeepsDetail(t *testing.T) {
	const ts = 192
	img := image.NewNRGBA(image.Rect(0, 0, ts, ts)) // black gutter
	cell := float32(1.0 / 3)
	box := testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, [2]float32{0, 0}, cell)
	// Fill each face's UV cell (its margin left black) with a 4x4 checker of yellow and purple.
	for f := range 6 {
		lo, hi := testBoxUV([2]float32{0, 0}, cell, f, 0, 0), testBoxUV([2]float32{0, 0}, cell, f, 1, 1)
		for y := int(lo.Y * ts); y < int(math.Ceil(float64(hi.Y*ts))); y++ {
			for x := int(lo.X * ts); x < int(math.Ceil(float64(hi.X*ts))); x++ {
				cx, cy := int(float32(x-int(lo.X*ts))/((hi.X-lo.X)*ts)*4), int(float32(y-int(lo.Y*ts))/((hi.Y-lo.Y)*ts)*4)
				c := color.NRGBA{230, 210, 40, 255}
				if (cx+cy)%2 == 1 {
					c = color.NRGBA{120, 40, 160, 255}
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}
	bake := func(fill sceneproject.ProjectFill) (*image.NRGBA, render3d.Mesh) {
		b := testBuilt(box)
		b.Drawables[0].Parts[0].Material.BaseColorTexture = &scenemodel.Texture{Name: "albedo", Image: img, Sampler: render3d.SamplerLinearClamp()}
		front := testView(scenecore4.ViewFront, 200, 200, image.Rect(50, 50, 150, 150), solid(testRed))
		res, err := ProjectBake(context.Background(), b, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 512, UV: sceneproject.ProjectUVUnwrap, Register: sceneproject.ProjectRegisterNone, Fill: fill, KeepFill: true})
		if err != nil {
			t.Fatal(err)
		}
		return res.BaseColor, b.Drawables[0].Parts[0].Mesh
	}
	// backAt is the atlas at parameter (s, t), with s + t >= 1, of the back face (face 1) through the new UVs: its first triangle, the mesh's third, has corners at (0, 1), (1, 1) and (1, 0), which an unwrap keeps in order.
	backAt := func(atlas *image.NRGBA, m render3d.Mesh, s, tt float32) color.NRGBA {
		vi := sceneproject.CornerIdx(m.Indices, 2)
		w0, w1, w2 := 1-s, s+tt-1, 1-tt
		u0, u1, u2 := m.UVs[vi[0]], m.UVs[vi[1]], m.UVs[vi[2]]
		return atlasAt(atlas, math3d.Vec2{X: u0.X*w0 + u1.X*w1 + u2.X*w2, Y: u0.Y*w0 + u1.Y*w1 + u2.Y*w2})
	}
	tex, tm := bake(sceneproject.ProjectFillTexture)
	// Two cells of the checker a quarter apart along s, on the triangle's side (s > 1 - t).
	a, b := backAt(tex, tm, 0.875, 0.625), backAt(tex, tm, 0.625, 0.625)
	if !(near(a, color.NRGBA{230, 210, 40, 255}, 40) || near(a, color.NRGBA{120, 40, 160, 255}, 40)) || near(a, b, 40) {
		t.Errorf("back face texels %v and %v, want the two checker colours", a, b)
	}
	// With nothing matched, the original fill reads the same texture texel by texel.
	orig, om := bake(sceneproject.ProjectFillOriginal)
	if oa, ob := backAt(orig, om, 0.875, 0.625), backAt(orig, om, 0.625, 0.625); !near(oa, a, 8) || !near(ob, b, 8) {
		t.Errorf("the original fill's checker %v, %v differs from the texture fill's %v, %v", oa, ob, a, b)
	}
	// Along the back face's edges no texel falls to the gutter's black.
	for _, s := range []float32{0.52, 0.7, 0.9, 0.98} {
		if c := backAt(tex, tm, s, 0.99); int(c.R)+int(c.G)+int(c.B) < 150 {
			t.Errorf("edge texel at s %.2f is %v, dark from the gutter", s, c)
		}
	}
}

// TestProjectFillTextureYieldsToSeenView paints a cube whose own texture is yellow from a red front view with -fill texture at its default weight: the front face, seen head-on, takes the view's red within 1%, without the fill blended in, while the unseen back keeps the yellow.
func TestProjectFillTextureYieldsToSeenView(t *testing.T) {
	yellow := color.NRGBA{230, 210, 40, 255}
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for o := 0; o < len(img.Pix); o += 4 {
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = yellow.R, yellow.G, yellow.B, 255
	}
	b := testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, [2]float32{0, 0}, 1.0/3))
	b.Drawables[0].Parts[0].Material.BaseColorTexture = &scenemodel.Texture{Name: "albedo", Image: img, Sampler: render3d.SamplerLinearClamp()}
	front := testView(scenecore4.ViewFront, 200, 200, image.Rect(50, 50, 150, 150), solid(testRed))
	res, err := ProjectBake(context.Background(), b, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 256, UV: sceneproject.ProjectUVKeep, Register: sceneproject.ProjectRegisterNone, Fill: sceneproject.ProjectFillTexture, KeepFill: true})
	if err != nil {
		t.Fatal(err)
	}
	uv := func(f int) math3d.Vec2 { return testBoxUV([2]float32{0, 0}, 1.0/3, f, 0.5, 0.5) }
	if got := atlasAt(res.BaseColor, uv(0)); !near(got, testRed, 3) {
		t.Errorf("front %v, want the view's %v", got, testRed)
	}
	if got := atlasAt(res.BaseColor, uv(1)); !near(got, yellow, 6) {
		t.Errorf("back %v, want the texture's %v", got, yellow)
	}
}
