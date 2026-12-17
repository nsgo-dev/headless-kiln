package scene

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// BoneLODOptions says which joints the coarser levels of a LOD chain drop from their skins (ApplyBoneLOD).
type BoneLODOptions struct {
	// Drop reports whether level drops the joint named name; nil drops none by name.
	Drop func(level int, name string) bool
	// MinWeight drops, on every coarser level, each joint whose largest influence on that level's vertices is below it; 0 drops none by weight.
	MinWeight float32
}

// ApplyBoneLOD gives the coarser levels of c, built from b, skins that bind fewer joints, so a distant character costs less to skin. A dropped joint's influences fold into its nearest kept ancestor joint and each vertex's weights are renormalised; the level's skin is the kept subset of its finest level's joints, in the same order and with the same inverse bind matrices, which is what NSGo Game needs to pose a coarser level with the finest level's skeleton (scenemodel matchLODSkins). A level drops every joint a finer level dropped, and never a joint without a kept ancestor, such as the skeleton's root. A level that drops nothing keeps the finest level's skin. An envelope skin (ObjectDoc.Skin) is reduced the same way: the export writes it as a glTF skin of its joint objects with the weights its envelopes gave each vertex, so a level gets the same kind of subset glTF skin a .glb model's level gets, still posing world-space vertices. Every level's report then counts the joints its skins bind.
func ApplyBoneLOD(b *scenemodel.Built, c *LODGenChain, opts BoneLODOptions) {
	if b == nil || c == nil || len(c.Levels) == 0 {
		return
	}
	base := c.Levels[0].Parts
	var skins []*scenemodel.Skin
	users := map[*scenemodel.Skin][]*scenemodel.Drawable{}
	for _, d := range b.Drawables {
		if _, ok := base[d]; !ok || d.Skin == nil || len(d.Skin.Joints) == 0 {
			continue
		}
		if _, ok := users[d.Skin]; !ok {
			skins = append(skins, d.Skin)
		}
		users[d.Skin] = append(users[d.Skin], d)
	}

	dropped := make([][]string, len(c.Levels))
	for _, src := range skins {
		bl := newBoneLODSkin(src)
		removed := make([]bool, len(src.Joints))
		for i := 1; i < len(c.Levels); i++ {
			lv := &c.Levels[i]
			var ds []*scenemodel.Drawable
			for _, d := range users[src] {
				if _, ok := lv.Parts[d]; ok {
					ds = append(ds, d)
				}
			}
			if opts.Drop != nil {
				for j, n := range src.Joints {
					if !removed[j] && n != nil && opts.Drop(i, n.Name) {
						removed[j] = true
					}
				}
			}
			target := bl.settle(removed)
			if opts.MinWeight > 0 {
				most := make([]float32, len(src.Joints))
				for _, d := range ds {
					for _, p := range lv.Parts[d] {
						if p.Skin == nil {
							continue
						}
						for v := range p.Skin.Joints {
							js, ws, n := foldInfluences(p.Skin.Joints[v], p.Skin.Weights[v], target)
							for k := range n {
								if int(js[k]) < len(most) {
									most[js[k]] = max(most[js[k]], ws[k])
								}
							}
						}
					}
				}
				for j := range removed {
					if !removed[j] && most[j] < opts.MinWeight {
						removed[j] = true
					}
				}
				target = bl.settle(removed)
			}
			if !slices.Contains(removed, true) {
				continue
			}

			sub := &scenemodel.Skin{Name: src.Name, Object: src.Object, Node: src.Node, Drawable: src.Drawable, Doc: src.Doc.Clone(), Radius: src.Radius, WorldSpace: src.WorldSpace}
			if sub.Doc != nil && len(src.Doc.Joints) == len(src.Joints) {
				sub.Doc.Joints = sub.Doc.Joints[:0]
				for j, id := range src.Doc.Joints {
					if !removed[j] {
						sub.Doc.Joints = append(sub.Doc.Joints, id)
					}
				}
			}
			if sub.Name != "" {
				sub.Name = lodName(sub.Name, i)
			}
			local := make([]uint16, len(src.Joints))
			for j, n := range src.Joints {
				if removed[j] {
					dropped[i] = append(dropped[i], n.Name)
					continue
				}
				local[j] = uint16(len(sub.Joints))
				sub.Joints = append(sub.Joints, n)
				sub.InverseBind = append(sub.InverseBind, skinInverseBind(src, j))
				if len(src.JointNodes) == len(src.Joints) {
					sub.JointNodes = append(sub.JointNodes, src.JointNodes[j])
				}
			}
			if lv.Skins == nil {
				lv.Skins = map[*scenemodel.Drawable]*scenemodel.Skin{}
			}
			for _, d := range ds {
				parts := slices.Clone(lv.Parts[d])
				for pi := range parts {
					ps := parts[pi].Skin
					if ps == nil {
						continue
					}
					out := &scenemodel.PartSkin{Joints: make([][4]uint16, len(ps.Joints)), Weights: make([]math3d.Vec4, len(ps.Weights))}
					for v := range ps.Joints {
						js, ws, n := foldInfluences(ps.Joints[v], ps.Weights[v], target)
						var sum float32
						for k := range n {
							sum += ws[k]
						}
						for k := range n {
							if int(js[k]) < len(local) {
								js[k] = local[js[k]]
							}
							if sum > 0 {
								ws[k] /= sum
							}
						}
						out.Joints[v] = js
						out.Weights[v] = math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
					}
					parts[pi].Skin = out
				}
				lv.Parts[d] = parts
				lv.Skins[d] = sub
			}
		}
	}

	for i := range c.Levels {
		lv := &c.Levels[i]
		var bound []*scenemodel.Skin
		joints := 0
		for _, src := range skins {
			for _, d := range users[src] {
				if _, ok := lv.Parts[d]; !ok {
					continue
				}
				s := src
				if ls := lv.Skins[d]; ls != nil {
					s = ls
				}
				if !slices.Contains(bound, s) {
					bound = append(bound, s)
					joints += len(s.Joints)
				}
			}
		}
		lv.Report.Joints, lv.Report.DroppedJoints = joints, dropped[i]
		c.Reports[i].Joints, c.Reports[i].DroppedJoints = joints, dropped[i]
	}
}

