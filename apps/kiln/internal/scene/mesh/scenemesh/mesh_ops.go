package scenemesh

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// PartMesh is new geometry for a part, with its vertex colours and joint influences.
type PartMesh struct {
	Mesh         render3d.Mesh
	VertexColors []math3d.Vec4
	Skin         *scenemodel.PartSkin
}

// TriangleShare shares the triangles a decimation keeps among the parts of a model (scenemeshops.ShareByError).
type TriangleShare struct {
	// Targets returns the triangles each part of b, decimated as opts has it, keeps when they keep budget together, or nil for one ratio of every part.
	Targets func(ctx context.Context, b *scenemodel.Built, opts MeshProcessOptions, budget int) (map[*scenemodel.Part]int, error)
	// Redraw, when not nil, returns the new geometry of the parts of b that keep budget triangles together, decimated shell by shell, or nil for a model that is decimated part by part.
	Redraw func(ctx context.Context, b *scenemodel.Built, opts MeshProcessOptions, budget int) (map[*scenemodel.Part]PartMesh, *scenelod.ShellReport, error)
	// Whole are the drawables that keep every triangle, on top of the budget.
	Whole map[*scenemodel.Drawable]bool
}

// MeshProcessOptions configures ApplyMeshModifiers.
type MeshProcessOptions struct {
	// Repair welds, cleans, orients and closes each object's surface (repairMeshes) before any other modifier runs.
	Repair bool
	// Cleanup drops what a generator leaves around a model, such as floating islands and faces no one can see (cleanupMeshes), after Repair and before the other modifiers. It only removes triangles, so it runs on skinned parts and parts with morph targets alike.
	Cleanup         CleanupOptions
	SubdivideLevels int     // 0 disables; 1..3 runs Loop subdivision
	DecimateRatio   float32 // (0, 1) fraction of triangles to keep
	TargetTriangles int     // explicit target triangles (>0 overrides DecimateRatio), per part unless WholeModel or JoinParts
	// WholeModel makes TargetTriangles budget all the visible geometry, shared among the drawables by their triangles and among a drawable's parts as one ratio, as JoinParts shares it without joining the parts.
	WholeModel bool
	// PartTargets, when not nil, gives each part the triangles it keeps, in place of DecimateRatio and TargetTriangles; a part it leaves out, or gives as many triangles as it has, stays as it is.
	PartTargets map[*scenemodel.Part]int
	// PartMeshes, when not nil, is the geometry a decimation to PartMeshTarget triangles already made of the parts it changes.
	PartMeshes     map[*scenemodel.Part]PartMesh
	PartMeshTarget int
	// KeepHidden keeps the shells nothing outside the model sees, which a decimation that shares by error leaves out.
	KeepHidden bool
	// Share, when not nil, shares the triangles DecimateRatio or, with WholeModel, TargetTriangles keeps of the model among its parts, in place of one ratio for every part, unless one ratio turns out clearly closer to the source. Only ApplyMeshModifiersProtected reads it, and JoinParts goes before it.
	Share    *TriangleShare
	MaxError float32 // optional QEM error bound
	// Simplify, when set, decimates each unskinned part in place of render3d.SimplifyMesh, such as kiln lodgen -pin-boundaries locking open borders; skinned parts keep Kiln's QEM simplifier, which carries their joint influences.
	Simplify SimplifyFunc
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
	// JoinMeeting decimates the parts of a drawable that meet along a border, as those of a sculpt split by material do, as the one surface they are (DecimateMeeting), each group to the triangles its parts would keep, so the model stays closed. JoinParts goes before it.
	JoinMeeting bool
	// LockBorder keeps the vertices of open borders where they are.
	LockBorder bool
	// NormalizeHeight, when > 0, uniformly scales the model so its Y extent, a standing figure's height, is this many metres, however far arms, a prop or a skirt reach sideways; it excludes NormalizeSize.
	NormalizeHeight float32
	// UnwrapAtlasSize, when > 0, packs each part's UV charts to fill a texture of UnwrapAtlasSize texels per side, doubling it up to UnwrapAtlasMax while they do not fit, with enough padding between charts for a baked texture's dilation, instead of the default 16 texels per metre in a grid of at most 1024 texels. A part whose charts do not fit UnwrapAtlasMax is refused with an *AtlasTooSmallError.
	UnwrapAtlasSize int
	UnwrapAtlasMax  int
	// UnwrapAtlasSpill, when above UnwrapAtlasMax, is the largest size a part whose charts do not fit UnwrapAtlasMax doubles it to instead of failing; unlike UnwrapAtlasMax it never grows a texture for the sake of its density.
	UnwrapAtlasSpill int
	// UnwrapAtlasGap, when > 0, is the number of empty texels between charts instead of atlasPadding: for a part of thousands of small charts, such as a coat of feathers, whose gaps would take most of the texture.
	UnwrapAtlasGap int
	// UnwrapMinTexelsPerUnit, with UnwrapAtlasSize, keeps doubling the texture up to UnwrapAtlasMax while the charts fit but cover each unit of the mesh's surface, in the units of the mesh before NormalizeSize scales it, with fewer texels than this along a side; 0 keeps the smallest size that fits.
	UnwrapMinTexelsPerUnit float64
	// UnwrapFine, with UnwrapAtlasSize, marks the triangles of an unwrapped part that get more texels than the others (UnwrapForAtlasFine), given the transform the modifiers moved the mesh by, and UnwrapFineTexelsPerUnit is what UnwrapMinTexelsPerUnit is for them.
	UnwrapFine              func(m *render3d.Mesh, transform math3d.Mat4) []bool
	UnwrapFineTexelsPerUnit float64
	// UnwrapOptional, with UnwrapAtlasSize, leaves a part whose charts do not fit UnwrapAtlasMax as it is instead of failing.
	UnwrapOptional bool
	// UVTile, when both are positive, makes UnwrapUV give each triangle box-projected UVs from its world (rest) position instead of packed charts: one repeat of a tileable texture every UVTile[0] metres along U and UVTile[1] along V (TileProjectUV), so its texel density follows the surface's size.
	UVTile [2]float64
	// UVTrim, when set, makes UnwrapUV map each part's faces onto one strip of a trim sheet instead (TrimProjectUV).
	UVTrim *scenelod.TrimBand
	// UVProject, when set, makes UnwrapUV ask it for the repeating UVs of each part, given the part's mesh at rest and the matrix that places it in the world; a part it answers false for keeps the UVs it has.
	UVProject func(p *scenemodel.Part, m render3d.Mesh, world math3d.Mat4) (lightbake.UnwrapResult, bool)
	// UnwrapUnfold makes UnwrapUV chart each smooth region by unfolding it flat (unfoldUnwrapper) rather than projecting it onto planes, so a curved CAD face such as a cylinder, fillet or revolve becomes one chart at an even texel density.
	UnwrapUnfold bool
	// UnwrapAllowTextured lets UnwrapUV generate initial UVs for parts that have no UVs yet even when their material already carries tileable procedural textures (such as synthesized CAD material textures).
	UnwrapAllowTextured bool
	// UnwrapReplaceTextures lets UnwrapUV replace UVs a material samples texture maps through, for a caller that is about to replace the maps too, as a bake is.
	UnwrapReplaceTextures bool
}

