package clitests13

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// vatNSGoColumn writes a square column two metres tall skinned to two joints, whose upper joint bends it 50 degrees about Z and back over one second in the clip "bend"; its sides and its top are two parts, so the bake merges them.
func vatNSGoColumn(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("column")
	j0 := scene3d.NewNode("j0")
	j1 := scene3d.NewNode("j1")
	j1.SetPosition(math3d.Vec3{Y: 1})
	for _, c := range [][2]*scene3d.Node{{root, meshNode}, {root, j0}, {j0, j1}} {
		if err := c[0].AddChild(c[1]); err != nil {
			t.Fatal(err)
		}
	}
	const rings, half, height = 8, 0.25, 2.0
	weight := func(y float32) ([4]uint16, math3d.Vec4) {
		w := min(max((y-0.6)/0.8, 0), 1)
		return [4]uint16{0, 1}, math3d.Vec4{X: 1 - w, Y: w}
	}
	var sides render3d.Mesh
	var sidesSkin scenemodel.PartSkin
	corners := [5][2]float32{{-half, half}, {half, half}, {half, -half}, {-half, -half}, {-half, half}}
	for s := range 4 {
		a, b := corners[s], corners[s+1]
		n := math3d.Vec3{X: (a[0] + b[0]) / (2 * half), Z: (a[1] + b[1]) / (2 * half)}
		base := uint32(len(sides.Positions))
		for k := range rings + 1 {
			y := float32(k) * height / rings
			for _, c := range [2][2]float32{a, b} {
				sides.Positions = append(sides.Positions, math3d.Vec3{X: c[0], Y: y, Z: c[1]})
				sides.Normals = append(sides.Normals, n)
				sides.UVs = append(sides.UVs, math3d.Vec2{X: float32(s) / 4, Y: y / height})
				j, w := weight(y)
				sidesSkin.Joints = append(sidesSkin.Joints, j)
				sidesSkin.Weights = append(sidesSkin.Weights, w)
			}
			if k > 0 {
				i := base + uint32(2*k)
				sides.Indices = append(sides.Indices, i-2, i-1, i+1, i-2, i+1, i)
			}
		}
	}
	var top render3d.Mesh
	var topSkin scenemodel.PartSkin
	for _, c := range corners[:4] {
		top.Positions = append(top.Positions, math3d.Vec3{X: c[0], Y: height, Z: c[1]})
		top.Normals = append(top.Normals, math3d.Vec3{Y: 1})
		top.UVs = append(top.UVs, math3d.Vec2{X: c[0] + 0.5, Y: c[1] + 0.5})
		j, w := weight(height)
		topSkin.Joints = append(topSkin.Joints, j)
		topSkin.Weights = append(topSkin.Weights, w)
	}
	top.Indices = []uint32{0, 1, 2, 0, 2, 3}
	lin := float32(scenelighting.SRGBToLinear(200.0 / 255))
	mat := scenemodel.Material{Name: "column", BaseColor: math3d.Vec4{X: lin, Y: lin, Z: lin, W: 1}, Roughness: 0.6}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -1})}}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"column": meshNode},
		Drawables: []*scenemodel.Drawable{{Node: meshNode, Object: "column", Skin: skin, Parts: []scenemodel.Part{
			{Mesh: sides, MeshID: 1, MaterialID: 1, Material: mat, Skin: &sidesSkin},
			{Mesh: top, MeshID: 2, MaterialID: 1, Material: mat, Skin: &topSkin},
		}}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    2,
		Materials: 1,
	}
	bend := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 50*math.Pi/180)
	anims := []scenemodel.GLBAnimation{{
		Name:     "bend",
		Times:    []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{{Node: j1, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), bend, math3d.QuatIdentity()}}},
	}}
	data, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WriteFile(path, data); err != nil {
		t.Fatal(err)
	}
}

// vatNSGoRender renders scene at 64x36 on the CPU with extra flags.
func vatNSGoRender(t *testing.T, scene, out string, extra ...string) *image.NRGBA {
	t.Helper()
	args := append([]string{"render", scene, "-size", "64x36", "-device", "cpu", "-o", out}, extra...)
	if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s", scene, code, stderr)
	}
	return readNRGBA(t, out)
}

// vatNSGoMask returns which pixels of img differ from its top-left corner, the background.
func vatNSGoMask(img *image.NRGBA) []bool {
	mask := make([]bool, len(img.Pix)/4)
	for i := range mask {
		for k := range 3 {
			if d := int(img.Pix[4*i+k]) - int(img.Pix[k]); d < -24 || d > 24 {
				mask[i] = true
			}
		}
	}
	return mask
}

func vatNSGoMismatch(a, b []bool) (diff, covered int) {
	for i := range a {
		if a[i] || b[i] {
			covered++
		}
		if a[i] != b[i] {
			diff++
		}
	}
	return diff, covered
}

