// Objects instanced on a mesh's vertices or faces and objects parented to vertices. This file was written from the Blender manual (Scene Layout > Object > Instancing > Vertices and Faces, Object > Parent > Vertex Parent) and from the world matrices Blender's Python API gives the instances (Depsgraph.object_instances) and the objects, matched by testdata/gen/make_instance_fixtures.py, without reference to Blender's source code.
package blend

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// The bits of Object.transflag that make a mesh object instance its children on its vertices or faces.
const (
	dupliVerts     = 1 << 4
	dupliRotate    = 1 << 5
	dupliFaces     = 1 << 9
	dupliFaceScale = 1 << 10
	// dupliRender is the bit of Object.duplicator_visibility_flag that shows the instancing object itself in renders.
	dupliRender = 1 << 1
)

// Dupli is one copy of an object that a mesh object instances on one of its vertices or faces: the object and the copy's world transform.
type Dupli struct {
	Object *Object
	World  Mat4
}

// duplis gives each mesh object that instances its children on its vertices or faces the copies Blender makes: per vertex or face and child, the child's world transform moved by the vertex or face centre's offset from the instancing object in the world, and, turned in the child's own frame, by the vertex normal when the object aligns its copies to it, or by each face's frame and, when the object scales them, its size. The children it instances are hidden where they are, as Blender hides them.
func (r *reader) duplis(objects []*Object) {
	for _, o := range objects {
		// An object that emits particles shows itself in renders as an instancing object does (Particles > Render > Show Emitter).
		if slices.ContainsFunc(o.Modifiers, func(md Modifier) bool { return md.Viewport && md.Kind == "particlesystem" }) {
			o.HideInstancer = o.Value.Int("duplicator_visibility_flag")&dupliRender == 0
		}
		flag := o.Value.Int("transflag")
		if flag&(dupliVerts|dupliFaces) == 0 || o.Type != "mesh" || o.Mesh == nil || len(o.Mesh.Positions) == 0 {
			continue
		}
		o.HideInstancer = o.Value.Int("duplicator_visibility_flag")&dupliRender == 0
		r.beforeModifiers(o, "the copies of its children are placed on its mesh")
		m := o.Mesh
		for _, c := range objects {
			if c.Parent != o || c == o {
				continue
			}
			c.InstancedBy = o
			if flag&dupliVerts != 0 {
				var normals [][3]float64
				if flag&dupliRotate != 0 {
					normals = m.vertexNormals()
				}
				for v := range m.Positions {
					rot := Identity()
					if normals != nil {
						rot = trackRotation(normals[v], int(c.Value.Int("trackflag")), int(c.Value.Int("upflag")))
					}
					o.Duplis = append(o.Duplis, Dupli{Object: c, World: dupliWorld(o, c, m.pos(int32(v)), rot)})
				}
				continue
			}
			faceScale := o.Value.Float("instance_faces_scale", "dupfacesca")
			for f := range m.Faces() {
				a, b := m.Face(f)
				if b-a < 3 {
					continue
				}
				var centre [3]float64
				for k := a; k < b; k++ {
					centre = add3(centre, m.pos(m.CornerVerts[k]))
				}
				centre = scale3(centre, 1/float64(b-a))
				n := m.faceNormal(f)
				x := sub3(m.pos(m.CornerVerts[a+1]), m.pos(m.CornerVerts[a]))
				x = norm3(sub3(x, scale3(n, dot3(x, n))))
				y := cross3(n, x)
				rot := Mat4{x[0], x[1], x[2], 0, y[0], y[1], y[2], 0, n[0], n[1], n[2], 0, 0, 0, 0, 1}
				if flag&dupliFaceScale != 0 {
					s := math.Sqrt(m.faceArea(f)) * faceScale
					rot = rot.Mul(Mat4{0: s, 5: s, 10: s, 15: 1})
				}
				o.Duplis = append(o.Duplis, Dupli{Object: c, World: dupliWorld(o, c, centre, rot)})
			}
		}
	}
}

// dupliWorld is the world transform of the copy of child c that instancing object o places at point p of its mesh, turned by rot in c's own frame.
func dupliWorld(o, c *Object, p [3]float64, rot Mat4) Mat4 {
	w := o.World.Point(p)
	off := [3]float64{w[0] - o.World[12], w[1] - o.World[13], w[2] - o.World[14]}
	out := c.World.Mul(rot)
	out[12] += off[0]
	out[13] += off[1]
	out[14] += off[2]
	return out
}

