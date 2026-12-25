package gn

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Repeat zones. A Repeat Output node runs its zone as many times as its Repeat Input node's Iterations input says, each iteration in a frame of its own whose Repeat Input node gives the iteration's index and the items the previous iteration left at the Repeat Output node, the first the Repeat Input node's own; the nodes outside the zone it reads from the frame the Repeat Output node runs in. Items are matched by identifier, and no iterations, or a negative count, pass the Repeat Input node's items through.

// repeatStep is one iteration of a repeat zone: its index and the items it starts from, by identifier.
type repeatStep struct {
	index int32
	items map[string]Value
}

// maxIterations is how many times a Repeat zone, a blur or a filter runs at most.
const maxIterations = 100000

// MaxSteps is how many frames a simulation without a bake steps through at most to reach the frame asked for.
const MaxSteps = maxIterations

// CheckIterations returns an error when n iterations are more than kiln runs.
func CheckIterations(n int32) error {
	if n > maxIterations {
		return fmt.Errorf("it runs %d iterations, and kiln runs at most %d", n, maxIterations)
	}
	return nil
}

// checkGenerated returns an error when geo, together with the total elements a For Each zone made before it, has more than blend.MaxElements, and otherwise the new total.
func checkGenerated(total int, geo *Geometry) (int, error) {
	for _, c := range geo.Components() {
		total += c.Size(Point) + c.Size(Instance)
	}
	return total, blend.CheckSize("points over its elements", total)
}

// repeatOutput runs the zone of the node's Repeat Input node and sets each output to the item of its identifier the last iteration leaves.
func repeatOutput(x *Exec) error {
	z := x.Node.Zone
	if z == nil {
		return nil
	}
	f := x.f
	in := &Exec{Node: z.In, Env: x.Env, f: f, outs: map[*Socket]Value{}}
	n, err := in.Single("Iterations", TInt)
	if err != nil {
		return err
	}
	if err := CheckIterations(n.Int(0)); err != nil {
		return err
	}
	items := map[string]Value{}
	for _, s := range ItemSockets(z.In.Inputs) {
		if s.Identifier == "Iterations" {
			continue
		}
		if items[s.Identifier], err = f.input(s); err != nil {
			return err
		}
	}
	for i := range max(n.Int(0), 0) {
		step := newFrame(f.env, f.tree, f, nil)
		step.zone, step.repeat = z, &repeatStep{index: i, items: items}
		next := map[string]Value{}
		for _, s := range ItemSockets(x.Node.Inputs) {
			if next[s.Identifier], err = step.input(s); err != nil {
				return err
			}
		}
		items = next
	}
	for _, o := range ItemSockets(x.Node.Outputs) {
		if v, ok := items[o.Identifier]; ok {
			if c, ok := v.Convert(o.Type); ok {
				x.outs[o] = c
			}
		}
	}
	return nil
}

// repeatInput is the value output s of the zone's Repeat Input node gives in an iteration: the iteration's index or the item of s's identifier the iteration starts from, zero outside an iteration.
func (f *frame) repeatInput(s *Socket) (Value, error) {
	if f.repeat == nil || f.zone == nil || s.Node != f.zone.In {
		return ZeroValue(s.Type), nil
	}
	if s.Identifier == "Iteration" {
		return FieldValue(Single(IntValue(f.repeat.index))), nil
	}
	if v, ok := f.repeat.items[s.Identifier]; ok {
		if c, ok := v.Convert(s.Type); ok {
			return c, nil
		}
	}
	return ZeroValue(s.Type), nil
}
