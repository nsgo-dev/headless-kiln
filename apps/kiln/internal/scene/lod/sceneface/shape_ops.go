package sceneface

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MorphShapeInfo summarizes one morph target across all visible drawables of a built scene.
type MorphShapeInfo struct {
	Name string `json:"name"`
	// Weight is the target's default weight.
	Weight float64 `json:"weight"`
	// Vertices counts the vertices the target moves, of the TotalVertices of the parts that have it; MeanDelta is over those it moves.
	Vertices      int     `json:"vertices"`
	TotalVertices int     `json:"totalVertices"`
	MaxDelta      float64 `json:"maxDelta"`
	MeanDelta     float64 `json:"meanDelta"`
	// BoundsRatio is MaxDelta over the diagonal of the model's bounds.
	BoundsRatio float64    `json:"boundsRatio"`
	DeltaMin    [3]float64 `json:"deltaMin"`
	DeltaMax    [3]float64 `json:"deltaMax"`
	HasNormals  bool       `json:"hasNormals,omitempty"`
	Drawables   []string   `json:"drawables,omitempty"`
}

// ListMorphShapes inspects all morph targets on visible drawables of b, in first-seen order.
func ListMorphShapes(b *scenemodel.Built) []MorphShapeInfo {
	if b == nil {
		return nil
	}
	type accum struct {
		info      MorphShapeInfo
		sum       float64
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
		weights := d.MorphWeights()
		for pi := range d.Parts {
			targets := d.MorphTargets(pi)
			for ti, name := range names {
				acc := byName[name]
				if acc == nil {
					acc = &accum{
						info:      MorphShapeInfo{Name: name},
						seenDraws: map[string]bool{},
					}
					if ti < len(weights) {
						acc.info.Weight = scenescatter.Round6(float64(weights[ti]))
					}
					byName[name] = acc
					order = append(order, name)
				}
				drawName := scenecore3.DrawableLabel(d)
				if !acc.seenDraws[drawName] {
					acc.seenDraws[drawName] = true
					acc.info.Drawables = append(acc.info.Drawables, drawName)
				}
				acc.info.TotalVertices += len(d.Parts[pi].Mesh.Positions)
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
					acc.sum += l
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
	var diagonal float64
	if box, ok := scenemesh.RestWorldBounds(b); ok {
		diagonal = float64(box.Size().Len())
	}
	out := make([]MorphShapeInfo, len(order))
	for i, name := range order {
		info := byName[name].info
		if info.Vertices > 0 {
			info.MeanDelta = scenescatter.Round6(byName[name].sum / float64(info.Vertices))
		}
		if diagonal > 1e-9 {
			info.BoundsRatio = scenescatter.Round6(info.MaxDelta / diagonal)
		}
		info.MaxDelta = scenescatter.Round6(info.MaxDelta)
		for k := range 3 {
			info.DeltaMin[k] = scenescatter.Round6(info.DeltaMin[k])
			info.DeltaMax[k] = scenescatter.Round6(info.DeltaMax[k])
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
	// StripTargets removes every morph target of b after baking.
	StripTargets bool
}

// MixShapeReport summarizes the result of MixMorphShapes.
type MixShapeReport struct {
	Name      string   `json:"name,omitempty"`
	Baked     bool     `json:"baked,omitempty"`
	Vertices  int      `json:"vertices"`
	MaxDelta  float64  `json:"maxDelta"`
	Drawables []string `json:"drawables,omitempty"`
	// Stripped are the morph targets StripTargets removed.
	Stripped []string `json:"stripped,omitempty"`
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
	if opts.StripTargets && !opts.Bake {
		return rep, fmt.Errorf("stripping the targets requires baking into the base mesh")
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
		c := scenemesh.CaptureMorphs(d)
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
			return rep, fmt.Errorf("%s already has a morph target named %q", scenecore3.DrawableLabel(d), opts.Name)
		}

		addedParts := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			posAcc := make([][3]float64, n)
			var nrmAcc [][3]float64
			hasNormals := false
			for _, a := range active {
				t := c.Parts[pi].Targets[a.idx]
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
				existing[pi] = c.Parts[pi].Targets
			}
			if err := replaceMorphTargets(d, existing, c.Weights); err != nil {
				return rep, err
			}
		} else {
			if err := scenemesh.AppendMorphTargets(d, addedParts); err != nil {
				return rep, err
			}
		}
		rep.Drawables = append(rep.Drawables, scenecore3.DrawableLabel(d))
	}
	if opts.StripTargets {
		var err error
		if rep.Stripped, err = stripMorphTargets(b); err != nil {
			return rep, err
		}
	}

	rep.MaxDelta = scenescatter.Round6(rep.MaxDelta)
	return rep, nil
}

// stripMorphTargets removes every morph target of b, hidden drawables' too, and returns their names in first-seen order.
func stripMorphTargets(b *scenemodel.Built) ([]string, error) {
	var out []string
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, n := range d.MorphTargetNames() {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
		if err := replaceMorphTargets(d, nil, nil); err != nil {
			return out, err
		}
	}
	return out, nil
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
		c := scenemesh.CaptureMorphs(d)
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
			return rep, fmt.Errorf("%s already has a morph target named %q", scenecore3.DrawableLabel(d), leftName)
		}
		if slices.Contains(names, rightName) {
			return rep, fmt.Errorf("%s already has a morph target named %q", scenecore3.DrawableLabel(d), rightName)
		}

		added := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			src := c.Parts[pi].Targets[ti]
			n := len(p.Mesh.Positions)
			m := scenecore5.RestVertexMatrices(d, p, jms)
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
		if err := scenemesh.AppendMorphTargets(d, added); err != nil {
			return rep, err
		}
	}
	if !found {
		return rep, fmt.Errorf("morph target %q not found", target)
	}
	rep.LeftMaxDelta = scenescatter.Round6(rep.LeftMaxDelta)
	rep.RightMaxDelta = scenescatter.Round6(rep.RightMaxDelta)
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
		c := scenemesh.CaptureMorphs(d)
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
			return rep, fmt.Errorf("%s already has a morph target named %q", scenecore3.DrawableLabel(d), outName)
		}

		added := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			src := c.Parts[pi].Targets[ti]
			n := len(p.Mesh.Positions)
			m := scenecore5.RestVertexMatrices(d, p, jms)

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
					if wn, ok := scenecore3.NormalToWorld(mv, p.Mesh.Normals[v]); ok {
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
				u, dist := grid.Nearest(qPos, qNrm, hasBaseNrm)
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
						return rep, fmt.Errorf("part %d of %s: vertex %d has a singular rest transform", pi, scenecore3.DrawableLabel(d), v)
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
							if nw, ok := scenecore3.NormalToWorld(mats[u], p.Mesh.Normals[u].Add(dnU)); ok {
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
		if err := scenemesh.AppendMorphTargets(d, added); err != nil {
			return rep, err
		}
	}
	if !found {
		return rep, fmt.Errorf("morph target %q not found", target)
	}
	rep.MaxDelta = scenescatter.Round6(rep.MaxDelta)
	rep.MaxMatchDist = scenescatter.Round6(rep.MaxMatchDist)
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
		c := scenemesh.CaptureMorphs(d)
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
					for _, dp := range c.Parts[pi].Targets[ti].Positions {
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
			if ti < len(c.Weights) {
				newWeights = append(newWeights, c.Weights[ti])
			} else {
				newWeights = append(newWeights, 0)
			}
			for pi := range d.Parts {
				newByPart[pi] = append(newByPart[pi], c.Parts[pi].Targets[ti])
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
		c := scenemesh.CaptureMorphs(d)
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
				return rep, fmt.Errorf("%s: renaming produces duplicate morph target name %q", scenecore3.DrawableLabel(d), nn)
			}
			seenNew[nn] = true
			newNames[ti] = nn
		}
		if !changed {
			continue
		}
		newByPart := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			pts := make([]scenemodel.MorphTarget, len(c.Parts[pi].Targets))
			for ti, t := range c.Parts[pi].Targets {
				t.Name = newNames[ti]
				pts[ti] = t
			}
			newByPart[pi] = pts
		}
		if err := replaceMorphTargets(d, newByPart, c.Weights); err != nil {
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
		c := scenemesh.CaptureMorphs(d)
		if c == nil {
			continue
		}
		names := d.MorphTargetNames()
		changed := false
		newByPart := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			pts := make([]scenemodel.MorphTarget, len(c.Parts[pi].Targets))
			for ti, t := range c.Parts[pi].Targets {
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
			if err := replaceMorphTargets(d, newByPart, c.Weights); err != nil {
				return rep, err
			}
		}
	}
	rep.Targets = len(affectedTargets)
	rep.MaxDelta = scenescatter.Round6(rep.MaxDelta)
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
	base, deformed := scenecore5.VisibleDrawableParts(b), scenecore5.VisibleDrawableParts(sculpt)
	if len(base) != len(deformed) {
		return rep, fmt.Errorf("the sculpt has %d visible mesh parts, the model %d; it must match the model's meshes in the same order", len(deformed), len(base))
	}
	for i, bp := range base {
		sp := deformed[i]
		if nb, ns := len(bp.D.Parts[bp.Pi].Mesh.Positions), len(sp.D.Parts[sp.Pi].Mesh.Positions); nb != ns {
			return rep, fmt.Errorf("part %d of %s has %d vertices, but sculpt part %d of %s has %d; vertex counts must match", bp.Pi, scenecore3.DrawableLabel(bp.D), nb, sp.Pi, scenecore3.DrawableLabel(sp.D), ns)
		}
	}
	box, ok := scenescatter.SceneWorldBounds(b)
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
		p, q := &bp.D.Parts[bp.Pi], &sp.D.Parts[sp.Pi]
		mb := scenecore6.PosedVertexMatrices(bp.D, bp.Pi, posedJMs)
		ms := scenecore5.RestVertexMatrices(sp.D, q, sculptJMs)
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
					return rep, fmt.Errorf("part %d of %s: vertex %d has a singular posed skinning matrix", bp.Pi, scenecore3.DrawableLabel(bp.D), v)
				}
				dp := inv.MulVec3(dw)
				t.Positions[v] = dp
				rep.Vertices++
				rep.MaxPosedDelta = max(rep.MaxPosedDelta, l)
				rep.MaxBindDelta = max(rep.MaxBindDelta, float64(dp.Len()))
			}
			if withNormals {
				nb := p.Mesh.Normals[v].Norm()
				if nw, ok := scenecore3.NormalToWorld(ms(v), q.Mesh.Normals[v]); ok {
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
		if _, seen := byDrawable[bp.D]; !seen {
			order = append(order, bp.D)
		}
		byDrawable[bp.D] = append(byDrawable[bp.D], partTarget{bp.Pi, t})
	}
	if rep.Vertices == 0 {
		return rep, fmt.Errorf("the sculpt moves no vertex relative to the posed model")
	}

	rep.MaxPosedDelta = scenescatter.Round6(rep.MaxPosedDelta)
	rep.MaxBindDelta = scenescatter.Round6(rep.MaxBindDelta)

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
		if err := scenemesh.AppendMorphTargets(d, targets); err != nil {
			return rep, err
		}
	}
	return rep, nil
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
	for _, n := range scenecore3.CollectAllNodes(b) {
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

// visibleDrawables returns b's visible drawables in drawable order.
func visibleDrawables(b *scenemodel.Built) []*scenemodel.Drawable {
	if b == nil {
		return nil
	}
	var out []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		out = append(out, d)
	}
	return out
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
	diag := scenesculpt.Dist3(lo, hi)
	// Choose a cell size so each cell holds a few vertices on average.
	g.cell = diag / math.Max(1, math.Cbrt(float64(len(pos))))
	if !(g.cell > 0) {
		g.cell = 1e-3
	}
	for i, p := range pos {
		k := [3]int32{g.Key(p[0]), g.Key(p[1]), g.Key(p[2])}
		g.cells[k] = append(g.cells[k], i)
	}
	return g
}

