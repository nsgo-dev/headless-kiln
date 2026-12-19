package scenemask

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MaskModifierSpec configures ApplyMaskModifier, Blender's Mask modifier. Exactly one of Group (Vertex Group mode), Bones (Armature mode) and Attr (Attribute mode) is set.
type MaskModifierSpec struct {
	// Group is the vertex group a vertex must belong to: joint:<name> (that joint's skin weight) or color:r|g|b|a (a COLOR_0 channel), as kiln vweight names channels.
	Group string `json:"group,omitempty"`
	// Bones are the joints of Armature mode: a vertex belongs when its weight on any of them passes Threshold.
	Bones []string `json:"bones,omitempty"`
	// Children adds every joint under a listed bone to Bones, so one name keeps or removes a whole limb.
	Children bool `json:"children,omitempty"`
	// Threshold is the weight a vertex must exceed to belong, in [0, 1).
	Threshold float64 `json:"threshold"`
	// Invert keeps the vertices that do not belong instead.
	Invert bool `json:"invert,omitempty"`
	// Attr is the FLOAT bitmask vertex attribute of Attribute mode, such as the _HIDE kiln hidemask writes: a vertex belongs when any of Bits is set in its value (bit 0 when Bits is empty), so one pass removes the skin under every listed outfit.
	Attr string `json:"attr,omitempty"`
	Bits []int  `json:"bits,omitempty"`
	// GLB is the file the scene was loaded from, which Attribute mode reads the attribute from, since NSGo Game does not load custom attributes.
	GLB []byte `json:"-"`
}

// MaskModifierReport describes what ApplyMaskModifier kept.
type MaskModifierReport struct {
	Mode            string   `json:"mode"`
	Group           string   `json:"group,omitempty"`
	Bones           []string `json:"bones,omitempty"`
	Attr            string   `json:"attr,omitempty"`
	Bits            []int    `json:"bits,omitempty"`
	Threshold       float64  `json:"threshold"`
	Invert          bool     `json:"invert,omitempty"`
	VerticesBefore  int      `json:"verticesBefore"`
	VerticesAfter   int      `json:"verticesAfter"`
	TrianglesBefore int      `json:"trianglesBefore"`
	TrianglesAfter  int      `json:"trianglesAfter"`
	PartsChanged    int      `json:"partsChanged"`
	PartsRemoved    int      `json:"partsRemoved"`
}

// ValidateMaskModifierSpec checks s without a scene.
func ValidateMaskModifierSpec(s MaskModifierSpec) error {
	group, attr := strings.TrimSpace(s.Group), strings.TrimSpace(s.Attr)
	modes := 0
	for _, set := range []bool{group != "", len(s.Bones) > 0, attr != ""} {
		if set {
			modes++
		}
	}
	switch {
	case modes == 0:
		return errors.New("set group (Vertex Group mode), bones (Armature mode) or attr (Attribute mode)")
	case modes > 1:
		return errors.New("group, bones and attr are exclusive: each selects one mode")
	case attr != "" && (!strings.HasPrefix(attr, "_") || len(attr) < 2):
		return fmt.Errorf("attr %q must be an underscore-prefixed vertex attribute", s.Attr)
	case len(s.Bits) > 0 && attr == "":
		return errors.New("bit applies only to attr")
	case s.Children && len(s.Bones) == 0:
		return errors.New("children applies only to bones")
	case math.IsNaN(s.Threshold) || s.Threshold < 0 || s.Threshold >= 1:
		return fmt.Errorf("threshold %v must be in [0, 1)", s.Threshold)
	}
	for _, b := range s.Bits {
		if b < 0 || b >= sceneclothproxy.HideMaskMaxOutfits {
			return fmt.Errorf("bit %d must be in [0, %d)", b, sceneclothproxy.HideMaskMaxOutfits)
		}
	}
	if group != "" {
		if c, err := scenevertex.ParseVWeightChannel(group); err != nil || c.Kind == scenevertex.VwGroup {
			return fmt.Errorf("group %q must be joint:<name> or color:r|g|b|a", s.Group)
		}
	}
	for _, name := range s.Bones {
		if strings.TrimSpace(name) == "" {
			return errors.New("bones has an empty name")
		}
	}
	return nil
}

