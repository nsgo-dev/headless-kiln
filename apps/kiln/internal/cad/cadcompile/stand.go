package cadcompile

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// stand checks a part's from, to and dir and, between two points, gives it their distance as its height. A box then takes its width and depth, the one the other's when only one is given.
func (c *compiler) stand(pd *cadcore.PartDecl, vars map[string]float64, obj string) bool {
	if !pd.From.Set && !pd.To.Set && !pd.Dir.Set {
		return true
	}
	kind := kindOf(*pd)
	schema := func(sp cadcore.Span, field, msg, fix string) bool {
		c.err(diag.CodeSchema, sp, field, obj, msg, fix)
		return false
	}
	switch {
	case pd.To.Set && !pd.From.Set:
		return schema(pd.To.Span, "to", "to needs from: the point the part starts at", "")
	case pd.To.Set && pd.Dir.Set:
		return schema(pd.Dir.Span, "dir", "cannot set both to and dir", "to already gives the direction")
	case pd.From.Set && !pd.To.Set && !pd.Dir.Set:
		return schema(pd.From.Span, "from", "from needs to, the other end, or dir, the way the part points", "")
	case pd.Axis != "":
		return schema(pd.Span, "axis", "from, to and dir already turn the part, so it takes no axis", "drop axis")
	case !pd.To.Set:
		return true
	case !slices.Contains([]string{"box", "cube", "cylinder", "cone", "frustum", "pipe", "tube", "extrude2d"}, kind):
		fix := "use from and dir, and give its own size"
		if kind == "sweep" {
			fix = "a sweep runs along its path"
		}
		return schema(pd.To.Span, "to", fmt.Sprintf("only a box, cylinder, cone, pipe or extrude2d stretches between from and to, not %s", kind+map[bool]string{true: "a group"}[kind == ""]), fix)
	}
	if pd.Height.Set {
		c.warn(diag.CodeCADNoEffect, pd.Height.Span, "height", obj, "from and to already give the height, so this one changes nothing", "drop height")
	}
	if pd.Size.Set {
		// The height of a box between two points is their distance, whatever the size says.
		if kind == "box" || kind == "cube" {
			pd.Width, pd.Depth = pd.Size.X, pd.Size.Z
		}
		pd.Size = cadcore.Vec3Expr{}
	}
	a, okA := c.evalVec3(pd.From, vars, "from", obj)
	b, okB := c.evalVec3(pd.To, vars, "to", obj)
	if !okA || !okB {
		return false
	}
	l := b.Sub(a).Len()
	if !(l > 0) || math.IsInf(l, 0) {
		c.err(diag.CodeCADGeometry, pd.To.Span, "to", obj, "from and to are the same point", "")
		return false
	}
	pd.Height = cadcore.Expr{Raw: number(l), Set: true, Span: pd.To.Span}
	if kind == "box" || kind == "cube" {
		if !pd.Width.Set {
			pd.Width = pd.Depth
		}
		if !pd.Depth.Set {
			pd.Depth = pd.Width
		}
	}
	return true
}

// standing places items, built upright about their origin, by the part's from, to and dir. What is centred on the origin stands with its low end on from; a group, a revolve and the others that keep their coordinates stand there with their origin.
func (c *compiler) standing(items []CompiledPart, pd cadcore.PartDecl, vars map[string]float64, obj string) (cadcore.Mat4, bool) {
	none := cadcore.Mat4{}
	var at, d cadcore.Vec3
	ok := true
	if pd.From.Set {
		if at, ok = c.evalVec3(pd.From, vars, "from", obj); !ok {
			return none, false
		}
		at = c.pt(at)
	}
	if pd.To.Set {
		to, ok := c.evalVec3(pd.To, vars, "to", obj)
		if !ok {
			return none, false
		}
		to = c.pt(to)
		d, at = to.Sub(at), at.Lerp(to, .5)
	} else {
		if d, ok = c.evalVec3(pd.Dir, vars, "dir", obj); !ok {
			return none, false
		}
		if d = c.pt(d); !(d.Len() > 1e-12) || math.IsInf(d.Len(), 0) {
			c.err(diag.CodeCADGeometry, pd.Dir.Span, "dir", obj, "dir has no length", "")
			return none, false
		}
		if pd.From.Set && !slices.Contains([]string{"", "revolve", "lathe", "loft", "sweep", "mesh"}, kindOf(pd)) {
			at = at.Sub(facing(d).TransformPoint(cadcore.Vec3{Y: combinedBounds(items).Min.Y}))
		}
	}
	return cadcore.Mat4Translate(at).Mul(facing(d)), true
}

// facing is the rotation that turns +Y along d and keeps the rest level: seen from where d points, +X is to the right and -Z up, so lettering and outlines read upright. Within about eight degrees of upright the part tips over the shortest way instead and keeps facing front, as the legs of a table do.
func facing(d cadcore.Vec3) cadcore.Mat4 {
	d = d.Norm()
	up := cadcore.Vec3{Y: 1}
	if level := (cadcore.Vec3{X: d.X, Z: d.Z}); level.Len() > .14 {
		x := up.Cross(d).Norm()
		return basis(x, d, x.Cross(d), cadcore.Vec3{})
	}
	if d.Y > 0 {
		return turnBetween(up, d)
	}
	return turnBetween(up.Neg(), d).Mul(cadcore.YOnto(up.Neg()))
}
