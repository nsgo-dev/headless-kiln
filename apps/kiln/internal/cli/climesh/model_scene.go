package climesh

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// modelCameraID is the object id of the camera a model file renders through when it brings none of its own.
const ModelCameraID = "camera"

// buildCacheUse is how a command's model build used the build cache, reported as buildCache in its -json report: hit when the .glb was reused, miss when it was built (and stored), off with -no-cache or without a cache directory, and empty when nothing was built.
type BuildCacheUse = clikit.BuildCacheUse

const (
	BuildCacheHit  BuildCacheUse = "hit"
	BuildCacheMiss BuildCacheUse = "miss"
	BuildCacheOff  BuildCacheUse = "off"
)

// variantUsage is the usage of -variant on the commands that draw a model.
const VariantUsage = "draw a model file with the materials of its KHR_materials_variants variant `name`, as kiln inspect lists them"

// checkVariantInput reports -variant given with an input that is not a model file. A model file other than glTF is converted and carries no variants, which loadModelVariant reports.
func CheckVariantInput(variant, path string) error {
	if variant == "" {
		return nil
	}
	if !clicore.IsMeshModel(path) {
		return clicore.Usagef("-variant needs a model file, got %s", path)
	}
	return nil
}

// loadModelVariant loads the model file at path into a one-object scene, as loadBakeInput does, with every primitive drawing the material the named KHR_materials_variants variant gives it; a file other than glTF is converted by ImportGLB first. The scene is nil when a diagnostic is an error.
func LoadModelVariant(path, variant string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	data, err := ReadModelGLTF(abs)
	if err != nil {
		return nil, nil, err
	}
	sel, err := authorbuild.SelectGLBVariant(data, variant)
	if ve, ok := errors.AsType[*authorbuild.VariantError](err); ok {
		return nil, nil, clicore.Usagef("-variant: %s: %v", path, ve)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	stem := clicore.SanitizeFilePart(strings.TrimSuffix(name, filepath.Ext(name)))
	if ext := strings.ToLower(filepath.Ext(name)); ext != ".glb" && ext != ".gltf" {
		// The scene loader reads the converted GLB by its extension.
		name += ".glb"
	}
	wrapper := filepath.Join(dir, "_kiln_bakemaps_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(stem, stem, name), scenecore2.LoadOptions{FS: scenelod.ReplaceFS(os.DirFS(dir), map[string][]byte{name: sel})})
	ds = scenecore4.WrappedModelDiagnostics(wrapper, path, ds)
	if err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	if sc == nil || sc.Built == nil {
		return nil, ds, fmt.Errorf("%s built no scene", path)
	}
	sc.Path = path
	return sc, ds, nil
}
