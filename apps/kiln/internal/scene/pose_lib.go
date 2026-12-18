package scene

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// PoseAssetVersion is the schema version written to *.pose.yaml files.
const PoseAssetVersion = 1

// Rename preset names for RenameBones.
const (
	RenamePresetMixamoToVRM = "mixamo-to-vrm"
	RenamePresetVRMToUnity  = "vrm-to-unity"
)

// PoseAsset is a Blender-style pose library entry storing per-bone local transforms.
type PoseAsset struct {
	Version int                 `yaml:"version" json:"version"`
	Name    string              `yaml:"name,omitempty" json:"name,omitempty"`
	Source  string              `yaml:"source,omitempty" json:"source,omitempty"`
	Clip    string              `yaml:"clip,omitempty" json:"clip,omitempty"`
	Time    float64             `yaml:"time,omitempty" json:"time,omitempty"`
	Bones   map[string]BonePose `yaml:"bones" json:"bones"`
}

// BonePose stores one bone's local transform in a PoseAsset.
// Rotation holds human-readable Euler XYZ angles in degrees; Quaternion holds the
// exact unit quaternion [x, y, z, w]. When applying a pose, Quaternion is used when
// present for lossless round-tripping; omitting Quaternion derives it from Rotation.
type BonePose struct {
	Translation *[3]float64 `yaml:"translation,omitempty" json:"translation,omitempty"`
	Rotation    *[3]float64 `yaml:"rotation,omitempty" json:"rotation,omitempty"`
	Quaternion  *[4]float64 `yaml:"quaternion,omitempty" json:"quaternion,omitempty"`
	Scale       *[3]float64 `yaml:"scale,omitempty" json:"scale,omitempty"`
}

// PoseExtractOptions configures ExtractPose.
type PoseExtractOptions struct {
	Name   string
	Source string
	Clip   string
	Time   float64
	Frame  int
	FPS    int
}

// PoseApplyOptions configures ApplyPose.
type PoseApplyOptions struct {
	// Blend interpolates from rest pose (0) to target pose (1).
	Blend float64
	// Mask restricts the pose to named bones or presets (upper_body, lower_body,
	// arms, legs, head, spine, left, right, all). Empty applies all pose bones.
	Mask []string
	// MaskChildren expands explicit bone names in Mask to their hierarchy descendants.
	MaskChildren bool
	// Mirror flips the pose left-to-right across the YZ plane (X = 0).
	Mirror bool
	// AsClip writes the posed skeleton as a named hold glTF animation clip instead of
	// modifying node rest transforms. Mutually exclusive with BakeRest.
	AsClip string
	// BakeRest bakes the posed skeleton into the model's rest pose, deforming skinned
	// meshes and recomputing inverse bind matrices, and keeps every clip playing as before. Mutually exclusive with AsClip.
	BakeRest bool
}

// PoseApplyReport summarizes what ApplyPose wrote.
type PoseApplyReport struct {
	Mode          string   `json:"mode"`
	Blend         float64  `json:"blend"`
	Mirrored      bool     `json:"mirrored,omitempty"`
	MirroredPairs int      `json:"mirroredPairs,omitempty"`
	AppliedBones  []string `json:"appliedBones"`
	SkippedBones  []string `json:"skippedBones,omitempty"`
	Clip          string   `json:"clip,omitempty"`
	Replaced      []string `json:"replaced,omitempty"`
	// KeptClips are the clips -bake-rest carried over; HeldChannels are the keys it added so bones a clip left unkeyed still hold their old rest, and DroppedChannels target nodes the rebuilt file no longer names uniquely.
	KeptClips       []string `json:"keptClips,omitempty"`
	HeldChannels    int      `json:"heldChannels,omitempty"`
	DroppedChannels int      `json:"droppedChannels,omitempty"`
}

// BoneRenameOptions configures RenameBones.
type BoneRenameOptions struct {
	// Preset optionally selects a built-in rename table (mixamo-to-vrm or vrm-to-unity).
	Preset string
	// Map provides explicit old=new renames; when combined with Preset, Map overrides it.
	Map map[string]string
}

// BoneRenameEntry records one renamed node.
type BoneRenameEntry struct {
	Node int    `json:"node"`
	From string `json:"from"`
	To   string `json:"to"`
}

// BoneRenameReport summarizes RenameBones.
type BoneRenameReport struct {
	Preset           string            `json:"preset,omitempty"`
	Renamed          []BoneRenameEntry `json:"renamed"`
	Unchanged        int               `json:"unchanged"`
	TotalBones       int               `json:"totalBones"`
	AffectedSkins    int               `json:"affectedSkins"`
	AffectedChannels int               `json:"affectedChannels"`
}

// BoneInfo describes one bone in a skeleton hierarchy.
type BoneInfo struct {
	Index    int        `json:"index"`
	Name     string     `json:"name"`
	Parent   string     `json:"parent,omitempty"`
	Depth    int        `json:"depth"`
	Head     [3]float64 `json:"head"`
	Tail     [3]float64 `json:"tail"`
	Length   float64    `json:"length"`
	Mirror   string     `json:"mirror,omitempty"`
	Children []string   `json:"children,omitempty"`
}

// BoneMirrorPair records a matched L/R pair and its rest-pose X-mirror symmetry error.
type BoneMirrorPair struct {
	Left          string  `json:"left"`
	Right         string  `json:"right"`
	Symmetric     bool    `json:"symmetric"`
	PositionError float64 `json:"positionError"`
}

// BoneSymmetryReport summarizes left/right bone pairing and rest-pose X-symmetry.
type BoneSymmetryReport struct {
	Pairs     []BoneMirrorPair `json:"pairs,omitempty"`
	Center    []string         `json:"center,omitempty"`
	Unpaired  []string         `json:"unpaired,omitempty"`
	Symmetric bool             `json:"symmetric"`
}

// SkeletonReport summarizes a rig's bone hierarchy, lengths, world positions and L/R symmetry.
type SkeletonReport struct {
	Skins    int                `json:"skins"`
	Total    int                `json:"total"`
	Roots    []string           `json:"roots"`
	Bones    []BoneInfo         `json:"bones"`
	Symmetry BoneSymmetryReport `json:"symmetry"`
}

// MarshalPoseYAML encodes p as deterministic, human-readable YAML.
func MarshalPoseYAML(p *PoseAsset) ([]byte, error) {
	if p == nil {
		return nil, errors.New("pose: nil pose asset")
	}
	cp := *p
	if cp.Version == 0 {
		cp.Version = PoseAssetVersion
	}
	return yaml.Marshal(&cp)
}

// UnmarshalPoseYAML decodes a *.pose.yaml file strictly.
func UnmarshalPoseYAML(data []byte) (*PoseAsset, error) {
	var p PoseAsset
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("parse pose yaml: %w", err)
	}
	if p.Version != 0 && p.Version != PoseAssetVersion {
		return nil, fmt.Errorf("parse pose yaml: unsupported version %d (want %d)", p.Version, PoseAssetVersion)
	}
	if p.Version == 0 {
		p.Version = PoseAssetVersion
	}
	if len(p.Bones) == 0 {
		return nil, errors.New("parse pose yaml: pose has no bones")
	}
	for name, bp := range p.Bones {
		if err := validateBonePose(name, bp); err != nil {
			return nil, err
		}
	}
	return &p, nil
}

