package gn

// Closures. A Closure Output node makes a closure of its zone in the frame it runs in; an Evaluate Closure node calls it in a frame of its own, which evaluates the nodes inside the zone with the inputs the call gives and reads every other node from the frame the closure was made in. Inputs and outputs are matched by name, as files saved from Blender 5.2 evaluate them: a value converts to the type it is matched with when the types convert, and an input or output that is missing or does not convert is zero.

// closureOutput makes the closure of the node's zone, in the frame the node runs in.
func closureOutput(x *Exec) error {
	z := x.Node.Zone
	if z == nil {
		// An output node no input node is paired with makes a closure of nothing but its own inputs.
		z = &Zone{Out: x.Node, inside: map[*Node]bool{}}
	}
	x.Set("Closure", Value{Type: TClosure, Closure: &Closure{Zone: z, frame: x.f}})
	return nil
}

// evaluateClosure calls the closure its Closure input receives, with its other inputs, and sets each output to the closure output of its name.
func evaluateClosure(x *Exec) error {
	cv, err := x.In("Closure")
	if err != nil {
		return err
	}
	c := cv.Closure
	if c == nil {
		return nil
	}
	cf := newFrame(x.Env, c.frame.tree, c.frame, nil)
	cf.zone, cf.call, cf.caller = c.Zone, x.Node, x.f
	results := ItemSockets(c.Zone.Out.Inputs)
	for _, o := range ItemSockets(x.Node.Outputs) {
		r := byName(results, o.Name)
		if r == nil {
			continue
		}
		v, err := cf.input(r)
		if err != nil {
			return err
		}
		if cv, ok := v.Convert(o.Type); ok {
			x.outs[o] = cv
		}
	}
	return nil
}

// closureInput is the value the call of the frame's closure gives the input s of the zone's Closure Input node: the caller's input of the same name, zero when there is none or its type does not convert.
func (f *frame) closureInput(s *Socket) (Value, error) {
	if f.zone == nil || s.Node != f.zone.In {
		return ZeroValue(s.Type), nil
	}
	if f.call == nil {
		if v, ok := f.args[s.Name]; ok {
			if c, ok := v.Convert(s.Type); ok {
				return c, nil
			}
		}
		return ZeroValue(s.Type), nil
	}
	// The first input of an Evaluate Closure node is the closure itself.
	in := byName(ItemSockets(f.call.Inputs[1:]), s.Name)
	if in == nil {
		return ZeroValue(s.Type), nil
	}
	v, err := f.caller.input(in)
	if err != nil {
		return Value{}, err
	}
	if c, ok := v.Convert(s.Type); ok {
		return c, nil
	}
	return ZeroValue(s.Type), nil
}

// CallClosure calls closure c with the inputs args, by name, as a node that is not Evaluate Closure calls one, and returns its outputs by name; the first of several outputs of one name is the one returned.
func (x *Exec) CallClosure(c *Closure, args map[string]Value) (map[string]Value, error) {
	cf := newFrame(x.Env, c.frame.tree, c.frame, nil)
	cf.zone, cf.args = c.Zone, args
	out := map[string]Value{}
	for _, r := range ItemSockets(c.Zone.Out.Inputs) {
		if _, ok := out[r.Name]; ok {
			continue
		}
		v, err := cf.input(r)
		if err != nil {
			return nil, err
		}
		out[r.Name] = v
	}
	return out, nil
}

// byName returns the socket of ss named name, nil for none.
func byName(ss []*Socket, name string) *Socket {
	for _, s := range ss {
		if s.Name == name {
			return s
		}
	}
	return nil
}
