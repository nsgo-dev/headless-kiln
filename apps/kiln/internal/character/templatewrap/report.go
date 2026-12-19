package templatewrap

import (
	"math"
	"slices"
)

// Report is what kiln wrap -json reports.
type Report struct {
	// Vertices and Triangles count the template's welded surface, TargetTriangles the target's.
	Vertices        int       `json:"vertices"`
	Triangles       int       `json:"triangles"`
	TargetTriangles int       `json:"targetTriangles"`
	Alignment       Alignment `json:"alignment"`
	// Steps are the stiffness schedule's steps, stiff first.
	Steps     []Step         `json:"steps"`
	Landmarks LandmarkReport `json:"landmarks"`
	Distance  DistanceReport `json:"distance"`
	// Flipped counts triangles turned over against the orientation the fit's local transforms give them, Degenerate those shrunk below a thousandth of the area they should have.
	Flipped    int           `json:"flipped"`
	Degenerate int           `json:"degenerate"`
	Stretch    StretchReport `json:"stretch"`
	// Joints lists every joint the re-fit moved, in skin order; MaxJointMove is the farthest, in metres.
	Joints       []JointMove `json:"joints,omitempty"`
	MaxJointMove float64     `json:"maxJointMove"`
	// MorphTargets counts the morph targets carried through the fit; LODsDropped the parts whose levels of detail were dropped, since the fit moves only their finest level.
	MorphTargets int `json:"morphTargets"`
	LODsDropped  int `json:"lodsDropped,omitempty"`
}

// Alignment is the similarity applied before the non-rigid fit.
type Alignment struct {
	Method      string     `json:"method"`
	Scale       float64    `json:"scale"`
	RotationDeg float64    `json:"rotationDeg"`
	Translation [3]float64 `json:"translation"`
}

// Step is one stiffness of the schedule: its correspondences' share of the template's vertices and mean distance in metres when it ended, and the work it took.
type Step struct {
	Stiffness    float64 `json:"stiffness"`
	Iterations   int     `json:"iterations"`
	CGIterations int     `json:"cgIterations"`
	Matched      float64 `json:"matched"`
	MeanDistance float64 `json:"meanDistance"`
}

// LandmarkReport is how far each landmark pair ended apart, in metres.
type LandmarkReport struct {
	Count       int             `json:"count"`
	MeanError   float64         `json:"meanError"`
	MaxError    float64         `json:"maxError"`
	Pairs       []LandmarkError `json:"pairs,omitempty"`
	AutoSkipped []string        `json:"autoSkipped,omitempty"`
}

// LandmarkError is one pair's error.
type LandmarkError struct {
	Name  string  `json:"name"`
	Error float64 `json:"error"`
}

// DistanceReport measures the fit in metres: from the wrapped vertices to the target surface, over every vertex and over those that found the target (not over a hole), and back from the target's vertices to the wrapped surface.
type DistanceReport struct {
	Mean         float64 `json:"mean"`
	Max          float64 `json:"max"`
	CoveredMean  float64 `json:"coveredMean"`
	CoveredMax   float64 `json:"coveredMax"`
	Covered      float64 `json:"covered"`
	TargetToWrap float64 `json:"targetToWrapMean"`
}