// ApplyMaskModifier runs Blender's Mask modifier on the visible parts of b, as kiln mask does: a vertex belongs when its weight exceeds Threshold (in Attribute mode the weight is 1 where the bit is set, else 0), Invert flips that, and a triangle stays only when all three of its corners stay. Vertices no kept triangle uses go with every attribute, joint influence and morph delta they carry; a part left with no triangle is removed. In Armature mode a vertex's weight is its largest weight on the selected joints, so unskinned parts belong nowhere; in Vertex Group mode a part without the joint weighs 0 everywhere and a part without vertex colours 1, as kiln vweight reads them.
func ApplyMaskModifier(b *scenemodel.Built, spec MaskModifierSpec) (MaskModifierReport, error) {
	rep := MaskModifierReport{Threshold: spec.Threshold, Invert: spec.Invert}
	if b == nil {
		return rep, errors.New("scene is not built")
	}
	if err := ValidateMaskModifierSpec(spec); err != nil {
		return rep, err
	}

	weights, err := maskWeights(b, spec, &rep)
	if err != nil {
		return rep, err
	}

	mm := &scenemesh.MeshMutator{Next: 1}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mm.Next = max(mm.Next, d.Parts[pi].MeshID+1)
		}
	}

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		morphWeights := d.MorphWeights()
		var emptied []int
		changed := false
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			w := weights[p]
			keep := make([]bool, n)
			for v := range n {
				in := v < len(w) && w[v] > spec.Threshold
				keep[v] = in != spec.Invert
			}
			var drop []bool
			dropped := 0
			scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				out := !keep[i0] || !keep[i1] || !keep[i2]
				drop = append(drop, out)
				if out {
					dropped++
				}
			})
			tris := len(drop)
			rep.VerticesBefore += n
			rep.TrianglesBefore += tris
			if dropped == 0 {
				rep.VerticesAfter += n
				rep.TrianglesAfter += tris
				continue
			}
			changed = true
			targets := d.MorphTargets(pi)
			m, vc, skin, ok := scenemesh.KeepTriangles(p.Mesh, p.VertexColors, p.Skin, drop)
			if !ok {
				emptied = append(emptied, pi)
				if targets != nil {
					if err := d.SetMorphTargets(pi, nil); err != nil {
						return rep, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
					}
				}
				continue
			}
			src := maskKeptVertices(p.Mesh, drop)
			if err := mm.Set(d, pi, m, vc, skin, "mask"); err != nil {
				return rep, err
			}
			if targets != nil {
				for ti := range targets {
					targets[ti].Positions = scenemesh.Pick(targets[ti].Positions, src, n)
					targets[ti].Normals = scenemesh.Pick(targets[ti].Normals, src, n)
				}
				if err := d.SetMorphTargets(pi, targets); err != nil {
					return rep, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
				}
			}
			rep.PartsChanged++
			rep.VerticesAfter += len(m.Positions)
			rep.TrianglesAfter += tris - dropped
		}
		for i := len(emptied) - 1; i >= 0; i-- {
			d.Parts = slices.Delete(d.Parts, emptied[i], emptied[i]+1)
		}
		rep.PartsRemoved += len(emptied)
		if changed && len(d.MorphTargetNames()) > 0 {
			if err := d.SetMorphWeights(morphWeights); err != nil {
				return rep, fmt.Errorf("%s morph weights: %w", d.Object, err)
			}
		}
	}
	return rep, nil
}

// maskWeights returns every visible part's per-vertex weight for spec's mode and fills the report's mode fields.
func maskWeights(b *scenemodel.Built, spec MaskModifierSpec, rep *MaskModifierReport) (map[*scenemodel.Part][]float64, error) {
	if g := strings.TrimSpace(spec.Group); g != "" {
		rep.Mode, rep.Group = "vertex-group", g
		return sceneclothproxy.VertexChannelWeights(b, g)
	}
	if a := strings.TrimSpace(spec.Attr); a != "" {
		bits := spec.Bits
		if len(bits) == 0 {
			bits = []int{0}
		}
		rep.Mode, rep.Attr, rep.Bits = "attribute", a, bits
		if spec.GLB == nil {
			return nil, fmt.Errorf("attr %s needs the .glb the scene was loaded from", a)
		}
		return sceneclothproxy.VertexAttributeBitWeights(b, spec.GLB, a, bits)
	}
	rep.Mode = "armature"

	// The joints each skin selects, by joint index, and the names they resolved to.
	want := map[string]bool{}
	for _, name := range spec.Bones {
		want[strings.TrimSpace(name)] = true
	}
	found := map[string]bool{}
	selected := map[*scenemodel.Skin][]bool{}
	var names []string
	seen := map[string]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.Skin == nil {
			continue
		}
		if _, ok := selected[d.Skin]; ok {
			continue
		}
		var roots []*scene3d.Node
		for _, j := range d.Skin.Joints {
			if j != nil && want[j.Name] {
				roots = append(roots, j)
				found[j.Name] = true
			}
		}
		sel := make([]bool, len(d.Skin.Joints))
		for ji, j := range d.Skin.Joints {
			if j == nil {
				continue
			}
			if want[j.Name] {
				sel[ji] = true
			} else if spec.Children {
				for _, r := range roots {
					if scenevertex.VwUnder(j, r) {
						sel[ji] = true
						break
					}
				}
			}
			if sel[ji] && !seen[j.Name] {
				seen[j.Name] = true
				names = append(names, j.Name)
			}
		}
		selected[d.Skin] = sel
	}
	var missing []string
	for _, name := range spec.Bones {
		if n := strings.TrimSpace(name); !found[n] && !slices.Contains(missing, n) {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("no visible skin has a joint named %s", strings.Join(missing, ", "))
	}
	rep.Bones = names

	out := map[*scenemodel.Part][]float64{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			w := make([]float64, n)
			out[p] = w
			if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
				continue
			}
			sel := selected[d.Skin]
			for v := range n {
				// A joint listed in several influence slots counts once with their summed weight.
				var sums [4]float64
				ws := p.Skin.Weights[v]
				js := p.Skin.Joints[v]
				for k, x := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
					if j := int(js[k]); x > 0 && j < len(sel) && sel[j] {
						first := k
						for e := range k {
							if js[e] == js[k] {
								first = e
								break
							}
						}
						sums[first] += float64(x)
					}
				}
				w[v] = slices.Max(sums[:])
			}
		}
	}
	return out, nil
}

// maskKeptVertices returns, in keepTriangles' new vertex order, the old index of each vertex the triangles drop leaves keep.
func maskKeptVertices(m render3d.Mesh, drop []bool) []int {
	remap := make([]bool, len(m.Positions))
	var src []int
	t := 0
	scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
		if t < len(drop) && drop[t] {
			t++
			return
		}
		t++
		for _, v := range [3]int{i0, i1, i2} {
			if !remap[v] {
				remap[v] = true
				src = append(src, v)
			}
		}
	})
	return src
}
