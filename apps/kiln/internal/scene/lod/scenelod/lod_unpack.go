package scenelod

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LodLevelMark hides the _LOD<n> suffix of a coarser level's node from NSGo Game, which would otherwise pair the level with its finest node into one drawable on load (gltf.ParseLODNodeName). UnpackGLBLODs puts it on the levels of the chains Part.LODs cannot hold (partLODsHold), such as the card kiln lodgen -far-lod adds to a skinned character (https://github.com/nsgo-dev/nsgo-game/issues/5159), so that each loads as a drawable of its own and kiln glbopt keeps it.
const LodLevelMark = "~kiln-level"

// GLBLODChains are the LOD chains of a binary glTF that UnpackGLBLODs read back, for RepackGLBLODs to write in the same layout.
type GLBLODChains struct {
	// MSFT says the coarser levels were MSFT_lod alternates outside the scene, as WriteGLBMSFTLOD wrote them, rather than <node>_LOD<n> nodes in it.
	MSFT bool
	// Bases are the finest-level nodes that have coarser levels, Levels the length of the longest chain and Coverage, under MSFT, the share of the viewport height each level draws at, the coarsest 0.
	Bases    []string
	Levels   int
	Coverage []float32
	// lengths is the number of levels of each MSFT_lod chain by its finest node's name.
	lengths map[string]int
}

// Member reports whether a node named name belongs to one of c's chains, at any level.
func (c GLBLODChains) Member(name string) bool {
	return strings.Contains(name, LodLevelMark) || slices.Contains(c.Bases, name)
}

// UnpackGLBLODs returns glb with its LOD chains as kiln glbopt loads them, and the chains it found. Face decals under MSFT_lod alternates go back beside their body, as UnpackLODDecals puts them, and a chain NSGo Game loads into Part.LODs and writes back whole stays as it is. Any other chain (partLODsHold) is laid out with each coarser level a node beside its finest one, under a name NSGo Game does not pair (LodLevelMark), so it loads as a drawable of its own; an empty alternate, which stands for a level the node draws nothing at, is left out. RepackGLBLODs undoes it on the exported file. A file without chains comes back unchanged.
func UnpackGLBLODs(glb []byte) ([]byte, GLBLODChains, error) {
	return unpackGLBLODs(glb, true)
}

// UnpackLODDecals returns glb with the face decals WriteGLBMSFTLOD moved under the MSFT_lod alternates of the body they lie on back beside its finest node, each level a <node>_LOD<n> sibling, since NSGo Game loads an alternate's mesh but not its children, and the MSFT_lod chains of the file. The alternates stay as they are, for NSGo Game to load into Part.LODs. A file without such decals comes back unchanged.
func UnpackLODDecals(glb []byte) ([]byte, GLBLODChains, error) {
	return unpackGLBLODs(glb, false)
}

