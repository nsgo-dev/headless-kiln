package animconstraints

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Stored RBF drivers live in the extras of their first source joint, where Unreal's Pose Driver sits too, so they travel with the skeleton.
const (
	RBFExtrasKey     = "kiln_rbf"
	RBFExportVersion = 1
)

// RBFExport is the value of a node's extras.kiln_rbf and the document a -rbf-json sidecar holds.
type RBFExport struct {
	Version int         `json:"version"`
	Solvers []RBFSolver `json:"solvers"`
}

// RBFSolver is one RBF driver as a runtime evaluates it. The pose weights at a pose x are w = Coefficients · k, k_i = exp(−(d(x, pose_i) / radius)²), divided by their sum where Normalize is set and the sum is above 1; each output adds Σ w_i · values_i to its posed value.
type RBFSolver struct {
	Name     string      `json:"name"`
	Sources  []RBFSource `json:"sources"`
	Distance string      `json:"distance"`
	Kernel   string      `json:"kernel"`
	// Radius is the kernel width in degrees; AutomaticRadius says it is the mean distance between the poses.
	Radius          float64     `json:"radius"`
	AutomaticRadius bool        `json:"automaticRadius,omitempty"`
	Normalize       bool        `json:"normalize,omitempty"`
	Regularization  float64     `json:"regularization"`
	Outputs         []RBFOutput `json:"outputs"`
	// Poses lists the target poses, the rest pose first when Kiln added it.
	Poses []RBFPoseData `json:"poses"`
	// Coefficients is (Φ + λI)⁻¹, one row per pose.
	Coefficients [][]float64 `json:"coefficients"`
	Unreal       RBFUnreal   `json:"unreal"`
}

// RBFSource is a source joint and the local axis its swing and twist are measured about.
type RBFSource struct {
	Node      animrootmotion.DriverNodeRef `json:"node"`
	TwistAxis string                       `json:"twistAxis"`
}

// RBFOutput is a channel the poses drive: weights[Index], or component Index (0..2 for x..z) of translation, scale or, as an XYZ Euler angle in radians, rotation.
type RBFOutput struct {
	Node    animrootmotion.DriverNodeRef `json:"node"`
	Channel string                       `json:"channel"`
	Path    string                       `json:"path"`
	Index   int                          `json:"index"`
}

// RBFPoseData is a target pose: each source's rotation relative to its rest rotation as a quaternion (x, y, z, w) and as XYZ Euler degrees, and the values its outputs add.
type RBFPoseData struct {
	Name      string       `json:"name"`
	Rotations [][4]float64 `json:"rotations"`
	Euler     [][3]float64 `json:"euler"`
	Values    []float64    `json:"values"`
}

// RBFUnreal is the solver in the terms of Unreal's Pose Driver node (FAnimNode_PoseDriver and its FRBFParams): Poses are the frames of PosesClip, which the -unreal script turns into PoseAsset.
type RBFUnreal struct {
	PoseAsset       string   `json:"poseAsset"`
	PosesClip       string   `json:"posesClip"`
	SourceBones     []string `json:"sourceBones"`
	DriveSource     string   `json:"driveSource"`
	DriveOutput     string   `json:"driveOutput"`
	SolverType      string   `json:"solverType"`
	Function        string   `json:"function"`
	DistanceMethod  string   `json:"distanceMethod"`
	TwistAxis       string   `json:"twistAxis"`
	Radius          float64  `json:"radius"`
	NormalizeMethod string   `json:"normalizeMethod"`
}

// RBFPosesClipName is the clip AddRBFPoseClips writes for the RBF driver name.
func RBFPosesClipName(name string) string { return "rbf_" + name + "_poses" }

