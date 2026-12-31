// Package editkit loads and saves the models of the mesh commands that edit any model as a whole: skeletons, animations, morph targets, material variants and all.
package editkit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// clipRate is the rate, in frames a second, a clip that glTF cannot keep as it is is sampled at.
const clipRate = 30

// Load loads the model file at path for command cmd.
func Load(a *clikit.IO, cmd, path string) (*scenemodel.Built, []diag.Diagnostic, error) {
	glb, done, err := a.ModelGLB(cmd, path)
	if err != nil {
		return nil, nil, err
	}
	defer done()
	abs, err := filepath.Abs(glb)
	if err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, nil, err
	}
	dir, name := filepath.Split(abs)
	wrapper := filepath.Join(dir, "_kiln_"+cmd+".scene.yaml")
	stem := scenecore2.SanitizeImportID(strings.TrimSuffix(name, filepath.Ext(name)))
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(stem, stem, name), scenecore2.LoadOptions{FS: os.DirFS(dir), MaterialVariants: true})
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	for i := range ds {
		if ds[i].File == wrapper || ds[i].File == glb {
			ds[i].File = path
		}
		if ds[i].Severity == diag.Error {
			return nil, nil, fmt.Errorf("%s: %s", path, ds[i].Message)
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, nil, fmt.Errorf("%s holds no model", path)
	}
	sc.MatteWithoutMaterial()
	return sc.Built, ds, nil
}

// Save writes b with its animations to the model file out, whose format its extension names, and adds to res what the format leaves out. It returns the files it wrote beside out.
func Save(a *clikit.IO, b *scenemodel.Built, out string, res *clikit.Result) (path string, sidecars []string, err error) {
	model, err := a.ModelOut(out)
	if err != nil {
		return "", nil, err
	}
	defer model.Close()
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(b, clipRate)
	for _, c := range clips {
		anims = append(anims, c.Animation)
	}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(filepath.Dir(model.GLB), 0o755); err != nil {
		return "", nil, err
	}
	if err := os.WriteFile(model.GLB, data, 0o644); err != nil {
		return "", nil, err
	}
	if err := model.Save(res); err != nil {
		return "", nil, err
	}
	return model.Path, model.Sidecars, nil
}
