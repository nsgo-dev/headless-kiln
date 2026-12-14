package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// MorphShapeInfo summarizes one morph target across all visible drawables of a built scene.
type MorphShapeInfo struct {
	Name       string     `json:"name"`
	Vertices   int        `json:"vertices"`
	MaxDelta   float64    `json:"maxDelta"`
	DeltaMin   [3]float64 `json:"deltaMin"`
	DeltaMax   [3]float64 `json:"deltaMax"`
	HasNormals bool       `json:"hasNormals,omitempty"`
	Drawables  []string   `json:"drawables,omitempty"`
}

// ListMorphShapes inspects all morph targets on visible drawables of b, in first-seen order.
func ListMorphShapes(b *scenemodel.Built) []MorphShapeInfo {
	if b == nil {
		return nil
	}
	type accum struct {
		info      MorphShapeInfo
		hasBound  bool
		seenDraws map[string]bool
	}
	byName := map[string]*accum{}
	var order []string
	for _, d := range visibleDrawables(b) {
		names := d.MorphTargetNames()
		if len(names) == 0 {
			continue
		}
		for pi := range d.Parts {
			targets := d.MorphTargets(pi)
			for ti, name := range names {
				acc := byName[name]
				if acc == nil {
					acc = &accum{
						info:      MorphShapeInfo{Name: name},
						seenDraws: map[string]bool{},
					}
					byName[name] = acc
					order = append(order, name)
				}
				drawName := drawableLabel(d)
				if !acc.seenDraws[drawName] {
					acc.seenDraws[drawName] = true
					acc.info.Drawables = append(acc.info.Drawables, drawName)
				}
				if ti >= len(targets) {
					continue
				}
				t := targets[ti]
				if t.Normals != nil {
					for _, dn := range t.Normals {
						if dn != (math3d.Vec3{}) {
							acc.info.HasNormals = true
							break
						}
					}
				}
				for _, dp := range t.Positions {
					l := float64(dp.Len())
					if l == 0 {
						continue
					}
					acc.info.Vertices++
					if l > acc.info.MaxDelta {
						acc.info.MaxDelta = l
					}
					v := [3]float64{float64(dp.X), float64(dp.Y), float64(dp.Z)}
					if !acc.hasBound {
						acc.info.DeltaMin = v
						acc.info.DeltaMax = v
						acc.hasBound = true
					} else {
						for k := range 3 {
							acc.info.DeltaMin[k] = min(acc.info.DeltaMin[k], v[k])
							acc.info.DeltaMax[k] = max(acc.info.DeltaMax[k], v[k])
						}
					}
				}
			}
		}
	}
	out := make([]MorphShapeInfo, len(order))
	for i, name := range order {
		info := byName[name].info
		info.MaxDelta = round6(info.MaxDelta)
		for k := range 3 {
			info.DeltaMin[k] = round6(info.DeltaMin[k])
			info.DeltaMax[k] = round6(info.DeltaMax[k])
		}
		out[i] = info
	}
	return out
}

// ShapeWeight pairs a morph target name with its blend weight for MixMorphShapes.
type ShapeWeight struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

// MixShapeOptions configures MixMorphShapes.
type MixShapeOptions struct {
	// Name is the name of the new morph target to append when Bake is false.
	Name string
	// Bake applies the blended deltas directly to the base mesh instead of appending a new morph target.
	Bake bool
}

// MixShapeReport summarizes the result of MixMorphShapes.
type MixShapeReport struct {
	Name      string   `json:"name,omitempty"`
	Baked     bool     `json:"baked,omitempty"`
	Vertices  int      `json:"vertices"`
	MaxDelta  float64  `json:"maxDelta"`
	Drawables []string `json:"drawables,omitempty"`
}

