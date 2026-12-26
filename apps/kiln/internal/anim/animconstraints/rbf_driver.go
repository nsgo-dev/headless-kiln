package animconstraints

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"go.yaml.in/yaml/v3"
)

// RBF pose driver distances between two rotations of a source joint: the angle between them, the angle between the twist axis each points along (the swing), or the difference of their twists about it, as Unreal's Pose Driver measures with Quaternion, SwingAngle and TwistAngle.
const (
	RBFDistanceQuaternion = "quaternion"
	RBFDistanceSwing      = "swing"
	RBFDistanceTwist      = "twist"
)

// RBFDistances are the accepted distances, in the order references list them.
var RBFDistances = []string{RBFDistanceQuaternion, RBFDistanceSwing, RBFDistanceTwist}

// rbfDefaultRegularization is added to the kernel matrix's diagonal: small enough that each target pose gives its own outputs well within 1e-6, large enough to keep close poses solvable.
const rbfDefaultRegularization = 1e-10

// RBFDriver is a radial basis function pose driver: target poses of its source joints, each with the values its outputs take there, interpolated with a Gaussian kernel so a pose between targets blends their outputs and one far from all of them adds nothing.
type RBFDriver struct {
	Name string `yaml:"name"`
	// Sources are the joints whose local rotations, relative to their rest rotations, make up a pose.
	Sources []string `yaml:"sources"`
	// Distance is one of RBFDistances; empty means quaternion.
	Distance string `yaml:"distance"`
	// TwistAxis is the local axis, x, y or z, swing and twist are measured about; empty or auto picks the axis nearest each source's first child.
	TwistAxis string `yaml:"twistAxis"`
	// Radius is the Gaussian kernel's width in degrees; 0 uses the mean distance between the poses.
	Radius float64 `yaml:"radius"`
	// Normalize scales the pose weights down to sum to 1 wherever they sum above 1.
	Normalize bool `yaml:"normalize"`
	// Regularization is added to the kernel matrix's diagonal before solving; 0 uses 1e-10.
	Regularization float64 `yaml:"regularization"`
	// Outputs are the channels the poses set, as <node>/<channel> with kiln driver's channels: morph:<target>, loc_x..loc_z, rot_x..rot_z (XYZ Euler radians) and scale_x..scale_z.
	Outputs []string  `yaml:"outputs"`
	Poses   []RBFPose `yaml:"poses"`
}

// RBFPose is one target pose: the sources' rotations, read from Clip at Time and then set by Rotations (XYZ Euler degrees) or Quaternions (x, y, z, w), all relative to rest, and the Values its outputs add there, one per output.
type RBFPose struct {
	Name        string                `yaml:"name"`
	Clip        string                `yaml:"clip"`
	Time        float64               `yaml:"time"`
	Rotations   map[string][3]float64 `yaml:"rotations"`
	Quaternions map[string][4]float64 `yaml:"quaternions"`
	Values      []float64             `yaml:"values"`
}

// RBFReport is what one RBF driver wrote over the clip.
type RBFReport struct {
	Name string `json:"name"`
	// Poses counts the target poses, the rest pose Kiln adds when none sits at rest included.
	Poses int `json:"poses"`
	// Radius is the kernel width used, in degrees.
	Radius  float64                       `json:"radius"`
	Outputs []animrootmotion.DriverOutput `json:"outputs"`
	// TargetError is the largest difference between an output and its value at a target pose, evaluated at the targets.
	TargetError float64 `json:"targetError"`
}

// RBFFile is the mapping form of an RBF drivers file; the file may also be its rbf list alone.
type RBFFile struct {
	RBF []RBFDriver `yaml:"rbf"`
}

// ParseRBFYAML decodes and checks a YAML or JSON file of RBF drivers: a list, or a mapping with an rbf list.
func ParseRBFYAML(data []byte) ([]RBFDriver, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return nil, errors.New("the file is empty")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var out []RBFDriver
	switch root.Content[0].Kind {
	case yaml.SequenceNode:
		if err := dec.Decode(&out); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
	case yaml.MappingNode:
		var file RBFFile
		if err := dec.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		out = file.RBF
	default:
		return nil, errors.New("expected a list of RBF drivers or a mapping with an rbf list")
	}
	if len(out) == 0 {
		return nil, errors.New("no RBF drivers defined")
	}
	var names []string
	for i := range out {
		if err := out[i].InternalNormalize(); err != nil {
			return nil, fmt.Errorf("rbf[%d]: %w", i, err)
		}
		if slices.Contains(names, out[i].Name) {
			return nil, fmt.Errorf("rbf[%d]: duplicate name %q", i, out[i].Name)
		}
		names = append(names, out[i].Name)
	}
	return out, nil
}

