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

// LoadLODInput is LoadMeshInput, or with variants LoadMeshInputVariants, for a command that writes every level of its input's LOD chains, such as kiln glbopt and kiln atlas. NSGo Game loads the chains, MSFT_lod alternates or <node>_LOD<n> nodes, as Part.LODs, and the meshes below a level, such as the face decals of a coarser body, as drawables of that level alone (Drawable.LODLevel). It returns the chains, whose layout ExportOptions.LODFormat keeps (GLBLODChains.Format), and warns of what NSGo Game leaves out of them. The import sidecar beside a .glb with a chain of its own loads without its lods, which would replace the levels of the file. glb, when not nil, is loaded in place of the bytes of the .glb at path.
func LoadLODInput(path string, glb []byte, variants bool) (*sceneclothedit1.Scene, []diag.Diagnostic, scenelod.GLBLODChains, error) {
	sc, ds, err := loadWithoutSidecarLODs(path, glb, variants)
	if glb == nil && (sc == nil || sc.Built == nil || scenelod.PartLODChains(sc.Built).Levels < 2) {
		sc, ds, err = loadMeshInput(path, scenecore2.LoadOptions{MaterialVariants: variants})
	}
	if sc == nil || sc.Built == nil {
		return sc, ds, scenelod.GLBLODChains{}, err
	}
	for _, p := range scenelod.LODProblems(sc.Built) {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeLODSkipped,
			Stage:    diag.StageMesh,
			File:     path,
			Message:  p,
			Fix:      "generate the LODs again from the finest level, with kiln lodgen or kiln mesh -lods",
		})
	}
	return sc, ds, scenelod.PartLODChains(sc.Built), err
}

// LoadGLBAt is LoadMeshInput for glb, the bytes of a .glb a command has changed, as if they lay at path, with the import sidecar of path without its lods, which are those of the file it is beside.
func LoadGLBAt(path string, glb []byte) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	return FinestLevels(loadWithoutSidecarLODs(path, glb, false))
}

// loadWithoutSidecarLODs loads the .glb at path, or glb in its place, as LoadMeshInput does, but without the lods of its import sidecar. It returns nil when glb is nil and path is no .glb or has no such sidecar.
func loadWithoutSidecarLODs(path string, glb []byte, variants bool) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	if glb == nil && !strings.EqualFold(filepath.Ext(path), ".glb") {
		return nil, nil, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	files := map[string][]byte{}
	if glb != nil {
		files[name] = glb
	}
	if f, err := importsidecar.Read(abs); err == nil && f != nil && f.Model != nil && len(f.Model.LODs) > 0 {
		f.Model.LODs = nil
		if enc, err := importsettings.Encode(f); err == nil {
			files[name+importsettings.Suffix] = enc
		}
	}
	if len(files) == 0 {
		return nil, nil, nil
	}
	stem := clicore.SanitizeFilePart(strings.TrimSuffix(name, filepath.Ext(name)))
	wrapper := filepath.Join(dir, "_kiln_mesh_wrapper.scene.yaml")
	fsys := scenelod.ReplaceFS(os.DirFS(dir), files)
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(stem, stem, name), scenecore2.LoadOptions{FS: fsys, MaterialVariants: variants})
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
