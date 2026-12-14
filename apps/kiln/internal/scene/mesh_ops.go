package scene

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/meshrepair"
)

// MeshProcessOptions configures ApplyMeshModifiers.
type MeshProcessOptions struct {
	// Repair welds, cleans, orients and closes each object's surface (repairMeshes) before any other modifier runs.
	Repair bool
	// Cleanup drops what a generator leaves around a model, such as floating islands and faces no one can see (cleanupMeshes), after Repair and before the other modifiers. It only removes triangles, so it runs on skinned parts and parts with morph targets alike.
	Cleanup         CleanupOptions
	SubdivideLevels int     // 0 disables; 1..3 runs Loop subdivision
	DecimateRatio   float32 // (0, 1) fraction of triangles to keep
	TargetTriangles int     // explicit per-part target triangles (>0 overrides DecimateRatio)
	MaxError        float32 // optional QEM error bound
	// FreeSeams decimates parts with UVs across their UV seams and maps the result back into the source's charts (reprojectUVs), so a part cut into many charts reaches small budgets with the texture it has.
	FreeSeams     bool
	Organic       OrganicDeformOptions
	Modifiers     MeshModifiersOptions
	UnwrapUV      bool    // generate non-overlapping planar UV charts via lightbake.UnwrapMesh
	Center        bool    // shift X/Z (or X/Y/Z if !Ground) bounds center to origin
	Ground        bool    // shift Y so bounds minY == 0
	NormalizeSize float32 // when > 0, uniformly scale max bounding-box extent to this value (metres)
	// JoinParts decimates the parts of each drawable as one mesh, keeping the borders between them (decimateJoined), so parts split from one surface, as kiln mesh -toon splits a character, share the budget as that surface would and still meet; TargetTriangles then budgets all the visible geometry, shared among the drawables by their triangles.
	JoinParts bool
	// NormalizeHeight, when > 0, uniformly scales the model so its Y extent, a standing figure's height, is this many metres, however far arms, a prop or a skirt reach sideways; it excludes NormalizeSize.
	NormalizeHeight float32
	// UnwrapAtlasSize, when > 0, packs each part's UV charts to fill a texture of UnwrapAtlasSize texels per side, doubling it up to UnwrapAtlasMax while they do not fit, with enough padding between charts for a baked texture's dilation, instead of the default 16 texels per metre in a grid of at most 1024 texels. A part whose charts do not fit UnwrapAtlasMax is refused with an *AtlasTooSmallError.
	UnwrapAtlasSize int
	UnwrapAtlasMax  int
	// UnwrapMinTexelsPerUnit, with UnwrapAtlasSize, keeps doubling the texture up to UnwrapAtlasMax while the charts fit but cover each unit of the mesh's surface, in the units of the mesh before NormalizeSize scales it, with fewer texels than this along a side; 0 keeps the smallest size that fits.
	UnwrapMinTexelsPerUnit float64
	// UVTile, when both are positive, makes UnwrapUV give each triangle box-projected UVs from its world (rest) position instead of packed charts: one repeat of a tileable texture every UVTile[0] metres along U and UVTile[1] along V (TileProjectUV), so its texel density follows the surface's size.
	UVTile [2]float64
	// UVTrim, when set, makes UnwrapUV map each part's faces onto one strip of a trim sheet instead (TrimProjectUV).
	UVTrim *TrimBand
	// UnwrapUnfold makes UnwrapUV chart each smooth region by unfolding it flat (unfoldUnwrapper) rather than projecting it onto planes, so a curved CAD face such as a cylinder, fillet or revolve becomes one chart at an even texel density.
	UnwrapUnfold bool
}

// MeshProcessReport summarises before/after geometry counts and transforms from ApplyMeshModifiers.
type MeshProcessReport struct {
	BeforeTriangles int     `json:"beforeTriangles"`
	AfterTriangles  int     `json:"afterTriangles"`
	BeforeVertices  int     `json:"beforeVertices"`
	AfterVertices   int     `json:"afterVertices"`
	UVCharts        int     `json:"uvCharts,omitempty"`
	ScaleApplied    float64 `json:"scaleApplied,omitempty"`
	OffsetApplied   *Vec    `json:"offsetApplied,omitempty"`
	// UVCoverage is the smallest fraction of the [0,1] UV square any unwrapped part's charts cover, so a part packed into a corner of its texture shows here.
	UVCoverage float64 `json:"uvCoverage,omitempty"`
	// UVAtlasSize is, with MeshProcessOptions.UnwrapAtlasSize, the largest texture size in texels any part's charts were packed for.
	UVAtlasSize int `json:"-"`
	// Transform is the unrounded world-space similarity normalize-size, center and ground applied (the offset times the uniform scale), the identity when none ran, so a caller can map a modified vertex back to where it came from.
	Transform math3d.Mat4 `json:"-"`
	// Repair counts what MeshProcessOptions.Repair changed and the open and non-manifold edges it left.
	Repair *meshrepair.Report `json:"repair,omitempty"`
	// Cleanup counts what MeshProcessOptions.Cleanup dropped.
	Cleanup *CleanupReport `json:"cleanup,omitempty"`
	// Protected are the spheres a protected decimation weighted, presets resolved (see ApplyMeshModifiersProtected).
	Protected []ProtectRegion `json:"protected,omitempty"`
}

