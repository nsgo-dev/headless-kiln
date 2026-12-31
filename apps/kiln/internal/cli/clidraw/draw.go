package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

var DrawCommand = &cliassemble2.Command{
	Name:    "draw",
	Args:    "<file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | scene.yaml | model" + clicore.ModelArgExts + ">",
	Summary: "Write a dimensioned SVG or PNG engineering drawing of a part or assembly: third-angle front, top and right views with hidden lines dashed, overall, step and hole pitch dimensions, callouts of bores, counterbores, countersinks, bosses and radii, and a title block",
	Define:  defineDraw,
}

// drawResult is the JSON document kiln draw -json writes.
type DrawResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Units string `json:"units,omitempty"`
	draw.Result
}

func defineDraw(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, units, name, isolateStr, hideStr string
		iso, asJSON                           bool
	)
	fs.StringVar(&out, "o", "", "output .svg or .png `file` (default out/<name>.svg)")
	fs.BoolVar(&iso, "iso", false, "add an isometric view, visible edges only")
	fs.StringVar(&units, "units", "", "drawing `units`: mm, cm, in or m (default: a CAD file's declared units, else m)")
	fs.StringVar(&name, "name", "", "`name` in the title block (default: the file's name)")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to draw alone")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to leave out")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	params := clicore.DefineParam(fs)
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("draw takes one file, got %d arguments", len(args))
		}
		path := args[0]
		if err := clibakemaps.RequireModelVars(clicore.ModelVars{Params: *params}, path); err != nil {
			return err
		}
		unitName, metres, err := clicore.ModelUnits(path)
		if err != nil {
			return err
		}
		if units != "" {
			s, ok := cadcore.UnitScale(units)
			if !ok {
				return clicore.Usagef("-units must be mm, cm, in or m, got %q", units)
			}
			unitName, metres = strings.ToLower(strings.TrimSpace(units)), s
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		stem := drawStem(path)
		if name == "" {
			name = stem
		}
		if out == "" {
			out = filepath.Join("out", stem+".svg")
		}
		png := strings.EqualFold(filepath.Ext(out), ".png")
		if !png && !strings.EqualFold(filepath.Ext(out), ".svg") {
			return clicore.Usagef("-o %q must end with .svg or .png", out)
		}
		sc, ds, err := loadDrawInput(path, *params)
		if err != nil {
			return err
		}
		doc := DrawResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "draw", Diagnostics: ds}, Input: path, Units: unitName}
		if sc == nil || diag.HasErrors(ds) {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		restore, err := scenecore6.ApplyVisibility(sc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restore()
		inputs := clicore.FeatureInputs(sc, metres)
		var all [][3]cadcore.Vec3
		for _, in := range inputs {
			all = append(all, in.Tris...)
		}
		mesh := features.Weld(all)
		if len(mesh.Tris) == 0 {
			doc.Error = "nothing to draw: no visible object has triangles"
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		rep := features.Analyze(unitName, inputs)
		doc.Result = draw.Drawing(mesh, rep.Parts, draw.Options{Name: name, Units: unitName, Iso: iso})
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if png {
			img, err := draw.Image(doc.SVG)
			if err != nil {
				return err
			}
			if err := mediaexr.WritePNG(out, img); err != nil {
				return err
			}
		} else if err := mediaexr.WriteFile(out, doc.SVG); err != nil {
			return err
		}
		doc.File = out
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (scale %s, %s)\n", out, doc.Scale, unitName)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// loadDrawInput builds any file kiln draws into a scene of its geometry. The scene is nil when a diagnostic is an error.
func loadDrawInput(path string, params clicore.ParamFlag) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	if clicore.IsCADFile(path) {
		// The rounded edges a file's edges entry adds are no sizes of the part, and break up the bores and corners that are.
		sc, _, ds, err := clicore.CompileCADFile(path, clicore.CadOverrides{Values: params, BareEdges: true})
		return sc, ds, err
	}
	if clispatial.IsModelFile(path) {
		sc, ds, _, err := clispatial.LoadModelFile(path, clicore.ModelVars{Params: params})
		return sc, ds, err
	}
	if scenefbx.IsScene2DFile(path) {
		return nil, nil, clicore.Usagef("%s is a 2D scene; kiln draw takes 3D scenes and models", path)
	}
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return nil, ds, err
	}
	if sc == nil || sc.Built == nil {
		return nil, ds, nil
	}
	return sc, ds, nil
}

// drawStem is the file's name without its directory, extension and kiln kind suffix: bracket.cad.yaml gives bracket.
func drawStem(path string) string {
	b := filepath.Base(path)
	b = strings.TrimSuffix(b, filepath.Ext(b))
	for _, kind := range []string{".cad", ".sculpt", ".assembly", ".scene"} {
		if s, ok := strings.CutSuffix(b, kind); ok && s != "" {
			return s
		}
	}
	return b
}
