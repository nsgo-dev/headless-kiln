package scene

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// faceStripesView is a front view of testCharacter at 1 mm a pixel: skin over the face, a dark mouth and two eyes, at testCharacter's, drawn in dark and light blue stripes two pixels wide, finer than a 256-texel atlas over the whole character holds, and hair above. stripe is the stripe's grey level at world x, and inEye whether world point (x, y) lies well inside an eye.
func faceStripesView() (v ProjectView, stripe func(wx float64) uint8, inEye func(wx, wy float64) bool) {
	const mpp, w, h = 0.001, 400, 1050
	stripe = func(wx float64) uint8 {
		if int(math.Floor((wx/mpp+w/2)/2))%2 == 0 {
			return 30
		}
		return 200
	}
	eye := func(wx, wy float64) float64 {
		return math.Hypot((math.Abs(wx)-0.026)/0.011, (wy-1.613)/0.009)
	}
	inEye = func(wx, wy float64) bool { return eye(wx, wy) < 0.6 }
	srgb := func(c [3]float64) color.NRGBA {
		return color.NRGBA{linearToSRGBByte(c[0]), linearToSRGBByte(c[1]), linearToSRGBByte(c[2]), 255}
	}
	skin, hair := srgb(testSkin), srgb(testHair)
	v = testView(ViewFront, w, h, image.Rect(0, 0, w, h), func(x, y int) color.NRGBA {
		wx, wy := (float64(x)+0.5-w/2)*mpp, 1.71-(float64(y)+0.5)*mpp
		switch {
		case wy > 1.66 || wy < 1.49:
			return hair
		case eye(wx, wy) < 1:
			s := stripe(wx)
			return color.NRGBA{s / 4, s / 3, s, 255}
		case math.Abs(wx) < 0.012 && math.Abs(wy-1.548) < 0.0015:
			return color.NRGBA{120, 30, 40, 255}
		}
		return skin
	})
	v.MetresPerPixel, v.AnchorPixel, v.AnchorPoint = mpp, [2]float64{w / 2, h}, math3d.Vec3{Y: 1.71 - h*mpp}
	return v, stripe, inEye
}

// stripeError is how far, on average over the front-facing surface of parts well inside the eyes and in the middle of a stripe, the blue the surface samples is from the stripe the view draws there, in 8-bit steps; n counts the points measured.
func stripeError(parts []projectPart, stripe func(wx float64) uint8, inEye func(wx, wy float64) bool) (float64, int) {
	sum, n := 0.0, 0
	for _, pp := range parts {
		m := &pp.p.Mesh
		img := pp.p.Material.BaseColorTexture.Image.(*image.NRGBA)
		for tr := range projectTriCount(m) {
			c := cornerIdx(m.Indices, tr)
			for _, bw := range [][3]float64{{1.0 / 3, 1.0 / 3, 1.0 / 3}, {0.6, 0.2, 0.2}, {0.2, 0.6, 0.2}, {0.2, 0.2, 0.6}} {
				var p, nn [3]float64
				var uv math3d.Vec2
				for k := range 3 {
					p = add3(p, scale3(pp.pos[c[k]], bw[k]))
					nn = add3(nn, scale3(pp.nrm[c[k]], bw[k]))
					uv.X += float32(bw[k]) * m.UVs[c[k]].X
					uv.Y += float32(bw[k]) * m.UVs[c[k]].Y
				}
				px := p[0]/0.001 + 200
				if unit3(nn)[2] < 0.5 || !inEye(p[0], p[1]) {
					continue
				}
				if f := px/2 - math.Floor(px/2); f < 0.3 || f > 0.7 {
					continue
				}
				sum += math.Abs(float64(atlasAt(img, uv).B) - float64(stripe(p[0])))
				n++
			}
		}
	}
	return sum / float64(max(n, 1)), n
}