// SplitAtDecimation parts o into the modifiers that run before its decimation and the rest, the decimation included.
func (o MeshProcessOptions) SplitAtDecimation() (before, rest MeshProcessOptions) {
	shading := MeshModifiersOptions{EdgeSplit: o.Modifiers.EdgeSplit, EdgeSplitAngle: o.Modifiers.EdgeSplitAngle, WeightedNormal: o.Modifiers.WeightedNormal, WeightedNormalMode: o.Modifiers.WeightedNormalMode}
	before = MeshProcessOptions{Repair: o.Repair, Cleanup: o.Cleanup, SubdivideLevels: o.SubdivideLevels, Organic: o.Organic, Modifiers: o.Modifiers}
	before.Modifiers.EdgeSplit, before.Modifiers.WeightedNormal = false, false
	rest = o
	rest.Repair, rest.Cleanup, rest.SubdivideLevels, rest.Organic, rest.Modifiers = false, CleanupOptions{}, 0, OrganicDeformOptions{}, shading
	return before, rest
}

// MeshProcessReport summarises before/after geometry counts and transforms from ApplyMeshModifiers.
type MeshProcessReport struct {
	BeforeTriangles int             `json:"beforeTriangles"`
	AfterTriangles  int             `json:"afterTriangles"`
	BeforeVertices  int             `json:"beforeVertices"`
	AfterVertices   int             `json:"afterVertices"`
	UVCharts        int             `json:"uvCharts,omitempty"`
	ScaleApplied    float64         `json:"scaleApplied,omitempty"`
	OffsetApplied   *scenecore2.Vec `json:"offsetApplied,omitempty"`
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
	// Decimation says what the decimation was asked for and reached; nil when none ran.
	Decimation *DecimationReport `json:"decimation,omitempty"`
	// Protected are the spheres a protected decimation weighted, presets resolved (see ApplyMeshModifiersProtected).
	Protected []ProtectRegion `json:"protected,omitempty"`
}

