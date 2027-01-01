package animbvh

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// rigchkStray is how far a vertex's weights may differ from its piece's mean before the vertex counts as bending the piece, and rigchkStrayShare the share of a piece's vertices that may.
	rigchkStray      = 0.1
	rigchkStrayShare = 0.02
	// rigchkForeign is the share of a piece that runs across joints its bones may leave to limbs it does not reach, as a leg in one tube leaves some to the foot.
	rigchkForeign = 0.2
	// rigchkCrossShare is the share a vertex on one limb may hold of another, and rigchkCrossed the share of the vertices that may hold more.
	rigchkCrossShare = 0.1
	rigchkCrossed    = 0.0005
	// rigchkMaxPieces caps the pieces a report lists, those that stretch most, besides those that bend.
	rigchkMaxPieces = 60
)

// RigCheckPiece is one connected solid of the skinned mesh: which bones it follows, and how much it stretches when every joint turns through its normal range.
type RigCheckPiece struct {
	Piece    int        `json:"piece"`
	Vertices int        `json:"vertices"`
	Center   [3]float64 `json:"center"`
	// Bones are each bone's share of the piece's weight.
	Bones map[string]float64 `json:"bones"`
	// Expected are the bones a piece that bends should follow by its shape.
	Expected []string `json:"expected,omitempty"`
	// Stretch is how much its edges grow or shrink as one joint turns, as a share of their length, the hundredth of them that stretches most left out, and StretchJoint the joint that does it.
	Stretch      float64 `json:"stretch"`
	StretchJoint string  `json:"stretchJoint,omitempty"`
	// Bends reports a solid piece whose weights make it bend, or follow a limb it does not reach.
	Bends bool `json:"bends,omitempty"`
}

// rigchkSkinMesh is every primitive of one skin as one mesh in its bind pose.
type rigchkSkinMesh struct {
	mesh  autorig.Mesh
	infl  []autorig.Influence
	bones []autorig.Bone
	// body is each bone itself, or for one of the face, the hair or a skirt the bone of the body it hangs from: an eyebrow that moves on a solid head does not bend the head.
	body []int
}

// rigchkPieces bends the skinned meshes and reports the solids they are made of: solid pieces of a jointed figure that bend, and limbs that follow another limb they only lie close to.
func rigchkPieces(parsed *rigchkParsed, rep *RigCheckReport, addIssue func(sev RigCheckSeverity, code, msg string, count int)) {
	count, bent, crossed, stretch := 0, 0, 0, 0.0
	var worst []string
	crossAt := ""
	for s := range parsed.doc.Skins {
		sm, ok := rigchkGather(parsed, s)
		if !ok {
			continue
		}
		pieces, jointed := autorig.Pieces(sm.mesh, sm.bones)
		rep.Jointed = rep.Jointed || jointed
		count += len(pieces)
		bends := rigchkBends(sm)
		for i := range pieces {
			p := rigchkPiece(sm, bends, &pieces[i], jointed)
			p.Piece = i + 1
			stretch = math.Max(stretch, p.Stretch)
			if len(p.Bones) == 1 && p.Stretch == 0 {
				rep.RigidPieces++
			}
			if p.Bends {
				bent++
				for _, b := range pieces[i].Bones {
					p.Expected = append(p.Expected, sm.bones[b].Name)
				}
				if len(worst) < 6 {
					names := slices.SortedFunc(maps.Keys(p.Bones), func(a, b string) int {
						return cmp.Or(cmp.Compare(p.Bones[b], p.Bones[a]), strings.Compare(a, b))
					})
					var bs []string
					for _, b := range names {
						bs = append(bs, fmt.Sprintf("%s %.0f%%", b, 100*p.Bones[b]))
					}
					worst = append(worst, fmt.Sprintf("piece %d (%d vertices at %.2f,%.2f,%.2f) belongs to %s and follows %s", p.Piece, p.Vertices, pieces[i].Center[0], pieces[i].Center[1], pieces[i].Center[2], strings.Join(p.Expected, "+"), strings.Join(bs[:min(len(bs), 4)], ", ")))
				}
			}
			rep.Pieces = append(rep.Pieces, p)
		}
		if vs := autorig.Crossed(sm.mesh, sm.bones, sm.infl, rigchkCrossShare); len(vs) > max(3, int(rigchkCrossed*float64(len(sm.infl)))) {
			crossed += len(vs)
			if crossAt == "" {
				v := vs[len(vs)/2]
				var bs []string
				for k, w := range sm.infl[v].Weights {
					if w > 0.05 {
						bs = append(bs, fmt.Sprintf("%s %.0f%%", sm.bones[sm.infl[v].Joints[k]].Name, 100*w))
					}
				}
				p := sm.mesh.Positions[v]
				crossAt = fmt.Sprintf("the vertex at %.2f,%.2f,%.2f follows %s", p[0], p[1], p[2], strings.Join(bs, ", "))
			}
		}
	}
	if len(rep.Pieces) > rigchkMaxPieces {
		// The ones that stretch most, in the pieces' order.
		by := slices.Clone(rep.Pieces)
		slices.SortStableFunc(by, func(a, b RigCheckPiece) int { return cmp.Compare(b.Stretch, a.Stretch) })
		least := by[rigchkMaxPieces-1].Stretch
		n := 0
		rep.Pieces = slices.DeleteFunc(rep.Pieces, func(p RigCheckPiece) bool {
			if !p.Bends && (p.Stretch < least || n >= rigchkMaxPieces) {
				return true
			}
			n++
			return false
		})
	}
	rep.PieceCount, rep.MaxStretch = count, animcore.Round4(stretch)
	addIssue(RigCheckError, "solid_piece_bends", fmt.Sprintf("%d solid piece(s) of a jointed figure bend or follow a limb they do not reach: %s", bent, strings.Join(worst, "; ")), bent)
	addIssue(RigCheckError, "crossed_limb_weight", fmt.Sprintf("%d vertex/vertices on one limb follow another limb that only lies close to it, so one drags the other along: %s", crossed, crossAt), crossed)
}

