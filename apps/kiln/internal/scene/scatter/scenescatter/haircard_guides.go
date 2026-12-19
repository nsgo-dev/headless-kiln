package scenescatter

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"go.yaml.in/yaml/v3"
)

// Child strand modes for guide-driven hair cards, after Blender's hair children: interpolated children blend the guides nearest their root on the surface, simple children copy one guide from a root scattered around it.
const (
	HairChildModeInterpolated = "interpolated"
	HairChildModeSimple       = "simple"
)

// Guide-driven hair-card limits and defaults.
const (
	MaxHairGuides            = 256
	DefaultHairKinkFrequency = 2.0
	// hairGuideStyle is the style HairCardStats reports for cards grown from guides.
	HairGuideStyle = "guides"
	// hairGuideNeighbours is how many of the nearest guides an interpolated child blends, as Blender's interpolated children do.
	hairGuideNeighbours = 4
)

// HairGuideFile is a guides document: each guide is a kiln curve document, drawn from the root on the head to the tip, of which only the spline and its points matter.
type HairGuideFile struct {
	Guides []CurveMeshSpec `yaml:"guides" json:"guides"`
}

// ParseHairGuides strictly decodes a guides YAML document.
func ParseHairGuides(data []byte) (HairGuideFile, error) {
	var f HairGuideFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return HairGuideFile{}, fmt.Errorf("scene: parse hair guides yaml: %w", err)
	}
	return f, nil
}

// HairGuideSpec configures hair cards grown along artist guide curves and the child strands interpolated between them.
type HairGuideSpec struct {
	Name     string
	HeadPath string
	Guides   []CurveMeshSpec
	// Children is the number of child strands; 0 puts one card on each guide.
	Children    int
	ChildMode   string
	ChildRadius float64
	Segments    int
	Width       float64
	// Clump in [-1, 1] pulls a child towards its nearest guide by Clump·t along its length, or spreads it away when negative.
	Clump float64
	// Roughness is the metres of seeded per-child waviness at the tip, growing from zero at the root.
	Roughness float64
	// Kink is the radius in metres of a curl around each child's own axis, KinkFrequency turns along its length.
	Kink          float64
	KinkFrequency float64
	// LengthRandom in [0, 1] shortens each child by up to that fraction.
	LengthRandom float64
	Seed         int64
	Color        string
}

// HairGuideStats summarizes the guides and children behind guide-driven hair cards.
type HairGuideStats struct {
	Guides        int     `json:"guides"`
	Children      int     `json:"children"`
	ChildMode     string  `json:"childMode,omitempty"`
	ChildRadius   float64 `json:"childRadius,omitempty"`
	Clump         float64 `json:"clump"`
	Roughness     float64 `json:"roughness"`
	Kink          float64 `json:"kink"`
	KinkFrequency float64 `json:"kinkFrequency,omitempty"`
	LengthRandom  float64 `json:"lengthRandom"`
	// MaxRootSnap is the farthest a guide moved to put its root on the head surface, in metres.
	MaxRootSnap float64 `json:"maxRootSnap"`
}

// guideWeight is one guide's share of an interpolated child.
type guideWeight struct {
	Guide  int `json:"-" yaml:"-" xml:"-"`
	Weight float64
}

// hairGuideStrand is one strand to put a card on: a guide itself, or a child grown from guides.
type HairGuideStrand struct {
	Spine   [][3]float64 `json:"-" yaml:"-" xml:"-"`
	Normal  [3]float64
	Weights []guideWeight
}

// hairGuideSet is the guides resampled to the card segments and snapped onto the head.
type HairGuideSet struct {
	Points  [][][3]float64 `json:"-" yaml:"-" xml:"-"`
	normals [][3]float64
	Lengths []float64
	MaxSnap float64 `json:"-" yaml:"-" xml:"-"`
}

