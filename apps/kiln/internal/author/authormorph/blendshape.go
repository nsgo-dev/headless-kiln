package authormorph

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultBlendShapeScale is the default delta multiplier used when packing morph targets.
	DefaultBlendShapeScale = 1.0

	bshapeDeltaEps = 1e-9
	bshapeNormEps  = 1e-12
)

// BlendShapeMode identifies the operation performed by a blendshape call.
type BlendShapeMode string

const (
	BlendShapeModePack BlendShapeMode = "pack"
	BlendShapeModeList BlendShapeMode = "list"
	BlendShapeModeBake BlendShapeMode = "bake"
)

// BlendShapeInput pairs a morph target name with a loaded variant scene for packing.
type BlendShapeInput struct {
	Name  string
	Built *scenemodel.Built
}

// BlendShapeWeight pairs a morph target name with a scalar bake weight.
type BlendShapeWeight struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

// BlendShapePackOptions configures PackBlendShapes.
type BlendShapePackOptions struct {
	// IncludeNormals stores NORMAL deltas alongside POSITION deltas when both meshes have normals (default true when IncludeNormalsSet is false).
	IncludeNormals    bool
	IncludeNormalsSet bool
	// KeepExisting preserves morph targets already present on the base scene (default true when KeepExistingSet is false).
	KeepExisting    bool
	KeepExistingSet bool
	// Scale multiplies packed POSITION and NORMAL deltas (default 1.0 when ScaleSet is false and Scale == 0).
	Scale    float64
	ScaleSet bool
}

// BlendShapeBakeOptions configures BakeBlendShapes.
type BlendShapeBakeOptions struct {
	// StripTargets removes all morph targets after baking (default true when StripTargetsSet is false).
	StripTargets    bool
	StripTargetsSet bool
}

// BlendShapeTarget summarizes one morph target across a model's meshes.
type BlendShapeTarget struct {
	Index          int     `json:"index"`
	Name           string  `json:"name"`
	DefaultWeight  float64 `json:"defaultWeight"`
	MaxDelta       float64 `json:"maxDelta"`
	ActiveVertices int     `json:"activeVertices"`
}

// BlendShapeReport summarizes a blendshape pack, list, or bake operation.
type BlendShapeReport struct {
	Mode         BlendShapeMode     `json:"mode"`
	Meshes       int                `json:"meshes"`
	TargetsTotal int                `json:"targetsTotal"`
	TargetsAdded int                `json:"targetsAdded"`
	Targets      []BlendShapeTarget `json:"targets"`
}

// ParseBlendShapeAddSpec parses a "name=path.glb" flag value for packing a named shape variant.
func ParseBlendShapeAddSpec(spec string) (string, string, error) {
	name, path, ok := strings.Cut(spec, "=")
	if !ok {
		return "", "", fmt.Errorf("want name=path.glb, got %q", spec)
	}
	name = strings.TrimSpace(name)
	path = strings.TrimSpace(path)
	if name == "" {
		return "", "", fmt.Errorf("empty target name in %q", spec)
	}
	if path == "" {
		return "", "", fmt.Errorf("empty variant path for target %q", name)
	}
	return name, path, nil
}

// BlendShapeNameFromPath derives a morph target name from a variant file path.
func BlendShapeNameFromPath(path string) string {
	base := filepath.Base(strings.TrimSpace(path))
	ext := filepath.Ext(base)
	return strings.TrimSpace(strings.TrimSuffix(base, ext))
}

// ParseBlendShapeBakeWeights parses comma-separated "name=weight" pairs (e.g. "damaged=0.75,bent=0.5").
func ParseBlendShapeBakeWeights(spec string) ([]BlendShapeWeight, error) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return nil, fmt.Errorf("bake weights must not be empty (want name=weight,...)")
	}
	rawParts := strings.Split(trimmed, ",")
	out := make([]BlendShapeWeight, 0, len(rawParts))
	seen := make(map[string]bool, len(rawParts))
	for _, raw := range rawParts {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			return nil, fmt.Errorf("empty entry in bake weights %q", spec)
		}
		name, valStr, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("want name=weight, got %q", entry)
		}
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("empty target name in %q", entry)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate target %q in bake weights", name)
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(valStr), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid weight %q for target %q", valStr, name)
		}
		seen[name] = true
		out = append(out, BlendShapeWeight{Name: name, Weight: v})
	}
	return out, nil
}

