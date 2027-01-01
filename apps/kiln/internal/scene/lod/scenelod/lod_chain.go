package scenelod

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LODParts holds one coarser level of a LOD chain: the parts each drawable draws at that level, as CaptureLODParts recorded them.
type LODParts map[*scenemodel.Drawable][]scenemodel.Part

// CaptureLODParts records the parts every visible drawable of b draws now, after a decimation, for AttachLODLevels. The parts keep the meshes they hold, which a later SnapshotDrawableMeshes restore replaces rather than changes.
func CaptureLODParts(b *scenemodel.Built) LODParts {
	out := LODParts{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		out[d] = slices.Clone(d.Parts)
	}
	return out
}

// RestoreLODParts gives every drawable of parts back the parts recorded for it.
func RestoreLODParts(parts LODParts) {
	for d, p := range parts {
		d.Parts = slices.Clone(p)
	}
}

// LODSkip is a drawable AttachLODLevels left at one level, and why.
type LODSkip struct {
	Object string
	Node   string
	Reason string
	Fix    string
}

// LODAttachment is what AttachLODLevels did: the nodes whose drawables gained coarser levels and the drawables it left at one level.
type LODAttachment struct {
	// Nodes are the names of the nodes the exporter writes _LOD<n> siblings of, in drawable order.
	Nodes   []string
	Skipped []LODSkip
	// Replaced are the objects whose own coarser levels the export leaves out.
	Replaced []string
	// removed are the nodes the levels leaving were drawn at.
	removed map[*scene3d.Node]bool
}

// KeptAnimations returns anims without the channels of the nodes the levels leaving were drawn at and of those below them, which the exporter would otherwise write as empty nodes with a new level's name. It does not change anims.
func (a LODAttachment) KeptAnimations(anims []scenemodel.GLBAnimation) []scenemodel.GLBAnimation {
	if len(a.removed) == 0 {
		return anims
	}
	gone := func(n *scene3d.Node) bool {
		for ; n != nil; n = n.Parent() {
			if a.removed[n] {
				return true
			}
		}
		return false
	}
	out := slices.Clone(anims)
	for i := range out {
		out[i].Channels = slices.DeleteFunc(slices.Clone(out[i].Channels), func(ch scenemodel.GLBChannel) bool { return gone(ch.Node) })
		out[i].Pointers = slices.DeleteFunc(slices.Clone(out[i].Pointers), func(ch scenemodel.GLBPointerChannel) bool {
			return ch.Target != nil && gone(ch.Target.Node)
		})
	}
	return out
}

// LODAttachOptions says how AttachLODLevels makes the levels of a chain.
type LODAttachOptions struct {
	// Flat says the export flattens every node to a root, so a name must be unique across the file rather than among its siblings.
	Flat bool
	// Skins holds, for each level, the skins its drawables bind fewer joints with (LODGenLevel.Skins); a drawable without one keeps its own skin.
	Skins []map[*scenemodel.Drawable]*scenemodel.Skin
	// KeepShapes reports whether coarser level n of d keeps its morph targets; nil keeps every level's.
	KeepShapes func(d *scenemodel.Drawable, n int) bool
	// DropBlank leaves out the levels that draw nothing: no triangle has area at rest and the level has no morph target to open one, such as face decals folded away until an expression opens them.
	DropBlank bool
}