// TestVATNSGoPlayback bakes the bending column with kiln vat -nsgo inside an NSGo Game project and plays it in NSGo Game: the material reads back with the bundle's constants, the column it draws unlit at 0.2 s and 0.5 s covers what NSGo Game draws of the source animation posed by a cutscene at the same times, and the written scene renders the lit pose -nsgo-time names.
func TestVATNSGoPlayback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte("name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vatNSGoColumn(t, filepath.Join(dir, "column.glb"))
	out := filepath.Join(dir, "column-vat")
	code, stdout, stderr := clitest1.RunCapture(t, "vat", filepath.Join(dir, "column.glb"), "-out-dir", out, "-fps", "10", "-nsgo", "-nsgo-time", "0.5", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("vat exit %d: %s %s", code, stderr, stdout)
	}
	var res clitexpack.VatResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	if res.Format != "png16" || res.VertexCount != 76 || res.FrameCount != 10 || res.NSGo == nil || res.NSGo.Scene != filepath.Join(out, "column.scene.yaml") {
		t.Fatalf("vat result %+v nsgo %+v", res, res.NSGo)
	}

	// The material names its shader and textures from the project root, with the clip's constants.
	data, err := os.ReadFile(res.NSGo.Material)
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	if m.Shader != "column-vat/nsgo/"+clitexpack.VATNSGoShaderFile || m.Params.Textures["vat_pos"].Path != "column-vat/pos.png" || m.Params.Textures["vat_norm"].Path != "column-vat/norm.png" {
		t.Fatalf("shader %q textures %v", m.Shader, m.Params.Textures)
	}
	// The png16 textures reach the shader as floats rather than truncated to 8 bits.
	if m.Params.TexturePrecision["vat_pos"] != resource.TexturePrecisionFloat || m.Params.TexturePrecision["vat_norm"] != resource.TexturePrecisionFloat {
		t.Fatalf("texture precision %v, want float for vat_pos and vat_norm", m.Params.TexturePrecision)
	}
	for k, v := range map[string]float32{clitexpack.VATNSGoTime: 0.5, "vat_fps": 10, "vat_frame_count": 10, "vat_start_row": 0, "vat_rows_per_frame": 1, "vat_tex_width": 76, "vat_loop": 1, "vat_delta": 0} {
		if got, ok := m.Params.Scalars[k]; !ok || got != v {
			t.Errorf("param %s = %v (%v), want %v", k, got, ok, v)
		}
	}
	for k := range 3 {
		if m.Params.Vec3["vat_bounds_min"][k] != float32(res.BoundsMin[k]) || m.Params.Vec3["vat_bounds_max"][k] != float32(res.BoundsMax[k]) {
			t.Fatalf("bounds params %v, want %v..%v", m.Params.Vec3, res.BoundsMin, res.BoundsMax)
		}
	}

	// The source plays through a cutscene in a scene with the written scene's camera.
	sceneData, err := os.ReadFile(res.NSGo.Scene)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(sceneData, sceneformat.ParseOptions{File: "column.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	objs := doc.Layers[0].Objects
	// The VAT casts the shadow of its animated shape, through the shader's vs_shadow, under the scene's key light.
	if len(objs) != 4 || objs[1].Light == nil || !objs[1].Light.Shadows || objs[3].Model != "column-vat/nsgo/column.glb" || objs[3].Material != "column-vat/nsgo/column.material.yaml" || objs[3].CastShadow != "" || !(objs[3].ExtraCullMargin > 0) {
		t.Fatalf("scene objects %+v", objs)
	}
	writeScene := func(name string, obj sceneformat.ObjectDoc) string {
		d := *doc
		d.Layers = []sceneformat.LayerDoc{{Name: "main", Objects: append(slices.Clone(objs[:3]), obj)}}
		enc, err := sceneformat.Encode(&d)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name+".scene.yaml")
		if err := os.WriteFile(p, enc, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	src := writeScene("source", sceneformat.ObjectDoc{ID: "column", Model: "column.glb"})
	cut := filepath.Join(dir, "bend.cutscene.yaml")
	if err := os.WriteFile(cut, []byte("version: 2\nkind: timeline\nscene: source.scene.yaml\nlength: 1s\ntracks:\n  - id: bend\n    kind: animation\n    target: column\n    clips:\n      - start: 0s\n        duration: 1s\n        gltfClip: bend\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Unlit at each time, the VAT draws the column where the source animation puts it.
	var masks [][]bool
	var vats []*image.NRGBA
	for _, tm := range []float32{0.2, 0.5} {
		m.Params.Scalars[clitexpack.VATNSGoTime] = tm
		enc, err := resource.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("unlit-%02.0f", tm*10)
		if err := os.WriteFile(filepath.Join(dir, name+".material.yaml"), enc, 0o644); err != nil {
			t.Fatal(err)
		}
		vatScene := writeScene(name, sceneformat.ObjectDoc{ID: "vat", Model: objs[3].Model, Material: name + ".material.yaml", ExtraCullMargin: objs[3].ExtraCullMargin})
		vat := vatNSGoRender(t, vatScene, filepath.Join(dir, name+".png"), "-shading", "unlit")
		ref := vatNSGoRender(t, src, filepath.Join(dir, fmt.Sprintf("source-%02.0f.png", tm*10)), "-anim", cut, "-t", fmt.Sprint(tm), "-shading", "unlit")
		vm, rm := vatNSGoMask(vat), vatNSGoMask(ref)
		diff, covered := vatNSGoMismatch(vm, rm)
		if covered < 60 || diff > covered/12 {
			t.Errorf("at %vs the VAT and the source differ on %d of %d covered pixels", tm, diff, covered)
		}
		masks = append(masks, rm)
		vats = append(vats, vat)
	}
	// The two poses differ by more than the VAT differs from the source, so the comparison sees the bend.
	if diff, covered := vatNSGoMismatch(masks[0], masks[1]); diff < covered/6 {
		t.Errorf("the source poses at 0.2 s and 0.5 s differ on only %d of %d pixels", diff, covered)
	}
	if diff, covered := vatNSGoMismatch(vatNSGoMask(vats[0]), masks[1]); diff < covered/6 {
		t.Errorf("the VAT at 0.2 s matches the source at 0.5 s: %d of %d pixels differ", diff, covered)
	}

	// The shader adds the scene time to vat_time: the 0.2 s material seeked 0.3 s into the scene draws the pose the 0.5 s material draws at time 0, and not its own.
	seekMask := func(scene string, at time.Duration) []bool {
		sc, ds, err := sceneclothedit1.Load(filepath.Join(dir, scene), scenecore2.LoadOptions{})
		if err != nil || sc == nil || sc.Built == nil {
			t.Fatalf("load %s: %v %v", scene, err, ds)
		}
		cam, ok := sc.Built.ActiveCamera(64.0 / 36)
		if !ok {
			t.Fatalf("%s has no camera", scene)
		}
		sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: 64, H: 36, SS: 1, MSAA: 4, Device: rendercore.DeviceCPU, Shading: "unlit"})
		if err != nil {
			t.Fatal(err)
		}
		defer sess.Close()
		sc.Built.SeekTime(at)
		frame, _, err := sess.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewNRGBA(frame.Bounds())
		draw.Draw(img, img.Bounds(), frame, frame.Bounds().Min, draw.Src)
		return vatNSGoMask(img)
	}
	seeked, at05, at02 := seekMask("unlit-02.scene.yaml", 300*time.Millisecond), seekMask("unlit-05.scene.yaml", 0), seekMask("unlit-02.scene.yaml", 0)
	if diff, covered := vatNSGoMismatch(seeked, at05); covered < 60 || diff > covered/12 {
		t.Errorf("seeked 0.3 s past vat_time 0.2, the VAT and the 0.5 s material differ on %d of %d covered pixels", diff, covered)
	}
	if diff, covered := vatNSGoMismatch(seeked, at02); diff < covered/6 {
		t.Errorf("seeking the scene does not move the VAT: %d of %d pixels differ from the unseeked pose", diff, covered)
	}

	// The written scene draws the lit pose at -nsgo-time.
	lit := vatNSGoRender(t, res.NSGo.Scene, filepath.Join(dir, "lit.png"), "-asset-root", dir)
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "vat-nsgo.png"), lit, clitest1.PixelTolerance)
}

// TestVATNSGoUsage checks that -nsgo refuses what its players cannot play: EXR textures, which hold values the shaders do not decode, and 8-bit bones textures, which bones mode refuses anyway.
func TestVATNSGoUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "column.glb")
	vatNSGoColumn(t, in)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-nsgo", "-mode", "bones", "-format", "png8"}, "too coarse"},
		{[]string{"-nsgo", "-format", "exr-float"}, "PNG textures"},
		{[]string{"-nsgo", "-format", "exr-half"}, "PNG textures"},
		{[]string{"-nsgo-time", "1"}, "needs -nsgo"},
		{[]string{"-nsgo", "-nsgo-time", "-1"}, ">= 0"},
	} {
		args := append([]string{"vat", in, "-out-dir", filepath.Join(dir, "out")}, c.args...)
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", c.args, code, stderr, c.want)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "vat", in, "-out-dir", filepath.Join(dir, "ok"), "-nsgo", "-bit-depth", "8"); code != clicore.ExitOK {
		t.Errorf("-nsgo -bit-depth 8: exit %d: %s", code, stderr)
	}
	// An 8-bit bundle needs no texturePrecision.
	data, err := os.ReadFile(filepath.Join(dir, "ok", clitexpack.VATNSGoDir, "column.material.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Params.TexturePrecision) != 0 {
		t.Errorf("png8 bundle texture precision %v, want none", m.Params.TexturePrecision)
	}
}