func validateBonePose(name string, bp BonePose) error {
	if bp.Translation != nil {
		for _, v := range bp.Translation {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("parse pose yaml: bone %q has non-finite translation", name)
			}
		}
	}
	if bp.Rotation != nil {
		for _, v := range bp.Rotation {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("parse pose yaml: bone %q has non-finite rotation", name)
			}
		}
	}
	if bp.Quaternion != nil {
		var n2 float64
		for _, v := range bp.Quaternion {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("parse pose yaml: bone %q has non-finite quaternion", name)
			}
			n2 += v * v
		}
		if n2 < 1e-12 {
			return fmt.Errorf("parse pose yaml: bone %q has zero-length quaternion", name)
		}
	}
	if bp.Scale != nil {
		for _, v := range bp.Scale {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("parse pose yaml: bone %q has non-finite scale", name)
			}
		}
	}
	return nil
}

// RotationBonePose returns a BonePose that sets only a bone's local rotation to q, as Euler XYZ degrees and the exact quaternion, rounded as ExtractPose rounds them; the bone keeps its translation and scale.
func RotationBonePose(q math3d.Quat) BonePose {
	c := canonicalQuat(q)
	e := quatToEulerXYZDeg(c)
	r3 := [3]float64{poseRound6(e[0]), poseRound6(e[1]), poseRound6(e[2])}
	q4 := [4]float64{poseRound6(float64(c.X)), poseRound6(float64(c.Y)), poseRound6(float64(c.Z)), poseRound6(float64(c.W))}
	return BonePose{Rotation: &r3, Quaternion: &q4}
}

// ExtractPose extracts every skeleton bone's local transform from glb at rest pose
// or at a sampled time/frame of opts.Clip.
func ExtractPose(glb []byte, opts PoseExtractOptions) (*PoseAsset, error) {
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("pose save: %w", err)
	}
	rig, skinJoints, _, err := loadRigJoints(doc)
	if err != nil {
		return nil, fmt.Errorf("pose save: %w", err)
	}

	n := rig.JointCount()
	locals := make([]math3d.Transform, n)
	var sampleTime float64
	if opts.Clip != "" {
		ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == opts.Clip })
		if ai < 0 {
			var have []string
			for _, a := range doc.Animations {
				if a.Name != "" && !slices.Contains(have, a.Name) {
					have = append(have, a.Name)
				}
			}
			return nil, fmt.Errorf("pose save: model has no clip %q (available: %v)", opts.Clip, have)
		}
		player, err := anim3d.NewPlayer(doc)
		if err == nil {
			err = player.Play(ai)
		}
		if err != nil {
			return nil, fmt.Errorf("pose save: %w", err)
		}
		player.SetLoop(false)
		dur := player.Duration().Seconds()
		t := opts.Time
		if opts.Frame > 0 {
			fps := opts.FPS
			if fps <= 0 {
				fps = 30
			}
			t = float64(opts.Frame-1) / float64(fps)
		}
		if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			return nil, fmt.Errorf("pose save: time must be >= 0, got %v", t)
		}
		seekT := min(dur, max(0, t))
		sampleTime = poseRound6(seekT)
		player.Seek(time.Duration(math.Round(seekT * float64(time.Second))))
		copy(locals, player.LocalTransforms())
	} else {
		for j := range n {
			locals[j] = rig.RestTransform(j)
		}
	}

	bones := make(map[string]BonePose, len(skinJoints))
	for _, j := range skinJoints {
		name := doc.Nodes[j].Name
		if name == "" {
			continue
		}
		tr := locals[j]
		q := canonicalQuat(tr.Rot)
		euler := quatToEulerXYZDeg(q)
		t3 := [3]float64{poseRound6(float64(tr.Pos.X)), poseRound6(float64(tr.Pos.Y)), poseRound6(float64(tr.Pos.Z))}
		r3 := [3]float64{poseRound6(euler[0]), poseRound6(euler[1]), poseRound6(euler[2])}
		q4 := [4]float64{poseRound6(float64(q.X)), poseRound6(float64(q.Y)), poseRound6(float64(q.Z)), poseRound6(float64(q.W))}
		s3 := [3]float64{poseRound6(float64(tr.Scale.X)), poseRound6(float64(tr.Scale.Y)), poseRound6(float64(tr.Scale.Z))}
		bones[name] = BonePose{
			Translation: &t3,
			Rotation:    &r3,
			Quaternion:  &q4,
			Scale:       &s3,
		}
	}
	if len(bones) == 0 {
		return nil, errors.New("pose save: skeleton has no named joints")
	}

	return &PoseAsset{
		Version: PoseAssetVersion,
		Name:    opts.Name,
		Source:  opts.Source,
		Clip:    opts.Clip,
		Time:    sampleTime,
		Bones:   bones,
	}, nil
}

