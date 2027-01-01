package clitexpack

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// reviewBone is a joint of a model's skeleton as it stands, for -at: its name, its role in a human skeleton when it has one, and the boxes around the joint and around the bone from it to the next ones.
type reviewBone struct {
	name, role  string
	joint, bone math3d.AABB
}

// bodyWords are the everyday names of places on a body: the role whose bone it is, or at whose joint it lies.
var bodyWords = map[string]struct {
	role  string
	joint bool
}{
	"knee": {"LowerLeg", true}, "elbow": {"LowerArm", true}, "ankle": {"Foot", true}, "wrist": {"Hand", true}, "shoulder": {"UpperArm", true}, "hip": {"UpperLeg", true},
	"thigh": {"UpperLeg", false}, "shin": {"LowerLeg", false}, "calf": {"LowerLeg", false}, "foot": {"Foot", false}, "hand": {"Hand", false}, "forearm": {"LowerArm", false}, "head": {"Head", false}, "neck": {"Neck", false}, "chest": {"Chest", false}, "waist": {"Spine", true},
}

// bonesOf are the joints of the skins of b.
func bonesOf(b *scenemodel.Built) []reviewBone {
	var joints []*scene3d.Node
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		for _, j := range d.Skin.Joints {
			if j != nil && !slices.Contains(joints, j) {
				joints = append(joints, j)
			}
		}
	}
	if len(joints) == 0 {
		return nil
	}
	names := make([]string, len(joints))
	for i, j := range joints {
		names[i] = j.Name
	}
	roles := map[string]string{}
	guess, _ := anim3d.GuessBoneMap(names)
	for role, bone := range guess.Bones {
		roles[bone] = role
	}
	at := func(n *scene3d.Node) math3d.Vec3 { return n.WorldMatrix().TransformPoint(math3d.Vec3{}) }
	around := func(r float32, ps ...math3d.Vec3) math3d.AABB {
		box := math3d.AABBEmpty()
		for _, p := range ps {
			box = box.ExpandPoint(p)
		}
		out := math3d.Vec3{X: r, Y: r, Z: r}
		return math3d.AABB{Min: box.Min.Sub(out), Max: box.Max.Add(out)}
	}
	// Flesh is at least how far around a bone its part of the body reaches, which a short one such as that of a foot in a boot does not tell.
	all := math3d.AABBEmpty()
	for _, j := range joints {
		all = all.ExpandPoint(at(j))
	}
	flesh := func(role string) float32 {
		role = strings.TrimPrefix(strings.TrimPrefix(role, "Left"), "Right")
		for _, w := range bodyWords {
			if w.role == role {
				return 0.06 * all.Size().Len()
			}
		}
		return 0
	}
	out := make([]reviewBone, len(joints))
	for i, j := range joints {
		p := at(j)
		ends := []math3d.Vec3{p}
		length, above := float32(0), float32(0)
		for _, c := range j.Children() {
			if slices.Contains(joints, c) {
				ends = append(ends, at(c))
				length = max(length, at(c).Sub(p).Len())
			}
		}
		if up := j.Parent(); up != nil && slices.Contains(joints, up) {
			if along := p.Sub(at(up)); len(ends) == 1 {
				// The last bone of a chain has no end of its own.
				ends = append(ends, p.Add(along.Scale(0.5)))
				above = along.Len()
			} else {
				above = along.Len()
			}
		}
		size := max(length, above/2)
		role := roles[j.Name]
		least := flesh(role)
		out[i] = reviewBone{name: j.Name, role: role, joint: around(max(0.45*max(length, above), least), p), bone: around(max(0.25*size, least), ends...)}
	}
	return out
}

// boneBox is the box around the bones called name, or around the places of a body that it names, such as knee or left elbow: both sides without one.
func boneBox(bones []reviewBone, name string) (math3d.AABB, bool) {
	name = strings.ToLower(name)
	box := math3d.AABBEmpty()
	for _, b := range bones {
		if strings.ToLower(b.name) == name || strings.ToLower(b.role) == name {
			box = box.Union(b.bone)
		}
	}
	if !box.Empty() {
		return box, true
	}
	side, word := "", strings.NewReplacer("_", " ", ".", " ", "-", " ").Replace(name)
	if first, rest, ok := strings.Cut(word, " "); ok && (first == "left" || first == "right") {
		side, word = first, rest
	}
	if word = strings.TrimSuffix(strings.TrimSpace(word), "s"); word == "feet" {
		word = "foot"
	}
	if place, ok := bodyWords[word]; ok {
		for _, b := range bones {
			role := strings.ToLower(b.role)
			of, sided := "", false
			for _, s := range []string{"left", "right"} {
				if r, ok := strings.CutPrefix(role, s); ok {
					of, role, sided = s, r, true
				}
			}
			if role != strings.ToLower(place.role) || side != "" && sided && of != side {
				continue
			}
			if place.joint {
				box = box.Union(b.joint)
			} else {
				box = box.Union(b.bone)
			}
		}
	}
	if box.Empty() {
		for _, b := range bones {
			if strings.Contains(strings.ToLower(b.name), name) {
				box = box.Union(b.bone)
			}
		}
	}
	return box, !box.Empty()
}
