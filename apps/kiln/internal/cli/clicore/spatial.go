package clicore

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// contactPair is one pair of objects: its state, the exact clearance between their meshes (0 when they intersect) and the nearest point of each.
type ContactPair struct {
	PartA       string               `json:"partA"`
	PartB       string               `json:"partB"`
	State       cadcore.ContactState `json:"state"`
	Clearance   float64              `json:"clearance"`
	PointA      scenecore2.Vec       `json:"pointA"`
	PointB      scenecore2.Vec       `json:"pointB"`
	Penetration float64              `json:"penetration,omitempty"`
	// query keeps the unrounded measurement for the check diagnostics.
	Query cadcore.PairQuery `json:"-" yaml:"-" xml:"-"`
}

// wallInfo is one object's wall thickness: the thinnest sample and where it starts, the 5th percentile, the median, how many rays found the far side of a wall and, with -min-wall, how many of them were thinner.
type WallInfo struct {
	Min     float64                     `json:"min"`
	P05     float64                     `json:"p05"`
	Median  float64                     `json:"median"`
	Samples int                         `json:"samples"`
	Thin    int                         `json:"thin,omitempty"`
	MinAt   scenecore2.Vec              `json:"minAt"`
	Report  cadcore.WallThicknessReport `json:"-" yaml:"-" xml:"-"`
}

// compileCADFile parses and compiles a *.cad.yaml file into a scene with one object per part. The scene is nil when a diagnostic is an error.
func CompileCADFile(path string, ov CadOverrides) (*sceneclothedit1.Scene, *cadcompile.CompiledAssembly, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	parsed, ds := cadcore.Parse(path, raw)
	if diag.HasErrors(ds) {
		return nil, nil, ds, nil
	}
	if ods := ov.Apply(parsed, path); len(ods) > 0 {
		return nil, nil, append(ds, ods...), nil
	}
	if parsed.Name == "" {
		parsed.Name = SanitizeFilePart(CadStem(path))
	}
	asm, compDiags := CompileCAD(parsed)
	ds = append(append(ds, compDiags...), formspec.AngleUnits(path, raw, "cad")...)
	if diag.HasErrors(ds) {
		return nil, nil, ds, nil
	}
	return buildCADScene(asm), asm, ds, nil
}

// compiledSculpt is a *.sculpt.yaml file built as kiln check and inspect measure it: its surface, unpainted, with what kiln sculpt's findings read.
type CompiledSculpt struct {
	Sc         *sceneclothedit1.Scene       `json:"-" yaml:"-" xml:"-"`
	Field      *sceneclothedit2.SculptField `json:"-" yaml:"-" xml:"-"`
	Raw        []byte                       `json:"-" yaml:"-" xml:"-"`
	Shells     []scenesculpt.SculptShellInfo
	Extraction scenesculpt.SculptExtraction `json:"-" yaml:"-" xml:"-"`
	// Shapes are the file's morph targets, compiled but not yet applied to the surface.
	Shapes []*scenestable.SculptShapeField `json:"-" yaml:"-" xml:"-"`
}

// compileSculptFile parses and compiles a *.sculpt.yaml file with vars and extracts its surface, unpainted, into a scene. The result is nil when a diagnostic is an error.
func CompileSculptFile(path string, vars scenecore3.Vars) (*CompiledSculpt, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	sdoc, ds := sceneparams.ParseSculptVars(path, raw, vars)
	if diag.HasErrors(ds) {
		return nil, ds, nil
	}
	if sdoc.Name == "" {
		sdoc.Name = SanitizeFilePart(SculptStem(path))
	}
	field, err := sceneclothedit2.CompileSculpt(sdoc, 0)
	if err != nil {
		return nil, sceneclothedit2.SculptErrorDiagnostics(context.Background(), path, raw, sdoc, 0, err), nil
	}
	shapes, err := scenestable.CompileSculptShapes(sdoc, 0, field)
	if err != nil {
		return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
	}
	cs := &CompiledSculpt{Field: field, Raw: raw, Shapes: shapes}
	if field.HasShells() {
		var surf scenesculpt.SculptSurfaces
		if cs.Sc, surf, err = scenefloristry.BuildSculptShellScene(sdoc.Name, field, scenesculpt.SculptSurfaceOptions{}); err != nil {
			return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
		}
		cs.Shells, cs.Extraction = surf.Shells, surf.Extraction
	} else {
		mesh, _, ext, err := field.PolygonizeStats()
		if err != nil {
			return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
		}
		cs.Sc, cs.Extraction = sceneclothedit2.WrapSculptAsScene(sdoc.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}}), ext
	}
	return cs, ds, nil
}

func CadStem(path string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".yaml"), ".yml"), ".cad")
}

func SculptStem(path string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".yaml"), ".yml"), ".sculpt")
}
