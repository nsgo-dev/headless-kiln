package cliassemble2

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// compareCommand compares a model's silhouettes with reference images framed by the reference's own scale and anchor, or seen through its own perspective camera.
var CompareCommand = &Command{
	Name:    "compare",
	Args:    "<scene.yaml | file.sculpt.yaml | file.cad.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + "> [file.reference.yaml]",
	Summary: "Compare a model's silhouettes with reference images, orthographic at the reference's own scale or through its solved perspective camera: IoU, extents and over/under regions attributed to parts",
	Define:  defineCompare,
}

func defineCompare(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		out     string
		target  string
		suggest bool
		asJSON  bool
		direct  clibakemaps.DirectRefFlags
	)
	fs.StringVar(&out, "o", "", "output overlay sheet PNG `file` (default out/<input name>-compare.png)")
	fs.StringVar(&target, "target", "", "compare only this object or part `id` and its descendants (scenes, CAD, assemblies and models); use it when a scene has a ground or backdrop")
	fs.BoolVar(&suggest, "suggest", false, "for a sculpt, derive the kiln fit -vary flags that can close the regions: each region's primitive's position and size along the region's direction, with a DELTA of 1.5 times its depth")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	direct.Register(fs)
	var params clicore.ParamFlag
	fs.Var(&params, "param", clicore.CadParamUsage)
	return func(args []string) error {
		if err := direct.Validate(); err != nil {
			return err
		}
		useDirect := direct.Any()
		var inPath, refPath string
		switch {
		case useDirect:
			if len(args) != 1 {
				return clicore.Usagef("compare with -ref-* flags takes one input file, got %d arguments", len(args))
			}
			inPath = args[0]
		case len(args) == 2:
			inPath, refPath = args[0], args[1]
		default:
			return clicore.Usagef("compare takes an input file and a *.reference.yaml file (or one input file with -ref-front/-ref-side/... flags), got %d arguments", len(args))
		}
		lower := strings.ToLower(inPath)
		isSculpt := clicore.IsSculptPath(inPath)
		isCAD := clicore.IsCADFile(inPath)
		isAssembly := clicore.IsAssemblyFile(inPath)
		isModel := clicore.IsStandaloneModelPath(inPath)
		if strings.HasSuffix(lower, ".reference.yaml") || strings.HasSuffix(lower, ".reference.yml") {
			return clicore.Usagef("%q is a reference file: pass the model, scene, CAD, assembly or sculpt file first and the reference second", inPath)
		}
		if err := clicore.RequireCADForParams(params, inPath); err != nil {
			return err
		}
		if isSculpt && target != "" {
			return clicore.Usagef("-target picks a scene object; a sculpt is compared whole")
		}
		if suggest && !isSculpt {
			return clicore.Usagef("-suggest derives kiln fit flags from the sculpt primitives compare attributes regions to; a scene, CAD model, assembly or asset has none, so name a CAD model's params with kiln fit -vary")
		}
		if out == "" {
			out = filepath.Join("out", clibakemaps.CompareStem(inPath)+"-compare.png")
		}
		doc := clibakemaps.CompareResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "compare"},
			Input:      inPath,
			Reference:  refPath,
			GOARCH:     runtime.GOARCH,
			Views:      []clibakemaps.CompareView{},
		}

		var (
			refData []byte
			views   []clibakemaps.ReferenceView
			ds      []diag.Diagnostic
		)
		if !useDirect {
			var err error
			refData, err = os.ReadFile(refPath)
			if err != nil {
				return err
			}
			var refDoc *scenecore6.ReferenceDoc
			refDoc, ds = sceneparams.ParseReference(refPath, refData)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if refDoc == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			views, ds = clibakemaps.LoadReferenceViews(refPath, refData, refDoc)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(doc.Diagnostics) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		var (
			m   clibakemaps.CompareModel
			err error
		)
		switch {
		case isSculpt:
			m, ds, err = clibakemaps.LoadSculptModel(inPath)
		case isCAD:
			m, ds, err = clibakemaps.LoadCADModel(inPath, target, params)
		case isAssembly:
			m, ds, err = clibakemaps.LoadAssemblyCompareModel(inPath, target)
		case isModel:
			m, ds, err = clibakemaps.LoadStandaloneCompareModel(inPath, target)
		default:
			m, ds, err = loadSceneModel(inPath, target)
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil {
			return err
		}
		if m == nil || diag.HasErrors(doc.Diagnostics) {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		defer m.Close()

		if useDirect {
			views, ds = direct.LoadViews(m.Bounds())
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(doc.Diagnostics) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		tiles := make([]*image.RGBA, 0, len(views))
		labels := make([]string, 0, len(views))
		for _, rv := range views {
			w, h := rv.Rect.Dx(), rv.Rect.Dy()
			cam, err := rv.FullCamera(m.Bounds())
			if err != nil {
				return err
			}
			mask, err := m.Silhouette(cam, w, h)
			if err != nil {
				return err
			}
			diagFile := refPath
			field := fmt.Sprintf("views[%d]", rv.Index)
			imgField := field + ".image"
			if useDirect {
				diagFile = rv.Spec.Image
				field = "ref-" + rv.Spec.View
				imgField = field
			}
			share := float64(rv.Mask.Count()) / float64(w*h)
			if share < clibakemaps.CompareMaskMin || share > clibakemaps.CompareMaskMax {
				var line, col int
				if !useDirect {
					line, col = loaderr.FindField(refData, imgField)
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeReferenceMask, Stage: diag.StageCompare, File: diagFile, Line: line, Column: col, Field: imgField,
					Message: fmt.Sprintf("the %s reference's silhouette covers %.1f%% of its rectangle, so the background was probably not separated from the subject", rv.Spec.View, share*100),
					Fix:     "give the image an alpha channel, set background to the colour around the subject, or close the subject's outline so the background fill cannot leak inside",
				})
			}
			if empty := mask.Count() == 0; empty || mask.TouchesBorder() {
				var line, col int
				if !useDirect {
					line, col = loaderr.FindField(refData, field)
				}
				what := "the model"
				if target != "" {
					what = fmt.Sprintf("%q", target)
				}
				msg := fmt.Sprintf("%s reaches the edge of the %s view, so its area and extent are cut off there", what, rv.Spec.View)
				fix := "widen rect or lower metresPerPixel so the whole model fits, or check the anchor"
				if rv.Spec.Camera != nil {
					fix = "check the camera: solve it again with kiln reference -perspective, from lines along the model's own axes and a scale in metres"
				}
				if empty {
					msg = fmt.Sprintf("none of %s falls inside the %s view, so nothing was compared", what, rv.Spec.View)
					fix = "check that anchor.pixel is inside the rectangle (it counts from rect's top-left corner), that anchor.point lies on the model, and that metresPerPixel is metres, not millimetres or centimetres"
					if rv.Spec.Camera != nil {
						fix = "check that the camera faces the model: its solve origin must be a point of the model, its scale in metres, and its lines along the model's own axes"
					}
				}
				if target == "" && !isSculpt && !isCAD && !isAssembly && !isModel {
					fix += "; pass -target with the subject's id when the scene has a ground or backdrop"
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeReferenceClipped, Stage: diag.StageCompare, File: diagFile, Line: line, Column: col, Field: field,
					Message: msg,
					Fix:     fix,
				})
			}
			c, v := clibakemaps.CompareView1(m, rv, cam, mask)
			doc.Views = append(doc.Views, v)
			tiles = append(tiles, mediacore.DrawSilhouetteOverlay(rv.Img, rv.Rect, mask, rv.Mask, c))
			labels = append(labels, fmt.Sprintf("%s IOU %.2f", strings.ToUpper(rv.Spec.View), c.IoU))
		}
		if suggest {
			sm := m.(*clibakemaps.SculptModel)
			sg := clibakemaps.SuggestVary(sm.Doc, sm.Data, doc.Views, clibakemaps.FitMaxParams)
			doc.Suggest = &sg
		}
		sheet := mediacore.LabeledSheet(clibakemaps.PadTiles(tiles), labels, min(3, len(tiles)))
		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File = out
		doc.PixelSHA256 = renderanime.PixelHash(sheet)
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
			for _, v := range doc.Views {
				fmt.Fprintln(a.Stdout, clibakemaps.CompareLine(v))
			}
			if doc.Suggest != nil && len(doc.Suggest.Vary) > 0 {
				refArgs := []string{"-ref", refPath}
				if useDirect {
					refArgs = direct.Args()
				}
				fmt.Fprintln(a.Stdout, clibakemaps.FitCommandLine(inPath, refArgs, doc.Suggest.Vary))
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func loadSceneModel(path, target string) (clibakemaps.CompareModel, []diag.Diagnostic, error) {
	in, err := LoadRenderInputs(path, &clicore.Common{Size: clicore.Size{W: 960, H: 540}, Fps: 30})
	if err != nil {
		return nil, nil, err
	}
	if diag.HasErrors(in.Ds) {
		return nil, in.Ds, nil
	}
	restore := func() {}
	if target != "" {
		if restore, err = scenecore6.ApplyVisibility(in.Sc.Built, []string{target}, nil); err != nil {
			return nil, in.Ds, clicore.Usagef("-target: %v", err)
		}
	}
	box, ok, err := scenecore8.TargetBounds(in.Sc.Built, target)
	if err != nil {
		restore()
		return nil, in.Ds, clicore.Usagef("-target: %v", err)
	}
	if !ok {
		restore()
		return nil, append(in.Ds, climesh.EmptyRenderDiag(path, nil, renderlookdev.Stats{})), nil
	}
	return &clibakemaps.SceneModel{Sc: in.Sc, Box: box, Ids: clibakemaps.ObjectIDColors(in.Sc.Built), Restore: restore}, in.Ds, nil
}