// ApplyPose applies pose onto glb with optional blending, bone masking, L/R X-mirroring,
// clip export (-as-clip), or rest-pose baking (-bake-rest).
func ApplyPose(glb []byte, pose *PoseAsset, opts PoseApplyOptions) ([]byte, PoseApplyReport, error) {
	var rep PoseApplyReport
	if pose == nil || len(pose.Bones) == 0 {
		return nil, rep, errors.New("pose apply: pose has no bones")
	}
	if math.IsNaN(opts.Blend) || math.IsInf(opts.Blend, 0) || opts.Blend < 0 || opts.Blend > 1 {
		return nil, rep, fmt.Errorf("pose apply: blend must be in [0, 1], got %g", opts.Blend)
	}
	if opts.AsClip != "" && opts.BakeRest {
		return nil, rep, errors.New("pose apply: -as-clip and -bake-rest are mutually exclusive")
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose apply: %w", err)
	}
	rig, skinJoints, inSkin, err := loadRigJoints(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("pose apply: %w", err)
	}

	n := rig.JointCount()
	order := topoOrder(rig)
	restLocal := make([]math3d.Transform, n)
	for j := range n {
		restLocal[j] = rig.RestTransform(j)
	}

	// Map bone name -> joint index among skin joints.
	byName := make(map[string]int, len(skinJoints))
	for _, j := range skinJoints {
		name := doc.Nodes[j].Name
		if name != "" {
			if _, exists := byName[name]; !exists {
				byName[name] = j
			}
		}
	}

	// Build unmirrored target local transforms and record which bones exist in pose.
	targetLocal := slices.Clone(restLocal)
	hasPose := make([]bool, n)
	var skipped []string
	poseNames := make([]string, 0, len(pose.Bones))
	for name := range pose.Bones {
		poseNames = append(poseNames, name)
	}
	slices.Sort(poseNames)
	for _, name := range poseNames {
		bp := pose.Bones[name]
		j, ok := byName[name]
		if !ok {
			skipped = append(skipped, name)
			continue
		}
		targetLocal[j] = resolveBonePose(restLocal[j], bp)
		hasPose[j] = true
	}

	// Optional L/R mirroring across YZ plane (X = 0).
	if opts.Mirror {
		partner, pairs := buildRigMirrorPartners(doc, rig, skinJoints)
		rep.Mirrored = true
		rep.MirroredPairs = pairs
		restG := computeGlobals(rig, order, restLocal)
		posedG := computeGlobals(rig, order, targetLocal)
		mirrored := slices.Clone(restLocal)
		mirroredHas := make([]bool, n)
		og := make([]math3d.Transform, n)
		reflectQ := func(q math3d.Quat) math3d.Quat {
			return math3d.Quat{X: q.X, Y: -q.Y, Z: -q.Z, W: q.W}
		}
		for _, j := range order {
			k := partner[j]
			gp := parentGlobal(rig, og, j)
			if inSkin[j] && (hasPose[k] || hasPose[j]) {
				d := reflectQ(posedG[k].Rot.Mul(restG[k].Rot.Inverse()))
				mirrored[j].Rot = gp.Rot.Inverse().Mul(d.Mul(restG[j].Rot)).Norm()
				mirrored[j].Scale = targetLocal[k].Scale
				if !targetLocal[j].Pos.ApproxEqual(restLocal[j].Pos, 1e-6) || !targetLocal[k].Pos.ApproxEqual(restLocal[k].Pos, 1e-6) {
					mv := posedG[k].Pos.Sub(restG[k].Pos)
					mv.X = -mv.X
					mirrored[j].Pos = gp.Inverse().TransformPoint(restG[j].Pos.Add(mv))
				} else {
					mirrored[j].Pos = restLocal[j].Pos
				}
				mirroredHas[j] = hasPose[k]
			} else {
				mirrored[j] = restLocal[j]
			}
			og[j] = gp.Mul(mirrored[j])
		}
		targetLocal = mirrored
		hasPose = mirroredHas
	}

	// Resolve bone mask.
	masked, err := resolvePoseMask(doc, rig, skinJoints, inSkin, opts.Mask, opts.MaskChildren)
	if err != nil {
		return nil, rep, fmt.Errorf("pose apply: %w", err)
	}

	// Blend rest -> target on masked & posed bones.
	finalLocal := slices.Clone(restLocal)
	applied := make([]bool, n)
	var appliedNames []string
	for _, j := range skinJoints {
		if !hasPose[j] || (masked != nil && !masked[j]) {
			continue
		}
		finalLocal[j] = blendTransform(restLocal[j], targetLocal[j], opts.Blend)
		applied[j] = true
		if name := doc.Nodes[j].Name; name != "" {
			appliedNames = append(appliedNames, name)
		}
	}

	rep.Blend = opts.Blend
	rep.AppliedBones = appliedNames
	rep.SkippedBones = skipped

	switch {
	case opts.AsClip != "":
		rep.Mode = "clip"
		rep.Clip = opts.AsClip
		an := buildHoldClip(opts.AsClip, skinJoints, applied, restLocal, finalLocal)
		out, replaced, err := AppendGLBAnimations(glb, []GLBNodeAnimation{an})
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		rep.Replaced = replaced
		return out, rep, nil

	case opts.BakeRest:
		rep.Mode = "bake-rest"
		out, err := bakeRestPoseGLB(glb, doc, skinJoints, applied, finalLocal)
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		out, carry, err := carryBakeRestClips(out, doc, applied, restLocal, finalLocal)
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		rep.KeptClips, rep.HeldChannels, rep.DroppedChannels = carry.kept, carry.held, carry.dropped
		return out, rep, nil

	default:
		rep.Mode = "pose"
		out, err := patchGLBNodeTransforms(glb, skinJoints, applied, finalLocal)
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		return out, rep, nil
	}
}

// RenameBones renames skeleton nodes across a GLB using a preset and/or explicit old=new map.
// Skin joints and animation channels in glTF reference nodes by index, so renaming nodes
// updates skins and animation channels consistently while preserving all binary buffers.
func RenameBones(glb []byte, opts BoneRenameOptions) ([]byte, BoneRenameReport, error) {
	var rep BoneRenameReport
	rep.Preset = opts.Preset

	if opts.Preset == "" && len(opts.Map) == 0 {
		return nil, rep, errors.New("pose rename: specify -map or -preset")
	}
	if opts.Preset != "" && opts.Preset != RenamePresetMixamoToVRM && opts.Preset != RenamePresetVRMToUnity {
		return nil, rep, fmt.Errorf("pose rename: unknown preset %q (want %s or %s)", opts.Preset, RenamePresetMixamoToVRM, RenamePresetVRMToUnity)
	}
	for from, to := range opts.Map {
		if strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" {
			return nil, rep, fmt.Errorf("pose rename: invalid rename %q=%q (names must be non-empty)", from, to)
		}
	}

	rawDoc, bin, err := unpackGLB(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose rename: %w", err)
	}

	var nodes []map[string]json.RawMessage
	if raw, ok := rawDoc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, rep, fmt.Errorf("pose rename: nodes: %w", err)
		}
	}
	if len(nodes) == 0 {
		return nil, rep, errors.New("pose rename: model has no nodes")
	}

	var skins []struct {
		Joints []int `json:"joints"`
	}
	if raw, ok := rawDoc["skins"]; ok {
		if err := json.Unmarshal(raw, &skins); err != nil {
			return nil, rep, fmt.Errorf("pose rename: skins: %w", err)
		}
	}
	inSkin := make([]bool, len(nodes))
	for _, sk := range skins {
		for _, j := range sk.Joints {
			if j >= 0 && j < len(nodes) {
				inSkin[j] = true
			}
		}
	}

	// Compute all target names simultaneously so swaps (A=B, B=A) work cleanly.
	origNames := make([]string, len(nodes))
	newNames := make([]string, len(nodes))
	renamedSet := make([]bool, len(nodes))
	for i, n := range nodes {
		var name string
		if raw, ok := n["name"]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		origNames[i] = name
		target := name
		if opts.Preset != "" && name != "" {
			if mapped, ok := presetBoneName(opts.Preset, name); ok {
				target = mapped
			}
		}
		if explicit, ok := opts.Map[name]; ok {
			target = explicit
		}
		newNames[i] = target
		if target != name {
			renamedSet[i] = true
		}
	}

	// Check for duplicate names among skin joints after rename.
	seenSkin := make(map[string]int, len(nodes))
	for i, name := range newNames {
		if !inSkin[i] || name == "" {
			continue
		}
		if prev, dup := seenSkin[name]; dup {
			return nil, rep, fmt.Errorf("pose rename: duplicate bone name %q on nodes %d (%q) and %d (%q)", name, prev, origNames[prev], i, origNames[i])
		}
		seenSkin[name] = i
	}

	// Apply renames to node JSON objects.
	for i := range nodes {
		if inSkin[i] {
			rep.TotalBones++
		}
		if renamedSet[i] {
			b, err := json.Marshal(newNames[i])
			if err != nil {
				return nil, rep, err
			}
			nodes[i]["name"] = b
			rep.Renamed = append(rep.Renamed, BoneRenameEntry{
				Node: i,
				From: origNames[i],
				To:   newNames[i],
			})
		} else if inSkin[i] {
			rep.Unchanged++
		}
	}
	if rep.TotalBones == 0 {
		rep.TotalBones = len(nodes)
		rep.Unchanged = len(nodes) - len(rep.Renamed)
	}

	// Count affected skins and animation channels referencing renamed nodes.
	for _, sk := range skins {
		hit := false
		for _, j := range sk.Joints {
			if j >= 0 && j < len(renamedSet) && renamedSet[j] {
				hit = true
				break
			}
		}
		if hit {
			rep.AffectedSkins++
		}
	}
	var anims []struct {
		Channels []struct {
			Target struct {
				Node *int `json:"node"`
			} `json:"target"`
		} `json:"channels"`
	}
	if raw, ok := rawDoc["animations"]; ok {
		if err := json.Unmarshal(raw, &anims); err == nil {
			for _, a := range anims {
				for _, ch := range a.Channels {
					if ch.Target.Node != nil {
						ni := *ch.Target.Node
						if ni >= 0 && ni < len(renamedSet) && renamedSet[ni] {
							rep.AffectedChannels++
						}
					}
				}
			}
		}
	}

	nodesRaw, err := json.Marshal(nodes)
	if err != nil {
		return nil, rep, err
	}
	rawDoc["nodes"] = nodesRaw
	jb, err := json.Marshal(rawDoc)
	if err != nil {
		return nil, rep, err
	}
	return packGLB(jb, bin), rep, nil
}