// unpackGLBLODs is UnpackGLBLODs when apart is set, for the chains Part.LODs cannot hold to be laid apart, and UnpackLODDecals otherwise.
func unpackGLBLODs(glb []byte, apart bool) ([]byte, GLBLODChains, error) {
	var c GLBLODChains
	doc, bin, err := GlbParts(glb)
	if err != nil {
		return nil, c, fmt.Errorf("lod unpack: %w", err)
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, c, fmt.Errorf("lod unpack: nodes: %w", err)
		}
	}
	var scenes []map[string]json.RawMessage
	if raw, ok := doc["scenes"]; ok {
		if err := json.Unmarshal(raw, &scenes); err != nil {
			return nil, c, fmt.Errorf("lod unpack: scenes: %w", err)
		}
	}
	names := make([]string, len(nodes))
	for i, n := range nodes {
		if raw, ok := n["name"]; ok {
			_ = json.Unmarshal(raw, &names[i])
		}
		if strings.Contains(names[i], LodLevelMark) {
			return nil, c, fmt.Errorf("lod unpack: node %q carries %q, which kiln uses to keep LOD levels apart", names[i], LodLevelMark)
		}
	}
	children := func(i int) []int {
		var out []int
		if raw, ok := nodes[i]["children"]; ok {
			_ = json.Unmarshal(raw, &out)
		}
		return out
	}
	parents := func() []int {
		p := make([]int, len(nodes))
		for i := range p {
			p[i] = -1
		}
		for i := range nodes {
			for _, ch := range children(i) {
				if ch >= 0 && ch < len(nodes) {
					p[ch] = i
				}
			}
		}
		return p
	}
	// beside puts the nodes add where node i is: among its parent's children, or the roots of every scene that lists it.
	beside := func(parent []int, i int, add []int) error {
		if p := parent[i]; p >= 0 {
			return AddChildren(nodes[p], add)
		}
		for _, s := range scenes {
			var roots []int
			if raw, ok := s["nodes"]; ok {
				if err := json.Unmarshal(raw, &roots); err != nil {
					return fmt.Errorf("scene nodes: %w", err)
				}
			}
			if !slices.Contains(roots, i) {
				continue
			}
			var err error
			if s["nodes"], err = json.Marshal(append(roots, add...)); err != nil {
				return err
			}
		}
		return nil
	}
	bases := map[string]bool{}
	addBase := func(name string) {
		if !bases[name] {
			bases[name] = true
			c.Bases = append(c.Bases, name)
		}
	}

	// holds is partLODsHold on the file as NSGo Game reads it, which is loaded once there is a chain to ask about; one that does not load is left to the loader to report.
	var file *gltf.Document
	holds := func(finest int, levels []int, children func(int) []int) bool {
		if file == nil {
			if file, err = gltf.Load(glb, nil); err != nil {
				file = &gltf.Document{}
			}
		}
		return len(file.Nodes) == len(nodes) && partLODsHold(file, finest, levels, children)
	}

	// The face decals under MSFT_lod alternates go back beside the body, as do the alternates of a chain laid apart. paired are the nodes of the chains NSGo Game pairs by their alternates.
	parent := parents()
	changed := false
	paired := map[int]bool{}
	c.lengths = map[string]int{}
	for i := range nodes {
		ids, cov, err := nodeLOD(nodes[i])
		if err != nil {
			return nil, c, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
		}
		if len(ids) == 0 {
			continue
		}
		c.MSFT = true
		addBase(names[i])
		c.Levels = max(c.Levels, len(ids)+1)
		full := len(cov) == len(ids)+1
		// decals are the children of the node by name without a _LOD0 suffix, which face decals under its levels pair with.
		decals := map[string]int{}
		for _, n := range children(i) {
			name := names[n]
			if b, l0, ok := gltf.ParseLODNodeName(name); ok && l0 == 0 {
				name = b
			}
			if _, dup := decals[name]; !dup {
				decals[name] = n
			}
		}
		// decalOf returns the decals node ch, under the alternate of level lv, is a level of.
		decalOf := func(ch, lv int) (int, bool) {
			base, n, ok := gltf.ParseLODNodeName(names[ch])
			if !ok || n != lv {
				return 0, false
			}
			decal, ok := decals[base]
			return decal, ok
		}
		blank := make([]bool, len(ids))
		drawn := 0
		for k, id := range ids {
			if id < 0 || id >= len(nodes) {
				return nil, c, fmt.Errorf("lod unpack: node %q: MSFT_lod id %d out of range", names[i], id)
			}
			_, mesh := nodes[id]["mesh"]
			if blank[k] = !mesh && len(children(id)) == 0; !blank[k] {
				drawn = k + 1
			}
		}
		lay := apart && (names[i] == "" || slices.Contains(blank[:drawn], true) || !holds(i, ids[:drawn], func(id int) []int {
			k := slices.Index(ids, id)
			return slices.DeleteFunc(children(id), func(ch int) bool {
				_, ok := decalOf(ch, k+1)
				return ok
			})
		}))
		if apart && !lay {
			paired[i] = true
			for _, id := range ids {
				paired[id] = true
			}
		}
		var add []int
		for k, id := range ids {
			if blank[k] {
				full = false
				continue
			}
			c.lengths[names[i]] = max(c.lengths[names[i]], k+2)
			if lay {
				add = append(add, id)
				// The alternate's name need not follow the _LOD<n> convention, which pairs it with its finest node from here on.
				if level := finestBase(names[i]); level != "" {
					names[id] = LodName(level, k+1)
					if nodes[id]["name"], err = json.Marshal(names[id]); err != nil {
						return nil, c, err
					}
				}
			}
			moved := map[int]bool{}
			for _, ch := range children(id) {
				decal, ok := decalOf(ch, k+1)
				if !ok {
					continue
				}
				moved[ch] = true
				add = append(add, ch)
				c.lengths[names[decal]] = max(c.lengths[names[decal]], k+2)
				if !bases[names[decal]] {
					addBase(names[decal])
					add = append(add, decal)
					if err := DropIndices(nodes[i], "children", map[int]bool{decal: true}); err != nil {
						return nil, c, err
					}
				}
			}
			if err := DropIndices(nodes[id], "children", moved); err != nil {
				return nil, c, err
			}
		}
		if full && len(cov) > len(c.Coverage) {
			c.Coverage = cov
		}
		changed = changed || lay || len(add) > 0
		if err := beside(parent, i, add); err != nil {
			return nil, c, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
		}
		if !lay {
			continue
		}
		if err := clearNodeLOD(nodes[i]); err != nil {
			return nil, c, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
		}
	}

	// Levels beside their finest node, which NSGo Game pairs by name, are laid apart under names it does not pair.
	var groups [][]int
	for i := range nodes {
		groups = append(groups, children(i))
	}
	for _, s := range scenes {
		var roots []int
		if raw, ok := s["nodes"]; ok {
			_ = json.Unmarshal(raw, &roots)
		}
		groups = append(groups, roots)
	}
	if !apart {
		groups = nil
	}
	renamed := map[int]bool{}
	for _, g := range groups {
		type member struct{ node, level int }
		byBase := map[string][]member{}
		var order []string
		for _, ni := range g {
			if ni < 0 || ni >= len(nodes) || renamed[ni] || paired[ni] || names[ni] == "" {
				continue
			}
			if _, ok := nodes[ni]["mesh"]; !ok {
				continue
			}
			base, lv, ok := gltf.ParseLODNodeName(names[ni])
			if !ok {
				base, lv = names[ni], 0
			}
			if _, seen := byBase[base]; !seen {
				order = append(order, base)
			}
			byBase[base] = append(byBase[base], member{ni, lv})
		}
		for _, base := range order {
			ms := byBase[base]
			finest := slices.MinFunc(ms, func(a, b member) int { return a.level - b.level })
			if !slices.ContainsFunc(ms, func(m member) bool { return m.level != finest.level }) {
				continue
			}
			addBase(names[finest.node])
			slices.SortStableFunc(ms, func(a, b member) int { return a.level - b.level })
			var levels []int
			inOrder := true
			for k, m := range ms {
				c.Levels = max(c.Levels, m.level+1)
				inOrder = inOrder && m.level == finest.level+k
				levels = append(levels, m.node)
			}
			if inOrder && holds(finest.node, levels[1:], children) {
				continue
			}
			changed = true
			for _, m := range ms {
				if m.level == finest.level {
					continue
				}
				renamed[m.node] = true
				raw, err := json.Marshal(names[m.node] + LodLevelMark)
				if err != nil {
					return nil, c, err
				}
				nodes[m.node]["name"] = raw
			}
		}
	}
	if len(c.Bases) == 0 {
		return glb, GLBLODChains{}, nil
	}
	if c.MSFT && len(c.Coverage) != c.Levels {
		c.Coverage = make([]float32, c.Levels)
		for i := range c.Coverage {
			c.Coverage[i] = scenemodel.DefaultLODScreenRatio(i, c.Levels)
		}
	}
	if !changed {
		return glb, c, nil
	}
	if doc["nodes"], err = json.Marshal(nodes); err != nil {
		return nil, c, err
	}
	if scenes != nil {
		if doc["scenes"], err = json.Marshal(scenes); err != nil {
			return nil, c, err
		}
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, c, err
	}
	return scenecore1.PackGLB(jb, bin), c, nil
}

