package faceart

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
)

// testEye is an anime eye about c in concept pixels, its inner corner toward the image's centre, mid.
func testEye(c Pt, mid float64) Eye {
	dir := 1.0
	if c.X < mid {
		dir = -1
	}
	inner, outer := Pt{c.X - dir*20, c.Y + 3}, Pt{c.X + dir*20, c.Y - 2}
	var e Eye
	e.Inner, e.Outer = inner, outer
	for i := range EyeSamples {
		t := float64(i) / (EyeSamples - 1)
		p := lerpPt(inner, outer, t)
		e.Upper = append(e.Upper, Pt{p.X, p.Y - 14*math.Sin(math.Pi*t)})
		e.Lower = append(e.Lower, Pt{p.X, p.Y + 11*math.Sin(math.Pi*t)})
		e.Lash = append(e.Lash, 1+4*math.Sin(math.Pi*t))
		e.LowerLash = append(e.LowerLash, 0)
	}
	e.LowerLash[EyeSamples-2] = 1.5
	e.Wing = Pt{outer.X + dir*6, outer.Y - 4}
	e.Iris = Ellipse{Pt{c.X, c.Y}, 12, 13.4}
	e.Pupil = Ellipse{Pt{c.X, c.Y + 1}, 4, 6}
	e.Highlights = []Ellipse{{Pt{c.X + 3, c.Y - 6}, 2.5, 2.5}}
	e.IrisTop, e.IrisBottom, e.IrisRim, e.PupilColor = RGB{0.2, 0.3, 0.6}, RGB{0.5, 0.75, 0.95}, RGB{0.15, 0.2, 0.4}, RGB{0.1, 0.12, 0.3}
	e.LashColor, e.LowerLashColor, e.White = RGB{0.22, 0.15, 0.14}, RGB{0.4, 0.3, 0.3}, RGB{0.97, 0.97, 1}
	return e
}

// testFace is a concept face shaped like an anime front view's, 1.07 mm a pixel on the head of testShape.
func testFace() (*Face, Frame, basebody.Shape) {
	f := &Face{Skin: RGB{0.98, 0.88, 0.82}, Blush: RGB{0.97, 0.75, 0.72}, BlushR: 9}
	f.Eyes[0], f.Eyes[1] = testEye(Pt{464, 162}, 505), testEye(Pt{545, 158}, 505)
	for k, c := range []Pt{{462, 128}, {548, 124}} {
		dir := 1.0
		if k == 0 {
			dir = -1
		}
		for i := range 9 {
			t := float64(i) / 8
			f.Brows[k].Line = append(f.Brows[k].Line, Pt{c.X + dir*(t-0.5)*36, c.Y - 4*math.Sin(math.Pi*t)})
			f.Brows[k].Thick = append(f.Brows[k].Thick, 3-1.5*t)
		}
		f.Brows[k].Color = RGB{0.6, 0.65, 0.68}
	}
	for i := range 13 {
		t := float64(i) / 12
		f.Mouth.Line = append(f.Mouth.Line, Pt{490 + 30*t, 207 + 3*math.Sin(math.Pi*t)})
	}
	f.Mouth.Thick, f.Mouth.Color, f.Mouth.Lip, f.Mouth.Center = 1.6, RGB{0.8, 0.5, 0.48}, RGB{0.95, 0.75, 0.72}, Pt{505, 208}
	f.BlushAt = [2]Pt{{455, 190}, {555, 186}}
	f.Nose = Pt{505, 185}
	f.Chin, f.Top, f.Hairline = Pt{505, 237}, Pt{505, 6}, Pt{505, 95}
	const s = 1.07e-3
	fr := Frame{A: [6]float64{s, 0, -505 * s, 0, -s, 1.30 + 237*s}}
	rows := []basebody.Row{
		{Y: 1.300, HalfWidth: 0.006, Front: 0.075, Back: 0.050, N: 2},
		{Y: 1.310, HalfWidth: 0.030, Front: 0.085, Back: 0.000, N: 2.2},
		{Y: 1.330, HalfWidth: 0.050, Front: 0.093, Back: -0.040, N: 2.4},
		{Y: 1.360, HalfWidth: 0.068, Front: 0.098, Back: -0.070, N: 2.4},
		{Y: 1.390, HalfWidth: 0.082, Front: 0.100, Back: -0.090, N: 2.4},
		{Y: 1.420, HalfWidth: 0.088, Front: 0.100, Back: -0.105, N: 2.4},
		{Y: 1.460, HalfWidth: 0.088, Front: 0.094, Back: -0.115, N: 2.2},
		{Y: 1.500, HalfWidth: 0.080, Front: 0.078, Back: -0.110, N: 2},
		{Y: 1.530, HalfWidth: 0.060, Front: 0.050, Back: -0.085, N: 2},
		{Y: 1.550, HalfWidth: 0.025, Front: 0.012, Back: -0.045, N: 2},
		{Y: 1.553, HalfWidth: 0.002, Front: -0.012, Back: -0.022, N: 2},
	}
	return f, fr, basebody.Shape{Rows: rows}
}

