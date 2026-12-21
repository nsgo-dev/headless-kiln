package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AttributeOp selects how an attribute step computes its per-vertex values.
type AttributeOp string

const (
	AttrSet       AttributeOp = "set"
	AttrRead      AttributeOp = "read"
	AttrMath      AttributeOp = "math"
	AttrCurvature AttributeOp = "curvature"
	AttrAO        AttributeOp = "ao"
	AttrNoise     AttributeOp = "noise"
	AttrDistance  AttributeOp = "distance"
)

// attrMaskPrefix marks a step mask that reads a named attribute instead of a vertex group.
const attrMaskPrefix = "attr:"

var attrNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// AttributeSpec configures an attribute step, which stores one float per vertex of every visible part under Name for later steps to read as a mask (mask: attr:<name>) or a math operand. The step's own mask blends the new values over the attribute's previous ones (0 where it had none).
type AttributeSpec struct {
	Name string      `yaml:"name"`
	Op   AttributeOp `yaml:"op"`

	// Value is the constant of op set.
	Value float64 `yaml:"value,omitempty"`

	// Source is the channel op read copies: joint:<name> (skin weight), color:r|g|b|a (COLOR_0, 1 without one) or group:<name> (a stack vertex group).
	Source string `yaml:"source,omitempty"`

	// Math is op math's function: add, subtract, multiply, divide, min, max and power of A and B, or invert (1 - A), abs and clamp (to [0, 1]) of A. Each operand is a number or the name of an attribute.
	Math string `yaml:"math,omitempty"`
	A    string `yaml:"a,omitempty"`
	B    string `yaml:"b,omitempty"`

	// Samples and AODistance configure op ao as kiln vcolor's -samples and -ao-distance do.
	Samples    int     `yaml:"samples,omitempty"`
	AODistance float64 `yaml:"aoDistance,omitempty"`

	// Kind (fbm, voronoi or wave), Scale (frequency per metre, default 1) and Seed configure op noise, mapped to [0, 1].
	Kind  scenemesh.DisplaceKind `yaml:"kind,omitempty"`
	Scale float64                `yaml:"scale,omitempty"`
	Seed  int64                  `yaml:"seed,omitempty"`

	// Target, Mode, Nearest, MinDist and MaxDist configure op distance as kiln vweight's proximity does: the weight is 0 at MinDist and 1 at MaxDist (default 1) from the target node's origin or geometry.
	Target  string                           `yaml:"target,omitempty"`
	Mode    scenevertex.VWeightProximityMode `yaml:"mode,omitempty"`
	Nearest string                           `yaml:"nearest,omitempty"`
	MinDist float64                          `yaml:"minDist,omitempty"`
	MaxDist *float64                         `yaml:"maxDist,omitempty"`
}

// AttributeReport summarizes the values an attribute step stored.
type AttributeReport struct {
	Name     string      `json:"name"`
	Op       AttributeOp `json:"op"`
	Parts    int         `json:"parts"`
	Vertices int         `json:"vertices"`
	Min      float64     `json:"min"`
	Max      float64     `json:"max"`
	Mean     float64     `json:"mean"`
}

var attrBinaryMath = map[string]bool{"add": true, "subtract": true, "multiply": true, "divide": true, "min": true, "max": true, "power": true}
var attrUnaryMath = map[string]bool{"invert": true, "abs": true, "clamp": true}

func (a AttributeSpec) op() AttributeOp {
	return AttributeOp(strings.ToLower(strings.TrimSpace(string(a.Op))))
}

func (a AttributeSpec) mathFn() string {
	return strings.ToLower(strings.TrimSpace(a.Math))
}

// attrOperand parses a math operand: a finite number, or the name of an attribute. A name comes first, since strconv.ParseFloat also reads names such as inf and nan.
func attrOperand(raw string) (num float64, name string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, "", errors.New("operand is empty")
	}
	if attrNameRE.MatchString(s) {
		return 0, s, nil
	}
	if v, perr := strconv.ParseFloat(s, 64); perr == nil {
		if !scenecore2.FiniteFloat(v) {
			return 0, "", fmt.Errorf("operand %q must be finite", raw)
		}
		return v, "", nil
	}
	return 0, "", fmt.Errorf("operand %q must be a number or an attribute name", raw)
}

// reads returns the attributes a reads.
func (a AttributeSpec) reads() []string {
	if a.op() != AttrMath {
		return nil
	}
	var out []string
	for _, raw := range []string{a.A, a.B} {
		if _, name, err := attrOperand(raw); err == nil && name != "" {
			out = append(out, name)
		}
	}
	return out
}