// finestBase is the name the levels of a finest node named name share: name without a _LOD0 suffix, or "" when it is unnamed or names a coarser level.
func finestBase(name string) string {
	if base, lv, ok := gltf.ParseLODNodeName(name); ok {
		if lv != 0 {
			return ""
		}
		return base
	}
	return name
}

// lodLevelName parses the name UnpackGLBLODs gave the node of a coarser level: the name of its finest node, without a _LOD0 suffix, and its level.
func lodLevelName(name string) (base string, level int, ok bool) {
	trimmed, marked := strings.CutSuffix(name, LodLevelMark)
	if !marked {
		return "", 0, false
	}
	base, level, ok = gltf.ParseLODNodeName(trimmed)
	return base, level, ok && level > 0
}

// LODChainDrawables returns the LOD chains of b that UnpackGLBLODs laid apart, each coarser level a drawable beside its finest one: for every drawable with coarser levels, in drawable order, that drawable and then each level's, the slice indexed by level and nil where a level is missing.
func LODChainDrawables(b *scenemodel.Built) [][]*scenemodel.Drawable {
	if b == nil {
		return nil
	}
	type key struct {
		parent *scene3d.Node
		name   string
	}
	levels := map[key]map[int]*scenemodel.Drawable{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		if base, lv, ok := lodLevelName(d.Node.Name); ok {
			k := key{d.Node.Parent(), base}
			if levels[k] == nil {
				levels[k] = map[int]*scenemodel.Drawable{}
			}
			if _, dup := levels[k][lv]; !dup {
				levels[k][lv] = d
			}
		}
	}
	var out [][]*scenemodel.Drawable
	taken := map[key]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || LaidApart(d) {
			continue
		}
		name := d.Node.Name
		if base, lv, ok := gltf.ParseLODNodeName(name); ok && lv == 0 {
			name = base
		}
		k := key{d.Node.Parent(), name}
		lv := levels[k]
		if len(lv) == 0 || taken[k] {
			continue
		}
		taken[k] = true
		chain := []*scenemodel.Drawable{d}
		for _, n := range slices.Sorted(maps.Keys(lv)) {
			for len(chain) < n {
				chain = append(chain, nil)
			}
			chain = append(chain, lv[n])
		}
		out = append(out, chain)
	}
	return out
}