// TestProjectBakeFaceTexture paints testCharacter from a front view whose eyes are drawn in stripes two pixels wide into a 256-texel atlas: alone the atlas blurs them, while with a face texture the front of the head, split off into a part of its own, samples a texture of two texels a view pixel, or the atlas's size, that keeps them, and the atlas stays as it was.
func TestProjectBakeFaceTexture(t *testing.T) {
	view, stripe, inEye := faceStripesView()
	bake := func(face bool) (ProjectResult, []projectPart) {
		b := testCharacter()
		res, err := ProjectBake(context.Background(), b, []ProjectView{view}, ProjectOptions{Size: 256, Register: ProjectRegisterNone, FaceTexture: face})
		if err != nil {
			t.Fatal(err)
		}
		return res, collectProjectParts(b)
	}
	plain, plainParts := bake(false)
	if plain.FaceColor != nil || plain.FaceSize != 0 {
		t.Fatalf("without a face texture the bake made a %d-texel one", plain.FaceSize)
	}
	faced, facedParts := bake(true)
	if faced.FaceColor == nil {
		t.Fatalf("no face texture; diagnostics %v", faced.Diagnostics)
	}
	if faced.FaceTexelsPerPixel < projectFaceTexelsPerPixel && faced.FaceSize < 256 {
		t.Errorf("the face texture is %d texels with %.2f texels a view pixel, want %d texels a pixel or the atlas's size", faced.FaceSize, faced.FaceTexelsPerPixel, projectFaceTexelsPerPixel)
	}
	if len(facedParts) != len(plainParts)+1 {
		t.Fatalf("%d parts with a face texture, want the head split in two beside %d", len(facedParts), len(plainParts))
	}
	var face []projectPart
	for _, pp := range facedParts {
		tex := pp.p.Material.BaseColorTexture
		switch {
		case tex != nil && tex.Image == faced.FaceColor:
			face = append(face, pp)
		case tex == nil || tex.Image != faced.BaseColor:
			t.Errorf("part %s samples neither the atlas nor the face texture", pp.p.Material.Name)
		}
	}
	if len(face) != 1 {
		t.Fatalf("%d parts sample the face texture, want the head's front", len(face))
	}
	before, n0 := stripeError(plainParts[:1], stripe, inEye)
	after, n1 := stripeError(face, stripe, inEye)
	t.Logf("stripes off by %.1f steps over %d points in the atlas, %.1f over %d in the %d-texel face texture at %.2f texels a pixel", before, n0, after, n1, faced.FaceSize, faced.FaceTexelsPerPixel)
	if n0 < 10 || n1 < 10 {
		t.Fatalf("measured %d and %d points of the stripes, want more", n0, n1)
	}
	if !(after < 25 && after < before/2) {
		t.Errorf("the stripes are off by %.1f steps in the face texture and %.1f in the atlas alone, want the face texture within 25 and under half the atlas's", after, before)
	}
	if !bytes.Equal(plain.BaseColor.Pix, faced.BaseColor.Pix) {
		t.Error("the atlas changed with a face texture")
	}
}