// InspectBones inspects a rig GLB's skeleton hierarchy, bone lengths, world head/tail
// positions and L/R symmetry pairing.
func InspectBones(glb []byte) (*SkeletonReport, error) {
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("pose bones: %w", err)
	}
	rig, skinJoints, inSkin, err := loadRigJoints(doc)
	if err != nil {
		return nil, fmt.Errorf("pose bones: %w", err)
	}

	n := rig.JointCount()
	order := topoOrder(rig)
	restLocal := make([]math3d.Transform, n)
	for j := range n {
		restLocal[j] = rig.RestTransform(j)
	}
	restG := computeGlobals(rig, order, restLocal)

	// Collect skin-only children for each joint.
	skinChildren := make([][]int, n)
	skinParent := make([]int, n)
	for j := range n {
		skinParent[j] = -1
	}
	for _, j := range skinJoints {
		p := rig.Parent(j)
		for p >= 0 && !inSkin[p] {
			p = rig.Parent(p)
		}
		skinParent[j] = p
		if p >= 0 {
			skinChildren[p] = append(skinChildren[p], j)
		}
	}

	// Build mirror lookup among skin joints.
	partner, _ := buildRigMirrorPartners(doc, rig, skinJoints)

	// Walk skin hierarchy depth-first from skin roots.
	var roots []int
	for _, j := range skinJoints {
		if skinParent[j] < 0 {
			roots = append(roots, j)
		}
	}

	rep := &SkeletonReport{
		Skins: len(doc.Skins),
		Total: len(skinJoints),
	}
	for _, r := range roots {
		rep.Roots = append(rep.Roots, doc.Nodes[r].Name)
	}

	infoByJoint := make(map[int]BoneInfo, len(skinJoints))
	var visit func(j, depth int)
	visit = func(j, depth int) {
		head := restG[j].Pos
		var tail math3d.Vec3
		kids := skinChildren[j]
		switch len(kids) {
		case 0:
			// Leaf bone: extend 0.05 m along parent->head direction (or +Y for root leaf).
			dir := math3d.Vec3{Y: 1}
			if p := skinParent[j]; p >= 0 {
				d := head.Sub(restG[p].Pos)
				if d.Len() > 1e-6 {
					dir = d.Norm()
				}
			}
			tail = head.Add(dir.Scale(0.05))
		case 1:
			tail = restG[kids[0]].Pos
		default:
			var sum math3d.Vec3
			for _, c := range kids {
				sum = sum.Add(restG[c].Pos)
			}
			tail = sum.Scale(1.0 / float32(len(kids)))
		}

		length := float64(tail.Sub(head).Len())
		parentName := ""
		if p := skinParent[j]; p >= 0 {
			parentName = doc.Nodes[p].Name
		}
		mirrorName := ""
		if partner[j] != j {
			mirrorName = doc.Nodes[partner[j]].Name
		}
		var childNames []string
		for _, c := range kids {
			childNames = append(childNames, doc.Nodes[c].Name)
		}
		bi := BoneInfo{
			Index:    j,
			Name:     doc.Nodes[j].Name,
			Parent:   parentName,
			Depth:    depth,
			Head:     [3]float64{poseRound6(float64(head.X)), poseRound6(float64(head.Y)), poseRound6(float64(head.Z))},
			Tail:     [3]float64{poseRound6(float64(tail.X)), poseRound6(float64(tail.Y)), poseRound6(float64(tail.Z))},
			Length:   poseRound6(length),
			Mirror:   mirrorName,
			Children: childNames,
		}
		rep.Bones = append(rep.Bones, bi)
		infoByJoint[j] = bi
		for _, c := range kids {
			visit(c, depth+1)
		}
	}
	for _, r := range roots {
		visit(r, 0)
	}

	// Symmetry pairing report.
	const symTol = 1e-3
	visitedPair := make(map[int]bool, len(skinJoints))
	allSym := true
	for _, j := range skinJoints {
		name := doc.Nodes[j].Name
		if name == "" {
			continue
		}
		if partner[j] != j {
			k := partner[j]
			if visitedPair[j] || visitedPair[k] {
				continue
			}
			visitedPair[j] = true
			visitedPair[k] = true
			lIdx, rIdx := j, k
			if isRightSideName(name) && !isRightSideName(doc.Nodes[k].Name) {
				lIdx, rIdx = k, j
			}
			lh := infoByJoint[lIdx].Head
			rh := infoByJoint[rIdx].Head
			// Mirror left head across X=0 and compare to right head.
			dx := (-lh[0]) - rh[0]
			dy := lh[1] - rh[1]
			dz := lh[2] - rh[2]
			errDist := math.Sqrt(dx*dx + dy*dy + dz*dz)
			sym := errDist <= symTol
			if !sym {
				allSym = false
			}
			rep.Symmetry.Pairs = append(rep.Symmetry.Pairs, BoneMirrorPair{
				Left:          doc.Nodes[lIdx].Name,
				Right:         doc.Nodes[rIdx].Name,
				Symmetric:     sym,
				PositionError: poseRound6(errDist),
			})
		} else if _, hasSide := MirrorBoneName(name); hasSide {
			rep.Symmetry.Unpaired = append(rep.Symmetry.Unpaired, name)
			allSym = false
		} else {
			rep.Symmetry.Center = append(rep.Symmetry.Center, name)
		}
	}
	rep.Symmetry.Symmetric = allSym

	return rep, nil
}

