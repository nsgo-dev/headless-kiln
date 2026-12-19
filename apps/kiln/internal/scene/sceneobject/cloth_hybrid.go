package sceneobject

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentfit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// clothAccessories are the garment library's pieces rebuilt clothing takes in place of the model's own: small, hard-edged pieces the reconstruction renders as blobs, and the boots, whose shafts it wrinkles. They are fitted to the model's clothing, and the trinkets ride their bones rigidly.
var clothAccessories = []string{garment.PieceBoots, garment.PieceBracelet, garment.PieceBrooch, garment.PieceButtons, garment.PieceBow}

// clothTrinkets are the accessories bound wholly to one bone.
var clothTrinkets = []string{garment.PieceBracelet, garment.PieceBrooch, garment.PieceButtons, garment.PieceBow}

// buildClothAccessories fits clothAccessories to the model's clothing, the trinkets bound rigidly to their bones.
func buildClothAccessories(parts []sceneassembly.MvPart, replaced [][]bool, sk *basebody.Skeleton, tubes []basebody.Tube, views []*scenegarmentfit.ConceptView) ([]garment.Piece, garment.Measures, scenegarmentfit.OutfitMeasures, error) {
	var ref garment.Reference
	if r := newClothReference(parts, replaced); r != nil {
		ref = r
	}
	pieces, m, meas, err := scenegarments.BuildOutfit(clothAccessories, sk, tubes, views, ref)
	if err != nil {
		return nil, m, meas, err
	}
	for _, pc := range pieces {
		if !slices.Contains(clothTrinkets, pc.Name) {
			continue
		}
		for i := range pc.Parts {
			if pc.Parts[i].Mesh.Bone != "" {
				pc.Parts[i].Mesh.Bind = garment.BindBone
			}
		}
	}
	return pieces, m, meas, nil
}

// accessoryReach is how near an accessory a separate small piece of the model's clothing or skin lies when it is the model's own blob of that accessory.
const accessoryReach = 0.05

// replacedByAccessories marks in replaced the model's own versions of the accessories: its clothing wholly below the knee, the boots, and the small separate pieces of its clothing and skin round a trinket, such as a bracelet or the brooch. It returns how many triangles it marked.
func replacedByAccessories(parts []sceneassembly.MvPart, replaced [][]bool, pieces []garment.Piece, knee float64) int {
	var centres [][3]float64
	for _, pc := range pieces {
		if !slices.Contains(clothTrinkets, pc.Name) || pc.Name == garment.PieceButtons || pc.Name == garment.PieceBow {
			continue
		}
		var c [3]float64
		n := 0
		for _, pt := range pc.Parts {
			for _, p := range pt.Mesh.Pos {
				c = scenecore1.Add3(c, p)
				n++
			}
		}
		if n > 0 {
			centres = append(centres, scenesculpt.Scale3(c, 1/float64(n)))
		}
	}
	marked := 0
	for pi, mp := range parts {
		if mp.Kind != "cloth" && mp.Kind != "skin" {
			continue
		}
		tris := clothTris(&mp)
		w := sceneassembly.WeldPoints(mp.World)
		u := sceneassembly.NewIntUnionFind(len(w))
		for _, t := range tris {
			u.Join(w[t[0]], w[t[1]])
			u.Join(w[t[1]], w[t[2]])
		}
		type comp struct {
			top, area float64
			c         [3]float64
		}
		cs := map[int]*comp{}
		for _, t := range tris {
			r := u.Find(w[t[0]])
			c := cs[r]
			if c == nil {
				c = &comp{top: math.Inf(-1)}
				cs[r] = c
			}
			a := triArea3(mp.World[t[0]], mp.World[t[1]], mp.World[t[2]])
			c.area += a
			for _, v := range t {
				c.top = math.Max(c.top, mp.World[v][1])
				c.c = scenecore1.Add3(c.c, scenesculpt.Scale3(mp.World[v], a/3))
			}
		}
		gone := map[int]bool{}
		for r, c := range cs {
			centre := scenesculpt.Scale3(c.c, 1/math.Max(c.area, 1e-12))
			if mp.Kind == "cloth" && c.top < knee {
				gone[r] = true
				continue
			}
			if c.area > 0.02 {
				continue
			}
			for _, q := range centres {
				if scenecore4.Vec3Len(scenecore3.Sub3(centre, q)) < accessoryReach {
					gone[r] = true
				}
			}
		}
		if len(gone) == 0 {
			continue
		}
		if replaced[pi] == nil {
			replaced[pi] = make([]bool, len(tris))
		}
		for ti, t := range tris {
			if gone[u.Find(w[t[0]])] && !replaced[pi][ti] {
				replaced[pi][ti] = true
				marked++
			}
		}
	}
	return marked
}

