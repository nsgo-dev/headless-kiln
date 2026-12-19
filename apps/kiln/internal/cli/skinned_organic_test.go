package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetopology"
)

func TestSkinnedAndPBRGLBExportCLI(t *testing.T) {
	dir := t.TempDir()
	scenePath := writeSkinnedPBRScene(t, dir)

	idleAnim := filepath.Join(dir, "idle.animation.yaml")
	waveAnim := filepath.Join(dir, "wave.animation.yaml")
	if err := os.WriteFile(idleAnim, []byte("type: animation\nversion: 1\nlength: 0.5\ntracks:\n  - property: rotZ\n    keys: [{time: 0, value: 0}, {time: 0.25, value: 0.15}, {time: 0.5, value: 0}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(waveAnim, []byte("type: animation\nversion: 1\nlength: 0.5\ntracks:\n  - property: rotZ\n    keys: [{time: 0, value: 0}, {time: 0.25, value: 0.6}, {time: 0.5, value: 0}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idleCut := filepath.Join(dir, "idle.cutscene.yaml")
	waveCut := filepath.Join(dir, "wave.cutscene.yaml")
	// The idle clip also moves the cutscene camera, which must reach the GLB as a cutscene_camera node with its channels.
	if err := os.WriteFile(idleCut, []byte("version: 2\nkind: timeline\nscene: skinned.scene.yaml\nlength: 500ms\ntracks:\n  - id: sway\n    kind: animation\n    target: j_mid\n    clips:\n      - start: 0s\n        duration: 500ms\n        animation: idle.animation.yaml\n  - id: pan\n    kind: camera\n    clips:\n      - start: 0s\n        duration: 500ms\n        action: move\n        fov: 50\n        fromPos: [-1, 1, 4]\n        toPos: [1, 1, 4]\n        fromLookAt: [0, 0.6, 0]\n        toLookAt: [0, 0.6, 0]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(waveCut, []byte("version: 2\nkind: timeline\nscene: skinned.scene.yaml\nlength: 500ms\ntracks:\n  - id: bend\n    kind: animation\n    target: j_mid\n    clips:\n      - start: 0s\n        duration: 500ms\n        animation: wave.animation.yaml\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	glbPath := filepath.Join(dir, "skinned.glb")
	code, stExp, stderr := runCapture(t, "export", scenePath,
		"-anim", "idle="+idleCut,
		"-anim", "wave="+waveCut,
		"-fps", "20", "-o", glbPath, "-json")
	if code != ExitOK {
		t.Fatalf("skinned export: exit %d, stdout=%s stderr=%s", code, stExp, stderr)
	}
	var er exportResult
	decodeOne(t, stExp, &er)
	if er.Animations != 2 {
		t.Fatalf("expected 2 animations, got %+v", er)
	}

	gdoc, err := gltf.LoadFS(os.DirFS(dir), "skinned.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS(skinned.glb): %v", err)
	}
	if err := gdoc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	nodeByName := assertUniqueNodeNames(t, gdoc)

	// Hierarchy: one copy of every node; the layer's node has the identity transform and draws nothing, so scenemodel.ExportGLB leaves it out and its objects are roots, beside the world-space envelope-skinned body and the cutscene camera.
	if len(gdoc.Scenes) != 1 {
		t.Fatalf("scenes = %d, want 1", len(gdoc.Scenes))
	}
	var rootNames []string
	for _, r := range gdoc.Scenes[0].Roots {
		rootNames = append(rootNames, gdoc.Nodes[r].Name)
	}
	if !slices.Equal(rootNames, []string{"cam", "j_root", "body", "cutscene_camera"}) {
		t.Errorf("scene roots = %v, want [cam j_root body cutscene_camera]", rootNames)
	}
	if len(gdoc.Skins) != 1 {
		t.Fatalf("expected 1 glTF skin, got %d", len(gdoc.Skins))
	}
	sk := gdoc.Skins[0]
	if len(sk.Joints) != 3 || len(sk.InverseBindMatrices) != 3 {
		t.Fatalf("skin joints/IBMs wrong: joints=%d ibms=%d", len(sk.Joints), len(sk.InverseBindMatrices))
	}
	for i, want := range []string{"j_root", "j_mid", "j_tip"} {
		if got := gdoc.Nodes[sk.Joints[i]].Name; got != want {
			t.Errorf("skin joint %d = %q, want %q", i, got, want)
		}
		// The inverse bind matrix undoes the joint's rest world matrix.
		id := sk.InverseBindMatrices[i].Mul(gdoc.Nodes[sk.Joints[i]].WorldMatrix)
		for k := range 16 {
			want := float32(0)
			if k%5 == 0 {
				want = 1
			}
			if math.Abs(float64(id[k]-want)) > 1e-4 {
				t.Errorf("joint %s: IBM x world [%d] = %v, want %v", gdoc.Nodes[sk.Joints[i]].Name, k, id[k], want)
				break
			}
		}
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) == 0 {
		t.Fatalf("exported GLB meshes = %d, want exactly the skinned body", len(gdoc.Meshes))
	}
	for i, n := range gdoc.Nodes {
		if n.Mesh >= 0 && (n.Name != "body" || n.Skin != 0) {
			t.Errorf("node %d %q carries mesh %d with skin %d; only body with skin 0 may carry a mesh", i, n.Name, n.Mesh, n.Skin)
		}
	}
	if nodeByName["body"] < 0 {
		t.Fatalf("no body node")
	}
	prim := gdoc.Meshes[0].Primitives[0]
	if len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
		t.Fatalf("skinned primitive JOINTS_0/WEIGHTS_0 = %d/%d for %d vertices", len(prim.Joints0), len(prim.Weights0), len(prim.Positions))
	}
	for v := range prim.Positions {
		for _, j := range prim.Joints0[v] {
			if int(j) >= len(sk.Joints) {
				t.Fatalf("vertex %d joint index %d out of range (%d joints)", v, j, len(sk.Joints))
			}
		}
		w := prim.Weights0[v]
		if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-3 {
			t.Fatalf("vertex %d weights sum %v, want 1", v, s)
		}
	}

	// Cameras: the scene camera on its node and the cutscene camera root.
	if len(gdoc.Cameras) != 2 {
		t.Fatalf("cameras = %d, want scene camera and cutscene camera", len(gdoc.Cameras))
	}
	if ci := gdoc.Nodes[nodeByName["cam"]].Camera; ci < 0 || gdoc.Cameras[ci].Type != gltf.CameraPerspective || math.Abs(float64(gdoc.Cameras[ci].YFOV)-40*math.Pi/180) > 1e-4 {
		t.Errorf("scene camera node cam: camera %d, cameras %+v", ci, gdoc.Cameras)
	}
	camNode := nodeByName["cutscene_camera"]
	if gdoc.Nodes[camNode].Camera < 0 {
		t.Errorf("cutscene_camera node has no camera")
	}

	// Animations: joint channels target skin joints, and the idle clip also moves the cutscene camera.
	if len(gdoc.Animations) != 2 || gdoc.Animations[0].Name != "idle" || gdoc.Animations[1].Name != "wave" {
		t.Fatalf("exported GLB animations mismatch: %+v", gdoc.Animations)
	}
	camChannels := 0
	for _, an := range gdoc.Animations {
		for _, ch := range an.Channels {
			switch {
			case ch.TargetNode == camNode:
				camChannels++
			case !slices.Contains(sk.Joints, ch.TargetNode):
				t.Errorf("animation %s channel targets node %d %q, which is not a skin joint", an.Name, ch.TargetNode, gdoc.Nodes[ch.TargetNode].Name)
			}
		}
	}
	if camChannels == 0 {
		t.Errorf("no animation channel targets the cutscene_camera node")
	}

	// PBR maps: each image arrives unchanged, occlusion and metallicRoughness share the ORM texture, and every map carries the UV transform and the nearest/clamp sampler.
	if len(gdoc.Materials) != 1 {
		t.Fatalf("materials = %d, want 1", len(gdoc.Materials))
	}
	mat := gdoc.Materials[0]
	if mat.BaseColorTexture == nil || mat.NormalTexture == nil || mat.MetallicRoughnessTexture == nil || mat.OcclusionTexture == nil || mat.EmissiveTexture == nil {
		t.Fatalf("missing PBR textures on exported material: base=%v norm=%v mr=%v occ=%v em=%v",
			mat.BaseColorTexture != nil, mat.NormalTexture != nil, mat.MetallicRoughnessTexture != nil, mat.OcclusionTexture != nil, mat.EmissiveTexture != nil)
	}
	if mat.OcclusionTexture.TextureIndex != mat.MetallicRoughnessTexture.TextureIndex {
		t.Errorf("occlusion texture %d and metallicRoughness texture %d should share the ORM image", mat.OcclusionTexture.TextureIndex, mat.MetallicRoughnessTexture.TextureIndex)
	}
	for _, c := range []struct {
		slot string
		ref  *gltf.TextureRef
		want color.RGBA
	}{
		{"baseColor", mat.BaseColorTexture, color.RGBA{R: 180, G: 110, B: 85, A: 255}},
		{"normal", mat.NormalTexture, color.RGBA{R: 128, G: 128, B: 255, A: 255}},
		{"metallicRoughness", mat.MetallicRoughnessTexture, color.RGBA{R: 220, G: 140, B: 60, A: 255}},
		{"emissive", mat.EmissiveTexture, color.RGBA{R: 40, G: 90, B: 180, A: 255}},
	} {
		assertGLBTextureColor(t, gdoc, c.slot, c.ref, c.want)
		if c.ref.Transform == nil || c.ref.Transform.Scale != [2]float32{4, 4} {
			t.Errorf("%s texture transform = %+v, want scale [4 4]", c.slot, c.ref.Transform)
		}
		s := gdoc.Samplers[gdoc.Textures[c.ref.TextureIndex].Sampler]
		if s.MagFilter != gltf.FilterNearest || s.WrapS != gltf.WrapClampToEdge || s.WrapT != gltf.WrapClampToEdge {
			t.Errorf("%s sampler = %+v, want nearest magFilter and clamp-to-edge wrap", c.slot, s)
		}
	}
	if mat.NormalTexture.Scale != 0 {
		t.Errorf("normalTexture.scale = %v, want 0", mat.NormalTexture.Scale)
	}
	// Emissive 3 (map strength 3) exports as factor [1 1 1] with KHR_materials_emissive_strength 3.
	if mat.EmissiveFactor != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
		t.Errorf("emissiveFactor = %v, want [1 1 1]", mat.EmissiveFactor)
	}
	if es, err := mat.EmissiveStrength(); err != nil || es != 3 {
		t.Errorf("emissiveStrength = %v (%v), want 3", es, err)
	}
	if !slices.Contains(gdoc.ExtensionsUsed, "KHR_texture_transform") {
		t.Errorf("extensionsUsed = %v, want KHR_texture_transform", gdoc.ExtensionsUsed)
	}

	// Round trip through kiln import: the reimported model keeps its one skinned body and its size.
	reimpScene := filepath.Join(dir, "reimported.scene.yaml")
	reimpPrev := filepath.Join(dir, "reimported.png")
	if code, _, stderr := runCapture(t, "import", glbPath, "-floor=false", "-o", reimpScene, "-preview", reimpPrev, "-size", "32x32"); code != ExitOK {
		t.Fatalf("re-import skinned.glb failed: exit %d, stderr=%s", code, stderr)
	}
	if img := decodePNGFile(t, reimpPrev); img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
		t.Errorf("re-imported preview size = %v, want 32x32", img.Bounds())
	}
	var orig, reimp struct {
		Scene struct {
			Counts scenescatter.Counts `json:"counts"`
		} `json:"scene"`
	}
	for _, c := range []struct {
		path string
		dst  any
	}{{scenePath, &orig}, {reimpScene, &reimp}} {
		code, out, stderr := runCapture(t, "inspect", c.path, "-json")
		if code != ExitOK {
			t.Fatalf("inspect %s: exit %d, stderr=%s", c.path, code, stderr)
		}
		decodeOne(t, out, c.dst)
	}
	if reimp.Scene.Counts.SkinnedObjects != 1 {
		t.Errorf("reimported skinnedObjects = %d, want 1 (counts %+v)", reimp.Scene.Counts.SkinnedObjects, reimp.Scene.Counts)
	}
	if reimp.Scene.Counts.Triangles != orig.Scene.Counts.Triangles {
		t.Errorf("reimported triangles = %d, want %d as exported", reimp.Scene.Counts.Triangles, orig.Scene.Counts.Triangles)
	}
}

// writeSkinnedPBRScene writes into dir a scene whose capsule body is envelope-skinned to a three-joint chain and wears a material with base colour, normal, ORM and emissive maps, and returns the scene path.
func writeSkinnedPBRScene(t *testing.T, dir string) string {
	t.Helper()
	texDir := filepath.Join(dir, "textures")
	matDir := filepath.Join(dir, "materials")
	if err := os.MkdirAll(texDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(matDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeSolidPNG(t, filepath.Join(texDir, "albedo.png"), color.RGBA{R: 180, G: 110, B: 85, A: 255})
	writeSolidPNG(t, filepath.Join(texDir, "normal.png"), color.RGBA{R: 128, G: 128, B: 255, A: 255})
	writeSolidPNG(t, filepath.Join(texDir, "orm.png"), color.RGBA{R: 220, G: 140, B: 60, A: 255})
	writeSolidPNG(t, filepath.Join(texDir, "emissive.png"), color.RGBA{R: 40, G: 90, B: 180, A: 255})

	// The normal map's scale 0 must survive export (glTF's default is 1), and the UV tiling, nearest filter and clamp wrap must reach every map.
	matYAML := `type: material
version: 1
name: SkinnedPBR
texture: textures/albedo.png
normalMap:
  texture: textures/normal.png
  scale: 0
ormMap: textures/orm.png
emissiveMap:
  texture: textures/emissive.png
  strength: 3
roughness: 0.7
metallic: 0.3
uv:
  scale: [4, 4]
filter: nearest
repeat: false
`
	if err := os.WriteFile(filepath.Join(matDir, "skinned.material.yaml"), []byte(matYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	scenePath := filepath.Join(dir, "skinned.scene.yaml")
	sceneYAML := `version: 4
name: SkinnedChar
environment:
  ambientIntensity: 0.4
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.0
        posZ: 3.5
        rotX: -0.1
        camera:
          fov: 40
          current: true
      - id: sun
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: j_root
        "y": 0.1
        children:
          - id: j_mid
            "y": 0.5
            children:
              - id: j_tip
                "y": 0.5
      - id: body
        "y": 0.6
        mesh: capsule
        material: materials/skinned.material.yaml
        skin:
          joints: [j_root, j_mid, j_tip]
`
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return scenePath
}

// TestRigidPBRGLBExportCLI exports a scene without skins whose maps force the full exporter, and checks that every object is emitted once and each material branch reaches glTF.
func TestRigidPBRGLBExportCLI(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"textures", "materials"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeSolidPNG(t, filepath.Join(dir, "textures", "normal.png"), color.RGBA{R: 128, G: 128, B: 255, A: 255})
	writeSolidPNG(t, filepath.Join(dir, "textures", "rough.png"), color.RGBA{R: 90, G: 90, B: 90, A: 255})
	writeSolidPNG(t, filepath.Join(dir, "textures", "glow.png"), color.RGBA{R: 250, G: 200, B: 10, A: 255})
	mats := map[string]string{
		"normal.material.yaml": "type: material\nversion: 1\nname: Normal\nnormalMap:\n  texture: textures/normal.png\n",
		"rough.material.yaml":  "type: material\nversion: 1\nname: Rough\nroughnessMap: textures/rough.png\n",
		// An emission map without an emissive color or strength renders no glow, because the map is multiplied by Emissive (zero).
		"dark.material.yaml":  "type: material\nversion: 1\nname: Dark\nemissiveMap:\n  texture: textures/glow.png\n",
		"ghost.material.yaml": "type: material\nversion: 1\nname: Ghost\nunlit: true\nopacity: 0.5\nalpha:\n  mode: blend\n",
	}
	for name, body := range mats {
		if err := os.WriteFile(filepath.Join(dir, "materials", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scenePath := filepath.Join(dir, "rigid.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(`version: 4
name: Rigid
layers:
  - name: main
    objects:
      - id: box
        mesh: box
        material: materials/normal.material.yaml
      - id: flat
        x: 4
        scaleX: 0
        scaleY: 0
        scaleZ: 0
        mesh: box
        material: materials/normal.material.yaml
  - name: second
    objects:
      - id: box2
        x: 2
        mesh: box
        material: materials/rough.material.yaml
      - id: box3
        x: -2
        mesh: box
        material: materials/dark.material.yaml
      - id: box4
        z: 2
        mesh: box
        material: materials/ghost.material.yaml
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, stderr := runCapture(t, "export", scenePath, "-o", filepath.Join(dir, "rigid.glb"), "-json"); code != ExitOK {
		t.Fatalf("export: exit %d, stdout=%s stderr=%s", code, out, stderr)
	}
	gdoc, err := gltf.LoadFS(os.DirFS(dir), "rigid.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS(rigid.glb): %v", err)
	}
	byName := assertUniqueNodeNames(t, gdoc)
	var rootNames []string
	for _, r := range gdoc.Scenes[0].Roots {
		rootNames = append(rootNames, gdoc.Nodes[r].Name)
	}
	// Identity layer nodes are left out, so the objects are the roots, in document order.
	if !slices.Equal(rootNames, []string{"box", "flat", "box2", "box3", "box4"}) {
		t.Errorf("scene roots = %v, want the objects [box flat box2 box3 box4] in document order", rootNames)
	}
	// box and flat share their parts and material, so they share one glTF mesh.
	if len(gdoc.Meshes) != 4 || gdoc.Nodes[byName["box"]].Mesh != gdoc.Nodes[byName["flat"]].Mesh {
		t.Errorf("meshes = %d, box mesh %d, flat mesh %d; want 4 with box and flat sharing one", len(gdoc.Meshes), gdoc.Nodes[byName["box"]].Mesh, gdoc.Nodes[byName["flat"]].Mesh)
	}
	// A zero scale collapses the object in kiln's render, so it must not export as unit scale.
	if s := gdoc.Nodes[byName["flat"]].Scale; s != (math3d.Vec3{}) {
		t.Errorf("flat node scale = %v, want 0", s)
	}
	matOf := func(id string) gltf.Material {
		t.Helper()
		n := gdoc.Nodes[byName[id]]
		if n.Mesh < 0 {
			t.Fatalf("node %s has no mesh", id)
		}
		return gdoc.Materials[gdoc.Meshes[n.Mesh].Primitives[0].Material]
	}
	// A standalone roughness map is packed into metallicRoughness green with blue 255.
	if m := matOf("box2"); m.MetallicRoughnessTexture == nil {
		t.Errorf("box2 has no metallicRoughnessTexture")
	} else {
		assertGLBTextureColor(t, gdoc, "packed roughness", m.MetallicRoughnessTexture, color.RGBA{R: 255, G: 90, B: 255, A: 255})
	}
	if m := matOf("box3"); m.EmissiveTexture == nil || m.EmissiveFactor != (math3d.Vec3{}) {
		t.Errorf("box3 emissive texture %v factor %v, want the texture with factor [0 0 0]", m.EmissiveTexture != nil, m.EmissiveFactor)
	}
	if m := matOf("box4"); !m.Unlit || m.AlphaMode != gltf.AlphaBlend {
		t.Errorf("box4 unlit=%v alphaMode=%q, want unlit BLEND", m.Unlit, m.AlphaMode)
	}
	if !slices.Contains(gdoc.ExtensionsUsed, "KHR_materials_unlit") {
		t.Errorf("extensionsUsed = %v, want KHR_materials_unlit", gdoc.ExtensionsUsed)
	}
}

// assertUniqueNodeNames fails when two glTF nodes share a name, which is how a duplicated subtree shows, and returns each name's node index.
func assertUniqueNodeNames(t *testing.T, gdoc *gltf.Document) map[string]int {
	t.Helper()
	byName := make(map[string]int, len(gdoc.Nodes))
	for i, n := range gdoc.Nodes {
		if prev, dup := byName[n.Name]; dup {
			t.Errorf("node name %q appears at %d and %d", n.Name, prev, i)
		}
		byName[n.Name] = i
	}
	return byName
}

// assertGLBTextureColor decodes the image behind ref and checks that its first pixel is want.
func assertGLBTextureColor(t *testing.T, gdoc *gltf.Document, slot string, ref *gltf.TextureRef, want color.RGBA) {
	t.Helper()
	img, err := gdoc.DecodeImage(gdoc.Textures[ref.TextureIndex].ImageIndex())
	if err != nil {
		t.Fatalf("%s image: %v", slot, err)
	}
	r, g, b, a := img.At(img.Bounds().Min.X, img.Bounds().Min.Y).RGBA()
	got := color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
	if got != want {
		t.Errorf("%s image pixel = %v, want %v", slot, got, want)
	}
}

func writeSolidPNG(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			im.SetRGBA(x, y, c)
		}
	}
	if err := mediaexr.WritePNG(path, im); err != nil {
		t.Fatal(err)
	}
}

func TestOrganicMeshModifiersCLI(t *testing.T) {
	dir := t.TempDir()
	writeScene := func(name, objects string) string {
		t.Helper()
		p := filepath.Join(dir, name+".scene.yaml")
		if err := os.WriteFile(p, []byte("version: 4\nname: "+name+"\nlayers:\n  - name: main\n    objects:\n"+objects), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	runMesh := func(scenePath, out string, args ...string) meshResult {
		t.Helper()
		full := append([]string{"mesh", scenePath}, args...)
		full = append(full, "-o", filepath.Join(dir, out), "-json")
		code, st, stderr := runCapture(t, full...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", full, code, stderr)
		}
		var mr meshResult
		decodeOne(t, st, &mr)
		return mr
	}
	assertClosed := func(label string, mr meshResult, wantVolume float64) {
		t.Helper()
		tp := mr.Topology["part"]
		if !tp.Watertight || tp.NonManifoldEdges != 0 || tp.BoundaryEdges != 0 || tp.InvertedWinding {
			t.Errorf("%s topology = %+v, want a closed manifold", label, tp)
		}
		if wantVolume > 0 && math.Abs(tp.Volume-wantVolume) > 1e-3 {
			t.Errorf("%s volume = %v, want %v", label, tp.Volume, wantVolume)
		}
		if mr.Bounds == nil || math.Abs(mr.Bounds.Min[0]+mr.Bounds.Max[0]) > 1e-4 {
			t.Errorf("%s bounds = %+v, want symmetric about x = 0", label, mr.Bounds)
		}
	}

	// A part clear of the plane is duplicated: twice the triangles and symmetric X bounds [-0.8, 0.8].
	away := writeScene("away", "      - id: part\n        x: 0.6\n        \"y\": 0.5\n        csg:\n          shape: box\n          size: [0.4, 1.0, 0.4]\n")
	mrMir := runMesh(away, "mirrored.glb", "-mirror", "x")
	if mrMir.AfterTriangles != mrMir.BeforeTriangles*2 {
		t.Errorf("mirror tris: before=%d after=%d, want 2x", mrMir.BeforeTriangles, mrMir.AfterTriangles)
	}
	if mrMir.Bounds == nil || math.Abs(float64(mrMir.Bounds.Max[0])-0.8) > 1e-4 {
		t.Errorf("mirrored bounds = %+v, want x up to 0.8", mrMir.Bounds)
	}
	if tp := mrMir.Topology["part"]; !tp.Watertight || tp.InvertedWinding {
		t.Errorf("mirrored mesh topology wrong: %+v", tp)
	}

	// A half model whose seam face lies on the plane drops that face and welds into one closed box.
	half := writeScene("half", "      - id: part\n        x: 0.2\n        csg:\n          shape: box\n          size: [0.4, 1.0, 0.4]\n")
	assertClosed("seam on plane", runMesh(half, "half.glb", "-mirror", "x"), 0.32)
	// A unit box straddling the plane (x from -0.4 to 0.6) keeps its larger +X side, cut at the plane and mirrored to x from -0.6 to 0.6, rather than a doubled, self-intersecting copy.
	straddle := writeScene("straddle", "      - id: part\n        x: 0.1\n        mesh: box\n")
	assertClosed("straddling", runMesh(straddle, "straddle.glb", "-mirror", "x"), 1.2)

	// Decimation runs after mirroring, so -target-tris still bounds the result, and -lods decimates the mirrored base.
	sphere := writeScene("sphere", "      - id: part\n        x: 0.3\n        mesh: sphere\n")
	if mr := runMesh(sphere, "budget.glb", "-target-tris", "300", "-mirror", "x"); mr.AfterTriangles > 300 {
		t.Errorf("-target-tris 300 -mirror x gave %d triangles", mr.AfterTriangles)
	}
	lodRes := runMesh(sphere, "lods", "-mirror", "x", "-lods", "1,0.5")
	if len(lodRes.LODs) != 2 || lodRes.LODs[1].Triangles >= lodRes.LODs[0].Triangles {
		t.Errorf("mirror + lods = %+v, want lod1 coarser than lod0", lodRes.LODs)
	}
	assertClosed("mirrored lod base", lodRes, 0)

	// Taubin smoothing is deterministic: two runs write the same bytes.
	runMesh(sphere, filepath.Join("run1", "smooth.obj"), "-subdivide", "1", "-smooth", "10")
	runMesh(sphere, filepath.Join("run2", "smooth.obj"), "-subdivide", "1", "-smooth", "10")
	s1, err1 := os.ReadFile(filepath.Join(dir, "run1", "smooth.obj"))
	s2, err2 := os.ReadFile(filepath.Join(dir, "run2", "smooth.obj"))
	if err1 != nil || err2 != nil || !bytes.Equal(s1, s2) {
		t.Errorf("-smooth output differs between runs (errors %v, %v)", err1, err2)
	}

	// Each deformer alone on the 0.4 x 1 x 0.4 box centred at (0.6, 0.5, 0), measured on the vertices of its top face (y = 1 before deforming; the deformers keep vertex order).
	runMesh(away, "base.obj")
	basePos, _ := readOBJ(t, filepath.Join(dir, "base.obj"))
	topFace := func(out string) (xs, zs []float64, normals map[[3]float64]bool) {
		t.Helper()
		pos, nrm := readOBJ(t, filepath.Join(dir, out))
		if len(pos) != len(basePos) {
			t.Fatalf("%s has %d vertices, want %d", out, len(pos), len(basePos))
		}
		normals = make(map[[3]float64]bool)
		for _, n := range nrm {
			normals[[3]float64{math.Round(n[0]*1e4) / 1e4, math.Round(n[1]*1e4) / 1e4, math.Round(n[2]*1e4) / 1e4}] = true
		}
		for i, p := range pos {
			if basePos[i][1] > 1-1e-4 {
				xs = append(xs, p[0])
				zs = append(zs, p[2])
			}
		}
		return xs, zs, normals
	}
	extent := func(vs []float64) float64 { return slices.Max(vs) - slices.Min(vs) }
	mean := func(vs []float64) float64 {
		var s float64
		for _, v := range vs {
			s += v
		}
		return s / float64(len(vs))
	}
	// Taper y:-0.4 scales the top cross-section to 60%, and the faces keep their hard edges: a box still has 6 face normals.
	runMesh(away, "taper.obj", "-taper", "y:-0.4")
	xs, zs, normals := topFace("taper.obj")
	if math.Abs(extent(xs)-0.24) > 1e-3 || math.Abs(extent(zs)-0.24) > 1e-3 {
		t.Errorf("taper top extent = %v x %v, want 0.24 x 0.24", extent(xs), extent(zs))
	}
	if len(normals) != 6 {
		t.Errorf("tapered box has %d distinct normals, want 6 flat faces", len(normals))
	}
	// Twist y:90 turns the top face +45 degrees, so its corners reach 0.2*sqrt(2) along X.
	runMesh(away, "twist.obj", "-twist", "y:90")
	xs, _, _ = topFace("twist.obj")
	if want := 0.4 * math.Sqrt2; math.Abs(extent(xs)-want) > 1e-3 {
		t.Errorf("twist top X extent = %v, want %v", extent(xs), want)
	}
	// Bend y:30 bends the 1 m column into a 30 degree arc of radius 1/(pi/6), moving the top centre by R(1 - cos 15deg) along X.
	runMesh(away, "bend.obj", "-bend", "y:30")
	xs, _, _ = topFace("bend.obj")
	r := 1 / (math.Pi / 6)
	if want := 0.6 + r*(1-math.Cos(math.Pi/12)); math.Abs(mean(xs)-want) > 1e-3 {
		t.Errorf("bend top centre X = %v, want %v", mean(xs), want)
	}

	// Everything together still subdivides 4x, grounds and stays closed.
	mrOrg := runMesh(away, "organic.obj", "-subdivide", "1", "-smooth", "4", "-taper", "y:-0.4", "-twist", "y:60", "-bend", "y:30", "-ground")
	if mrOrg.AfterTriangles != mrOrg.BeforeTriangles*4 || mrOrg.Bounds == nil || math.Abs(mrOrg.Bounds.Min[1]) > 1e-2 {
		t.Errorf("organic deform result unexpected: %+v", mrOrg)
	}
	if tp := mrOrg.Topology["part"]; !tp.Watertight || tp.InvertedWinding {
		t.Errorf("organic deformed mesh topology wrong: %+v", tp)
	}
}

// readOBJ returns the vertex positions and normals of an OBJ file.
func readOBJ(t *testing.T, path string) (pos, nrm [][3]float64) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 4 || (f[0] != "v" && f[0] != "vn") {
			continue
		}
		var v [3]float64
		for i := range 3 {
			if v[i], err = strconv.ParseFloat(f[i+1], 64); err != nil {
				t.Fatalf("%s: %q: %v", path, line, err)
			}
		}
		if f[0] == "v" {
			pos = append(pos, v)
		} else {
			nrm = append(nrm, v)
		}
	}
	return pos, nrm
}

// writeColoredSphereGLB writes a GLB holding one indexed UV sphere of radius 0.5 whose COLOR_0 is derived from the unit normal, so every channel lies in [0, 1] and alpha is 1.
func writeColoredSphereGLB(t *testing.T, path string) {
	t.Helper()
	const seg, rings = 16, 10
	var m render3d.Mesh
	var vc []math3d.Vec4
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / rings
		for j := 0; j <= seg; j++ {
			ph := 2 * math.Pi * float64(j) / seg
			n := math3d.Vec3{X: float32(math.Sin(th) * math.Cos(ph)), Y: float32(math.Cos(th)), Z: float32(math.Sin(th) * math.Sin(ph))}
			m.Positions = append(m.Positions, n.Scale(0.5))
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / seg, Y: float32(i) / rings})
			vc = append(vc, math3d.Vec4{X: (n.X + 1) / 2, Y: (n.Y + 1) / 2, Z: (n.Z + 1) / 2, W: 1})
		}
	}
	for i := range uint32(rings) {
		for j := range uint32(seg) {
			a, b := i*(seg+1)+j, i*(seg+1)+j+1
			m.Indices = append(m.Indices, a, b, a+seg+1, b, b+seg+1, a+seg+1)
		}
	}
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	node := scene3d.NewNode("ball")
	_ = layer.AddChild(node)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "ball", Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, Material: mat, MaterialID: 1, VertexColors: vc}}}},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"ball": node},
	}
	data, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMeshModifiersKeepGLBVertexColorsCLI(t *testing.T) {
	dir := t.TempDir()
	writeColoredSphereGLB(t, filepath.Join(dir, "ball.glb"))
	// The ball straddles x = 0, so -mirror cuts it.
	scenePath := filepath.Join(dir, "ball.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: ball\nlayers:\n  - name: main\n    objects:\n      - id: ball\n        x: 0.2\n        model: ball.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(out string, args ...string) []byte {
		t.Helper()
		full := append([]string{"mesh", scenePath}, args...)
		full = append(full, "-o", filepath.Join(dir, out), "-json")
		if code, _, stderr := runCapture(t, full...); code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", full, code, stderr)
		}
		data, err := os.ReadFile(filepath.Join(dir, out))
		if err != nil {
			t.Fatal(err)
		}
		gdoc, err := gltf.LoadFS(os.DirFS(dir), out)
		if err != nil {
			t.Fatalf("%v: gltf.LoadFS: %v", args, err)
		}
		prims := 0
		for _, gm := range gdoc.Meshes {
			for _, prim := range gm.Primitives {
				prims++
				if len(prim.Colors0) == 0 || len(prim.Colors0) != len(prim.Positions) {
					t.Fatalf("%v: COLOR_0 has %d entries for %d positions", args, len(prim.Colors0), len(prim.Positions))
				}
				for i, c := range prim.Colors0 {
					for _, v := range [4]float32{c.X, c.Y, c.Z, c.W} {
						if v < -1e-5 || v > 1+1e-5 {
							t.Fatalf("%v: COLOR_0[%d] = %v, outside the input range [0, 1]", args, i, c)
						}
					}
				}
			}
		}
		if prims == 0 {
			t.Fatalf("%v: no primitives in the output", args)
		}
		return data
	}
	for i, args := range [][]string{
		{"-mirror", "x"},
		{"-subdivide", "1"},
		{"-decimate", "0.5"},
		{"-unwrap-uv"},
		{"-smooth", "3"},
		{"-taper", "y:-0.4", "-twist", "y:60", "-bend", "y:30", "-ground"},
	} {
		// Named by index: joined flags contain ':', which Windows forbids in file names.
		run("case"+strconv.Itoa(i)+".glb", args...)
	}
	all := []string{"-mirror", "x", "-subdivide", "1", "-decimate", "0.5", "-unwrap-uv", "-smooth", "3"}
	first, second := run("all1.glb", all...), run("all2.glb", all...)
	if !bytes.Equal(first, second) {
		t.Error("the same modifiers wrote different GLB bytes on two runs")
	}
}