// MixMorphShapes blends existing morph targets by weights into either a new named morph target or baked into the base mesh.
func MixMorphShapes(b *scenemodel.Built, weights []ShapeWeight, opts MixShapeOptions) (MixShapeReport, error) {
	var rep MixShapeReport
	rep.Name = opts.Name
	rep.Baked = opts.Bake
	if b == nil {
		return rep, fmt.Errorf("nil built scene")
	}
	if len(weights) == 0 {
		return rep, fmt.Errorf("mix requires at least one target weight")
	}
	if !opts.Bake && opts.Name == "" {
		return rep, fmt.Errorf("mix requires a target name unless baking into the base mesh")
	}
	seenW := map[string]bool{}
	for _, sw := range weights {
		if sw.Name == "" {
			return rep, fmt.Errorf("mix weight has an empty target name")
		}
		if math.IsNaN(sw.Weight) || math.IsInf(sw.Weight, 0) {
			return rep, fmt.Errorf("weight for %q must be finite", sw.Name)
		}
		if seenW[sw.Name] {
			return rep, fmt.Errorf("target %q is given twice", sw.Name)
		}
		seenW[sw.Name] = true
	}

	draws := visibleDrawables(b)
	found := map[string]bool{}
	for _, d := range draws {
		for _, n := range d.MorphTargetNames() {
			if seenW[n] {
				found[n] = true
			}
		}
	}
	for _, sw := range weights {
		if !found[sw.Name] {
			return rep, fmt.Errorf("morph target %q not found", sw.Name)
		}
	}

	for _, d := range draws {
		c := captureMorphs(d)
		if c == nil {
			continue
		}
		names := d.MorphTargetNames()
		idxByName := make(map[string]int, len(names))
		for i, n := range names {
			idxByName[n] = i
		}
		var active []struct {
			idx int
			w   float64
		}
		for _, sw := range weights {
			if idx, ok := idxByName[sw.Name]; ok {
				active = append(active, struct {
					idx int
					w   float64
				}{idx, sw.Weight})
			}
		}
		if len(active) == 0 {
			continue
		}
		if !opts.Bake && slices.Contains(names, opts.Name) {
			return rep, fmt.Errorf("%s already has a morph target named %q", drawableLabel(d), opts.Name)
		}

		addedParts := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			posAcc := make([][3]float64, n)
			var nrmAcc [][3]float64
			hasNormals := false
			for _, a := range active {
				t := c.parts[pi].targets[a.idx]
				for v := range n {
					dp := t.Positions[v]
					posAcc[v][0] += a.w * float64(dp.X)
					posAcc[v][1] += a.w * float64(dp.Y)
					posAcc[v][2] += a.w * float64(dp.Z)
				}
				if t.Normals != nil && a.w != 0 {
					if nrmAcc == nil {
						nrmAcc = make([][3]float64, n)
					}
					hasNormals = true
					for v := range n {
						dn := t.Normals[v]
						nrmAcc[v][0] += a.w * float64(dn.X)
						nrmAcc[v][1] += a.w * float64(dn.Y)
						nrmAcc[v][2] += a.w * float64(dn.Z)
					}
				}
			}
			dpOut := make([]math3d.Vec3, n)
			for v := range n {
				dpOut[v] = math3d.Vec3{
					X: float32(posAcc[v][0]),
					Y: float32(posAcc[v][1]),
					Z: float32(posAcc[v][2]),
				}
				if l := float64(dpOut[v].Len()); l > 0 {
					rep.Vertices++
					rep.MaxDelta = max(rep.MaxDelta, l)
				}
			}
			var dnOut []math3d.Vec3
			if hasNormals {
				dnOut = make([]math3d.Vec3, n)
				for v := range n {
					dnOut[v] = math3d.Vec3{
						X: float32(nrmAcc[v][0]),
						Y: float32(nrmAcc[v][1]),
						Z: float32(nrmAcc[v][2]),
					}
				}
			}
			if opts.Bake {
				newPos := slices.Clone(p.Mesh.Positions)
				for v := range n {
					newPos[v] = newPos[v].Add(dpOut[v])
				}
				if len(p.Mesh.Normals) == n {
					newNrm := slices.Clone(p.Mesh.Normals)
					if dnOut != nil {
						for v := range n {
							sum := newNrm[v].Add(dnOut[v])
							if sum.Len() > 0 {
								newNrm[v] = sum.Norm()
							}
						}
					} else if tn := turnedNormals(p.Mesh.Positions, p.Mesh.Normals, p.Mesh.Indices, dpOut); tn != nil {
						for v := range n {
							sum := newNrm[v].Add(tn[v])
							if sum.Len() > 0 {
								newNrm[v] = sum.Norm()
							}
						}
					}
					p.Mesh.Normals = newNrm
				}
				p.Mesh.Positions = newPos
			} else {
				addedParts[pi] = []scenemodel.MorphTarget{{
					Name:      opts.Name,
					Positions: dpOut,
					Normals:   dnOut,
				}}
			}
		}

		if opts.Bake {
			// Refresh Drawable's internal base mesh snapshot while preserving existing targets and weights.
			existing := make([][]scenemodel.MorphTarget, len(d.Parts))
			for pi := range d.Parts {
				existing[pi] = c.parts[pi].targets
			}
			if err := replaceMorphTargets(d, existing, c.weights); err != nil {
				return rep, err
			}
		} else {
			if err := appendMorphTargets(d, addedParts); err != nil {
				return rep, err
			}
		}
		rep.Drawables = append(rep.Drawables, drawableLabel(d))
	}

	rep.MaxDelta = round6(rep.MaxDelta)
	return rep, nil
}

// SplitShapeOptions configures SplitMorphShape.
type SplitShapeOptions struct {
	// SuffixL is appended to the source target name for the +X (left) half (default "_L").
	SuffixL string
	// SuffixR is appended to the source target name for the -X (right) half (default "_R").
	SuffixR string
	// Falloff is the half-width in metres of the smooth transition band around X=0 (0 for a hard cut).
	Falloff float64
	// Mode is the midline falloff curve: "cosine" (default) or "linear".
	Mode string
}

// SplitShapeReport summarizes the result of SplitMorphShape.
type SplitShapeReport struct {
	Source        string  `json:"source"`
	Left          string  `json:"left"`
	Right         string  `json:"right"`
	LeftVertices  int     `json:"leftVertices"`
	RightVertices int     `json:"rightVertices"`
	LeftMaxDelta  float64 `json:"leftMaxDelta"`
	RightMaxDelta float64 `json:"rightMaxDelta"`
}

