package climesh

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

type GlboptResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	// ImportSidecar is the import sidecar written beside File with the thresholds of the LOD chain the input holds.
	ImportSidecar string `json:"importSidecar,omitempty"`
	authorglb.GLBOptReport
	Textures *TextureReport `json:"textures,omitempty"`
	// Meshopt reports the buffer views -meshopt or -meshopt-khr compressed.
	Meshopt *scenecore2.MeshoptReport `json:"meshopt,omitempty"`
}

// carryVariants writes the KHR_materials_variants of the .glb or .gltf at in into out, a GLB re-exported from it, adding a warning to ds for each variant or mapping that cannot follow.
func CarryVariants(in string, out []byte, ds *[]diag.Diagnostic) ([]byte, error) {
	if ext := strings.ToLower(filepath.Ext(in)); ext != ".glb" && ext != ".gltf" {
		return out, nil
	}
	data, err := os.ReadFile(in)
	if err != nil {
		return nil, err
	}
	carry, warns, err := authorbuild.CaptureGLBVariants(data)
	if err != nil {
		return nil, err
	}
	out, more, err := carry.Apply(out)
	if err != nil {
		return nil, err
	}
	for _, w := range append(warns, more...) {
		*ds = append(*ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, Stage: diag.StageMesh, File: in, Message: w})
	}
	return out, nil
}
