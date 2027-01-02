package furcoat

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// srcTri is one triangle fur grows on: its part and its corners' vertices there.
type srcTri struct {
	part int
	v    [3]int32
}

// source is the surface a coat grows on, in world space at the model's rest pose, and the rest of the model round it.
type source struct {
	b *scenemodel.Built
	d *scenemodel.Drawable
	// tris are the furry triangles, and world and furry their places and a query over them.
	tris  []srcTri
	world [][3][3]float64
	furry *scenecore7.SurfaceBVH
	// all holds the furry triangles and the bare ones of the same mesh, which give a part its thickness, allAt says which they are, and bare holds everything fur keeps clear of.
	all, bare *scenecore7.SurfaceBVH
	allAt     []srcTri
	// face holds the eyes, the nose, the claws and the like, nil without any.
	face *scenecore7.SurfaceBVH
	// allTris, bareTris and faceTris are what plant makes those of.
	allTris, bareTris, faceTris [][3][3]float64
	// allPlaces are the corners of allTris as indices into places.
	allPlaces [][3]uint32
	// normals, covers and weld are per part and vertex: the smooth normals, the fur asked for and a number shared by the vertices at one place.
	normals [][][3]float64
	covers  [][]Cover
	weld    [][]uint32
	places  [][3]float64
	floor   float64
	// gain is how much brighter than the surface black fur's own colours are; paler fur gains less.
	gain float64
	// bright is how much brighter still dark fur is, 0 for not at all.
	bright float64
	// grey is how much less colour such fur has.
	grey    float64
	morphs  []string
	targets [][]scenemodel.MorphTarget
	colors  []*texsample.Sampler
	jm      []math3d.Mat4
}

func gather(b *scenemodel.Built, d *scenemodel.Drawable, cover func(pi, v int) Cover) (*source, error) {
	s := &source{b: b, d: d, floor: math.Inf(1), morphs: d.MorphTargetNames()}
	n := len(d.Parts)
	s.normals, s.covers, s.weld = make([][][3]float64, n), make([][]Cover, n), make([][]uint32, n)
	s.targets, s.colors = make([][]scenemodel.MorphTarget, n), make([]*texsample.Sampler, n)
	index := map[[3]int64]uint32{}
	var sums [][3]float64
	for _, o := range b.Drawables {
		if o == nil || o.Node == nil || !scenecore4.NodeChainVisible(o.Node) {
			continue
		}
		var jm []math3d.Mat4
		for pi := range o.Parts {
			p := &o.Parts[pi]
			if Shells(p) > 0 {
				continue
			}
			world := scenecore6.PartWorldPositions(o, pi, &jm)
			at := make([][3]float64, len(world))
			for v, w := range world {
				at[v] = array(w)
				s.floor = min(s.floor, at[v][1])
			}
			if o == d {
				s.covers[pi], s.weld[pi], s.normals[pi] = make([]Cover, len(at)), make([]uint32, len(at)), make([][3]float64, len(at))
				for v, q := range at {
					s.covers[pi][v] = cover(pi, v)
					key := [3]int64{int64(math.Round(q[0] * 1e5)), int64(math.Round(q[1] * 1e5)), int64(math.Round(q[2] * 1e5))}
					id, ok := index[key]
					if !ok {
						id = uint32(len(s.places))
						index[key] = id
						s.places, sums = append(s.places, q), append(sums, [3]float64{})
					}
					s.weld[pi][v] = id
				}
				s.targets[pi] = d.MorphTargets(pi)
				smp, err := texsample.New(p.Material.BaseColorTexture)
				if err != nil {
					return nil, err
				}
				s.colors[pi] = smp
			}
			each(p.Mesh.Indices, len(at), func(i, j, k int32) {
				tri := [3][3]float64{at[i], at[j], at[k]}
				if o != d {
					s.bareTris = append(s.bareTris, tri)
					return
				}
				s.allTris, s.allAt = append(s.allTris, tri), append(s.allAt, srcTri{pi, [3]int32{i, j, k}})
				w, c := s.weld[pi], s.covers[pi]
				s.allPlaces = append(s.allPlaces, [3]uint32{w[i], w[j], w[k]})
				a := cross(sub(tri[1], tri[0]), sub(tri[2], tri[0]))
				for _, v := range [3]int32{i, j, k} {
					sums[w[v]] = add(sums[w[v]], a)
				}
				if c[i].Face && c[j].Face && c[k].Face {
					s.faceTris = append(s.faceTris, tri)
				}
				if c[i].Share <= 0 && c[j].Share <= 0 && c[k].Share <= 0 {
					if c[i].Share == 0 || c[j].Share == 0 || c[k].Share == 0 {
						s.bareTris = append(s.bareTris, tri)
					}
					return
				}
				s.tris, s.world = append(s.tris, srcTri{pi, [3]int32{i, j, k}}), append(s.world, tri)
			})
		}
	}
	if len(s.tris) == 0 {
		return nil, ErrBare
	}
	for pi := range s.weld {
		for v, id := range s.weld[pi] {
			s.normals[pi][v] = unit(sums[id])
		}
	}
	if d.Skin != nil && len(d.Skin.Joints) > 0 {
		s.jm = d.Skin.JointMatrices(nil, nil)
	}
	return s, nil
}

