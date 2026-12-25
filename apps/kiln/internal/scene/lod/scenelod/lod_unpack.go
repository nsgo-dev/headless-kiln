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

// lodLevelMark hides the _LOD<n> suffix of a coarser level's node from NSGo Game, which would otherwise pair the level with its finest node into one drawable on load (gltf.ParseLODNodeName): paired, a level becomes a scenemodel.PartLOD. UnpackGLBLODs keeps every level a drawable of its own, for kiln glbopt, which splits and packs each level by itself and must keep a level NSGo Game leaves out when it pairs: a rigid one under a skinned finest level, such as the card kiln lodgen -far-card adds to a character.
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

// UnpackGLBLODs returns glb with every LOD chain laid out as the exporter writes one, each coarser level a node of its own beside its finest one, and the chains it found. MSFT_lod alternates, with any face decals WriteGLBMSFTLOD moved under the levels of the body they lie on, go back beside their finest node; an empty alternate, which stands for a level the node draws nothing at, is left out. Coarser levels get names NSGo Game does not pair, so it loads each as a drawable of its own; RepackGLBLODs gives them their names back. A file without chains comes back unchanged. LodLevelMark says what for.
func UnpackGLBLODs(glb []byte) ([]byte, GLBLODChains, error) {
	return unpackGLBLODs(glb, true)
}

// UnpackLODDecals returns glb with the face decals WriteGLBMSFTLOD moved under the MSFT_lod alternates of the body they lie on back beside its finest node, each level a <node>_LOD<n> sibling, since NSGo Game loads an alternate's mesh but not its children, and the MSFT_lod chains of the file. The alternates stay as they are, for NSGo Game to load into Part.LODs. A file without such decals comes back unchanged.
func UnpackLODDecals(glb []byte) ([]byte, GLBLODChains, error) {
	return unpackGLBLODs(glb, false)
}

