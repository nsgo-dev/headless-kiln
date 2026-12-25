package renderanime

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// posedShift is how far the posed fixtures move a sphere's upper half along +X, by a joint, a morph target or half of each.
const posedShift = 0.4

// posedLookdevModes are the software shading modes, each drawn from the parts' posed meshes.
var posedLookdevModes = []string{
	rendercore.ShadingFaceOrientation,
	rendercore.ShadingUV,
	rendercore.ShadingMatcap,
	rendercore.ShadingAO,
	rendercore.ShadingWeights,
	rendercore.ShadingTexelDensity,
	rendercore.ShadingOverdraw,
	rendercore.ShadingAnime,
}

// posedSphere returns a scene of one sphere whose upper half moves posedShift along +X: by a joint of its skin for skin, by a morph target at weight 1 for morph, and by half of each when both are set.
func posedSphere(t *testing.T, skin, morph bool) *scenemodel.Built {
	t.Helper()
	mesh := makeTestSphereMesh(24, 16, 0.7)
	nv := len(mesh.Positions)
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("sphere")
	_ = root.AddChild(obj)
	d := &scenemodel.Drawable{Node: obj, Object: "sphere", Parts: []scenemodel.Part{{
		Mesh:     mesh,
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1}},
	}}}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"sphere": obj},
		Drawables: []*scenemodel.Drawable{d},
	}
	shift := float32(posedShift)
	if skin && morph {
		shift /= 2
	}
	if morph {
		deltas := make([]math3d.Vec3, nv)
		for i, p := range mesh.Positions {
			if p.Y > 0 {
				deltas[i] = math3d.Vec3{X: shift}
			}
		}
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "shift", Positions: deltas}}); err != nil {
			t.Fatal(err)
		}
		if err := d.SetMorphWeights([]float32{1}); err != nil {
			t.Fatal(err)
		}
	}
	if skin {
		j0, j1 := scene3d.NewNode("joint0"), scene3d.NewNode("joint1")
		_ = root.AddChild(j0)
		_ = j0.AddChild(j1)
		j1.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 0.5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		inv0, _ := j0.WorldMatrix().Inverse()
		inv1, _ := j1.WorldMatrix().Inverse()
		s := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{inv0, inv1}}
		joints := make([][4]uint16, nv)
		weights := make([]math3d.Vec4, nv)
		for i, p := range mesh.Positions {
			if p.Y > 0 {
				joints[i] = [4]uint16{1}
			}
			weights[i] = math3d.Vec4{X: 1}
		}
		d.Skin = s
		d.Parts[0].Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
		b.Skins = []*scenemodel.Skin{s}
		j1.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: shift, Y: 0.5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	}
	return b
}

// bakedScene returns a scene of one rigid drawable per drawable of b, holding its posed mesh (Drawable.PosedMesh) in world space: what b's posed fixtures must render like.
func bakedScene(b *scenemodel.Built) *scenemodel.Built {
	d := b.Drawables[0]
	m, wm := d.PosedMesh(0)
	pos := make([]math3d.Vec3, len(m.Positions))
	for i, p := range m.Positions {
		pos[i] = wm.TransformPoint(p)
	}
	nMat := renderlookdev.LookdevNormalMatrix(wm)
	nrm := make([]math3d.Vec3, len(m.Normals))
	for i, n := range m.Normals {
		nrm[i] = renderlookdev.MulNormMat(nMat, n)
	}
	baked := render3d.Mesh{Positions: pos, Normals: nrm, UVs: m.UVs, Tangents: m.Tangents, Indices: m.Indices}
	out := makeBuiltSceneFromMesh(baked, d.Parts[0].Material)
	if d.Skin != nil {
		// Anime shading draws a skinned part as a cel subject (animeKind); the rigid copy asks for the same.
		out.Drawables[0].Node.UserData = &sceneformat.ObjectDoc{Properties: map[string]any{"animeKind": render3d.AnimeKindCelSubject.String()}}
	}
	return out
}

