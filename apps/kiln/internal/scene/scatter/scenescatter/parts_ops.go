package scenescatter

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PartInfo describes one drawable part in a model for ListParts.
type PartInfo struct {
	Index     int             `json:"index"`
	Name      string          `json:"name"`
	Drawable  string          `json:"drawable"`
	PartIndex int             `json:"partIndex"`
	Material  string          `json:"material"`
	Alpha     string          `json:"alpha"`
	Vertices  int             `json:"vertices"`
	Triangles int             `json:"triangles"`
	Islands   int             `json:"islands"`
	Bounds    *scenecore4.Box `json:"bounds,omitempty"`
	Skinned   bool            `json:"skinned"`
	// Inside are the parts that kiln cad drew together in the node of this one, listed with the first of its parts.
	Inside []InnerPart `json:"inside,omitempty"`
}

// InnerPart is a part that is one with others of its node.
type InnerPart struct {
	Name   string          `json:"name"`
	Bounds *scenecore4.Box `json:"bounds"`
}

// PartsListReport summarizes every part in a model.
type PartsListReport struct {
	Parts          []PartInfo      `json:"parts"`
	PartCount      int             `json:"partCount"`
	DrawableCount  int             `json:"drawableCount"`
	TotalVertices  int             `json:"totalVertices"`
	TotalTriangles int             `json:"totalTriangles"`
	TotalIslands   int             `json:"totalIslands"`
	WorldBounds    *scenecore4.Box `json:"worldBounds,omitempty"`
}

// MergePartInput is one loaded asset passed to MergeParts.
type MergePartInput struct {
	Name  string
	Built *scenemodel.Built
}

// PartsMergeOptions configures MergeParts.
type PartsMergeOptions struct {
	// DedupMaterials shares identical materials between the inputs.
	DedupMaterials bool
	// JoinSameMaterial also joins the compatible rigid parts that share a material.
	JoinSameMaterial bool
	// Offsets are how far to move each input, by its index; none leaves them where they are.
	Offsets []math3d.Vec3
}

// PartsMergeReport summarizes the result of MergeParts.
type PartsMergeReport struct {
	Inputs          int             `json:"inputs"`
	PartsBefore     int             `json:"partsBefore"`
	PartsAfter      int             `json:"partsAfter"`
	MaterialsBefore int             `json:"materialsBefore"`
	MaterialsAfter  int             `json:"materialsAfter"`
	TotalVertices   int             `json:"totalVertices"`
	TotalTriangles  int             `json:"totalTriangles"`
	WorldBounds     *scenecore4.Box `json:"worldBounds,omitempty"`
}

// PartsFilterOptions configures FilterParts.
type PartsFilterOptions struct {
	// Keep and Drop are globs of a part's name or its material's, or the index ListParts gives it.
	Keep []string
	Drop []string
	// MinTris drops the parts with fewer triangles.
	MinTris int
	// All keeps every part when there is nothing to filter by.
	All bool
}

// PartsFilterReport summarizes the parts kept and dropped by FilterParts.
type PartsFilterReport struct {
	PartsBefore int      `json:"partsBefore"`
	PartsAfter  int      `json:"partsAfter"`
	Kept        []string `json:"kept"`
	Dropped     []string `json:"dropped,omitempty"`
	// Unmatched are the patterns that match no part.
	Unmatched      []string        `json:"unmatched,omitempty"`
	TotalVertices  int             `json:"totalVertices"`
	TotalTriangles int             `json:"totalTriangles"`
	WorldBounds    *scenecore4.Box `json:"worldBounds,omitempty"`
	// KeptParts are the kept parts of the model given.
	KeptParts map[*scenemodel.Part]bool `json:"-" yaml:"-" xml:"-"`
}

// ParseGlobList splits a comma-separated glob string into trimmed non-empty patterns
// and validates each pattern with path.Match.
func ParseGlobList(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	raw := strings.Split(s, ",")
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		pat := strings.TrimSpace(item)
		if pat == "" {
			continue
		}
		if _, err := path.Match(pat, ""); err != nil {
			return nil, fmt.Errorf("invalid glob %q: %w", pat, err)
		}
		out = append(out, pat)
	}
	return out, nil
}

