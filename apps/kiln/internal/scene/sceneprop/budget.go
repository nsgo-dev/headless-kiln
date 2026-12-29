package sceneprop

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BudgetOptions configures game-asset budget and readiness checks run by CheckBudget.
type BudgetOptions struct {
	MaxTriangles int
	MaxMaterials int
	MaxBones     int
	// MaxSkinJoints limits the joints of each skin, the bones one draw call deforms with; MaxBones limits all the skins' joints together.
	MaxSkinJoints int
	MaxVertices   int
	MaxDrawCalls  int
	// MaxTextureSize limits the longer side of every texture in texels; MaxTextureMB limits AssetStats.CompressedTextureBytes in MiB.
	MaxTextureSize int
	MaxTextureMB   float64
	// MaxTexelSpread limits the highest part texel density over the lowest.
	MaxTexelSpread    float64
	RequireUV         bool
	RequireWatertight bool
	RequireGrounded   bool
	// RequireWholeWatertight, NoNonManifold and NoDegenerate judge all visible meshes welded together by position, where RequireWatertight judges each object: they must close with consistent winding, share no edge among more than two triangles, and have no triangle without area or whose corners weld together, and no vertex that is not finite. RequireUnitUV keeps every UV0 in [0,1].
	RequireWholeWatertight, NoNonManifold, NoDegenerate, RequireUnitUV bool
	// PBRRanges warns on base colours outside the PBR albedo range and on metalness that is neither 0 nor 1.
	PBRRanges bool
	// MaxFileMB, MaxVRAMMB and MaxInfluences limit a model's .glb: its size in MiB, the GPU memory of its geometry and mipmapped RGBA8 textures in MiB, and the bone influences of a vertex. CheckBudget leaves them to the caller, which measures the .glb.
	MaxFileMB     float64
	MaxVRAMMB     float64
	MaxInfluences int
	// Profile is the platform profile a budget preset names; the caller adds that profile's game-readiness checks and score.
	Profile string
}

// Active reports whether at least one budget rule is enabled.
func (o BudgetOptions) Active() bool {
	return o.MaxTriangles > 0 || o.MaxMaterials > 0 || o.MaxBones > 0 || o.MaxVertices > 0 || o.MaxDrawCalls > 0 || o.MaxTextureSize > 0 || o.MaxTextureMB > 0 || o.MaxTexelSpread > 0 ||
		o.RequireUV || o.RequireWatertight || o.RequireGrounded || o.PBRRanges || o.wholeMesh() ||
		o.MaxFileMB > 0 || o.MaxVRAMMB > 0 || o.MaxInfluences > 0 || o.MaxSkinJoints > 0 || o.Profile != ""
}

// wholeMesh reports whether o has a rule on the visible meshes taken together.
func (o BudgetOptions) wholeMesh() bool {
	return o.RequireWholeWatertight || o.NoNonManifold || o.NoDegenerate || o.RequireUnitUV
}