// rigchkGather collects the primitives skin s moves, its joints as bones and the weights in the bones' order; joints no weight reaches, and none below them does, are left out.
func rigchkGather(parsed *rigchkParsed, s int) (rigchkSkinMesh, bool) {
	doc := &parsed.doc
	sk := doc.Skins[s]
	var sm rigchkSkinMesh
	if len(sk.Joints) == 0 || len(sk.Joints) > math.MaxUint16 {
		return sm, false
	}
	var joints [][4]uint32
	seen := map[[2]int]bool{}
	for _, n := range doc.Nodes {
		if n.Mesh == nil || n.Skin == nil || *n.Skin != s || *n.Mesh < 0 || *n.Mesh >= len(doc.Meshes) {
			continue
		}
		for pi, prim := range doc.Meshes[*n.Mesh].Primitives {
			if seen[[2]int{*n.Mesh, pi}] || prim.Mode != nil && *prim.Mode != 4 {
				continue
			}
			seen[[2]int{*n.Mesh, pi}] = true
			pa, okP := prim.Attributes["POSITION"]
			ja, okJ := prim.Attributes["JOINTS_0"]
			wa, okW := prim.Attributes["WEIGHTS_0"]
			if !okP || !okJ || !okW {
				continue
			}
			pos, ok1 := rigchkReadVec3Accessor(parsed, pa)
			js, ok2 := rigchkReadJointsAccessor(parsed, ja)
			ws, ok3 := rigchkReadWeightsAccessor(parsed, wa)
			if !ok1 || !ok2 || !ok3 || len(js) != len(pos) || len(ws) != len(pos) {
				continue
			}
			at := int32(len(sm.mesh.Positions))
			var idx []int32
			if prim.Indices != nil {
				var ok bool
				if idx, ok = rigchkReadIndexAccessor(parsed, *prim.Indices); !ok {
					continue
				}
			} else {
				for v := range pos {
					idx = append(idx, int32(v))
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				a, b, c := idx[t], idx[t+1], idx[t+2]
				// An index above half the range of 32 bits comes out negative.
				if min(a, b, c) >= 0 && int(max(a, b, c)) < len(pos) {
					sm.mesh.Triangles = append(sm.mesh.Triangles, [3]int32{at + a, at + b, at + c})
				}
			}
			sm.mesh.Positions = append(sm.mesh.Positions, pos...)
			joints = append(joints, js...)
			for _, w := range ws {
				var in autorig.Influence
				for k := range 4 {
					in.Weights[k] = float32(w[k])
				}
				sm.infl = append(sm.infl, in)
			}
		}
	}
	if len(sm.mesh.Triangles) == 0 {
		return sm, false
	}
	// Broken weights are reported on their own, and say nothing about how the mesh bends.
	reach := make([]float64, len(sk.Joints))
	for v, in := range sm.infl {
		sum := 0.0
		for k := range 4 {
			w := float64(in.Weights[k])
			if math.IsNaN(w) || math.IsInf(w, 0) || w < -1e-6 || int(joints[v][k]) >= len(sk.Joints) {
				return sm, false
			}
			sum += w
			reach[joints[v][k]] = math.Max(reach[joints[v][k]], w)
		}
		if math.Abs(sum-1) > 0.01 {
			return sm, false
		}
	}
	for _, p := range sm.mesh.Positions {
		if s := p[0] + p[1] + p[2]; math.IsNaN(s) || math.IsInf(s, 0) {
			return sm, false
		}
	}

	parentNode := map[int]int{}
	for i, n := range doc.Nodes {
		for _, c := range n.Children {
			parentNode[c] = i
		}
	}
	jointOf := map[int]int{}
	for j, n := range sk.Joints {
		if n < 0 || n >= len(doc.Nodes) {
			return sm, false
		}
		jointOf[n] = j
	}
	parent := make([]int, len(sk.Joints))
	for j, n := range sk.Joints {
		parent[j] = -1
		for up, steps := n, 0; steps <= len(doc.Nodes); steps++ {
			var ok bool
			if up, ok = parentNode[up]; !ok {
				break
			}
			if p, ok := jointOf[up]; ok && p != j {
				parent[j] = p
				break
			}
		}
	}
	heads := make([][3]float64, len(sk.Joints))
	if sk.InverseBindMatrices != nil {
		ibms, ok := rigchkReadMat4Accessor(parsed, *sk.InverseBindMatrices)
		if !ok || len(ibms) < len(sk.Joints) {
			return sm, false
		}
		for j := range sk.Joints {
			var m math3d.Mat4
			for k := range 16 {
				m[k] = float32(ibms[j][k])
			}
			inv, ok := m.Inverse()
			if !ok {
				return sm, false
			}
			heads[j] = [3]float64{float64(inv[12]), float64(inv[13]), float64(inv[14])}
		}
	}
	// Parents first, leaving out the joints that move nothing.
	keep := make([]bool, len(sk.Joints))
	for j := range sk.Joints {
		if reach[j] > 0 {
			for up, steps := j, 0; up >= 0 && steps <= len(sk.Joints); up, steps = parent[up], steps+1 {
				keep[up] = true
			}
		}
	}
	index := make([]int, len(sk.Joints))
	done := make([]bool, len(sk.Joints))
	for more := true; more; {
		more = false
		for j, n := range sk.Joints {
			if !keep[j] || done[j] || parent[j] >= 0 && !done[parent[j]] {
				continue
			}
			index[j], done[j], more = len(sm.bones), true, true
			up := -1
			if parent[j] >= 0 {
				up = index[parent[j]]
			}
			sm.bones = append(sm.bones, autorig.Bone{Name: doc.Nodes[n].Name, Parent: up, Head: heads[j]})
		}
	}
	for v := range sm.infl {
		for k := range 4 {
			if sm.infl[v].Weights[k] > 0 {
				if !done[joints[v][k]] {
					return sm, false
				}
				sm.infl[v].Joints[k] = uint16(index[joints[v][k]])
			}
		}
	}
	rigchkTails(&sm)
	sm.body = make([]int, len(sm.bones))
	for b, bn := range sm.bones {
		if sm.body[b] = b; bn.Parent >= 0 && autorig.SoftBone(bn.Name) {
			sm.body[b] = sm.body[bn.Parent]
		}
	}
	return sm, true
}

// rigchkTails ends each bone at the joint its limb goes on to, the one straightest on of several, and a last bone where the vertices it holds do.
func rigchkTails(sm *rigchkSkinMesh) {
	kids := make([][]int, len(sm.bones))
	for b, bn := range sm.bones {
		if bn.Parent >= 0 {
			kids[bn.Parent] = append(kids[bn.Parent], b)
		}
	}
	far := make([]float64, len(sm.bones))
	dir := make([][3]float64, len(sm.bones))
	sided := func(name string) bool {
		_, side := rigchkSlot(name)
		return side
	}
	for b := range sm.bones {
		bn := &sm.bones[b]
		best, bd := -1, math.Inf(1)
		for _, c := range kids[b] {
			d := rigchkSub(sm.bones[c].Head, bn.Head)
			l := math.Sqrt(rigchkDot(d, d))
			if l < 1e-6 {
				continue
			}
			// The spine goes on to the spine, not to a leg.
			score := 0.0
			if sided(sm.bones[c].Name) && !sided(bn.Name) {
				score = 10
			}
			if bn.Parent >= 0 {
				u := dir[bn.Parent]
				score -= rigchkDot(d, u) / l
			}
			if score < bd {
				best, bd = c, score
			}
		}
		if best >= 0 {
			bn.Tail = sm.bones[best].Head
			d := rigchkSub(bn.Tail, bn.Head)
			l := math.Sqrt(rigchkDot(d, d))
			dir[b] = [3]float64{d[0] / l, d[1] / l, d[2] / l}
		} else {
			dir[b] = [3]float64{0, 1, 0}
			if bn.Parent >= 0 {
				dir[b] = dir[bn.Parent]
			}
			// A last bone points at the middle of what it moves.
			var sum [3]float64
			n := 0.0
			for v, in := range sm.infl {
				for k := range 4 {
					if in.Weights[k] > 0.5 && int(in.Joints[k]) == b {
						d := rigchkSub(sm.mesh.Positions[v], bn.Head)
						for a := range 3 {
							sum[a] += d[a]
						}
						n++
					}
				}
			}
			if l := math.Sqrt(rigchkDot(sum, sum)); n > 0 && l > 1e-9 {
				dir[b] = [3]float64{sum[0] / l, sum[1] / l, sum[2] / l}
			}
			far[b] = -1
		}
	}
	for v, in := range sm.infl {
		for k := range 4 {
			if b := int(in.Joints[k]); in.Weights[k] > 0.5 && far[b] != 0 {
				far[b] = math.Max(far[b], rigchkDot(rigchkSub(sm.mesh.Positions[v], sm.bones[b].Head), dir[b]))
			}
		}
	}
	for b := range sm.bones {
		bn := &sm.bones[b]
		if far[b] == 0 {
			continue
		}
		l := far[b]
		if !(l > 1e-6) {
			l = 1e-3
			if bn.Parent >= 0 {
				d := rigchkSub(sm.bones[bn.Parent].Tail, sm.bones[bn.Parent].Head)
				l = math.Max(l, 0.5*math.Sqrt(rigchkDot(d, d)))
			}
		}
		for a := range 3 {
			bn.Tail[a] = bn.Head[a] + l*dir[b][a]
		}
	}
}

// rigchkBend is one joint turned through its normal range: the bones that turn with it and the two turns, less the identity, tried about axes across the bone.
type rigchkBend struct {
	name  string
	at    [3]float64
	moves []bool
	turn  [2][3][3]float64
}

// rigchkBends turns every joint but the roots.
func rigchkBends(sm rigchkSkinMesh) []rigchkBend {
	var out []rigchkBend
	for b, bn := range sm.bones {
		if bn.Parent < 0 {
			continue
		}
		bd := rigchkBend{name: bn.Name, at: bn.Head, moves: make([]bool, len(sm.bones))}
		for c := range sm.bones {
			// Parents come before their children.
			bd.moves[c] = c == b || sm.bones[c].Parent >= 0 && bd.moves[sm.bones[c].Parent]
		}
		d := rigchkSub(bn.Tail, bn.Head)
		u := rigchkCross(d, [3]float64{1, 0, 0})
		if math.Abs(d[0]) > 0.8*math.Sqrt(rigchkDot(d, d)) {
			u = rigchkCross(d, [3]float64{0, 0, 1})
		}
		angle := rigchkRange(bn.Name) * math.Pi / 180
		for k, axis := range [2][3]float64{u, rigchkCross(d, u)} {
			bd.turn[k] = rigchkTurnLess(axis, angle)
		}
		out = append(out, bd)
	}
	return out
}

// rigchkSlot is what animcore calls the bone name without its side, and whether it has one.
func rigchkSlot(name string) (string, bool) {
	slot := animcore.ClassifyTokens(animcore.TokenizeBoneName(name))
	part := strings.TrimSuffix(strings.TrimSuffix(slot, "_l"), "_r")
	return part, part != slot
}

// rigchkRange is how far a joint normally turns, in degrees.
func rigchkRange(name string) float64 {
	switch slot, _ := rigchkSlot(name); slot {
	case "lower_arm", "lower_leg":
		return 100
	case "upper_arm", "upper_leg":
		return 70
	case "hand":
		return 50
	case "head", "neck", "foot":
		return 35
	case "spine", "chest", "upper_chest", "shoulder":
		return 20
	}
	return 45
}

// rigchkPiece measures one piece: its bones' shares, the stretch of its edges as each joint turns, and for a piece of a jointed figure whether it stays solid.
func rigchkPiece(sm rigchkSkinMesh, bends []rigchkBend, p *autorig.Piece, jointed bool) RigCheckPiece {
	out := RigCheckPiece{Vertices: len(p.Vertices), Bones: map[string]float64{}}
	for a := range 3 {
		out.Center[a] = animcore.Round4(p.Center[a])
	}
	share := make([]float64, len(sm.bones))
	for _, v := range p.Vertices {
		in := sm.infl[v]
		for k := range 4 {
			share[in.Joints[k]] += float64(in.Weights[k]) / float64(len(p.Vertices))
		}
	}
	for b, s := range share {
		if s >= 0.005 {
			out.Bones[sm.bones[b].Name] = math.Round(s*1000) / 1000
		}
	}

	size := rigchkSub(p.Max, p.Min)
	short := 1e-4 * math.Sqrt(rigchkDot(size, size))
	type stretched struct {
		by    float64
		joint int
	}
	tris := p.Triangles(sm.mesh)
	edges := make([]stretched, 3*len(tris))
	var verts []int32
	for _, t := range tris {
		verts = append(verts, t[:]...)
	}
	slices.Sort(verts)
	verts = slices.Compact(verts)
	w := map[int32]float64{}
	for i := range bends {
		bd := &bends[i]
		some := false
		for b, s := range share {
			some = some || bd.moves[b] && s > 0
		}
		if !some {
			continue
		}
		// A vertex two pieces share by its number counts on both.
		for _, v := range verts {
			in, x := sm.infl[v], 0.0
			for k := range 4 {
				if bd.moves[in.Joints[k]] {
					x += float64(in.Weights[k])
				}
			}
			w[v] = x
		}
		for ti, t := range tris {
			for e := range 3 {
				a, b := t[e], t[(e+1)%3]
				wa, wb := w[a], w[b]
				if math.Abs(wa-wb) < 1e-3 {
					continue
				}
				pa, pb := sm.mesh.Positions[a], sm.mesh.Positions[b]
				d := rigchkSub(pb, pa)
				l := math.Sqrt(rigchkDot(d, d))
				if l < short {
					continue
				}
				ra, rb := rigchkSub(pa, bd.at), rigchkSub(pb, bd.at)
				for _, m := range bd.turn {
					ma, mb := rigchkApply(m, ra), rigchkApply(m, rb)
					var q [3]float64
					for c := range 3 {
						q[c] = d[c] + wb*mb[c] - wa*ma[c]
					}
					if s := math.Abs(math.Sqrt(rigchkDot(q, q))/l - 1); s > edges[3*ti+e].by {
						edges[3*ti+e] = stretched{s, i}
					}
				}
			}
		}
	}
	if len(edges) > 0 {
		slices.SortFunc(edges, func(a, b stretched) int { return cmp.Or(cmp.Compare(b.by, a.by), cmp.Compare(a.joint, b.joint)) })
		if most := edges[len(edges)/100]; most.by >= 0.0005 {
			out.Stretch, out.StretchJoint = math.Round(most.by*1000)/1000, bends[most.joint].name
		}
	}
	if !jointed || len(p.Bones) == 0 {
		return out
	}
	expected := map[int]bool{}
	for _, b := range p.Bones {
		expected[b] = true
	}
	if len(p.Bones) == 1 {
		body := make([]float64, len(share))
		for b, s := range share {
			body[sm.body[b]] += s
		}
		stray := 0
		for _, v := range p.Vertices {
			off := 0.0
			for b, s := range body {
				x := 0.0
				for k := range 4 {
					if sm.body[sm.infl[v].Joints[k]] == b {
						x += float64(sm.infl[v].Weights[k])
					}
				}
				off += math.Abs(x-s) / 2
			}
			if off > rigchkStray {
				stray++
			}
		}
		out.Bends = float64(stray) > rigchkStrayShare*float64(len(p.Vertices))
		return out
	}
	foreign := 0.0
	for b, s := range share {
		if !expected[b] && autorig.LimbBone(sm.bones[b].Name) {
			foreign += s
		}
	}
	out.Bends = foreign > rigchkForeign
	return out
}

func rigchkSub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func rigchkDot(a, b [3]float64) float64 {
	return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2])
}

