package scenelod

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SkeletonRemapVersion is the *.remap.yaml version kiln reads.
const SkeletonRemapVersion = 1

// Unmapped policies for source bones that match no explicit source pattern.
const (
	RemapUnmappedInherit  = "inherit"
	RemapUnmappedFallback = "fallback"
	RemapUnmappedError    = "error"
)

// RemapUnmappedPolicies lists valid SkeletonRemapSpec.Unmapped values, default first.
var RemapUnmappedPolicies = []string{RemapUnmappedInherit, RemapUnmappedFallback, RemapUnmappedError}

// SkeletonRemapSpec defines how a source skeleton and its vertex skin weights fold onto a compact target joint hierarchy.
type SkeletonRemapSpec struct {
	Version          int               `yaml:"version"`
	SkinName         string            `yaml:"skinName,omitempty"`
	Fallback         string            `yaml:"fallback,omitempty"`
	Unmapped         string            `yaml:"unmapped,omitempty"`
	IdentityRotation bool              `yaml:"identityRotation,omitempty"`
	Joints           []TargetJointSpec `yaml:"joints"`
}

// TargetJointSpec describes one joint in the remapped target hierarchy and the source bone patterns whose weights fold into it.
type TargetJointSpec struct {
	Name             string      `yaml:"name"`
	Parent           string      `yaml:"parent,omitempty"`
	Pivot            *[3]float64 `yaml:"pivot,omitempty"`
	PivotFrom        string      `yaml:"pivotFrom,omitempty"`
	IdentityRotation bool        `yaml:"identityRotation,omitempty"`
	Sources          []string    `yaml:"sources,omitempty"`
}

// RemappedBone reports one joint of the remapped skeleton.
type RemappedBone struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent,omitempty"`
	WorldPosition [3]float64 `json:"worldPosition"`
	Vertices      int        `json:"vertices"`
	Sources       []string   `json:"sources,omitempty"`
}

// SkeletonRemapReport summarizes RemapSkeletonGLB.
type SkeletonRemapReport struct {
	SourceJoints     int               `json:"sourceJoints"`
	TargetJoints     int               `json:"targetJoints"`
	AffectedSkins    int               `json:"affectedSkins"`
	Primitives       int               `json:"primitives"`
	Vertices         int               `json:"vertices"`
	MaxInfluences    int               `json:"maxInfluences"`
	IdentityRotation bool              `json:"identityRotation,omitempty"`
	Mapping          map[string]string `json:"mapping,omitempty"`
	Unmapped         []string          `json:"unmapped,omitempty"`
	UnusedTargets    []string          `json:"unusedTargets,omitempty"`
	RemovedChannels  int               `json:"removedChannels,omitempty"`
	Bones            []RemappedBone    `json:"bones,omitempty"`
}

// ParseSkeletonRemapFile reads and strictly parses a *.remap.yaml file.
func ParseSkeletonRemapFile(file string) (SkeletonRemapSpec, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return SkeletonRemapSpec{}, fmt.Errorf("rig remap: read %s: %w", file, err)
	}
	spec, err := ParseSkeletonRemap(data)
	if err != nil {
		return SkeletonRemapSpec{}, fmt.Errorf("rig remap %s: %w", file, err)
	}
	return spec, nil
}

// ParseSkeletonRemap strictly decodes and validates a skeleton remap YAML specification.
func ParseSkeletonRemap(data []byte) (SkeletonRemapSpec, error) {
	var spec SkeletonRemapSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil && !errors.Is(err, io.EOF) {
		return SkeletonRemapSpec{}, fmt.Errorf("decode yaml: %w", err)
	}
	if err := ValidateSkeletonRemap(&spec); err != nil {
		return SkeletonRemapSpec{}, err
	}
	return spec, nil
}

