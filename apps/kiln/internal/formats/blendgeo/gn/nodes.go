package gn

import "fmt"

// The nodes the core evaluates itself: reroutes, frames, group input and output nodes, group nodes and Closure Input nodes are handled by the evaluator; the Closure Output and Evaluate Closure nodes, the Repeat, Simulation and For Each Geometry Element Output nodes and the Bake node, which need its frames, the Implicit Conversion node, and the field inputs of the position, normal, index, ID and named attributes, which every later node reads.

// Nodes returns the node types the core evaluates.
func Nodes() Registry {
	return Registry{
		"NodeImplicitConversion":                   {Exec: implicitConversion},
		"GeometryNodeInputPosition":                {Exec: inputPosition},
		"GeometryNodeInputIndex":                   {Exec: inputIndex},
		"GeometryNodeInputID":                      {Exec: inputID},
		"GeometryNodeInputNormal":                  {Exec: inputNormal},
		"GeometryNodeInputNamedAttribute":          {Exec: inputNamedAttribute},
		"NodeClosureOutput":                        {Exec: closureOutput},
		"NodeEvaluateClosure":                      {Exec: evaluateClosure},
		"GeometryNodeRepeatOutput":                 {Exec: repeatOutput},
		"GeometryNodeSimulationOutput":             {Exec: simulationOutput},
		"GeometryNodeForeachGeometryElementOutput": {Exec: foreachOutput},
		"GeometryNodeBake":                         {Exec: bakeNode},
	}
}

// implicitConversion passes its input on, converted by the link into it to the node's type.
func implicitConversion(x *Exec) error {
	v, err := x.In("Value")
	if err != nil {
		return err
	}
	x.Set("Value", v)
	return nil
}

func inputPosition(x *Exec) error {
	x.SetField("Position", FromInput(TVector, NamedInput{Name: "position", Type: TVector}))
	return nil
}

func inputIndex(x *Exec) error {
	x.SetField("Index", FromInput(TInt, IndexInput{}))
	return nil
}

func inputNormal(x *Exec) error {
	x.SetField("Normal", FromInput(TVector, NormalInput{}))
	return nil
}

func inputID(x *Exec) error {
	x.SetField("ID", FromInput(TInt, IDInput{}))
	return nil
}

// inputNamedAttribute reads the attribute its Name input names, as the type its data type setting gives.
func inputNamedAttribute(x *Exec) error {
	dt, ok := dataTypeByIndex(x.Storage().Int("data_type"))
	if !ok {
		return fmt.Errorf("its data type %d is not known", x.Storage().Int("data_type"))
	}
	name, err := x.Single("Name", TString)
	if err != nil {
		return err
	}
	t := dt.Type()
	x.SetField("Attribute", FromInput(t, NamedInput{Name: name.S[0], Type: t}))
	x.SetField("Exists", FromInput(TBool, existsInput{name.S[0]}))
	return nil
}

// existsInput is true where the geometry has the attribute.
type existsInput struct{ name string }

func (e existsInput) Eval(c *Context) (*Array, error) {
	return BoolValue(c.Comp != nil && c.Comp.Attrs().Get(e.name) != nil), nil
}
