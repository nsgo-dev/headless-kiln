package cadcompile

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadlay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

// buildHeap piles the pieces of part pd on the part its heap names.
func (c *compiler) buildHeap(pd cadcore.PartDecl, vars map[string]float64, scope map[string]placed, mat, obj string) []CompiledPart {
	if c.rough {
		return nil
	}
	hp := &pd.Heap
	fail := func(field, msg, fix string) []CompiledPart {
		c.err(diag.CodeCADGeometry, hp.Span, field, obj, msg, fix)
		return nil
	}
	under, ok := scope[hp.On]
	if !ok {
		c.err(diag.CodeCADRef, hp.Span, "heap.on", obj, fmt.Sprintf("heap part %q not found (must be declared earlier in the same scope)", hp.On), "")
		return nil
	}
	sp := cadlay.HeapSpec{Form: hp.Form, Height: -1, Jitter: .6, HasAt: hp.At.X.Set, Seed: int64(hp.Seed), Key: obj, OnName: hp.On}
	for _, v := range []struct {
		key string
		e   cadcore.Expr
		to  *float64
	}{{"size", hp.Size, &sp.Size}, {"height", hp.Height, &sp.Height}, {"jitter", hp.Jitter, &sp.Jitter}, {"width", hp.Width.X, &sp.Wide.X}, {"width", hp.Width.Y, &sp.Wide.Y}, {"at", hp.At.X, &sp.At.X}, {"at", hp.At.Y, &sp.At.Y}} {
		if !v.e.Set {
			continue
		}
		if *v.to, ok = c.eval(v.e, vars, "heap."+v.key, obj); !ok {
			return nil
		}
		switch x := *v.to; {
		case v.key == "jitter" && (x < 0 || x > 1):
			return fail("heap.jitter", fmt.Sprintf("jitter goes from 0 to 1, got %g", x), "")
		case v.key == "height" && x < 0, (v.key == "size" || v.key == "width") && x <= 0:
			return fail("heap."+v.key, fmt.Sprintf("%s must be positive, got %g", v.key, x), "")
		}
	}
	if sp.Wide.Y == 0 {
		sp.Wide.Y = sp.Wide.X
	}
	if c.zUp {
		// The file's second ground axis is Y, which is kiln's -Z.
		sp.At.Y = -sp.At.Y
	}
	if !c.knowMaterials(hp.Materials, hp.Span, "heap.materials", obj) {
		return nil
	}
	solids := make([]cadlay.Solid, len(under.parts))
	for i, p := range under.parts {
		solids[i] = cadlay.Solid{Mesh: p.Mesh}
	}
	core, lumps, err := cadlay.Heap(solids, sp)
	if err != nil {
		return fail("heap", err.Error(), "")
	}
	out := make([]CompiledPart, 0, len(lumps)+1)
	n := len(hp.Materials)
	if core != nil {
		cp := CompiledPart{Name: obj + "_core", Material: mat, Mesh: core, Span: pd.Span, asIs: true, lapped: true}
		if n > 0 {
			cp.Material = hp.Materials[n-1]
		}
		out = append(out, cp)
	}
	for i, l := range lumps {
		cp := CompiledPart{Name: fmt.Sprintf("%s_%d", obj, i), Material: mat, Mesh: l.Mesh, Span: pd.Span, asIs: true, lapped: true}
		if n > 0 {
			u := expr.Unit(obj+"/material", sp.Seed, uint64(i))
			if hp.Order == "middle" {
				// Neighbouring zones run into each other.
				u = min(max(l.Out+.5*(u-.5), 0), 1)
			}
			cp.Material = hp.Materials[min(int(u*float64(n)), n-1)]
		}
		out = append(out, cp)
	}
	return out
}
