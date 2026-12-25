package blendmod

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
)

// EvalPoints runs modifier md on m, the control points of the curve object, or the points of the lattice object, on, with the objects it reads where they stand: the deform modifiers of Modifiers, and Armature, which an imported mesh's skin stands for but points need run (ArmaturePoints). A modifier kiln does not evaluate on points is an error, as is one that reads a curve or lattice whose own points on deforms in turn, which Blender leaves to chance.
func EvalPoints(on *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	f := pointModifiers[md.Kind]
	if f == nil {
		return nil, errors.New("it is not evaluated")
	}
	if t := md.Objects["object"]; readsPoints(md) && deformedBy(t, on, map[*blend.Object]bool{}) {
		return nil, fmt.Errorf("it reads %s, which %s deforms in turn", t.Name, on.Name)
	}
	return f(on, m, md)
}

// readsPoints reports whether md reads the points of its object, a curve's or a lattice's.
func readsPoints(md blend.Modifier) bool { return md.Kind == "curve" || md.Kind == "lattice" }

// pointers returns the modifiers of o that move its points: a lattice's, or those Blender runs on a curve's control points.
func pointers(o *blend.Object) []blend.Modifier {
	if o.Type == "lattice" {
		return o.Modifiers
	}
	points, _ := o.PointModifiers()
	return points
}

// deformedBy reports whether object by, or a copy of it, is o or deforms o's points, itself or through other curves and lattices.
func deformedBy(o, by *blend.Object, seen map[*blend.Object]bool) bool {
	if o == nil || seen[o] {
		return false
	}
	seen[o] = true
	if o.Value.Block() == by.Value.Block() {
		return true
	}
	for _, md := range pointers(o) {
		if md.Viewport && readsPoints(md) && deformedBy(md.Objects["object"], by, seen) {
			return true
		}
	}
	return false
}

// targetCurve is the curve of object c that modifier md follows, its control points where c's modifiers move them (blend.Object.DeformedCurve): run by md.Points, or without it by EvalPoints, one that fails being an error. It is nil for an object that is not a curve.
func targetCurve(c *blend.Object, md blend.Modifier) (*blendcurve.Curve, error) {
	eval := md.Points
	var failed error
	if eval == nil {
		eval = func(on *blend.Object, m *blend.Mesh, pm blend.Modifier) *blend.Mesh {
			if md.Scene != nil {
				pm.Scene = md.Scene
			}
			out, err := EvalPoints(on, m, pm)
			if err != nil {
				if failed == nil {
					failed = fmt.Errorf("the curve %s's %s modifier %q: %w", c.Name, pm.Kind, pm.Name, err)
				}
				return m
			}
			return out
		}
	}
	cu, err := c.DeformedCurve(eval)
	if err == nil {
		err = failed
	}
	return cu, err
}