// PackBlendShapes computes exact per-vertex POSITION (and optional NORMAL) deltas between base and each variant scene and appends them as named glTF morph targets on base.
func PackBlendShapes(base *scenemodel.Built, shapes []BlendShapeInput, opts BlendShapePackOptions) (BlendShapeReport, error) {
	var rep BlendShapeReport
	if base == nil {
		return rep, fmt.Errorf("blendshape: nil base scene")
	}
	if len(shapes) == 0 {
		return rep, fmt.Errorf("blendshape: at least one shape variant is required")
	}

	includeNormals, keepExisting, scale, err := bshapeNormalizePackOptions(opts)
	if err != nil {
		return rep, err
	}

	baseDraws := bshapeDrawables(base)
	if len(baseDraws) == 0 {
		return rep, fmt.Errorf("blendshape: base model has no meshes")
	}

	// Validate shape names, non-nil scenes, and exact topology parity before mutating base.
	cleanNames := make([]string, len(shapes))
	varDrawsList := make([][]*scenemodel.Drawable, len(shapes))
	seenNew := make(map[string]bool, len(shapes))
	for si, sh := range shapes {
		name := strings.TrimSpace(sh.Name)
		if name == "" {
			return rep, fmt.Errorf("blendshape: shape %d has an empty target name", si)
		}
		if seenNew[name] {
			return rep, fmt.Errorf("blendshape: duplicate shape target name %q", name)
		}
		if sh.Built == nil {
			return rep, fmt.Errorf("blendshape: shape %q has nil built scene", name)
		}
		seenNew[name] = true
		cleanNames[si] = name

		varDraws := bshapeDrawables(sh.Built)
		if err := bshapeValidateTopology(name, baseDraws, varDraws); err != nil {
			return rep, err
		}
		varDrawsList[si] = varDraws
	}

	if keepExisting {
		for di, bd := range baseDraws {
			for _, existing := range bd.MorphTargetNames() {
				if seenNew[existing] {
					return rep, fmt.Errorf("blendshape: mesh %d already has morph target %q", di, existing)
				}
			}
		}
	}

	for di, bd := range baseDraws {
		var existingNames []string
		var existingWeights []float32
		var existingByPart [][]scenemodel.MorphTarget
		if keepExisting {
			existingNames = bd.MorphTargetNames()
			existingWeights = bd.MorphWeights()
			existingByPart = make([][]scenemodel.MorphTarget, len(bd.Parts))
			for pi := range bd.Parts {
				existingByPart[pi] = bd.MorphTargets(pi)
			}
		}

		totalCount := len(existingNames) + len(shapes)
		partTargets := make([][]scenemodel.MorphTarget, len(bd.Parts))
		for pi := range bd.Parts {
			bp := &bd.Parts[pi].Mesh
			n := len(bp.Positions)
			targets := make([]scenemodel.MorphTarget, 0, totalCount)

			if keepExisting && len(existingNames) > 0 {
				if len(existingByPart[pi]) == len(existingNames) {
					targets = append(targets, existingByPart[pi]...)
				} else {
					for _, ename := range existingNames {
						targets = append(targets, scenemodel.MorphTarget{
							Name:      ename,
							Positions: make([]math3d.Vec3, n),
						})
					}
				}
			}

			for si := range shapes {
				vp := &varDrawsList[si][di].Parts[pi].Mesh
				posDeltas := make([]math3d.Vec3, n)
				for v := range n {
					dx := (float64(vp.Positions[v].X) - float64(bp.Positions[v].X)) * scale
					dy := (float64(vp.Positions[v].Y) - float64(bp.Positions[v].Y)) * scale
					dz := (float64(vp.Positions[v].Z) - float64(bp.Positions[v].Z)) * scale
					posDeltas[v] = math3d.Vec3{
						X: float32(dx),
						Y: float32(dy),
						Z: float32(dz),
					}
				}

				var normDeltas []math3d.Vec3
				if includeNormals && len(bp.Normals) == n && len(vp.Normals) == n {
					normDeltas = make([]math3d.Vec3, n)
					for v := range n {
						nx := (float64(vp.Normals[v].X) - float64(bp.Normals[v].X)) * scale
						ny := (float64(vp.Normals[v].Y) - float64(bp.Normals[v].Y)) * scale
						nz := (float64(vp.Normals[v].Z) - float64(bp.Normals[v].Z)) * scale
						normDeltas[v] = math3d.Vec3{
							X: float32(nx),
							Y: float32(ny),
							Z: float32(nz),
						}
					}
				}

				targets = append(targets, scenemodel.MorphTarget{
					Name:      cleanNames[si],
					Positions: posDeltas,
					Normals:   normDeltas,
				})
			}

			partTargets[pi] = targets
		}

		weights := make([]float32, totalCount)
		if keepExisting && len(existingWeights) > 0 {
			copy(weights, existingWeights)
		}

		if err := bshapeReplaceTargets(bd, partTargets, weights); err != nil {
			return rep, fmt.Errorf("blendshape: mesh %d: %w", di, err)
		}
	}

	targets := bshapeCollectTargets(baseDraws)
	rep = BlendShapeReport{
		Mode:         BlendShapeModePack,
		Meshes:       len(baseDraws),
		TargetsTotal: len(targets),
		TargetsAdded: len(shapes),
		Targets:      targets,
	}
	return rep, nil
}

