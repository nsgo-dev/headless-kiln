package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// SpringCollider is one VRMC_springBone collider on a joint: a sphere at Offset, or a capsule from Offset to Tail, in the joint's own frame.
type SpringCollider struct {
	Joint   string     `json:"joint"`
	Capsule bool       `json:"capsule,omitempty"`
	Offset  [3]float64 `json:"offset"`
	Tail    [3]float64 `json:"tail,omitzero"`
	Radius  float64    `json:"radius"`
}

// SpringColliderGroup names a set of colliders, by index into SpringBoneSet.Colliders.
type SpringColliderGroup struct {
	Name      string `json:"name"`
	Colliders []int  `json:"colliders"`
}

// SpringChainBone is one VRMC_springBone spring: its joints from the root, how it swings, and the collider groups, by index, it keeps out of.
type SpringChainBone struct {
	Name      string   `json:"name"`
	Joints    []string `json:"joints"`
	Stiffness float64  `json:"stiffness"`
	Drag      float64  `json:"drag"`
	Gravity   float64  `json:"gravity"`
	HitRadius float64  `json:"hitRadius"`
	Groups    []int    `json:"colliderGroups"`
}

// SpringBoneSet is a character's secondary motion as VRMC_springBone writes it.
type SpringBoneSet struct {
	Colliders []SpringCollider      `json:"colliders"`
	Groups    []SpringColliderGroup `json:"colliderGroups"`
	Springs   []SpringChainBone     `json:"springs"`
}

// chainJoint matches the joints kiln rig -chains adds: Hair<n>_<k> and Skirt<n>_<k>.
var chainJoint = regexp.MustCompile(`^(Hair|Skirt)(\d+)_(\d+)$`)

// humanoidSkin returns the skin of b whose joints include Hips and Head, as kiln rig names a humanoid's.
func humanoidSkin(b *scenemodel.Built) *scenemodel.Skin {
	skins := slices.Clone(b.Skins)
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil && !slices.Contains(skins, d.Skin) {
			skins = append(skins, d.Skin)
		}
	}
	for _, sk := range skins {
		var hips, head bool
		for _, j := range sk.Joints {
			if j != nil {
				hips = hips || j.Name == "Hips"
				head = head || j.Name == "Head"
			}
		}
		if hips && head {
			return sk
		}
	}
	return nil
}

func v3(p math3d.Vec3) [3]float64 { return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} }

func f3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// segDist is the distance of p from the segment a-b.
func segDist(p, a, b [3]float64) float64 {
	ab := sub3(b, a)
	t := 0.0
	if l := dot3(ab, ab); l > 0 {
		t = math.Min(math.Max(dot3(sub3(p, a), ab)/l, 0), 1)
	}
	return dist3(p, add3(a, scale3(ab, t)))
}