func rigchkCross(a, b [3]float64) [3]float64 {
	return [3]float64{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}

// rigchkTurnLess is the turn by angle about axis, less the identity.
func rigchkTurnLess(axis [3]float64, angle float64) [3][3]float64 {
	l := math.Sqrt(rigchkDot(axis, axis))
	if l == 0 {
		return [3][3]float64{}
	}
	x, y, z := axis[0]/l, axis[1]/l, axis[2]/l
	s, c := math.Sincos(angle)
	t := 1 - c
	return [3][3]float64{
		{t*x*x + c - 1, t*x*y - s*z, t*x*z + s*y},
		{t*x*y + s*z, t*y*y + c - 1, t*y*z - s*x},
		{t*x*z - s*y, t*y*z + s*x, t*z*z + c - 1},
	}
}

func rigchkApply(m [3][3]float64, p [3]float64) [3]float64 {
	return [3]float64{rigchkDot(m[0], p), rigchkDot(m[1], p), rigchkDot(m[2], p)}
}

func rigchkReadVec3Accessor(parsed *rigchkParsed, accIdx int) ([][3]float64, bool) {
	if accIdx < 0 || accIdx >= len(parsed.doc.Accessors) {
		return nil, false
	}
	acc := parsed.doc.Accessors[accIdx]
	if acc.Type != "VEC3" || acc.ComponentType != rigchkCompFloat {
		return nil, false
	}
	buf, off, stride, count, ok := rigchkAccessorSlice(parsed, accIdx, 12)
	if !ok {
		return nil, false
	}
	out := make([][3]float64, count)
	for i := range out {
		for k := range 3 {
			out[i][k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[off+i*stride+4*k:])))
		}
	}
	return out, true
}

