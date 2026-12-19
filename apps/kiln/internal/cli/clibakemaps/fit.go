package clibakemaps

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Limits of kiln fit.
const (
	FitMaxParams    = 64
	FitDefaultSize  = 128
	FitMinSize      = 32
	FitMaxSize      = 512
	FitDefaultEvals = 400
	FitMaxEvals     = 20000
	// fitImprove is the relative drop in cost a step must make to be taken.
	fitImprove = 1e-9
	// fitMinRot is the smallest rotation step, in radians (0.05 degrees).
	FitMinRot = 0.05 * math.Pi / 180
	// fitRound is the grid fitted numbers are rounded to: 0.1 mm (in metres), or 0.0001 in document units / rad.
	FitRound = 1e-4
)

type FitResult struct {
	clicore.JSONResult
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
	Views      []FitView  `json:"views"`
	Params     []FitParam `json:"params"`
	// Auto is the -vary flags -auto added, and the numbers it left out, when it was given.
	Auto *fitSuggestion `json:"auto,omitempty"`
}

// fitView is one reference view: the size and scale of the masks the search compared, its cost there before and after, and its IoU measured at the reference's own resolution, as kiln compare reports it.
type FitView struct {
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
type FitParam struct {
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
type VaryList []string

func (v *VaryList) String() string { return strings.Join(*v, " ") }

func (v *VaryList) Set(s string) error {
	*v = append(*v, s)
	return nil
}

// fitSpec is one parsed -vary for a sculpt: the parameters its path expands to and the largest change it allows each, in the file's units.
type fitSpec struct {
	Raw    string                    `json:"-" yaml:"-" xml:"-"`
	Params []scenesculpt.SculptParam `json:"-" yaml:"-" xml:"-"`
	Delta  float64
}

// cadFitSpec is one parsed -vary for a CAD file.
type cadFitSpec struct {
	Raw    string                `json:"-" yaml:"-" xml:"-"`
	Params []cadcompile.CADParam `json:"-" yaml:"-" xml:"-"`
	Delta  float64               `json:"-" yaml:"-" xml:"-"`
}

// fitParamMeta is the format-independent metadata of one parameter being fitted.
type FitParamMeta struct {
	Path      string `json:"-" yaml:"-" xml:"-"`
	Line, Col int    `json:"-" yaml:"-" xml:"-"`
	Unit      string
	AngleRad  bool
	AngleDeg  bool `json:"-" yaml:"-" xml:"-"`
	Size      bool
	RawSpec   string
}

// fitTarget is one reference view prepared for the search: the reference mask at the search's resolution, its distance transform and area, and the camera's scale and anchor at that resolution.
type FitTarget struct {
	Rv     ReferenceView `json:"-" yaml:"-" xml:"-"`
	W, H   int           `json:"-" yaml:"-" xml:"-"`
	Mpp    float64
	anchor [2]float64
	Ref    mediacore.Mask `json:"-" yaml:"-" xml:"-"`
	RefDT  []float64      `json:"-" yaml:"-" xml:"-"`
	Area   int            `json:"-" yaml:"-" xml:"-"`
}

// fitBackend abstracts sculpt vs CAD evaluation and splicing for kiln fit.
type FitBackend interface {
	Eval(values []float64) FitScore
	EvalCount() int
	FullIoU(values []float64) ([]float64, error)
	Splice(values []float64) ([]byte, error)
	FormatNum(v float64) string
	Label() string
}

// parseFitSpecs parses each -vary PATH:DELTA and resolves its path in the sculpt; any problem is a usage error naming the flag. A rot DELTA is in degrees and comes back in radians, the file's unit.
func ParseFitSpecs(doc *scenesculpt.SculptDoc, data []byte, vary []string) ([]fitSpec, error) {
	specs := make([]fitSpec, 0, len(vary))
	for _, raw := range vary {
		k := strings.LastIndex(raw, ":")
		if k < 0 {
			return nil, clicore.Usagef("-vary %s is not PATH:DELTA, such as primitives[0].radius:0.02", raw)
		}
		path, ds := raw[:k], raw[k+1:]
		delta, err := strconv.ParseFloat(ds, 64)
		if err != nil || math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 {
			return nil, clicore.Usagef("-vary %s: DELTA %q must be a positive number, in metres or degrees for rot", raw, ds)
		}
		params, err := scenesculpt.ResolveSculptParams(doc, data, path)
		if err != nil {
			return nil, clicore.Usagef("-vary %s: %v", raw, err)
		}
		if params[0].Angle {
			delta *= math.Pi / 180
		}
		specs = append(specs, fitSpec{Raw: raw, Params: params, Delta: delta})
	}
	return specs, nil
}

// parseCADFitSpecs parses each -vary PATH:DELTA and resolves it against a CAD document.
func ParseCADFitSpecs(doc *cadcore.Doc, data []byte, vary []string) ([]cadFitSpec, error) {
	specs := make([]cadFitSpec, 0, len(vary))
	for _, raw := range vary {
		k := strings.LastIndex(raw, ":")
		if k < 0 {
			return nil, clicore.Usagef("-vary %s is not PATH:DELTA, such as params.width:10 or parts[0].height:5", raw)
		}
		path, ds := raw[:k], raw[k+1:]
		delta, err := strconv.ParseFloat(ds, 64)
		if err != nil || math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 {
			return nil, clicore.Usagef("-vary %s: DELTA %q must be a positive number in the CAD file's units (or degrees for angles)", raw, ds)
		}
		params, err := cadcompile.ResolveCADParams(doc, data, path)
		if err != nil {
			return nil, clicore.Usagef("-vary %s: %v", raw, err)
		}
		if params[0].AngleRad {
			delta *= math.Pi / 180
		}
		specs = append(specs, cadFitSpec{Raw: raw, Params: params, Delta: delta})
	}
	return specs, nil
}

// newFitTarget prepares a reference view for a search whose masks are at most size pixels on their longest side: the rectangle shrinks by the smallest integer factor that fits it, the camera's scale and anchor with it.
func NewFitTarget(rv ReferenceView, size int) FitTarget {
	w, h := rv.Rect.Dx(), rv.Rect.Dy()
	f := max(1, (max(w, h)+size-1)/size)
	ref := rv.Mask.Downsample(f)
	a := rv.Spec.Anchor.AnchorPixel()
	t := FitTarget{Rv: rv, W: ref.W, H: ref.H, Mpp: rv.Spec.MetresPerPixel * float64(f), anchor: [2]float64{a[0] / float64(f), a[1] / float64(f)}, Ref: ref}
	t.RefDT = mediacore.MaskEDT(ref.Bits, ref.W, ref.H)
	t.Area = ref.Count()
	return t
}

// fitEval evaluates a sculpt for a set of parameter values and counts the evaluations.
type FitEval struct {
	File    string                 `json:"-" yaml:"-" xml:"-"`
	Data    []byte                 `json:"-" yaml:"-" xml:"-"`
	Doc     *scenesculpt.SculptDoc `json:"-" yaml:"-" xml:"-"`
	Params  []scenesculpt.SculptParam
	Targets []FitTarget `json:"-" yaml:"-" xml:"-"`
	evals   int
}

func (e *FitEval) EvalCount() int { return e.evals }

func (e *FitEval) FormatNum(v float64) string { return scenesculpt.FormatSculptNumber(v) }

func (e *FitEval) Label() string { return "sculpt" }

// fitScore is one evaluation: the summed cost, each view's, and whether the model compiled.
type FitScore struct {
	Total float64 `json:"-" yaml:"-" xml:"-"`
	Views []float64
	// iou is the mean over the views of the masks' intersection over union at the search's resolution.
	Iou float64 `json:"-" yaml:"-" xml:"-"`
	Ok  bool
}

// eval sets values on the sculpt, compiles it and scores its silhouette in every view. A sculpt that does not compile with them scores not ok, which the search treats as an infinite cost.
func (e *FitEval) Eval(values []float64) FitScore {
	e.evals++
	for k, p := range e.Params {
		p.Set(e.Doc, values[k])
	}
	f, err := sceneclothedit2.CompileSculpt(e.Doc, 0)
	if err != nil {
		return FitScore{Total: math.Inf(1)}
	}
	s := FitScore{Views: make([]float64, len(e.Targets)), Ok: true}
	b := f.Bounds()
	for i, t := range e.Targets {
		cam, err := scenecore6.ReferenceCamera(t.Rv.Spec.View, t.W, t.H, t.Mpp, t.anchor, t.Rv.Spec.Anchor.AnchorPoint(), b)
		if err != nil {
			return FitScore{Total: math.Inf(1)}
		}
		mask, _ := f.Silhouette(cam, t.W, t.H)
		s.Views[i] = FitCost(mask, t)
		s.Total += s.Views[i]
		s.Iou += maskIoU(mask, t.Ref.Bits) / float64(len(e.Targets))
	}
	return s
}

func (e *FitEval) FullIoU(values []float64) ([]float64, error) {
	for k, p := range e.Params {
		p.Set(e.Doc, values[k])
	}
	f, err := sceneclothedit2.CompileSculpt(e.Doc, 0)
	if err != nil {
		return nil, err
	}
	m := &SculptModel{field: f, Data: e.Data}
	out := make([]float64, len(e.Targets))
	for i, t := range e.Targets {
		w, h := t.Rv.Rect.Dx(), t.Rv.Rect.Dy()
		cam, err := scenecore6.ReferenceCamera(t.Rv.Spec.View, w, h, t.Rv.Spec.MetresPerPixel, t.Rv.Spec.Anchor.AnchorPixel(), t.Rv.Spec.Anchor.AnchorPoint(), m.Bounds())
		if err != nil {
			return nil, err
		}
		mask, _ := m.Silhouette(cam, w, h)
		out[i] = mediacore.CompareMasks(mask, t.Rv.Mask, compareMaxRegions).IoU
	}
	return out, nil
}

func (e *FitEval) Splice(values []float64) ([]byte, error) {
	return sceneparams.SpliceSculptNumbers(e.File, e.Data, e.Params, values)
}

// cadFitEval evaluates a *.cad.yaml document using fast exact orthographic triangle rasterization.
type CadFitEval struct {
	File    string `json:"-" yaml:"-" xml:"-"`
	Data    []byte
	Doc     *cadcore.Doc
	Params  []cadcompile.CADParam `json:"-" yaml:"-" xml:"-"`
	Targets []FitTarget
	evals   int
}

func (e *CadFitEval) EvalCount() int { return e.evals }

func (e *CadFitEval) FormatNum(v float64) string { return cadcompile.FormatCADNumber(v) }

func (e *CadFitEval) Label() string { return "CAD file" }

func (e *CadFitEval) Eval(values []float64) FitScore {
	e.evals++
	for k, p := range e.Params {
		p.Set(e.Doc, values[k])
	}
	asm, ds := clicore.CompileCAD(e.Doc)
	if asm == nil || diag.HasErrors(ds) || asm.Bounds.IsEmpty() {
		return FitScore{Total: math.Inf(1)}
	}
	s := FitScore{Views: make([]float64, len(e.Targets)), Ok: true}
	b := asm.AABB()
	for i, t := range e.Targets {
		cam, err := scenecore6.ReferenceCamera(t.Rv.Spec.View, t.W, t.H, t.Mpp, t.anchor, t.Rv.Spec.Anchor.AnchorPoint(), b)
		if err != nil {
			return FitScore{Total: math.Inf(1)}
		}
		mask, _, _ := asm.Silhouette(cam, t.W, t.H)
		s.Views[i] = FitCost(mask, t)
		s.Total += s.Views[i]
		s.Iou += maskIoU(mask, t.Ref.Bits) / float64(len(e.Targets))
	}
	return s
}

func (e *CadFitEval) FullIoU(values []float64) ([]float64, error) {
	for k, p := range e.Params {
		p.Set(e.Doc, values[k])
	}
	asm, ds := clicore.CompileCAD(e.Doc)
	if asm == nil || diag.HasErrors(ds) {
		return nil, fmt.Errorf("CAD compile failed: %v", ds)
	}
	m := &cadModel{asm: asm}
	out := make([]float64, len(e.Targets))
	for i, t := range e.Targets {
		w, h := t.Rv.Rect.Dx(), t.Rv.Rect.Dy()
		cam, err := scenecore6.ReferenceCamera(t.Rv.Spec.View, w, h, t.Rv.Spec.MetresPerPixel, t.Rv.Spec.Anchor.AnchorPixel(), t.Rv.Spec.Anchor.AnchorPoint(), m.Bounds())
		if err != nil {
			return nil, err
		}
		mask, _ := m.Silhouette(cam, w, h)
		out[i] = mediacore.CompareMasks(mask, t.Rv.Mask, compareMaxRegions).IoU
	}
	return out, nil
}

func (e *CadFitEval) Splice(values []float64) ([]byte, error) {
	return cadcompile.SpliceCADNumbers(e.File, e.Data, e.Params, values)
}

// fitCost is how far the model's mask is from the reference's, normalised by the reference's area: every model pixel outside the reference weighs its distance in pixels to the reference, and every reference pixel the model misses its distance to the model, so the cost still falls as a part outside the reference moves toward it, where IoU is flat. A model with no pixels in the view puts every reference pixel at the view's width plus height.
func FitCost(model []bool, t FitTarget) float64 {
	dt := mediacore.MaskEDT(model, t.W, t.H)
	far := float64(t.W + t.H)
	sum := 0.0
	for i, m := range model {
		r := t.Ref.Bits[i]
		switch {
		case m && !r:
			sum += t.RefDT[i]
		case r && !m:
			sum += min(dt[i], far)
		}
	}
	return sum / float64(t.Area)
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
func FitStepText(params []FitParamMeta, steps []float64) string {
	var parts []string
	// Non-angle lengths
	maxLen, foundLen, lenUnit := 0.0, false, "m"
	maxDeg, foundDeg := 0.0, false
	for k, p := range params {
		switch {
		case p.AngleRad:
			maxDeg, foundDeg = max(maxDeg, steps[k]*180/math.Pi), true
		case p.AngleDeg:
			maxDeg, foundDeg = max(maxDeg, steps[k]), true
		default:
			if !foundLen && p.Unit != "" {
				lenUnit = p.Unit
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
	Values     []float64 `json:"-" yaml:"-" xml:"-"`
	Converged  bool      `json:"-" yaml:"-" xml:"-"`
	Unobserved []bool
}

// fitSearch is a compass search from v0, whose score is score0, within [lo, hi]: it visits the parameters in order, tries each one's step up then down, clamped to its range, and takes the first that lowers the cost by more than fitImprove of it; after a sweep that takes none it halves every step. It starts each step at half its DELTA and stops when every step is below its minStep (converged) or the evaluations reach maxEvals. It uses no randomness and evaluates in a fixed order, so the same input gives the same result. After each sweep it calls progress, when not nil, with the sweep's number from 1, the best score so far and the steps the next sweep will use.
func FitSearch(ev FitBackend, v0 []float64, score0 FitScore, lo, hi, deltas, minStep []float64, maxEvals int, progress func(sweep int, best FitScore, steps []float64)) fitOutcome {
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
		return fitOutcome{Values: cur, Converged: converged, Unobserved: unobserved}
	}
	for {
		active := false
		for k := range steps {
			active = active || steps[k] >= minStep[k]
		}
		if !active {
			return done(true)
		}
		if ev.EvalCount() >= maxEvals {
			return done(false)
		}
		took := false
		for k := 0; k < n && ev.EvalCount() < maxEvals; k++ {
			if steps[k] < minStep[k] {
				continue
			}
			for _, dir := range [2]float64{1, -1} {
				if ev.EvalCount() >= maxEvals {
					break
				}
				cand := min(max(cur[k]+dir*steps[k], lo[k]), hi[k])
				if cand == cur[k] {
					continue
				}
				was := cur[k]
				cur[k] = cand
				s := ev.Eval(cur)
				tried[k] = true
				if s.Ok && s.Total != best.Total {
					observed[k] = true
				}
				if s.Ok && s.Total < best.Total-fitImprove*best.Total {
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
func RoundFit(v float64) float64 {
	r := math.Round(v/FitRound) * FitRound
	// Rounding through the decimal text gives the value FormatSculptNumber/FormatCADNumber writes and parsers read back.
	r, _ = strconv.ParseFloat(strconv.FormatFloat(r, 'f', 4, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}

// autoFitSpecs adds to specs the -vary flags kiln compare -suggest derives from the sculpt's comparison with views at the reference's own resolution, less the numbers specs already names, which keep their own range, and records them in doc.Auto. With nothing to vary at all it fails.
func AutoFitSpecs(doc *FitResult, sculpt *scenesculpt.SculptDoc, field *sceneclothedit2.SculptField, data []byte, views []ReferenceView, specs []fitSpec) ([]fitSpec, error) {
	m := &SculptModel{Doc: sculpt, field: field, Data: data}
	named := map[string]bool{}
	count := 0
	for _, sp := range specs {
		for _, p := range sp.Params {
			named[p.Path] = true
			count++
		}
	}
	var cviews []CompareView
	for _, rv := range views {
		w, h := rv.Rect.Dx(), rv.Rect.Dy()
		cam, err := scenecore6.ReferenceCamera(rv.Spec.View, w, h, rv.Spec.MetresPerPixel, rv.Spec.Anchor.AnchorPixel(), rv.Spec.Anchor.AnchorPoint(), field.Bounds())
		if err != nil {
			return nil, err
		}
		mask, _ := m.Silhouette(cam, w, h)
		_, v := CompareView1(m, rv, cam, mask)
		cviews = append(cviews, v)
	}
	sg := SuggestVary(sculpt, data, cviews, FitMaxParams-count)
	doc.Auto = &fitSuggestion{Vary: []string{}, Skipped: sg.Skipped}
	for _, raw := range sg.Vary {
		sp, err := ParseFitSpecs(sculpt, data, []string{raw})
		if err != nil {
			return nil, err
		}
		// A number -vary names keeps the range -vary gives it.
		sp[0].Params = slices.DeleteFunc(sp[0].Params, func(p scenesculpt.SculptParam) bool { return named[p.Path] })
		if len(sp[0].Params) > 0 {
			specs = append(specs, sp[0])
			doc.Auto.Vary = append(doc.Auto.Vary, raw)
		}
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("-auto found no region a primitive's position or size could close, so there is nothing to fit; the silhouettes agree to within 2 pixels, or the regions' primitives cannot be varied (see kiln compare -suggest)")
	}
	return specs, nil
}
