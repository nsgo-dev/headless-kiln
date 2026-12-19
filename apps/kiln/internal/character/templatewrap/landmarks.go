package templatewrap

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// LandmarksVersion is the *.landmarks.yaml version ParseLandmarks reads.
const LandmarksVersion = 1

// MaxLandmarks bounds a landmark file.
const MaxLandmarks = 512

// Landmarks is a *.landmarks.yaml file: pairs of points that must meet when the template is wrapped onto the target.
type Landmarks struct {
	Version int `yaml:"version"`
	// Auto adds a landmark pair for every landmark autorig's humanoid fit finds on both meshes.
	Auto string `yaml:"auto"`
	// Weight scales how strongly every pair pulls, 1 by default.
	Weight    float64    `yaml:"weight"`
	Landmarks []Landmark `yaml:"landmarks"`
}

// Landmark is one pair: a place on the template and the place on the target it must land on.
type Landmark struct {
	Name     string `yaml:"name"`
	Template Anchor `yaml:"template"`
	Target   Anchor `yaml:"target"`
}

// Anchor names a place on a mesh by vertex index or by point.
type Anchor struct {
	Vertex *int        `yaml:"vertex"`
	Point  *[3]float64 `yaml:"point"`
}

// AutoNone and AutoHumanoid are the values Landmarks.Auto and Options.Auto take.
const (
	AutoNone     = "none"
	AutoHumanoid = "humanoid"
)

// ParseLandmarks decodes and checks a *.landmarks.yaml file, refusing unknown keys.
func ParseLandmarks(data []byte) (*Landmarks, error) {
	var l Landmarks
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&l); err != nil && err != io.EOF {
		return nil, fmt.Errorf("parse landmarks: %w", err)
	}
	if err := l.Validate(); err != nil {
		return nil, err
	}
	return &l, nil
}

// Validate reports every problem with l, or nil.
func (l *Landmarks) Validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if l.Version != LandmarksVersion {
		bad("version must be %d, got %d", LandmarksVersion, l.Version)
	}
	if l.Auto != "" && l.Auto != AutoNone && l.Auto != AutoHumanoid {
		bad("auto must be %s or %s, got %q", AutoNone, AutoHumanoid, l.Auto)
	}
	if l.Weight < 0 || math.IsNaN(l.Weight) || math.IsInf(l.Weight, 0) {
		bad("weight must be a finite number >= 0, got %v", l.Weight)
	}
	if len(l.Landmarks) > MaxLandmarks {
		bad("%d landmarks, more than %d", len(l.Landmarks), MaxLandmarks)
	}
	names := map[string]bool{}
	for i, lm := range l.Landmarks {
		where := "landmarks[" + strconv.Itoa(i) + "]"
		if lm.Name != "" {
			where += " (" + lm.Name + ")"
			if names[lm.Name] {
				bad("%s: the name is used twice", where)
			}
			names[lm.Name] = true
		}
		for _, sa := range []struct {
			side string
			a    Anchor
		}{{"template", lm.Template}, {"target", lm.Target}} {
			switch {
			case (sa.a.Vertex == nil) == (sa.a.Point == nil):
				bad("%s: %s needs exactly one of vertex or point", where, sa.side)
			case sa.a.Vertex != nil && *sa.a.Vertex < 0:
				bad("%s: %s vertex %d is negative", where, sa.side, *sa.a.Vertex)
			case sa.a.Point != nil:
				for _, c := range sa.a.Point {
					if math.IsNaN(c) || math.IsInf(c, 0) {
						bad("%s: %s point is not finite", where, sa.side)
						break
					}
				}
			}
		}
	}
	return errors.Join(errs...)
}