// SplitMorphShape splits a morph target across X=0 into left (+X) and right (-X) targets whose weights sum to 1 everywhere.
func SplitMorphShape(b *scenemodel.Built, target string, opts SplitShapeOptions) (SplitShapeReport, error) {
	var rep SplitShapeReport
	if b == nil {
		return rep, fmt.Errorf("nil built scene")
	}
	if target == "" {
		return rep, fmt.Errorf("split requires a target name")
	}
	suffixL, suffixR := opts.SuffixL, opts.SuffixR
	if suffixL == "" {
		suffixL = "_L"
	}
	if suffixR == "" {
		suffixR = "_R"
	}
	if suffixL == suffixR {
		return rep, fmt.Errorf("left and right suffixes must differ, both are %q", suffixL)
	}
	if opts.Falloff < 0 || math.IsNaN(opts.Falloff) || math.IsInf(opts.Falloff, 0) {
		return rep, fmt.Errorf("falloff must be finite and nonnegative, got %v", opts.Falloff)
	}
	mode := opts.Mode
	if mode == "" {
		mode = "cosine"
	}
	if mode != "cosine" && mode != "linear" {
		return rep, fmt.Errorf("split mode must be cosine or linear, got %q", mode)
	}

	leftName := target + suffixL
	rightName := target + suffixR
	rep.Source, rep.Left, rep.Right = target, leftName, rightName

	draws := visibleDrawables(b)
	found := false
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range draws {
		c := captureMorphs(d)
		if c == nil {
			continue
		}
		names := d.MorphTargetNames()
		ti := slices.Index(names, target)
		if ti < 0 {
			continue
		}
		found = true
		if slices.Contains(names, leftName) {
			return rep, fmt.Errorf("%s already has a morph target named %q", drawableLabel(d), leftName)
		}
		if slices.Contains(names, rightName) {
			return rep, fmt.Errorf("%s already has a morph target named %q", drawableLabel(d), rightName)
		}

		added := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			src := c.parts[pi].targets[ti]
			n := len(p.Mesh.Positions)
			m := restVertexMatrices(d, p, jms)
			posL := make([]math3d.Vec3, n)
			posR := make([]math3d.Vec3, n)
			var nrmL, nrmR []math3d.Vec3
			if src.Normals != nil {
				nrmL = make([]math3d.Vec3, n)
				nrmR = make([]math3d.Vec3, n)
			}
			for v := range n {
				wx := float64(m(v).TransformPoint(p.Mesh.Positions[v]).X)
				wL := splitLeftWeight(wx, opts.Falloff, mode)
				wR := 1 - wL
				dp := src.Positions[v]
				if dp != (math3d.Vec3{}) {
					if wL > 0 {
						posL[v] = dp.Scale(float32(wL))
						if l := float64(posL[v].Len()); l > 0 {
							rep.LeftVertices++
							rep.LeftMaxDelta = max(rep.LeftMaxDelta, l)
						}
					}
					if wR > 0 {
						posR[v] = dp.Scale(float32(wR))
						if l := float64(posR[v].Len()); l > 0 {
							rep.RightVertices++
							rep.RightMaxDelta = max(rep.RightMaxDelta, l)
						}
					}
				}
				if src.Normals != nil {
					dn := src.Normals[v]
					if dn != (math3d.Vec3{}) {
						if wL > 0 {
							nrmL[v] = dn.Scale(float32(wL))
						}
						if wR > 0 {
							nrmR[v] = dn.Scale(float32(wR))
						}
					}
				}
			}
			added[pi] = []scenemodel.MorphTarget{
				{Name: leftName, Positions: posL, Normals: nrmL},
				{Name: rightName, Positions: posR, Normals: nrmR},
			}
		}
		if err := appendMorphTargets(d, added); err != nil {
			return rep, err
		}
	}
	if !found {
		return rep, fmt.Errorf("morph target %q not found", target)
	}
	rep.LeftMaxDelta = round6(rep.LeftMaxDelta)
	rep.RightMaxDelta = round6(rep.RightMaxDelta)
	return rep, nil
}

// splitLeftWeight returns the +X weight in [0, 1] for world X coordinate x with half-width falloff and curve mode.
func splitLeftWeight(x, falloff float64, mode string) float64 {
	if falloff == 0 {
		switch {
		case x > 0:
			return 1
		case x < 0:
			return 0
		default:
			return 0.5
		}
	}
	if x <= -falloff {
		return 0
	}
	if x >= falloff {
		return 1
	}
	t := (x + falloff) / (2 * falloff)
	if mode == "linear" {
		return t
	}
	return 0.5 - 0.5*math.Cos(math.Pi*t)
}

// MirrorShapeReport summarizes the result of MirrorMorphShape.
type MirrorShapeReport struct {
	Source       string  `json:"source"`
	Name         string  `json:"name"`
	Vertices     int     `json:"vertices"`
	MaxDelta     float64 `json:"maxDelta"`
	MaxMatchDist float64 `json:"maxMatchDist"`
}

