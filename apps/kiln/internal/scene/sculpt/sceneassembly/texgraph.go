package sceneassembly

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// TextureGraph is a *.texture.yaml's node graph, the DAG form of a layer stack: nodes are named fields or vectors that read each other in any order, paint steps paint the material's channels in their order, and height names the field the normal map and occlusion derive from.
//
// compileGraph lowers it onto the layer stack's evaluator: the nodes in dependency order, then a PatField layer per paint step and one adding the height, so a graph equal to a stack runs the same arithmetic and bakes the same bytes.
type TextureGraph struct {
	Nodes  []TextureNode  `yaml:"nodes"`
	Paint  []TexturePaint `yaml:"paint,omitempty"`
	Height string         `yaml:"height,omitempty"`
}

// TextureNode is one node of a texture graph: a layer's pattern and shaping keys, or one of the graph's own kinds.
type TextureNode struct {
	Name       string              `yaml:"name"`
	Node       string              `yaml:"node"`
	Period     *scenecore3.TexPair `yaml:"period,omitempty"`
	Octaves    int                 `yaml:"octaves,omitempty"`
	Lacunarity *float64            `yaml:"lacunarity,omitempty"`
	Gain       *float64            `yaml:"gain,omitempty"`
	Seed       *int64              `yaml:"seed,omitempty"`
	Output     string              `yaml:"output,omitempty"`
	Metric     string              `yaml:"metric,omitempty"`
	Smoothness *float64            `yaml:"smoothness,omitempty"`
	Offset     *float64            `yaml:"offset,omitempty"`
	Gap        *float64            `yaml:"gap,omitempty"`
	Bevel      *float64            `yaml:"bevel,omitempty"`
	Jitter     *float64            `yaml:"jitter,omitempty"`
	Count      int                 `yaml:"count,omitempty"`
	Length     *float64            `yaml:"length,omitempty"`
	Width      *float64            `yaml:"width,omitempty"`
	Angle      float64             `yaml:"angle,omitempty"`
	Wave       string              `yaml:"wave,omitempty"`
	Distortion *float64            `yaml:"distortion,omitempty"`
	Detail     int                 `yaml:"detail,omitempty"`
	Scale      *int                `yaml:"scale,omitempty"`
	ScaleY     *int                `yaml:"scaleY,omitempty"`
	Of         []string            `yaml:"of,omitempty"`
	Weights    []float64           `yaml:"weights,omitempty"`
	Bias       float64             `yaml:"bias,omitempty"`
	Warp       string              `yaml:"warp,omitempty"`
	WarpAmount *float64            `yaml:"warpAmount,omitempty"`
	Levels     *[2]float64         `yaml:"levels,omitempty"`
	MapRange   *[4]float64         `yaml:"mapRange,omitempty"`
	MapClamp   *bool               `yaml:"mapClamp,omitempty"`
	MapInterp  string              `yaml:"mapInterp,omitempty"`
	Math       string              `yaml:"math,omitempty"`
	MathValue  *float64            `yaml:"mathValue,omitempty"`
	MathWith   string              `yaml:"mathWith,omitempty"`
	Pow        float64             `yaml:"pow,omitempty"`
	Steps      int                 `yaml:"steps,omitempty"`
	Invert     bool                `yaml:"invert,omitempty"`
	// Vector names the vector node a 2D pattern reads its (u, v) from in place of the texture's UV, or the point a 3D sampler reads in place of the object-space position.
	Vector string `yaml:"vector,omitempty"`
	// Space is a position or normal node's space: object or world.
	Space string `yaml:"space,omitempty"`
	// Frequency multiplies a 3D sampler's point.
	Frequency *float64 `yaml:"frequency,omitempty"`
	// Op is a vmath node's operation.
	Op string `yaml:"op,omitempty"`
	// Factor multiplies a vmath scale node's vector.
	Factor *float64 `yaml:"factor,omitempty"`
	// Value is a vector node's constant.
	Value *[3]float64 `yaml:"value,omitempty"`
}

