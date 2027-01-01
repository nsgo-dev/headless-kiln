package autorig

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairguide"
)

// FitHaired is Fit for a figure whose long hair may hang in locks of its own or as a part named hair (Options.Hair). Such hair hides the neck, the shoulders and the back and passes for a skirt, so the skeleton is fitted to the body without it, the hair follows the head, and Result.LooseHair leaves its chains to the caller, who can lay guides down it. So does hair asked for that hangs short in such locks where no chain of Fit's own fits. A jointed figure keeps the hair among its pieces.
func FitHaired(template string, m Mesh, o Options) (*Result, error) {
	out, err := Fit(template, m, o)
	if err != nil || template != TemplateHumanoid {
		return out, err
	}
	hair := looseHair(m, o.Hair, out.Landmarks)
	if hair == nil {
		return out, nil
	}
	asked := slices.Contains(o.Chains, ChainHair)
	if !hair.Long {
		out.LooseHair = asked && !slices.ContainsFunc(out.Chains, func(c Chain) bool { return c.Kind == ChainHair })
		return out, nil
	}
	o.Chains = slices.DeleteFunc(slices.Clone(o.Chains), func(k string) bool { return k == ChainHair })
	if out.Jointed || len(o.Bind) > 0 {
		if asked {
			if out, err = Fit(template, m, o); err != nil {
				return nil, err
			}
		}
		out.LooseHair = true
		return out, nil
	}
	bare, err := fitWithout(template, m, o, hair.Verts)
	if err != nil || !sameLegs(out, bare, m) {
		// The figure cannot be told without its hair: nothing of it is left to fit, or a long train or a coat then passes for its legs.
		if asked {
			if out, err = Fit(template, m, o); err != nil {
				return nil, err
			}
		}
		bare = out
	} else if h := looseHair(m, o.Hair, bare.Landmarks); h == nil || !h.Long {
		// Hair that passed for long only because it hid where the head begins, such as a bob.
		return out, nil
	}
	bare.LooseHair = true
	return bare, nil
}

// sameLegs reports whether two fits of m put the hips and the legs at the same heights, which hair on the head has no part in.
func sameLegs(a, b *Result, m Mesh) bool {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range m.Positions {
		lo, hi = min(lo, p[1]), max(hi, p[1])
	}
	at := map[string]float64{}
	for _, l := range a.Landmarks {
		at[l.Name] = l.Pos[1]
	}
	for _, l := range b.Landmarks {
		switch l.Name {
		case "hips", "knee.L", "knee.R", "ankle.L", "ankle.R":
			if math.Abs(l.Pos[1]-at[l.Name]) > 0.05*(hi-lo) {
				return false
			}
		}
	}
	return true
}

// looseHair is the hair of m that guides can be laid down, nil when there is none; named marks its vertices on parts named hair.
func looseHair(m Mesh, named []bool, marks []Landmark) *hairguide.Hair {
	h := hairguide.Mesh{Pos: make([]hairguide.Vec, len(m.Positions)), Tris: m.Triangles, Named: named}
	sk := hairguide.Skull{Ground: math.Inf(1)}
	for v, p := range m.Positions {
		h.Pos[v] = p
		sk.Ground = min(sk.Ground, p[1])
	}
	for _, l := range marks {
		switch l.Name {
		case "head":
			sk.Pivot = l.Pos
		case "headTop":
			sk.Top = l.Pos[1]
		case "hips":
			sk.Hips = l.Pos[1]
		}
	}
	return hairguide.Find(h, sk)
}

// fitWithout fits m without the vertices hair, in rising order, which follow the head alone.
func fitWithout(template string, m Mesh, o Options, hair []int32) (*Result, error) {
	bare := Mesh{}
	at := make([]int32, len(m.Positions))
	mark := func(all []bool) []bool {
		if all == nil {
			return nil
		}
		var out []bool
		for v, i := range at {
			if i >= 0 {
				out = append(out, all[v])
			}
		}
		return out
	}
	for v, p := range m.Positions {
		if len(hair) > 0 && int(hair[0]) == v {
			hair, at[v] = hair[1:], -1
			continue
		}
		at[v] = int32(len(bare.Positions))
		bare.Positions = append(bare.Positions, p)
	}
	for _, t := range m.Triangles {
		if a, b, c := at[t[0]], at[t[1]], at[t[2]]; a >= 0 && b >= 0 && c >= 0 {
			bare.Triangles = append(bare.Triangles, [3]int32{a, b, c})
		}
	}
	o.Skin, o.Hair = mark(o.Skin), nil
	// The names keep to the vertices they had; next is how many of those before each vertex are left.
	next := make([]int, len(at)+1)
	for v, i := range at {
		next[v+1] = next[v]
		if i >= 0 {
			next[v+1]++
		}
	}
	names := slices.Clone(o.Names)
	for i := range names {
		if names[i].Box == nil {
			names[i].From, names[i].To = next[names[i].From], next[names[i].To]
		}
	}
	o.Names = names
	out, err := Fit(template, bare, o)
	if err != nil {
		return nil, err
	}
	head := slices.IndexFunc(out.Bones, func(b Bone) bool { return b.Name == "Head" })
	infl := make([]Influence, len(at))
	for v, i := range at {
		if i >= 0 {
			infl[v] = out.Influences[i]
		} else {
			infl[v] = Influence{Joints: [4]uint16{uint16(head)}, Weights: [4]float32{1}}
		}
	}
	out.Influences = infl
	back := make([]int32, 0, len(bare.Positions))
	for v, i := range at {
		if i >= 0 {
			back = append(back, int32(v))
		}
	}
	for i := range out.Pieces {
		for k, v := range out.Pieces[i].Vertices {
			out.Pieces[i].Vertices[k] = back[v]
		}
	}
	return out, nil
}
