package scene

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// LODParts holds one coarser level of a LOD chain: the parts each drawable draws at that level, as CaptureLODParts recorded them.
type LODParts map[*scenemodel.Drawable][]scenemodel.Part

// CaptureLODParts records the parts every visible drawable of b draws now, after a decimation, for AddLODSiblings. The parts keep the meshes they hold, which a later SnapshotDrawableMeshes restore replaces rather than changes.
func CaptureLODParts(b *scenemodel.Built) LODParts {
	out := LODParts{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !nodeChainVisible(d.Node) {
			continue
		}
		out[d] = slices.Clone(d.Parts)
	}
	return out
}

// CaptureFaceDecalParts records the parts of b's visible face decals, for RestoreLODParts to put back after a decimation. Face decals are never decimated: their lids and lash lines lie folded to nothing at rest, which a decimation removes, and their mouth opening and line are a few quads a decimation bends out of shape, so a coarser level would no longer blink or open its mouth. At a few thousand triangles they cost little, and every level drawing them whole lets AddLODSiblings share one mesh among the levels, as NSGo Game draws the finest decals at every distance.
func CaptureFaceDecalParts(b *scenemodel.Built) LODParts {
	out := LODParts{}
	for d, parts := range CaptureLODParts(b) {
		if keepsLODShapes(d) {
			out[d] = parts
		}
	}
	return out
}

// RestoreLODParts gives every drawable of parts back the parts recorded for it.
func RestoreLODParts(parts LODParts) {
	for d, p := range parts {
		d.Parts = slices.Clone(p)
	}
}

// LODSkip is a drawable AddLODSiblings left at one level, and why.
type LODSkip struct {
	Object string
	Node   string
	Reason string
	Fix    string
}

// LODSiblings is what AddLODSiblings did: the nodes that gained coarser levels and the drawables it left at one level.
type LODSiblings struct {
	// Nodes are the names of the finest-level nodes that gained _LOD<n> siblings, in drawable order.
	Nodes   []string
	Skipped []LODSkip
	// Drawables holds the drawable of each coarser level by the finest level's drawable, nil where the level's node could not be added.
	Drawables map[*scenemodel.Drawable][]*scenemodel.Drawable
}

