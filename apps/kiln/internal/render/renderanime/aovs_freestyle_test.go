package renderanime

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTestBoxMesh(w, h, d float32) render3d.Mesh {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -hw, Y: -hh, Z: hd}, {X: hw, Y: -hh, Z: hd}, {X: hw, Y: hh, Z: hd}, {X: -hw, Y: hh, Z: hd}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hw, Y: -hh, Z: -hd}, {X: -hw, Y: -hh, Z: -hd}, {X: -hw, Y: hh, Z: -hd}, {X: hw, Y: hh, Z: -hd}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hw, Y: -hh, Z: hd}, {X: hw, Y: -hh, Z: -hd}, {X: hw, Y: hh, Z: -hd}, {X: hw, Y: hh, Z: hd}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -hw, Y: -hh, Z: -hd}, {X: -hw, Y: -hh, Z: hd}, {X: -hw, Y: hh, Z: hd}, {X: -hw, Y: hh, Z: -hd}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -hw, Y: hh, Z: hd}, {X: hw, Y: hh, Z: hd}, {X: hw, Y: hh, Z: -hd}, {X: -hw, Y: hh, Z: -hd}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -hw, Y: -hh, Z: -hd}, {X: hw, Y: -hh, Z: -hd}, {X: hw, Y: -hh, Z: hd}, {X: -hw, Y: -hh, Z: hd}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for k := range 4 {
			m.Positions = append(m.Positions, f.v[k])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[k])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func buildTestAOVScene() (*scenemodel.Built, *scene3d.Camera) {
	// Two boxes with distinct materials and a corner floor creating both convex ridges and concave valleys.
	boxMesh := makeTestBoxMesh(1, 1, 1)
	floorMesh := makeTestBoxMesh(4, 0.2, 4)

	n1 := scene3d.NewNode("boxA")
	n1.SetPosition(math3d.Vec3{X: -0.6, Y: 0.5, Z: 0})
	n2 := scene3d.NewNode("boxB")
	n2.SetPosition(math3d.Vec3{X: 0.7, Y: 0.5, Z: -0.4})
	nFloor := scene3d.NewNode("floor")
	nFloor.SetPosition(math3d.Vec3{X: 0, Y: -0.1, Z: 0})

	matA := scenemodel.Material{Name: "red_metal", BaseColor: math3d.Vec4{X: 0.85, Y: 0.15, Z: 0.15, W: 1}, Roughness: 0.4}
	matB := scenemodel.Material{Name: "blue_plastic", BaseColor: math3d.Vec4{X: 0.15, Y: 0.35, Z: 0.85, W: 1}, Roughness: 0.5}
	matFloor := scenemodel.Material{Name: "grey_floor", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}, Roughness: 0.8}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "boxA",
				Node:   n1,
				Parts:  []scenemodel.Part{{Mesh: boxMesh, Material: matA, MaterialID: 0}},
			},
			{
				Object: "boxB",
				Node:   n2,
				Parts:  []scenemodel.Part{{Mesh: boxMesh, Material: matB, MaterialID: 1}},
			},
			{
				Object: "floor",
				Node:   nFloor,
				Parts:  []scenemodel.Part{{Mesh: floorMesh, Material: matFloor, MaterialID: 2}},
			},
		},
	}

	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0.2, Y: 1.6, Z: 3.4}, math3d.DegToRad(45), 64.0/48.0, 0.1, 50)
	cam.LookAt(math3d.Vec3{X: 0, Y: 0.3, Z: 0}, math3d.Vec3{X: 0, Y: 1, Z: 0})
	return b, cam
}

