package scene

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// lodLevelMark hides the _LOD<n> suffix of a coarser level's node from NSGo Game, which would otherwise pair the level with its finest node into one drawable on load (gltf.ParseLODNodeName): paired, a level loses its own morph targets and material on export, so UnpackGLBLODs keeps every level a drawable of its own, as AddLODSiblings made it. Workaround for https://github.com/nsgo-dev/nsgo-game/issues/4044.
const lodLevelMark = "~kiln-level"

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
	return strings.Contains(name, lodLevelMark) || slices.Contains(c.Bases, name)
}

// UnpackGLBLODs returns glb with every LOD chain laid out as AddLODSiblings lays one out before it is written, each coarser level a node of its own beside its finest one, and the chains it found. MSFT_lod alternates, with any face decals WriteGLBMSFTLOD moved under the levels of the body they lie on, go back beside their finest node; an empty alternate, which stands for a level the node draws nothing at, is left out. Coarser levels get names NSGo Game does not pair, so it loads each as a drawable of its own; RepackGLBLODs gives them their names back. A file without chains comes back unchanged. The pinned NSGo Game predates its MSFT_lod reader (https://github.com/nsgo-dev/nsgo-game/issues/3918), so the alternates are moved here.
func UnpackGLBLODs(glb []byte) ([]byte, GLBLODChains, error) {
	var c GLBLODChains
	doc, bin, err := glbParts(glb)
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
		if strings.Contains(names[i], lodLevelMark) {
			return nil, c, fmt.Errorf("lod unpack: node %q carries %q, which kiln uses to keep LOD levels apart", names[i], lodLevelMark)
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
			return addChildren(nodes[p], add)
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
					if err := dropIndices(nodes[i], "children", map[int]bool{decal: true}); err != nil {
						return nil, c, err
					}
				}
			}
			if err := dropIndices(nodes[id], "children", moved); err != nil {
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
				raw, err := json.Marshal(names[m.node] + lodLevelMark)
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
	return packGLB(jb, bin), c, nil
}

// RepackGLBLODs gives the coarser levels of glb, a file written from what UnpackGLBLODs loaded, their names back and, when the chains were MSFT_lod alternates, makes them alternates again with their screen coverage (WriteGLBMSFTLOD). Without chains it returns glb unchanged.
func RepackGLBLODs(glb []byte, c GLBLODChains) ([]byte, GLBLODReport, error) {
	none := GLBLODReport{First: -1}
	if len(c.Bases) == 0 {
		return glb, none, nil
	}
	doc, bin, err := glbParts(glb)
	if err != nil {
		return nil, none, fmt.Errorf("lod repack: %w", err)
	}
	for _, key := range []string{"nodes", "meshes"} {
		raw, ok := doc[key]
		if !ok {
			continue
		}
		var objs []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &objs); err != nil {
			return nil, none, fmt.Errorf("lod repack: %s: %w", key, err)
		}
		for _, o := range objs {
			var name string
			if raw, ok := o["name"]; !ok || json.Unmarshal(raw, &name) != nil || !strings.Contains(name, lodLevelMark) {
				continue
			}
			if o["name"], err = json.Marshal(strings.ReplaceAll(name, lodLevelMark, "")); err != nil {
				return nil, none, err
			}
		}
		if doc[key], err = json.Marshal(objs); err != nil {
			return nil, none, err
		}
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, none, err
	}
	out := packGLB(jb, bin)
	if !c.MSFT || c.Levels < 2 {
		return out, none, nil
	}
	return WriteGLBMSFTLOD(out, c.Bases, c.Levels, c.Coverage)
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

// ReplaceFS serves files, by slash-separated name, in place of the files of fsys they replace, and everything else from fsys.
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
		return nil, err
	}
	return &memFile{Reader: bytes.NewReader(data), info: sizedInfo{info, int64(len(data))}}, nil
}