// TestProjectBakeFaceTextureParts gives the face and eyes parts of a model split into parts the face texture, and no other part.
func TestProjectBakeFaceTextureParts(t *testing.T) {
	view, _, _ := faceStripesView()
	b := testCharacter()
	res, err := ProjectBake(context.Background(), b, []ProjectView{view}, ProjectOptions{Size: 256, UV: ProjectUVUnwrap, Register: ProjectRegisterNone, Fill: ProjectFillTexture, Parts: true, FaceTexture: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.FaceColor == nil {
		t.Fatal("no face texture")
	}
	for _, pp := range collectProjectParts(b) {
		name := pp.p.Material.Name
		onFace := pp.p.Material.BaseColorTexture.Image == res.FaceColor
		if want := name == "face" || name == "eyes"; onFace != want {
			t.Errorf("part %s samples the face texture: %v, want %v", name, onFace, want)
		}
	}
}

// TestProjectBakeFaceTextureExcludesDensity refuses a face texture with a face density.
func TestProjectBakeFaceTextureExcludesDensity(t *testing.T) {
	view, _, _ := faceStripesView()
	if _, err := ProjectBake(context.Background(), testCharacter(), []ProjectView{view}, ProjectOptions{Size: 256, Parts: true, FaceDensity: 2, FaceTexture: true}); err == nil {
		t.Fatal("a face texture with a face density was accepted")
	}
}

// TestProjectFaceSkinFlips keeps the atlas's colours on a triangle the face texture turns from skin to hair, and on none the two agree on.
func TestProjectFaceSkinFlips(t *testing.T) {
	fill := func(left, right color.NRGBA) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for y := range 16 {
			for x := range 16 {
				c := left
				if x >= 8 {
					c = right
				}
				img.SetNRGBA(x, y, c)
			}
		}
		return img
	}
	skin, hair := color.NRGBA{240, 200, 180, 255}, color.NRGBA{170, 210, 225, 255}
	// The face texture paints the right half as hair, where the atlas has skin; both have skin on the left.
	face, atlas := fill(skin, hair), fill(skin, skin)
	uvs := []math3d.Vec2{{X: 0.05, Y: 0.1}, {X: 0.4, Y: 0.1}, {X: 0.05, Y: 0.9}, {X: 0.6, Y: 0.1}, {X: 0.95, Y: 0.1}, {X: 0.95, Y: 0.9}}
	mesh := []render3d.Mesh{{Indices: []uint32{0, 1, 2, 3, 4, 5}, UVs: uvs}}
	tris := []atlasTri{{mesh: 0, tri: 0, idx: [3]int{0, 1, 2}}, {mesh: 0, tri: 1, idx: [3]int{3, 4, 5}}}
	keep := projectFaceSkinFlips(face, atlas, mesh, [][]math3d.Vec2{uvs}, tris)
	if len(keep) != 2 || keep[0] || !keep[1] {
		t.Fatalf("kept %v, want only the triangle painted as hair over the atlas's skin", keep)
	}
	if keep := projectFaceSkinFlips(atlas, atlas, mesh, [][]math3d.Vec2{uvs}, tris); keep != nil {
		t.Fatalf("kept %v where the textures agree", keep)
	}
}

// TestProjectBakeFaceEyesNeedsFaceTexture refuses redrawn eyes without a face texture to paint them into.
func TestProjectBakeFaceEyesNeedsFaceTexture(t *testing.T) {
	view, _, _ := faceStripesView()
	if _, err := ProjectBake(context.Background(), testCharacter(), []ProjectView{view}, ProjectOptions{Size: 256, Register: ProjectRegisterNone, FaceEyes: true}); err == nil {
		t.Fatal("redrawn eyes without a face texture were accepted")
	}
}

// TestProjectBakeFaceEyesUnread keeps the eyes as projected, with a warning, when the front view's are not an anime eye's lash line, white and iris, and paints the face texture as without them.
func TestProjectBakeFaceEyesUnread(t *testing.T) {
	view, _, _ := faceStripesView()
	bake := func(eyes bool) ProjectResult {
		res, err := ProjectBake(context.Background(), testCharacter(), []ProjectView{view}, ProjectOptions{Size: 256, Register: ProjectRegisterNone, FaceTexture: true, FaceEyes: eyes})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	plain, eyes := bake(false), bake(true)
	warned := false
	for _, d := range eyes.Diagnostics {
		warned = warned || (d.Code == diag.CodeBakeInputIgnored && strings.Contains(d.Message, "eyes are not redrawn"))
	}
	if !warned {
		t.Errorf("no warning that the eyes are not redrawn; diagnostics %v", eyes.Diagnostics)
	}
	if eyes.FaceColor == nil || eyes.FaceSize != plain.FaceSize || !bytes.Equal(eyes.FaceColor.Pix, plain.FaceColor.Pix) {
		t.Error("the face texture changed with eyes that were not redrawn")
	}
}

// TestProjectFaceRegionTakesEyeSlivers gives the face texture a sliver turned almost edge on to the front within a painted eye, where a generated eye socket folds, and leaves the same sliver above the eye, beside the brow, in the atlas.
func TestProjectFaceRegionTakesEyeSlivers(t *testing.T) {
	parts := testCharacterParts()
	white := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	// A sliver at (x, y), in front of the head, its normal turned 84° from the front.
	sliver := func(name string, x, y float32) scenemodel.Part {
		const z = 0.0905
		m := render3d.Mesh{Positions: []math3d.Vec3{{X: x, Y: y - 0.004, Z: z}, {X: x, Y: y + 0.004, Z: z}, {X: x - 0.0002, Y: y, Z: z - 0.002}}, Indices: []uint32{0, 1, 2}}
		n := math3d.Vec3{X: -0.995, Z: 0.0995}
		m.Normals = []math3d.Vec3{n, n, n}
		mat := white
		mat.Name = name
		return scenemodel.Part{Mesh: m, Material: mat, VertexColors: testPaint(m, testSkin)}
	}
	parts = append(parts, sliver("in-eye", 0.024, 1.613), sliver("above-eye", 0.024, 1.638))
	b := WrapSculptAsScene("character", parts).Built
	view, _, _ := faceStripesView()
	res, err := ProjectBake(context.Background(), b, []ProjectView{view}, ProjectOptions{Size: 256, Register: ProjectRegisterNone, FaceTexture: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.FaceColor == nil {
		t.Fatalf("no face texture; diagnostics %v", res.Diagnostics)
	}
	onFace := map[string]bool{}
	for _, pp := range collectProjectParts(b) {
		if tex := pp.p.Material.BaseColorTexture; tex != nil && tex.Image == res.FaceColor {
			onFace[strings.TrimSuffix(pp.p.Material.Name, "-face")] = true
		}
	}
	if !onFace["in-eye"] {
		t.Error("the sliver within the eye stayed in the atlas")
	}
	if onFace["above-eye"] {
		t.Error("the sliver above the eye moved into the face texture")
	}
}
