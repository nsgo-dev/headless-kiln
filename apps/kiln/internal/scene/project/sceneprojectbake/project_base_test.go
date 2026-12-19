package sceneprojectbake

import (
	"context"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// testTexture is a 64 x 64 texture painted by paint at each texel's UV centre.
func testTexture(paint func(u, v float64) color.NRGBA) *scenemodel.Texture {
	const s = 64
	img := image.NewNRGBA(image.Rect(0, 0, s, s))
	for y := range s {
		for x := range s {
			img.SetNRGBA(x, y, paint((float64(x)+0.5)/s, (float64(y)+0.5)/s))
		}
	}
	return &scenemodel.Texture{Name: "test", Image: img, Sampler: render3d.SamplerLinearClamp()}
}

// triCentre is the UV centroid of mesh m's triangle tri.
func triCentre(m *render3d.Mesh, tri int) math3d.Vec2 {
	var uv math3d.Vec2
	for _, v := range sceneproject.CornerIdx(m.Indices, tri) {
		uv = uv.Add(m.UVs[v].Scale(1.0 / 3))
	}
	return uv
}

// overlappingBoxes is two boxes whose UVs overlap, so a bake unwraps them; the first is the one under test.
func overlappingBoxes() *scenemodel.Built {
	a := testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0, 0.6, 0}, [2]float32{0, 0}, 1.0/3)
	b := testBox([3]float32{0.1, 0, -0.5}, [3]float32{0.6, 0.6, 0}, [2]float32{0, 0}, 1.0/3)
	return testBuilt(a, b)
}