// boneLODSkin is a skin ApplyBoneLOD drops joints from: its joints' indices by node and in an order that visits every joint after its ancestors.
type boneLODSkin struct {
	src   *scenemodel.Skin
	index map[*scene3d.Node]int
	order []int
}

func newBoneLODSkin(src *scenemodel.Skin) *boneLODSkin {
	bl := &boneLODSkin{src: src, index: make(map[*scene3d.Node]int, len(src.Joints))}
	depth := make([]int, len(src.Joints))
	for j, n := range src.Joints {
		if _, ok := bl.index[n]; !ok && n != nil {
			bl.index[n] = j
		}
		for p := n; p != nil; p = p.Parent() {
			depth[j]++
		}
		bl.order = append(bl.order, j)
	}
	slices.SortStableFunc(bl.order, func(a, b int) int { return cmp.Compare(depth[a], depth[b]) })
	return bl
}

// settle keeps every removed joint that has no kept ancestor joint, and returns the joint each joint's influences go to: itself when kept, else its nearest kept ancestor.
func (bl *boneLODSkin) settle(removed []bool) []int {
	target := make([]int, len(removed))
	for _, j := range bl.order {
		target[j] = j
		if !removed[j] {
			continue
		}
		removed[j] = false
		if bl.src.Joints[j] == nil {
			continue
		}
		for p := bl.src.Joints[j].Parent(); p != nil; p = p.Parent() {
			if k, ok := bl.index[p]; ok && !removed[k] {
				target[j], removed[j] = k, true
				break
			}
		}
	}
	return target
}

// foldInfluences moves a vertex's influences onto the joints target sends them to, merging those that land on one joint in the slot of the first, and returns them with how many there are. Zero weights are left out.
func foldInfluences(joints [4]uint16, weights math3d.Vec4, target []int) ([4]uint16, [4]float32, int) {
	var js [4]uint16
	var ws [4]float32
	n := 0
	for s, w := range [4]float32{weights.X, weights.Y, weights.Z, weights.W} {
		if w <= 0 {
			continue
		}
		j := joints[s]
		if int(j) < len(target) {
			j = uint16(target[j])
		}
		k := slices.Index(js[:n], j)
		if k < 0 {
			k, js[n] = n, j
			n++
		}
		ws[k] += w
	}
	return js, ws, n
}

// skinInverseBind is the inverse bind matrix of joint j of s, the identity when s has none, as glTF 2.0 defines.
func skinInverseBind(s *scenemodel.Skin, j int) math3d.Mat4 {
	if j < len(s.InverseBind) {
		return s.InverseBind[j]
	}
	return math3d.Mat4Identity()
}

// levelSkinCut is a reduced level skin ExportLODLevelGLB writes: exported with the joints the level drops appended after its own, so the exporter keeps the whole skeleton, then cut back to its first keep joints (cutLevelSkins), as NSGo Game's exporter has no way to keep nodes it would prune (https://github.com/nsgo-dev/nsgo-game/issues/4082).
type levelSkinCut struct {
	name   string
	joints []string
	keep   int
}