// normalize checks d without a model and fills its defaults.
func (d *RBFDriver) InternalNormalize() error {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || strings.ContainsAny(d.Name, "/\\ \t") {
		return fmt.Errorf("name %q must be non-empty without spaces or slashes; it names the poses clip and the Unreal pose asset", d.Name)
	}
	if len(d.Sources) == 0 {
		return errors.New("needs at least one source joint")
	}
	for i, s := range d.Sources {
		if d.Sources[i] = strings.TrimSpace(s); d.Sources[i] == "" {
			return fmt.Errorf("sources[%d] is empty", i)
		}
	}
	d.Distance = strings.ToLower(strings.TrimSpace(d.Distance))
	if d.Distance == "" {
		d.Distance = RBFDistanceQuaternion
	}
	if !slices.Contains(RBFDistances, d.Distance) {
		return fmt.Errorf("distance %q (want %s)", d.Distance, strings.Join(RBFDistances, ", "))
	}
	d.TwistAxis = strings.ToLower(strings.TrimSpace(d.TwistAxis))
	if d.TwistAxis == "" {
		d.TwistAxis = "auto"
	}
	if !slices.Contains([]string{"auto", "x", "y", "z"}, d.TwistAxis) {
		return fmt.Errorf("twistAxis %q (want auto, x, y or z)", d.TwistAxis)
	}
	if !(d.Radius >= 0) || math.IsInf(d.Radius, 0) {
		return fmt.Errorf("radius %v must be a finite number of degrees >= 0", d.Radius)
	}
	if !(d.Regularization >= 0) || math.IsInf(d.Regularization, 0) {
		return fmt.Errorf("regularization %v must be finite and >= 0", d.Regularization)
	}
	if d.Regularization == 0 {
		d.Regularization = rbfDefaultRegularization
	}
	if len(d.Outputs) == 0 {
		return errors.New("needs at least one output")
	}
	for i, o := range d.Outputs {
		_, ch, err := animrootmotion.SplitNodeChannel(o)
		if err == nil {
			var c animrootmotion.DrvChannel
			if c, err = animrootmotion.ParseDriverChannel(ch); err == nil && c.Kind == 'r' && c.Axis == 3 {
				err = errors.New("rot_w is not drivable; drive rot_x..rot_z as Euler angles")
			}
		}
		if err != nil {
			return fmt.Errorf("outputs[%d]: %w", i, err)
		}
		d.Outputs[i] = strings.TrimSpace(o)
	}
	if len(d.Poses) == 0 {
		return errors.New("needs at least one pose")
	}
	var names []string
	for i := range d.Poses {
		p := &d.Poses[i]
		if p.Name = strings.TrimSpace(p.Name); p.Name == "" {
			p.Name = "pose" + strconv.Itoa(i)
		}
		if slices.Contains(names, p.Name) {
			return fmt.Errorf("poses[%d]: duplicate name %q", i, p.Name)
		}
		names = append(names, p.Name)
		if len(p.Values) != len(d.Outputs) {
			return fmt.Errorf("poses[%d] (%s): %d values for %d outputs", i, p.Name, len(p.Values), len(d.Outputs))
		}
		for _, v := range p.Values {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("poses[%d] (%s): values must be finite", i, p.Name)
			}
		}
		if p.Clip == "" && p.Time != 0 {
			return fmt.Errorf("poses[%d] (%s): time needs a clip", i, p.Name)
		}
		for k := range p.Rotations {
			if _, both := p.Quaternions[k]; both {
				return fmt.Errorf("poses[%d] (%s): %s has both a rotation and a quaternion", i, p.Name, k)
			}
		}
	}
	return nil
}

// rbfResolved is an RBF driver bound to a document, with its poses captured and its system solved.
type rbfResolved struct {
	src     RBFDriver
	sources []int
	axes    []int
	outputs []animrootmotion.DrvResolved
	names   []string
	// poses holds each pose's source rotations relative to rest, values its output values.
	poses  [][]animcore.Quat64
	values [][]float64
	radius float64
	// coef is (Φ + λI)⁻¹; the pose weights at a pose x are coef · k(x), k_i = exp(−(d(x, pose_i) / radius)²).
	coef   [][]float64
	lo, hi []float64
}

