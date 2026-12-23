package gngeom

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// sceneTime gives the scene frame and the time in seconds it is at, the frame over the frame rate.
func sceneTime(x *gn.Exec) error {
	x.SetField("Seconds", gn.Single(gn.FloatValue(float32(x.Env.Time))))
	x.SetField("Frame", gn.Single(gn.FloatValue(float32(x.Env.Frame))))
	return nil
}

// isViewport is on where kiln evaluates the modifiers as the viewport shows them, and off where it evaluates them as Blender renders them (blend.Scene.Render).
func isViewport(x *gn.Exec) error {
	x.SetField("Is Viewport", gn.Single(gn.BoolValue(x.Env.Scene == nil || !x.Env.Scene.Render)))
	return nil
}

// warning passes Show on; kiln does not show its message.
func warning(x *gn.Exec) error {
	v, err := x.In("Show")
	if err != nil {
		return err
	}
	x.Set("Show", v)
	return nil
}

// namedInput returns the node that gives the attribute name, as type t, at output out.
func namedInput(out, name string, t gn.Type) gn.NodeFunc {
	return func(x *gn.Exec) error {
		x.SetField(out, gn.FromInput(t, gn.NamedInput{Name: name, Type: t}))
		return nil
	}
}

// smoothInput is on where a mesh's boolean attribute sharp, on domain d, is off: an edge's or face's smoothness. It reads the sharpness interpolated to the domain it is evaluated on and negates it, so a vertex is smooth only when none of its edges or faces is sharp. Elements of other components are not smooth.
type smoothInput struct {
	sharp string
	d     gn.Domain
}

func (s smoothInput) Eval(c *gn.Context) (*gn.Array, error) {
	m, ok := c.Comp.(*gn.Mesh)
	if !ok || m.Size(s.d) == 0 {
		return gn.BoolValue(false), nil
	}
	a, found, err := gn.Read(m, s.sharp, c.Domain)
	if err != nil || !found {
		return gn.BoolValue(true), err
	}
	a = gn.ConvertArray(a, gn.TBool)
	out := gn.NewArray(gn.TBool, a.Len())
	for i := range out.B {
		out.B[i] = !a.Bool(i)
	}
	return out, nil
}

func edgeSmooth(x *gn.Exec) error {
	x.SetField("Smooth", gn.FromInput(gn.TBool, smoothInput{"sharp_edge", gn.Edge}))
	return nil
}

func shadeSmooth(x *gn.Exec) error {
	x.SetField("Smooth", gn.FromInput(gn.TBool, smoothInput{"sharp_face", gn.Face}))
	return nil
}

// domainSize gives the element count of each domain of the component its setting picks: the mesh, point cloud, instances or curves.
func domainSize(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	var comp gn.Component
	var outs map[string]gn.Domain
	switch x.Prop("custom1") {
	case 0:
		if g.Mesh != nil {
			comp = g.Mesh
		}
		outs = map[string]gn.Domain{"Point Count": gn.Point, "Edge Count": gn.Edge, "Face Count": gn.Face, "Face Corner Count": gn.Corner}
	case 1:
		if g.Points != nil {
			comp = g.Points
		}
		outs = map[string]gn.Domain{"Point Count": gn.Point}
	case 2:
		if g.Instances != nil {
			comp = g.Instances
		}
		outs = map[string]gn.Domain{"Instance Count": gn.Instance}
	case 4:
		if g.Curves != nil {
			comp = g.Curves
		}
		outs = map[string]gn.Domain{"Point Count": gn.Point, "Spline Count": gn.Curve}
	}
	for key, d := range outs {
		n := 0
		if comp != nil {
			n = comp.Size(d)
		}
		x.SetField(key, gn.Single(gn.IntValue(int32(n))))
	}
	return nil
}
