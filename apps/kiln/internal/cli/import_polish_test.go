package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemeshops"
)

// glbParts splits a binary glTF into its JSON document and binary chunk.
func glbParts(t *testing.T, path string) (map[string]json.RawMessage, []byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jLen := int(binary.LittleEndian.Uint32(b[12:16]))
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	rest := b[20+jLen:]
	bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
	return doc, rest[8 : 8+bLen]
}

// packTestGLB writes a binary glTF of a JSON document and a binary chunk.
func packTestGLB(js, bin []byte) []byte {
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	var b bytes.Buffer
	for _, v := range []uint32{0x46546C67, 2, uint32(12 + 8 + len(js) + 8 + len(bin)), uint32(len(js)), 0x4E4F534A} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.Write(js)
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(bin)))
	_ = binary.Write(&b, binary.LittleEndian, uint32(0x004E4942))
	b.Write(bin)
	return b.Bytes()
}

type glbImage struct {
	mime string
	img  image.Image
}

// glbImages decodes every image a binary glTF embeds, keyed by the material slot that samples it.
func glbImages(t *testing.T, path string) map[string]glbImage {
	t.Helper()
	doc, bin := glbParts(t, path)
	var images []struct {
		BufferView int    `json:"bufferView"`
		MimeType   string `json:"mimeType"`
	}
	var views []struct {
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
	}
	var textures []struct {
		Source int `json:"source"`
	}
	var materials []struct {
		PBR struct {
			BaseColor *struct{ Index int } `json:"baseColorTexture"`
		} `json:"pbrMetallicRoughness"`
		Normal *struct{ Index int } `json:"normalTexture"`
	}
	for key, dst := range map[string]any{"images": &images, "bufferViews": &views, "textures": &textures, "materials": &materials} {
		if err := json.Unmarshal(doc[key], dst); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	decode := func(texture int) glbImage {
		im := images[textures[texture].Source]
		v := views[im.BufferView]
		img, _, err := image.Decode(bytes.NewReader(bin[v.ByteOffset : v.ByteOffset+v.ByteLength]))
		if err != nil {
			t.Fatalf("decode %s image: %v", im.MimeType, err)
		}
		return glbImage{im.MimeType, img}
	}
	out := map[string]glbImage{}
	for _, m := range materials {
		if m.PBR.BaseColor != nil {
			out["baseColor"] = decode(m.PBR.BaseColor.Index)
		}
		if m.Normal != nil {
			out["normal"] = decode(m.Normal.Index)
		}
	}
	return out
}

// writeTexturedBoxScene writes a box whose material maps a 64x48 colour ramp and a 64x48 normal map whose columns tilt 45 degrees left and right in turn, so a resize that averages them shortens the normals to about 0.71.
func writeTexturedBoxScene(t *testing.T, dir string) string {
	t.Helper()
	albedo := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	normal := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			albedo.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 5), B: 120, A: 255})
			r := uint8(218)
			if x%2 == 1 {
				r = 38
			}
			normal.SetNRGBA(x, y, color.NRGBA{R: r, G: 128, B: 218, A: 255})
		}
	}
	for name, im := range map[string]image.Image{"albedo.png": albedo, "normal.png": normal} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, im); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name), buf.String())
	}
	writeFile(t, filepath.Join(dir, "box.material.yaml"), "type: material\nversion: 1\ntexture: albedo.png\nnormalMap:\n  texture: normal.png\n")
	scenePath := filepath.Join(dir, "box.scene.yaml")
	writeFile(t, scenePath, `version: 4
name: Box
layers:
  - name: main
    objects:
      - id: sun
        rotX: -0.8
        light:
          kind: directional
      - id: box
        mesh: box
        material: box.material.yaml
`)
	return scenePath
}

