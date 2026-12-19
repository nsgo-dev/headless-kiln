package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// fitCommand moves chosen numbers of a sculpt or CAD file, within bounds, until its silhouettes match reference images.
var fitCommand = &command{
	name:    "fit",
	args:    "<file.sculpt.yaml | file.cad.yaml>",
	summary: "Fit chosen numbers of a sculpt or CAD file to the silhouettes of reference images by a deterministic bounded search, and write them back into a copy of the file",
	define:  defineFit,
}

// Limits of kiln fit.
const (
	fitMaxParams    = 64
	fitDefaultSize  = 128
	fitMinSize      = 32
	fitMaxSize      = 512
	fitDefaultEvals = 400
	fitMaxEvals     = 20000
	// fitImprove is the relative drop in cost a step must make to be taken.
	fitImprove = 1e-9
	// fitMinRot is the smallest rotation step, in radians (0.05 degrees).
	fitMinRot = 0.05 * math.Pi / 180
	// fitRound is the grid fitted numbers are rounded to: 0.1 mm (in metres), or 0.0001 in document units / rad.
	fitRound = 1e-4
)

type fitResult struct {
	result
	Input     string `json:"input"`
	Reference string `json:"reference"`
	Output    string `json:"output,omitempty"`
	GOARCH    string `json:"goarch"`
	// Size is the longest side, in pixels, of the masks the search compares.
	Size     int `json:"size"`
	MaxEvals int `json:"maxEvals"`
	Evals    int `json:"evals"`
	// EvalsPerSecond is the evaluations the search made over the time it took, which tells how long a larger -max-evals or -size would take on this machine.
	EvalsPerSecond float64 `json:"evalsPerSecond"`
	Converged      bool    `json:"converged"`
	// StopReason is "converged" when every step fell below its smallest, or "budget" when the evaluations ran out first.
	StopReason string     `json:"stopReason,omitempty"`
	MS         int64      `json:"ms"`
	CostBefore float64    `json:"costBefore"`
	CostAfter  float64    `json:"costAfter"`
	Views      []fitView  `json:"views"`
	Params     []fitParam `json:"params"`
	// Auto is the -vary flags -auto added, and the numbers it left out, when it was given.
	Auto *fitSuggestion `json:"auto,omitempty"`
}