// AddLODSiblings gives every visible drawable of b a sibling node per coarser level, named <name>_LOD<n> and drawing that level's parts, which is how NSGo Game's scenemodel pairs the levels of one glTF file (gltf.ParseLODNodeName). Exported in one GLB, the levels share its materials and textures. flat says the export flattens every node to a root, so a name must be unique across the file rather than among its siblings. Coarser parts whose geometry changed get MeshIDs of their own, so the exporter never shares their accessors with another level; parts a level keeps as they are, such as face decals (CaptureFaceDecalParts), keep theirs, and the levels share one mesh. The returned function removes the siblings again.
func AddLODSiblings(b *scenemodel.Built, levels []LODParts, flat bool) (LODSiblings, func()) {
	var rep LODSiblings
	if b == nil || len(levels) == 0 {
		return rep, func() {}
	}
	type candidate struct {
		d    *scenemodel.Drawable
		base string
	}
	var cands []candidate
	// taken counts the names in each sibling group: one group for a flattened export, the parent's children otherwise.
	taken := map[*scene3d.Node]map[string]int{}
	group := func(n *scene3d.Node) *scene3d.Node {
		if flat {
			return nil
		}
		return n.Parent()
	}
	count := func(n *scene3d.Node, name string) {
		g := group(n)
		if taken[g] == nil {
			taken[g] = map[string]int{}
		}
		taken[g][name]++
	}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			count(d.Node, d.Node.Name)
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || len(d.Parts) == 0 || !nodeChainVisible(d.Node) {
			continue
		}
		skip := func(reason, fix string) {
			rep.Skipped = append(rep.Skipped, LODSkip{Object: d.Object, Node: d.Node.Name, Reason: reason, Fix: fix})
		}
		name := d.Node.Name
		base := name
		if lb, lv, ok := gltf.ParseLODNodeName(name); ok {
			if lv != 0 {
				skip(fmt.Sprintf("its node %q already names LOD level %d", name, lv), "rename the node without its _LOD suffix")
				continue
			}
			base = lb
		}
		switch {
		case name == "":
			skip("its node has no name for the _LOD<n> siblings to share", "name the node")
			continue
		case d.Node.Parent() == nil:
			skip("its node has no parent to hold the _LOD<n> siblings", "")
			continue
		case taken[group(d.Node)][name] > 1:
			skip(fmt.Sprintf("another node is also named %q, so the engine could not tell their levels apart", name), "give each node a name of its own")
			continue
		}
		ok := true
		for _, lv := range levels {
			parts := lv[d]
			if len(parts) != len(d.Parts) {
				skip("a coarser level lost one of its parts", "raise the coarsest -lods ratio")
				ok = false
				break
			}
			for _, p := range parts {
				if len(p.Mesh.Positions) == 0 {
					skip("a coarser level decimated one of its parts away", "raise the coarsest -lods ratio")
					ok = false
					break
				}
			}
			if !ok {
				break
			}
		}
		if ok {
			for k := range levels {
				if taken[group(d.Node)][lodName(base, k+1)] > 0 {
					skip(fmt.Sprintf("a node is already named %q", lodName(base, k+1)), fmt.Sprintf("rename the node named %q", lodName(base, k+1)))
					ok = false
					break
				}
			}
		}
		if ok {
			cands = append(cands, candidate{d, base})
		}
	}

	var next uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			next = max(next, p.MeshID+1)
		}
	}
	objectOf := map[*scene3d.Node]string{}
	for _, id := range slices.Sorted(maps.Keys(b.Objects)) {
		if n := b.Objects[id]; n != nil {
			if _, ok := objectOf[n]; !ok {
				objectOf[n] = id
			}
		}
	}
	nDrawables := len(b.Drawables)
	var added []*scene3d.Node
	var addedObjects []string
	rep.Drawables = map[*scenemodel.Drawable][]*scenemodel.Drawable{}
	for _, c := range cands {
		d := c.d
		rep.Drawables[d] = make([]*scenemodel.Drawable, len(levels))
		for k, lv := range levels {
			sib := scene3d.NewNode(lodName(c.base, k+1))
			sib.SetLocal(d.Node.Local)
			sib.Layer = d.Node.Layer
			if err := d.Node.Parent().AddChild(sib); err != nil {
				continue
			}
			added = append(added, sib)
			parts := slices.Clone(lv[d])
			for pi := range parts {
				if parts[pi].MeshID != d.Parts[pi].MeshID {
					parts[pi].MeshID = next
					next++
				}
				parts[pi].LODs = nil
			}
			nd := *d
			nd.Node = sib
			nd.Parts = parts
			b.Drawables = append(b.Drawables, &nd)
			rep.Drawables[d][k] = &nd
			if id, ok := objectOf[d.Node]; ok {
				key := uniqueKey(b.Objects, lodName(id, k+1))
				b.Objects[key] = sib
				addedObjects = append(addedObjects, key)
			}
		}
		rep.Nodes = append(rep.Nodes, d.Node.Name)
	}
	return rep, func() {
		for _, n := range added {
			if p := n.Parent(); p != nil {
				p.RemoveChild(n)
			}
		}
		for _, k := range addedObjects {
			delete(b.Objects, k)
		}
		clear(b.Drawables[nDrawables:])
		b.Drawables = b.Drawables[:nDrawables]
	}
}

// lodName is the name of level n of the node or object named base under the _LOD<n> convention.
func lodName(base string, n int) string {
	return fmt.Sprintf("%s_LOD%d", base, n)
}

// uniqueKey returns key, or key with the first ".<n>" suffix m does not hold yet.
func uniqueKey(m map[string]*scene3d.Node, key string) string {
	if _, ok := m[key]; !ok {
		return key
	}
	for i := 1; ; i++ {
		k := fmt.Sprintf("%s.%d", key, i)
		if _, ok := m[k]; !ok {
			return k
		}
	}
}

// DropLODMorphs takes the morph targets off the drawables among siblings, as AddLODSiblings added them, that draw level keep or coarser, so only the keep finest levels carry the face's shapes, which show up close. Face decals keep every shape on every level: a few thousand triangles drawing a painted face's lids and mouth, so the face still blinks and speaks at a distance, where the body's jaw, whose shapes move much of the hair too, stays still. The decals are a mesh of their own, so the body's coarser levels list no targets at all rather than zeroed ones. The siblings share no parts with their finest level, so that level keeps its targets.
func DropLODMorphs(siblings []*scenemodel.Drawable, keep int) error {
	for _, d := range siblings {
		if d == nil || d.Node == nil || len(d.MorphTargetNames()) == 0 {
			continue
		}
		base, level, ok := gltf.ParseLODNodeName(d.Node.Name)
		if !ok || level < keep || isCodeFaceName(base) {
			continue
		}
		for pi := range d.Parts {
			if err := d.SetMorphTargets(pi, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// keepsLODShapes reports whether DropLODMorphs leaves d its morph targets on every level: d is face decals.
func keepsLODShapes(d *scenemodel.Drawable) bool {
	base := d.Node.Name
	if b, _, ok := gltf.ParseLODNodeName(base); ok {
		base = b
	}
	return isCodeFaceName(base)
}
