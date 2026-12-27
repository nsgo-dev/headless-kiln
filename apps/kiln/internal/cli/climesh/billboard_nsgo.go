package climesh

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Files kiln billboard -shader wgsl writes into -o for NSGo Game, beside the atlases.
const (
	ImpostorMaterialFile = "impostor.material.yaml"
	ImpostorSceneFile    = "impostor.scene.yaml"
	ImpostorModelFile    = "model.glb"
	ImpostorCardFile     = "card.glb"
)

// ImpostorLODDistance returns the camera distance beyond which an impostor of radius, baked into cells cell pixels tall, draws in place of its model: where the bounding sphere stands no taller in a 1080-pixel-tall, 60-degree view than a cell, so the card never shows its cells magnified.
func ImpostorLODDistance(radius float64, cell int) float64 {
	return BillboardRound6(2 * radius * 1080 / (2 * math.Tan(math.Pi/6) * float64(max(cell, 1))))
}

// ImpostorModelGLB returns the model kiln billboard baked as a .glb for the far-LOD scene: a .glb input as it is, anything else, or a model drawn with -isolate or -hide, exported from built.
func ImpostorModelGLB(input string, built *scenemodel.Built, filtered bool) ([]byte, error) {
	if !filtered && strings.EqualFold(filepath.Ext(input), ".glb") {
		return os.ReadFile(input)
	}
	glb, _, err := sceneexportglb.ExportGLB(built, scenefbx.ModelAnimations(built))
	if err != nil {
		return nil, fmt.Errorf("billboard: export %s for the NSGo Game scene: %w", input, err)
	}
	return glb, nil
}

// ImpostorNSGo is what WriteImpostorNSGo writes: the impostor's atlases in Dir (albedo.png, and normal.png and depth.png when P has them), the WGSL shader at Shader and the card mesh at Card, drawn through the material and the far-LOD scene it writes into Dir beside Model, the model as a .glb.
type ImpostorNSGo struct {
	Dir    string
	Shader string
	Card   string
	Model  []byte
	Name   string
	P      impostorshader.Params
	Cell   int
}

// WriteImpostorNSGo writes the NSGo Game material drawing the impostor through its WGSL shader (ImpostorMaterialFile), the model (ImpostorModelFile) and the far-LOD scene switching from one to the other at ImpostorLODDistance (ImpostorSceneFile) into n.Dir, and records them in doc. NSGo Game resolves the files' paths from the project root, the nearest directory at or above n.Dir holding game.yaml, else n.Dir, so the card must lie inside it, and a shader outside it is copied into n.Dir's shaders directory.
func WriteImpostorNSGo(n ImpostorNSGo, doc *BillboardResult) error {
	root, err := NSGoProjectRoot(n.Dir)
	if err != nil {
		return err
	}
	rel := func(what, path string) (string, error) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		r, err := filepath.Rel(root, abs)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("billboard: the NSGo Game material and scene need the %s %s inside the project root %s", what, path, root)
		}
		return filepath.ToSlash(r), nil
	}
	if !InNSGoProject(n.Dir, n.Shader) {
		// The material names its shader from the project root, so a -shader-out outside the project gets a copy inside it.
		data, err := os.ReadFile(n.Shader)
		if err != nil {
			return err
		}
		n.Shader = filepath.Join(n.Dir, "shaders", impostorshader.WGSLFile)
		if err := os.MkdirAll(filepath.Dir(n.Shader), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(n.Shader, data); err != nil {
			return err
		}
		doc.Shaders = append(doc.Shaders, n.Shader)
	}
	shader, err := rel("shader", n.Shader)
	if err != nil {
		return err
	}
	card, err := rel("card", n.Card)
	if err != nil {
		return err
	}
	textures := map[string]string{}
	for name, file := range map[string]string{impostorshader.WGSLAlbedo: "albedo.png", impostorshader.WGSLNormal: "normal.png", impostorshader.WGSLDepth: "depth.png"} {
		if textures[name], err = rel("atlas", filepath.Join(n.Dir, file)); err != nil {
			return err
		}
	}
	material, err := impostorshader.NSGoMaterial(n.P, shader, textures)
	if err != nil {
		return err
	}
	materialPath := filepath.Join(n.Dir, ImpostorMaterialFile)
	if err := mediaexr.WriteFile(materialPath, material); err != nil {
		return err
	}
	modelPath := filepath.Join(n.Dir, ImpostorModelFile)
	if err := mediaexr.WriteFile(modelPath, n.Model); err != nil {
		return err
	}
	materialRef, err := rel("material", materialPath)
	if err != nil {
		return err
	}
	modelRef, err := rel("model", modelPath)
	if err != nil {
		return err
	}
	dist := ImpostorLODDistance(n.P.Radius, n.Cell)
	sdoc, err := impostorshader.NSGoLODScene(impostorshader.LODScene{Name: n.Name, Model: modelRef, Card: card, Material: materialRef, Radius: n.P.Radius, Distance: dist})
	if err != nil {
		return err
	}
	// The scene lights the model while the card draws the bake's lighting unlit, so the scene takes a three-point studio rig, near the studio lights the bake gives a model without lights of its own.
	rig := scenelighting.DefaultLightingRigOptions()
	rig.SubjectCenter, rig.SubjectRadius = n.P.Center, n.P.Radius
	if _, err := scenelighting.ApplyLightingRig(sdoc, rig); err != nil {
		return fmt.Errorf("billboard: far-LOD scene: %w", err)
	}
	scene, err := sceneformat.Encode(sdoc)
	if err != nil {
		return fmt.Errorf("billboard: far-LOD scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(scene, sceneformat.ParseOptions{File: ImpostorSceneFile}); err != nil {
		return fmt.Errorf("billboard: the written far-LOD scene does not load: %w", err)
	}
	scenePath := filepath.Join(n.Dir, ImpostorSceneFile)
	if err := mediaexr.WriteFile(scenePath, scene); err != nil {
		return err
	}
	doc.Material = materialPath
	doc.Model = modelPath
	doc.Scene = scenePath
	doc.LODDistance = dist
	return nil
}

// InNSGoProject reports whether path lies inside the NSGo Game project of dir (see NSGoProjectRoot), where a material or scene written into dir can name it.
func InNSGoProject(dir, path string) bool {
	root, err := NSGoProjectRoot(dir)
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	r, err := filepath.Rel(root, abs)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// NSGoProjectRoot is the NSGo Game project dir belongs to: the nearest directory at or above dir holding game.yaml, else dir itself, absolute.
func NSGoProjectRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := abs; ; {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			return d, nil
		}
		up := filepath.Dir(d)
		if up == d {
			return abs, nil
		}
		d = up
	}
}
