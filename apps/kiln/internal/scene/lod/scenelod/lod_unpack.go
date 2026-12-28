package scenelod

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// GLBLODChains describes the LOD chains of a model, for the file written from it to hold them in the same layout.
type GLBLODChains struct {
	// MSFT says the file held coarser levels as MSFT_lod alternates outside the scene, as WriteGLBMSFTLOD writes them, rather than as <node>_LOD<n> nodes in it.
	MSFT bool
	// Bases are the finest-level nodes that have coarser levels, Levels the length of the longest chain and Coverage, under MSFT, the share of the viewport height each level draws at, the coarsest 0.
	Bases    []string
	Levels   int
	Coverage []float32
}

// Format is the form scenemodel.ExportOptions.LODFormat writes the chains in to keep their layout.
func (c GLBLODChains) Format() scenemodel.LODFormat {
	if c.MSFT {
		return scenemodel.LODFormatMSFT
	}
	return scenemodel.LODFormatSiblings
}

// UnpackLODDecals returns glb with the face decals WriteGLBMSFTLOD moved under the MSFT_lod alternates of the body they lie on back beside its finest node, each level a <node>_LOD<n> sibling, so NSGo Game loads them as a chain of Part.LODs of their own. Left below the alternates they load as a drawable for each level (scenemodel.Drawable.LODLevel), which suits kiln glbopt, but the USD lod variant set is written from Part.LODs, and kiln atlas would give each level a place of its own in the atlas. The alternates stay as they are, and so do decals below a level with a transform. A file without such decals comes back unchanged.
func UnpackLODDecals(glb []byte) ([]byte, error) {
	doc, bin, err := GlbParts(glb)
	if err != nil {
		return nil, fmt.Errorf("lod unpack: %w", err)
	}
	var nodes, scenes []map[string]json.RawMessage
	for key, dst := range map[string]*[]map[string]json.RawMessage{"nodes": &nodes, "scenes": &scenes} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("lod unpack: %s: %w", key, err)
			}
		}
	}
	list := func(obj map[string]json.RawMessage, key string) []int {
		var out []int
		if raw, ok := obj[key]; ok {
			_ = json.Unmarshal(raw, &out)
		}
		return out
	}
	names := make([]string, len(nodes))
	parent := slices.Repeat([]int{-1}, len(nodes))
	for i, n := range nodes {
		if raw, ok := n["name"]; ok {
			_ = json.Unmarshal(raw, &names[i])
		}
		for _, ch := range list(n, "children") {
			if ch >= 0 && ch < len(nodes) {
				parent[ch] = i
			}
		}
	}
	changed := false
	for i := range nodes {
		ids, err := nodeLODs(nodes[i])
		if err != nil {
			return nil, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
		}
		// Decals below a node with a transform of its own would move with it, and WriteGLBMSFTLOD puts none there.
		plain := PlainTransform(nodes[i])
		for _, id := range ids {
			plain = plain && (id < 0 || id >= len(nodes) || PlainTransform(nodes[id]))
		}
		// decals are the children of the node by name without a _LOD0 suffix, which face decals under its levels pair with.
		decals := map[string]int{}
		if len(ids) > 0 && plain {
			for _, n := range list(nodes[i], "children") {
				if n < 0 || n >= len(nodes) {
					continue
				}
				name := names[n]
				if b, l0, ok := gltf.ParseLODNodeName(name); ok && l0 == 0 {
					name = b
				}
				if _, dup := decals[name]; !dup {
					decals[name] = n
				}
			}
		}
		moved := map[int]bool{}
		var add []int
		for k, id := range ids {
			if id < 0 || id >= len(nodes) {
				return nil, fmt.Errorf("lod unpack: node %q: MSFT_lod id %d out of range", names[i], id)
			}
			for _, ch := range list(nodes[id], "children") {
				if ch < 0 || ch >= len(nodes) {
					continue
				}
				base, lv, ok := gltf.ParseLODNodeName(names[ch])
				decal, paired := decals[base]
				if !ok || lv != k+1 || !paired {
					continue
				}
				for _, n := range []int{ch, decal} {
					if !moved[n] {
						moved[n] = true
						add = append(add, n)
					}
				}
			}
			if err := DropIndices(nodes[id], "children", moved); err != nil {
				return nil, err
			}
		}
		if len(add) == 0 {
			continue
		}
		changed = true
		if err := DropIndices(nodes[i], "children", moved); err != nil {
			return nil, err
		}
		// They go where the node is: among its parent's children, or the roots of every scene that lists it.
		if p := parent[i]; p >= 0 {
			if err := AddChildren(nodes[p], add); err != nil {
				return nil, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
			}
			continue
		}
		for _, s := range scenes {
			roots := list(s, "nodes")
			if !slices.Contains(roots, i) {
				continue
			}
			if s["nodes"], err = json.Marshal(append(roots, add...)); err != nil {
				return nil, err
			}
		}
	}
	if !changed {
		return glb, nil
	}
	if doc["nodes"], err = json.Marshal(nodes); err != nil {
		return nil, err
	}
	if scenes != nil {
		if doc["scenes"], err = json.Marshal(scenes); err != nil {
			return nil, err
		}
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return scenecore1.PackGLB(jb, bin), nil
}