func testKit(t *testing.T) *Kit {
	t.Helper()
	f, fr, shape := testFace()
	k, err := NewKit(KitSpec{Face: f, Frame: fr, Shape: shape})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func partNamed(t *testing.T, k *Kit, name string) int {
	t.Helper()
	for i, p := range k.Parts {
		if p.Name == name {
			return i
		}
	}
	t.Fatalf("the kit has no %s part", name)
	return -1
}

func TestNewKitLaysOutParts(t *testing.T) {
	k := testKit(t)
	if err := k.Fits(); err != nil {
		t.Fatal(err)
	}
	if k.Parts[0].Layer != LayerSkin {
		t.Fatalf("part 0 is %s, want the skin", k.Parts[0].Name)
	}
	for _, p := range k.Parts {
		if len(p.Pos) == 0 || len(p.Tris) == 0 {
			t.Errorf("%s is empty", p.Name)
		}
		if len(p.UV) != len(p.Pos) || len(p.Bones) != len(p.Pos) || len(p.Weights) != len(p.Pos) || len(p.Nrm) != len(p.Pos) {
			t.Errorf("%s: %d positions, %d UVs, %d bones, %d weights, %d normals", p.Name, len(p.Pos), len(p.UV), len(p.Bones), len(p.Weights), len(p.Nrm))
		}
		for v, w := range p.Weights {
			if math.Abs(w[0]+w[1]-1) > 1e-9 {
				t.Errorf("%s vertex %d weighs %v", p.Name, v, w)
				break
			}
		}
	}
	// The irises ride their eye bones, the face's own lines the head.
	for e, b := range []Bone{BoneEyeRight, BoneEyeLeft} {
		p := k.Parts[k.eyes[e].iris]
		for v, bs := range p.Bones {
			if bs[0] != b {
				t.Fatalf("%s vertex %d is bound to %v, want %v", p.Name, v, bs[0], b)
			}
		}
	}
	// Each eye's parts sit where the concept draws the eye: the iris's centre over the concept's.
	for e := range 2 {
		want := k.Frame.World(k.Face.Eyes[e].Iris.C)
		var c V3
		pos := k.Parts[k.eyes[e].iris].Pos
		for _, q := range pos {
			c = add3(c, q)
		}
		c = scale3(c, 1/float64(len(pos)))
		if d := math.Hypot(c[0]-want[0], c[1]-want[1]); d > 0.001 {
			t.Errorf("eye %d's iris is %.2f mm from the concept's", e, d*1000)
		}
	}
}

func TestPosedRestIsRest(t *testing.T) {
	k := testKit(t)
	posed := k.Posed(State{Mouth: k.restMouth()})
	for i, p := range k.Parts {
		for v := range p.Pos {
			if d := len3(sub3(posed[i][v], p.Pos[v])); d > 1e-9 {
				t.Fatalf("%s vertex %d moves %.3g m at rest", p.Name, v, d)
			}
		}
	}
}

// A shut eye hides its iris: every iris vertex lies behind the lid skin in front of it.
func TestPosedBlinkHidesIris(t *testing.T) {
	k := testKit(t)
	shut := Lids{Close: 1, Lower: 1, At: 0.32, Arc: -0.3}
	posed := k.Posed(State{Lids: [2]Lids{shut, shut}})
	skin := posed[0]
	for e := range 2 {
		ek := &k.eyes[e]
		for _, q := range posed[ek.iris] {
			// The skin vertex nearest in X and Y, among those in front.
			best, z := math.Inf(1), math.Inf(-1)
			for _, s := range skin {
				if d := math.Hypot(s[0]-q[0], s[1]-q[1]); d < best && s[2] > ek.center[2] {
					best, z = d, s[2]
				}
			}
			if q[2] >= z {
				t.Fatalf("eye %d: an iris vertex at %.4f lies in front of the shut lid at %.4f", e, q[2], z)
			}
		}
		// The lash line comes down with the lid.
		rest, now := k.Parts[ek.lash].Pos, posed[ek.lash]
		mid := len(ek.lashAnchor) / 2
		if now[mid][1] >= rest[mid][1]-0.002 {
			t.Errorf("eye %d: the lash line's middle moved %.2f mm, want it down with the lid", e, (now[mid][1]-rest[mid][1])*1000)
		}
	}
}

func TestPosedMouthOpens(t *testing.T) {
	k := testKit(t)
	inside := partNamed(t, k, "mouth_inside")
	rest := k.Parts[inside].Pos
	posed := k.Posed(State{Mouth: MouthShape{Up: 0.35, Down: 0.65, Width: 1}})[inside]
	y0, y1 := math.Inf(1), math.Inf(-1)
	r0, r1 := math.Inf(1), math.Inf(-1)
	for v := range rest {
		y0, y1 = min(y0, posed[v][1]), max(y1, posed[v][1])
		r0, r1 = min(r0, rest[v][1]), max(r1, rest[v][1])
	}
	if open, closed := y1-y0, r1-r0; open < closed+0.008 {
		t.Errorf("aa opens the mouth %.1f mm against %.1f mm closed", open*1000, closed*1000)
	}
	// Its triangles face the viewer once open.
	for _, tr := range k.Parts[inside].Tris {
		a, b, c := posed[tr[0]], posed[tr[1]], posed[tr[2]]
		if (b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]) < -1e-12 {
			t.Fatal("an open mouth's triangle faces away")
		}
	}
}

