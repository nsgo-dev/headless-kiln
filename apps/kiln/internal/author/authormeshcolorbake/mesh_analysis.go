package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Mesh analyses, named as in Blender's Mesh Analysis overlay.
const (
	MeshAnalysisOverhang   = "overhang"
	MeshAnalysisThickness  = "thickness"
	MeshAnalysisIntersect  = "intersect"
	MeshAnalysisDistortion = "distortion"
	MeshAnalysisSharp      = "sharp"
)

// MeshAnalyses lists every analysis in report order.
var MeshAnalyses = []string{MeshAnalysisOverhang, MeshAnalysisThickness, MeshAnalysisIntersect, MeshAnalysisDistortion, MeshAnalysisSharp}

// meshAnalysisMaxPoints caps the intersection points one part reports.
const meshAnalysisMaxPoints = 16

// MeshAnalysisOptions configures AnalyzeMeshBuilt. Each range flags measured values inside [min, max], in degrees or metres; the defaults are Blender's, with the overhang axis turned to Kiln's Y up.
type MeshAnalysisOptions struct {
	Analyses         []string
	OverhangAxis     string
	OverhangMin      float64
	OverhangMax      float64
	ThicknessMin     float64
	ThicknessMax     float64
	ThicknessSamples int
	DistortMin       float64
	DistortMax       float64
	SharpMin         float64
	SharpMax         float64
	// FailOn names the analyses whose flagged faces or edges fail the report.
	FailOn []string
}

// DefaultMeshAnalysisOptions returns every analysis with Blender's default ranges.
func DefaultMeshAnalysisOptions() MeshAnalysisOptions {
	return MeshAnalysisOptions{
		Analyses:         slices.Clone(MeshAnalyses),
		OverhangAxis:     "-y",
		OverhangMax:      45,
		ThicknessMax:     0.1,
		ThicknessSamples: 1,
		DistortMin:       5,
		DistortMax:       45,
		SharpMin:         90,
		SharpMax:         180,
	}
}

// MeshAnalysisRange summarizes one ranged analysis of a part. Flagged counts triangles, or edges for sharp; Worst and At are the most extreme flagged value and where it is.
type MeshAnalysisRange struct {
	Flagged    int         `json:"flagged"`
	Area       float64     `json:"area,omitempty"`
	Measured   int         `json:"measured"`
	Unmeasured int         `json:"unmeasured,omitempty"`
	Min        float64     `json:"min"`
	Max        float64     `json:"max"`
	Worst      *float64    `json:"worst,omitempty"`
	At         *[3]float64 `json:"at,omitempty"`
}

// MeshAnalysisCrossings summarizes the self-intersections of a part: crossing triangle pairs and up to 16 points where they cross.
type MeshAnalysisCrossings struct {
	Pairs     int          `json:"pairs"`
	Triangles int          `json:"triangles"`
	Points    [][3]float64 `json:"points,omitempty"`
}

// MeshAnalysisPart is the analysis of one mesh part, in world space at rest pose.
type MeshAnalysisPart struct {
	Node       string                 `json:"node"`
	Object     string                 `json:"object,omitempty"`
	Part       int                    `json:"part"`
	Material   string                 `json:"material,omitempty"`
	Triangles  int                    `json:"triangles"`
	Overhang   *MeshAnalysisRange     `json:"overhang,omitempty"`
	Thickness  *MeshAnalysisRange     `json:"thickness,omitempty"`
	Intersect  *MeshAnalysisCrossings `json:"intersect,omitempty"`
	Distortion *MeshAnalysisRange     `json:"distortion,omitempty"`
	Sharp      *MeshAnalysisRange     `json:"sharp,omitempty"`
}

// MeshAnalysisReport is the per-part mesh analysis of a model. Flagged totals each analysis across parts: triangles, intersecting pairs for intersect and edges for sharp.
type MeshAnalysisReport struct {
	Input      string             `json:"input,omitempty"`
	Analyses   []string           `json:"analyses"`
	Axis       [3]float64         `json:"axis"`
	Parts      []MeshAnalysisPart `json:"parts"`
	Flagged    map[string]int     `json:"flagged"`
	Violations []string           `json:"violations,omitempty"`
	Pass       bool               `json:"pass"`
}