// cutSplits takes the report's splits out of their parts as mesh pieces, marking their triangles in replaced so removeSkin drops them from the parts. Call it once the clothing's weights are final. It returns the pieces and how many triangles they took.
func (r *ClothReport) cutSplits(parts []sceneassembly.MvPart, replaced [][]bool) ([]sceneassembly.MeshPiece, int) {
	var out []sceneassembly.MeshPiece
	n := 0
	for _, sp := range r.splits {
		mp := parts[sp.Pi]
		p := &mp.D.Parts[mp.Pi]
		tris := clothTris(&mp)
		if replaced[sp.Pi] == nil {
			replaced[sp.Pi] = make([]bool, len(tris))
		}
		wm := mp.D.Node.WorldMatrix()
		piece := sceneassembly.MeshPiece{Name: sp.Mat.Name, Mat: sp.Mat}
		for k, ti := range sp.Tris {
			if replaced[sp.Pi][ti] {
				continue
			}
			replaced[sp.Pi][ti] = true
			n++
			if sp.Sub > 1 {
				piece.Subdivide(mp, p, wm, tris[ti], ti, sp)
				continue
			}
			for j, v := range tris[ti] {
				piece.Pos = append(piece.Pos, mp.World[v])
				var nw [3]float64
				if v < len(p.Mesh.Normals) {
					if q, ok := scenecore3.NormalToWorld(wm, p.Mesh.Normals[v]); ok {
						nw = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
					}
				}
				piece.Nrm = append(piece.Nrm, nw)
				piece.Uv = append(piece.Uv, sp.Uv[k][j])
				if p.Skin != nil && v < len(p.Skin.Joints) {
					piece.Joints = append(piece.Joints, p.Skin.Joints[v])
					piece.Weights = append(piece.Weights, p.Skin.Weights[v])
				} else {
					piece.Joints = append(piece.Joints, [4]uint16{})
					piece.Weights = append(piece.Weights, math3d.Vec4{X: 1})
				}
			}
		}
		if len(piece.Pos) > 0 {
			out = append(out, piece)
		}
	}
	return out, n
}

// trinketGap is how far off the clothing a trinket's nearest point sits; tailGap how far the brooch's tails lie off it, further, as their wide triangles span its folds.
const (
	trinketGap = 0.002
	tailGap    = 0.004
)