func (r *rbfResolved) solver(doc *gltf.Document) RBFSolver {
	s := RBFSolver{
		Name: r.src.Name, Distance: r.src.Distance, Kernel: "gaussian", Radius: r.radius * 180 / math.Pi,
		AutomaticRadius: r.src.Radius == 0, Normalize: r.src.Normalize, Regularization: r.src.Regularization,
	}
	if !s.AutomaticRadius {
		s.Radius = r.src.Radius
	}
	for i, n := range r.sources {
		s.Sources = append(s.Sources, RBFSource{Node: animrootmotion.DrvNodeRef(doc, n), TwistAxis: rbfAxisNames[r.axes[i]]})
		s.Unreal.SourceBones = append(s.Unreal.SourceBones, doc.Nodes[n].Name)
	}
	for _, o := range r.outputs {
		s.Outputs = append(s.Outputs, RBFOutput{
			Node: animrootmotion.DrvNodeRef(doc, o.Node), Channel: animrootmotion.DrvChannelSpec(doc, o.Node, o.Ch, o.Morph, o.Src.Target.Channel),
			Path: string(animrootmotion.DrvPath(o.Ch)), Index: animrootmotion.DrvChannelIndex(o.Ch, o.Morph),
		})
	}
	for i, p := range r.poses {
		pd := RBFPoseData{Name: r.names[i], Values: slices.Clone(r.values[i])}
		for _, q := range p {
			e := animrootmotion.QuatToEuler(q, "xyz")
			pd.Rotations = append(pd.Rotations, [4]float64{q.X, q.Y, q.Z, q.W})
			pd.Euler = append(pd.Euler, [3]float64{animcore.R6(e[0] * 180 / math.Pi), animcore.R6(e[1] * 180 / math.Pi), animcore.R6(e[2] * 180 / math.Pi)})
		}
		s.Poses = append(s.Poses, pd)
	}
	for _, row := range r.coef {
		s.Coefficients = append(s.Coefficients, slices.Clone(row))
	}
	u := &s.Unreal
	u.PoseAsset, u.PosesClip = "PA_"+r.src.Name, RBFPosesClipName(r.src.Name)
	u.DriveSource, u.DriveOutput, u.SolverType, u.Function = "Rotation", "DrivePoses", "Interpolative", "Gaussian"
	u.DistanceMethod = map[string]string{RBFDistanceQuaternion: "Quaternion", RBFDistanceSwing: "SwingAngle", RBFDistanceTwist: "TwistAngle"}[r.src.Distance]
	u.TwistAxis = "BA_" + strings.ToUpper(rbfAxisNames[r.axes[0]])
	u.Radius = animcore.R6(s.Radius)
	u.NormalizeMethod = "NoNormalization"
	if r.src.Normalize {
		u.NormalizeMethod = "OnlyNormalizeAboveOne"
	}
	return s
}

// driver turns a stored solver back into the RBFDriver it came from.
func (s RBFSolver) Driver(doc *gltf.Document) (RBFDriver, error) {
	d := RBFDriver{Name: s.Name, Distance: s.Distance, Normalize: s.Normalize, Regularization: s.Regularization}
	if !s.AutomaticRadius {
		d.Radius = s.Radius
	}
	if s.Kernel != "gaussian" {
		return d, fmt.Errorf("kernel %q is not gaussian", s.Kernel)
	}
	var specs []string
	for i, src := range s.Sources {
		n, err := src.Node.Resolve(doc)
		if err != nil {
			return d, fmt.Errorf("sources[%d]: %w", i, err)
		}
		specs = append(specs, animrootmotion.DrvNodeSpec(doc, n))
		if i == 0 {
			d.TwistAxis = src.TwistAxis
		} else if src.TwistAxis != d.TwistAxis {
			d.TwistAxis = "auto"
		}
	}
	d.Sources = specs
	for i, o := range s.Outputs {
		n, err := o.Node.Resolve(doc)
		if err != nil {
			return d, fmt.Errorf("outputs[%d]: %w", i, err)
		}
		d.Outputs = append(d.Outputs, animrootmotion.DrvNodeSpec(doc, n)+"/"+o.Channel)
	}
	for i, p := range s.Poses {
		if len(p.Rotations) != len(specs) {
			return d, fmt.Errorf("poses[%d]: %d rotations for %d sources", i, len(p.Rotations), len(specs))
		}
		pose := RBFPose{Name: p.Name, Values: slices.Clone(p.Values), Quaternions: map[string][4]float64{}}
		for k, q := range p.Rotations {
			pose.Quaternions[specs[k]] = q
		}
		d.Poses = append(d.Poses, pose)
	}
	return d, d.InternalNormalize()
}

