package scene

import (
	"context"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestDelightBaseRemovesLighting shades two flat-coloured regions by a light from above and ambient occlusion, as a generator bakes them: delighting finds the light's direction, brings each region back to one colour at its lit brightness, and keeps each region's hue.
func TestDelightBaseRemovesLighting(t *testing.T) {
	albedo := [2][3]float64{{0.6, 0.4, 0.3}, {0.25, 0.4, 0.6}}
	const n = 4000
	base := make([]float32, 3*n)
	tex := make([]delightTexel, n)
	for o := range n {
		// Normals over the sphere, occlusion varying apart from them.
		z := 1 - 2*(float64(o)+0.5)/n
		r := math.Sqrt(1 - z*z)
		ph := float64(o) * 2.399963
		nn := [3]float64{r * math.Cos(ph), z, r * math.Sin(ph)}
		ao := 0.6 + 0.4*math.Abs(math.Sin(float64(o)*0.37))
		reg := int32(o % 2)
		s := math.Exp(0.35*nn[1] + 0.5*(ao-1))
		for ch := range 3 {
			base[3*o+ch] = float32(albedo[reg][ch] * s)
		}
		tex[o] = delightTexel{n: [3]float32{float32(nn[0]), float32(nn[1]), float32(nn[2])}, ao: float32(ao), region: reg}
	}
	rep := delightBase(base, tex, 1)
	if rep.Light[1] < 0.98 || rep.Explained < 0.95 || math.Abs(rep.Occlusion-0.5) > 0.05 || math.Abs(rep.Directional-0.7) > 0.05 {
		t.Fatalf("report %+v, want a light from +Y swinging 0.7, occlusion 0.5, explaining nearly all", rep)
	}
	for reg := range int32(2) {
		lo, hi := math.Inf(1), math.Inf(-1)
		for o := range n {
			if tex[o].region != reg {
				continue
			}
			lo, hi = min(lo, float64(base[3*o])), max(hi, float64(base[3*o]))
			if ratio := float64(base[3*o+2]) / float64(base[3*o]); math.Abs(ratio-albedo[reg][2]/albedo[reg][0]) > 1e-3 {
				t.Fatalf("region %d texel %d changed hue", reg, o)
			}
		}
		// Every texel of the region now has the region's red at the median facing, unoccluded: the normals spread evenly over the sphere, so the albedo itself.
		want := albedo[reg][0]
		if math.Abs(lo-want) > 0.02*want || math.Abs(hi-want) > 0.02*want {
			t.Errorf("region %d red spans %.3f..%.3f, want %.3f", reg, lo, hi, want)
		}
	}
}

// TestDelightRegionsDoNotFollowShading runs delighting end to end on one flat material shaded from above, with painted detail: delightRegionsOf must not split the material into lightness bands, whose per-region constants would absorb the lighting, so the fit recovers the light's full swing and the texels' spread falls to the painted detail's own.
func TestDelightRegionsDoNotFollowShading(t *testing.T) {
	albedo := [3]float64{0.55, 0.35, 0.3}
	const n = 6000
	base := make([]float32, 3*n)
	nrm := make([][3]float64, n)
	for o := range n {
		z := 1 - 2*(float64(o)+0.5)/n
		r := math.Sqrt(1 - z*z)
		ph := float64(o) * 2.399963
		nrm[o] = [3]float64{r * math.Cos(ph), z, r * math.Sin(ph)}
		detail := 0.12 * math.Sin(float64(o)*1.731)
		s := math.Exp(0.35*nrm[o][1] + detail)
		for ch := range 3 {
			base[3*o+ch] = float32(albedo[ch] * s)
		}
	}
	spread := func() float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for o := range n {
			lo, hi = min(lo, float64(base[3*o])), max(hi, float64(base[3*o]))
		}
		return hi / lo
	}
	before := spread()
	regions := delightRegionsOf(base, make([]int8, n))
	tex := make([]delightTexel, n)
	for o := range n {
		tex[o] = delightTexel{n: [3]float32{float32(nrm[o][0]), float32(nrm[o][1]), float32(nrm[o][2])}, ao: 1, region: regions[o]}
	}
	rep := delightBase(base, tex, 1)
	if math.Abs(rep.Directional-0.7) > 0.07 || rep.Explained < 0.8 || rep.Light[1] < 0.98 {
		t.Fatalf("report %+v over %d regions, want a light from +Y swinging 0.7 that explains most of the variance", rep, rep.Regions)
	}
	if after := spread(); after > 1.4 {
		t.Errorf("texel spread %.2fx -> %.2fx, want near the painted detail's 1.27x", before, after)
	}
}