// seatTrinkets moves each rigid trinket on the chest or the back along the body's facing, as a whole, until its deepest point sits trinketGap off the outside of ref, the model's clothing: the library places them on its own blouse, which the model's clothing may stand out from or fall inside. The brooch's shell moves as one and its tails lie on the clothing; each button moves alone; the bow back from the clothing behind.
func seatTrinkets(pieces []garment.Piece, ref *clothReference, axisZ float64) {
	if ref == nil {
		return
	}
	seat := func(ms []*garment.Mesh, dz float64) {
		shift := math.Inf(-1)
		for _, m := range ms {
			for _, p := range m.Pos {
				o := garment.V3{p[0], p[1], axisZ}
				hs := ref.Hits(o, garment.V3{0, 0, dz}, 0.4)
				if len(hs) == 0 {
					continue
				}
				surf := axisZ + dz*hs[len(hs)-1].T
				shift = math.Max(shift, dz*(surf-p[2])+trinketGap)
			}
		}
		if math.IsInf(shift, -1) {
			return
		}
		for _, m := range ms {
			for i := range m.Pos {
				m.Pos[i][2] += dz * shift
			}
		}
	}
	drape := func(m *garment.Mesh) {
		for i, p := range m.Pos {
			if hs := ref.Hits(garment.V3{p[0], p[1], axisZ}, garment.V3{0, 0, 1}, 0.4); len(hs) > 0 {
				m.Pos[i][2] = axisZ + hs[len(hs)-1].T + tailGap
			}
		}
	}
	for _, pc := range pieces {
		var ms []*garment.Mesh
		for i := range pc.Parts {
			ms = append(ms, &pc.Parts[i].Mesh)
		}
		switch pc.Name {
		case garment.PieceBrooch:
			layBrooch(pc, ref, axisZ)
			// The shell and its pearl move as one; the tails, a sheet, lie on the clothing point by point, so they follow it down the chest rather than standing off it where it falls away.
			var rigid []*garment.Mesh
			for i := range pc.Parts {
				if pc.Parts[i].Name == "BroochTails" {
					drape(&pc.Parts[i].Mesh)
				} else {
					rigid = append(rigid, &pc.Parts[i].Mesh)
				}
			}
			seat(rigid, 1)
		case garment.PieceButtons:
			for _, m := range ms {
				seat([]*garment.Mesh{m}, 1)
			}
		}
	}
}

// broochZone reports whether a point lies in the zone flattenUnder relaxes about the brooch at c, of radius R: the chest's front below the collar's point, where the reconstruction hangs its jabot and ribbons.
func broochZone(c [3]float64, R float64) func([3]float64) bool {
	return func(p [3]float64) bool {
		return math.Abs(p[0]-c[0]) < 2.4*R && p[1] > c[1]-3.5*R && p[1] < c[1]+0.8*R && p[2] > c[2]-0.08
	}
}

// fillUnder moves into the clothing the model's own brooch: the separate pieces of its skin, marked in replaced, within 1.5 R of the brooch at c, of radius R, across the chest's front, and in its zone. The reconstruction made them part of the clothing's surface, so dropped they leave a hole wider than the library's shell, through which the body shows. In the clothing, flattenUnder relaxes them into its surface and draws them in its white. It returns how many triangles moved.
func (r *ClothReport) fillUnder(parts []sceneassembly.MvPart, replaced [][]bool, c [3]float64, R float64) int {
	ci := -1
	for i := range parts {
		if parts[i].Kind == "cloth" {
			ci = i
			break
		}
	}
	if ci < 0 {
		return 0
	}
	in := broochZone(c, R)
	moved := 0
	for pi := range parts {
		mp := &parts[pi]
		if mp.Kind != "skin" || mp.D != parts[ci].D || replaced[pi] == nil {
			continue
		}
		tris := clothTris(mp)
		w := sceneassembly.WeldPoints(mp.World)
		u := sceneassembly.NewIntUnionFind(len(w))
		for ti, t := range tris {
			if replaced[pi][ti] {
				u.Join(w[t[0]], w[t[1]])
				u.Join(w[t[1]], w[t[2]])
			}
		}
		type piece struct {
			area   float64
			c      [3]float64
			inside bool
		}
		pcs := map[int]*piece{}
		for ti, t := range tris {
			if !replaced[pi][ti] {
				continue
			}
			k := u.Find(w[t[0]])
			pc := pcs[k]
			if pc == nil {
				pc = &piece{inside: true}
				pcs[k] = pc
			}
			a := triArea3(mp.World[t[0]], mp.World[t[1]], mp.World[t[2]])
			pc.area += a
			for _, v := range t {
				pc.c = scenecore1.Add3(pc.c, scenesculpt.Scale3(mp.World[v], a/3))
				pc.inside = pc.inside && in(mp.World[v])
			}
		}
		var move [][3]int
		for ti, t := range tris {
			if !replaced[pi][ti] {
				continue
			}
			pc := pcs[u.Find(w[t[0]])]
			if pc.area == 0 || !pc.inside {
				continue
			}
			o := scenesculpt.Scale3(pc.c, 1/pc.area)
			if math.Hypot(o[0]-c[0], o[1]-c[1]) < 1.5*R {
				move = append(move, t)
			}
		}
		if len(move) == 0 {
			continue
		}
		start := len(clothTris(&parts[ci]))
		moveTris(mp, &parts[ci], move)
		// The skin keeps them marked to drop; in the clothing they keep no colour of their own until flattenUnder whitens them.
		if replaced[ci] != nil {
			replaced[ci] = append(replaced[ci], make([]bool, len(move))...)
		}
		if l, ok := r.labels[ci]; ok {
			for range move {
				l = append(l, -1)
			}
			r.labels[ci] = l
		}
		if r.filled == nil {
			r.filled = map[int]int{}
		}
		if _, ok := r.filled[ci]; !ok {
			r.filled[ci] = start
		}
		moved += len(move)
	}
	return moved
}

