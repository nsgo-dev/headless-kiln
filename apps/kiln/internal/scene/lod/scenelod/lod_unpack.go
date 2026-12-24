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

// lodLevelMark hides the _LOD<n> suffix of a coarser level's node from NSGo Game, which would otherwise pair the level with its finest node into one drawable on load (gltf.ParseLODNodeName): paired, a level becomes a scenemodel.PartLOD. UnpackGLBLODs keeps every level a drawable of its own, as AddLODSiblings made it, because Kiln's LOD tools write levels Part.LODs cannot hold: a level split into more primitives than its finest drawable has parts, as kiln glbopt -max-verts splits one, loses the extra primitives on load and export (https://github.com/nsgo-dev/nsgo-game/issues/5097), and a level drawn with a skin of fewer joints, as kiln lodgen's bone LOD gives one, would be written with its finest level's skin (https://github.com/nsgo-dev/nsgo-game/issues/5098).
const LodLevelMark = "~kiln-level"

// GLBLODChains are the LOD chains of a binary glTF that UnpackGLBLODs read back, for RepackGLBLODs to write in the same layout.
type GLBLODChains struct {
	// MSFT says the coarser levels were MSFT_lod alternates outside the scene, as WriteGLBMSFTLOD wrote them, rather than <node>_LOD<n> nodes in it.
	MSFT bool
	// Bases are the finest-level nodes that have coarser levels, Levels the length of the longest chain and Coverage, under MSFT, the share of the viewport height each level draws at, the coarsest 0.
	Bases    []string
	Levels   int
	Coverage []float32
}

// Member reports whether a node named name belongs to one of c's chains, at any level.
func (c GLBLODChains) Member(name string) bool {
	return strings.Contains(name, LodLevelMark) || slices.Contains(c.Bases, name)
}