// ListParts inspects every visible drawable/part in b without mutating b.
func ListParts(b *scenemodel.Built) PartsListReport {
	var rep PartsListReport
	if b == nil {
		return rep
	}
	partNames, _ := scenelod.ResolveGLTFMaterials(b)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	worldBounds := math3d.AABBEmpty()
	hasWorldBounds := false

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
			continue
		}
		if len(d.Parts) == 0 {
			continue
		}
		rep.DrawableCount++
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nodeName, partLabel := PartDisplayName(d, pi)
			matName := ResolvedPartMaterialName(p, partNames)
			verts := len(p.Mesh.Positions)
			tris := scenecore2.TriangleCount(p.Mesh)
			islands := len(MeshLooseIslands(p.Mesh))
			skinned := scenecore2.PartSkinned(d, p)

			var bBox *scenecore4.Box
			if pb, ok := partWorldBounds(d, p, jms); ok {
				bBox = InternalBox(pb)
				worldBounds = worldBounds.Union(pb)
				hasWorldBounds = true
			}

			rep.Parts = append(rep.Parts, PartInfo{
				Index:     len(rep.Parts),
				Name:      partLabel,
				Drawable:  nodeName,
				PartIndex: pi,
				Material:  matName,
				Alpha:     alphaName(p.Material.AlphaMode),
				Vertices:  verts,
				Triangles: tris,
				Islands:   islands,
				Bounds:    bBox,
				Skinned:   skinned,
			})
			if pi == 0 {
				last := &rep.Parts[len(rep.Parts)-1]
				for _, in := range partnodes.Inside(d.Node) {
					last.Inside = append(last.Inside, InnerPart{in.Name, InternalBox(in.Box)})
				}
			}
			rep.TotalVertices += verts
			rep.TotalTriangles += tris
			rep.TotalIslands += islands
		}
	}
	rep.PartCount = len(rep.Parts)
	if hasWorldBounds {
		rep.WorldBounds = InternalBox(worldBounds)
	}
	return rep
}

type DrawablePartEntry struct {
	Drawable *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Part     scenemodel.Part      `json:"-" yaml:"-" xml:"-"`
}

// buildSubsetScene creates a standalone built scene containing the given drawable/part
// entries, preserving each source drawable's transform hierarchy, materials and skins.
func BuildSubsetScene(entries []DrawablePartEntry) *scenemodel.Built {
	root := scene3d.NewNode("main")
	out := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	nodeMap := map[*scene3d.Node]*scene3d.Node{}
	skinMap := map[*scenemodel.Skin]*scenemodel.Skin{}
	drawableMap := map[*scenemodel.Drawable]*scenemodel.Drawable{}
	matIDMap := map[uint32]uint32{}
	usedObjects := map[string]int{}
	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1

	for _, e := range entries {
		srcD := e.Drawable
		dstD, exists := drawableMap[srcD]
		if !exists {
			var dstNode *scene3d.Node
			if srcD.Node != nil {
				dstNode = EnsureNodeCloned(srcD.Node, root, nodeMap)
			} else {
				objName := srcD.Object
				if objName == "" {
					objName = "part"
				}
				dstNode = scene3d.NewNode(objName)
				_ = root.AddChild(dstNode)
			}

			objBase := srcD.Object
			if objBase == "" {
				objBase = dstNode.Name
			}
			if objBase == "" {
				objBase = "part"
			}
			objName := UniqueSlug(objBase, usedObjects)
			out.Objects[objName] = dstNode

			var dstSkin *scenemodel.Skin
			if srcD.Skin != nil {
				dstSkin = CloneSkinInto(srcD.Skin, root, nodeMap, skinMap, &out.Skins)
			}

			dstD = &scenemodel.Drawable{
				Node:            dstNode,
				Object:          objName,
				Skin:            dstSkin,
				Shadow:          srcD.Shadow,
				VisibilityRange: srcD.VisibilityRange,
				ExtraCullMargin: srcD.ExtraCullMargin,
				SkipOcclusion:   srcD.SkipOcclusion,
			}
			drawableMap[srcD] = dstD
			out.Drawables = append(out.Drawables, dstD)
		}

		p := e.Part
		newMID, ok := matIDMap[p.MaterialID]
		if !ok {
			newMID = nextMatID
			nextMatID++
			matIDMap[p.MaterialID] = newMID
		}
		p.MaterialID = newMID
		p.MeshID = nextMeshID
		nextMeshID++
		dstD.Parts = append(dstD.Parts, p)
	}

	// Recompute local bounds for every drawable node so bounds reflect the subset.
	for _, d := range out.Drawables {
		if d.Node == nil {
			continue
		}
		bounds := math3d.AABBEmpty()
		hasPts := false
		for pi := range d.Parts {
			for _, pos := range d.Parts[pi].Mesh.Positions {
				bounds = bounds.ExpandPoint(pos)
				hasPts = true
			}
		}
		if hasPts {
			d.Node.SetLocalBounds(bounds)
		}
	}

	out.Meshes = int(nextMeshID - 1)
	out.Materials = len(matIDMap)
	return out
}

