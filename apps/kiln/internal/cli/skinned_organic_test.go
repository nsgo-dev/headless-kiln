package cli

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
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

	writeSolidPNG := func(name string, c color.RGBA) {
		im := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for y := range 8 {
			for x := range 8 {
				im.SetRGBA(x, y, c)
			}
		}
		if err := media.WritePNG(filepath.Join(texDir, name), im); err != nil {
			t.Fatal(err)
		}
	}
	writeSolidPNG("albedo.png", color.RGBA{R: 180, G: 110, B: 85, A: 255})
	writeSolidPNG("normal.png", color.RGBA{R: 128, G: 128, B: 255, A: 255})
	writeSolidPNG("orm.png", color.RGBA{R: 220, G: 140, B: 60, A: 255})
	writeSolidPNG("emissive.png", color.RGBA{R: 40, G: 90, B: 180, A: 255})

	matYAML := `type: material
version: 1
name: SkinnedPBR
texture: textures/albedo.png
normalMap:
  texture: textures/normal.png
ormMap: textures/orm.png
emissiveMap:
  texture: textures/emissive.png
roughness: 0.7
metallic: 0.3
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
	if err := os.WriteFile(idleCut, []byte("version: 2\nkind: timeline\nscene: skinned.scene.yaml\nlength: 500ms\ntracks:\n  - id: sway\n    kind: animation\n    target: j_mid\n    clips:\n      - start: 0s\n        duration: 500ms\n        animation: idle.animation.yaml\n"), 0o644); err != nil {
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
	if len(gdoc.Skins) != 1 {
		t.Fatalf("expected 1 glTF skin, got %d", len(gdoc.Skins))
	}
	sk := gdoc.Skins[0]
	if len(sk.Joints) != 3 || len(sk.InverseBindMatrices) != 3 {
		t.Fatalf("skin joints/IBMs wrong: joints=%d ibms=%d", len(sk.Joints), len(sk.InverseBindMatrices))
	}
	if len(gdoc.Meshes) == 0 || len(gdoc.Meshes[0].Primitives) == 0 {
		t.Fatalf("exported GLB has no mesh primitives")
	}
	prim := gdoc.Meshes[0].Primitives[0]
	if _, ok := prim.Attributes["JOINTS_0"]; !ok {
		t.Errorf("skinned primitive missing JOINTS_0 attribute")
	}
	if _, ok := prim.Attributes["WEIGHTS_0"]; !ok {
		t.Errorf("skinned primitive missing WEIGHTS_0 attribute")
	}
	if len(gdoc.Materials) == 0 {
		t.Fatalf("exported GLB has no materials")
	}
	mat := gdoc.Materials[0]
	if mat.BaseColorTexture == nil || mat.NormalTexture == nil || mat.MetallicRoughnessTexture == nil || mat.OcclusionTexture == nil || mat.EmissiveTexture == nil {
		t.Errorf("missing PBR textures on exported material: base=%v norm=%v mr=%v occ=%v em=%v",
			mat.BaseColorTexture != nil, mat.NormalTexture != nil, mat.MetallicRoughnessTexture != nil, mat.OcclusionTexture != nil, mat.EmissiveTexture != nil)
	}
	if len(gdoc.Animations) != 2 || gdoc.Animations[0].Name != "idle" || gdoc.Animations[1].Name != "wave" {
		t.Errorf("exported GLB animations mismatch: %+v", gdoc.Animations)
	}

	// Round-trip: re-import skinned.glb and render a preview PNG!
	reimpScene := filepath.Join(dir, "reimported.scene.yaml")
	reimpPrev := filepath.Join(dir, "reimported.png")
	if code, _, stderr := runCapture(t, "import", glbPath, "-o", reimpScene, "-preview", reimpPrev, "-size", "32x32"); code != ExitOK {
		t.Fatalf("re-import skinned.glb failed: exit %d, stderr=%s", code, stderr)
	}
	if _, err := os.Stat(reimpPrev); err != nil {
		t.Errorf("missing re-imported preview %q: %v", reimpPrev, err)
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
