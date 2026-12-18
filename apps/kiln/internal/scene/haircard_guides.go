package scene

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
	hairGuideStyle = "guides"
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
	guide  int
	weight float64
}

// hairGuideStrand is one strand to put a card on: a guide itself, or a child grown from guides.
type hairGuideStrand struct {
	spine   [][3]float64
	normal  [3]float64
	weights []guideWeight
}

// hairGuideSet is the guides resampled to the card segments and snapped onto the head.
type hairGuideSet struct {
	points  [][][3]float64
	normals [][3]float64
	lengths []float64
	maxSnap float64
}

// BuildHairCardsFromGuides grows game hair cards along guide curves rooted on the default head or a custom head mesh, optionally as interpolated or simple child strands with clump, roughness, kink and length variation.
func BuildHairCardsFromGuides(spec HairGuideSpec) (*Scene, HairCardStats, HairGuideStats, error) {
	norm, err := normalizeHairGuideSpec(spec)
	if err != nil {
		return nil, HairCardStats{}, HairGuideStats{}, err
	}
	baseColor, err := parseCurveColor(norm.Color)
	if err != nil {
		return nil, HairCardStats{}, HairGuideStats{}, fmt.Errorf("scene: hair color: %w", err)
	}
	var scalp *scalpSurface
	if strings.TrimSpace(norm.HeadPath) != "" {
		if scalp, err = newCustomScalp(norm.HeadPath); err != nil {
			return nil, HairCardStats{}, HairGuideStats{}, err
		}
	} else {
		scalp = newDefaultScalp()
	}
	if norm.ChildRadius == 0 {
		norm.ChildRadius = 0.25 * scalp.meanR
	}
	width := norm.Width
	if width == 0 {
		width = 0.3 * scalp.meanR
	}

	guides, err := prepareHairGuides(norm.Guides, norm.Segments, scalp)
	if err != nil {
		return nil, HairCardStats{}, HairGuideStats{}, err
	}
	strands := growHairGuideStrands(norm, guides, scalp)

	const acrossVerts = 3
	totalVerts := len(strands) * (norm.Segments + 1) * acrossVerts
	positions := make([]math3d.Vec3, 0, totalVerts)
	normals := make([]math3d.Vec3, 0, totalVerts)
	uvs := make([]math3d.Vec2, 0, totalVerts)
	vcolors := make([]math3d.Vec4, 0, totalVerts)
	indices := make([]uint32, 0, len(strands)*norm.Segments*(acrossVerts-1)*6)
	boundsMin := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	groom := &HairGroom{Strands: make([]HairStrand, 0, len(strands))}
	for i, s := range strands {
		groom.Strands = append(groom.Strands, newHairStrand(s.spine, width, 0.1, scalp.center))
		plan := strandPlan{rootPos: s.spine[0], rootNormal: s.normal}
		if len(strands) > 1 {
			plan.strandID = float64(i) / float64(len(strands)-1)
		}
		emitHairRibbon(s.spine, plan, scalp, width, 0.1, &positions, &normals, &uvs, &vcolors, &indices, &boundsMin, &boundsMax)
	}

	mesh := render3d.Mesh{Positions: positions, Normals: normals, UVs: uvs, Indices: indices, LinearColors: vcolors}
	if err := regeneratePartTangents(&mesh); err != nil {
		return nil, HairCardStats{}, HairGuideStats{}, fmt.Errorf("scene: haircard tangents: %w", err)
	}
	mat := scenemodel.Material{BaseColor: baseColor, Roughness: DefaultHairCardRoughness, DoubleSided: true}

	nodeName := norm.Name
	if nodeName == "" {
		nodeName = "hair_guides"
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, HairCardStats{}, HairGuideStats{}, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Material: mat, VertexColors: vcolors}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	if norm.Children > 0 {
		for _, g := range guides.points {
			groom.Guides = append(groom.Guides, newHairStrand(g, width, 0.1, scalp.center))
		}
	}
	sc := &Scene{Path: nodeName + ".glb", Built: built, MaterialNames: map[uint32]string{1: nodeName + "_mat"}, hairGroom: groom}

	meanLen := 0.0
	for _, l := range guides.lengths {
		meanLen += l
	}
	meanLen /= float64(len(guides.lengths))
	stats := HairCardStats{
		Mode:            HairCardModeCards,
		Style:           hairGuideStyle,
		CustomHead:      scalp.custom,
		Strands:         len(strands),
		Segments:        norm.Segments,
		Width:           round6(width),
		Length:          round6(meanLen),
		Seed:            norm.Seed,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Bounds:          Box{Min: roundVec(boundsMin), Max: roundVec(boundsMax)},
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(mesh.LinearColors) == len(mesh.Positions),
		DoubleSided:     mat.DoubleSided,
	}
	gstats := HairGuideStats{
		Guides:       len(guides.points),
		Children:     norm.Children,
		Clump:        round6(norm.Clump),
		Roughness:    round6(norm.Roughness),
		Kink:         round6(norm.Kink),
		LengthRandom: round6(norm.LengthRandom),
		MaxRootSnap:  round6(guides.maxSnap),
	}
	if norm.Children > 0 {
		gstats.ChildMode = norm.ChildMode
		gstats.ChildRadius = round6(norm.ChildRadius)
		gstats.KinkFrequency = round6(norm.KinkFrequency)
	}
	return sc, stats, gstats, nil
}