// SnapshotDrawableMeshes captures a deep copy of every drawable's parts in b, with their joint influences and morph targets, and of every skin's inverse bind matrices, and returns a closure that restores them verbatim (used for generating multiple LOD levels from the same base mesh).
func SnapshotDrawableMeshes(b *scenemodel.Built) func() {
	if b == nil {
		return func() {}
	}
	type partSnap struct {
		// part keeps what the exported fields leave out, such as the part's morph targets, which a decimation replaces.
		part         scenemodel.Part
		mesh         render3d.Mesh
		meshID       uint32
		vertexColors []math3d.Vec4
		lods         []scenemodel.PartLOD
		skin         *scenemodel.PartSkin
	}
	snaps := make([][]partSnap, len(b.Drawables))
	ibms := map[*scenemodel.Skin][]math3d.Mat4{}
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Skin != nil {
			if _, ok := ibms[d.Skin]; !ok {
				ibms[d.Skin] = append([]math3d.Mat4(nil), d.Skin.InverseBind...)
			}
		}
		ps := make([]partSnap, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			ps[pi] = partSnap{
				part:         *p,
				mesh:         cloneMesh(p.Mesh),
				meshID:       p.MeshID,
				vertexColors: append([]math3d.Vec4(nil), p.VertexColors...),
				lods:         append([]scenemodel.PartLOD(nil), p.LODs...),
				skin:         clonePartSkin(p.Skin),
			}
		}
		snaps[di] = ps
	}
	return func() {
		for sk, ibm := range ibms {
			sk.InverseBind = append([]math3d.Mat4(nil), ibm...)
		}
		for di, d := range b.Drawables {
			if d == nil || di >= len(snaps) {
				continue
			}
			for pi := range d.Parts {
				if pi >= len(snaps[di]) {
					continue
				}
				s := snaps[di][pi]
				d.Parts[pi] = s.part
				p := &d.Parts[pi]
				p.Mesh = cloneMesh(s.mesh)
				p.MeshID = s.meshID
				p.VertexColors = append([]math3d.Vec4(nil), s.vertexColors...)
				p.LODs = append([]scenemodel.PartLOD(nil), s.lods...)
				p.Skin = clonePartSkin(s.skin)
			}
		}
	}
}

// meshMutator stores new geometry on parts under fresh MeshIDs, so ExportGLB never shares accessors between a mutated part and another.
type meshMutator struct {
	next uint32
}

// set stores m, its vertex colours vc (nil when the part has none) and its joint influences skin (nil when it has none) as part pi of d's new geometry. It refuses, naming modifier, a skin that does not give every vertex its influences.
func (mm *meshMutator) set(d *scenemodel.Drawable, pi int, m render3d.Mesh, vc []math3d.Vec4, skin *scenemodel.PartSkin, modifier string) error {
	if n := len(m.Positions); skin != nil && (len(skin.Joints) != n || len(skin.Weights) != n) {
		return &MeshModifierError{Object: d.Object, Part: pi, Modifier: modifier, Msg: fmt.Sprintf("the result has %d vertices but %d joint and %d weight entries", n, len(skin.Joints), len(skin.Weights))}
	}
	p := &d.Parts[pi]
	p.Mesh = m
	p.MeshID = mm.next
	mm.next++
	p.LODs = nil
	p.VertexColors = vc
	p.Skin = skin
	return nil
}

// firstModifier names the first modifier opts runs, for refusals that apply to any of them.
func (opts MeshProcessOptions) firstModifier() string {
	switch {
	case opts.Repair:
		return "-repair"
	case opts.Cleanup.Active():
		return "-cleanup"
	case opts.SubdivideLevels > 0:
		return "-subdivide"
	case opts.Organic.MirrorAxis != "":
		return "-mirror"
	case opts.Organic.SmoothIterations > 0:
		return "-smooth"
	case opts.Organic.TaperAxis != "" && opts.Organic.TaperFactor != 0:
		return "-taper"
	case opts.Organic.TwistAxis != "" && opts.Organic.TwistDeg != 0:
		return "-twist"
	case opts.Organic.BendAxis != "" && opts.Organic.BendDeg != 0:
		return "-bend"
	case opts.TargetTriangles > 0:
		return "-target-tris"
	case opts.DecimateRatio > 0 && opts.DecimateRatio < 1:
		return "-decimate"
	case opts.NormalizeSize > 0:
		return "-normalize-size"
	case opts.NormalizeHeight > 0:
		return "-normalize-height"
	case opts.Center:
		return "-center"
	case opts.Ground:
		return "-ground"
	case opts.UnwrapUV:
		return "-unwrap-uv"
	case opts.Modifiers.firstLabel() != "":
		return opts.Modifiers.firstLabel()
	}
	return ""
}

// checkMeshModifiers refuses, before anything changes, a modifier that would lose data a visible part carries: -repair or -mirror on a skinned part (its joints cannot be mirrored without a left/right joint map), -repair or an organic modifier on a part with morph targets, -unwrap-uv on a part whose material samples a texture map through its UVs, and any modifier on a part whose skin does not give every vertex its influences.
func checkMeshModifiers(b *scenemodel.Built, opts MeshProcessOptions) error {
	first := opts.firstModifier()
	if first == "" {
		return nil
	}
	// Repair regroups an object's parts and the organic modifiers move vertices off the surface the targets were measured on, so neither can carry morph targets.
	morphRefused := ""
	switch {
	case opts.Repair:
		morphRefused = "-repair"
	case opts.Organic.active():
		morphRefused = opts.Organic.label()
	case opts.Modifiers.morphRefused() != "":
		morphRefused = opts.Modifiers.morphRefused()
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin != nil && !skinLengthsMatch(p) {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: first, Msg: fmt.Sprintf("its skin has %d joint and %d weight entries for %d vertices", len(p.Skin.Joints), len(p.Skin.Weights), len(p.Mesh.Positions))}
			}
			if p.Skin != nil && opts.Repair {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-repair", Msg: "the part is skinned, and repair welds and fills its rest pose without joint influences for the new vertices"}
			}
			if p.Skin != nil && opts.Organic.MirrorAxis != "" {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-mirror", Msg: "the part is skinned, and its joint influences cannot be mirrored without a map from left to right joints"}
			}
			if p.Skin != nil && opts.Modifiers.hasArray() {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-array", Msg: "the part is skinned, and instanced copies have no corresponding duplicated joints"}
			}
			if morphRefused != "" && len(d.MorphTargetNames()) > 0 {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: morphRefused, Msg: "the part has morph targets, which " + morphRefused + " cannot carry; deform the model before its shapes are added"}
			}
			if opts.UnwrapUV && materialHasTextureMap(p.Material) {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-unwrap-uv", Msg: "the part's material samples texture maps through its UVs, which an unwrap would replace"}
			}
		}
	}
	return nil
}