// MeshAnalysisHeat holds the per-triangle measures behind a report so a preview can colour them.
type MeshAnalysisHeat struct {
	opts  MeshAnalysisOptions
	parts map[[2]int]cadcore.MeshAnalysis
}

// ValidateMeshAnalysisOptions reports the first option AnalyzeMeshBuilt would reject.
func ValidateMeshAnalysisOptions(o MeshAnalysisOptions) error {
	_, err := normalizeMeshAnalysisOptions(&o)
	return err
}

func normalizeMeshAnalysisOptions(o *MeshAnalysisOptions) (cadcore.Vec3, error) {
	if len(o.Analyses) == 0 {
		return cadcore.Vec3{}, errors.New("meshanalysis: no analyses selected")
	}
	for _, list := range [][]string{o.Analyses, o.FailOn} {
		for _, a := range list {
			if !slices.Contains(MeshAnalyses, a) {
				return cadcore.Vec3{}, fmt.Errorf("meshanalysis: unknown analysis %q (want %s)", a, strings.Join(MeshAnalyses, ", "))
			}
		}
	}
	for _, a := range o.FailOn {
		if !slices.Contains(o.Analyses, a) {
			return cadcore.Vec3{}, fmt.Errorf("meshanalysis: fail-on %s needs that analysis selected", a)
		}
	}
	up, ok := cadcore.ParsePrintUp(o.OverhangAxis)
	if !ok {
		return cadcore.Vec3{}, fmt.Errorf("meshanalysis: overhang axis must be an axis such as -y or +x, got %q", o.OverhangAxis)
	}
	ranges := []struct {
		name     string
		lo, hi   float64
		limitDeg bool
	}{
		{"overhang", o.OverhangMin, o.OverhangMax, true},
		{"thickness", o.ThicknessMin, o.ThicknessMax, false},
		{"distort", o.DistortMin, o.DistortMax, true},
		{"sharp", o.SharpMin, o.SharpMax, true},
	}
	for _, r := range ranges {
		if math.IsNaN(r.lo) || math.IsNaN(r.hi) || math.IsInf(r.lo, 0) || math.IsInf(r.hi, 0) || r.lo < 0 || r.hi <= r.lo {
			return cadcore.Vec3{}, fmt.Errorf("meshanalysis: %s range must be finite with 0 <= min < max, got %v..%v", r.name, r.lo, r.hi)
		}
		if r.limitDeg && r.hi > 180 {
			return cadcore.Vec3{}, fmt.Errorf("meshanalysis: %s max must be at most 180 degrees, got %v", r.name, r.hi)
		}
	}
	if o.ThicknessSamples < 1 || o.ThicknessSamples > 64 {
		return cadcore.Vec3{}, fmt.Errorf("meshanalysis: thickness samples must be in [1, 64], got %d", o.ThicknessSamples)
	}
	return up.Dir, nil
}

// AnalyzeMeshGLB loads the model at inPath read-only and analyzes it. A failed FailOn gate still returns the report with a nil error.
func AnalyzeMeshGLB(inPath string, opts MeshAnalysisOptions) (MeshAnalysisReport, *MeshAnalysisHeat, *scenemodel.Built, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshAnalysisReport{}, nil, nil, errors.New("meshanalysis: input path is required")
	}
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshAnalysisReport{}, nil, nil, fmt.Errorf("meshanalysis: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshAnalysisReport{}, nil, nil, fmt.Errorf("meshanalysis: %w", err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshAnalysisReport{}, nil, nil, fmt.Errorf("meshanalysis: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshAnalysisReport{}, nil, nil, fmt.Errorf("meshanalysis: load %s: %s", inPath, d.Message)
			}
		}
		return MeshAnalysisReport{}, nil, nil, fmt.Errorf("meshanalysis: load %s: empty scene", inPath)
	}
	rep, heat, err := AnalyzeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshAnalysisReport{}, nil, nil, err
	}
	rep.Input = inPath
	return rep, heat, sc.Built, nil
}

