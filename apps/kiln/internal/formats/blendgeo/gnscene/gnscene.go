// Package gnscene evaluates the geometry nodes that read the scene: Active Camera, Camera Info, Collection Children and Bone Info.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_scene_fixtures.py, without reference to Blender's source code.
package gnscene

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeInputActiveCamera":  {Exec: activeCamera},
		"GeometryNodeCameraInfo":         {Exec: cameraInfo},
		"GeometryNodeCollectionChildren": {Exec: collectionChildren},
		"GeometryNodeBoneInfo":           {Exec: boneInfo},
	}
}

// object reads the object data-block of input key, nil for none.
func object(x *gn.Exec, key string) (*blend.Object, error) {
	v, err := x.In(key)
	if err != nil || !v.ID.Valid() || x.Env.Scene == nil {
		return nil, err
	}
	return x.Env.Scene.Object(v.ID), nil
}

// toMat converts a double-precision matrix, both column by column.
func toMat(m blend.Mat4) gn.Mat4 {
	var out gn.Mat4
	for i, v := range m {
		out[i] = float32(v)
	}
	return out
}

func single(x *gn.Exec, key string, a *gn.Array) { x.SetField(key, gn.Single(a)) }

func activeCamera(x *gn.Exec) error {
	v := gn.Value{Type: gn.TObject}
	if sc := x.Env.Scene; sc != nil && sc.Camera != nil {
		v.ID = sc.Camera.Value
	}
	x.Set("Active Camera", v)
	return nil
}

// Sensor fits as a camera's sensor_fit holds them.
const (
	fitAuto       = 0
	fitHorizontal = 1
)

// cameraInfo gives a camera's lens as Blender fits it to the scene's render size (its resolution times its pixel aspect): the sensor and shift across both sides of the picture, the shift in units of each side, and the projection matrix they make with the clipping range. Anything but a camera gives zeros and the identity matrix.
func cameraInfo(x *gn.Exec) error {
	o, err := object(x, "Camera")
	if err != nil {
		return err
	}
	if o == nil || o.Camera == nil {
		for _, s := range x.Node.Outputs {
			x.Set(s.Identifier, gn.ZeroValue(s.Type))
		}
		return nil
	}
	c := o.Camera
	data := o.Value.Get("data")
	w, h := 1.0, 1.0
	if sc := x.Env.Scene; sc != nil && sc.Width > 0 && sc.Height > 0 {
		w, h = sc.Width, sc.Height
	}
	// The sensor width measures the picture's longer side under Auto, else the side the fit names.
	horizontal := c.SensorFit == fitHorizontal || c.SensorFit == fitAuto && w >= h
	var sx, sy, shx, shy float64
	if horizontal {
		sx = c.SensorX
		sy = sx * h / w
		shx, shy = c.ShiftX, c.ShiftY*w/h
	} else {
		sy = c.SensorY
		if c.SensorFit == fitAuto {
			sy = c.SensorX
		}
		sx = sy * w / h
		shx, shy = c.ShiftX*h/w, c.ShiftY
	}
	n, f := c.ClipStart, c.ClipEnd
	var m blend.Mat4
	if c.Ortho {
		ow, oh := c.OrthoScale, c.OrthoScale*h/w
		if !horizontal {
			ow, oh = c.OrthoScale*w/h, c.OrthoScale
		}
		m = blend.Mat4{0: 2 / ow, 5: 2 / oh, 10: -2 / (f - n), 12: -2 * shx, 13: -2 * shy, 14: -(f + n) / (f - n), 15: 1}
	} else {
		m = blend.Mat4{0: 2 * c.Lens / sx, 5: 2 * c.Lens / sy, 8: 2 * shx, 9: 2 * shy, 10: -(f + n) / (f - n), 11: -1, 14: -2 * f * n / (f - n)}
	}
	single(x, "Projection Matrix", gn.MatValue(toMat(m)))
	single(x, "Focal Length", gn.FloatValue(float32(c.Lens)))
	single(x, "Sensor", gn.VecValue(gn.Vec3{X: float32(sx), Y: float32(sy)}))
	single(x, "Shift", gn.VecValue(gn.Vec3{X: float32(shx), Y: float32(shy)}))
	single(x, "Clip Start", gn.FloatValue(float32(n)))
	single(x, "Clip End", gn.FloatValue(float32(f)))
	single(x, "Focus Distance", gn.FloatValue(float32(data.Sub("dof").Float("focus_distance"))))
	single(x, "Is Orthographic", gn.BoolValue(c.Ortho))
	single(x, "Orthographic Scale", gn.FloatValue(float32(c.OrthoScale)))
	return nil
}

// collectionChildren lists a collection's child collections and objects in the order the collection holds them; Recursive goes through each child collection after the collection's own objects, depth first, listing each object once.
func collectionChildren(x *gn.Exec) error {
	v, err := x.In("Collection")
	if err != nil {
		return err
	}
	rec, err := x.Single("Recursive", gn.TBool)
	if err != nil {
		return err
	}
	cols, objs := []gn.Value{}, []gn.Value{}
	seenObj, seenCol := map[*blend.Block]bool{}, map[*blend.Block]bool{}
	var walk func(c blend.Value)
	walk = func(c blend.Value) {
		for _, co := range c.List("gobject") {
			if ob := co.Get("ob"); ob.Valid() && !seenObj[ob.Block()] {
				seenObj[ob.Block()] = true
				objs = append(objs, gn.Value{Type: gn.TObject, ID: ob})
			}
		}
		for _, cc := range c.List("children") {
			ch := cc.Get("collection")
			if !ch.Valid() || seenCol[ch.Block()] {
				continue
			}
			seenCol[ch.Block()] = true
			cols = append(cols, gn.Value{Type: gn.TCollection, ID: ch})
			if rec.Bool(0) {
				walk(ch)
			}
		}
	}
	if v.ID.Valid() {
		walk(v.ID)
	}
	x.Set("Collections", gn.ItemsValue(gn.TCollection, cols))
	x.Set("Objects", gn.ItemsValue(gn.TObject, objs))
	return nil
}
