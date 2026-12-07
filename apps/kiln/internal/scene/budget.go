package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// BudgetOptions configures game-asset budget and readiness checks run by CheckBudget.
type BudgetOptions struct {
	MaxTriangles      int
	MaxMaterials      int
	MaxBones          int
	RequireUV         bool
	RequireWatertight bool
	RequireGrounded   bool
}

// Active reports whether at least one budget rule is enabled.
func (o BudgetOptions) Active() bool {
	return o.MaxTriangles > 0 || o.MaxMaterials > 0 || o.MaxBones > 0 || o.RequireUV || o.RequireWatertight || o.RequireGrounded
}

// BudgetPreset returns standard game-engine budget presets ("mobile", "desktop", or "hero").
func BudgetPreset(name string) (BudgetOptions, error) {
	switch name {
	case "mobile":
		return BudgetOptions{MaxTriangles: 5000, MaxMaterials: 2, MaxBones: 64, RequireUV: true}, nil
	case "desktop":
		return BudgetOptions{MaxTriangles: 30000, MaxMaterials: 8, MaxBones: 128, RequireUV: true}, nil
	case "hero":
		return BudgetOptions{MaxTriangles: 100000, MaxMaterials: 16, MaxBones: 256, RequireUV: true}, nil
	default:
		return BudgetOptions{}, fmt.Errorf("unknown budget preset %q (want mobile, desktop or hero)", name)
	}
}

// CheckBudget evaluates visible geometry, materials, skins, UVs, topology and grounding against opts, returning Error diagnostics for every violated rule.
func CheckBudget(s *Scene, opts BudgetOptions) []diag.Diagnostic {
	if s == nil || s.Built == nil || !opts.Active() {
		return nil
	}
	var ds []diag.Diagnostic
	var tris int
	matIDs := map[uint32]bool{}
	missingUVObjs := map[string]bool{}
	for _, d := range s.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			if len(m.Indices) >= 3 {
				tris += len(m.Indices) / 3
			} else {
				tris += len(m.Positions) / 3
			}
			matIDs[p.MaterialID] = true
			if opts.RequireUV && len(m.Positions) >= 3 && len(m.UVs) != len(m.Positions) {
				id := d.Object
				if id == "" {
					id = d.Node.Name
				}
				missingUVObjs[id] = true
			}
		}
	}

	if opts.MaxTriangles > 0 && tris > opts.MaxTriangles {
		ratio := float64(opts.MaxTriangles) / float64(tris)
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeBudgetExceeded,
			Stage:    diag.StageScene,
			File:     s.Path,
			Message:  fmt.Sprintf("triangle count %d exceeds game budget %d", tris, opts.MaxTriangles),
			Fix:      fmt.Sprintf("decimate geometry (e.g. kiln mesh -decimate %.2f) or lower primitive segments/rings", math.Max(0.05, math.Floor(ratio*100)/100)),
		})
	}

	if opts.MaxMaterials > 0 && len(matIDs) > opts.MaxMaterials {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeBudgetExceeded,
			Stage:    diag.StageScene,
			File:     s.Path,
			Message:  fmt.Sprintf("material count %d exceeds game budget %d", len(matIDs), opts.MaxMaterials),
			Fix:      "share materials across parts or bake textures into an atlas to reduce draw calls",
		})
	}

	if opts.MaxBones > 0 {
		bones := 0
		for _, sk := range s.Built.Skins {
			if sk != nil {
				bones += len(sk.Joints)
			}
		}
		if bones > opts.MaxBones {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error,
				Code:     diag.CodeBudgetExceeded,
				Stage:    diag.StageScene,
				File:     s.Path,
				Message:  fmt.Sprintf("skin bone count %d exceeds game budget %d", bones, opts.MaxBones),
				Fix:      "merge or remove minor skin joints to stay within the target platform bone limit",
			})
		}
	}

	if opts.RequireUV && len(missingUVObjs) > 0 {
		ids := make([]string, 0, len(missingUVObjs))
		for id := range missingUVObjs {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error,
				Code:     diag.CodeAssetMissingUV,
				Stage:    diag.StageScene,
				File:     s.Path,
				Object:   id,
				Message:  fmt.Sprintf("object %q has mesh parts without UV coordinates", id),
				Fix:      "generate UVs with kiln mesh -unwrap-uv or author UVs on the source model",
			})
		}
	}

	if opts.RequireWatertight {
		topo := AnalyzeTopology(s)
		ids := make([]string, 0, len(topo))
		for id := range topo {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			tp := topo[id]
			if !tp.Watertight || tp.InvertedWinding {
				ds = append(ds, diag.Diagnostic{
					Severity: diag.Error,
					Code:     diag.CodeAssetNotWatertight,
					Stage:    diag.StageScene,
					File:     s.Path,
					Object:   id,
					Message:  fmt.Sprintf("object %q failed watertightness audit (boundary=%d, non-manifold=%d, inverted=%v)", id, tp.BoundaryEdges, tp.NonManifoldEdges, tp.InvertedWinding),
					Fix:      "close open borders, fix non-manifold edges, and remove negative mirror scales that invert triangle winding",
				})
			}
		}
	}

	if opts.RequireGrounded {
		if bounds, ok, _ := TargetBounds(s.Built, ""); ok {
			if math.Abs(float64(bounds.Min.Y)) > 0.01 {
				ds = append(ds, diag.Diagnostic{
					Severity: diag.Error,
					Code:     diag.CodeAssetNotGrounded,
					Stage:    diag.StageScene,
					File:     s.Path,
					Message:  fmt.Sprintf("asset bottom minY = %.4g m is not grounded at y = 0", bounds.Min.Y),
					Fix:      fmt.Sprintf("shift the asset by %+.4g m along Y (or run kiln mesh -ground)", -bounds.Min.Y),
				})
			}
		}
	}

	return ds
}
