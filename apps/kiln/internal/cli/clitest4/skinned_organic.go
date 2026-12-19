package clitest4

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// writeSkinnedPBRScene writes into dir a scene whose capsule body is envelope-skinned to a three-joint chain and wears a material with base colour, normal, ORM and emissive maps, and returns the scene path.
func WriteSkinnedPBRScene(t *testing.T, dir string) string {
	t.Helper()
	texDir := filepath.Join(dir, "textures")
	matDir := filepath.Join(dir, "materials")
	if err := os.MkdirAll(texDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(matDir, 0o755); err != nil {
		t.Fatal(err)
	}

	clitest3.WriteSolidPNG(t, filepath.Join(texDir, "albedo.png"), color.RGBA{R: 180, G: 110, B: 85, A: 255})
	clitest3.WriteSolidPNG(t, filepath.Join(texDir, "normal.png"), color.RGBA{R: 128, G: 128, B: 255, A: 255})
	clitest3.WriteSolidPNG(t, filepath.Join(texDir, "orm.png"), color.RGBA{R: 220, G: 140, B: 60, A: 255})
	clitest3.WriteSolidPNG(t, filepath.Join(texDir, "emissive.png"), color.RGBA{R: 40, G: 90, B: 180, A: 255})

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