// HumanoidSprings derives the VRMC_springBone springs of a character kiln rig -chains rigged: one spring per hair and skirt chain, its joints in order, the hair kept out of the head and the chest, the skirt out of the legs. A collider's radius is the median distance from its bone of the vertices weighted most to that bone, shrunk where needed so no chain joint starts inside it. It returns nil when b has no chains.
func HumanoidSprings(b *scenemodel.Built) (*SpringBoneSet, error) {
	sk := humanoidSkin(b)
	if sk == nil {
		return nil, nil
	}
	world := map[string][3]float64{}
	index := map[string]int{}
	type chain struct {
		kind string
		n    int
		ks   []int
	}
	chains := map[string]*chain{}
	for i, j := range sk.Joints {
		if j == nil {
			continue
		}
		world[j.Name] = v3(j.WorldMatrix().TransformPoint(math3d.Vec3{}))
		index[j.Name] = i
		if m := chainJoint.FindStringSubmatch(j.Name); m != nil {
			key := m[1] + m[2]
			c := chains[key]
			if c == nil {
				n, _ := strconv.Atoi(m[2])
				c = &chain{kind: m[1], n: n}
				chains[key] = c
			}
			k, _ := strconv.Atoi(m[3])
			c.ks = append(c.ks, k)
		}
	}
	if len(chains) == 0 {
		return nil, nil
	}
	// Vertices by the joint weighted most, at rest.
	near := map[int][][3]float64{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var top, bottom = math.Inf(-1), math.Inf(1)
	for _, dp := range visibleDrawableParts(b) {
		p := &dp.d.Parts[dp.pi]
		if dp.d.Skin != sk || p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) {
			continue
		}
		m := restVertexMatrices(dp.d, p, jms)
		for v, pos := range p.Mesh.Positions {
			w := v3(m(v).TransformPoint(pos))
			top, bottom = max(top, w[1]), min(bottom, w[1])
			ws := p.Skin.Weights[v]
			wk := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
			best := 0
			for k := range 4 {
				if wk[k] > wk[best] {
					best = k
				}
			}
			near[int(p.Skin.Joints[v][best])] = append(near[int(p.Skin.Joints[v][best])], w)
		}
	}
	if !(top > bottom) {
		return nil, errors.New("spring bones: the skinned mesh has no vertices")
	}
	height := top - bottom
	radius := func(bone, tail string) float64 {
		a, b := world[bone], world[tail]
		var ds []float64
		for _, p := range near[index[bone]] {
			ds = append(ds, segDist(p, a, b))
		}
		if len(ds) == 0 {
			return 0.03 * height
		}
		slices.Sort(ds)
		return ds[len(ds)/2]
	}
	set := &SpringBoneSet{}
	var chainPts [][3]float64
	var keys []string
	for k := range chains {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := chains[keys[i]], chains[keys[j]]
		if a.kind != b.kind {
			return a.kind < b.kind
		}
		return a.n < b.n
	})
	// A chain's root does not move; the joints below it do, and must start outside every collider.
	for _, k := range keys {
		for _, kk := range chains[k].ks {
			if kk == 0 {
				continue
			}
			chainPts = append(chainPts, world[fmt.Sprintf("%s%d_%d", chains[k].kind, chains[k].n, kk)])
		}
	}
	hairHit, skirtHit := 0.008*height, 0.012*height
	// fit shrinks a collider so no chain joint, with its hit radius, starts inside it.
	fit := func(a, b [3]float64, r, hit float64) float64 {
		for _, p := range chainPts {
			r = min(r, segDist(p, a, b)-hit)
		}
		return r
	}
	add := func(joint, tailJoint string, r, hit float64, center *[3]float64) int {
		a := world[joint]
		bb := a
		if tailJoint != "" {
			bb = world[tailJoint]
		}
		if center != nil {
			a, bb = *center, *center
		}
		r = fit(a, bb, r, hit)
		if !(r > 0.002*height) {
			return -1
		}
		inv, ok := sk.Joints[index[joint]].WorldMatrix().Inverse()
		if !ok {
			return -1
		}
		c := SpringCollider{Joint: joint, Offset: r6(v3(inv.TransformPoint(f3(a)))), Radius: r6s(r)}
		if a != bb {
			c.Capsule, c.Tail = true, r6(v3(inv.TransformPoint(f3(bb))))
		}
		set.Colliders = append(set.Colliders, c)
		return len(set.Colliders) - 1
	}
	group := func(name string, cs ...int) int {
		g := SpringColliderGroup{Name: name}
		for _, c := range cs {
			if c >= 0 {
				g.Colliders = append(g.Colliders, c)
			}
		}
		if len(g.Colliders) == 0 {
			return -1
		}
		set.Groups = append(set.Groups, g)
		return len(set.Groups) - 1
	}
	has := func(names ...string) bool {
		for _, n := range names {
			if _, ok := world[n]; !ok {
				return false
			}
		}
		return true
	}
	headGroup, bodyGroup, legGroup := -1, -1, -1
	if has("Head", "Neck") {
		// The skull: a sphere about half way from the neck to the top of the head, its radius the head's half height less the hair over it, which the fit takes off.
		hy := top - world["Neck"][1]
		c := world["Head"]
		c[1] = world["Neck"][1] + 0.55*hy
		headGroup = group("Head", add("Head", "", 0.4*hy, hairHit, &c))
	}
	if has("Chest", "Neck") {
		bodyGroup = group("Body", add("Chest", "Neck", radius("Chest", "Neck"), hairHit, nil))
	}
	var legs []int
	for _, side := range []string{"Left", "Right"} {
		if has(side+"UpperLeg", side+"LowerLeg") {
			legs = append(legs, add(side+"UpperLeg", side+"LowerLeg", radius(side+"UpperLeg", side+"LowerLeg"), skirtHit, nil))
		}
		if has(side+"LowerLeg", side+"Foot") {
			legs = append(legs, add(side+"LowerLeg", side+"Foot", radius(side+"LowerLeg", side+"Foot"), skirtHit, nil))
		}
	}
	legGroup = group("Legs", legs...)
	for _, k := range keys {
		c := chains[k]
		slices.Sort(c.ks)
		s := SpringChainBone{Name: k}
		for _, kk := range c.ks {
			s.Joints = append(s.Joints, fmt.Sprintf("%s%d_%d", c.kind, c.n, kk))
		}
		if c.kind == "Hair" {
			s.Stiffness, s.Drag, s.Gravity, s.HitRadius = 1.2, 0.4, 0.1, r6s(hairHit)
			s.Groups = slices.DeleteFunc([]int{headGroup, bodyGroup}, func(g int) bool { return g < 0 })
		} else {
			s.Stiffness, s.Drag, s.Gravity, s.HitRadius = 2, 0.5, 0.15, r6s(skirtHit)
			s.Groups = slices.DeleteFunc([]int{legGroup}, func(g int) bool { return g < 0 })
		}
		set.Springs = append(set.Springs, s)
	}
	return set, nil
}