// fitView is one reference view: the size and scale of the masks the search compared, its cost there before and after, and its IoU measured at the reference's own resolution, as kiln compare reports it.
type fitView struct {
	View           string  `json:"view"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	MetresPerPixel float64 `json:"metresPerPixel"`
	IoUBefore      float64 `json:"iouBefore"`
	IoUAfter       float64 `json:"iouAfter"`
	CostBefore     float64 `json:"costBefore"`
	CostAfter      float64 `json:"costAfter"`
}

// fitParam is one fitted number: the patch to apply to whatever writes the model. Unit is the file's length unit (e.g. "m", "mm"), "rad" for rot/angle, or "deg" for *Deg; Lo and Hi are the range it was searched in.
type fitParam struct {
	Path       string  `json:"path"`
	Line       int     `json:"line"`
	Column     int     `json:"column"`
	Unit       string  `json:"unit"`
	Before     float64 `json:"before"`
	After      float64 `json:"after"`
	Delta      float64 `json:"delta"`
	Lo         float64 `json:"lo"`
	Hi         float64 `json:"hi"`
	AtBound    bool    `json:"atBound"`
	Unobserved bool    `json:"unobserved"`
}

// varyList collects the repeated -vary flag.
type varyList []string

func (v *varyList) String() string { return strings.Join(*v, " ") }

func (v *varyList) Set(s string) error {
	*v = append(*v, s)
	return nil
}

// fitSpec is one parsed -vary for a sculpt: the parameters its path expands to and the largest change it allows each, in the file's units.
type fitSpec struct {
	raw    string
	params []scenesculpt.SculptParam
	delta  float64
}

// cadFitSpec is one parsed -vary for a CAD file.
type cadFitSpec struct {
	raw    string
	params []cadcompile.CADParam
	delta  float64
}

// fitParamMeta is the format-independent metadata of one parameter being fitted.
type fitParamMeta struct {
	path      string
	line, col int
	unit      string
	angleRad  bool
	angleDeg  bool
	size      bool
	rawSpec   string
}

// fitTarget is one reference view prepared for the search: the reference mask at the search's resolution, its distance transform and area, and the camera's scale and anchor at that resolution.
type fitTarget struct {
	rv     referenceView
	w, h   int
	mpp    float64
	anchor [2]float64
	ref    mediacore.Mask
	refDT  []float64
	area   int
}

// fitBackend abstracts sculpt vs CAD evaluation and splicing for kiln fit.
type fitBackend interface {
	eval(values []float64) fitScore
	evalCount() int
	fullIoU(values []float64) ([]float64, error)
	splice(values []float64) ([]byte, error)
	formatNum(v float64) string
	label() string
}

func defineFit(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		refPath  string
		vary     varyList
		out      string
		size     int
		maxEvals int
		auto     bool
		asJSON   bool
		direct   directRefFlags
	)
	fs.StringVar(&refPath, "ref", "", "reference `file` (*.reference.yaml) whose views the model is fitted to (alternative to direct -ref-* flags)")
	fs.Var(&vary, "vary", "number to fit, as `PATH:DELTA`: a sculpt field path (primitives[3].pos:0.05) or CAD parameter/field (params.width:10, width:10, parts[0].height:5); repeatable, at most 64 numbers in all, and at least one unless -auto is given (sculpts)")
	fs.StringVar(&out, "o", "", "output `file` (default out/<name>.fit.sculpt.yaml or out/<name>.fit.cad.yaml); it may be the input, which is then rewritten")
	fs.IntVar(&size, "size", fitDefaultSize, "longest side in `pixels` (32-512) of the masks the search compares; the reference is downsampled to it")
	fs.IntVar(&maxEvals, "max-evals", fitDefaultEvals, "most `evaluations` (1-20000) the search may make, its only bound besides convergence")
	fs.BoolVar(&auto, "auto", false, "for a sculpt, also vary what kiln compare -suggest derives from the regions where the silhouettes disagree, besides any -vary")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	direct.register(fs)
	return func(args []string) error {
		start := time.Now()
		if err := direct.validate(); err != nil {
			return err
		}
		if len(args) != 1 {
			return usagef("fit takes one sculpt or CAD file, got %d arguments", len(args))
		}
		inPath := args[0]
		isSculpt := isSculptPath(inPath)
		isCAD := isCADFile(inPath)
		if !isSculpt && !isCAD {
			return usagef("%q is not a sculpt file or CAD file: kiln fit reads *.sculpt.yaml or *.cad.yaml", inPath)
		}
		useDirect := direct.any()
		if refPath != "" && useDirect {
			return usagef("pass either -ref <file.reference.yaml> or direct -ref-* flags, not both")
		}
		if refPath == "" && !useDirect {
			return usagef("-ref is required (or pass at least one direct -ref-front/-ref-side/... image flag)")
		}
		if auto && !isSculpt {
			return usagef("-auto derives -vary flags from the sculpt primitives kiln compare attributes regions to; a CAD model's parameters are not tied to regions, so name them with -vary")
		}
		if len(vary) == 0 && !auto {
			if isCAD {
				return usagef("-vary is required: name at least one parameter to fit, such as -vary params.width:10")
			}
			return usagef("-vary or -auto is required: name at least one number to fit, such as -vary primitives[0].pos:0.05")
		}
		if size < fitMinSize || size > fitMaxSize {
			return usagef("-size must be between %d and %d, got %d", fitMinSize, fitMaxSize, size)
		}
		if maxEvals < 1 || maxEvals > fitMaxEvals {
			return usagef("-max-evals must be between 1 and %d, got %d", fitMaxEvals, maxEvals)
		}
		if out == "" {
			if isCAD {
				out = filepath.Join("out", strings.TrimSuffix(sceneBase(inPath), ".cad")+".fit.cad.yaml")
			} else {
				out = filepath.Join("out", strings.TrimSuffix(sceneBase(inPath), ".sculpt")+".fit.sculpt.yaml")
			}
		}
		if isSculpt && !isSculptPath(out) {
			return usagef("-o %q must end in .sculpt.yaml so kiln reads it as a sculpt", out)
		}
		if isCAD && !isCADFile(out) {
			return usagef("-o %q must end in .cad.yaml so kiln reads it as a CAD file", out)
		}

		doc := fitResult{
			result:    result{Version: jsonVersion, Command: "fit"},
			Input:     inPath,
			Reference: refPath,
			GOARCH:    runtime.GOARCH,
			Size:      size,
			MaxEvals:  maxEvals,
			Views:     []fitView{},
			Params:    []fitParam{},
		}

		data, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		var (
			meta      []fitParamMeta
			v0        []float64
			deltas    []float64
			unitScale = 1.0
			initBox   math3d.AABB
			minSize   = scenesculpt.SculptFitMinSize
			// backend constructors delayed until targets are ready
			sculptDoc    *scenesculpt.SculptDoc
			sculptParams []scenesculpt.SculptParam
			cadDoc       *cadcore.Doc
			cadParams    []cadcompile.CADParam
			views        []referenceView
			viewsLoaded  bool
		)
		// loadViews reads the reference views, framed for a model of bounds box when they are direct -ref-* images; stop reports errors the caller finishes with.
		loadViews := func(box math3d.AABB) (stop bool, err error) {
			viewsLoaded = true
			if useDirect {
				var ds []diag.Diagnostic
				views, ds = direct.loadViews(box)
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
			views, ds = loadReferenceViews(refPath, refData, refDoc)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			return diag.HasErrors(doc.Diagnostics), nil
		}

		if isSculpt {
			var ds []diag.Diagnostic
			sculptDoc, ds = sceneparams.ParseSculpt(inPath, data)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if sculptDoc == nil || diag.HasErrors(ds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
			specs, err := parseFitSpecs(sculptDoc, data, vary)
			if err != nil {
				return err
			}
			field, err := sceneclothedit2.CompileSculpt(sculptDoc, 0)
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, scenesculpt.SculptDiagnostic(inPath, data, err))
				return a.finish(asJSON, &doc, &doc.result)
			}
			initBox = field.Bounds()
			if auto {
				if stop, err := loadViews(initBox); err != nil || stop {
					if err != nil {
						return err
					}
					return a.finish(asJSON, &doc, &doc.result)
				}
				if specs, err = autoFitSpecs(&doc, sculptDoc, field, data, views, specs); err != nil {
					return err
				}
			}
			var owner []int
			for si, s := range specs {
				for _, p := range s.params {
					sculptParams = append(sculptParams, p)
					deltas = append(deltas, s.delta)
					owner = append(owner, si)
				}
			}
			for i := range sculptParams {
				for j := range i {
					if sculptParams[i].Path == sculptParams[j].Path {
						return usagef("%s is listed twice, by -vary %s and -vary %s", sculptParams[i].Path, specs[owner[j]].raw, specs[owner[i]].raw)
					}
				}
			}
			if len(sculptParams) > fitMaxParams {
				return usagef("the -vary flags name %d numbers, more than %d; fit a few parts at a time", len(sculptParams), fitMaxParams)
			}
			meta = make([]fitParamMeta, len(sculptParams))
			v0 = make([]float64, len(sculptParams))
			for k, p := range sculptParams {
				u := "m"
				if p.Angle {
					u = "rad"
				}
				meta[k] = fitParamMeta{
					path:     p.Path,
					line:     p.Line,
					col:      p.Column,
					unit:     u,
					angleRad: p.Angle,
					size:     p.Size,
					rawSpec:  specs[owner[k]].raw,
				}
				v0[k] = p.Get(sculptDoc)
			}
		} else {
			var ds []diag.Diagnostic
			cadDoc, ds = cadcore.Parse(inPath, data)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if cadDoc == nil || diag.HasErrors(ds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
			specs, err := parseCADFitSpecs(cadDoc, data, vary)
			if err != nil {
				return err
			}
			var owner []int
			for si, s := range specs {
				for _, p := range s.params {
					cadParams = append(cadParams, p)
					deltas = append(deltas, s.delta)
					owner = append(owner, si)
				}
			}
			for i := range cadParams {
				for j := range i {
					if cadParams[i].Path == cadParams[j].Path {
						return usagef("%s is listed twice, by -vary %s and -vary %s", cadParams[i].Path, specs[owner[j]].raw, specs[owner[i]].raw)
					}
				}
			}
			if len(cadParams) > fitMaxParams {
				return usagef("the -vary flags name %d numbers, more than %d; fit a few parameters at a time", len(cadParams), fitMaxParams)
			}
			asm, compDiags := compileCAD(cadDoc)
			doc.Diagnostics = append(doc.Diagnostics, compDiags...)
			if asm == nil || diag.HasErrors(compDiags) {
				return a.finish(asJSON, &doc, &doc.result)
			}
			unitScale = asm.UnitScale
			cadUnit := asm.Units
			if cadUnit == "" {
				cadUnit = "m"
			}
			minSize = cadcompile.CADFitMinSize / unitScale
			initBox = asm.AABB()
			meta = make([]fitParamMeta, len(cadParams))
			v0 = make([]float64, len(cadParams))
			for k, p := range cadParams {
				u := cadUnit
				if p.AngleRad {
					u = "rad"
				} else if p.AngleDeg {
					u = "deg"
				}
				meta[k] = fitParamMeta{
					path:     p.Path,
					line:     p.Line,
					col:      p.Column,
					unit:     u,
					angleRad: p.AngleRad,
					angleDeg: p.AngleDeg,
					size:     p.Size,
					rawSpec:  specs[owner[k]].raw,
				}
				v0[k] = p.Get(cadDoc)
			}
		}

		if !viewsLoaded {
			if stop, err := loadViews(initBox); err != nil || stop {
				if err != nil {
					return err
				}
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		targets := make([]fitTarget, 0, len(views))
		for _, rv := range views {
			t := newFitTarget(rv, size)
			if t.area == 0 {
				return fmt.Errorf("the %s reference's silhouette is empty at -size %d, so there is nothing to fit to; check its background, or raise -size", rv.spec.View, size)
			}
			targets = append(targets, t)
		}

		// The search's units: half a pixel of the finest view for lengths (in file units), and the angle that turns the model's extent by that much for rotations.
		px := math.Inf(1)
		for _, t := range targets {
			px = min(px, t.mpp)
		}
		extent := float64(max(initBox.Max.X-initBox.Min.X, initBox.Max.Y-initBox.Min.Y, initBox.Max.Z-initBox.Min.Z)) / 2
		n := len(meta)
		lo, hi, minStep := make([]float64, n), make([]float64, n), make([]float64, n)
		for k, m := range meta {
			lo[k], hi[k] = v0[k]-deltas[k], v0[k]+deltas[k]
			if m.size {
				lo[k] = max(lo[k], min(v0[k], minSize))
			}
			switch {
			case m.angleRad:
				minStep[k] = max(fitMinRot, px/2/max(extent, 1e-9))
			case m.angleDeg:
				minStep[k] = max(0.05, (px/2/max(extent, 1e-9))*180/math.Pi)
			default:
				minStep[k] = (px / 2) / unitScale
			}
			// Every number is tried at least once, at half its DELTA, even when that is finer than the masks resolve.
			minStep[k] = min(minStep[k], deltas[k]/2)
		}

		var ev fitBackend
		if isSculpt {
			ev = &fitEval{file: inPath, data: data, doc: sculptDoc, params: sculptParams, targets: targets}
		} else {
			ev = &cadFitEval{file: inPath, data: data, doc: cadDoc, params: cadParams, targets: targets}
		}

		searchStart := time.Now()
		before := ev.eval(v0)
		if !before.ok {
			return fmt.Errorf("the %s does not compile with its own values", ev.label())
		}
		// One progress line per sweep on stderr, so stdout keeps only the result.
		progress := func(sweep int, s fitScore, steps []float64) {
			fmt.Fprintf(a.stderr, "kiln fit: sweep %d  evals %d/%d  cost %.4f  iou %.3f  max step %s\n", sweep, ev.evalCount(), maxEvals, s.total, s.iou, fitStepText(meta, steps))
		}
		search := fitSearch(ev, v0, before, lo, hi, deltas, minStep, maxEvals, progress)
		if secs := time.Since(searchStart).Seconds(); secs > 0 {
			doc.EvalsPerSecond = math.Round(float64(ev.evalCount())/secs*10) / 10
		}
		// Only the numbers the search moved are rounded; the others keep their value, and so their text in the file.
		after := make([]float64, n)
		moved := false
		for k := range after {
			after[k] = v0[k]
			if search.values[k] != v0[k] {
				after[k] = roundFit(search.values[k])
				moved = moved || after[k] != v0[k]
			}
		}
		final := before
		if moved {
			final = ev.eval(after)
			if !final.ok {
				return fmt.Errorf("the %s does not compile with the rounded fitted values", ev.label())
			}
			// Rounding can undo a gain finer than its grid; the file then keeps its own values.
			if final.total >= before.total {
				copy(after, v0)
				final = before
			}
		}
		doc.Evals = ev.evalCount()
		doc.Converged = search.converged
		doc.StopReason = "budget"
		if search.converged {
			doc.StopReason = "converged"
		}
		doc.CostBefore, doc.CostAfter = r4f(before.total), r4f(final.total)

		iouBefore, err := ev.fullIoU(v0)
		if err != nil {
			return err
		}
		iouAfter, err := ev.fullIoU(after)
		if err != nil {
			return err
		}
		for i, t := range targets {
			doc.Views = append(doc.Views, fitView{
				View: t.rv.spec.View, Width: t.w, Height: t.h, MetresPerPixel: r4f(t.mpp),
				IoUBefore: r4f(iouBefore[i]), IoUAfter: r4f(iouAfter[i]),
				CostBefore: r4f(before.views[i]), CostAfter: r4f(final.views[i]),
			})
		}

		for k, m := range meta {
			fp := fitParam{
				Path: m.path, Line: m.line, Column: m.col, Unit: m.unit,
				Before: v0[k], After: after[k], Delta: r4f(after[k] - v0[k]), Lo: r4f(lo[k]), Hi: r4f(hi[k]),
				Unobserved: search.unobserved[k],
			}
			tol := max(minStep[k], fitRound)
			lowEnd := math.Abs(after[k]-(v0[k]-deltas[k])) <= tol
			fp.AtBound = lowEnd || math.Abs(after[k]-hi[k]) <= tol
			doc.Params = append(doc.Params, fp)
			at := func(code, msg, fix string) {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageFit, File: inPath, Line: m.line, Column: m.col, Field: m.path, Message: msg, Fix: fix})
			}
			switch {
			case fp.Unobserved:
				at(diag.CodeFitParamUnobserved, fmt.Sprintf("%s changed no view's silhouette at any step tried, so it kept its value: no reference view constrains it, such as a depth along the only view's axis", m.path),
					"add a reference view that sees it, or leave it out of -vary")
			case fp.AtBound:
				at(diag.CodeFitParamAtBound, fmt.Sprintf("%s ended at %s, the end of its range [%s, %s], so the best fit may lie beyond it", m.path, ev.formatNum(after[k]), ev.formatNum(fp.Lo), ev.formatNum(fp.Hi)),
					fmt.Sprintf("widen the DELTA of -vary %s if the part really must move that far, and check the reference's scale and anchor first", m.rawSpec))
			}
		}
		if final.total >= before.total {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeFitNoImprovement, Stage: diag.StageFit, File: inPath,
				Message: fmt.Sprintf("no change within the -vary ranges lowered the silhouette cost (%.4g)", before.total),
				Fix:     "vary the parts kiln compare attributes the over and under regions to, or check the reference's scale and anchor"})
		}

		spliced, err := ev.splice(after)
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
			fmt.Fprintln(a.stdout, out)
			for _, v := range doc.Views {
				fmt.Fprintf(a.stdout, "%s iou %.3f -> %.3f, cost %.4f -> %.4f\n", v.View, v.IoUBefore, v.IoUAfter, v.CostBefore, v.CostAfter)
			}
			for _, p := range doc.Params {
				if p.After != p.Before {
					fmt.Fprintf(a.stdout, "%s: %s -> %s (line %d)\n", p.Path, ev.formatNum(p.Before), ev.formatNum(p.After), p.Line)
				}
			}
			fmt.Fprintf(a.stdout, "%d evaluations (%.1f/s), %s\n", doc.Evals, doc.EvalsPerSecond, doc.StopReason)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func isSculptPath(p string) bool {
	l := strings.ToLower(p)
	return strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml")
}

// parseFitSpecs parses each -vary PATH:DELTA and resolves its path in the sculpt; any problem is a usage error naming the flag. A rot DELTA is in degrees and comes back in radians, the file's unit.
func parseFitSpecs(doc *scenesculpt.SculptDoc, data []byte, vary []string) ([]fitSpec, error) {
	specs := make([]fitSpec, 0, len(vary))
	for _, raw := range vary {
		k := strings.LastIndex(raw, ":")
		if k < 0 {
			return nil, usagef("-vary %s is not PATH:DELTA, such as primitives[0].radius:0.02", raw)
		}
		path, ds := raw[:k], raw[k+1:]
		delta, err := strconv.ParseFloat(ds, 64)
		if err != nil || math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 {
			return nil, usagef("-vary %s: DELTA %q must be a positive number, in metres or degrees for rot", raw, ds)
		}
		params, err := scenesculpt.ResolveSculptParams(doc, data, path)
		if err != nil {
			return nil, usagef("-vary %s: %v", raw, err)
		}
		if params[0].Angle {
			delta *= math.Pi / 180
		}
		specs = append(specs, fitSpec{raw: raw, params: params, delta: delta})
	}
	return specs, nil
}

// parseCADFitSpecs parses each -vary PATH:DELTA and resolves it against a CAD document.
func parseCADFitSpecs(doc *cadcore.Doc, data []byte, vary []string) ([]cadFitSpec, error) {
	specs := make([]cadFitSpec, 0, len(vary))
	for _, raw := range vary {
		k := strings.LastIndex(raw, ":")
		if k < 0 {
			return nil, usagef("-vary %s is not PATH:DELTA, such as params.width:10 or parts[0].height:5", raw)
		}
		path, ds := raw[:k], raw[k+1:]
		delta, err := strconv.ParseFloat(ds, 64)
		if err != nil || math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 {
			return nil, usagef("-vary %s: DELTA %q must be a positive number in the CAD file's units (or degrees for angles)", raw, ds)
		}
		params, err := cadcompile.ResolveCADParams(doc, data, path)
		if err != nil {
			return nil, usagef("-vary %s: %v", raw, err)
		}
		if params[0].AngleRad {
			delta *= math.Pi / 180
		}
		specs = append(specs, cadFitSpec{raw: raw, params: params, delta: delta})
	}
	return specs, nil
}

// newFitTarget prepares a reference view for a search whose masks are at most size pixels on their longest side: the rectangle shrinks by the smallest integer factor that fits it, the camera's scale and anchor with it.
func newFitTarget(rv referenceView, size int) fitTarget {
	w, h := rv.rect.Dx(), rv.rect.Dy()
	f := max(1, (max(w, h)+size-1)/size)
	ref := rv.mask.Downsample(f)
	a := rv.spec.Anchor.AnchorPixel()
	t := fitTarget{rv: rv, w: ref.W, h: ref.H, mpp: rv.spec.MetresPerPixel * float64(f), anchor: [2]float64{a[0] / float64(f), a[1] / float64(f)}, ref: ref}
	t.refDT = mediacore.MaskEDT(ref.Bits, ref.W, ref.H)
	t.area = ref.Count()
	return t
}

// fitEval evaluates a sculpt for a set of parameter values and counts the evaluations.
type fitEval struct {
	file    string
	data    []byte
	doc     *scenesculpt.SculptDoc
	params  []scenesculpt.SculptParam
	targets []fitTarget
	evals   int
}

func (e *fitEval) evalCount() int             { return e.evals }
func (e *fitEval) formatNum(v float64) string { return scenesculpt.FormatSculptNumber(v) }
func (e *fitEval) label() string              { return "sculpt" }

// fitScore is one evaluation: the summed cost, each view's, and whether the model compiled.
type fitScore struct {
	total float64
	views []float64
	// iou is the mean over the views of the masks' intersection over union at the search's resolution.
	iou float64
	ok  bool
}

// eval sets values on the sculpt, compiles it and scores its silhouette in every view. A sculpt that does not compile with them scores not ok, which the search treats as an infinite cost.
func (e *fitEval) eval(values []float64) fitScore {
	e.evals++
	for k, p := range e.params {
		p.Set(e.doc, values[k])
	}
	f, err := sceneclothedit2.CompileSculpt(e.doc, 0)
	if err != nil {
		return fitScore{total: math.Inf(1)}
	}
	s := fitScore{views: make([]float64, len(e.targets)), ok: true}
	b := f.Bounds()
	for i, t := range e.targets {
		cam, err := scenecore6.ReferenceCamera(t.rv.spec.View, t.w, t.h, t.mpp, t.anchor, t.rv.spec.Anchor.AnchorPoint(), b)
		if err != nil {
			return fitScore{total: math.Inf(1)}
		}
		mask, _ := f.Silhouette(cam, t.w, t.h)
		s.views[i] = fitCost(mask, t)
		s.total += s.views[i]
		s.iou += maskIoU(mask, t.ref.Bits) / float64(len(e.targets))
	}
	return s
}

func (e *fitEval) fullIoU(values []float64) ([]float64, error) {
	for k, p := range e.params {
		p.Set(e.doc, values[k])
	}
	f, err := sceneclothedit2.CompileSculpt(e.doc, 0)
	if err != nil {
		return nil, err
	}
	m := &sculptModel{field: f, data: e.data}
	out := make([]float64, len(e.targets))
	for i, t := range e.targets {
		w, h := t.rv.rect.Dx(), t.rv.rect.Dy()
		cam, err := scenecore6.ReferenceCamera(t.rv.spec.View, w, h, t.rv.spec.MetresPerPixel, t.rv.spec.Anchor.AnchorPixel(), t.rv.spec.Anchor.AnchorPoint(), m.bounds())
		if err != nil {
			return nil, err
		}
		mask, _ := m.silhouette(cam, w, h)
		out[i] = mediacore.CompareMasks(mask, t.rv.mask, compareMaxRegions).IoU
	}
	return out, nil
}

func (e *fitEval) splice(values []float64) ([]byte, error) {
	return sceneparams.SpliceSculptNumbers(e.file, e.data, e.params, values)
}

// cadFitEval evaluates a *.cad.yaml document using fast exact orthographic triangle rasterization.
type cadFitEval struct {
	file    string
	data    []byte
	doc     *cadcore.Doc
	params  []cadcompile.CADParam
	targets []fitTarget
	evals   int
}

func (e *cadFitEval) evalCount() int             { return e.evals }
func (e *cadFitEval) formatNum(v float64) string { return cadcompile.FormatCADNumber(v) }
func (e *cadFitEval) label() string              { return "CAD file" }

func (e *cadFitEval) eval(values []float64) fitScore {
	e.evals++
	for k, p := range e.params {
		p.Set(e.doc, values[k])
	}
	asm, ds := compileCAD(e.doc)
	if asm == nil || diag.HasErrors(ds) || asm.Bounds.IsEmpty() {
		return fitScore{total: math.Inf(1)}
	}
	s := fitScore{views: make([]float64, len(e.targets)), ok: true}
	b := asm.AABB()
	for i, t := range e.targets {
		cam, err := scenecore6.ReferenceCamera(t.rv.spec.View, t.w, t.h, t.mpp, t.anchor, t.rv.spec.Anchor.AnchorPoint(), b)
		if err != nil {
			return fitScore{total: math.Inf(1)}
		}
		mask, _, _ := asm.Silhouette(cam, t.w, t.h)
		s.views[i] = fitCost(mask, t)
		s.total += s.views[i]
		s.iou += maskIoU(mask, t.ref.Bits) / float64(len(e.targets))
	}
	return s
}

func (e *cadFitEval) fullIoU(values []float64) ([]float64, error) {
	for k, p := range e.params {
		p.Set(e.doc, values[k])
	}
	asm, ds := compileCAD(e.doc)
	if asm == nil || diag.HasErrors(ds) {
		return nil, fmt.Errorf("CAD compile failed: %v", ds)
	}
	m := &cadModel{asm: asm}
	out := make([]float64, len(e.targets))
	for i, t := range e.targets {
		w, h := t.rv.rect.Dx(), t.rv.rect.Dy()
		cam, err := scenecore6.ReferenceCamera(t.rv.spec.View, w, h, t.rv.spec.MetresPerPixel, t.rv.spec.Anchor.AnchorPixel(), t.rv.spec.Anchor.AnchorPoint(), m.bounds())
		if err != nil {
			return nil, err
		}
		mask, _ := m.silhouette(cam, w, h)
		out[i] = mediacore.CompareMasks(mask, t.rv.mask, compareMaxRegions).IoU
	}
	return out, nil
}

func (e *cadFitEval) splice(values []float64) ([]byte, error) {
	return cadcompile.SpliceCADNumbers(e.file, e.data, e.params, values)
}

// fitCost is how far the model's mask is from the reference's, normalised by the reference's area: every model pixel outside the reference weighs its distance in pixels to the reference, and every reference pixel the model misses its distance to the model, so the cost still falls as a part outside the reference moves toward it, where IoU is flat. A model with no pixels in the view puts every reference pixel at the view's width plus height.
func fitCost(model []bool, t fitTarget) float64 {
	dt := mediacore.MaskEDT(model, t.w, t.h)
	far := float64(t.w + t.h)
	sum := 0.0
	for i, m := range model {
		r := t.ref.Bits[i]
		switch {
		case m && !r:
			sum += t.refDT[i]
		case r && !m:
			sum += min(dt[i], far)
		}
	}
	return sum / float64(t.area)
}

// maskIoU is the intersection over the union of two masks of the same size, 1 when both are empty.
func maskIoU(a, b []bool) float64 {
	inter, union := 0, 0
	for i := range a {
		if a[i] && b[i] {
			inter++
		}
		if a[i] || b[i] {
			union++
		}
	}
	if union == 0 {
		return 1
	}
	return float64(inter) / float64(union)
}

// fitStepText is the largest step of the lengths (in file units) and of the angles (in degrees), for the progress line.
func fitStepText(params []fitParamMeta, steps []float64) string {
	var parts []string
	// Non-angle lengths
	maxLen, foundLen, lenUnit := 0.0, false, "m"
	maxDeg, foundDeg := 0.0, false
	for k, p := range params {
		switch {
		case p.angleRad:
			maxDeg, foundDeg = max(maxDeg, steps[k]*180/math.Pi), true
		case p.angleDeg:
			maxDeg, foundDeg = max(maxDeg, steps[k]), true
		default:
			if !foundLen && p.unit != "" {
				lenUnit = p.unit
			}
			maxLen, foundLen = max(maxLen, steps[k]), true
		}
	}
	if foundLen {
		parts = append(parts, fmt.Sprintf("%.4g %s", maxLen, lenUnit))
	}
	if foundDeg {
		parts = append(parts, fmt.Sprintf("%.4g deg", maxDeg))
	}
	return strings.Join(parts, ", ")
}

// fitOutcome is where a search ended: the values, whether every step fell below its smallest, and which parameters were tried but never changed the cost.
type fitOutcome struct {
	values     []float64
	converged  bool
	unobserved []bool
}

// fitSearch is a compass search from v0, whose score is score0, within [lo, hi]: it visits the parameters in order, tries each one's step up then down, clamped to its range, and takes the first that lowers the cost by more than fitImprove of it; after a sweep that takes none it halves every step. It starts each step at half its DELTA and stops when every step is below its minStep (converged) or the evaluations reach maxEvals. It uses no randomness and evaluates in a fixed order, so the same input gives the same result. After each sweep it calls progress, when not nil, with the sweep's number from 1, the best score so far and the steps the next sweep will use.
func fitSearch(ev fitBackend, v0 []float64, score0 fitScore, lo, hi, deltas, minStep []float64, maxEvals int, progress func(sweep int, best fitScore, steps []float64)) fitOutcome {
	n := len(v0)
	cur := append([]float64(nil), v0...)
	steps := make([]float64, n)
	for k := range steps {
		steps[k] = deltas[k] / 2
	}
	observed, tried := make([]bool, n), make([]bool, n)
	best := score0
	sweep := 0
	done := func(converged bool) fitOutcome {
		unobserved := make([]bool, n)
		for k := range unobserved {
			unobserved[k] = tried[k] && !observed[k]
		}
		return fitOutcome{values: cur, converged: converged, unobserved: unobserved}
	}
	for {
		active := false
		for k := range steps {
			active = active || steps[k] >= minStep[k]
		}
		if !active {
			return done(true)
		}
		if ev.evalCount() >= maxEvals {
			return done(false)
		}
		took := false
		for k := 0; k < n && ev.evalCount() < maxEvals; k++ {
			if steps[k] < minStep[k] {
				continue
			}
			for _, dir := range [2]float64{1, -1} {
				if ev.evalCount() >= maxEvals {
					break
				}
				cand := min(max(cur[k]+dir*steps[k], lo[k]), hi[k])
				if cand == cur[k] {
					continue
				}
				was := cur[k]
				cur[k] = cand
				s := ev.eval(cur)
				tried[k] = true
				if s.ok && s.total != best.total {
					observed[k] = true
				}
				if s.ok && s.total < best.total-fitImprove*best.total {
					best, took = s, true
					break
				}
				cur[k] = was
			}
		}
		if !took {
			for k := range steps {
				steps[k] /= 2
			}
		}
		sweep++
		if progress != nil {
			progress(sweep, best, steps)
		}
	}
}

// roundFit rounds a fitted value to fitRound, without a negative zero.
func roundFit(v float64) float64 {
	r := math.Round(v/fitRound) * fitRound
	// Rounding through the decimal text gives the value FormatSculptNumber/FormatCADNumber writes and parsers read back.
	r, _ = strconv.ParseFloat(strconv.FormatFloat(r, 'f', 4, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}

// autoFitSpecs adds to specs the -vary flags kiln compare -suggest derives from the sculpt's comparison with views at the reference's own resolution, less the numbers specs already names, which keep their own range, and records them in doc.Auto. With nothing to vary at all it fails.
func autoFitSpecs(doc *fitResult, sculpt *scenesculpt.SculptDoc, field *sceneclothedit2.SculptField, data []byte, views []referenceView, specs []fitSpec) ([]fitSpec, error) {
	m := &sculptModel{doc: sculpt, field: field, data: data}
	named := map[string]bool{}
	count := 0
	for _, sp := range specs {
		for _, p := range sp.params {
			named[p.Path] = true
			count++
		}
	}
	var cviews []compareView
	for _, rv := range views {
		w, h := rv.rect.Dx(), rv.rect.Dy()
		cam, err := scenecore6.ReferenceCamera(rv.spec.View, w, h, rv.spec.MetresPerPixel, rv.spec.Anchor.AnchorPixel(), rv.spec.Anchor.AnchorPoint(), field.Bounds())
		if err != nil {
			return nil, err
		}
		mask, _ := m.silhouette(cam, w, h)
		_, v := compareView1(m, rv, cam, mask)
		cviews = append(cviews, v)
	}
	sg := suggestVary(sculpt, data, cviews, fitMaxParams-count)
	doc.Auto = &fitSuggestion{Vary: []string{}, Skipped: sg.Skipped}
	for _, raw := range sg.Vary {
		sp, err := parseFitSpecs(sculpt, data, []string{raw})
		if err != nil {
			return nil, err
		}
		// A number -vary names keeps the range -vary gives it.
		sp[0].params = slices.DeleteFunc(sp[0].params, func(p scenesculpt.SculptParam) bool { return named[p.Path] })
		if len(sp[0].params) > 0 {
			specs = append(specs, sp[0])
			doc.Auto.Vary = append(doc.Auto.Vary, raw)
		}
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("-auto found no region a primitive's position or size could close, so there is nothing to fit; the silhouettes agree to within 2 pixels, or the regions' primitives cannot be varied (see kiln compare -suggest)")
	}
	return specs, nil
}