// broochTilt is the most layBrooch turns the brooch.
const broochTilt = 50 * math.Pi / 180

// layBrooch turns the brooch about its shell's middle so the shell faces the way the clothing under it does, the library standing it upright: on the collar's point, where the collar slopes back toward the neck, an upright shell stands off the collar at its top. The facing is the mean of the clothing's outermost normals along the body's facing over the shell's span.
func layBrooch(pc garment.Piece, ref *clothReference, axisZ float64) {
	var shell *garment.Mesh
	for i := range pc.Parts {
		if pc.Parts[i].Name == "Shell" {
			shell = &pc.Parts[i].Mesh
		}
	}
	if shell == nil || len(shell.Pos) == 0 {
		return
	}
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range shell.Pos {
		for k := range 3 {
			lo[k], hi[k] = math.Min(lo[k], p[k]), math.Max(hi[k], p[k])
		}
	}
	mid := scenesculpt.Scale3(scenecore1.Add3(lo, hi), 0.5)
	// The shell faces where its front's triangles, its dome, face on average; its flat back faces the other way.
	var face [3]float64
	for _, t := range shell.Tris {
		n := scenecore3.Cross3(scenecore3.Sub3(shell.Pos[t[1]], shell.Pos[t[0]]), scenecore3.Sub3(shell.Pos[t[2]], shell.Pos[t[0]]))
		if n[2] > 0 {
			face = scenecore1.Add3(face, n)
		}
	}
	var want [3]float64
	const steps = 4
	for i := 0; i <= steps; i++ {
		for j := 0; j <= steps; j++ {
			x := lo[0] + (hi[0]-lo[0])*float64(i)/steps
			y := lo[1] + (hi[1]-lo[1])*float64(j)/steps
			hs := ref.Hits(garment.V3{x, y, axisZ}, garment.V3{0, 0, 1}, 0.4)
			if len(hs) == 0 {
				continue
			}
			n := hs[len(hs)-1].N
			if n[2] < 0 {
				n = scenesculpt.Scale3(n, -1)
			}
			want = scenecore1.Add3(want, n)
		}
	}
	lf, lw := scenecore4.Vec3Len(face), scenecore4.Vec3Len(want)
	if lf == 0 || lw == 0 {
		return
	}
	face, want = scenesculpt.Scale3(face, 1/lf), scenesculpt.Scale3(want, 1/lw)
	axis := scenecore3.Cross3(face, want)
	la := scenecore4.Vec3Len(axis)
	if la < 1e-9 {
		return
	}
	axis = scenesculpt.Scale3(axis, 1/la)
	angle := math.Min(math.Acos(math.Max(-1, math.Min(1, scenecore3.Dot3(face, want)))), broochTilt)
	for i := range pc.Parts {
		m := &pc.Parts[i].Mesh
		for k, p := range m.Pos {
			m.Pos[k] = scenecore1.Add3(mid, scenesculpt.RotateAboutAxis(scenecore3.Sub3(p, mid), axis, angle))
		}
		for k, n := range m.Nrm {
			m.Nrm[k] = scenesculpt.RotateAboutAxis(n, axis, angle)
		}
	}
}