// ApplyMeshModifiers applies, in this order, repair, subdivision, the organic modifiers (mirror, smooth, taper, twist, bend), QEM decimation, world-space centering/grounding/normalization, and automatic UV unwrapping to every visible drawable in b, assigning fresh unique MeshIDs to mutated parts.
//
// Skinned parts keep their skins: subdivision smooths the joint influences with the Loop stencils of the positions, decimation keeps each surviving vertex's, the organic deformers work on the rest pose in world space and map the result back into the skin's bind space, and centering, grounding and normalization move the joints and inverse bind matrices with the vertices. Tangents are regenerated on every changed part that had them, or whose material has a normal map, when it has UVs. A modifier that would lose a skin or a texture map's UVs is refused with a *MeshModifierError before anything changes.
func ApplyMeshModifiers(b *scenemodel.Built, opts MeshProcessOptions) (MeshProcessReport, error) {
	return ApplyMeshModifiersCtx(context.Background(), b, opts)
}

// ApplyMeshModifiersCtx is ApplyMeshModifiers that stops promptly when ctx is cancelled.
func ApplyMeshModifiersCtx(ctx context.Context, b *scenemodel.Built, opts MeshProcessOptions) (MeshProcessReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return MeshProcessReport{}, err
	}
	if b == nil {
		return MeshProcessReport{}, fmt.Errorf("scene is not built")
	}
	rep := MeshProcessReport{Transform: math3d.Mat4Identity()}
	if err := checkMeshModifiers(b, opts); err != nil {
		return rep, err
	}
	countGeo := func() (tris, verts int) {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				m := d.Parts[pi].Mesh
				verts += len(m.Positions)
				if len(m.Indices) >= 3 {
					tris += len(m.Indices) / 3
				} else {
					tris += len(m.Positions) / 3
				}
			}
		}
		return tris, verts
	}
	rep.BeforeTriangles, rep.BeforeVertices = countGeo()

	// Find highest existing MeshID so mutated parts get distinct IDs for ExportGLB accessor deduplication.
	mm := &meshMutator{next: 1}
	type tangentNeed struct {
		meshID uint32
		need   bool
	}
	tangents := map[*scenemodel.Part]tangentNeed{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.next {
				mm.next = p.MeshID + 1
			}
			tangents[p] = tangentNeed{meshID: p.MeshID, need: len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil}
		}
	}

	// Morph targets ride onto the new vertices of subdivision, decimation and unwrapping, and follow the similarity of normalize-size, center and ground, as joint influences and colours do; see carryMorphs.
	carry := newMorphCarrier(b)

	// 0. Repair each object's surface before anything works on it.
	if opts.Repair {
		r, err := repairMeshes(b, mm)
		if err != nil {
			return rep, err
		}
		rep.Repair = &r
	}

	// 0b. Drop generator debris and hidden faces before anything spends work or triangles on them.
	if opts.Cleanup.Active() {
		r, err := cleanupMeshes(ctx, b, mm, opts.Cleanup)
		if err != nil {
			return rep, err
		}
		rep.Cleanup = &r
	}

	// 0c. Standalone vertex welding by distance before subdivision, deformations or decimation.
	if opts.Modifiers.hasWeld() {
		if err := applyWeldModifier(ctx, b, opts.Modifiers.WeldDistance, mm); err != nil {
			return rep, err
		}
	}

	// 1. Subdivide each visible part in local space.
	if opts.SubdivideLevels > 0 {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if p.Skin != nil {
					sm, vc, skin, err := subdivideSkinnedPart(p.Mesh, opts.SubdivideLevels, p.Skin, p.VertexColors)
					if err != nil {
						return rep, fmt.Errorf("%s part %d subdivide: %w", d.Object, pi, err)
					}
					if err := mm.set(d, pi, sm, vc, skin, "-subdivide"); err != nil {
						return rep, err
					}
					continue
				}
				sm, ex, err := subdivideWithExtras(p.Mesh, opts.SubdivideLevels, vertexExtras{Colors: p.VertexColors})
				if err != nil {
					return rep, fmt.Errorf("%s part %d subdivide: %w", d.Object, pi, err)
				}
				if err := mm.set(d, pi, sm, ex.Colors, nil, "-subdivide"); err != nil {
					return rep, err
				}
			}
		}
	}

	// 1b. Apply organic symmetry, Taubin smoothing, and taper/twist/bend deformations before decimating, so -mirror cannot double a -target-tris or -decimate budget and smoothing works on the full-resolution surface (the order the -lods path already uses).
	if opts.Organic.active() {
		if err := applyOrganicModifiersCtx(ctx, b, opts.Organic, mm); err != nil {
			return rep, err
		}
	}

	// 1b2. Apply procedural displacement, shrinkwrap, solidify, and array modifiers before decimation.
	if opts.Modifiers.hasDeformOrTopology() {
		if err := applyDeformAndTopologyModifiers(ctx, b, opts.Modifiers, mm); err != nil {
			return rep, err
		}
	}

	// 1c. QEM-decimate each visible part to the requested budget.
	if opts.TargetTriangles > 0 || (opts.DecimateRatio > 0 && opts.DecimateRatio < 1) {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		label := "-decimate"
		if opts.TargetTriangles > 0 {
			label = "-target-tris"
		}
		sopts := render3d.SimplifyOptions{
			Ratio:           opts.DecimateRatio,
			TargetTriangles: opts.TargetTriangles,
			MaxError:        opts.MaxError,
		}
		var joinedBudget map[*scenemodel.Drawable]int
		if opts.JoinParts && opts.TargetTriangles > 0 {
			joinedBudget = joinedTargets(b, opts.TargetTriangles)
		}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			sopts := sopts
			if joinedBudget != nil {
				tris := 0
				for pi := range d.Parts {
					tris += len(d.Parts[pi].Mesh.Indices) / 3
				}
				target := joinedBudget[d]
				if tris == 0 || target >= tris {
					continue
				}
				sopts.TargetTriangles = max(target, 1)
				if !joinable(d) {
					// Parts decimated one by one share the drawable's budget as one ratio.
					sopts.TargetTriangles, sopts.Ratio = 0, float32(max(target, 1))/float32(tris)
				}
			}
			if opts.JoinParts && joinable(d) {
				if err := ctx.Err(); err != nil {
					return rep, err
				}
				if err := decimateJoined(d, sopts, mm, label); err != nil {
					return rep, fmt.Errorf("%s decimate: %w", d.Object, err)
				}
				continue
			}
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return rep, err
				}
				p := &d.Parts[pi]
				in := p.Mesh
				n := len(in.Positions)
				free := opts.FreeSeams && n > 0 && len(in.UVs) == n && len(in.UV2s) == 0
				if free {
					in = cloneMesh(in)
					in.UVs, in.Tangents = nil, nil
				}
				var (
					sm   render3d.Mesh
					vc   []math3d.Vec4
					skin = p.Skin
					err  error
				)
				if partSkinned(d, p) {
					sm, vc, skin, err = simplifySkinnedPart(in, p.Skin, len(d.Skin.Joints), sopts, p.VertexColors)
				} else {
					var ex vertexExtras
					sm, ex, err = simplifyWithExtras(in, sopts, vertexExtras{Colors: p.VertexColors})
					vc = ex.Colors
				}
				if err != nil {
					return rep, fmt.Errorf("%s part %d decimate: %w", d.Object, pi, err)
				}
				if free {
					var srcIdx []int
					k := len(sm.Positions)
					sm, srcIdx = reprojectUVs(p.Mesh, sm)
					vc = expandVec4(vc, srcIdx, k)
					if skin != nil && len(skin.Joints) == k {
						skin = expandSkin(skin, srcIdx)
					}
				}
				if err := mm.set(d, pi, sm, vc, skin, label); err != nil {
					return rep, err
				}
			}
		}
	}

	if err := carry.transfer(); err != nil {
		return rep, err
	}

	// 2. Apply world-space normalize-size / center / ground by baking into vertices on identity nodes when requested.
	if opts.NormalizeSize > 0 || opts.NormalizeHeight > 0 || opts.Center || opts.Ground {
		label := "-center"
		switch {
		case opts.NormalizeSize > 0:
			label = "-normalize-size"
		case opts.NormalizeHeight > 0:
			label = "-normalize-height"
		case !opts.Center:
			label = "-ground"
		}
		if bounds, ok := RestWorldBounds(b); ok {
			scale := float32(1)
			if opts.NormalizeSize > 0 {
				sz := bounds.Size()
				maxDim := max(sz.X, max(sz.Y, sz.Z))
				if maxDim > 1e-6 {
					scale = opts.NormalizeSize / maxDim
				}
				rep.ScaleApplied = round4Topo(float64(scale))
			} else if opts.NormalizeHeight > 0 {
				if sy := bounds.Size().Y; sy > 1e-6 {
					scale = opts.NormalizeHeight / sy
				}
				rep.ScaleApplied = round4Topo(float64(scale))
			}
			// Scaled bounds before translation.
			scaledMin := bounds.Min.Scale(scale)
			scaledCenter := bounds.Center().Scale(scale)
			var offset math3d.Vec3
			if opts.Center {
				offset.X = -scaledCenter.X
				offset.Z = -scaledCenter.Z
				if !opts.Ground {
					offset.Y = -scaledCenter.Y
				}
			}
			if opts.Ground {
				offset.Y = -scaledMin.Y
			}
			if offset.LenSq() > 1e-12 {
				v := Vec{round4Topo(float64(offset.X)), round4Topo(float64(offset.Y)), round4Topo(float64(offset.Z))}
				rep.OffsetApplied = &v
			}
			frames := carry.restFrames()
			if err := applySimilarity(b, mm, scale, offset, label); err != nil {
				return rep, err
			}
			if err := carry.similarity(frames, scale); err != nil {
				return rep, err
			}
			rep.Transform = math3d.Translate(offset).Mul(math3d.Scale(math3d.Vec3{X: scale, Y: scale, Z: scale}))
		}
	}

	// 3. Auto-UV unwrap in world scale if requested.
	if opts.UnwrapUV {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		jms := map[*scenemodel.Skin][]math3d.Mat4{}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
				continue
			}
			wm := d.Node.WorldMatrix()
			for pi := range d.Parts {
				if err := ctx.Err(); err != nil {
					return rep, err
				}
				p := &d.Parts[pi]
				src, srcWM := p.Mesh, wm
				if partSkinned(d, p) {
					// Chart a skinned part at its rest world positions, which glTF reaches through the joints rather than the node.
					srcWM = math3d.Mat4Identity()
					if !d.Skin.WorldSpace {
						jm, ok := jms[d.Skin]
						if !ok {
							jm = skinRestJointMatrices(d.Skin)
							jms[d.Skin] = jm
						}
						src = cloneMesh(p.Mesh)
						for v, pos := range src.Positions {
							src.Positions[v] = blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
						}
					}
				}
				var res lightbake.UnwrapResult
				var err error
				tiled := opts.UVTrim != nil || opts.UVTile[0] > 0 && opts.UVTile[1] > 0
				if opts.UVTrim != nil {
					res = TrimProjectUV(src, srcWM, *opts.UVTrim)
				} else if tiled {
					res = TileProjectUV(src, srcWM, opts.UVTile)
				} else if opts.UnwrapAtlasSize > 0 {
					var size int
					// The density is asked of the mesh before the similarity of step 2, whose uniform scale is the transform's first entry.
					res, size, err = unwrapForAtlas(src, srcWM, opts.UnwrapAtlasSize, max(opts.UnwrapAtlasMax, opts.UnwrapAtlasSize), opts.UnwrapMinTexelsPerUnit/float64(rep.Transform[0]), opts.UnwrapUnfold)
					if err != nil {
						if ae, ok := errors.AsType[*AtlasTooSmallError](err); ok {
							ae.Object, ae.Part = d.Object, pi
						}
						return rep, err
					}
					rep.UVAtlasSize = max(rep.UVAtlasSize, size)
				} else {
					res, err = lightbake.UnwrapMesh(src, srcWM, 16, 2, 1024)
					if err == nil && opts.UnwrapUnfold {
						var ures lightbake.UnwrapResult
						if ures, err = newUnfoldUnwrapper(src, srcWM).unwrap(16, 2, 1024); err == nil {
							res = betterUnwrap(src, srcWM, res, ures, 1024)
						}
					}
				}
				if err != nil {
					return rep, fmt.Errorf("%s part %d unwrap-uv: %w", d.Object, pi, err)
				}
				m, srcIdx, err := applyUnwrappedUV(p.Mesh, res, opts.UnwrapAtlasSize > 0 || tiled)
				if err != nil {
					return rep, fmt.Errorf("%s part %d unwrap-uv: %w", d.Object, pi, err)
				}
				if tiled {
					// Repeating UVs leave the unit square, so they are no lightmap channel.
					m.UV2s = nil
				}
				vc, skin := p.VertexColors, p.Skin
				if srcIdx != nil {
					vc = expandVec4(vc, srcIdx, len(p.Mesh.Positions))
					if skin != nil {
						skin = expandSkin(skin, srcIdx)
					}
				}
				if err := mm.set(d, pi, m, vc, skin, "-unwrap-uv"); err != nil {
					return rep, err
				}
				if tiled {
					continue
				}
				cov := uvCoverage(m)
				if rep.UVCharts == 0 || cov < rep.UVCoverage {
					rep.UVCoverage = cov
				}
				rep.UVCharts += len(res.Charts)
			}
		}
	}

	if err := carry.transfer(); err != nil {
		return rep, err
	}

	// 3b. Finalize shading normals (edge split and weighted normals) after decimation, transforms and UV unwrapping, before tangent regeneration.
	if opts.Modifiers.hasShading() {
		if err := applyShadingModifiers(ctx, b, opts.Modifiers, mm); err != nil {
			return rep, err
		}
	}

	// 4. Regenerate tangents, which follow positions, normals and UVs, on every changed part that had them or whose normal map needs them.
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tn, ok := tangents[p]
			n := len(p.Mesh.Positions)
			if !ok || !tn.need || tn.meshID == p.MeshID || n == 0 || len(p.Mesh.UVs) != n {
				continue
			}
			m := p.Mesh
			hadNormals := len(m.Normals) == n
			if err := gltfTangents(&m); err != nil {
				return rep, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
			}
			if !hadNormals {
				m.Normals = nil
			}
			p.Mesh = m
		}
	}

	rep.AfterTriangles, rep.AfterVertices = countGeo()
	return rep, nil
}

