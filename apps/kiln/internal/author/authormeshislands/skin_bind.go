package authormeshislands

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SkinBindSkeleton selects how BindSkin constructs or acquires the skeleton.
type SkinBindSkeleton string

const (
	// SkinBindSkeletonHumanoid auto-fits a standard 19-bone humanoid skeleton to the mesh bounding box.
	SkinBindSkeletonHumanoid SkinBindSkeleton = "humanoid"
	// SkinBindSkeletonSpine fits a multi-bone chain along the mesh's primary axis.
	SkinBindSkeletonSpine SkinBindSkeleton = "spine"
	// SkinBindSkeletonRig indicates the skeleton was copied from an external rigged GLB.
	SkinBindSkeletonRig SkinBindSkeleton = "rig"
)

// SkinBindMethod selects the skin-weight solver.
type SkinBindMethod string

const (
	// SkinBindMethodHeat computes nearest-bone heat sources diffused along the mesh topology graph.
	SkinBindMethodHeat SkinBindMethod = "heat"
	// SkinBindMethodDistance computes smooth inverse-distance weights to bone segments.
	SkinBindMethodDistance SkinBindMethod = "distance"
	// SkinBindMethodBoneHeat is Blender's "With Automatic Weights": bone heat solved over the cotangent Laplacian, with heat only from the bones each vertex sees (scene.BoneHeatWeights).
	SkinBindMethodBoneHeat SkinBindMethod = "bone-heat"
)

const (
	// DefaultSkinBindBones is the default bone count for -skeleton spine.
	DefaultSkinBindBones = 5
	// MaxSkinBindBones is the maximum bone count for -skeleton spine.
	MaxSkinBindBones = 256
	// DefaultSkinBindSmoothIters is the default Laplacian heat-diffusion iteration count.
	DefaultSkinBindSmoothIters = 6
	// DefaultSkinBindFalloff is the default falloff exponent for heat/distance weighting.
	DefaultSkinBindFalloff = 2.5
	// DefaultSkinBindMaxInfluences is the glTF/game-engine standard 4 influences per vertex.
	DefaultSkinBindMaxInfluences = 4

	skinBindWeightPruneEps = 1e-4
)

// SkinBindHumanoidBones lists the 19 standard humanoid bones fitted by SkinBindSkeletonHumanoid.
var SkinBindHumanoidBones = []string{
	"Hips",
	"Spine",
	"Chest",
	"Neck",
	"Head",
	"LeftShoulder",
	"LeftUpperArm",
	"LeftLowerArm",
	"LeftHand",
	"RightShoulder",
	"RightUpperArm",
	"RightLowerArm",
	"RightHand",
	"LeftUpperLeg",
	"LeftLowerLeg",
	"LeftFoot",
	"RightUpperLeg",
	"RightLowerLeg",
	"RightFoot",
}

// ParseSkinBindSkeleton validates a -skeleton flag value.
func ParseSkinBindSkeleton(s string) (SkinBindSkeleton, error) {
	switch SkinBindSkeleton(strings.ToLower(strings.TrimSpace(s))) {
	case "", SkinBindSkeletonHumanoid:
		return SkinBindSkeletonHumanoid, nil
	case SkinBindSkeletonSpine:
		return SkinBindSkeletonSpine, nil
	default:
		return "", fmt.Errorf("unknown skeleton %q (want humanoid or spine)", s)
	}
}

// ParseSkinBindMethod validates a -method flag value.
func ParseSkinBindMethod(s string) (SkinBindMethod, error) {
	switch SkinBindMethod(strings.ToLower(strings.TrimSpace(s))) {
	case "", SkinBindMethodHeat:
		return SkinBindMethodHeat, nil
	case SkinBindMethodDistance:
		return SkinBindMethodDistance, nil
	case SkinBindMethodBoneHeat:
		return SkinBindMethodBoneHeat, nil
	default:
		return "", fmt.Errorf("unknown method %q (want heat, distance or bone-heat)", s)
	}
}

// SkinBindOptions configures BindSkin.
type SkinBindOptions struct {
	// Skeleton selects the procedural skeleton ("humanoid" or "spine") when RigSource is nil.
	Skeleton SkinBindSkeleton
	// Bones is the bone count for "spine" (defaults to DefaultSkinBindBones when <= 0).
	Bones int
	// RigSource, when non-nil, copies the skeleton hierarchy from an existing rigged scene instead of fitting a preset.
	RigSource *scenemodel.Built
	// Method selects "heat" (default), "distance" or "bone-heat".
	Method SkinBindMethod
	// SmoothIters is the number of Laplacian heat-diffusion passes (defaults to DefaultSkinBindSmoothIters unless SmoothItersSet is true).
	SmoothIters    int
	SmoothItersSet bool
	// Falloff controls weight sharpness / heat anchoring (defaults to DefaultSkinBindFalloff when 0).
	Falloff float64
	// MaxInfluences caps per-vertex bone influences (1-4, defaults to 4 when 0).
	MaxInfluences int
}

// SkinBindBoneReport summarizes one joint in the bound skeleton.
type SkinBindBoneReport struct {
	Name     string     `json:"name"`
	Parent   string     `json:"parent,omitempty"`
	Head     [3]float64 `json:"head"`
	Tail     [3]float64 `json:"tail"`
	Vertices int        `json:"vertices"`
}

// SkinBindReport summarizes the result of BindSkin.
type SkinBindReport struct {
	Skeleton           SkinBindSkeleton     `json:"skeleton"`
	Method             SkinBindMethod       `json:"method"`
	BoneCount          int                  `json:"boneCount"`
	VertexCount        int                  `json:"vertexCount"`
	AvgInfluences      float64              `json:"avgInfluences"`
	MaxInfluences      int                  `json:"maxInfluences"`
	ZeroWeightVertices int                  `json:"zeroWeightVertices"`
	WeightNormMaxError float64              `json:"weightNormMaxError"`
	SmoothIters        int                  `json:"smoothIters"`
	Falloff            float64              `json:"falloff"`
	Bones              []SkinBindBoneReport `json:"bones"`
	// NoVisibleBone counts, for bone-heat, the vertices that saw no bone through the mesh and took their nearest bones as heat sources instead.
	NoVisibleBone int `json:"noVisibleBone,omitempty"`
}