// rbfAxisNames are the twist axes by index.
var rbfAxisNames = [3]string{"x", "y", "z"}

func rbfResolve(doc *gltf.Document, d RBFDriver) (rbfResolved, error) {
	if err := d.InternalNormalize(); err != nil {
		return rbfResolved{}, err
	}
	r := rbfResolved{src: d}
	for _, s := range d.Sources {
		n, err := animrootmotion.DrvResolveNode(doc, s)
		if err != nil {
			return r, fmt.Errorf("sources: %w", err)
		}
		if slices.Contains(r.sources, n) {
			return r, fmt.Errorf("sources: %q is listed twice", s)
		}
		if doc.Nodes[n].MatrixNotTRS {
			return r, fmt.Errorf("sources: node %q has a matrix that is not a translation, rotation and scale", s)
		}
		r.sources = append(r.sources, n)
		r.axes = append(r.axes, rbfTwistAxis(doc, n, d.TwistAxis))
	}
	for _, o := range d.Outputs {
		node, ch, _ := animrootmotion.SplitNodeChannel(o)
		res, err := rbfResolveOutput(doc, node, ch)
		if err != nil {
			return r, fmt.Errorf("output %q: %w", o, err)
		}
		if slices.ContainsFunc(r.outputs, func(x animrootmotion.DrvResolved) bool {
			return x.Node == res.Node && x.Ch.Kind == res.Ch.Kind && animrootmotion.DrvChannelIndex(x.Ch, x.Morph) == animrootmotion.DrvChannelIndex(res.Ch, res.Morph)
		}) {
			return r, fmt.Errorf("output %q is listed twice", o)
		}
		r.outputs = append(r.outputs, res)
	}
	for i, p := range d.Poses {
		rot, err := rbfCapture(doc, &r, p)
		if err != nil {
			return r, fmt.Errorf("poses[%d] (%s): %w", i, p.Name, err)
		}
		r.names = append(r.names, p.Name)
		r.poses = append(r.poses, rot)
		r.values = append(r.values, slices.Clone(p.Values))
	}
	rest := make([]animcore.Quat64, len(r.sources))
	for i := range rest {
		rest[i] = animcore.Quat64{W: 1}
	}
	if !slices.ContainsFunc(r.poses, func(p []animcore.Quat64) bool { return r.Distance(p, rest) < 1e-6 }) {
		name := "rest"
		for slices.Contains(r.names, name) {
			name = "_" + name
		}
		r.names = slices.Insert(r.names, 0, name)
		r.poses = slices.Insert(r.poses, 0, rest)
		r.values = slices.Insert(r.values, 0, make([]float64, len(r.outputs)))
	}
	n := len(r.poses)
	if n < 2 {
		return r, errors.New("needs a pose away from rest")
	}
	for i := range n {
		for j := range i {
			if r.Distance(r.poses[i], r.poses[j]) < 1e-6 {
				return r, fmt.Errorf("poses %q and %q have the same source rotations under distance %s", r.names[j], r.names[i], d.Distance)
			}
		}
	}
	r.radius = d.Radius * math.Pi / 180
	if r.radius == 0 {
		var sum float64
		for i := range n {
			for j := range i {
				sum += r.Distance(r.poses[i], r.poses[j])
			}
		}
		r.radius = sum / float64(n*(n-1)/2)
	}
	phi := make([][]float64, n)
	for i := range n {
		phi[i] = make([]float64, n)
		for j := range n {
			phi[i][j] = r.kernel(r.Distance(r.poses[i], r.poses[j]))
		}
		phi[i][i] += d.Regularization
	}
	var err error
	if r.coef, err = rbfInvert(phi); err != nil {
		return r, err
	}
	r.lo, r.hi = make([]float64, len(r.outputs)), make([]float64, len(r.outputs))
	for o := range r.outputs {
		r.lo[o], r.hi[o] = math.Inf(1), math.Inf(-1)
	}
	return r, nil
}

func rbfResolveOutput(doc *gltf.Document, node, channel string) (animrootmotion.DrvResolved, error) {
	ch, err := animrootmotion.ParseDriverChannel(channel)
	if err != nil {
		return animrootmotion.DrvResolved{}, err
	}
	r := animrootmotion.DrvResolved{Ch: ch, Morph: -1, Order: "xyz", Src: animrootmotion.Driver{Target: animrootmotion.DriverTarget{Node: node, Channel: channel, RotationMode: "xyz"}}}
	if r.Node, err = animrootmotion.DrvResolveNode(doc, node); err != nil {
		return r, err
	}
	if ch.Kind == 'm' {
		r.Morph, err = animrootmotion.DrvResolveMorph(doc, r.Node, ch.Morph)
		return r, err
	}
	if doc.Nodes[r.Node].MatrixNotTRS {
		return r, fmt.Errorf("node %q has a matrix that is not a translation, rotation and scale", node)
	}
	return r, nil
}