// ListBlendShapes inspects every mesh in b and reports its morph targets, default weights, and max vertex displacements.
func ListBlendShapes(b *scenemodel.Built) (BlendShapeReport, error) {
	var rep BlendShapeReport
	if b == nil {
		return rep, fmt.Errorf("blendshape: nil built scene")
	}
	draws := bshapeDrawables(b)
	targets := bshapeCollectTargets(draws)
	rep = BlendShapeReport{
		Mode:         BlendShapeModeList,
		Meshes:       len(draws),
		TargetsTotal: len(targets),
		TargetsAdded: 0,
		Targets:      targets,
	}
	return rep, nil
}

// BakeBlendShapes evaluates the weighted sum of morph target deltas into base mesh geometry and optionally strips morph targets.
func BakeBlendShapes(b *scenemodel.Built, weights []BlendShapeWeight, opts BlendShapeBakeOptions) (BlendShapeReport, error) {
	var rep BlendShapeReport
	if b == nil {
		return rep, fmt.Errorf("blendshape: nil built scene")
	}
	if len(weights) == 0 {
		return rep, fmt.Errorf("blendshape: bake requires at least one name=weight pair")
	}

	stripTargets := true
	if opts.StripTargetsSet {
		stripTargets = opts.StripTargets
	}

	seen := make(map[string]bool, len(weights))
	for _, w := range weights {
		name := strings.TrimSpace(w.Name)
		if name == "" {
			return rep, fmt.Errorf("blendshape: bake weight has an empty target name")
		}
		if math.IsNaN(w.Weight) || math.IsInf(w.Weight, 0) {
			return rep, fmt.Errorf("blendshape: weight for %q must be finite, got %v", name, w.Weight)
		}
		if seen[name] {
			return rep, fmt.Errorf("blendshape: duplicate target %q in bake weights", name)
		}
		seen[name] = true
	}

	draws := bshapeDrawables(b)
	if len(draws) == 0 {
		return rep, fmt.Errorf("blendshape: model has no meshes")
	}

	// Verify that every requested target name exists on at least one mesh.
	found := make(map[string]bool, len(weights))
	firstIndex := make(map[string]int, len(weights))
	for _, d := range draws {
		for ti, name := range d.MorphTargetNames() {
			if seen[name] && !found[name] {
				found[name] = true
				firstIndex[name] = ti
			}
		}
	}
	for _, w := range weights {
		if !found[strings.TrimSpace(w.Name)] {
			return rep, fmt.Errorf("blendshape: morph target %q not found", w.Name)
		}
	}

	type bakedAccum struct {
		maxDelta float64
		active   int
	}
	bakedStats := make(map[string]*bakedAccum, len(weights))
	for _, w := range weights {
		bakedStats[strings.TrimSpace(w.Name)] = &bakedAccum{}
	}

	for di, d := range draws {
		names := d.MorphTargetNames()
		if len(names) == 0 {
			continue
		}
		idxByName := make(map[string]int, len(names))
		for ti, name := range names {
			idxByName[name] = ti
		}

		type activeEntry struct {
			name string
			idx  int
			w    float64
		}
		var active []activeEntry
		for _, bw := range weights {
			name := strings.TrimSpace(bw.Name)
			if idx, ok := idxByName[name]; ok {
				active = append(active, activeEntry{name: name, idx: idx, w: bw.Weight})
			}
		}

		oldWeights := d.MorphWeights()
		oldTargets := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			oldTargets[pi] = d.MorphTargets(pi)
		}

		if len(active) > 0 {
			for pi := range d.Parts {
				p := &d.Parts[pi]
				n := len(p.Mesh.Positions)
				targets := oldTargets[pi]
				if len(targets) == 0 || n == 0 {
					continue
				}

				posAcc := make([][3]float64, n)
				var nrmAcc [][3]float64
				hasNormalDelta := false

				for _, act := range active {
					if act.idx >= len(targets) {
						continue
					}
					t := targets[act.idx]
					st := bakedStats[act.name]
					for v := range n {
						if v < len(t.Positions) {
							dx := act.w * float64(t.Positions[v].X)
							dy := act.w * float64(t.Positions[v].Y)
							dz := act.w * float64(t.Positions[v].Z)
							posAcc[v][0] += dx
							posAcc[v][1] += dy
							posAcc[v][2] += dz
							dlen := math.Sqrt(dx*dx + dy*dy + dz*dz)
							if dlen > bshapeDeltaEps {
								st.active++
								if dlen > st.maxDelta {
									st.maxDelta = dlen
								}
							}
						}
					}
					if len(t.Normals) == n && act.w != 0 {
						if nrmAcc == nil {
							nrmAcc = make([][3]float64, n)
						}
						hasNormalDelta = true
						for v := range n {
							nrmAcc[v][0] += act.w * float64(t.Normals[v].X)
							nrmAcc[v][1] += act.w * float64(t.Normals[v].Y)
							nrmAcc[v][2] += act.w * float64(t.Normals[v].Z)
						}
					}
				}

				newPos := slices.Clone(p.Mesh.Positions)
				for v := range n {
					newPos[v] = math3d.Vec3{
						X: float32(float64(newPos[v].X) + posAcc[v][0]),
						Y: float32(float64(newPos[v].Y) + posAcc[v][1]),
						Z: float32(float64(newPos[v].Z) + posAcc[v][2]),
					}
				}
				p.Mesh.Positions = newPos

				if hasNormalDelta && len(p.Mesh.Normals) == n {
					newNrm := slices.Clone(p.Mesh.Normals)
					for v := range n {
						nx := float64(newNrm[v].X) + nrmAcc[v][0]
						ny := float64(newNrm[v].Y) + nrmAcc[v][1]
						nz := float64(newNrm[v].Z) + nrmAcc[v][2]
						l := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if l > bshapeNormEps {
							newNrm[v] = math3d.Vec3{
								X: float32(nx / l),
								Y: float32(ny / l),
								Z: float32(nz / l),
							}
						}
					}
					p.Mesh.Normals = newNrm
				}
			}
			bshapeUpdateLocalBounds(d)
		}

		if stripTargets {
			for pi := range d.Parts {
				if err := d.SetMorphTargets(pi, nil); err != nil {
					return rep, fmt.Errorf("blendshape: mesh %d strip targets: %w", di, err)
				}
			}
		} else if len(active) > 0 {
			if err := bshapeReplaceTargets(d, oldTargets, oldWeights); err != nil {
				return rep, fmt.Errorf("blendshape: mesh %d refresh targets: %w", di, err)
			}
		}
	}

	bakedTargets := make([]BlendShapeTarget, len(weights))
	for i, w := range weights {
		name := strings.TrimSpace(w.Name)
		st := bakedStats[name]
		bakedTargets[i] = BlendShapeTarget{
			Index:          firstIndex[name],
			Name:           name,
			DefaultWeight:  Round6(w.Weight),
			MaxDelta:       Round6(st.maxDelta),
			ActiveVertices: st.active,
		}
	}

	remaining := 0
	if !stripTargets {
		remaining = len(bshapeCollectTargets(draws))
	}

	rep = BlendShapeReport{
		Mode:         BlendShapeModeBake,
		Meshes:       len(draws),
		TargetsTotal: remaining,
		TargetsAdded: 0,
		Targets:      bakedTargets,
	}
	return rep, nil
}

