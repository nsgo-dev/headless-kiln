package cadcompile

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/parallel"
)

const (
	// edgeShare is the width of a finished edge as a share of its part's size, and edgeSeen the least width, as a share of the whole model's diagonal, that still catches light in a picture of the model.
	edgeShare = 0.02
	edgeSeen  = 0.0012
	// roundError is how far, as a share of the whole model's diagonal, the facets of a round part may stray from it when nobody says how many it has.
	roundError = 0.0002
	// lineStray is how far, as a share of the whole model's diagonal, finishing may cut a curved wall by moving a line between its facets out of a bevel's way. It is less than edgeSeen, and leaves the walls of as many facets as roundError asks for free to move theirs.
	lineStray = 4 * roundError
)

// finishSpec is an evaluated edges entry.
type finishSpec struct {
	set, off     bool
	share, width float64
	segs         int
	span         cadcore.Span
}

// evalEdges evaluates an edges entry.
func (c *compiler) evalEdges(e cadcore.EdgesDecl, vars map[string]float64, obj string) (finishSpec, bool) {
	s := finishSpec{set: e.Set, off: e.Off, span: e.Span}
	if !e.Set || e.Off {
		return s, true
	}
	var okS, okW, okN bool
	s.share, okS = c.evalOpt(e.Share, edgeShare, vars, "edges.share", obj)
	s.width, okW = c.evalOpt(e.Width, 0, vars, "edges.width", obj)
	s.segs, okN = c.evalIntOpt(e.Segments, 0, vars, "edges.segments", obj)
	if !okS || !okW || !okN {
		return s, false
	}
	if e.Bare && s.share > 0.25 && cmp.Or(c.doc.Units, "m") != "m" {
		// No share is that large, and a bevel of 0.4 mm is what a file in millimetres asks for.
		s.width, s.share = s.share, edgeShare
	}
	if s.share <= 0 || s.share > 0.25 {
		c.err(diag.CodeCADGeometry, e.Span, "edges", obj, fmt.Sprintf("edges takes a share of the part's size above 0 and up to 0.25, got %g", s.share), fmt.Sprintf("use edges: true, a share such as 0.02, or a width in the file's units, as in edges: {width: %g}", cmp.Or(math.Abs(s.share), 0.002)))
		return s, false
	}
	if e.Width.Set && s.width <= 0 || e.Segments.Set && (s.segs < 1 || s.segs > 16) {
		c.err(diag.CodeCADGeometry, e.Span, "edges", obj, "edges takes a positive width and 1 to 16 segments", "use edges: false for sharp edges")
		return s, false
	}
	return s, true
}

// fileEdges evaluates the file's edges entry and, when it finishes edges, measures the model for roundSegs.
func (c *compiler) fileEdges(doc *cadcore.Doc) finishSpec {
	s, ok := c.evalEdges(doc.Edges, c.vars, "")
	if !ok || !s.set || s.off {
		return s
	}
	rough := &compiler{doc: c.doc, templates: c.templates, matMap: c.matMap, vars: c.vars, zUp: c.zUp, opts: c.opts, faces: c.faces, rough: true}
	bb := cadcore.EmptyBBox()
	for _, p := range rough.buildPartList(doc.Parts, c.vars, map[string]placed{}, "", DefaultMaterialName, 0) {
		bb.ExpandBox(p.Mesh.Bounds())
	}
	if d := bb.Max.Sub(bb.Min).Len(); d > 0 && !math.IsInf(d, 0) {
		c.size = d
	}
	return s
}

// roundSegs returns how many segments a circle of radius r gets when the file does not say: def, or in a file that finishes its edges as many as keep its facets out of sight at the size of the whole model, so a wheel gets more than a screw.
func (c *compiler) roundSegs(r float64, def int) int {
	if c.size == 0 || r <= 0 {
		return def
	}
	n := int(math.Ceil(math.Pi * math.Sqrt(r/(2*roundError*c.size)) / 8))
	return min(max(8*n, 3*def/4), 96)
}