// MirrorMorphShape reflects an existing morph target across X=0 into a new morph target outName by matching mirrored rest world positions and negating X deltas.
func MirrorMorphShape(b *scenemodel.Built, target, outName string) (MirrorShapeReport, error) {
	var rep MirrorShapeReport
	rep.Source, rep.Name = target, outName
	if b == nil {
		return rep, fmt.Errorf("nil built scene")
	}
	if target == "" {
		return rep, fmt.Errorf("mirror requires a source target name")
	}
	if outName == "" {
		return rep, fmt.Errorf("mirror requires an output target name")
	}

	draws := visibleDrawables(b)
	found := false
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range draws {
		c := captureMorphs(d)
		if c == nil {
			continue
		}
		names := d.MorphTargetNames()
		ti := slices.Index(names, target)
		if ti < 0 {
			continue
		}
		found = true
		if slices.Contains(names, outName) {
			return rep, fmt.Errorf("%s already has a morph target named %q", drawableLabel(d), outName)
		}

		added := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			src := c.parts[pi].targets[ti]
			n := len(p.Mesh.Positions)
			m := restVertexMatrices(d, p, jms)

			mats := make([]math3d.Mat4, n)
			worldPos := make([][3]float64, n)
			var worldNrm [][3]float64
			hasBaseNrm := len(p.Mesh.Normals) == n
			if hasBaseNrm {
				worldNrm = make([][3]float64, n)
			}
			for v := range n {
				mv := m(v)
				mats[v] = mv
				wp := mv.TransformPoint(p.Mesh.Positions[v])
				worldPos[v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				if hasBaseNrm {
					if wn, ok := normalToWorld(mv, p.Mesh.Normals[v]); ok {
						worldNrm[v] = [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}
					}
				}
			}

			grid := newPointGrid(worldPos, worldNrm)
			posOut := make([]math3d.Vec3, n)
			var nrmOut []math3d.Vec3
			if src.Normals != nil {
				nrmOut = make([]math3d.Vec3, n)
			}

			for v := range n {
				qPos := [3]float64{-worldPos[v][0], worldPos[v][1], worldPos[v][2]}
				var qNrm [3]float64
				if hasBaseNrm {
					qNrm = [3]float64{-worldNrm[v][0], worldNrm[v][1], worldNrm[v][2]}
				}
				u, dist := grid.nearest(qPos, qNrm, hasBaseNrm)
				if u < 0 {
					continue
				}
				if dist > rep.MaxMatchDist {
					rep.MaxMatchDist = dist
				}
				dpU := src.Positions[u]
				if dpU != (math3d.Vec3{}) {
					dwU := mats[u].Mat3().MulVec3(dpU)
					dwV := math3d.Vec3{X: -dwU.X, Y: dwU.Y, Z: dwU.Z}
					invV, ok := mats[v].Mat3().Inverse()
					if !ok {
						return rep, fmt.Errorf("part %d of %s: vertex %d has a singular rest transform", pi, drawableLabel(d), v)
					}
					dpV := invV.MulVec3(dwV)
					posOut[v] = dpV
					if l := float64(dpV.Len()); l > 0 {
						rep.Vertices++
						rep.MaxDelta = max(rep.MaxDelta, l)
					}
				}
				if src.Normals != nil {
					dnU := src.Normals[u]
					if dnU != (math3d.Vec3{}) {
						if hasBaseNrm {
							if nw, ok := normalToWorld(mats[u], p.Mesh.Normals[u].Add(dnU)); ok {
								nwMir := math3d.Vec3{X: -nw.X, Y: nw.Y, Z: nw.Z}
								nl := mats[v].Mat3().Transpose().MulVec3(nwMir).Norm()
								nb := p.Mesh.Normals[v].Norm()
								if dN := nl.Sub(nb); float64(dN.Len()) > 1e-6 {
									nrmOut[v] = dN
								}
							}
						} else {
							dwU := mats[u].Mat3().MulVec3(dnU)
							dwV := math3d.Vec3{X: -dwU.X, Y: dwU.Y, Z: dwU.Z}
							if invV, ok := mats[v].Mat3().Inverse(); ok {
								nrmOut[v] = invV.MulVec3(dwV)
							}
						}
					}
				}
			}
			added[pi] = []scenemodel.MorphTarget{{
				Name:      outName,
				Positions: posOut,
				Normals:   nrmOut,
			}}
		}
		if err := appendMorphTargets(d, added); err != nil {
			return rep, err
		}
	}
	if !found {
		return rep, fmt.Errorf("morph target %q not found", target)
	}
	rep.MaxDelta = round6(rep.MaxDelta)
	rep.MaxMatchDist = round6(rep.MaxMatchDist)
	return rep, nil
}

// PruneShapeOptions configures PruneMorphShapes.
type PruneShapeOptions struct {
	// Drop lists morph target names to remove explicitly.
	Drop []string
	// UseThreshold enables dropping targets whose max delta magnitude is <= Threshold.
	UseThreshold bool
	// Threshold is the maximum delta magnitude in metres at or below which a target is pruned.
	Threshold float64
}

// PruneShapeReport summarizes the result of PruneMorphShapes.
type PruneShapeReport struct {
	Removed []string `json:"removed,omitempty"`
	Kept    int      `json:"kept"`
}

// PruneMorphShapes removes morph targets by explicit name and/or max delta magnitude threshold.
func PruneMorphShapes(b *scenemodel.Built, opts PruneShapeOptions) (PruneShapeReport, error) {
	var rep PruneShapeReport
	if b == nil {
		return rep, fmt.Errorf("nil built scene")
	}
	if len(opts.Drop) == 0 && !opts.UseThreshold {
		return rep, fmt.Errorf("prune requires at least one of drop names or a threshold")
	}
	if opts.UseThreshold && (opts.Threshold < 0 || math.IsNaN(opts.Threshold) || math.IsInf(opts.Threshold, 0)) {
		return rep, fmt.Errorf("threshold must be finite and nonnegative, got %v", opts.Threshold)
	}
	dropSet := make(map[string]bool, len(opts.Drop))
	for _, n := range opts.Drop {
		if n == "" {
			return rep, fmt.Errorf("drop target name cannot be empty")
		}
		dropSet[n] = true
	}

	draws := visibleDrawables(b)
	foundDrop := map[string]bool{}
	for _, d := range draws {
		for _, n := range d.MorphTargetNames() {
			if dropSet[n] {
				foundDrop[n] = true
			}
		}
	}
	for _, n := range opts.Drop {
		if !foundDrop[n] {
			return rep, fmt.Errorf("morph target %q not found", n)
		}
	}

	removedSeen := map[string]bool{}
	keptSeen := map[string]bool{}
	for _, d := range draws {
		c := captureMorphs(d)
		if c == nil {
			continue
		}
		names := d.MorphTargetNames()
		keep := make([]bool, len(names))
		for ti, name := range names {
			if dropSet[name] {
				if !removedSeen[name] {
					removedSeen[name] = true
					rep.Removed = append(rep.Removed, name)
				}
				continue
			}
			if opts.UseThreshold {
				maxD := 0.0
				for pi := range d.Parts {
					for _, dp := range c.parts[pi].targets[ti].Positions {
						if l := float64(dp.Len()); l > maxD {
							maxD = l
						}
					}
				}
				if maxD <= opts.Threshold {
					if !removedSeen[name] {
						removedSeen[name] = true
						rep.Removed = append(rep.Removed, name)
					}
					continue
				}
			}
			keep[ti] = true
			keptSeen[name] = true
		}

		newByPart := make([][]scenemodel.MorphTarget, len(d.Parts))
		var newWeights []float32
		for ti, k := range keep {
			if !k {
				continue
			}
			if ti < len(c.weights) {
				newWeights = append(newWeights, c.weights[ti])
			} else {
				newWeights = append(newWeights, 0)
			}
			for pi := range d.Parts {
				newByPart[pi] = append(newByPart[pi], c.parts[pi].targets[ti])
			}
		}
		if err := replaceMorphTargets(d, newByPart, newWeights); err != nil {
			return rep, err
		}
	}
	rep.Kept = len(keptSeen)
	return rep, nil
}