type skinBindBone struct {
	name       string
	parent     int
	head       [3]float64
	tail       [3]float64
	hasLocal   bool
	localPos   math3d.Vec3
	localRot   math3d.Quat
	localScale math3d.Vec3
}

type skinBindInfluence struct {
	bone   int
	weight float64
}

// BindSkin fits a procedural skeleton (or copies one from opts.RigSource) onto b,
// computes smooth heat-diffusion or inverse-distance skin weights, enforces max-4
// influences with pruning and exact normalization, computes inverse-bind matrices,
// and attaches the resulting skin to all visible drawables in b.
func BindSkin(b *scenemodel.Built, opts SkinBindOptions) (SkinBindReport, error) {
	var rep SkinBindReport
	if b == nil {
		return rep, errors.New("skinbind: nil built scene")
	}

	method, err := ParseSkinBindMethod(string(opts.Method))
	if err != nil {
		return rep, fmt.Errorf("skinbind: %w", err)
	}
	maxInfl := opts.MaxInfluences
	if maxInfl == 0 {
		maxInfl = DefaultSkinBindMaxInfluences
	}
	if maxInfl < 1 || maxInfl > 4 {
		return rep, fmt.Errorf("skinbind: max-influences must be between 1 and 4, got %d", maxInfl)
	}
	falloff := opts.Falloff
	if falloff == 0 {
		falloff = DefaultSkinBindFalloff
	}
	if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff <= 0 {
		return rep, fmt.Errorf("skinbind: falloff must be > 0, got %v", opts.Falloff)
	}
	smoothIters := opts.SmoothIters
	if !opts.SmoothItersSet && smoothIters == 0 {
		smoothIters = DefaultSkinBindSmoothIters
	}
	if smoothIters < 0 {
		return rep, fmt.Errorf("skinbind: smooth-iters must be >= 0, got %d", smoothIters)
	}

	var skelKind SkinBindSkeleton
	boneCount := opts.Bones
	if opts.RigSource != nil {
		skelKind = SkinBindSkeletonRig
	} else {
		skelKind, err = ParseSkinBindSkeleton(string(opts.Skeleton))
		if err != nil {
			return rep, fmt.Errorf("skinbind: %w", err)
		}
		if skelKind == SkinBindSkeletonSpine {
			if boneCount == 0 {
				boneCount = DefaultSkinBindBones
			}
			if boneCount < 1 || boneCount > MaxSkinBindBones {
				return rep, fmt.Errorf("skinbind: spine bone count must be between 1 and %d, got %d", MaxSkinBindBones, boneCount)
			}
		}
	}

	// Collect visible drawables and bake rigid transforms into world space so mesh
	// vertices and joints share one rest frame with exact inverse-bind matrices.
	var draws []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !skinBindNodeVisible(d.Node) {
			continue
		}
		draws = append(draws, d)
	}
	if len(draws) == 0 {
		return rep, errors.New("skinbind: model has no visible mesh")
	}

	if err := skinBindBakeWorldTransforms(draws); err != nil {
		return rep, err
	}

	type partSpan struct {
		d     *scenemodel.Drawable
		pi    int
		start int
		count int
	}
	var (
		spans     []partSpan
		positions [][3]float64
		triangles [][3]int
	)
	minP := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxP := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, d := range draws {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			start := len(positions)
			spans = append(spans, partSpan{d: d, pi: pi, start: start, count: n})
			for _, pos := range p.Mesh.Positions {
				pt := [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
				positions = append(positions, pt)
				for a := range 3 {
					if pt[a] < minP[a] {
						minP[a] = pt[a]
					}
					if pt[a] > maxP[a] {
						maxP[a] = pt[a]
					}
				}
			}
			idx := p.Mesh.Indices
			if len(idx) >= 3 {
				for t := 0; t+2 < len(idx); t += 3 {
					i0, i1, i2 := int(idx[t]), int(idx[t+1]), int(idx[t+2])
					if i0 < n && i1 < n && i2 < n {
						triangles = append(triangles, [3]int{start + i0, start + i1, start + i2})
					}
				}
			} else {
				for t := 0; t+2 < n; t += 3 {
					triangles = append(triangles, [3]int{start + t, start + t + 1, start + t + 2})
				}
			}
		}
	}
	if len(positions) == 0 {
		return rep, errors.New("skinbind: model has no vertices")
	}

	dx, dy, dz := maxP[0]-minP[0], maxP[1]-minP[1], maxP[2]-minP[2]
	diag := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if diag < 1e-6 {
		diag = 1.0
	}

	// Build or extract skeleton definition.
	var bones []skinBindBone
	switch skelKind {
	case SkinBindSkeletonHumanoid:
		bones = fitHumanoidSkeleton(positions, minP, maxP)
	case SkinBindSkeletonSpine:
		bones = fitSpineSkeleton(minP, maxP, boneCount)
	case SkinBindSkeletonRig:
		bones, err = extractRigSkeleton(opts.RigSource, diag)
		if err != nil {
			return rep, fmt.Errorf("skinbind: %w", err)
		}
	}
	if len(bones) == 0 {
		return rep, errors.New("skinbind: skeleton has no bones")
	}

	// Build topological vertex groups (welding coincident UV/hard-edge seam vertices)
	// and undirected mesh adjacency graph for surface-only heat diffusion.
	weldTol := math.Max(1e-5, diag*1e-6)
	vertToGroup, groupPos, adj, adjWeights := buildSkinBindGraph(positions, triangles, weldTol)
	nGroups := len(groupPos)
	nBones := len(bones)

	// Compute point-to-segment distance for every topological vertex and every bone.
	dists := make([][]float64, nGroups)
	for g := range nGroups {
		row := make([]float64, nBones)
		p := groupPos[g]
		for bi, bn := range bones {
			row[bi] = pointToSegmentDist3(p, bn.head, bn.tail)
		}
		dists[g] = row
	}

	var groupWeights [][]float64
	noVisible := 0
	switch method {
	case SkinBindMethodBoneHeat:
		groupTris := make([][3]int, len(triangles))
		for i, t := range triangles {
			groupTris[i] = [3]int{vertToGroup[t[0]], vertToGroup[t[1]], vertToGroup[t[2]]}
		}
		heads, tails := make([][3]float64, nBones), make([][3]float64, nBones)
		for i, bn := range bones {
			heads[i], tails[i] = bn.head, bn.tail
		}
		res := sceneoffice.BoneHeatWeights(groupPos, groupTris, heads, tails)
		groupWeights, noVisible = res.Weights, res.NoVisibleBone
		// Bone heat has no passes or falloff to report.
		smoothIters, falloff = 0, 0
	case SkinBindMethodDistance:
		groupWeights = solveDistanceWeights(dists, falloff, diag)
	case SkinBindMethodHeat:
		groupWeights = solveHeatDiffusionWeights(dists, adj, adjWeights, smoothIters, falloff)
	}

	// Quantize per-group weights to top-maxInfl, pruned, strictly normalized float32.
	groupJ4 := make([][4]uint16, nGroups)
	groupW4 := make([]math3d.Vec4, nGroups)
	groupInflCount := make([]int, nGroups)
	for g := range nGroups {
		groupJ4[g], groupW4[g], groupInflCount[g] = packSkinBindWeights(groupWeights[g], maxInfl)
	}

	// Attach joint hierarchy to scene root and compute exact inverse-bind matrices.
	sceneRoot := draws[0].Node
	for sceneRoot.Parent() != nil {
		sceneRoot = sceneRoot.Parent()
	}

	joints := make([]*scene3d.Node, nBones)
	for i, bn := range bones {
		n := scene3d.NewNode(bn.name)
		if bn.hasLocal {
			n.SetPosition(bn.localPos)
			n.SetRotation(bn.localRot)
			n.SetScale(bn.localScale)
		} else {
			pos := bn.head
			if bn.parent >= 0 {
				ph := bones[bn.parent].head
				pos = [3]float64{pos[0] - ph[0], pos[1] - ph[1], pos[2] - ph[2]}
			}
			n.SetPosition(math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])})
			n.SetRotation(math3d.QuatIdentity())
			n.SetScale(math3d.Vec3{X: 1, Y: 1, Z: 1})
		}
		joints[i] = n
	}
	for i, bn := range bones {
		parentNode := sceneRoot
		if bn.parent >= 0 && bn.parent < nBones {
			parentNode = joints[bn.parent]
		}
		if err := parentNode.AddChild(joints[i]); err != nil {
			return rep, fmt.Errorf("skinbind: attach joint %q: %w", bn.name, err)
		}
	}

	ibms := make([]math3d.Mat4, nBones)
	for i, j := range joints {
		inv, ok := j.WorldMatrix().Inverse()
		if !ok {
			return rep, fmt.Errorf("skinbind: joint %q has singular rest matrix", bones[i].name)
		}
		ibms[i] = inv
	}

	skinName := "SkinBind"
	if draws[0].Object != "" {
		skinName = draws[0].Object + "_Skin"
	}
	skin := &scenemodel.Skin{
		Name:        skinName,
		Joints:      joints,
		InverseBind: ibms,
	}
	b.Skins = []*scenemodel.Skin{skin}
	for _, d := range draws {
		d.Skin = skin
	}

	// Write JOINTS_0 / WEIGHTS_0 onto every part and gather report metrics.
	boneVertCounts := make([]int, nBones)
	totalVerts := 0
	totalInfl := 0
	actualMaxInfl := 0
	zeroWeightVerts := 0
	maxNormErr := 0.0

	for _, sp := range spans {
		p := &sp.d.Parts[sp.pi]
		ps := &scenemodel.PartSkin{
			Joints:  make([][4]uint16, sp.count),
			Weights: make([]math3d.Vec4, sp.count),
		}
		for v := range sp.count {
			g := vertToGroup[sp.start+v]
			j4 := groupJ4[g]
			w4 := groupW4[g]
			ps.Joints[v] = j4
			ps.Weights[v] = w4

			totalVerts++
			infl := groupInflCount[g]
			totalInfl += infl
			if infl > actualMaxInfl {
				actualMaxInfl = infl
			}
			ws := [4]float32{w4.X, w4.Y, w4.Z, w4.W}
			sum := float64(ws[0]) + float64(ws[1]) + float64(ws[2]) + float64(ws[3])
			if sum <= 0 {
				zeroWeightVerts++
			}
			if err := math.Abs(sum - 1.0); err > maxNormErr {
				maxNormErr = err
			}
			for k := range 4 {
				if ws[k] > 0 && int(j4[k]) < nBones {
					boneVertCounts[j4[k]]++
				}
			}
		}
		p.Skin = ps
		p.LODs = nil
	}

	boneReports := make([]SkinBindBoneReport, nBones)
	for i, bn := range bones {
		parentName := ""
		if bn.parent >= 0 && bn.parent < nBones {
			parentName = bones[bn.parent].name
		}
		boneReports[i] = SkinBindBoneReport{
			Name:     bn.name,
			Parent:   parentName,
			Head:     roundVec3_6(bn.head),
			Tail:     roundVec3_6(bn.tail),
			Vertices: boneVertCounts[i],
		}
	}

	avgInfl := 0.0
	if totalVerts > 0 {
		avgInfl = float64(totalInfl) / float64(totalVerts)
	}

	rep = SkinBindReport{
		Skeleton:           skelKind,
		Method:             method,
		BoneCount:          nBones,
		VertexCount:        totalVerts,
		AvgInfluences:      math.Round(avgInfl*10000) / 10000,
		MaxInfluences:      actualMaxInfl,
		ZeroWeightVertices: zeroWeightVerts,
		WeightNormMaxError: maxNormErr,
		SmoothIters:        smoothIters,
		Falloff:            falloff,
		NoVisibleBone:      noVisible,
		Bones:              boneReports,
	}
	return rep, nil
}