// LaidApart reports whether d is a coarser level UnpackGLBLODs laid apart, on a node of its own.
func LaidApart(d *scenemodel.Drawable) bool {
	return d.Node != nil && strings.Contains(d.Node.Name, LodLevelMark)
}

// LODPaletteName names the node of joint palette k split off the drawable at the node named name: name with an _<k> suffix, which on a coarser level's node goes before its _LOD<n> suffix, so the palettes of a chain make chains of their own.
func LODPaletteName(name string, k int) string {
	suffix := "_" + strconv.Itoa(k)
	base, lv, ok := lodLevelName(name)
	if !ok {
		return name + suffix
	}
	return LodName(base+suffix, lv) + LodLevelMark
}

// TakeLODLevels takes the coarser levels b's drawables hold as Part.LODs out of their parts and returns them as chains of drawables, laid out as LODChainDrawables lays one out, for passes that work on whole drawables, such as kiln glbopt's; PutLODLevels puts them back. Each level is a copy of its drawable with the parts it draws there, those beyond the drawable's own (PartLOD.Extra) included, with their geometry, influences, colors, material and morph targets, and the joints it is limited to as its skin. Its node stands in no scene, so a pass that empties the level leaves the drawable's node alone.
func TakeLODLevels(b *scenemodel.Built) [][]*scenemodel.Drawable {
	if b == nil {
		return nil
	}
	var out [][]*scenemodel.Drawable
	var levels []*scenemodel.Drawable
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
					q = scenemodel.Part{Material: *it.lv.Material, MaterialID: it.lv.MaterialID}
				}
				q.Mesh, q.MeshID, q.VertexColors, q.Skin, q.Lightmap, q.LODs = it.lv.Mesh, it.lv.MeshID, it.lv.VertexColors, it.lv.Skin, nil, nil
				parts[i] = q
			}
			nd := *d
			nd.Node, nd.Parts = scene3d.NewNode(lodLevelNodeName(d.Node.Name, k)), parts
			nd.Node.SetLocal(d.Node.Local)
			nd.Node.Visible, nd.Node.Enabled, nd.Node.Layer = d.Node.Visible, d.Node.Enabled, d.Node.Layer
			setLevelMorphTargets(d, &nd, items, k)
			narrowLevelSkin(&nd, items, k, skins)
			chain[k] = &nd
			levels = append(levels, &nd)
			if nodes != nil {
				model.Nodes[nodes[k-1]] = nd.Node
			}
		}
		for pi := range d.Parts {
			d.Parts[pi].LODs = nil
		}
		out = append(out, chain)
	}
	// A PartLOD does not tell its material's name, so it comes from the file.
	WalkGLTFPartMaterials(&scenemodel.Built{Models: b.Models, Drawables: levels}, func(string) {}, func(_ string, p *scenemodel.Part, _ int, mat *gltf.Material) {
		if p.Material.Name == "" {
			p.Material.Name = mat.Name
		}
	})
	return out
}