// DecimationReport compares the visible triangles a decimation left with those it was asked for. It can leave more: the simplifier leaves every separate piece a few triangles and keeps the sharp turns of open borders.
type DecimationReport struct {
	// SourceTriangles are the triangles decimation started from, after the modifiers that run before it.
	SourceTriangles int `json:"sourceTriangles"`
	TargetTriangles int `json:"targetTriangles"`
	Triangles       int `json:"triangles"`
	// RatioReached is Triangles over SourceTriangles.
	RatioReached float64 `json:"ratioReached"`
	// Shells counts the shells left out, when any were.
	Shells *scenelod.ShellReport `json:"shells,omitempty"`
	// Fur counts the shells of the model's coats of fur, which are decimated by whole shells.
	Fur *FurReport `json:"fur,omitempty"`
}

// FurReport is how many of the SourceShells of a model's fur a decimation kept, 0 where too few would have been left to look like fur.
type FurReport struct {
	SourceShells int `json:"sourceShells"`
	Shells       int `json:"shells"`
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
				mesh:         scenecore2.CloneMesh(p.Mesh),
				meshID:       p.MeshID,
				vertexColors: append([]math3d.Vec4(nil), p.VertexColors...),
				lods:         append([]scenemodel.PartLOD(nil), p.LODs...),
				skin:         ClonePartSkin(p.Skin),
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
				p.Mesh = scenecore2.CloneMesh(s.mesh)
				p.MeshID = s.meshID
				p.VertexColors = append([]math3d.Vec4(nil), s.vertexColors...)
				p.LODs = append([]scenemodel.PartLOD(nil), s.lods...)
				p.Skin = ClonePartSkin(s.skin)
			}
		}
	}
}

// meshMutator stores new geometry on parts under fresh MeshIDs, so ExportGLB never shares accessors between a mutated part and another.
type MeshMutator struct {
	Next uint32 `json:"-" yaml:"-" xml:"-"`
}

// set stores m, its vertex colours vc (nil when the part has none) and its joint influences skin (nil when it has none) as part pi of d's new geometry. It refuses, naming modifier, a skin that does not give every vertex its influences.
func (mm *MeshMutator) Set(d *scenemodel.Drawable, pi int, m render3d.Mesh, vc []math3d.Vec4, skin *scenemodel.PartSkin, modifier string) error {
	if n := len(m.Positions); skin != nil && (len(skin.Joints) != n || len(skin.Weights) != n) {
		return &MeshModifierError{Object: d.Object, Part: pi, Modifier: modifier, Msg: fmt.Sprintf("the result has %d vertices but %d joint and %d weight entries", n, len(skin.Joints), len(skin.Weights))}
	}
	p := &d.Parts[pi]
	p.Mesh = m
	p.MeshID = mm.Next
	mm.Next++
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
	case opts.PartTargets != nil, opts.DecimateRatio > 0 && opts.DecimateRatio < 1:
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
	case opts.Modifiers.FirstLabel() != "":
		return opts.Modifiers.FirstLabel()
	}
	return ""
}