func TestAOVExtraPasses(t *testing.T) {
	b, cam := buildTestAOVScene()
	opts := renderpasses.PassOptions{W: 64, H: 48}
	passes := []string{renderpasses.PassPosition, renderpasses.PassUV, renderpasses.PassMaterialID, renderpasses.PassMist, renderpasses.PassUnlit, renderpasses.PassDepth, renderpasses.PassNormal, renderpasses.PassID}

	imgs, chans, err := renderpasses.RenderSoftwarePasses(b, cam, passes, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses: %v", err)
	}
	// Determinism check.
	imgs2, _, err := renderpasses.RenderSoftwarePasses(b, cam, passes, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses second run: %v", err)
	}
	for _, p := range passes {
		if !bytes.Equal(imgs[p].Pix, imgs2[p].Pix) {
			t.Errorf("pass %q is not deterministic across runs", p)
		}
	}

	// Verify position pass has exact float32 channels and non-zero world coordinates.
	posCh := chans[renderpasses.PassPosition]
	if len(posCh) != 3 || posCh[0].Name != "position.X" || posCh[1].Name != "position.Y" || posCh[2].Name != "position.Z" {
		t.Fatalf("unexpected position channels: %+v", posCh)
	}
	nonZeroPos := 0
	for i := range posCh[0].Data {
		if posCh[0].Data[i] != 0 || posCh[1].Data[i] != 0 || posCh[2].Data[i] != 0 {
			nonZeroPos++
		}
	}
	if nonZeroPos < 100 {
		t.Errorf("position pass had too few hit pixels: %d", nonZeroPos)
	}

	// Verify UV pass has exact float32 channels in [0, 1] and non-zero R/G pixels in PNG.
	uvCh := chans[renderpasses.PassUV]
	if len(uvCh) != 2 || uvCh[0].Name != "uv.U" || uvCh[1].Name != "uv.V" {
		t.Fatalf("unexpected uv channels: %+v", uvCh)
	}
	uvImg := imgs[renderpasses.PassUV]
	uvNonZero := 0
	for y := range 48 {
		for x := range 64 {
			c := uvImg.RGBAAt(x, y)
			if c.B != 0 {
				t.Fatalf("uv pass blue channel should be 0, got %d at (%d,%d)", c.B, x, y)
			}
			if c.R > 0 || c.G > 0 {
				uvNonZero++
			}
		}
	}
	if uvNonZero < 100 {
		t.Errorf("uv pass had too few UV pixels: %d", uvNonZero)
	}

	// Verify material-id pass pixels match MaterialIDMap and distinguish all 3 materials.
	matMap := renderpasses.MaterialIDMap(b)
	if len(matMap) != 3 {
		t.Fatalf("MaterialIDMap len = %d, want 3: %v", len(matMap), matMap)
	}
	matImg := imgs[renderpasses.PassMaterialID]
	seenMats := map[string]bool{}
	for y := range 48 {
		for x := range 64 {
			c := matImg.RGBAAt(x, y)
			if c.R == 0 && c.G == 0 && c.B == 0 {
				continue
			}
			hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
			label, ok := matMap[hex]
			if !ok {
				t.Fatalf("material-id pixel (%d,%d) colour %s not in MaterialIDMap %v", x, y, hex, matMap)
			}
			seenMats[label] = true
		}
	}
	if len(seenMats) != 3 {
		t.Errorf("expected all 3 materials visible in material-id pass, saw %v", seenMats)
	}

	// Verify mist pass: background pixels are white (255), geometry pixels vary, and linear vs quadratic differ.
	mistQuad := imgs[renderpasses.PassMist]
	if bg := mistQuad.RGBAAt(0, 0); bg.R != 255 || bg.G != 255 || bg.B != 255 {
		t.Errorf("mist background pixel (0,0) = %v, want white", bg)
	}
	mistLin, err := renderpasses.RenderPass(b, cam, renderpasses.PassMist, renderpasses.PassOptions{W: 64, H: 48, MistStart: 1.5, MistDepth: 4.0, MistFalloff: rendercore.MistFalloffLinear})
	if err != nil {
		t.Fatalf("RenderPass mist linear: %v", err)
	}
	mistQExplicit, err := renderpasses.RenderPass(b, cam, renderpasses.PassMist, renderpasses.PassOptions{W: 64, H: 48, MistStart: 1.5, MistDepth: 4.0, MistFalloff: rendercore.MistFalloffQuadratic})
	if err != nil {
		t.Fatalf("RenderPass mist quadratic: %v", err)
	}
	diffCount := 0
	for i := 0; i < len(mistLin.Pix); i += 4 {
		if mistLin.Pix[i] != mistQExplicit.Pix[i] {
			diffCount++
			if mistLin.Pix[i] < mistQExplicit.Pix[i] {
				t.Fatalf("linear mist (%d) should be >= quadratic mist (%d) for t in [0,1]", mistLin.Pix[i], mistQExplicit.Pix[i])
			}
		}
	}
	if diffCount < 50 {
		t.Errorf("expected linear and quadratic mist passes to differ on geometry, only %d pixels differed", diffCount)
	}
}