// fitHumanoidSkeleton proportions the 19 standard humanoid bones to the mesh bounding box
// (standing along +Y, facing +Z, character left +X, character right -X), adapting arm
// elevation and leg lateral spacing to the actual mesh vertex distribution.
func fitHumanoidSkeleton(positions [][3]float64, minP, maxP [3]float64) []skinBindBone {
	cx := 0.5 * (minP[0] + maxP[0])
	cz := 0.5 * (minP[2] + maxP[2])
	h := maxP[1] - minP[1]
	w := maxP[0] - minP[0]
	d := maxP[2] - minP[2]
	if h < 1e-4 {
		h = 1.0
	}
	if w < 1e-4 {
		w = h * 0.5
	}
	if d < 1e-4 {
		d = h * 0.2
	}
	halfW := 0.5 * w
	yAt := func(frac float64) float64 { return minP[1] + frac*h }

	// Adapt leg X offset to actual lower-body vertices so bones sit inside the left/right legs.
	hipX := math.Min(halfW*0.22, h*0.095)
	var leftLegXSum, rightLegXSum float64
	var leftLegN, rightLegN int
	legYLo, legYHi := yAt(0.05), yAt(0.45)
	for _, p := range positions {
		if p[1] < legYLo || p[1] > legYHi {
			continue
		}
		dx := p[0] - cx
		if dx > 1e-4 {
			leftLegXSum += dx
			leftLegN++
		} else if dx < -1e-4 {
			rightLegXSum += -dx
			rightLegN++
		}
	}
	if leftLegN > 0 && rightLegN > 0 {
		meanLegX := 0.5 * (leftLegXSum/float64(leftLegN) + rightLegXSum/float64(rightLegN))
		if meanLegX > h*0.02 && meanLegX < halfW*0.65 {
			hipX = meanLegX
		}
	}
	if hipX < h*0.02 {
		hipX = math.Max(halfW*0.20, h*0.04)
	}

	// Adapt arm elevation for T-pose vs A-pose meshes using outer-arm vertices.
	shoulderY := yAt(0.80)
	elbowY := yAt(0.79)
	wristY := yAt(0.78)
	var midArmYSum, outerArmYSum float64
	var midArmN, outerArmN int
	armYLo, armYHi := yAt(0.35), yAt(0.88)
	for _, p := range positions {
		if p[1] < armYLo || p[1] > armYHi {
			continue
		}
		ax := math.Abs(p[0] - cx)
		if ax >= halfW*0.45 && ax < halfW*0.75 {
			midArmYSum += p[1]
			midArmN++
		} else if ax >= halfW*0.75 {
			outerArmYSum += p[1]
			outerArmN++
		}
	}
	if midArmN > 0 {
		elbowY = clampFloat(midArmYSum/float64(midArmN), yAt(0.45), yAt(0.84))
	}
	if outerArmN > 0 {
		wristY = clampFloat(outerArmYSum/float64(outerArmN), yAt(0.38), yAt(0.84))
	}

	shoulderX := math.Min(halfW*0.14, h*0.06)
	upperArmX := math.Min(halfW*0.30, math.Max(hipX*1.35, h*0.11))
	lowerArmX := math.Max(upperArmX+0.35*(halfW-upperArmX), halfW*0.58)
	handX := math.Max(lowerArmX+0.55*(halfW-lowerArmX), halfW*0.84)
	handTipX := halfW * 0.98

	hipsP := [3]float64{cx, yAt(0.52), cz}
	spineP := [3]float64{cx, yAt(0.60), cz}
	chestP := [3]float64{cx, yAt(0.70), cz}
	neckP := [3]float64{cx, yAt(0.82), cz}
	headP := [3]float64{cx, yAt(0.87), cz}
	headTopP := [3]float64{cx, yAt(0.99), cz}

	lShoulderP := [3]float64{cx + shoulderX, yAt(0.79), cz}
	lUpperArmP := [3]float64{cx + upperArmX, shoulderY, cz}
	lLowerArmP := [3]float64{cx + lowerArmX, elbowY, cz}
	lHandP := [3]float64{cx + handX, wristY, cz}
	lHandTipP := [3]float64{cx + handTipX, wristY, cz}

	rShoulderP := [3]float64{cx - shoulderX, yAt(0.79), cz}
	rUpperArmP := [3]float64{cx - upperArmX, shoulderY, cz}
	rLowerArmP := [3]float64{cx - lowerArmX, elbowY, cz}
	rHandP := [3]float64{cx - handX, wristY, cz}
	rHandTipP := [3]float64{cx - handTipX, wristY, cz}

	footForward := math.Min(d*0.22, h*0.07)
	lUpperLegP := [3]float64{cx + hipX, yAt(0.50), cz}
	lLowerLegP := [3]float64{cx + hipX, yAt(0.28), cz}
	lFootP := [3]float64{cx + hipX, yAt(0.06), cz}
	lToeP := [3]float64{cx + hipX, yAt(0.02), cz + footForward}

	rUpperLegP := [3]float64{cx - hipX, yAt(0.50), cz}
	rLowerLegP := [3]float64{cx - hipX, yAt(0.28), cz}
	rFootP := [3]float64{cx - hipX, yAt(0.06), cz}
	rToeP := [3]float64{cx - hipX, yAt(0.02), cz + footForward}

	// Indices match SkinBindHumanoidBones order (19 bones).
	return []skinBindBone{
		{name: "Hips", parent: -1, head: hipsP, tail: spineP},                  // 0
		{name: "Spine", parent: 0, head: spineP, tail: chestP},                 // 1
		{name: "Chest", parent: 1, head: chestP, tail: neckP},                  // 2
		{name: "Neck", parent: 2, head: neckP, tail: headP},                    // 3
		{name: "Head", parent: 3, head: headP, tail: headTopP},                 // 4
		{name: "LeftShoulder", parent: 2, head: lShoulderP, tail: lUpperArmP},  // 5
		{name: "LeftUpperArm", parent: 5, head: lUpperArmP, tail: lLowerArmP},  // 6
		{name: "LeftLowerArm", parent: 6, head: lLowerArmP, tail: lHandP},      // 7
		{name: "LeftHand", parent: 7, head: lHandP, tail: lHandTipP},           // 8
		{name: "RightShoulder", parent: 2, head: rShoulderP, tail: rUpperArmP}, // 9
		{name: "RightUpperArm", parent: 9, head: rUpperArmP, tail: rLowerArmP}, // 10
		{name: "RightLowerArm", parent: 10, head: rLowerArmP, tail: rHandP},    // 11
		{name: "RightHand", parent: 11, head: rHandP, tail: rHandTipP},         // 12
		{name: "LeftUpperLeg", parent: 0, head: lUpperLegP, tail: lLowerLegP},  // 13
		{name: "LeftLowerLeg", parent: 13, head: lLowerLegP, tail: lFootP},     // 14
		{name: "LeftFoot", parent: 14, head: lFootP, tail: lToeP},              // 15
		{name: "RightUpperLeg", parent: 0, head: rUpperLegP, tail: rLowerLegP}, // 16
		{name: "RightLowerLeg", parent: 16, head: rLowerLegP, tail: rFootP},    // 17
		{name: "RightFoot", parent: 17, head: rFootP, tail: rToeP},             // 18
	}
}