func normalizeHairGuideSpec(spec HairGuideSpec) (HairGuideSpec, error) {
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
func prepareHairGuides(specs []CurveMeshSpec, segments int, scalp *scalpSurface) (hairGuideSet, error) {
	set := hairGuideSet{}
	for gi, g := range specs {
		samples, err := SampleCurve(g)
		if err != nil {
			return hairGuideSet{}, fmt.Errorf("scene: hair guide %d: %w", gi, err)
		}
		total := samples[len(samples)-1].ArcLen
		if !(total > 1e-6) {
			return hairGuideSet{}, fmt.Errorf("scene: hair guide %d has no length", gi)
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
			pts[k] = cVecLerp(a.Pos, b.Pos, u)
		}
		q, n := scalp.surfacePoint(pts[0])
		shift := sub3(q, pts[0])
		set.maxSnap = max(set.maxSnap, hcLen(shift))
		for k := range pts {
			pts[k] = hcAddScaled(pts[k], shift, 1)
		}
		pts[0] = q
		set.points = append(set.points, pts)
		set.normals = append(set.normals, n)
		set.lengths = append(set.lengths, total)
	}
	return set, nil
}

// surfacePoint returns the head surface point nearest p (along the ray from the centre on the default ellipsoid) and its outward normal.
func (s *scalpSurface) surfacePoint(p [3]float64) (q, n [3]float64) {
	if !s.custom {
		u := [3]float64{(p[0] - s.center[0]) / s.radii[0], (p[1] - s.center[1]) / s.radii[1], (p[2] - s.center[2]) / s.radii[2]}
		if hcLen(u) < 1e-12 {
			u = [3]float64{0, 1, 0}
		}
		dir := hcNormalize(u)
		q = [3]float64{s.center[0] + s.radii[0]*dir[0], s.center[1] + s.radii[1]*dir[1], s.center[2] + s.radii[2]*dir[2]}
		return q, hcNormalize([3]float64{dir[0] / s.radii[0], dir[1] / s.radii[1], dir[2] / s.radii[2]})
	}
	ti, _ := s.bvh.closest(p, nil)
	t := &s.bvh.tris[ti]
	q, _, _ = closestPointOnTri(p, t[0], t[1], t[2])
	return q, s.triNormals[ti]
}

// growHairGuideStrands returns the guides themselves when there are no children, or the children grown from them.
func growHairGuideStrands(spec HairGuideSpec, guides hairGuideSet, scalp *scalpSurface) []hairGuideStrand {
	n := len(guides.points)
	if spec.Children == 0 {
		out := make([]hairGuideStrand, n)
		for g := range out {
			out[g] = hairGuideStrand{spine: guides.points[g], normal: guides.normals[g], weights: []guideWeight{{g, 1}}}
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
			da := hcLen(sub3(guides.points[a][0], guides.points[g][0]))
			db := hcLen(sub3(guides.points[b][0], guides.points[g][0]))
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

	clearance := 0.004 * scalp.meanR
	out := make([]hairGuideStrand, spec.Children)
	for i := range out {
		// Each child draws from its own stream, a fixed number of draws, so changing one control leaves the others' draws in place.
		rng := newHairRNG(spec.Seed ^ int64(uint64(i+1)*0x9e3779b97f4a7c15))
		var r [10]float64
		for k := range r {
			r[k] = rng.float64()
		}

		var g int
		var candidate [3]float64
		if spec.ChildMode == HairChildModeSimple {
			g = i % n
			candidate = discAround(guides.points[g][0], guides.normals[g], spec.ChildRadius*math.Sqrt(r[1]), 2*math.Pi*r[2])
		} else {
			g = min(int(r[0]*float64(n)), n-1)
			root := guides.points[g][0]
			switch nb := neighbours[g]; {
			case len(nb) >= 2:
				s := math.Sqrt(r[1])
				w0, w1, w2 := 1-s, s*(1-r[2]), s*r[2]
				a, b := guides.points[nb[0]][0], guides.points[nb[1]][0]
				candidate = [3]float64{
					w0*root[0] + w1*a[0] + w2*b[0],
					w0*root[1] + w1*a[1] + w2*b[1],
					w0*root[2] + w1*a[2] + w2*b[2],
				}
			case len(nb) == 1:
				candidate = cVecLerp(root, guides.points[nb[0]][0], r[1])
			default:
				candidate = discAround(root, guides.normals[g], spec.ChildRadius*math.Sqrt(r[1]), 2*math.Pi*r[2])
			}
		}
		root, normal := scalp.surfacePoint(candidate)

		var weights []guideWeight
		if spec.ChildMode == HairChildModeSimple {
			weights = []guideWeight{{g, 1}}
		} else {
			weights = guideBlendWeights(root, guides)
		}
		dom := weights[0].guide

		lengthScale := 1 - spec.LengthRandom*r[3]
		rough1 := unitFromDraws(r[4], r[5])
		rough2 := unitFromDraws(r[6], r[7])

		segs := len(guides.points[0]) - 1
		base := make([][3]float64, segs+1)
		for k := range base {
			var off [3]float64
			for _, w := range weights {
				d := sub3(guides.points[w.guide][k], guides.points[w.guide][0])
				off = hcAddScaled(off, d, w.weight)
			}
			base[k] = hcAddScaled(root, off, lengthScale)
		}

		spine := make([][3]float64, segs+1)
		spine[0] = root
		frameU, frameV := strandFrames(base, normal)
		for k := 1; k <= segs; k++ {
			t := float64(k) / float64(segs)
			p := base[k]
			if spec.Clump != 0 {
				p = hcAddScaled(p, sub3(guides.points[dom][k], p), spec.Clump*t)
			}
			if spec.Kink > 0 {
				ang := 2 * math.Pi * spec.KinkFrequency * t
				amp := spec.Kink * smoothstep01(0, 0.2, t)
				p = hcAddScaled(p, frameU[k], amp*math.Cos(ang))
				p = hcAddScaled(p, frameV[k], amp*math.Sin(ang))
			}
			if spec.Roughness > 0 {
				amp := spec.Roughness * t * 0.5
				p = hcAddScaled(p, rough1, amp*math.Sin(3*math.Pi*t+2*math.Pi*r[8]))
				p = hcAddScaled(p, rough2, amp*math.Sin(7*math.Pi*t+2*math.Pi*r[9]))
			}
			p, _ = scalp.pushOutside(p, clearance)
			spine[k] = p
		}
		out[i] = hairGuideStrand{spine: spine, normal: normal, weights: weights}
	}
	return out
}

// guideBlendWeights weights the guides whose roots lie nearest root by inverse squared distance, heaviest first.
func guideBlendWeights(root [3]float64, guides hairGuideSet) []guideWeight {
	type cand struct {
		guide int
		d2    float64
	}
	cands := make([]cand, len(guides.points))
	for g, pts := range guides.points {
		d := sub3(pts[0], root)
		cands[g] = cand{g, dot3(d, d)}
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
		sum += weights[j].weight
	}
	for j := range weights {
		weights[j].weight /= sum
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
		d := sub3(pts[b], pts[a])
		if hcLen(d) < 1e-12 {
			return rootNormal
		}
		return hcNormalize(d)
	}
	t := tangent(0)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dot3(ref, t)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := hcNormalize(cross3(t, ref))
	for k := range n {
		t = tangent(k)
		u = hcAddScaled(u, t, -dot3(u, t))
		if hcLen(u) < 1e-9 {
			u = hcNormalize(cross3(t, ref))
		}
		u = hcNormalize(u)
		us[k], vs[k] = u, cross3(t, u)
	}
	return us, vs
}

// discAround is the point radius from c in the plane perpendicular to normal, at angle ang.
func discAround(c, normal [3]float64, radius, ang float64) [3]float64 {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dot3(ref, normal)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := hcNormalize(cross3(normal, ref))
	v := cross3(normal, u)
	p := hcAddScaled(c, u, radius*math.Cos(ang))
	return hcAddScaled(p, v, radius*math.Sin(ang))
}

// unitFromDraws maps two uniform draws to a uniformly distributed unit vector.
func unitFromDraws(a, b float64) [3]float64 {
	z := 2*a - 1
	r := math.Sqrt(max(0, 1-z*z))
	phi := 2 * math.Pi * b
	return [3]float64{r * math.Cos(phi), r * math.Sin(phi), z}
}