// distanceSpec is the vweight proximity spec op distance measures with.
func (a AttributeSpec) distanceSpec() scenevertex.VWeightSpec {
	return scenevertex.VWeightSpec{Op: scenevertex.VWeightProximity, Group: "color:r", Target: a.Target, Mode: a.Mode, Nearest: a.Nearest, MinDist: a.MinDist, MaxDist: a.MaxDist}
}

// validateAttributeSpec checks a without the scene or the attributes earlier steps capture.
func validateAttributeSpec(a AttributeSpec, groups map[string]scenecore5.MaskSpec) error {
	if !attrNameRE.MatchString(a.Name) {
		return fmt.Errorf("attribute name %q must be letters, digits and underscores, not starting with a digit", a.Name)
	}
	switch a.op() {
	case AttrSet:
		if !scenecore2.FiniteFloat(a.Value) {
			return errors.New("value must be finite")
		}
	case AttrRead:
		c, err := scenevertex.ParseVWeightChannel(a.Source)
		if err != nil {
			return fmt.Errorf("source: %w", err)
		}
		if c.Kind == scenevertex.VwGroup {
			if _, ok := groups[c.Name]; !ok {
				return fmt.Errorf("source: unknown vertex group %q", c.Name)
			}
		}
	case AttrMath:
		fn := a.mathFn()
		switch {
		case attrBinaryMath[fn]:
			if _, _, err := attrOperand(a.B); err != nil {
				return fmt.Errorf("b: %w", err)
			}
		case attrUnaryMath[fn]:
			if strings.TrimSpace(a.B) != "" {
				return fmt.Errorf("math %s takes only a", fn)
			}
		default:
			return fmt.Errorf("math must be add, subtract, multiply, divide, min, max, power, invert, abs or clamp, got %q", a.Math)
		}
		if _, _, err := attrOperand(a.A); err != nil {
			return fmt.Errorf("a: %w", err)
		}
	case AttrCurvature:
	case AttrAO:
		if a.Samples != 0 && (a.Samples < scenevetclinic.MinVColorAOSamples || a.Samples > scenevetclinic.MaxVColorAOSamples) {
			return fmt.Errorf("samples must be between %d and %d, got %d", scenevetclinic.MinVColorAOSamples, scenevetclinic.MaxVColorAOSamples, a.Samples)
		}
		if !scenecore2.FiniteFloat(a.AODistance) || a.AODistance < 0 {
			return fmt.Errorf("aoDistance must be >= 0, got %v", a.AODistance)
		}
	case AttrNoise:
		switch scenemesh.DisplaceKind(strings.ToLower(strings.TrimSpace(string(a.Kind)))) {
		case "", scenemesh.DisplaceFBM, scenemesh.DisplaceVoronoi, scenemesh.DisplaceWave:
		default:
			return fmt.Errorf("kind must be fbm, voronoi or wave, got %q", a.Kind)
		}
		if !scenecore2.FiniteFloat(a.Scale) || a.Scale < 0 {
			return fmt.Errorf("scale must be >= 0, got %v", a.Scale)
		}
	case AttrDistance:
		if err := scenevertex.ValidateVWeightSpec(a.distanceSpec()); err != nil {
			return err
		}
	default:
		return fmt.Errorf("op must be set, read, math, curvature, ao, noise or distance, got %q", a.Op)
	}
	return nil
}

type attrKey struct {
	d  *scenemodel.Drawable
	pi int
}

// attributeStore holds each captured attribute's values by part. A step that changes a part's vertices leaves values that no longer fit it, which reading reports rather than guessing a transfer.
type attributeStore map[string]map[attrKey][]float64

func (st attributeStore) part(name string, d *scenemodel.Drawable, pi, n int) ([]float64, error) {
	vals, ok := st[name][attrKey{d, pi}]
	if !ok || len(vals) != n {
		return nil, fmt.Errorf("attribute %q does not fit %s part %d: a step since its capture changed the part's vertices, so capture it after that step", name, d.Object, pi)
	}
	return vals, nil
}

// stepMask is a step's resolved mask: a procedural vertex group or a captured attribute, clamped to [0, 1].
type stepMask struct {
	spec  *scenecore5.MaskSpec
	attr  string
	attrs attributeStore
}