// fitSpineSkeleton fits a sequential N-bone chain along the mesh's longest bounding-box axis.
func fitSpineSkeleton(minP, maxP [3]float64, count int) []skinBindBone {
	ext := [3]float64{maxP[0] - minP[0], maxP[1] - minP[1], maxP[2] - minP[2]}
	// Deterministic tie-break: Y > Z > X.
	axis := 1
	if ext[2] > ext[axis] {
		axis = 2
	}
	if ext[0] > ext[axis] {
		axis = 0
	}
	center := [3]float64{
		0.5 * (minP[0] + maxP[0]),
		0.5 * (minP[1] + maxP[1]),
		0.5 * (minP[2] + maxP[2]),
	}
	lo := minP[axis]
	span := ext[axis]
	if span < 1e-4 {
		span = 1.0
	}

	bones := make([]skinBindBone, count)
	for i := range count {
		t0 := float64(i) / float64(count)
		t1 := float64(i+1) / float64(count)
		head := center
		tail := center
		head[axis] = lo + t0*span
		tail[axis] = lo + t1*span
		parent := i - 1
		bones[i] = skinBindBone{
			name:   fmt.Sprintf("Bone_%d", i),
			parent: parent,
			head:   head,
			tail:   tail,
		}
	}
	return bones
}

