package scenefbx

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// celQuad is a drawable whose one part is a quad over the whole texture, its two triangles both of part k.
func celQuad(tex *image.NRGBA, k uint8) ([]ToonSrc, []ToonTri) {
	p := scenemodel.Part{Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
		Indices:   []uint32{0, 1, 2, 1, 3, 2},
	}}
	d := &scenemodel.Drawable{Parts: []scenemodel.Part{p}}
	srcs := []ToonSrc{{D: d, Tex: tex, Wpos: p.Mesh.Positions}}
	return srcs, []ToonTri{{V: [3]uint32{0, 1, 2}, Part: k}, {V: [3]uint32{1, 3, 2}, Part: k}}
}

func lumaAt(img *image.NRGBA, x, y int) float64 {
	c := img.NRGBAAt(x, y)
	return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
}

func TestFlattenToonImageKeepsStripesAndFlattensShading(t *testing.T) {
	const n = 64
	tex := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			// Pale blue cloth with shading painted across it, and a teal stripe three texels wide.
			v := uint8(200 + x/4 + (x*7+y*13)%3)
			c := color.NRGBA{R: v - 20, G: v - 5, B: v, A: 255}
			if y >= 30 && y < 33 {
				c = color.NRGBA{R: 40, G: 170, B: 180, A: 255}
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	srcs, tris := celQuad(tex, ToonCloth)
	flat, colors := FlattenToonTextures(srcs, tris, flatShares(1))
	out := flat[tex]
	if out == nil || len(colors[ToonCloth]) < 2 {
		t.Fatalf("flat %v, cloth colours %v: want a texture and the cloth's own and the stripe's colour", out != nil, colors[ToonCloth])
	}
	spread := func(img *image.NRGBA) float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for x := 4; x < n-4; x++ {
			l := lumaAt(img, x, 10)
			lo, hi = min(lo, l), max(hi, l)
		}
		return hi - lo
	}
	if before, after := spread(tex), spread(out); after > before/2 {
		t.Errorf("painted shading across the cloth spans %.1f, was %.1f: want it flattened", after, before)
	}
	if c := out.NRGBAAt(n/2, 31); c.G < c.R+80 || c.B < c.R+80 {
		t.Errorf("stripe = %v, want it kept teal", c)
	}
	// The result depends only on the inputs.
	again, _ := FlattenToonTextures(srcs, tris, flatShares(1))
	if !bytes.Equal(again[tex].Pix, out.Pix) {
		t.Error("a second flatten gave other texels")
	}
	// Strength 0 changes nothing.
	if none, _ := FlattenToonTextures(srcs, tris, flatShares(0)); len(none) != 0 {
		t.Error("strength 0 flattened")
	}
}