// nodeLODs returns the MSFT_lod ids of node, as SetNodeLOD writes them.
func nodeLODs(node map[string]json.RawMessage) ([]int, error) {
	var exts struct {
		MSFTLOD struct {
			IDs []int `json:"ids"`
		} `json:"MSFT_lod"`
	}
	if raw, ok := node["extensions"]; ok {
		if err := json.Unmarshal(raw, &exts); err != nil {
			return nil, fmt.Errorf("extensions: %w", err)
		}
	}
	return exts.MSFTLOD.IDs, nil
}

// TakeLODLevels takes the coarser levels b's drawables hold as Part.LODs out of their parts and returns them as chains of drawables, for passes that work on whole drawables, such as kiln glbopt's; PutLODLevels puts them back. A chain is a drawable with coarser levels and then each level's, by level and nil where the drawable draws nothing. Each level is a copy of its drawable with the parts it draws there, those beyond the drawable's own (PartLOD.Extra) included, with their geometry, influences, colors, material, material variants and morph targets, the weights it is drawn with and the joints it is limited to as its skin, without one when it is rigid. It stands at the level's own node (LODNode.Node), or else at one that is in no scene, so a pass that empties the level leaves the drawable's node alone. What else a level has of its own stays in the drawable's LODNodes.
func TakeLODLevels(b *scenemodel.Built) [][]*scenemodel.Drawable {
	if b == nil {
		return nil
	}
	var out [][]*scenemodel.Drawable
	skins := map[string]*scenemodel.Skin{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		count := partLevels(d)
		if count < 2 {
			continue
		}
		chain := make([]*scenemodel.Drawable, count)
		chain[0] = d
		model, nodes := levelNodes(b, d.Node)
		if len(nodes) != count-1 {
			// NSGo Game left out a level, and which is not known.
			nodes = nil
		}
		for k := 1; k < count; k++ {
			items := lodLevelItems(d, k)
			if len(items) == 0 {
				continue
			}
			parts := make([]scenemodel.Part, len(items))
			for i, it := range items {
				q := d.Parts[it.part]
				if it.lv.Material != nil {
					// The copy would name the level's material after the part's.
					q = scenemodel.Part{Material: *it.lv.Material, MaterialID: it.lv.MaterialID, Variants: q.Variants}
					if q.Material.Name == "" {
						q.Material.Name = it.lv.SourceMaterialName()
					}
				}
				if it.lv.Variants != nil || it.extra >= 0 {
					q.Variants = it.lv.Variants
				}
				// A pass may write to the variants, which the drawable's part shares.
				q.Variants = slices.Clone(q.Variants)
				q.Mesh, q.MeshID, q.VertexColors, q.Skin, q.Lightmap, q.LODs = it.lv.Mesh, it.lv.MeshID, it.lv.VertexColors, it.lv.Skin, nil, nil
				parts[i] = q
			}
			nd := *d
			nd.Parts, nd.LODNodes = parts, nil
			if !slices.ContainsFunc(parts, func(p scenemodel.Part) bool { return p.Skin != nil }) {
				// A rigid level of a skinned drawable, such as a far card.
				nd.Skin = nil
			}
			if k < len(d.LODNodes) {
				nd.Node = d.LODNodes[k].Node
			}
			if nd.Node == d.Node || nd.Node == nil {
				nd.Node = scene3d.NewNode(lodLevelNodeName(d.Node.Name, k))
				nd.Node.SetLocal(d.Node.Local)
				nd.Node.Visible, nd.Node.Enabled, nd.Node.Layer = d.Node.Visible, d.Node.Enabled, d.Node.Layer
				if nodes != nil {
					model.Nodes[nodes[k-1]] = nd.Node
				}
			}
			setLevelMorphTargets(d, &nd, items, k)
			narrowLevelSkin(&nd, items, k, skins)
			chain[k] = &nd
		}
		for pi := range d.Parts {
			d.Parts[pi].LODs = nil
		}
		out = append(out, chain)
	}
	return out
}