// applySimilarity applies the world-space similarity S (uniform scale, then offset) to every visible drawable: rigid parts get their node's world matrix and S baked into their vertices, skinned parts get S applied in their bind space with every joint moved to S times its world matrix and every inverse bind matrix multiplied by S^-1 on the right (so J' * IBM' * S*v = S * J * IBM * v), and the drawables' node chains are reset to the identity.
func applySimilarity(b *scenemodel.Built, mm *meshMutator, scale float32, offset math3d.Vec3, modifier string) error {
	rec := recordJoints(b)
	origWMs := make([]math3d.Mat4, len(b.Drawables))
	for i, d := range b.Drawables {
		if d != nil && d.Node != nil && nodeChainVisible(d.Node) {
			origWMs[i] = d.Node.WorldMatrix()
		}
	}
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := origWMs[i]
		nMat := normalMatrix3(wm)
		flip := mat3Det(wm) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := cloneMesh(p.Mesh)
			vc := p.VertexColors
			if partSkinned(d, p) {
				for vi, pos := range m.Positions {
					m.Positions[vi] = pos.Scale(scale).Add(offset)
				}
			} else {
				for vi, pos := range m.Positions {
					wp := wm.TransformPoint(pos)
					m.Positions[vi] = wp.Scale(scale).Add(offset)
				}
				for vi, n := range m.Normals {
					wn := mulMat3Vec3(nMat, n)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					}
					m.Normals[vi] = wn
				}
				if flip {
					vc = flipMeshWinding(&m, vc)
				}
			}
			if err := mm.set(d, pi, m, vc, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	s := math3d.Translate(offset).Mul(math3d.Scale(math3d.Vec3{X: scale, Y: scale, Z: scale}))
	identity := scale == 1 && offset == (math3d.Vec3{})
	if !identity && len(rec.skins) > 0 {
		sInv := math3d.Scale(math3d.Vec3{X: 1 / scale, Y: 1 / scale, Z: 1 / scale}).Mul(math3d.Translate(offset.Scale(-1)))
		for _, sk := range rec.skins {
			ibm := make([]math3d.Mat4, len(sk.Joints))
			for j := range ibm {
				ibm[j] = math3d.Mat4Identity()
				if j < len(sk.InverseBind) {
					ibm[j] = sk.InverseBind[j]
				}
				ibm[j] = ibm[j].Mul(sInv)
			}
			sk.InverseBind = ibm
		}
	}
	resetAncestors(b)
	if err := rec.restore(s, identity); err != nil {
		return err
	}
	return rebaseRigid(b, mm, modifier)
}

func cloneMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if len(m.Positions) > 0 {
		out.Positions = append([]math3d.Vec3(nil), m.Positions...)
	}
	if len(m.Normals) > 0 {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if len(m.UVs) > 0 {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if len(m.UV2s) > 0 {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if len(m.Tangents) > 0 {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if len(m.Colors) > 0 {
		out.Colors = append([]core.Color(nil), m.Colors...)
	}
	if len(m.Indices) > 0 {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	return out
}

// flipMeshWinding reverses the winding of every triangle of m, which the caller owns, and returns vc, the part's vertex colours, reordered to match: a copy when m is unindexed and its vertices move, vc itself otherwise.
func flipMeshWinding(m *render3d.Mesh, vc []math3d.Vec4) []math3d.Vec4 {
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			m.Indices[i+1], m.Indices[i+2] = m.Indices[i+2], m.Indices[i+1]
		}
		return vc
	}
	n := len(m.Positions)
	if len(vc) == n {
		vc = append([]math3d.Vec4(nil), vc...)
	}
	swap := func(i int) {
		m.Positions[i+1], m.Positions[i+2] = m.Positions[i+2], m.Positions[i+1]
		if len(m.Normals) == n {
			m.Normals[i+1], m.Normals[i+2] = m.Normals[i+2], m.Normals[i+1]
		}
		if len(m.UVs) == n {
			m.UVs[i+1], m.UVs[i+2] = m.UVs[i+2], m.UVs[i+1]
		}
		if len(m.UV2s) == n {
			m.UV2s[i+1], m.UV2s[i+2] = m.UV2s[i+2], m.UV2s[i+1]
		}
		if len(m.Tangents) == n {
			m.Tangents[i+1], m.Tangents[i+2] = m.Tangents[i+2], m.Tangents[i+1]
		}
		if len(m.Colors) == n {
			m.Colors[i+1], m.Colors[i+2] = m.Colors[i+2], m.Colors[i+1]
		}
		if len(vc) == n {
			vc[i+1], vc[i+2] = vc[i+2], vc[i+1]
		}
	}
	for i := 0; i+2 < n; i += 3 {
		swap(i)
	}
	return vc
}

// expandVec4 returns vs re-indexed by srcIdx (one entry per new vertex naming its source vertex), or nil when vs does not hold one value per each of the n source vertices.
func expandVec4(vs []math3d.Vec4, srcIdx []int, n int) []math3d.Vec4 {
	if len(vs) != n || n == 0 {
		return nil
	}
	out := make([]math3d.Vec4, len(srcIdx))
	for i, s := range srcIdx {
		out[i] = vs[s]
	}
	return out
}

// applyUnwrappedUV stores res's UVs on a copy of m as both UV sets. When res is per corner it rebuilds m with a vertex per corner, or with weld a vertex per source vertex and chart (see expandUnwrappedCorners), copying normals and colours, and also returns each new vertex's source vertex in m so the caller can expand per-vertex data kept outside the mesh; otherwise the vertex order is unchanged and srcIdx is nil. Tangents, which follow the UVs, are regenerated when m had them.
func applyUnwrappedUV(m render3d.Mesh, res lightbake.UnwrapResult, weld bool) (out render3d.Mesh, srcIdx []int, err error) {
	hadTangents := len(m.Tangents) == len(m.Positions) && len(m.Tangents) > 0
	if !res.PerCorner && len(res.UV2) == len(m.Positions) {
		out = cloneMesh(m)
		out.UVs = append([]math3d.Vec2(nil), res.UV2...)
		out.UV2s = append([]math3d.Vec2(nil), res.UV2...)
	} else {
		out, srcIdx = expandUnwrappedCorners(m, res, weld)
	}
	if hadTangents {
		if err := gltfTangents(&out); err != nil {
			return render3d.Mesh{}, nil, err
		}
	}
	return out, srcIdx, nil
}

// expandUnwrappedCorners rebuilds m with one vertex per triangle corner carrying res's per-corner UV, so chart seams never smear across shared indices, and returns each new vertex's source vertex. With weld, and when m is indexed and has normals, corners with the same source vertex and UV (one vertex inside one chart) share a vertex instead, which keeps a sculpt baked to a colour texture near its source's vertex count rather than three per triangle; -unwrap-uv alone does not weld, so its output stays byte for byte what it was.
func expandUnwrappedCorners(m render3d.Mesh, res lightbake.UnwrapResult, weld bool) (render3d.Mesh, []int) {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	nVerts := triCount * 3
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, nVerts),
		UVs:       make([]math3d.Vec2, 0, nVerts),
		UV2s:      make([]math3d.Vec2, 0, nVerts),
		Indices:   make([]uint32, 0, nVerts),
	}
	srcIdx := make([]int, 0, nVerts)
	hasNorm := len(m.Normals) == len(m.Positions)
	if hasNorm {
		out.Normals = make([]math3d.Vec3, 0, nVerts)
	}
	hasColor := len(m.Colors) == len(m.Positions) && len(m.Colors) > 0
	if hasColor {
		out.Colors = make([]core.Color, 0, nVerts)
	}
	type cornerKey struct {
		src int
		uv  math3d.Vec2
	}
	var welded map[cornerKey]uint32
	if weld && indexed && hasNorm {
		welded = make(map[cornerKey]uint32, len(m.Positions))
	}
	for ti := range triCount {
		for k := range 3 {
			corner := ti*3 + k
			src := corner
			if indexed {
				src = int(m.Indices[corner])
			}
			if src >= len(m.Positions) {
				continue
			}
			var uv math3d.Vec2
			if corner < len(res.UV2) {
				uv = res.UV2[corner]
			}
			if welded != nil {
				key := cornerKey{src, uv}
				if vi, ok := welded[key]; ok {
					out.Indices = append(out.Indices, vi)
					continue
				}
				welded[key] = uint32(len(out.Positions))
			}
			srcIdx = append(srcIdx, src)
			out.Positions = append(out.Positions, m.Positions[src])
			if hasNorm {
				out.Normals = append(out.Normals, m.Normals[src])
			}
			if hasColor {
				out.Colors = append(out.Colors, m.Colors[src])
			}
			out.UVs = append(out.UVs, uv)
			out.UV2s = append(out.UV2s, uv)
			out.Indices = append(out.Indices, uint32(len(out.Positions)-1))
		}
	}
	if !hasNorm {
		// Compute flat normals so downstream shaders stay valid.
		out.Normals = make([]math3d.Vec3, len(out.Positions))
		for i := 0; i+2 < len(out.Positions); i += 3 {
			n := out.Positions[i+1].Sub(out.Positions[i]).Cross(out.Positions[i+2].Sub(out.Positions[i]))
			if n.LenSq() > 1e-12 {
				n = n.Norm()
			} else {
				n = math3d.Vec3{Y: 1}
			}
			out.Normals[i], out.Normals[i+1], out.Normals[i+2] = n, n, n
		}
	}
	return out, srcIdx
}