// unpackGLBLODs is UnpackGLBLODs when apart is set and UnpackLODDecals otherwise.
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

	// MSFT_lod alternates, with the face decals under them, go back beside their finest node.
	parent := parents()
	changed := false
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
		var add []int
		for k, id := range ids {
			if id < 0 || id >= len(nodes) {
				return nil, c, fmt.Errorf("lod unpack: node %q: MSFT_lod id %d out of range", names[i], id)
			}
			if _, ok := nodes[id]["mesh"]; !ok && len(children(id)) == 0 {
				full = false
				continue
			}
			c.lengths[names[i]] = max(c.lengths[names[i]], k+2)
			if apart {
				add = append(add, id)
			}
			moved := map[int]bool{}
			for _, ch := range children(id) {
				base, lv, ok := gltf.ParseLODNodeName(names[ch])
				if !ok || lv != k+1 {
					continue
				}
				decal, ok := decals[base]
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
		changed = changed || apart || len(add) > 0
		if err := beside(parent, i, add); err != nil {
			return nil, c, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
		}
		if !apart {
			continue
		}
		if err := clearNodeLOD(nodes[i]); err != nil {
			return nil, c, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
		}
	}

	// Levels beside their finest node, as NSGo Game pairs them, keep a node of their own under a name it does not pair.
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
			if ni < 0 || ni >= len(nodes) || renamed[ni] || names[ni] == "" {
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
			for _, m := range ms {
				if m.level == finest.level {
					continue
				}
				c.Levels = max(c.Levels, m.level+1)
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
	if !apart && !changed {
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

// lodLevelName parses the name UnpackGLBLODs or UnpackPartLODs gave the node of a coarser level: the name of its finest node, without a _LOD0 suffix, and its level.
func lodLevelName(name string) (base string, level int, ok bool) {
	trimmed, marked := strings.CutSuffix(name, LodLevelMark)
	if !marked {
		return "", 0, false
	}
	base, level, ok = gltf.ParseLODNodeName(trimmed)
	return base, level, ok && level > 0
}

// LODChainDrawables returns the LOD chains of b as UnpackGLBLODs or UnpackPartLODs lay them out, each coarser level a drawable beside its finest one: for every drawable with coarser levels, in drawable order, that drawable and then each level's, the slice indexed by level and nil where a level is missing.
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
		if d == nil || d.Node == nil || strings.Contains(d.Node.Name, LodLevelMark) {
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

// LODPaletteName names the node of joint palette k split off the drawable at the node named name: name with an _<k> suffix, which on a coarser level's node goes before its _LOD<n> suffix, so the palettes of a chain make chains of their own.
func LODPaletteName(name string, k int) string {
	suffix := "_" + strconv.Itoa(k)
	base, lv, ok := lodLevelName(name)
	if !ok {
		return name + suffix
	}
	return LodName(base+suffix, lv) + LodLevelMark
}

// UnpackPartLODs lays every LOD chain NSGo Game loaded into b as Part.LODs, such as the _LOD<n> nodes of a .gltf, out as UnpackGLBLODs lays one out, each coarser level a drawable of its own on a node beside its finest one, which the exporter, writing level 0 alone, then writes as RepackGLBLODs names it: every part the level draws, those beyond the finest drawable's own (PartLOD.Extra) included, with its geometry, influences, colors, material and morph targets. It returns the chains it laid out; a drawable whose node has no name or parent keeps its levels as parts, as AttachLODLevels leaves it.
func UnpackPartLODs(b *scenemodel.Built) GLBLODChains {
	var c GLBLODChains
	if b == nil {
		return c
	}
	var next uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			next = max(next, p.MeshID+1)
			for _, lv := range p.LODs {
				next = max(next, lv.MeshID+1)
				for _, ex := range lv.Extra {
					next = max(next, ex.MeshID+1)
				}
			}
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
	skins := map[string]*scenemodel.Skin{}
	n := len(b.Drawables)
	for _, d := range b.Drawables[:n] {
		if d == nil || d.Node == nil || d.Node.Name == "" || d.Node.Parent() == nil {
			continue
		}
		count := 1
		for _, p := range d.Parts {
			count = max(count, len(p.LODs))
		}
		if count < 2 {
			continue
		}
		base := d.Node.Name
		if lb, lv, ok := gltf.ParseLODNodeName(base); ok && lv == 0 {
			base = lb
		}
		for k := 1; k < count; k++ {
			items := lodLevelItems(d, k)
			if len(items) == 0 {
				continue
			}
			parts := make([]scenemodel.Part, len(items))
			for i, it := range items {
				q := d.Parts[it.part]
				q.Mesh, q.MeshID, q.VertexColors, q.Skin, q.Lightmap, q.LODs = it.lv.Mesh, next, it.lv.VertexColors, it.lv.Skin, nil, nil
				if it.lv.Material != nil {
					q.Material, q.MaterialID = *it.lv.Material, it.lv.MaterialID
				}
				next++
				parts[i] = q
			}
			sib := scene3d.NewNode(LodName(base, k) + LodLevelMark)
			sib.SetLocal(d.Node.Local)
			sib.Visible, sib.Enabled, sib.Layer = d.Node.Visible, d.Node.Enabled, d.Node.Layer
			if err := d.Node.Parent().AddChild(sib); err != nil {
				continue
			}
			nd := *d
			nd.Node, nd.Parts = sib, parts
			if d.MeshName != "" {
				nd.MeshName = LodName(strings.TrimSuffix(d.MeshName, "_LOD0"), k)
			}
			setLevelMorphTargets(d, &nd, items, k)
			narrowLevelSkin(&nd, items, k, skins)
			b.Drawables = append(b.Drawables, &nd)
			if id, ok := objectOf[d.Node]; ok {
				b.Objects[uniqueKey(b.Objects, LodName(id, k)+LodLevelMark)] = sib
			}
			c.Levels = max(c.Levels, k+1)
		}
		for pi := range d.Parts {
			d.Parts[pi].LODs = nil
		}
		if !slices.Contains(c.Bases, d.Node.Name) {
			c.Bases = append(c.Bases, d.Node.Name)
		}
	}
	return c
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

// narrowLevelSkin gives nd, level k of a skinned drawable as UnpackPartLODs copied it from items, a skin of the joints its parts are limited to (PartLOD.SkinJoints), when each lists some. skins holds the skins made so far, which the levels of other drawables share.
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

// setLevelMorphTargets gives the parts of nd, level k of d as UnpackPartLODs copied it from items, the morph targets each has of its own (Drawable.LODMorphTargets), in place of the part's targets the copies carry, which do not fit their geometry, and keeps d's weights. A level whose target count differs from d's, which d's weights do not drive, gets none.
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