// extractRigSkeleton copies the joint hierarchy, rest transforms and segment endpoints
// from an external rigged scene's primary skin.
func extractRigSkeleton(src *scenemodel.Built, fallbackDiag float64) ([]skinBindBone, error) {
	if src == nil {
		return nil, errors.New("nil rig source")
	}
	var srcSkin *scenemodel.Skin
	for _, d := range src.Drawables {
		if d != nil && d.Skin != nil && len(d.Skin.Joints) > 0 {
			srcSkin = d.Skin
			break
		}
	}
	if srcSkin == nil && len(src.Skins) > 0 && len(src.Skins[0].Joints) > 0 {
		srcSkin = src.Skins[0]
	}
	if srcSkin == nil || len(srcSkin.Joints) == 0 {
		return nil, errors.New("rig source model has no skeleton skin")
	}

	n := len(srcSkin.Joints)
	nodeToIdx := make(map[*scene3d.Node]int, n)
	for i, j := range srcSkin.Joints {
		if j == nil {
			return nil, fmt.Errorf("rig source joint %d is nil", i)
		}
		nodeToIdx[j] = i
	}

	bones := make([]skinBindBone, n)
	children := make([][]int, n)
	for i, j := range srcSkin.Joints {
		name := j.Name
		if name == "" {
			name = fmt.Sprintf("Joint_%d", i)
		}
		parentIdx := -1
		if p := j.Parent(); p != nil {
			if pi, ok := nodeToIdx[p]; ok {
				parentIdx = pi
				children[pi] = append(children[pi], i)
			}
		}
		wm := j.WorldMatrix()
		hp := wm.TransformPoint(math3d.Vec3{})
		head := [3]float64{float64(hp.X), float64(hp.Y), float64(hp.Z)}

		// Preserve exact local TRS when directly parented to another joint in the skin;
		// for root joints compute TRS from world matrix so rest world pose matches src.
		localPos, localRot, localScale := j.Local.Pos, j.Local.Rot, j.Local.Scale
		if parentIdx < 0 && j.Parent() != nil {
			localPos, localRot, localScale = decomposeMat4TRS(wm)
		}
		if localRot.LenSq() < 1e-12 {
			localRot = math3d.QuatIdentity()
		} else {
			localRot = localRot.Norm()
		}
		if localScale == (math3d.Vec3{}) {
			localScale = math3d.Vec3{X: 1, Y: 1, Z: 1}
		}

		bones[i] = skinBindBone{
			name:       name,
			parent:     parentIdx,
			head:       head,
			hasLocal:   true,
			localPos:   localPos,
			localRot:   localRot,
			localScale: localScale,
		}
	}

	// Derive bone segment tails from child joint heads, or extrapolate for leaf joints.
	leafLen := math.Max(fallbackDiag*0.04, 0.03)
	for i := range bones {
		ch := children[i]
		if len(ch) > 0 {
			var sum [3]float64
			for _, ci := range ch {
				sum[0] += bones[ci].head[0]
				sum[1] += bones[ci].head[1]
				sum[2] += bones[ci].head[2]
			}
			inv := 1.0 / float64(len(ch))
			bones[i].tail = [3]float64{sum[0] * inv, sum[1] * inv, sum[2] * inv}
			continue
		}
		if p := bones[i].parent; p >= 0 {
			dir := subVec3(bones[i].head, bones[p].head)
			l := lenVec3(dir)
			if l > 1e-5 {
				scale := 0.5
				bones[i].tail = [3]float64{
					bones[i].head[0] + dir[0]*scale,
					bones[i].head[1] + dir[1]*scale,
					bones[i].head[2] + dir[2]*scale,
				}
				continue
			}
		}
		bones[i].tail = [3]float64{bones[i].head[0], bones[i].head[1] + leafLen, bones[i].head[2]}
	}
	return bones, nil
}