// TestDelightRegionsKeepMaterialsApart keeps black and white apart, and two hues, while joining each one's shading.
func TestDelightRegionsKeepMaterialsApart(t *testing.T) {
	mats := [][3]float64{{0.02, 0.02, 0.02}, {0.8, 0.8, 0.8}, {0.6, 0.15, 0.1}, {0.1, 0.2, 0.6}}
	const per = 1000
	base := make([]float32, 3*per*len(mats))
	for m, c := range mats {
		for i := range per {
			s := math.Exp(0.6 * (float64(i)/per - 0.5))
			o := m*per + i
			for ch := range 3 {
				base[3*o+ch] = float32(c[ch] * s)
			}
		}
	}
	regions := delightRegionsOf(base, make([]int8, per*len(mats)))
	for m := range mats {
		r := regions[m*per]
		for i := range per {
			if regions[m*per+i] != r {
				t.Fatalf("material %d's shading splits into regions %d and %d", m, r, regions[m*per+i])
			}
		}
		for m2 := range m {
			if regions[m2*per] == r {
				t.Errorf("materials %d and %d share region %d", m2, m, r)
			}
		}
	}
}

// TestDelightBaseStrength scales the correction: half strength lands between the shaded input and the full correction, and 0 changes nothing.
func TestDelightBaseStrength(t *testing.T) {
	mk := func() ([]float32, []delightTexel) {
		const n = 800
		base := make([]float32, 3*n)
		tex := make([]delightTexel, n)
		for o := range n {
			y := 1 - 2*(float64(o)+0.5)/n
			s := float32(math.Exp(0.4 * y))
			base[3*o], base[3*o+1], base[3*o+2] = 0.4*s, 0.4*s, 0.4*s
			tex[o] = delightTexel{n: [3]float32{float32(math.Sqrt(1 - y*y)), float32(y), 0}, ao: 1}
		}
		return base, tex
	}
	at := func(strength float64) float32 {
		base, tex := mk()
		delightBase(base, tex, strength)
		return base[3*799] // the texel facing down, darkest
	}
	orig, _ := mk()
	none, half, full := at(0), at(0.5), at(1)
	if none != orig[3*799] {
		t.Errorf("strength 0 changed %v to %v", orig[3*799], none)
	}
	if !(half > none && half < full) {
		t.Errorf("half %.3f not between %.3f and %.3f", half, none, full)
	}
}

// TestMatchFillMovesRegionsToViews shifts a fill region to the views' mean colour where they paint it, everywhere in the region, and leaves a region the views never paint.
func TestMatchFillMovesRegionsToViews(t *testing.T) {
	const n = 2000
	fill := make([]float32, 3*n)
	view := make([]float32, 3*n)
	wsum := make([]float32, n)
	regions := make([]int32, n)
	for o := range n {
		regions[o] = int32(o % 2)
		fill[3*o], fill[3*o+1], fill[3*o+2] = 0.2, 0.3, 0.6
		if o < n/2 {
			// The views paint the first half: region 0 a lighter blue, region 1 not at all.
			if regions[o] == 0 {
				view[3*o], view[3*o+1], view[3*o+2] = 0.3, 0.45, 0.8
				wsum[o] = 1
			}
		}
	}
	if moved := matchFill(fill, view, wsum, regions, 0.15); moved != 1 {
		t.Fatalf("moved %d regions, want 1", moved)
	}
	for o := range n {
		c := [3]float32{fill[3*o], fill[3*o+1], fill[3*o+2]}
		if regions[o] == 0 {
			if math.Abs(float64(c[2])-0.8) > 0.01 || math.Abs(float64(c[0])-0.3) > 0.01 {
				t.Fatalf("region 0 texel %d is %v, want the views' 0.3, 0.45, 0.8", o, c)
			}
		} else if c != [3]float32{0.2, 0.3, 0.6} {
			t.Fatalf("region 1 texel %d changed to %v", o, c)
		}
	}
}

