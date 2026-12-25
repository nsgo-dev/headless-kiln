package sceneimport

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// geometryNodesDraws adds to node n of mesh or Curves object o what its Geometry Nodes modifiers make beside its mesh, or its curves: their point cloud as points, as a point cloud object draws, and each instance as a child node at the instance's transform, drawing the instanced mesh, made once however many instances place it, or the instanced object as it draws itself, both unskinned; an instanced mesh whose transform shears, which a node cannot keep, is drawn moved by it instead. Blender's glTF exporter likewise writes each instance as a node of its own.
func (bi *blendImport) geometryNodesDraws(o *blend.Object, n *ixNode) {
	m := bi.modifiedMeshes[o]
	if m == nil {
		return
	}
	// A Curves object's node draws its curves as lines, and a GLB node holds one mesh, so the mesh and points its modifiers make are drawn by child nodes, <object>.mesh and <object>.points.
	if o.Curves != nil && len(m.Positions) > 0 {
		d := bi.meshDraw(o, m)
		d.skin, d.morph = nil, nil
		n.kids = append(n.kids, &ixNode{name: o.Name + ".mesh", m: polymesh.Identity(), draws: []ixDraw{d}})
	}
	if m.Points != nil && len(m.Points.Positions) > 0 {
		d, ok := bi.pointCloud(o, m.Points)
		if !ok {
			// No point has a finite position.
		} else if o.Curves != nil {
			n.kids = append(n.kids, &ixNode{name: o.Name + ".points", m: polymesh.Identity(), draws: []ixDraw{d}})
		} else {
			n.draws = append(n.draws, d)
		}
	}
	for i, mi := range m.Instances {
		kid := &ixNode{name: fmt.Sprintf("%s.instance.%d", o.Name, i), m: mi.Transform}
		var d ixDraw
		ok := false
		switch {
		case mi.Mesh != nil && shears(mi.Transform) && mi.Transform.Det3() > 0:
			// A node keeps no shear, so the instance's mesh is moved into the node's space instead.
			kid.m = polymesh.Identity()
			d, ok = bi.meshDraw(o, sheared(mi.Mesh, mi.Transform)), true
			d.skin, d.morph = nil, nil
		case mi.Mesh != nil:
			if d, ok = bi.instanceDraws[mi.Mesh]; !ok {
				d, ok = bi.meshDraw(o, mi.Mesh), true
				d.skin, d.morph = nil, nil
				bi.instanceDraws[mi.Mesh] = d
			}
		case mi.Object != nil:
			if d, ok = bi.draw(mi.Object); ok && d.skin != nil {
				d.skin = nil
			}
		}
		if ok {
			kid.draws = append(kid.draws, d)
		}
		n.kids = append(n.kids, kid)
	}
}

// shears reports whether m's linear part has axes that are not at right angles, which a node's translation, rotation and scale cannot keep.
func shears(m polymesh.Mat4) bool {
	c := [3][3]float64{{m[0], m[1], m[2]}, {m[4], m[5], m[6]}, {m[8], m[9], m[10]}}
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	for i := range 3 {
		for j := i + 1; j < 3; j++ {
			if math.Abs(dot(c[i], c[j])) > 1e-6*math.Sqrt(dot(c[i], c[i])*dot(c[j], c[j])) {
				return true
			}
		}
	}
	return false
}

// sheared is a copy of m with its positions and free custom normals moved by t.
func sheared(m *blend.Mesh, t polymesh.Mat4) *blend.Mesh {
	out := *m
	out.Positions = make([][3]float32, len(m.Positions))
	for i, p := range m.Positions {
		q := t.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		out.Positions[i] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
	}
	if m.CustomNormals != nil {
		out.CustomNormals = make([][3]float32, len(m.CustomNormals))
		for i, n := range m.CustomNormals {
			q := t.Normal([3]float64{float64(n[0]), float64(n[1]), float64(n[2])})
			out.CustomNormals[i] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
		}
	}
	return &out
}