// weights returns the mask's weight for every vertex of part pi of d, whose positions and normals m holds in the space bounds measures. A NaN attribute value weighs 0.
func (sm *stepMask) weights(d *scenemodel.Drawable, pi int, m render3d.Mesh, bounds math3d.AABB) ([]float64, error) {
	if sm.spec != nil {
		return EvaluateVertexMask(m, bounds, *sm.spec)
	}
	vals, err := sm.attrs.part(sm.attr, d, pi, len(m.Positions))
	if err != nil {
		return nil, err
	}
	out := make([]float64, len(vals))
	for i, v := range vals {
		if math.IsNaN(v) {
			continue
		}
		out[i] = scenecore1.Clamp01(v)
	}
	return out, nil
}

// resolveMask resolves ref to a step mask reading attrs, or nil when ref is unset.
func resolveMask(spec *ModifierStackSpec, ref MaskRef, attrs attributeStore) (*stepMask, error) {
	if ref.Attribute != "" {
		return &stepMask{attr: ref.Attribute, attrs: attrs}, nil
	}
	ms, err := resolveStepMask(spec, ref)
	if err != nil || ms == nil {
		return nil, err
	}
	return &stepMask{spec: ms}, nil
}

// attrPart is a visible part with vertices that an attribute step writes, with its rest world positions and, when the part has a normal per vertex, its rest world normals.
type attrPart struct {
	key   attrKey
	wpos  []math3d.Vec3
	wnorm []math3d.Vec3
}

// worldMesh returns ap's rest world positions and normals with its part's triangles, the mesh a deformer step's mask sees for the part in world space.
func (ap attrPart) worldMesh() render3d.Mesh {
	return render3d.Mesh{Positions: ap.wpos, Normals: ap.wnorm, Indices: ap.key.d.Parts[ap.key.pi].Mesh.Indices}
}

// applyAttributeStep computes a's values on every visible part of b, blends them over the previous values by mask and stores them in attrs.
func applyAttributeStep(b *scenemodel.Built, spec *ModifierStackSpec, a AttributeSpec, mask *stepMask, attrs attributeStore) (AttributeReport, error) {
	rep := AttributeReport{Name: a.Name, Op: a.op()}
	wposByPart := map[*scenemodel.Part][]math3d.Vec3{}
	wnormByPart := map[*scenemodel.Part][]math3d.Vec3{}
	scenemesh.ForEachRestWorldVertex(b, func(d *scenemodel.Drawable, part, vertex int, wp math3d.Vec3, m math3d.Mat4) {
		p := &d.Parts[part]
		if wposByPart[p] == nil {
			wposByPart[p] = make([]math3d.Vec3, len(p.Mesh.Positions))
		}
		wposByPart[p][vertex] = wp
		if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			return
		}
		if wnormByPart[p] == nil {
			wnormByPart[p] = make([]math3d.Vec3, len(p.Mesh.Positions))
		}
		// Normals go to world space the way scenemesh.EnterWorldSpace takes them there, so a slope group weighs a vertex here as it does on a deformer step.
		n := p.Mesh.Normals[vertex]
		if nm, ok := math3d.NormalMatrix(m); ok {
			if wn := nm.MulVec3(n); wn.LenSq() > 1e-12 {
				n = wn.Norm()
			}
		}
		wnormByPart[p][vertex] = n
	})
	var parts []attrPart
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) == 0 {
				continue
			}
			parts = append(parts, attrPart{key: attrKey{d, pi}, wpos: wposByPart[&d.Parts[pi]], wnorm: wnormByPart[&d.Parts[pi]]})
		}
	}
	if len(parts) == 0 {
		return rep, errors.New("no visible part has vertices")
	}
	bounds, _ := scenemesh.RestWorldBounds(b)

	vals, err := attributeValues(b, spec, a, parts, bounds, wposByPart, attrs)
	if err != nil {
		return rep, err
	}

	out := make(map[attrKey][]float64, len(parts))
	rep.Min, rep.Max = math.Inf(1), math.Inf(-1)
	for i, ap := range parts {
		v := vals[i]
		if mask != nil {
			w, err := mask.weights(ap.key.d, ap.key.pi, ap.worldMesh(), bounds)
			if err != nil {
				return rep, err
			}
			old, err := attrs.part(a.Name, ap.key.d, ap.key.pi, len(v))
			if err != nil {
				old = make([]float64, len(v))
			}
			for k := range v {
				// This form stays finite for finite values of opposite sign, where old + (v-old)*w overflows.
				v[k] = old[k]*(1-w[k]) + v[k]*w[k]
			}
		}
		out[ap.key] = v
		rep.Parts++
		rep.Vertices += len(v)
		for _, x := range v {
			rep.Min, rep.Max = min(rep.Min, x), max(rep.Max, x)
		}
	}
	// Each value is divided before it is added, so a sum of large finite values cannot overflow the mean to infinity.
	n := float64(rep.Vertices)
	for _, ap := range parts {
		for _, x := range out[ap.key] {
			rep.Mean += x / n
		}
	}
	attrs[a.Name] = out
	return rep, nil
}