func bshapeNormalizePackOptions(opts BlendShapePackOptions) (includeNormals, keepExisting bool, scale float64, err error) {
	includeNormals = true
	if opts.IncludeNormalsSet {
		includeNormals = opts.IncludeNormals
	}
	keepExisting = true
	if opts.KeepExistingSet {
		keepExisting = opts.KeepExisting
	}
	scale = opts.Scale
	if !opts.ScaleSet && scale == 0 {
		scale = DefaultBlendShapeScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return false, false, 0, fmt.Errorf("blendshape: scale must be finite, got %v", scale)
	}
	return includeNormals, keepExisting, scale, nil
}

func bshapeDrawables(b *scenemodel.Built) []*scenemodel.Drawable {
	if b == nil {
		return nil
	}
	out := make([]*scenemodel.Drawable, 0, len(b.Drawables))
	for _, d := range b.Drawables {
		if d != nil && len(d.Parts) > 0 {
			out = append(out, d)
		}
	}
	return out
}

func bshapeValidateTopology(shapeName string, baseDraws, varDraws []*scenemodel.Drawable) error {
	if len(varDraws) != len(baseDraws) {
		return fmt.Errorf("blendshape: shape %q mesh count mismatch: base has %d, shape has %d", shapeName, len(baseDraws), len(varDraws))
	}
	for di := range baseDraws {
		bd, vd := baseDraws[di], varDraws[di]
		if len(vd.Parts) != len(bd.Parts) {
			return fmt.Errorf("blendshape: shape %q mesh %d primitive count mismatch: base has %d, shape has %d", shapeName, di, len(bd.Parts), len(vd.Parts))
		}
		for pi := range bd.Parts {
			bn := len(bd.Parts[pi].Mesh.Positions)
			vn := len(vd.Parts[pi].Mesh.Positions)
			if vn != bn {
				return fmt.Errorf("blendshape: shape %q mesh %d primitive %d vertex count mismatch: base has %d, shape has %d", shapeName, di, pi, bn, vn)
			}
		}
	}
	return nil
}

