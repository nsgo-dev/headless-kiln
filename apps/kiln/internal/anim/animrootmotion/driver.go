package animrootmotion

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"go.yaml.in/yaml/v3"
)

// Driver types: a scripted expression over the variables, or the average, sum, min or max of their values, as Blender's driver types.
const (
	DriverScripted = "scripted"
	DriverAverage  = "average"
	DriverSum      = "sum"
	DriverMin      = "min"
	DriverMax      = "max"
)

// Driver variable types, as Blender's Single Property, Transform Channel, Rotational Difference and Distance.
const (
	DriverVarSingleProp   = "single_prop"
	DriverVarTransform    = "transform"
	DriverVarRotationDiff = "rotation_diff"
	DriverVarDistance     = "distance"
)

var (
	// DriverTypes, DriverVarTypes and DriverRotationModes are the accepted values, in the order references list them.
	DriverTypes         = []string{DriverScripted, DriverAverage, DriverSum, DriverMin, DriverMax}
	DriverVarTypes      = []string{DriverVarSingleProp, DriverVarTransform, DriverVarRotationDiff, DriverVarDistance}
	DriverRotationModes = []string{"auto", "xyz", "xzy", "yxz", "yzx", "zxy", "zyx", "quaternion", "swing_twist_x", "swing_twist_y", "swing_twist_z"}
	driverSpaces        = []string{"world", "local"}
)

// Driver sets one target channel each frame from its variables, as a Blender driver does.
type Driver struct {
	Target DriverTarget `yaml:"target" json:"target"`
	// Type is one of DriverTypes; empty means scripted.
	Type       string           `yaml:"type" json:"type"`
	Expression string           `yaml:"expression" json:"expression,omitempty"`
	Variables  []DriverVariable `yaml:"variables" json:"variables"`
}

// DriverTarget is the channel a driver writes: loc_x..scale_z of a node, rot_x..rot_z as Euler angles in radians composed back into the node's quaternion, or morph:<name or index> for a morph target weight.
type DriverTarget struct {
	Node    string `yaml:"node" json:"node"`
	Channel string `yaml:"channel" json:"channel"`
	// RotationMode is the Euler order of a rot_* target: auto (xyz) or one of xyz..zyx.
	RotationMode string `yaml:"rotationMode" json:"rotationMode,omitempty"`
}

// DriverVariable is one named input of a driver. single_prop and transform read Node's Channel; rotation_diff and distance compare the two Nodes.
type DriverVariable struct {
	Name    string   `yaml:"name" json:"name"`
	Type    string   `yaml:"type" json:"type"`
	Node    string   `yaml:"node" json:"node,omitempty"`
	Channel string   `yaml:"channel" json:"channel,omitempty"`
	Nodes   []string `yaml:"nodes" json:"nodes,omitempty"`
	// Space is world (default) or local, for transform and distance.
	Space string `yaml:"space" json:"space,omitempty"`
	// RotationMode is how transform reads rot_*: an Euler order, quaternion components (rot_w too) or a swing and twist split about one axis.
	RotationMode string `yaml:"rotationMode" json:"rotationMode,omitempty"`
}