// ShapeRename maps one existing morph target name to a new name.
type ShapeRename struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// RenameShapeReport summarizes the result of RenameMorphShapes.
type RenameShapeReport struct {
	Renamed []ShapeRename `json:"renamed"`
}

// RenameMorphShapes renames morph targets across all visible drawables, supporting simultaneous swaps without collisions.
func RenameMorphShapes(b *scenemodel.Built, renames []ShapeRename) (RenameShapeReport, error) {
	var rep RenameShapeReport
	if b == nil {
		return rep, fmt.Errorf("nil built scene")
	}
	if len(renames) == 0 {
		return rep, fmt.Errorf("rename requires at least one old=new mapping")
	}
	mapping := make(map[string]string, len(renames))
	for _, r := range renames {
		if r.Old == "" || r.New == "" {
			return rep, fmt.Errorf("rename mapping requires non-empty old and new names")
		}
		if _, dup := mapping[r.Old]; dup {
			return rep, fmt.Errorf("source morph target %q is mapped twice", r.Old)
		}
		mapping[r.Old] = r.New
	}

	draws := visibleDrawables(b)
	found := map[string]bool{}
	for _, d := range draws {
		for _, n := range d.MorphTargetNames() {
			if _, ok := mapping[n]; ok {
				found[n] = true
			}
		}
	}
	for _, r := range renames {
		if !found[r.Old] {
			return rep, fmt.Errorf("morph target %q not found", r.Old)
		}
	}

	for _, d := range draws {
		c := captureMorphs(d)
		if c == nil {
			continue
		}
		names := d.MorphTargetNames()
		changed := false
		newNames := make([]string, len(names))
		seenNew := make(map[string]bool, len(names))
		for ti, old := range names {
			nn := old
			if mapped, ok := mapping[old]; ok {
				nn = mapped
				changed = true
			}
			if seenNew[nn] {
				return rep, fmt.Errorf("%s: renaming produces duplicate morph target name %q", drawableLabel(d), nn)
			}
			seenNew[nn] = true
			newNames[ti] = nn
		}
		if !changed {
			continue
		}
		newByPart := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			pts := make([]scenemodel.MorphTarget, len(c.parts[pi].targets))
			for ti, t := range c.parts[pi].targets {
				t.Name = newNames[ti]
				pts[ti] = t
			}
			newByPart[pi] = pts
		}
		if err := replaceMorphTargets(d, newByPart, c.weights); err != nil {
			return rep, err
		}
	}
	rep.Renamed = slices.Clone(renames)
	return rep, nil
}

// NormalizeShapeOptions configures NormalizeMorphShapes.
type NormalizeShapeOptions struct {
	// Targets optionally restricts normalization to the named morph targets; empty affects all targets.
	Targets []string
	// HasScale enables multiplying deltas by Scale.
	HasScale bool
	// Scale multiplies each vertex delta when HasScale is true.
	Scale float64
	// MaxDelta, when > 0, clamps each vertex delta magnitude to at most MaxDelta metres.
	MaxDelta float64
}

// NormalizeShapeReport summarizes the result of NormalizeMorphShapes.
type NormalizeShapeReport struct {
	Targets  int     `json:"targets"`
	Vertices int     `json:"vertices"`
	MaxDelta float64 `json:"maxDelta"`
}

// NormalizeMorphShapes scales and/or clamps morph target deltas on visible drawables.
func NormalizeMorphShapes(b *scenemodel.Built, opts NormalizeShapeOptions) (NormalizeShapeReport, error) {
	var rep NormalizeShapeReport
	if b == nil {
		return rep, fmt.Errorf("nil built scene")
	}
	if !opts.HasScale && !(opts.MaxDelta > 0) {
		return rep, fmt.Errorf("normalize requires -scale and/or -max-delta")
	}
	if opts.HasScale && (math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0)) {
		return rep, fmt.Errorf("scale must be finite, got %v", opts.Scale)
	}
	if opts.MaxDelta < 0 || math.IsNaN(opts.MaxDelta) || math.IsInf(opts.MaxDelta, 0) {
		return rep, fmt.Errorf("max-delta must be finite and nonnegative, got %v", opts.MaxDelta)
	}
	scale := 1.0
	if opts.HasScale {
		scale = opts.Scale
	}

	draws := visibleDrawables(b)
	filter := map[string]bool{}
	if len(opts.Targets) > 0 {
		for _, n := range opts.Targets {
			filter[n] = true
		}
		found := map[string]bool{}
		for _, d := range draws {
			for _, n := range d.MorphTargetNames() {
				if filter[n] {
					found[n] = true
				}
			}
		}
		for _, n := range opts.Targets {
			if !found[n] {
				return rep, fmt.Errorf("morph target %q not found", n)
			}
		}
	}

	affectedTargets := map[string]bool{}
	for _, d := range draws {
		c := captureMorphs(d)
		if c == nil {
			continue
		}
		names := d.MorphTargetNames()
		changed := false
		newByPart := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			pts := make([]scenemodel.MorphTarget, len(c.parts[pi].targets))
			for ti, t := range c.parts[pi].targets {
				if len(filter) > 0 && !filter[names[ti]] {
					pts[ti] = t
					continue
				}
				changed = true
				affectedTargets[names[ti]] = true
				newPos := make([]math3d.Vec3, len(t.Positions))
				for v, dp := range t.Positions {
					if dp == (math3d.Vec3{}) {
						continue
					}
					x := float64(dp.X) * scale
					y := float64(dp.Y) * scale
					z := float64(dp.Z) * scale
					l := math.Sqrt(x*x + y*y + z*z)
					if opts.MaxDelta > 0 && l > opts.MaxDelta {
						k := opts.MaxDelta / l
						x, y, z, l = x*k, y*k, z*k, opts.MaxDelta
					}
					newPos[v] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
					if l > 0 {
						rep.Vertices++
						rep.MaxDelta = max(rep.MaxDelta, l)
					}
				}
				var newNrm []math3d.Vec3
				if t.Normals != nil {
					if len(p.Mesh.Normals) == len(newPos) {
						newNrm = turnedNormals(p.Mesh.Positions, p.Mesh.Normals, p.Mesh.Indices, newPos)
					} else {
						newNrm = make([]math3d.Vec3, len(t.Normals))
						for v, dn := range t.Normals {
							newNrm[v] = dn.Scale(float32(scale))
						}
					}
				}
				pts[ti] = scenemodel.MorphTarget{
					Name:      t.Name,
					Positions: newPos,
					Normals:   newNrm,
				}
			}
			newByPart[pi] = pts
		}
		if changed {
			if err := replaceMorphTargets(d, newByPart, c.weights); err != nil {
				return rep, err
			}
		}
	}
	rep.Targets = len(affectedTargets)
	rep.MaxDelta = round6(rep.MaxDelta)
	return rep, nil
}