// AtlasTooSmallError reports that a part's UV charts, each at least two texels wide with atlasPadding texels between them, do not fit a texture of Size texels per side.
type AtlasTooSmallError struct {
	Object string
	Part   int
	Size   int
	Charts int
}

func (e *AtlasTooSmallError) Error() string {
	return fmt.Sprintf("%s part %d: -unwrap-uv: its %d UV charts do not fit a %d-texel texture with %d texels between them", e.Object, e.Part, e.Charts, e.Size, atlasPadding)
}

// atlasPadding is the number of empty texels unwrapForAtlas keeps between charts and around the texture's border: twice colorTextureDilation, so two neighbouring charts grown by the bake never reach each other.
const atlasPadding = 2 * colorTextureDilation

// unwrapForAtlas unwraps m, positioned by world (by unfolding it with unfold), so its charts fill a texture of size texels per side, doubling size up to maxSize while they do not fit, or while they cover a unit of world length with fewer than minDensity texels (0 for no minimum), and returns the result and the size it stops at. Charts are separated by atlasPadding texels of that texture. The texel density starts at twice what would cover the texture with the mesh's surface area, which no packing fits, so lightbake.UnwrapMesh always searches down for the largest density that fits; a grid it returns larger than size means even its smallest charts did not fit. The grid stretches to the texture's full width and height, which only widens the gaps between charts.
func unwrapForAtlas(m render3d.Mesh, world math3d.Mat4, size, maxSize int, minDensity float64, unfold bool) (lightbake.UnwrapResult, int, error) {
	area := meshSurfaceArea(m, world)
	charts := 0
	var u *unfoldUnwrapper
	if unfold {
		u = newUnfoldUnwrapper(m, world)
	}
	for ; size <= maxSize; size *= 2 {
		tpu := float32(1)
		if area > 0 {
			tpu = float32(2 * float64(size) / math.Sqrt(area))
		}
		res, err := lightbake.UnwrapMesh(m, world, tpu, atlasPadding, size)
		if err != nil {
			return lightbake.UnwrapResult{}, 0, err
		}
		if u != nil {
			ures, err := u.unwrap(tpu, atlasPadding, size)
			if err != nil {
				return lightbake.UnwrapResult{}, 0, err
			}
			res = betterUnwrap(m, world, res, ures, size)
		}
		if res.Width <= size && res.Height <= size {
			if minDensity > 0 && size < maxSize && atlasDensity(m, world, res, size) < minDensity {
				continue
			}
			return res, size, nil
		}
		charts = len(res.Charts)
	}
	return lightbake.UnwrapResult{}, 0, &AtlasTooSmallError{Size: maxSize, Charts: charts}
}