// levelNodes returns the model node n was built for and the indices of the glTF nodes of its coarser levels, finest first, as NSGo Game pairs them: its MSFT_lod alternates, or else the _LOD<n> nodes beside it. NSGo Game builds no node for them, so their entries in the model's Nodes are nil.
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

// PutLODLevels gives the finest drawable of chain, laid out as TakeLODLevels returns one, its coarser levels as Part.LODs: a level's parts pair with the drawable's in order, those beyond them are the level's extra ones, and a level that is nil draws nothing.
func PutLODLevels(b *scenemodel.Built, chain []*scenemodel.Drawable) error {
	d := chain[0]
	for _, m := range b.Models {
		if m == nil {
			continue
		}
		for i := range m.Nodes {
			if m.Nodes[i] != nil && slices.ContainsFunc(chain[1:], func(lv *scenemodel.Drawable) bool { return lv != nil && lv.Node == m.Nodes[i] }) {
				m.Nodes[i] = nil
			}
		}
	}
	if len(d.Parts) == 0 {
		return nil
	}
	for pi := range d.Parts {
		p := &d.Parts[pi]
		p.LODs = append(make([]scenemodel.PartLOD, 0, len(chain)), partLevel(p))
	}
	for k, lv := range chain[1:] {
		var parts []scenemodel.Part
		var joints []int
		if lv != nil {
			parts = lv.Parts
			if lv.Skin != d.Skin {
				var err error
				if joints, err = skinSubset(d.Skin, lv.Skin); err != nil {
					return fmt.Errorf("lod %d of %q: %w", k+1, d.Node.Name, err)
				}
			}
		}
		for pi := range d.Parts {
			d.Parts[pi].LODs = append(d.Parts[pi].LODs, scenemodel.PartLOD{})
		}
		for pi := range parts {
			// A part beyond the drawable's own names its material, which NSGo Game draws an extra one with.
			var base *scenemodel.Part
			if pi < len(d.Parts) {
				base = &d.Parts[pi]
			}
			l := partLevelOn(&parts[pi], base, joints)
			if targets := lv.MorphTargets(pi); len(targets) > 0 {
				// SetLODMorphTargets reaches the level of a part only, so an extra part's are set with it in a level's place.
				one := *d
				one.Parts = []scenemodel.Part{d.Parts[0]}
				one.Parts[0].LODs = []scenemodel.PartLOD{{}, l}
				if err := one.SetLODMorphTargets(0, 1, targets); err != nil {
					return err
				}
				l = one.Parts[0].LODs[1]
			}
			if base != nil {
				l.Extra = base.LODs[k+1].Extra
				base.LODs[k+1] = l
			} else {
				first := &d.Parts[0].LODs[k+1]
				first.Extra = append(first.Extra, l)
			}
		}
	}
	return nil
}