// CorrectiveShapeReport summarizes the result of AddCorrectiveShape.
type CorrectiveShapeReport struct {
	Name          string  `json:"name"`
	Vertices      int     `json:"vertices"`
	MaxPosedDelta float64 `json:"maxPosedDelta"`
	MaxBindDelta  float64 `json:"maxBindDelta"`
}

// AddCorrectiveShape computes a pose-space corrective morph target named name on b at b's current pose.
// For each visible vertex, it measures the world-space delta from b's currently posed vertex to sculpt's rest world vertex
// and multiplies by the inverse linear blend skinning matrix M_skin^-1 (or inverse node world matrix for rigid parts)
// to recover the bind-space morph target delta that reproduces sculpt when posed.
func AddCorrectiveShape(b, sculpt *scenemodel.Built, name string) (CorrectiveShapeReport, error) {
	rep := CorrectiveShapeReport{Name: name}
	if b == nil || sculpt == nil {
		return rep, fmt.Errorf("corrective requires both a base model and a sculpted target mesh")
	}
	if name == "" {
		return rep, fmt.Errorf("corrective requires an output morph target name")
	}
	base, deformed := visibleDrawableParts(b), visibleDrawableParts(sculpt)
	if len(base) != len(deformed) {
		return rep, fmt.Errorf("the sculpt has %d visible mesh parts, the model %d; it must match the model's meshes in the same order", len(deformed), len(base))
	}
	for i, bp := range base {
		sp := deformed[i]
		if nb, ns := len(bp.d.Parts[bp.pi].Mesh.Positions), len(sp.d.Parts[sp.pi].Mesh.Positions); nb != ns {
			return rep, fmt.Errorf("part %d of %s has %d vertices, but sculpt part %d of %s has %d; vertex counts must match", bp.pi, drawableLabel(bp.d), nb, sp.pi, drawableLabel(sp.d), ns)
		}
	}
	box, ok := sceneWorldBounds(b)
	if !ok {
		return rep, fmt.Errorf("the model has no visible vertices")
	}
	eps := 1e-6 * float64(box.Size().Len())

	posedJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	sculptJMs := map[*scenemodel.Skin][]math3d.Mat4{}

	type partTarget struct {
		pi int
		t  scenemodel.MorphTarget
	}
	byDrawable := map[*scenemodel.Drawable][]partTarget{}
	var order []*scenemodel.Drawable

	for i, bp := range base {
		sp := deformed[i]
		p, q := &bp.d.Parts[bp.pi], &sp.d.Parts[sp.pi]
		mb := posedVertexMatrices(bp.d, bp.pi, posedJMs)
		ms := restVertexMatrices(sp.d, q, sculptJMs)
		n := len(p.Mesh.Positions)
		t := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)}
		withNormals := len(p.Mesh.Normals) == n && len(q.Mesh.Normals) == n
		if withNormals {
			t.Normals = make([]math3d.Vec3, n)
		}
		anyNormal := false
		for v := range n {
			mv := mb(v)
			wb := mv.TransformPoint(p.Mesh.Positions[v])
			ws := ms(v).TransformPoint(q.Mesh.Positions[v])
			dw := ws.Sub(wb)
			if l := float64(dw.Len()); l > eps {
				inv, ok := mv.Mat3().Inverse()
				if !ok {
					return rep, fmt.Errorf("part %d of %s: vertex %d has a singular posed skinning matrix", bp.pi, drawableLabel(bp.d), v)
				}
				dp := inv.MulVec3(dw)
				t.Positions[v] = dp
				rep.Vertices++
				rep.MaxPosedDelta = max(rep.MaxPosedDelta, l)
				rep.MaxBindDelta = max(rep.MaxBindDelta, float64(dp.Len()))
			}
			if withNormals {
				nb := p.Mesh.Normals[v].Norm()
				if nw, ok := normalToWorld(ms(v), q.Mesh.Normals[v]); ok {
					nl := mv.Mat3().Transpose().MulVec3(nw).Norm()
					if dn := nl.Sub(nb); float64(dn.Len()) > 1e-6 {
						t.Normals[v] = dn
						anyNormal = true
					}
				}
			}
		}
		if withNormals && !anyNormal {
			t.Normals = nil
		}
		if _, seen := byDrawable[bp.d]; !seen {
			order = append(order, bp.d)
		}
		byDrawable[bp.d] = append(byDrawable[bp.d], partTarget{bp.pi, t})
	}
	if rep.Vertices == 0 {
		return rep, fmt.Errorf("the sculpt moves no vertex relative to the posed model")
	}

	rep.MaxPosedDelta = round6(rep.MaxPosedDelta)
	rep.MaxBindDelta = round6(rep.MaxBindDelta)

	for _, d := range order {
		pts := byDrawable[d]
		moved := false
		for _, pt := range pts {
			if slices.ContainsFunc(pt.t.Positions, func(v math3d.Vec3) bool { return v != (math3d.Vec3{}) }) {
				moved = true
				break
			}
		}
		if !moved {
			continue
		}
		targets := make([][]scenemodel.MorphTarget, len(d.Parts))
		for _, pt := range pts {
			targets[pt.pi] = []scenemodel.MorphTarget{pt.t}
		}
		if err := appendMorphTargets(d, targets); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// posedVertexMatrices returns, for part pi of d at the scene's current pose, the world-space transform matrix for each vertex v:
// for skinned parts, the blended joint matrix sum_k w_k * J_k * IBM_k (via Skin.JointMatrices); for rigid parts, d.Node.WorldMatrix().
func posedVertexMatrices(d *scenemodel.Drawable, pi int, jms map[*scenemodel.Skin][]math3d.Mat4) func(v int) math3d.Mat4 {
	if !skinnedPart(d, pi) {
		wm := d.Node.WorldMatrix()
		return func(int) math3d.Mat4 { return wm }
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = d.Skin.JointMatrices(nil, nil)
		jms[d.Skin] = jm
	}
	p := &d.Parts[pi]
	return func(v int) math3d.Mat4 { return blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm) }
}

