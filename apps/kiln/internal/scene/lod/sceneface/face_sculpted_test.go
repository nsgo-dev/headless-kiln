package sceneface

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The sculpted head's painted eyes: tall anime eyes either side of the middle, as examples/sculpt/anime-figure.sculpt.yaml paints them.
var (
	sculptEyes   = [2][2]float64{{-0.036, 1.512}, {0.036, 1.512}}
	sculptEyeHW  = 0.016
	sculptEyeHH  = 0.022
	sculptMouthY = 1.456
)

// srgbHex is a "#rrggbb" colour as linear RGBA, as a glTF COLOR_0 holds it.
func srgbHex(t *testing.T, h string) math3d.Vec4 {
	t.Helper()
	var r, g, b uint8
	for k, p := range []*uint8{&r, &g, &b} {
		var v uint8
		for _, ch := range h[1+2*k : 3+2*k] {
			d := uint8(ch - '0')
			if ch >= 'a' {
				d = uint8(ch-'a') + 10
			}
			v = v*16 + d
		}
		*p = v
	}
	return math3d.Vec4{X: scenesculpt.SrgbByteToLinear(r), Y: scenesculpt.SrgbByteToLinear(g), Z: scenesculpt.SrgbByteToLinear(b), W: 1}
}

// sculptedHeadBuilt is a head as kiln sculpt paints one and kiln rig rigs it: a sphere of radius 0.1 m about (0, 1.5, 0) under a white material, its face painted in vertex colours, skin with tall eyes of purple lashes over a two-tone iris and a highlight, blush under them and a mouth line; the irises and highlights are parts of their own, as a sculpt gives each painted material, and the head's Neck and Head joints belong to a glTF skin on its drawable, not to Built.Skins. Hair cards stand 6 mm in front of the face beside the eyes, over their outer corners, and bangs over the brow.
func sculptedHeadBuilt(t *testing.T) *scenemodel.Built {
	t.Helper()
	skin, lash, irisTop, irisLow := srgbHex(t, "#f8dfd2"), srgbHex(t, "#2a2030"), srgbHex(t, "#1f4d9c"), srgbHex(t, "#8fd2f4")
	white, blush, mouth := srgbHex(t, "#fbfbff"), srgbHex(t, "#f6b8b0"), srgbHex(t, "#b8606a")
	// region names what is painted at (x, y) on the front: 0 skin, 1 eye white or lash, 2 iris, 3 highlight.
	paint := func(x, y float64) (math3d.Vec4, int) {
		for _, e := range sculptEyes {
			dx, dy := (x-e[0])/sculptEyeHW, (y-e[1])/sculptEyeHH
			q := dx*dx + dy*dy
			if q > 1 {
				continue
			}
			if dy > 0.7 {
				return lash, 1
			}
			if gx, gy := x-(e[0]-0.005), y-(e[1]+0.008); gx*gx+gy*gy < 0.003*0.003 {
				return white, 3
			}
			if dx*dx/0.72+dy*dy/0.9 < 1 {
				if dy > -0.1 {
					return irisTop, 2
				}
				return irisLow, 2
			}
			return white, 1
		}
		if math.Abs(y-sculptMouthY) < 0.0015 && math.Abs(x) < 0.012 {
			return mouth, 0
		}
		for _, cx := range []float64{-0.045, 0.045} {
			if dx, dy := (x-cx)/0.014, (y-1.484)/0.005; dx*dx+dy*dy < 1 {
				return blush, 0
			}
		}
		return skin, 0
	}
	var pos, nrm []math3d.Vec3
	var cols []math3d.Vec4
	const rings, segs = 180, 270
	for r := 0; r <= rings; r++ {
		th := math.Pi * float64(r) / rings
		for s := 0; s <= segs; s++ {
			ph := 2 * math.Pi * float64(s) / segs
			p := math3d.Vec3{X: float32(0.1 * math.Sin(th) * math.Sin(ph)), Y: float32(1.5 + 0.1*math.Cos(th)), Z: float32(0.1 * math.Sin(th) * math.Cos(ph))}
			pos = append(pos, p)
			nrm = append(nrm, p.Sub(math3d.Vec3{Y: 1.5}).Norm())
			c := skin
			if p.Z > 0 {
				c, _ = paint(float64(p.X), float64(p.Y))
			}
			cols = append(cols, c)
		}
	}
	// Each triangle goes to the part of the material painted at its centroid.
	idx := make([][]uint32, 4)
	for r := range rings {
		for s := range segs {
			a := uint32(r*(segs+1) + s)
			b, c, d := a+1, a+uint32(segs+1), a+uint32(segs+2)
			for _, tri := range [2][3]uint32{{a, c, b}, {b, c, d}} {
				m := pos[tri[0]].Add(pos[tri[1]]).Add(pos[tri[2]]).Scale(1.0 / 3)
				k := 0
				if m.Z > 0 {
					_, k = paint(float64(m.X), float64(m.Y))
				}
				idx[k] = append(idx[k], tri[0], tri[1], tri[2])
			}
		}
	}
	white1 := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.6}
	var parts []scenemodel.Part
	for k, id := range [][]uint32{append(idx[0], idx[1]...), idx[2], idx[3]} {
		parts = append(parts, scenemodel.Part{
			Mesh:   render3d.Mesh{Positions: pos, Normals: nrm, Indices: id},
			MeshID: uint32(k + 1), MaterialID: uint32(k + 1), Material: white1,
			VertexColors: cols,
		})
	}
	// Hair: a card beside each eye whose inner edge leans in over the eye's outer corner, and bangs ending above the brows.
	var hair render3d.Mesh
	quad := func(a, b, c, d [2]float64) {
		base := uint32(len(hair.Positions))
		for _, q := range [4][2]float64{a, b, c, d} {
			hair.Positions = append(hair.Positions, math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: 0.106})
			hair.Normals = append(hair.Normals, math3d.Vec3{Z: 1})
		}
		hair.Indices = append(hair.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	for _, s := range []float64{-1, 1} {
		quad([2]float64{s * 0.05, 1.47}, [2]float64{s * 0.12, 1.47}, [2]float64{s * 0.12, 1.62}, [2]float64{s * 0.044, 1.62})
	}
	quad([2]float64{-0.12, 1.556}, [2]float64{0.12, 1.556}, [2]float64{0.12, 1.62}, [2]float64{-0.12, 1.62})
	parts = append(parts, scenemodel.Part{Mesh: hair, MeshID: 9, MaterialID: 9, Material: scenemodel.Material{BaseColor: srgbHex(t, "#a9dde8"), Roughness: 0.4}})

	root := scene3d.NewNode("figure")
	neck, head := scene3d.NewNode("Neck"), scene3d.NewNode("Head")
	neck.SetPosition(math3d.Vec3{Y: 1.38})
	head.SetPosition(math3d.Vec3{Y: 0.06})
	geo := scene3d.NewNode("geo")
	for _, add := range [][2]*scene3d.Node{{root, neck}, {neck, head}, {root, geo}} {
		if err := add[0].AddChild(add[1]); err != nil {
			t.Fatal(err)
		}
	}
	return &scenemodel.Built{
		Objects:   map[string]*scene3d.Node{"figure": root},
		Drawables: []*scenemodel.Drawable{{Node: geo, Object: "figure", Skin: &scenemodel.Skin{Name: "figure", Joints: []*scene3d.Node{neck, head}}, Parts: parts}},
		Meshes:    len(parts), Materials: len(parts),
	}
}