// attributeValues returns a's unmasked values for each of parts, in order.
func attributeValues(b *scenemodel.Built, spec *ModifierStackSpec, a AttributeSpec, parts []attrPart, bounds math3d.AABB, wposByPart map[*scenemodel.Part][]math3d.Vec3, attrs attributeStore) ([][]float64, error) {
	out := make([][]float64, len(parts))
	n := func(i int) int { return len(parts[i].wpos) }
	switch a.op() {
	case AttrSet:
		for i := range parts {
			v := make([]float64, n(i))
			for k := range v {
				v[k] = a.Value
			}
			out[i] = v
		}

	case AttrRead:
		c, err := scenevertex.ParseVWeightChannel(a.Source)
		if err != nil {
			return nil, err
		}
		joints := map[*scenemodel.Skin]map[string]int{}
		found := c.Kind != scenevertex.VwJoint
		for i, ap := range parts {
			d, p := ap.key.d, &ap.key.d.Parts[ap.key.pi]
			vp := &vwPart{d: d, pi: ap.key.pi, wpos: ap.wpos, wnorm: ap.wnorm}
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) {
				if joints[d.Skin] == nil {
					joints[d.Skin] = scenevertex.VwJointIndex(d.Skin)
				}
				vp.joint = joints[d.Skin]
			}
			if _, ok := vp.joint[c.Name]; ok {
				found = true
			}
			if out[i], _, err = vp.Read(c, spec.VertexGroups, bounds); err != nil {
				return nil, err
			}
		}
		if !found {
			return nil, fmt.Errorf("no visible skinned part has a joint named %q", c.Name)
		}

	case AttrMath:
		operand := func(raw string, i int) ([]float64, error) {
			num, name, err := attrOperand(raw)
			if err != nil {
				return nil, err
			}
			if name != "" {
				return attrs.part(name, parts[i].key.d, parts[i].key.pi, n(i))
			}
			v := make([]float64, n(i))
			for k := range v {
				v[k] = num
			}
			return v, nil
		}
		fn := a.mathFn()
		for i := range parts {
			x, err := operand(a.A, i)
			if err != nil {
				return nil, fmt.Errorf("a: %w", err)
			}
			var y []float64
			if attrBinaryMath[fn] {
				if y, err = operand(a.B, i); err != nil {
					return nil, fmt.Errorf("b: %w", err)
				}
			}
			v := make([]float64, n(i))
			for k := range v {
				v[k] = attrMath(fn, x[k], y, k)
				if math.IsNaN(v[k]) || math.IsInf(v[k], 0) {
					return nil, fmt.Errorf("math %s gives %v for attribute %q at %s part %d vertex %d", fn, v[k], a.Name, parts[i].key.d.Object, parts[i].key.pi, k)
				}
			}
			out[i] = v
		}

	case AttrCurvature, AttrAO:
		return attributeVColorField(a, parts)

	case AttrNoise:
		kind := scenemesh.DisplaceKind(strings.ToLower(strings.TrimSpace(string(a.Kind))))
		scale := a.Scale
		if scale == 0 {
			scale = 1
		}
		seed := uint64(a.Seed)
		for i, ap := range parts {
			v := make([]float64, n(i))
			for k, p := range ap.wpos {
				v[k] = attrNoise(kind, float64(p.X)*scale, float64(p.Y)*scale, float64(p.Z)*scale, seed)
			}
			out[i] = v
		}

	case AttrDistance:
		r, err := a.distanceSpec().Resolve()
		if err != nil {
			return nil, err
		}
		target := scenevertex.VwFindNode(b, r.Node)
		if target == nil {
			return nil, fmt.Errorf("no node named %q", r.Node)
		}
		draws := map[*scenemodel.Drawable]bool{}
		for _, d := range b.Drawables {
			if d != nil && d.Node != nil && scenevertex.VwUnder(d.Node, target) {
				draws[d] = true
			}
		}
		dist := newVWDistance(b, r, target, draws, wposByPart)
		for i, ap := range parts {
			ds := dist.Of(&vwPart{d: ap.key.d, pi: ap.key.pi, wpos: ap.wpos})
			for k := range ds {
				ds[k] = scenevertex.VwDistanceWeight(ds[k], r.MinD, r.MaxD)
			}
			out[i] = ds
		}

	default:
		return nil, fmt.Errorf("unknown attribute op %q", a.Op)
	}
	return out, nil
}