// TestProjectBakeMirroredPart paints a cube placed by a mirroring scale(-1, 1, 1), whose world winding is reversed: the views facing it still paint it, with the front's halves where the view shows them.
func TestProjectBakeMirroredPart(t *testing.T) {
	b := testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, [2]float32{0, 0}, 1.0/3))
	b.Drawables[0].Node.SetScale(math3d.Vec3{X: -1, Y: 1, Z: 1})
	sub := image.Rect(50, 50, 150, 150)
	front := testView(scenecore4.ViewFront, 200, 200, sub, func(x, _ int) color.NRGBA {
		if x < 100 {
			return testRed
		}
		return testBlue
	})
	back := testView(scenecore4.ViewBack, 200, 200, sub, solid(testGreen))
	res, err := ProjectBake(context.Background(), b, []sceneproject.ProjectView{front, back}, sceneproject.ProjectOptions{Size: 256, UV: sceneproject.ProjectUVKeep, Register: sceneproject.ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	uv := func(f int, s, t float32) math3d.Vec2 { return testBoxUV([2]float32{0, 0}, 1.0/3, f, s, t) }
	// The mirror turns face 0's s from +x to -x, so its first quarter lies on the right of the front view.
	for _, c := range []struct {
		f    int
		s, t float32
		want color.NRGBA
	}{{0, 0.25, 0.5, testBlue}, {0, 0.75, 0.5, testRed}, {1, 0.5, 0.5, testGreen}} {
		if got := atlasAt(res.BaseColor, uv(c.f, c.s, c.t)); !near(got, c.want, 6) {
			t.Errorf("face %d at %v,%v: %v, want %v", c.f, c.s, c.t, got, c.want)
		}
	}
	if res.Seen < 0.3 {
		t.Errorf("seen %v, want the front and back", res.Seen)
	}
}

// TestProjectBakeKeepsAlpha paints a cutout box whose base colour texture is transparent on part of its front: the atlas carries that alpha over the model's own UVs and through an unwrap, the material stays a cutout, and the box hides nothing behind it from the views.
func TestProjectBakeKeepsAlpha(t *testing.T) {
	cutout := testTexture(func(u, _ float64) color.NRGBA {
		if u < 1.0/6 {
			return color.NRGBA{255, 255, 255, 0}
		}
		return color.NRGBA{255, 255, 255, 255}
	})
	front := testView(scenecore4.ViewFront, 200, 200, image.Rect(40, 60, 160, 140), solid(testRed))
	for _, c := range []struct {
		name  string
		built *scenemodel.Built
		uv    sceneproject.ProjectUV
	}{
		{"kept", testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0, 0.6, 0}, [2]float32{0, 0}, 1.0/3)), sceneproject.ProjectUVKeep},
		{"unwrapped", overlappingBoxes(), sceneproject.ProjectUVAuto},
	} {
		p := &c.built.Drawables[0].Parts[0]
		p.Material.BaseColorTexture = cutout
		p.Material.AlphaMode, p.Material.AlphaCutoff = render3d.AlphaMask, 0.5
		res, err := ProjectBake(context.Background(), c.built, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 256, UV: c.uv, Register: sceneproject.ProjectRegisterNone})
		if err != nil {
			t.Fatal(err)
		}
		if res.UV != c.name {
			t.Fatalf("uv %q, want %s", res.UV, c.name)
		}
		p = &c.built.Drawables[0].Parts[0]
		if p.Material.AlphaMode != render3d.AlphaMask {
			t.Errorf("%s: alpha mode %v", c.name, p.Material.AlphaMode)
		}
		// Face 0's first triangle centres at s = 2/3, where the texture is opaque, its second at s = 1/3, where it is transparent.
		if a := atlasAt(res.BaseColor, triCentre(&p.Mesh, 0)).A; a != 255 {
			t.Errorf("%s: the opaque texel has alpha %d", c.name, a)
		}
		if a := atlasAt(res.BaseColor, triCentre(&p.Mesh, 1)).A; a != 0 {
			t.Errorf("%s: the cut-out texel has alpha %d", c.name, a)
		}
	}

	// A cutout box in front of an opaque one leaves the opaque box's front seen.
	cell := float32(1.0 / 6)
	b := testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0}, [2]float32{0, 0}, cell), testBox([3]float32{-0.2, 0.3, 0.3}, [3]float32{0.2, 0.7, 0.5}, [2]float32{0, 0.5}, cell))
	b.Drawables[0].Parts[1].Material.AlphaMode = render3d.AlphaBlend
	res, err := ProjectBake(context.Background(), b, []sceneproject.ProjectView{testView(scenecore4.ViewFront, 200, 200, image.Rect(50, 50, 150, 150), solid(testRed))}, sceneproject.ProjectOptions{Size: 256, UV: sceneproject.ProjectUVKeep, Register: sceneproject.ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	if c := atlasAt(res.Coverage, testBoxUV([2]float32{0, 0}, cell, 0, 0.5, 0.5)); c != (color.NRGBA{48, 190, 90, 255}) {
		t.Errorf("the opaque box behind a blended one is %v on the coverage map, want seen", c)
	}
}

// TestProjectBakeFillOriginalTexture fills a cube's unseen back from its own texture, a blue square inside the back face whose corners are yellow: the square survives at every texel over the model's UVs and through an unwrap, where colours read at the vertices would leave only yellow.
func TestProjectBakeFillOriginalTexture(t *testing.T) {
	yellow, blue := color.NRGBA{230, 200, 20, 255}, color.NRGBA{30, 40, 220, 255}
	// Face 1 fills the cell from u = 1/3 to 2/3 and v = 0 to 1/3 with a margin; the square covers its middle.
	tex := testTexture(func(u, v float64) color.NRGBA {
		if u > 0.39 && u < 0.61 && v > 0.06 && v < 0.27 {
			return blue
		}
		return yellow
	})
	front := testView(scenecore4.ViewFront, 200, 200, image.Rect(40, 60, 160, 140), solid(testRed))
	for _, c := range []struct {
		name  string
		built *scenemodel.Built
		uv    sceneproject.ProjectUV
	}{
		{"kept", testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0, 0.6, 0}, [2]float32{0, 0}, 1.0/3)), sceneproject.ProjectUVKeep},
		{"unwrapped", overlappingBoxes(), sceneproject.ProjectUVAuto},
	} {
		c.built.Drawables[0].Parts[0].Material.BaseColorTexture = tex
		res, err := ProjectBake(context.Background(), c.built, []sceneproject.ProjectView{front}, sceneproject.ProjectOptions{Size: 256, UV: c.uv, Register: sceneproject.ProjectRegisterNone, Fill: sceneproject.ProjectFillOriginal})
		if err != nil {
			t.Fatal(err)
		}
		if res.UV != c.name {
			t.Fatalf("uv %q, want %s", res.UV, c.name)
		}
		m := &c.built.Drawables[0].Parts[0].Mesh
		// Triangles 2 and 3 are the back face's, centred at s, t = 2/3 and 1/3, both inside the square.
		for _, tri := range []int{2, 3} {
			if got := atlasAt(res.BaseColor, triCentre(m, tri)); !near(got, blue, 8) {
				t.Errorf("%s: back triangle %d is %v, want the texture's blue", c.name, tri, got)
			}
		}
	}
}