// SnapshotNodeLocals records the Local transform of every node reachable in b and returns a function that restores them.
func SnapshotNodeLocals(b *scenemodel.Built) func() {
	if b == nil {
		return func() {}
	}
	type saved struct {
		n *scene3d.Node
		t math3d.Transform
	}
	nodes := collectAllNodes(b)
	all := make([]saved, len(nodes))
	for i, n := range nodes {
		all[i] = saved{n: n, t: n.Local}
	}
	return func() {
		for _, s := range all {
			s.n.SetLocal(s.t)
		}
	}
}

// GLTFClipDuration returns the duration in seconds of the named embedded glTF animation clip in b, if present.
func GLTFClipDuration(b *scenemodel.Built, clipName string) (float64, bool) {
	_, a, ok := findModelClip(b, clipName)
	if !ok {
		return 0, false
	}
	var end float32
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if t > end {
				end = t
			}
		}
	}
	return float64(end), true
}

// PoseGLTFClip applies an embedded glTF animation clip named clipName to b's nodes at time tSec (seconds).
func PoseGLTFClip(b *scenemodel.Built, clipName string, tSec float64) (float64, error) {
	m, a, ok := findModelClip(b, clipName)
	if !ok {
		return 0, fmt.Errorf("embedded glTF animation clip %q not found", clipName)
	}
	var end float32
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if t > end {
				end = t
			}
		}
	}
	if tSec < 0 || tSec > float64(end)+1e-6 {
		return float64(end), fmt.Errorf("time %g s is outside clip %q (0..%g s)", tSec, clipName, end)
	}
	t := float32(tSec)
	for ci := range a.Channels {
		ch := &a.Channels[ci]
		if ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) || m.Nodes[ch.TargetNode] == nil || len(ch.Times) == 0 {
			continue
		}
		node := m.Nodes[ch.TargetNode]
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			node.SetPosition(s.Translation)
		case gltf.PathRotation:
			node.SetRotation(s.Rotation.Norm())
		case gltf.PathScale:
			node.SetScale(s.Scale)
		}
	}
	return float64(end), nil
}

func findModelClip(b *scenemodel.Built, clipName string) (*scenemodel.Model, *gltf.Animation, bool) {
	if b == nil {
		return nil, nil, false
	}
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for ai := range m.Doc.Animations {
			a := &m.Doc.Animations[ai]
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			if name == clipName {
				return m, a, true
			}
		}
	}
	return nil, nil, false
}

// JointRotation is a local Euler XYZ rotation delta in degrees applied to a named node/joint.
type JointRotation struct {
	Name   string
	DegXYZ [3]float64
}

// ApplyJointRotations applies each rotation delta (Euler XYZ in degrees) on top of the named node's local rotation.
func ApplyJointRotations(b *scenemodel.Built, rots []JointRotation) error {
	if b == nil {
		return fmt.Errorf("nil built scene")
	}
	byName := map[string]*scene3d.Node{}
	for _, n := range collectAllNodes(b) {
		if n.Name != "" {
			if _, seen := byName[n.Name]; !seen {
				byName[n.Name] = n
			}
		}
	}
	for _, r := range rots {
		n := byName[r.Name]
		if n == nil {
			return fmt.Errorf("joint or node %q not found", r.Name)
		}
		const degToRad = math.Pi / 180
		q := math3d.QuatFromEulerXYZ(
			float32(r.DegXYZ[0]*degToRad),
			float32(r.DegXYZ[1]*degToRad),
			float32(r.DegXYZ[2]*degToRad),
		)
		n.SetRotation(n.Local.Rot.Mul(q).Norm())
	}
	return nil
}

