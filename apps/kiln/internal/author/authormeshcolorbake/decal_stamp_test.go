package authormeshcolorbake

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeDisjointUVCube builds a unit cube [-0.5, 0.5]^3 whose 6 faces occupy disjoint
// cells in a 3x2 UV atlas (with padding so gutter dilation never crosses between faces):
//
//	col 0, row 0: +Z (front) -> u in [0.04, 0.29], v in [0.06, 0.44]
//	col 1, row 0: -Z (back)  -> u in [0.37, 0.62], v in [0.06, 0.44]
//	col 2, row 0: +X (right) -> u in [0.70, 0.95], v in [0.06, 0.44]
//	col 0, row 1: -X (left)  -> u in [0.04, 0.29], v in [0.56, 0.94]
//	col 1, row 1: +Y (top)   -> u in [0.37, 0.62], v in [0.56, 0.94]
//	col 2, row 1: -Y (bot)   -> u in [0.70, 0.95], v in [0.56, 0.94]
func makeDisjointUVCube(baseColor math3d.Vec4) *scenemodel.Built {
	v := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	type face struct {
		pts [4]math3d.Vec3 // bottom-left, bottom-right, top-right, top-left when viewed from outside
		n   math3d.Vec3
		col int
		row int
	}
	faces := []face{
		{pts: [4]math3d.Vec3{v(-0.5, -0.5, 0.5), v(0.5, -0.5, 0.5), v(0.5, 0.5, 0.5), v(-0.5, 0.5, 0.5)}, n: v(0, 0, 1), col: 0, row: 0},
		{pts: [4]math3d.Vec3{v(0.5, -0.5, -0.5), v(-0.5, -0.5, -0.5), v(-0.5, 0.5, -0.5), v(0.5, 0.5, -0.5)}, n: v(0, 0, -1), col: 1, row: 0},
		{pts: [4]math3d.Vec3{v(0.5, -0.5, 0.5), v(0.5, -0.5, -0.5), v(0.5, 0.5, -0.5), v(0.5, 0.5, 0.5)}, n: v(1, 0, 0), col: 2, row: 0},
		{pts: [4]math3d.Vec3{v(-0.5, -0.5, -0.5), v(-0.5, -0.5, 0.5), v(-0.5, 0.5, 0.5), v(-0.5, 0.5, -0.5)}, n: v(-1, 0, 0), col: 0, row: 1},
		{pts: [4]math3d.Vec3{v(-0.5, 0.5, 0.5), v(0.5, 0.5, 0.5), v(0.5, 0.5, -0.5), v(-0.5, 0.5, -0.5)}, n: v(0, 1, 0), col: 1, row: 1},
		{pts: [4]math3d.Vec3{v(-0.5, -0.5, -0.5), v(0.5, -0.5, -0.5), v(0.5, -0.5, 0.5), v(-0.5, -0.5, 0.5)}, n: v(0, -1, 0), col: 2, row: 1},
	}

	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		base := uint32(len(pos))
		pos = append(pos, f.pts[:]...)
		nrm = append(nrm, f.n, f.n, f.n, f.n)
		u0 := float32(f.col)/3.0 + 0.04
		u1 := float32(f.col+1)/3.0 - 0.04
		v0 := float32(f.row)/2.0 + 0.06
		v1 := float32(f.row+1)/2.0 - 0.06
		uvs = append(uvs,
			math3d.Vec2{X: u0, Y: v1}, // bottom-left
			math3d.Vec2{X: u1, Y: v1}, // bottom-right
			math3d.Vec2{X: u1, Y: v0}, // top-right
			math3d.Vec2{X: u0, Y: v0}, // top-left
		)
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}

	node := scene3d.NewNode("cube")
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "cube",
				Node:   node,
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: pos,
							Normals:   nrm,
							UVs:       uvs,
							Indices:   idx,
						},
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: baseColor,
							Roughness: 0.7,
						},
					},
				},
			},
		},
	}
}