// flattenUnder smooths the model's clothing round the brooch at c, of radius R, into a plain surface: the reconstruction's jabot and ribbons under its own brooch, which it renders as white sticks the library's brooch would sit among. The welded surface there is relaxed toward its neighbours' mean, the clothing outside the zone and the collar where it lies plain holding it in place and the body holding it out, so thin folds and slabs shrink into the surface between; the zone's triangles but the collar's are then drawn apart in the clothing's white, taking the reconstruction's specks of the brooch's colours with them. It returns how many vertices moved.
func (r *ClothReport) flattenUnder(parts []sceneassembly.MvPart, c [3]float64, R float64, body *sceneassembly.BodySurface) int {
	const (
		iterations = 60
		// clearance is the least the relaxed clothing keeps off the body, as the blouse there does.
		clearance = 0.045
		// collarHold is the most a point of the collar moves, relaxed with the rest, and still holds still.
		collarHold = 0.004
	)
	in := broochZone(c, R)
	moved := 0
	for pi := range parts {
		mp := &parts[pi]
		if mp.Kind != "cloth" {
			continue
		}
		m := &mp.D.Parts[mp.Pi].Mesh
		inv, ok := mp.D.Node.WorldMatrix().Inverse()
		if !ok {
			continue
		}
		tris := clothTris(mp)
		w := sceneassembly.WeldPoints(mp.World)
		// The collar inside its outline stands out on purpose and holds still; what of its triangles lies outside the outline relaxes with the rest.
		fixed := map[int]bool{}
		inSplit := make([]bool, len(tris))
		for _, sp := range r.splits {
			if sp.Pi != pi {
				continue
			}
			for k, ti := range sp.Tris {
				inSplit[ti] = true
				for j, v := range tris[ti] {
					if sp.Uv[k][j][0] > sceneassembly.CollarU(0) {
						fixed[w[v]] = true
					}
				}
			}
		}
		pos := map[int][3]float64{}
		nb := map[int]map[int]bool{}
		for _, t := range tris {
			for k := range 3 {
				a, b := w[t[k]], w[t[(k+1)%3]]
				for _, e := range [2][2]int{{a, b}, {b, a}} {
					if nb[e[0]] == nil {
						nb[e[0]] = map[int]bool{}
					}
					nb[e[0]][e[1]] = true
				}
			}
		}
		for v, p := range mp.World {
			pos[w[v]] = p
		}
		relax := func(held map[int]bool) ([]int, map[int][3]float64) {
			var free []int
			at := maps.Clone(pos)
			for v, p := range mp.World {
				if w[v] == v && in(p) && !held[v] {
					free = append(free, v)
				}
			}
			for range iterations {
				next := map[int][3]float64{}
				for _, v := range free {
					var mean [3]float64
					for u := range nb[v] {
						mean = scenecore1.Add3(mean, at[u])
					}
					if k := len(nb[v]); k > 0 {
						next[v] = scenecore1.Add3(scenesculpt.Scale3(at[v], 0.5), scenesculpt.Scale3(mean, 0.5/float64(k)))
					}
				}
				for v, p := range next {
					at[v] = p
				}
			}
			return free, at
		}
		// The collar holds still, but not where the reconstruction's ribbons, hanging below the shell, run under its outline and would hold them out: relaxed with the rest first, its points there that move further than collarHold relax again with the rest.
		_, first := relax(nil)
		held := map[int]bool{}
		for v := range fixed {
			if pos[v][1] > c[1]-0.5*R || scenecore4.Vec3Len(scenecore3.Sub3(first[v], pos[v])) < collarHold {
				held[v] = true
			}
		}
		free, relaxed := relax(held)
		if len(free) == 0 {
			continue
		}
		pos = relaxed
		movedV := make([]bool, len(mp.World))
		n := 0
		// Relaxing shrinks the chest's curve too: a point it moves nearer the body than clearance goes only as far as keeps it clear.
		for _, v := range free {
			o, q := mp.World[v], pos[v]
			if d, _ := body.At(q); d >= clearance {
				continue
			}
			lo, hi := 0.0, 1.0
			for range 12 {
				t := (lo + hi) / 2
				if d, _ := body.At(scenecore1.Add3(o, scenesculpt.Scale3(scenecore3.Sub3(q, o), t))); d >= clearance {
					lo = t
				} else {
					hi = t
				}
			}
			pos[v] = scenecore1.Add3(o, scenesculpt.Scale3(scenecore3.Sub3(q, o), lo))
		}
		for v := range mp.World {
			q := pos[w[v]]
			if q == mp.World[v] {
				continue
			}
			mp.World[v] = q
			m.Positions[v] = inv.TransformPoint(scenecore1.V32(q))
			movedV[v] = true
			n++
		}
		if n == 0 {
			continue
		}
		smoothClothNormals(mp)
		moved += n
		if wc, ok := r.whites[pi]; ok {
			sp := sceneassembly.ClothSplit{Pi: pi, Mat: garment.Material{Name: "ClothWhite", Color: wc, Alpha: 1, Outline: 1}}
			for ti, t := range tris {
				if from, ok := r.filled[pi]; !inSplit[ti] && (movedV[t[0]] || movedV[t[1]] || movedV[t[2]] || ok && ti >= from) {
					sp.Tris = append(sp.Tris, ti)
					sp.Uv = append(sp.Uv, [3][2]float32{})
				}
			}
			r.splits = append(r.splits, sp)
		}
	}
	return moved
}