func TestMeshAndExportCompactTexturesCLI(t *testing.T) {
	dir := t.TempDir()
	scenePath := writeTexturedBoxScene(t, dir)
	glbPath := filepath.Join(dir, "box.glb")
	code, stdout, stderr := runCapture(t, "export", scenePath, "-o", glbPath, "-max-texture", "16", "-texture-format", "jpeg", "-json")
	if code != ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	var ex exportResult
	decodeOne(t, stdout, &ex)
	if ex.Textures == nil || len(ex.Textures.Changed) != 2 {
		t.Fatalf("export textures = %+v, want two rewritten images", ex.Textures)
	}
	imgs := glbImages(t, glbPath)
	base, nrm := imgs["baseColor"], imgs["normal"]
	if base.mime != "image/jpeg" || base.img.Bounds().Dx() != 16 || base.img.Bounds().Dy() != 12 {
		t.Errorf("base colour is %s %v, want a 16x12 JPEG", base.mime, base.img.Bounds())
	}
	if nrm.mime != "image/png" || nrm.img.Bounds().Dx() != 16 {
		t.Fatalf("normal map is %s %v, want a 16-wide PNG, since JPEG blocks would bend the surface", nrm.mime, nrm.img.Bounds())
	}
	c := color.NRGBAModel.Convert(nrm.img.At(8, 6)).(color.NRGBA)
	x, y, z := float64(c.R)/127.5-1, float64(c.G)/127.5-1, float64(c.B)/127.5-1
	if l := math.Sqrt(x*x + y*y + z*z); math.Abs(l-1) > 0.03 {
		t.Errorf("downscaled normal texel %v has length %.3f, want 1", c, l)
	}
	// The re-encoded file must still load and render as a model.
	if code, _, stderr := runCapture(t, "render", glbPath, "-size", "32x24", "-device", "cpu", "-o", filepath.Join(dir, "box.png")); code != ExitOK {
		t.Fatalf("render compacted glb: exit %d, stderr=%s", code, stderr)
	}

	// kiln mesh shrinks the textures of a model it passes through, and refuses the flags for formats that do not embed them.
	full := filepath.Join(dir, "full.glb")
	if code, _, stderr := runCapture(t, "export", scenePath, "-o", full); code != ExitOK {
		t.Fatalf("export full: exit %d, stderr=%s", code, stderr)
	}
	small := filepath.Join(dir, "small.glb")
	code, stdout, stderr = runCapture(t, "mesh", full, "-max-texture", "32", "-o", small, "-json")
	if code != ExitOK {
		t.Fatalf("mesh -max-texture: exit %d, stderr=%s", code, stderr)
	}
	var mr meshResult
	decodeOne(t, stdout, &mr)
	if mr.Textures == nil || len(mr.Textures.Changed) != 2 || mr.Textures.Changed[0].To[0] != 32 {
		t.Fatalf("mesh textures = %+v, want two images 32 wide", mr.Textures)
	}
	if got := glbImages(t, small)["baseColor"]; got.mime != "image/png" {
		t.Errorf("-texture-format keep changed the base colour to %s", got.mime)
	}
	// Without a resize, -texture-format jpeg leaves the normal map, which stays PNG, as it was.
	code, stdout, stderr = runCapture(t, "mesh", full, "-texture-format", "jpeg", "-o", filepath.Join(dir, "jpeg.glb"), "-json")
	if code != ExitOK {
		t.Fatalf("mesh -texture-format jpeg: exit %d, stderr=%s", code, stderr)
	}
	mr = meshResult{}
	decodeOne(t, stdout, &mr)
	if mr.Textures == nil || len(mr.Textures.Changed) != 1 || mr.Textures.Changed[0].Role != "baseColor" {
		t.Fatalf("mesh -texture-format jpeg textures = %+v, want only the base colour rewritten", mr.Textures)
	}
	// The text output of a LOD chain says what happened to the textures.
	code, stdout, stderr = runCapture(t, "mesh", full, "-lods", "1,0.5", "-max-texture", "32", "-o", filepath.Join(dir, "lods", "box.glb"))
	if code != ExitOK {
		t.Fatalf("mesh -lods -max-texture: exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "textures: 2 rewritten") {
		t.Errorf("mesh -lods -max-texture output lacks the textures line:\n%s", stdout)
	}
	for _, args := range [][]string{
		{"mesh", full, "-max-texture", "16", "-o", filepath.Join(dir, "x.obj")},
		{"mesh", full, "-max-texture", "8", "-o", filepath.Join(dir, "x.glb")},
		{"mesh", full, "-texture-format", "webp", "-o", filepath.Join(dir, "x.glb")},
	} {
		if code, _, _ := runCapture(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}

func TestModelExtensionWarning(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "box.glb")
	if code, _, stderr := runCapture(t, "export", writeTexturedBoxScene(t, dir), "-o", glbPath); code != ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	addExtensions := func(name string, exts ...string) string {
		t.Helper()
		doc, bin := glbParts(t, glbPath)
		raw, _ := json.Marshal(exts)
		doc["extensionsUsed"] = raw
		jb, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, name)
		if err := os.WriteFile(out, packTestGLB(jb, bin), 0o644); err != nil {
			t.Fatal(err)
		}
		return out
	}
	warned := func(path string) []diag.Diagnostic {
		t.Helper()
		code, stdout, stderr := runCapture(t, "import", path, "-o", strings.TrimSuffix(path, ".glb")+".scene.yaml", "-json")
		if code != ExitOK {
			t.Fatalf("import %s: exit %d, stderr=%s", path, code, stderr)
		}
		var doc importResult
		decodeOne(t, stdout, &doc)
		var out []diag.Diagnostic
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeModelDroppedContent {
				out = append(out, d)
			}
		}
		return out
	}
	ds := warned(addExtensions("specular.glb", "KHR_texture_transform", "KHR_materials_specular", "VRMC_materials_mtoon"))
	if len(ds) != 1 || ds[0].Severity != diag.Warning || !strings.Contains(ds[0].Message, "KHR_materials_specular and VRMC_materials_mtoon") || strings.Contains(ds[0].Message, "KHR_texture_transform") {
		t.Errorf("diagnostics = %+v, want one warning naming the two ignored extensions only", ds)
	}
	if ds := warned(addExtensions("handled.glb", "KHR_texture_transform", "KHR_materials_emissive_strength")); len(ds) != 0 {
		t.Errorf("handled extensions warned: %+v", ds)
	}
}

