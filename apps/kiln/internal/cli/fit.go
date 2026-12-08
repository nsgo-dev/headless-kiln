package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// fitCommand moves chosen numbers of a sculpt, within bounds, until its silhouettes match a reference file's.
var fitCommand = &command{
	name:    "fit",
	args:    "<file.sculpt.yaml>",
	summary: "Fit chosen numbers of a sculpt to the silhouettes of a reference file by a deterministic bounded search, and write them back into a copy of the file",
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
	// fitRound is the grid fitted numbers are rounded to: 0.1 mm, or 0.0001 rad for rot.
	fitRound = 1e-4
)

type fitResult struct {
	result
	Input     string `json:"input"`
	Reference string `json:"reference"`
	Output    string `json:"output,omitempty"`
	GOARCH    string `json:"goarch"`
	// Size is the longest side, in pixels, of the masks the search compares.
	Size      int  `json:"size"`
	MaxEvals  int  `json:"maxEvals"`
	Evals     int  `json:"evals"`
	Converged bool `json:"converged"`
	// StopReason is "converged" when every step fell below its smallest, or "budget" when the evaluations ran out first.
	StopReason string     `json:"stopReason,omitempty"`
	MS         int64      `json:"ms"`
	CostBefore float64    `json:"costBefore"`
	CostAfter  float64    `json:"costAfter"`
	Views      []fitView  `json:"views"`
	Params     []fitParam `json:"params"`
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

// fitParam is one fitted number: the patch to apply to whatever writes the sculpt. Unit is "m", or "rad" for rot; Lo and Hi are the range it was searched in.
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

// fitSpec is one parsed -vary: the parameters its path expands to and the largest change it allows each, in the file's units.
type fitSpec struct {
	raw    string
	params []scene.SculptParam
	delta  float64
}

// fitTarget is one reference view prepared for the search: the reference mask at the search's resolution, its distance transform and area, and the camera's scale and anchor at that resolution.
type fitTarget struct {
	rv     referenceView
	w, h   int
	mpp    float64
	anchor [2]float64
	ref    media.Mask
	refDT  []float64
	area   int
}

func defineFit(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		refPath  string
		vary     varyList
		out      string
		size     int
		maxEvals int
		asJSON   bool
	)
	fs.StringVar(&refPath, "ref", "", "reference `file` (*.reference.yaml) whose views the sculpt is fitted to (required)")
	fs.Var(&vary, "vary", "number to fit, as `PATH:DELTA`: its field path and the most it may change, in metres or degrees for rot, such as primitives[3].pos:0.05 or primitives[2].points[*].radius:0.01; repeatable, at least one, at most 64 numbers in all")
	fs.StringVar(&out, "o", "", "output sculpt `file` (default out/<name>.fit.sculpt.yaml); it may be the input, which is then rewritten")
	fs.IntVar(&size, "size", fitDefaultSize, "longest side in `pixels` (32-512) of the masks the search compares; the reference is downsampled to it")
	fs.IntVar(&maxEvals, "max-evals", fitDefaultEvals, "most `evaluations` (1-20000) the search may make, its only bound besides convergence")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		start := time.Now()
		if len(args) != 1 {
			return usagef("fit takes one sculpt file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !isSculptPath(inPath) {
			return usagef("%q is not a sculpt file: kiln fit reads *.sculpt.yaml", inPath)
		}
		if refPath == "" {
			return usagef("-ref is required: the reference file to fit to")
		}
		if len(vary) == 0 {
			return usagef("-vary is required: name at least one number to fit, such as -vary primitives[0].pos:0.05")
		}
		if size < fitMinSize || size > fitMaxSize {
			return usagef("-size must be between %d and %d, got %d", fitMinSize, fitMaxSize, size)
		}
		if maxEvals < 1 || maxEvals > fitMaxEvals {
			return usagef("-max-evals must be between 1 and %d, got %d", fitMaxEvals, maxEvals)
		}
		if out == "" {
			out = filepath.Join("out", strings.TrimSuffix(sceneBase(inPath), ".sculpt")+".fit.sculpt.yaml")
		}
		if !isSculptPath(out) {
			return usagef("-o %q must end in .sculpt.yaml so kiln reads it as a sculpt", out)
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
		sculpt, ds := scene.ParseSculpt(inPath, data)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if sculpt == nil || diag.HasErrors(ds) {
			return a.finish(asJSON, &doc, &doc.result)
		}
		specs, err := parseFitSpecs(sculpt, data, vary)
		if err != nil {
			return err
		}
		var params []scene.SculptParam
		var deltas []float64
		var owner []int
		for si, s := range specs {
			for _, p := range s.params {
				params = append(params, p)
				deltas = append(deltas, s.delta)
				owner = append(owner, si)
			}
		}
		for i := range params {
			for j := range i {
				if params[i].Path == params[j].Path {
					return usagef("%s is listed twice, by -vary %s and -vary %s", params[i].Path, specs[owner[j]].raw, specs[owner[i]].raw)
				}
			}
		}
		if len(params) > fitMaxParams {
			return usagef("the -vary flags name %d numbers, more than %d; fit a few parts at a time", len(params), fitMaxParams)
		}
		field, err := scene.CompileSculpt(sculpt, 0)
		if err != nil {
			doc.Diagnostics = append(doc.Diagnostics, scene.SculptDiagnostic(inPath, data, err))
			return a.finish(asJSON, &doc, &doc.result)
		}

		refData, err := os.ReadFile(refPath)
		if err != nil {
			return err
		}
		refDoc, ds := scene.ParseReference(refPath, refData)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if refDoc == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		views, ds := loadReferenceViews(refPath, refData, refDoc)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(doc.Diagnostics) {
			return a.finish(asJSON, &doc, &doc.result)
		}
		targets := make([]fitTarget, 0, len(views))
		for _, rv := range views {
			t := newFitTarget(rv, size)
			if t.area == 0 {
				return fmt.Errorf("the %s reference's silhouette is empty at -size %d, so there is nothing to fit to; check its background, or raise -size", rv.spec.View, size)
			}
			targets = append(targets, t)
		}

		// The search's units: half a pixel of the finest view for lengths, and the angle that turns the model's extent by that much for rot.
		px := math.Inf(1)
		for _, t := range targets {
			px = min(px, t.mpp)
		}
		b := field.Bounds()
		extent := float64(max(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y, b.Max.Z-b.Min.Z)) / 2
		n := len(params)
		v0, lo, hi, minStep := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
		for k, p := range params {
			v0[k] = p.Get(sculpt)
			lo[k], hi[k] = v0[k]-deltas[k], v0[k]+deltas[k]
			if p.Size {
				lo[k] = max(lo[k], min(v0[k], scene.SculptFitMinSize))
			}
			minStep[k] = px / 2
			if p.Angle {
				minStep[k] = max(fitMinRot, px/2/max(extent, 1e-9))
			}
			// Every number is tried at least once, at half its DELTA, even when that is finer than the masks resolve.
			minStep[k] = min(minStep[k], deltas[k]/2)
		}

		ev := &fitEval{doc: sculpt, params: params, targets: targets}
		before := ev.eval(v0)
		if !before.ok {
			return fmt.Errorf("the sculpt does not compile with its own values")
		}
		// One progress line per sweep on stderr, so stdout keeps only the result.
		progress := func(sweep int, s fitScore, steps []float64) {
			fmt.Fprintf(a.stderr, "kiln fit: sweep %d  evals %d/%d  cost %.4f  iou %.3f  max step %s\n", sweep, ev.evals, maxEvals, s.total, s.iou, fitStepText(params, steps))
		}
		search := fitSearch(ev, v0, before, lo, hi, deltas, minStep, maxEvals, progress)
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
				return fmt.Errorf("the sculpt does not compile with the rounded fitted values")
			}
			// Rounding can undo a gain finer than its grid; the file then keeps its own values.
			if final.total >= before.total {
				copy(after, v0)
				final = before
			}
		}
		doc.Evals = ev.evals
		doc.Converged = search.converged
		doc.StopReason = "budget"
		if search.converged {
			doc.StopReason = "converged"
		}
		doc.CostBefore, doc.CostAfter = r4f(before.total), r4f(final.total)

		// IoU at each reference's own resolution, as kiln compare measures it, before and after.
		iou := func(values []float64) ([]float64, error) {
			for k, p := range params {
				p.Set(sculpt, values[k])
			}
			f, err := scene.CompileSculpt(sculpt, 0)
			if err != nil {
				return nil, err
			}
			m := &sculptModel{field: f, data: data}
			out := make([]float64, len(targets))
			for i, t := range targets {
				w, h := t.rv.rect.Dx(), t.rv.rect.Dy()
				cam, err := scene.ReferenceCamera(t.rv.spec.View, w, h, t.rv.spec.MetresPerPixel, t.rv.spec.Anchor.AnchorPixel(), t.rv.spec.Anchor.AnchorPoint(), m.bounds())
				if err != nil {
					return nil, err
				}
				mask, _ := m.silhouette(cam, w, h)
				out[i] = media.CompareMasks(mask, t.rv.mask, compareMaxRegions).IoU
			}
			return out, nil
		}
		iouBefore, err := iou(v0)
		if err != nil {
			return err
		}
		iouAfter, err := iou(after)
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

		for k, p := range params {
			fp := fitParam{
				Path: p.Path, Line: p.Line, Column: p.Column, Unit: "m",
				Before: v0[k], After: after[k], Delta: r4f(after[k] - v0[k]), Lo: r4f(lo[k]), Hi: r4f(hi[k]),
				Unobserved: search.unobserved[k],
			}
			if p.Angle {
				fp.Unit = "rad"
			}
			tol := max(minStep[k], fitRound)
			lowEnd := math.Abs(after[k]-(v0[k]-deltas[k])) <= tol
			fp.AtBound = lowEnd || math.Abs(after[k]-hi[k]) <= tol
			doc.Params = append(doc.Params, fp)
			at := func(code, msg, fix string) {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageFit, File: inPath, Line: p.Line, Column: p.Column, Field: p.Path, Message: msg, Fix: fix})
			}
			switch {
			case fp.Unobserved:
				at(diag.CodeFitParamUnobserved, fmt.Sprintf("%s changed no view's silhouette at any step tried, so it kept its value: no reference view constrains it, such as a depth along the only view's axis", p.Path),
					"add a reference view that sees it, or leave it out of -vary")
			case fp.AtBound:
				at(diag.CodeFitParamAtBound, fmt.Sprintf("%s ended at %s, the end of its range [%s, %s], so the best fit may lie beyond it", p.Path, scene.FormatSculptNumber(after[k]), scene.FormatSculptNumber(fp.Lo), scene.FormatSculptNumber(fp.Hi)),
					fmt.Sprintf("widen the DELTA of -vary %s if the part really must move that far, and check the reference's scale and anchor first", specs[owner[k]].raw))
			}
		}
		if final.total >= before.total {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeFitNoImprovement, Stage: diag.StageFit, File: inPath,
				Message: fmt.Sprintf("no change within the -vary ranges lowered the silhouette cost (%.4g)", before.total),
				Fix:     "vary the parts kiln compare attributes the over and under regions to, or check the reference's scale and anchor"})
		}

		spliced, err := scene.SpliceSculptNumbers(inPath, data, params, after)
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
					fmt.Fprintf(a.stdout, "%s: %s -> %s (line %d)\n", p.Path, scene.FormatSculptNumber(p.Before), scene.FormatSculptNumber(p.After), p.Line)
				}
			}
			fmt.Fprintf(a.stdout, "%d evaluations, %s\n", doc.Evals, doc.StopReason)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func isSculptPath(p string) bool {
	l := strings.ToLower(p)
	return strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml")
}

