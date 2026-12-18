package anim

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/expr"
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

// DriverOptions configures ApplyDrivers.
type DriverOptions struct {
	// Clip names the clip to sample and write; empty selects the first.
	Clip string
	// FPS samples the clip at this rate; 0 samples at its key times.
	FPS int
	// Drivers are evaluated in order, after the RBF drivers; ApplyDriversFile uses the drivers and RBF drivers stored in the file when both are empty.
	Drivers []Driver
	// RBF are RBF pose drivers, evaluated in order before Drivers, each adding its outputs to the posed channels.
	RBF []RBFDriver
	// PoseClips also writes each RBF driver's poses clip (see AddRBFPoseClips).
	PoseClips bool
	// Export also stores the drivers in the target nodes' extras.kiln_drivers (see ExportDrivers), and NoBake leaves the clip as it is.
	Export, NoBake bool
}

// DriverOutput is the range one driver wrote over the clip.
type DriverOutput struct {
	Node    string  `json:"node"`
	Channel string  `json:"channel"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

// DriverReport summarizes ApplyDrivers.
type DriverReport struct {
	Clip     string         `json:"clip"`
	Duration float64        `json:"durationSeconds"`
	Frames   int            `json:"frames"`
	Outputs  []DriverOutput `json:"outputs"`
	// Channels are the glTF channels rewritten, as node/path.
	Channels        []string `json:"channels"`
	TotalAnimations int      `json:"totalAnimations"`
	// Exported is what Export stored, in evaluation order, stored drivers kept beside the new ones included.
	Exported *DriverExport `json:"exported,omitempty"`
	// RBF reports each RBF driver baked, and RBFExported what Export stored of them.
	RBF         []RBFReport `json:"rbf,omitempty"`
	RBFExported *RBFExport  `json:"rbfExported,omitempty"`
	// PoseClips names the poses clips written.
	PoseClips []string `json:"poseClips,omitempty"`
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
type drvChannel struct {
	kind  byte
	axis  int
	morph string
}

func parseDriverChannel(s string) (drvChannel, error) {
	if name, ok := strings.CutPrefix(s, "morph:"); ok {
		if strings.TrimSpace(name) == "" {
			return drvChannel{}, errors.New("morph: needs a morph target name or index")
		}
		return drvChannel{kind: 'm', morph: strings.TrimSpace(name)}, nil
	}
	pre, ax, ok := strings.Cut(s, "_")
	axis := strings.Index("xyzw", ax)
	if ok && len(ax) == 1 && axis >= 0 {
		switch {
		case pre == "loc" && axis < 3:
			return drvChannel{kind: 'l', axis: axis}, nil
		case pre == "rot":
			return drvChannel{kind: 'r', axis: axis}, nil
		case pre == "scale" && axis < 3:
			return drvChannel{kind: 's', axis: axis}, nil
		}
	}
	return drvChannel{}, fmt.Errorf("unknown channel %q (want loc_x..loc_z, rot_x..rot_z, scale_x..scale_z or morph:<target>)", s)
}

func isEulerOrder(mode string) bool {
	return mode == "auto" || (len(mode) == 3 && slices.Contains(DriverRotationModes[1:7], mode))
}

// normalize checks d without a model and fills its defaults.
func (d *Driver) normalize() error {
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
	ch, err := parseDriverChannel(t.Channel)
	if err != nil {
		return fmt.Errorf("target: %w", err)
	}
	if ch.kind == 'r' && ch.axis == 3 {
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
		if err := v.normalize(); err != nil {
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

func (v *DriverVariable) normalize() error {
	if !expr.IsIdent(v.Name) {
		return fmt.Errorf("variable name %q is not an identifier", v.Name)
	}
	v.Type = strings.ToLower(strings.TrimSpace(v.Type))
	v.Space = strings.ToLower(strings.TrimSpace(v.Space))
	v.RotationMode = strings.ToLower(strings.TrimSpace(v.RotationMode))
	one := func() (drvChannel, error) {
		if strings.TrimSpace(v.Node) == "" || len(v.Nodes) > 0 {
			return drvChannel{}, fmt.Errorf("%s reads one node: set node, not nodes", v.Type)
		}
		return parseDriverChannel(v.Channel)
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
		if ch.kind == 'r' && ch.axis == 3 {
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
		if ch.kind == 'm' {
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
		if ch.kind == 'r' && ch.axis == 3 && v.RotationMode != "quaternion" {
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
		var file struct {
			Drivers []Driver `yaml:"drivers"`
		}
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
		if err := out[i].normalize(); err != nil {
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
	if d.Target.Node, d.Target.Channel, err = splitNodeChannel(head); err != nil {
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
	if err := d.normalize(); err != nil {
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
		if v.Node, v.Channel, err = splitNodeChannel(nodes[0]); err != nil {
			return DriverVariable{}, fmt.Errorf("variable %q: %w", v.Name, err)
		}
	default:
		v.Nodes = nodes
	}
	return v, nil
}

func splitNodeChannel(s string) (node, channel string, err error) {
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
type drvResolved struct {
	src    Driver
	node   int
	ch     drvChannel
	morph  int
	order  string
	vars   []drvVar
	values map[string]float64
	lo, hi float64
}

type drvVar struct {
	src   DriverVariable
	nodes [2]int
	ch    drvChannel
	morph int
}

func drvResolveNode(doc *gltf.Document, spec string) (int, error) {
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
		names[i] = aprpNodeDisplayName(doc, i)
	}
	return -1, fmt.Errorf("node %q not found (available: %v)", spec, names)
}

func drvResolveMorph(doc *gltf.Document, node int, spec string) (int, error) {
	n := len(gltf.ResolveWeights(doc, node))
	if n == 0 {
		return -1, fmt.Errorf("node %q has no morph targets", aprpNodeDisplayName(doc, node))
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
	return -1, fmt.Errorf("node %q has no morph target %q (available: %v)", aprpNodeDisplayName(doc, node), spec, avail)
}

func drvResolve(doc *gltf.Document, d Driver) (drvResolved, error) {
	if err := d.normalize(); err != nil {
		return drvResolved{}, err
	}
	r := drvResolved{src: d, morph: -1, order: eulerOrder(d.Target.RotationMode), values: map[string]float64{}, lo: math.Inf(1), hi: math.Inf(-1)}
	var err error
	if r.node, err = drvResolveNode(doc, d.Target.Node); err != nil {
		return r, fmt.Errorf("target: %w", err)
	}
	r.ch, _ = parseDriverChannel(d.Target.Channel)
	if r.ch.kind == 'm' {
		if r.morph, err = drvResolveMorph(doc, r.node, r.ch.morph); err != nil {
			return r, fmt.Errorf("target: %w", err)
		}
	} else if doc.Nodes[r.node].MatrixNotTRS {
		return r, fmt.Errorf("target: node %q has a matrix that is not a translation, rotation and scale", d.Target.Node)
	}
	for _, v := range d.Variables {
		rv := drvVar{src: v, morph: -1}
		specs := v.Nodes
		if v.Node != "" {
			specs = []string{v.Node}
			rv.ch, _ = parseDriverChannel(v.Channel)
		}
		for k, s := range specs {
			if rv.nodes[k], err = drvResolveNode(doc, s); err != nil {
				return r, fmt.Errorf("variable %q: %w", v.Name, err)
			}
		}
		if rv.ch.kind == 'm' {
			if rv.morph, err = drvResolveMorph(doc, rv.nodes[0], rv.ch.morph); err != nil {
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

// ApplyDriversFile reads the .glb at in, bakes o.Drivers (or the drivers it stores) into its clip unless o.NoBake, stores them in its node extras with o.Export, and writes the result to out atomically.
func ApplyDriversFile(in, out string, o DriverOptions) (DriverReport, error) {
	glb, err := os.ReadFile(in)
	if err != nil {
		return DriverReport{}, err
	}
	if len(o.Drivers) == 0 && len(o.RBF) == 0 {
		if o.Drivers, err = ReadDrivers(glb); err != nil {
			return DriverReport{}, err
		}
		if o.RBF, err = ReadRBF(glb); err != nil {
			return DriverReport{}, err
		}
		if len(o.Drivers) == 0 && len(o.RBF) == 0 {
			return DriverReport{}, fmt.Errorf("no drivers given and %s stores none in extras.%s or extras.%s", in, DriverExtrasKey, RBFExtrasKey)
		}
	}
	if o.NoBake && !o.Export && !o.PoseClips {
		return DriverReport{}, errors.New("nothing to do: NoBake without Export or PoseClips")
	}
	res, rep := glb, DriverReport{}
	if !o.NoBake {
		if res, rep, err = ApplyDrivers(glb, o); err != nil {
			return rep, err
		}
	}
	if o.Export && len(o.Drivers) > 0 {
		var exp DriverExport
		if res, exp, err = ExportDrivers(res, o.Drivers); err != nil {
			return rep, err
		}
		rep.Exported = &exp
	}
	if o.Export && len(o.RBF) > 0 {
		var exp RBFExport
		if res, exp, err = ExportRBF(res, o.RBF); err != nil {
			return rep, err
		}
		rep.RBFExported = &exp
	}
	if o.PoseClips && len(o.RBF) > 0 {
		if res, rep.PoseClips, err = AddRBFPoseClips(res, o.RBF); err != nil {
			return rep, err
		}
	}
	return rep, manmWriteFileAtomic(out, res)
}

// ApplyDrivers samples the clip of glb at its key times (or o.FPS), evaluates o.Drivers in order on each sample, each seeing the values the ones before it wrote, and rewrites the driven channels of the clip; its other channels, clips and data are kept.
func ApplyDrivers(glb []byte, o DriverOptions) ([]byte, DriverReport, error) {
	var rep DriverReport
	if len(o.Drivers) == 0 && len(o.RBF) == 0 {
		return nil, rep, errors.New("no drivers")
	}
	if o.FPS < 0 {
		return nil, rep, fmt.Errorf("fps must be >= 0, got %d", o.FPS)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("the model has no animation clip to drive; add one first (for example with kiln morphanim or kiln animprop)")
	}
	ai := 0
	if o.Clip != "" {
		if ai = findAnimationIndex(doc, o.Clip); ai < 0 {
			return nil, rep, fmt.Errorf("the model has no clip %q (it has %v)", o.Clip, availableClipNames(doc))
		}
	}
	src := doc.Animations[ai]
	rep.Clip = src.Name

	drivers := make([]drvResolved, len(o.Drivers))
	for i, d := range o.Drivers {
		if drivers[i], err = drvResolve(doc, d); err != nil {
			return nil, rep, fmt.Errorf("drivers[%d]: %w", i, err)
		}
	}
	rbfs := make([]rbfResolved, len(o.RBF))
	for i, d := range o.RBF {
		if rbfs[i], err = rbfResolve(doc, d); err != nil {
			return nil, rep, fmt.Errorf("rbf[%d] (%s): %w", i, d.Name, err)
		}
	}

	dur := asliceAnimDuration(src)
	var times []float64
	if o.FPS > 0 {
		times = frameTimes(dur, o.FPS)
	} else {
		for _, ch := range src.Channels {
			for _, t := range ch.Times {
				times = append(times, float64(t))
			}
		}
		slices.Sort(times)
		times = slices.CompactFunc(times, func(a, b float64) bool { return math.Abs(a-b) < 1e-6 })
	}
	if len(times) == 0 {
		times = []float64{0}
	}

	type key struct {
		node int
		path gltf.TargetPath
	}
	var driven []key
	for _, r := range rbfs {
		for _, d := range r.outputs {
			if k := (key{d.node, drvPath(d.ch)}); !slices.Contains(driven, k) {
				driven = append(driven, k)
			}
		}
	}
	for _, d := range drivers {
		k := key{d.node, drvPath(d.ch)}
		if !slices.Contains(driven, k) {
			driven = append(driven, k)
		}
	}
	values := make([][]float32, len(driven))

	pose := newDrvPose(doc)
	for _, t := range times {
		pose.reset()
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
				continue
			}
			pose.set(ch.TargetNode, ch.Path, sampleOrigChannelFlat(ch, float32(t)))
		}
		for i := range rbfs {
			rbfs[i].apply(pose)
		}
		for i := range drivers {
			d := &drivers[i]
			v, err := pose.evaluate(d)
			if err != nil {
				return nil, rep, fmt.Errorf("drivers[%d] (%s/%s) at %.4g s: %w", i, d.src.Target.Node, d.src.Target.Channel, t, err)
			}
			pose.write(d, v)
			d.lo, d.hi = min(d.lo, v), max(d.hi, v)
		}
		for i, k := range driven {
			values[i] = append(values[i], pose.get(k.node, k.path)...)
		}
	}

	clip := asliceClip{Name: src.Name}
	written := make([]bool, len(driven))
	newChannel := func(i int) asliceChannel {
		ch := asliceChannel{Node: driven[i].node, Path: string(driven[i].path), Interpolation: "LINEAR", Values: values[i], Stride: len(values[i]) / len(times)}
		for _, t := range times {
			ch.Times = append(ch.Times, float32(t))
		}
		if driven[i].path == gltf.PathRotation {
			normalizeAndUnwrapQuats(ch.Values)
		}
		written[i] = true
		return ch
	}
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		if i := slices.Index(driven, key{ch.TargetNode, ch.Path}); i >= 0 {
			if !written[i] {
				clip.Channels = append(clip.Channels, newChannel(i))
			}
			continue
		}
		clip.Channels = append(clip.Channels, asliceChannel{
			Node: ch.TargetNode, Path: string(ch.Path), Interpolation: string(ch.Interpolation),
			Times: slices.Clone(ch.Times), Values: slices.Clone(ch.Values), Stride: ch.Stride,
		})
	}
	for i := range driven {
		if !written[i] {
			clip.Channels = append(clip.Channels, newChannel(i))
		}
	}

	entries := make([]asliceAnimEntry, len(doc.Animations))
	for i := range doc.Animations {
		entries[i] = asliceAnimEntry{KeepIndex: i, ExtrasFrom: -1}
	}
	entries[ai] = asliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &clip}
	out, err := asliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("repack glb: %w", err)
	}

	rep.Duration, rep.Frames, rep.TotalAnimations = r6(dur), len(times), len(doc.Animations)
	for _, d := range drivers {
		rep.Outputs = append(rep.Outputs, DriverOutput{Node: aprpNodeDisplayName(doc, d.node), Channel: d.src.Target.Channel, Min: r6(d.lo), Max: r6(d.hi)})
	}
	for i := range rbfs {
		rep.RBF = append(rep.RBF, rbfs[i].report(doc))
	}
	for _, k := range driven {
		rep.Channels = append(rep.Channels, aprpNodeDisplayName(doc, k.node)+"/"+string(k.path))
	}
	return out, rep, nil
}

func drvPath(ch drvChannel) gltf.TargetPath {
	switch ch.kind {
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
type drvPose struct {
	doc               *gltf.Document
	restT, restS      [][3]float64
	restR             []quat64
	restW             [][]float64
	t, s              [][3]float64
	r                 []quat64
	w                 [][]float64
	world             [][16]float64
	worldOK, visiting []bool
	// prevEuler keeps the last Euler angles of each rot_* target, so a decomposition picks the solution nearest the sample before.
	prevEuler map[int][3]float64
}

func newDrvPose(doc *gltf.Document) *drvPose {
	n := len(doc.Nodes)
	p := &drvPose{
		doc: doc, restT: make([][3]float64, n), restS: make([][3]float64, n), restR: make([]quat64, n), restW: make([][]float64, n),
		t: make([][3]float64, n), s: make([][3]float64, n), r: make([]quat64, n), w: make([][]float64, n),
		world: make([][16]float64, n), worldOK: make([]bool, n), visiting: make([]bool, n), prevEuler: map[int][3]float64{},
	}
	for i, nd := range doc.Nodes {
		p.restT[i] = [3]float64{float64(nd.Translation.X), float64(nd.Translation.Y), float64(nd.Translation.Z)}
		p.restS[i] = [3]float64{float64(nd.Scale.X), float64(nd.Scale.Y), float64(nd.Scale.Z)}
		p.restR[i] = quat64{float64(nd.Rotation.X), float64(nd.Rotation.Y), float64(nd.Rotation.Z), float64(nd.Rotation.W)}.norm()
		for _, w := range gltf.ResolveWeights(doc, i) {
			p.restW[i] = append(p.restW[i], float64(w))
		}
		p.w[i] = make([]float64, len(p.restW[i]))
	}
	return p
}

func (p *drvPose) reset() {
	copy(p.t, p.restT)
	copy(p.s, p.restS)
	copy(p.r, p.restR)
	for i := range p.w {
		copy(p.w[i], p.restW[i])
	}
	clear(p.worldOK)
}

func (p *drvPose) set(node int, path gltf.TargetPath, v []float32) {
	f := func(i int) float64 { return float64(v[i]) }
	switch {
	case path == gltf.PathTranslation && len(v) >= 3:
		p.t[node] = [3]float64{f(0), f(1), f(2)}
	case path == gltf.PathScale && len(v) >= 3:
		p.s[node] = [3]float64{f(0), f(1), f(2)}
	case path == gltf.PathRotation && len(v) >= 4:
		p.r[node] = quat64{f(0), f(1), f(2), f(3)}.norm()
	case path == gltf.PathWeights:
		for i := range min(len(v), len(p.w[node])) {
			p.w[node][i] = f(i)
		}
	}
	clear(p.worldOK)
}

func (p *drvPose) get(node int, path gltf.TargetPath) []float32 {
	switch path {
	case gltf.PathTranslation:
		return []float32{float32(p.t[node][0]), float32(p.t[node][1]), float32(p.t[node][2])}
	case gltf.PathScale:
		return []float32{float32(p.s[node][0]), float32(p.s[node][1]), float32(p.s[node][2])}
	case gltf.PathRotation:
		q := p.r[node]
		return []float32{float32(q.x), float32(q.y), float32(q.z), float32(q.w)}
	}
	out := make([]float32, len(p.w[node]))
	for i, w := range p.w[node] {
		out[i] = float32(w)
	}
	return out
}

func (p *drvPose) evaluate(d *drvResolved) (float64, error) {
	clear(d.values)
	var sum, lo, hi float64
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range d.vars {
		x, err := p.variable(v)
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
	switch d.src.Type {
	case DriverAverage:
		return sum / float64(len(d.vars)), nil
	case DriverSum:
		return sum, nil
	case DriverMin:
		return lo, nil
	case DriverMax:
		return hi, nil
	}
	return expr.Eval(d.src.Expression, d.values, driverFuncs)
}

func (p *drvPose) variable(v drvVar) (float64, error) {
	a := v.nodes[0]
	switch v.src.Type {
	case DriverVarSingleProp:
		switch v.ch.kind {
		case 'm':
			return p.w[a][v.morph], nil
		case 'l':
			return p.t[a][v.ch.axis], nil
		case 's':
			return p.s[a][v.ch.axis], nil
		}
		return quatToEuler(p.r[a], "xyz")[v.ch.axis], nil
	case DriverVarTransform:
		loc, rot, size := p.t[a], p.r[a], p.s[a]
		if v.src.Space == "world" {
			loc, rot, size = matDecompose(p.worldMatrix(a))
		}
		switch v.ch.kind {
		case 'l':
			return loc[v.ch.axis], nil
		case 's':
			return size[v.ch.axis], nil
		}
		return rotationChannel(rot, v.src.RotationMode, v.ch.axis), nil
	case DriverVarRotationDiff:
		_, q1, _ := matDecompose(p.worldMatrix(a))
		_, q2, _ := matDecompose(p.worldMatrix(v.nodes[1]))
		d := quatMul64(quatConj64(q1), q2)
		return 2 * math.Atan2(math.Sqrt(d.x*d.x+d.y*d.y+d.z*d.z), math.Abs(d.w)), nil
	}
	pa, pb := p.t[a], p.t[v.nodes[1]]
	if v.src.Space == "world" {
		pa, _, _ = matDecompose(p.worldMatrix(a))
		pb, _, _ = matDecompose(p.worldMatrix(v.nodes[1]))
	}
	return math.Sqrt((pa[0]-pb[0])*(pa[0]-pb[0]) + (pa[1]-pb[1])*(pa[1]-pb[1]) + (pa[2]-pb[2])*(pa[2]-pb[2])), nil
}

func (p *drvPose) write(d *drvResolved, v float64) {
	n := d.node
	switch d.ch.kind {
	case 'm':
		p.w[n][d.morph] = v
		return
	case 'l':
		p.t[n][d.ch.axis] = v
	case 's':
		p.s[n][d.ch.axis] = v
	case 'r':
		e := quatToEuler(p.r[n], d.order)
		if prev, ok := p.prevEuler[n]; ok {
			e = compatibleEuler(e, prev, d.order)
		}
		e[d.ch.axis] = v
		p.prevEuler[n] = e
		p.r[n] = eulerToQuat(e, d.order)
	}
	clear(p.worldOK)
}

func (p *drvPose) worldMatrix(i int) [16]float64 {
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
		local = trsMatrix(p.t[i], p.r[i], p.s[i])
	}
	m := local
	if par := nd.Parent; par >= 0 && par < len(p.doc.Nodes) && !p.visiting[i] {
		p.visiting[i] = true
		m = matMul64(p.worldMatrix(par), local)
		p.visiting[i] = false
	}
	p.world[i], p.worldOK[i] = m, true
	return m
}

// rotationChannel reads axis (0..2 for x..z, 3 for w) of q the way a Blender Transform Channel variable does in mode.
func rotationChannel(q quat64, mode string, axis int) float64 {
	switch mode {
	case "quaternion":
		return [4]float64{q.x, q.y, q.z, q.w}[axis]
	case "swing_twist_x", "swing_twist_y", "swing_twist_z":
		twistAxis := int(mode[len(mode)-1] - 'x')
		swing, twist := swingTwist(q, twistAxis)
		if axis == twistAxis {
			return twist
		}
		c := [3]float64{swing.x, swing.y, swing.z}[axis]
		return 2 * math.Asin(max(-1, min(1, c)))
	}
	return quatToEuler(q, eulerOrder(mode))[axis]
}

// swingTwist splits q into a swing and a twist about axis, as Blender's quat_split_swing_and_twist, returning the swing and the signed twist angle.
func swingTwist(q quat64, axis int) (quat64, float64) {
	if q.w < 0 {
		q = q.neg()
	}
	t := [3]float64{q.x, q.y, q.z}[axis]
	r := math.Hypot(q.w, t)
	var tw quat64
	angle := math.Pi
	if r < 1e-9 {
		tw = axisQuat(axis, math.Pi)
	} else {
		tw = quat64{w: q.w / r}
		switch axis {
		case 0:
			tw.x = t / r
		case 1:
			tw.y = t / r
		default:
			tw.z = t / r
		}
		angle = 2 * math.Atan2(t, q.w)
	}
	return quatMul64(q, quatConj64(tw)), angle
}

func quatMul64(a, b quat64) quat64 {
	return quat64{
		x: a.w*b.x + a.x*b.w + a.y*b.z - a.z*b.y,
		y: a.w*b.y - a.x*b.z + a.y*b.w + a.z*b.x,
		z: a.w*b.z + a.x*b.y - a.y*b.x + a.z*b.w,
		w: a.w*b.w - a.x*b.x - a.y*b.y - a.z*b.z,
	}
}

func quatConj64(q quat64) quat64 { return quat64{-q.x, -q.y, -q.z, q.w} }

func axisQuat(axis int, angle float64) quat64 {
	s, c := math.Sincos(angle / 2)
	q := quat64{w: c}
	switch axis {
	case 0:
		q.x = s
	case 1:
		q.y = s
	default:
		q.z = s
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
func eulerToQuat(e [3]float64, order string) quat64 {
	i, j, k, _ := eulerAxes(order)
	return quatMul64(axisQuat(k, e[k]), quatMul64(axisQuat(j, e[j]), axisQuat(i, e[i]))).norm()
}

// quatToEuler decomposes q into angles indexed by axis x, y, z, applied in order, the inverse of eulerToQuat.
func quatToEuler(q quat64, order string) [3]float64 {
	return rotToEuler(quatRot(q.norm()), order)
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
func quatRot(q quat64) [3][3]float64 {
	x, y, z, w := q.x, q.y, q.z, q.w
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}

// rotQuat returns the unit quaternion of a row-major rotation matrix.
func rotQuat(m [3][3]float64) quat64 {
	tr := m[0][0] + m[1][1] + m[2][2]
	var q quat64
	switch {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = quat64{(m[2][1] - m[1][2]) / s, (m[0][2] - m[2][0]) / s, (m[1][0] - m[0][1]) / s, s / 4}
	case m[0][0] > m[1][1] && m[0][0] > m[2][2]:
		s := 2 * math.Sqrt(1+m[0][0]-m[1][1]-m[2][2])
		q = quat64{s / 4, (m[0][1] + m[1][0]) / s, (m[0][2] + m[2][0]) / s, (m[2][1] - m[1][2]) / s}
	case m[1][1] > m[2][2]:
		s := 2 * math.Sqrt(1+m[1][1]-m[0][0]-m[2][2])
		q = quat64{(m[0][1] + m[1][0]) / s, s / 4, (m[1][2] + m[2][1]) / s, (m[0][2] - m[2][0]) / s}
	default:
		s := 2 * math.Sqrt(1+m[2][2]-m[0][0]-m[1][1])
		q = quat64{(m[0][2] + m[2][0]) / s, (m[1][2] + m[2][1]) / s, s / 4, (m[1][0] - m[0][1]) / s}
	}
	if q.w < 0 {
		q = q.neg()
	}
	return q.norm()
}

// trsMatrix returns the column-major matrix T * R * S.
func trsMatrix(t [3]float64, q quat64, s [3]float64) [16]float64 {
	r := quatRot(q)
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
func matDecompose(m [16]float64) ([3]float64, quat64, [3]float64) {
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