func r6s(x float64) float64 { return math.Round(x*1e6) / 1e6 }

func r6(p [3]float64) [3]float64 { return [3]float64{r6s(p[0]), r6s(p[1]), r6s(p[2])} }

// glbParts splits a binary glTF into its JSON document and BIN chunk.
func glbParts(glb []byte) (map[string]json.RawMessage, []byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, errors.New("truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, nil, errors.New("malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, nil, err
	}
	return doc, bin, nil
}

// glbNodeNames returns the index of the first node of each name.
func glbNodeNames(doc map[string]json.RawMessage) (map[string]int, error) {
	var nodes []struct {
		Name string `json:"name"`
	}
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, fmt.Errorf("nodes: %w", err)
		}
	}
	out := map[string]int{}
	for i, n := range nodes {
		if _, dup := out[n.Name]; !dup && n.Name != "" {
			out[n.Name] = i
		}
	}
	return out, nil
}

// setGLBExtension sets the top-level extension name of doc to v and lists it in extensionsUsed.
func setGLBExtension(doc map[string]json.RawMessage, name string, v any) error {
	exts := map[string]json.RawMessage{}
	if raw, ok := doc["extensions"]; ok {
		if err := json.Unmarshal(raw, &exts); err != nil {
			return fmt.Errorf("extensions: %w", err)
		}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	exts[name] = raw
	if doc["extensions"], err = json.Marshal(exts); err != nil {
		return err
	}
	return useGLBExtension(doc, name)
}

func useGLBExtension(doc map[string]json.RawMessage, name string) error {
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return fmt.Errorf("extensionsUsed: %w", err)
		}
	}
	if !slices.Contains(used, name) {
		used = append(used, name)
	}
	var err error
	doc["extensionsUsed"], err = json.Marshal(used)
	return err
}

// springBoneJSON is set as VRMC_springBone 1.0 writes it, its joints and colliders by node index.
func springBoneJSON(set *SpringBoneSet, nodes map[string]int) (map[string]any, error) {
	node := func(name string) (int, error) {
		i, ok := nodes[name]
		if !ok {
			return 0, fmt.Errorf("spring bones: no node %q", name)
		}
		return i, nil
	}
	var colliders, groups, springs []any
	for _, c := range set.Colliders {
		n, err := node(c.Joint)
		if err != nil {
			return nil, err
		}
		shape := map[string]any{"sphere": map[string]any{"offset": c.Offset, "radius": c.Radius}}
		if c.Capsule {
			shape = map[string]any{"capsule": map[string]any{"offset": c.Offset, "radius": c.Radius, "tail": c.Tail}}
		}
		colliders = append(colliders, map[string]any{"node": n, "shape": shape})
	}
	for _, g := range set.Groups {
		groups = append(groups, map[string]any{"name": g.Name, "colliders": g.Colliders})
	}
	for _, s := range set.Springs {
		var joints []any
		for _, j := range s.Joints {
			n, err := node(j)
			if err != nil {
				return nil, err
			}
			joints = append(joints, map[string]any{"node": n, "hitRadius": s.HitRadius, "stiffness": s.Stiffness, "gravityPower": s.Gravity, "gravityDir": []float64{0, -1, 0}, "dragForce": s.Drag})
		}
		sp := map[string]any{"name": s.Name, "joints": joints}
		if len(s.Groups) > 0 {
			sp["colliderGroups"] = s.Groups
		}
		springs = append(springs, sp)
	}
	out := map[string]any{"specVersion": "1.0", "springs": springs}
	if len(colliders) > 0 {
		out["colliders"] = colliders
		out["colliderGroups"] = groups
	}
	return out, nil
}