// each calls fn with every triangle of idx, or of n vertices in order without indices.
func each(idx []uint32, n int, fn func(i, j, k int32)) {
	if len(idx) == 0 {
		for t := 0; t+2 < n; t += 3 {
			fn(int32(t), int32(t+1), int32(t+2))
		}
		return
	}
	for t := 0; t+2 < len(idx); t += 3 {
		if int(idx[t]) < n && int(idx[t+1]) < n && int(idx[t+2]) < n {
			fn(int32(idx[t]), int32(idx[t+1]), int32(idx[t+2]))
		}
	}
}

// linear is the linear part of a matrix, column by column.
type linear [3][3]float64

func (l linear) vector(v [3]float64) [3]float64 {
	return add(add(scale(l[0], v[0]), scale(l[1], v[1])), scale(l[2], v[2]))
}

// coarse is the mesh the shells are copies of, per vertex: its place in the world and in the mesh's own space, the way from one to the other, the smooth normal, the fur's length there, how much of it is bare, how far the real surface stands out over the coarse one, its colours at the root and the tip, its skin weights and its morph targets.
type coarse struct {
	pos, local [][3]float64
	toLocal    []linear
	nrm        [][3]float64
	root, tip  [][3]float64
	len, lift  []float64
	bare       []float64
	// line is how near a painted line is, as in Cover.
	line []float64
	// laid is whether most of the surface there lies on something else, as in Cover.
	laid []bool
	uv   [][2]float64
	// axis is the world axis along which unfold sees each vertex.
	axis []int
	// stride is how far the strands step sideways from shell to shell, as comb measures it.
	stride []float64
	// way is the way the fur flows, nil where Options.Comb says it.
	way      [][3]float64
	joints   [][4]uint16
	weights  []math3d.Vec4
	morphPos [][]math3d.Vec3
	morphNrm [][]math3d.Vec3
	idx      []uint32
	// place is a place of the source beside the vertex, which tells the piece of the mesh it is on.
	place []uint32
}

// simplified is the furry surface welded and simplified to about tris triangles, and split again where fur of so much length would not hide how far it left the surface.
func (s *source) simplified(tris int, length float64) (render3d.Mesh, error) {
	m := render3d.Mesh{}
	remap := make([]int32, len(s.places))
	for i := range remap {
		remap[i] = -1
	}
	for _, t := range s.tris {
		var ids [3]uint32
		for k, v := range t.v {
			w := s.weld[t.part][v]
			if remap[w] < 0 {
				remap[w] = int32(len(m.Positions))
				m.Positions = append(m.Positions, vec3(s.places[w]))
			}
			ids[k] = uint32(remap[w])
		}
		if ids[0] != ids[1] && ids[1] != ids[2] && ids[0] != ids[2] {
			m.Indices = append(m.Indices, ids[:]...)
		}
	}
	if len(m.Indices)/3 > tris {
		// What thin parts need on top comes out of the rest, so a second pass starts lower.
		whole, target := m, tris
		for pass := range 2 {
			var err error
			if m, err = render3d.SimplifyMesh(whole, render3d.SimplifyOptions{TargetTriangles: target}); err != nil {
				return m, err
			}
			s.even(&m)
			s.points(&m)
			room := int(refineShare * float64(len(m.Indices)/3))
			if pass == 1 {
				room = min(room, tris-len(m.Indices)/3)
			}
			added := s.refine(&m, length, room)
			if added > 0 {
				s.points(&m)
			}
			if pass == 1 || added <= tris/20 {
				break
			}
			target = tris * tris / (tris + added)
		}
		s.follow(&m)
	}
	return m, nil
}