// trackRotation is the rotation that points an object's track axis (trackflag: X, Y, Z, -X, -Y, -Z) along direction d and its up axis (upflag: X, Y, Z) as near world +Z as it can, as Blender aligns instances to vertex normals. Along ±Z, where up has no direction left, it takes the rotation Blender gives (trackAlongZ).
func trackRotation(d [3]float64, track, up int) Mat4 {
	if track < 0 || track > 5 || up < 0 || up > 2 {
		return Identity()
	}
	axis := track % 3
	t := norm3(d)
	if t == ([3]float64{}) {
		return Identity()
	}
	if track >= 3 {
		t = scale3(t, -1)
	}
	u := sub3([3]float64{0, 0, 1}, scale3(t, t[2]))
	var cols [3][3]float64
	if l := math.Sqrt(dot3(u, u)); l > 1e-6 && axis != up {
		cols[axis], cols[up] = t, scale3(u, 1/l)
		third := 3 - axis - up
		// The third axis completes a right-handed frame: X = Y × Z, Y = Z × X, Z = X × Y.
		cols[third] = cross3(cols[(third+1)%3], cols[(third+2)%3])
	} else {
		side := 0
		if t[2] < 0 {
			side = 1
		}
		e, ok := trackAlongZ[[3]int{side, axis, up}]
		if !ok {
			return Identity()
		}
		for c := range 3 {
			for r := range 3 {
				cols[c][r] = float64(e[c*3+r])
			}
		}
	}
	return Mat4{cols[0][0], cols[0][1], cols[0][2], 0, cols[1][0], cols[1][1], cols[1][2], 0, cols[2][0], cols[2][1], cols[2][2], 0, 0, 0, 0, 1}
}

// trackAlongZ holds, by whether the track axis points along +Z (0) or -Z (1), the track axis (X, Y, Z) and the up axis, the rotation Blender's Python API gives for a direction along Z (Vector.to_track_quat), column by column.
var trackAlongZ = map[[3]int][9]int8{
	{0, 0, 1}: {0, 0, 1, -1, 0, 0, 0, -1, 0},
	{0, 0, 2}: {0, 0, 1, 0, 1, 0, -1, 0, 0},
	{0, 1, 0}: {0, -1, 0, 0, 0, 1, -1, 0, 0},
	{0, 1, 2}: {1, 0, 0, 0, 0, 1, 0, -1, 0},
	{0, 2, 0}: {-1, 0, 0, 0, -1, 0, 0, 0, 1},
	{0, 2, 1}: {-1, 0, 0, 0, -1, 0, 0, 0, 1},
	{1, 0, 1}: {0, 0, -1, 1, 0, 0, 0, -1, 0},
	{1, 0, 2}: {0, 0, -1, 0, 1, 0, 1, 0, 0},
	{1, 1, 0}: {0, 1, 0, 0, 0, -1, -1, 0, 0},
	{1, 1, 2}: {1, 0, 0, 0, 0, -1, 0, 1, 0},
	{1, 2, 0}: {0, -1, 0, -1, 0, 0, 0, 0, -1},
	{1, 2, 1}: {1, 0, 0, 0, -1, 0, 0, 0, -1},
}

// vertexParent is the transform a vertex parent gives its child: a move to the parent's vertex in the world for one vertex, or for three the parent's world transform times the frame of the triangle they make in its mesh, at their centroid, X along the first to the second and Z along the triangle's normal. ok is false when the parent has no such vertices.
func vertexParent(parent *Object, verts []int32) (Mat4, bool) {
	m := parent.Mesh
	if m == nil {
		return Identity(), false
	}
	for _, v := range verts {
		if v < 0 || int(v) >= len(m.Positions) {
			return Identity(), false
		}
	}
	if len(verts) == 1 {
		return polymesh.Translate(parent.World.Point(m.pos(verts[0]))), true
	}
	a, b, c := m.pos(verts[0]), m.pos(verts[1]), m.pos(verts[2])
	x := norm3(sub3(b, a))
	n := norm3(cross3(sub3(b, a), sub3(c, a)))
	y := cross3(n, x)
	o := scale3(add3(add3(a, b), c), 1.0/3)
	return parent.World.Mul(Mat4{x[0], x[1], x[2], 0, y[0], y[1], y[2], 0, n[0], n[1], n[2], 0, o[0], o[1], o[2], 1}), true
}

// beforeModifiers reports that what o's mesh places, said by what, is placed on the mesh before its modifiers, which Blender places it on after them, when o has a modifier on in the viewport that changes its mesh.
func (r *reader) beforeModifiers(o *Object, what string) {
	for _, md := range o.Modifiers {
		if md.Viewport && md.Kind != "armature" {
			r.warn("modifier", o.Name, "%s before its modifiers, where Blender places them after", what)
			return
		}
	}
}