func NormalizeHairGuideSpec(spec HairGuideSpec) (HairGuideSpec, error) {
	if n := len(spec.Guides); n < 1 || n > MaxHairGuides {
		return spec, fmt.Errorf("scene: hair guides need 1 to %d guides, got %d", MaxHairGuides, n)
	}
	if spec.Children < 0 || spec.Children > MaxHairCardStrands {
		return spec, fmt.Errorf("scene: children must be between 0 and %d, got %d", MaxHairCardStrands, spec.Children)
	}
	if spec.Segments == 0 {
		spec.Segments = DefaultHairCardSegments
	}
	if spec.Segments < MinHairCardSegments || spec.Segments > MaxHairCardSegments {
		return spec, fmt.Errorf("scene: segments must be between %d and %d, got %d", MinHairCardSegments, MaxHairCardSegments, spec.Segments)
	}
	spec.ChildMode = strings.ToLower(strings.TrimSpace(spec.ChildMode))
	if spec.ChildMode == "" {
		spec.ChildMode = HairChildModeInterpolated
	}
	if spec.ChildMode != HairChildModeInterpolated && spec.ChildMode != HairChildModeSimple {
		return spec, fmt.Errorf("scene: child mode must be interpolated or simple, got %q", spec.ChildMode)
	}
	if spec.KinkFrequency == 0 {
		spec.KinkFrequency = DefaultHairKinkFrequency
	}
	finite := func(name string, v, lo, hi float64) error {
		if math.IsNaN(v) || v < lo || v > hi {
			return fmt.Errorf("scene: %s must be between %g and %g, got %v", name, lo, hi, v)
		}
		return nil
	}
	inf := math.MaxFloat64
	for _, c := range []struct {
		name      string
		v, lo, hi float64
	}{
		{"width", spec.Width, 0, inf},
		{"child radius", spec.ChildRadius, 0, inf},
		{"clump", spec.Clump, -1, 1},
		{"roughness", spec.Roughness, 0, inf},
		{"kink", spec.Kink, 0, inf},
		{"kink frequency", spec.KinkFrequency, 1e-6, inf},
		{"length random", spec.LengthRandom, 0, 1},
	} {
		if err := finite(c.name, c.v, c.lo, c.hi); err != nil {
			return spec, err
		}
	}
	if spec.Color == "" {
		spec.Color = DefaultHairCardColor
	}
	return spec, nil
}

// prepareHairGuides samples each guide's spline, resamples it to segments+1 points evenly spaced by arc length, and moves it so its root lies on the head surface.
func PrepareHairGuides(specs []CurveMeshSpec, segments int, scalp *ScalpSurface) (HairGuideSet, error) {
	set := HairGuideSet{}
	for gi, g := range specs {
		samples, err := SampleCurve(g)
		if err != nil {
			return HairGuideSet{}, fmt.Errorf("scene: hair guide %d: %w", gi, err)
		}
		total := samples[len(samples)-1].ArcLen
		if !(total > 1e-6) {
			return HairGuideSet{}, fmt.Errorf("scene: hair guide %d has no length", gi)
		}
		pts := make([][3]float64, segments+1)
		j := 0
		for k := range pts {
			s := total * float64(k) / float64(segments)
			for j < len(samples)-2 && samples[j+1].ArcLen < s {
				j++
			}
			a, b := samples[j], samples[j+1]
			u := 0.0
			if span := b.ArcLen - a.ArcLen; span > 0 {
				u = max(0, min(1, (s-a.ArcLen)/span))
			}
			pts[k] = scenecore1.CVecLerp(a.Pos, b.Pos, u)
		}
		q, n := scalp.SurfacePoint(pts[0])
		shift := scenecore3.Sub3(q, pts[0])
		set.MaxSnap = max(set.MaxSnap, HcLen(shift))
		for k := range pts {
			pts[k] = HcAddScaled(pts[k], shift, 1)
		}
		pts[0] = q
		set.Points = append(set.Points, pts)
		set.normals = append(set.normals, n)
		set.Lengths = append(set.Lengths, total)
	}
	return set, nil
}

// surfacePoint returns the head surface point nearest p (along the ray from the centre on the default ellipsoid) and its outward normal.
func (s *ScalpSurface) SurfacePoint(p [3]float64) (q, n [3]float64) {
	if !s.Custom {
		u := [3]float64{(p[0] - s.Center[0]) / s.Radii[0], (p[1] - s.Center[1]) / s.Radii[1], (p[2] - s.Center[2]) / s.Radii[2]}
		if HcLen(u) < 1e-12 {
			u = [3]float64{0, 1, 0}
		}
		dir := HcNormalize(u)
		q = [3]float64{s.Center[0] + s.Radii[0]*dir[0], s.Center[1] + s.Radii[1]*dir[1], s.Center[2] + s.Radii[2]*dir[2]}
		return q, HcNormalize([3]float64{dir[0] / s.Radii[0], dir[1] / s.Radii[1], dir[2] / s.Radii[2]})
	}
	ti, _ := s.Bvh.Closest(p, nil)
	t := &s.Bvh.Tris[ti]
	q, _, _ = scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	return q, s.TriNormals[ti]
}