func renderMode(t *testing.T, b *scenemodel.Built, cam *scene3d.Camera, mode string, transparent bool) *image.RGBA {
	t.Helper()
	s, err := NewSession(b, rendercore.Options{W: 64, H: 64, SS: 1, Shading: mode, Device: rendercore.DeviceCPU, Transparent: transparent})
	if err != nil {
		t.Fatalf("%s: %v", mode, err)
	}
	defer s.Close()
	img, _, err := s.Frame(cam)
	if err != nil {
		t.Fatalf("%s: %v", mode, err)
	}
	return img
}

// coverage reports the pixels of img that differ from its top-left corner, which the fixtures leave as background.
func coverage(img *image.RGBA) []bool {
	r := img.Bounds()
	bg := img.RGBAAt(r.Min.X, r.Min.Y)
	out := make([]bool, r.Dx()*r.Dy())
	for y := range r.Dy() {
		for x := range r.Dx() {
			out[y*r.Dx()+x] = img.RGBAAt(r.Min.X+x, r.Min.Y+y) != bg
		}
	}
	return out
}

// alphaCoverage reports the pixels of a transparent render that hold any coverage.
func alphaCoverage(img *image.RGBA) []bool {
	r := img.Bounds()
	out := make([]bool, r.Dx()*r.Dy())
	for y := range r.Dy() {
		for x := range r.Dx() {
			out[y*r.Dx()+x] = img.RGBAAt(r.Min.X+x, r.Min.Y+y).A > 0
		}
	}
	return out
}

// unmatched counts the covered pixels of a that have no covered pixel of b within one pixel.
func unmatched(a, b []bool, w, h int) int {
	n := 0
	for y := range h {
		for x := range w {
			if !a[y*w+x] {
				continue
			}
			found := false
			for dy := -1; dy <= 1 && !found; dy++ {
				for dx := -1; dx <= 1 && !found; dx++ {
					if xx, yy := x+dx, y+dy; xx >= 0 && yy >= 0 && xx < w && yy < h && b[yy*w+xx] {
						found = true
					}
				}
			}
			if !found {
				n++
			}
		}
	}
	return n
}

// differing counts the pixels of a and b with a channel more than tol apart.
func differing(a, b *image.RGBA, tol int) int {
	n := 0
	for i := 0; i < len(a.Pix); i += 4 {
		for c := range 4 {
			if d := int(a.Pix[i+c]) - int(b.Pix[i+c]); d > tol || d < -tol {
				n++
				break
			}
		}
	}
	return n
}

