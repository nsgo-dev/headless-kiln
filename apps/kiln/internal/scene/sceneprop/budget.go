package sceneprop

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BudgetOptions configures game-asset budget and readiness checks run by CheckBudget.
type BudgetOptions struct {
	MaxTriangles int
	MaxMaterials int
	MaxBones     int
	MaxVertices  int
	MaxDrawCalls int
	// MaxTextureSize limits the longer side of every texture in texels; MaxTextureMB limits AssetStats.CompressedTextureBytes in MiB.
	MaxTextureSize int
	MaxTextureMB   float64
	// MaxTexelSpread limits the highest part texel density over the lowest.
	MaxTexelSpread    float64
	RequireUV         bool
	RequireWatertight bool
	RequireGrounded   bool
	// PBRRanges warns on base colours outside the PBR albedo range and on metalness that is neither 0 nor 1.
	PBRRanges bool
}

// Active reports whether at least one budget rule is enabled.
func (o BudgetOptions) Active() bool {
	return o.MaxTriangles > 0 || o.MaxMaterials > 0 || o.MaxBones > 0 || o.MaxVertices > 0 || o.MaxDrawCalls > 0 || o.MaxTextureSize > 0 || o.MaxTextureMB > 0 || o.MaxTexelSpread > 0 ||
		o.RequireUV || o.RequireWatertight || o.RequireGrounded || o.PBRRanges
}

// BudgetPreset returns standard game-engine budget presets ("mobile", "desktop", or "hero").
func BudgetPreset(name string) (BudgetOptions, error) {
	switch name {
	case "mobile":
		return BudgetOptions{MaxTriangles: 5000, MaxVertices: 10000, MaxMaterials: 2, MaxDrawCalls: 8, MaxBones: 64, MaxTextureSize: 1024, MaxTextureMB: 4, RequireUV: true, PBRRanges: true}, nil
	case "desktop":
		return BudgetOptions{MaxTriangles: 30000, MaxVertices: 60000, MaxMaterials: 8, MaxDrawCalls: 32, MaxBones: 128, MaxTextureSize: 2048, MaxTextureMB: 32, RequireUV: true, PBRRanges: true}, nil
	case "hero":
		return BudgetOptions{MaxTriangles: 100000, MaxVertices: 200000, MaxMaterials: 16, MaxDrawCalls: 64, MaxBones: 256, MaxTextureSize: 4096, MaxTextureMB: 128, RequireUV: true, PBRRanges: true}, nil
	default:
		return BudgetOptions{}, fmt.Errorf("unknown budget preset %q (want mobile, desktop or hero)", name)
	}
}

