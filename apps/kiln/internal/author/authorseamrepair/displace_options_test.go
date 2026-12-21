package authorseamrepair

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// dispTestHalfImage is black for x below half its width and white above.
func dispTestHalfImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{A: 255}
			if x >= w/2 {
				c = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// dispTestHeightOpts displaces along +Y by the sampled value itself (midlevel 0, strength 1) without touching normals.
func dispTestHeightOpts(img image.Image) DisplaceOptions {
	return DisplaceOptions{
		Texture:          img,
		Strength:         1,
		StrengthSet:      true,
		Midlevel:         0,
		MidlevelSet:      true,
		Direction:        DisplaceDirY,
		RecalcNormals:    false,
		RecalcNormalsSet: true,
	}
}

func TestDisplaceChannels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 128, B: 0, A: 64})
		}
	}
	for _, tc := range []struct {
		ch   DisplaceChannel
		want float64
	}{
		{DisplaceChannelR, 1},
		{DisplaceChannelG, 128.0 / 255},
		{DisplaceChannelB, 0},
		{DisplaceChannelA, 64.0 / 255},
		{DisplaceChannelLuma, 0.2126 + 0.7152*128.0/255},
		{"", 0.2126 + 0.7152*128.0/255},
	} {
		opts := dispTestHeightOpts(img)
		opts.Channel = tc.ch
		out, _, err := DisplaceMesh(dispTestMakeGrid(-1, 1, -1, 1, 0, 4, 4), opts)
		if err != nil {
			t.Fatalf("channel %q: %v", tc.ch, err)
		}
		for i, p := range out.Positions {
			if math.Abs(float64(p.Y)-tc.want) > 1e-3 {
				t.Fatalf("channel %q: vertex %d at y=%v, want %v", tc.ch, i, p.Y, tc.want)
			}
		}
	}
	if _, err := ParseDisplaceChannel("rgb"); err == nil {
		t.Fatal("ParseDisplaceChannel(rgb) succeeded")
	}
}

func TestDisplaceClampUV(t *testing.T) {
	img := dispTestHalfImage(16, 16)
	grid := dispTestMakeGrid(-1, 1, -1, 1, 0, 10, 2)
	// Scaled U runs past 1 for every vertex: tiling wraps it into the black left half, clamping holds it on the white right edge.
	for i := range grid.UVs {
		grid.UVs[i].X = 0.55 + 0.1*grid.UVs[i].X
	}
	for _, clamp := range []bool{false, true} {
		opts := dispTestHeightOpts(img)
		opts.UVScale, opts.UVScaleSet = 2, true
		opts.ClampUV = clamp
		out, _, err := DisplaceMesh(grid, opts)
		if err != nil {
			t.Fatalf("clamp=%v: %v", clamp, err)
		}
		want := 0.0
		if clamp {
			want = 1
		}
		for i, p := range out.Positions {
			if math.Abs(float64(p.Y)-want) > 1e-5 {
				t.Fatalf("clamp=%v: vertex %d (u=%v) at y=%v, want %v", clamp, i, grid.UVs[i].X*2, p.Y, want)
			}
		}
	}
}

func TestDisplacePlanarUVFallback(t *testing.T) {
	grid := dispTestMakeGrid(-1, 1, -1, 1, 0, 10, 2)
	grid.UVs = nil
	out, rep, err := DisplaceMesh(grid, dispTestHeightOpts(dispTestHalfImage(16, 16)))
	if err != nil {
		t.Fatalf("DisplaceMesh without UVs: %v", err)
	}
	if rep.Source != "texture" {
		t.Fatalf("source %q, want texture", rep.Source)
	}
	left, right := 0, 0
	for i, p := range grid.Positions {
		y := float64(out.Positions[i].Y)
		switch {
		case p.X < -0.2 && p.X > -0.9:
			left++
			if math.Abs(y) > 1e-5 {
				t.Fatalf("left vertex %d at y=%v, want 0", i, y)
			}
		case p.X > 0.2 && p.X < 0.9:
			right++
			if math.Abs(y-1) > 1e-5 {
				t.Fatalf("right vertex %d at y=%v, want 1", i, y)
			}
		}
	}
	if left == 0 || right == 0 {
		t.Fatalf("checked %d left and %d right vertices", left, right)
	}
}

func TestDisplaceTurbulenceRange(t *testing.T) {
	if n, err := ParseDisplaceNoise("Turbulence"); err != nil || n != DisplaceNoiseTurbulence {
		t.Fatalf("ParseDisplaceNoise(Turbulence) = %q, %v", n, err)
	}
	seen := map[float64]bool{}
	for i := range 200 {
		x := float64(i) * 0.137
		v := dispEvalNoise(DisplaceNoiseTurbulence, x, 0.5*x, 0.25*x, 4, 9)
		if v < 0 || v > 1 || math.IsNaN(v) {
			t.Fatalf("turbulence(%v) = %v outside [0, 1]", x, v)
		}
		if v != dispEvalNoise(DisplaceNoiseTurbulence, x, 0.5*x, 0.25*x, 4, 9) {
			t.Fatalf("turbulence(%v) is not deterministic", x)
		}
		seen[math.Round(v*100)] = true
	}
	if len(seen) < 10 {
		t.Fatalf("turbulence took only %d distinct values", len(seen))
	}
	if dispEvalNoise(DisplaceNoiseTurbulence, 1.3, 2.1, 0.7, 4, 9) == dispEvalNoise(DisplaceNoiseFBM, 1.3, 2.1, 0.7, 4, 9) {
		t.Fatal("turbulence equals fbm")
	}
}

