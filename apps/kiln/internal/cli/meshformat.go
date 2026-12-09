package cli

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// meshFormatExts lists the mesh output extensions, for flag help and usage errors.
const meshFormatExts = ".glb, .obj, .stl, .3mf or .step"

// meshFormat returns the mesh format the extension of path names: glb, obj, stl, 3mf or step (from .step or .stp).
func meshFormat(path string) (string, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".glb":
		return "glb", true
	case ".obj":
		return "obj", true
	case ".stl":
		return "stl", true
	case ".3mf":
		return "3mf", true
	case ".step", ".stp":
		return "step", true
	}
	return "", false
}

// encodeMeshFile encodes the visible meshes of b to format, any mesh format but glb, which each command writes its own way, and returns the bytes and triangle count. A 3mf or step output reports each object that is not a closed manifold solid as an export-not-solid diagnostic: a warning for 3mf, which is still written, and an error for step, which returns no bytes. file is the source the diagnostics name.
func encodeMeshFile(b *scenemodel.Built, format, file string, opts scene.SolidOptions) ([]byte, int, []diag.Diagnostic, error) {
	notSolid := func(severity string, is scene.SolidIssue) diag.Diagnostic {
		fix := "close the mesh, or write .glb, .obj, .stl or .3mf, which take open meshes"
		if severity == diag.Warning {
			fix = "close the mesh so the slicer does not have to repair it"
		}
		return diag.Diagnostic{
			Severity: severity,
			Code:     diag.CodeExportNotSolid,
			Stage:    diag.StageExport,
			File:     file,
			Object:   is.Object,
			Message:  is.String(),
			Fix:      fix,
		}
	}
	switch format {
	case "obj":
		data, tris, err := scene.EncodeOBJ(b)
		return data, tris, nil, err
	case "stl":
		data, tris, err := scene.EncodeSTL(b)
		return data, tris, nil, err
	case "3mf":
		data, tris, issues, err := scene.Encode3MF(b, opts)
		var ds []diag.Diagnostic
		for _, is := range issues {
			ds = append(ds, notSolid(diag.Warning, is))
		}
		return data, tris, ds, err
	case "step":
		data, tris, err := scene.EncodeSTEP(b, opts)
		if nse, ok := errors.AsType[*scene.NotSolidError](err); ok {
			var ds []diag.Diagnostic
			for _, is := range nse.Issues {
				ds = append(ds, notSolid(diag.Error, is))
			}
			return nil, 0, ds, nil
		}
		return data, tris, nil, err
	}
	return nil, 0, nil, errors.New("unsupported mesh format " + format)
}