// TestPaintedFaceSculpted reads a face painted in vertex colours, as kiln sculpt paints one, on a head whose joints are in a glTF skin and whose eyes hair frames at their outer corners: it finds the whole height of each eye, closes blink's lids over the irises and highlights of their own parts and the corners the bangs and cards stand over, and places arkit's face on those eyes, naming them as painted.
func TestPaintedFaceSculpted(t *testing.T) {
	b := sculptedHeadBuilt(t)
	if p, ok := SkinJointWorld(b, "Head"); !ok || math.Abs(float64(p.Y)-1.44) > 1e-4 {
		t.Fatalf("Head joint %v %v, want it found in the drawable's skin at 1.44 m", p, ok)
	}
	_, lm, err := AddFaceShapes(b, []string{"vrm"})
	if err != nil {
		t.Fatal(err)
	}
	pf := lm.Painted
	for k, e := range [2]FaceFeature{pf.EyeRight, pf.EyeLeft} {
		if math.Abs(e.Center[0]-sculptEyes[k][0]) > 0.004 || math.Abs(e.Center[1]-sculptEyes[k][1]) > 0.004 || math.Abs(e.HalfHeight-sculptEyeHH) > 0.004 {
			t.Errorf("eye %d at %v, half height %.4f; want (%.3f, %.3f), %.3f", k, e.Center, e.HalfHeight, sculptEyes[k][0], sculptEyes[k][1], sculptEyeHH)
		}
	}
	if !pf.Mouth.Measured || math.Abs(pf.Mouth.Center[1]-sculptMouthY) > 0.003 {
		t.Errorf("mouth %+v, want it measured at %.3f", pf.Mouth, sculptMouthY)
	}

	// At full blink the decal, nearest the eye everywhere it is painted, is opaque and skin-coloured over each iris, its highlight and its corners.
	d := b.Drawables[len(b.Drawables)-1]
	if d.Node.Name != "FaceDecals" {
		t.Fatalf("last drawable %q, want FaceDecals", d.Node.Name)
	}
	weights := make([]float32, len(d.MorphTargetNames()))
	weights[d.MorphTargetIndex("blink")] = 1
	if err := d.SetMorphWeights(weights); err != nil {
		t.Fatal(err)
	}
	posed, _ := d.PosedMesh(0)
	decal := &d.Parts[0]
	img := decal.Material.BaseColorTexture.Image
	// at composites the decal's triangles over (x, y) in their order, each drawn over the ones before as the decal's pieces are, returning the colour, its coverage and the depth of the nearest piece showing there.
	at := func(x, y float64) (c [3]float64, alpha, z float64) {
		z = math.Inf(1)
		ix := posed.Indices
		bd := img.Bounds()
		for i := 0; i+2 < len(ix); i += 3 {
			pa, pb, pc := posed.Positions[ix[i]], posed.Positions[ix[i+1]], posed.Positions[ix[i+2]]
			area := float64((pb.X-pa.X)*(pc.Y-pa.Y) - (pc.X-pa.X)*(pb.Y-pa.Y))
			if math.Abs(area) < 1e-14 {
				continue
			}
			l1 := ((float64(pb.X)-x)*(float64(pc.Y)-y) - (float64(pc.X)-x)*(float64(pb.Y)-y)) / area
			l2 := ((float64(pc.X)-x)*(float64(pa.Y)-y) - (float64(pa.X)-x)*(float64(pc.Y)-y)) / area
			l3 := 1 - l1 - l2
			if l1 < 0 || l2 < 0 || l3 < 0 {
				continue
			}
			ua, ub, uc := decal.Mesh.UVs[ix[i]], decal.Mesh.UVs[ix[i+1]], decal.Mesh.UVs[ix[i+2]]
			u := l1*float64(ua.X) + l2*float64(ub.X) + l3*float64(uc.X)
			v := l1*float64(ua.Y) + l2*float64(ub.Y) + l3*float64(uc.Y)
			r, g, bb, a := img.At(bd.Min.X+min(int(u*float64(bd.Dx())), bd.Dx()-1), bd.Min.Y+min(int(v*float64(bd.Dy())), bd.Dy()-1)).RGBA()
			if a == 0 {
				continue
			}
			src, sa := [3]float64{float64(r) / 65535, float64(g) / 65535, float64(bb) / 65535}, float64(a)/65535
			for ch := range 3 {
				c[ch] = src[ch] + c[ch]*(1-sa)
			}
			alpha = sa + alpha*(1-sa)
			z = min(z, l1*float64(pa.Z)+l2*float64(pb.Z)+l3*float64(pc.Z))
		}
		if alpha > 0 {
			for ch := range 3 {
				c[ch] /= alpha
			}
		}
		return c, alpha, z
	}
	for k, e := range sculptEyes {
		out := 1.0
		if k == 0 {
			out = -1
		}
		for _, p := range [][2]float64{
			{e[0], e[1]},                                         // the iris
			{e[0] - 0.005, e[1] + 0.008},                         // its highlight, a part of its own
			{e[0] - 0.7*out*sculptEyeHW, e[1]},                   // the inner corner
			{e[0] + 0.7*out*sculptEyeHW, e[1]},                   // the outer corner, under the card's edge
			{e[0] + 0.4*out*sculptEyeHW, e[1] + 0.5*sculptEyeHH}, // the iris's top under the card
		} {
			c, alpha, z := at(p[0], p[1])
			face := math.Sqrt(0.01 - p[0]*p[0] - (p[1]-1.5)*(p[1]-1.5))
			if z < face || alpha < 0.9 || c[0] < 0.75 || c[2] > c[0] {
				t.Errorf("eye %d: at (%.3f, %.3f) blink draws %.2f, coverage %.2f, at depth %.4f over the face at %.4f; want opaque skin in front of it", k, p[0], p[1], c, alpha, z, face)
			}
		}
	}

	// arkit alone, on the same face, places its eyes on the painted ones and reports them.
	b = sculptedHeadBuilt(t)
	reps, lm, err := AddFaceShapes(b, []string{"arkit"})
	if err != nil {
		t.Fatal(err)
	}
	if lm.Painted == nil || math.Abs(lm.Eyes-sculptEyes[0][1]) > sculptEyeHH {
		t.Errorf("arkit face eyes at %.4f, painted %v; want them on the painted eyes at %.3f", lm.Eyes, lm.Painted != nil, sculptEyes[0][1])
	}
	for _, r := range reps {
		if r.Name == "eyeBlinkLeft" && r.Vertices == 0 {
			t.Error("eyeBlinkLeft moves nothing")
		}
	}
}