// ensureNodeCloned clones src and its ancestor chain up to the scene root under dstRoot,
// reusing any ancestor already present in nodeMap so world matrices match exactly.
func EnsureNodeCloned(src *scene3d.Node, dstRoot *scene3d.Node, nodeMap map[*scene3d.Node]*scene3d.Node) *scene3d.Node {
	if existing, ok := nodeMap[src]; ok {
		return existing
	}
	var chain []*scene3d.Node
	for cur := src; cur != nil; cur = cur.Parent() {
		if _, ok := nodeMap[cur]; ok {
			break
		}
		chain = append(chain, cur)
	}
	// Walk from highest unmapped ancestor down to src.
	var parent *scene3d.Node
	if len(chain) > 0 {
		top := chain[len(chain)-1]
		if top.Parent() != nil {
			parent = nodeMap[top.Parent()]
		}
	}
	if parent == nil {
		parent = dstRoot
	}
	for i := len(chain) - 1; i >= 0; i-- {
		cur := chain[i]
		// The scene's root and layer, and the object that draws a model file, are no nodes of the asset: skip each while nothing above it was cloned and it has no transform.
		if cur != src && parent == dstRoot && cur.Local == math3d.TransformIdentity() &&
			(cur.Parent() == nil || cur.Parent().Parent() == nil && cur.Name == "main" || cur.HasTag(scenecore8.ModelFileTag)) {
			nodeMap[cur] = parent
			continue
		}
		dst := scene3d.NewNode(cur.Name)
		dst.SetLocal(cur.Local)
		dst.SetLocalBounds(cur.LocalBounds)
		dst.Visible = cur.Visible
		dst.Enabled = cur.Enabled
		dst.Layer = cur.Layer
		_ = parent.AddChild(dst)
		nodeMap[cur] = dst
		parent = dst
	}
	return nodeMap[src]
}

// cloneSkinInto clones srcSkin once into skinMap, ensuring every joint node is cloned under dstRoot.
func CloneSkinInto(srcSkin *scenemodel.Skin, dstRoot *scene3d.Node, nodeMap map[*scene3d.Node]*scene3d.Node, skinMap map[*scenemodel.Skin]*scenemodel.Skin, dstSkins *[]*scenemodel.Skin) *scenemodel.Skin {
	if existing, ok := skinMap[srcSkin]; ok {
		return existing
	}
	joints := make([]*scene3d.Node, len(srcSkin.Joints))
	for i, j := range srcSkin.Joints {
		if j != nil {
			joints[i] = EnsureNodeCloned(j, dstRoot, nodeMap)
		}
	}
	cp := &scenemodel.Skin{
		Name:        srcSkin.Name,
		Joints:      joints,
		InverseBind: slices.Clone(srcSkin.InverseBind),
		WorldSpace:  srcSkin.WorldSpace,
	}
	skinMap[srcSkin] = cp
	*dstSkins = append(*dstSkins, cp)
	return cp
}

func ClonePartWithName(p scenemodel.Part, matName string) scenemodel.Part {
	out := p
	out.Mesh = scenecore2.CloneMesh(p.Mesh)
	out.VertexColors = slices.Clone(p.VertexColors)
	if p.Skin != nil {
		out.Skin = &scenemodel.PartSkin{
			Joints:  slices.Clone(p.Skin.Joints),
			Weights: slices.Clone(p.Skin.Weights),
		}
	}
	if matName != "" {
		out.Material.Name = matName
	}
	return out
}

func PartDisplayName(d *scenemodel.Drawable, pi int) (nodeName, partLabel string) {
	nodeName = d.Object
	if d.Node != nil && d.Node.Name != "" {
		nodeName = d.Node.Name
	}
	if nodeName == "" {
		nodeName = "part"
	}
	partLabel = nodeName
	if len(d.Parts) > 1 {
		partLabel = fmt.Sprintf("%s[%d]", nodeName, pi)
	}
	return nodeName, partLabel
}

func ResolvedPartMaterialName(p *scenemodel.Part, partNames map[*scenemodel.Part]string) string {
	if p.Material.Name != "" {
		return p.Material.Name
	}
	if n := partNames[p]; n != "" {
		return n
	}
	return fmt.Sprintf("material_%d", p.MaterialID)
}