// AttachLODLevels gives every visible drawable of b the coarser levels levels as Part.LODs, which the exporter writes as <name>_LOD<n> siblings of its node under ExportOptions.LODs and NSGo Game pairs again on load (gltf.ParseLODNodeName). Exported in one GLB, the levels share its materials and textures. Coarser parts whose geometry changed get MeshIDs of their own, so the exporter never shares their accessors with another level; parts a level keeps as they are, such as face decals, keep theirs, and their accessors are written once. A level draws with its own material where that differs from the finest part's, with its own morph targets and, where opts gives it a skin of fewer joints, limited to those (PartLOD.SkinJoints). The levels a model came with leave b, so the export writes these alone. A drawable that cannot have the levels keeps one and is reported. The returned function gives b its own levels back.
func AttachLODLevels(b *scenemodel.Built, levels []LODParts, opts LODAttachOptions) (LODAttachment, func(), error) {
	var rep LODAttachment
	if b == nil {
		return rep, func() {}, nil
	}
	type held struct {
		d     *scenemodel.Drawable
		lods  [][]scenemodel.PartLOD
		nodes []scenemodel.LODNode
		// places are the parents of the nodes in nodes, by level.
		places []*scene3d.Node
	}
	var own []held
	var next uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		h := held{d: d, nodes: d.LODNodes, places: make([]*scene3d.Node, len(d.LODNodes))}
		// What the levels leaving had of their own is not the new ones', and a node one was drawn at has the name of a new one's.
		for k, ln := range d.LODNodes {
			if ln.Node != nil && ln.Node.Parent() != nil {
				h.places[k] = ln.Node.Parent()
				h.places[k].RemoveChild(ln.Node)
				if rep.removed == nil {
					rep.removed = map[*scene3d.Node]bool{}
				}
				rep.removed[ln.Node] = true
			}
		}
		d.LODNodes = nil
		for pi := range d.Parts {
			p := &d.Parts[pi]
			next = max(next, p.MeshID+1)
			h.lods = append(h.lods, p.LODs)
			if len(p.LODs) > 1 && !slices.Contains(rep.Replaced, d.Object) {
				rep.Replaced = append(rep.Replaced, d.Object)
			}
			p.LODs = nil
		}
		own = append(own, h)
	}
	restore := func() {
		for _, h := range own {
			h.d.LODNodes = h.nodes
			for k, p := range h.places {
				if p != nil {
					h.nodes[k].Node.SetParent(p, false)
				}
			}
			for pi := range min(len(h.lods), len(h.d.Parts)) {
				h.d.Parts[pi].LODs = h.lods[pi]
			}
		}
	}

	if len(levels) == 0 {
		return rep, restore, nil
	}

	// taken counts the names in each sibling group: one group for a flattened export, the parent's children otherwise.
	taken := map[*scene3d.Node]map[string]int{}
	group := func(n *scene3d.Node) *scene3d.Node {
		if opts.Flat {
			return nil
		}
		return n.Parent()
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		g := group(d.Node)
		if taken[g] == nil {
			taken[g] = map[string]int{}
		}
		taken[g][d.Node.Name]++
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if skip := lodSkip(d, levels, taken[group(d.Node)]); skip != nil {
			rep.Skipped = append(rep.Skipped, *skip)
			continue
		}
		var err error
		if next, err = attachLevels(d, levels, next, opts); err != nil {
			restore()
			return LODAttachment{}, func() {}, err
		}
		rep.Nodes = append(rep.Nodes, d.Node.Name)
	}
	return rep, restore, nil
}

// lodSkip says why the exporter cannot write levels as coarser levels of d, or returns nil when it can. taken counts the names of the drawables' nodes in d's sibling group.
func lodSkip(d *scenemodel.Drawable, levels []LODParts, taken map[string]int) *LODSkip {
	skip := func(reason, fix string) *LODSkip {
		return &LODSkip{Object: d.Object, Node: d.Node.Name, Reason: reason, Fix: fix}
	}
	name := d.Node.Name
	base := name
	if lb, lv, ok := gltf.ParseLODNodeName(name); ok {
		if lv != 0 {
			return skip(fmt.Sprintf("its node %q already names LOD level %d", name, lv), "rename the node without its _LOD suffix")
		}
		base = lb
	}
	switch {
	case name == "":
		return skip("its node has no name for the _LOD<n> siblings to share", "name the node")
	case d.Node.Parent() == nil:
		return skip("its node has no parent to hold the _LOD<n> siblings", "")
	case taken[name] > 1:
		return skip(fmt.Sprintf("another node is also named %q, so the engine could not tell their levels apart", name), "give each node a name of its own")
	}
	for _, lv := range levels {
		parts := lv[d]
		if len(parts) != len(d.Parts) {
			return skip("a coarser level lost one of its parts", "raise the coarsest -lods ratio")
		}
		for pi, p := range parts {
			// Fur leaves the levels seen from farther away than it shows (furcoat.Thin).
			if len(p.Mesh.Positions) == 0 && furcoat.Shells(&d.Parts[pi]) == 0 {
				return skip("a coarser level decimated one of its parts away", "raise the coarsest -lods ratio")
			}
		}
	}
	for k := range levels {
		if taken[LodName(base, k+1)] > 0 {
			return skip(fmt.Sprintf("a node is already named %q", LodName(base, k+1)), fmt.Sprintf("rename the node named %q", LodName(base, k+1)))
		}
	}
	return nil
}

// attachLevels gives the parts of d the coarser levels levels holds for them, taking MeshIDs from next on, and returns the next free one.
func attachLevels(d *scenemodel.Drawable, levels []LODParts, next uint32, opts LODAttachOptions) (uint32, error) {
	for pi := range d.Parts {
		p := &d.Parts[pi]
		p.LODs = append(make([]scenemodel.PartLOD, 0, len(levels)+1), partLevel(p))
	}
	for k, lv := range levels {
		// level is d as it draws at this level.
		level := *d
		level.Parts = slices.Clone(lv[d])
		shaped := len(d.MorphTargetNames()) > 0 && (opts.KeepShapes == nil || opts.KeepShapes(d, k+1))
		if opts.DropBlank && !shaped && PartsBlank(level.Parts) {
			// An empty mesh on every part leaves the level out of the export.
			for pi := range d.Parts {
				d.Parts[pi].LODs = append(d.Parts[pi].LODs, scenemodel.PartLOD{})
			}
			continue
		}
		var joints []int
		var skin *scenemodel.Skin
		if k < len(opts.Skins) {
			skin = opts.Skins[k][d]
		}
		if skin != nil {
			var err error
			if joints, err = skinSubset(d.Skin, skin); err != nil {
				return next, fmt.Errorf("lod %d of %q: %w", k+1, d.Node.Name, err)
			}
		}
		for pi := range d.Parts {
			p, q := &d.Parts[pi], &level.Parts[pi]
			if len(q.Mesh.Positions) == 0 {
				p.LODs = append(p.LODs, scenemodel.PartLOD{})
				continue
			}
			if q.MeshID != p.MeshID {
				q.MeshID = next
				next++
			}
			var targets []scenemodel.MorphTarget
			if shaped {
				if targets = level.MorphTargets(pi); len(targets) > 0 {
					q.Mesh = restMesh(&level, pi)
				}
			}
			p.LODs = append(p.LODs, partLevelOn(q, p, joints))
			if len(targets) > 0 {
				if err := d.SetLODMorphTargets(pi, k+1, targets); err != nil {
					return next, err
				}
			}
		}
	}
	return next, nil
}