// broochAt is the centre and size of the outfit's brooch shell, false without one.
func broochAt(pieces []garment.Piece) ([3]float64, float64, bool) {
	for _, pc := range pieces {
		for _, pt := range pc.Parts {
			if pt.Name != "Shell" {
				continue
			}
			lo, hi := [3]float64{1e9, 1e9, 1e9}, [3]float64{-1e9, -1e9, -1e9}
			for _, p := range pt.Mesh.Pos {
				for k := range 3 {
					lo[k], hi[k] = math.Min(lo[k], p[k]), math.Max(hi[k], p[k])
				}
			}
			return scenesculpt.Scale3(scenecore1.Add3(lo, hi), 0.5), math.Max(hi[0]-lo[0], hi[1]-lo[1]) / 2, true
		}
	}
	return [3]float64{}, 0, false
}

// blobArea is the area below which a separate piece of the model's skin lying on its clothing is not skin but a trinket the segmentation took for it, such as a pearl on a cuff, whose texture reads as a tan stain.
const blobArea = 0.003

// Pieces of skin up to seamArea between seamBelow under the neckline and seamAbove over it are the model's own neck and chest left in the collar's opening, which the body's neck replaces: they show as peach shards along the collar.
const (
	seamArea  = 0.01
	seamBelow = 0.1
	seamAbove = 0.06
)

