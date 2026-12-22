package blend

// The UV Project and UV Warp modifiers. This file was written from the Blender manual (Modeling > Modifiers > Edit > UV Project and UV Warp) and from the UVs Blender's Python API reports for meshes evaluated with each setting, fitted numerically, without reference to Blender's source code.

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// uvLayer returns the index of the UV map named name, the active one for an empty name, -1 if there is none.
func (m *Mesh) uvLayer(name string) int {
	if name == "" {
		if len(m.UVs) == 0 {
			return -1
		}
		return 0
	}
	return slices.IndexFunc(m.UVs, func(u UVMap) bool { return u.Name == name })
}

// withUVs returns m with UV map i replaced by data.
func (m *Mesh) withUVs(i int, data [][2]float32) *Mesh {
	out := *m
	out.UVs = slices.Clone(m.UVs)
	out.UVs[i] = UVMap{Name: m.UVs[i].Name, Data: data}
	return &out
}

// uvProjectModifier projects each face's corners through a projector object into the UV map: through a camera's lens, by perspective or orthographically, fitted to the image's width or height as the camera's sensor fit says, stretched by the aspect ratio, divided by the scale and moved by the camera's shift, or for any other object straight down its Z axis, its X and Y from -1 to 1 filling the map from 0 to 1. With several projectors each face takes the one whose Z axis is nearest its normal.
func uvProjectModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	layer := m.uvLayer(v.String("uvlayer_name"))
	if layer < 0 {
		return m, nil
	}
	var projectors []*Object
	for i := range int(v.Int("num_projectors")) {
		if p := md.Objects[fmt.Sprintf("projectors[%d]", i)]; p != nil {
			projectors = append(projectors, p)
		}
	}
	if len(projectors) == 0 {
		return m, nil
	}
	aspect := [2]float64{v.Float("aspectx"), v.Float("aspecty")}
	scale := [2]float64{v.Float("scalex"), v.Float("scaley")}
	if aspect[0] <= 0 || aspect[1] <= 0 || scale[0] == 0 || scale[1] == 0 {
		return nil, errors.New("a zero aspect or scale is not evaluated")
	}
	type lens struct {
		view Mat4
		axis [3]float64
		cam  *Camera
	}
	lenses := make([]lens, len(projectors))
	for i, p := range projectors {
		inv, ok := p.World.Inverse()
		if !ok {
			return nil, fmt.Errorf("projector %s has a singular transform", p.Name)
		}
		lenses[i] = lens{view: inv.Mul(o.World), axis: norm3(p.World.Vector([3]float64{0, 0, 1}))}
		if p.Type == "camera" && p.Camera != nil {
			c := p.Camera
			if c.Panoramic {
				return nil, fmt.Errorf("camera %s: a panoramic lens is not evaluated", p.Name)
			}
			lenses[i].cam = c
		}
	}
	data := slices.Clone(m.UVs[layer].Data)
	for f := range m.Faces() {
		l := lenses[0]
		if len(lenses) > 1 {
			n := norm3(o.World.Vector(m.faceNormal(f)))
			best := math.Inf(-1)
			for _, c := range lenses {
				if d := dot3(n, c.axis); d > best {
					best, l = d, c
				}
			}
		}
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			q := l.view.Point(m.pos(m.CornerVerts[c]))
			x, y := q[0], q[1]
			if l.cam != nil {
				if l.cam.Ortho {
					half := l.cam.OrthoScale / 2
					x, y = x/half, y/half
				} else {
					sensor := l.cam.SensorX
					if l.cam.SensorFit == 2 {
						sensor = l.cam.SensorY
					}
					half := sensor / 2 / l.cam.Lens
					x, y = x/-q[2]/half, y/-q[2]/half
				}
				// The lens spans the image's width when the camera fits its sensor horizontally, or automatically to an image at least as wide as it is tall, and its height otherwise; the shift is in those units too.
				shift := [2]float64{l.cam.ShiftX, l.cam.ShiftY}
				if l.cam.SensorFit == 1 || (l.cam.SensorFit == 0 && aspect[0] >= aspect[1]) {
					y *= aspect[0] / aspect[1]
					shift[1] *= aspect[0] / aspect[1]
				} else {
					x *= aspect[1] / aspect[0]
					shift[0] *= aspect[1] / aspect[0]
				}
				x, y = x/scale[0]-2*shift[0], y/scale[1]-2*shift[1]
			}
			data[c] = [2]float32{float32(x*0.5 + 0.5), float32(y*0.5 + 0.5)}
		}
	}
	return m.withUVs(layer, data), nil
}