// partLevel returns the geometry of p as a detail level, drawn with the material of the part it is a level of.
func partLevel(p *scenemodel.Part) scenemodel.PartLOD {
	tris := len(p.Mesh.Indices) / 3
	if len(p.Mesh.Indices) == 0 {
		tris = len(p.Mesh.Positions) / 3
	}
	return scenemodel.PartLOD{Mesh: p.Mesh, MeshID: p.MeshID, VertexColors: p.VertexColors, Skin: p.Skin, Triangles: uint32(tris), Vertices: uint32(len(p.Mesh.Positions))}
}

// partLevelOn returns q as a coarser level of p, or of none of its drawable's parts when p is nil: drawn with its own material and material variants where those are not p's and, when joints is not nil, limited to the drawable's joints numbered joints, which q's influences index. A rigid level of a skinned part has the material to itself even where it is p's, as NSGo Game loads one.
func partLevelOn(q, p *scenemodel.Part, joints []int) scenemodel.PartLOD {
	l := partLevel(q)
	if p == nil || q.MaterialID != p.MaterialID || p.Skin != nil && q.Skin == nil {
		m := q.Material
		m.Name = q.MaterialExportName()
		l.Material, l.MaterialID = &m, q.MaterialID
	}
	switch {
	case p == nil:
		l.Variants = q.Variants
	case variantsKey(q) != variantsKey(p):
		// Without variants of its own the level would draw with p's.
		l.Variants = append([]scenemodel.PartVariant{}, q.Variants...)
	}
	if joints != nil && q.Skin != nil {
		l.Skin, l.SkinJoints = widenSkin(q.Skin, joints), joints
	}
	return l
}

// restMesh returns the mesh of part pi of d with every morph weight at 0, the shape its targets add to: a part built from a glTF mesh with default weights holds its mesh at those.
func restMesh(d *scenemodel.Drawable, pi int) render3d.Mesh {
	rest := *d
	rest.Skin = nil
	// The copy shares d's weights, so they are put back.
	weights := d.MorphWeights()
	if rest.SetMorphWeights(nil) != nil {
		return d.Parts[pi].Mesh
	}
	m, _ := rest.PosedMesh(pi)
	_ = rest.SetMorphWeights(weights)
	return m
}

// skinSubset returns the indices in full of the joints of sub, a skin that binds some of full's joints in the same order.
func skinSubset(full, sub *scenemodel.Skin) ([]int, error) {
	if full == nil {
		return nil, fmt.Errorf("a level has a skin its finest one lacks")
	}
	var out []int
	for j, n := range full.Joints {
		if len(out) < len(sub.Joints) && n == sub.Joints[len(out)] {
			out = append(out, j)
		}
	}
	if len(out) != len(sub.Joints) {
		return nil, fmt.Errorf("a level's skin binds a joint its finest one does not")
	}
	return out, nil
}

// widenSkin returns s, whose influences index a skin of the joints numbered joints in a wider one, with influences that index the wider one.
func widenSkin(s *scenemodel.PartSkin, joints []int) *scenemodel.PartSkin {
	out := &scenemodel.PartSkin{Joints: make([][4]uint16, len(s.Joints)), Weights: s.Weights}
	for v, js := range s.Joints {
		for i, j := range js {
			if int(j) < len(joints) {
				out.Joints[v][i] = uint16(joints[j])
			}
		}
	}
	return out
}

// lodName is the name of level n of the node or object named base under the _LOD<n> convention.
func LodName(base string, n int) string {
	return fmt.Sprintf("%s_LOD%d", base, n)
}

// lodLevelNodeName is the name the exporter gives level k of a node or mesh named name: a name that ends in _LOD<n> itself, such as a finest node's _LOD0, counts on from there.
func lodLevelNodeName(name string, k int) string {
	if base, n, ok := gltf.ParseLODNodeName(name); ok {
		return LodName(base, n+k)
	}
	return LodName(name, k)
}