func makeFrontQuadBuilt() *scenemodel.Built {
	// Quad in XY plane at z=0, x,y in [-1, 1], facing +Z, UV [0,1]^2 with v=0 at top (+Y).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0},
			{X: 1, Y: -1, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: -1, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 1},
			{X: 1, Y: 1},
			{X: 1, Y: 0},
			{X: 0, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	node := scene3d.NewNode("quad")
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "quad",
				Node:   node,
				Parts: []scenemodel.Part{
					{
						Mesh: m,
						Material: scenemodel.Material{
							Name:      "quad_mat",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
	}
}

func makeSolidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestStampDecalsFrontHitAndBackfaceCutoff(t *testing.T) {
	// Light gray base color so red stamp stands out clearly.
	built := makeDisjointUVCube(math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1})
	redStamp := makeSolidNRGBA(32, 32, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	res, err := StampDecals(built, DecalStampOptions{
		TexSize:   128,
		Dilate:    2,
		HasDilate: true,
		Stamps: []DecalStampSpec{
			{
				Albedo:            redStamp,
				Origin:            [3]float64{0, 0, 0.5},
				HasOrigin:         true,
				Dir:               [3]float64{0, 0, -1},
				HasDir:            true,
				Size:              0.8,
				Depth:             4.0, // deep enough to enclose both +Z and -Z faces
				BackfaceCutoffDeg: 75,
				HasBackfaceCutoff: true,
				Blend:             DecalBlendOver,
			},
		},
	})
	if err != nil {
		t.Fatalf("StampDecals: %v", err)
	}

	if res.Report.HitTriangles != 2 {
		t.Fatalf("HitTriangles = %d, want 2 (front face only)", res.Report.HitTriangles)
	}
	if res.Report.StampedPixels <= 0 {
		t.Fatalf("StampedPixels = %d, want > 0", res.Report.StampedPixels)
	}
	if res.Report.CoveragePercent <= 0 || res.Report.CoveragePercent >= 50 {
		t.Fatalf("CoveragePercent = %.2f, want in (0, 50)", res.Report.CoveragePercent)
	}

	// Front face UV center is at col=0, row=0 -> u=1/6 (~21), v=0.25 (32).
	frontPx := res.Albedo.NRGBAAt(21, 32)
	if frontPx.R < 240 || frontPx.G > 15 || frontPx.B > 15 {
		t.Fatalf("front face center pixel = %+v, want red", frontPx)
	}

	// Back face UV center is at col=1, row=0 -> u=0.5 (64), v=0.25 (32).
	// Must remain untouched gray because of backface cutoff!
	backPx := res.Albedo.NRGBAAt(64, 32)
	if backPx.R < 180 || backPx.G < 180 || backPx.B < 180 || absDiffU8(backPx.R, backPx.G) > 3 {
		t.Fatalf("back face center pixel = %+v, want untouched gray", backPx)
	}

	// UVBounds must stay within the front face chart (u < 0.34, v < 0.5).
	if res.Report.UVBounds[2] > 0.34 || res.Report.UVBounds[3] > 0.5 {
		t.Fatalf("UVBounds = %v, leaked outside front face UV chart", res.Report.UVBounds)
	}
}

func TestStampDecalsRoll90(t *testing.T) {
	// Asymmetric decal: blue rectangle only at top-center (u in [0.4, 0.6], v in [0.05, 0.25]).
	decal := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 3; y <= 16; y++ {
		for x := 25; x <= 38; x++ {
			decal.SetNRGBA(x, y, color.NRGBA{R: 0, G: 40, B: 255, A: 255})
		}
	}

	runWithRoll := func(roll float64) *image.NRGBA {
		built := makeFrontQuadBuilt()
		res, err := StampDecals(built, DecalStampOptions{
			TexSize:   128,
			Dilate:    0,
			HasDilate: true,
			Stamps: []DecalStampSpec{
				{
					Albedo:    decal,
					Origin:    [3]float64{0, 0, 0},
					HasOrigin: true,
					Dir:       [3]float64{0, 0, -1},
					HasDir:    true,
					Size:      2.0,
					Depth:     1.0,
					RollDeg:   roll,
				},
			},
		})
		if err != nil {
			t.Fatalf("StampDecals(roll=%v): %v", roll, err)
		}
		return res.Albedo
	}

	img0 := runWithRoll(0)
	// At roll=0, mark is at top-center: px=64, py=18.
	top0 := img0.NRGBAAt(64, 18)
	left0 := img0.NRGBAAt(18, 64)
	if top0.B < 230 || top0.R > 30 {
		t.Fatalf("roll=0 top-center = %+v, want blue", top0)
	}
	if left0.B > 220 && left0.R < 50 {
		t.Fatalf("roll=0 left-center = %+v, should not be blue", left0)
	}

	img90 := runWithRoll(90)
	// At roll=90 (CCW), top-center rotates to left-center: px=18, py=64.
	top90 := img90.NRGBAAt(64, 18)
	left90 := img90.NRGBAAt(18, 64)
	if left90.B < 230 || left90.R > 30 {
		t.Fatalf("roll=90 left-center = %+v, want blue", left90)
	}
	if top90.B > 220 && top90.R < 50 {
		t.Fatalf("roll=90 top-center = %+v, should not be blue", top90)
	}
}

func TestStampDecalsBlendModesAndOpacity(t *testing.T) {
	baseImg := makeSolidNRGBA(32, 32, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
	stamp := makeSolidNRGBA(16, 16, color.NRGBA{R: 200, G: 100, B: 50, A: 255})

	run := func(mode DecalBlendMode, opacity float64) color.NRGBA {
		built := makeFrontQuadBuilt()
		res, err := StampDecals(built, DecalStampOptions{
			TexSize:    64,
			BaseAlbedo: baseImg,
			Dilate:     0,
			HasDilate:  true,
			Stamps: []DecalStampSpec{
				{
					Albedo:     stamp,
					Origin:     [3]float64{0, 0, 0},
					HasOrigin:  true,
					Size:       2.0,
					Opacity:    opacity,
					HasOpacity: true,
					Blend:      mode,
				},
			},
		})
		if err != nil {
			t.Fatalf("StampDecals(%s): %v", mode, err)
		}
		return res.Albedo.NRGBAAt(32, 32)
	}

	// Over at 0.5 opacity: 0.5*200 + 0.5*120 = 160.
	over := run(DecalBlendOver, 0.5)
	if absDiffU8(over.R, 160) > 2 {
		t.Fatalf("over(0.5) R = %d, want ~160", over.R)
	}

	// Multiply at 1.0: (120/255)*(200/255)*255 ≈ 94.
	mul := run(DecalBlendMultiply, 1.0)
	if absDiffU8(mul.R, 94) > 2 {
		t.Fatalf("multiply R = %d, want ~94", mul.R)
	}

	// Add at 1.0: min(255, 120 + 200) = 255, G = 120 + 100 = 220.
	add := run(DecalBlendAdd, 1.0)
	if add.R != 255 || absDiffU8(add.G, 220) > 2 {
		t.Fatalf("add = %+v, want R=255 G~220", add)
	}
}

func TestStampDecalsDeterminismAndNormalORM(t *testing.T) {
	stampA := makeSolidNRGBA(16, 16, color.NRGBA{R: 220, G: 40, B: 30, A: 255})
	stampN := makeSolidNRGBA(16, 16, color.NRGBA{R: 200, G: 128, B: 200, A: 255})
	stampO := makeSolidNRGBA(16, 16, color.NRGBA{R: 80, G: 230, B: 10, A: 255})

	run := func() DecalStampResult {
		built := makeDisjointUVCube(math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
		res, err := StampDecals(built, DecalStampOptions{
			TexSize:    64,
			WantNormal: true,
			WantORM:    true,
			Stamps: []DecalStampSpec{
				{
					Albedo: stampA,
					Normal: stampN,
					ORM:    stampO,
					Size:   0.6,
				},
			},
		})
		if err != nil {
			t.Fatalf("StampDecals: %v", err)
		}
		return res
	}

	r1 := run()
	r2 := run()
	if !bytes.Equal(r1.Albedo.Pix, r2.Albedo.Pix) {
		t.Fatal("Albedo output is not deterministic")
	}
	if !bytes.Equal(r1.Normal.Pix, r2.Normal.Pix) {
		t.Fatal("Normal output is not deterministic")
	}
	if !bytes.Equal(r1.ORM.Pix, r2.ORM.Pix) {
		t.Fatal("ORM output is not deterministic")
	}
	if r1.Report != r2.Report {
		t.Fatalf("Report mismatch: %+v vs %+v", r1.Report, r2.Report)
	}
}

func absDiffU8(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