func TestDisplacePinBottom(t *testing.T) {
	sphere := dispTestMakeUVSphere(1.0, 12, 16)
	minY := math.Inf(1)
	for _, p := range sphere.Positions {
		minY = math.Min(minY, float64(p.Y))
	}
	opts := DisplaceOptions{
		Noise:       DisplaceNoiseRidged,
		Strength:    0.4,
		StrengthSet: true,
		Midlevel:    0.2,
		MidlevelSet: true,
		Scale:       2.5,
		ScaleSet:    true,
		Direction:   DisplaceDirY,
		Seed:        11,
		SeedSet:     true,
		PinBottom:   true,
		PinMargin:   0.2,
	}
	out, rep, err := DisplaceMesh(sphere, opts)
	if err != nil {
		t.Fatalf("DisplaceMesh pin-bottom: %v", err)
	}
	if math.Abs(rep.Bounds.Min[1]-minY) > 1e-6 {
		t.Fatalf("pin-bottom moved the base from %v to %v", minY, rep.Bounds.Min[1])
	}
	upperMoved := 0
	for i, p := range sphere.Positions {
		q := out.Positions[i]
		if float64(q.Y) < minY-1e-6 {
			t.Fatalf("vertex %d pushed below the base: %v < %v", i, q.Y, minY)
		}
		if float64(p.Y) == minY && q != p {
			t.Fatalf("base vertex %d moved: %v -> %v", i, p, q)
		}
		if p.Y > 0.5 && q != p {
			upperMoved++
		}
	}
	if upperMoved == 0 {
		t.Fatal("pin-bottom left the upper vertices in place")
	}

	// Without -pin-bottom the same field carves below the base.
	opts.PinBottom = false
	if _, rep, err := DisplaceMesh(sphere, opts); err != nil || rep.Bounds.Min[1] >= minY-1e-6 {
		t.Fatalf("unpinned displacement kept the base at %v (err %v)", rep.Bounds.Min[1], err)
	}

	opts.PinBottom, opts.PinMargin = true, 0.9
	if _, _, err := DisplaceMesh(sphere, opts); err == nil {
		t.Fatal("pin-margin 0.9 accepted")
	}
}

func TestDisplaceDeformsLODs(t *testing.T) {
	makeBuilt := func(withLOD bool) *scenemodel.Built {
		p := scenemodel.Part{Mesh: dispTestMakeUVSphere(1.0, 12, 16)}
		if withLOD {
			p.LODs = []scenemodel.PartLOD{{Mesh: dispTestMakeUVSphere(1.0, 6, 8)}}
		}
		return &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("rock"), Parts: []scenemodel.Part{p}}}}
	}
	opts := DisplaceOptions{Noise: DisplaceNoiseFBM, Strength: 0.2, StrengthSet: true, Direction: DisplaceDirRadial, Seed: 5, SeedSet: true}

	plain := makeBuilt(false)
	repPlain, err := DisplaceBuilt(plain, opts)
	if err != nil {
		t.Fatal(err)
	}
	lodded := makeBuilt(true)
	repLOD, err := DisplaceBuilt(lodded, opts)
	if err != nil {
		t.Fatal(err)
	}
	if repLOD != repPlain {
		t.Fatalf("a level of detail changed the report:\n%+v\n%+v", repLOD, repPlain)
	}
	if !dispTestSamePositions(lodded.Drawables[0].Parts[0].Mesh, plain.Drawables[0].Parts[0].Mesh) {
		t.Fatal("a level of detail changed the primary mesh")
	}
	before := dispTestMakeUVSphere(1.0, 6, 8)
	after := lodded.Drawables[0].Parts[0].LODs[0].Mesh
	if dispTestSamePositions(before, after) {
		t.Fatal("the level of detail was not displaced")
	}
	// Points shared by both levels follow the same field, so the levels stay matched.
	primaryBefore := dispTestMakeUVSphere(1.0, 12, 16)
	primaryAfter := plain.Drawables[0].Parts[0].Mesh
	shared := 0
	for i, p := range before.Positions {
		for j, q := range primaryBefore.Positions {
			if p != q {
				continue
			}
			shared++
			a, b := after.Positions[i], primaryAfter.Positions[j]
			if math.Abs(float64(a.X-b.X))+math.Abs(float64(a.Y-b.Y))+math.Abs(float64(a.Z-b.Z)) > 1e-5 {
				t.Fatalf("shared point %v moved to %v on the level of detail and %v on the primary mesh", p, a, b)
			}
			break
		}
	}
	if shared == 0 {
		t.Fatal("the levels share no point")
	}
}

func dispTestSamePositions(a, b render3d.Mesh) bool {
	if len(a.Positions) != len(b.Positions) {
		return false
	}
	for i := range a.Positions {
		if a.Positions[i] != b.Positions[i] {
			return false
		}
	}
	return true
}
