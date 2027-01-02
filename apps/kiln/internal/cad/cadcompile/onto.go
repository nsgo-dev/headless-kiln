package cadcompile

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface"
)

// paintDepth is how thick letters laid on a surface are by themselves, as a share of their size: a coat of paint, clear of the surface it lies on at any distance.
const paintDepth = .004

// ontoSurface finds the surface pd is laid on.
func (c *compiler) ontoSurface(pd *cadcore.PartDecl, vars map[string]float64, scope map[string]placed, obj string) (*cadwrap.Surface, bool) {
	o := &pd.Onto
	under, ok := scope[o.Target]
	if !ok {
		c.err(diag.CodeCADRef, o.Span, "onto", obj, fmt.Sprintf("onto part %q not found beside it", o.Target), "")
		return nil, false
	}
	at, turn := cadcore.Vec2{}, 0.0
	if o.At.X.Set {
		if at, ok = c.evalVec2(o.At, vars, "onto.at", obj); !ok {
			return nil, false
		}
	}
	if turn, ok = c.evalOpt(o.TurnDeg, 0, vars, "onto.turnDeg", obj); !ok {
		return nil, false
	}
	meshes := make([]*cadcore.PolyMesh, len(under.parts))
	for i, p := range under.parts {
		meshes[i] = p.Mesh
	}
	s, err := cadwrap.NewSurface(meshes, c.axisLabel(strings.ToLower(strings.TrimSpace(o.Face))), at, turn*math.Pi/180)
	if err != nil {
		c.err(diag.CodeCADGeometry, o.Span, "onto", obj, fmt.Sprintf("onto %q: %v", o.Target, err), "name the one part of it that the letters lie on, or move them with at: [right, up]")
		return nil, false
	}
	return s, true
}

// face reads the font file of a text, nil when it names none.
func (c *compiler) face(pd cadcore.PartDecl, obj string) (*typeface.Face, bool) {
	if pd.FontFile == "" || c.faces[pd.FontFile] != nil {
		return c.faces[pd.FontFile], true
	}
	f, err := typeface.Load(pd.FontFile, filepath.Dir(c.doc.File))
	if err != nil {
		code := diag.CodeCADGeometry
		if errors.Is(err, fs.ErrNotExist) {
			code = diag.CodeMissingAsset
		}
		fix := ""
		if found := typeface.Find(pd.Text, pd.Font == cadcore.BrushFont); len(found) > 0 {
			fix = fmt.Sprintf("name a font file relative to this file, or one of this machine that draws the text, such as %q", found[0].Ref)
		}
		c.err(code, pd.Span, "font", obj, err.Error(), fix)
		return nil, false
	}
	c.faces[pd.FontFile] = f
	return f, true
}

// fitOnto checks what places pd beside its onto, and gives a text without a size the one that fills the surface as a sign's lettering does.
func (c *compiler) fitOnto(pd *cadcore.PartDecl, vars map[string]float64, scope map[string]placed, obj string) bool {
	for _, k := range []struct {
		name string
		set  bool
		at   cadcore.Span
	}{
		{"move", pd.Move.Set, pd.Move.Span}, {"rot", pd.Rot.Set, pd.Rot.Span}, {"rotDeg", pd.RotDeg.Set, pd.RotDeg.Span},
		{"from", pd.From.Set, pd.From.Span}, {"dir", pd.Dir.Set, pd.Dir.Span}, {"on", pd.On.Set, pd.On.Span}, {"align", pd.Align.Set, pd.Align.Span},
	} {
		if k.set {
			c.err(diag.CodeSchema, k.at, k.name, obj, k.name+" and onto both place the part: onto stands it on the surface, facing out", fmt.Sprintf("leave out %s, and shift or turn the part with onto: {target: %s, at: [0, 0], turnDeg: 0}", k.name, pd.Onto.Target))
			return false
		}
	}
	if kindOf(*pd) != "text" || pd.Size.Set || pd.Text == "" {
		return true
	}
	s, ok := c.ontoSurface(pd, vars, scope, obj)
	if !ok {
		return false
	}
	face, ok := c.face(*pd, obj)
	if !ok {
		return false
	}
	m, err := cadcore.Text(cadcore.TextOptions{Text: pd.Text, Font: pd.Font, Face: face, Size: 1, Depth: 1, Align: pd.TextAlign, Segs: 1, Vertical: pd.Vertical})
	if err != nil {
		// The text says what is wrong with it when it is built.
		return true
	}
	if !pd.Onto.At.X.Set {
		m.Translate(cadcore.Vec3{X: -(m.Bounds().Min.X + m.Bounds().Max.X) / 2})
	}
	bb, room := m.Bounds(), s.Room()
	size := math.Inf(1)
	for i, need := range [4]float64{-bb.Min.X, bb.Max.X, bb.Max.Z, -bb.Min.Z} {
		if need > 0 {
			size = min(size, .78*room[i]/need)
		}
	}
	size, _ = strconv.ParseFloat(strconv.FormatFloat(size, 'g', 3, 64), 64)
	pd.Size.Set = true
	pd.Size.X = cadcore.Expr{Raw: strconv.FormatFloat(size, 'g', -1, 64), Set: true, Span: pd.Onto.Span}
	return true
}

// applyOnto lays items, a text or flat parts, on the surface that pd names.
func (c *compiler) applyOnto(items []CompiledPart, pd cadcore.PartDecl, vars map[string]float64, scope map[string]placed, obj string) bool {
	s, ok := c.ontoSurface(&pd, vars, scope, obj)
	if !ok {
		return false
	}
	all := combinedBounds(items)
	ext := all.Max.Sub(all.Min)
	size := min(ext.X, ext.Z)
	if pd.Size.Set && kindOf(pd) == "text" {
		if size, ok = c.eval(pd.Size.X, vars, "size", obj); !ok {
			return false
		}
	}
	if kindOf(pd) == "text" && !pd.Onto.At.X.Set {
		// Without a place of its own the block stands in the middle, and textAlign says only how its lines lie on each other.
		for i := range items {
			items[i].Mesh.Translate(cadcore.Vec3{X: -(all.Min.X + all.Max.X) / 2})
		}
	}
	for i := range items {
		m, err := s.Wrap(items[i].Mesh, all.Min.Y, size)
		if err != nil {
			fix := "make it smaller, or move it with at: [right, up]"
			if wide, ok := errors.AsType[*cadwrap.TooWide](err); ok && kindOf(pd) == "text" && wide.Fit > .05 {
				fix = fmt.Sprintf("leave out size, which then fits, or write size: %.3g", .9*wide.Fit*size)
			}
			c.err(diag.CodeCADGeometry, pd.Onto.Span, "onto", items[i].Name, fmt.Sprintf("%q does not fit on the %s of %q: %v", items[i].Name, pd.Onto.Face, pd.Onto.Target, err), fix)
			return false
		}
		m.Marks = slices.Clone(items[i].Mesh.Marks)
		for k, v := range m.Marks {
			m.Marks[k] = s.Place(v, all.Min.Y)
		}
		items[i].Mesh = m
	}
	return true
}