// attrMath applies math function fn to x and, for a binary function, y[k]. Division by zero and a power without a real result give 0, as Blender's math node does.
func attrMath(fn string, x float64, y []float64, k int) float64 {
	switch fn {
	case "invert":
		return 1 - x
	case "abs":
		return math.Abs(x)
	case "clamp":
		return scenecore1.Clamp01(x)
	}
	b := y[k]
	switch fn {
	case "add":
		return x + b
	case "subtract":
		return x - b
	case "multiply":
		return x * b
	case "divide":
		if b == 0 {
			return 0
		}
		return x / b
	case "min":
		return min(x, b)
	case "max":
		return max(x, b)
	case "power":
		r := math.Pow(x, b)
		if math.IsNaN(r) || math.IsInf(r, 0) {
			return 0
		}
		return r
	}
	return 0
}

// attrNoise maps scenemesh's displace noise kinds to [0, 1] at a scaled point.
func attrNoise(kind scenemesh.DisplaceKind, x, y, z float64, seed uint64) float64 {
	switch kind {
	case scenemesh.DisplaceVoronoi:
		f1, _ := scenesculpt.InternalVoronoi3(x, y, z, seed)
		return scenecore1.Clamp01(f1)
	case scenemesh.DisplaceWave:
		return 0.5 + 0.5*math.Sin(2*math.Pi*(x+0.7*y+0.5*z))
	default:
		var sum, norm float64
		amp, freq := 1.0, 1.0
		for oct := range 4 {
			sum += amp * scenesculpt.InternalPerlin3(x*freq, y*freq, z*freq, seed+uint64(oct)*0x9e3779b97f4a7c15)
			norm += amp
			amp *= 0.5
			freq *= 2.0
		}
		return scenecore1.Clamp01(0.5 + 0.5*sum/norm)
	}
}

// attributeVColorField computes curvature or ambient occlusion on every part as kiln vcolor bakes the field into a colour channel: over the parts' world-space positions through their nodes' matrices, AO against every visible triangle.
func attributeVColorField(a AttributeSpec, parts []attrPart) ([][]float64, error) {
	type partData struct {
		m     *render3d.Mesh
		wPos  [][3]float64
		wNorm [][3]float64
		flip  bool
	}
	ao := a.op() == AttrAO
	pds := make([]partData, len(parts))
	var allTris [][3][3]float64
	globalMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	globalMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, ap := range parts {
		d := ap.key.d
		m := &d.Parts[ap.key.pi].Mesh
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := scenecore1.Mat3Det(wm) < 0
		wPos := make([][3]float64, len(m.Positions))
		for k, pos := range m.Positions {
			w := wm.TransformPoint(pos)
			wPos[k] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			for c := range 3 {
				globalMin[c] = min(globalMin[c], wPos[k][c])
				globalMax[c] = max(globalMax[c], wPos[k][c])
			}
		}
		pds[i] = partData{m: m, wPos: wPos, flip: flip}
		if ao {
			pds[i].wNorm = scenevetclinic.ComputeWorldNormals(m, wPos, normalMat, flip)
			scenecore2.ForEachTriangle(*m, func(i0, i1, i2 int) {
				if flip {
					i1, i2 = i2, i1
				}
				allTris = append(allTris, [3][3]float64{wPos[i0], wPos[i1], wPos[i2]})
			})
		}
	}
	samples := a.Samples
	if samples == 0 {
		samples = scenevetclinic.DefaultVColorAOSamples
	}
	var eps, maxDist float64
	var bvh *scenecore7.SurfaceBVH
	if ao {
		bvh = scenecore8.NewSurfaceBVH(allTris)
		eps = max(1e-4, scenevetclinic.VcolorVec3Len(scenecore3.Sub3(globalMax, globalMin))*1e-4)
		maxDist = a.AODistance
		if maxDist <= 0 {
			maxDist = math.Inf(1)
		}
	}
	out := make([][]float64, len(parts))
	for i, pd := range pds {
		topo := scenevetclinic.BuildWeldedTopology(pd.wPos, *pd.m, pd.flip)
		var v []float64
		if ao {
			v = scenevetclinic.ComputeVertexAO(bvh, pd.wPos, pd.wNorm, topo, samples, eps, maxDist, i)
		} else {
			v = scenevetclinic.ComputeVertexCurvature(topo, len(pd.wPos))
		}
		for k := range v {
			v[k] = scenevetclinic.VcolorClamp01(v[k])
		}
		out[i] = v
	}
	return out, nil
}