func bshapeReplaceTargets(d *scenemodel.Drawable, partTargets [][]scenemodel.MorphTarget, weights []float32) error {
	for pi := range d.Parts {
		if err := d.SetMorphTargets(pi, nil); err != nil {
			return err
		}
	}
	hasAny := false
	for pi := range d.Parts {
		if pi < len(partTargets) && len(partTargets[pi]) > 0 {
			if err := d.SetMorphTargets(pi, partTargets[pi]); err != nil {
				return err
			}
			hasAny = true
		}
	}
	if hasAny && len(weights) > 0 {
		if err := d.SetMorphWeights(weights); err != nil {
			return err
		}
	}
	return nil
}

func bshapeCollectTargets(draws []*scenemodel.Drawable) []BlendShapeTarget {
	type accum struct {
		target BlendShapeTarget
	}
	byName := map[string]*accum{}
	var order []string

	for _, d := range draws {
		names := d.MorphTargetNames()
		if len(names) == 0 {
			continue
		}
		weights := d.MorphWeights()
		for pi := range d.Parts {
			targets := d.MorphTargets(pi)
			for ti, name := range names {
				acc := byName[name]
				if acc == nil {
					var w float64
					if ti < len(weights) {
						w = float64(weights[ti])
					}
					acc = &accum{
						target: BlendShapeTarget{
							Index:         len(order),
							Name:          name,
							DefaultWeight: Round6(w),
						},
					}
					byName[name] = acc
					order = append(order, name)
				}
				if ti >= len(targets) {
					continue
				}
				for _, dp := range targets[ti].Positions {
					l := math.Sqrt(float64(dp.X)*float64(dp.X) + float64(dp.Y)*float64(dp.Y) + float64(dp.Z)*float64(dp.Z))
					if l > bshapeDeltaEps {
						acc.target.ActiveVertices++
						if l > acc.target.MaxDelta {
							acc.target.MaxDelta = l
						}
					}
				}
			}
		}
	}

	out := make([]BlendShapeTarget, len(order))
	for i, name := range order {
		t := byName[name].target
		t.MaxDelta = Round6(t.MaxDelta)
		out[i] = t
	}
	return out
}

func bshapeUpdateLocalBounds(d *scenemodel.Drawable) {
	if d == nil || d.Node == nil {
		return
	}
	box := math3d.AABBEmpty()
	for pi := range d.Parts {
		pb := d.Parts[pi].Mesh.Bounds()
		if !pb.Empty() {
			box = box.Union(pb)
		}
	}
	if !box.Empty() {
		d.Node.LocalBounds = box
	}
}