// buildSkinBindGraph welds coincident vertices into topological groups and builds
// a deterministic, inverse-edge-length-weighted adjacency graph from triangle edges.
func buildSkinBindGraph(positions [][3]float64, triangles [][3]int, weldTol float64) ([]int, [][3]float64, [][]int, [][]float64) {
	invTol := 1.0 / weldTol
	cellToGroup := make(map[[3]int64]int, len(positions))
	vertToGroup := make([]int, len(positions))
	var groupSums [][3]float64
	var groupCounts []int

	for i, p := range positions {
		key := [3]int64{
			int64(math.Round(p[0] * invTol)),
			int64(math.Round(p[1] * invTol)),
			int64(math.Round(p[2] * invTol)),
		}
		g, ok := cellToGroup[key]
		if !ok {
			g = len(groupSums)
			cellToGroup[key] = g
			groupSums = append(groupSums, [3]float64{})
			groupCounts = append(groupCounts, 0)
		}
		vertToGroup[i] = g
		groupSums[g][0] += p[0]
		groupSums[g][1] += p[1]
		groupSums[g][2] += p[2]
		groupCounts[g]++
	}

	nGroups := len(groupSums)
	groupPos := make([][3]float64, nGroups)
	for g := range nGroups {
		inv := 1.0 / float64(groupCounts[g])
		groupPos[g] = [3]float64{groupSums[g][0] * inv, groupSums[g][1] * inv, groupSums[g][2] * inv}
	}

	adjSets := make([]map[int]struct{}, nGroups)
	addEdge := func(a, b int) {
		if a == b {
			return
		}
		if adjSets[a] == nil {
			adjSets[a] = make(map[int]struct{}, 6)
		}
		if adjSets[b] == nil {
			adjSets[b] = make(map[int]struct{}, 6)
		}
		adjSets[a][b] = struct{}{}
		adjSets[b][a] = struct{}{}
	}
	for _, tri := range triangles {
		g0, g1, g2 := vertToGroup[tri[0]], vertToGroup[tri[1]], vertToGroup[tri[2]]
		addEdge(g0, g1)
		addEdge(g1, g2)
		addEdge(g2, g0)
	}

	adj := make([][]int, nGroups)
	adjWeights := make([][]float64, nGroups)
	for g := range nGroups {
		if len(adjSets[g]) == 0 {
			continue
		}
		nbs := make([]int, 0, len(adjSets[g]))
		for nb := range adjSets[g] {
			nbs = append(nbs, nb)
		}
		slices.Sort(nbs)
		adj[g] = nbs

		ws := make([]float64, len(nbs))
		wSum := 0.0
		pg := groupPos[g]
		for k, nb := range nbs {
			d := lenVec3(subVec3(pg, groupPos[nb]))
			w := 1.0 / (d + weldTol)
			ws[k] = w
			wSum += w
		}
		invSum := 1.0 / wSum
		for k := range ws {
			ws[k] *= invSum
		}
		adjWeights[g] = ws
	}

	return vertToGroup, groupPos, adj, adjWeights
}

// solveDistanceWeights computes smooth inverse-distance weights 1/(d+eps)^falloff.
func solveDistanceWeights(dists [][]float64, falloff, diag float64) [][]float64 {
	nGroups := len(dists)
	nBones := len(dists[0])
	eps := math.Max(1e-4*diag, 1e-5)
	weights := make([][]float64, nGroups)
	for g := range nGroups {
		row := make([]float64, nBones)
		sum := 0.0
		for b := range nBones {
			w := 1.0 / math.Pow(dists[g][b]+eps, falloff)
			row[b] = w
			sum += w
		}
		if sum > 0 {
			inv := 1.0 / sum
			for b := range nBones {
				row[b] *= inv
			}
		} else {
			row[0] = 1.0
		}
		weights[g] = row
	}
	return weights
}

// solveHeatDiffusionWeights initializes nearest-bone heat sources on each topological
// vertex and diffuses them strictly across mesh-graph edges via damped Laplacian
// relaxation so weights flow smoothly along connected geometry without bleeding across
// narrow air gaps (e.g. between left and right legs).
func solveHeatDiffusionWeights(dists [][]float64, adj [][]int, adjWeights [][]float64, smoothIters int, falloff float64) [][]float64 {
	nGroups := len(dists)
	nBones := len(dists[0])

	// Heat source P: assign 1.0 to the nearest bone(s) per topological vertex.
	source := make([][]float64, nGroups)
	cur := make([][]float64, nGroups)
	for g := range nGroups {
		dMin := dists[g][0]
		for b := 1; b < nBones; b++ {
			if dists[g][b] < dMin {
				dMin = dists[g][b]
			}
		}
		tieTol := math.Max(1e-6, dMin*1e-5)
		p := make([]float64, nBones)
		ties := 0
		for b := range nBones {
			if dists[g][b] <= dMin+tieTol {
				p[b] = 1.0
				ties++
			}
		}
		if ties > 1 {
			inv := 1.0 / float64(ties)
			for b := range nBones {
				p[b] *= inv
			}
		}
		source[g] = p
		c := make([]float64, nBones)
		copy(c, p)
		cur[g] = c
	}

	if smoothIters <= 0 {
		return cur
	}

	// Higher falloff anchors heat closer to the nearest bone; lower falloff widens transitions.
	alpha := clampFloat(1.0/(1.0+0.12*falloff), 0.30, 0.88)
	oneMinusAlpha := 1.0 - alpha

	next := make([][]float64, nGroups)
	for g := range nGroups {
		next[g] = make([]float64, nBones)
	}

	for range smoothIters {
		for g := range nGroups {
			nbs := adj[g]
			dst := next[g]
			if len(nbs) == 0 {
				copy(dst, cur[g])
				continue
			}
			src := source[g]
			for b := range nBones {
				dst[b] = oneMinusAlpha * src[b]
			}
			ws := adjWeights[g]
			for k, nb := range nbs {
				scale := alpha * ws[k]
				nbRow := cur[nb]
				for b := range nBones {
					if nbRow[b] != 0 {
						dst[b] += scale * nbRow[b]
					}
				}
			}
		}
		cur, next = next, cur
	}
	return cur
}

