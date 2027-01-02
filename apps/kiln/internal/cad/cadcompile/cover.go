package cadcompile

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadlay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/parallel"
)

// leastPiece is the share of a piece below which what an edge or an opening leaves of it is dropped rather than laid as a splinter.
const leastPiece = .12

// buildCover lays the pieces of part pd over the part its cover names.
func (c *compiler) buildCover(pd cadcore.PartDecl, vars map[string]float64, scope map[string]placed, mat, obj string) []CompiledPart {
	if c.rough {
		return nil
	}
	cv := &pd.Cover
	fail := func(field, msg, fix string) []CompiledPart {
		c.err(diag.CodeCADGeometry, cv.Span, field, obj, msg, fix)
		return nil
	}
	under, ok := scope[cv.On]
	if !ok {
		c.err(diag.CodeCADRef, cv.Span, "cover.on", obj, fmt.Sprintf("cover part %q not found beside it", cv.On), "")
		return nil
	}
	sp := cadlay.Spec{Form: cv.Form, Bond: cv.Bond, Face: cv.Face, OnName: cv.On, Gap: -1, Jitter: -1, To: 1, Up: cadcore.Vec3{Y: 1}, Seed: int64(cv.Seed), Key: obj}
	if cv.Along != "" {
		sp.Up = c.axisDir(strings.TrimPrefix(cv.Along, "-"))
		if cv.Along[0] == '-' {
			sp.Up = sp.Up.Neg()
		}
	}
	for _, v := range []struct {
		key string
		e   cadcore.Expr
		to  *float64
		// over is the value it has to lie above, or at when at is set, and most the largest, 0 for any.
		at   bool
		most float64
	}{{"size", cv.Size.X, &sp.Long, false, 0}, {"size", cv.Size.Y, &sp.High, false, 0}, {"thickness", cv.Thickness, &sp.Thick, false, 0}, {"gap", cv.Gap, &sp.Gap, true, 0}, {"jitter", cv.Jitter, &sp.Jitter, true, 1}, {"from", cv.From, &sp.From, true, 1}, {"to", cv.To, &sp.To, true, 1}} {
		if !v.e.Set {
			continue
		}
		if *v.to, ok = c.eval(v.e, vars, "cover."+v.key, obj); !ok {
			return nil
		}
		switch x := *v.to; {
		case v.most > 0 && (x < 0 || x > v.most):
			return fail("cover."+v.key, fmt.Sprintf("%s goes from 0 to %g, got %g", v.key, v.most, x), "")
		case x < 0 || x == 0 && !v.at:
			return fail("cover."+v.key, fmt.Sprintf("%s must be positive, got %g", v.key, x), "")
		}
	}
	if sp.From >= sp.To {
		return fail("cover.from", fmt.Sprintf("the cover runs from %g to %g of the way up", sp.From, sp.To), "give from below to")
	}
	if !c.knowMaterials(cv.Materials, cv.Span, "cover.materials", obj) {
		return nil
	}
	solids := make([]cadlay.Solid, len(under.parts))
	for i, p := range under.parts {
		solids[i] = cadlay.Solid{Mesh: p.Mesh, Piece: p.piece}
	}
	pieces, err := cadlay.Lay(solids, sp)
	if err != nil {
		return fail("cover", err.Error(), "")
	}
	var tools []*cadcore.PolyMesh
	for i, name := range cv.Except {
		at, ok := scope[name]
		if !ok {
			c.err(diag.CodeCADRef, cv.Span, fmt.Sprintf("cover.except[%d]", i), obj, fmt.Sprintf("except part %q not found beside it", name), "")
			return nil
		}
		meshes := make([]*cadcore.PolyMesh, len(at.parts))
		bent := false
		for k, p := range at.parts {
			meshes[k] = p.Mesh
			bent = bent || p.settled
		}
		around := [][]*cadcore.PolyMesh{meshes}
		if bent {
			// One hull round a bend would hold its hollow as well.
			around = nil
			for _, slab := range cadwarp.Slabs(meshes, 12) {
				around = append(around, []*cadcore.PolyMesh{slab})
			}
		}
		for _, ms := range around {
			hull, err := cadcore.Hull(ms)
			if err != nil {
				return fail("cover.except", fmt.Sprintf("no room can be left for %q: %v", name, err), "")
			}
			tools = append(tools, hull)
		}
	}
	c.cutPieces(pieces, tools)
	var out []CompiledPart
	last := -1
	for i, p := range pieces {
		if p.Mesh == nil {
			continue
		}
		cp := CompiledPart{Name: fmt.Sprintf("%s_%d", obj, i), Material: mat, Mesh: p.Mesh, Span: pd.Span, asIs: true, piece: true, lapped: cv.Form != "plank" && cv.Form != "plate"}
		if p.Bevel > 0 {
			cp.edges = finishSpec{set: true, width: p.Bevel, segs: 1, span: pd.Span}
		}
		if n := len(cv.Materials); n > 0 {
			last = drawOther(expr.Unit(obj+"/material", sp.Seed, uint64(i)), n, last)
			cp.Material = cv.Materials[last]
		}
		out = append(out, cp)
	}
	if len(out) == 0 {
		return fail("cover", "no piece is left on the surface", "")
	}
	return out
}

// cutPieces cuts each piece to the outline it crosses and out of the convex solids tools it touches. A piece of which only a splinter is left, or nothing, loses its mesh.
func (c *compiler) cutPieces(pieces []cadlay.Piece, tools []*cadcore.PolyMesh) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range parallel.Workers(0, len(pieces)) {
		wg.Go(func() {
			for i := range jobs {
				cutPiece(&pieces[i], tools)
			}
		})
	}
	for i := range pieces {
		if c.cancelled() {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
}

func cutPiece(p *cadlay.Piece, tools []*cadcore.PolyMesh) {
	full, whole := 0.0, p.Mesh
	cut := func(t *cadcore.PolyMesh, op cadcore.BooleanOp) {
		if p.Mesh == nil {
			return
		}
		if full == 0 {
			full = p.Mesh.CheckTopology().Volume
		}
		m, err := cadcore.Boolean(p.Mesh, t, op)
		var none *cadcore.EmptyBooleanError
		switch {
		case err == nil:
			p.Mesh = m
		case errors.As(err, &none):
			p.Mesh = nil
		}
	}
	if p.Within != nil {
		cut(p.Within, cadcore.BoolIntersect)
	}
	for _, ts := range [][]*cadcore.PolyMesh{p.Not, tools} {
		for _, t := range ts {
			if p.Mesh != nil && cadlay.Touches(p.Mesh, t) {
				cut(t, cadcore.BoolSubtract)
			}
		}
	}
	if p.Mesh != nil && p.Mesh != whole && p.Mesh.CheckTopology().Volume < leastPiece*full {
		p.Mesh = nil
	}
}
