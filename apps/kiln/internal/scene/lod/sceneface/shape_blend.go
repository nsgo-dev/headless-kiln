package sceneface

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BlendShapeOptions configures BlendFromShape.
type BlendShapeOptions struct {
	// From is the morph target blended into the target.
	From string
	// Factor is Blender's Blend: how much of From reaches the target, 1 by default in the CLI; negative values push away from it.
	Factor float64
	// Add adds Factor times From's offset to the target, as Blender's Add does, instead of interpolating the target toward From.
	Add bool
}

// BlendShapeReport summarizes the result of BlendFromShape.
type BlendShapeReport struct {
	Target    string   `json:"target"`
	From      string   `json:"from"`
	Factor    float64  `json:"factor"`
	Add       bool     `json:"add,omitempty"`
	Vertices  int      `json:"vertices"`
	MaxDelta  float64  `json:"maxDelta"`
	Drawables []string `json:"drawables,omitempty"`
	// Skipped are the drawables that have the target but not From, whose target is left as it was.
	Skipped []string `json:"skipped,omitempty"`
}

// BlendFromShape is Blender's Blend from Shape on morph target target: with Add it becomes target + Factor*From, otherwise it moves Factor of the way from target to From. Like Blender, which blends within one mesh, it changes only drawables that have both; those with the target alone are left as they were and listed in Skipped, and it fails when no drawable has both.
func BlendFromShape(b *scenemodel.Built, target string, opts BlendShapeOptions) (BlendShapeReport, error) {
	rep := BlendShapeReport{Target: target, From: opts.From, Factor: opts.Factor, Add: opts.Add}
	if b == nil {
		return rep, fmt.Errorf("nil built scene")
	}
	if target == "" || opts.From == "" {
		return rep, fmt.Errorf("blend requires a target and a source morph target")
	}
	if target == opts.From {
		return rep, fmt.Errorf("blend source %q is the target itself", target)
	}
	if math.IsNaN(opts.Factor) || math.IsInf(opts.Factor, 0) {
		return rep, fmt.Errorf("blend factor must be finite, got %v", opts.Factor)
	}
	draws := visibleDrawables(b)
	var hasTarget, hasFrom, hasBoth bool
	for _, d := range draws {
		names := d.MorphTargetNames()
		t, f := slices.Contains(names, target), slices.Contains(names, opts.From)
		hasTarget, hasFrom, hasBoth = hasTarget || t, hasFrom || f, hasBoth || (t && f)
	}
	if !hasTarget {
		return rep, fmt.Errorf("morph target %q not found", target)
	}
	if !hasFrom {
		return rep, fmt.Errorf("morph target %q not found", opts.From)
	}
	if !hasBoth {
		return rep, fmt.Errorf("no mesh has both %q and %q", target, opts.From)
	}

	f := opts.Factor
	// mixed returns the blended delta of t and s, either of which may be nil (zero).
	mixed := func(t, s []math3d.Vec3, n int) []math3d.Vec3 {
		if t == nil && s == nil {
			return nil
		}
		out := make([]math3d.Vec3, n)
		for v := range n {
			var tv, sv [3]float64
			if t != nil {
				tv = [3]float64{float64(t[v].X), float64(t[v].Y), float64(t[v].Z)}
			}
			if s != nil {
				sv = [3]float64{float64(s[v].X), float64(s[v].Y), float64(s[v].Z)}
			}
			var r [3]float64
			for k := range 3 {
				if opts.Add {
					r[k] = tv[k] + f*sv[k]
				} else {
					r[k] = tv[k] + f*(sv[k]-tv[k])
				}
			}
			out[v] = math3d.Vec3{X: float32(r[0]), Y: float32(r[1]), Z: float32(r[2])}
		}
		return out
	}

	for _, d := range draws {
		names := d.MorphTargetNames()
		ti, si := slices.Index(names, target), slices.Index(names, opts.From)
		if ti < 0 {
			continue
		}
		if si < 0 {
			rep.Skipped = append(rep.Skipped, scenecore3.DrawableLabel(d))
			continue
		}
		c := scenemesh.CaptureMorphs(d)
		if c == nil {
			return rep, fmt.Errorf("%s has morph targets that no longer fit its vertices", scenecore3.DrawableLabel(d))
		}
		newByPart := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			pts := slices.Clone(c.Parts[pi].Targets)
			t := pts[ti]
			n := len(t.Positions)
			src := pts[si]
			pos := mixed(t.Positions, src.Positions, n)
			nrm := mixed(t.Normals, src.Normals, n)
			for _, dp := range pos {
				if l := float64(dp.Len()); l > 0 {
					rep.Vertices++
					rep.MaxDelta = max(rep.MaxDelta, l)
				}
			}
			pts[ti] = scenemodel.MorphTarget{Name: t.Name, Positions: pos, Normals: nrm}
			newByPart[pi] = pts
		}
		if err := replaceMorphTargets(d, newByPart, c.Weights); err != nil {
			return rep, err
		}
		rep.Drawables = append(rep.Drawables, scenecore3.DrawableLabel(d))
	}
	rep.MaxDelta = scenescatter.Round6(rep.MaxDelta)
	return rep, nil
}
