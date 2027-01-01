package hairguide

import (
	"math"
	"slices"
)

// Capsule is a part of the body the hair stays out of, from A to B at rest and Radius thick, on the joint of the humanoid role Bone.
type Capsule struct {
	Bone   string
	A, B   Vec
	Radius float64
}

// Body is what Capsules fits capsules to: where the joint of each humanoid role is and the skin, or the clothes, that follow each, without the hair.
type Body struct {
	Joints map[string]Vec
	Skin   map[string][]Vec
}

// torso are the roles of the joints that carry the trunk, lowest first, and around those whose skin is the trunk's too.
var (
	torso  = []string{"Hips", "Spine", "Chest", "UpperChest"}
	around = []string{"Hips", "Spine", "Chest", "UpperChest", "LeftShoulder", "RightShoulder"}
)

// Capsules fits capsules to the body down to the height low: across the trunk, every 7 cm from the shoulders down, each as deep as the trunk is there, so the hair slides over a flat back and round the shoulders; along the neck and the arms; and a ball in the skull. None reaches a guide's line at rest, but for an arm's, which hangs elsewhere in a clip than in the pose the figure was made in.
func Capsules(b Body, sk Skull, guides []Guide, low float64) []Capsule {
	scale := sk.scale()
	var out []Capsule
	var trunk []Vec
	for _, r := range around {
		trunk = append(trunk, b.Skin[r]...)
	}
	l, okL := b.Joints["LeftUpperArm"]
	r, okR := b.Joints["RightUpperArm"]
	if okL && okR {
		high, step, mid := (l[1]+r[1])/2, 0.07*scale, (l[0]+r[0])/2
		for y := high; y > low-0.04*scale; y -= step {
			var wide []float64
			var at []Vec
			for _, p := range trunk {
				if math.Abs(p[1]-y) < step/2 {
					at = append(at, p)
					wide = append(wide, math.Abs(p[0]-mid))
				}
			}
			bone := ""
			for _, t := range torso {
				if p, ok := b.Joints[t]; ok && (bone == "" || p[1] <= y+0.02*scale) {
					bone = t
				}
			}
			if len(at) < 12 || bone == "" {
				continue
			}
			w := percentile(wide, nil, 0.92)
			var deep []float64
			for i, p := range at {
				if wide[i] < 0.6*w {
					deep = append(deep, p[2])
				}
			}
			z0, z1 := percentile(deep, nil, 0.04), percentile(deep, nil, 0.96)
			rad := (z1 - z0) / 2
			if rad <= 0 {
				continue
			}
			e := max(0, w-rad)
			out = append(out, Capsule{Bone: bone, A: Vec{mid - e, y, (z0 + z1) / 2}, B: Vec{mid + e, y, (z0 + z1) / 2}, Radius: rad})
		}
	}
	along := func(bone, to string, q float64) {
		a, ok1 := b.Joints[bone]
		c, ok2 := b.Joints[to]
		if !ok1 || !ok2 || len(b.Skin[bone]) < 8 {
			return
		}
		var d []float64
		for _, p := range b.Skin[bone] {
			d = append(d, p.sub(closest(a, c, p)).len())
		}
		out = append(out, Capsule{Bone: bone, A: a, B: c, Radius: percentile(d, nil, q)})
	}
	along("Neck", "Head", 0.5)
	for _, side := range []string{"Left", "Right"} {
		along(side+"UpperArm", side+"LowerArm", 0.6)
		along(side+"LowerArm", side+"Hand", 0.6)
	}
	var lo, hi Vec
	n := 0
	for _, p := range b.Skin["Head"] {
		if p[1] < sk.Pivot[1]+0.1*sk.length() {
			continue
		}
		if n == 0 {
			lo, hi = p, p
		}
		for i := range p {
			lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
		}
		n++
	}
	if n >= 8 {
		c := lo.add(hi).scale(0.5)
		var d []float64
		for _, p := range b.Skin["Head"] {
			if p[1] >= sk.Pivot[1]+0.1*sk.length() {
				d = append(d, p.sub(c).len())
			}
		}
		out = append(out, Capsule{Bone: "Head", A: c, B: c, Radius: percentile(d, nil, 0.25)})
	}
	return shrink(out, guides, scale)
}

// shrink draws each capsule in until it clears the guides at rest by 2 mm, an arm's by no more than a third, and leaves out one of which too little stays.
func shrink(caps []Capsule, guides []Guide, scale float64) []Capsule {
	var out []Capsule
	for _, c := range caps {
		full := c.Radius
		for _, g := range guides {
			for k := 1; k+1 < len(g.Points); k++ {
				v, _ := apart(g.Points[k], g.Points[k+1], c.A, c.B)
				c.Radius = min(c.Radius, v.len()-0.002*scale)
			}
		}
		if limb(c.Bone) {
			c.Radius = max(c.Radius, 0.65*full)
		}
		if full > 0 && c.Radius > 0.4*full {
			out = append(out, c)
		}
	}
	return out
}

// limb reports whether bone is an arm's, which a clip moves off the place it has at rest.
func limb(bone string) bool {
	return slices.Contains([]string{"LeftUpperArm", "LeftLowerArm", "RightUpperArm", "RightLowerArm"}, bone)
}
