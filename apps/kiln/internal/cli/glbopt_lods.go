package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/importsettings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/importsidecar"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// loadGLBOptInput is loadMeshInput for kiln glbopt, which keeps a .glb's LOD chain: the chain's coarser levels, MSFT_lod alternates or <node>_LOD<n> nodes, load as drawables of their own (scene.UnpackGLBLODs), with every level's material, skin and morph targets, for author.OptimizeBuiltGLBLevels to optimize and scene.RepackGLBLODs to write back. The import sidecar beside the file loads without its lods, which name the levels by the names they load without. Any other input, or a .glb without a chain, loads as loadMeshInput loads it.
func loadGLBOptInput(path string) (*scene.Scene, []diag.Diagnostic, scene.GLBLODChains, error) {
	var none scene.GLBLODChains
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		sc, ds, err := loadMeshInput(path)
		return sc, ds, none, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		sc, ds, err := loadMeshInput(path)
		return sc, ds, none, err
	}
	unpacked, chains, err := scene.UnpackGLBLODs(data)
	if err != nil || len(chains.Bases) == 0 {
		// A file kiln cannot read as a binary glTF is left to the loader to report.
		sc, ds, err := loadMeshInput(path)
		return sc, ds, none, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, none, err
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	files := map[string][]byte{name: unpacked}
	if f, err := importsidecar.Read(abs); err == nil && f != nil && f.Model != nil && len(f.Model.LODs) > 0 {
		f.Model.LODs = nil
		if enc, err := importsettings.Encode(f); err == nil {
			files[name+importsettings.Suffix] = enc
		}
	}
	stem := sanitizeFilePart(strings.TrimSuffix(name, filepath.Ext(name)))
	wrapper := filepath.Join(dir, "_kiln_mesh_wrapper.scene.yaml")
	sc, ds, err := scene.LoadBytes(wrapper, scene.WrapModelYAML(stem, stem, name), scene.LoadOptions{FS: scene.ReplaceFS(os.DirFS(dir), files)})
	return sc, scene.WrappedModelDiagnostics(wrapper, path, ds), chains, err
}

// writeGLBOptLODSidecar sets the LOD thresholds of out, the optimized file of the .glb at in whose chain is chains, in out's import sidecar, as kiln mesh -lods does: the MSFT_screencoverage of an MSFT_lod chain, naming the levels of first, else what in's sidecar sets or NSGo Game's defaults. It returns the sidecar's path, or "" without a chain.
func writeGLBOptLODSidecar(in, out string, chains scene.GLBLODChains, first *scene.GLBLODChain) (string, error) {
	if chains.Levels < 2 {
		return "", nil
	}
	thresholds := chains.Coverage
	if !chains.MSFT {
		var err error
		if thresholds, err = lodThresholds(in, chains.Levels); err != nil {
			return "", err
		}
	}
	return writeLODSidecar(out, thresholds, first)
}
