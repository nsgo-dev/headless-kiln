package cliassemble2

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// fitCommand moves chosen numbers of a sculpt or CAD file, within bounds, until its silhouettes match reference images.
var FitCommand = &Command{
	Name:    "fit",
	OutExts: []string{".sculpt.yaml", ".cad.yaml"},
	Args:    "<file.sculpt.yaml | file.cad.yaml>",
	Summary: "Fit chosen numbers of a sculpt or CAD file to the silhouettes of reference images by a deterministic bounded search, and write them back into a copy of the file",
	Define:  defineFit,
}

func defineFit(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		refPath  string
		vary     clibakemaps.VaryList
		out      string
		size     int
		maxEvals int
		auto     bool
		asJSON   bool
		direct   clibakemaps.DirectRefFlags
	)
	fs.StringVar(&refPath, "ref", "", "reference `file` (*.reference.yaml) whose views the model is fitted to (alternative to direct -ref-* flags)")
	fs.Var(&vary, "vary", "number to fit, as `PATH:DELTA`: a sculpt field path (primitives[3].pos:0.05) or CAD parameter/field (params.width:10, width:10, parts[0].height:5); repeatable, at most 64 numbers in all, and at least one unless -auto is given (sculpts)")
	fs.StringVar(&out, "o", "", "output `file` (default out/<name>.fit.sculpt.yaml or out/<name>.fit.cad.yaml); it may be the input, which is then rewritten")
	fs.IntVar(&size, "size", clibakemaps.FitDefaultSize, "longest side in `pixels` (32-512) of the masks the search compares; the reference is downsampled to it")
	fs.IntVar(&maxEvals, "max-evals", clibakemaps.FitDefaultEvals, "most `evaluations` (1-20000) the search may make, its only bound besides convergence")
	fs.BoolVar(&auto, "auto", false, "for a sculpt, also vary what kiln compare -suggest derives from the regions where the silhouettes disagree, besides any -vary")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	direct.Register(fs)
	return func(args []string) error {
		start := time.Now()
		if err := direct.Validate(); err != nil {
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("fit takes one sculpt or CAD file, got %d arguments", len(args))
		}
		inPath := args[0]
		isSculpt := clicore.IsSculptPath(inPath)
		isCAD := clicore.IsCADFile(inPath)
		if !isSculpt && !isCAD {
			return clicore.Usagef("%q is not a sculpt file or CAD file: kiln fit reads *.sculpt.yaml or *.cad.yaml", inPath)
		}
		useDirect := direct.Any()
		if refPath != "" && useDirect {
			return clicore.Usagef("pass either -ref <file.reference.yaml> or direct -ref-* flags, not both")
		}
		if refPath == "" && !useDirect {
			return clicore.Usagef("-ref is required (or pass at least one direct -ref-front/-ref-side/... image flag)")
		}
		if auto && !isSculpt {
			return clicore.Usagef("-auto derives -vary flags from the sculpt primitives kiln compare attributes regions to; a CAD model's parameters are not tied to regions, so name them with -vary")
		}
		if len(vary) == 0 && !auto {
			if isCAD {
				return clicore.Usagef("-vary is required: name at least one parameter to fit, such as -vary params.width:10")
			}
			return clicore.Usagef("-vary or -auto is required: name at least one number to fit, such as -vary primitives[0].pos:0.05")
		}
		if size < clibakemaps.FitMinSize || size > clibakemaps.FitMaxSize {
			return clicore.Usagef("-size must be between %d and %d, got %d", clibakemaps.FitMinSize, clibakemaps.FitMaxSize, size)
		}
		if maxEvals < 1 || maxEvals > clibakemaps.FitMaxEvals {
			return clicore.Usagef("-max-evals must be between 1 and %d, got %d", clibakemaps.FitMaxEvals, maxEvals)
		}
		if out == "" {
			if isCAD {
				out = filepath.Join("out", strings.TrimSuffix(clicore.SceneBase(inPath), ".cad")+".fit.cad.yaml")
			} else {
				out = filepath.Join("out", strings.TrimSuffix(clicore.SceneBase(inPath), ".sculpt")+".fit.sculpt.yaml")
			}
		}
		if isSculpt && !clicore.IsSculptPath(out) {
			return clicore.Usagef("-o %q must end in .sculpt.yaml so kiln reads it as a sculpt", out)
		}
		if isCAD && !clicore.IsCADFile(out) {
			return clicore.Usagef("-o %q must end in .cad.yaml so kiln reads it as a CAD file", out)
		}

		doc := clibakemaps.FitResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "fit"},
			Input:      inPath,
			Reference:  refPath,
			GOARCH:     runtime.GOARCH,
			Size:       size,
			MaxEvals:   maxEvals,
			Views:      []clibakemaps.FitView{},
			Params:     []clibakemaps.FitParam{},
		}

		data, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		var (
			meta      []clibakemaps.FitParamMeta
			v0        []float64
			deltas    []float64
			unitScale = 1.0
			initBox   math3d.AABB
			cadAsm    *cadcompile.CompiledAssembly
			minSize   = scenesculpt.SculptFitMinSize
			// backend constructors delayed until targets are ready
			sculptDoc    *scenesculpt.SculptDoc
			sculptParams []scenesculpt.SculptParam
			cadDoc       *cadcore.Doc
			cadParams    []cadcompile.CADParam
			views        []clibakemaps.ReferenceView
			viewsLoaded  bool
		)
		// loadViews reads the reference views, framed for a model of bounds box when they are direct -ref-* images; stop reports errors the caller finishes with.
		loadViews := func(box math3d.AABB) (stop bool, err error) {
			viewsLoaded = true
			if useDirect {
				var ds []diag.Diagnostic
				views, ds = direct.LoadViews(box)
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				return diag.HasErrors(doc.Diagnostics), nil
			}
			refData, err := os.ReadFile(refPath)
			if err != nil {
				return false, err
			}
			refDoc, ds := sceneparams.ParseReference(refPath, refData)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if refDoc == nil {
				return true, nil
			}
			views, ds = clibakemaps.LoadReferenceViews(refPath, refData, refDoc)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			return diag.HasErrors(doc.Diagnostics), nil
		}

		if isSculpt {
			var ds []diag.Diagnostic
			sculptDoc, ds = sceneparams.ParseSculpt(inPath, data)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if sculptDoc == nil || diag.HasErrors(ds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			specs, err := clibakemaps.ParseFitSpecs(sculptDoc, data, vary)
			if err != nil {
				return err
			}
			field, err := sceneclothedit2.CompileSculpt(sculptDoc, 0)
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, sceneclothedit2.SculptErrorDiagnostics(context.Background(), inPath, data, sculptDoc, 0, err)...)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			initBox = field.Bounds()
			if auto {
				if stop, err := loadViews(initBox); err != nil || stop {
					if err != nil {
						return err
					}
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				if specs, err = clibakemaps.AutoFitSpecs(&doc, sculptDoc, field, data, views, specs); err != nil {
					return err
				}
			}
			var owner []int
			for si, s := range specs {
				for _, p := range s.Params {
					sculptParams = append(sculptParams, p)
					deltas = append(deltas, s.Delta)
					owner = append(owner, si)
				}
			}
			for i := range sculptParams {
				for j := range i {
					if sculptParams[i].Path == sculptParams[j].Path {
						return clicore.Usagef("%s is listed twice, by -vary %s and -vary %s", sculptParams[i].Path, specs[owner[j]].Raw, specs[owner[i]].Raw)
					}
				}
			}
			if len(sculptParams) > clibakemaps.FitMaxParams {
				return clicore.Usagef("the -vary flags name %d numbers, more than %d; fit a few parts at a time", len(sculptParams), clibakemaps.FitMaxParams)
			}
			meta = make([]clibakemaps.FitParamMeta, len(sculptParams))
			v0 = make([]float64, len(sculptParams))
			for k, p := range sculptParams {
				u := "m"
				if p.Angle {
					u = "rad"
				}
				meta[k] = clibakemaps.FitParamMeta{
					Path:     p.Path,
					Line:     p.Line,
					Col:      p.Column,
					Unit:     u,
					AngleRad: p.Angle,
					Size:     p.Size,
					RawSpec:  specs[owner[k]].Raw,
				}
				v0[k] = p.Get(sculptDoc)
			}
		} else {
			var ds []diag.Diagnostic
			cadDoc, ds = cadcore.Parse(inPath, data)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if cadDoc == nil || diag.HasErrors(ds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			specs, err := clibakemaps.ParseCADFitSpecs(cadDoc, data, vary)
			if err != nil {
				return err
			}
			var owner []int
			for si, s := range specs {
				for _, p := range s.Params {
					cadParams = append(cadParams, p)
					deltas = append(deltas, s.Delta)
					owner = append(owner, si)
				}
			}
			for i := range cadParams {
				for j := range i {
					if cadParams[i].Path == cadParams[j].Path {
						return clicore.Usagef("%s is listed twice, by -vary %s and -vary %s", cadParams[i].Path, specs[owner[j]].Raw, specs[owner[i]].Raw)
					}
				}
			}
			if len(cadParams) > clibakemaps.FitMaxParams {
				return clicore.Usagef("the -vary flags name %d numbers, more than %d; fit a few parameters at a time", len(cadParams), clibakemaps.FitMaxParams)
			}
			asm, compDiags := clicore.CompileCAD(cadDoc)
			doc.Diagnostics = append(doc.Diagnostics, compDiags...)
			if asm == nil || diag.HasErrors(compDiags) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			unitScale = asm.UnitScale
			cadUnit := asm.Units
			if cadUnit == "" {
				cadUnit = "m"
			}
			minSize = cadcompile.CADFitMinSize / unitScale
			initBox = asm.AABB()
			cadAsm = asm
			meta = make([]clibakemaps.FitParamMeta, len(cadParams))
			v0 = make([]float64, len(cadParams))
			for k, p := range cadParams {
				u := cadUnit
				if p.AngleRad {
					u = "rad"
				} else if p.AngleDeg {
					u = "deg"
				}
				meta[k] = clibakemaps.FitParamMeta{
					Path:     p.Path,
					Line:     p.Line,
					Col:      p.Column,
					Unit:     u,
					AngleRad: p.AngleRad,
					AngleDeg: p.AngleDeg,
					Size:     p.Size,
					RawSpec:  specs[owner[k]].Raw,
				}
				v0[k] = p.Get(cadDoc)
			}
		}

		if !viewsLoaded {
			if stop, err := loadViews(initBox); err != nil || stop {
				if err != nil {
					return err
				}
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		cadStands := cadAsm != nil && clibakemaps.StandsOnGround(cadAsm, float64(initBox.Min.Y), views)
		targets := make([]clibakemaps.FitTarget, 0, len(views))
		for _, rv := range views {
			t := clibakemaps.NewFitTarget(rv, size)
			if t.Area == 0 {
				return fmt.Errorf("the %s reference's silhouette is empty at -size %d, so there is nothing to fit to; check its background, or raise -size", rv.Spec.View, size)
			}
			targets = append(targets, t)
		}

		// The search's units: half a pixel of the finest view for lengths (in file units), and the angle that turns the model's extent by that much for rotations.
		px := math.Inf(1)
		for _, t := range targets {
			px = min(px, t.Mpp)
		}
		extent := float64(max(initBox.Max.X-initBox.Min.X, initBox.Max.Y-initBox.Min.Y, initBox.Max.Z-initBox.Min.Z)) / 2
		n := len(meta)
		lo, hi, minStep := make([]float64, n), make([]float64, n), make([]float64, n)
		for k, m := range meta {
			lo[k], hi[k] = v0[k]-deltas[k], v0[k]+deltas[k]
			if m.Size {
				lo[k] = max(lo[k], min(v0[k], minSize))
			}
			switch {
			case m.AngleRad:
				minStep[k] = max(clibakemaps.FitMinRot, px/2/max(extent, 1e-9))
			case m.AngleDeg:
				minStep[k] = max(0.05, (px/2/max(extent, 1e-9))*180/math.Pi)
			default:
				minStep[k] = (px / 2) / unitScale
			}
			// Every number is tried at least once, at half its DELTA, even when that is finer than the masks resolve.
			minStep[k] = min(minStep[k], deltas[k]/2)
		}

		var ev clibakemaps.FitBackend
		if isSculpt {
			ev = &clibakemaps.FitEval{File: inPath, Data: data, Doc: sculptDoc, Params: sculptParams, Targets: targets}
		} else {
			ev = &clibakemaps.CadFitEval{File: inPath, Data: data, Doc: cadDoc, Params: cadParams, Targets: targets, Stand: cadStands}
		}

		searchStart := time.Now()
		before := ev.Eval(v0)
		if !before.Ok {
			return fmt.Errorf("the %s does not compile with its own values", ev.Label())
		}
		// One progress line per sweep on stderr, so stdout keeps only the result.
		progress := func(sweep int, s clibakemaps.FitScore, steps []float64) {
			fmt.Fprintf(a.Stderr, "kiln fit: sweep %d  evals %d/%d  cost %.4f  iou %.3f  max step %s\n", sweep, ev.EvalCount(), maxEvals, s.Total, s.Iou, clibakemaps.FitStepText(meta, steps))
		}
		search := clibakemaps.FitSearch(ev, v0, before, lo, hi, deltas, minStep, maxEvals, progress)
		if secs := time.Since(searchStart).Seconds(); secs > 0 {
			doc.EvalsPerSecond = math.Round(float64(ev.EvalCount())/secs*10) / 10
		}
		// Only the numbers the search moved are rounded; the others keep their value, and so their text in the file.
		after := make([]float64, n)
		moved := false
		for k := range after {
			after[k] = v0[k]
			if search.Values[k] != v0[k] {
				after[k] = clibakemaps.RoundFit(search.Values[k])
				moved = moved || after[k] != v0[k]
			}
		}
		final := before
		if moved {
			final = ev.Eval(after)
			if !final.Ok {
				return fmt.Errorf("the %s does not compile with the rounded fitted values", ev.Label())
			}
			// Rounding can undo a gain finer than its grid; the file then keeps its own values.
			if final.Total >= before.Total {
				copy(after, v0)
				final = before
			}
		}
		doc.Evals = ev.EvalCount()
		doc.Converged = search.Converged
		doc.StopReason = "budget"
		if search.Converged {
			doc.StopReason = "converged"
		}
		doc.CostBefore, doc.CostAfter = clibakemaps.R4f(before.Total), clibakemaps.R4f(final.Total)

		iouBefore, err := ev.FullIoU(v0)
		if err != nil {
			return err
		}
		iouAfter, err := ev.FullIoU(after)
		if err != nil {
			return err
		}
		for i, t := range targets {
			doc.Views = append(doc.Views, clibakemaps.FitView{
				View: t.Rv.Spec.View, Width: t.W, Height: t.H, MetresPerPixel: clibakemaps.R4f(t.Mpp),
				IoUBefore: clibakemaps.R4f(iouBefore[i]), IoUAfter: clibakemaps.R4f(iouAfter[i]),
				CostBefore: clibakemaps.R4f(before.Views[i]), CostAfter: clibakemaps.R4f(final.Views[i]),
			})
		}

		for k, m := range meta {
			fp := clibakemaps.FitParam{
				Path: m.Path, Line: m.Line, Column: m.Col, Unit: m.Unit,
				Before: v0[k], After: after[k], Delta: clibakemaps.R4f(after[k] - v0[k]), Lo: clibakemaps.R4f(lo[k]), Hi: clibakemaps.R4f(hi[k]),
				Unobserved: search.Unobserved[k],
			}
			tol := max(minStep[k], clibakemaps.FitRound)
			lowEnd := math.Abs(after[k]-(v0[k]-deltas[k])) <= tol
			fp.AtBound = lowEnd || math.Abs(after[k]-hi[k]) <= tol
			doc.Params = append(doc.Params, fp)
			at := func(code, msg, fix string) {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageFit, File: inPath, Line: m.Line, Column: m.Col, Field: m.Path, Message: msg, Fix: fix})
			}
			switch {
			case fp.Unobserved:
				at(diag.CodeFitParamUnobserved, fmt.Sprintf("%s changed no view's silhouette at any step tried, so it kept its value: no reference view constrains it, such as a depth along the only view's axis", m.Path),
					"add a reference view that sees it, or leave it out of -vary")
			case fp.AtBound:
				at(diag.CodeFitParamAtBound, fmt.Sprintf("%s ended at %s, the end of its range [%s, %s], so the best fit may lie beyond it", m.Path, ev.FormatNum(after[k]), ev.FormatNum(fp.Lo), ev.FormatNum(fp.Hi)),
					fmt.Sprintf("widen the DELTA of -vary %s if the part really must move that far, and check the reference's scale and anchor first", m.RawSpec))
			}
		}
		if final.Total >= before.Total {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeFitNoImprovement, Stage: diag.StageFit, File: inPath,
				Message: fmt.Sprintf("no change within the -vary ranges lowered the silhouette cost (%.4g)", before.Total),
				Fix:     "vary the parts kiln compare attributes the over and under regions to, or check the reference's scale and anchor"})
		}

		spliced, err := ev.Splice(after)
		if err != nil {
			return fmt.Errorf("internal error writing the fitted values, nothing was written: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, spliced, 0o644); err != nil {
			return err
		}
		doc.Output = out
		doc.MS = time.Since(start).Milliseconds()
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
			for _, v := range doc.Views {
				fmt.Fprintf(a.Stdout, "%s iou %.3f -> %.3f, cost %.4f -> %.4f\n", v.View, v.IoUBefore, v.IoUAfter, v.CostBefore, v.CostAfter)
			}
			for _, p := range doc.Params {
				if p.After != p.Before {
					fmt.Fprintf(a.Stdout, "%s: %s -> %s (line %d)\n", p.Path, ev.FormatNum(p.Before), ev.FormatNum(p.After), p.Line)
				}
			}
			fmt.Fprintf(a.Stdout, "%d evaluations (%.1f/s), %s\n", doc.Evals, doc.EvalsPerSecond, doc.StopReason)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