func TestImportToonLookCLI(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "hero.glb")
	if code, _, stderr := runCapture(t, "export", writeTexturedBoxScene(t, dir), "-o", glbPath); code != ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	if code, _, _ := runCapture(t, "import", glbPath, "-look", "anime"); code != ExitUsage {
		t.Errorf("-look anime: exit %d, want ExitUsage", code)
	}
	scenePath := filepath.Join(dir, "hero.scene.yaml")
	code, stdout, stderr := runCapture(t, "import", glbPath, "-look", "toon", "-o", scenePath, "-preview", filepath.Join(dir, "p.png"), "-size", "48x36", "-json")
	if code != ExitOK {
		t.Fatalf("import -look toon: exit %d, stderr=%s", code, stderr)
	}
	var doc importResult
	decodeOne(t, stdout, &doc)
	if len(doc.MaterialFiles) != 2 || doc.Preview == "" {
		t.Fatalf("import result = %+v, want the floor and toon material files and a preview", doc)
	}
	sceneYAML, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatal(err)
	}
	toon, err := os.ReadFile(filepath.Join(dir, "hero.toon.material.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`material: "hero.toon.material.yaml"`, "materialOverlay: true", `material: "hero.floor.material.yaml"`, "tonemapping: none"} {
		if !strings.Contains(string(sceneYAML), want) {
			t.Errorf("scene lacks %q:\n%s", want, sceneYAML)
		}
	}
	for _, want := range []string{"shading: toon", "shadowColor:", "smoothness:", "outline:", "rim:"} {
		if !strings.Contains(string(toon), want) {
			t.Errorf("toon material lacks %q:\n%s", want, toon)
		}
	}
	if code, stdout, _ := runCapture(t, "check", scenePath, "-json"); code != ExitOK {
		t.Errorf("check of the toon scene: exit %d\n%s", code, stdout)
	}

	// The physically based look keeps the model's materials and writes only the floor's.
	pbrScene := filepath.Join(dir, "pbr.scene.yaml")
	code, stdout, stderr = runCapture(t, "import", glbPath, "-o", pbrScene, "-json")
	if code != ExitOK {
		t.Fatalf("import: exit %d, stderr=%s", code, stderr)
	}
	var pbr importResult
	decodeOne(t, stdout, &pbr)
	if len(pbr.MaterialFiles) != 1 || !strings.HasSuffix(pbr.MaterialFiles[0], "pbr.floor.material.yaml") {
		t.Errorf("pbr material files = %v", pbr.MaterialFiles)
	}
	if b, _ := os.ReadFile(pbrScene); strings.Contains(string(b), "materialOverlay") {
		t.Errorf("pbr scene overlays a material:\n%s", b)
	}
}