// AnalyzeMeshBuilt runs the selected analyses on every mesh part of b, each part on its own as Blender analyzes each object.
func AnalyzeMeshBuilt(b *scenemodel.Built, opts MeshAnalysisOptions) (MeshAnalysisReport, *MeshAnalysisHeat, error) {
	if b == nil {
		return MeshAnalysisReport{}, nil, errors.New("meshanalysis: nil built scene")
	}
	axis, err := normalizeMeshAnalysisOptions(&opts)
	if err != nil {
		return MeshAnalysisReport{}, nil, err
	}
	on := func(a string) bool { return slices.Contains(opts.Analyses, a) }
	copts := cadcore.MeshAnalysisOptions{
		Overhang:         on(MeshAnalysisOverhang),
		Thickness:        on(MeshAnalysisThickness),
		Intersect:        on(MeshAnalysisIntersect),
		Distortion:       on(MeshAnalysisDistortion),
		Sharp:            on(MeshAnalysisSharp),
		Axis:             axis,
		ThicknessSamples: opts.ThicknessSamples,
	}
	var analyses []string
	for _, a := range MeshAnalyses {
		if on(a) {
			analyses = append(analyses, a)
		}
	}
	rep := MeshAnalysisReport{Analyses: analyses, Axis: [3]float64{axis.X, axis.Y, axis.Z}, Parts: []MeshAnalysisPart{}, Flagged: map[string]int{}}
	for _, a := range analyses {
		rep.Flagged[a] = 0
	}
	heat := &MeshAnalysisHeat{opts: opts, parts: map[[2]int]cadcore.MeshAnalysis{}}
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			tris := meshAnalysisWorldTris(d, &d.Parts[pi])
			if len(tris) == 0 {
				continue
			}
			ma := cadcore.AnalyzeMesh(tris, copts)
			heat.parts[[2]int{di, pi}] = ma
			part := MeshAnalysisPart{Object: d.Object, Part: pi, Material: d.Parts[pi].Material.Name, Triangles: len(tris)}
			if d.Node != nil {
				part.Node = d.Node.Name
			}
			area := func(t int) float64 { return tris[t][1].Sub(tris[t][0]).Cross(tris[t][2].Sub(tris[t][0])).Len() / 2 }
			center := func(t int) [3]float64 {
				c := tris[t][0].Add(tris[t][1]).Add(tris[t][2]).Scale(1.0 / 3)
				return [3]float64{c.X, c.Y, c.Z}
			}
			if copts.Overhang {
				part.Overhang = meshAnalysisRange(ma.Overhang, opts.OverhangMin, opts.OverhangMax, true, area, center)
				rep.Flagged[MeshAnalysisOverhang] += part.Overhang.Flagged
			}
			if copts.Thickness {
				part.Thickness = meshAnalysisRange(ma.Thickness, opts.ThicknessMin, opts.ThicknessMax, true, area, center)
				rep.Flagged[MeshAnalysisThickness] += part.Thickness.Flagged
			}
			if copts.Distortion {
				part.Distortion = meshAnalysisRange(ma.Distortion, opts.DistortMin, opts.DistortMax, false, area, center)
				rep.Flagged[MeshAnalysisDistortion] += part.Distortion.Flagged
			}
			if copts.Sharp {
				part.Sharp = meshAnalysisSharp(ma.Edges, opts.SharpMin, opts.SharpMax)
				rep.Flagged[MeshAnalysisSharp] += part.Sharp.Flagged
			}
			if copts.Intersect {
				in := &MeshAnalysisCrossings{Pairs: len(ma.Intersections)}
				for _, f := range ma.Intersecting {
					if f {
						in.Triangles++
					}
				}
				for _, h := range ma.Intersections[:min(len(ma.Intersections), meshAnalysisMaxPoints)] {
					in.Points = append(in.Points, [3]float64{h.Point.X, h.Point.Y, h.Point.Z})
				}
				part.Intersect = in
				rep.Flagged[MeshAnalysisIntersect] += in.Pairs
			}
			rep.Parts = append(rep.Parts, part)
		}
	}
	for _, a := range opts.FailOn {
		if n := rep.Flagged[a]; n > 0 {
			rep.Violations = append(rep.Violations, fmt.Sprintf("%s flagged %d", a, n))
		}
	}
	rep.Pass = len(rep.Violations) == 0
	return rep, heat, nil
}