// rbfTwistAxis resolves mode for node n: a named axis, or for auto the local axis nearest the direction to its first child, y without one.
func rbfTwistAxis(doc *gltf.Document, n int, mode string) int {
	if mode != "auto" {
		return int(mode[0] - 'x')
	}
	nd := doc.Nodes[n]
	if len(nd.Children) == 0 {
		return 1
	}
	t := doc.Nodes[nd.Children[0]].Translation
	v := [3]float64{math.Abs(float64(t.X)), math.Abs(float64(t.Y)), math.Abs(float64(t.Z))}
	best := 1
	for a := range 3 {
		if v[a] > v[best] {
			best = a
		}
	}
	return best
}

// rbfCapture returns pose p's source rotations relative to rest.
func rbfCapture(doc *gltf.Document, r *rbfResolved, p RBFPose) ([]animcore.Quat64, error) {
	pose := animrootmotion.NewDrvPose(doc)
	pose.Reset()
	if p.Clip != "" {
		ai := animcore.FindClipIndex(doc, p.Clip)
		if ai < 0 {
			return nil, diag.Usagef("the model has no clip %q (it has %v)", p.Clip, animcore.AvailableClipNames(doc))
		}
		a := doc.Animations[ai]
		if dur := animcore.AsliceAnimDuration(a); p.Time < 0 || p.Time > dur+1e-6 {
			return nil, fmt.Errorf("time %v is outside clip %q (0..%v s)", p.Time, p.Clip, animcore.R6(dur))
		}
		for _, ch := range a.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
				continue
			}
			pose.Set(ch.TargetNode, ch.Path, animcore.SampleOrigChannelFlat(ch, float32(p.Time)))
		}
	}
	out := make([]animcore.Quat64, len(r.sources))
	for i, s := range r.sources {
		out[i] = animrootmotion.QuatMul64(animrootmotion.QuatConj64(pose.RestR[s]), pose.R[s]).Norm()
	}
	set := func(spec string, q animcore.Quat64) error {
		n, err := animrootmotion.DrvResolveNode(doc, spec)
		if err != nil {
			return err
		}
		i := slices.Index(r.sources, n)
		if i < 0 {
			return fmt.Errorf("%q is not a source", spec)
		}
		out[i] = q.Norm()
		return nil
	}
	for _, k := range rbfSortedKeys(p.Rotations) {
		e := p.Rotations[k]
		if err := set(k, animrootmotion.EulerToQuat([3]float64{e[0] * math.Pi / 180, e[1] * math.Pi / 180, e[2] * math.Pi / 180}, "xyz")); err != nil {
			return nil, fmt.Errorf("rotations: %w", err)
		}
	}
	for _, k := range rbfSortedKeys(p.Quaternions) {
		q := p.Quaternions[k]
		if q == [4]float64{} {
			return nil, fmt.Errorf("quaternions: %s is zero", k)
		}
		if err := set(k, animcore.Quat64{X: q[0], Y: q[1], Z: q[2], W: q[3]}); err != nil {
			return nil, fmt.Errorf("quaternions: %w", err)
		}
	}
	for i := range out {
		if out[i].W < 0 {
			out[i] = out[i].Neg()
		}
	}
	return out, nil
}

func rbfSortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// distance is the root sum square of the per-source distances between two poses, in radians.
func (r *rbfResolved) Distance(a, b []animcore.Quat64) float64 {
	var s float64
	for j := range a {
		d := rbfAngle(a[j], b[j], r.src.Distance, r.axes[j])
		s += d * d
	}
	return math.Sqrt(s)
}

