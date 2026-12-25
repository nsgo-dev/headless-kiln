package climesh

import (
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

// MeshoptUnused warns that file, asked for with -meshopt or -meshopt-khr, came out without the extension, or returns nil when rep says it has it.
func MeshoptUnused(file string, rep scenecore2.MeshoptReport) []diag.Diagnostic {
	if rep.Extension != "" {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning,
		Code:     diag.CodeMeshoptUnused,
		Stage:    diag.StageExport,
		File:     file,
		Message:  "meshopt compressed nothing: the extension would add at least as many bytes as it saves, so the file is written without it",
		Fix:      "leave out -meshopt and -meshopt-khr for a model this small",
	}}
}