// lodLevelItem is one part that a drawable draws at a coarser level: the level lv of the drawable's part numbered part, or one of the parts that level draws beyond the drawable's own (PartLOD.Extra).
type lodLevelItem struct {
	part int
	lv   scenemodel.PartLOD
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
			own = append(own, lodLevelItem{pi, lv})
		}
		for _, ex := range lv.Extra {
			if len(ex.Mesh.Positions) > 0 {
				extra = append(extra, lodLevelItem{pi, ex})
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

// setLevelMorphTargets gives the parts of nd, level k of d as TakeLODLevels copied it from items, the morph targets each has of its own (Drawable.LODMorphTargets), in place of the part's targets the copies carry, which do not fit their geometry, and keeps d's weights. A level whose target count differs from d's, which d's weights do not drive, gets none.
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
		// LODMorphTargets reads the targets of a part's level only, so an extra part's are read with it in the level's place.
		p := d.Parts[it.part]
		p.LODs = slices.Clone(p.LODs)
		p.LODs[k] = it.lv
		one := *d
		one.Parts = []scenemodel.Part{p}
		if targets := one.LODMorphTargets(0, k); len(targets) == len(names) && nd.SetMorphTargets(pi, targets) == nil {
			set = true
		}
	}
	if set {
		_ = nd.SetMorphWeights(d.MorphWeights())
	}
}

// PartLODChains returns the LOD chains b's drawables hold as Part.LODs, under the names the exporter writes their finest nodes with.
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
		c.Levels = max(c.Levels, n)
		name := d.Node.Name
		if name == "" {
			name = d.Object
		}
		if !slices.Contains(c.Bases, name) {
			c.Bases = append(c.Bases, name)
		}
	}
	return c
}

// partLevels is the length of d's longest Part.LODs, 1 when none has coarser levels.
func partLevels(d *scenemodel.Drawable) int {
	n := 1
	for i := range d.Parts {
		n = max(n, len(d.Parts[i].LODs))
	}
	return n
}

// Unloaded returns the objects of b, loaded from the file c describes, that draw fewer detail levels than their chain has: NSGo Game leaves out a coarser level that is rigid where its finest one is skinned.
func (c GLBLODChains) Unloaded(b *scenemodel.Built) []string {
	var out []string
	if b == nil {
		return nil
	}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && partLevels(d) < c.lengths[d.Node.Name] {
			out = append(out, d.Object)
		}
	}
	return out
}

// nodeLOD returns the MSFT_lod ids of node and its extras' MSFT_screencoverage, as setNodeLOD writes them.
func nodeLOD(node map[string]json.RawMessage) ([]int, []float32, error) {
	var exts struct {
		MSFTLOD *struct {
			IDs []int `json:"ids"`
		} `json:"MSFT_lod"`
	}
	if raw, ok := node["extensions"]; ok {
		if err := json.Unmarshal(raw, &exts); err != nil {
			return nil, nil, fmt.Errorf("extensions: %w", err)
		}
	}
	if exts.MSFTLOD == nil || len(exts.MSFTLOD.IDs) == 0 {
		return nil, nil, nil
	}
	var extras struct {
		Coverage []float32 `json:"MSFT_screencoverage"`
	}
	if raw, ok := node["extras"]; ok {
		_ = json.Unmarshal(raw, &extras)
	}
	return exts.MSFTLOD.IDs, extras.Coverage, nil
}

// clearNodeLOD removes what setNodeLOD set on node, leaving its other extensions and extras.
func clearNodeLOD(node map[string]json.RawMessage) error {
	for key, field := range map[string]string{"extensions": "MSFT_lod", "extras": "MSFT_screencoverage"} {
		raw, ok := node[key]
		if !ok {
			continue
		}
		obj := map[string]json.RawMessage{}
		if json.Unmarshal(raw, &obj) != nil {
			continue
		}
		delete(obj, field)
		if len(obj) == 0 {
			delete(node, key)
			continue
		}
		var err error
		if node[key], err = json.Marshal(obj); err != nil {
			return err
		}
	}
	return nil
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
