package animbvh

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// DefaultRigCheckMaxBones is the default bone count budget for desktop/console engines.
const DefaultRigCheckMaxBones = 128

// DefaultRigCheckTolerance is the default vertex weight normalization tolerance.
const DefaultRigCheckTolerance = 1e-3

// RigCheckSeverity is the severity level of a rig QA issue.
type RigCheckSeverity string

const (
	RigCheckError RigCheckSeverity = "error"
	RigCheckWarn  RigCheckSeverity = "warn"
	RigCheckInfo  RigCheckSeverity = "info"
)

// RigCheckStatus is the overall QA verdict of a rig check.
type RigCheckStatus string

const (
	RigCheckStatusOK   RigCheckStatus = "ok"
	RigCheckStatusWarn RigCheckStatus = "warn"
	RigCheckStatusFail RigCheckStatus = "fail"
)

// RigCheckOptions configures CheckRig and FixRigGLB.
type RigCheckOptions struct {
	MaxBones  int     // Maximum bone budget (default 128).
	Tolerance float64 // Weight sum normalization tolerance (default 1e-3).
	Humanoid  bool    // Warn when core humanoid bones are missing.
	BaseDir   string  // Optional base directory for external .gltf buffer URIs.
}

// RigCheckIssue is one structured QA finding reported by CheckRig.
type RigCheckIssue struct {
	Severity RigCheckSeverity `json:"severity"`
	Code     string           `json:"code"`
	Message  string           `json:"message"`
	Count    int              `json:"count"`
}

// RigHumanoidCoverage summarizes detected humanoid bone-name coverage.
type RigHumanoidCoverage struct {
	DetectedConvention string            `json:"detectedConvention,omitempty"`
	CoreMapped         int               `json:"coreMapped"`
	CoreTotal          int               `json:"coreTotal"`
	MappedBones        map[string]string `json:"mappedBones,omitempty"`
	MissingCoreBones   []string          `json:"missingCoreBones,omitempty"`
	Confidence         float64           `json:"confidence"`
}

// RigFixSummary records what FixRigGLB repaired.
type RigFixSummary struct {
	RepairedPrimitives   int `json:"repairedPrimitives"`
	ClampedWeights       int `json:"clampedWeights"`
	MergedDuplicateSlots int `json:"mergedDuplicateSlots"`
	NormalizedVertices   int `json:"normalizedVertices"`
	ZeroWeightAssigned   int `json:"zeroWeightAssigned"`
	OutOfRangeClamped    int `json:"outOfRangeClamped"`
}

// RigCheckReport is the structured QA output of CheckRig and FixRigGLB.
type RigCheckReport struct {
	Status              RigCheckStatus       `json:"status"`
	Skins               int                  `json:"skins"`
	Joints              int                  `json:"joints"`
	SkinnedPrimitives   int                  `json:"skinnedPrimitives"`
	SkinnedVertices     int                  `json:"skinnedVertices"`
	MaxActiveInfluences int                  `json:"maxActiveInfluences"`
	UnusedBones         []string             `json:"unusedBones,omitempty"`
	Issues              []RigCheckIssue      `json:"issues"`
	HumanoidCoverage    *RigHumanoidCoverage `json:"humanoidCoverage,omitempty"`
	Fixed               *RigFixSummary       `json:"fixed,omitempty"`
}

// Raw glTF JSON structures used to inspect even malformed or cyclic rigs safely.
type rigchkDoc struct {
	Nodes       []rigchkNode       `json:"nodes"`
	Meshes      []rigchkMesh       `json:"meshes"`
	Skins       []rigchkSkin       `json:"skins"`
	Accessors   []rigchkAccessor   `json:"accessors"`
	BufferViews []rigchkBufferView `json:"bufferViews"`
	Buffers     []rigchkBuffer     `json:"buffers"`
}

type rigchkNode struct {
	Name        string    `json:"name"`
	Children    []int     `json:"children"`
	Mesh        *int      `json:"mesh"`
	Skin        *int      `json:"skin"`
	Translation []float64 `json:"translation"`
	Rotation    []float64 `json:"rotation"`
	Scale       []float64 `json:"scale"`
	Matrix      []float64 `json:"matrix"`
}

type rigchkMesh struct {
	Name       string            `json:"name"`
	Primitives []rigchkPrimitive `json:"primitives"`
}

type rigchkPrimitive struct {
	Attributes map[string]int `json:"attributes"`
}

type rigchkSkin struct {
	Name                string `json:"name"`
	Joints              []int  `json:"joints"`
	Skeleton            *int   `json:"skeleton"`
	InverseBindMatrices *int   `json:"inverseBindMatrices"`
}

type rigchkAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Normalized    bool   `json:"normalized"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
}

type rigchkBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type rigchkBuffer struct {
	ByteLength int    `json:"byteLength"`
	URI        string `json:"uri"`
}

type rigchkParsed struct {
	doc     rigchkDoc
	rawJSON []byte
	buffers [][]byte
	isGLB   bool
}

const (
	rigchkGLBMagic   = 0x46546C67 // "glTF"
	rigchkChunkJSON  = 0x4E4F534A // "JSON"
	rigchkChunkBIN   = 0x004E4942 // "BIN\0"
	rigchkCompUByte  = 5121
	rigchkCompUShort = 5123
	rigchkCompUInt   = 5125
	rigchkCompFloat  = 5126
)

func rigchkNormalizeOptions(opts RigCheckOptions) RigCheckOptions {
	if opts.MaxBones <= 0 {
		opts.MaxBones = DefaultRigCheckMaxBones
	}
	if opts.Tolerance <= 0 || math.IsNaN(opts.Tolerance) || math.IsInf(opts.Tolerance, 0) {
		opts.Tolerance = DefaultRigCheckTolerance
	}
	return opts
}

// CheckRig audits a .glb or .gltf rig for skin/joint integrity, vertex skin weights,
// bone budgets, and optional humanoid readiness.
func CheckRig(data []byte, opts RigCheckOptions) (RigCheckReport, error) {
	opts = rigchkNormalizeOptions(opts)
	parsed, err := rigchkParseGLTF(data, opts.BaseDir)
	if err != nil {
		return RigCheckReport{}, err
	}
	return rigchkAnalyze(parsed, data, opts), nil
}

// FixRigGLB repairs vertex skinning weights (clamping negative/NaN weights, merging duplicate
// joint slots, clamping out-of-range joint indices, normalizing non-zero weights, and assigning
// zero-weight vertices to root joint 0) and writes a repaired binary .glb along with the post-fix report.
func FixRigGLB(data []byte, opts RigCheckOptions) ([]byte, RigCheckReport, error) {
	opts = rigchkNormalizeOptions(opts)
	parsed, err := rigchkParseGLTF(data, opts.BaseDir)
	if err != nil {
		return nil, RigCheckReport{}, err
	}

	outGLB, fixSummary, err := rigchkRewriteWeightsGLB(parsed, opts)
	if err != nil {
		return nil, RigCheckReport{}, err
	}

	rep, err := CheckRig(outGLB, opts)
	if err != nil {
		return nil, RigCheckReport{}, err
	}
	rep.Fixed = &fixSummary
	return outGLB, rep, nil
}

func rigchkParseGLTF(data []byte, baseDir string) (*rigchkParsed, error) {
	if len(data) == 0 {
		return nil, errors.New("rigcheck: empty input")
	}

	var rawJSON []byte
	var binChunk []byte
	isGLB := false

	if len(data) >= 12 && binary.LittleEndian.Uint32(data[0:4]) == rigchkGLBMagic {
		isGLB = true
		if len(data) < 20 || binary.LittleEndian.Uint32(data[16:20]) != rigchkChunkJSON {
			return nil, errors.New("rigcheck: malformed GLB header or missing JSON chunk")
		}
		jLen := int(binary.LittleEndian.Uint32(data[12:16]))
		if jLen < 0 || 20+jLen > len(data) {
			return nil, errors.New("rigcheck: truncated GLB JSON chunk")
		}
		rawJSON = bytes.TrimSpace(data[20 : 20+jLen])
		rest := data[20+jLen:]
		if len(rest) >= 8 {
			bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
			cType := binary.LittleEndian.Uint32(rest[4:8])
			if cType == rigchkChunkBIN {
				if bLen < 0 || 8+bLen > len(rest) {
					return nil, errors.New("rigcheck: truncated GLB BIN chunk")
				}
				binChunk = rest[8 : 8+bLen]
			}
		}
	} else {
		rawJSON = bytes.TrimSpace(data)
		if len(rawJSON) == 0 || rawJSON[0] != '{' {
			return nil, errors.New("rigcheck: input is neither a valid .glb nor a .gltf JSON file")
		}
	}

	var doc rigchkDoc
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil, fmt.Errorf("rigcheck: decode glTF JSON: %w", err)
	}

	buffers := make([][]byte, len(doc.Buffers))
	for i, b := range doc.Buffers {
		if b.URI == "" {
			if isGLB && i == 0 {
				buffers[i] = binChunk
			}
			continue
		}
		if strings.HasPrefix(b.URI, "data:") {
			comma := strings.IndexByte(b.URI, ',')
			if comma < 0 {
				return nil, fmt.Errorf("rigcheck: buffer %d has malformed data URI", i)
			}
			decoded, err := base64.StdEncoding.DecodeString(b.URI[comma+1:])
			if err != nil {
				return nil, fmt.Errorf("rigcheck: buffer %d base64 decode: %w", i, err)
			}
			buffers[i] = decoded
			continue
		}
		if baseDir != "" {
			p := filepath.Join(baseDir, filepath.FromSlash(b.URI))
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil, fmt.Errorf("rigcheck: read external buffer %q: %w", b.URI, err)
			}
			buffers[i] = raw
		}
	}

	return &rigchkParsed{
		doc:     doc,
		rawJSON: rawJSON,
		buffers: buffers,
		isGLB:   isGLB,
	}, nil
}

func rigchkAnalyze(parsed *rigchkParsed, rawData []byte, opts RigCheckOptions) RigCheckReport {
	doc := &parsed.doc
	rep := RigCheckReport{
		Skins:  len(doc.Skins),
		Issues: []RigCheckIssue{},
	}

	addIssue := func(sev RigCheckSeverity, code, msg string, count int) {
		if count <= 0 {
			return
		}
		rep.Issues = append(rep.Issues, RigCheckIssue{
			Severity: sev,
			Code:     code,
			Message:  msg,
			Count:    count,
		})
	}

	if len(doc.Skins) == 0 {
		addIssue(RigCheckError, "missing_skin", "model contains no glTF skins", 1)
		rep.Status = RigCheckStatusFail
		return rep
	}

	// Track unique valid joint nodes across all skins.
	uniqueJoints := make(map[int]bool)
	emptySkins := 0
	invalidJointNodes := 0
	dupSkinJoints := 0
	ibmCountMismatch := 0
	nonFiniteIBMs := 0
	singularIBMs := 0
	maxSkinJoints := 0

	for _, sk := range doc.Skins {
		if len(sk.Joints) == 0 {
			emptySkins++
			continue
		}
		if len(sk.Joints) > maxSkinJoints {
			maxSkinJoints = len(sk.Joints)
		}
		seenInSkin := make(map[int]bool, len(sk.Joints))
		for _, nodeIdx := range sk.Joints {
			if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
				invalidJointNodes++
				continue
			}
			if seenInSkin[nodeIdx] {
				dupSkinJoints++
			} else {
				seenInSkin[nodeIdx] = true
			}
			uniqueJoints[nodeIdx] = true
		}

		if sk.InverseBindMatrices != nil {
			ibms, ok := rigchkReadMat4Accessor(parsed, *sk.InverseBindMatrices)
			if !ok || len(ibms) < len(sk.Joints) {
				ibmCountMismatch++
			} else {
				for j := 0; j < len(sk.Joints); j++ {
					m := ibms[j]
					if !rigchkMat4Finite(m) {
						nonFiniteIBMs++
						continue
					}
					det := rigchkMat4Det(m)
					if math.IsNaN(det) || math.IsInf(det, 0) || math.Abs(det) < 1e-6 {
						singularIBMs++
					}
				}
			}
		}
	}

	rep.Joints = len(uniqueJoints)

	addIssue(RigCheckError, "empty_skin", fmt.Sprintf("%d skin(s) have zero joints", emptySkins), emptySkins)
	addIssue(RigCheckError, "invalid_joint_node", fmt.Sprintf("%d skin joint reference(s) point outside nodes array", invalidJointNodes), invalidJointNodes)
	addIssue(RigCheckError, "duplicate_skin_joint", fmt.Sprintf("%d duplicate joint reference(s) found inside skin.joints", dupSkinJoints), dupSkinJoints)
	addIssue(RigCheckError, "ibm_count_mismatch", fmt.Sprintf("%d skin(s) have invalid or short inverseBindMatrices accessors", ibmCountMismatch), ibmCountMismatch)
	addIssue(RigCheckError, "non_finite_ibm", fmt.Sprintf("%d inverse bind matrix/matrices contain NaN or Inf values", nonFiniteIBMs), nonFiniteIBMs)
	addIssue(RigCheckError, "singular_ibm", fmt.Sprintf("%d inverse bind matrix/matrices are singular (|det| < 1e-6)", singularIBMs), singularIBMs)

	// Check cyclic bone hierarchy.
	cyclicNodes := rigchkCountCyclicJointNodes(doc, uniqueJoints)
	addIssue(RigCheckError, "cyclic_hierarchy", fmt.Sprintf("%d joint node(s) participate in a cyclic bone hierarchy", cyclicNodes), cyclicNodes)

	// Check bone scales (negative or non-unit).
	negScaleBones, nonUnitScaleBones := rigchkCheckBoneScales(doc, uniqueJoints)
	addIssue(RigCheckError, "negative_bone_scale", fmt.Sprintf("%d joint(s) have negative scale components", negScaleBones), negScaleBones)
	addIssue(RigCheckWarn, "non_unit_bone_scale", fmt.Sprintf("%d joint(s) have non-unit scale (|scale - 1| > 1e-3)", nonUnitScaleBones), nonUnitScaleBones)

	// Check bone count budget.
	boneCount := rep.Joints
	if maxSkinJoints > boneCount {
		boneCount = maxSkinJoints
	}
	if boneCount > opts.MaxBones {
		addIssue(RigCheckError, "bone_budget_exceeded", fmt.Sprintf("rig has %d bones, exceeding budget of %d", boneCount, opts.MaxBones), boneCount-opts.MaxBones)
	}

	// Inspect skinned meshes and vertex weights.
	type rigchkPrimTarget struct {
		meshIdx int
		primIdx int
		skinIdx int
	}
	var targets []rigchkPrimTarget
	seenTarget := make(map[rigchkPrimTarget]bool)

	for _, n := range doc.Nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(doc.Meshes) {
			continue
		}
		if n.Skin == nil || *n.Skin < 0 || *n.Skin >= len(doc.Skins) {
			continue
		}
		mIdx := *n.Mesh
		sIdx := *n.Skin
		for pIdx := range doc.Meshes[mIdx].Primitives {
			t := rigchkPrimTarget{meshIdx: mIdx, primIdx: pIdx, skinIdx: sIdx}
			if !seenTarget[t] {
				seenTarget[t] = true
				targets = append(targets, t)
			}
		}
	}

	// Also catch any primitive carrying JOINTS_0/WEIGHTS_0 even if not referenced by a node with skin.
	if len(targets) == 0 && len(doc.Skins) > 0 {
		for mIdx, mesh := range doc.Meshes {
			for pIdx, prim := range mesh.Primitives {
				_, hasJ := prim.Attributes["JOINTS_0"]
				_, hasW := prim.Attributes["WEIGHTS_0"]
				if hasJ || hasW {
					targets = append(targets, rigchkPrimTarget{meshIdx: mIdx, primIdx: pIdx, skinIdx: 0})
				}
			}
		}
	}

	usedJointWeight := make(map[int]float64) // keyed by node index
	missingSkinAttrs := 0
	outOfRangeJoints := 0
	unnormalizedVerts := 0
	zeroWeightVerts := 0
	negativeWeightVerts := 0
	nonFiniteWeightVerts := 0
	dupJointSlotVerts := 0
	maxActive := 0

	for _, t := range targets {
		prim := doc.Meshes[t.meshIdx].Primitives[t.primIdx]
		sk := doc.Skins[t.skinIdx]
		numJoints := len(sk.Joints)

		jAcc, hasJ := prim.Attributes["JOINTS_0"]
		wAcc, hasW := prim.Attributes["WEIGHTS_0"]
		if !hasJ || !hasW {
			missingSkinAttrs++
			continue
		}

		joints, okJ := rigchkReadJointsAccessor(parsed, jAcc)
		weights, okW := rigchkReadWeightsAccessor(parsed, wAcc)
		if !okJ || !okW || len(joints) != len(weights) {
			missingSkinAttrs++
			continue
		}

		rep.SkinnedPrimitives++
		rep.SkinnedVertices += len(joints)

		for v := 0; v < len(joints); v++ {
			jv := joints[v]
			wv := weights[v]

			hasNonFinite := false
			hasNegative := false
			hasOOR := false
			hasDup := false
			activeCount := 0
			sum := 0.0

			for s := 0; s < 4; s++ {
				w := wv[s]
				if math.IsNaN(w) || math.IsInf(w, 0) {
					hasNonFinite = true
					continue
				}
				if w < -1e-6 {
					hasNegative = true
				}
				if w > 1e-6 {
					activeCount++
				}
				sum += w

				ji := int(jv[s])
				if numJoints == 0 || ji < 0 || ji >= numJoints {
					hasOOR = true
				} else if w > 1e-6 {
					nodeIdx := sk.Joints[ji]
					if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
						usedJointWeight[nodeIdx] += w
					}
				}
			}

			// Detect duplicate active joint indices within the 4-slot JOINTS_0.
			for a := 0; a < 4 && !hasDup; a++ {
				if math.IsNaN(wv[a]) || math.IsInf(wv[a], 0) || wv[a] <= 1e-6 {
					continue
				}
				for b := a + 1; b < 4; b++ {
					if math.IsNaN(wv[b]) || math.IsInf(wv[b], 0) || wv[b] <= 1e-6 {
						continue
					}
					if jv[a] == jv[b] {
						hasDup = true
						break
					}
				}
			}

			if activeCount > maxActive {
				maxActive = activeCount
			}
			if hasNonFinite {
				nonFiniteWeightVerts++
			}
			if hasNegative {
				negativeWeightVerts++
			}
			if hasOOR {
				outOfRangeJoints++
			}
			if hasDup {
				dupJointSlotVerts++
			}
			if !hasNonFinite && !hasNegative {
				if sum <= 1e-12 {
					zeroWeightVerts++
				} else if math.Abs(sum-1.0) > opts.Tolerance {
					unnormalizedVerts++
				}
			}
		}
	}

	rep.MaxActiveInfluences = maxActive

	addIssue(RigCheckError, "missing_skin_attributes", fmt.Sprintf("%d skinned primitive(s) lack valid JOINTS_0/WEIGHTS_0 attributes", missingSkinAttrs), missingSkinAttrs)
	addIssue(RigCheckError, "out_of_range_joint", fmt.Sprintf("%d vertex/vertices reference a joint index outside skin.joints", outOfRangeJoints), outOfRangeJoints)
	addIssue(RigCheckError, "non_finite_weight", fmt.Sprintf("%d vertex/vertices have NaN or Inf skin weights", nonFiniteWeightVerts), nonFiniteWeightVerts)
	addIssue(RigCheckError, "negative_weight", fmt.Sprintf("%d vertex/vertices have negative skin weights", negativeWeightVerts), negativeWeightVerts)
	addIssue(RigCheckError, "zero_weight_vertex", fmt.Sprintf("%d skinned vertex/vertices have zero total weight", zeroWeightVerts), zeroWeightVerts)
	addIssue(RigCheckError, "unnormalized_weight", fmt.Sprintf("%d skinned vertex/vertices have weight sum outside 1.0 ± %g", unnormalizedVerts, opts.Tolerance), unnormalizedVerts)
	addIssue(RigCheckWarn, "duplicate_joint_slot", fmt.Sprintf("%d vertex/vertices reference the same joint in multiple active JOINTS_0 slots", dupJointSlotVerts), dupJointSlotVerts)

	// Unused bones across all skinned primitives.
	if rep.SkinnedVertices > 0 {
		var unused []string
		jointIndices := make([]int, 0, len(uniqueJoints))
		for nodeIdx := range uniqueJoints {
			jointIndices = append(jointIndices, nodeIdx)
		}
		sort.Ints(jointIndices)
		for _, nodeIdx := range jointIndices {
			if usedJointWeight[nodeIdx] <= 1e-9 {
				name := doc.Nodes[nodeIdx].Name
				if name == "" {
					name = fmt.Sprintf("node_%d", nodeIdx)
				}
				unused = append(unused, name)
			}
		}
		if len(unused) > 0 {
			rep.UnusedBones = unused
			addIssue(RigCheckInfo, "unused_bones", fmt.Sprintf("%d joint(s) have zero vertex skin weight across all meshes", len(unused)), len(unused))
		}
	}

	// Humanoid readiness detection.
	if rep.Joints > 0 {
		cov := rigchkDetectHumanoid(rawData, doc, uniqueJoints)
		rep.HumanoidCoverage = cov
		if opts.Humanoid && len(cov.MissingCoreBones) > 0 {
			addIssue(
				RigCheckWarn,
				"missing_humanoid_bones",
				fmt.Sprintf("missing %d/%d core humanoid bone(s): %s", len(cov.MissingCoreBones), cov.CoreTotal, strings.Join(cov.MissingCoreBones, ", ")),
				len(cov.MissingCoreBones),
			)
		}
	}

	// Deterministic issue ordering: error -> warn -> info, then by code.
	sort.Slice(rep.Issues, func(i, j int) bool {
		si := rigchkSeverityRank(rep.Issues[i].Severity)
		sj := rigchkSeverityRank(rep.Issues[j].Severity)
		if si != sj {
			return si < sj
		}
		return rep.Issues[i].Code < rep.Issues[j].Code
	})

	rep.Status = RigCheckStatusOK
	for _, iss := range rep.Issues {
		if iss.Severity == RigCheckError {
			rep.Status = RigCheckStatusFail
			break
		}
		if iss.Severity == RigCheckWarn {
			rep.Status = RigCheckStatusWarn
		}
	}

	return rep
}

func rigchkSeverityRank(s RigCheckSeverity) int {
	switch s {
	case RigCheckError:
		return 0
	case RigCheckWarn:
		return 1
	default:
		return 2
	}
}

func rigchkDetectHumanoid(rawData []byte, doc *rigchkDoc, uniqueJoints map[int]bool) *RigHumanoidCoverage {
	if gdoc, err := gltf.Load(rawData, nil); err == nil {
		if bm, err := animcore.DetectRigBoneMap(gdoc); err == nil {
			return &RigHumanoidCoverage{
				DetectedConvention: bm.DetectedConvention,
				CoreMapped:         bm.CoreMappedCount,
				CoreTotal:          len(animcore.CoreHumanoidSlots),
				MappedBones:        bm.Bones,
				MissingCoreBones:   bm.MissingCoreBones,
				Confidence:         bm.Confidence,
			}
		}
	}

	// Fallback heuristic when gltf.Load fails (e.g., corrupted/cyclic file): classify by bone names directly.
	mapped := make(map[string]string)
	jointIndices := make([]int, 0, len(uniqueJoints))
	for idx := range uniqueJoints {
		jointIndices = append(jointIndices, idx)
	}
	sort.Ints(jointIndices)

	for _, idx := range jointIndices {
		name := doc.Nodes[idx].Name
		if name == "" {
			continue
		}
		tokens := animcore.TokenizeBoneName(name)
		if animcore.IsAuxiliaryBone(tokens) {
			continue
		}
		slot := animcore.ClassifyTokens(tokens)
		if slot != "" {
			if _, exists := mapped[slot]; !exists {
				mapped[slot] = name
			}
		}
	}

	var missing []string
	coreMapped := 0
	for _, slot := range animcore.CoreHumanoidSlots {
		if _, ok := mapped[slot]; ok {
			coreMapped++
		} else {
			missing = append(missing, slot)
		}
	}
	conf := 0.0
	if len(animcore.CoreHumanoidSlots) > 0 {
		conf = animcore.Round4(float64(coreMapped) / float64(len(animcore.CoreHumanoidSlots)))
	}
	return &RigHumanoidCoverage{
		DetectedConvention: animcore.RigConventionCustom,
		CoreMapped:         coreMapped,
		CoreTotal:          len(animcore.CoreHumanoidSlots),
		MappedBones:        mapped,
		MissingCoreBones:   missing,
		Confidence:         conf,
	}
}

func rigchkCountCyclicJointNodes(doc *rigchkDoc, uniqueJoints map[int]bool) int {
	n := len(doc.Nodes)
	if n == 0 {
		return 0
	}
	// Standard 3-color DFS to find all nodes on or reaching a cycle.
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	state := make([]int, n)
	inCycle := make([]bool, n)
	stack := make([]int, 0, n)

	var dfs func(u int)
	dfs = func(u int) {
		state[u] = visiting
		stack = append(stack, u)
		for _, v := range doc.Nodes[u].Children {
			if v < 0 || v >= n {
				continue
			}
			switch state[v] {
			case unvisited:
				dfs(v)
			case visiting:
				// Mark every node on the cycle from v to top of stack.
				for k := len(stack) - 1; k >= 0; k-- {
					inCycle[stack[k]] = true
					if stack[k] == v {
						break
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[u] = done
	}

	for i := 0; i < n; i++ {
		if state[i] == unvisited {
			dfs(i)
		}
	}

	count := 0
	for idx := range uniqueJoints {
		if idx >= 0 && idx < n && inCycle[idx] {
			count++
		}
	}
	return count
}

func rigchkCheckBoneScales(doc *rigchkDoc, uniqueJoints map[int]bool) (negCount, nonUnitCount int) {
	const scaleTol = 1e-3
	for idx := range uniqueJoints {
		if idx < 0 || idx >= len(doc.Nodes) {
			continue
		}
		node := doc.Nodes[idx]
		sx, sy, sz := 1.0, 1.0, 1.0
		if len(node.Scale) == 3 {
			sx, sy, sz = node.Scale[0], node.Scale[1], node.Scale[2]
		} else if len(node.Matrix) == 16 {
			var m math3d.Mat4
			for k := 0; k < 16; k++ {
				m[k] = float32(node.Matrix[k])
			}
			if _, _, sc, ok := m.Decompose(); ok {
				sx, sy, sz = float64(sc.X), float64(sc.Y), float64(sc.Z)
			}
			// Decompose returns non-negative lengths; check determinant sign for reflection/negative scale.
			det3 := rigchkMat3DetFromMat4(node.Matrix)
			if det3 < 0 {
				sx = -math.Abs(sx)
			}
		}

		if sx < 0 || sy < 0 || sz < 0 {
			negCount++
		} else if math.Abs(sx-1.0) > scaleTol || math.Abs(sy-1.0) > scaleTol || math.Abs(sz-1.0) > scaleTol {
			nonUnitCount++
		}
	}
	return negCount, nonUnitCount
}

func rigchkMat3DetFromMat4(m []float64) float64 {
	// Column-major 4x4: upper-left 3x3 columns are (m[0..2]), (m[4..6]), (m[8..10]).
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func rigchkMat4Finite(m [16]float64) bool {
	for _, v := range m {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func rigchkMat4Det(m [16]float64) float64 {
	// Column-major 4x4 determinant.
	a00, a10, a20, a30 := m[0], m[1], m[2], m[3]
	a01, a11, a21, a31 := m[4], m[5], m[6], m[7]
	a02, a12, a22, a32 := m[8], m[9], m[10], m[11]
	a03, a13, a23, a33 := m[12], m[13], m[14], m[15]

	b00 := a00*a11 - a10*a01
	b01 := a00*a21 - a20*a01
	b02 := a00*a31 - a30*a01
	b03 := a10*a21 - a20*a11
	b04 := a10*a31 - a30*a11
	b05 := a20*a31 - a30*a21
	b06 := a02*a13 - a12*a03
	b07 := a02*a23 - a22*a03
	b08 := a02*a33 - a32*a03
	b09 := a12*a23 - a22*a13
	b10 := a12*a33 - a32*a13
	b11 := a22*a33 - a32*a23

	return b00*b11 - b01*b10 + b02*b09 + b03*b08 - b04*b07 + b05*b06
}

func rigchkAccessorSlice(parsed *rigchkParsed, accIdx int, elemSize int) (buf []byte, offset, stride, count int, ok bool) {
	if accIdx < 0 || accIdx >= len(parsed.doc.Accessors) {
		return nil, 0, 0, 0, false
	}
	acc := parsed.doc.Accessors[accIdx]
	if acc.Count < 0 {
		return nil, 0, 0, 0, false
	}
	if acc.BufferView == nil {
		return nil, 0, 0, 0, false
	}
	bvIdx := *acc.BufferView
	if bvIdx < 0 || bvIdx >= len(parsed.doc.BufferViews) {
		return nil, 0, 0, 0, false
	}
	bv := parsed.doc.BufferViews[bvIdx]
	if bv.Buffer < 0 || bv.Buffer >= len(parsed.buffers) {
		return nil, 0, 0, 0, false
	}
	buf = parsed.buffers[bv.Buffer]
	stride = bv.ByteStride
	if stride == 0 {
		stride = elemSize
	}
	if stride < elemSize {
		return nil, 0, 0, 0, false
	}
	offset = bv.ByteOffset + acc.ByteOffset
	if offset < 0 || (acc.Count > 0 && offset+(acc.Count-1)*stride+elemSize > len(buf)) {
		return nil, 0, 0, 0, false
	}
	return buf, offset, stride, acc.Count, true
}

func rigchkReadMat4Accessor(parsed *rigchkParsed, accIdx int) ([][16]float64, bool) {
	if accIdx < 0 || accIdx >= len(parsed.doc.Accessors) {
		return nil, false
	}
	acc := parsed.doc.Accessors[accIdx]
	if acc.Type != "MAT4" || acc.ComponentType != rigchkCompFloat {
		return nil, false
	}
	buf, off, stride, count, ok := rigchkAccessorSlice(parsed, accIdx, 64)
	if !ok {
		return nil, false
	}
	out := make([][16]float64, count)
	for i := 0; i < count; i++ {
		base := off + i*stride
		for k := 0; k < 16; k++ {
			bits := binary.LittleEndian.Uint32(buf[base+k*4 : base+k*4+4])
			out[i][k] = float64(math.Float32frombits(bits))
		}
	}
	return out, true
}

func rigchkReadJointsAccessor(parsed *rigchkParsed, accIdx int) ([][4]uint32, bool) {
	if accIdx < 0 || accIdx >= len(parsed.doc.Accessors) {
		return nil, false
	}
	acc := parsed.doc.Accessors[accIdx]
	if acc.Type != "VEC4" {
		return nil, false
	}
	var elemSize int
	switch acc.ComponentType {
	case rigchkCompUByte:
		elemSize = 4
	case rigchkCompUShort:
		elemSize = 8
	case rigchkCompUInt:
		elemSize = 16
	default:
		return nil, false
	}
	buf, off, stride, count, ok := rigchkAccessorSlice(parsed, accIdx, elemSize)
	if !ok {
		return nil, false
	}
	out := make([][4]uint32, count)
	for i := 0; i < count; i++ {
		base := off + i*stride
		switch acc.ComponentType {
		case rigchkCompUByte:
			out[i] = [4]uint32{uint32(buf[base]), uint32(buf[base+1]), uint32(buf[base+2]), uint32(buf[base+3])}
		case rigchkCompUShort:
			for k := 0; k < 4; k++ {
				out[i][k] = uint32(binary.LittleEndian.Uint16(buf[base+k*2 : base+k*2+2]))
			}
		case rigchkCompUInt:
			for k := 0; k < 4; k++ {
				out[i][k] = binary.LittleEndian.Uint32(buf[base+k*4 : base+k*4+4])
			}
		}
	}
	return out, true
}

func rigchkReadWeightsAccessor(parsed *rigchkParsed, accIdx int) ([][4]float64, bool) {
	if accIdx < 0 || accIdx >= len(parsed.doc.Accessors) {
		return nil, false
	}
	acc := parsed.doc.Accessors[accIdx]
	if acc.Type != "VEC4" {
		return nil, false
	}
	var elemSize int
	switch acc.ComponentType {
	case rigchkCompFloat:
		elemSize = 16
	case rigchkCompUByte:
		elemSize = 4
	case rigchkCompUShort:
		elemSize = 8
	default:
		return nil, false
	}
	buf, off, stride, count, ok := rigchkAccessorSlice(parsed, accIdx, elemSize)
	if !ok {
		return nil, false
	}
	out := make([][4]float64, count)
	for i := 0; i < count; i++ {
		base := off + i*stride
		switch acc.ComponentType {
		case rigchkCompFloat:
			for k := 0; k < 4; k++ {
				bits := binary.LittleEndian.Uint32(buf[base+k*4 : base+k*4+4])
				out[i][k] = float64(math.Float32frombits(bits))
			}
		case rigchkCompUByte:
			for k := 0; k < 4; k++ {
				out[i][k] = float64(buf[base+k]) / 255.0
			}
		case rigchkCompUShort:
			for k := 0; k < 4; k++ {
				out[i][k] = float64(binary.LittleEndian.Uint16(buf[base+k*2:base+k*2+2])) / 65535.0
			}
		}
	}
	return out, true
}

// rigchkRewriteWeightsGLB repairs vertex JOINTS_0 and WEIGHTS_0 data and emits a valid binary .glb.
func rigchkRewriteWeightsGLB(parsed *rigchkParsed, opts RigCheckOptions) ([]byte, RigFixSummary, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(parsed.rawJSON, &root); err != nil {
		return nil, RigFixSummary{}, fmt.Errorf("rigcheck: decode root JSON: %w", err)
	}

	// Consolidate all buffers into one BIN chunk for valid GLB output.
	bin := make([]byte, 0)
	bufOffsets := make([]int, len(parsed.buffers))
	for i, b := range parsed.buffers {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		bufOffsets[i] = len(bin)
		bin = append(bin, b...)
	}

	var bufferViews []map[string]any
	if raw, ok := root["bufferViews"]; ok {
		if err := json.Unmarshal(raw, &bufferViews); err != nil {
			return nil, RigFixSummary{}, fmt.Errorf("rigcheck: decode bufferViews: %w", err)
		}
	}
	if !parsed.isGLB || len(parsed.buffers) > 1 {
		for _, bv := range bufferViews {
			bIdx := 0
			if v, ok := bv["buffer"].(float64); ok {
				bIdx = int(v)
			}
			oldOff := 0
			if v, ok := bv["byteOffset"].(float64); ok {
				oldOff = int(v)
			}
			if bIdx >= 0 && bIdx < len(bufOffsets) {
				bv["byteOffset"] = oldOff + bufOffsets[bIdx]
			}
			bv["buffer"] = 0
		}
	}

	var accessors []map[string]any
	if raw, ok := root["accessors"]; ok {
		if err := json.Unmarshal(raw, &accessors); err != nil {
			return nil, RigFixSummary{}, fmt.Errorf("rigcheck: decode accessors: %w", err)
		}
	}

	var meshes []map[string]any
	if raw, ok := root["meshes"]; ok {
		if err := json.Unmarshal(raw, &meshes); err != nil {
			return nil, RigFixSummary{}, fmt.Errorf("rigcheck: decode meshes: %w", err)
		}
	}

	// Map (meshIdx, primIdx) -> skinIdx.
	type primKey struct {
		meshIdx int
		primIdx int
	}
	primSkin := make(map[primKey]int)
	for _, n := range parsed.doc.Nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(parsed.doc.Meshes) {
			continue
		}
		if n.Skin == nil || *n.Skin < 0 || *n.Skin >= len(parsed.doc.Skins) {
			continue
		}
		for pIdx := range parsed.doc.Meshes[*n.Mesh].Primitives {
			k := primKey{meshIdx: *n.Mesh, primIdx: pIdx}
			if _, exists := primSkin[k]; !exists {
				primSkin[k] = *n.Skin
			}
		}
	}
	if len(primSkin) == 0 && len(parsed.doc.Skins) > 0 {
		for mIdx, mesh := range parsed.doc.Meshes {
			for pIdx, prim := range mesh.Primitives {
				if _, hasJ := prim.Attributes["JOINTS_0"]; hasJ {
					primSkin[primKey{meshIdx: mIdx, primIdx: pIdx}] = 0
				}
			}
		}
	}

	keys := make([]primKey, 0, len(primSkin))
	for k := range primSkin {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].meshIdx != keys[j].meshIdx {
			return keys[i].meshIdx < keys[j].meshIdx
		}
		return keys[i].primIdx < keys[j].primIdx
	})

	var summary RigFixSummary
	for _, k := range keys {
		prim := parsed.doc.Meshes[k.meshIdx].Primitives[k.primIdx]
		sk := parsed.doc.Skins[primSkin[k]]
		numJoints := len(sk.Joints)
		jAcc, hasJ := prim.Attributes["JOINTS_0"]
		wAcc, hasW := prim.Attributes["WEIGHTS_0"]
		if !hasJ || !hasW {
			continue
		}
		joints, okJ := rigchkReadJointsAccessor(parsed, jAcc)
		weights, okW := rigchkReadWeightsAccessor(parsed, wAcc)
		if !okJ || !okW || len(joints) != len(weights) {
			continue
		}

		repairedJoints := make([][4]uint16, len(joints))
		repairedWeights := make([][4]float32, len(weights))
		primModified := false

		for v := 0; v < len(joints); v++ {
			jv := joints[v]
			wv := weights[v]
			var outJ [4]uint32
			var outW [4]float64

			// Step 1: Clamp NaN/Inf/negative weights and out-of-range joints.
			for s := 0; s < 4; s++ {
				w := wv[s]
				ji := jv[s]
				if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
					w = 0
					summary.ClampedWeights++
					primModified = true
				}
				if numJoints == 0 || int(ji) >= numJoints {
					ji = 0
					if w != 0 {
						w = 0
					}
					summary.OutOfRangeClamped++
					primModified = true
				}
				outJ[s] = ji
				outW[s] = w
			}

			// Step 2: Merge duplicate active joint slots.
			for a := 0; a < 4; a++ {
				if outW[a] <= 1e-6 {
					continue
				}
				for b := a + 1; b < 4; b++ {
					if outW[b] <= 1e-6 {
						continue
					}
					if outJ[a] == outJ[b] {
						outW[a] += outW[b]
						outW[b] = 0
						outJ[b] = 0
						summary.MergedDuplicateSlots++
						primModified = true
					}
				}
			}

			// Step 3: Normalize non-zero weights or assign zero-weight vertices to root joint 0.
			sum := outW[0] + outW[1] + outW[2] + outW[3]
			if sum <= 1e-12 {
				outJ = [4]uint32{0, 0, 0, 0}
				outW = [4]float64{1, 0, 0, 0}
				summary.ZeroWeightAssigned++
				primModified = true
			} else if math.Abs(sum-1.0) > opts.Tolerance {
				inv := 1.0 / sum
				for s := 0; s < 4; s++ {
					outW[s] *= inv
				}
				summary.NormalizedVertices++
				primModified = true
			}

			for s := 0; s < 4; s++ {
				if outW[s] <= 0 {
					outJ[s] = 0
					outW[s] = 0
				}
				repairedJoints[v][s] = uint16(outJ[s])
				repairedWeights[v][s] = float32(outW[s])
			}
		}

		if !primModified {
			continue
		}
		summary.RepairedPrimitives++

		// Append new JOINTS_0 bufferView & accessor.
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		jOff := len(bin)
		jBytes := make([]byte, len(repairedJoints)*8)
		for i, j4 := range repairedJoints {
			base := i * 8
			binary.LittleEndian.PutUint16(jBytes[base:base+2], j4[0])
			binary.LittleEndian.PutUint16(jBytes[base+2:base+4], j4[1])
			binary.LittleEndian.PutUint16(jBytes[base+4:base+6], j4[2])
			binary.LittleEndian.PutUint16(jBytes[base+6:base+8], j4[3])
		}
		bin = append(bin, jBytes...)
		jBVIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": jOff,
			"byteLength": len(jBytes),
		})
		jAccIdx := len(accessors)
		accessors = append(accessors, map[string]any{
			"bufferView":    jBVIdx,
			"componentType": rigchkCompUShort,
			"count":         len(repairedJoints),
			"type":          "VEC4",
		})

		// Append new WEIGHTS_0 bufferView & accessor.
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		wOff := len(bin)
		wBytes := make([]byte, len(repairedWeights)*16)
		for i, w4 := range repairedWeights {
			base := i * 16
			binary.LittleEndian.PutUint32(wBytes[base:base+4], math.Float32bits(w4[0]))
			binary.LittleEndian.PutUint32(wBytes[base+4:base+8], math.Float32bits(w4[1]))
			binary.LittleEndian.PutUint32(wBytes[base+8:base+12], math.Float32bits(w4[2]))
			binary.LittleEndian.PutUint32(wBytes[base+12:base+16], math.Float32bits(w4[3]))
		}
		bin = append(bin, wBytes...)
		wBVIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": wOff,
			"byteLength": len(wBytes),
		})
		wAccIdx := len(accessors)
		accessors = append(accessors, map[string]any{
			"bufferView":    wBVIdx,
			"componentType": rigchkCompFloat,
			"count":         len(repairedWeights),
			"type":          "VEC4",
		})

		// Update primitive attribute references.
		if k.meshIdx < len(meshes) {
			if rawPrims, ok := meshes[k.meshIdx]["primitives"].([]any); ok && k.primIdx < len(rawPrims) {
				if pMap, ok := rawPrims[k.primIdx].(map[string]any); ok {
					if attrs, ok := pMap["attributes"].(map[string]any); ok {
						attrs["JOINTS_0"] = jAccIdx
						attrs["WEIGHTS_0"] = wAccIdx
					}
				}
			}
		}
	}

	// Pad BIN to 4-byte boundary.
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	// Update buffers[0] to match consolidated BIN length.
	if len(bin) > 0 || len(parsed.doc.Buffers) > 0 {
		buffersJSON := []map[string]any{{"byteLength": len(bin)}}
		encBufs, err := json.Marshal(buffersJSON)
		if err != nil {
			return nil, RigFixSummary{}, err
		}
		root["buffers"] = encBufs
	}

	if len(bufferViews) > 0 {
		encBVs, err := json.Marshal(bufferViews)
		if err != nil {
			return nil, RigFixSummary{}, err
		}
		root["bufferViews"] = encBVs
	}
	if len(accessors) > 0 {
		encAccs, err := json.Marshal(accessors)
		if err != nil {
			return nil, RigFixSummary{}, err
		}
		root["accessors"] = encAccs
	}
	if len(meshes) > 0 {
		encMeshes, err := json.Marshal(meshes)
		if err != nil {
			return nil, RigFixSummary{}, err
		}
		root["meshes"] = encMeshes
	}

	jb, err := json.Marshal(root)
	if err != nil {
		return nil, RigFixSummary{}, err
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}

	hasBin := len(bin) > 0
	totalLen := 12 + 8 + len(jb)
	if hasBin {
		totalLen += 8 + len(bin)
	}
	var out bytes.Buffer
	out.Grow(totalLen)
	_ = binary.Write(&out, binary.LittleEndian, uint32(rigchkGLBMagic))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(rigchkChunkJSON))
	out.Write(jb)
	if hasBin {
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(bin)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(rigchkChunkBIN))
		out.Write(bin)
	}
	return slices.Clone(out.Bytes()), summary, nil
}
