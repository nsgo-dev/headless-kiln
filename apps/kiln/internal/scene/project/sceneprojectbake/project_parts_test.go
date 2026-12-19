package sceneprojectbake

import (
	"context"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Test colours of a generated character: pale blue hair, pale skin, dark blue eyes and white cloth.
var (
	testHair  = [3]float64{0.38, 0.50, 0.57}
	testSkin  = [3]float64{0.90, 0.65, 0.56}
	testEye   = [3]float64{0.03, 0.06, 0.35}
	testWhite = [3]float64{0.85, 0.86, 0.88}
)

// testCharacter is headMesh coloured as a character's head, vertex by vertex: hair over the crown and the back, skin on the face with two dark eyes, and a patch of hair colour on the jaw where a generator lets the hair bleed; under it a white shirt box and, far below, a skirt box the hair's colour.
func testCharacter() *scenemodel.Built {
	return sceneclothedit2.WrapSculptAsScene("character", testCharacterParts()).Built
}

func testPaint(m render3d.Mesh, c [3]float64) []math3d.Vec4 {
	out := make([]math3d.Vec4, len(m.Positions))
	for i := range out {
		out[i] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
	}
	return out
}

func testCharacterParts() []scenemodel.Part {
	head := headMesh(false)
	vc := make([]math3d.Vec4, len(head.Positions))
	for v, p := range head.Positions {
		d := scenesculpt.Unit3([3]float64{float64(p.X) / 0.075, (float64(p.Y) - 1.6) / 0.11, float64(p.Z) / 0.095})
		c := testSkin
		switch {
		case scenesculpt.Dist3(d, scenesculpt.Unit3([3]float64{0.35, 0.12, 0.93})) < 0.13 || scenesculpt.Dist3(d, scenesculpt.Unit3([3]float64{-0.35, 0.12, 0.93})) < 0.13:
			c = testEye
		case scenesculpt.Dist3(d, scenesculpt.Unit3([3]float64{0.55, -0.55, 0.62})) < 0.18:
			c = testHair // bleed on the jaw
		case d[1] > 0.45 || d[2] < -0.1:
			c = testHair
		}
		vc[v] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
	}
	shirt := testBox([3]float32{-0.12, 1.25, -0.06}, [3]float32{0.12, 1.47, 0.06}, [2]float32{0, 0.5}, 1.0/6)
	skirt := testBox([3]float32{-0.15, 0.7, -0.15}, [3]float32{0.15, 0.95, 0.15}, [2]float32{0.5, 0.5}, 1.0/6)
	white := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	return []scenemodel.Part{
		{Mesh: head, Material: white, VertexColors: vc},
		{Mesh: shirt, Material: white, VertexColors: testPaint(shirt, testWhite)},
		{Mesh: skirt, Material: white, VertexColors: testPaint(skirt, testHair)},
	}
}

// TestSegmentProjectParts labels the test character: the crown is hair, the middle of the face is face, the eyes are eyes, the hair colour bled on the jaw is face rather than hair, the shirt is cloth, and the skirt of the hair's colour, far from the head, is cloth.
func TestSegmentProjectParts(t *testing.T) {
	b := testCharacter()
	parts := sceneproject.CollectProjectParts(b)
	srcs, err := sceneproject.CaptureProjectBase(context.Background(), parts, map[*scenemodel.Texture]*scenecore4.BakeTex{})
	if err != nil {
		t.Fatal(err)
	}
	seg, err := sceneproject.SegmentProjectParts(context.Background(), b, parts, sceneproject.ProjectBaseList(parts, srcs))
	if err != nil {
		t.Fatal(err)
	}
	// label is the part of the head's triangle nearest direction d from the head's centre.
	head := parts[0]
	label := func(d [3]float64) uint8 {
		d = scenesculpt.Unit3(d)
		best, bt := math.Inf(1), 0
		for tri := range sceneproject.ProjectTriCount(&head.P.Mesh) {
			vi := sceneproject.CornerIdx(head.P.Mesh.Indices, tri)
			c := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(head.Pos[vi[0]], head.Pos[vi[1]]), head.Pos[vi[2]]), 1.0/3)
			cd := scenesculpt.Unit3([3]float64{c[0] / 0.075, (c[1] - 1.6) / 0.11, c[2] / 0.095})
			if dd := scenesculpt.Dist3(cd, d); dd < best {
				best, bt = dd, tri
			}
		}
		return seg.Labels[0][bt]
	}
	for _, c := range []struct {
		name string
		d    [3]float64
		want uint8
	}{
		{"crown", [3]float64{0, 1, 0.1}, sceneproject.PartHair},
		{"back of the head", [3]float64{0, 0.2, -1}, sceneproject.PartHair},
		{"cheek", [3]float64{0.25, -0.15, 0.95}, sceneproject.PartFace},
		{"eye", [3]float64{0.35, 0.12, 0.93}, sceneproject.PartEyes},
		{"jaw bleed", [3]float64{0.55, -0.55, 0.62}, sceneproject.PartFace},
	} {
		if got := label(c.d); got != c.want {
			t.Errorf("%s is %s, want %s", c.name, sceneproject.ProjectPartNames[got], sceneproject.ProjectPartNames[c.want])
		}
	}
	for pi, name := range []string{"", "shirt", "skirt"} {
		if pi == 0 {
			continue
		}
		for tri, l := range seg.Labels[pi] {
			if l != sceneproject.PartCloth {
				t.Fatalf("%s triangle %d is %s, want cloth", name, tri, sceneproject.ProjectPartNames[l])
			}
		}
	}
	if seg.Report.Shares["hair"] <= 0 || seg.Report.Face == nil {
		t.Errorf("report %+v", seg.Report)
	}

	// Splitting keeps every triangle once, in parts named after their labels.
	before := 0
	for _, pp := range parts {
		before += sceneproject.ProjectTriCount(&pp.P.Mesh)
	}
	if err := sceneproject.SplitProjectParts(b, parts, seg.Labels); err != nil {
		t.Fatal(err)
	}
	after, names := 0, map[string]int{}
	ids := map[uint32]bool{}
	for _, pp := range sceneproject.CollectProjectParts(b) {
		after += sceneproject.ProjectTriCount(&pp.P.Mesh)
		names[pp.P.Material.Name]++
		if err := pp.P.Mesh.Validate(); err != nil {
			t.Fatal(err)
		}
		if ids[pp.P.MeshID] {
			t.Errorf("mesh ID %d is used twice", pp.P.MeshID)
		}
		ids[pp.P.MeshID] = true
	}
	if after != before {
		t.Errorf("split kept %d of %d triangles", after, before)
	}
	for _, n := range []string{"hair", "face", "eyes", "cloth"} {
		if names[n] == 0 {
			t.Errorf("no part named %s among %v", n, names)
		}
	}
}

