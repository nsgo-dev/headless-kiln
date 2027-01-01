package meshformula

import (
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// place puts res's vertices at pos in the world and gives them the normals, tangents and morph targets that follow.
func (r *run) place(res *result, pos []vec3, flipped bool, before, morphed [][][]vec3, k int) error {
	s := res.s
	moves, normals := r.sets(tX, tZ), r.sets(tNX, tNZ)
	mats := s.mats
	reweighted := false
	if res.skin != s.skin && !s.d.Skin.WorldSpace {
		// New weights move a vertex whose rest pose is not the bind pose; it stays where it was, so it is stored from its new joints' side.
		jm := scenecore2.SkinRestJointMatrices(s.d.Skin)
		mats = make([]math3d.Mat4, len(s.mats))
		for v := range mats {
			mats[v] = scenecore2.BlendRestMatrix(res.skin.Joints[v], res.skin.Weights[v], jm)
			reweighted = reweighted || !mats[v].ApproxEqual(s.mats[v], 1e-6)
		}
		if !reweighted {
			mats = s.mats
		}
	}
	if flipped {
		tris := make([][3]int, len(res.tris))
		for t, tri := range res.tris {
			tris[t] = [3]int{tri[0], tri[2], tri[1]}
		}
		res.tris = tris
	}
	if !moves && !normals && !reweighted {
		return nil
	}
	res.touched = true
	inv := make([]math3d.Mat4, len(mats))
	for v := range mats {
		if v > 0 && mats[v] == mats[v-1] {
			inv[v] = inv[v-1]
			continue
		}
		m, ok := mats[v].Inverse()
		if !ok || math.Abs(float64(mats[v].Mat3().Det())) < scenecore2.SkinSingularDet {
			return fmt.Errorf("%s: its transform or a joint's flattens the mesh at x %.4g, y %.4g, z %.4g, so an edit there has no way back to the mesh; apply the scale first", s.d.Node.Name, s.pos[v][0], s.pos[v][1], s.pos[v][2])
		}
		inv[v] = m
	}
	toLocalNormal := func(v int, n vec3) vec3 { return unit(toVec(mats[v].Mat3().Transpose().MulVec3(fromVec(n)))) }
	group := s.group
	if s.src != nil && r.scope.on != Vertex && moves {
		// Corners that moved apart no longer share a normal.
		type key struct {
			group int
			at    scenecore3.QuantVert
		}
		index := map[key]int{}
		group = make([]int, len(s.group))
		for v, g := range s.group {
			at := key{g, scenecore5.QuantizeWorld(fromVec(pos[v]))}
			i, ok := index[at]
			if !ok {
				i = len(index)
				index[at] = i
			}
			group[v] = i
		}
	}
	geo := &surface{tris: s.tris}
	turned := &surface{tris: s.tris}
	if flipped {
		turned.tris = make([][3]int, len(s.tris))
		for t, tri := range s.tris {
			turned.tris[t] = [3]int{tri[0], tri[2], tri[1]}
		}
	}
	// carry returns the normals n, of the shape at from, on the shape at to: each turned as the surface under it turned.
	carry := func(from, to []vec3, n []vec3) ([]vec3, []func(vec3) vec3) {
		a, b := geo.groupNormals(from, group), turned.groupNormals(to, group)
		turn := make([]func(vec3) vec3, len(a))
		for g := range a {
			if a[g] != b[g] && a[g] != (vec3{}) && b[g] != (vec3{}) {
				turn[g] = rotation(a[g], b[g])
			}
		}
		out := make([]vec3, len(n))
		for v, nv := range n {
			out[v] = nv
			if f := turn[group[v]]; f != nil {
				out[v] = unit(f(nv))
			}
			if out[v] == (vec3{}) {
				out[v] = b[group[v]]
			}
		}
		return out, turn
	}
	world := s.normal
	res.mesh.Positions = slices.Clone(res.mesh.Positions)
	res.mesh.Normals = slices.Clone(res.mesh.Normals)
	for v := range pos {
		if pos[v] != s.pos[v] || reweighted {
			res.mesh.Positions[v] = inv[v].TransformPoint(fromVec(pos[v]))
		}
	}
	if moves {
		var turn []func(vec3) vec3
		world, turn = carry(s.pos, pos, s.normal)
		if res.mesh.Tangents != nil {
			res.mesh.Tangents = slices.Clone(res.mesh.Tangents)
			for v, t := range res.mesh.Tangents {
				f := turn[group[v]]
				if f == nil && !flipped {
					continue
				}
				d := toVec(s.mats[v].TransformDir(t.XYZ()))
				if f != nil {
					d = f(d)
				}
				d = unit(sub(d, scale(world[v], dot(d, world[v]))))
				l := unit(toVec(inv[v].TransformDir(fromVec(d))))
				w := t.W
				if flipped {
					w = -w
				}
				res.mesh.Tangents[v] = fromVec(l).Vec4(w)
			}
		}
	}
	base := world
	if normals {
		set, err := r.setNormals(s, world)
		if err != nil {
			return err
		}
		world = set
	}
	for v := range world {
		if world[v] != s.normal[v] || reweighted {
			res.mesh.Normals[v] = fromVec(toLocalNormal(v, world[v]))
		}
	}
	if len(s.morphs) == 0 {
		return nil
	}
	if !moves && !reweighted {
		return nil
	}
	res.morphs = slices.Clone(s.morphs)
	for t := range res.morphs {
		mt := &res.morphs[t]
		old := s.morphs[t]
		from, to := s.pos, pos
		if moves {
			from, to = before[t][k], morphed[t][k]
		} else {
			from = make([]vec3, len(s.pos))
			for v, dp := range old.Positions {
				from[v] = add(s.pos[v], toVec(s.mats[v].TransformDir(dp)))
			}
			to = from
		}
		mt.Positions = make([]math3d.Vec3, len(pos))
		for v := range pos {
			mt.Positions[v] = inv[v].TransformDir(fromVec(sub(to[v], pos[v])))
		}
		if old.Normals != nil && !normals {
			n := make([]vec3, len(pos))
			for v := range pos {
				n[v] = s.toWorldNormal(v, toVec(s.mesh.Normals[v].Add(old.Normals[v])))
			}
			n, _ = carry(from, to, n)
			mt.Normals = make([]math3d.Vec3, len(pos))
			for v := range pos {
				if n[v] != base[v] {
					mt.Normals[v] = fromVec(toLocalNormal(v, n[v])).Sub(res.mesh.Normals[v])
				}
			}
		}
		// The tangents of a morphed shape are derived from it.
		mt.Tangents = nil
	}
	return nil
}

// setNormals returns world with the components the formulas set.
func (r *run) setNormals(s *surface, world []vec3) ([]vec3, error) {
	on := r.scope.on
	out := slices.Clone(world)
	for v := range s.pos {
		p, n := s.pos[v], s.normal[v]
		if on == Face {
			_, c := s.face(v)
			p = scale(add(add(s.pos[c[0]], s.pos[c[1]]), s.pos[c[2]]), 1.0/3)
			n = unit(cross(sub(s.pos[c[1]], s.pos[c[0]]), sub(s.pos[c[2]], s.pos[c[0]])))
		}
		r.load(s, v, p, n)
		m, err := r.mask(s, v)
		if err != nil {
			return nil, err
		}
		for i := range r.rules {
			for _, t := range r.rules[i].targets {
				if t < tNX || t > tNZ {
					continue
				}
				old := world[v][t-tNX]
				val, err := r.value(i, old, m, s, v)
				if err != nil {
					return nil, err
				}
				r.note(i, s, old, val)
				out[v][t-tNX] = val
			}
		}
		if u := unit(out[v]); u != (vec3{}) {
			out[v] = u
		} else {
			return nil, fmt.Errorf("the formulas for nx, ny and nz give %s a normal of no length at x %.4g, y %.4g, z %.4g", s.d.Node.Name, p[0], p[1], p[2])
		}
	}
	return out, nil
}

// compact drops the vertices no triangle of res uses and joins the corners of one vertex that are still the same.
func (res *result) compact() {
	s := res.s
	n := len(s.src)
	cut := len(res.tris) != len(s.tris)
	index := make([]int, n)
	for v := range index {
		index[v] = -1
	}
	var keep []int
	if s.corners {
		same := map[string]int{}
		var key []byte
		f := func(xs ...float32) {
			for _, x := range xs {
				key = binary.LittleEndian.AppendUint32(key, math.Float32bits(x))
			}
		}
		v3 := func(p math3d.Vec3) { f(p.X, p.Y, p.Z) }
		var customs []string
		for name := range res.mesh.Custom {
			customs = append(customs, name)
		}
		slices.Sort(customs)
		for _, t := range res.tris {
			for _, v := range t {
				if index[v] >= 0 {
					continue
				}
				key = binary.LittleEndian.AppendUint32(key[:0], uint32(s.src[v]))
				v3(res.mesh.Positions[v])
				v3(res.mesh.Normals[v])
				if res.mesh.UVs != nil {
					f(res.mesh.UVs[v].X, res.mesh.UVs[v].Y)
				}
				if res.mesh.UV2s != nil {
					f(res.mesh.UV2s[v].X, res.mesh.UV2s[v].Y)
				}
				if res.mesh.Tangents != nil {
					f(res.mesh.Tangents[v].X, res.mesh.Tangents[v].Y, res.mesh.Tangents[v].Z, res.mesh.Tangents[v].W)
				}
				if res.colors != nil {
					f(res.colors[v].X, res.colors[v].Y, res.colors[v].Z, res.colors[v].W)
				}
				if res.skin != nil {
					w := res.skin.Weights[v]
					f(w.X, w.Y, w.Z, w.W)
					for _, j := range res.skin.Joints[v] {
						key = binary.LittleEndian.AppendUint16(key, j)
					}
				}
				for _, name := range customs {
					a := res.mesh.Custom[name]
					f(a.Data[v*a.Components : (v+1)*a.Components]...)
				}
				for _, mt := range res.morphs {
					v3(mt.Positions[v])
					if mt.Normals != nil {
						v3(mt.Normals[v])
					}
				}
				i, ok := same[string(key)]
				if !ok {
					i = len(keep)
					same[string(key)] = i
					keep = append(keep, v)
				}
				index[v] = i
			}
		}
	} else if cut {
		used := make([]bool, n)
		for _, t := range res.tris {
			used[t[0]], used[t[1]], used[t[2]] = true, true, true
		}
		for v, u := range used {
			if u {
				index[v] = len(keep)
				keep = append(keep, v)
			}
		}
	} else {
		for v := range n {
			index[v] = v
			keep = append(keep, v)
		}
	}
	groups := res.mesh.Groups
	res.mesh = takeVerts(res.mesh, keep)
	res.mesh.Groups = groups
	res.colors, res.morphs = take(res.colors, keep, n), takeMorphs(res.morphs, keep, n)
	if res.skin != nil {
		res.skin = &scenemodel.PartSkin{Joints: take(res.skin.Joints, keep, n), Weights: take(res.skin.Weights, keep, n)}
	}
	res.mesh.Indices = make([]uint32, 0, 3*len(res.tris))
	for t, tri := range res.tris {
		res.tris[t] = [3]int{index[tri[0]], index[tri[1]], index[tri[2]]}
		res.mesh.Indices = append(res.mesh.Indices, uint32(index[tri[0]]), uint32(index[tri[1]]), uint32(index[tri[2]]))
	}
	res.mesh.Faces = res.faces
	// Part.VertexColors is the colour set of a part; a second copy in the mesh would say something else.
	if res.colors != nil {
		res.mesh.LinearColors, res.mesh.Colors = nil, nil
	}
}

// write stores what done holds in b.
func write(b *scenemodel.Built, done []*result) error {
	type shared struct {
		id   uint32
		part *scenemodel.Part
	}
	weights := map[*scenemodel.Drawable][]float32{}
	levelWeights := map[*scenemodel.Drawable][][]float32{}
	was := map[uint32][]shared{}
	var order []*scenemodel.Drawable
	ids := map[*result]uint32{}
	for _, res := range done {
		d := res.s.d
		if !res.touched {
			res.mesh.Positions = make([]math3d.Vec3, len(d.Parts[res.s.part].Mesh.Positions))
			continue
		}
		if !slices.Contains(order, d) {
			order = append(order, d)
			weights[d] = d.MorphWeights()
			for level := range d.LODNodes {
				levelWeights[d] = append(levelWeights[d], d.LODMorphWeights(level))
			}
		}
		res.tris = slices.Clone(res.tris)
		reweighted := res.skin != res.s.skin
		res.compact()
		if lv := res.s.lod(); lv != nil {
			lv.Mesh, lv.VertexColors, lv.Skin = res.mesh, res.colors, res.skin
			if reweighted {
				// The level may now use joints its smaller skeleton lacks.
				lv.SkinJoints = nil
			}
			continue
		}
		p := &d.Parts[res.s.part]
		ids[res] = p.MeshID
		p.Mesh, p.VertexColors, p.Skin = res.mesh, res.colors, res.skin
		if len(p.LODs) > 0 {
			p.LODs[0].Mesh, p.LODs[0].VertexColors, p.LODs[0].Skin = p.Mesh, p.VertexColors, p.Skin
		}
	}
	for _, d := range order {
		b.GeometryChanged(d)
	}
	// The targets of the parts name the drawable's, so they go before those of the levels.
	for _, coarse := range []bool{false, true} {
		for _, res := range done {
			s := res.s
			if !res.touched || len(res.morphs) == 0 || len(res.tris) == 0 || coarse != (s.level > 0) {
				continue
			}
			var err error
			switch {
			case s.level == 0:
				err = s.d.SetMorphTargets(s.part, res.morphs)
			case s.extra >= 0:
				err = s.d.SetLODExtraMorphTargets(s.part, s.level, s.extra, res.morphs)
			default:
				err = s.d.SetLODMorphTargets(s.part, s.level, res.morphs)
			}
			if err != nil {
				return fmt.Errorf("%s morph targets: %w", s.d.Object, err)
			}
		}
	}
	for _, d := range order {
		if weights[d] == nil {
			continue
		}
		if err := d.SetMorphWeights(weights[d]); err != nil {
			return err
		}
		for level, w := range levelWeights[d] {
			if w != nil {
				if err := d.SetLODMorphWeights(level, w); err != nil {
					return err
				}
			}
		}
	}
	// Parts that drew one mesh and still have the same one go on sharing it.
	for _, res := range done {
		id, ok := ids[res]
		if !ok || len(res.morphs) > 0 {
			continue
		}
		p := &res.s.d.Parts[res.s.part]
		if len(p.LODs) > 0 {
			continue
		}
		at := slices.IndexFunc(was[id], func(o shared) bool {
			return reflect.DeepEqual(o.part.Mesh, p.Mesh) && slices.Equal(o.part.VertexColors, p.VertexColors) && reflect.DeepEqual(o.part.Skin, p.Skin)
		})
		if at >= 0 {
			p.MeshID, p.Mesh = was[id][at].part.MeshID, was[id][at].part.Mesh
		} else {
			was[id] = append(was[id], shared{id, p})
		}
	}
	// A part whose every triangle was deleted leaves the model; a coarser level without any hides the part there.
	for _, d := range order {
		n := len(d.Parts)
		d.Parts = slices.DeleteFunc(d.Parts, func(p scenemodel.Part) bool { return len(p.Mesh.Indices) == 0 })
		if n != len(d.Parts) && len(d.LODNodes) > 0 {
			b.GeometryChanged(d)
		}
	}
	return nil
}