// GLBLimits reports whether o sets a limit only a model's .glb can be measured against: MaxFileMB, MaxVRAMMB or MaxInfluences.
func (o BudgetOptions) GLBLimits() bool {
	return o.MaxFileMB > 0 || o.MaxVRAMMB > 0 || o.MaxInfluences > 0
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

	if opts.MaxSkinJoints > 0 {
		for _, r := range scenecore5.SceneSkins(s.Built) {
			if n := len(r.Skin.Joints); n > opts.MaxSkinJoints {
				ds = append(ds, diag.Diagnostic{
					Severity: diag.Error,
					Code:     diag.CodeBudgetExceeded,
					Stage:    diag.StageScene,
					File:     s.Path,
					Object:   r.Object,
					Message:  fmt.Sprintf("skin of %q has %d joints, over the game budget's %d per skin", r.Object, n, opts.MaxSkinJoints),
					Fix:      fmt.Sprintf("split its draws into skins of at most %d joints (kiln glbopt -max-joints %d), or merge minor joints", opts.MaxSkinJoints, opts.MaxSkinJoints),
				})
			}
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

	if opts.wholeMesh() {
		ds = append(ds, wholeMeshFindings(s, opts)...)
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

// wholeMeshFindings checks opts' rules on all visible meshes of s welded together.
func wholeMeshFindings(s *sceneclothedit1.Scene, opts BudgetOptions) []diag.Diagnostic {
	t := scenetopology.AnalyzeModel(s.Built)
	var ds []diag.Diagnostic
	fail := func(code, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageScene, File: s.Path, Message: msg, Fix: fix})
	}
	if opts.RequireWholeWatertight && (!t.Watertight || t.InconsistentEdges > 0) {
		var fixes []string
		if t.BoundaryEdges > 0 {
			fixes = append(fixes, "close open borders with kiln cap")
		}
		if t.NonManifoldEdges > 0 {
			fixes = append(fixes, "separate parts that only touch, drop doubled faces with kiln meshclean, or rebuild the model as one surface with kiln remesh")
		}
		// An edge of more than two triangles counts as inconsistent as well, so only one beyond those is a matter of winding.
		if t.InconsistentEdges > t.NonManifoldEdges {
			fixes = append(fixes, "make the winding consistent with kiln meshclean -orient")
		}
		fail(diag.CodeAssetNotWatertight, fmt.Sprintf("the meshes welded together are not watertight (boundary=%d, non-manifold=%d, inconsistent=%d, triangles=%d)", t.BoundaryEdges, t.NonManifoldEdges, t.InconsistentEdges, t.Triangles),
			fixInModel(s.Path, strings.Join(append(fixes, "kiln inspect -topology measures each object"), "; ")))
	}
	if opts.NoNonManifold && t.NonManifoldEdges > 0 {
		fail(diag.CodeAssetTopology, fmt.Sprintf("%d edges of the meshes welded together are shared by more than two triangles", t.NonManifoldEdges),
			fixInModel(s.Path, "remove doubled and internal faces with kiln meshclean, or separate parts that only touch; kiln inspect -topology measures each object"))
	}
	if opts.NoDegenerate {
		ds = append(ds, degenerateFindings(s.Path, t, diag.Error)...)
	}
	if opts.RequireUnitUV && t.UVsOutsideUnit > 0 {
		fail(diag.CodeAssetUVBounds, fmt.Sprintf("%d vertices have a UV0 outside [0,1]", t.UVsOutsideUnit), fixInModel(s.Path, "pack the UVs into the unit square with kiln uv -pack, or leave the rule out for a tiling texture"))
	}
	return ds
}

// fixInModel is fix, which names commands that edit a model, for the model at path: a file that Kiln builds a model from is built first, since those commands cannot edit it.
func fixInModel(path, fix string) string {
	for _, k := range [][2]string{{".cad", "cad"}, {".sculpt", "sculpt"}, {".assembly", "assemble"}} {
		if strings.HasSuffix(path, k[0]+".yaml") || strings.HasSuffix(path, k[0]+".yml") {
			return "build the file with kiln " + k[1] + " and work on the model it writes: " + fix
		}
	}
	return fix
}

// DegenerateFindings reports at severity what NoDegenerate fails a model for: triangles without area and vertices that are not finite in the visible meshes of s.
func DegenerateFindings(s *sceneclothedit1.Scene, severity string) []diag.Diagnostic {
	if s == nil || s.Built == nil {
		return nil
	}
	return degenerateFindings(s.Path, scenetopology.AnalyzeModel(s.Built), severity)
}

// degenerateFindings is DegenerateFindings on the topology t of the model at path.
func degenerateFindings(path string, t *scenetopology.ModelTopology, severity string) []diag.Diagnostic {
	if t.DegenerateTriangles == 0 && t.NonFiniteVertices == 0 {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: severity, Code: diag.CodeAssetTopology, Stage: diag.StageScene, File: path,
		Message: fmt.Sprintf("%d of %d triangles have no area, corners at one place or a vertex that is not finite, and %d of %d vertices are not finite", t.DegenerateTriangles, t.Triangles, t.NonFiniteVertices, t.Vertices),
		Fix:     fixInModel(path, "remove them with kiln meshclean, which keeps a closed surface closed"),
	}}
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
	setFloat(&o.MaxFileMB, x.MaxFileMB)
	setFloat(&o.MaxVRAMMB, x.MaxVRAMMB)
	setInt(&o.MaxInfluences, x.MaxInfluences)
	setInt(&o.MaxSkinJoints, x.MaxSkinJoints)
	if x.Profile != "" {
		o.Profile = x.Profile
	}
	o.RequireUV = o.RequireUV || x.RequireUV
	o.RequireWatertight = o.RequireWatertight || x.RequireWatertight
	o.RequireGrounded = o.RequireGrounded || x.RequireGrounded
	o.RequireWholeWatertight = o.RequireWholeWatertight || x.RequireWholeWatertight
	o.NoNonManifold = o.NoNonManifold || x.NoNonManifold
	o.NoDegenerate = o.NoDegenerate || x.NoDegenerate
	o.RequireUnitUV = o.RequireUnitUV || x.RequireUnitUV
	o.PBRRanges = o.PBRRanges || x.PBRRanges
	return o
}

// Invalid reports whether a limit of o is negative or not a finite number.
func (o BudgetOptions) Invalid() bool {
	bad := func(v float64) bool { return v < 0 || math.IsNaN(v) || math.IsInf(v, 0) }
	return o.MaxTriangles < 0 || o.MaxMaterials < 0 || o.MaxBones < 0 || o.MaxVertices < 0 || o.MaxDrawCalls < 0 || o.MaxTextureSize < 0 || bad(o.MaxTextureMB) || bad(o.MaxTexelSpread) ||
		o.MaxInfluences < 0 || o.MaxSkinJoints < 0 || bad(o.MaxFileMB) || bad(o.MaxVRAMMB)
}