// checkMeshModifiers refuses, before anything changes, a modifier that would lose data a visible part carries: -repair or -mirror on a skinned part (its joints cannot be mirrored without a left/right joint map), -repair or an organic modifier on a part with morph targets, -unwrap-uv on a part whose material samples a texture map through its UVs, and any modifier on a part whose skin does not give every vertex its influences.
func CheckMeshModifiers(b *scenemodel.Built, opts MeshProcessOptions) error {
	first := opts.firstModifier()
	if first == "" {
		return nil
	}
	// Repair regroups an object's parts and the organic modifiers move vertices off the surface the targets were measured on, so neither can carry morph targets.
	morphRefused := ""
	switch {
	case opts.Repair:
		morphRefused = "-repair"
	case opts.Organic.Active():
		morphRefused = opts.Organic.Label()
	case opts.Modifiers.morphRefused() != "":
		morphRefused = opts.Modifiers.morphRefused()
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin != nil && !scenecore2.SkinLengthsMatch(p) {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: first, Msg: fmt.Sprintf("its skin has %d joint and %d weight entries for %d vertices", len(p.Skin.Joints), len(p.Skin.Weights), len(p.Mesh.Positions))}
			}
			if p.Skin != nil && opts.Repair {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-repair", Msg: "the part is skinned, and repair welds and fills its rest pose without joint influences for the new vertices"}
			}
			if p.Skin != nil && opts.Organic.MirrorAxis != "" {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-mirror", Msg: "the part is skinned, and its joint influences cannot be mirrored without a map from left to right joints"}
			}
			if p.Skin != nil && opts.Modifiers.HasArray() {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-array", Msg: "the part is skinned, and instanced copies have no corresponding duplicated joints"}
			}
			if morphRefused != "" && len(d.MorphTargetNames()) > 0 {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: morphRefused, Msg: "the part has morph targets, which " + morphRefused + " cannot carry; deform the model before its shapes are added"}
			}
			if opts.UnwrapUV && opts.UVProject == nil && !opts.UnwrapReplaceTextures && materialHasTextureMap(p.Material) && (!opts.UnwrapAllowTextured || len(p.Mesh.UVs) > 0) {
				return &MeshModifierError{Object: d.Object, Part: pi, Modifier: "-unwrap-uv", Msg: "the part's material samples texture maps through its UVs, which an unwrap would replace"}
			}
		}
	}
	return nil
}

// applySimilarity applies the world-space similarity S (uniform scale, then offset) to every visible drawable: rigid parts get their node's world matrix and S baked into their vertices, skinned parts get S applied in their bind space with every joint moved to S times its world matrix and every inverse bind matrix multiplied by S^-1 on the right (so J' * IBM' * S*v = S * J * IBM * v), and the drawables' node chains are reset to the identity.
func ApplySimilarity(b *scenemodel.Built, mm *MeshMutator, scale float32, offset math3d.Vec3, modifier string) error {
	rec := recordJoints(b, false)
	origWMs := make([]math3d.Mat4, len(b.Drawables))
	for i, d := range b.Drawables {
		if d != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) {
			origWMs[i] = d.Node.WorldMatrix()
		}
	}
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := origWMs[i]
		nMat := scenecore1.NormalMatrix3(wm)
		flip := scenecore1.Mat3Det(wm) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := scenecore2.CloneMesh(p.Mesh)
			vc := p.VertexColors
			if scenecore2.PartSkinned(d, p) {
				for vi, pos := range m.Positions {
					m.Positions[vi] = pos.Scale(scale).Add(offset)
				}
			} else {
				for vi, pos := range m.Positions {
					wp := wm.TransformPoint(pos)
					m.Positions[vi] = wp.Scale(scale).Add(offset)
				}
				for vi, n := range m.Normals {
					wn := scenecore1.MulMat3Vec3(nMat, n)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					}
					m.Normals[vi] = wn
				}
				if flip {
					vc = scenecore2.FlipMeshWinding(&m, vc)
				}
			}
			if err := mm.Set(d, pi, m, vc, p.Skin, modifier); err != nil {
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
	ResetAncestors(b)
	if err := rec.Restore(s, identity); err != nil {
		return err
	}
	return rebaseRigid(b, mm, modifier)
}