// levelNodes returns the model node n was built for and the indices of the glTF nodes of its coarser levels, finest first, as NSGo Game pairs them: its MSFT_lod alternates, or else the _LOD<n> nodes beside it. NSGo Game builds a node only for one with a place of its own (LODNode.Node), so the other entries in the model's Nodes are nil.
func levelNodes(b *scenemodel.Built, n *scene3d.Node) (*scenemodel.Model, []int) {
	for _, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		ni := slices.Index(m.Nodes, n)
		if ni < 0 || ni >= len(m.Doc.Nodes) {
			continue
		}
		valid := func(id int) bool { return id >= 0 && id < len(m.Doc.Nodes) && id < len(m.Nodes) }
		if ids := m.Doc.Nodes[ni].LODs; len(ids) > 0 {
			return m, slices.DeleteFunc(slices.Clone(ids), func(id int) bool { return id == ni || !valid(id) || m.Doc.Nodes[id].Mesh < 0 })
		}
		base, own, ok := gltf.ParseLODNodeName(m.Doc.Nodes[ni].Name)
		if !ok {
			base, own = m.Doc.Nodes[ni].Name, 0
		}
		var siblings []int
		if parent := m.Doc.Nodes[ni].Parent; parent >= 0 {
			siblings = m.Doc.Nodes[parent].Children
		} else if at := slices.IndexFunc(m.Doc.Scenes, func(s gltf.Scene) bool { return slices.Contains(s.Roots, ni) }); at >= 0 {
			siblings = m.Doc.Scenes[at].Roots
		}
		byLevel := map[int]int{}
		for _, id := range siblings {
			if !valid(id) || m.Doc.Nodes[id].Mesh < 0 || len(m.Doc.Nodes[id].LODs) > 0 {
				continue
			}
			if nb, lv, ok := gltf.ParseLODNodeName(m.Doc.Nodes[id].Name); ok && nb == base && lv > own {
				if _, dup := byLevel[lv]; !dup {
					byLevel[lv] = id
				}
			}
		}
		var out []int
		for _, lv := range slices.Sorted(maps.Keys(byLevel)) {
			out = append(out, byLevel[lv])
		}
		return m, out
	}
	return nil, nil
}