// LandmarksFormat describes the *.landmarks.yaml file, reflected from the Go types ParseLandmarks decodes, for kiln spec landmarks.
func LandmarksFormat() (*formspec.Format, error) {
	names := map[string]string{"Landmarks": "File"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[Landmarks](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Landmarks.version":   {Required: true, Doc: strconv.Itoa(LandmarksVersion)},
			"Landmarks.auto":      {Default: AutoNone, Enum: []string{AutoNone, AutoHumanoid}, Doc: "humanoid adds a pair for every joint landmark kiln rig's fit finds on both meshes, standing along +Y and facing +Z"},
			"Landmarks.weight":    {Default: "1", Doc: "how strongly every pair pulls against the surface fit"},
			"Landmarks.landmarks": {Doc: "up to " + strconv.Itoa(MaxLandmarks) + " pairs; three or more not on one line align the template by them"},
			"Landmark.name":       {Doc: "unique; reported with the pair's error"},
			"Landmark.template":   {Required: true, Doc: "the place on the template"},
			"Landmark.target":     {Required: true, Doc: "the place on the target it lands on"},
			"Anchor.vertex":       {Doc: "vertex index, counting the vertices of the model's visible parts in drawable then part order, as kiln mesh lists them"},
			"Anchor.point":        {Unit: "m", Doc: "a point in the loaded model's world frame; on the template, the surface point nearest it, or the point itself when it lies inside the mesh"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "landmarks",
		Title: "kiln landmarks: *.landmarks.yaml, pairs of points that meet when kiln wrap fits a template onto a target; pass with kiln wrap <template> <target> -landmarks <file>",
		Notes: []string{
			"Types: s string, i integer, n number, vN N numbers, [t] list. ! required, =default. Each anchor takes exactly one of vertex or point.",
		},
		Root:    root,
		Example: landmarksExample,
	}, nil
}

const landmarksExample = `version: 1
auto: humanoid
landmarks:
  - name: chin
    template: {vertex: 412}
    target: {point: [0, 1.38, 0.09]}
  - name: leftToe
    template: {point: [0.09, 0.01, 0.13]}
    target: {point: [0.11, 0.0, 0.16]}
`

// pair is a resolved landmark: an affine combination of template vertices and the target point it must reach.
type pair struct {
	name   string
	idx    []int32
	w      []float64
	target v3
	weight float64
	// auto marks a pair guessed from the two meshes' shapes, which steers only the stiff steps.
	auto bool
}

func (p *pair) eval(pos []v3) v3 {
	var r v3
	for k, i := range p.idx {
		r = add(r, scale(pos[i], p.w[k]))
	}
	return r
}

// resolveLandmarks turns a landmark file's pairs into pairs on the welded template surface.
func resolveLandmarks(l *Landmarks, tpl *surface, tgt *targetSurface, tgtVertex func(int) (v3, bool)) ([]pair, error) {
	var out []pair
	weight := 1.0
	if l.Weight > 0 {
		weight = l.Weight
	}
	for i, lm := range l.Landmarks {
		name := lm.Name
		if name == "" {
			name = "landmarks[" + strconv.Itoa(i) + "]"
		}
		var p pair
		p.name, p.weight = name, weight
		switch {
		case lm.Template.Vertex != nil:
			v := *lm.Template.Vertex
			if v >= len(tpl.first) {
				return nil, fmt.Errorf("landmark %s: template vertex %d is past the template's %d vertices", name, v, len(tpl.first))
			}
			p.idx, p.w = []int32{tpl.first[v]}, []float64{1}
		default:
			p.idx, p.w = tpl.anchorAt(*lm.Template.Point, nil)
		}
		switch {
		case lm.Target.Vertex != nil:
			q, ok := tgtVertex(*lm.Target.Vertex)
			if !ok {
				return nil, fmt.Errorf("landmark %s: target vertex %d is past the target's vertices", name, *lm.Target.Vertex)
			}
			p.target = q
		default:
			p.target = *lm.Target.Point
		}
		out = append(out, p)
	}
	return out, nil
}

// anchorAt expresses q as a combination of nearby template vertices that moves with the surface: the barycentric weights of the nearest triangle when q lies on the surface, else affine weights over the nearest vertices that reproduce q exactly, which carry it through any affine change of its neighbourhood, as a joint inside a limb should follow the limb. pool, when not nil, limits the vertices taken.
func (s *surface) anchorAt(q v3, pool []int32) ([]int32, []float64) {
	lo, hi := bounds(s.pos)
	diag := dist(lo, hi)
	if pool == nil {
		bi, bd := -1, math.Inf(1)
		var bw [3]float64
		for ti, t := range s.tris {
			c, w := closestOnTri(q, s.pos[t[0]], s.pos[t[1]], s.pos[t[2]])
			if d := dist(c, q); d < bd {
				bi, bd, bw = ti, d, w
			}
		}
		if bi >= 0 && bd <= 1e-4*diag {
			t := s.tris[bi]
			return []int32{t[0], t[1], t[2]}, []float64{bw[0], bw[1], bw[2]}
		}
	}
	cand := pool
	if cand == nil {
		cand = make([]int32, len(s.pos))
		for i := range cand {
			cand[i] = int32(i)
		}
	}
	return affineWeights(q, s.pos, cand, 32)
}

// affineWeights picks the k vertices of cand nearest q and solves for the smallest weights, favouring the nearest, that sum to one and reproduce q (min sum w_i^2/g_i subject to sum w_i = 1 and sum w_i p_i = q, g_i a Gaussian of the distance).
func affineWeights(q v3, pos []v3, cand []int32, k int) ([]int32, []float64) {
	type nd struct {
		i int32
		d float64
	}
	ns := make([]nd, len(cand))
	for j, i := range cand {
		ns[j] = nd{i, dist(pos[i], q)}
	}
	slices.SortFunc(ns, func(a, b nd) int {
		if a.d != b.d {
			if a.d < b.d {
				return -1
			}
			return 1
		}
		return int(a.i - b.i)
	})
	ns = ns[:min(k, len(ns))]
	if len(ns) == 0 {
		return nil, nil
	}
	h := ns[len(ns)-1].d
	if h <= 0 {
		h = 1
	}
	g := make([]float64, len(ns))
	var a [4][4]float64
	for j, n := range ns {
		g[j] = math.Exp(-(n.d / h) * (n.d / h))
		d := sub(pos[n.i], q)
		c := [4]float64{d[0], d[1], d[2], 1}
		for r := range 4 {
			for cc := range 4 {
				a[r][cc] += g[j] * c[r] * c[cc]
			}
		}
	}
	// A small ridge keeps a flat neighbourhood solvable: the weights then reproduce q in the plane and come as close as they can off it.
	tr := a[0][0] + a[1][1] + a[2][2]
	for r := range 3 {
		a[r][r] += 1e-6 * tr
	}
	inv, ok := inverse4(a)
	idx := make([]int32, len(ns))
	w := make([]float64, len(ns))
	if !ok {
		for j, n := range ns {
			idx[j], w[j] = n.i, 1/float64(len(ns))
		}
		return idx, w
	}
	lam := [4]float64{inv[0][3], inv[1][3], inv[2][3], inv[3][3]}
	sum := 0.0
	for j, n := range ns {
		d := sub(pos[n.i], q)
		c := [4]float64{d[0], d[1], d[2], 1}
		v := 0.0
		for r := range 4 {
			v += c[r] * lam[r]
		}
		idx[j], w[j] = n.i, g[j]*v
		sum += w[j]
	}
	if sum != 0 {
		for j := range w {
			w[j] /= sum
		}
	}
	return idx, w
}

// autoPairs fits autorig's humanoid landmarks to both meshes and pairs every joint landmark both fits detected, rather than estimated from body proportions.
func autoPairs(tpl *surface, tgt *targetSurface, weight float64) ([]pair, []string, error) {
	fit := func(pos []v3, tris [][3]int32) (map[string]autorig.Landmark, error) {
		m := autorig.Mesh{Positions: pos, Triangles: tris}
		r, err := autorig.Humanoid(m, autorig.Options{LandmarksOnly: true})
		if err != nil {
			return nil, err
		}
		out := map[string]autorig.Landmark{}
		for _, l := range r.Landmarks {
			out[l.Name] = l
		}
		return out, nil
	}
	a, err := fit(tpl.pos, tpl.tris)
	if err != nil {
		return nil, nil, fmt.Errorf("auto landmarks on the template: %w", err)
	}
	b, err := fit(tgt.pos, tgt.tris)
	if err != nil {
		return nil, nil, fmt.Errorf("auto landmarks on the target: %w", err)
	}
	var out []pair
	var skipped []string
	for _, name := range autorig.LandmarkNames {
		la, oka := a[name]
		lb, okb := b[name]
		if !oka || !okb || la.Source != autorig.Detected || lb.Source != autorig.Detected {
			skipped = append(skipped, name)
			continue
		}
		idx, w := tpl.anchorAt(la.Pos, allVertices(len(tpl.pos)))
		out = append(out, pair{name: "auto:" + name, idx: idx, w: w, target: lb.Pos, weight: weight, auto: true})
	}
	return out, skipped, nil
}

func allVertices(n int) []int32 {
	out := make([]int32, n)
	for i := range out {
		out[i] = int32(i)
	}
	return out
}