// The UV Warp modifier's stored settings.
const uvWarpInvertGroup = 1

// uvWarpModifier moves the UV map about its centre: by the offset, turned by the rotation, scaled, then by the transform from the From object (or bone) to the To one, its two chosen axes taken as U and V, mixed in by the vertex group's weights.
func uvWarpModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	layer := m.uvLayer(v.String("uvlayer_name"))
	if layer < 0 {
		return m, nil
	}
	centre := v.Floats("center")
	offset, scale := v.Floats("offset"), v.Floats("scale")
	if len(centre) < 2 || len(offset) < 2 || len(scale) < 2 {
		return nil, errors.New("the UV Warp settings are missing")
	}
	rot := v.Float("rotation")
	// warp is the 2D affine transform the objects give: rows u and v, the last column the move.
	warp := [2][3]float64{{1, 0, 0}, {0, 1, 0}}
	from, err := warpSpace(md.Objects["object_src"], v.String("bone_src"))
	if err != nil {
		return nil, err
	}
	to, err := warpSpace(md.Objects["object_dst"], v.String("bone_dst"))
	if err != nil {
		return nil, err
	}
	if from != nil && to != nil {
		inv, ok := to.Inverse()
		if !ok {
			return nil, errors.New("the To transform is singular")
		}
		t := inv.Mul(*from)
		axes := [2]int{int(v.Int("axis_u")), int(v.Int("axis_v"))}
		for r, i := range axes {
			for c, j := range axes {
				warp[r][c] = t[j*4+i]
			}
			warp[r][2] = t[12+i]
		}
	}
	weights, _, hasGroup := groupMembers(o, m, v.String("vgroup_name"))
	sin, cos := math.Sincos(rot)
	data := slices.Clone(m.UVs[layer].Data)
	for c, uv := range data {
		x, y := float64(uv[0])-centre[0]+offset[0], float64(uv[1])-centre[1]+offset[1]
		x, y = cos*x-sin*y, sin*x+cos*y
		x, y = x*scale[0], y*scale[1]
		x, y = warp[0][0]*x+warp[0][1]*y+warp[0][2]+centre[0], warp[1][0]*x+warp[1][1]*y+warp[1][2]+centre[1]
		if hasGroup {
			w := weights[m.CornerVerts[c]]
			if v.Int("flag")&uvWarpInvertGroup != 0 {
				w = 1 - w
			}
			x = float64(uv[0]) + (x-float64(uv[0]))*w
			y = float64(uv[1]) + (y-float64(uv[1]))*w
		}
		data[c] = [2]float32{float32(x), float32(y)}
	}
	return m.withUVs(layer, data), nil
}

// warpSpace returns the world transform of a UV Warp end: the object's, or with a bone named the bone's posed transform in the armature object's world; nil for no object.
func warpSpace(ob *Object, bone string) (*Mat4, error) {
	if ob == nil {
		return nil, nil
	}
	w := ob.World
	if bone == "" || ob.Armature == nil {
		return &w, nil
	}
	i := ob.Armature.boneIndex(bone)
	if i < 0 {
		return nil, fmt.Errorf("armature %s has no bone %s", ob.Name, bone)
	}
	t := w.Mul(posedBone(ob, ob.Armature.Bones[i]))
	return &t, nil
}

// posedBone returns bone b's transform in armature object ob's space as its pose bones' transforms (Object.Pose) place it: its rest transform relative to its parent's, times its pose, under its parent's posed transform. Constraints are not evaluated; the pose matrices the file stores may predate the pose, so they are not read.
func posedBone(ob *Object, b *Bone) Mat4 {
	local := b.Rest
	parent := Identity()
	if b.Parent != nil {
		if inv, ok := b.Parent.Rest.Inverse(); ok {
			local = inv.Mul(b.Rest)
		}
		parent = posedBone(ob, b.Parent)
	}
	if t, ok := ob.Pose[b.Name]; ok {
		local = local.Mul(t.Matrix())
	}
	return parent.Mul(local)
}
