package clibakemaps

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// loadBuiltGLB loads modelPath, the .glb built from the model file at path (or path itself), into a one-object scene, after the build's own diagnostics buildDiags.
func LoadBuiltGLB(path, modelPath string, buildDiags []diag.Diagnostic) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	sc, ds, _, err := loadBakeInput(modelPath)
	if modelPath != path {
		// The findings of loading the built .glb name the temporary file; the model file is the one to change.
		for i := range ds {
			ds[i].File = path
		}
	}
	ds = append(buildDiags, ds...)
	if err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	if sc == nil || sc.Built == nil {
		return nil, ds, fmt.Errorf("%s built no scene", path)
	}
	sc.Path = path
	sc.MatteWithoutMaterial()
	return sc, ds, nil
}