func TestFlattenToonImageDelightsSkinAndKeepsFeatures(t *testing.T) {
	const n = 64
	tex := image.NewNRGBA(image.Rect(0, 0, n, n))
	eye := color.NRGBA{R: 30, G: 60, B: 140, A: 255}
	for y := range n {
		for x := range n {
			// Skin with a shadow painted along it, darkening by a third, and a dark painted eye.
			d := uint8(x)
			c := color.NRGBA{R: 250 - d, G: 214 - d, B: 196 - d, A: 255}
			if x >= 40 && x < 48 && y >= 20 && y < 28 {
				c = eye
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	srcs, tris := celQuad(tex, toonSkin)
	flat, _ := FlattenToonTextures(srcs, tris, flatShares(1))
	out := flat[tex]
	if before, after := lumaAt(tex, 4, 50)-lumaAt(tex, 58, 50), lumaAt(out, 4, 50)-lumaAt(out, 58, 50); math.Abs(after) > before/4 {
		t.Errorf("skin across the painted shadow differs by %.1f, was %.1f: want the shadow divided out", after, before)
	}
	// Every step along the shadow is small, so no edge follows its lightness.
	for x := 1; x < n; x++ {
		if d := math.Abs(lumaAt(out, x, 50) - lumaAt(out, x-1, 50)); d > 4 {
			t.Fatalf("skin steps by %.1f at x %d", d, x)
		}
	}
	if c := out.NRGBAAt(44, 24); c.B < c.R+60 || lumaAt(out, 44, 24) > 120 {
		t.Errorf("painted eye = %v, want it kept dark blue", c)
	}
}

func TestToonOutlineAlpha(t *testing.T) {
	// One source: a hair strip from the crown (y 2) to its ends (y 1), and a face from the chin (y 1.5) up, with one triangle of painted ink.
	pos := []math3d.Vec3{{Y: 2}, {X: 1, Y: 2}, {Y: 1}, {Y: 1.5}, {X: 1, Y: 1.5}, {Y: 1.8}, {X: 2, Y: 1.8}, {X: 2.5, Y: 1.8}, {X: 2, Y: 1.9}}
	srcs := []ToonSrc{{Wpos: pos}}
	tris := []ToonTri{
		{V: [3]uint32{0, 1, 2}, Part: ToonHair, Color: [3]float32{0.6, 0.7, 0.8}},
		{V: [3]uint32{3, 4, 5}, Part: ToonFace, Color: [3]float32{0.95, 0.8, 0.72}},
		{V: [3]uint32{6, 7, 8}, Part: ToonFace, Color: [3]float32{0.05, 0.05, 0.08}},
	}
	head := ToonHeadShape{Center: math3d.Vec3{Y: 1.8}, ChinY: 1.5}
	a := ToonOutlineAlpha(srcs, tris, head, nil)
	hair, face := a[ToonHair][0], a[ToonFace][0]
	hairMax, faceMax := ToonPresets[ToonHair].OutlineMask.Max, ToonPresets[ToonFace].OutlineMask.Max
	if crown, end := hair[0]*hairMax, hair[2]*hairMax; math.Abs(float64(crown-1)) > 1e-6 || math.Abs(float64(end-ToonHairTipOutline)) > 1e-6 {
		t.Errorf("hair widths crown %v, end %v: want 1 and %v", crown, end, ToonHairTipOutline)
	}
	if chin, brow := face[3]*faceMax, face[5]*faceMax; math.Abs(float64(chin-ToonChinOutline)) > 1e-6 || math.Abs(float64(brow-1)) > 1e-6 {
		t.Errorf("face widths chin %v, brow %v: want %v and 1", chin, brow, ToonChinOutline)
	}
	if face[6] != 0 || face[8] != 0 {
		t.Errorf("ink widths = %v, want none", face[6:9])
	}
	if a[ToonCloth] != nil {
		t.Error("cloth, which has no outline mask, got widths")
	}
	if skin := a[toonSkin][0]; slices.ContainsFunc(skin, func(w float32) bool { return w != 1 }) {
		t.Errorf("skin widths = %v, want all whole", skin)
	}
}

func TestToonOutlineAlphaClearsTheFeatures(t *testing.T) {
	// A face facing +Z with an eye painted about (0.3, 1.8): its vertices on the eye draw no outline, those well clear of it all of theirs, and so does the back of the head behind it.
	pos := []math3d.Vec3{{X: 0.3, Y: 1.8, Z: 1}, {X: 0.32, Y: 1.82, Z: 1}, {X: 0.3, Y: 1.83, Z: 1}, {X: -0.8, Y: 1.8, Z: 0.5}, {X: -0.8, Y: 1.9, Z: 0.5}, {X: -0.7, Y: 1.8, Z: 0.5}, {X: 0.3, Y: 1.8, Z: -1}, {X: 0.32, Y: 1.82, Z: -1}, {X: 0.3, Y: 1.83, Z: -1}}
	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Z: 1}
		if pos[i].Z < 0 {
			nrm[i] = math3d.Vec3{Z: -1}
		}
	}
	srcs := []ToonSrc{{Wpos: pos, Wnrm: nrm}}
	skin := [3]float32{0.95, 0.8, 0.72}
	tris := []ToonTri{{V: [3]uint32{0, 1, 2}, Part: ToonFace, Color: skin}, {V: [3]uint32{3, 4, 5}, Part: ToonFace, Color: skin}, {V: [3]uint32{6, 7, 8}, Part: ToonFace, Color: skin}}
	head := ToonHeadShape{Center: math3d.Vec3{Y: 1.8}, Facing: math3d.Vec3{Z: 1}, ChinY: 1.2}
	face := ToonOutlineAlpha(srcs, tris, head, []ToonFeature{{Cx: 0.3, Cy: 1.8, Hw: 0.1, Hh: 0.05}})[ToonFace][0]
	if face[0] != 0 || face[1] != 0 {
		t.Errorf("eye widths = %v, want none", face[0:3])
	}
	for _, v := range []int{3, 4, 5, 6, 7, 8} {
		if w := face[v] * ToonPresets[ToonFace].OutlineMask.Max; math.Abs(float64(w-1)) > 1e-6 {
			t.Errorf("width of vertex %d away from the eye = %v, want 1", v, w)
		}
	}
}

// flatShares gives every part the same flatten strength.
func flatShares(s float32) [ToonPartCount]float32 {
	var out [ToonPartCount]float32
	for k := range out {
		out[k] = s
	}
	return out
}

func TestFlattenToonImageLeavesKeptPartsPainted(t *testing.T) {
	const n = 64
	tex := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			// Shaded cloth in the upper half, shaded skin in the lower, each with a gradient the delighting would take out.
			v := uint8(x)
			c := color.NRGBA{R: 180 - v, G: 200 - v, B: 240 - v, A: 255}
			if y >= n/2 {
				c = color.NRGBA{R: 250 - v, G: 214 - v, B: 196 - v, A: 255}
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	// Two triangles over the upper half's texels are cloth, two over the lower half's are skin.
	p := scenemodel.Part{Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 0.5}, {X: 1, Y: 0.5}, {Y: 1}, {X: 1, Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 0.5}, {X: 1, Y: 0.5}, {Y: 1}, {X: 1, Y: 1}},
	}}
	d := &scenemodel.Drawable{Parts: []scenemodel.Part{p}}
	srcs := []ToonSrc{{D: d, Tex: tex, Wpos: p.Mesh.Positions}}
	tris := []ToonTri{
		{V: [3]uint32{0, 1, 2}, Part: ToonCloth}, {V: [3]uint32{1, 3, 2}, Part: ToonCloth},
		{V: [3]uint32{2, 3, 4}, Part: toonSkin}, {V: [3]uint32{3, 5, 4}, Part: toonSkin},
	}
	all, _ := FlattenToonTextures(srcs, tris, flatShares(1))
	share := flatShares(1)
	share[toonSkin] = 0
	kept, colors := FlattenToonTextures(srcs, tris, share)
	if kept[tex] == nil {
		t.Fatal("no texture with the cloth delit")
	}
	if colors[toonSkin] != nil || len(colors[ToonCloth]) == 0 {
		t.Errorf("colours skin %v, cloth %v: want the cloth's alone", colors[toonSkin], colors[ToonCloth])
	}
	for _, y := range []int{4, 20} {
		for x := range n {
			if got, want := kept[tex].NRGBAAt(x, y), all[tex].NRGBAAt(x, y); got != want {
				t.Fatalf("cloth texel (%d, %d) = %v, want %v as with every part delit", x, y, got, want)
			}
		}
	}
	for _, y := range []int{44, 60} {
		for x := range n {
			if got, want := kept[tex].NRGBAAt(x, y), tex.NRGBAAt(x, y); got != want {
				t.Fatalf("kept skin texel (%d, %d) = %v, want it as painted, %v", x, y, got, want)
			}
		}
	}
	if lumaAt(all[tex], 4, 60)-lumaAt(all[tex], 58, 60) > (lumaAt(tex, 4, 60)-lumaAt(tex, 58, 60))/2 {
		t.Error("the skin's gradient survived delighting every part, so keeping it proves nothing")
	}
}