func (g *pointGrid) Key(v float64) int32 {
	return int32(math.Floor(v / g.cell))
}

// nearest returns the index of the vertex closest to q and its Euclidean distance, breaking near-ties by normal alignment and lowest index.
func (g *pointGrid) Nearest(q, qNrm [3]float64, useNrm bool) (int, float64) {
	if len(g.pos) == 0 {
		return -1, 0
	}
	c := [3]int32{g.Key(q[0]), g.Key(q[1]), g.Key(q[2])}
	slack := 1e-4 * g.cell
	bestIdx := -1
	bestScore := math.Inf(1)
	bestDist := math.Inf(1)
	checked := 0
	for r := int32(0); ; r++ {
		for x := c[0] - r; x <= c[0]+r; x++ {
			for y := c[1] - r; y <= c[1]+r; y++ {
				for z := c[2] - r; z <= c[2]+r; z++ {
					if max(scenemesh.Abs32(x-c[0]), scenemesh.Abs32(y-c[1]), scenemesh.Abs32(z-c[2])) != r {
						continue
					}
					for _, i := range g.cells[[3]int32{x, y, z}] {
						checked++
						d := scenesculpt.Dist3(q, g.pos[i])
						score := d
						if useNrm {
							score += slack * (1 - scenecore3.Dot3(g.nrm[i], qNrm)) / 2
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
