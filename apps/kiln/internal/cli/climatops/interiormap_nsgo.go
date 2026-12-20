package climatops

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/interiormap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// InteriormapNSGoDoc lists the NSGo Game files kiln interiormap -engine nsgo wrote beside -o.
type InteriormapNSGoDoc struct {
	Scene    string `json:"scene"`
	Shell    string `json:"shell"`
	Windows  string `json:"windows"`
	Material string `json:"material"`
	Shader   string `json:"shader"`
	// Atlas is the atlas the material binds: -atlas, or its copy beside -o when -atlas lies outside the project.
	Atlas string `json:"atlas"`
}

// writeInteriormapNSGo writes, beside out, the NSGo Game scene of the tagged facade b: <name>.shell.glb, <name>.windows.glb drawn through <name>.interior.material.yaml and kiln_interior.wgsl, which bind the atlas at atlas as ar describes it, and <name>.scene.yaml placing both under a studio rig. NSGo Game resolves the files' paths from the project root, the nearest directory at or above out's holding game.yaml, else out's directory, so an atlas outside it is copied beside out.
func writeInteriormapNSGo(b *scenemodel.Built, out, atlas string, ar interiormap.AtlasReport) (*InteriormapNSGoDoc, error) {
	dir := filepath.Dir(out)
	stem := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
	root, err := interiormapProjectRoot(dir)
	if err != nil {
		return nil, err
	}
	rel := func(path string) (string, bool) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", false
		}
		r, err := filepath.Rel(root, abs)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", false
		}
		return filepath.ToSlash(r), true
	}
	doc := &InteriormapNSGoDoc{
		Scene:    filepath.Join(dir, stem+".scene.yaml"),
		Shell:    filepath.Join(dir, stem+".shell.glb"),
		Windows:  filepath.Join(dir, stem+".windows.glb"),
		Material: filepath.Join(dir, stem+".interior.material.yaml"),
		Shader:   filepath.Join(dir, interiormap.WGSLFile),
		Atlas:    atlas,
	}
	atlasRef, ok := rel(atlas)
	if !ok {
		data, err := os.ReadFile(atlas)
		if err != nil {
			return nil, err
		}
		doc.Atlas = filepath.Join(dir, filepath.Base(atlas))
		if err := mediaexr.WriteFile(doc.Atlas, data); err != nil {
			return nil, err
		}
		atlasRef, _ = rel(doc.Atlas)
	}
	shell, windows, err := interiormap.NSGoModels(b)
	if err != nil {
		return nil, err
	}
	for path, data := range map[string][]byte{doc.Shell: shell, doc.Windows: windows, doc.Shader: []byte(interiormap.WGSL)} {
		if err := mediaexr.WriteFile(path, data); err != nil {
			return nil, err
		}
	}
	shaderRef, _ := rel(doc.Shader)
	material, err := interiormap.NSGoMaterial(ar, shaderRef, atlasRef)
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(doc.Material, material); err != nil {
		return nil, err
	}
	shellRef, _ := rel(doc.Shell)
	windowsRef, _ := rel(doc.Windows)
	materialRef, _ := rel(doc.Material)
	sdoc := interiormap.NSGoSceneDoc(interiormap.NSGoScene{Name: stem, Shell: shellRef, Windows: windowsRef, Material: materialRef})
	// The shell's materials are lit, so the scene takes a three-point studio rig around the facade; the windows draw their rooms unlit, as baked.
	rig := scenelighting.DefaultLightingRigOptions()
	rig.SubjectCenter, rig.SubjectRadius = interiormap.Bounds(b)
	if _, err := scenelighting.ApplyLightingRig(sdoc, rig); err != nil {
		return nil, fmt.Errorf("interiormap: NSGo Game scene: %w", err)
	}
	scene, err := sceneformat.Encode(sdoc)
	if err != nil {
		return nil, fmt.Errorf("interiormap: NSGo Game scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(scene, sceneformat.ParseOptions{File: filepath.Base(doc.Scene)}); err != nil {
		return nil, fmt.Errorf("interiormap: the written NSGo Game scene does not load: %w", err)
	}
	if err := mediaexr.WriteFile(doc.Scene, scene); err != nil {
		return nil, err
	}
	return doc, nil
}

// interiormapProjectRoot is the NSGo Game project dir belongs to: the nearest directory at or above dir holding game.yaml, else dir itself, absolute.
func interiormapProjectRoot(dir string) (string, error) {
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
