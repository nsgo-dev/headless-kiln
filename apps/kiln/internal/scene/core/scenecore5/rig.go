package scenecore5

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ModelNodeIDs returns the node-path ids of the built nodes of model m of object obj, in glTF node order; with jointsOnly, only the nodes that are joints of one of the document's skins.
func ModelNodeIDs(obj string, m *scenemodel.Model, jointsOnly bool) []string {
	var joints map[int]bool
	if jointsOnly {
		joints = map[int]bool{}
		for _, sk := range m.Doc.Skins {
			for _, j := range sk.Joints {
				joints[j] = true
			}
		}
	}
	var out []string
	for ni := range m.Doc.Nodes {
		if ni >= len(m.Nodes) || m.Nodes[ni] == nil || (jointsOnly && !joints[ni]) {
			continue
		}
		out = append(out, scenecore3.ModelNodeID(m, obj, ni))
	}
	return out
}

// ---- skinned geometry at the current pose ----

// skinnedPart reports whether part pi of d deforms with d's skin and carries one joint and one weight entry per vertex, the case in which skinnedPositions places it.
func SkinnedPart(d *scenemodel.Drawable, pi int) bool {
	p := &d.Parts[pi]
	return scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p)
}

// SkinJoint is one joint of a skin.
type SkinJoint struct {
	Index int `json:"index"`
	// Name is the joint's glTF node name, or its object id for an envelope skin.
	Name string `json:"name"`
	// ID is what a cutscene names the joint by: its node-path id for a glTF joint, its object id for an envelope joint.
	ID string `json:"id"`
	// Parent is the index of the nearest ancestor that is a joint of the same skin, -1 for a root joint.
	Parent int `json:"parent"`
	// RestPos is the joint's world position in the bind pose, from its inverse bind matrix.
	RestPos scenecore2.Vec `json:"restPos"`
	// Vertices counts the vertices the joint influences with a weight above zero; WeightShare is its share of all the skin's weight, its weights' sum over the vertex count.
	Vertices    int     `json:"vertices"`
	WeightShare float64 `json:"weightShare"`
	// DroppedVertices counts the vertices whose glTF weight on the joint NSGo Game drops: the vertex has more than four influences across its JOINTS_n/WEIGHTS_n sets and the joint is not among its four largest.
	DroppedVertices int `json:"droppedVertices,omitempty"`
}

// sceneSkins returns every distinct skin of b, envelope skins and glTF skins alike, in the order their first drawable appears; Built.Skins holds only the envelope ones.
func SceneSkins(b *scenemodel.Built) []*scenecore3.SkinRec {
	var out []*scenecore3.SkinRec
	by := map[*scenemodel.Skin]*scenecore3.SkinRec{}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Skin == nil {
			continue
		}
		r := by[d.Skin]
		if r == nil {
			obj := d.Skin.Object
			if obj == "" {
				obj = d.Object
			}
			r = &scenecore3.SkinRec{Skin: d.Skin, Object: obj}
			by[d.Skin] = r
			out = append(out, r)
		}
		r.Draws = append(r.Draws, d)
	}
	for _, sk := range b.Skins {
		if sk != nil && by[sk] == nil {
			r := &scenecore3.SkinRec{Skin: sk, Object: sk.Object}
			by[sk] = r
			out = append(out, r)
		}
	}
	return out
}

// weightChecker accumulates SkinWeightLog over vertices.
type WeightChecker struct {
	Log    scenecore3.SkinWeightLog `json:"-" yaml:"-" xml:"-"`
	Joints int
	// dropped counts, per joint, the vertices whose weight on it NSGo Game drops; nil until one does.
	Dropped []int `json:"-" yaml:"-" xml:"-"`
}

// vertex checks one vertex's influences: joint js[k] weighted by ws[k], four per JOINTS_n/WEIGHTS_n set, the first set first.
func (c *WeightChecker) Vertex(where string, js []uint16, ws []float32) {
	bad := false
	var sum float64
	nonFinite, negative, outOfRange := false, false, false
	for k := range ws {
		f := float64(ws[k])
		if math.IsNaN(f) || math.IsInf(f, 0) {
			nonFinite = true
			continue
		}
		if f < 0 {
			negative = true
		}
		if f != 0 && int(js[k]) >= c.Joints {
			outOfRange = true
		}
		sum += f
	}
	if nonFinite {
		c.Log.NonFinite++
		bad = true
	}
	if negative {
		c.Log.Negative++
		bad = true
	}
	if outOfRange {
		c.Log.JointOutOfRange++
		bad = true
	}
	if !nonFinite && !negative && !outOfRange && sum == 0 {
		c.Log.Unweighted++
		return
	}
	notNorm := !nonFinite && math.Abs(sum-1) > scenecore3.WeightSumTol
	if notNorm {
		c.Log.NotNormalized++
		bad = true
	}
	if !bad {
		return
	}
	c.Log.Invalid++
	if c.Log.First == "" {
		var why []string
		if nonFinite {
			why = append(why, "a weight is not finite")
		}
		if negative {
			why = append(why, "a weight is negative")
		}
		if outOfRange {
			why = append(why, fmt.Sprintf("a joint index is past the skin's %d joints", c.Joints))
		}
		if notNorm {
			why = append(why, fmt.Sprintf("the weights sum to %.4g", sum))
		}
		c.Log.First = fmt.Sprintf("%s: %s", where, strings.Join(why, ", "))
	}
}

func (c *WeightChecker) Mismatch(where string, joints, weights, verts int) {
	c.Log.LengthMismatch++
	if c.Log.First == "" {
		c.Log.First = fmt.Sprintf("%s has %d JOINTS_0 and %d WEIGHTS_0 entries for %d vertices", where, joints, weights, verts)
	}
}

// drop records a vertex of which NSGo Game keeps only the influences kept, weighted keptW, dropping share of its weight. Its file influences are joint js[k] weighted by ws[k]; every joint with a positive file weight that is not kept counts the vertex once.
func (c *WeightChecker) Drop(js []uint16, ws []float32, kept [4]uint16, keptW math3d.Vec4, share float32) {
	c.Log.Dropped++
	c.Log.MaxDroppedShare = max(c.Log.MaxDroppedShare, float64(scenecore2.R4(share)))
	kw := [4]float32{keptW.X, keptW.Y, keptW.Z, keptW.W}
	for k, j := range js {
		if !(ws[k] > 0) || int(j) >= c.Joints || slices.Contains(js[:k], j) {
			continue
		}
		if i := slices.Index(kept[:], j); i >= 0 && kw[i] > 0 {
			continue
		}
		if c.Dropped == nil {
			c.Dropped = make([]int, c.Joints)
		}
		c.Dropped[j]++
	}
}