// FormatSkeletonTree formats a SkeletonReport as a human-readable ASCII tree with
// bone lengths, world head/tail positions, and L/R symmetry summary.
func FormatSkeletonTree(rep *SkeletonReport) string {
	if rep == nil {
		return ""
	}
	byName := make(map[string]BoneInfo, len(rep.Bones))
	for _, b := range rep.Bones {
		byName[b.Name] = b
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Skeleton (%d bones, %d skins)\n", rep.Total, rep.Skins)
	var printNode func(name, prefix string, isLast, isRoot bool)
	printNode = func(name, prefix string, isLast, isRoot bool) {
		b, ok := byName[name]
		if !ok {
			return
		}
		branch := ""
		childPrefix := prefix
		if !isRoot {
			if isLast {
				branch = "└── "
				childPrefix += "    "
			} else {
				branch = "├── "
				childPrefix += "│   "
			}
		}
		mirrorTag := ""
		if b.Mirror != "" {
			mirrorTag = fmt.Sprintf("  <-> %s", b.Mirror)
		}
		fmt.Fprintf(&sb, "%s%s%s  len=%.4fm  head=(%.3f,%.3f,%.3f)  tail=(%.3f,%.3f,%.3f)%s\n",
			prefix, branch, b.Name, b.Length,
			b.Head[0], b.Head[1], b.Head[2],
			b.Tail[0], b.Tail[1], b.Tail[2],
			mirrorTag)
		for i, c := range b.Children {
			printNode(c, childPrefix, i == len(b.Children)-1, false)
		}
	}
	for i, r := range rep.Roots {
		printNode(r, "", i == len(rep.Roots)-1, true)
	}
	fmt.Fprintf(&sb, "\nSymmetry: %d L/R pairs, %d center, %d unpaired (symmetric=%v)\n",
		len(rep.Symmetry.Pairs), len(rep.Symmetry.Center), len(rep.Symmetry.Unpaired), rep.Symmetry.Symmetric)
	for _, p := range rep.Symmetry.Pairs {
		status := "ok"
		if !p.Symmetric {
			status = fmt.Sprintf("off %.4fm", p.PositionError)
		}
		fmt.Fprintf(&sb, "  %s <-> %s (%s)\n", p.Left, p.Right, status)
	}
	if len(rep.Symmetry.Unpaired) > 0 {
		fmt.Fprintf(&sb, "  unpaired: %s\n", strings.Join(rep.Symmetry.Unpaired, ", "))
	}
	return sb.String()
}

// --- Internal helpers ---

func loadRigJoints(doc *gltf.Document) (*anim3d.Rig, []int, []bool, error) {
	if len(doc.Skins) == 0 {
		return nil, nil, nil, errors.New("model has no skeleton skins")
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, nil, nil, err
	}
	inSkin := make([]bool, len(doc.Nodes))
	var skinJoints []int
	for _, sk := range doc.Skins {
		for _, ni := range sk.Joints {
			if ni >= 0 && ni < len(doc.Nodes) && !inSkin[ni] {
				inSkin[ni] = true
				skinJoints = append(skinJoints, ni)
			}
		}
	}
	if len(skinJoints) == 0 {
		return nil, nil, nil, errors.New("skeleton has no joints")
	}
	return rig, skinJoints, inSkin, nil
}

func topoOrder(rig *anim3d.Rig) []int {
	n := rig.JointCount()
	children := make([][]int, n)
	for j := range n {
		if p := rig.Parent(j); p >= 0 {
			children[p] = append(children[p], j)
		}
	}
	order := make([]int, 0, n)
	var visit func(int)
	visit = func(j int) {
		order = append(order, j)
		for _, c := range children[j] {
			visit(c)
		}
	}
	for j := range n {
		if rig.Parent(j) < 0 {
			visit(j)
		}
	}
	return order
}

func computeGlobals(rig *anim3d.Rig, order []int, local []math3d.Transform) []math3d.Transform {
	g := make([]math3d.Transform, len(local))
	for _, j := range order {
		if p := rig.Parent(j); p >= 0 {
			g[j] = g[p].Mul(local[j])
		} else {
			g[j] = local[j]
		}
	}
	return g
}

func parentGlobal(rig *anim3d.Rig, g []math3d.Transform, j int) math3d.Transform {
	if p := rig.Parent(j); p >= 0 {
		return g[p]
	}
	return math3d.TransformIdentity()
}

func buildRigMirrorPartners(doc *gltf.Document, rig *anim3d.Rig, skinJoints []int) ([]int, int) {
	n := rig.JointCount()
	partner := make([]int, n)
	for j := range n {
		partner[j] = j
	}
	byName := make(map[string]int, len(skinJoints))
	for _, j := range skinJoints {
		name := doc.Nodes[j].Name
		if name != "" {
			if _, exists := byName[name]; !exists {
				byName[name] = j
			}
		}
	}
	pairs := 0
	for _, j := range skinJoints {
		name := doc.Nodes[j].Name
		if name == "" {
			continue
		}
		swapped, ok := MirrorBoneName(name)
		if !ok {
			continue
		}
		if other, found := byName[swapped]; found && other != j {
			partner[j] = other
			if j < other {
				pairs++
			}
		}
	}
	return partner, pairs
}

func isRightSideName(name string) bool {
	for _, suf := range []string{".R", ".r", "_R", "_r", "-R", "-r"} {
		if strings.HasSuffix(name, suf) {
			return true
		}
	}
	for _, pre := range []string{"R_", "r_", "R.", "r.", "R-", "r-"} {
		if strings.HasPrefix(name, pre) {
			return true
		}
	}
	for _, tok := range []string{"Right", "RIGHT", "right"} {
		if _, ok := replaceSideWord(name, tok, "Left"); ok {
			return true
		}
	}
	return false
}

func resolveBonePose(rest math3d.Transform, bp BonePose) math3d.Transform {
	out := rest
	if bp.Translation != nil {
		out.Pos = math3d.Vec3{X: float32(bp.Translation[0]), Y: float32(bp.Translation[1]), Z: float32(bp.Translation[2])}
	}
	if bp.Quaternion != nil {
		q := math3d.Quat{
			X: float32(bp.Quaternion[0]),
			Y: float32(bp.Quaternion[1]),
			Z: float32(bp.Quaternion[2]),
			W: float32(bp.Quaternion[3]),
		}
		out.Rot = q.Norm()
	} else if bp.Rotation != nil {
		out.Rot = eulerXYZDegToQuat(*bp.Rotation)
	}
	if bp.Scale != nil {
		out.Scale = math3d.Vec3{X: float32(bp.Scale[0]), Y: float32(bp.Scale[1]), Z: float32(bp.Scale[2])}
	}
	return out
}

func blendTransform(a, b math3d.Transform, w float64) math3d.Transform {
	if w <= 0 {
		return a
	}
	if w >= 1 {
		return b
	}
	wf := float32(w)
	return math3d.Transform{
		Pos:   a.Pos.Add(b.Pos.Sub(a.Pos).Scale(wf)),
		Rot:   slerpShortest(a.Rot, b.Rot, wf),
		Scale: a.Scale.Add(b.Scale.Sub(a.Scale).Scale(wf)),
	}
}

func slerpShortest(a, b math3d.Quat, t float32) math3d.Quat {
	a, b = a.Norm(), b.Norm()
	if a.Dot(b) < 0 {
		b = math3d.Quat{X: -b.X, Y: -b.Y, Z: -b.Z, W: -b.W}
	}
	return a.Slerp(b, t).Norm()
}

func canonicalQuat(q math3d.Quat) math3d.Quat {
	q = q.Norm()
	if q.W < 0 || (q.W == 0 && (q.X < 0 || (q.X == 0 && (q.Y < 0 || (q.Y == 0 && q.Z < 0))))) {
		q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
	}
	return q
}

// quatToEulerXYZDeg converts a unit quaternion to intrinsic XYZ Euler angles in degrees
// matching R = Rz(z) * Ry(y) * Rx(x).
func quatToEulerXYZDeg(q math3d.Quat) [3]float64 {
	q = q.Norm()
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	sinrCosp := 2 * (w*x + y*z)
	cosrCosp := 1 - 2*(x*x+y*y)
	rx := math.Atan2(sinrCosp, cosrCosp)

	sinp := 2 * (w*y - z*x)
	var ry float64
	if math.Abs(sinp) >= 1 {
		ry = math.Copysign(math.Pi/2, sinp)
	} else {
		ry = math.Asin(sinp)
	}

	sinyCosp := 2 * (w*z + x*y)
	cosyCosp := 1 - 2*(y*y+z*z)
	rz := math.Atan2(sinyCosp, cosyCosp)

	const rad2deg = 180.0 / math.Pi
	return [3]float64{rx * rad2deg, ry * rad2deg, rz * rad2deg}
}

// eulerXYZDegToQuat converts Euler XYZ angles in degrees to a unit quaternion
// matching R = Rz(z) * Ry(y) * Rx(x).
func eulerXYZDegToQuat(deg [3]float64) math3d.Quat {
	const deg2rad = math.Pi / 180.0
	hx := deg[0] * deg2rad * 0.5
	hy := deg[1] * deg2rad * 0.5
	hz := deg[2] * deg2rad * 0.5
	cx, sx := math.Cos(hx), math.Sin(hx)
	cy, sy := math.Cos(hy), math.Sin(hy)
	cz, sz := math.Cos(hz), math.Sin(hz)
	q := math3d.Quat{
		X: float32(sx*cy*cz - cx*sy*sz),
		Y: float32(cx*sy*cz + sx*cy*sz),
		Z: float32(cx*cy*sz - sx*sy*cz),
		W: float32(cx*cy*cz + sx*sy*sz),
	}
	return canonicalQuat(q)
}

func poseRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func resolvePoseMask(doc *gltf.Document, rig *anim3d.Rig, skinJoints []int, inSkin []bool, mask []string, includeChildren bool) ([]bool, error) {
	if len(mask) == 0 {
		return nil, nil
	}
	n := rig.JointCount()
	sel := make([]bool, n)

	// Build children list for descendant expansion.
	children := make([][]int, n)
	for _, j := range skinJoints {
		if p := rig.Parent(j); p >= 0 {
			children[p] = append(children[p], j)
		}
	}
	var markSubtree func(int)
	markSubtree = func(j int) {
		sel[j] = true
		for _, c := range children[j] {
			markSubtree(c)
		}
	}

	byExact := make(map[string]int, len(skinJoints))
	byLower := make(map[string]int, len(skinJoints))
	for _, j := range skinJoints {
		name := doc.Nodes[j].Name
		if name != "" {
			if _, ok := byExact[name]; !ok {
				byExact[name] = j
			}
			low := strings.ToLower(name)
			if _, ok := byLower[low]; !ok {
				byLower[low] = j
			}
		}
	}

	markByTokens := func(tokens []string, expand bool) {
		for _, j := range skinJoints {
			low := strings.ToLower(doc.Nodes[j].Name)
			for _, tok := range tokens {
				if low == tok || strings.Contains(low, tok) {
					if expand {
						markSubtree(j)
					} else {
						sel[j] = true
					}
					break
				}
			}
		}
	}

	for _, raw := range mask {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		switch strings.ToLower(item) {
		case "all":
			for _, j := range skinJoints {
				sel[j] = true
			}
		case "upper_body":
			markByTokens([]string{"spine", "chest", "upperchest", "neck", "head", "shoulder", "clavicle", "upperarm", "arm", "forearm", "lowerarm", "hand"}, true)
		case "lower_body":
			markByTokens([]string{"hips", "pelvis"}, false)
			markByTokens([]string{"upperleg", "upleg", "thigh", "lowerleg", "shin", "calf", "foot", "toe"}, true)
		case "arms":
			markByTokens([]string{"shoulder", "clavicle", "upperarm", "lowerarm", "forearm", "hand"}, true)
		case "legs":
			markByTokens([]string{"upperleg", "upleg", "thigh", "lowerleg", "shin", "calf", "foot", "toe"}, true)
		case "head":
			markByTokens([]string{"neck", "head"}, true)
		case "spine":
			markByTokens([]string{"spine", "chest", "upperchest"}, false)
		case "left":
			for _, j := range skinJoints {
				name := doc.Nodes[j].Name
				if _, ok := MirrorBoneName(name); ok && !isRightSideName(name) {
					sel[j] = true
				}
			}
		case "right":
			for _, j := range skinJoints {
				name := doc.Nodes[j].Name
				if _, ok := MirrorBoneName(name); ok && isRightSideName(name) {
					sel[j] = true
				}
			}
		default:
			j, ok := byExact[item]
			if !ok {
				j, ok = byLower[strings.ToLower(item)]
			}
			if !ok || !inSkin[j] {
				return nil, fmt.Errorf("mask bone %q not found in skeleton", item)
			}
			if includeChildren {
				markSubtree(j)
			} else {
				sel[j] = true
			}
		}
	}
	return sel, nil
}

func buildHoldClip(name string, skinJoints []int, applied []bool, restLocal, finalLocal []math3d.Transform) GLBNodeAnimation {
	an := GLBNodeAnimation{
		Name:  name,
		Times: []float32{0, 1},
	}
	const eps = 1e-6
	for _, j := range skinJoints {
		if !applied[j] {
			continue
		}
		rest, cur := restLocal[j], finalLocal[j]
		q := canonicalQuat(cur.Rot)
		rotChanged := !cur.Rot.ApproxEqual(rest.Rot, eps)
		posChanged := !cur.Pos.ApproxEqual(rest.Pos, eps)
		sclChanged := !cur.Scale.ApproxEqual(rest.Scale, eps)
		// Always emit rotation if nothing changed on an explicitly applied bone so the clip is never empty.
		if rotChanged || (!posChanged && !sclChanged) {
			an.Channels = append(an.Channels, GLBNodeChannel{
				Node:          j,
				Path:          "rotation",
				Interpolation: "LINEAR",
				Values:        []float32{q.X, q.Y, q.Z, q.W, q.X, q.Y, q.Z, q.W},
			})
		}
		if posChanged {
			an.Channels = append(an.Channels, GLBNodeChannel{
				Node:          j,
				Path:          "translation",
				Interpolation: "LINEAR",
				Values:        []float32{cur.Pos.X, cur.Pos.Y, cur.Pos.Z, cur.Pos.X, cur.Pos.Y, cur.Pos.Z},
			})
		}
		if sclChanged {
			an.Channels = append(an.Channels, GLBNodeChannel{
				Node:          j,
				Path:          "scale",
				Interpolation: "LINEAR",
				Values:        []float32{cur.Scale.X, cur.Scale.Y, cur.Scale.Z, cur.Scale.X, cur.Scale.Y, cur.Scale.Z},
			})
		}
	}
	return an
}

func patchGLBNodeTransforms(glb []byte, skinJoints []int, applied []bool, finalLocal []math3d.Transform) ([]byte, error) {
	rawDoc, bin, err := unpackGLB(glb)
	if err != nil {
		return nil, err
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := rawDoc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, fmt.Errorf("nodes: %w", err)
		}
	}
	for _, j := range skinJoints {
		if !applied[j] || j < 0 || j >= len(nodes) {
			continue
		}
		tr := finalLocal[j]
		q := canonicalQuat(tr.Rot)
		delete(nodes[j], "matrix")
		tb, _ := json.Marshal([3]float32{tr.Pos.X, tr.Pos.Y, tr.Pos.Z})
		rb, _ := json.Marshal([4]float32{q.X, q.Y, q.Z, q.W})
		sb, _ := json.Marshal([3]float32{tr.Scale.X, tr.Scale.Y, tr.Scale.Z})
		nodes[j]["translation"] = tb
		nodes[j]["rotation"] = rb
		nodes[j]["scale"] = sb
	}
	nodesRaw, err := json.Marshal(nodes)
	if err != nil {
		return nil, err
	}
	rawDoc["nodes"] = nodesRaw
	jb, err := json.Marshal(rawDoc)
	if err != nil {
		return nil, err
	}
	return packGLB(jb, bin), nil
}