func TestTurntableLightsFollowCameraCLI(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "hero.glb")
	if code, _, stderr := runCapture(t, "export", writeTexturedBoxScene(t, dir), "-o", glbPath); code != ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	scenePath := filepath.Join(dir, "hero.scene.yaml")
	if code, _, stderr := runCapture(t, "import", glbPath, "-look", "toon", "-floor=false", "-o", scenePath); code != ExitOK {
		t.Fatalf("import: exit %d, stderr=%s", code, stderr)
	}
	run := func(mode string) turntableResult {
		t.Helper()
		args := []string{"turntable", scenePath, "-target", "hero", "-frames", "4", "-size", "32x32", "-device", "cpu", "-sheet=false", "-o", filepath.Join(dir, "tt-"+mode), "-json"}
		if mode != "" {
			args = append(args, "-lights", mode)
		}
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc turntableResult
		decodeOne(t, stdout, &doc)
		return doc
	}
	auto, world, camera := run(""), run("world"), run("camera")
	if auto.Lights != "camera" || world.Lights != "world" || camera.Lights != "camera" {
		t.Fatalf("lights = %q, %q, %q; want camera for a toon model by default", auto.Lights, world.Lights, camera.Lights)
	}
	fw, fc := world.Manifest.Rendered, camera.Manifest.Rendered
	if fw[0].PixelSHA256 != fc[0].PixelSHA256 {
		t.Error("the first frame, where the camera has not turned, differs between world and camera lights")
	}
	if fw[2].PixelSHA256 == fc[2].PixelSHA256 {
		t.Error("the half-turn frame is the same with world and camera lights")
	}
	if code, _, _ := runCapture(t, "turntable", scenePath, "-lights", "sun"); code != ExitUsage {
		t.Errorf("-lights sun: exit %d, want ExitUsage", code)
	}
}

func TestMeshProtectKeepsDetailCLI(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "ball.scene.yaml")
	writeFile(t, scenePath, `version: 4
name: Ball
layers:
  - name: main
    objects:
      - id: ball
        "y": 1
        mesh: sphere
`)
	// Triangles kept within 0.4 m of a point on the ball's equator, (0.5, 1, 0), away from the poles where a UV sphere crowds its triangles, after decimating to 300 triangles.
	topTris := func(args ...string) int {
		t.Helper()
		out := filepath.Join(dir, "out.glb")
		full := append([]string{"mesh", scenePath, "-subdivide", "2", "-target-tris", "300", "-o", out, "-json"}, args...)
		code, stdout, stderr := runCapture(t, full...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d, stdout=%s stderr=%s", full, code, stdout, stderr)
		}
		sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("w", "w", "out.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load output: %v %v", err, ds)
		}
		n := 0
		top := math3d.Vec3{X: 0.5, Y: 1}
		for _, d := range sc.Built.Drawables {
			wm := d.Node.WorldMatrix()
			for _, p := range d.Parts {
				for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
					var c math3d.Vec3
					for k := range 3 {
						c = c.Add(wm.TransformPoint(p.Mesh.Positions[p.Mesh.Indices[i+k]]))
					}
					if c.Scale(1.0/3).Sub(top).Len() < 0.4 {
						n++
					}
				}
			}
		}
		return n
	}
	plain := topTris()
	protected := topTris("-protect", "0.5,1,0,0.3:6")
	if protected < plain*2 {
		t.Errorf("-protect kept %d triangles near the point, want at least twice the %d without it", protected, plain)
	}
	if code, _, _ := runCapture(t, "mesh", scenePath, "-protect", "head", "-o", filepath.Join(dir, "x.glb")); code != ExitUsage {
		t.Errorf("-protect without decimation: exit %d, want ExitUsage", code)
	}
	if code, _, _ := runCapture(t, "mesh", scenePath, "-target-tris", "100", "-protect", "0,1,0", "-o", filepath.Join(dir, "x.glb")); code != ExitUsage {
		t.Errorf("-protect with three numbers: exit %d, want ExitUsage", code)
	}
}