// expandVec4 returns vs re-indexed by srcIdx (one entry per new vertex naming its source vertex), or nil when vs does not hold one value per each of the n source vertices.
func ExpandVec4(vs []math3d.Vec4, srcIdx []int, n int) []math3d.Vec4 {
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
func ApplyUnwrappedUV(m render3d.Mesh, res lightbake.UnwrapResult, weld bool) (out render3d.Mesh, srcIdx []int, err error) {
	hadTangents := len(m.Tangents) == len(m.Positions) && len(m.Tangents) > 0
	if !res.PerCorner && len(res.UV2) == len(m.Positions) {
		out = scenecore2.CloneMesh(m)
		out.UVs = append([]math3d.Vec2(nil), res.UV2...)
		out.UV2s = append([]math3d.Vec2(nil), res.UV2...)
	} else {
		out, srcIdx = expandUnwrappedCorners(m, res, weld)
	}
	if hadTangents {
		if err := GltfTangents(&out); err != nil {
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
	meshfaces.Carry(&out, &m)
	return out, srcIdx
}

// UnwrapMesh is lightbake.UnwrapMesh with its V, which it lets rise with a chart, turned to point down as glTF's does, so that a texture reads unmirrored on every chart. Under a mirroring world, whose winding faces inwards, V reads right as it is.
func UnwrapMesh(m render3d.Mesh, world math3d.Mat4, texelsPerUnit float32, padding, maxSize int) (lightbake.UnwrapResult, error) {
	res, err := lightbake.UnwrapMesh(m, world, texelsPerUnit, padding, maxSize)
	if err == nil && world.Det() >= 0 {
		turnUnwrapV(&res)
	}
	return res, err
}

// turnUnwrapV turns res upside down, its charts with it.
func turnUnwrapV(res *lightbake.UnwrapResult) {
	for i := range res.UV2 {
		res.UV2[i].Y = 1 - res.UV2[i].Y
	}
	for i := range res.Charts {
		r := &res.Charts[i].Rect
		r.Y = res.Height - r.Y - r.H
	}
}

// AtlasTooSmallError reports that a part's UV charts, each at least two texels wide with Gap texels between them, do not fit a texture of Size texels per side.
type AtlasTooSmallError struct {
	Object string
	Part   int
	Size   int
	Charts int
	Gap    int
}

func (e *AtlasTooSmallError) Error() string {
	return fmt.Sprintf("%s part %d: -unwrap-uv: its %d UV charts do not fit a %d-texel texture with %d texels between them", e.Object, e.Part, e.Charts, e.Size, e.Gap)
}

// atlasPadding is the number of empty texels unwrapForAtlas keeps between charts and around the texture's border: twice colorTextureDilation, so two neighbouring charts grown by the bake never reach each other.
const atlasPadding = 2 * scenesculpt.ColorTextureDilation

// atlasGap is the padding asked for, atlasPadding when it is 0.
func atlasGap(gap int) int {
	if gap > 0 {
		return gap
	}
	return atlasPadding
}

// unwrapForAtlas unwraps m, positioned by world (by unfolding it with unfold), so its charts fill a texture of size texels per side, doubling size up to maxSize while they do not fit, or while they cover a unit of world length with fewer than minDensity texels (0 for no minimum), and returns the result and the size it stops at. gap is the number of empty texels between charts, 0 for atlasPadding. Charts are separated by atlasPadding texels of that texture. The texel density starts at twice what would cover the texture with the mesh's surface area, which no packing fits, so lightbake.UnwrapMesh always searches down for the largest density that fits; a grid it returns larger than size means even its smallest charts did not fit. The grid stretches to the texture's full width and height, which only widens the gaps between charts.
func UnwrapForAtlas(m render3d.Mesh, world math3d.Mat4, size, maxSize, gap int, minDensity float64, unfold bool) (lightbake.UnwrapResult, int, error) {
	area := meshSurfaceArea(m, world)
	charts := 0
	var u *unfoldUnwrapper
	if unfold {
		u = NewUnfoldUnwrapper(m, world)
	}
	for ; size <= maxSize; size *= 2 {
		tpu := float32(1)
		if area > 0 {
			tpu = float32(2 * float64(size) / math.Sqrt(area))
		}
		res, err := UnwrapMesh(m, world, tpu, atlasGap(gap), size)
		if err != nil {
			return lightbake.UnwrapResult{}, 0, err
		}
		if u != nil {
			ures, err := u.Unwrap(tpu, atlasGap(gap), size)
			if err != nil {
				return lightbake.UnwrapResult{}, 0, err
			}
			res = BetterUnwrap(m, world, res, ures, size)
		}
		if res.Width <= size && res.Height <= size {
			if minDensity > 0 && size < maxSize && atlasDensity(m, world, res, size) < minDensity {
				continue
			}
			return res, size, nil
		}
		charts = len(res.Charts)
	}
	return lightbake.UnwrapResult{}, 0, &AtlasTooSmallError{Size: maxSize, Charts: charts, Gap: atlasGap(gap)}
}

// betterUnwrap returns whichever of the planar unwrap planar and the unfolded unwrap unfolded of m, positioned by world, gives the worst-resolved part of the surface the more texels: the larger 5th-percentile texel density over m's triangles, the planar one on a tie. One that does not fit size texels loses to one that does. Unfolding keeps every chart at one density, but its charts can pack worse than planar ones, so neither wins everywhere.
func BetterUnwrap(m render3d.Mesh, world math3d.Mat4, planar, unfolded lightbake.UnwrapResult, size int) lightbake.UnwrapResult {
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

// gltfTangents regenerates m's tangents with MikkTSpace in glTF's convention, the one NSGo Game shades a normal map with and Blender, Substance, Unreal and Unity bake against, so maps Kiln bakes and the tangents it exports agree with each other and with those tools.
func GltfTangents(m *render3d.Mesh) error {
	return MikkTSpaceTangents(m)
}