// partEdges gives the parts under a declaration its edges entry, unless one below it has said otherwise.
func (c *compiler) partEdges(items []CompiledPart, e cadcore.EdgesDecl, vars map[string]float64, obj string) bool {
	s, ok := c.evalEdges(e, vars, obj)
	if !ok {
		return false
	}
	for i := range items {
		if !items[i].edges.set {
			items[i].edges = s
		}
	}
	return true
}

// finish bevels the real edges of every part that its own edges entry, or the file's, says to finish, and reports those it leaves sharp. The parts' units are that many metres.
func (c *compiler) finish(parts []CompiledPart, all finishSpec, metres float64) {
	bb := cadcore.EmptyBBox()
	for _, p := range parts {
		bb.ExpandBox(p.Mesh.Bounds())
	}
	seen := bb.Max.Sub(bb.Min).Len()
	ctx := c.opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	results := make([]cadcore.FinishResult, len(parts))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range parallel.Workers(0, len(parts)) {
		wg.Go(func() {
			for i := range jobs {
				p := &parts[i]
				s := p.edges
				if !s.set {
					s = all
				}
				if !s.set || s.off || p.asIs && !p.edges.set {
					continue
				}
				w := s.width
				size, widest := p.Mesh.SizeForEdges()
				if w == 0 {
					w = min(max(s.share*size, edgeSeen*seen), max(widest, s.share*size/2))
				}
				// No bevel is wider than about half of what it is on, and one asked to be far wider narrows to nothing instead of to its room.
				w = min(w, 6*widest)
				segs := s.segs
				if segs == 0 {
					segs = 1
					if w > 2.5*edgeSeen*seen {
						segs = 2
					}
					if w > 10*edgeSeen*seen {
						segs = 3
					}
				}
				p.Mesh, results[i] = cadcore.Finish(ctx, p.Mesh, cadcore.FinishOptions{Width: w, Segments: segs, Metres: metres, Stray: lineStray * seen})
			}
		})
	}
	for i := range parts {
		if c.cancelled() {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for i, r := range results {
		// What an edge or an opening leaves of a cover's piece is its own.
		if len(r.Skipped) == 0 || parts[i].piece {
			continue
		}
		n := 0
		var at []string
		for _, s := range r.Skipped {
			n += s.Count
			if len(at) < 3 {
				at = append(at, fmt.Sprintf("[%.4g, %.4g, %.4g]", s.At.X, s.At.Y, s.At.Z))
			}
		}
		if len(r.Skipped) > len(at) {
			at = append(at, fmt.Sprintf("%d more", len(r.Skipped)-len(at)))
		}
		c.warn(diag.CodeCADEdgesSkipped, parts[i].Span, "edges", parts[i].Name,
			fmt.Sprintf("edges left %d of the %d edges of part %q sharp, near %s: a bevel there has no room or leaves no sound solid", n, r.Edges, parts[i].Name, strings.Join(at, ", ")),
			"bevel them with an op before the boolean that cuts them, or leave them")
	}
}

// warnToolEdges reports an edges entry on a tool of an op, or below one, which only finished parts read. Tools are built again for every part and copy, so each entry is reported once.
func (c *compiler) warnToolEdges(tools []CompiledPart, op string) {
	for _, t := range tools {
		if !t.edges.set || c.toolEdges[t.edges.span] {
			continue
		}
		if c.toolEdges == nil {
			c.toolEdges = map[cadcore.Span]bool{}
		}
		c.toolEdges[t.edges.span] = true
		c.warn(diag.CodeCADNoEffect, t.edges.span, "edges", t.Name, fmt.Sprintf("edges does nothing on %q, a tool of %s: a part's edges are finished once all its ops are done", t.Name, op), "set edges on the part itself, or shape the tool with a bevel op")
	}
}