// packSkinBindWeights prunes tiny weights (< 1e-4), enforces maxInfluences (1-4),
// and normalizes float32 weights to sum strictly to 1.0.
func packSkinBindWeights(row []float64, maxInfluences int) ([4]uint16, math3d.Vec4, int) {
	if len(row) == 0 {
		return [4]uint16{0, 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}

	// Track strongest bone as fallback in case all weights are below prune threshold.
	bestBone := 0
	bestWeight := row[0]
	var cands []skinBindInfluence
	for b, w := range row {
		if w > bestWeight {
			bestWeight = w
			bestBone = b
		}
		if w >= skinBindWeightPruneEps && !math.IsNaN(w) && !math.IsInf(w, 0) {
			cands = append(cands, skinBindInfluence{bone: b, weight: w})
		}
	}
	if len(cands) == 0 {
		return [4]uint16{uint16(bestBone), 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}

	slices.SortFunc(cands, func(a, b skinBindInfluence) int {
		if a.weight > b.weight {
			return -1
		}
		if a.weight < b.weight {
			return 1
		}
		return cmp.Compare(a.bone, b.bone)
	})
	if len(cands) > maxInfluences {
		cands = cands[:maxInfluences]
	}

	sum := 0.0
	for _, c := range cands {
		sum += c.weight
	}
	if sum <= 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return [4]uint16{uint16(bestBone), 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}

	var j4 [4]uint16
	var w4 [4]float32
	var sum32 float32
	n := 0
	for _, c := range cands {
		wf := float32(c.weight / sum)
		if wf <= 0 {
			continue
		}
		j4[n] = uint16(c.bone)
		w4[n] = wf
		sum32 += wf
		n++
	}
	if n == 0 {
		return [4]uint16{uint16(bestBone), 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}
	// Adjust the dominant influence so float32 sum is strictly 1.0000.
	w4[0] += 1.0 - sum32
	return j4, math3d.Vec4{X: w4[0], Y: w4[1], Z: w4[2], W: w4[3]}, n
}

func skinBindNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func skinBindBakeWorldTransforms(draws []*scenemodel.Drawable) error {
	ident := math3d.Mat4Identity()
	origWMs := make([]math3d.Mat4, len(draws))
	for i, d := range draws {
		origWMs[i] = d.Node.WorldMatrix()
	}
	for i, d := range draws {
		wm := origWMs[i]
		if wm == ident {
			continue
		}
		nMat, hasNMat := skinBindNormalMatrix3(wm)
		flip := skinBindMat3Det(wm) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := cloneRenderMesh(p.Mesh)
			for vi, pos := range m.Positions {
				m.Positions[vi] = wm.TransformPoint(pos)
			}
			if hasNMat {
				for vi, n := range m.Normals {
					wn := skinBindMulMat3Vec3(nMat, n)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					}
					m.Normals[vi] = wn
				}
			}
			for vi, tg := range m.Tangents {
				wt := skinBindMulUpper3Vec3(wm, math3d.Vec3{X: tg.X, Y: tg.Y, Z: tg.Z})
				if wt.LenSq() > 1e-12 {
					wt = wt.Norm()
				}
				m.Tangents[vi] = math3d.Vec4{X: wt.X, Y: wt.Y, Z: wt.Z, W: tg.W}
			}
			if flip {
				if len(m.Indices) >= 3 {
					for t := 0; t+2 < len(m.Indices); t += 3 {
						m.Indices[t+1], m.Indices[t+2] = m.Indices[t+2], m.Indices[t+1]
					}
				} else {
					for t := 0; t+2 < len(m.Positions); t += 3 {
						m.Positions[t+1], m.Positions[t+2] = m.Positions[t+2], m.Positions[t+1]
						if t+2 < len(m.Normals) {
							m.Normals[t+1], m.Normals[t+2] = m.Normals[t+2], m.Normals[t+1]
						}
						if t+2 < len(m.UVs) {
							m.UVs[t+1], m.UVs[t+2] = m.UVs[t+2], m.UVs[t+1]
						}
					}
				}
			}
			p.Mesh = m
		}
	}
	reset := map[*scene3d.Node]bool{}
	for _, d := range draws {
		for cur := d.Node; cur != nil; cur = cur.Parent() {
			reset[cur] = true
		}
	}
	// The other nodes below those, such as sockets and cameras, stay where they are.
	kept := map[*scene3d.Node]math3d.Mat4{}
	for n := range reset {
		for _, c := range n.Children() {
			if !reset[c] {
				kept[c] = c.WorldMatrix()
			}
		}
	}
	for n := range reset {
		n.SetLocal(math3d.TransformIdentity())
	}
	for n, world := range kept {
		at := n.Local
		if pos, rot, scale, ok := world.Decompose(); ok {
			at = math3d.Transform{Pos: pos, Rot: rot, Scale: scale}
		} else {
			at.Pos = world.TransformPoint(math3d.Vec3{})
		}
		n.SetLocal(at)
	}
	return nil
}

func cloneRenderMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if m.Positions != nil {
		out.Positions = slices.Clone(m.Positions)
	}
	if m.Normals != nil {
		out.Normals = slices.Clone(m.Normals)
	}
	if m.UVs != nil {
		out.UVs = slices.Clone(m.UVs)
	}
	if m.UV2s != nil {
		out.UV2s = slices.Clone(m.UV2s)
	}
	if m.Tangents != nil {
		out.Tangents = slices.Clone(m.Tangents)
	}
	if m.Indices != nil {
		out.Indices = slices.Clone(m.Indices)
		out.Faces = slices.Clone(m.Faces)
	}
	return out
}