func rigchkReadIndexAccessor(parsed *rigchkParsed, accIdx int) ([]int32, bool) {
	if accIdx < 0 || accIdx >= len(parsed.doc.Accessors) {
		return nil, false
	}
	size := map[int]int{rigchkCompUByte: 1, rigchkCompUShort: 2, rigchkCompUInt: 4}[parsed.doc.Accessors[accIdx].ComponentType]
	if size == 0 {
		return nil, false
	}
	buf, off, stride, count, ok := rigchkAccessorSlice(parsed, accIdx, size)
	if !ok {
		return nil, false
	}
	out := make([]int32, count)
	for i := range out {
		b := buf[off+i*stride:]
		switch size {
		case 1:
			out[i] = int32(b[0])
		case 2:
			out[i] = int32(binary.LittleEndian.Uint16(b))
		default:
			out[i] = int32(binary.LittleEndian.Uint32(b))
		}
	}
	return out, true
}

// rigchkRoles are kiln rig's names for the bones every humanoid has, by what animcore calls them.
var rigchkRoles = map[string]string{
	"hips": "Hips", "spine": "Spine", "chest": "Chest", "neck": "Neck", "head": "Head",
	"shoulder_l": "LeftShoulder", "upper_arm_l": "LeftUpperArm", "lower_arm_l": "LeftLowerArm", "hand_l": "LeftHand",
	"shoulder_r": "RightShoulder", "upper_arm_r": "RightUpperArm", "lower_arm_r": "RightLowerArm", "hand_r": "RightHand",
	"upper_leg_l": "LeftUpperLeg", "lower_leg_l": "LeftLowerLeg", "foot_l": "LeftFoot",
	"upper_leg_r": "RightUpperLeg", "lower_leg_r": "RightLowerLeg", "foot_r": "RightFoot",
}