// TexturePaint is one paint step of a texture graph: a layer's channel keys, painting the field it names.
type TexturePaint struct {
	Field              string      `yaml:"field"`
	Mask               string      `yaml:"mask,omitempty"`
	Opacity            *float64    `yaml:"opacity,omitempty"`
	Blend              string      `yaml:"blend,omitempty"`
	RampInterp         string      `yaml:"rampInterp,omitempty"`
	Color              TexColors   `yaml:"color,omitempty"`
	HSV                *[3]float64 `yaml:"hsv,omitempty"`
	BrightnessContrast *[2]float64 `yaml:"brightnessContrast,omitempty"`
	Roughness          TexValues   `yaml:"roughness,omitempty"`
	Metallic           TexValues   `yaml:"metallic,omitempty"`
	Emissive           TexColors   `yaml:"emissive,omitempty"`
}

// texGraphKindNames are the node kinds only a graph takes, beside the layer patterns; texGraphKinds maps them to their kinds.
var (
	texGraphKindNames = []string{"height", "slope", "curvature", "cavity", "uv", "position", "normal", "vector", "combine", "separate", "vmath", "noise3d", "fbm3d", "voronoi3d"}
	texGraphKinds     = map[string]texPattern{
		"height": PatHeightMap, "slope": PatSlopeMap, "curvature": PatCurvatureMap, "cavity": PatCavityMap,
		"uv": PatUV, "position": PatPosition, "normal": PatNormal, "vector": PatVector,
		"combine": PatCombine, "separate": PatSeparate, "vmath": PatVMath,
		"noise3d": PatNoise3D, "fbm3d": PatFBM3D, "voronoi3d": PatVoronoi3D,
	}
)

// Spaces of position and normal nodes.
const (
	SpaceObject = iota
	SpaceWorld
)

var texSpaces = []string{"object", "world"}

// Operations of vmath nodes, in texVOps order; the ones from VDot on give a field.
const (
	VAdd = iota
	VSubtract
	VMultiply
	VDivide
	VCross
	VScale
	VNormalize
	VAbs
	VDot
	VLength
	VDistance
)

var texVOps = []string{"add", "subtract", "multiply", "divide", "cross", "scale", "normalize", "abs", "dot", "length", "distance"}

// vopArity is how many vectors vmath operation op reads.
func vopArity(op int) int {
	switch op {
	case VScale, VNormalize, VAbs, VLength:
		return 1
	}
	return 2
}

// IsDerivedMap reports whether kind is a graph node reading a map derived from a field over the whole tile: its height normalized, slope, curvature or cavity.
func IsDerivedMap(kind texPattern) bool {
	return kind >= PatHeightMap && kind <= PatCavityMap
}

// Is3DSampler reports whether kind samples 3D noise at a point.
func Is3DSampler(kind texPattern) bool {
	return kind >= PatNoise3D && kind <= PatVoronoi3D
}

// graphTakesOf reports whether graph kind reads the nodes its of lists.
func graphTakesOf(kind texPattern) bool {
	return kind == PatField || IsDerivedMap(kind) || kind == PatCombine || kind == PatSeparate || kind == PatVMath
}

// compileGraphKeys checks the keys only graph nodes take and copies them into l.
func compileGraphKeys(l *TexLayer, d *TextureLayer, pat string, ref func(key, name string) int, fail func(key, msg, fix string)) {
	only := func(key string, set, applies bool, which string) bool {
		if set && !applies {
			fail(key, fmt.Sprintf("%s applies to %s, not to node %s", key, which, pat), "remove "+key)
			return false
		}
		return set
	}
	pattern2D := l.Kind < PatField && l.Kind != PatSum && l.Kind != PatProduct
	if only("vector", d.vector != "", pattern2D || Is3DSampler(l.Kind), "the 2D patterns and 3D samplers") {
		l.Vector = ref("vector", d.vector)
	}
	if only("space", d.space != "", l.Kind == PatPosition || l.Kind == PatNormal, "position and normal") {
		if k := slices.Index(texSpaces, d.space); k >= 0 {
			l.Space = k
		} else {
			fail("space", fmt.Sprintf("unknown space %q", d.space), "use one of: "+strings.Join(texSpaces, ", "))
		}
	}
	if only("frequency", d.frequency != nil, Is3DSampler(l.Kind), "3D samplers") {
		if f := *d.frequency; math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
			fail("frequency", fmt.Sprintf("frequency must be positive, got %v", f), "set frequency > 0, cells per unit of the point")
		} else {
			l.Freq = f
		}
	}
	switch {
	case l.Kind == PatVMath && d.op == "":
		fail("op", "vmath needs op", "use one of: "+strings.Join(texVOps, ", "))
	case only("op", d.op != "", l.Kind == PatVMath, "vmath"):
		if k := slices.Index(texVOps, d.op); k >= 0 {
			l.VOp = k
		} else {
			fail("op", fmt.Sprintf("unknown op %q", d.op), "use one of: "+strings.Join(texVOps, ", "))
		}
	}
	if only("factor", d.factor != nil, l.Kind == PatVMath && l.VOp == VScale, "vmath scale") {
		if f := *d.factor; math.IsNaN(f) || math.IsInf(f, 0) {
			fail("factor", "factor must be finite", "set a number")
		} else {
			l.Factor = f
		}
	}
	switch {
	case l.Kind == PatVector && d.value == nil:
		fail("value", "vector needs value: [x, y, z]", "set value: [x, y, z]")
	case only("value", d.value != nil, l.Kind == PatVector, "vector"):
		for _, v := range d.value {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				fail("value", "value must be finite", "set three numbers")
			}
		}
		l.Value = *d.value
	}
	l.Vec = l.Kind == PatUV || l.Kind == PatPosition || l.Kind == PatNormal || l.Kind == PatVector || l.Kind == PatCombine || l.Kind == PatVMath && l.VOp < VDot
}