func rbfAngle(a, b animcore.Quat64, method string, axis int) float64 {
	switch method {
	case RBFDistanceSwing:
		va, vb := animrootmotion.QuatRot(a), animrootmotion.QuatRot(b)
		u := [3]float64{va[0][axis], va[1][axis], va[2][axis]}
		v := [3]float64{vb[0][axis], vb[1][axis], vb[2][axis]}
		c := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		return math.Atan2(math.Sqrt(c[0]*c[0]+c[1]*c[1]+c[2]*c[2]), u[0]*v[0]+u[1]*v[1]+u[2]*v[2])
	case RBFDistanceTwist:
		_, ta := animrootmotion.SwingTwist(a, axis)
		_, tb := animrootmotion.SwingTwist(b, axis)
		return math.Abs(math.Remainder(ta-tb, 2*math.Pi))
	}
	d := animrootmotion.QuatMul64(animrootmotion.QuatConj64(a), b)
	return 2 * math.Atan2(math.Sqrt(d.X*d.X+d.Y*d.Y+d.Z*d.Z), math.Abs(d.W))
}

func (r *rbfResolved) kernel(d float64) float64 {
	u := d / r.radius
	return math.Exp(-u * u)
}

// weights returns the weight of each target pose at pose x.
func (r *rbfResolved) Weights(x []animcore.Quat64) []float64 {
	k := make([]float64, len(r.poses))
	for i, p := range r.poses {
		k[i] = r.kernel(r.Distance(x, p))
	}
	w := make([]float64, len(r.poses))
	var sum float64
	for i, row := range r.coef {
		for j, c := range row {
			w[i] += c * k[j]
		}
		sum += w[i]
	}
	if r.src.Normalize && sum > 1 {
		for i := range w {
			w[i] /= sum
		}
	}
	return w
}

// outputsAt returns the values the outputs add at pose x.
func (r *rbfResolved) outputsAt(x []animcore.Quat64) []float64 {
	w := r.Weights(x)
	out := make([]float64, len(r.outputs))
	for i, wi := range w {
		for o := range out {
			out[o] += wi * r.values[i][o]
		}
	}
	return out
}

// targetError is the largest difference between an output and its target value, evaluated at the targets.
func (r *rbfResolved) targetError() float64 {
	var e float64
	for i, p := range r.poses {
		for o, v := range r.outputsAt(p) {
			e = max(e, math.Abs(v-r.values[i][o]))
		}
	}
	return e
}

// apply adds the RBF outputs at the sources' current rotations to the posed output channels.
func (r *rbfResolved) Apply(p *animrootmotion.DrvPose) {
	x := make([]animcore.Quat64, len(r.sources))
	for i, s := range r.sources {
		x[i] = animrootmotion.QuatMul64(animrootmotion.QuatConj64(p.RestR[s]), p.R[s]).Norm()
	}
	for o, dv := range r.outputsAt(x) {
		d := &r.outputs[o]
		v := p.Value(d) + dv
		p.Write(d, v)
		r.lo[o], r.hi[o] = min(r.lo[o], v), max(r.hi[o], v)
	}
}

func (r *rbfResolved) Report(doc *gltf.Document) RBFReport {
	rep := RBFReport{Name: r.src.Name, Poses: len(r.poses), Radius: animcore.R6(r.radius * 180 / math.Pi), TargetError: r.targetError()}
	for o, d := range r.outputs {
		lo, hi := r.lo[o], r.hi[o]
		if lo > hi {
			lo, hi = 0, 0
		}
		rep.Outputs = append(rep.Outputs, animrootmotion.DriverOutput{Node: animcore.AprpNodeDisplayName(doc, d.Node), Channel: d.Src.Target.Channel, Min: animcore.R6(lo), Max: animcore.R6(hi)})
	}
	return rep
}

// rbfInvert inverts the symmetric kernel matrix by Gauss-Jordan elimination with partial pivoting.
func rbfInvert(a [][]float64) ([][]float64, error) {
	n := len(a)
	m := make([][]float64, n)
	for i := range n {
		m[i] = make([]float64, 2*n)
		copy(m[i], a[i])
		m[i][n+i] = 1
	}
	for c := range n {
		p := c
		for i := c + 1; i < n; i++ {
			if math.Abs(m[i][c]) > math.Abs(m[p][c]) {
				p = i
			}
		}
		if math.Abs(m[p][c]) < 1e-14 {
			return nil, errors.New("the pose kernel matrix is singular; spread the poses apart, shrink the radius or raise the regularization")
		}
		m[c], m[p] = m[p], m[c]
		inv := 1 / m[c][c]
		for j := range m[c] {
			m[c][j] *= inv
		}
		for i := range n {
			if i == c || m[i][c] == 0 {
				continue
			}
			f := m[i][c]
			for j := range m[i] {
				m[i][j] -= f * m[c][j]
			}
		}
	}
	out := make([][]float64, n)
	for i := range n {
		out[i] = m[i][n:]
	}
	return out, nil
}