// rigchkShells poses each skinned humanoid as clips do and reports the solids that leave the body they lay on and those that crumple.
func rigchkShells(parsed *rigchkParsed, addIssue func(sev RigCheckSeverity, code, msg string, count int)) {
	left, folded := 0, 0
	var gone, crumpled []string
	for s := range parsed.doc.Skins {
		sm, ok := rigchkGather(parsed, s)
		if !ok {
			continue
		}
		m, bones, ok := rigchkHumanoid(sm)
		if !ok {
			continue
		}
		loose, folds := autorig.Shells(m, bones, sm.infl)
		pieces, _ := autorig.Pieces(sm.mesh, nil)
		name := func(i int) string {
			c := pieces[i].Center
			return fmt.Sprintf("piece %d (%d vertices at %.2f,%.2f,%.2f)", i+1, len(pieces[i].Vertices), c[0], c[1], c[2])
		}
		for _, l := range loose {
			if left++; len(gone) < 6 {
				gone = append(gone, fmt.Sprintf("%s comes %.2g m off piece %d", name(l.Piece), l.Gap, l.From+1))
			}
		}
		for _, f := range folds {
			if f.Share <= autorig.FoldedShare {
				continue
			}
			if folded++; len(crumpled) < 6 {
				crumpled = append(crumpled, fmt.Sprintf("%s folds over %.0f%% of its surface", name(f.Piece), 100*f.Share))
			}
		}
	}
	addIssue(RigCheckError, "piece_leaves_body", fmt.Sprintf("%d solid(s) that lie on the body at rest leave it in a clip's poses: %s", left, strings.Join(gone, "; ")), left)
	addIssue(RigCheckError, "piece_crumples", fmt.Sprintf("%d solid(s) crumple in a clip's poses, bent too sharply for how thick they are: %s", folded, strings.Join(crumpled, "; ")), folded)
}