// singleFileFS is a minimal read-only fs.FS holding one in-memory file, used to load
// a GLB through LoadBytes for rest-pose baking without touching the filesystem.
type singleFileFS struct {
	name string
	data []byte
}

func (f singleFileFS) Open(name string) (fs.File, error) {
	if name != f.name {
		return nil, fs.ErrNotExist
	}
	return &singleFileHandle{name: f.name, data: f.data}, nil
}

type singleFileHandle struct {
	name string
	data []byte
	off  int
}

func (h *singleFileHandle) Stat() (fs.FileInfo, error) { return h, nil }
func (h *singleFileHandle) Read(p []byte) (int, error) {
	if h.off >= len(h.data) {
		return 0, io.EOF
	}
	n := copy(p, h.data[h.off:])
	h.off += n
	return n, nil
}
func (h *singleFileHandle) Close() error       { return nil }
func (h *singleFileHandle) Name() string       { return h.name }
func (h *singleFileHandle) Size() int64        { return int64(len(h.data)) }
func (h *singleFileHandle) Mode() fs.FileMode  { return 0o444 }
func (h *singleFileHandle) ModTime() time.Time { return time.Time{} }
func (h *singleFileHandle) IsDir() bool        { return false }
func (h *singleFileHandle) Sys() any           { return nil }

