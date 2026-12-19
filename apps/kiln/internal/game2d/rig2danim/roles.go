// Package rig2danim generates procedural clips for kiln rig2d's 2D skeletal rigs, the 2D counterpart of kiln clip's: idle breathing, walk and run cycles whose planted feet hold still on the ground by two-bone IK, a jump, an attack, a hit reaction and a death, with squash and stretch on the body and spring chains (tail, hair, cape) baked to keys. It reads bone roles from names as the 3D retargeting map does (animcore.ClassifyTokens), and the gait shapes and easing from the 3D clips (animcore.GaitDefaults).
package rig2danim

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// Limb is an arm or leg: its upper and lower bones and its hand or foot, -1 where the rig has none.
type Limb struct {
	Upper, Lower, End int
}

// ok reports whether the limb has the two bones IK bends.
func (l Limb) ok() bool { return l.Upper >= 0 && l.Lower >= 0 }

// Chain is a spring chain, its bones from the one nearest the body out.
type Chain struct {
	Role  string
	Bones []int
}

// Roles is what each bone of a rig does in the clips. Of holds each bone's role ("" for none); Hips is the bone that carries the body, the root bone when nothing else is; Spine runs from the hips up, parents first; index 0 of Arms, Legs and Toes is the character's left (Spine's front), 1 the right.
type Roles struct {
	Of               []string
	Root, Hips       int
	Spine            []int
	Neck, Head       int
	Arms, Legs       [2]Limb
	Toes             [2]int
	Chains           []Chain
	bones            []rig2d.Bone
	children         [][]int
	hasLegs, hasArms bool
}

// Map returns each bone with a role by name, for reports and skeleton files.
func (r *Roles) Map() map[string]string {
	out := map[string]string{}
	for i, role := range r.Of {
		if role != "" {
			out[r.bones[i].Name] = role
		}
	}
	return out
}

// sideWords name a limb's side the way 2D tools do where 3D rigs say left and right: Spine's front and rear, and near and far.
var sideWords = map[string]string{"front": "left", "near": "left", "rear": "right", "far": "right"}

// limbWords are the 2D tools' names for limb bones that 3D rigs do not use: Spine's bracer and fist, and DragonBones' arm and leg names with upper and lower after the limb.
var limbWords = map[string]string{"bracer": "forearm", "fist": "hand", "arm_upper": "upper_arm", "arm_lower": "lower_arm", "leg_upper": "upper_leg", "leg_lower": "lower_leg", "upperleg": "upper_leg", "body": "spine", "belly": "spine"}

// chainWords mark spring chains, numbered or not (hair1, tail_02).
var chainWords = map[string]string{
	"tail": rig2d.RoleTail,
	"hair": rig2d.RoleHair, "ponytail": rig2d.RoleHair, "pony": rig2d.RoleHair, "braid": rig2d.RoleHair, "pigtail": rig2d.RoleHair, "bang": rig2d.RoleHair, "bangs": rig2d.RoleHair, "fringe": rig2d.RoleHair, "ahoge": rig2d.RoleHair,
	"cape": rig2d.RoleCape, "cloak": rig2d.RoleCape, "scarf": rig2d.RoleCape, "ribbon": rig2d.RoleCape, "sash": rig2d.RoleCape, "mantle": rig2d.RoleCape, "tassel": rig2d.RoleCape,
}

// roleFromName infers a bone's role from its name alone: a chain word anywhere, else the 3D humanoid slot animcore.ClassifyTokens finds once 2D side and limb words are rewritten as 3D rigs spell them; root for a bone named root.
func roleFromName(name string) string {
	tokens := animcore.TokenizeBoneName(name)
	for _, t := range tokens {
		if role, ok := chainWords[strings.TrimRight(t, "0123456789")]; ok {
			return role
		}
	}
	if len(tokens) == 1 && tokens[0] == "root" {
		return rig2d.RoleRoot
	}
	var core []string
	for _, t := range tokens {
		if s, ok := sideWords[t]; ok {
			core = append(core, s)
			continue
		}
		core = append(core, t)
	}
	side, rest := animcore.ExtractSide(core)
	if w, ok := limbWords[strings.Join(rest, "_")]; ok {
		rest = strings.Split(w, "_")
	}
	if side != "" {
		rest = append([]string{map[string]string{"l": "left", "r": "right"}[side]}, rest...)
	}
	slot := animcore.ClassifyTokens(rest)
	switch slot {
	case "hips":
		return rig2d.RoleHips
	case "spine", "chest", "upper_chest":
		return rig2d.RoleSpine
	case "neck", "head":
		return slot
	}
	if rig2d.ValidRole(slot) {
		return slot
	}
	return ""
}