func TestSculptOrganicCLI(t *testing.T) {
	dir := t.TempDir()
	scDir := filepath.Join(dir, "creature-proj")
	code, stInit, stderr := runCapture(t, "init", "-template", "sculpt", scDir, "-json")
	if code != ExitOK {
		t.Fatalf("init -template sculpt: exit %d, stderr=%s", code, stderr)
	}
	sculptFile := filepath.Join(scDir, "creature.sculpt.yaml")
	// A sculpt file is not a scene, so init reports it under sculpt and leaves scene empty.
	var ir initResult
	decodeOne(t, stInit, &ir)
	if ir.Sculpt != sculptFile || ir.Scene != "" {
		t.Errorf("init -template sculpt -json: scene=%q sculpt=%q, want sculpt=%q and no scene", ir.Scene, ir.Sculpt, sculptFile)
	}
	glbOut := filepath.Join(dir, "creature.glb")
	prevOut := filepath.Join(dir, "creature.png")

	// First verify raw Surface Nets + Taubin smooth sculpt is strictly watertight and manifold.
	rawOut := filepath.Join(dir, "creature-raw.glb")
	code, stRaw, stderr := runCapture(t, "sculpt", sculptFile,
		"-resolution", "24", "-smooth", "2", "-center", "-ground",
		"-o", rawOut, "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt raw: exit %d, stderr=%s", code, stderr)
	}
	var srRaw sculptResult
	decodeOne(t, stRaw, &srRaw)
	if tp, ok := srRaw.Topology["creature"]; !ok || !tp.Watertight || tp.BoundaryEdges != 0 || tp.NonManifoldEdges != 0 || tp.InvertedWinding || tp.Volume <= 0 {
		t.Errorf("expected watertight manifold raw sculpt mesh, got %+v", srRaw.Topology)
	}

	// The template mirrors on X, so without -center the extracted mesh is already symmetric about x = 0, and the same run twice writes the same bytes.
	symOut := filepath.Join(dir, "creature-sym.glb")
	code, stSym, stderr := runCapture(t, "sculpt", sculptFile, "-resolution", "24", "-o", symOut, "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt sym: exit %d, stderr=%s", code, stderr)
	}
	var srSym sculptResult
	decodeOne(t, stSym, &srSym)
	if srSym.Bounds == nil || math.Abs(srSym.Bounds.Min[0]+srSym.Bounds.Max[0]) > 1e-4 {
		t.Errorf("mirrored sculpt bounds = %+v, want symmetric about x = 0", srSym.Bounds)
	}
	symOut2 := filepath.Join(dir, "creature-sym2.glb")
	if code, _, stderr := runCapture(t, "sculpt", sculptFile, "-resolution", "24", "-o", symOut2); code != ExitOK {
		t.Fatalf("kiln sculpt sym2: exit %d, stderr=%s", code, stderr)
	}
	b1, err1 := os.ReadFile(symOut)
	b2, err2 := os.ReadFile(symOut2)
	if err1 != nil || err2 != nil || !bytes.Equal(b1, b2) {
		t.Errorf("sculpt output differs between runs (errors %v, %v)", err1, err2)
	}

	// Next verify sculpt with QEM decimation + auto-UV unwrap + preview render.
	code, stSc, stderr := runCapture(t, "sculpt", sculptFile,
		"-resolution", "24", "-smooth", "2", "-decimate", "0.6",
		"-unwrap-uv", "-center", "-ground",
		"-o", glbOut, "-preview", prevOut, "-size", "48x48", "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stderr=%s", code, stderr)
	}
	var sr sculptResult
	decodeOne(t, stSc, &sr)
	if sr.Triangles == 0 || sr.Triangles >= srRaw.Triangles || sr.Vertices == 0 || sr.UVCharts == 0 {
		t.Fatalf("sculpt counts unexpected: dec=%+v raw=%d", sr, srRaw.Triangles)
	}
	if sr.Bounds == nil || math.Abs(sr.Bounds.Min[1]) > 1e-2 {
		t.Errorf("expected grounded sculpt bounds, got %+v", sr.Bounds)
	}
	if tp, ok := sr.Topology["creature"]; !ok || !tp.Watertight || tp.BoundaryEdges != 0 || tp.NonManifoldEdges != 0 || tp.InvertedWinding || tp.Volume <= 0 {
		t.Errorf("expected closed manifold positive-volume decimated sculpt mesh, got %+v", sr.Topology)
	}
	// Verify exported GLB is valid glTF 2.0 and preview PNG has expected dimensions.
	gdoc, err := gltf.LoadFS(os.DirFS(dir), "creature.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS(creature.glb): %v", err)
	}
	if len(gdoc.Meshes) == 0 {
		t.Errorf("creature.glb has no meshes")
	}
	prevImg := decodePNGFile(t, prevOut)
	if prevImg.Bounds().Dx() != 48 || prevImg.Bounds().Dy() != 48 {
		t.Errorf("sculpt preview dims=%v, want 48x48", prevImg.Bounds())
	}

	// The sculpted mesh is meant to be loaded by a scene file with model:, so it must pass kiln check and draw in kiln render.
	scenePath := filepath.Join(dir, "uses-sculpt.scene.yaml")
	sceneBody := "version: 4\nname: UsesSculpt\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 0.8\n        posZ: 3.5\n        camera:\n          fov: 40\n          current: true\n      - id: sun\n        \"y\": 3\n        rotX: -0.9\n        light:\n          kind: directional\n      - id: creature\n        model: creature.glb\n"
	if err := os.WriteFile(scenePath, []byte(sceneBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, st, stderr := runCapture(t, "check", scenePath); code != ExitOK {
		t.Fatalf("kiln check on a scene loading the sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	// kiln render fails with empty-render when nothing survives culling, so a successful render means the loaded sculpt was drawn.
	withOut := filepath.Join(dir, "uses-sculpt.png")
	if code, _, stderr := runCapture(t, "render", scenePath, "-size", "48x48", "-o", withOut); code != ExitOK {
		t.Fatalf("kiln render on a scene loading the sculpt: exit %d, stderr=%s", code, stderr)
	}
	if img := decodePNGFile(t, withOut); img.Bounds().Dx() != 48 {
		t.Errorf("render of the scene loading the sculpt is %v, want 48x48", img.Bounds())
	}
}

// TestSculptShapesCLI runs the shapes and ops the template does not use, through the OBJ and STL encoders and the remaining mesh flags.
func TestSculptShapesCLI(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name+".sculpt.yaml")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run := func(path string, args ...string) sculptResult {
		t.Helper()
		code, st, stderr := runCapture(t, append([]string{"sculpt", path, "-json"}, args...)...)
		if code != ExitOK {
			t.Fatalf("sculpt %s %v: exit %d, stdout=%s stderr=%s", path, args, code, st, stderr)
		}
		var sr sculptResult
		decodeOne(t, st, &sr)
		return sr
	}
	closed := func(label string, sr sculptResult) scenetopology.TopologyInfo {
		t.Helper()
		for _, tp := range sr.Topology {
			if !tp.Watertight || tp.NonManifoldEdges != 0 || tp.BoundaryEdges != 0 || tp.InvertedWinding || tp.Volume <= 0 {
				t.Errorf("%s topology = %+v, want closed and manifold", label, tp)
			}
			return tp
		}
		t.Fatalf("%s has no topology", label)
		return scenetopology.TopologyInfo{}
	}

	// A rounded box with a torus unioned on top, intersected with a big sphere that trims the box corners.
	shapes := write("shapes", `version: 1
resolution: 16
smoothness: 0.05
primitives:
  - shape: box
    size: [1, 0.5, 1]
    round: 0.05
  - shape: torus
    pos: [0, 0.3, 0]
    radius: 0.35
    tubeRadius: 0.08
  - shape: sphere
    op: intersect
    k: 0
    radius: 0.68
`)
	objRes := run(shapes, "-smooth", "0", "-o", filepath.Join(dir, "shapes.obj"))
	closed("shapes.obj", objRes)
	if b := objRes.Bounds; b == nil || b.Max[1] < 0.35 || b.Max[1] > 0.45 || b.Max[0] > 0.62 {
		t.Errorf("shapes bounds = %+v, want the torus on top (y up to ~0.38) and corners trimmed by the sphere", b)
	}
	if pos, _ := readOBJ(t, filepath.Join(dir, "shapes.obj")); len(pos) != objRes.Vertices {
		t.Errorf("shapes.obj has %d vertices, JSON reports %d", len(pos), objRes.Vertices)
	}
	stlRes := run(shapes, "-target-tris", "400", "-normalize-size", "2", "-center", "-o", filepath.Join(dir, "shapes.stl"))
	closed("shapes.stl", stlRes)
	if stlRes.Triangles > 400 {
		t.Errorf("-target-tris 400 gave %d triangles", stlRes.Triangles)
	}
	if b := stlRes.Bounds; b == nil || math.Abs(float64(max(b.Max[0]-b.Min[0], b.Max[1]-b.Min[1], b.Max[2]-b.Min[2]))-2) > 1e-3 || math.Abs(float64(b.Min[1]+b.Max[1])) > 1e-3 {
		t.Errorf("-normalize-size 2 -center bounds = %+v, want largest extent 2 centred on y = 0", b)
	}
	if fi, err := os.Stat(filepath.Join(dir, "shapes.stl")); err != nil || fi.Size() != int64(84+50*stlRes.Triangles) {
		t.Errorf("shapes.stl size = %v (%v), want a binary STL of %d triangles", fi, err, stlRes.Triangles)
	}

	// Mirroring joins a primitive and its reflection with a hard union, so a sphere on the plane keeps its radius.
	onPlane := run(write("onplane", "version: 1\nresolution: 32\nsmoothness: 0.2\nmirror: x\nprimitives:\n  - shape: sphere\n    radius: 0.5\n"), "-smooth", "0", "-o", filepath.Join(dir, "onplane.glb"))
	if b := onPlane.Bounds; b == nil || b.Max[0] > 0.505 || b.Max[1] > 0.505 {
		t.Errorf("mirrored on-plane sphere bounds = %+v, want radius 0.5", b)
	}

	// Thirty coincident smooth-unioned spheres inflate the surface by almost k; the grid must still contain it.
	stack := "version: 1\nresolution: 24\nsmoothness: 2\nprimitives:\n"
	for range 30 {
		stack += "  - shape: sphere\n    radius: 0.5\n"
	}
	closed("stacked smooth unions", run(write("stack", stack), "-smooth", "0", "-o", filepath.Join(dir, "stack.glb")))
}

// TestSculptFileErrorsCLI checks that a bad sculpt file fails with an error diagnostic on the line at fault instead of building something else.
func TestSculptFileErrorsCLI(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name, body, code, field string
		line                    int
	}{
		{"unknown key", "version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.5\n  - shape: sphere\n    radius: 0.3\n    opp: subtract\n", diag.CodeSchema, "primitives[1].opp", 7},
		{"version", "version: 7\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", diag.CodeSchema, "version", 1},
		{"missing version", "primitives:\n  - shape: sphere\n    radius: 0.5\n", diag.CodeSchema, "version", 0},
		{"leading subtract", "version: 1\nprimitives:\n  - shape: sphere\n    op: subtract\n    radius: 2\n  - shape: sphere\n    radius: 0.3\n", diag.CodeBuildFailed, "primitives[0].op", 4},
		{"nan", "version: 1\nsmoothness: .nan\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", diag.CodeBuildFailed, "smoothness", 2},
		{"inf radius", "version: 1\nprimitives:\n  - shape: sphere\n    radius: .inf\n", diag.CodeBuildFailed, "primitives[0].radius", 4},
		{"nan pos", "version: 1\nprimitives:\n  - shape: sphere\n    pos: [.nan, 0, 0]\n    radius: 0.5\n", diag.CodeBuildFailed, "primitives[0].pos", 4},
		{"bad color", "version: 1\ncolor: 'zz'\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", diag.CodeBuildFailed, "color", 2},
		{"roughness range", "version: 1\nroughness: 1.5\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", diag.CodeBuildFailed, "roughness", 2},
		{"metallic nan", "version: 1\nmetallic: .nan\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", diag.CodeBuildFailed, "metallic", 2},
		{"unknown material", "version: 1\nmaterials:\n  - name: skin\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    material: shell\n", diag.CodeBuildFailed, "primitives[0].material", 7},
		{"duplicate material", "version: 1\nmaterials:\n  - name: skin\n  - name: skin\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", diag.CodeBuildFailed, "materials[1].name", 4},
		{"bad primitive color", "version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.5\n  - shape: sphere\n    radius: 0.3\n    color: '#12g456'\n", diag.CodeBuildFailed, "primitives[1].color", 7},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "_")+".sculpt.yaml")
			if err := os.WriteFile(path, []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			code, st, _ := runCapture(t, "sculpt", path, "-o", filepath.Join(dir, "out.glb"), "-json")
			if code != ExitFailed {
				t.Fatalf("exit %d, want %d; stdout=%s", code, ExitFailed, st)
			}
			var sr sculptResult
			decodeOne(t, st, &sr)
			if sr.OK || len(sr.Diagnostics) == 0 {
				t.Fatalf("result = %+v, want a failed result with diagnostics", sr.result)
			}
			d := sr.Diagnostics[0]
			if d.Severity != diag.Error || d.Code != c.code || d.Field != c.field || (c.line > 0 && d.Line != c.line) || d.File != path {
				t.Errorf("diagnostic = %+v, want %s on field %q line %d", d, c.code, c.field, c.line)
			}
		})
	}
}