// levelExportSkins returns the skins a level file exports its drawables with in place of skins, each drawable's reduced skin followed by the joints of the drawable's own skin it drops, and the cuts that bring the written skins back to the reduced ones.
func levelExportSkins(skins map[*scenemodel.Drawable]*scenemodel.Skin) (map[*scenemodel.Drawable]*scenemodel.Skin, []levelSkinCut) {
	if len(skins) == 0 {
		return nil, nil
	}
	out := make(map[*scenemodel.Drawable]*scenemodel.Skin, len(skins))
	made := map[*scenemodel.Skin]*scenemodel.Skin{}
	var cuts []levelSkinCut
	for d, sub := range skins {
		src := d.Skin
		if sub == nil || src == nil || len(sub.Joints) == len(src.Joints) {
			out[d] = sub
			continue
		}
		if whole, ok := made[sub]; ok {
			out[d] = whole
			continue
		}
		whole := &scenemodel.Skin{Name: sub.Name, Object: sub.Object, Node: sub.Node, Drawable: sub.Drawable, Doc: src.Doc, Radius: sub.Radius, WorldSpace: sub.WorldSpace,
			Joints: slices.Clone(sub.Joints), InverseBind: slices.Clone(sub.InverseBind), JointNodes: slices.Clone(sub.JointNodes)}
		nodes := len(whole.JointNodes) == len(whole.Joints) && len(src.JointNodes) == len(src.Joints)
		if !nodes {
			whole.JointNodes = nil
		}
		for j, n := range src.Joints {
			if slices.Contains(sub.Joints, n) {
				continue
			}
			whole.Joints = append(whole.Joints, n)
			whole.InverseBind = append(whole.InverseBind, skinInverseBind(src, j))
			if nodes {
				whole.JointNodes = append(whole.JointNodes, src.JointNodes[j])
			}
		}
		cut := levelSkinCut{name: whole.Name, keep: len(sub.Joints)}
		for _, n := range whole.Joints {
			cut.joints = append(cut.joints, n.Name)
		}
		made[sub] = whole
		cuts = append(cuts, cut)
		out[d] = whole
	}
	return out, cuts
}

// cutLevelSkins cuts each skin of the binary glTF data that cuts names back to its first keep joints and their inverse bind matrices, removing the dropped matrices from the buffer. The joint nodes stay in the file.
func cutLevelSkins(data []byte, cuts []levelSkinCut) ([]byte, error) {
	ed, err := newGLBEditor(data)
	if err != nil {
		return nil, fmt.Errorf("lodgen: read level GLB: %w", err)
	}
	used := make([]bool, len(cuts))
	for si := range ed.skins {
		var name string
		if raw, ok := ed.skins[si]["name"]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		joints := ed.skinJoints(si)
		c := slices.IndexFunc(cuts, func(c levelSkinCut) bool {
			if c.name != name || len(c.joints) != len(joints) {
				return false
			}
			for k, j := range joints {
				if ed.nodeName(j) != c.joints[k] {
					return false
				}
			}
			return true
		})
		if c < 0 || used[c] {
			continue
		}
		used[c] = true
		keep := cuts[c].keep
		ed.setSkinJoints(si, joints[:keep])
		var acc int
		if err := json.Unmarshal(ed.skins[si]["inverseBindMatrices"], &acc); err != nil || acc < 0 || acc >= len(ed.accessors) {
			return nil, fmt.Errorf("lodgen: skin %q has no inverse bind matrices", name)
		}
		if err := ed.cutMat4Accessor(acc, keep); err != nil {
			return nil, fmt.Errorf("lodgen: skin %q: %w", name, err)
		}
	}
	if i := slices.Index(used, false); i >= 0 {
		return nil, fmt.Errorf("lodgen: the level GLB has no skin %q to cut", cuts[i].name)
	}
	return ed.pack()
}

// cutMat4Accessor keeps the first keep matrices of the MAT4 float accessor acc, which alone reads its buffer view from its start, and removes the rest from the binary chunk, moving the buffer views after them.
func (e *glbEditor) cutMat4Accessor(acc, keep int) error {
	var a struct {
		BufferView *int `json:"bufferView"`
		ByteOffset int  `json:"byteOffset"`
		Count      int  `json:"count"`
	}
	if err := remarshal(e.accessors[acc], &a); err != nil {
		return err
	}
	if a.BufferView == nil || *a.BufferView < 0 || *a.BufferView >= len(e.bufferViews) || a.ByteOffset != 0 || keep > a.Count {
		return fmt.Errorf("accessor %d is not a whole buffer view of %d matrices", acc, a.Count)
	}
	bv := *a.BufferView
	var v struct {
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
	}
	if err := remarshal(e.bufferViews[bv], &v); err != nil {
		return err
	}
	from, to := v.ByteOffset+keep*64, v.ByteOffset+a.Count*64
	if to > v.ByteOffset+v.ByteLength || to > len(e.bin) {
		return fmt.Errorf("accessor %d runs past its buffer view", acc)
	}
	e.bin = slices.Delete(e.bin, from, to)
	for i := range e.bufferViews {
		if i == bv {
			continue
		}
		var o struct {
			ByteOffset int `json:"byteOffset"`
		}
		if err := remarshal(e.bufferViews[i], &o); err != nil {
			return err
		}
		if o.ByteOffset >= to {
			e.bufferViews[i]["byteOffset"], _ = json.Marshal(o.ByteOffset - (to - from))
		}
	}
	e.bufferViews[bv]["byteLength"], _ = json.Marshal(keep * 64)
	e.accessors[acc]["count"], _ = json.Marshal(keep)
	return nil
}
