package gnfunc

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The constant input nodes, each a single value its storage holds, and the Value node, whose value is its output socket's.

func inputNodes() gn.Registry {
	return gn.Registry{
		"FunctionNodeInputBool":      {Exec: inputBool},
		"FunctionNodeInputColor":     {Exec: inputColor},
		"FunctionNodeInputInt":       {Exec: inputInt},
		"FunctionNodeInputIntVector": {Exec: inputIntVector},
		"FunctionNodeInputMenu":      {Exec: inputMenu},
		"FunctionNodeInputRotation":  {Exec: inputRotation},
		"FunctionNodeInputVector":    {Exec: inputVector},
		"ShaderNodeValue":            {Exec: value},
	}
}

func inputBool(x *gn.Exec) error {
	set(x, "Boolean", gn.Single(gn.BoolValue(x.Storage().Int("boolean") != 0)))
	return nil
}

func inputColor(x *gn.Exec) error {
	c := x.Storage().Floats("color")
	set(x, "Color", gn.Single(gn.ColorValue(color{R: f32(c, 0), G: f32(c, 1), B: f32(c, 2), A: f32(c, 3)})))
	return nil
}

func inputInt(x *gn.Exec) error {
	set(x, "Integer", gn.Single(gn.IntValue(int32(x.Storage().Int("integer")))))
	return nil
}

func inputIntVector(x *gn.Exec) error {
	v := x.Storage().Int32s("vector")
	var iv gn.IVec3
	copy(iv[:], v)
	set(x, "Vector", gn.Single(gn.IVecValue(iv)))
	return nil
}

func inputMenu(x *gn.Exec) error {
	set(x, "Menu", gn.Single(gn.MenuValue(int32(x.Storage().Int("value")))))
	return nil
}

func inputRotation(x *gn.Exec) error {
	e := x.Storage().Floats("rotation_euler")
	set(x, "Rotation", gn.Single(gn.QuatValue(gn.EulerToQuat(vec3{X: f32(e, 0), Y: f32(e, 1), Z: f32(e, 2)}))))
	return nil
}

// inputVector keeps the first three of its components, as Blender stores a vector of four.
func inputVector(x *gn.Exec) error {
	v := x.Storage().Floats("vector")
	set(x, "Vector", gn.Single(gn.VecValue(vec3{X: f32(v, 0), Y: f32(v, 1), Z: f32(v, 2)})))
	return nil
}

func value(x *gn.Exec) error {
	v := float32(0)
	if s := x.Node.Out("Value"); s != nil && s.Default != nil && s.Default.Type == gn.TFloat {
		v = s.Default.Float(0)
	}
	set(x, "Value", gn.Single(gn.FloatValue(v)))
	return nil
}

// f32 is element i of f as a float32, zero past its end.
func f32(f []float64, i int) float32 {
	if i < len(f) {
		return float32(f[i])
	}
	return 0
}