// TestSegmentProjectPartsLockOffCheek adds to the test character a lock of hair hanging in front of the cheek, inside the box where the middle of the face is forced to skin and apart from the rest of the hair: it stands off the skull, so all of it is hair, while the hair colour bled onto the jaw, lying on the skull, is still face.
func TestSegmentProjectPartsLockOffCheek(t *testing.T) {
	ps := testCharacterParts()
	lock := testBox([3]float32{0.015, 1.55, 0.1}, [3]float32{0.03, 1.63, 0.11}, [2]float32{0.5, 0}, 1.0/6)
	ps = append(ps, scenemodel.Part{Mesh: lock, Material: ps[0].Material, VertexColors: testPaint(lock, testHair)})
	b := sceneclothedit2.WrapSculptAsScene("character", ps).Built
	parts := sceneproject.CollectProjectParts(b)
	srcs, err := sceneproject.CaptureProjectBase(context.Background(), parts, map[*scenemodel.Texture]*scenecore4.BakeTex{})
	if err != nil {
		t.Fatal(err)
	}
	seg, err := sceneproject.SegmentProjectParts(context.Background(), b, parts, sceneproject.ProjectBaseList(parts, srcs))
	if err != nil {
		t.Fatal(err)
	}
	for tri, l := range seg.Labels[3] {
		if u, v, w := seg.Face.Coords(parts[3].Pos[sceneproject.CornerIdx(parts[3].P.Mesh.Indices, tri)[0]]); l != sceneproject.PartHair {
			t.Fatalf("lock triangle %d at u %.2f v %.2f w %.2f is %s, want hair", tri, u, v, w, sceneproject.ProjectPartNames[l])
		}
	}
	jaw := 0
	for tri, l := range seg.Labels[0] {
		vi := sceneproject.CornerIdx(parts[0].P.Mesh.Indices, tri)
		c := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(parts[0].Pos[vi[0]], parts[0].Pos[vi[1]]), parts[0].Pos[vi[2]]), 1.0/3)
		if scenesculpt.Dist3(scenesculpt.Unit3([3]float64{c[0] / 0.075, (c[1] - 1.6) / 0.11, c[2] / 0.095}), scenesculpt.Unit3([3]float64{0.55, -0.55, 0.62})) < 0.1 {
			if l != sceneproject.PartFace {
				t.Errorf("jaw bleed triangle %d is %s, want face", tri, sceneproject.ProjectPartNames[l])
			}
			jaw++
		}
	}
	if jaw == 0 {
		t.Fatal("no triangle on the jaw bleed")
	}
}