// Infer works out each bone's role: from override first (a skeleton file's roles), then from the bone's name, then, for the body and limbs still missing, from the hierarchy and the setup pose: the root carries the body when no bone is named hips, a chain reaching up from it is the spine ending in the head, chains hanging down from the hips are legs and from the spine arms, and one reaching sideways from the hips is a tail. A chain bone's unnamed children continue its chain. Of a pair of limbs found by shape, the one further right on the canvas is the left, as when the character faces the viewer.
func Infer(bones []rig2d.Bone, override map[string]string) *Roles {
	n := len(bones)
	r := &Roles{Of: make([]string, n), Root: 0, Hips: -1, Neck: -1, Head: -1, Toes: [2]int{-1, -1}, bones: bones, children: make([][]int, n)}
	for i, b := range bones {
		if b.Parent >= 0 {
			r.children[b.Parent] = append(r.children[b.Parent], i)
		}
	}
	fixed := make([]bool, n)
	for i, b := range bones {
		if role, ok := override[b.Name]; ok {
			r.Of[i], fixed[i] = role, true
		} else {
			r.Of[i] = roleFromName(b.Name)
		}
	}
	// Unnamed children of chain bones continue the chain, parents first.
	for i, b := range bones {
		if b.Parent >= 0 && !fixed[i] && r.Of[i] == "" && slices.Contains(rig2d.ChainRoles, r.Of[b.Parent]) {
			r.Of[i] = r.Of[b.Parent]
		}
	}
	free := func(i int) bool { return !fixed[i] && r.Of[i] == "" }
	if !slices.Contains(r.Of, rig2d.RoleHips) {
		if r.Of[0] == "" || (r.Of[0] == rig2d.RoleRoot && !fixed[0]) {
			r.Of[0] = rig2d.RoleHips
		}
	}
	r.inferShape(free)
	for i, role := range r.Of {
		if role == rig2d.RoleNone {
			r.Of[i] = ""
		}
	}
	r.collect()
	return r
}