// collectAllNodes returns every unique scene3d.Node reachable from b's objects, layers, drawables, skins and models, in deterministic root-first order.
func collectAllNodes(b *scenemodel.Built) []*scene3d.Node {
	if b == nil {
		return nil
	}
	var roots []*scene3d.Node
	seenRoot := map[*scene3d.Node]bool{}
	addRoot := func(n *scene3d.Node) {
		if n == nil {
			return
		}
		for n.Parent() != nil {
			n = n.Parent()
		}
		if !seenRoot[n] {
			seenRoot[n] = true
			roots = append(roots, n)
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		addRoot(d.Node)
		if d.Skin != nil {
			for _, j := range d.Skin.Joints {
				addRoot(j)
			}
		}
	}
	for _, sk := range b.Skins {
		if sk != nil {
			for _, j := range sk.Joints {
				addRoot(j)
			}
		}
	}
	objIDs := make([]string, 0, len(b.Objects))
	for id := range b.Objects {
		objIDs = append(objIDs, id)
	}
	slices.Sort(objIDs)
	for _, id := range objIDs {
		addRoot(b.Objects[id])
	}
	layerIDs := make([]string, 0, len(b.Layers))
	for id := range b.Layers {
		layerIDs = append(layerIDs, id)
	}
	slices.Sort(layerIDs)
	for _, id := range layerIDs {
		addRoot(b.Layers[id])
	}
	modelIDs := make([]string, 0, len(b.Models))
	for id := range b.Models {
		modelIDs = append(modelIDs, id)
	}
	slices.Sort(modelIDs)
	for _, id := range modelIDs {
		if m := b.Models[id]; m != nil {
			for _, n := range m.Nodes {
				addRoot(n)
			}
		}
	}

	var out []*scene3d.Node
	seen := map[*scene3d.Node]bool{}
	for _, r := range roots {
		r.Walk(func(n *scene3d.Node) bool {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
			return true
		})
	}
	return out
}

// visibleDrawables returns b's visible drawables in drawable order.
func visibleDrawables(b *scenemodel.Built) []*scenemodel.Drawable {
	if b == nil {
		return nil
	}
	var out []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		out = append(out, d)
	}
	return out
}

func drawableLabel(d *scenemodel.Drawable) string {
	if d.Node != nil && d.Node.Name != "" {
		return d.Node.Name
	}
	return d.Object
}

// replaceMorphTargets replaces all morph targets on every part of d, clearing existing targets first so multi-part drawables do not reject intermediate name mismatches.
func replaceMorphTargets(d *scenemodel.Drawable, byPart [][]scenemodel.MorphTarget, weights []float32) error {
	for pi := range d.Parts {
		if err := d.SetMorphTargets(pi, nil); err != nil {
			return err
		}
	}
	if len(byPart) == 0 || len(byPart[0]) == 0 {
		return nil
	}
	for pi := range d.Parts {
		if err := d.SetMorphTargets(pi, byPart[pi]); err != nil {
			return err
		}
	}
	if len(weights) > 0 {
		return d.SetMorphWeights(weights)
	}
	return nil
}

// pointGrid accelerates deterministic nearest-vertex lookups for MirrorMorphShape.
type pointGrid struct {
	pos   [][3]float64
	nrm   [][3]float64
	cell  float64
	cells map[[3]int32][]int
}

func newPointGrid(pos, nrm [][3]float64) *pointGrid {
	g := &pointGrid{pos: pos, nrm: nrm, cells: map[[3]int32][]int{}}
	if len(pos) == 0 {
		return g
	}
	lo := pos[0]
	hi := pos[0]
	for _, p := range pos[1:] {
		for k := range 3 {
			lo[k] = min(lo[k], p[k])
			hi[k] = max(hi[k], p[k])
		}
	}
	diag := dist3(lo, hi)
	// Choose a cell size so each cell holds a few vertices on average.
	g.cell = diag / math.Max(1, math.Cbrt(float64(len(pos))))
	if !(g.cell > 0) {
		g.cell = 1e-3
	}
	for i, p := range pos {
		k := [3]int32{g.key(p[0]), g.key(p[1]), g.key(p[2])}
		g.cells[k] = append(g.cells[k], i)
	}
	return g
}

func (g *pointGrid) key(v float64) int32 {
	return int32(math.Floor(v / g.cell))
}

// nearest returns the index of the vertex closest to q and its Euclidean distance, breaking near-ties by normal alignment and lowest index.
func (g *pointGrid) nearest(q, qNrm [3]float64, useNrm bool) (int, float64) {
	if len(g.pos) == 0 {
		return -1, 0
	}
	c := [3]int32{g.key(q[0]), g.key(q[1]), g.key(q[2])}
	slack := 1e-4 * g.cell
	bestIdx := -1
	bestScore := math.Inf(1)
	bestDist := math.Inf(1)
	checked := 0
	for r := int32(0); ; r++ {
		for x := c[0] - r; x <= c[0]+r; x++ {
			for y := c[1] - r; y <= c[1]+r; y++ {
				for z := c[2] - r; z <= c[2]+r; z++ {
					if max(abs32(x-c[0]), abs32(y-c[1]), abs32(z-c[2])) != r {
						continue
					}
					for _, i := range g.cells[[3]int32{x, y, z}] {
						checked++
						d := dist3(q, g.pos[i])
						score := d
						if useNrm {
							score += slack * (1 - dot3(g.nrm[i], qNrm)) / 2
						}
						if score < bestScore || (score == bestScore && i < bestIdx) {
							bestIdx, bestScore, bestDist = i, score, d
						}
					}
				}
			}
		}
		if bestIdx >= 0 && bestScore <= float64(r)*g.cell {
			break
		}
		if checked == len(g.pos) {
			break
		}
	}
	return bestIdx, bestDist
}