// TestLookdevModesDrawPosedMeshes renders every software shading mode on a skinned sphere posed by a joint, one moved by a morph target and one moved by both: each must draw what a rigid sphere of the posed shape draws, inside the lit render's silhouette, not the rest shape.
func TestLookdevModesDrawPosedMeshes(t *testing.T) {
	cam := makeTestCamera(false, 1)
	const w, h = 64, 64
	rest := makeBuiltSceneFromMesh(makeTestSphereMesh(24, 16, 0.7), scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1}})
	restFO := coverage(renderMode(t, rest, cam, rendercore.ShadingFaceOrientation, false))
	for _, fx := range []struct {
		name        string
		skin, morph bool
	}{{"skinned", true, false}, {"morphed", false, true}, {"skinned+morphed", true, true}} {
		t.Run(fx.name, func(t *testing.T) {
			b := posedSphere(t, fx.skin, fx.morph)
			baked := bakedScene(b)
			// AO's radius, the shadow catcher's ground and the denoiser's position scale follow Built.WorldBounds, which leaves out the morph targets of a drawable without a skin (https://github.com/nsgo-dev/nsgo-game/issues/5146); those compare only where the bounds agree.
			bb, _ := b.WorldBounds()
			wb, _ := baked.WorldBounds()
			sameBounds := bb.Min.Sub(wb.Min).Len() < 1e-5 && bb.Max.Sub(wb.Max).Len() < 1e-5
			if fx.skin && !sameBounds {
				t.Fatalf("posed bounds %v, rigid copy's %v", bb, wb)
			}
			lit := alphaCoverage(renderMode(t, b, cam, rendercore.ShadingLit, true))
			if unmatched(lit, restFO, w, h) == 0 && unmatched(restFO, lit, w, h) == 0 {
				t.Fatal("the posed fixture covers the rest shape's pixels; it cannot tell the poses apart")
			}
			for _, mode := range posedLookdevModes {
				got := renderMode(t, b, cam, mode, false)
				want := renderMode(t, baked, cam, mode, false)
				switch {
				case mode == rendercore.ShadingWeights && fx.skin:
					// The baked sphere has no skin, so it is grey where the posed one shows its joints' colours; only the shapes compare.
					if n := unmatched(coverage(got), coverage(want), w, h) + unmatched(coverage(want), coverage(got), w, h); n > 0 {
						t.Errorf("%s: %d pixels off the posed shape", mode, n)
					}
				case mode == rendercore.ShadingAO && !sameBounds:
					// AO's radius follows the scene's bounds; see sameBounds.
				case mode == rendercore.ShadingAnime && fx.skin && !fx.morph:
					// FastPreview skins a part without targets by its own blend of the joint matrices, which rounds differently from Drawable.PosedMesh.
					if n := differing(got, want, 8); n > w*h/100 {
						t.Errorf("%s: %d pixels differ from the rigid posed shape", mode, n)
					}
				default:
					if n := differing(got, want, 0); n > 0 {
						t.Errorf("%s: %d pixels differ from the rigid posed shape", mode, n)
					}
				}
				// AO shades open surfaces white like its background, so its coverage cannot be read from colour.
				if mode == rendercore.ShadingAO {
					continue
				}
				cov := coverage(got)
				if n := unmatched(cov, lit, w, h) + unmatched(lit, cov, w, h); n > 0 {
					t.Errorf("%s: silhouette is %d pixels off the lit render's", mode, n)
				}
			}

			// The overlays and passes drawn onto another render take the posed meshes too.
			heat := func(int, int, int) float64 { return 0.5 }
			gotHeat, _ := renderlookdev.RenderTriangleHeat(b, cam, w, h, image.Rectangle{}, heat)
			wantHeat, _ := renderlookdev.RenderTriangleHeat(baked, cam, w, h, image.Rectangle{}, heat)
			if n := differing(gotHeat, wantHeat, 0); n > 0 {
				t.Errorf("triangle heat: %d pixels differ", n)
			}
			draw := func(b *scenemodel.Built, f func(*image.RGBA, *scenemodel.Built)) *image.RGBA {
				img := image.NewRGBA(image.Rect(0, 0, w, h))
				f(img, b)
				return img
			}
			for name, f := range map[string]func(*image.RGBA, *scenemodel.Built){
				"wireframe": func(img *image.RGBA, b *scenemodel.Built) {
					renderlookdev.DrawWireframe(img, b, cam, renderlookdev.WireframeOptions{Color: color.RGBA{R: 255, A: 255}})
				},
				"bounds": func(img *image.RGBA, b *scenemodel.Built) {
					renderlookdev.DrawDebugOverlays(img, b, cam, w, h, image.Rectangle{}, false, true)
				},
				"shadow catcher": func(img *image.RGBA, b *scenemodel.Built) {
					renderlookdev.ApplyShadowCatcher(img, b, cam, renderlookdev.ShadowCatcherOptions{})
				},
			} {
				if name == "shadow catcher" && !sameBounds {
					continue
				}
				if n := differing(draw(b, f), draw(baked, f), 0); n > 0 {
					t.Errorf("%s: %d pixels differ", name, n)
				}
			}
			noisy := func() *lightbake.CameraImage {
				ci := &lightbake.CameraImage{Width: w, Height: h, Pix: make([]math3d.Vec3, w*h)}
				for i := range ci.Pix {
					v := float32((i*7919)%97) / 97
					ci.Pix[i] = math3d.Vec3{X: v, Y: 1 - v, Z: 0.5}
				}
				return ci
			}
			if !sameBounds {
				return
			}
			gotDN := renderlookdev.DenoiseCameraImage(b, cam, w, h, image.Rectangle{}, noisy(), renderlookdev.DenoiseFilterATrous)
			wantDN := renderlookdev.DenoiseCameraImage(baked, cam, w, h, image.Rectangle{}, noisy(), renderlookdev.DenoiseFilterATrous)
			for i := range gotDN.Pix {
				if gotDN.Pix[i] != wantDN.Pix[i] {
					t.Errorf("denoise: pixel %d is %v, want %v", i, gotDN.Pix[i], wantDN.Pix[i])
					break
				}
			}
		})
	}
}