// AppendGLBSpringBones writes set into the binary glTF glb as its VRMC_springBone extension, naming joints by node name, so the chains travel with the model to clip baking, VRM export and NSGo Game's spring bones.
func AppendGLBSpringBones(glb []byte, set *SpringBoneSet) ([]byte, error) {
	doc, bin, err := glbParts(glb)
	if err != nil {
		return nil, fmt.Errorf("append glb spring bones: %w", err)
	}
	nodes, err := glbNodeNames(doc)
	if err != nil {
		return nil, fmt.Errorf("append glb spring bones: %w", err)
	}
	sb, err := springBoneJSON(set, nodes)
	if err != nil {
		return nil, err
	}
	if err := setGLBExtension(doc, "VRMC_springBone", sb); err != nil {
		return nil, fmt.Errorf("append glb spring bones: %w", err)
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return packGLB(jb, bin), nil
}

// CarryGLBSpringBones copies the VRMC_springBone extension of the binary glTF src into dst, re-pointing each joint and collider at the node of dst with the same name, so a model that kiln mesh rewrites keeps its springs. It returns dst unchanged and false when src has none, and an error when dst lacks a node they name.
func CarryGLBSpringBones(src, dst []byte) ([]byte, bool, error) {
	sdoc, _, err := glbParts(src)
	if err != nil {
		return dst, false, nil
	}
	var exts map[string]json.RawMessage
	if raw, ok := sdoc["extensions"]; !ok || json.Unmarshal(raw, &exts) != nil || exts["VRMC_springBone"] == nil {
		return dst, false, nil
	}
	var sb map[string]any
	if err := json.Unmarshal(exts["VRMC_springBone"], &sb); err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	var snodes []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(sdoc["nodes"], &snodes); err != nil {
		return nil, false, fmt.Errorf("carry spring bones: nodes: %w", err)
	}
	ddoc, bin, err := glbParts(dst)
	if err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	dnodes, err := glbNodeNames(ddoc)
	if err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	remap := func(m map[string]any, key string) error {
		f, ok := m[key].(float64)
		if !ok {
			return nil
		}
		i := int(f)
		if i < 0 || i >= len(snodes) {
			return fmt.Errorf("carry spring bones: node %d is out of range", i)
		}
		j, ok := dnodes[snodes[i].Name]
		if !ok {
			return fmt.Errorf("carry spring bones: the output has no node %q", snodes[i].Name)
		}
		m[key] = j
		return nil
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	for _, c := range list(sb["colliders"]) {
		if m, ok := c.(map[string]any); ok {
			if err := remap(m, "node"); err != nil {
				return nil, false, err
			}
		}
	}
	for _, s := range list(sb["springs"]) {
		m, ok := s.(map[string]any)
		if !ok {
			continue
		}
		if err := remap(m, "center"); err != nil {
			return nil, false, err
		}
		for _, j := range list(m["joints"]) {
			if jm, ok := j.(map[string]any); ok {
				if err := remap(jm, "node"); err != nil {
					return nil, false, err
				}
			}
		}
	}
	if err := setGLBExtension(ddoc, "VRMC_springBone", sb); err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	jb, err := json.Marshal(ddoc)
	if err != nil {
		return nil, false, err
	}
	return packGLB(jb, bin), true, nil
}