// DriverOutput is the range one driver wrote over the clip.
type DriverOutput struct {
	Node    string  `json:"node"`
	Channel string  `json:"channel"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

// driverFuncs adds radians and degrees, the names Blender driver expressions use, to expr's functions, whose deg converts degrees to radians and rad radians to degrees.
func driverFuncs(name string, args []float64) (float64, bool, error) {
	var k float64
	switch name {
	case "radians":
		k = math.Pi / 180
	case "degrees":
		k = 180 / math.Pi
	default:
		return 0, false, nil
	}
	if len(args) != 1 {
		return 0, true, fmt.Errorf("function %s expects 1 argument(s), got %d", name, len(args))
	}
	return args[0] * k, true, nil
}

// drvChannel is a parsed channel name: kind is 'l', 'r', 's' or 'm', axis 0..2 for x..z and 3 for w.
type DrvChannel struct {
	Kind  byte   `json:"-" yaml:"-" xml:"-"`
	Axis  int    `json:"-" yaml:"-" xml:"-"`
	Morph string `json:"-" yaml:"-" xml:"-"`
}

func ParseDriverChannel(s string) (DrvChannel, error) {
	if name, ok := strings.CutPrefix(s, "morph:"); ok {
		if strings.TrimSpace(name) == "" {
			return DrvChannel{}, errors.New("morph: needs a morph target name or index")
		}
		return DrvChannel{Kind: 'm', Morph: strings.TrimSpace(name)}, nil
	}
	pre, ax, ok := strings.Cut(s, "_")
	axis := strings.Index("xyzw", ax)
	if ok && len(ax) == 1 && axis >= 0 {
		switch {
		case pre == "loc" && axis < 3:
			return DrvChannel{Kind: 'l', Axis: axis}, nil
		case pre == "rot":
			return DrvChannel{Kind: 'r', Axis: axis}, nil
		case pre == "scale" && axis < 3:
			return DrvChannel{Kind: 's', Axis: axis}, nil
		}
	}
	return DrvChannel{}, fmt.Errorf("unknown channel %q (want loc_x..loc_z, rot_x..rot_z, scale_x..scale_z or morph:<target>)", s)
}

func isEulerOrder(mode string) bool {
	return mode == "auto" || (len(mode) == 3 && slices.Contains(DriverRotationModes[1:7], mode))
}

// normalize checks d without a model and fills its defaults.
func (d *Driver) InternalNormalize() error {
	d.Type = strings.ToLower(strings.TrimSpace(d.Type))
	if d.Type == "" {
		d.Type = DriverScripted
	}
	if !slices.Contains(DriverTypes, d.Type) {
		return fmt.Errorf("unknown driver type %q (want %s)", d.Type, strings.Join(DriverTypes, ", "))
	}
	t := &d.Target
	if strings.TrimSpace(t.Node) == "" {
		return errors.New("target needs a node")
	}
	ch, err := ParseDriverChannel(t.Channel)
	if err != nil {
		return fmt.Errorf("target: %w", err)
	}
	if ch.Kind == 'r' && ch.Axis == 3 {
		return errors.New("target: rot_w is not drivable; drive rot_x..rot_z as Euler angles")
	}
	t.RotationMode = strings.ToLower(strings.TrimSpace(t.RotationMode))
	if t.RotationMode == "" {
		t.RotationMode = "auto"
	}
	if !isEulerOrder(t.RotationMode) {
		return fmt.Errorf("target: rotationMode %q must be auto or an Euler order xyz..zyx", t.RotationMode)
	}
	names := make([]string, 0, len(d.Variables))
	for i := range d.Variables {
		v := &d.Variables[i]
		if err := v.InternalNormalize(); err != nil {
			return fmt.Errorf("variables[%d] (%s): %w", i, v.Name, err)
		}
		if slices.Contains(names, v.Name) {
			return fmt.Errorf("variables[%d]: duplicate variable %q", i, v.Name)
		}
		names = append(names, v.Name)
	}
	if d.Type == DriverScripted {
		if strings.TrimSpace(d.Expression) == "" {
			return errors.New("a scripted driver needs an expression")
		}
		if err := expr.Check(d.Expression, names, driverFuncs); err != nil {
			return fmt.Errorf("expression %q: %w", d.Expression, err)
		}
		return nil
	}
	if strings.TrimSpace(d.Expression) != "" {
		return fmt.Errorf("a %s driver takes no expression", d.Type)
	}
	if len(d.Variables) == 0 {
		return fmt.Errorf("a %s driver needs at least one variable", d.Type)
	}
	return nil
}

func (v *DriverVariable) InternalNormalize() error {
	if !expr.IsIdent(v.Name) {
		return fmt.Errorf("variable name %q is not an identifier", v.Name)
	}
	v.Type = strings.ToLower(strings.TrimSpace(v.Type))
	v.Space = strings.ToLower(strings.TrimSpace(v.Space))
	v.RotationMode = strings.ToLower(strings.TrimSpace(v.RotationMode))
	one := func() (DrvChannel, error) {
		if strings.TrimSpace(v.Node) == "" || len(v.Nodes) > 0 {
			return DrvChannel{}, fmt.Errorf("%s reads one node: set node, not nodes", v.Type)
		}
		return ParseDriverChannel(v.Channel)
	}
	two := func() error {
		if len(v.Nodes) != 2 || v.Node != "" || v.Channel != "" {
			return fmt.Errorf("%s compares two nodes: set nodes to two node names", v.Type)
		}
		for _, n := range v.Nodes {
			if strings.TrimSpace(n) == "" {
				return errors.New("nodes has an empty name")
			}
		}
		return nil
	}
	space := func() error {
		if v.Space == "" {
			v.Space = "world"
		}
		if !slices.Contains(driverSpaces, v.Space) {
			return fmt.Errorf("space %q must be world or local", v.Space)
		}
		return nil
	}
	switch v.Type {
	case DriverVarSingleProp:
		ch, err := one()
		if err != nil {
			return err
		}
		if ch.Kind == 'r' && ch.Axis == 3 {
			return errors.New("single_prop reads rotations as XYZ Euler angles; use transform with rotationMode quaternion for rot_w")
		}
		if v.Space != "" || v.RotationMode != "" {
			return errors.New("single_prop takes no space or rotationMode; use transform")
		}
	case DriverVarTransform:
		ch, err := one()
		if err != nil {
			return err
		}
		if ch.Kind == 'm' {
			return errors.New("transform reads loc, rot or scale; use single_prop for a morph weight")
		}
		if err := space(); err != nil {
			return err
		}
		if v.RotationMode == "" {
			v.RotationMode = "auto"
		}
		if !slices.Contains(DriverRotationModes, v.RotationMode) {
			return fmt.Errorf("rotationMode %q (want %s)", v.RotationMode, strings.Join(DriverRotationModes, ", "))
		}
		if ch.Kind == 'r' && ch.Axis == 3 && v.RotationMode != "quaternion" {
			return errors.New("rot_w needs rotationMode quaternion")
		}
	case DriverVarRotationDiff:
		if err := two(); err != nil {
			return err
		}
		if v.Space != "" || v.RotationMode != "" {
			return errors.New("rotation_diff compares world rotations and takes no space or rotationMode")
		}
	case DriverVarDistance:
		if err := two(); err != nil {
			return err
		}
		if err := space(); err != nil {
			return err
		}
		if v.RotationMode != "" {
			return errors.New("distance takes no rotationMode")
		}
	default:
		return fmt.Errorf("unknown variable type %q (want %s)", v.Type, strings.Join(DriverVarTypes, ", "))
	}
	return nil
}

// DriverFile is the mapping form of a driver file; the file may also be its drivers list alone.
type DriverFile struct {
	Drivers []Driver `yaml:"drivers"`
}

// ParseDriverYAML decodes and checks a YAML or JSON driver file: a list of drivers or a mapping with a drivers list.
func ParseDriverYAML(data []byte) ([]Driver, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return nil, errors.New("the file is empty")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var out []Driver
	switch root.Content[0].Kind {
	case yaml.SequenceNode:
		if err := dec.Decode(&out); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
	case yaml.MappingNode:
		var file DriverFile
		if err := dec.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		out = file.Drivers
	default:
		return nil, errors.New("expected a list of drivers or a mapping with a drivers list")
	}
	if len(out) == 0 {
		return nil, errors.New("no drivers defined")
	}
	for i := range out {
		if err := out[i].InternalNormalize(); err != nil {
			return nil, fmt.Errorf("drivers[%d]: %w", i, err)
		}
	}
	return out, nil
}

// ParseDriverRule parses and checks a one-line driver, "<node>/<channel> = <expression or average|sum|min|max>; <var> = <type>:<args>; ...".
// Args are <node>/<channel> for single_prop and transform and <nodeA>,<nodeB> for rotation_diff and distance, followed by optional space=<world|local> and mode=<rotation mode>.
func ParseDriverRule(rule string) (Driver, error) {
	segs := strings.Split(rule, ";")
	head, body, ok := strings.Cut(segs[0], "=")
	if !ok {
		return Driver{}, fmt.Errorf("driver %q: want <node>/<channel> = <expression>", rule)
	}
	var d Driver
	var err error
	if d.Target.Node, d.Target.Channel, err = SplitNodeChannel(head); err != nil {
		return Driver{}, fmt.Errorf("driver %q: target: %w", rule, err)
	}
	body = strings.TrimSpace(body)
	if kw := strings.ToLower(body); kw != DriverScripted && slices.Contains(DriverTypes, kw) {
		d.Type = kw
	} else {
		d.Expression = body
	}
	for _, seg := range segs[1:] {
		if strings.TrimSpace(seg) == "" {
			continue
		}
		v, err := parseDriverVarRule(seg)
		if err != nil {
			return Driver{}, fmt.Errorf("driver %q: %w", rule, err)
		}
		d.Variables = append(d.Variables, v)
	}
	if err := d.InternalNormalize(); err != nil {
		return Driver{}, fmt.Errorf("driver %q: %w", rule, err)
	}
	return d, nil
}

func parseDriverVarRule(seg string) (DriverVariable, error) {
	name, spec, ok := strings.Cut(seg, "=")
	typ, args, ok2 := strings.Cut(spec, ":")
	if !ok || !ok2 {
		return DriverVariable{}, fmt.Errorf("variable %q: want <name> = <type>:<args>", strings.TrimSpace(seg))
	}
	v := DriverVariable{Name: strings.TrimSpace(name), Type: strings.ToLower(strings.TrimSpace(typ))}
	var nodes []string
	for _, a := range strings.Split(args, ",") {
		a = strings.TrimSpace(a)
		if k, val, isOpt := strings.Cut(a, "="); isOpt {
			switch strings.TrimSpace(k) {
			case "space":
				v.Space = strings.TrimSpace(val)
			case "mode":
				v.RotationMode = strings.TrimSpace(val)
			default:
				return DriverVariable{}, fmt.Errorf("variable %q: unknown option %q (want space or mode)", v.Name, k)
			}
			continue
		}
		nodes = append(nodes, a)
	}
	switch v.Type {
	case DriverVarSingleProp, DriverVarTransform:
		if len(nodes) != 1 {
			return DriverVariable{}, fmt.Errorf("variable %q: %s takes one <node>/<channel>", v.Name, v.Type)
		}
		var err error
		if v.Node, v.Channel, err = SplitNodeChannel(nodes[0]); err != nil {
			return DriverVariable{}, fmt.Errorf("variable %q: %w", v.Name, err)
		}
	default:
		v.Nodes = nodes
	}
	return v, nil
}

func SplitNodeChannel(s string) (node, channel string, err error) {
	s = strings.TrimSpace(s)
	i := strings.LastIndex(s, "/")
	if strings.Contains(s, "/morph:") {
		i = strings.LastIndex(s, "/morph:")
	}
	if i <= 0 || i == len(s)-1 {
		return "", "", fmt.Errorf("%q: want <node>/<channel>", s)
	}
	return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:]), nil
}

// drvResolved is a driver bound to node indices of a document.
type DrvResolved struct {
	Src    Driver `json:"-" yaml:"-" xml:"-"`
	Node   int
	Ch     DrvChannel `json:"-" yaml:"-" xml:"-"`
	Morph  int        `json:"-" yaml:"-" xml:"-"`
	Order  string
	vars   []drvVar
	values map[string]float64
	Lo, Hi float64 `json:"-" yaml:"-" xml:"-"`
}

type drvVar struct {
	src   DriverVariable
	nodes [2]int
	ch    DrvChannel
	morph int
}

func DrvResolveNode(doc *gltf.Document, spec string) (int, error) {
	if i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == spec }); i >= 0 {
		return i, nil
	}
	if i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name != "" && strings.EqualFold(n.Name, spec) }); i >= 0 {
		return i, nil
	}
	if i, err := strconv.Atoi(spec); err == nil && i >= 0 && i < len(doc.Nodes) {
		return i, nil
	}
	names := make([]string, len(doc.Nodes))
	for i := range doc.Nodes {
		names[i] = animcore.AprpNodeDisplayName(doc, i)
	}
	return -1, fmt.Errorf("node %q not found (available: %v)", spec, names)
}

func DrvResolveMorph(doc *gltf.Document, node int, spec string) (int, error) {
	n := len(gltf.ResolveWeights(doc, node))
	if n == 0 {
		return -1, fmt.Errorf("node %q has no morph targets", animcore.AprpNodeDisplayName(doc, node))
	}
	names := doc.Meshes[doc.Nodes[node].Mesh].MorphTargetNames()
	if i := slices.Index(names, spec); i >= 0 && i < n {
		return i, nil
	}
	if i := slices.IndexFunc(names, func(s string) bool { return strings.EqualFold(s, spec) }); i >= 0 && i < n {
		return i, nil
	}
	if i, err := strconv.Atoi(spec); err == nil && i >= 0 && i < n {
		return i, nil
	}
	avail := make([]string, n)
	for i := range n {
		avail[i] = manmTargetDisplayName(names, i)
	}
	return -1, fmt.Errorf("node %q has no morph target %q (available: %v)", animcore.AprpNodeDisplayName(doc, node), spec, avail)
}

func DrvResolve(doc *gltf.Document, d Driver) (DrvResolved, error) {
	if err := d.InternalNormalize(); err != nil {
		return DrvResolved{}, err
	}
	r := DrvResolved{Src: d, Morph: -1, Order: eulerOrder(d.Target.RotationMode), values: map[string]float64{}, Lo: math.Inf(1), Hi: math.Inf(-1)}
	var err error
	if r.Node, err = DrvResolveNode(doc, d.Target.Node); err != nil {
		return r, fmt.Errorf("target: %w", err)
	}
	r.Ch, _ = ParseDriverChannel(d.Target.Channel)
	if r.Ch.Kind == 'm' {
		if r.Morph, err = DrvResolveMorph(doc, r.Node, r.Ch.Morph); err != nil {
			return r, fmt.Errorf("target: %w", err)
		}
	} else if doc.Nodes[r.Node].MatrixNotTRS {
		return r, fmt.Errorf("target: node %q has a matrix that is not a translation, rotation and scale", d.Target.Node)
	}
	for _, v := range d.Variables {
		rv := drvVar{src: v, morph: -1}
		specs := v.Nodes
		if v.Node != "" {
			specs = []string{v.Node}
			rv.ch, _ = ParseDriverChannel(v.Channel)
		}
		for k, s := range specs {
			if rv.nodes[k], err = DrvResolveNode(doc, s); err != nil {
				return r, fmt.Errorf("variable %q: %w", v.Name, err)
			}
		}
		if rv.ch.Kind == 'm' {
			if rv.morph, err = DrvResolveMorph(doc, rv.nodes[0], rv.ch.Morph); err != nil {
				return r, fmt.Errorf("variable %q: %w", v.Name, err)
			}
		}
		r.vars = append(r.vars, rv)
	}
	return r, nil
}

func eulerOrder(mode string) string {
	if mode == "" || mode == "auto" {
		return "xyz"
	}
	return mode
}

func DrvPath(ch DrvChannel) gltf.TargetPath {
	switch ch.Kind {
	case 'l':
		return gltf.PathTranslation
	case 'r':
		return gltf.PathRotation
	case 's':
		return gltf.PathScale
	}
	return gltf.PathWeights
}

// drvPose is the local transforms and morph weights of every node at one sample, with world matrices computed on demand.
type DrvPose struct {
	doc               *gltf.Document
	RestT, restS      [][3]float64      `json:"-" yaml:"-" xml:"-"`
	RestR             []animcore.Quat64 `json:"-" yaml:"-" xml:"-"`
	restW             [][]float64
	T, S              [][3]float64 `json:"-" yaml:"-" xml:"-"`
	R                 []animcore.Quat64
	W                 [][]float64 `json:"-" yaml:"-" xml:"-"`
	world             [][16]float64
	worldOK, visiting []bool
	// prevEuler keeps the last Euler angles of each rot_* target, so a decomposition picks the solution nearest the sample before.
	prevEuler map[int][3]float64
}

func NewDrvPose(doc *gltf.Document) *DrvPose {
	n := len(doc.Nodes)
	p := &DrvPose{
		doc: doc, RestT: make([][3]float64, n), restS: make([][3]float64, n), RestR: make([]animcore.Quat64, n), restW: make([][]float64, n),
		T: make([][3]float64, n), S: make([][3]float64, n), R: make([]animcore.Quat64, n), W: make([][]float64, n),
		world: make([][16]float64, n), worldOK: make([]bool, n), visiting: make([]bool, n), prevEuler: map[int][3]float64{},
	}
	for i, nd := range doc.Nodes {
		p.RestT[i] = [3]float64{float64(nd.Translation.X), float64(nd.Translation.Y), float64(nd.Translation.Z)}
		p.restS[i] = [3]float64{float64(nd.Scale.X), float64(nd.Scale.Y), float64(nd.Scale.Z)}
		p.RestR[i] = animcore.Quat64{X: float64(nd.Rotation.X), Y: float64(nd.Rotation.Y), Z: float64(nd.Rotation.Z), W: float64(nd.Rotation.W)}.Norm()
		for _, w := range gltf.ResolveWeights(doc, i) {
			p.restW[i] = append(p.restW[i], float64(w))
		}
		p.W[i] = make([]float64, len(p.restW[i]))
	}
	return p
}

func (p *DrvPose) Reset() {
	copy(p.T, p.RestT)
	copy(p.S, p.restS)
	copy(p.R, p.RestR)
	for i := range p.W {
		copy(p.W[i], p.restW[i])
	}
	clear(p.worldOK)
}

func (p *DrvPose) Set(node int, path gltf.TargetPath, v []float32) {
	f := func(i int) float64 { return float64(v[i]) }
	switch {
	case path == gltf.PathTranslation && len(v) >= 3:
		p.T[node] = [3]float64{f(0), f(1), f(2)}
	case path == gltf.PathScale && len(v) >= 3:
		p.S[node] = [3]float64{f(0), f(1), f(2)}
	case path == gltf.PathRotation && len(v) >= 4:
		p.R[node] = animcore.Quat64{X: f(0), Y: f(1), Z: f(2), W: f(3)}.Norm()
	case path == gltf.PathWeights:
		for i := range min(len(v), len(p.W[node])) {
			p.W[node][i] = f(i)
		}
	}
	clear(p.worldOK)
}

func (p *DrvPose) Get(node int, path gltf.TargetPath) []float32 {
	switch path {
	case gltf.PathTranslation:
		return []float32{float32(p.T[node][0]), float32(p.T[node][1]), float32(p.T[node][2])}
	case gltf.PathScale:
		return []float32{float32(p.S[node][0]), float32(p.S[node][1]), float32(p.S[node][2])}
	case gltf.PathRotation:
		q := p.R[node]
		return []float32{float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)}
	}
	out := make([]float32, len(p.W[node]))
	for i, w := range p.W[node] {
		out[i] = float32(w)
	}
	return out
}

func (p *DrvPose) Evaluate(d *DrvResolved) (float64, error) {
	clear(d.values)
	var sum, lo, hi float64
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range d.vars {
		x, err := p.Variable(v)
		if err != nil {
			return 0, err
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, fmt.Errorf("variable %q is not finite", v.src.Name)
		}
		d.values[v.src.Name] = x
		sum += x
		lo, hi = min(lo, x), max(hi, x)
	}
	switch d.Src.Type {
	case DriverAverage:
		return sum / float64(len(d.vars)), nil
	case DriverSum:
		return sum, nil
	case DriverMin:
		return lo, nil
	case DriverMax:
		return hi, nil
	}
	return expr.Eval(d.Src.Expression, d.values, driverFuncs)
}

func (p *DrvPose) Variable(v drvVar) (float64, error) {
	a := v.nodes[0]
	switch v.src.Type {
	case DriverVarSingleProp:
		switch v.ch.Kind {
		case 'm':
			return p.W[a][v.morph], nil
		case 'l':
			return p.T[a][v.ch.Axis], nil
		case 's':
			return p.S[a][v.ch.Axis], nil
		}
		return QuatToEuler(p.R[a], "xyz")[v.ch.Axis], nil
	case DriverVarTransform:
		loc, rot, size := p.T[a], p.R[a], p.S[a]
		if v.src.Space == "world" {
			loc, rot, size = MatDecompose(p.WorldMatrix(a))
		}
		switch v.ch.Kind {
		case 'l':
			return loc[v.ch.Axis], nil
		case 's':
			return size[v.ch.Axis], nil
		}
		return rotationChannel(rot, v.src.RotationMode, v.ch.Axis), nil
	case DriverVarRotationDiff:
		_, q1, _ := MatDecompose(p.WorldMatrix(a))
		_, q2, _ := MatDecompose(p.WorldMatrix(v.nodes[1]))
		d := QuatMul64(QuatConj64(q1), q2)
		return 2 * math.Atan2(math.Sqrt(d.X*d.X+d.Y*d.Y+d.Z*d.Z), math.Abs(d.W)), nil
	}
	pa, pb := p.T[a], p.T[v.nodes[1]]
	if v.src.Space == "world" {
		pa, _, _ = MatDecompose(p.WorldMatrix(a))
		pb, _, _ = MatDecompose(p.WorldMatrix(v.nodes[1]))
	}
	return math.Sqrt((pa[0]-pb[0])*(pa[0]-pb[0]) + (pa[1]-pb[1])*(pa[1]-pb[1]) + (pa[2]-pb[2])*(pa[2]-pb[2])), nil
}

func (p *DrvPose) Write(d *DrvResolved, v float64) {
	n := d.Node
	switch d.Ch.Kind {
	case 'm':
		p.W[n][d.Morph] = v
		return
	case 'l':
		p.T[n][d.Ch.Axis] = v
	case 's':
		p.S[n][d.Ch.Axis] = v
	case 'r':
		e := QuatToEuler(p.R[n], d.Order)
		if prev, ok := p.prevEuler[n]; ok {
			e = compatibleEuler(e, prev, d.Order)
		}
		e[d.Ch.Axis] = v
		p.prevEuler[n] = e
		p.R[n] = EulerToQuat(e, d.Order)
	}
	clear(p.worldOK)
}

func (p *DrvPose) WorldMatrix(i int) [16]float64 {
	if p.worldOK[i] {
		return p.world[i]
	}
	nd := p.doc.Nodes[i]
	var local [16]float64
	if nd.MatrixNotTRS {
		for k, v := range nd.LocalMatrix {
			local[k] = float64(v)
		}
	} else {
		local = trsMatrix(p.T[i], p.R[i], p.S[i])
	}
	m := local
	if par := nd.Parent; par >= 0 && par < len(p.doc.Nodes) && !p.visiting[i] {
		p.visiting[i] = true
		m = matMul64(p.WorldMatrix(par), local)
		p.visiting[i] = false
	}
	p.world[i], p.worldOK[i] = m, true
	return m
}

// rotationChannel reads axis (0..2 for x..z, 3 for w) of q the way a Blender Transform Channel variable does in mode.
func rotationChannel(q animcore.Quat64, mode string, axis int) float64 {
	switch mode {
	case "quaternion":
		return [4]float64{q.X, q.Y, q.Z, q.W}[axis]
	case "swing_twist_x", "swing_twist_y", "swing_twist_z":
		twistAxis := int(mode[len(mode)-1] - 'x')
		swing, twist := SwingTwist(q, twistAxis)
		if axis == twistAxis {
			return twist
		}
		c := [3]float64{swing.X, swing.Y, swing.Z}[axis]
		return 2 * math.Asin(max(-1, min(1, c)))
	}
	return QuatToEuler(q, eulerOrder(mode))[axis]
}

// SwingTwist splits q into a twist about the given local axis (0..2 for x..z), applied first, and the swing that follows it, q = swing·twist: the standard swing-twist decomposition, which projects q's vector part onto the axis to get the twist. twist is the twist angle in radians wrapped to [-π, π]; swing has no component along the axis and a non-negative w, and outside the degenerate half turn neither depends on the sign of q. This matches the Swing and Twist rotation modes of Blender's Transform Channel driver variables, observed through bpy.
func SwingTwist(q animcore.Quat64, axis int) (swing animcore.Quat64, twist float64) {
	c := [3]float64{q.X, q.Y, q.Z}[axis]
	n := math.Hypot(q.W, c)
	if n < 1e-12 {
		// q is a half turn about an axis perpendicular to the twist axis: all swing, no twist.
		return q, 0
	}
	tw := AxisQuat(axis, 0)
	tw.W = q.W / n
	switch axis {
	case 0:
		tw.X = c / n
	case 1:
		tw.Y = c / n
	default:
		tw.Z = c / n
	}
	return QuatMul64(q, QuatConj64(tw)), math.Remainder(2*math.Atan2(c, q.W), 2*math.Pi)
}

func QuatMul64(a, b animcore.Quat64) animcore.Quat64 {
	return animcore.Quat64{
		X: a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		Y: a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		Z: a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
		W: a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
	}
}

func QuatConj64(q animcore.Quat64) animcore.Quat64 {
	return animcore.Quat64{X: -q.X, Y: -q.Y, Z: -q.Z, W: q.W}
}

func AxisQuat(axis int, angle float64) animcore.Quat64 {
	s, c := math.Sincos(angle / 2)
	q := animcore.Quat64{W: c}
	switch axis {
	case 0:
		q.X = s
	case 1:
		q.Y = s
	default:
		q.Z = s
	}
	return q
}

// eulerAxes returns the axes of order in the order they apply (first i, then j, then k) and the parity sign.
func eulerAxes(order string) (i, j, k int, s float64) {
	i, j, k = int(order[0]-'x'), int(order[1]-'x'), int(order[2]-'x')
	s = 1
	if (j-i+3)%3 != 1 {
		s = -1
	}
	return i, j, k, s
}

// eulerToQuat composes the angles e (indexed by axis x, y, z) applied in order, so "xyz" rotates about x first: q = qz * qy * qx.
func EulerToQuat(e [3]float64, order string) animcore.Quat64 {
	i, j, k, _ := eulerAxes(order)
	return QuatMul64(AxisQuat(k, e[k]), QuatMul64(AxisQuat(j, e[j]), AxisQuat(i, e[i]))).Norm()
}

// quatToEuler decomposes q into angles indexed by axis x, y, z, applied in order, the inverse of eulerToQuat.
func QuatToEuler(q animcore.Quat64, order string) [3]float64 {
	return rotToEuler(QuatRot(q.Norm()), order)
}

func rotToEuler(m [3][3]float64, order string) [3]float64 {
	i, j, k, s := eulerAxes(order)
	var e [3]float64
	cy := math.Hypot(m[i][i], m[j][i])
	e[j] = math.Atan2(-s*m[k][i], cy)
	if cy > 1e-9 {
		e[i] = math.Atan2(s*m[k][j], m[k][k])
		e[k] = math.Atan2(s*m[j][i], m[i][i])
	} else {
		e[i] = math.Atan2(-s*m[j][k], m[j][j])
	}
	return e
}

// compatibleEuler picks, of e and its equivalent with the middle angle mirrored, the one whose angles shifted by whole turns lie nearest prev.
func compatibleEuler(e, prev [3]float64, order string) [3]float64 {
	i, j, k, _ := eulerAxes(order)
	alt := e
	alt[i], alt[j], alt[k] = e[i]+math.Pi, math.Pi-e[j], e[k]+math.Pi
	near := func(a [3]float64) ([3]float64, float64) {
		var d float64
		for n := range 3 {
			a[n] -= 2 * math.Pi * math.Round((a[n]-prev[n])/(2*math.Pi))
			d += (a[n] - prev[n]) * (a[n] - prev[n])
		}
		return a, d
	}
	a, da := near(e)
	b, db := near(alt)
	if db < da-1e-12 {
		return b
	}
	return a
}

// quatRot returns the row-major rotation matrix of a unit quaternion.
func QuatRot(q animcore.Quat64) [3][3]float64 {
	x, y, z, w := q.X, q.Y, q.Z, q.W
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}

// rotQuat returns the unit quaternion of a row-major rotation matrix.
func rotQuat(m [3][3]float64) animcore.Quat64 {
	tr := m[0][0] + m[1][1] + m[2][2]
	var q animcore.Quat64
	switch {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = animcore.Quat64{X: (m[2][1] - m[1][2]) / s, Y: (m[0][2] - m[2][0]) / s, Z: (m[1][0] - m[0][1]) / s, W: s / 4}
	case m[0][0] > m[1][1] && m[0][0] > m[2][2]:
		s := 2 * math.Sqrt(1+m[0][0]-m[1][1]-m[2][2])
		q = animcore.Quat64{X: s / 4, Y: (m[0][1] + m[1][0]) / s, Z: (m[0][2] + m[2][0]) / s, W: (m[2][1] - m[1][2]) / s}
	case m[1][1] > m[2][2]:
		s := 2 * math.Sqrt(1+m[1][1]-m[0][0]-m[2][2])
		q = animcore.Quat64{X: (m[0][1] + m[1][0]) / s, Y: s / 4, Z: (m[1][2] + m[2][1]) / s, W: (m[0][2] - m[2][0]) / s}
	default:
		s := 2 * math.Sqrt(1+m[2][2]-m[0][0]-m[1][1])
		q = animcore.Quat64{X: (m[0][2] + m[2][0]) / s, Y: (m[1][2] + m[2][1]) / s, Z: s / 4, W: (m[1][0] - m[0][1]) / s}
	}
	if q.W < 0 {
		q = q.Neg()
	}
	return q.Norm()
}

// trsMatrix returns the column-major matrix T * R * S.
func trsMatrix(t [3]float64, q animcore.Quat64, s [3]float64) [16]float64 {
	r := QuatRot(q)
	var m [16]float64
	for col := range 3 {
		for row := range 3 {
			m[col*4+row] = r[row][col] * s[col]
		}
	}
	m[12], m[13], m[14], m[15] = t[0], t[1], t[2], 1
	return m
}

func matMul64(a, b [16]float64) [16]float64 {
	var c [16]float64
	for col := range 4 {
		for row := range 4 {
			var v float64
			for k := range 4 {
				v += a[k*4+row] * b[col*4+k]
			}
			c[col*4+row] = v
		}
	}
	return c
}

// matDecompose splits a column-major affine matrix into location, rotation and per-axis size, a negative determinant negating the size as Blender's mat4_to_loc_rot_size does.
func MatDecompose(m [16]float64) ([3]float64, animcore.Quat64, [3]float64) {
	loc := [3]float64{m[12], m[13], m[14]}
	var size [3]float64
	var r [3][3]float64
	for col := range 3 {
		size[col] = math.Sqrt(m[col*4]*m[col*4] + m[col*4+1]*m[col*4+1] + m[col*4+2]*m[col*4+2])
		for row := range 3 {
			if size[col] > 0 {
				r[row][col] = m[col*4+row] / size[col]
			}
		}
	}
	det := r[0][0]*(r[1][1]*r[2][2]-r[1][2]*r[2][1]) - r[0][1]*(r[1][0]*r[2][2]-r[1][2]*r[2][0]) + r[0][2]*(r[1][0]*r[2][1]-r[1][1]*r[2][0])
	if det < 0 {
		for row := range 3 {
			for col := range 3 {
				r[row][col] = -r[row][col]
			}
		}
		size = [3]float64{-size[0], -size[1], -size[2]}
	}
	return loc, rotQuat(r), size
}