// skin is the furry surface welded and simplified to about tris triangles, each vertex taking what it needs from the nearest place of the surface itself, so no sliver of the simplification stretches it. It goes by l where that is not empty, and fills in all of it but the lengths where it is.
func (s *source) skin(tris int, length float64, l *laid) (*coarse, error) {
	m := render3d.Mesh{Positions: l.Positions, Indices: l.Indices}
	if len(m.Positions) == 0 {
		var err error
		if m, err = s.simplified(tris, length); err != nil {
			return nil, err
		}
		l.Positions, l.Indices, l.Tri, l.Bary = m.Positions, m.Indices, make([]int32, len(m.Positions)), make([][3]float64, len(m.Positions))
		scenesculpt.Parallel(len(m.Positions), func(i int) { l.Tri[i], l.Bary[i], _ = s.nearest(array(m.Positions[i])) })
	}
	n := len(m.Positions)
	c := &coarse{pos: make([][3]float64, n), local: make([][3]float64, n), toLocal: make([]linear, n), nrm: make([][3]float64, n), root: make([][3]float64, n), tip: make([][3]float64, n), len: make([]float64, n), bare: make([]float64, n), line: make([]float64, n), laid: make([]bool, n), lift: make([]float64, n), idx: m.Indices, place: make([]uint32, n)}
	skinned := s.skinned()
	if skinned {
		c.joints, c.weights = make([][4]uint16, n), make([]math3d.Vec4, n)
	}
	for range s.morphs {
		c.morphPos, c.morphNrm = append(c.morphPos, make([]math3d.Vec3, n)), append(c.morphNrm, nil)
	}
	for i, p := range m.Positions {
		c.pos[i] = array(p)
		tri, bc := l.Tri[i], l.Bary[i]
		t := s.tris[tri]
		c.place[i] = s.weld[t.part][t.v[0]]
		joints, weights, inv := s.rest(t, bc, skinned)
		if skinned {
			c.joints[i], c.weights[i] = joints, weights
		}
		c.local[i] = array(inv.TransformPoint(p))
		for k := range 3 {
			c.toLocal[i][k] = [3]float64{float64(inv[4*k]), float64(inv[4*k+1]), float64(inv[4*k+2])}
		}
		over := 0.0
		for k, v := range t.v {
			c.nrm[i] = add(c.nrm[i], scale(s.normals[t.part][v], bc[k]))
			cv := &s.covers[t.part][v]
			c.len[i] += bc[k] * min(max(cv.Share, 0), 1)
			c.line[i] += bc[k] * cv.Line
			if cv.Laid {
				over += bc[k]
			}
			if cv.Share == 0 {
				c.bare[i] += bc[k]
			} else {
				c.bare[i] += bc[k] * cv.Bare
			}
		}
		c.nrm[i], c.laid[i] = unit(c.nrm[i]), over > 0.5
		own := s.color(t, bc)
		for k, v := range t.v {
			cv := &s.covers[t.part][v]
			root, tip := own, own
			if cv.Root != nil {
				root = *cv.Root
			}
			if cv.Tip != nil {
				tip = *cv.Tip
			}
			c.root[i], c.tip[i] = add(c.root[i], scale(root, bc[k])), add(c.tip[i], scale(tip, bc[k]))
		}
		for mi := range s.morphs {
			if mi >= len(s.targets[t.part]) {
				continue
			}
			mt := &s.targets[t.part][mi]
			c.morphPos[mi][i] = blend(mt.Positions, t.v, bc)
			if len(mt.Normals) > 0 {
				if c.morphNrm[mi] == nil {
					c.morphNrm[mi] = make([]math3d.Vec3, n)
				}
				c.morphNrm[mi][i] = blend(mt.Normals, t.v, bc)
			}
		}
	}
	return c, nil
}

// skinned reports whether any part of the drawable has a skeleton.
func (s *source) skinned() bool {
	for pi := range s.d.Parts {
		if scenecore5.SkinnedPart(s.d, pi) {
			return true
		}
	}
	return false
}

// rest is the joints and weights of a place between the corners of t, when the drawable is skinned, and the way from the world into the mesh's own space there.
func (s *source) rest(t srcTri, bc [3]float64, skinned bool) (joints [4]uint16, weights math3d.Vec4, inv math3d.Mat4) {
	world := s.d.Node.WorldMatrix()
	if scenecore5.SkinnedPart(s.d, t.part) {
		joints, weights = blendSkin(s.d.Parts[t.part].Skin, t.v, bc)
		world = scenecore2.BlendRestMatrix(joints, weights, s.jm)
	} else if skinned {
		// A rigid part of a skinned mesh has no joint of its own, and the coat's part has room for no vertex without one.
		weights.X = 1
		world = s.jm[0]
	}
	return joints, weights, inverse(world)
}

// local is the way from the world into the mesh's own space at a place with these joints and weights.
func (s *source) local(joints [4]uint16, weights math3d.Vec4) math3d.Mat4 {
	return inverse(scenecore2.BlendRestMatrix(joints, weights, s.jm))
}

func inverse(m math3d.Mat4) math3d.Mat4 {
	if inv, ok := m.Inverse(); ok {
		return inv
	}
	return math3d.Mat4Identity()
}

// under is the triangle of the mesh nearest p, furry or bare, with the barycentric coordinates of the place there and how far it is.
func (s *source) under(p [3]float64) (srcTri, [3]float64, float64) {
	ti, d := s.all.Closest(p, nil)
	t := s.all.Tris[ti]
	_, u, v := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	return s.allAt[ti], [3]float64{1 - u - v, u, v}, d
}

