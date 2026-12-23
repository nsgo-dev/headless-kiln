package blendmod

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The flags of the Mesh Deform, Surface Deform and Laplacian Deform modifiers.
const (
	meshDeformInvert   = 1
	meshDeformDynamic  = 2
	surfaceBound       = 1
	surfaceInvert      = 2
	surfaceSparse      = 4
	laplacianDefBound  = 1
	surfaceModeTri     = 0
	surfaceModePolygon = 1
	surfaceModeCentred = 2
)

// MeshDeform is the Mesh Deform modifier with its bind data, as Blender's evaluated meshes show it. Binding stores, for each vertex, weights over the cage's vertices and the cage's vertices as they were; each vertex moves by the weighted mean of how far the cage's vertices have moved since, turned and scaled from the cage's space into the object's by the two objects' current transforms, so moving the cage object alone moves nothing. The vertex group weight blends each vertex between where it was and where it goes. An unbound modifier leaves the mesh as it is, as Blender does; a dynamic bind, a cage with modifiers or shape keys of its own, and a mesh or cage whose vertex count has changed since binding are errors.
func MeshDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	cage := md.Objects["object"]
	bound := v.Float32s("bindcagecos")
	if cage == nil || cage.Mesh == nil || bound == nil {
		return m, nil
	}
	flag := v.Int("flag")
	switch {
	case flag&meshDeformDynamic != 0:
		return nil, errors.New("a dynamic bind is not evaluated")
	case hasModifiers(cage) || len(cage.Mesh.ShapeKeys) > 0:
		return nil, errors.New("a cage with modifiers or shape keys of its own is not evaluated")
	case int(v.Int("totvert")) != len(m.Positions):
		return nil, errors.New("a mesh whose vertex count changed since it was bound is not evaluated")
	case int(v.Int("totcagevert")) != len(cage.Mesh.Positions) || len(bound) < 3*len(cage.Mesh.Positions):
		return nil, errors.New("a cage whose vertex count changed since it was bound is not evaluated")
	}
	influences := v.Elems("bindinfluences")
	offsets := v.Int32s("bindoffsets")
	if len(offsets) < len(m.Positions)+1 {
		return nil, errors.New("the bind data is incomplete")
	}
	// The bound cage positions are in the space the bind matrix takes the cage's to.
	var bindMat blend.Mat4
	copy(bindMat[:], v.Floats("bindmat"))
	unbind, ok := bindMat.Inverse()
	if !ok {
		return nil, errors.New("the bind matrix is singular")
	}
	moves := make([][3]float64, len(cage.Mesh.Positions))
	for c, p := range cage.Mesh.Positions {
		rest := unbind.Point([3]float64{float64(bound[3*c]), float64(bound[3*c+1]), float64(bound[3*c+2])})
		moves[c] = sub(f64(p), rest)
	}
	_, toObject := localTo(o, cage)
	weights := groupWeights(o, m, v.String("defgrp_name"), flag&meshDeformInvert != 0)
	disp := make([][3]float64, len(m.Positions))
	for i := range disp {
		var sum float64
		var d [3]float64
		for k := offsets[i]; k < offsets[i+1] && int(k) < len(influences); k++ {
			c, w := int(influences[k].Int("vertex")), influences[k].Float("weight")
			if c < 0 || c >= len(moves) {
				continue
			}
			sum += w
			d = add(d, scale3(moves[c], w))
		}
		if sum != 0 {
			disp[i] = scale3(toObject.Vector(d), weightAt(weights, i)/sum)
		}
	}
	return moved(m, func(i int, p [3]float64) [3]float64 { return add(p, disp[i]) }), nil
}