// ValidateSkeletonRemap fills defaults and validates a SkeletonRemapSpec.
func ValidateSkeletonRemap(spec *SkeletonRemapSpec) error {
	if spec == nil {
		return errors.New("nil remap spec")
	}
	if spec.Version == 0 {
		spec.Version = SkeletonRemapVersion
	}
	if spec.Version != SkeletonRemapVersion {
		return fmt.Errorf("version is %d; want %d", spec.Version, SkeletonRemapVersion)
	}
	if spec.Unmapped == "" {
		spec.Unmapped = RemapUnmappedInherit
	}
	if !slices.Contains(RemapUnmappedPolicies, spec.Unmapped) {
		return fmt.Errorf("unknown unmapped policy %q (want %s)", spec.Unmapped, strings.Join(RemapUnmappedPolicies, ", "))
	}
	if len(spec.Joints) == 0 {
		return errors.New("joints must list at least one target joint")
	}
	if len(spec.Joints) > math.MaxUint16 {
		return fmt.Errorf("too many target joints (%d)", len(spec.Joints))
	}
	byName := make(map[string]int, len(spec.Joints))
	roots := 0
	for i := range spec.Joints {
		j := &spec.Joints[i]
		j.Name = strings.TrimSpace(j.Name)
		j.Parent = strings.TrimSpace(j.Parent)
		j.PivotFrom = strings.TrimSpace(j.PivotFrom)
		if j.Name == "" {
			return fmt.Errorf("joints[%d] has an empty name", i)
		}
		if _, dup := byName[j.Name]; dup {
			return fmt.Errorf("target joint %q is listed twice", j.Name)
		}
		byName[j.Name] = i
		if j.Parent == "" {
			roots++
		}
		if j.Pivot != nil && j.PivotFrom != "" {
			return fmt.Errorf("joint %q cannot set both pivot and pivotFrom", j.Name)
		}
		if j.Pivot != nil {
			for a, v := range *j.Pivot {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return fmt.Errorf("joint %q pivot[%d] is not finite", j.Name, a)
				}
			}
		}
		for _, pat := range j.Sources {
			if _, err := compileSourcePattern(pat, i); err != nil {
				return fmt.Errorf("joint %q source %q: %w", j.Name, pat, err)
			}
		}
	}
	for _, j := range spec.Joints {
		if j.Parent == "" {
			continue
		}
		if _, ok := byName[j.Parent]; !ok {
			return fmt.Errorf("joint %q references unknown parent %q", j.Name, j.Parent)
		}
	}
	// Check for cycles in the target hierarchy.
	state := make([]int8, len(spec.Joints)) // 0 unvisited, 1 visiting, 2 done
	var checkCycle func(i int) error
	checkCycle = func(i int) error {
		state[i] = 1
		if p := spec.Joints[i].Parent; p != "" {
			pi := byName[p]
			if state[pi] == 1 {
				return fmt.Errorf("parent cycle involving %q and %q", spec.Joints[i].Name, p)
			}
			if state[pi] == 0 {
				if err := checkCycle(pi); err != nil {
					return err
				}
			}
		}
		state[i] = 2
		return nil
	}
	for i := range spec.Joints {
		if state[i] == 0 {
			if err := checkCycle(i); err != nil {
				return err
			}
		}
	}
	if roots == 0 {
		return errors.New("joints must have at least one root (parent omitted)")
	}
	spec.Fallback = strings.TrimSpace(spec.Fallback)
	if spec.Fallback != "" {
		if _, ok := byName[spec.Fallback]; !ok {
			return fmt.Errorf("fallback references unknown target joint %q", spec.Fallback)
		}
	}
	return nil
}

type patternKind int

const (
	patExact patternKind = iota + 1
	patRegex
	patGlob
)

type compiledPattern struct {
	raw        string
	kind       patternKind
	re         *regexp.Regexp
	targetIdx  int
	literalLen int // for glob specificity ranking
}

func compileSourcePattern(raw string, targetIdx int) (compiledPattern, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return compiledPattern{}, errors.New("empty source pattern")
	}
	if len(s) >= 2 && s[0] == '/' && s[len(s)-1] == '/' {
		expr := s[1 : len(s)-1]
		re, err := regexp.Compile(expr)
		if err != nil {
			return compiledPattern{}, fmt.Errorf("invalid regex: %w", err)
		}
		return compiledPattern{raw: s, kind: patRegex, re: re, targetIdx: targetIdx}, nil
	}
	if strings.ContainsAny(s, "*?[") {
		if _, err := path.Match(s, "probe"); err != nil {
			return compiledPattern{}, fmt.Errorf("invalid glob: %w", err)
		}
		lit := 0
		for i := 0; i < len(s); i++ {
			if s[i] != '*' && s[i] != '?' && s[i] != '[' && s[i] != ']' {
				lit++
			}
		}
		return compiledPattern{raw: s, kind: patGlob, targetIdx: targetIdx, literalLen: lit}, nil
	}
	return compiledPattern{raw: s, kind: patExact, targetIdx: targetIdx, literalLen: len(s)}, nil
}

func (p compiledPattern) match(name string) bool {
	switch p.kind {
	case patExact:
		return name == p.raw
	case patRegex:
		return p.re.MatchString(name)
	case patGlob:
		ok, _ := path.Match(p.raw, name)
		return ok
	}
	return false
}