// alphaName is the glTF alphaMode of m.
func alphaName(m render3d.AlphaMode) string {
	switch m {
	case render3d.AlphaMask:
		return "MASK"
	case render3d.AlphaBlend:
		return "BLEND"
	}
	return "OPAQUE"
}

// MatchPartPatterns reports whether one of patterns is the index of a part or a glob of one of its names, its material's included, and sets matched for each pattern that is.
func MatchPartPatterns(patterns []string, index int, nodeName, objectID, partLabel, matName string, matched map[string]bool) bool {
	hit := false
	for _, pat := range patterns {
		material, _ := path.Match(pat, matName)
		if pat == strconv.Itoa(index) || material || scenelod.MatchPart(pat, nodeName, objectID, partLabel, matName) {
			matched[pat], hit = true, true
		}
	}
	return hit
}

// partWorldBounds computes the rest-pose world AABB for one part of d.
func partWorldBounds(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) (math3d.AABB, bool) {
	nPos := len(p.Mesh.Positions)
	if nPos == 0 {
		return math3d.AABBEmpty(), false
	}
	bounds := math3d.AABBEmpty()
	skinned := scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p)
	if !skinned {
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for _, pos := range p.Mesh.Positions {
			bounds = bounds.ExpandPoint(wm.TransformPoint(pos))
		}
		return bounds, true
	}
	if d.Skin.WorldSpace {
		for _, pos := range p.Mesh.Positions {
			bounds = bounds.ExpandPoint(pos)
		}
		return bounds, true
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = scenecore2.SkinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	for v, pos := range p.Mesh.Positions {
		wp := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
		bounds = bounds.ExpandPoint(wp)
	}
	return bounds, true
}

type WeldPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

// meshLooseIslands partitions the triangles of m into connected components using
// welded vertex positions, returning deterministic sorted triangle index slices.
func MeshLooseIslands(m render3d.Mesh) [][]int {
	triCount := scenecore2.TriangleCount(m)
	nPos := len(m.Positions)
	if triCount == 0 || nPos < 3 {
		return nil
	}

	// Choose a deterministic welding tolerance proportional to mesh size.
	aabb := math3d.AABBEmpty()
	for _, p := range m.Positions {
		aabb = aabb.ExpandPoint(p)
	}
	sz := aabb.Size()
	diag := math.Sqrt(float64(sz.X)*float64(sz.X) + float64(sz.Y)*float64(sz.Y) + float64(sz.Z)*float64(sz.Z))
	tol := max(diag*1e-5, 1e-6)
	invTol := 1.0 / tol

	// corner is the first vertex at the place of each vertex, and up joins the places a triangle joins, each to one before it or to itself.
	corner, up := make([]int32, nPos), make([]int32, nPos)
	first := make(map[WeldPosKey]int32, nPos)
	for i, p := range m.Positions {
		k := WeldPosKey{
			X: int64(math.Round(float64(p.X) * invTol)),
			Y: int64(math.Round(float64(p.Y) * invTol)),
			Z: int64(math.Round(float64(p.Z) * invTol)),
		}
		at, ok := first[k]
		if !ok {
			at = int32(i)
			first[k] = at
		}
		corner[i], up[i] = at, int32(i)
	}
	root := func(c int32) int32 {
		for up[c] != c {
			up[c] = up[up[c]]
			c = up[c]
		}
		return c
	}
	indexed := len(m.Indices) >= 3
	// at is the first corner of triangle t, or -1 when it names a vertex that is not there.
	at := make([]int32, triCount)
	for t := range at {
		i := [3]int{3 * t, 3*t + 1, 3*t + 2}
		if indexed {
			i = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
		}
		if at[t] = -1; max(i[0], i[1], i[2]) >= nPos {
			continue
		}
		at[t] = corner[i[0]]
		for _, v := range i[1:] {
			if a, b := root(at[t]), root(corner[v]); a != b {
				up[max(a, b)] = min(a, b)
			}
		}
	}

	var islands [][]int
	number := make(map[int32]int)
	for t, c := range at {
		if c < 0 {
			continue
		}
		r := root(c)
		n, ok := number[r]
		if !ok {
			n = len(islands)
			number[r] = n
			islands = append(islands, nil)
		}
		islands[n] = append(islands[n], t)
	}
	return islands
}