// nearest is the furry triangle nearest p, with the barycentric coordinates and the place there.
func (s *source) nearest(p [3]float64) (int32, [3]float64, [3]float64) {
	ti, _ := s.furry.Closest(p, nil)
	t := &s.world[ti]
	q, u, v := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	return ti, [3]float64{1 - u - v, u, v}, q
}

// onto is the place on the furry triangle ti nearest p.
func (s *source) onto(ti int32, p [3]float64) [3]float64 {
	t := &s.world[ti]
	q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	return q
}

// color is the linear base colour of the surface at a place of triangle t.
func (s *source) color(t srcTri, bc [3]float64) [3]float64 {
	p := &s.d.Parts[t.part]
	col := [4]float64{float64(p.Material.BaseColor.X), float64(p.Material.BaseColor.Y), float64(p.Material.BaseColor.Z), 1}
	vc := p.VertexColors
	if len(vc) != len(p.Mesh.Positions) {
		vc = p.Mesh.LinearColors
	}
	if len(vc) == len(p.Mesh.Positions) {
		var c [3]float64
		for k, v := range t.v {
			c = add(c, scale([3]float64{float64(vc[v].X), float64(vc[v].Y), float64(vc[v].Z)}, bc[k]))
		}
		for k := range 3 {
			col[k] *= c[k]
		}
	}
	if smp := s.colors[t.part]; smp != nil && len(p.Mesh.UVs) == len(p.Mesh.Positions) {
		var u, v float64
		for k, i := range t.v {
			u += bc[k] * float64(p.Mesh.UVs[i].X)
			v += bc[k] * float64(p.Mesh.UVs[i].Y)
		}
		tex := smp.Sample(u, v, true)
		for k := range 3 {
			col[k] *= tex[k]
		}
	}
	most := max(col[0], col[1], col[2])
	// Dark strands take nearly nothing away from pale fur, which they light in turn.
	gain := 1 + (s.gain-1)*max(1-most, 0)
	if s.bright > 1 {
		// Bright fur keeps its hue rather than turning white.
		gain = min(gain*(1+(s.bright-1)*(1-pale([3]float64{col[0], col[1], col[2]}))), max(0.95/max(most, 1e-6), gain))
		// What light reaches the skin under the locks has been from strand to strand, which deepens its colour: that is taken off here, or the short fur would glow between them.
		grey, share := 0.2126*col[0]+0.7152*col[1]+0.0722*col[2], s.grey*(2+pale([3]float64{col[0], col[1], col[2]}))/3
		for k := range 3 {
			col[k] += share * (grey - col[k])
		}
	}
	return scale([3]float64{col[0], col[1], col[2]}, gain)
}

func blend(vs []math3d.Vec3, v [3]int32, bc [3]float64) math3d.Vec3 {
	var out [3]float64
	for k, i := range v {
		if int(i) < len(vs) {
			out = add(out, scale(array(vs[i]), bc[k]))
		}
	}
	return vec3(out)
}

// blendSkin is the four strongest joints of a place between three vertices, their weights summing to 1.
func blendSkin(ps *scenemodel.PartSkin, v [3]int32, bc [3]float64) ([4]uint16, math3d.Vec4) {
	type influence struct {
		joint  uint16
		weight float64
	}
	var all []influence
	for k, i := range v {
		w := ps.Weights[i]
		for e, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
			if x <= 0 || bc[k] <= 0 {
				continue
			}
			j := ps.Joints[i][e]
			if at := slices.IndexFunc(all, func(a influence) bool { return a.joint == j }); at >= 0 {
				all[at].weight += bc[k] * float64(x)
			} else {
				all = append(all, influence{j, bc[k] * float64(x)})
			}
		}
	}
	slices.SortStableFunc(all, func(a, b influence) int {
		switch {
		case a.weight > b.weight:
			return -1
		case a.weight < b.weight:
			return 1
		}
		return int(a.joint) - int(b.joint)
	})
	all = all[:min(len(all), 4)]
	sum := 0.0
	for _, a := range all {
		sum += a.weight
	}
	var js [4]uint16
	var ws [4]float32
	for k, a := range all {
		js[k], ws[k] = a.joint, float32(a.weight/sum)
	}
	return js, math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
}

// mixSkin is the influences of a vertex the share of whose movement is that of influences b, and the rest that of a.
func mixSkin(ja [4]uint16, wa math3d.Vec4, jb [4]uint16, wb math3d.Vec4, share float64) ([4]uint16, math3d.Vec4) {
	if share <= 0 {
		return ja, wa
	}
	return blendSkin(&scenemodel.PartSkin{Joints: [][4]uint16{ja, jb}, Weights: []math3d.Vec4{wa, wb}}, [3]int32{0, 1, 1}, [3]float64{1 - share, share, 0})
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