// parseFitSpecs parses each -vary PATH:DELTA and resolves its path in the sculpt; any problem is a usage error naming the flag. A rot DELTA is in degrees and comes back in radians, the file's unit.
func parseFitSpecs(doc *scene.SculptDoc, data []byte, vary []string) ([]fitSpec, error) {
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
		params, err := scene.ResolveSculptParams(doc, data, path)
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

// newFitTarget prepares a reference view for a search whose masks are at most size pixels on their longest side: the rectangle shrinks by the smallest integer factor that fits it, the camera's scale and anchor with it.
func newFitTarget(rv referenceView, size int) fitTarget {
	w, h := rv.rect.Dx(), rv.rect.Dy()
	f := max(1, (max(w, h)+size-1)/size)
	ref := rv.mask.Downsample(f)
	a := rv.spec.Anchor.AnchorPixel()
	t := fitTarget{rv: rv, w: ref.W, h: ref.H, mpp: rv.spec.MetresPerPixel * float64(f), anchor: [2]float64{a[0] / float64(f), a[1] / float64(f)}, ref: ref}
	t.refDT = media.MaskEDT(ref.Bits, ref.W, ref.H)
	t.area = ref.Count()
	return t
}

// fitEval evaluates the sculpt for a set of parameter values and counts the evaluations.
type fitEval struct {
	doc     *scene.SculptDoc
	params  []scene.SculptParam
	targets []fitTarget
	evals   int
}

// fitScore is one evaluation: the summed cost, each view's, and whether the sculpt compiled.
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
	f, err := scene.CompileSculpt(e.doc, 0)
	if err != nil {
		return fitScore{total: math.Inf(1)}
	}
	s := fitScore{views: make([]float64, len(e.targets)), ok: true}
	b := f.Bounds()
	for i, t := range e.targets {
		cam, err := scene.ReferenceCamera(t.rv.spec.View, t.w, t.h, t.mpp, t.anchor, t.rv.spec.Anchor.AnchorPoint(), b)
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

// fitCost is how far the model's mask is from the reference's, normalised by the reference's area: every model pixel outside the reference weighs its distance in pixels to the reference, and every reference pixel the model misses its distance to the model, so the cost still falls as a part outside the reference moves toward it, where IoU is flat. A model with no pixels in the view puts every reference pixel at the view's width plus height.
func fitCost(model []bool, t fitTarget) float64 {
	dt := media.MaskEDT(model, t.w, t.h)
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

// fitStepText is the largest step of the lengths, in metres, and of the angles, in degrees, for the progress line.
func fitStepText(params []scene.SculptParam, steps []float64) string {
	var parts []string
	for _, angle := range [2]bool{false, true} {
		m, found := 0.0, false
		for k, p := range params {
			if p.Angle == angle {
				m, found = max(m, steps[k]), true
			}
		}
		switch {
		case !found:
		case angle:
			parts = append(parts, fmt.Sprintf("%.4g deg", m*180/math.Pi))
		default:
			parts = append(parts, fmt.Sprintf("%.4g m", m))
		}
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
func fitSearch(ev *fitEval, v0 []float64, score0 fitScore, lo, hi, deltas, minStep []float64, maxEvals int, progress func(sweep int, best fitScore, steps []float64)) fitOutcome {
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
		if ev.evals >= maxEvals {
			return done(false)
		}
		took := false
		for k := 0; k < n && ev.evals < maxEvals; k++ {
			if steps[k] < minStep[k] {
				continue
			}
			for _, dir := range [2]float64{1, -1} {
				if ev.evals >= maxEvals {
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
	// Rounding through the decimal text gives the value FormatSculptNumber writes and ParseSculpt reads back.
	r, _ = strconv.ParseFloat(strconv.FormatFloat(r, 'f', 4, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}