func bakeRestPoseGLB(glb []byte, doc *gltf.Document, skinJoints []int, applied []bool, finalLocal []math3d.Transform) ([]byte, error) {
	const modelName = "model.glb"
	sc, _, err := LoadBytes("wrapper.scene.yaml", WrapModelYAML("rig", "rig", modelName), LoadOptions{
		FS: singleFileFS{name: modelName, data: glb},
	})
	if err != nil || sc == nil || sc.Built == nil {
		if err == nil {
			err = errors.New("failed to load model for rest-pose bake")
		}
		return nil, err
	}

	// Build name -> target transform map for applied bones.
	posedByName := make(map[string]math3d.Transform, len(skinJoints))
	for _, j := range skinJoints {
		if applied[j] && doc.Nodes[j].Name != "" {
			posedByName[doc.Nodes[j].Name] = finalLocal[j]
		}
	}

	type capture struct {
		d *scenemodel.Drawable
		c *morphCapture
	}
	var caps []capture
	for _, d := range sc.Built.Drawables {
		if d != nil && d.Skin != nil && len(d.MorphTargetNames()) > 0 {
			if c := captureMorphs(d); c != nil {
				caps = append(caps, capture{d, c})
			}
		}
	}

	// Collect all unique skins from drawables and Built.Skins (glTF loaders populate d.Skin).
	var skins []*scenemodel.Skin
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range sc.Built.Drawables {
		if d != nil && d.Skin != nil && !seenSkin[d.Skin] {
			seenSkin[d.Skin] = true
			skins = append(skins, d.Skin)
		}
	}
	for _, sk := range sc.Built.Skins {
		if sk != nil && !seenSkin[sk] {
			seenSkin[sk] = true
			skins = append(skins, sk)
		}
	}

	// Apply local transforms to every skin's matching joint nodes.
	for _, sk := range skins {
		for _, jn := range sk.Joints {
			if jn == nil {
				continue
			}
			if tr, ok := posedByName[jn.Name]; ok {
				jn.SetPosition(tr.Pos)
				jn.SetRotation(canonicalQuat(tr.Rot))
				jn.SetScale(tr.Scale)
			}
		}
	}

	// Deform skinned meshes and morph targets, then recompute inverse bind matrices.
	for _, sk := range skins {
		if sk.WorldSpace {
			continue
		}
		jm := skinRestJointMatrices(sk)
		for _, d := range sc.Built.Drawables {
			if d == nil || d.Skin != sk {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) {
					continue
				}
				m := cloneMesh(p.Mesh)
				for v := range m.Positions {
					mv := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
					m.Positions[v] = mv.TransformPoint(m.Positions[v])
					if v < len(m.Normals) {
						if n, ok := normalToWorld(mv, m.Normals[v]); ok {
							m.Normals[v] = n
						}
					}
					if v < len(m.Tangents) {
						t := m.Tangents[v]
						xyz := mv.Mat3().MulVec3(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
						if xyz.Len() > 0 {
							xyz = xyz.Norm()
						}
						m.Tangents[v] = math3d.Vec4{X: xyz.X, Y: xyz.Y, Z: xyz.Z, W: t.W}
					}
				}
				for _, c := range caps {
					if c.d != d {
						continue
					}
					for ti := range c.c.parts[pi].targets {
						t := &c.c.parts[pi].targets[ti]
						for v := range t.Positions {
							m3 := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).Mat3()
							t.Positions[v] = m3.MulVec3(t.Positions[v])
							if v < len(t.Normals) {
								t.Normals[v] = m3.MulVec3(t.Normals[v])
							}
						}
					}
				}
				p.Mesh = m
			}
		}
		for i, jn := range sk.Joints {
			if jn == nil || i >= len(sk.InverseBind) {
				continue
			}
			inv, ok := jn.WorldMatrix().Inverse()
			if !ok {
				return nil, fmt.Errorf("bake rest: joint %q matrix is not invertible", jn.Name)
			}
			sk.InverseBind[i] = inv
		}
	}
	for _, c := range caps {
		for pi := range c.d.Parts {
			if err := c.d.SetMorphTargets(pi, c.c.parts[pi].targets); err != nil {
				return nil, err
			}
		}
		if err := c.d.SetMorphWeights(c.c.weights); err != nil {
			return nil, err
		}
	}

	return EncodeGLBFull(sc.Built, nil)
}

type bakeRestCarry struct {
	kept          []string
	held, dropped int
}

