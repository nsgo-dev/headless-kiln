package clitests12

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
	"golang.org/x/image/font/gofont/goregular"
)

// TestBlendFileCommands runs a Blender 5.2 file with a skinned, shape-keyed body through convert, import, inspect and check, the commands that take a model file reading it as they read an .fbx, a file saved mid-animation through -pose current and the cutscene import writes for its active actions, and a file with what kiln leaves out through convert's report.
func TestBlendFileCommands(t *testing.T) {
	dir := t.TempDir()
	copyFixture := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "formats", "blend", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, filepath.Base(name))
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rigged := copyFixture("rigged_b52.blend")

	code, st, stderr := clitest1.RunCapture(t, "convert", rigged, "-o", filepath.Join(dir, "rigged.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if r := res.Blend; r == nil || r.Format != "blend" || r.Version != "5.2" || r.Up != "+z" || r.Triangles != 60 || r.Skins != 1 || r.Joints != 3 || r.MorphTargets != 2 || len(r.Dropped) != 0 {
		t.Fatalf("convert: report %+v", res.Blend)
	}
	code, st, stderr = clitest1.RunCapture(t, "convert", rigged, "-o", filepath.Join(dir, "rigged.glb"))
	if code != clicore.ExitOK || !strings.Contains(st, "Blender 5.2") {
		t.Errorf("convert text: exit %d\n%s\n%s", code, st, stderr)
	}

	code, st, stderr = clitest1.RunCapture(t, "import", rigged, "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.Blend == nil || imp.Converted != rigged+".glb" || imp.Bounds == nil {
		t.Errorf("import result %+v, report %+v", imp, imp.Blend)
	}
	for _, args := range [][]string{{"import", rigged, "-unit", "cm"}, {"import", rigged, "-up", "z"}} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}

	code, st, stderr = clitest1.RunCapture(t, "inspect", rigged, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect: exit %d\n%s\n%s", code, st, stderr)
	}
	var ins cliassemble3.InspectResult
	clitest1.DecodeOne(t, st, &ins)
	if ins.Scene.WorldBounds == nil {
		t.Errorf("inspect: no world bounds in %+v", ins.Scene)
	}
	if code, st, stderr := clitest1.RunCapture(t, "check", rigged); code != clicore.ExitOK {
		t.Errorf("check: exit %d\n%s\n%s", code, st, stderr)
	}

	posed := copyFixture("pose_b52.blend")
	code, st, stderr = clitest1.RunCapture(t, "convert", posed, "-pose", "current", "-o", filepath.Join(dir, "pose.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert -pose current: exit %d\n%s\n%s", code, st, stderr)
	}
	res = cliassemble3.ConvertResult{}
	clitest1.DecodeOne(t, st, &res)
	if r := res.Blend; r == nil || r.Pose != "current" || r.Frame == nil || *r.Frame != 7 || len(r.ActiveClips) != 3 {
		t.Errorf("convert -pose current: report %+v", res.Blend)
	}
	for _, args := range [][]string{{"convert", posed, "-pose", "bind"}, {"convert", filepath.Join(dir, "pose.glb"), "-pose", "current"}, {"import", filepath.Join(dir, "pose.glb"), "-pose", "rest"}} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}

	// An import of a file with active actions plays them in a cutscene beside the scene.
	code, st, stderr = clitest1.RunCapture(t, "import", posed, "-pose", "current", "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import -pose current: exit %d\n%s\n%s", code, st, stderr)
	}
	imp = clibakemaps.ImportResult{}
	clitest1.DecodeOne(t, st, &imp)
	cut, err := os.ReadFile(imp.Cutscene)
	if err != nil {
		t.Fatalf("import -pose current: cutscene %q: %v", imp.Cutscene, err)
	}
	for _, want := range []string{"gltfClip: \"Bend\"", "gltfClip: \"Puff\"", "target: pose_b52"} {
		if !strings.Contains(string(cut), want) {
			t.Errorf("cutscene has no %s:\n%s", want, cut)
		}
	}
	if code, st, stderr := clitest1.RunCapture(t, "frames", imp.Scene, "-anim", imp.Cutscene, "-fps", "2", "-size", "16x9", "-device", "cpu", "-o", filepath.Join(dir, "frames"), "-sheet=false"); code != clicore.ExitOK {
		t.Errorf("frames -anim of the import's cutscene: exit %d\n%s\n%s", code, st, stderr)
	}
	// An active action that makes no clip is not in the cutscene, which could not play it.
	empty := copyFixture("deform/actions/emptyclip_b52.blend")
	code, st, stderr = clitest1.RunCapture(t, "import", empty, "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import of an active action without a clip: exit %d\n%s\n%s", code, st, stderr)
	}
	imp = clibakemaps.ImportResult{}
	clitest1.DecodeOne(t, st, &imp)
	if cut, err = os.ReadFile(imp.Cutscene); err != nil || !strings.Contains(string(cut), "gltfClip: \"Slide\"") || strings.Contains(string(cut), "Spin") {
		t.Errorf("import of an active action without a clip: cutscene %v\n%s", err, cut)
	}
	if code, st, stderr := clitest1.RunCapture(t, "frames", imp.Scene, "-anim", imp.Cutscene, "-fps", "2", "-size", "16x9", "-device", "cpu", "-o", filepath.Join(dir, "empty-frames"), "-sheet=false"); code != clicore.ExitOK {
		t.Errorf("frames -anim of a cutscene beside an empty clip: exit %d\n%s\n%s", code, st, stderr)
	}
	// Staged as Blender renders it, the cutscene plays the scene's frame range, 1 to 30 at 24 fps, once.
	code, st, stderr = clitest1.RunCapture(t, "import", posed, "-pose", "current", "-look", "blend", "-o", filepath.Join(dir, "staged.scene.yaml"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import -look blend: exit %d\n%s\n%s", code, st, stderr)
	}
	imp = clibakemaps.ImportResult{}
	clitest1.DecodeOne(t, st, &imp)
	if cut, err = os.ReadFile(imp.Cutscene); err != nil || !strings.Contains(string(cut), "length: 1.2083333333333333s") || !strings.Contains(string(cut), "clipOffset: 0.041666666666666664s") || strings.Contains(string(cut), "loop: true") {
		t.Errorf("import -look blend: cutscene %v\n%s", err, cut)
	}
	if code, st, stderr := clitest1.RunCapture(t, "frames", imp.Scene, "-anim", imp.Cutscene, "-fps", "2", "-size", "16x9", "-device", "cpu", "-o", filepath.Join(dir, "staged-frames"), "-sheet=false"); code != clicore.ExitOK {
		t.Errorf("frames -anim of the staged cutscene: exit %d\n%s\n%s", code, st, stderr)
	}

	modifier := copyFixture("modifier_b52.blend")
	code, st, stderr = clitest1.RunCapture(t, "convert", modifier, "-o", filepath.Join(dir, "modifier.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("convert modifier: exit %d\n%s\n%s", code, st, stderr)
	}
	for _, want := range []string{"left out geometry_nodes on GN", "left out text on Label"} {
		if !strings.Contains(st, want) {
			t.Errorf("convert modifier: no %q in\n%s", want, st)
		}
	}
}

// TestBlendSceneImport imports testdata/stage_b52.blend of the .blend importer, which kiln import stages as Blender renders it by default: the scene file passes kiln check, renders a preview through its camera's depth of field, and holds the file's world, colour management, unit scale, cameras, linked lights, light probes and speakers, while -look pbr stages the model under kiln's own rig instead.
func TestBlendSceneImport(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "scene", "sceneimport", "testdata", "stage_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "stage.blend")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, stderr := clitest1.RunCapture(t, "import", in, "-preview", filepath.Join(dir, "preview.png"), "-size", "16x9", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if r := imp.Blend.Render; r == nil || r.Width != 640 || r.Height != 360 || r.FrameStart != 10 || r.FrameEnd != 70 || r.UnitScale != 0.5 || math.Abs(r.FPS-30/1.001) > 1e-5 {
		t.Errorf("render settings %+v", imp.Blend.Render)
	}
	if imp.Scale != 0.5 || imp.Preview == "" || len(imp.SoundFiles) != 4 {
		t.Errorf("import result: scale %g, preview %q, sound files %q", imp.Scale, imp.Preview, imp.SoundFiles)
	}
	for _, p := range imp.SoundFiles {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
	if code, st, stderr := clitest1.RunCapture(t, "check", imp.Scene); code != clicore.ExitOK {
		t.Errorf("check: exit %d\n%s\n%s", code, st, stderr)
	}
	raw, err := os.ReadFile(imp.Scene)
	if err != nil {
		t.Fatal(err)
	}
	var doc sceneformat.SceneDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	env := doc.Environment
	if env == nil || env.Sky == nil || env.Sky.Kind != sceneformat.SkyHDR || env.Tonemapping != sceneformat.TonemapAgX || env.Exposure == nil || math.Abs(float64(*env.Exposure)-math.Sqrt2) > 1e-5 || env.Fog == nil || math.Abs(float64(env.Fog.Density)-0.04) > 1e-6 {
		t.Fatalf("environment %+v\n%s", env, raw)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(env.Sky.HDR))); err != nil {
		t.Errorf("sky: %v", err)
	}
	objects := map[string]sceneformat.ObjectDoc{}
	for _, l := range doc.Layers {
		for _, o := range l.Objects {
			objects[o.ID] = o
		}
	}
	for _, id := range []string{"cam", "key_light", "fill_light", "ground", "Lit", "PlaneProbe"} {
		if _, ok := objects[id]; ok {
			t.Errorf("staged scene has object %s", id)
		}
	}
	// The scene keeps Blender's render settings, at half a metre a Blender unit.
	if r := doc.Render; r == nil || r.Resolution == nil || *r.Resolution != [2]int{640, 360} || r.FrameRange == nil || *r.FrameRange != [2]int{10, 70} || r.FPS == nil || math.Abs(float64(*r.FPS)-30/1.001) > 1e-4 {
		t.Errorf("scene render settings %+v", doc.Render)
	}
	// Light links put the model's nodes on render layers through the model object's node masks.
	cam, spot, model, speaker := objects["Camera"].Camera, objects["Spot"].Light, objects["stage"], objects["Speaker"].Sound
	layer := func(node string) uint32 {
		if m, ok := model.NodeMasks[node]; ok && m.LightMask != nil {
			return *m.LightMask
		}
		return 1
	}
	if cam == nil || !cam.Current || cam.FocalLength == nil || *cam.FocalLength != 35 || cam.Near == nil || math.Abs(float64(*cam.Near)-0.025) > 1e-6 || cam.DOF == nil {
		t.Errorf("camera %+v", cam)
	}
	if spot == nil || spot.LightMask == 0 || spot.LightMask&layer("Lit") == 0 || spot.LightMask&layer("Floor") != 0 || spot.LightMask&1 != 0 {
		t.Errorf("spot light %+v, node masks %+v", spot, model.NodeMasks)
	}
	if model.Model == "" || model.ModelNode != "" || objects["VolumeProbe"].LightProbeGrid == nil || objects["SphereProbe"].ReflectionProbe == nil {
		t.Errorf("model %+v, probes %+v %+v", model, objects["VolumeProbe"], objects["SphereProbe"])
	}
	if speaker == nil || !speaker.Autoplay || speaker.Rolloff != "exponential" || math.Abs(float64(speaker.Near)-1) > 1e-6 {
		t.Errorf("speaker %+v", speaker)
	}
	if !slices.ContainsFunc(imp.Blend.Dropped, func(d sceneimport.Drop) bool { return d.Kind == "color_management" && d.Target == "AgX - Punchy" }) {
		t.Errorf("no drop of the look in %+v", imp.Blend.Dropped)
	}

	// -look pbr stages the model under kiln's rig, and -look blend takes only a .blend file.
	code, st, stderr = clitest1.RunCapture(t, "import", in, "-look", "pbr", "-o", filepath.Join(dir, "pbr.scene.yaml"))
	if code != clicore.ExitOK {
		t.Fatalf("import -look pbr: exit %d\n%s\n%s", code, st, stderr)
	}
	pbr, err := os.ReadFile(filepath.Join(dir, "pbr.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pbr), "id: key_light") || strings.Contains(string(pbr), "id: Speaker") {
		t.Errorf("import -look pbr:\n%s", pbr)
	}
	if code, _, _ := clitest1.RunCapture(t, "import", imp.Converted, "-look", "blend"); code != clicore.ExitUsage {
		t.Errorf("import -look blend of a .glb: exit %d, want usage", code)
	}
}

// TestBlendPointCloudCommands converts and imports testdata/pointcloud_b52.blend of the .blend importer: convert writes its point clouds as glTF points by default and as spheres with -point-cloud spheres, and the import of the spheres passes kiln check; -point-cloud takes points or spheres, for a .blend file only.
func TestBlendPointCloudCommands(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "scene", "sceneimport", "testdata", "pointcloud_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "points.blend")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		mode              string
		points, triangles int
	}{{"points", 10, 0}, {"spheres", 0, 800}} {
		code, st, stderr := clitest1.RunCapture(t, "convert", in, "-point-cloud", c.mode, "-o", filepath.Join(dir, c.mode+".glb"), "-json")
		if code != clicore.ExitOK {
			t.Fatalf("convert -point-cloud %s: exit %d\n%s\n%s", c.mode, code, st, stderr)
		}
		var res cliassemble3.ConvertResult
		clitest1.DecodeOne(t, st, &res)
		if r := res.Blend; r == nil || r.Points != c.points || r.Triangles != c.triangles {
			t.Errorf("convert -point-cloud %s: report %+v", c.mode, res.Blend)
		}
	}
	code, st, stderr := clitest1.RunCapture(t, "import", in, "-point-cloud", "spheres", "-preview", filepath.Join(dir, "preview.png"), "-size", "16x9", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import -point-cloud spheres: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if code, st, stderr := clitest1.RunCapture(t, "check", imp.Scene); code != clicore.ExitOK {
		t.Errorf("check: exit %d\n%s\n%s", code, st, stderr)
	}
	// NSGo Game draws glTF points, so the default import frames and previews them without warnings.
	code, st, stderr = clitest1.RunCapture(t, "import", in, "-o", filepath.Join(dir, "points.scene.yaml"), "-preview", filepath.Join(dir, "points.png"), "-size", "16x9", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var pts clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &pts)
	if len(pts.Diagnostics) > 0 || pts.Bounds == nil || pts.Bounds.Max[1]-pts.Bounds.Min[1] <= 0 {
		t.Errorf("import of glTF points: diagnostics %+v, bounds %+v", pts.Diagnostics, pts.Bounds)
	}
	for _, args := range [][]string{{"convert", in, "-point-cloud", "quads"}, {"convert", filepath.Join(dir, "spheres.glb"), "-point-cloud", "spheres"}} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

// TestBlendEvaluateRender converts testdata/rendermode_b52.blend of the .blend importer with -evaluate render, whose render levels and resolutions draw more triangles than the default viewport settings, and imports it so; -evaluate takes viewport or render, for a .blend file only.
func TestBlendEvaluateRender(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "scene", "sceneimport", "testdata", "rendermode_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "rendermode.blend")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	triangles := map[string]int{}
	for _, mode := range []string{"viewport", "render"} {
		code, st, stderr := clitest1.RunCapture(t, "convert", in, "-evaluate", mode, "-o", filepath.Join(dir, mode+".glb"), "-json")
		if code != clicore.ExitOK {
			t.Fatalf("convert -evaluate %s: exit %d\n%s\n%s", mode, code, st, stderr)
		}
		var res cliassemble3.ConvertResult
		clitest1.DecodeOne(t, st, &res)
		if res.Blend == nil {
			t.Fatalf("convert -evaluate %s: no report", mode)
		}
		triangles[mode] = res.Blend.Triangles
	}
	if triangles["render"] <= triangles["viewport"] {
		t.Errorf("triangles %v, want more with render", triangles)
	}
	if code, st, stderr := clitest1.RunCapture(t, "import", in, "-evaluate", "render", "-o", filepath.Join(dir, "render.scene.yaml"), "-json"); code != clicore.ExitOK {
		t.Fatalf("import -evaluate render: exit %d\n%s\n%s", code, st, stderr)
	}
	for _, args := range [][]string{{"convert", in, "-evaluate", "final"}, {"convert", filepath.Join(dir, "render.glb"), "-evaluate", "render"}} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

// TestBlendCurvesImport imports the Curves fixture of package blendhair, whose curves NSGo Game draws as glTF lines: all 18 of them, as Blender evaluates them (curves_b52.json), and the scene frames and previews them.
func TestBlendCurvesImport(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "formats", "blendhair", "testdata", "curves_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "hair.blend")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, stderr := clitest1.RunCapture(t, "import", in, "-preview", filepath.Join(dir, "hair.png"), "-size", "16x9", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.Blend == nil || imp.Blend.Curves != 18 || len(imp.Diagnostics) > 0 || imp.Bounds == nil || imp.Bounds.Max[1]-imp.Bounds.Min[1] <= 0 {
		t.Errorf("import: blend report %+v, diagnostics %+v, bounds %+v", imp.Blend, imp.Diagnostics, imp.Bounds)
	}
}

// TestBlendHairImport imports the hair particle fixture of package blendhair, whose hair NSGo Game draws as glTF lines below the emitters' meshes: the scene previews them, with the systems kiln leaves out reported.
func TestBlendHairImport(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "formats", "blendhair", "testdata", "hair_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "hair.blend")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, stderr := clitest1.RunCapture(t, "import", in, "-preview", filepath.Join(dir, "hair.png"), "-size", "16x9", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.Blend == nil || imp.Blend.Curves != 114 || imp.Blend.Triangles == 0 || len(imp.Blend.Dropped) == 0 {
		t.Errorf("import: blend report %+v", imp.Blend)
	}
	for _, d := range imp.Diagnostics {
		t.Errorf("import: diagnostic %+v", d)
	}
}

// TestBlendFileTexturesAboveFolder converts a .blend file in a folder beside the one its image and font are in, through kiln convert and through ModelDirFS, which the commands that take a model read it with.
func TestBlendFileTexturesAboveFolder(t *testing.T) {
	root := t.TempDir()
	fixture, err := os.ReadFile(filepath.Join("..", "scene", "sceneimport", "testdata", "linkedup_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"blend/scene.blend": fixture, "textures/brick.png": pic.Bytes(), "fonts/Go-Regular.ttf": goregular.TTF} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	model := filepath.Join(root, "blend", "scene.blend")
	check := func(what string, glb []byte) {
		t.Helper()
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(glb, pic.Bytes()) {
			t.Errorf("%s: the image is not embedded", what)
		}
		if !slices.ContainsFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "label" && n.Mesh >= 0 }) {
			t.Errorf("%s: the text has no mesh", what)
		}
	}
	out := filepath.Join(root, "scene.glb")
	if code, st, stderr := clitest1.RunCapture(t, "convert", model, "-o", out); code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	glb, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	check("convert", glb)
	fsys, name, err := climesh.ModelDirFS(model)
	if err != nil {
		t.Fatal(err)
	}
	if glb, err = fs.ReadFile(fsys, name); err != nil {
		t.Fatal(err)
	}
	check("ModelDirFS", glb)
}