// ReadRBF returns the RBF drivers stored in glb's node extras, ordered by node and then as stored.
func ReadRBF(glb []byte) ([]RBFDriver, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("load glb: %w", err)
	}
	return rbfReadStored(doc)
}

func rbfReadStored(doc *gltf.Document) ([]RBFDriver, error) {
	var out []RBFDriver
	for ni, n := range doc.Nodes {
		raw, ok, err := nodeExtrasValue(n.Extras, RBFExtrasKey)
		if err != nil || !ok {
			if err != nil {
				return nil, fmt.Errorf("node %q: %w", animcore.AprpNodeDisplayName(doc, ni), err)
			}
			continue
		}
		var ex RBFExport
		if err := json.Unmarshal(raw, &ex); err != nil {
			return nil, fmt.Errorf("node %q: extras.%s: %w", animcore.AprpNodeDisplayName(doc, ni), RBFExtrasKey, err)
		}
		if ex.Version != RBFExportVersion {
			return nil, fmt.Errorf("node %q: extras.%s: version %d is not %d", animcore.AprpNodeDisplayName(doc, ni), RBFExtrasKey, ex.Version, RBFExportVersion)
		}
		for k, s := range ex.Solvers {
			d, err := s.Driver(doc)
			if err != nil {
				return nil, fmt.Errorf("node %q: extras.%s.solvers[%d]: %w", animcore.AprpNodeDisplayName(doc, ni), RBFExtrasKey, k, err)
			}
			out = append(out, d)
		}
	}
	return out, nil
}

// nodeExtrasValue returns extras.<key> of a node's extras, reporting whether the key is present.
func nodeExtrasValue(raw json.RawMessage, key string) (json.RawMessage, bool, error) {
	t := strings.TrimSpace(string(raw))
	if len(t) == 0 || t[0] != '{' {
		return nil, false, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(t), &obj); err != nil {
		return nil, false, fmt.Errorf("extras: %w", err)
	}
	v, ok := obj[key]
	return v, ok, nil
}

// DescribeRBF resolves rbfs against glb and returns their solver data.
func DescribeRBF(glb []byte, rbfs []RBFDriver) (RBFExport, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return RBFExport{}, fmt.Errorf("load glb: %w", err)
	}
	exp := RBFExport{Version: RBFExportVersion}
	for i, d := range rbfs {
		r, err := rbfResolve(doc, d)
		if err != nil {
			return exp, fmt.Errorf("rbf[%d] (%s): %w", i, d.Name, err)
		}
		exp.Solvers = append(exp.Solvers, r.solver(doc))
	}
	return exp, nil
}

// ExportRBF stores rbfs in the extras of their first source joints, beside the RBF drivers already stored: a new one replaces a stored one of the same name. The BIN chunk is kept as it is.
func ExportRBF(glb []byte, rbfs []RBFDriver) ([]byte, RBFExport, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, RBFExport{}, fmt.Errorf("load glb: %w", err)
	}
	stored, err := rbfReadStored(doc)
	if err != nil {
		return nil, RBFExport{}, err
	}
	var all []RBFDriver
	for _, s := range stored {
		if !slices.ContainsFunc(rbfs, func(d RBFDriver) bool { return d.Name == s.Name }) {
			all = append(all, s)
		}
	}
	all = append(all, rbfs...)
	exp := RBFExport{Version: RBFExportVersion}
	byNode := map[int]any{}
	for i, d := range all {
		r, err := rbfResolve(doc, d)
		if err != nil {
			return nil, exp, fmt.Errorf("rbf[%d] (%s): %w", i, d.Name, err)
		}
		s := r.solver(doc)
		exp.Solvers = append(exp.Solvers, s)
		host := r.sources[0]
		list, _ := byNode[host].(RBFExport)
		list.Version = RBFExportVersion
		list.Solvers = append(list.Solvers, s)
		byNode[host] = list
	}
	out, err := animrootmotion.SetNodeExtrasKey(glb, len(doc.Nodes), RBFExtrasKey, byNode)
	if err != nil {
		return nil, exp, err
	}
	return out, exp, nil
}