// paintedSculptYAML is a sculpt with two declared materials and three colours: a skin head, a dark metallic shell and a red leg that keeps the document's material.
const paintedSculptYAML = `version: 1
name: beetle
resolution: 28
smoothness: 0.12
mirror: x
color: '#e0b090'
roughness: 0.7
materials:
  - name: shell
    color: '#2b2b30'
    roughness: 0.25
    metallic: 0.6
  - name: skin
    roughness: 0.9
primitives:
  - shape: sphere
    pos: [0, 0.35, 0.45]
    radius: 0.3
    material: skin
  - shape: ellipsoid
    pos: [0, 0.35, -0.1]
    radii: [0.35, 0.28, 0.45]
    material: shell
  - shape: capsule
    a: [0.3, 0.25, 0]
    b: [0.6, 0, 0]
    radius: 0.07
    color: '#c03020'
`

// TestSculptMaterialsCLI checks that a painted sculpt exports one glTF primitive per material with that material's roughness and metallic, a white base colour and COLOR_0, renders when a scene loads it, writes the same bytes on every run, and warns that .obj drops its colours and materials.
func TestSculptMaterialsCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "beetle.sculpt.yaml")
	if err := os.WriteFile(in, []byte(paintedSculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, stderr := runCapture(t, "sculpt", in, "-center", "-ground", "-o", filepath.Join(dir, "beetle.glb"), "-json")
	if code != ExitOK {
		t.Fatalf("sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	var names []string
	total := 0
	for _, m := range sr.Materials {
		names = append(names, m.Name)
		total += m.Triangles
		if m.Triangles == 0 {
			t.Errorf("material %s has no triangles", m.Name)
		}
	}
	if !slices.Equal(names, []string{"default", "shell", "skin"}) || total != sr.Triangles || !sr.VertexColors {
		t.Fatalf("materials = %+v (vertexColors %v, %d triangles), want default, shell and skin covering every triangle, with vertex colours", sr.Materials, sr.VertexColors, sr.Triangles)
	}
	if tp := sr.Topology["beetle"]; tp.BoundaryEdges != 0 || tp.NonManifoldEdges != 0 {
		t.Errorf("split mesh topology = %+v, want the parts to close up together", tp)
	}

	gdoc, err := gltf.LoadFS(os.DirFS(dir), "beetle.glb")
	if err != nil {
		t.Fatal(err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 3 {
		t.Fatalf("beetle.glb meshes = %d, want one mesh with three primitives", len(gdoc.Meshes))
	}
	want := []struct {
		name            string
		rough, metallic float32
	}{{"beetle_default", 0.7, 0}, {"beetle_shell", 0.25, 0.6}, {"beetle_skin", 0.9, 0}}
	for i, pr := range gdoc.Meshes[0].Primitives {
		if pr.Material < 0 || pr.Material >= len(gdoc.Materials) {
			t.Fatalf("primitive %d material %d", i, pr.Material)
		}
		m := gdoc.Materials[pr.Material]
		if m.Name != want[i].name || math.Abs(float64(m.RoughnessFactor-want[i].rough)) > 1e-6 || math.Abs(float64(m.MetallicFactor-want[i].metallic)) > 1e-6 {
			t.Errorf("primitive %d material = %s roughness %v metallic %v, want %+v", i, m.Name, m.RoughnessFactor, m.MetallicFactor, want[i])
		}
		if m.BaseColorFactor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
			t.Errorf("primitive %d baseColorFactor = %v, want white so COLOR_0 gives the colour", i, m.BaseColorFactor)
		}
		if len(pr.Colors0) != len(pr.Positions) || len(pr.Positions) == 0 {
			t.Errorf("primitive %d has %d COLOR_0 values for %d positions", i, len(pr.Colors0), len(pr.Positions))
		}
	}

	if code, _, stderr := runCapture(t, "sculpt", in, "-center", "-ground", "-o", filepath.Join(dir, "beetle2.glb")); code != ExitOK {
		t.Fatalf("second sculpt: exit %d, stderr=%s", code, stderr)
	}
	b1, err1 := os.ReadFile(filepath.Join(dir, "beetle.glb"))
	b2, err2 := os.ReadFile(filepath.Join(dir, "beetle2.glb"))
	if err1 != nil || err2 != nil || !bytes.Equal(b1, b2) {
		t.Errorf("painted sculpt output differs between runs (errors %v, %v)", err1, err2)
	}

	scenePath := filepath.Join(dir, "uses-beetle.scene.yaml")
	sceneBody := "version: 4\nname: UsesBeetle\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 0.6\n        posZ: 2.6\n        camera:\n          fov: 40\n          current: true\n      - id: sun\n        \"y\": 3\n        rotX: -0.9\n        light:\n          kind: directional\n      - id: beetle\n        model: beetle.glb\n"
	if err := os.WriteFile(scenePath, []byte(sceneBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCapture(t, "render", scenePath, "-size", "48x32", "-o", filepath.Join(dir, "uses-beetle.png")); code != ExitOK {
		t.Fatalf("kiln render on a scene loading the painted sculpt: exit %d, stderr=%s", code, stderr)
	}

	code, st, stderr = runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "beetle.obj"), "-json")
	if code != ExitOK {
		t.Fatalf("sculpt .obj: exit %d, stderr=%s", code, stderr)
	}
	var or sculptResult
	decodeOne(t, st, &or)
	var drops []string
	for _, d := range or.Diagnostics {
		if d.Code == diag.CodeExportAttributeDropped && d.Severity == diag.Warning && d.Object == "beetle" {
			drops = append(drops, d.Message)
		}
	}
	if len(drops) != 2 || !strings.Contains(drops[0], "vertex colours") || !strings.Contains(drops[1], "default, shell, skin") {
		t.Errorf(".obj warnings = %q, want export-attribute-dropped for the vertex colours and the three materials", drops)
	}
}

// TestSculptLegacyOutputUnchanged pins the bytes kiln sculpt writes for a sculpt without materials or primitive colours to what it wrote before they existed: one primitive and no COLOR_0. The -unwrap-uv hash also carries the TEXCOORD_1 lightmap unwrap that NSGo Game has exported from Mesh.UV2s since nsgo-dev/nsgo-game@da962a3. The software float paths differ across architectures (arm64 fuses multiply-adds), so the hashes are per GOARCH.
func TestSculptLegacyOutputUnchanged(t *testing.T) {
	const legacy = `version: 1
resolution: 20
smoothness: 0.12
mirror: x
color: "#c08060"
roughness: 0.4
metallic: 0.1
primitives:
  - shape: ellipsoid
    radii: [0.5, 0.4, 0.6]
  - shape: capsule
    a: [0.3, 0, 0]
    b: [0.7, -0.3, 0]
    radius: 0.12
  - shape: sphere
    op: subtract
    pos: [0, 0.1, 0.6]
    radius: 0.15
    k: 0.05
`
	want := map[string][2]string{
		"arm64": {"43c93833c4202ccc88e57c2ded11dff3aba5f1dcbf5ce149e927972fde4ed400", "c076455712dc2381ab887075a027057bb3d1fcb693c54c9f43012c00a5e2f10d"},
		"amd64": {"a68b7cc02c1b82ba42b103fa7fdcd014da636bcd605907261e22115bac8b43e9", "99e13e303aeccf34cfbdb8aa37af5939b89220ed0f7b0b2485564ad6dd556eae"},
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "legacy.sculpt.yaml")
	if err := os.WriteFile(in, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	for i, args := range [][]string{nil, {"-smooth", "1", "-decimate", "0.7", "-unwrap-uv", "-center", "-ground"}} {
		out := filepath.Join(dir, "legacy"+strconv.Itoa(i)+".glb")
		code, st, stderr := runCapture(t, append([]string{"sculpt", in, "-o", out, "-json"}, args...)...)
		if code != ExitOK {
			t.Fatalf("sculpt %v: exit %d, stderr=%s", args, code, stderr)
		}
		var sr sculptResult
		decodeOne(t, st, &sr)
		if sr.VertexColors || len(sr.Materials) != 1 || sr.Materials[0].Name != "default" || sr.Materials[0].Triangles != sr.Triangles {
			t.Errorf("sculpt %v: materials %+v vertexColors %v, want only the default material and no vertex colours", args, sr.Materials, sr.VertexColors)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		gdoc, err := gltf.LoadFS(os.DirFS(dir), filepath.Base(out))
		if err != nil {
			t.Fatal(err)
		}
		if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 1 || gdoc.Meshes[0].Primitives[0].Colors0 != nil {
			t.Errorf("sculpt %v: want one primitive without COLOR_0", args)
		}
		sum := sha256.Sum256(data)
		if h, ok := want[runtime.GOARCH]; ok && hex.EncodeToString(sum[:]) != h[i] {
			t.Errorf("sculpt %v output sha256 = %x, want %s (the bytes before materials existed, plus TEXCOORD_1 for -unwrap-uv)", args, sum, h[i])
		}
	}
}

// legSculptYAML is a two-segment leg with a foot, each primitive bound to its bone, the foot in its own material. Every primitive shares one colour, so the mesh carries no COLOR_0, which NSGo Game does not draw on skinned parts.
const legSculptYAML = `version: 1
name: leg
resolution: 32
smoothness: 0.04
skinBlend: 0.08
color: '#c8a080'
materials:
  - name: boot
    roughness: 0.4
bones:
  - name: hip
    head: [0, 1.0, 0]
    tail: [0, 0.55, 0]
  - name: knee
    parent: hip
    head: [0, 0.55, 0]
    tail: [0, 0.1, 0]
  - name: ankle
    parent: knee
    head: [0, 0.1, 0]
    tail: [0, 0.0, 0.15]
primitives:
  - shape: capsule
    a: [0, 1.0, 0]
    b: [0, 0.55, 0]
    radius: 0.09
    radiusB: 0.07
    bone: hip
  - shape: capsule
    a: [0, 0.55, 0]
    b: [0, 0.1, 0]
    radius: 0.07
    radiusB: 0.05
    bone: knee
  - shape: ellipsoid
    pos: [0, 0.05, 0.06]
    radii: [0.06, 0.05, 0.12]
    material: boot
    bone: ankle
`

// sculptLeg runs kiln sculpt on legSculptYAML in dir with extra flags, writing out, and returns the result.
func sculptLeg(t *testing.T, dir, out string, flags ...string) sculptResult {
	t.Helper()
	in := filepath.Join(dir, "leg.sculpt.yaml")
	writeFile(t, in, legSculptYAML)
	code, st, stderr := runCapture(t, append([]string{"sculpt", in, "-o", out, "-json"}, flags...)...)
	if code != ExitOK {
		t.Fatalf("kiln sculpt %v: exit %d, stdout=%s stderr=%s", flags, code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	return sr
}

// TestSculptBonesGLBCLI checks that a boned sculpt exports a valid skinned GLB: one skin whose joints are the bones, named and ordered as in the file, inverse bind matrices that undo the joints' rest world matrices, and JOINTS_0/WEIGHTS_0 on every primitive; that -json reports the bones and passes the skin checks; and that two runs write the same bytes.
func TestSculptBonesGLBCLI(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "leg.glb")
	sr := sculptLeg(t, dir, out)
	if len(sr.Diagnostics) != 0 {
		t.Errorf("diagnostics = %+v, want none on a clean rig", sr.Diagnostics)
	}
	if len(sr.Bones) != 3 || sr.Bones[0].Name != "hip" || sr.Bones[0].Parent != "" || sr.Bones[1].Parent != "hip" || sr.Bones[2].Name != "ankle" || sr.Bones[2].Parent != "knee" {
		t.Fatalf("bones = %+v", sr.Bones)
	}
	for _, b := range sr.Bones {
		if b.InfluencedVertices == 0 {
			t.Errorf("bone %s influences no vertex", b.Name)
		}
	}
	if sr.MaxInfluences < 2 || sr.MaxInfluences > 4 || len(sr.Materials) != 2 {
		t.Errorf("maxInfluences %d, materials %+v; want 2 to 4 and two materials", sr.MaxInfluences, sr.Materials)
	}

	gdoc, err := gltf.LoadFS(os.DirFS(dir), "leg.glb")
	if err != nil {
		t.Fatalf("load leg.glb: %v", err)
	}
	assertUniqueNodeNames(t, gdoc)
	if len(gdoc.Skins) != 1 || len(gdoc.Skins[0].Joints) != 3 || len(gdoc.Skins[0].InverseBindMatrices) != 3 {
		t.Fatalf("skins = %+v, want one with 3 joints and 3 inverse bind matrices", gdoc.Skins)
	}
	sk := gdoc.Skins[0]
	for i, want := range []string{"hip", "knee", "ankle"} {
		n := gdoc.Nodes[sk.Joints[i]]
		if n.Name != want {
			t.Errorf("joint %d is node %q, want %q", i, n.Name, want)
		}
		m := sk.InverseBindMatrices[i].Mul(n.WorldMatrix)
		id := math3d.Mat4Identity()
		for k := range m {
			if math.Abs(float64(m[k]-id[k])) > 1e-5 {
				t.Fatalf("joint %s: IBM x rest world = %v, want the identity", want, m)
			}
		}
	}
	prims := 0
	for _, m := range gdoc.Meshes {
		for _, p := range m.Primitives {
			prims++
			if len(p.Joints0) != len(p.Positions) || len(p.Weights0) != len(p.Positions) || len(p.Positions) == 0 {
				t.Errorf("primitive has %d JOINTS_0 and %d WEIGHTS_0 for %d vertices", len(p.Joints0), len(p.Weights0), len(p.Positions))
			}
		}
	}
	if prims != 2 {
		t.Errorf("GLB has %d primitives, want one per material", prims)
	}

	out2 := filepath.Join(dir, "leg2.glb")
	sculptLeg(t, dir, out2)
	b1, err1 := os.ReadFile(out)
	b2, err2 := os.ReadFile(out2)
	if err1 != nil || err2 != nil || !bytes.Equal(b1, b2) {
		t.Errorf("skinned sculpt differs between runs (errors %v, %v)", err1, err2)
	}

	// An .obj keeps the rest pose and warns that the skin is dropped.
	obj := sculptLeg(t, dir, filepath.Join(dir, "leg.obj"))
	dropped := false
	for _, d := range obj.Diagnostics {
		dropped = dropped || (d.Code == diag.CodeExportAttributeDropped && strings.Contains(d.Message, "the skin"))
	}
	if !dropped || len(obj.Bones) != 3 {
		t.Errorf("obj diagnostics = %+v, bones %+v; want an export-attribute-dropped warning for the skin and the bones reported", obj.Diagnostics, obj.Bones)
	}
}

// TestSculptBonesFollowModifiersCLI checks that -center and -normalize-size move the joints with the vertices: each joint keeps its place relative to the mesh bounds, scaled with them.
func TestSculptBonesFollowModifiersCLI(t *testing.T) {
	dir := t.TempDir()
	joints := func(name string) []math3d.Vec3 {
		gdoc, err := gltf.LoadFS(os.DirFS(dir), name)
		if err != nil {
			t.Fatal(err)
		}
		var out []math3d.Vec3
		for _, ji := range gdoc.Skins[0].Joints {
			w := gdoc.Nodes[ji].WorldMatrix
			out = append(out, w.TransformPoint(math3d.Vec3{}))
		}
		return out
	}
	plain := sculptLeg(t, dir, filepath.Join(dir, "plain.glb"))
	moved := sculptLeg(t, dir, filepath.Join(dir, "moved.glb"), "-center", "-normalize-size", "2")
	j0, j1 := joints("plain.glb"), joints("moved.glb")
	b0, b1 := plain.Bounds, moved.Bounds
	s := (b1.Max[1] - b1.Min[1]) / (b0.Max[1] - b0.Min[1])
	if math.Abs(s-2/(b0.Max[1]-b0.Min[1])) > 1e-3 {
		t.Fatalf("scale %v does not match -normalize-size 2 on bounds %+v", s, b0)
	}
	for i := range j0 {
		for c, v0 := range [3]float32{j0[i].X, j0[i].Y, j0[i].Z} {
			want := b1.Min[c] + (float64(v0)-b0.Min[c])*s
			got := float64([3]float32{j1[i].X, j1[i].Y, j1[i].Z}[c])
			if math.Abs(got-want) > 2e-3 {
				t.Errorf("joint %d axis %d at %.4f after -center -normalize-size, want %.4f", i, c, got, want)
			}
		}
	}
}

// TestSculptBoneErrorsCLI checks that each skeleton mistake is an error diagnostic on its line and column, and nothing is written.
func TestSculptBoneErrorsCLI(t *testing.T) {
	dir := t.TempDir()
	var many strings.Builder
	many.WriteString("version: 1\nbones:\n")
	for i := range 129 {
		fmt.Fprintf(&many, "  - {name: b%d, head: [0, 0, 0], tail: [0, 1, 0]}\n", i)
	}
	many.WriteString("primitives:\n  - shape: sphere\n    radius: 0.5\n")
	bones := "bones:\n  - name: hip\n    head: [0, 1, 0]\n    tail: [0, 0.5, 0]\n  - name: knee\n    parent: hip\n    head: [0, 0.5, 0]\n    tail: [0, 0, 0]\n"
	for _, c := range []struct {
		name, body, field string
		line, col         int
	}{
		{"unknown bone", "version: 1\n" + bones + "primitives:\n  - shape: sphere\n    radius: 0.5\n    bone: shin\n", "primitives[0].bone", 13, 5},
		{"parent after child", "version: 1\nbones:\n  - name: hip\n    parent: knee\n    head: [0, 1, 0]\n    tail: [0, 0.5, 0]\n  - name: knee\n    head: [0, 0.5, 0]\n    tail: [0, 0, 0]\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", "bones[0].parent", 4, 5},
		{"duplicate bone", "version: 1\nbones:\n  - name: hip\n    head: [0, 1, 0]\n    tail: [0, 0.5, 0]\n  - name: hip\n    head: [0, 0.5, 0]\n    tail: [0, 0, 0]\nprimitives:\n  - shape: sphere\n    radius: 0.5\n", "bones[1].name", 6, 5},
		{"too many bones", many.String(), "bones", 2, 1},
		{"mirrorBone without mirror", "version: 1\n" + bones + "primitives:\n  - shape: sphere\n    radius: 0.5\n    bone: hip\n    mirrorBone: knee\n", "primitives[0].mirrorBone", 14, 5},
		{"bone without bones", "version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    bone: hip\n", "primitives[0].bone", 5, 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "_")+".sculpt.yaml")
			writeFile(t, path, c.body)
			out := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "_")+".glb")
			code, st, _ := runCapture(t, "sculpt", path, "-o", out, "-json")
			if code != ExitFailed {
				t.Fatalf("exit %d, want %d; stdout=%s", code, ExitFailed, st)
			}
			var sr sculptResult
			decodeOne(t, st, &sr)
			if len(sr.Diagnostics) != 1 {
				t.Fatalf("diagnostics = %+v, want one", sr.Diagnostics)
			}
			d := sr.Diagnostics[0]
			if d.Severity != diag.Error || d.Code != diag.CodeBuildFailed || d.Field != c.field || d.Line != c.line || d.Column != c.col || d.File != path {
				t.Errorf("diagnostic = %+v, want build-failed on %s at %d:%d", d, c.field, c.line, c.col)
			}
			if _, err := os.Stat(out); err == nil {
				t.Errorf("%s was written despite the error", out)
			}
		})
	}
}

// legScene places leg.glb as the object hero, with a goal in front of and above its foot.
const legScene = `version: 4
name: Leg
layers:
  - name: stage
    objects:
      - id: view
        "y": 0.6
        posZ: 3
        camera:
          fov: 45
          current: true
      - id: key
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: hero
        model: leg.glb
      - id: goal
        "y": 0.35
        posZ: 0.45
`

// legCutscene kicks hero's foot to the goal with an ik track on the sculpt's bones.
const legCutscene = `version: 2
kind: timeline
scene: leg.scene.yaml
length: 1s
tracks:
  - id: kick
    kind: ik
    upper: hero/hip
    lower: hero/knee
    end: hero/ankle
    clips:
      - {start: 0s, duration: 1s, easeIn: 500ms, target: goal, pole: [0, 0.6, -1]}
`

// TestSculptBonesPoseCLI checks the whole path from a boned sculpt to a posed scene: a scene loads the skinned GLB with model:, a cutscene ik track bends the sculpt's bones by their node paths, kiln check passes without warnings, inspect -track shows the ankle reaching the goal, and inspect -skins lists the three joints, each weighting vertices.
func TestSculptBonesPoseCLI(t *testing.T) {
	dir := t.TempDir()
	sculptLeg(t, dir, filepath.Join(dir, "leg.glb"))
	scenePath, cut := filepath.Join(dir, "leg.scene.yaml"), filepath.Join(dir, "kick.cutscene.yaml")
	writeFile(t, scenePath, legScene)
	writeFile(t, cut, legCutscene)

	code, stdout, stderr := runCapture(t, "check", scenePath, "-anim", cut, "-json")
	var cr checkResult
	decodeOne(t, stdout, &cr)
	if code != ExitOK {
		t.Fatalf("check: exit %d, stderr %s, diagnostics %+v", code, stderr, cr.Diagnostics)
	}
	for _, d := range cr.Diagnostics {
		if d.Severity != diag.Info {
			t.Errorf("unexpected %s", d.String())
		}
	}

	code, stdout, stderr = runCapture(t, "inspect", scenePath, "-anim", cut, "-frame", "12", "-track", "hero/ankle", "-json")
	if code != ExitOK {
		t.Fatalf("inspect -track: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var ir inspectResult
	decodeOne(t, stdout, &ir)
	pts := ir.Tracks["hero/ankle"]
	if len(pts) != 12 {
		t.Fatalf("track hero/ankle has %d frames: %+v", len(pts), ir.Tracks)
	}
	dist := func(a, b scenecore2.Vec) float64 {
		return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
	}
	if d := dist(pts[0], scenecore2.Vec{0, 0.1, 0}); d > 1e-3 {
		t.Errorf("frame 1 ankle at %v, want its rest head [0 0.1 0]", pts[0])
	}
	if d := dist(pts[11], scenecore2.Vec{0, 0.35, 0.45}); d > 1e-3 {
		t.Errorf("frame 12 ankle at %v, %.4g m from the goal", pts[11], d)
	}

	code, stdout, stderr = runCapture(t, "inspect", scenePath, "-skins", "-json")
	if code != ExitOK {
		t.Fatalf("inspect -skins: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var sk inspectResult
	decodeOne(t, stdout, &sk)
	if len(sk.Skins) != 1 || len(sk.Skins[0].Joints) != 3 || sk.Skins[0].Weights != (scenecore3.SkinWeightLog{}) {
		t.Fatalf("skins = %+v, want hero's one with 3 joints and clean weights", sk.Skins)
	}
	for i, want := range []string{"hero/hip", "hero/knee", "hero/ankle"} {
		j := sk.Skins[0].Joints[i]
		if j.ID != want || j.Vertices == 0 || j.WeightShare <= 0 || j.Parent != i-1 {
			t.Errorf("joint %d = %+v, want %s weighting vertices under joint %d", i, j, want, i-1)
		}
	}
}