func TestAtlasDrawsCells(t *testing.T) {
	k := testKit(t)
	img := k.Atlas()
	if img.Bounds().Dx() != AtlasSize {
		t.Fatalf("the atlas is %v", img.Bounds())
	}
	for _, c := range k.Cells {
		// Every cell paints something opaque.
		painted := false
		for y := c.At.Y; y < c.At.Y+c.Size.Y && !painted; y++ {
			for x := c.At.X; x < c.At.X+c.Size.X; x++ {
				if img.RGBAAt(x, y).A > 200 {
					painted = true
					break
				}
			}
		}
		if !painted {
			t.Errorf("cell %s is blank", c.Name)
		}
	}
	// The iris is drawn from the concept's blue: its centre column is bluer than red.
	ic := k.Cells[k.Parts[k.eyes[0].iris].cell]
	px := img.RGBAAt(ic.At.X+ic.Size.X/2, ic.At.Y+ic.Size.Y*3/4)
	if int(px.B) <= int(px.R)+40 {
		t.Errorf("the iris's lower half is %v, want blue", px)
	}
}

// The eyeball's parts go under the skin wherever they lie outside the opening, in every look, and stay on the eyeball inside it.
func TestEyePartsHideOutsideTheOpening(t *testing.T) {
	k := testKit(t)
	ek := &k.eyes[0]
	// ball is how far p lies in front of the eyeball's front seen from the front, which ends at the rim the white's margin is laid on.
	ball := func(p V3) float64 {
		dx, dy := p[0]-ek.center[0], p[1]-ek.center[1]
		rim := 0.98 * ek.r
		return p[2] - ek.center[2] - math.Sqrt(ek.r*ek.r-min(dx*dx+dy*dy, rim*rim))
	}
	check := func(what string, pos []V3, depth, margin float64) {
		t.Helper()
		var in, out int
		for _, p := range pos {
			q := V2{p[0], p[1]}
			switch {
			case inPoly(ek.fissure, q):
				in++
				if ball(p) < -1e-4 {
					t.Fatalf("%s: a vertex inside the opening lies %.4f under the eyeball", what, -ball(p))
				}
			case polyDist(ek.fissure, q) > margin*ek.px:
				out++
				if ball(p) > -0.9*depth {
					t.Fatalf("%s: a vertex outside the opening lies only %.4f under the eyeball", what, -ball(p))
				}
			}
		}
		if in == 0 || out == 0 {
			t.Fatalf("%s: %d vertices inside the opening and %d outside", what, in, out)
		}
	}
	check("white", k.Parts[ek.white].Pos, whiteUnder, whiteMargin)
	check("iris at rest", k.Parts[ek.iris].Pos, irisUnder, irisMargin)
	var st State
	st.Look[0] = [2]float64{-0.6, 0}
	check("iris looking aside", k.Posed(st)[ek.iris], irisUnder, irisMargin)
}