// TestRepairHairSkin mends hair colour on skin and skin colour on hair, and leaves kept texels and cloth alone.
func TestRepairHairSkin(t *testing.T) {
	cls := newPartClassifier(linearToOklab(testHair), linearToOklab(testSkin))
	set := func(b []float32, o int, c [3]float64) {
		b[3*o], b[3*o+1], b[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
	}
	base := make([]float32, 3*6)
	set(base, 0, testHair)               // hair colour on skin: mended
	set(base, 1, testSkin)               // skin on hair: mended
	set(base, 2, testHair)               // hair colour on skin, kept (an iris)
	set(base, 3, testHair)               // hair colour on cloth: left
	set(base, 4, testSkin)               // skin on skin: left
	set(base, 5, scale3(testHair, 0.12)) // the hair's deep shadow on skin, darker than hairLike reads: mended, not left as a stain
	group := []int8{groupSkin, groupHair, groupSkin, groupCloth, groupSkin, groupSkin}
	keep := []bool{false, false, true, false, false, false}
	if dark := linearToOklab(scale3(testHair, 0.12)); cls.hairLike(dark) || !cls.hairHue(dark) {
		t.Fatalf("the hair's shadow should fall outside hairLike but match hairHue")
	}
	if n := repairHairSkin(base, group, keep, cls); n != 3 {
		t.Fatalf("changed %d texels, want 3", n)
	}
	if dist3(got5(base), testSkin) > 0.02 {
		t.Errorf("the hair's shadow on skin became %v, want skin", got5(base))
	}
	got := func(o int) [3]float64 {
		return [3]float64{float64(base[3*o]), float64(base[3*o+1]), float64(base[3*o+2])}
	}
	if dist3(got(0), testSkin) > 0.02 || dist3(got(1), testHair) > 0.02 {
		t.Errorf("mended %v and %v, want skin and hair", got(0), got(1))
	}
	for _, o := range []int{2, 3} {
		if dist3(got(o), testHair) > 1e-6 {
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
	bake := func(fill ProjectFill) (*image.NRGBA, render3d.Mesh) {
		b := testBuilt(box)
		b.Drawables[0].Parts[0].Material.BaseColorTexture = &scenemodel.Texture{Name: "albedo", Image: img, Sampler: render3d.SamplerLinearClamp()}
		front := testView(ViewFront, 200, 200, image.Rect(50, 50, 150, 150), solid(testRed))
		res, err := ProjectBake(context.Background(), b, []ProjectView{front}, ProjectOptions{Size: 512, UV: ProjectUVUnwrap, Register: ProjectRegisterNone, Fill: fill, KeepFill: true})
		if err != nil {
			t.Fatal(err)
		}
		return res.BaseColor, b.Drawables[0].Parts[0].Mesh
	}
	// backAt is the atlas at parameter (s, t), with s + t >= 1, of the back face (face 1) through the new UVs: its first triangle, the mesh's third, has corners at (0, 1), (1, 1) and (1, 0), which an unwrap keeps in order.
	backAt := func(atlas *image.NRGBA, m render3d.Mesh, s, tt float32) color.NRGBA {
		vi := cornerIdx(m.Indices, 2)
		w0, w1, w2 := 1-s, s+tt-1, 1-tt
		u0, u1, u2 := m.UVs[vi[0]], m.UVs[vi[1]], m.UVs[vi[2]]
		return atlasAt(atlas, math3d.Vec2{X: u0.X*w0 + u1.X*w1 + u2.X*w2, Y: u0.Y*w0 + u1.Y*w1 + u2.Y*w2})
	}
	tex, tm := bake(ProjectFillTexture)
	// Two cells of the checker a quarter apart along s, on the triangle's side (s > 1 - t).
	a, b := backAt(tex, tm, 0.875, 0.625), backAt(tex, tm, 0.625, 0.625)
	if !(near(a, color.NRGBA{230, 210, 40, 255}, 40) || near(a, color.NRGBA{120, 40, 160, 255}, 40)) || near(a, b, 40) {
		t.Errorf("back face texels %v and %v, want the two checker colours", a, b)
	}
	// With nothing matched, the original fill reads the same texture texel by texel.
	orig, om := bake(ProjectFillOriginal)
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
	front := testView(ViewFront, 200, 200, image.Rect(50, 50, 150, 150), solid(testRed))
	res, err := ProjectBake(context.Background(), b, []ProjectView{front}, ProjectOptions{Size: 256, UV: ProjectUVKeep, Register: ProjectRegisterNone, Fill: ProjectFillTexture, KeepFill: true})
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
