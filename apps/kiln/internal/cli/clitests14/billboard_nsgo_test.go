package clitests14

import (
	"image"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// lodCamera returns a perspective camera dist from center along dir, raised as clitest4.RaisedImpostorCamera raises it, whose view the bounding sphere of radius fills to 80% of its height at aspect.
func lodCamera(center math3d.Vec3, radius float32, dir math3d.Vec3, dist float64, aspect float64) *scene3d.Camera {
	up := climesh.ImpostorOrthoCamera(center, radius, dir).Up()
	sin, cos := math.Sincos(15 * math.Pi / 180)
	raised := dir.Norm().Scale(float32(cos)).Add(up.Scale(float32(sin))).Norm()
	fov := 2 * math.Asin(float64(radius)/dist) / 0.8
	cam := scene3d.NewPerspectiveCamera(center.Add(raised.Scale(float32(dist))), float32(fov), float32(aspect), float32(dist)*0.1, float32(dist)+2*radius)
	cam.LookAt(center, up)
	return cam
}

// differing returns the share of pixels where a and b differ by more than 8 in any channel.
func differing(a, b *image.RGBA) float64 {
	n := 0
	for i := 0; i < len(a.Pix); i += 4 {
		for c := range 4 {
			if d := int(a.Pix[i+c]) - int(b.Pix[i+c]); d > 8 || d < -8 {
				n++
				break
			}
		}
	}
	return float64(n) / float64(len(a.Pix)/4)
}

// TestBillboardNSGoLODScene loads the material and the far-LOD scene kiln billboard -shader wgsl writes with NSGo Game and draws the scene on the CPU: nearer than the crossover band the tree draws alone, farther the impostor card alone through the material, and inside the band the two fill complementary dithered shares of the tree's silhouette.
func TestBillboardNSGoLODScene(t *testing.T) {
	// The crossover, not the impostor's fidelity, is under test here, so a coarser atlas than TestBillboardShaderSceneRaised's, and small renders, keep the CPU's software shading of the bake and the card cheap.
	const atlas = 256
	tr := bakeTreeImpostor(t, atlas)

	raw, err := os.ReadFile(filepath.Join(tr.out, climesh.ImpostorMaterialFile))
	if err != nil {
		t.Fatal(err)
	}
	mat, err := resource.ParseAs[*resource.Material](raw)
	if err != nil {
		t.Fatalf("material: %v\n%s", err, raw)
	}
	wantTex := map[string]resource.ShaderTexture{impostorshader.WGSLAlbedo: {Path: "albedo.png"}, impostorshader.WGSLNormal: {Path: "normal.png"}, impostorshader.WGSLDepth: {Path: "depth.png"}}
	if mat.Shader != "shaders/"+impostorshader.WGSLFile || !mat.DoubleSided || mat.Filter != "linear" || mat.Repeat == nil || *mat.Repeat || !maps.Equal(mat.Params.Textures, wantTex) {
		t.Errorf("material:\n%s", raw)
	}
	src, err := os.ReadFile(filepath.Join(tr.out, filepath.FromSlash(mat.Shader)))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(mat.Params.Textures)) {
		if !strings.Contains(string(src), "textureSampleLevel("+name+", "+name+"_sampler") {
			t.Errorf("the shader samples no %s, which the material binds", name)
		}
	}
	if strings.Contains(string(src), "by hand") || !strings.Contains(string(src), climesh.ImpostorMaterialFile) {
		t.Errorf("the shader's header does not name the material kiln wrote:\n%s", strings.SplitN(string(src), "\n\n", 2)[0])
	}

	scenePath := filepath.Join(tr.out, climesh.ImpostorSceneFile)
	sraw, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.ParseWith(sraw, sceneformat.ParseOptions{File: scenePath})
	if err != nil {
		t.Fatal(err)
	}
	var model, card *sceneformat.ObjectDoc
	lights := 0
	for i := range sdoc.Layers[0].Objects {
		switch o := &sdoc.Layers[0].Objects[i]; {
		case o.ID == impostorshader.LODObjectModel:
			model = o
		case o.ID == impostorshader.LODObjectImpostor:
			card = o
		case o.Light != nil:
			lights++
		}
	}
	if model == nil || card == nil || lights == 0 || model.Model != climesh.ImpostorModelFile || card.Model != climesh.ImpostorCardFile || card.Material != climesh.ImpostorMaterialFile {
		t.Fatalf("scene:\n%s", sraw)
	}
	near, far := model.VisibilityRange, card.VisibilityRange
	lod := float64(far.Begin + far.BeginMargin)
	band := float64(far.BeginMargin)
	if near.Fade != sceneformat.VisibilityFadeDependencies || near.Parent != impostorshader.LODObjectImpostor || near.End != 0 || far.Fade != sceneformat.VisibilityFadeDependencies || !(band > 0) {
		t.Fatalf("visibility ranges %+v and %+v do not hand the model over to the card", near, far)
	}
	if want := climesh.ImpostorLODDistance(float64(tr.radius), atlas/8); math.Abs(lod-want) > 1e-3 {
		t.Errorf("crossover at %g m, want %g", lod, want)
	}

	lodScene := clitest4.LoadBillboardScene(t, scenePath, string(sraw))
	// alone is the scene with only the object id of the two, always drawn, under the same lights.
	alone := func(id string) *sceneclothedit1.Scene {
		doc, err := sceneformat.ParseWith(sraw, sceneformat.ParseOptions{File: scenePath})
		if err != nil {
			t.Fatal(err)
		}
		var kept []sceneformat.ObjectDoc
		for _, o := range doc.Layers[0].Objects {
			if o.ID == id || o.Light != nil {
				o.VisibilityRange = nil
				kept = append(kept, o)
			}
		}
		doc.Layers[0].Objects = kept
		data, err := sceneformat.Encode(doc)
		if err != nil {
			t.Fatal(err)
		}
		return clitest4.LoadBillboardScene(t, filepath.Join(tr.out, id+"-only.scene.yaml"), string(data))
	}
	modelOnly, cardOnly := alone(impostorshader.LODObjectModel), alone(impostorshader.LODObjectImpostor)
	const size = 64
	view := tr.views[0]
	render := func(dist float64) (lodImg, modelImg, cardImg *image.RGBA) {
		cam := lodCamera(tr.center, tr.radius, view, dist, 1)
		return clitest4.RenderCPU(t, lodScene, cam, size, size), clitest4.RenderCPU(t, modelOnly, cam, size, size), clitest4.RenderCPU(t, cardOnly, cam, size, size)
	}

	lodImg, modelImg, cardImg := render(0.5 * lod)
	if mask, _ := clitest4.OpaqueMask(modelImg); slices.Index(mask, true) < 0 {
		t.Fatal("the tree draws nothing from the near camera")
	}
	if d := differing(lodImg, modelImg); d > 0.001 {
		t.Errorf("at %.1f m, %.3f of the scene differs from the tree alone; the impostor should be hidden", 0.5*lod, d)
	}
	if d := differing(lodImg, cardImg); d < 0.01 {
		t.Errorf("at %.1f m the scene draws the impostor (%.3f differs from it)", 0.5*lod, d)
	}

	lodImg, modelImg, cardImg = render(1.5 * lod)
	if d := differing(lodImg, cardImg); d > 0.001 {
		t.Errorf("at %.1f m, %.3f of the scene differs from the impostor alone; the tree should be hidden", 1.5*lod, d)
	}
	if d := differing(lodImg, modelImg); d < 0.01 {
		t.Errorf("at %.1f m the scene draws the tree (%.3f differs from it)", 1.5*lod, d)
	}
	gotMask, _ := clitest4.OpaqueMask(lodImg)
	wantMask, _ := clitest4.OpaqueMask(modelImg)
	if iou := clitest4.MaskIoU(gotMask, wantMask); iou < 0.7 {
		t.Errorf("at %.1f m the impostor's silhouette IoU against the tree is %.3f, want at least 0.7", 1.5*lod, iou)
	}

	// Halfway through the band each object is at half fade: the tree keeps the pixels below NSGo Game's dither threshold and the card the rest.
	lodImg, modelImg, cardImg = render(lod - band/2)
	modelMask, _ := clitest4.OpaqueMask(modelImg)
	cardMask, _ := clitest4.OpaqueMask(cardImg)
	lodMask, _ := clitest4.OpaqueMask(lodImg)
	both, fromModel, fromCard := 0, 0, 0
	for i := range lodMask {
		if !modelMask[i] || !cardMask[i] {
			continue
		}
		both++
		px := lodImg.Pix[4*i : 4*i+4]
		if slices.Equal(px, modelImg.Pix[4*i:4*i+4]) {
			fromModel++
		} else if slices.Equal(px, cardImg.Pix[4*i:4*i+4]) {
			fromCard++
		}
	}
	t.Logf("crossover at %g m over %g m; mid-band: %d pixels both draw, %d from the tree, %d from the card", lod, band, both, fromModel, fromCard)
	if both == 0 || float64(fromModel) < 0.2*float64(both) || float64(fromCard) < 0.2*float64(both) {
		t.Errorf("mid-band, of %d pixels both cover, %d come from the tree and %d from the card; want each at least a fifth", both, fromModel, fromCard)
	}
	if iou := clitest4.MaskIoU(lodMask, modelMask); iou < 0.8 {
		t.Errorf("mid-band the scene's silhouette IoU against the tree is %.3f, want at least 0.8: the two fades leave holes", iou)
	}

	golden := clitest4.RenderCPU(t, lodScene, lodCamera(tr.center, tr.radius, view, 1.5*lod, 64.0/36), 64, 36)
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests14", "testdata", "billboard-nsgo-lod-far.png"), golden, clitest1.PixelTolerance)
}
