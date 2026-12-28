package sceneface

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// headCarried is the least share of a vertex's weight on the head bone and the bones under it that makes the vertex the head's.
const headCarried = 0.5

// neckBlend is how far below the vertices the head bone carries, as a share of their height, the mouth of a head parted from its body by a neck may lie: there the skin's weights blend from the head into the neck, as high as the jaw on some rigs.
const neckBlend = 0.25

// headBoneAliases are head bones named without "head", which anim3d.GuessBoneMap does not know, in lower case; Rigify's last spine bone is the head.
var headBoneAliases = []string{"skull", "cranium", "def-spine.006"}

// headBone is the head bone of a skinned character with the vertices it carries.
type headBone struct {
	name string
	// share is, for each visible part, each vertex's share of weight on the bone and the bones under it.
	share map[*scenemodel.Part][]float64
	// lo and hi bound the vertices the bone carries at rest; found is false when it carries none.
	lo, hi [3]float64
	found  bool
	// front is the way the skeleton faces, +1 for +Z, -1 for -Z or 0 when it does not tell; sideways is set when it faces along X.
	front    float64
	sideways bool
}

// findHeadBone returns the head bone of the first skeleton that deforms a visible part of b and has one, by NSGo Game's humanoid roles or headBoneAliases, or nil.
func findHeadBone(b *scenemodel.Built) *headBone {
	parts := scenecore5.VisibleDrawableParts(b)
	for _, dp := range parts {
		if !scenecore2.PartSkinned(dp.D, &dp.D.Parts[dp.Pi]) {
			continue
		}
		joints := dp.D.Skin.Joints
		names := make([]string, 0, len(joints))
		byName := map[string]*scene3d.Node{}
		for _, j := range joints {
			if j != nil && byName[j.Name] == nil {
				names = append(names, j.Name)
				byName[j.Name] = j
			}
		}
		roles, _ := anim3d.GuessBoneMap(names)
		name := roles.Bones["Head"]
		if name == "" {
			if i := slices.IndexFunc(names, func(n string) bool { return slices.Contains(headBoneAliases, strings.ToLower(n)) }); i >= 0 {
				name = names[i]
			}
		}
		if name == "" {
			continue
		}
		h := &headBone{name: name, share: map[*scenemodel.Part][]float64{}}
		h.front, h.sideways = skeletonFacing(roles.Bones, byName)
		h.measure(parts, byName[name])
		return h
	}
	return nil
}

// measure fills h's shares and bounds from parts, head being the bone's node.
func (h *headBone) measure(parts []scenecore3.DrawablePart, head *scene3d.Node) {
	under := func(n *scene3d.Node) bool {
		for ; n != nil; n = n.Parent() {
			if n == head {
				return true
			}
		}
		return false
	}
	h.lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	h.hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	heads := map[*scenemodel.Skin][]bool{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range parts {
		p := &dp.D.Parts[dp.Pi]
		share := make([]float64, len(p.Mesh.Positions))
		if scenecore2.PartSkinned(dp.D, p) && scenecore2.SkinLengthsMatch(p) {
			on, ok := heads[dp.D.Skin]
			if !ok {
				on = make([]bool, len(dp.D.Skin.Joints))
				for i, j := range dp.D.Skin.Joints {
					on[i] = under(j)
				}
				heads[dp.D.Skin] = on
			}
			for v := range share {
				w := p.Skin.Weights[v]
				sum := 0.0
				for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if !(x > 0) {
						continue
					}
					sum += float64(x)
					if j := int(p.Skin.Joints[v][k]); j < len(on) && on[j] {
						share[v] += float64(x)
					}
				}
				if sum > 0 {
					share[v] /= sum
				}
			}
		} else if under(dp.D.Node) {
			for v := range share {
				share[v] = 1
			}
		}
		h.share[p] = share
		m := scenecore5.RestVertexMatrices(dp.D, p, jms)
		for v, s := range share {
			if s < headCarried {
				continue
			}
			w := m(v).TransformPoint(p.Mesh.Positions[v])
			for a, x := range [3]float64{float64(w.X), float64(w.Y), float64(w.Z)} {
				h.lo[a], h.hi[a] = min(h.lo[a], x), max(h.hi[a], x)
			}
			h.found = true
		}
	}
}