// CheckBudget evaluates visible geometry, materials, skins, textures, UVs, topology and grounding against opts, returning Error diagnostics for every violated limit and warnings for implausible PBR values.
func CheckBudget(s *sceneclothedit1.Scene, opts BudgetOptions) []diag.Diagnostic {
	if s == nil || s.Built == nil || !opts.Active() {
		return nil
	}
	var ds []diag.Diagnostic
	st := MeasureAsset(s)
	tris := st.Triangles
	missingUVObjs := map[string]bool{}
	if opts.RequireUV {
		scenecore4.VisibleParts(s.Built, func(d *scenemodel.Drawable, pi int) {
			if m := d.Parts[pi].Mesh; len(m.Positions) >= 3 && len(m.UVs) != len(m.Positions) {
				id := d.Object
				if id == "" {
					id = d.Node.Name
				}
				missingUVObjs[id] = true
			}
		})
	}
	over := func(msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBudgetExceeded, Stage: diag.StageScene, File: s.Path, Message: msg, Fix: fix})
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

	if opts.MaxVertices > 0 && st.Vertices > opts.MaxVertices {
		over(fmt.Sprintf("vertex count %d exceeds game budget %d", st.Vertices, opts.MaxVertices), "decimate geometry, or weld UV seams and hard edges that split vertices")
	}

	if opts.MaxDrawCalls > 0 && st.DrawCalls > opts.MaxDrawCalls {
		over(fmt.Sprintf("draw calls %d (one per mesh part) exceed game budget %d", st.DrawCalls, opts.MaxDrawCalls), "merge parts that share a material into one mesh, or share materials through a texture atlas")
	}

	if opts.MaxTextureSize > 0 {
		for _, t := range st.Textures {
			if max(t.Width, t.Height) > opts.MaxTextureSize {
				over(fmt.Sprintf("texture %q is %dx%d, larger than the game budget's %d", t.Name, t.Width, t.Height, opts.MaxTextureSize), fmt.Sprintf("bake or resize it to at most %d texels a side", opts.MaxTextureSize))
			}
		}
	}

	if mb := float64(st.CompressedTextureBytes) / (1 << 20); opts.MaxTextureMB > 0 && mb > opts.MaxTextureMB {
		over(fmt.Sprintf("textures take an estimated %.1f MiB of GPU memory block-compressed with mips (%.1f MiB as RGBA8), over the game budget's %g MiB", mb, float64(st.TextureBytes)/(1<<20), opts.MaxTextureMB), "share textures across materials, pack maps into fewer images or lower their resolution")
	}

	if opts.MaxTexelSpread > 0 && st.TexelSpread > opts.MaxTexelSpread {
		lo, hi, _ := scenecore4.DensityRange(st.TexelDensity)
		l, h := st.TexelDensity[lo], st.TexelDensity[hi]
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeTexelDensitySpread,
			Stage:    diag.StageScene,
			File:     s.Path,
			Object:   l.Object,
			Message:  fmt.Sprintf("texel density spreads %.3gx across parts, over %g: %s has %.4g texels/m and %s %.4g", st.TexelSpread, opts.MaxTexelSpread, l.Label(), l.TexelsPerMetre, h.Label(), h.TexelsPerMetre),
			Fix:      "scale the low part's UV islands up or give it a larger texture, so every part has about the same texels per metre",
		})
	}

	if opts.PBRRanges {
		ds = append(ds, pbrFindings(s)...)
	}

	if opts.MaxMaterials > 0 && st.Materials > opts.MaxMaterials {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeBudgetExceeded,
			Stage:    diag.StageScene,
			File:     s.Path,
			Message:  fmt.Sprintf("material count %d exceeds game budget %d", st.Materials, opts.MaxMaterials),
			Fix:      "share materials across parts or bake textures into an atlas to reduce draw calls",
		})
	}

	if opts.MaxBones > 0 {
		bones := scenecore6.SkinJointCount(s.Built)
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
				Fix:      "author UVs where the part is made: -unwrap-uv on kiln cad or kiln sculpt, bakePBR: true on an assembly part, or kiln mesh -unwrap-uv on an imported mesh whose parts sample no textures",
			})
		}
	}

	if opts.RequireWatertight {
		topo := sceneclothedit2.AnalyzeTopology(s)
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
		if bounds, ok, _ := scenecore8.TargetBounds(s.Built, ""); ok {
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

// Merge returns o with every limit x sets (above zero) in place of o's and every rule x requires added.
func (o BudgetOptions) Merge(x BudgetOptions) BudgetOptions {
	setInt := func(dst *int, v int) {
		if v > 0 {
			*dst = v
		}
	}
	setFloat := func(dst *float64, v float64) {
		if v > 0 {
			*dst = v
		}
	}
	setInt(&o.MaxTriangles, x.MaxTriangles)
	setInt(&o.MaxMaterials, x.MaxMaterials)
	setInt(&o.MaxBones, x.MaxBones)
	setInt(&o.MaxVertices, x.MaxVertices)
	setInt(&o.MaxDrawCalls, x.MaxDrawCalls)
	setInt(&o.MaxTextureSize, x.MaxTextureSize)
	setFloat(&o.MaxTextureMB, x.MaxTextureMB)
	setFloat(&o.MaxTexelSpread, x.MaxTexelSpread)
	o.RequireUV = o.RequireUV || x.RequireUV
	o.RequireWatertight = o.RequireWatertight || x.RequireWatertight
	o.RequireGrounded = o.RequireGrounded || x.RequireGrounded
	o.PBRRanges = o.PBRRanges || x.PBRRanges
	return o
}

// Invalid reports whether a limit of o is negative or not a finite number.
func (o BudgetOptions) Invalid() bool {
	bad := func(v float64) bool { return v < 0 || math.IsNaN(v) || math.IsInf(v, 0) }
	return o.MaxTriangles < 0 || o.MaxMaterials < 0 || o.MaxBones < 0 || o.MaxVertices < 0 || o.MaxDrawCalls < 0 || o.MaxTextureSize < 0 || bad(o.MaxTextureMB) || bad(o.MaxTexelSpread)
}