// nodeLayer is the layer whose keys a graph node sets, its kind in Pattern.
func nodeLayer(n *TextureNode) TextureLayer {
	return TextureLayer{
		Pattern: n.Node, Period: n.Period, Octaves: n.Octaves, Lacunarity: n.Lacunarity, Gain: n.Gain, Seed: n.Seed, Output: n.Output, Metric: n.Metric,
		Smoothness: n.Smoothness, Offset: n.Offset, Gap: n.Gap, Bevel: n.Bevel, Jitter: n.Jitter, Count: n.Count, Length: n.Length, Width: n.Width,
		Angle: n.Angle, Wave: n.Wave, Distortion: n.Distortion, Detail: n.Detail, Scale: n.Scale, ScaleY: n.ScaleY, Of: n.Of, Weights: n.Weights,
		Bias: n.Bias, Warp: n.Warp, WarpAmount: n.WarpAmount, Levels: n.Levels, MapRange: n.MapRange, MapClamp: n.MapClamp, MapInterp: n.MapInterp,
		Math: n.Math, MathValue: n.MathValue, MathWith: n.MathWith, Pow: n.Pow, Steps: n.Steps, Invert: n.Invert,
		vector: n.Vector, space: n.Space, op: n.Op, frequency: n.Frequency, factor: n.Factor, value: n.Value,
	}
}

// paintLayer is the layer whose keys a paint step sets, painting its field.
func paintLayer(p *TexturePaint) TextureLayer {
	return TextureLayer{
		Of: []string{p.Field}, Mask: p.Mask, Opacity: p.Opacity, Blend: p.Blend, RampInterp: p.RampInterp, Color: p.Color, HSV: p.HSV,
		BrightnessContrast: p.BrightnessContrast, Roughness: p.Roughness, Metallic: p.Metallic, Emissive: p.Emissive,
	}
}