// UnpackGLBLODs returns glb with every LOD chain laid out as AddLODSiblings lays one out before it is written, each coarser level a node of its own beside its finest one, and the chains it found. MSFT_lod alternates, with any face decals WriteGLBMSFTLOD moved under the levels of the body they lie on, go back beside their finest node; an empty alternate, which stands for a level the node draws nothing at, is left out. Coarser levels get names NSGo Game does not pair, so it loads each as a drawable of its own; RepackGLBLODs gives them their names back. A file without chains comes back unchanged. NSGo Game reads MSFT_lod alternates into Part.LODs itself, but Kiln's LOD tools edit the levels as drawables of their own for the reasons LodLevelMark gives.
func UnpackGLBLODs(glb []byte) ([]byte, GLBLODChains, error) {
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
			add = append(add, id)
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
		if err := beside(parent, i, add); err != nil {
			return nil, c, fmt.Errorf("lod unpack: node %q: %w", names[i], err)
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

// UnpackPartLODs lays every LOD chain NSGo Game loaded into b as Part.LODs, such as the _LOD<n> nodes of a .gltf, out as UnpackGLBLODs lays one out, each coarser level a drawable of its own on a node beside its finest one, which the exporter, writing level 0 alone, then writes as RepackGLBLODs names it: the level's geometry, influences, colors, material (Part.LODMaterial) and morph targets (Drawable.LODMorphTargets). It returns the chains it laid out; a drawable whose node has no name or parent keeps its levels as parts, as AddLODSiblings leaves it.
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
			var parts []scenemodel.Part
			// from holds the index in d.Parts of each of parts.
			var from []int
			for pi, p := range d.Parts {
				if k >= len(p.LODs) {
					continue
				}
				lv := p.LODs[k]
				q := p
				q.Mesh, q.MeshID, q.VertexColors, q.Skin, q.Lightmap, q.LODs = lv.Mesh, next, lv.VertexColors, lv.Skin, nil, nil
				m, id := p.LODMaterial(k)
				q.Material, q.MaterialID = *m, id
				next++
				parts = append(parts, q)
				from = append(from, pi)
			}
			if len(parts) == 0 {
				continue
			}
			sib := scene3d.NewNode(LodName(base, k) + LodLevelMark)
			sib.SetLocal(d.Node.Local)
			sib.Visible, sib.Enabled, sib.Layer = d.Node.Visible, d.Node.Enabled, d.Node.Layer
			if err := d.Node.Parent().AddChild(sib); err != nil {
				continue
			}
			nd := *d
			nd.Node, nd.Parts = sib, parts
			setLevelMorphTargets(d, &nd, from, k)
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

// setLevelMorphTargets gives the parts of nd, level k of d as UnpackPartLODs copied it, each from the part of d that from names, the morph targets that level of that part has of its own (Drawable.LODMorphTargets), in place of the part's targets the copies carry, which do not fit their geometry, and keeps d's weights. A level whose target count differs from d's, which d's weights do not drive, gets none.
func setLevelMorphTargets(d, nd *scenemodel.Drawable, from []int, k int) {
	for pi := range nd.Parts {
		_ = nd.SetMorphTargets(pi, nil)
	}
	names := d.MorphTargetNames()
	if len(names) == 0 {
		return
	}
	set := false
	for pi, src := range from {
		if targets := d.LODMorphTargets(src, k); len(targets) == len(names) && nd.SetMorphTargets(pi, targets) == nil {
			set = true
		}
	}
	if set {
		_ = nd.SetMorphWeights(d.MorphWeights())
	}
}

// PackLODDrawables is the inverse of UnpackPartLODs for what UnpackGLBLODs loaded: each coarser level of a chain, a drawable of its own (LODChainDrawables), becomes Part.LODs of its finest drawable's parts again and leaves b, so a pass over parts, such as BuildMaterialAtlas, treats the levels as levels of their part; UnpackPartLODs lays them out once more. A level's parts pair with the finest drawable's by position and must use the same materials and skin joints; a chain with a missing level or parts that do not pair loses its coarser levels instead, and PackLODDrawables returns its finest drawables' objects. Part.LODs carry no morph targets, so a level drops its own, as UnpackPartLODs writes a level.
func PackLODDrawables(b *scenemodel.Built) (dropped []string) {
	chains := LODChainDrawables(b)
	if len(chains) == 0 {
		return nil
	}
	gone := map[*scenemodel.Drawable]bool{}
	for _, chain := range chains {
		fine := chain[0]
		ok := true
		for _, p := range fine.Parts {
			ok = ok && len(p.LODs) == 0
		}
		for _, lv := range chain[1:] {
			ok = ok && lv != nil && len(lv.Parts) == len(fine.Parts) && sameSkinJoints(fine.Skin, lv.Skin)
			for pi := 0; ok && pi < len(fine.Parts); pi++ {
				ok = fine.Parts[pi].MaterialID == lv.Parts[pi].MaterialID && (fine.Parts[pi].Skin == nil) == (lv.Parts[pi].Skin == nil)
			}
		}
		for _, lv := range chain[1:] {
			if lv != nil {
				gone[lv] = true
			}
		}
		if !ok {
			dropped = append(dropped, fine.Object)
			continue
		}
		for pi := range fine.Parts {
			p := &fine.Parts[pi]
			lods := []scenemodel.PartLOD{levelOf(*p)}
			for _, lv := range chain[1:] {
				lods = append(lods, levelOf(lv.Parts[pi]))
			}
			p.LODs = lods
		}
	}
	b.Drawables = slices.DeleteFunc(b.Drawables, func(d *scenemodel.Drawable) bool { return gone[d] })
	nodes := map[*scene3d.Node]bool{}
	for d := range gone {
		nodes[d.Node] = true
		if parent := d.Node.Parent(); parent != nil {
			parent.RemoveChild(d.Node)
		}
	}
	maps.DeleteFunc(b.Objects, func(_ string, n *scene3d.Node) bool { return nodes[n] })
	return dropped
}

// levelOf returns p's geometry as a detail level.
func levelOf(p scenemodel.Part) scenemodel.PartLOD {
	tris := len(p.Mesh.Indices) / 3
	if len(p.Mesh.Indices) == 0 {
		tris = len(p.Mesh.Positions) / 3
	}
	return scenemodel.PartLOD{Mesh: p.Mesh, MeshID: p.MeshID, VertexColors: p.VertexColors, Skin: p.Skin, Triangles: uint32(tris), Vertices: uint32(len(p.Mesh.Positions))}
}

// sameSkinJoints reports whether a and b index the same joint nodes, so a level skinned by b can be a level of a part skinned by a.
func sameSkinJoints(a, b *scenemodel.Skin) bool {
	if a == nil || b == nil {
		return a == b
	}
	return slices.Equal(a.Joints, b.Joints)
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
