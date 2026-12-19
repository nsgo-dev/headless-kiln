package scenewaterbody

import (
	"fmt"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LoadMaterialFile loads a standalone *.material.yaml file and its referenced textures
// by building a minimal single-object scene through NSGo Game's material loader.
func LoadMaterialFile(matPath string) (scenemodel.Material, string, []diag.Diagnostic, error) {
	absMat, err := filepath.Abs(matPath)
	if err != nil {
		return scenemodel.Material{}, "", nil, err
	}
	if _, err := os.Stat(absMat); err != nil {
		return scenemodel.Material{}, "", nil, err
	}
	matDir := filepath.Dir(absMat)
	baseDir := matDir
	if strings.EqualFold(filepath.Base(matDir), "materials") {
		baseDir = filepath.Dir(matDir)
	}
	relMat, err := filepath.Rel(baseDir, absMat)
	if err != nil || strings.HasPrefix(relMat, "..") {
		baseDir = matDir
		relMat = filepath.Base(absMat)
	}
	relMat = filepath.ToSlash(relMat)

	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(matPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".material")
	if stem == "" {
		stem = "material"
	}

	stageYAML := fmt.Sprintf(`version: 4
name: MaterialAssign
layers:
  - name: main
    objects:
      - id: specimen
        mesh: box
        material: %q
`, relMat)
	logicalPath := filepath.Join(baseDir, "_kiln_material_assign.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(logicalPath, []byte(stageYAML), scenecore2.LoadOptions{FS: os.DirFS(baseDir)})
	if err != nil && sc == nil {
		return scenemodel.Material{}, "", ds, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 || len(sc.Built.Drawables[0].Parts) == 0 {
		if err == nil {
			err = fmt.Errorf("failed to load material file %q", matPath)
		}
		return scenemodel.Material{}, "", ds, err
	}
	mat := sc.Built.Drawables[0].Parts[0].Material
	mat.Name = stem
	return mat, stem, ds, nil
}
