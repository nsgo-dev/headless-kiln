package cli

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func TestSkinnedAndPBRGLBExportCLI(t *testing.T) {
	dir := t.TempDir()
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

	// Hierarchy: one copy of every node; the roots are the layer, the world-space envelope-skinned body and the cutscene camera.
	if len(gdoc.Scenes) != 1 {
		t.Fatalf("scenes = %d, want 1", len(gdoc.Scenes))
	}
	var rootNames []string
	for _, r := range gdoc.Scenes[0].Roots {
		rootNames = append(rootNames, gdoc.Nodes[r].Name)
	}
	if !slices.Equal(rootNames, []string{"main", "body", "cutscene_camera"}) {
		t.Errorf("scene roots = %v, want [main body cutscene_camera]", rootNames)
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
			Counts scene.Counts `json:"counts"`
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
	if !slices.Equal(rootNames, []string{"main", "second"}) {
		t.Errorf("scene roots = %v, want the layers [main second] in document order", rootNames)
	}
	if len(gdoc.Meshes) != 5 {
		t.Errorf("meshes = %d, want one per object (5)", len(gdoc.Meshes))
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
	if err := media.WritePNG(path, im); err != nil {
		t.Fatal(err)
	}
}

func TestOrganicMeshModifiersCLI(t *testing.T) {
	dir := t.TempDir()
	halfScene := filepath.Join(dir, "half.scene.yaml")
	if err := os.WriteFile(halfScene, []byte(`version: 4
name: Half
layers:
  - name: main
    objects:
      - id: part
        x: 0.6
        "y": 0.5
        csg:
          shape: box
          size: [0.4, 1.0, 0.4]
`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Mirror X: doubles triangles and produces symmetric X bounds [-0.8, 0.8].
	mirOut := filepath.Join(dir, "mirrored.glb")
	code, stMir, stderr := runCapture(t, "mesh", halfScene, "-mirror", "x", "-o", mirOut, "-json")
	if code != ExitOK {
		t.Fatalf("mesh -mirror x: exit %d, stderr=%s", code, stderr)
	}
	var mrMir meshResult
	decodeOne(t, stMir, &mrMir)
	if mrMir.AfterTriangles != mrMir.BeforeTriangles*2 {
		t.Errorf("mirror tris: before=%d after=%d, want 2x", mrMir.BeforeTriangles, mrMir.AfterTriangles)
	}
	if mrMir.Bounds == nil || math.Abs(mrMir.Bounds.Min[0]+mrMir.Bounds.Max[0]) > 1e-2 {
		t.Errorf("expected symmetric X bounds after -mirror x, got %+v", mrMir.Bounds)
	}
	if tp := mrMir.Topology["part"]; !tp.Watertight || tp.InvertedWinding {
		t.Errorf("mirrored mesh topology wrong: %+v", tp)
	}

	// Subdivide + Taubin smooth + taper + twist + bend.
	orgOut := filepath.Join(dir, "organic.obj")
	code, stOrg, stderr := runCapture(t, "mesh", halfScene, "-subdivide", "1", "-smooth", "4", "-taper", "y:-0.4", "-twist", "y:60", "-bend", "y:30", "-ground", "-o", orgOut, "-json")
	if code != ExitOK {
		t.Fatalf("mesh organic deform: exit %d, stderr=%s", code, stderr)
	}
	var mrOrg meshResult
	decodeOne(t, stOrg, &mrOrg)
	if mrOrg.AfterTriangles != mrOrg.BeforeTriangles*4 || mrOrg.Bounds == nil || math.Abs(mrOrg.Bounds.Min[1]) > 1e-2 {
		t.Errorf("organic deform result unexpected: %+v", mrOrg)
	}
	if tp := mrOrg.Topology["part"]; !tp.Watertight || tp.InvertedWinding {
		t.Errorf("organic deformed mesh topology wrong: %+v", tp)
	}
}

func TestSculptOrganicCLI(t *testing.T) {
	dir := t.TempDir()
	scDir := filepath.Join(dir, "creature-proj")
	if code, _, stderr := runCapture(t, "init", "-template", "sculpt", scDir); code != ExitOK {
		t.Fatalf("init -template sculpt: exit %d, stderr=%s", code, stderr)
	}
	sculptFile := filepath.Join(scDir, "creature.sculpt.yaml")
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
	if tp, ok := sr.Topology["creature"]; !ok || tp.BoundaryEdges != 0 || tp.InvertedWinding || tp.Volume <= 0 {
		t.Errorf("expected closed positive-volume decimated sculpt mesh, got %+v", sr.Topology)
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
}