// pearlsFromBlobs turns the small separate pieces of skin the body leaves between hips and neckline, lying on the clothing, into pearls: each piece goes and a pearl the size of a cuff's or a button's takes its place, on the bone most of it was weighted to, standing off the clothing as far as the piece did. Pieces about the neckline, up to seamArea, are slivers of the seam between the collar and the neck, and those where pieces, the buttons, already stand go too, without a pearl. It returns the pearls as one piece.
func pearlsFromBlobs(parts []sceneassembly.MvPart, replaced, kept [][]bool, hips, neckline float64, pearl [3]float64, pieces []garment.Piece) garment.Piece {
	out := garment.Piece{Name: "pearls"}
	// A library piece already there, such as a button, stands for the blob.
	var taken [][3]float64
	for _, pc := range pieces {
		if pc.Name != garment.PieceButtons {
			continue
		}
		for _, pt := range pc.Parts {
			var c [3]float64
			for _, p := range pt.Mesh.Pos {
				c = scenecore1.Add3(c, scenesculpt.Scale3(p, 1/float64(len(pt.Mesh.Pos))))
			}
			taken = append(taken, c)
		}
	}
	for pi, mp := range parts {
		if mp.Kind != "skin" {
			continue
		}
		ps := mp.D.Parts[mp.Pi].Skin
		tris := clothTris(&mp)
		w := sceneassembly.WeldPoints(mp.World)
		u := sceneassembly.NewIntUnionFind(len(w))
		for _, t := range tris {
			u.Join(w[t[0]], w[t[1]])
			u.Join(w[t[1]], w[t[2]])
		}
		type blob struct {
			area, alive float64
			c           [3]float64
			lo, hi      [3]float64
			tris        []int
			bones       map[uint16]float64
		}
		bs := map[int]*blob{}
		for ti, t := range tris {
			r := u.Find(w[t[0]])
			b := bs[r]
			if b == nil {
				b = &blob{lo: [3]float64{1e9, 1e9, 1e9}, hi: [3]float64{-1e9, -1e9, -1e9}, bones: map[uint16]float64{}}
				bs[r] = b
			}
			a := triArea3(mp.World[t[0]], mp.World[t[1]], mp.World[t[2]])
			b.area += a
			if replaced[pi] == nil || !replaced[pi][ti] {
				b.alive += a
			}
			b.tris = append(b.tris, ti)
			for _, v := range t {
				b.c = scenecore1.Add3(b.c, scenesculpt.Scale3(mp.World[v], a/3))
				for k := range 3 {
					b.lo[k], b.hi[k] = math.Min(b.lo[k], mp.World[v][k]), math.Max(b.hi[k], mp.World[v][k])
				}
				if ps != nil && v < len(ps.Weights) {
					wv := [4]float32{ps.Weights[v].X, ps.Weights[v].Y, ps.Weights[v].Z, ps.Weights[v].W}
					for k := range 4 {
						b.bones[ps.Joints[v][k]] += float64(wv[k]) * a
					}
				}
			}
		}
		for _, b := range bs {
			c := scenesculpt.Scale3(b.c, 1/math.Max(b.area, 1e-12))
			seam := c[1] > neckline-seamBelow && c[1] < neckline+seamAbove && b.area < seamArea
			if (b.area >= blobArea && !seam) || b.alive < 0.5*b.area || c[1] < hips || c[1] > neckline+seamAbove {
				continue
			}
			if replaced[pi] == nil {
				replaced[pi] = make([]bool, len(tris))
			}
			for _, ti := range b.tris {
				replaced[pi][ti] = true
				if kept[pi] != nil {
					kept[pi][ti] = false
				}
			}
			if seam || slices.ContainsFunc(taken, func(q [3]float64) bool { return math.Hypot(q[0]-c[0], q[1]-c[1]) < 0.025 }) {
				continue
			}
			bone, bw := uint16(0), -1.0
			for j, x := range b.bones {
				if x > bw || (x == bw && j < bone) {
					bone, bw = j, x
				}
			}
			if int(bone) >= len(mp.D.Skin.Joints) || mp.D.Skin.Joints[bone] == nil {
				continue
			}
			ext := math.Max(b.hi[0]-b.lo[0], math.Max(b.hi[1]-b.lo[1], b.hi[2]-b.lo[2]))
			r := math.Min(0.0075, math.Max(0.005, 0.35*ext))
			// The pearl's centre where the piece's was, at its outside.
			out.Parts = append(out.Parts, garment.Pearl(fmt.Sprintf("Pearl%d", len(out.Parts)), c, r, mp.D.Skin.Joints[bone].Name, pearl))
		}
	}
	return out
}