// compileGraph compiles a document's graph into st: the nodes in dependency order (ties keep the listed order, so a graph listed in a stack's order lowers onto that stack's layers), a PatField layer per paint step and one adding the height.
func compileGraph(doc TextureDoc, st *TextureStack, errs []texErr) (*TextureStack, []texErr) {
	top := func(field, msg, fix string) {
		errs = append(errs, texErr{layer: -1, field: field, msg: msg, fix: fix})
	}
	at := func(seq string, i int, key, msg, fix string) {
		errs = append(errs, texErr{layer: i, seq: seq, key: key, field: fmt.Sprintf("%s[%d].%s", seq, i, key), msg: msg, fix: fix})
	}
	g := doc.Graph
	if len(doc.Layers) > 0 {
		top("graph", "a texture takes layers or a graph, not both", "move the layers into graph.nodes and graph.paint, or drop the graph")
	}
	if len(g.Nodes) == 0 {
		top("graph.nodes", "a graph needs at least one node", "add a node such as {name: grain, node: fbm}")
	}
	if len(g.Nodes) > maxTextureLayers || len(g.Paint) > maxTextureLayers {
		top("graph", fmt.Sprintf("a graph has at most %d nodes and %d paint steps, got %d and %d", maxTextureLayers, maxTextureLayers, len(g.Nodes), len(g.Paint)), "merge nodes")
	}
	if len(g.Paint) == 0 && g.Height == "" {
		top("graph", "a graph paints nothing", "add graph.paint steps or a graph.height")
	}
	index := map[string]int{}
	for i, n := range g.Nodes {
		switch _, derived := texDerivedNames[n.Name]; {
		case n.Name == "":
			at("graph.nodes", i, "name", "a node needs a name", "name it, as paint steps and other nodes read it by name")
		case derived:
			at("graph.nodes", i, "name", fmt.Sprintf("%q is a node kind and cannot name a node", n.Name), "rename the node")
		default:
			if _, dup := index[n.Name]; dup {
				at("graph.nodes", i, "name", fmt.Sprintf("node name %q is used twice", n.Name), "give each node its own name")
			} else {
				index[n.Name] = i
			}
		}
	}

	// Order the nodes so each follows the nodes it reads, taking the earliest listed ready node each time.
	deps := make([][]int, len(g.Nodes))
	for i, n := range g.Nodes {
		for _, r := range slices.Concat(n.Of, []string{n.Warp, n.MathWith, n.Vector}) {
			if j, ok := index[r]; ok && !slices.Contains(deps[i], j) {
				deps[i] = append(deps[i], j)
			}
		}
	}
	order := make([]int, 0, len(g.Nodes))
	placed := make([]bool, len(g.Nodes))
	for len(order) < len(g.Nodes) {
		next := -1
		for i := range g.Nodes {
			if !placed[i] && !slices.ContainsFunc(deps[i], func(j int) bool { return !placed[j] }) {
				next = i
				break
			}
		}
		if next < 0 {
			// Every unplaced node reads an unplaced node, so walking those reads from any of them revisits a node; the walk from there on is a cycle, which excludes the nodes that only sit downstream of it.
			seen := map[int]int{}
			var walk []int
			i := slices.Index(placed, false)
			for {
				if k, ok := seen[i]; ok {
					walk = walk[k:]
					break
				}
				seen[i] = len(walk)
				walk = append(walk, i)
				i = deps[i][slices.IndexFunc(deps[i], func(j int) bool { return !placed[j] })]
			}
			slices.Sort(walk)
			cyc := make([]string, len(walk))
			for k, j := range walk {
				cyc[k] = g.Nodes[j].Name
			}
			at("graph.nodes", walk[0], "name", fmt.Sprintf("nodes %s read each other in a cycle", strings.Join(cyc, ", ")), "make one of them read a node outside the cycle")
			return nil, errs
		}
		placed[next] = true
		order = append(order, next)
	}
	names := map[string]int{}
	for pos, i := range order {
		if n := g.Nodes[i].Name; n != "" {
			if _, dup := names[n]; !dup {
				names[n] = pos
			}
		}
	}

	st.Graph = true
	st.Layers = make([]TexLayer, 0, len(g.Nodes)+len(g.Paint)+1)
	listed := make([]int, 0, len(g.Nodes)+len(g.Paint)+1) // each layer's index in graph.nodes or graph.paint, for errors
	for _, i := range order {
		d := nodeLayer(&g.Nodes[i])
		l, lerrs := compileLayer(i, &d, names, layerScope{seq: "graph.nodes", graph: true})
		errs = append(errs, lerrs...)
		l.name = g.Nodes[i].Name
		st.Layers = append(st.Layers, l)
		listed = append(listed, i)
	}
	for i := range g.Paint {
		if g.Paint[i].Field == "" {
			at("graph.paint", i, "field", "a paint step needs a field", "name the node whose field it paints")
			continue
		}
		d := paintLayer(&g.Paint[i])
		l, lerrs := compileLayer(i, &d, names, layerScope{seq: "graph.paint", graph: true, paint: true})
		errs = append(errs, lerrs...)
		if len(lerrs) == 0 && !l.Writes() {
			at("graph.paint", i, "field", fmt.Sprintf("the paint step of %s paints no channel", g.Paint[i].Field), "set color, roughness, metallic, emissive, hsv or brightnessContrast")
		}
		st.Layers = append(st.Layers, l)
		listed = append(listed, i)
		if len(l.Emissive) > 0 {
			st.Emissive = true
		}
	}
	if g.Height != "" {
		if _, ok := names[g.Height]; !ok {
			top("graph.height", fmt.Sprintf("height %q names no node", g.Height), "name the node whose field is the surface's height")
		} else {
			d := TextureLayer{Of: []string{g.Height}, Height: 1}
			l, _ := compileLayer(0, &d, names, layerScope{seq: "graph.paint", graph: true, paint: true})
			st.Layers = append(st.Layers, l)
			listed = append(listed, -1)
		}
	}
	if doc.Tone != "" {
		if i, ok := names[doc.Tone]; ok {
			st.Tone = i
		} else {
			top("tone", fmt.Sprintf("tone %q names no node", doc.Tone), "name a node whose field shades a -basecolor input")
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}

	// Check every input carries the type its reader takes, and where the graph may be evaluated.
	nodes := len(order)
	for li := range st.Layers {
		l := &st.Layers[li]
		seq, key0 := "graph.nodes", "of"
		if li >= nodes {
			seq, key0 = "graph.paint", "field"
		}
		where := func(key, msg, fix string) {
			if listed[li] < 0 {
				top("graph.height", msg, fix)
				return
			}
			at(seq, listed[li], key, msg, fix)
		}
		want := func(key string, r int, vec bool) {
			if r < 0 || st.Layers[r].Vec == vec {
				return
			}
			got, need := "a field", "a vector"
			if !vec {
				got, need = need, got
			}
			where(key, fmt.Sprintf("%s %s is %s where %s is needed", key, st.Layers[r].name, got, need), "name a node of the right type, or convert with separate, combine or vmath")
		}
		want("mask", l.Mask, false)
		want("warp", l.Warp, false)
		want("mathWith", l.MathWith, false)
		want("vector", l.Vector, true)
		vecOf := l.Kind == PatSeparate || l.Kind == PatVMath
		for _, r := range l.Of {
			want(key0, r, vecOf)
		}
		kind := ""
		if k := slices.IndexFunc(texGraphKindNames, func(n string) bool { return texGraphKinds[n] == l.Kind }); k >= 0 {
			kind = texGraphKindNames[k]
		}
		count := func(n int) {
			if len(l.Of) != n {
				where(key0, fmt.Sprintf("%s reads %d input(s), got %d", kind, n, len(l.Of)), fmt.Sprintf("list %d node name(s) in of", n))
			}
		}
		switch {
		case l.Kind == PatCombine:
			count(3)
		case l.Kind == PatSeparate || IsDerivedMap(l.Kind):
			count(1)
		case l.Kind == PatVMath:
			kind = "vmath " + texVOps[l.VOp]
			count(vopArity(l.VOp))
		}
		if l.Vec && (l.HasLevels || l.HasMapRange || l.MathOp != MathNone || l.Pow != 0 || l.Steps != 0 || l.Invert) {
			where("node", fmt.Sprintf("node %s is a vector; levels, mapRange, math, pow, steps and invert shape fields", l.name), "separate a component first, or shape the fields a combine node reads")
		}
	}
	// A graph is spatial when a node the maps read samples position or normal; a node nothing reads leaves a flat graph flat.
	read := make([]bool, len(st.Layers))
	var mark func(r int)
	mark = func(r int) {
		if r < 0 || read[r] {
			return
		}
		read[r] = true
		l := &st.Layers[r]
		if l.Kind == PatPosition || l.Kind == PatNormal || Is3DSampler(l.Kind) && l.Vector == RefNone {
			st.Spatial = true
		}
		for _, o := range slices.Concat(l.Of, []int{l.Mask, l.Warp, l.MathWith, l.Vector}) {
			mark(o)
		}
	}
	for li := nodes; li < len(st.Layers); li++ {
		mark(li)
	}
	mark(st.Tone)
	if st.Tone >= 0 && st.Layers[st.Tone].Vec {
		top("tone", fmt.Sprintf("tone %s is a vector where a field is needed", doc.Tone), "name a node whose value is a field")
	}
	if st.Spatial {
		for li := range nodes {
			if l := &st.Layers[li]; IsDerivedMap(l.Kind) {
				at("graph.nodes", listed[li], "node", fmt.Sprintf("node %s derives a map over the flat tile, which a graph sampling position or normal does not bake to", l.name), "drop the node, or sample the graph's 2D patterns only")
			}
		}
		if doc.Occlusion > 0 {
			top("occlusion", "occlusion darkens the hollows of the flat tile's height, which a graph sampling position or normal does not bake to", "remove occlusion")
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	st.Finish()
	return st, nil
}