// StretchReport is the distribution of edge lengths against the aligned template's, so 1 is unstretched whatever the scale.
type StretchReport struct {
	Min   float64 `json:"min"`
	P5    float64 `json:"p5"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	Max   float64 `json:"max"`
	Short float64 `json:"shorterThanHalf"`
	Long  float64 `json:"longerThanDouble"`
}

// JointMove is one joint's re-fit, in world metres.
type JointMove struct {
	Name  string     `json:"name"`
	From  [3]float64 `json:"from"`
	To    [3]float64 `json:"to"`
	Moved float64    `json:"moved"`
}

func round6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

func measure(rep *Report, tpl *surface, tgt *targetSurface, aligned, final []v3, refNormal func([3]int32) v3, curN []v3, pairs []pair) {
	// Landmarks.
	rep.Landmarks.Count = len(pairs)
	for _, p := range pairs {
		e := dist(p.eval(final), p.target)
		rep.Landmarks.Pairs = append(rep.Landmarks.Pairs, LandmarkError{Name: p.name, Error: e})
		rep.Landmarks.MeanError += e
		rep.Landmarks.MaxError = max(rep.Landmarks.MaxError, e)
	}
	if len(pairs) > 0 {
		rep.Landmarks.MeanError /= float64(len(pairs))
	}

	// Distances.
	hits := make([]hit, len(final))
	parallelFor(len(final), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			hits[i] = tgt.closest(final[i])
		}
	})
	covered, sum, csum := 0, 0.0, 0.0
	for _, h := range hits {
		d := math.Sqrt(h.d2)
		sum += d
		rep.Distance.Max = max(rep.Distance.Max, d)
		if !h.border {
			covered++
			csum += d
			rep.Distance.CoveredMax = max(rep.Distance.CoveredMax, d)
		}
	}
	rep.Distance.Mean = sum / float64(len(final))
	if covered > 0 {
		rep.Distance.CoveredMean = csum / float64(covered)
	}
	rep.Distance.Covered = float64(covered) / float64(len(final))
	back := newTargetSurface(final, tpl.tris)
	idx := sample(len(tgt.pos), 4000)
	bd := make([]float64, len(idx))
	parallelFor(len(idx), func(lo, hi int) {
		for k := lo; k < hi; k++ {
			bd[k] = math.Sqrt(back.closest(tgt.pos[idx[k]]).d2)
		}
	})
	for _, d := range bd {
		rep.Distance.TargetToWrap += d
	}
	if len(bd) > 0 {
		rep.Distance.TargetToWrap /= float64(len(bd))
	}

	// Flips and collapsed triangles.
	for _, t := range tpl.tris {
		ref := refNormal(t)
		nn := cross(sub(curN[t[1]], curN[t[0]]), sub(curN[t[2]], curN[t[0]]))
		if dot(nn, ref) <= 0 {
			rep.Flipped++
			continue
		}
		if norm(nn) < 1e-3*norm(ref) {
			rep.Degenerate++
		}
	}

	// Stretch.
	ratios := make([]float64, 0, len(tpl.edges))
	for _, e := range tpl.edges {
		l0 := dist(aligned[e[0]], aligned[e[1]])
		if l0 <= 0 {
			continue
		}
		ratios = append(ratios, dist(final[e[0]], final[e[1]])/l0)
	}
	slices.Sort(ratios)
	if len(ratios) > 0 {
		q := func(f float64) float64 { return ratios[min(len(ratios)-1, int(f*float64(len(ratios))))] }
		rep.Stretch = StretchReport{Min: ratios[0], P5: q(0.05), P50: q(0.5), P95: q(0.95), Max: ratios[len(ratios)-1]}
		for _, r := range ratios {
			if r < 0.5 {
				rep.Stretch.Short++
			}
			if r > 2 {
				rep.Stretch.Long++
			}
		}
		rep.Stretch.Short /= float64(len(ratios))
		rep.Stretch.Long /= float64(len(ratios))
	}
}

// roundReport rounds the report's measures to micrometres and parts in a million, so -json prints the same digits on every architecture.
func (r *Report) round() {
	r.Alignment.Scale = round6(r.Alignment.Scale)
	r.Alignment.RotationDeg = round6(r.Alignment.RotationDeg)
	for k := range 3 {
		r.Alignment.Translation[k] = round6(r.Alignment.Translation[k])
	}
	for i := range r.Steps {
		r.Steps[i].Stiffness = round6(r.Steps[i].Stiffness)
		r.Steps[i].Matched = round6(r.Steps[i].Matched)
		r.Steps[i].MeanDistance = round6(r.Steps[i].MeanDistance)
	}
	r.Landmarks.MeanError, r.Landmarks.MaxError = round6(r.Landmarks.MeanError), round6(r.Landmarks.MaxError)
	for i := range r.Landmarks.Pairs {
		r.Landmarks.Pairs[i].Error = round6(r.Landmarks.Pairs[i].Error)
	}
	d := &r.Distance
	d.Mean, d.Max, d.CoveredMean, d.CoveredMax, d.Covered, d.TargetToWrap = round6(d.Mean), round6(d.Max), round6(d.CoveredMean), round6(d.CoveredMax), round6(d.Covered), round6(d.TargetToWrap)
	s := &r.Stretch
	s.Min, s.P5, s.P50, s.P95, s.Max, s.Short, s.Long = round6(s.Min), round6(s.P5), round6(s.P50), round6(s.P95), round6(s.Max), round6(s.Short), round6(s.Long)
	for i := range r.Joints {
		for k := range 3 {
			r.Joints[i].From[k], r.Joints[i].To[k] = round6(r.Joints[i].From[k]), round6(r.Joints[i].To[k])
		}
		r.Joints[i].Moved = round6(r.Joints[i].Moved)
	}
	r.MaxJointMove = round6(r.MaxJointMove)
}
