package cliassemble2

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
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
			src   clibakemaps.ReferenceSource
			views []clibakemaps.ReferenceView
			ds    []diag.Diagnostic
		)
		if !useDirect {
			var err error
			src, views, ds, err = clibakemaps.LoadReference(refPath)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if views == nil || diag.HasErrors(doc.Diagnostics) {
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

		// The model in colour, built once and only when something asks for it.
		var paintDs []diag.Diagnostic
		paint := sync.OnceValues(func() (sc *sceneclothedit1.Scene, err error) {
			sc, paintDs, err = paintedModel(inPath, target, params)
			return sc, err
		})
		if useDirect {
			bounds := m.Bounds()
			if isSculpt {
				// The field's own bounds are the box it is sampled in, wider than its surface, and the scale of a bare image hangs on them.
				if sc, err := paint(); err == nil && sc != nil {
					if b, ok, err := scenecore8.TargetBounds(sc.Built, ""); err == nil && ok {
						bounds = b
					}
				}
			}
			views, ds = direct.LoadViews(bounds)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(doc.Diagnostics) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		src.Direct, src.Subject = useDirect, "the model"
		if target != "" {
			src.Subject = fmt.Sprintf("%q", target)
		}
		src.WholeScene = target == "" && !isSculpt && !isCAD && !isAssembly && !isModel
		if isSculpt || isCAD || isAssembly {
			src.Paint = func() (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
				sc, err := paint()
				return sc, paintDs, err
			}
		}
		cmps, ds, err := clibakemaps.CompareReference(m, views, src)
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		tiles := make([]*image.RGBA, 0, 2*len(views))
		labels := make([]string, 0, len(views))
		for _, c := range cmps {
			doc.Views = append(doc.Views, c.View)
			tiles = append(tiles, mediacore.DrawSilhouetteOverlay(c.Reference.Img, c.Reference.Rect, c.Mask, c.Reference.Mask, c.Masks))
			labels = append(labels, fmt.Sprintf("%s IOU %.2f", strings.ToUpper(c.View.View), c.Masks.IoU))
			if cc := c.View.Colors; cc != nil {
				tiles = append(tiles, cc.Overlay)
				labels = append(labels, fmt.Sprintf("%s COLOURS %.0f%%", strings.ToUpper(c.View.View), cc.Agree*100))
			}
		}
		if suggest {
			sm := m.(*clibakemaps.SculptModel)
			sg := clibakemaps.SuggestVary(sm.Doc, sm.Data, doc.Views, clibakemaps.FitMaxParams)
			doc.Suggest = &sg
		}
		cols := min(3, len(tiles))
		if len(tiles) > len(cmps) {
			// A view and its colours side by side.
			cols = min(4, len(tiles))
		}
		sheet := mediacore.LabeledSheet(clibakemaps.PadTiles(tiles), labels, cols)
		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File = out
		doc.NoReference = clibakemaps.UnseenSides(views)
		doc.PixelSHA256 = renderanime.PixelHash(sheet)
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
			for _, v := range doc.Views {
				fmt.Fprintln(a.Stdout, clibakemaps.CompareLine(v))
				for _, l := range clibakemaps.ColorLines(v) {
					fmt.Fprintln(a.Stdout, l)
				}
			}
			if len(doc.NoReference) > 0 {
				fmt.Fprintf(a.Stdout, "not compared, for the reference does not show it: %s\n", strings.Join(doc.NoReference, ", "))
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

// paintedModel builds the sculpt, CAD model or assembly at path at draft quality in its own space, for its colours. It is nil when target, which names a part of it, has no object of its own there.
func paintedModel(path, target string, params clicore.ParamFlag) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	res, err := authorglb.Build(context.Background(), path, authorbuild.BuildOptions{Quality: authorbuild.QualityDraft, StudioLighting: true, NoCenter: true, NoGround: true, Params: params})
	if errors.Is(err, scenecore2.ErrNotBuilt) {
		return nil, res.Diagnostics, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if diag.HasErrors(res.Diagnostics) {
		return nil, res.Diagnostics, nil
	}
	if target != "" {
		if _, err := scenecore6.ApplyVisibility(res.Scene.Built, []string{target}, nil); err != nil {
			return nil, nil, nil
		}
	}
	return res.Scene, nil, nil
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