// growHairGuideStrands returns the guides themselves when there are no children, or the children grown from them.
func GrowHairGuideStrands(spec HairGuideSpec, guides HairGuideSet, scalp *ScalpSurface) []HairGuideStrand {
	n := len(guides.Points)
	if spec.Children == 0 {
		out := make([]HairGuideStrand, n)
		for g := range out {
			out[g] = HairGuideStrand{Spine: guides.Points[g], Normal: guides.normals[g], Weights: []guideWeight{{g, 1}}}
		}
		return out
	}

	// neighbours[g] lists the other guides by distance between roots, nearest first.
	neighbours := make([][]int, n)
	for g := range n {
		others := make([]int, 0, n-1)
		for o := range n {
			if o != g {
				others = append(others, o)
			}
		}
		slices.SortStableFunc(others, func(a, b int) int {
			da := HcLen(scenecore3.Sub3(guides.Points[a][0], guides.Points[g][0]))
			db := HcLen(scenecore3.Sub3(guides.Points[b][0], guides.Points[g][0]))
			switch {
			case da < db:
				return -1
			case da > db:
				return 1
			}
			return 0
		})
		neighbours[g] = others
	}

	clearance := 0.004 * scalp.MeanR
	out := make([]HairGuideStrand, spec.Children)
	for i := range out {
		// Each child draws from its own stream, a fixed number of draws, so changing one control leaves the others' draws in place.
		rng := NewHairRNG(spec.Seed ^ int64(uint64(i+1)*0x9e3779b97f4a7c15))
		var r [10]float64
		for k := range r {
			r[k] = rng.Float64()
		}

		var g int
		var candidate [3]float64
		if spec.ChildMode == HairChildModeSimple {
			g = i % n
			candidate = discAround(guides.Points[g][0], guides.normals[g], spec.ChildRadius*math.Sqrt(r[1]), 2*math.Pi*r[2])
		} else {
			g = min(int(r[0]*float64(n)), n-1)
			root := guides.Points[g][0]
			switch nb := neighbours[g]; {
			case len(nb) >= 2:
				s := math.Sqrt(r[1])
				w0, w1, w2 := 1-s, s*(1-r[2]), s*r[2]
				a, b := guides.Points[nb[0]][0], guides.Points[nb[1]][0]
				candidate = [3]float64{
					w0*root[0] + w1*a[0] + w2*b[0],
					w0*root[1] + w1*a[1] + w2*b[1],
					w0*root[2] + w1*a[2] + w2*b[2],
				}
			case len(nb) == 1:
				candidate = scenecore1.CVecLerp(root, guides.Points[nb[0]][0], r[1])
			default:
				candidate = discAround(root, guides.normals[g], spec.ChildRadius*math.Sqrt(r[1]), 2*math.Pi*r[2])
			}
		}
		root, normal := scalp.SurfacePoint(candidate)

		var weights []guideWeight
		if spec.ChildMode == HairChildModeSimple {
			weights = []guideWeight{{g, 1}}
		} else {
			weights = guideBlendWeights(root, guides)
		}
		dom := weights[0].Guide

		lengthScale := 1 - spec.LengthRandom*r[3]
		rough1 := unitFromDraws(r[4], r[5])
		rough2 := unitFromDraws(r[6], r[7])

		segs := len(guides.Points[0]) - 1
		base := make([][3]float64, segs+1)
		for k := range base {
			var off [3]float64
			for _, w := range weights {
				d := scenecore3.Sub3(guides.Points[w.Guide][k], guides.Points[w.Guide][0])
				off = HcAddScaled(off, d, w.Weight)
			}
			base[k] = HcAddScaled(root, off, lengthScale)
		}

		spine := make([][3]float64, segs+1)
		spine[0] = root
		frameU, frameV := strandFrames(base, normal)
		for k := 1; k <= segs; k++ {
			t := float64(k) / float64(segs)
			p := base[k]
			if spec.Clump != 0 {
				p = HcAddScaled(p, scenecore3.Sub3(guides.Points[dom][k], p), spec.Clump*t)
			}
			if spec.Kink > 0 {
				ang := 2 * math.Pi * spec.KinkFrequency * t
				amp := spec.Kink * smoothstep01(0, 0.2, t)
				p = HcAddScaled(p, frameU[k], amp*math.Cos(ang))
				p = HcAddScaled(p, frameV[k], amp*math.Sin(ang))
			}
			if spec.Roughness > 0 {
				amp := spec.Roughness * t * 0.5
				p = HcAddScaled(p, rough1, amp*math.Sin(3*math.Pi*t+2*math.Pi*r[8]))
				p = HcAddScaled(p, rough2, amp*math.Sin(7*math.Pi*t+2*math.Pi*r[9]))
			}
			p, _ = scalp.pushOutside(p, clearance)
			spine[k] = p
		}
		out[i] = HairGuideStrand{Spine: spine, Normal: normal, Weights: weights}
	}
	return out
}