// betterUnwrap returns whichever of the planar unwrap planar and the unfolded unwrap unfolded of m, positioned by world, gives the worst-resolved part of the surface the more texels: the larger 5th-percentile texel density over m's triangles, the planar one on a tie. One that does not fit size texels loses to one that does. Unfolding keeps every chart at one density, but its charts can pack worse than planar ones, so neither wins everywhere.
func betterUnwrap(m render3d.Mesh, world math3d.Mat4, planar, unfolded lightbake.UnwrapResult, size int) lightbake.UnwrapResult {
	fits := func(r lightbake.UnwrapResult) bool { return r.Width <= size && r.Height <= size }
	switch {
	case fits(planar) != fits(unfolded):
		if fits(unfolded) {
			return unfolded
		}
		return planar
	case lowDensity(m, world, unfolded) > lowDensity(m, world, planar):
		return unfolded
	}
	return planar
}

// lowDensity is the 5th percentile, over m's triangles positioned by world, of the UV length res gives a unit of surface length: the square root of each triangle's UV area over its area. A few sliver triangles do not decide it.
func lowDensity(m render3d.Mesh, world math3d.Mat4, res lightbake.UnwrapResult) float64 {
	n := len(m.Positions) / 3 * 3
	if len(m.Indices) > 0 {
		n = len(m.Indices) / 3 * 3
	}
	vert := func(c int) int {
		if len(m.Indices) > 0 {
			return int(m.Indices[c])
		}
		return c
	}
	uv := func(c int) math3d.Vec2 {
		if res.PerCorner {
			return res.UV2[c]
		}
		return res.UV2[vert(c)]
	}
	var ds []float64
	for c := 0; c+2 < n && (!res.PerCorner || c+2 < len(res.UV2)); c += 3 {
		p0, p1, p2 := world.TransformPoint(m.Positions[vert(c)]), world.TransformPoint(m.Positions[vert(c+1)]), world.TransformPoint(m.Positions[vert(c+2)])
		w := 0.5 * float64(p1.Sub(p0).Cross(p2.Sub(p0)).Len())
		if w <= 0 {
			continue
		}
		a, b, d := uv(c), uv(c+1), uv(c+2)
		ds = append(ds, math.Sqrt(0.5*math.Abs(float64((b.X-a.X)*(d.Y-a.Y)-(b.Y-a.Y)*(d.X-a.X)))/w))
	}
	if len(ds) == 0 {
		return 0
	}
	slices.Sort(ds)
	return ds[len(ds)/20]
}

