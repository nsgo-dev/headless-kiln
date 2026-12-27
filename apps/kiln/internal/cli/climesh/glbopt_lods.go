package climesh

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

// loadGLBOptInput is loadMeshInput for kiln glbopt, which keeps every LOD chain of its input. NSGo Game loads the chains, MSFT_lod alternates or <node>_LOD<n> nodes, as Part.LODs; those of a .glb those cannot hold load with each coarser level a drawable of its own (scenelod.UnpackGLBLODs). The import sidecar beside a .glb with a chain loads without its lods, which name the levels by the names they may load without. authorglb.OptimizeBuiltGLBLevels optimizes the levels, ExportOptions.LODs writes them and sceneface.RepackGLBLODs lays them out as they were.
func LoadGLBOptInput(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, scenelod.GLBLODChains, error) {
	plain := func() (*sceneclothedit1.Scene, []diag.Diagnostic, scenelod.GLBLODChains, error) {
		var chains scenelod.GLBLODChains
		sc, ds, err := LoadMeshInputVariants(path)
		if sc != nil && sc.Built != nil {
			chains = scenelod.PartLODChains(sc.Built)
		}
		return sc, ds, chains, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		return plain()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return plain()
	}
	unpacked, chains, err := scenelod.UnpackGLBLODs(data)
	if err != nil || len(chains.Bases) == 0 {
		// A file kiln cannot read as a binary glTF is left to the loader to report.
		return plain()
	}
	sc, ds, err := loadUnpackedGLB(path, unpacked, true)
	return sc, ds, chains, err
}

// loadUnpackedGLB loads unpacked, the .glb at path as scene.UnpackGLBLODs laid out its LOD chains, with path's import sidecar without its lods, which name the levels by the names they load without.
func LoadUnpackedGLB(path string, unpacked []byte) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	return loadUnpackedGLB(path, unpacked, false)
}

func loadUnpackedGLB(path string, unpacked []byte, variants bool) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	files := map[string][]byte{name: unpacked}
	if f, err := importsidecar.Read(abs); err == nil && f != nil && f.Model != nil && len(f.Model.LODs) > 0 {
		f.Model.LODs = nil
		if enc, err := importsettings.Encode(f); err == nil {
			files[name+importsettings.Suffix] = enc
		}
	}
	stem := clicore.SanitizeFilePart(strings.TrimSuffix(name, filepath.Ext(name)))
	wrapper := filepath.Join(dir, "_kiln_mesh_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(stem, stem, name), scenecore2.LoadOptions{FS: scenelod.ReplaceFS(os.DirFS(dir), files), MaterialVariants: variants})
	return sc, scenecore4.WrappedModelDiagnostics(wrapper, path, ds), err
}

// writeGLBOptLODSidecar sets the LOD thresholds of out, the optimized file of the .glb at in whose chain is chains, in out's import sidecar, as kiln mesh -lods does: the MSFT_screencoverage of an MSFT_lod chain, else what in's sidecar sets or NSGo Game's defaults. It returns the sidecar's path, or "" without a chain.
func WriteGLBOptLODSidecar(in, out string, chains scenelod.GLBLODChains) (string, error) {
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
	return WriteLODSidecar(out, thresholds)
}