// trisNear counts the triangles of b whose world centroid lies within r of p.
func trisNear(b *scenemodel.Built, p math3d.Vec3, r float32) int {
	n := 0
	for _, d := range b.Drawables {
		wm := d.Node.WorldMatrix()
		for _, part := range d.Parts {
			for i := 0; i+2 < len(part.Mesh.Indices); i += 3 {
				var c math3d.Vec3
				for k := range 3 {
					c = c.Add(wm.TransformPoint(part.Mesh.Positions[part.Mesh.Indices[i+k]]))
				}
				if c.Scale(1.0/3).Sub(p).Len() < r {
					n++
				}
			}
		}
	}
	return n
}

// uprightFigure is a scene of one 4 m tall ellipsoid standing on the ground, a single part whose top reads as the head of an upright figure.
const uprightFigure = `version: 4
name: Figure
layers:
  - name: main
    objects:
      - id: figure
        "y": 2
        scaleY: 4
        mesh: sphere
`

func TestMeshProtectHeadCLI(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "figure.scene.yaml")
	writeFile(t, scenePath, uprightFigure)
	// headProtectRegion centres the sphere on the top seventh of the 4 m figure, near y = 3.7, with a radius of 4/9 m.
	head := math3d.Vec3{Y: 3.7}
	headTris := func(args ...string) int {
		t.Helper()
		out := filepath.Join(dir, "out.glb")
		full := append([]string{"mesh", scenePath, "-subdivide", "2", "-target-tris", "300", "-o", out, "-json"}, args...)
		code, stdout, stderr := runCapture(t, full...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d, stdout=%s stderr=%s", full, code, stdout, stderr)
		}
		sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("w", "w", "out.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load output: %v %v", err, ds)
		}
		return trisNear(sc.Built, head, 0.4)
	}
	plain := headTris()
	protected := headTris("-protect", "head:6")
	t.Logf("triangles around the top: %d without -protect, %d with -protect head:6", plain, protected)
	if protected < plain*3/2 {
		t.Errorf("-protect head kept %d triangles around the top, want at least 1.5 times the %d without it", protected, plain)
	}
}

// TestDecimateLODLevelsProtect holds the LOD chain of kiln mesh -lods to the regions -protect names: level 0, which b holds afterwards, keeps more triangles inside the region with it than without.
func TestDecimateLODLevelsProtect(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "figure.scene.yaml")
	writeFile(t, scenePath, uprightFigure)
	head := math3d.Vec3{Y: 3.7}
	level0 := func(protect []scenemesh.ProtectRegion) int {
		t.Helper()
		sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load: %v %v", err, ds)
		}
		if _, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{SubdivideLevels: 2}); err != nil {
			t.Fatal(err)
		}
		tris, verts := 0, 0
		for _, d := range sc.Built.Drawables {
			for _, p := range d.Parts {
				tris += len(p.Mesh.Indices) / 3
				verts += len(p.Mesh.Positions)
			}
		}
		_, stats, restore, err := decimateLODLevels(sc.Built, []float64{0.1, 0.05}, 0, 0, false, false, protect, false, tris, verts, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer restore()
		if stats[0].Triangles >= tris {
			t.Fatalf("level 0 kept %d of %d triangles", stats[0].Triangles, tris)
		}
		return trisNear(sc.Built, head, 0.4)
	}
	plain := level0(nil)
	protected := level0([]scenemesh.ProtectRegion{{Preset: scenemesh.ProtectHead, Weight: 6}})
	t.Logf("level-0 triangles around the top: %d without protection, %d with the head protected", plain, protected)
	if protected < plain*3/2 {
		t.Errorf("-lods with -protect head kept %d triangles around the top at level 0, want at least 1.5 times the %d without it", protected, plain)
	}
}