// atlasDensity is how many texels of a size x size texture the unwrapped charts res give a unit of m's surface, positioned by world, along a side: the square root of their texel area over their world area. The grid stretches to the whole texture as applyUnwrappedUV stretches it.
func atlasDensity(m render3d.Mesh, world math3d.Mat4, res lightbake.UnwrapResult, size int) float64 {
	area := meshSurfaceArea(m, world)
	if area <= 0 {
		return 0
	}
	n := len(m.Positions) / 3 * 3
	if len(m.Indices) > 0 {
		n = len(m.Indices) / 3 * 3
	}
	uv := func(c int) math3d.Vec2 {
		switch {
		case res.PerCorner:
			return res.UV2[c]
		case len(m.Indices) > 0:
			return res.UV2[m.Indices[c]]
		}
		return res.UV2[c]
	}
	texels := 0.0
	for c := 0; c+2 < n && (!res.PerCorner || c+2 < len(res.UV2)); c += 3 {
		a, b, d := uv(c), uv(c+1), uv(c+2)
		texels += 0.5 * math.Abs(float64((b.X-a.X)*(d.Y-a.Y)-(b.Y-a.Y)*(d.X-a.X)))
	}
	return float64(size) * math.Sqrt(texels/area)
}

// uvCoverage is the fraction of the [0,1] UV square m's UV triangles cover, rounded to 4 decimals; the charts of an unwrap never overlap, so their areas add up.
func uvCoverage(m render3d.Mesh) float64 {
	if len(m.UVs) != len(m.Positions) {
		return 0
	}
	n := len(m.Positions) / 3 * 3
	if len(m.Indices) > 0 {
		n = len(m.Indices) / 3 * 3
	}
	at := func(i int) math3d.Vec2 {
		if len(m.Indices) > 0 {
			return m.UVs[m.Indices[i]]
		}
		return m.UVs[i]
	}
	area := 0.0
	for i := 0; i < n; i += 3 {
		a, b, c := at(i), at(i+1), at(i+2)
		area += 0.5 * math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X)))
	}
	return round4Topo(area)
}

// meshSurfaceArea returns the total area of m's triangles positioned by world.
func meshSurfaceArea(m render3d.Mesh, world math3d.Mat4) float64 {
	n := len(m.Positions) / 3 * 3
	if len(m.Indices) > 0 {
		n = len(m.Indices) / 3 * 3
	}
	at := func(i int) math3d.Vec3 {
		if len(m.Indices) > 0 {
			return world.TransformPoint(m.Positions[m.Indices[i]])
		}
		return world.TransformPoint(m.Positions[i])
	}
	area := 0.0
	for i := 0; i < n; i += 3 {
		p0 := at(i)
		area += 0.5 * float64(at(i+1).Sub(p0).Cross(at(i+2).Sub(p0)).Len())
	}
	return area
}

// gltfTangents regenerates m's tangents in glTF's convention, the one NSGo Game shades a normal map with: GenerateTangents points the bitangent, cross(normal, tangent) * W, along increasing V, while glTF runs V down the image and a normal map's green channel up it, so W is negated, as scenemodel's withNormalMapTangents (pkg/scenemodel/normalmap.go) does for the tangents it generates.
func gltfTangents(m *render3d.Mesh) error {
	m.Tangents = nil
	if err := m.GenerateTangents(); err != nil {
		return err
	}
	for i := range m.Tangents {
		m.Tangents[i].W = -m.Tangents[i].W
	}
	return nil
}