// RBFPoseClipFPS is the frame rate of the poses clips: pose i is frame i.
const RBFPoseClipFPS = 30

// AddRBFPoseClips appends to glb, for each RBF driver, a clip named RBFPosesClipName that holds pose i at frame i of RBFPoseClipFPS, stepped: the sources at its rotations and the outputs at their rest values plus its values. A clip of that name already there is replaced.
func AddRBFPoseClips(glb []byte, rbfs []RBFDriver) ([]byte, []string, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("load glb: %w", err)
	}
	var names []string
	var clips []animcore.AsliceClip
	for i, d := range rbfs {
		r, err := rbfResolve(doc, d)
		if err != nil {
			return nil, nil, fmt.Errorf("rbf[%d] (%s): %w", i, d.Name, err)
		}
		clips = append(clips, r.posesClip(doc))
		names = append(names, clips[len(clips)-1].Name)
	}
	var entries []animcore.AsliceAnimEntry
	for i, a := range doc.Animations {
		if !slices.Contains(names, a.Name) {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: i, ExtrasFrom: -1})
		}
	}
	for i := range clips {
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &clips[i]})
	}
	out, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, nil, fmt.Errorf("repack glb: %w", err)
	}
	return out, names, nil
}

func (r *rbfResolved) posesClip(doc *gltf.Document) animcore.AsliceClip {
	type key struct {
		node int
		path gltf.TargetPath
	}
	var keys []key
	for _, s := range r.sources {
		keys = append(keys, key{s, gltf.PathRotation})
	}
	for _, o := range r.outputs {
		if k := (key{o.Node, animrootmotion.DrvPath(o.Ch)}); !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	values := make([][]float32, len(keys))
	var times []float32
	for i, p := range r.poses {
		times = append(times, float32(i)/RBFPoseClipFPS)
		pose := animrootmotion.NewDrvPose(doc)
		pose.Reset()
		for k, s := range r.sources {
			pose.R[s] = animrootmotion.QuatMul64(pose.RestR[s], p[k]).Norm()
		}
		for o := range r.outputs {
			d := &r.outputs[o]
			pose.Write(d, pose.Value(d)+r.values[i][o])
		}
		for k, kk := range keys {
			values[k] = append(values[k], pose.Get(kk.node, kk.path)...)
		}
	}
	clip := animcore.AsliceClip{Name: RBFPosesClipName(r.src.Name)}
	for k, kk := range keys {
		ch := animcore.AsliceChannel{Node: kk.node, Path: string(kk.path), Interpolation: "STEP", Times: slices.Clone(times), Values: values[k], Stride: len(values[k]) / len(times)}
		if kk.path == gltf.PathRotation {
			animcore.NormalizeAndUnwrapQuats(ch.Values)
		}
		clip.Channels = append(clip.Channels, ch)
	}
	return clip
}

//go:embed rbf_unreal.py
var rbfUnrealScript string

// RBFUnrealScript is the Unreal Editor Python script that makes a PoseAsset of each solver's poses clip and logs the Pose Driver settings that reproduce it.
func RBFUnrealScript(exp RBFExport) []byte {
	type solver struct {
		Name   string    `json:"name"`
		Poses  []string  `json:"poses"`
		Unreal RBFUnreal `json:"unreal"`
	}
	var list []solver
	for _, s := range exp.Solvers {
		v := solver{Name: s.Name, Unreal: s.Unreal}
		for _, p := range s.Poses {
			v.Poses = append(v.Poses, p.Name)
		}
		list = append(list, v)
	}
	raw, _ := json.MarshalIndent(list, "", "    ")
	return []byte(strings.Replace(rbfUnrealScript, "__SOLVERS__", string(raw), 1))
}
