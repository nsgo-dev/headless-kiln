package clicore

import (
	"fmt"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func IsAssemblyFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".assembly.yaml") || strings.HasSuffix(l, ".assembly.yml")
}

// sculptPartVars are the params and seed the i-th part of the assembly at asmPath, a sculpt part, builds its file with: the part's params, and the assembly's seed when it sets one.
func SculptPartVars(asmPath string, i int, part sceneassembly.AssemblyPart, seed *int64) scenecore3.Vars {
	return scenecore3.Vars{Params: part.Params, Seed: seed, File: asmPath, Field: fmt.Sprintf("parts[%d].params", i)}
}

// locateFields places the diagnostics of ds about file that name a field but no line on that field's line in raw, file's content.
func LocateFields(file string, raw []byte, ds []diag.Diagnostic) {
	for i := range ds {
		if d := &ds[i]; d.File == file && d.Line == 0 && d.Field != "" {
			d.Line, d.Column = loaderr.FindField(raw, d.Field)
		}
	}
}

// loadAssemblySculpt builds the sculpt file srcPath with o as kiln sculpt does, so the part keeps the file's triangles budget, its baked maps, its skin and its shapes as morph targets. It returns a nil build without an error when a diagnostic is an error.
func LoadAssemblySculpt(srcPath string, o SculptOptions) (*SculptBuild, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, nil, err
	}
	var doc SculptResult
	b, err := BuildSculpt(srcPath, raw, o, &doc)
	return b, doc.Diagnostics, err
}

func LoadAssemblyCAD(srcPath string, ov CadOverrides) (*sceneclothedit1.Scene, map[*scenemodel.Drawable]scenecore.DrawableSurfaces, []diag.Diagnostic, error) {
	sc, asm, ds, err := CompileCADFile(srcPath, ov)
	if sc == nil || err != nil {
		return sc, nil, ds, err
	}
	sc, _, surfaces := BuildCADSceneNamed(asm)
	return sc, surfaces, append(ds, asm.MotionLost(srcPath)...), nil
}