// rigchkHumanoid is sm's mesh and bones as autorig has them, the bones by kiln rig's names and the figure facing +Z, or false when they are no humanoid's.
func rigchkHumanoid(sm rigchkSkinMesh) (autorig.Mesh, []autorig.Bone, bool) {
	bones := append([]autorig.Bone(nil), sm.bones...)
	at := map[string]int{}
	for b := range bones {
		role, ok := rigchkRoles[animcore.ClassifyTokens(animcore.TokenizeBoneName(bones[b].Name))]
		if _, twice := at[role]; ok && !twice {
			bones[b].Name, at[role] = role, b
		}
	}
	// A foot or a hand no vertex follows is not among the bones, and is just what leaves a boot behind.
	for _, name := range []string{"Hips", "Head", "LeftUpperArm", "RightUpperArm", "LeftUpperLeg", "RightUpperLeg"} {
		if _, ok := at[name]; !ok {
			return autorig.Mesh{}, nil, false
		}
	}
	if up := bones[at["Head"]].Head[1] - bones[at["Hips"]].Head[1]; up <= 0 {
		return autorig.Mesh{}, nil, false
	}
	m := sm.mesh
	if bones[at["LeftUpperLeg"]].Head[0] < bones[at["RightUpperLeg"]].Head[0] {
		turn := func(p [3]float64) [3]float64 { return [3]float64{-p[0], p[1], -p[2]} }
		m.Positions = make([][3]float64, len(sm.mesh.Positions))
		for v, p := range sm.mesh.Positions {
			m.Positions[v] = turn(p)
		}
		for b := range bones {
			bones[b].Head, bones[b].Tail = turn(bones[b].Head), turn(bones[b].Tail)
		}
	}
	return m, bones, true
}