func skinBindMat3Det(m math3d.Mat4) float64 {
	a, b, c := float64(m[0]), float64(m[4]), float64(m[8])
	d, e, f := float64(m[1]), float64(m[5]), float64(m[9])
	g, h, i := float64(m[2]), float64(m[6]), float64(m[10])
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func skinBindNormalMatrix3(m math3d.Mat4) ([9]float64, bool) {
	a, b, c := float64(m[0]), float64(m[4]), float64(m[8])
	d, e, f := float64(m[1]), float64(m[5]), float64(m[9])
	g, h, i := float64(m[2]), float64(m[6]), float64(m[10])
	det := a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
	if math.Abs(det) < 1e-12 {
		return [9]float64{}, false
	}
	invDet := 1.0 / det
	// Inverse-transpose of upper-left 3x3, stored row-major.
	return [9]float64{
		(e*i - f*h) * invDet, (f*g - d*i) * invDet, (d*h - e*g) * invDet,
		(c*h - b*i) * invDet, (a*i - c*g) * invDet, (b*g - a*h) * invDet,
		(b*f - c*e) * invDet, (c*d - a*f) * invDet, (a*e - b*d) * invDet,
	}, true
}

func skinBindMulMat3Vec3(m [9]float64, v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return math3d.Vec3{
		X: float32(m[0]*x + m[1]*y + m[2]*z),
		Y: float32(m[3]*x + m[4]*y + m[5]*z),
		Z: float32(m[6]*x + m[7]*y + m[8]*z),
	}
}

func skinBindMulUpper3Vec3(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return math3d.Vec3{
		X: float32(float64(m[0])*x + float64(m[4])*y + float64(m[8])*z),
		Y: float32(float64(m[1])*x + float64(m[5])*y + float64(m[9])*z),
		Z: float32(float64(m[2])*x + float64(m[6])*y + float64(m[10])*z),
	}
}

func decomposeMat4TRS(m math3d.Mat4) (math3d.Vec3, math3d.Quat, math3d.Vec3) {
	pos := math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}
	c0 := math3d.Vec3{X: m[0], Y: m[1], Z: m[2]}
	c1 := math3d.Vec3{X: m[4], Y: m[5], Z: m[6]}
	c2 := math3d.Vec3{X: m[8], Y: m[9], Z: m[10]}
	sx, sy, sz := c0.Len(), c1.Len(), c2.Len()
	if skinBindMat3Det(m) < 0 {
		sx = -sx
	}
	scale := math3d.Vec3{X: sx, Y: sy, Z: sz}
	if sx != 0 {
		c0 = c0.Scale(1 / sx)
	}
	if sy != 0 {
		c1 = c1.Scale(1 / sy)
	}
	if sz != 0 {
		c2 = c2.Scale(1 / sz)
	}
	rot := quatFromBasis(c0, c1, c2)
	return pos, rot, scale
}

func quatFromBasis(c0, c1, c2 math3d.Vec3) math3d.Quat {
	m00, m01, m02 := float64(c0.X), float64(c1.X), float64(c2.X)
	m10, m11, m12 := float64(c0.Y), float64(c1.Y), float64(c2.Y)
	m20, m21, m22 := float64(c0.Z), float64(c1.Z), float64(c2.Z)
	trace := m00 + m11 + m22
	var w, x, y, z float64
	switch {
	case trace > 0:
		s := math.Sqrt(trace+1.0) * 2
		w = 0.25 * s
		x = (m21 - m12) / s
		y = (m02 - m20) / s
		z = (m10 - m01) / s
	case m00 > m11 && m00 > m22:
		s := math.Sqrt(1.0+m00-m11-m22) * 2
		w = (m21 - m12) / s
		x = 0.25 * s
		y = (m01 + m10) / s
		z = (m02 + m20) / s
	case m11 > m22:
		s := math.Sqrt(1.0+m11-m00-m22) * 2
		w = (m02 - m20) / s
		x = (m01 + m10) / s
		y = 0.25 * s
		z = (m12 + m21) / s
	default:
		s := math.Sqrt(1.0+m22-m00-m11) * 2
		w = (m10 - m01) / s
		x = (m02 + m20) / s
		y = (m12 + m21) / s
		z = 0.25 * s
	}
	return math3d.Quat{X: float32(x), Y: float32(y), Z: float32(z), W: float32(w)}.Norm()
}

func pointToSegmentDist3(p, a, b [3]float64) float64 {
	ab := subVec3(b, a)
	ap := subVec3(p, a)
	abLenSq := ab[0]*ab[0] + ab[1]*ab[1] + ab[2]*ab[2]
	if abLenSq <= 1e-18 {
		return lenVec3(ap)
	}
	t := (ap[0]*ab[0] + ap[1]*ab[1] + ap[2]*ab[2]) / abLenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	closest := [3]float64{a[0] + t*ab[0], a[1] + t*ab[1], a[2] + t*ab[2]}
	return lenVec3(subVec3(p, closest))
}

func subVec3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func lenVec3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func roundVec3_6(v [3]float64) [3]float64 {
	return [3]float64{
		math.Round(v[0]*1e6) / 1e6,
		math.Round(v[1]*1e6) / 1e6,
		math.Round(v[2]*1e6) / 1e6,
	}
}