// TestFindFaceSkipsCrownLock finds the head of a figure whose crown carries a thin lock with a curl at its tip, an ahoge, taller than the curl is wide: the lock narrows to a neck and widens into the skull, but is far too short to be a head, so the face is the head's below it.
func TestFindFaceSkipsCrownLock(t *testing.T) {
	var o objWriter
	same := func(p, _ [3]float64) [3]float64 { return p }
	o.sphere([3]float64{0, 1.5, 0}, 0.1, 48, 64, same, nil)    // head
	o.sphere([3]float64{0, 1.36, 0}, 0.045, 16, 24, same, nil) // neck
	o.sphere([3]float64{0, 1.1, 0}, 0.2, 32, 48, same, nil)    // chest
	o.sphere([3]float64{0, 0.45, 0}, 0.45, 32, 48, same, nil)  // legs
	for y := 1.6; y < 1.645; y += 0.008 {
		o.sphere([3]float64{0.004, y, 0}, 0.004, 8, 12, same, nil) // the lock
	}
	o.sphere([3]float64{0.012, 1.66, 0}, 0.016, 12, 16, same, nil) // its curl
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "head.obj"), []byte(o.b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, _, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("head", "head", "head.obj"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		t.Fatal(err)
	}
	f, err := FindFace(sc.Built)
	if err != nil {
		t.Fatal(err)
	}
	lm := f.Landmarks()
	if math.Abs(lm.Top-1.6) > 0.025 || math.Abs(lm.HalfWidth-0.1) > 0.02 || lm.Eyes < 1.44 || lm.Eyes > 1.56 {
		t.Errorf("face %+v, want the head's: top 1.6, half width 0.1, eyes about 1.5", lm)
	}
}