// PutLODLevels gives the finest drawable of chain, laid out as TakeLODLevels returns one, its coarser levels as Part.LODs: a level's parts pair with the drawable's in order, those beyond them are the level's extra ones, and a level that is nil draws nothing. ratios are the smallest share of the viewport height each level is drawn at (LODRatios), or nil for the drawable to have none.
func PutLODLevels(b *scenemodel.Built, chain []*scenemodel.Drawable, ratios []float32) error {
	d := chain[0]
	own := func(k int) bool { return k < len(d.LODNodes) && d.LODNodes[k].Node != nil }
	for _, m := range b.Models {
		if m == nil {
			continue
		}
		for i := range m.Nodes {
			if m.Nodes[i] == nil {
				continue
			}
			if k := slices.IndexFunc(chain, func(lv *scenemodel.Drawable) bool { return lv != nil && lv.Node == m.Nodes[i] }); k > 0 && !own(k) {
				m.Nodes[i] = nil
			}
		}
	}
	if len(d.Parts) == 0 {
		return nil
	}
	ratio := func(k int) float32 {
		if k < len(ratios) {
			return ratios[k]
		}
		return 0
	}
	for pi := range d.Parts {
		p := &d.Parts[pi]
		p.LODs = append(make([]scenemodel.PartLOD, 0, len(chain)), partLevel(p))
		p.LODs[0].MinScreenRatio = ratio(0)
	}
	weights := d.MorphWeights()
	for k, lv := range chain {
		if k == 0 {
			continue
		}
		var parts []scenemodel.Part
		var joints []int
		if lv != nil {
			parts = lv.Parts
			if lv.Skin != nil && lv.Skin != d.Skin {
				var err error
				if joints, err = skinSubset(d.Skin, lv.Skin); err != nil {
					return fmt.Errorf("lod %d of %q: %w", k, d.Node.Name, err)
				}
			}
		}
		for pi := range d.Parts {
			l := scenemodel.PartLOD{}
			if pi < len(parts) {
				l = partLevelOn(&parts[pi], &d.Parts[pi], joints)
			}
			l.MinScreenRatio = ratio(k)
			d.Parts[pi].LODs = append(d.Parts[pi].LODs, l)
		}
		first := &d.Parts[0].LODs[k]
		for pi := len(d.Parts); pi < len(parts); pi++ {
			// A part beyond the drawable's own names its material, which NSGo Game draws an extra one with.
			first.Extra = append(first.Extra, partLevelOn(&parts[pi], nil, joints))
		}
		for pi := range parts {
			targets := lv.MorphTargets(pi)
			if len(targets) == 0 {
				continue
			}
			var err error
			if pi < len(d.Parts) {
				err = d.SetLODMorphTargets(pi, k, targets)
			} else {
				err = d.SetLODExtraMorphTargets(0, k, pi-len(d.Parts), targets)
			}
			if err != nil {
				return err
			}
		}
		// A level that is posed apart from the drawable, as an animation of its own does, keeps its weights.
		if lv != nil && own(k) {
			if w := lv.MorphWeights(); len(w) > 0 && !slices.Equal(w, weights) {
				if err := d.SetLODMorphWeights(k, w); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// LODRatios returns the smallest share of the viewport height each level of d is drawn at, level 0 first, or nil when d has no coarser levels.
func LODRatios(d *scenemodel.Drawable) []float32 {
	for pi := range d.Parts {
		if lods := d.Parts[pi].LODs; len(lods) > 1 && len(lods) == partLevels(d) {
			out := make([]float32, len(lods))
			for k := range lods {
				out[k] = lods[k].MinScreenRatio
			}
			return out
		}
	}
	return nil
}

// lodLevelItem is one part that a drawable draws at a coarser level: the level lv of the drawable's part numbered part, or one of the parts that level draws beyond the drawable's own (PartLOD.Extra).
type lodLevelItem struct {
	part int
	// extra is the index of lv in PartLOD.Extra, -1 for the level itself.
	extra int
	lv    scenemodel.PartLOD
}

// lodLevelItems returns the parts d draws at coarser level k, in the order the model's mesh for that level has them: the level of each of d's parts that is not hidden there, then the extra ones.
func lodLevelItems(d *scenemodel.Drawable, k int) []lodLevelItem {
	var own, extra []lodLevelItem
	for pi := range d.Parts {
		if k >= len(d.Parts[pi].LODs) {
			continue
		}
		lv := d.Parts[pi].LODs[k]
		if len(lv.Mesh.Positions) > 0 {
			own = append(own, lodLevelItem{pi, -1, lv})
		}
		for x, ex := range lv.Extra {
			if len(ex.Mesh.Positions) > 0 {
				extra = append(extra, lodLevelItem{pi, x, ex})
			}
		}
	}
	return append(own, extra...)
}

// narrowLevelSkin gives nd, level k of a skinned drawable as TakeLODLevels copied it from items, a skin of the joints its parts are limited to (PartLOD.SkinJoints), when each lists some. skins holds the skins made so far, which the levels of other drawables share.
func narrowLevelSkin(nd *scenemodel.Drawable, items []lodLevelItem, k int, skins map[string]*scenemodel.Skin) {
	src := nd.Skin
	if src == nil {
		return
	}
	var keep []int
	for _, it := range items {
		if it.lv.Skin == nil || len(it.lv.SkinJoints) == 0 {
			return
		}
		keep = append(keep, it.lv.SkinJoints...)
	}
	slices.Sort(keep)
	keep = slices.Compact(keep)
	if len(keep) >= len(src.Joints) {
		return
	}
	key := fmt.Sprintf("%p %v", src, keep)
	if skins[key] == nil {
		skins[key] = subsetSkin(src, keep, k)
	}
	nd.Skin = skins[key]
	local := make([]uint16, len(src.Joints))
	for i, j := range keep {
		local[j] = uint16(i)
	}
	for pi := range nd.Parts {
		ps := nd.Parts[pi].Skin
		out := &scenemodel.PartSkin{Joints: make([][4]uint16, len(ps.Joints)), Weights: ps.Weights}
		for v, js := range ps.Joints {
			for i, j := range js {
				if int(j) < len(local) {
					out.Joints[v][i] = local[j]
				}
			}
		}
		nd.Parts[pi].Skin = out
	}
}

// setLevelMorphTargets gives the parts of nd, level k of d as TakeLODLevels copied it from items, the morph targets each has of its own (Drawable.LODMorphTargets), in place of the part's targets the copies carry, which do not fit their geometry, and the weights the level is drawn with. A level whose target count differs from d's, which d's weights do not drive, gets none.
func setLevelMorphTargets(d, nd *scenemodel.Drawable, items []lodLevelItem, k int) {
	for pi := range nd.Parts {
		_ = nd.SetMorphTargets(pi, nil)
	}
	names := d.MorphTargetNames()
	if len(names) == 0 {
		return
	}
	set := false
	for pi, it := range items {
		targets := d.LODMorphTargets(it.part, k)
		if it.extra >= 0 {
			targets = d.LODExtraMorphTargets(it.part, k, it.extra)
		}
		if len(targets) == len(names) && nd.SetMorphTargets(pi, targets) == nil {
			set = true
		}
	}
	if !set {
		return
	}
	weights := d.LODMorphWeights(k)
	if weights == nil {
		weights = d.MorphWeights()
	}
	_ = nd.SetMorphWeights(weights)
}

// PartLODChains describes the LOD chains b's drawables hold as Part.LODs, with the names the exporter writes their finest nodes with, and the layout the model files of b have them in.
func PartLODChains(b *scenemodel.Built) GLBLODChains {
	var c GLBLODChains
	if b == nil {
		return c
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		n := partLevels(d)
		if n < 2 {
			continue
		}
		if n > c.Levels {
			c.Levels, c.Coverage = n, LODRatios(d)
		}
		name := d.Node.Name
		if name == "" {
			name = d.Object
		}
		if !slices.Contains(c.Bases, name) {
			c.Bases = append(c.Bases, name)
		}
	}
	for _, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		for i := range m.Doc.Nodes {
			n := &m.Doc.Nodes[i]
			if len(n.LODs) == 0 {
				continue
			}
			c.MSFT = true
			// The longest chain may be one UnpackLODDecals laid beside its body, which has no thresholds of its own.
			if len(n.LODScreenCoverage) == c.Levels {
				c.Coverage = slices.Clone(n.LODScreenCoverage)
			}
		}
	}
	if !c.MSFT {
		c.Coverage = nil
	}
	return c
}

// LODProblems describes what NSGo Game leaves out of the coarser levels of b's models, and so what a file written from b lacks: what Model.LODProblems lists, the levels it cannot pose with their finest level's skin (LODSkinProblem), and the morph targets of a level that has another number of them than its finest one, whose weights do not drive them.
func LODProblems(b *scenemodel.Built) []string {
	if b == nil {
		return nil
	}
	var out []string
	for _, key := range slices.Sorted(maps.Keys(b.Models)) {
		m := b.Models[key]
		if m == nil || m.Doc == nil {
			continue
		}
		for ni, n := range m.Nodes {
			if n == nil {
				continue
			}
			_, nodes := levelNodes(b, n)
			for _, lod := range nodes {
				level := fmt.Sprintf("LOD level %q of node %q", m.Doc.Nodes[lod].Name, m.Doc.Nodes[ni].Name)
				if p := scenemodel.LODSkinProblem(m.Doc, ni, lod); p != "" {
					out = append(out, fmt.Sprintf("%s %s, so it is left out", level, p))
				} else if have, want := morphTargetCount(m.Doc, lod), morphTargetCount(m.Doc, ni); have > 0 && have != want {
					out = append(out, fmt.Sprintf("%s has another number of morph targets than the finest level (%d, not %d), so they are left out", level, have, want))
				}
			}
		}
		out = append(out, m.LODProblems...)
	}
	return out
}

// morphTargetCount is the number of morph targets of the mesh of node ni of doc, which is the same for each of its primitives.
func morphTargetCount(doc *gltf.Document, ni int) int {
	mi := doc.Nodes[ni].Mesh
	if mi < 0 || mi >= len(doc.Meshes) || len(doc.Meshes[mi].Primitives) == 0 {
		return 0
	}
	return len(doc.Meshes[mi].Primitives[0].Targets)
}

// LODGroupDrawables returns the drawables of b that are drawn at one level of another node's LOD chain only, so that joining one with a drawable elsewhere would draw it at the wrong distances: those below a coarser level (Drawable.LODLevel), such as the face decals of a coarser body, and those below the finest node of such a chain, which its coarser levels replace.
func LODGroupDrawables(b *scenemodel.Built) map[*scenemodel.Drawable]bool {
	out := map[*scenemodel.Drawable]bool{}
	finest := map[*scene3d.Node]bool{}
	seen := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d.LODLevel() == 0 || d.Node == nil {
			continue
		}
		out[d] = true
		for n := d.Node.Parent(); n != nil && !seen[n]; n = n.Parent() {
			seen[n] = true
			for _, m := range b.Models {
				if m == nil || m.Doc == nil {
					continue
				}
				if ni := slices.Index(m.Nodes, n); ni >= 0 && len(scenemodel.LODAlternateNodes(m.Doc, ni)) > 0 {
					finest[n] = true
				}
			}
		}
	}
	if len(finest) == 0 {
		return out
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for n := d.Node; n != nil; n = n.Parent() {
			if finest[n] {
				out[d] = true
				break
			}
		}
	}
	return out
}

// partLevels is the length of d's longest Part.LODs, 1 when none has coarser levels.
func partLevels(d *scenemodel.Drawable) int {
	n := 1
	for i := range d.Parts {
		n = max(n, len(d.Parts[i].LODs))
	}
	return n
}

// ReplaceFS serves files, by slash-separated name, in place of the files of fsys they replace or beside them, and everything else from fsys.
func ReplaceFS(fsys fs.FS, files map[string][]byte) fs.FS { return replaceFS{fsys, files} }

type replaceFS struct {
	fs.FS
	files map[string][]byte
}

func (r replaceFS) Open(name string) (fs.File, error) {
	data, ok := r.files[name]
	if !ok {
		return r.FS.Open(name)
	}
	info, err := fs.Stat(r.FS, name)
	if err != nil {
		// A file added beside the others, such as the .glb FBXModelFS converts, takes the information of a plain file.
		info = addedInfo(path.Base(name))
	}
	return &memFile{Reader: bytes.NewReader(data), info: sizedInfo{info, int64(len(data))}}, nil
}

// memFile is a file served from memory, with the FileInfo of the file it replaces sized to its data.
type memFile struct {
	*bytes.Reader
	info fs.FileInfo
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f.info, nil }

func (f *memFile) Close() error { return nil }

type sizedInfo struct {
	fs.FileInfo
	size int64
}

func (i sizedInfo) Size() int64 { return i.size }

// addedInfo is the information of a read-only plain file named by it, served by ReplaceFS where the underlying file system has none.
type addedInfo string

func (a addedInfo) Name() string { return string(a) }

func (a addedInfo) Size() int64 { return 0 }

func (a addedInfo) Mode() fs.FileMode { return 0o444 }

func (a addedInfo) ModTime() time.Time { return time.Time{} }

func (a addedInfo) IsDir() bool { return false }

func (a addedInfo) Sys() any { return nil }