// TestPartClassifierByHue tells pale colours apart by hue and chroma: white is neither the pale skin nor the pale hair, a darker skin still matches the skin, and a saturated teal trim is not the hair.
func TestPartClassifierByHue(t *testing.T) {
	cls := sceneproject.NewPartClassifier(scenecore3.LinearToOklab(testHair), scenecore3.LinearToOklab(testSkin))
	lab := func(c [3]float64) [3]float64 { return scenecore3.LinearToOklab(c) }
	if cls.SkinLike(lab(testWhite)) || cls.HairLike(lab(testWhite)) {
		t.Error("white matches a seed")
	}
	if !cls.SkinLike(lab(scenesculpt.Scale3(testSkin, 0.6))) || cls.HairLike(lab(scenesculpt.Scale3(testSkin, 0.6))) {
		t.Error("shaded skin is not skin")
	}
	if !cls.HairLike(lab(testHair)) || cls.SkinLike(lab(testHair)) {
		t.Error("hair is not hair")
	}
	if cls.HairLike(lab([3]float64{0.02, 0.45, 0.6})) {
		t.Error("a saturated teal is hair")
	}
}

// TestProjectBakePartsMasksViews paints the test character from a front view with a lock of the hair's colour drawn over the left cheek, where the model has a face: with -parts the face keeps the skin colour there from the model's own colour, while without parts the hair colour lands on the face.
func TestProjectBakePartsMasksViews(t *testing.T) {
	faceColour := func(parts bool) color.NRGBA {
		b := testCharacter()
		hair := color.NRGBA{scenesculpt.LinearToSRGBByte(testHair[0]), scenesculpt.LinearToSRGBByte(testHair[1]), scenesculpt.LinearToSRGBByte(testHair[2]), 255}
		skin := color.NRGBA{scenesculpt.LinearToSRGBByte(testSkin[0]), scenesculpt.LinearToSRGBByte(testSkin[1]), scenesculpt.LinearToSRGBByte(testSkin[2]), 255}
		white := color.NRGBA{scenesculpt.LinearToSRGBByte(testWhite[0]), scenesculpt.LinearToSRGBByte(testWhite[1]), scenesculpt.LinearToSRGBByte(testWhite[2]), 255}
		// The model is 1.01 m tall (0.7 to 1.71) over 404 pixels: 4 mm a pixel, the head's top at pixel 0.
		const mpp = 0.0025
		front := testView(scenecore4.ViewFront, 160, 420, image.Rect(0, 0, 160, 420), func(x, y int) color.NRGBA {
			wx, wy := (float64(x)+0.5-80)*mpp, 1.71-(float64(y)+0.5)*mpp
			switch {
			case wy > 1.49:
				if wx > 0.015 && wx < 0.06 && wy > 1.54 && wy < 1.61 {
					return hair // a lock drawn over the left cheek
				}
				if math.Abs(wx) < 0.07 && wy < 1.66 {
					return skin
				}
				return hair
			case wy > 1.25:
				return white
			}
			return hair
		})
		front.MetresPerPixel, front.AnchorPixel, front.AnchorPoint = mpp, [2]float64{80, 420}, math3d.Vec3{Y: 1.71 - 420*mpp}
		res, err := ProjectBake(context.Background(), b, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 256, UV: sceneproject.ProjectUVUnwrap, Register: sceneproject.ProjectRegisterNone, Fill: sceneproject.ProjectFillTexture, Parts: parts, KeepFill: true})
		if err != nil {
			t.Fatal(err)
		}
		// Average the atlas over the face's left cheek through its surface point.
		var sum [3]float64
		n := 0
		for _, pp := range sceneproject.CollectProjectParts(b) {
			m := &pp.P.Mesh
			for v, p := range pp.Pos {
				if p[0] > 0.02 && p[0] < 0.05 && p[1] > 1.55 && p[1] < 1.6 && p[2] > 0.07 {
					c := atlasAt(res.BaseColor, m.UVs[v])
					sum = scenecore1.Add3(sum, [3]float64{float64(c.R), float64(c.G), float64(c.B)})
					n++
				}
			}
		}
		if n == 0 {
			t.Fatal("no cheek vertices")
		}
		return color.NRGBA{uint8(sum[0] / float64(n)), uint8(sum[1] / float64(n)), uint8(sum[2] / float64(n)), 255}
	}
	without, with := faceColour(false), faceColour(true)
	// Skin is redder than blue; the hair bluer than red.
	if !(int(without.B) > int(without.R)) {
		t.Errorf("without -parts the cheek is %v, want the hair's colour from the view", without)
	}
	if !(int(with.R) > int(with.B)+40) {
		t.Errorf("with -parts the cheek is %v, want skin", with)
	}
}