// SurfaceDeform is the Surface Deform modifier with its bind data, as Blender's evaluated meshes show it. Binding stores, for each vertex, a set of places on the target's faces, each a weighted sum of a face's vertices (all of a polygon's, three of them, or two and the polygon's centre), its distance along the face's normal and its influence. A vertex goes to the influence-weighted mean of those places on the target as it is now, each off its face along the face's Newell normal by its distance, taken into the object's space by the transform the objects had when it was bound, so moving the target object alone moves nothing. The strength and the vertex group weight blend each vertex between where it was and where it goes, and a vertex a sparse bind left out stays put. An unbound modifier leaves the mesh as it is, as Blender does; a target with modifiers or shape keys of its own, or whose vertex or face count has changed since binding, is an error.
func SurfaceDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	target := md.Objects["target"]
	flags := v.Int("flags")
	verts := v.Elems("verts")
	if target == nil || target.Mesh == nil || flags&surfaceBound == 0 || verts == nil {
		return m, nil
	}
	switch {
	case hasModifiers(target) || len(target.Mesh.ShapeKeys) > 0:
		return nil, errors.New("a target with modifiers or shape keys of its own is not evaluated")
	case int(v.Int("target_verts_num")) != len(target.Mesh.Positions) || int(v.Int("numpoly")) != target.Mesh.Faces():
		return nil, errors.New("a target whose vertex or face count changed since it was bound is not evaluated")
	case int(v.Int("num_mesh_verts")) != len(m.Positions):
		return nil, errors.New("a mesh whose vertex count changed since it was bound is not evaluated")
	}
	var toObject blend.Mat4
	copy(toObject[:], v.Floats("mat"))
	tp := make([][3]float64, len(target.Mesh.Positions))
	for i, p := range target.Mesh.Positions {
		tp[i] = toObject.Point(f64(p))
	}
	goal := make([][3]float64, len(m.Positions))
	bound := make([]bool, len(m.Positions))
	for _, sv := range verts {
		i := int(sv.Int("vertex_idx"))
		if i < 0 || i >= len(goal) {
			continue
		}
		var acc [3]float64
		var total float64
		for _, b := range sv.Elems("binds") {
			p, ok := surfacePlace(b, tp)
			if !ok {
				continue
			}
			inf := b.Float("influence")
			acc = add(acc, scale3(p, inf))
			total += inf
		}
		if total != 0 {
			goal[i], bound[i] = scale3(acc, 1/total), true
		}
	}
	strength := v.Float("strength")
	weights := groupWeights(o, m, v.String("defgrp_name"), flags&surfaceInvert != 0)
	return moved(m, func(i int, p [3]float64) [3]float64 {
		if !bound[i] {
			return p
		}
		return lerp3(p, goal[i], strength*weightAt(weights, i))
	}), nil
}

// surfacePlace is where one bind record puts its vertex on the target's vertices tp, false for a record naming vertices the target lacks.
func surfacePlace(b blend.Value, tp [][3]float64) ([3]float64, bool) {
	inds := b.Int32s("vert_inds")
	ws := b.Float32s("vert_weights")
	pts := make([][3]float64, len(inds))
	var centre [3]float64
	for k, ix := range inds {
		if ix < 0 || int(ix) >= len(tp) {
			return [3]float64{}, false
		}
		pts[k] = tp[ix]
		centre = add(centre, pts[k])
	}
	if len(pts) < 3 {
		return [3]float64{}, false
	}
	centre = scale3(centre, 1/float64(len(pts)))
	var normal [3]float64
	for k := range pts {
		normal = add(normal, cross(pts[k], pts[(k+1)%len(pts)]))
	}
	normal = unit(normal)
	var p [3]float64
	switch b.Int("mode") {
	case surfaceModePolygon:
		if len(ws) < len(pts) {
			return [3]float64{}, false
		}
		for k := range pts {
			p = add(p, scale3(pts[k], float64(ws[k])))
		}
	case surfaceModeTri, surfaceModeCentred:
		if len(ws) < 3 {
			return [3]float64{}, false
		}
		third := pts[2]
		if b.Int("mode") == surfaceModeCentred {
			third = centre
		}
		p = add(add(scale3(pts[0], float64(ws[0])), scale3(pts[1], float64(ws[1]))), scale3(third, float64(ws[2])))
	default:
		return [3]float64{}, false
	}
	return add(p, scale3(normal, b.Float("normal_dist"))), true
}

// LaplacianDeform is the Laplacian Deform modifier: unbound, it leaves the mesh as it is, as Blender does; bound, it is an error.
func LaplacianDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	if md.Value.Int("flag")&laplacianDefBound == 0 {
		return m, nil
	}
	return nil, errors.New("a bound Laplacian Deform is not evaluated")
}