// inferShape fills in the spine, head and limbs the names left out from the setup pose.
func (r *Roles) inferShape(free func(int) bool) {
	has := func(role string) bool { return slices.Contains(r.Of, role) }
	bones := r.bones
	hips := slices.Index(r.Of, rig2d.RoleHips)
	if hips < 0 {
		return
	}
	// path follows a free chain from i, at each bone into the free child whose subtree reaches farthest from i's head.
	var reach func(i int, from rig2d.Vec) float64
	reach = func(i int, from rig2d.Vec) float64 {
		d := dist(bones[i].Tail, from)
		for _, c := range r.children[i] {
			if free(c) {
				d = max(d, reach(c, from))
			}
		}
		return d
	}
	path := func(i int) []int {
		from := bones[i].Head
		out := []int{i}
		for {
			best, bd := -1, -1.0
			for _, c := range r.children[out[len(out)-1]] {
				if d := reach(c, from); free(c) && d > bd+1e-9 {
					best, bd = c, d
				}
			}
			if best < 0 {
				return out
			}
			out = append(out, best)
		}
	}
	direction := func(p []int) (dx, dy float64) {
		a, b := bones[p[0]].Head, bones[p[len(p)-1]].Tail
		l := max(dist(a, b), 1e-9)
		return (b[0] - a[0]) / l, (b[1] - a[1]) / l
	}
	torso := func(i int) bool {
		switch r.Of[i] {
		case rig2d.RoleHips, rig2d.RoleRoot, rig2d.RoleSpine, rig2d.RoleNeck:
			return true
		}
		return false
	}
	// The spine: the free chain reaching most upward from the hips, or from the hips' own tail when the hips bone itself points up.
	if !has(rig2d.RoleHead) {
		best, by := []int(nil), -0.5
		for _, c := range r.children[hips] {
			if !free(c) {
				continue
			}
			p := path(c)
			if _, dy := direction(p); dy < by {
				best, by = p, dy
			}
		}
		if best != nil {
			for k, b := range best {
				switch {
				case k == len(best)-1:
					r.Of[b] = rig2d.RoleHead
				case k == len(best)-2 && len(best) >= 3 && !has(rig2d.RoleNeck):
					r.Of[b] = rig2d.RoleNeck
				default:
					r.Of[b] = rig2d.RoleSpine
				}
			}
		}
	}
	type cand struct {
		p   []int
		end float64
	}
	var legs, arms []cand
	for i := range bones {
		p := bones[i].Parent
		if p < 0 || !free(i) || !torso(p) {
			continue
		}
		ch := path(i)
		dx, dy := direction(ch)
		fromHips := r.Of[p] == rig2d.RoleHips || r.Of[p] == rig2d.RoleRoot
		switch {
		case dy > 0.5 && fromHips:
			legs = append(legs, cand{ch, bones[ch[len(ch)-1]].Tail[0]})
		case dy > -0.5 && !fromHips:
			arms = append(arms, cand{ch, bones[ch[len(ch)-1]].Tail[0]})
		case math.Abs(dx) >= 0.5 && fromHips && !has(rig2d.RoleTail):
			for _, b := range ch {
				r.Of[b] = rig2d.RoleTail
			}
		}
	}
	assign := func(cs []cand, kind string, names []string) {
		if has("upper_"+kind+"_l") || has("upper_"+kind+"_r") || len(cs) < 2 {
			return
		}
		slices.SortStableFunc(cs, func(a, b cand) int { return cmp.Compare(b.end, a.end) })
		for s, c := range cs[:2] {
			side := [2]string{"_l", "_r"}[s]
			for k, b := range c.p {
				if k < len(names) {
					r.Of[b] = names[k] + side
				}
			}
		}
	}
	assign(legs, "leg", []string{"upper_leg", "lower_leg", "foot", "toe"})
	assign(arms, "arm", []string{"upper_arm", "lower_arm", "hand"})
}

// collect gathers the roles into the body's parts and the chains.
func (r *Roles) collect() {
	first := func(role string) int { return slices.Index(r.Of, role) }
	r.Hips = first(rig2d.RoleHips)
	if r.Hips < 0 {
		r.Hips = 0
	}
	r.Neck, r.Head = first(rig2d.RoleNeck), first(rig2d.RoleHead)
	for i, role := range r.Of {
		if role == rig2d.RoleSpine {
			r.Spine = append(r.Spine, i)
		}
	}
	for s, side := range [2]string{"_l", "_r"} {
		r.Arms[s] = Limb{first("upper_arm" + side), first("lower_arm" + side), first("hand" + side)}
		r.Legs[s] = Limb{first("upper_leg" + side), first("lower_leg" + side), first("foot" + side)}
		r.Toes[s] = first("toe" + side)
	}
	r.hasLegs = r.Legs[0].ok() && r.Legs[1].ok()
	r.hasArms = r.Arms[0].Upper >= 0 || r.Arms[1].Upper >= 0
	for i, role := range r.Of {
		if !slices.Contains(rig2d.ChainRoles, role) {
			continue
		}
		if p := r.bones[i].Parent; p >= 0 && r.Of[p] == role {
			continue
		}
		c := Chain{Role: role, Bones: []int{i}}
		for {
			next := -1
			for _, k := range r.children[c.Bones[len(c.Bones)-1]] {
				if r.Of[k] == role {
					next = k
					break
				}
			}
			if next < 0 {
				break
			}
			c.Bones = append(c.Bones, next)
		}
		r.Chains = append(r.Chains, c)
	}
}

func dist(a, b rig2d.Vec) float64 { return math.Hypot(b[0]-a[0], b[1]-a[1]) }