// skeletonFacing returns the way a skeleton standing along +Y faces, from bones, its joints by humanoid role: the way the toes lie from the feet or, without toe bones, the way that puts the left bones on the character's left. It is +1 for +Z, -1 for -Z, and 0 when neither tells or the skeleton faces along X, which sideways says.
func skeletonFacing(bones map[string]string, byName map[string]*scene3d.Node) (front float64, sideways bool) {
	at := func(role string) (math3d.Vec3, bool) {
		n := byName[bones[role]]
		if n == nil {
			return math3d.Vec3{}, false
		}
		return n.WorldMatrix().TransformPoint(math3d.Vec3{}), true
	}
	ylo, yhi := math.Inf(1), math.Inf(-1)
	for _, n := range byName {
		y := float64(n.WorldMatrix().TransformPoint(math3d.Vec3{}).Y)
		ylo, yhi = min(ylo, y), max(yhi, y)
	}
	least := 0.01 * (yhi - ylo)
	// tells reads the way the character faces off its forward direction (x, z), when one axis leads the other clearly.
	tells := func(x, z float64) (float64, bool, bool) {
		switch {
		case math.Abs(z) > least && math.Abs(z) > 2*math.Abs(x):
			return math.Copysign(1, z), false, true
		case math.Abs(x) > least && math.Abs(x) > 2*math.Abs(z):
			return 0, true, true
		}
		return 0, false, false
	}
	var x, z float64
	for _, s := range []string{"Left", "Right"} {
		foot, okF := at(s + "Foot")
		toes, okT := at(s + "Toes")
		if okF && okT {
			x += float64(toes.X - foot.X)
			z += float64(toes.Z - foot.Z)
		}
	}
	if f, side, ok := tells(x, z); ok {
		return f, side
	}
	// Facing +Z, a character's left is at +X; facing +X, at -Z. The roles are summed in name order, so the sum is the same on every run.
	x, z = 0, 0
	roles := make([]string, 0, len(bones))
	for role := range bones {
		roles = append(roles, role)
	}
	slices.Sort(roles)
	for _, role := range roles {
		rest, ok := strings.CutPrefix(role, "Left")
		if !ok {
			continue
		}
		l, okL := at(role)
		r, okR := at("Right" + rest)
		if okL && okR {
			x -= float64(l.Z - r.Z)
			z += float64(l.X - r.X)
		}
	}
	f, side, _ := tells(x, z)
	return f, side
}

// SkeletonFront is the way b's skeleton faces, +1 for +Z or -1 for -Z, or 0 when b has no skeleton with a head bone or it does not tell.
func SkeletonFront(b *scenemodel.Built) float64 {
	if h := findHeadBone(b); h != nil {
		return h.front
	}
	return 0
}

// holds reports whether f's eyes and mouth lie among the vertices h carries, or, on a head with a measured neck, up to neckBlend below them.
func (h *headBone) holds(f *Face) bool {
	if !h.found {
		return false
	}
	lo := h.lo[1]
	if slices.Contains(f.measured, "neck") {
		lo -= neckBlend * (h.hi[1] - h.lo[1])
	}
	in := func(u, v float64) bool {
		x, y := f.cx+u*f.halfW, f.chin+v*f.h
		return x >= h.lo[0] && x <= h.hi[0] && y >= lo && y <= h.hi[1]
	}
	return in(-arkitEyeU, f.Eyes) && in(arkitEyeU, f.Eyes) && in(0, f.Mouth)
}

// settleFace returns the face to use from f, the one the whole surface shows, or err when it shows none. Eyes and a mouth painted on the face, pf when not nil, place f first. On a character with a head bone h, a face lying elsewhere than on the vertices the bone carries, as on a body with no neck to part it from the head, is looked for again on those vertices alone, and its shapes then move only them. When that finds none either, f is kept and its doubt says so.
func settleFace(b *scenemodel.Built, h *headBone, f *Face, err error, front float64, pf *paintedFace) (*Face, error) {
	if f != nil && pf != nil && !f.eyesOn(pf) {
		// Hair standing round a face, bangs over its brow and a bob as wide as the shoulders, misleads the silhouette; the painted eyes, where the silhouette puts none, place the face.
		f.seatOnPainted(pf)
	}
	if h == nil {
		return f, err
	}
	if f == nil || !h.holds(f) {
		g, gerr := sliceFace(b, front, h)
		if gerr == nil && pf != nil && !g.eyesOn(pf) {
			seated := *g
			if seated.seatOnPainted(pf); h.holds(&seated) {
				g = &seated
			}
		}
		switch {
		case gerr == nil && h.holds(g):
			g.bone, g.share = h.name, h.share
			f = g
		case f == nil:
			return nil, err
		default:
			f.doubt = fmt.Sprintf("it lies outside the part of the mesh the head bone %q carries, on which no face was found", h.name)
		}
	}
	if h.sideways && f.doubt == "" {
		f.doubt = "the skeleton faces along X, and the face is looked for along Z"
	}
	return f, nil
}

// headGain is how far a shape made for the head alone moves a vertex whose share of weight on the head bone is share: not at all up to headCarried, then rising to in full.
func headGain(share float64) float64 {
	return max(0, (share-headCarried)/(1-headCarried))
}

// ShapesOffHead are the morph targets that move mostly vertices the head bone does not carry.
type ShapesOffHead struct {
	Bone   string   `json:"bone"`
	Shapes []string `json:"shapes"`
}

// findShapesOffHead returns those of b's morph targets named in names whose displacement lies for the most part on vertices the head bone does not carry, or nil when there are none or b has no head bone. A jaw's shapes reach some way down the neck, so a lesser part off the head is no fault.
func findShapesOffHead(b *scenemodel.Built, names []string) *ShapesOffHead {
	h := findHeadBone(b)
	if h == nil {
		return nil
	}
	on, all := map[string]float64{}, map[string]float64{}
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		share := h.share[&dp.D.Parts[dp.Pi]]
		for _, t := range dp.D.MorphTargets(dp.Pi) {
			for v, d := range t.Positions {
				if l := float64(d.Len()); l > 0 && v < len(share) {
					all[t.Name] += l
					on[t.Name] += l * share[v]
				}
			}
		}
	}
	rep := &ShapesOffHead{Bone: h.name}
	for _, n := range names {
		if on[n] < 0.5*all[n] {
			rep.Shapes = append(rep.Shapes, n)
		}
	}
	if len(rep.Shapes) == 0 {
		return nil
	}
	return rep
}