// meshAnalysisWorldTris returns a part's triangles in world space, one per triangle the renderer draws, so indices match; triangles with out-of-range indices stay degenerate.
func meshAnalysisWorldTris(d *scenemodel.Drawable, p *scenemodel.Part) [][3]cadcore.Vec3 {
	m := &p.Mesh
	if len(m.Positions) < 3 {
		return nil
	}
	indexed := len(m.Indices) >= 3
	n := len(m.Positions) / 3
	if indexed {
		n = len(m.Indices) / 3
	}
	tris := make([][3]cadcore.Vec3, n)
	for ti := range n {
		idx := [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
		if indexed {
			idx = [3]int{int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])}
		}
		if idx[0] >= len(m.Positions) || idx[1] >= len(m.Positions) || idx[2] >= len(m.Positions) {
			continue
		}
		for k := range 3 {
			p := m.Positions[idx[k]]
			if d.Node != nil {
				p = d.Node.WorldMatrix().TransformPoint(p)
			}
			tris[ti][k] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
	}
	return tris
}

// meshAnalysisRange flags per-triangle values in [lo, hi]; the worst is the lowest flagged value when lowWorst, else the highest.
func meshAnalysisRange(vals []float64, lo, hi float64, lowWorst bool, area func(int) float64, center func(int) [3]float64) *MeshAnalysisRange {
	r := &MeshAnalysisRange{}
	worst := -1
	const eps = 1e-6
	for i, v := range vals {
		if math.IsNaN(v) {
			r.Unmeasured++
			continue
		}
		if r.Measured == 0 || v < r.Min {
			r.Min = v
		}
		if r.Measured == 0 || v > r.Max {
			r.Max = v
		}
		r.Measured++
		if v < lo-eps || v > hi+eps {
			continue
		}
		r.Flagged++
		r.Area += area(i)
		if worst < 0 || (lowWorst && v < vals[worst]) || (!lowWorst && v > vals[worst]) {
			worst = i
		}
	}
	if worst >= 0 {
		w, at := vals[worst], center(worst)
		r.Worst, r.At = &w, &at
	}
	return r
}

func meshAnalysisSharp(edges []cadcore.MeshEdgeAngle, lo, hi float64) *MeshAnalysisRange {
	r := &MeshAnalysisRange{}
	worst := -1
	const eps = 1e-6
	for i, e := range edges {
		if r.Measured == 0 || e.Angle < r.Min {
			r.Min = e.Angle
		}
		if r.Measured == 0 || e.Angle > r.Max {
			r.Max = e.Angle
		}
		r.Measured++
		if e.Angle < lo-eps || e.Angle > hi+eps {
			continue
		}
		r.Flagged++
		if worst < 0 || e.Angle > edges[worst].Angle {
			worst = i
		}
	}
	if worst >= 0 {
		w, m := edges[worst].Angle, edges[worst].Mid
		at := [3]float64{m.X, m.Y, m.Z}
		r.Worst, r.At = &w, &at
	}
	return r
}

// Heat returns, for the named analysis, each triangle's place in its flagged range from 0 to 1, 1 being the worst, or NaN when the triangle is not flagged.
func (h *MeshAnalysisHeat) Heat(analysis string) func(drawable, part, tri int) float64 {
	return func(di, pi, ti int) float64 {
		ma, ok := h.parts[[2]int{di, pi}]
		if !ok {
			return math.NaN()
		}
		scale := func(vals []float64, lo, hi float64, low bool) float64 {
			if ti >= len(vals) || math.IsNaN(vals[ti]) || vals[ti] < lo-1e-6 || vals[ti] > hi+1e-6 {
				return math.NaN()
			}
			t := math.Max(0, math.Min(1, (vals[ti]-lo)/(hi-lo)))
			if low {
				return 1 - t
			}
			return t
		}
		o := h.opts
		switch analysis {
		case MeshAnalysisOverhang:
			return scale(ma.Overhang, o.OverhangMin, o.OverhangMax, true)
		case MeshAnalysisThickness:
			return scale(ma.Thickness, o.ThicknessMin, o.ThicknessMax, true)
		case MeshAnalysisDistortion:
			return scale(ma.Distortion, o.DistortMin, o.DistortMax, false)
		case MeshAnalysisSharp:
			return scale(ma.Sharp, o.SharpMin, o.SharpMax, false)
		case MeshAnalysisIntersect:
			if ti < len(ma.Intersecting) && ma.Intersecting[ti] {
				return 1
			}
		}
		return math.NaN()
	}
}