// RemapSkeletonGLB remaps every skin in glb onto the compact target joint hierarchy in spec,
// deterministically folding vertex skin weights into top-4 normalized influences (sum 1.0 ± 0.001)
// while preserving all separate primitives, materials (including KHR_materials_unlit, doubleSided, PBR maps),
// and facial morph targets byte-for-byte.
func RemapSkeletonGLB(glb []byte, spec SkeletonRemapSpec) ([]byte, SkeletonRemapReport, error) {
	var rep SkeletonRemapReport
	if err := ValidateSkeletonRemap(&spec); err != nil {
		return nil, rep, fmt.Errorf("rig remap: %w", err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("rig remap: load glb: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("rig remap: model has no skeleton skins")
	}
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("rig remap: %w", err)
	}
	if len(ed.Skins) == 0 {
		return nil, rep, errors.New("rig remap: model has no skins")
	}

	targetByName := make(map[string]int, len(spec.Joints))
	for i, j := range spec.Joints {
		targetByName[j.Name] = i
	}
	// Topological order of target joints (parents before children), preserving declaration order as tie-breaker.
	topoTargets := targetTopoOrder(spec.Joints, targetByName)

	fallbackIdx := -1
	if spec.Fallback != "" {
		fallbackIdx = targetByName[spec.Fallback]
	} else {
		for i, j := range spec.Joints {
			if j.Parent == "" {
				fallbackIdx = i
				break
			}
		}
	}

	// Compile source patterns per kind for deterministic precedence: exact > regex > most-specific glob.
	var exactPats, regexPats, globPats []compiledPattern
	perTargetPats := make([][]compiledPattern, len(spec.Joints))
	for ti, j := range spec.Joints {
		for _, raw := range j.Sources {
			cp, err := compileSourcePattern(raw, ti)
			if err != nil {
				return nil, rep, fmt.Errorf("rig remap: %w", err)
			}
			perTargetPats[ti] = append(perTargetPats[ti], cp)
			switch cp.kind {
			case patExact:
				exactPats = append(exactPats, cp)
			case patRegex:
				regexPats = append(regexPats, cp)
			case patGlob:
				globPats = append(globPats, cp)
			}
		}
	}
	// Sort globs by descending literal length, keeping declaration order on ties.
	slices.SortStableFunc(globPats, func(a, b compiledPattern) int {
		if a.literalLen != b.literalLen {
			return b.literalLen - a.literalLen
		}
		return a.targetIdx - b.targetIdx
	})
	matchDirect := func(name string) int {
		for _, p := range exactPats {
			if p.match(name) {
				return p.targetIdx
			}
		}
		for _, p := range regexPats {
			if p.match(name) {
				return p.targetIdx
			}
		}
		for _, p := range globPats {
			if p.match(name) {
				return p.targetIdx
			}
		}
		return -1
	}

	oldParents := ed.ParentMap()
	oldWorlds := ed.WorldMatrices()
	oldWorldTrs := ed.WorldTransforms()
	inSkin := ed.SkinJointMask()
	oldNodeCount := len(ed.Nodes)

	// Collect unique source joints across all skins for reporting and cleanup.
	oldSkinNodes := map[int]bool{}
	for si := range ed.Skins {
		for _, nj := range ed.SkinJoints(si) {
			if nj >= 0 && nj < oldNodeCount {
				oldSkinNodes[nj] = true
			}
		}
	}

	// Build source node -> target index mapping for the primary skin (and any additional skins).
	rep.Mapping = map[string]string{}
	rep.IdentityRotation = spec.IdentityRotation
	rep.TargetJoints = len(spec.Joints)
	rep.SourceJoints = len(oldSkinNodes)

	// Map every old skin node to its new target node index so any non-joint children attached to old bones can be reparented cleanly.
	oldNodeToNewNode := map[int]int{}
	targetVertCounts := make([]int, len(spec.Joints))
	targetMatchedSources := make([][]string, len(spec.Joints))
	targetWorldPosOut := make([][3]float64, len(spec.Joints))
	unmappedSet := map[string]bool{}

	// Track which meshes belong to each skin.
	skinMeshes := make([][]int, len(ed.Skins))
	for _, n := range ed.Nodes {
		skRaw, hasSkin := n["skin"]
		mRaw, hasMesh := n["mesh"]
		if !hasSkin || !hasMesh {
			continue
		}
		var si, mi int
		if json.Unmarshal(skRaw, &si) == nil && json.Unmarshal(mRaw, &mi) == nil {
			if si >= 0 && si < len(ed.Skins) && mi >= 0 && mi < len(ed.Meshes) {
				if !slices.Contains(skinMeshes[si], mi) {
					skinMeshes[si] = append(skinMeshes[si], mi)
				}
			}
		}
	}
	if len(ed.Skins) == 1 && len(skinMeshes[0]) == 0 {
		for mi := range ed.Meshes {
			skinMeshes[0] = append(skinMeshes[0], mi)
		}
	}

	for si := range ed.Skins {
		oldJoints := ed.SkinJoints(si)
		if len(oldJoints) == 0 {
			continue
		}
		rep.AffectedSkins++

		nodeToSkinIdx := make(map[int]int, len(oldJoints))
		for k, nj := range oldJoints {
			if _, ok := nodeToSkinIdx[nj]; !ok {
				nodeToSkinIdx[nj] = k
			}
		}

		// Pass 1: direct pattern match per source joint.
		srcToTarget := make([]int, len(oldJoints))
		for k, nj := range oldJoints {
			srcToTarget[k] = matchDirect(ed.NodeName(nj))
		}

		// Pass 2: resolve unmapped source joints via policy.
		var unmatchedErr []string
		for k, nj := range oldJoints {
			if srcToTarget[k] >= 0 {
				continue
			}
			srcName := ed.NodeName(nj)
			switch spec.Unmapped {
			case RemapUnmappedError:
				unmatchedErr = append(unmatchedErr, srcName)
			case RemapUnmappedFallback:
				srcToTarget[k] = fallbackIdx
				unmappedSet[srcName] = true
			default: // inherit
				inherited := -1
				for p := oldParents[nj]; p >= 0; p = oldParents[p] {
					if pk, ok := nodeToSkinIdx[p]; ok && srcToTarget[pk] >= 0 {
						inherited = srcToTarget[pk]
						break
					}
				}
				if inherited < 0 {
					inherited = fallbackIdx
				}
				srcToTarget[k] = inherited
				unmappedSet[srcName] = true
			}
		}
		if len(unmatchedErr) > 0 {
			slices.Sort(unmatchedErr)
			return nil, rep, fmt.Errorf("rig remap: unmapped source bone(s): %s", strings.Join(unmatchedErr, ", "))
		}

		// Record mapping & primary matched source node per target joint.
		primarySrcNode := make([]int, len(spec.Joints))
		for i := range primarySrcNode {
			primarySrcNode[i] = -1
		}
		for ti := range spec.Joints {
			// Pick the first source pattern in declaration order that matches a source joint in this skin.
			for _, pat := range perTargetPats[ti] {
				for k, nj := range oldJoints {
					if srcToTarget[k] == ti && pat.match(ed.NodeName(nj)) {
						primarySrcNode[ti] = nj
						break
					}
				}
				if primarySrcNode[ti] >= 0 {
					break
				}
			}
		}
		for k, nj := range oldJoints {
			ti := srcToTarget[k]
			srcName := ed.NodeName(nj)
			if srcName != "" {
				rep.Mapping[srcName] = spec.Joints[ti].Name
				if si == 0 && !slices.Contains(targetMatchedSources[ti], srcName) {
					targetMatchedSources[ti] = append(targetMatchedSources[ti], srcName)
				}
			}
			if primarySrcNode[ti] < 0 {
				primarySrcNode[ti] = nj
			}
		}

		// Determine parent container for root target joints.
		// Only reuse the old skeleton root's non-joint parent if it has unit scale and (when identityRotation is requested) identity rotation.
		containerNode := -1
		oldRoot := ed.SkinSkeleton(si)
		if oldRoot < 0 || oldRoot >= oldNodeCount {
			for _, nj := range oldJoints {
				if nj >= 0 && nj < oldNodeCount {
					p := oldParents[nj]
					if p < 0 || !inSkin[p] {
						oldRoot = nj
						break
					}
				}
			}
		}
		if oldRoot >= 0 && oldRoot < oldNodeCount {
			if p := oldParents[oldRoot]; p >= 0 && !inSkin[p] {
				tr := oldWorldTrs[p]
				unitScale := math.Abs(float64(tr.Scale.X-1)) < 1e-4 && math.Abs(float64(tr.Scale.Y-1)) < 1e-4 && math.Abs(float64(tr.Scale.Z-1)) < 1e-4
				identRot := math.Abs(float64(tr.Rot.X)) < 1e-4 && math.Abs(float64(tr.Rot.Y)) < 1e-4 && math.Abs(float64(tr.Rot.Z)) < 1e-4 && math.Abs(math.Abs(float64(tr.Rot.W))-1) < 1e-4
				if unitScale && (!spec.IdentityRotation || identRot) {
					containerNode = p
				}
			}
		}

		// Compute target world transforms and append target joint nodes in topological order.
		targetNodeIdx := make([]int, len(spec.Joints))
		targetWorldTr := make([]math3d.Transform, len(spec.Joints))
		targetWorldMat := make([]math3d.Mat4, len(spec.Joints))

		for _, ti := range topoTargets {
			tj := spec.Joints[ti]
			var pivotNode int = -1
			if tj.PivotFrom != "" {
				pivotNode = findSourceJointOrNode(ed, oldJoints, tj.PivotFrom)
				if pivotNode < 0 {
					return nil, rep, fmt.Errorf("rig remap: joint %q pivotFrom %q not found in model", tj.Name, tj.PivotFrom)
				}
			}

			var worldPos math3d.Vec3
			switch {
			case tj.Pivot != nil:
				worldPos = math3d.Vec3{X: float32(tj.Pivot[0]), Y: float32(tj.Pivot[1]), Z: float32(tj.Pivot[2])}
			case pivotNode >= 0:
				worldPos = oldWorldTrs[pivotNode].Pos
			case primarySrcNode[ti] >= 0:
				worldPos = oldWorldTrs[primarySrcNode[ti]].Pos
			case tj.Parent != "":
				worldPos = targetWorldTr[targetByName[tj.Parent]].Pos
			default:
				worldPos = math3d.Vec3{}
			}

			worldRot := math3d.QuatIdentity()
			if !spec.IdentityRotation && !tj.IdentityRotation {
				switch {
				case pivotNode >= 0:
					worldRot = scenecore3.CanonicalQuat(oldWorldTrs[pivotNode].Rot)
				case primarySrcNode[ti] >= 0:
					worldRot = scenecore3.CanonicalQuat(oldWorldTrs[primarySrcNode[ti]].Rot)
				}
			}

			tr := math3d.Transform{Pos: worldPos, Rot: worldRot, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
			wm := tr.ToMat4()
			targetWorldTr[ti] = tr
			targetWorldMat[ti] = wm
			if si == 0 {
				targetWorldPosOut[ti] = [3]float64{PoseRound6(float64(worldPos.X)), PoseRound6(float64(worldPos.Y)), PoseRound6(float64(worldPos.Z))}
			}

			// Compute local transform relative to parent node.
			parentNodeIdx := containerNode
			var parentWorld math3d.Mat4
			hasParent := false
			if tj.Parent != "" {
				pi := targetByName[tj.Parent]
				parentNodeIdx = targetNodeIdx[pi]
				parentWorld = targetWorldMat[pi]
				hasParent = true
			} else if containerNode >= 0 {
				parentWorld = oldWorlds[containerNode]
				hasParent = true
			}

			localTr := tr
			if hasParent {
				invP, ok := parentWorld.Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("rig remap: parent transform for %q is not invertible", tj.Name)
				}
				localMat := invP.Mul(wm)
				pos, rot, scale, ok := localMat.Decompose()
				if !ok {
					return nil, rep, fmt.Errorf("rig remap: failed to decompose local transform for %q", tj.Name)
				}
				if spec.IdentityRotation || tj.IdentityRotation {
					rot = math3d.QuatIdentity()
					scale = math3d.Vec3{X: 1, Y: 1, Z: 1}
				}
				localTr = math3d.Transform{Pos: pos, Rot: scenecore3.CanonicalQuat(rot), Scale: scale}
			}

			ni := ed.InternalAppendNode(tj.Name, localTr)
			targetNodeIdx[ti] = ni
			if parentNodeIdx >= 0 {
				kids := ed.NodeChildren(parentNodeIdx)
				kids = append(kids, ni)
				ed.SetNodeChildren(parentNodeIdx, kids)
			} else if len(ed.Scenes) > 0 {
				roots := ed.SceneNodes(0)
				roots = append(roots, ni)
				ed.SetSceneNodes(0, roots)
			}
		}

		// Record old->new node mapping for reparenting any non-joint children.
		for k, nj := range oldJoints {
			oldNodeToNewNode[nj] = targetNodeIdx[srcToTarget[k]]
		}

		// Compute exact inverse bind matrices so rest pose is identical.
		mBind := ed.SkinBindBaseMatrix(si, oldWorlds, doc)
		ibms := make([]math3d.Mat4, len(spec.Joints))
		for ti := range spec.Joints {
			inv, ok := targetWorldMat[ti].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("rig remap: target joint %q matrix is not invertible", spec.Joints[ti].Name)
			}
			ibms[ti] = inv.Mul(mBind)
		}

		// Update skin joints, skeleton root, IBMs and optional skin name.
		ed.SetSkinJoints(si, targetNodeIdx)
		for ti, tj := range spec.Joints {
			if tj.Parent == "" {
				ed.SetSkinSkeleton(si, targetNodeIdx[ti])
				break
			}
		}
		if err := ed.WriteSkinIBMs(si, ibms); err != nil {
			return nil, rep, fmt.Errorf("rig remap: %w", err)
		}
		if spec.SkinName != "" {
			if b, err := json.Marshal(spec.SkinName); err == nil {
				ed.Skins[si]["name"] = b
			}
		}

		// Fold vertex skin weights deterministically on every mesh referencing this skin.
		slices.Sort(skinMeshes[si])
		for _, mi := range skinMeshes[si] {
			rawPrims, ok := ed.Meshes[mi]["primitives"]
			if !ok {
				continue
			}
			var prims []map[string]json.RawMessage
			if err := json.Unmarshal(rawPrims, &prims); err != nil {
				return nil, rep, fmt.Errorf("rig remap: mesh %d primitives: %w", mi, err)
			}
			meshChanged := false
			for pi := range prims {
				rawAttrs, ok := prims[pi]["attributes"]
				if !ok {
					continue
				}
				var attrs map[string]int
				if err := json.Unmarshal(rawAttrs, &attrs); err != nil {
					return nil, rep, fmt.Errorf("rig remap: mesh %d prim %d attributes: %w", mi, pi, err)
				}
				jAcc, hasJ := attrs["JOINTS_0"]
				wAcc, hasW := attrs["WEIGHTS_0"]
				if !hasJ || !hasW {
					continue
				}
				joints, origCompType, err := ed.ReadJointsAccessor(jAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("rig remap: mesh %d prim %d: %w", mi, pi, err)
				}
				weights, err := ed.ReadWeightsAccessor(wAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("rig remap: mesh %d prim %d: %w", mi, pi, err)
				}
				if len(joints) != len(weights) {
					return nil, rep, fmt.Errorf("rig remap: mesh %d prim %d JOINTS_0/WEIGHTS_0 length mismatch (%d vs %d)", mi, pi, len(joints), len(weights))
				}
				type extraSkinSet struct {
					joints  [][4]uint16
					weights []math3d.Vec4
				}
				var extraSets []extraSkinSet
				for set := 1; ; set++ {
					jk := fmt.Sprintf("JOINTS_%d", set)
					wk := fmt.Sprintf("WEIGHTS_%d", set)
					ejAcc, hasEJ := attrs[jk]
					ewAcc, hasEW := attrs[wk]
					if !hasEJ && !hasEW {
						break
					}
					if hasEJ && hasEW {
						ej, _, err := ed.ReadJointsAccessor(ejAcc)
						if err != nil {
							return nil, rep, fmt.Errorf("rig remap: mesh %d prim %d %s: %w", mi, pi, jk, err)
						}
						ew, err := ed.ReadWeightsAccessor(ewAcc)
						if err != nil {
							return nil, rep, fmt.Errorf("rig remap: mesh %d prim %d %s: %w", mi, pi, wk, err)
						}
						if len(ej) == len(joints) && len(ew) == len(weights) {
							extraSets = append(extraSets, extraSkinSet{joints: ej, weights: ew})
						}
					}
					delete(attrs, jk)
					delete(attrs, wk)
				}

				acc := make([]float64, len(spec.Joints))
				type jw struct {
					j uint16
					w float64
				}
				entries := make([]jw, 0, len(spec.Joints))

				for v := range joints {
					clear(acc)
					for _, e := range scenecore6.UnpackInfluences(joints[v], weights[v]) {
						dst := fallbackIdx
						if int(e.Joint) < len(srcToTarget) {
							dst = srcToTarget[e.Joint]
						}
						acc[dst] += e.Weight
					}
					for _, es := range extraSets {
						for _, e := range scenecore6.UnpackInfluences(es.joints[v], es.weights[v]) {
							dst := fallbackIdx
							if int(e.Joint) < len(srcToTarget) {
								dst = srcToTarget[e.Joint]
							}
							acc[dst] += e.Weight
						}
					}
					entries = entries[:0]
					for ti, w := range acc {
						if w > 1e-7 && !math.IsNaN(w) && !math.IsInf(w, 0) {
							entries = append(entries, jw{j: uint16(ti), w: w})
						}
					}
					slices.SortFunc(entries, func(a, b jw) int {
						if a.w != b.w {
							if a.w > b.w {
								return -1
							}
							return 1
						}
						return int(a.j) - int(b.j)
					})
					if len(entries) > 4 {
						entries = entries[:4]
					}
					var j4 [4]uint16
					var w4 math3d.Vec4
					if len(entries) == 0 {
						j4[0] = uint16(fallbackIdx)
						w4.X = 1
						rep.MaxInfluences = max(rep.MaxInfluences, 1)
						if si == 0 {
							targetVertCounts[fallbackIdx]++
						}
					} else {
						sum := 0.0
						for _, e := range entries {
							sum += e.w
						}
						var ws [4]float32
						var rest float32
						for s, e := range entries {
							j4[s] = e.j
							ws[s] = float32(e.w / sum)
							if s > 0 {
								rest += ws[s]
							}
							if si == 0 {
								targetVertCounts[e.j]++
							}
						}
						ws[0] = 1 - rest
						if ws[0] < 0 {
							ws[0] = 0
						}
						w4 = math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
						rep.MaxInfluences = max(rep.MaxInfluences, len(entries))
					}
					joints[v] = j4
					weights[v] = w4
					rep.Vertices++
				}

				attrs["JOINTS_0"] = ed.WriteJointsAccessor(joints, origCompType == 5121)
				attrs["WEIGHTS_0"] = ed.WriteWeightsAccessor(weights)
				prims[pi]["attributes"], _ = json.Marshal(attrs)
				meshChanged = true
				rep.Primitives++
			}
			if meshChanged {
				ed.Meshes[mi]["primitives"], _ = json.Marshal(prims)
			}
		}
	}

	// Build removal set: remove old source joint nodes that do not directly host a mesh or camera.
	removeNodes := map[int]bool{}
	for nj := range oldSkinNodes {
		if _, hasMesh := ed.Nodes[nj]["mesh"]; hasMesh {
			continue
		}
		if _, hasCam := ed.Nodes[nj]["camera"]; hasCam {
			continue
		}
		removeNodes[nj] = true
	}

	// Preserve any non-removed child nodes that were parented under a removed source joint.
	newWorlds := ed.WorldMatrices()
	for ni := range oldNodeCount {
		if removeNodes[ni] {
			continue
		}
		p := oldParents[ni]
		if p < 0 || !removeNodes[p] {
			continue
		}
		// Walk up to find the nearest mapped old joint or kept ancestor.
		newParent := -1
		for cur := p; cur >= 0; cur = oldParents[cur] {
			if mapped, ok := oldNodeToNewNode[cur]; ok {
				newParent = mapped
				break
			}
			if !removeNodes[cur] {
				newParent = cur
				break
			}
		}
		if newParent >= 0 {
			kids := ed.NodeChildren(newParent)
			if !slices.Contains(kids, ni) {
				kids = append(kids, ni)
				ed.SetNodeChildren(newParent, kids)
			}
			if invP, ok := newWorlds[newParent].Inverse(); ok {
				if pos, rot, scale, ok := invP.Mul(oldWorlds[ni]).Decompose(); ok {
					ed.SetNodeTRS(ni, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
				}
			}
		} else if len(ed.Scenes) > 0 {
			roots := ed.SceneNodes(0)
			if !slices.Contains(roots, ni) {
				roots = append(roots, ni)
				ed.SetSceneNodes(0, roots)
			}
			if pos, rot, scale, ok := oldWorlds[ni].Decompose(); ok {
				ed.SetNodeTRS(ni, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
			}
		}
	}

	removedCh, err := ed.RemoveNodesAndRemap(removeNodes)
	if err != nil {
		return nil, rep, fmt.Errorf("rig remap: %w", err)
	}
	rep.RemovedChannels = removedCh

	// Remove stale root skeleton extensions whose node indices referred to the removed source joints.
	ed.DeleteRootExtension(gltf.ExtVRMCSpringBone)
	ed.DeleteRootExtension("VRMC_vrm")

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("rig remap: %w", err)
	}

	for name := range unmappedSet {
		rep.Unmapped = append(rep.Unmapped, name)
	}
	slices.Sort(rep.Unmapped)

	for ti, tj := range spec.Joints {
		slices.Sort(targetMatchedSources[ti])
		rep.Bones = append(rep.Bones, RemappedBone{
			Name:          tj.Name,
			Parent:        tj.Parent,
			WorldPosition: targetWorldPosOut[ti],
			Vertices:      targetVertCounts[ti],
			Sources:       targetMatchedSources[ti],
		})
		if targetVertCounts[ti] == 0 {
			rep.UnusedTargets = append(rep.UnusedTargets, tj.Name)
		}
	}

	return out, rep, nil
}

func targetTopoOrder(joints []TargetJointSpec, byName map[string]int) []int {
	visited := make([]bool, len(joints))
	order := make([]int, 0, len(joints))
	var visit func(i int)
	visit = func(i int) {
		if visited[i] {
			return
		}
		if p := joints[i].Parent; p != "" {
			visit(byName[p])
		}
		visited[i] = true
		order = append(order, i)
	}
	for i := range joints {
		visit(i)
	}
	return order
}

func findSourceJointOrNode(ed *scenecore8.GlbEditor, skinJoints []int, name string) int {
	for _, nj := range skinJoints {
		if ed.NodeName(nj) == name {
			return nj
		}
	}
	for i := range ed.Nodes {
		if ed.NodeName(i) == name {
			return i
		}
	}
	return -1
}

var remapFormat = sync.OnceValues(func() (*formspec.Format, error) {
	names := map[string]string{"SkeletonRemapSpec": "File", "TargetJointSpec": "Joint"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[SkeletonRemapSpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"SkeletonRemapSpec.version":          {Default: strconv.Itoa(SkeletonRemapVersion)},
			"SkeletonRemapSpec.skinName":         {Doc: "optional skin name"},
			"SkeletonRemapSpec.fallback":         {Doc: "target joint for unmatched source bones; default the first root joint"},
			"SkeletonRemapSpec.unmapped":         {Default: RemapUnmappedInherit, Enum: RemapUnmappedPolicies, Doc: "inherit folds unmatched bones into their nearest mapped ancestor, fallback uses fallback, error fails"},
			"SkeletonRemapSpec.identityRotation": {Default: "false", Doc: "set all target joint rest rotations to identity [0,0,0,1] and recompute IBMs"},
			"SkeletonRemapSpec.joints":           {Required: true, Doc: "target joint hierarchy"},
			"TargetJointSpec.name":               {Required: true, Doc: "unique target joint name"},
			"TargetJointSpec.parent":             {Doc: "parent target joint name; omit for a root"},
			"TargetJointSpec.pivot":              {Unit: "m", Doc: "explicit world-space [x, y, z] pivot override"},
			"TargetJointSpec.pivotFrom":          {Doc: "source bone name whose rest world position supplies this pivot"},
			"TargetJointSpec.identityRotation":   {Default: "false", Doc: "force identity rest rotation on this joint"},
			"TargetJointSpec.sources":            {Doc: "exact names, globs (Hair*, Skirt*), or /regex/ patterns"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "rigremap",
		Title: "kiln rigremap: *.remap.yaml, compact target skeleton hierarchy and source bone weight folding map; apply with kiln rig <model.glb> -remap <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list. ! required, =default, a|b choice. Metres.",
			"Source matching precedence: exact name > /regex/ > most-specific glob > joint order.",
		},
		Root:    root,
		Example: remapExample,
	}, nil
})

const remapExample = `version: 1
fallback: coat
identityRotation: true
joints:
  - {name: coat, pivotFrom: Hips, sources: [Hips, Spine, Chest, Skirt*]}
  - {name: head, parent: coat, pivotFrom: Head, sources: [Neck, Head, Jaw, LeftEye, RightEye, Hair*]}
  - {name: armL, parent: coat, pivotFrom: LeftUpperArm, sources: [LeftShoulder, LeftUpperArm, LeftLowerArm, LeftHand, LeftThumb*, LeftIndex*, LeftMiddle*, LeftRing*, LeftLittle*]}
  - {name: armR, parent: coat, pivotFrom: RightUpperArm, sources: [RightShoulder, RightUpperArm, RightLowerArm, RightHand, RightThumb*, RightIndex*, RightMiddle*, RightRing*, RightLittle*]}
  - {name: legL, parent: coat, pivotFrom: LeftUpperLeg, sources: [LeftUpperLeg, LeftLowerLeg, LeftFoot, LeftToes]}
  - {name: legR, parent: coat, pivotFrom: RightUpperLeg, sources: [RightUpperLeg, RightLowerLeg, RightFoot, RightToes]}
`

// RemapFormat returns the description of *.remap.yaml for kiln spec rigremap.
func RemapFormat() (*formspec.Format, error) { return remapFormat() }