// guideBlendWeights weights the guides whose roots lie nearest root by inverse squared distance, heaviest first.
func guideBlendWeights(root [3]float64, guides HairGuideSet) []guideWeight {
	type cand struct {
		guide int
		d2    float64
	}
	cands := make([]cand, len(guides.Points))
	for g, pts := range guides.Points {
		d := scenecore3.Sub3(pts[0], root)
		cands[g] = cand{g, scenecore3.Dot3(d, d)}
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		switch {
		case a.d2 < b.d2:
			return -1
		case a.d2 > b.d2:
			return 1
		}
		return 0
	})
	cands = cands[:min(hairGuideNeighbours, len(cands))]
	if cands[0].d2 < 1e-16 {
		return []guideWeight{{cands[0].guide, 1}}
	}
	weights := make([]guideWeight, len(cands))
	sum := 0.0
	for j, c := range cands {
		weights[j] = guideWeight{c.guide, 1 / c.d2}
		sum += weights[j].Weight
	}
	for j := range weights {
		weights[j].Weight /= sum
	}
	return weights
}

// strandFrames parallel-transports a frame perpendicular to the polyline, starting from the root normal, for the kink curl.
func strandFrames(pts [][3]float64, rootNormal [3]float64) (us, vs [][3]float64) {
	n := len(pts)
	us = make([][3]float64, n)
	vs = make([][3]float64, n)
	tangent := func(k int) [3]float64 {
		a, b := max(k-1, 0), min(k+1, n-1)
		d := scenecore3.Sub3(pts[b], pts[a])
		if HcLen(d) < 1e-12 {
			return rootNormal
		}
		return HcNormalize(d)
	}
	t := tangent(0)
	ref := [3]float64{0, 1, 0}
	if math.Abs(scenecore3.Dot3(ref, t)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := HcNormalize(scenecore3.Cross3(t, ref))
	for k := range n {
		t = tangent(k)
		u = HcAddScaled(u, t, -scenecore3.Dot3(u, t))
		if HcLen(u) < 1e-9 {
			u = HcNormalize(scenecore3.Cross3(t, ref))
		}
		u = HcNormalize(u)
		us[k], vs[k] = u, scenecore3.Cross3(t, u)
	}
	return us, vs
}

// discAround is the point radius from c in the plane perpendicular to normal, at angle ang.
func discAround(c, normal [3]float64, radius, ang float64) [3]float64 {
	ref := [3]float64{0, 1, 0}
	if math.Abs(scenecore3.Dot3(ref, normal)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := HcNormalize(scenecore3.Cross3(normal, ref))
	v := scenecore3.Cross3(normal, u)
	p := HcAddScaled(c, u, radius*math.Cos(ang))
	return HcAddScaled(p, v, radius*math.Sin(ang))
}

// unitFromDraws maps two uniform draws to a uniformly distributed unit vector.
func unitFromDraws(a, b float64) [3]float64 {
	z := 2*a - 1
	r := math.Sqrt(max(0, 1-z*z))
	phi := 2 * math.Pi * b
	return [3]float64{r * math.Cos(phi), r * math.Sin(phi), z}
}