func TestCavityShading(t *testing.T) {
	b, cam := buildTestAOVScene()
	base, empty := renderlookdev.RenderMatcap(b, cam, 64, 48, image.Rectangle{}, renderlookdev.MatcapClay)
	if empty {
		t.Fatal("base matcap render was empty")
	}
	withCavity := image.NewRGBA(base.Bounds())
	copy(withCavity.Pix, base.Pix)
	renderpasses.ApplyCavity(withCavity, b, cam, 64, 48, image.Rectangle{}, 1.5)

	// Background pixel (0, 0) must remain unchanged.
	if withCavity.RGBAAt(0, 0) != base.RGBAAt(0, 0) {
		t.Errorf("cavity modified background pixel: got %v, want %v", withCavity.RGBAAt(0, 0), base.RGBAAt(0, 0))
	}

	brightened, darkened := 0, 0
	for y := range 48 {
		for x := range 64 {
			c0 := base.RGBAAt(x, y)
			c1 := withCavity.RGBAAt(x, y)
			l0 := int(c0.R) + int(c0.G) + int(c0.B)
			l1 := int(c1.R) + int(c1.G) + int(c1.B)
			if l1 > l0+3 {
				brightened++
			} else if l1 < l0-3 {
				darkened++
			}
		}
	}
	if brightened == 0 {
		t.Error("expected cavity shading to brighten convex ridges")
	}
	if darkened == 0 {
		t.Error("expected cavity shading to darken concave valleys")
	}

	// Verify Session integration with Cavity enabled vs disabled on matcap.
	sOff, err := NewSession(b, rendercore.Options{W: 64, H: 48, Shading: rendercore.ShadingMatcap})
	if err != nil {
		t.Fatalf("NewSession off: %v", err)
	}
	defer sOff.Close()
	imgOff, _, err := sOff.Frame(cam)
	if err != nil {
		t.Fatalf("Frame off: %v", err)
	}
	if !bytes.Equal(imgOff.Pix, base.Pix) {
		t.Error("Session with Cavity=false should be bit-exact with RenderMatcap")
	}

	sOn, err := NewSession(b, rendercore.Options{W: 64, H: 48, Shading: rendercore.ShadingMatcap, Cavity: true, CavityStrength: 1.5})
	if err != nil {
		t.Fatalf("NewSession on: %v", err)
	}
	defer sOn.Close()
	imgOn, _, err := sOn.Frame(cam)
	if err != nil {
		t.Fatalf("Frame on: %v", err)
	}
	if !bytes.Equal(imgOn.Pix, withCavity.Pix) {
		t.Error("Session with Cavity=true should match ApplyCavity")
	}
}

func TestFreestyleLineArt(t *testing.T) {
	b, cam := buildTestAOVScene()
	ink := color.RGBA{R: 250, G: 20, B: 180, A: 255}

	makeBlank := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 64, 48))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 240, 240, 240, 255
		}
		return img
	}

	thin := makeBlank()
	renderpasses.DrawFreestyle(thin, b, cam, renderpasses.FreestyleOptions{Color: ink, Width: 1.0, FullW: 64, FullH: 48})

	thick := makeBlank()
	renderpasses.DrawFreestyle(thick, b, cam, renderpasses.FreestyleOptions{Color: ink, Width: 3.0, FullW: 64, FullH: 48})

	countInked := func(im *image.RGBA) (full, partial int) {
		for i := 0; i < len(im.Pix); i += 4 {
			d := math.Abs(float64(im.Pix[i])-240) + math.Abs(float64(im.Pix[i+1])-240) + math.Abs(float64(im.Pix[i+2])-240)
			if d > 10 {
				if im.Pix[i+1] < 60 {
					full++
				} else {
					partial++
				}
			}
		}
		return full, partial
	}

	thinFull, _ := countInked(thin)
	thickFull, thickPartial := countInked(thick)
	if thinFull < 80 {
		t.Errorf("expected substantial ink contours at width 1.0, got %d inked pixels", thinFull)
	}
	if thickFull <= thinFull {
		t.Errorf("expected width 3.0 (%d) to ink more pixels than width 1.0 (%d)", thickFull, thinFull)
	}
	if thickPartial == 0 {
		t.Error("expected anti-aliased partial coverage pixels at width 3.0")
	}
}