// carryBakeRestClips copies src's clips into the rebuilt file out by node name, since glTF keys are absolute local transforms and so play the same joint matrices over the new rest. A bone the pose moved that a clip leaves unkeyed on some path gets one key holding its old rest value, so the clip does not start showing the new rest there.
func carryBakeRestClips(out []byte, src *gltf.Document, applied []bool, restLocal, finalLocal []math3d.Transform) ([]byte, bakeRestCarry, error) {
	var c bakeRestCarry
	if len(src.Animations) == 0 {
		return out, c, nil
	}
	dst, err := gltf.Load(out, nil)
	if err != nil {
		return nil, c, fmt.Errorf("bake rest: reload: %w", err)
	}
	byName := map[string]int{}
	for i, n := range dst.Nodes {
		if n.Name == "" {
			continue
		}
		if _, dup := byName[n.Name]; dup {
			byName[n.Name] = -1
			continue
		}
		byName[n.Name] = i
	}
	dstNode := func(srcNode int) int {
		if srcNode < 0 || srcNode >= len(src.Nodes) {
			return -1
		}
		if j, ok := byName[src.Nodes[srcNode].Name]; ok {
			return j
		}
		return -1
	}
	var anims []GLBNodeAnimation
	for _, a := range src.Animations {
		an := GLBNodeAnimation{Name: a.Name}
		if len(a.Extras) > 0 {
			var ex struct {
				Events []GLBClipEvent `json:"events"`
			}
			if json.Unmarshal(a.Extras, &ex) == nil {
				an.Events = ex.Events
			}
		}
		keyed := map[[2]any]bool{}
		for _, ch := range a.Channels {
			j := dstNode(ch.TargetNode)
			if j < 0 || len(ch.Times) == 0 || ch.Path == gltf.PathWeights && dst.Nodes[j].Mesh < 0 {
				c.dropped++
				continue
			}
			keyed[[2]any{ch.TargetNode, ch.Path}] = true
			an.Channels = append(an.Channels, GLBNodeChannel{Node: j, Path: string(ch.Path), Values: slices.Clone(ch.Values), Times: slices.Clone(ch.Times), Interpolation: string(ch.Interpolation)})
		}
		if len(an.Channels) == 0 {
			continue
		}
		an.Times = an.Channels[0].Times
		for i := range src.Nodes {
			if i >= len(applied) || !applied[i] {
				continue
			}
			j := dstNode(i)
			if j < 0 {
				continue
			}
			old, now := restLocal[i], finalLocal[i]
			hold := func(path gltf.TargetPath, changed bool, vals ...float32) {
				if changed && !keyed[[2]any{i, path}] {
					an.Channels = append(an.Channels, GLBNodeChannel{Node: j, Path: string(path), Values: vals, Times: []float32{0}, Interpolation: "STEP"})
					c.held++
				}
			}
			hold(gltf.PathTranslation, !old.Pos.ApproxEqual(now.Pos, 1e-7), old.Pos.X, old.Pos.Y, old.Pos.Z)
			q := canonicalQuat(old.Rot)
			hold(gltf.PathRotation, math.Abs(float64(old.Rot.Dot(now.Rot))) < 1-1e-7, q.X, q.Y, q.Z, q.W)
			hold(gltf.PathScale, !old.Scale.ApproxEqual(now.Scale, 1e-7), old.Scale.X, old.Scale.Y, old.Scale.Z)
		}
		anims = append(anims, an)
		c.kept = append(c.kept, a.Name)
	}
	if len(anims) == 0 {
		return out, c, nil
	}
	out, _, err = AppendGLBAnimations(out, anims)
	if err != nil {
		return nil, c, fmt.Errorf("bake rest: %w", err)
	}
	return out, c, nil
}

func unpackGLB(glb []byte) (map[string]json.RawMessage, []byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, errors.New("truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, nil, errors.New("malformed BIN chunk")
		}
		bin = append([]byte(nil), rest[8:8+bLen]...)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, nil, err
	}
	return doc, bin, nil
}

// mixamoToVRMTable maps stripped Mixamo bone names to VRM 1.0 / Kiln UpperCamelCase humanoid bone names.
var mixamoToVRMTable = map[string]string{
	"Hips":             "Hips",
	"Spine":            "Spine",
	"Spine1":           "Chest",
	"Spine2":           "UpperChest",
	"Neck":             "Neck",
	"Head":             "Head",
	"LeftShoulder":     "LeftShoulder",
	"LeftArm":          "LeftUpperArm",
	"LeftForeArm":      "LeftLowerArm",
	"LeftHand":         "LeftHand",
	"RightShoulder":    "RightShoulder",
	"RightArm":         "RightUpperArm",
	"RightForeArm":     "RightLowerArm",
	"RightHand":        "RightHand",
	"LeftUpLeg":        "LeftUpperLeg",
	"LeftLeg":          "LeftLowerLeg",
	"LeftFoot":         "LeftFoot",
	"LeftToeBase":      "LeftToes",
	"RightUpLeg":       "RightUpperLeg",
	"RightLeg":         "RightLowerLeg",
	"RightFoot":        "RightFoot",
	"RightToeBase":     "RightToes",
	"LeftHandThumb1":   "LeftThumbMetacarpal",
	"LeftHandThumb2":   "LeftThumbProximal",
	"LeftHandThumb3":   "LeftThumbDistal",
	"LeftHandIndex1":   "LeftIndexProximal",
	"LeftHandIndex2":   "LeftIndexIntermediate",
	"LeftHandIndex3":   "LeftIndexDistal",
	"LeftHandMiddle1":  "LeftMiddleProximal",
	"LeftHandMiddle2":  "LeftMiddleIntermediate",
	"LeftHandMiddle3":  "LeftMiddleDistal",
	"LeftHandRing1":    "LeftRingProximal",
	"LeftHandRing2":    "LeftRingIntermediate",
	"LeftHandRing3":    "LeftRingDistal",
	"LeftHandPinky1":   "LeftLittleProximal",
	"LeftHandPinky2":   "LeftLittleIntermediate",
	"LeftHandPinky3":   "LeftLittleDistal",
	"RightHandThumb1":  "RightThumbMetacarpal",
	"RightHandThumb2":  "RightThumbProximal",
	"RightHandThumb3":  "RightThumbDistal",
	"RightHandIndex1":  "RightIndexProximal",
	"RightHandIndex2":  "RightIndexIntermediate",
	"RightHandIndex3":  "RightIndexDistal",
	"RightHandMiddle1": "RightMiddleProximal",
	"RightHandMiddle2": "RightMiddleIntermediate",
	"RightHandMiddle3": "RightMiddleDistal",
	"RightHandRing1":   "RightRingProximal",
	"RightHandRing2":   "RightRingIntermediate",
	"RightHandRing3":   "RightRingDistal",
	"RightHandPinky1":  "RightLittleProximal",
	"RightHandPinky2":  "RightLittleIntermediate",
	"RightHandPinky3":  "RightLittleDistal",
}

// vrmToUnityTable maps VRM 1.0 humanoid bone names (lowerCamelCase or UpperCamelCase)
// to Unity Humanoid HumanBodyBones names.
var vrmToUnityTable = func() map[string]string {
	m := make(map[string]string, len(VRMHumanBones)*2)
	for _, b := range VRMHumanBones {
		upper := strings.ToUpper(b[:1]) + b[1:]
		unity := upper
		// VRM 1.0 names thumb bones Metacarpal/Proximal/Distal while Unity HumanBodyBones
		// names them Proximal/Intermediate/Distal.
		switch upper {
		case "LeftThumbMetacarpal":
			unity = "LeftThumbProximal"
		case "LeftThumbProximal":
			unity = "LeftThumbIntermediate"
		case "RightThumbMetacarpal":
			unity = "RightThumbProximal"
		case "RightThumbProximal":
			unity = "RightThumbIntermediate"
		}
		m[b] = unity
		m[upper] = unity
	}
	return m
}()

func stripMixamoPrefix(name string) string {
	low := strings.ToLower(name)
	if !strings.HasPrefix(low, "mixamorig") {
		return name
	}
	rest := name[len("mixamorig"):]
	// Optional digits (e.g. mixamorig1:Hips).
	i := 0
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	rest = rest[i:]
	if len(rest) > 0 && (rest[0] == ':' || rest[0] == '_' || rest[0] == '.' || rest[0] == '-') {
		return rest[1:]
	}
	return rest
}

func presetBoneName(preset, name string) (string, bool) {
	switch preset {
	case RenamePresetMixamoToVRM:
		stripped := stripMixamoPrefix(name)
		if dst, ok := mixamoToVRMTable[stripped]; ok {
			return dst, true
		}
		return "", false
	case RenamePresetVRMToUnity:
		if dst, ok := vrmToUnityTable[name]; ok {
			return dst, true
		}
		return "", false
	default:
		return "", false
	}
}

// SortedRenameKeys returns deterministic sorted keys of m.
func SortedRenameKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, cmp.Compare)
	return keys
}
