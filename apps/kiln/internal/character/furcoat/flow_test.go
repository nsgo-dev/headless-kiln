package furcoat

import (
	"image"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// leans are the ways the tips of the coat that is the last part of b lean at the roots, both in the world, whose ball is in its rest pose.
func leans(b *scenemodel.Built) (roots, ways [][3]float64) {
	d := b.Drawables[0]
	p := &d.Parts[len(d.Parts)-1]
	shells := Shells(p)
	n := len(p.Mesh.Positions) / shells
	for v := range n {
		root, tip := array(p.Mesh.Positions[v]), array(p.Mesh.Positions[(shells-1)*n+v])
		out := unit(root)
		way := sub(tip, root)
		roots, ways = append(roots, root), append(ways, sub(way, scale(out, dot(way, out))))
	}
	return roots, ways
}

// TestShortFurFlowsFromTheNose grows the short fur of an animal: it lies away from the nose on every side of the body, is shorter round the face, and keeps within half the model's triangles.
func TestShortFurFlowsFromTheNose(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	o := Short(1, 40000)
	o.From = &[3]float64{0, 0, 0.55}
	st, err := Grow(b, d, func(pi, _ int) Cover { return Cover{Share: float64(1 - pi), Face: pi == 1} }, o)
	if err != nil {
		t.Fatal(err)
	}
	if st.Shells != shortShells || st.Triangles > 20000 || o.Length < 0.015 || o.Length > 0.03 {
		t.Fatalf("short fur of %+v: %+v", o, st)
	}
	roots, ways := leans(b)
	away, all, front, back := 0, 0, 0.0, 0.0
	for i, p := range roots {
		l := norm(ways[i])
		if norm(sub(p, [3]float64{0, 0, 0.45})) < 0.16 {
			front = max(front, l)
		}
		if p[2] < -0.1 && p[2] > -0.4 {
			back = max(back, l)
		}
		// At the far pole every way is away.
		if math.Abs(p[2]) > 0.4 || l < 1e-4 {
			continue
		}
		all++
		if ways[i][2] < 0 {
			away++
		}
	}
	if all == 0 || float64(away) < 0.97*float64(all) {
		t.Errorf("%d of %d strands lie away from the nose", away, all)
	}
	if front >= 0.9*back {
		t.Errorf("the fur leans %.4f m near the eye and %.4f m on the back", front, back)
	}
	if few := Short(1, 1000).Triangles; few != shortLeast {
		t.Errorf("a small model gets %d triangles of fur", few)
	}
}

// TestStrokes combs a ball across the front along one stroke: fur beside it lies along it, and fur far from it as the comb says.
func TestStrokes(t *testing.T) {
	b := pet(t)
	st, err := Grow(b, b.Drawables[0], onBody, Options{Length: 0.05, Comb: [3]float64{0, -1, 0}, Strokes: [][][3]float64{{{-0.3, 0, -0.45}, {0, 0, -0.5}, {0.3, 0, -0.45}}}})
	if err != nil {
		t.Fatal(err)
	}
	roots, ways := leans(b)
	near, far := 0, 0
	for i, p := range roots {
		w := unit(ways[i])
		switch {
		case norm(ways[i]) < 1e-3:
		case norm(sub(p, [3]float64{0, 0, -0.5})) < 0.1:
			near++
			if w[0] < 0.5 {
				t.Errorf("beside the stroke, at %.2f, fur lies along %.2f", p, w)
			}
		case p[2] > 0 && math.Abs(p[1]) < 0.2 && math.Abs(p[0]) > 0.3:
			far++
			if w[1] > -0.5 {
				t.Errorf("away from the stroke, at %.2f, fur lies along %.2f", p, w)
			}
		}
	}
	if near == 0 || far == 0 {
		t.Fatalf("%d roots near the stroke and %d far from it, of %+v", near, far, st)
	}
}

// TestColourMap paints a ball with a thin dark line: the coat gets a map that shows it, the same one every time, and a plain ball none.
func TestColourMap(t *testing.T) {
	lined := func() (*scenemodel.Built, Stats) {
		b := pet(t)
		img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
		for i := range img.Pix {
			img.Pix[i] = 255
		}
		for y := 250; y < 262; y++ {
			for x := range 512 {
				copy(img.Pix[img.PixOffset(x, y):], []uint8{20, 20, 20})
			}
		}
		b.Drawables[0].Parts[0].Material.BaseColorTexture = &scenemodel.Texture{Name: "line", Image: img}
		return b, grow(t, b, Options{Length: 0.02, Triangles: 8000})
	}
	b, st := lined()
	if st.MapWidth == 0 || st.MapHeight == 0 {
		t.Fatalf("no colour map: %+v", st)
	}
	p := &b.Drawables[0].Parts[2]
	dark, light := 0, 0
	img := p.Material.BaseColorTexture.Image
	for y := range st.MapHeight {
		for x := range st.MapWidth {
			if r, _, _, _ := img.At(x, y).RGBA(); r < 0x3000 {
				dark++
			} else if r > 0xa000 {
				light++
			}
		}
	}
	if dark == 0 || light < 5*dark {
		t.Errorf("the map has %d dark texels and %d light ones", dark, light)
	}
	if Shells(p) != st.Shells {
		t.Errorf("a coat with a map is %d shells, not %d", Shells(p), st.Shells)
	}
	again, _ := lined()
	if !reflect.DeepEqual(img, again.Drawables[0].Parts[2].Material.BaseColorTexture.Image) {
		t.Error("two runs drew different maps")
	}
	if st := grow(t, pet(t), Options{Length: 0.02, Triangles: 8000}); st.MapWidth != 0 {
		t.Errorf("a plain ball got a map: %+v", st)
	}
}

// TestLeft checks that Left tells what On puts back.
func TestLeft(t *testing.T) {
	b := pet(t)
	grow(t, b, Options{Length: 0.05, Shells: 12})
	l := LevelsOf(b)
	for _, share := range []float64{1, 0.5, 0.1} {
		want, shells := l.Left(share)
		l.Off()
		got, _, err := l.On(share)
		if err != nil || got != want || Shells(&b.Drawables[0].Parts[2]) != shells {
			t.Errorf("share %g: %d triangles in %d shells, want %d in %d: %v", share, got, Shells(&b.Drawables[0].Parts[2]), want, shells, err)
		}
		l.Reset()
	}
}

// TestCoatNames checks which names are fur, an animal's markings or a person's.
func TestCoatNames(t *testing.T) {
	for name, want := range map[string][3]bool{"fur": {true}, "brown_fur": {true, true}, "red_fur": {true}, "DarkFur": {true, true}, "furniture": {}, "further": {}, "belly": {false, true}, "ears": {false, true}, "cream": {false, true}, "paw": {}, "skin": {false, false, true}, "hair": {false, false, true}, "steel": {}} {
		if got := [3]bool{FurName(name), PeltName(name), PersonName(name)}; got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

// TestLinesStayClear grows fur round a thin line painted across a ball: none stands on it or leans over it, the coat there is the surface itself with the line in its place, and a length away the fur is as long as without one.
func TestLinesStayClear(t *testing.T) {
	const length = 0.03
	b := pet(t)
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y := 253; y < 259; y++ {
		for x := range 512 {
			copy(img.Pix[img.PixOffset(x, y):], []uint8{20, 20, 20})
		}
	}
	d := b.Drawables[0]
	d.Parts[0].Material.BaseColorTexture = &scenemodel.Texture{Name: "line", Image: img}
	ball := d.Parts[0].Mesh.Positions
	o := Options{Length: length, Triangles: 40000}
	st, err := Grow(b, d, func(pi, v int) Cover {
		if pi != 0 {
			return Cover{}
		}
		return Cover{Share: 1, Line: max(1-math.Abs(float64(ball[v].Y))/length, 0)}
	}, o)
	if err != nil {
		t.Fatal(err)
	}
	if st.MapWidth == 0 {
		t.Fatalf("a coat with a line in it has no colour map: %+v", st)
	}
	p := &d.Parts[2]
	n := len(p.Mesh.Positions) / st.Shells
	on, off := 0.0, 0.0
	solid, dark := 0, 0
	tex := p.Material.BaseColorTexture.Image.(*image.NRGBA)
	for v := range n {
		root, tip := array(p.Mesh.Positions[v]), array(p.Mesh.Positions[len(p.Mesh.Positions)-n+v])
		stands := norm(sub(tip, root))
		switch away := math.Abs(root[1]); {
		case norm(sub(root, [3]float64{0, 0, 0.45})) < 0.2:
			// The eye shortens the fur round it.
		case away < 0.004:
			on = max(on, stands)
			at := tex.NRGBAAt(int(p.Mesh.UVs[v].X*float32(st.MapWidth)), int(p.Mesh.UVs[v].Y*float32(st.MapHeight)))
			if at.A > 250 {
				solid++
			}
			if at.R < 60 {
				dark++
			}
		case away > 4*length && away < 0.4:
			off = max(off, stands)
		}
	}
	if on > 0.12*length || off < 0.6*length {
		t.Errorf("fur of %.4f m stands on the line and of %.4f m away from it, which is %.3f m long", on, off, length)
	}
	if solid == 0 || dark == 0 {
		t.Errorf("of the corners on the line %d are solid and %d dark", solid, dark)
	}
}

// TestThinEdge grows fur on a disc as thin as an ear: round its rim, where the disc is as thick as it is wide along the normal, it is as short as on the faces beside it and changes little from place to place, so the outline stays a clean curve.
func TestThinEdge(t *testing.T) {
	const length = 0.05
	b := pet(t)
	d := b.Drawables[0]
	part := &d.Parts[0]
	for i, p := range part.Mesh.Positions {
		part.Mesh.Positions[i].X = p.X * 0.08
		n := math3d.Vec3{X: p.X / 0.08, Y: p.Y, Z: p.Z}
		part.Mesh.Normals[i] = n.Scale(1 / n.Len())
	}
	st := grow(t, b, Options{Length: length, Clump: 0.5, Triangles: 60000})
	p := &d.Parts[2]
	n := len(p.Mesh.Positions) / st.Shells
	lo, hi := math.Inf(1), 0.0
	for v := range n {
		root, tip := array(p.Mesh.Positions[v]), array(p.Mesh.Positions[len(p.Mesh.Positions)-n+v])
		// The lowest fur keeps off the floor and the eye shortens what is round it.
		if math.Hypot(root[1], root[2]) < 0.47 || root[1] < 0 || norm(sub(root, [3]float64{0, 0, 0.45})) < 0.25 {
			continue
		}
		l := norm(sub(tip, root))
		lo, hi = min(lo, l), max(hi, l)
	}
	if hi > 0.35*length || hi == 0 || hi-lo > 0.15*length {
		t.Errorf("the fur round the rim is %.4f to %.4f m long, of %.3f m", lo, hi, length)
	}
}