// ExtractSubMeshRemap extracts a compact copy of p containing only the triangles in triIndices, and returns, for each vertex of the copy, the index of the vertex of p it came from, so per-vertex data the copy does not carry, such as morph target deltas, can follow it.
func ExtractSubMeshRemap(p scenemodel.Part, triIndices []int) (scenemodel.Part, []int) {
	src := p.Mesh
	nPos := len(src.Positions)
	indexed := len(src.Indices) >= 3

	hasNormals := len(src.Normals) == nPos
	hasUVs := len(src.UVs) == nPos
	hasUV2s := len(src.UV2s) == nPos
	hasTangents := len(src.Tangents) == nPos
	hasColors := len(src.Colors) == nPos
	hasLinearColors := len(src.LinearColors) == nPos
	hasVC := len(p.VertexColors) == nPos
	hasSkin := p.Skin != nil && len(p.Skin.Joints) == nPos && len(p.Skin.Weights) == nPos

	remap := make(map[int]uint32, len(triIndices)*3)
	var origin []int
	var dst render3d.Mesh
	var dstVC []math3d.Vec4
	var dstSkin *scenemodel.PartSkin
	if hasSkin {
		dstSkin = &scenemodel.PartSkin{}
	}

	addVert := func(oldIdx int) uint32 {
		if newIdx, ok := remap[oldIdx]; ok {
			return newIdx
		}
		newIdx := uint32(len(dst.Positions))
		remap[oldIdx] = newIdx
		origin = append(origin, oldIdx)
		dst.Positions = append(dst.Positions, src.Positions[oldIdx])
		if hasNormals {
			dst.Normals = append(dst.Normals, src.Normals[oldIdx])
		}
		if hasUVs {
			dst.UVs = append(dst.UVs, src.UVs[oldIdx])
		}
		if hasUV2s {
			dst.UV2s = append(dst.UV2s, src.UV2s[oldIdx])
		}
		if hasTangents {
			dst.Tangents = append(dst.Tangents, src.Tangents[oldIdx])
		}
		if hasColors {
			dst.Colors = append(dst.Colors, src.Colors[oldIdx])
		}
		if hasLinearColors {
			dst.LinearColors = append(dst.LinearColors, src.LinearColors[oldIdx])
		}
		if hasVC {
			dstVC = append(dstVC, p.VertexColors[oldIdx])
		}
		if hasSkin {
			dstSkin.Joints = append(dstSkin.Joints, p.Skin.Joints[oldIdx])
			dstSkin.Weights = append(dstSkin.Weights, p.Skin.Weights[oldIdx])
		}
		return newIdx
	}

	dst.Indices = make([]uint32, 0, len(triIndices)*3)
	kept := make([]int, 0, len(triIndices))
	for _, t := range triIndices {
		var i0, i1, i2 int
		if indexed {
			i0 = int(src.Indices[t*3])
			i1 = int(src.Indices[t*3+1])
			i2 = int(src.Indices[t*3+2])
		} else {
			i0, i1, i2 = t*3, t*3+1, t*3+2
		}
		if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nPos || i1 >= nPos || i2 >= nPos {
			continue
		}
		dst.Indices = append(dst.Indices, addVert(i0), addVert(i1), addVert(i2))
		kept = append(kept, t)
	}
	dst.Faces = meshfaces.Pick(src.Faces, meshfaces.Triangles(&src), kept)

	out := p
	out.Mesh = dst
	out.VertexColors = dstVC
	out.Skin = dstSkin
	out.LODs = nil
	return out, origin
}

func CountBuiltStats(b *scenemodel.Built) (verts, tris int, skinned bool) {
	if b == nil {
		return 0, 0, false
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			verts += len(p.Mesh.Positions)
			tris += scenecore2.TriangleCount(p.Mesh)
			if scenecore2.PartSkinned(d, p) {
				skinned = true
			}
		}
	}
	return verts, tris, skinned
}

func SummarizeBuilt(b *scenemodel.Built) (parts, materials, verts, tris int) {
	if b == nil {
		return 0, 0, 0, 0
	}
	mats := map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			parts++
			mats[p.MaterialID] = true
			verts += len(p.Mesh.Positions)
			tris += scenecore2.TriangleCount(p.Mesh)
		}
	}
	return parts, len(mats), verts, tris
}

func SanitizePartFilename(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "._")
	if s == "" {
		return "part"
	}
	return s
}

func UniqueSlug(base string, used map[string]int) string {
	if used[base] == 0 {
		used[base] = 1
		return base
	}
	for n := used[base] + 1; ; n++ {
		cand := fmt.Sprintf("%s_%d", base, n)
		if used[cand] == 0 {
			used[base] = n
			used[cand] = 1
			return cand
		}
	}
}
