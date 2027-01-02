package cadcompile

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadflute"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadlay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/glassdepth"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultMaterialName is the name assigned when a part specifies no material.
const DefaultMaterialName = "default"

// CompiledMaterial is a validated PBR material ready for glTF export.
type CompiledMaterial struct {
	Name     string
	Material scenemodel.Material
}

// CompiledPart is one watertight solid part in metres (world space).
type CompiledPart struct {
	Name     string
	Material string
	Mesh     *cadcore.PolyMesh
	Bounds   cadcore.BBox
	Topology cadcore.TopologyReport
	Span     cadcore.Span
	// Shelled is whether one of the part's own ops is a shell.
	Shelled bool
	// fasten is the part's own say on what holds it, or the nearest one above it.
	fasten *fastenSpec
	// rims are the faces whose edges a row of its heads goes along.
	rims []cadlay.Outline
	// hand is the part's own say on how far it is out of true, or the nearest one above it, cloth the folds and the hem it has, and joint says that it holds others together (join).
	hand  handSpec
	cloth *clothSpec
	joint bool
	// lapped is whether the part is one of many that show nothing of what holds them, such as a shingle, a letter or a lump in a heap, or a gear, which turns and is held by its shaft.
	lapped bool
	// edges is the part's own say on its edges, or the nearest one above it.
	edges finishSpec
	// asIs says the part is a thread or a model from a file, whose edges only its own edges entry finishes.
	asIs bool
	// piece is whether a cover laid the part, so another laid on it takes its outer side.
	piece bool
	// strip is whether the part is a loft or a sweep as it was built, which no op has touched.
	strip bool
	// stiff is whether the part is a gear, a thread or a model from a file, which no warp bends.
	stiff bool
	// Carry is where the warps of the file take a point of Straight, the part before them, which Mesh is after them; both are nil for a part that none bends.
	Carry    func(cadcore.Vec3) cadcore.Vec3
	Straight *cadcore.PolyMesh
	// Warp is what Carry does, as a file carries it, or nil for a part that keeps its shape.
	Warp cadwarp.Path
	// settled is whether Mesh has the part's own warps done while others may come.
	settled bool
	// bend is the warps on the part, and heads, in the part of a kind of joints, those on each.
	bend  *mover
	heads []head
	// loose is how far Mesh may stand off Carry.
	loose float64
	// path are the group, the template and the parts within that the part is in, the outermost first, and the part itself. The marks of its mesh hold where each stands, markCount points a level (nodes.go).
	path []level
}

// CompiledAssembly is the complete compiled output of a *.cad.yaml document.
type CompiledAssembly struct {
	Name        string
	Units       string
	UnitScale   float64
	Materials   []CompiledMaterial
	MaterialMap map[string]CompiledMaterial
	Parts       []CompiledPart
	Bounds      cadcore.BBox
	Volume      float64
	SurfaceArea float64
	Triangles   int
	Vertices    int
	Watertight  bool
	// Crossing names the strips that pass through themselves, which render well and bound no solid (RequireSolids).
	Crossing []string
	// FinishedEdges is whether the file has an edges entry of its own.
	FinishedEdges bool
	// Nodes are the nodes the parts make and the motion the file gives them, in metres.
	Nodes *partnodes.Plan
	// from compiled it (BareJoints).
	from *compiler
}

const maxTemplateDepth = 16

// EvalExpr deterministically evaluates an arithmetic expression over vars with the functions and constants of package expr.
func EvalExpr(src string, vars map[string]float64) (float64, error) {
	return expr.Eval(src, vars, nil)
}

// MeshLoader reads the model file at path and returns its triangles in metres in kiln's +Y-up frame.
type MeshLoader func(path string) (verts [][3]float64, tris [][3]int32, err error)

// TextureSpec describes a validated procedural PBR texture declaration on a CAD material, its coats, or both.
type TextureSpec struct {
	Preset       string
	Color        string
	WearColor    string
	GrimeColor   string
	Roughness    *float64
	Metallic     *float64
	Scale        float64
	Size         int
	Seed         int64
	Bump         *float64
	EdgeWear     *float64
	CreviceGrime *float64
	// Coats lie over the preset, or over the plain material where there is none; their reach is in metres.
	Coats []cadcore.CoatDecl
}

// TextureSynthesizer attaches deterministic procedural PBR maps to a compiled CAD material.
type TextureSynthesizer func(ctx context.Context, name string, base scenemodel.Material, spec TextureSpec) (scenemodel.Material, error)

// CompileOptions supplies what compiling needs from outside the CAD kernel.
type CompileOptions struct {
	// LoadMesh reads the file of every mesh part; without it a mesh part is an error.
	LoadMesh MeshLoader
	// SynthesizeTexture generates procedural PBR maps for materials declaring a texture block.
	SynthesizeTexture TextureSynthesizer
	// Stuff tells what a material is made of, which decides what holds a part of it; without it a metallic one is steel and nothing holds the others.
	Stuff func(*scenemodel.Material) cadjoin.Stuff
	// Planks tells where the seams are of the boards that a piece with the triangle corners tri, in metres, is drawn as in a model whose longest side is extent, if its material is wood and it is too broad for one.
	Planks func(m *scenemodel.Material, tri []cadcore.Vec3, extent float64) *cadjoin.Planks
	// Context, when non-nil, stops CAD compilation promptly when cancelled.
	Context context.Context
}

// Compile compiles doc without a mesh loader; see CompileWith.
func Compile(doc *cadcore.Doc) (*CompiledAssembly, []diag.Diagnostic) {
	return CompileWith(doc, CompileOptions{})
}

// CompileWith evaluates parameters, expands templates/groups/patterns, resolves
// relational placement (on/align), converts units to metres, and validates
// watertight manifold topology on every part.
func CompileWith(doc *cadcore.Doc, opts CompileOptions) (*CompiledAssembly, []diag.Diagnostic) {
	if doc == nil {
		return nil, []diag.Diagnostic{{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageCAD,
			Message:  "nil CAD document",
		}}
	}

	c := &compiler{
		doc:       doc,
		templates: make(map[string]cadcore.TemplateDecl, len(doc.Templates)),
		matMap:    make(map[string]CompiledMaterial),
		vars:      make(map[string]float64),
		zUp:       doc.ZUp,
		opts:      opts,
		tight:     make(map[cadcore.Span]string),
		lofts:     make(map[cadcore.Span][][]cadcore.Vec3),
		faces:     make(map[string]*typeface.Face),
	}

	unitScale, ok := cadcore.UnitScale(doc.Units)
	if !ok {
		c.err(diag.CodeSchema, cadcore.Span{Line: 1, Col: 1}, "units", "", fmt.Sprintf("unknown units %q", doc.Units), "use m, mm, cm or in")
		return nil, c.sortedDiags()
	}

	// Default material.
	defMat := CompiledMaterial{
		Name: DefaultMaterialName,
		Material: scenemodel.Material{
			BaseColor: math3d.Vec4{X: 0.65, Y: 0.68, Z: 0.72, W: 1},
			Roughness: 0.45,
			Metallic:  0.1,
		},
	}
	c.materials = append(c.materials, defMat)
	c.matMap[DefaultMaterialName] = defMat

	// Compile declared materials.
	for _, md := range doc.Materials {
		cm, ok := c.compileMaterial(md)
		if !ok {
			continue
		}
		if md.Name == DefaultMaterialName {
			c.materials[0] = cm
			c.matMap[DefaultMaterialName] = cm
		} else {
			c.materials = append(c.materials, cm)
			c.matMap[md.Name] = cm
		}
	}

	// Register templates.
	for _, td := range doc.Templates {
		c.templates[td.Name] = td
	}

	// Evaluate top-level params in declaration order.
	for _, pd := range doc.Params {
		v, err := EvalExpr(pd.Expr.Raw, c.vars)
		if err != nil {
			c.err(diag.CodeCADExpr, pd.Expr.Span, "params."+pd.Name, "", fmt.Sprintf("parameter %q: %v", pd.Name, err), "")
			continue
		}
		c.vars[pd.Name] = v
	}

	if diag.HasErrors(c.diags) {
		return nil, c.sortedDiags()
	}

	// Build parts in document units.
	scope := make(map[string]placed)
	var all finishSpec
	if !doc.BareEdges {
		all = c.fileEdges(doc)
	}
	built := c.buildPartList(doc.Parts, c.vars, scope, "", DefaultMaterialName, 0)
	if c.cancelled() {
		return nil, nil
	}
	if diag.HasErrors(c.diags) {
		return nil, c.sortedDiags()
	}

	var whole *cadwarp.Field
	if len(doc.Warp) > 0 {
		if whole, ok = c.evalWarp(doc.Warp, built, c.fileFrame(), c.vars, ""); !ok {
			return nil, c.sortedDiags()
		}
	}
	warps := c.movers(built, whole)
	plan := c.nodes(built, warps, unitScale)
	if diag.HasErrors(c.diags) {
		return nil, c.sortedDiags()
	}
	for i := range warps {
		built[i].bend = &warps[i]
	}
	outlines(built)
	if !doc.BareEdges {
		c.finish(built, all, unitScale)
	}
	if c.cancelled() {
		return nil, nil
	}
	built = c.drape(built, plan)
	built = c.join(built, plan, unitScale)
	c.handmade(built, plan, unitScale)
	c.heads(built)
	if diag.HasErrors(c.diags) {
		return nil, c.sortedDiags()
	}

	// Convert all parts to metres and verify watertight manifold topology.
	scaleMat := cadcore.Mat4Scale(cadcore.Vec3{X: unitScale, Y: unitScale, Z: unitScale})
	asm := &CompiledAssembly{
		Name:        doc.Name,
		Units:       doc.Units,
		UnitScale:   unitScale,
		Materials:   c.materials,
		MaterialMap: c.matMap,
		Bounds:      cadcore.EmptyBBox(),
		Watertight:  len(built) > 0,

		FinishedEdges: doc.Edges.Set,
		Nodes:         plan,
		from:          c,
	}
	if asm.Units == "" {
		asm.Units = "m"
	}

	for _, bp := range built {
		if c.cancelled() {
			return nil, nil
		}
		if unitScale != 1.0 {
			bp.Mesh.Transform(scaleMat)
		}
		bp.Mesh = bp.Mesh.WithoutExportSlivers()
		bp.Mesh.SetDefaultMaterial(bp.Material)
		if bp.bend != nil {
			bp.bent(bp.bend, unitScale)
		}
		bp.Bounds = bp.Mesh.Bounds()
		bp.Topology = bp.Mesh.CheckTopology()
		if !bp.Topology.Watertight || bp.Topology.NonManifoldEdges > 0 || bp.Topology.BoundaryEdges > 0 {
			asm.Watertight = false
			c.err(diag.CodeCADNonManifold, bp.Span, "parts", bp.Name,
				fmt.Sprintf("part %q is not watertight/manifold (boundary=%d, nonManifold=%d, orientErr=%d)",
					bp.Name, bp.Topology.BoundaryEdges, bp.Topology.NonManifoldEdges, bp.Topology.OrientationErrors),
				"check profile orientation, non-zero dimensions, and non-self-intersecting geometry")
		} else if n, at := bp.Mesh.SelfIntersections(); n > 0 {
			// A watertight mesh that crosses itself bounds no solid: slicers, STEP readers and volume all misread it.
			asm.Watertight = false
			at = at.Scale(1 / unitScale)
			msg := fmt.Sprintf("part %q passes through itself near [%.4g, %.4g, %.4g] %s (%d crossing triangle pairs)", bp.Name, at.X, at.Y, at.Z, cmp.Or(doc.Units, "m"), n)
			tight := c.tight[bp.Span]
			if tight == "" {
				tight = loftFold(c.lofts[bp.Span])
			}
			if bp.strip {
				// A brush stroke or a fold of cloth that doubles back in a bend looks right, and nothing here takes it for a solid.
				asm.Crossing = append(asm.Crossing, bp.Name)
				// Its edges stayed sharp because of the same crossing.
				c.diags = slices.DeleteFunc(c.diags, func(d diag.Diagnostic) bool { return d.Code == diag.CodeCADEdgesSkipped && d.Object == bp.Name })
				c.warn(diag.CodeCADGeometry, bp.Span, "parts", bp.Name, msg+": it is built and renders, but bounds no solid to cut, print or measure", crossingFix(tight, bp))
			} else {
				c.err(diag.CodeCADGeometry, bp.Span, "parts", bp.Name, msg+", so it bounds no solid", crossingFix(tight, bp))
			}
		}
		asm.Parts = append(asm.Parts, bp)
		asm.Bounds.ExpandBox(bp.Bounds)
		asm.Volume += bp.Topology.Volume
		asm.SurfaceArea += bp.Topology.SurfaceArea
		asm.Triangles += bp.Topology.Triangles
		asm.Vertices += bp.Topology.Vertices
	}

	if warps != nil {
		c.warnCovered(asm)
	}
	c.sealGlass(asm)
	asm.fitGlass()
	return asm, c.sortedDiags()
}

// crossingFix is what to do about a part that passes through itself, tight being what easeSweep or loftFold said of it.
func crossingFix(tight string, p CompiledPart) string {
	switch {
	case tight != "":
		return tight
	case p.piece:
		return "the piece folds where the surface turns more tightly than it is wide or high: give the cover a smaller size, or cover the surface in two parts"
	}
	if p.strip {
		return "where it turns within less than its own width, narrow the sections, spread them or end the part and start another"
	}
	return "check the primitive's dimensions, such as a sweep whose radius is wider than its path's bend"
}

// RequireSolids makes errors of the warnings among ds about parts of a that pass through themselves, for an output that what, such as a slicer, reads as solids.
func (a *CompiledAssembly) RequireSolids(ds []diag.Diagnostic, what string) {
	for i, d := range ds {
		if d.Severity == diag.Warning && d.Code == diag.CodeCADGeometry && d.Field == "parts" && slices.Contains(a.Crossing, d.Object) {
			ds[i].Severity = diag.Error
			ds[i].Message = strings.Replace(d.Message, "it is built and renders, but bounds no solid to cut, print or measure", "it bounds no solid, as "+what+" needs", 1)
		}
	}
}

// placed is where a named part already stands, and what it is made of.
type placed struct {
	cadcore.BBox
	parts []CompiledPart
}

type compiler struct {
	doc       *cadcore.Doc
	templates map[string]cadcore.TemplateDecl
	materials []CompiledMaterial
	matMap    map[string]CompiledMaterial
	vars      map[string]float64
	diags     []diag.Diagnostic
	anonSeq   int
	// zUp reads the file's coordinates with +Z up (frame.go).
	zUp  bool
	opts CompileOptions
	// size is the diagonal of the whole model when the file finishes its edges, so segment counts nobody gave follow from it (roundSegs), and rough builds the model's bare parts only to find it.
	size  float64
	rough bool
	// bareGears says a gear built now gets no chamfer unasked: an op still to come bevels it, its own or one of a group, template or part it goes into, or it is a tool that cuts, whose chamfer would leave its shape in the part.
	bareGears bool
	// toolEdges holds the edges entries on tools that were reported (warnToolEdges).
	toolEdges map[cadcore.Span]bool
	// tight says of the sweeps that cross themselves in a bend which one it is, and lofts are the sections of the lofts, to find where one of them does.
	tight map[cadcore.Span]string
	lofts map[cadcore.Span][][]cadcore.Vec3
	// faces are the font files read so far.
	faces map[string]*typeface.Face
	// sealed holds the materials that are no glass for all their name says (sealGlass).
	sealed map[string]bool
}

func (c *compiler) cancelled() bool {
	return c.opts.Context != nil && c.opts.Context.Err() != nil
}

func (c *compiler) nextAnon(prefix string) string {
	c.anonSeq++
	return fmt.Sprintf("%s_%d", prefix, c.anonSeq)
}

func (c *compiler) err(code string, sp cadcore.Span, field, obj, msg, fix string) {
	c.diags = append(c.diags, diag.Diagnostic{
		Severity: diag.Error,
		Code:     code,
		Stage:    diag.StageCAD,
		File:     c.doc.File,
		Line:     sp.Line,
		Column:   sp.Col,
		Field:    field,
		Object:   obj,
		Message:  msg,
		Fix:      fix,
	})
}

func (c *compiler) warn(code string, sp cadcore.Span, field, obj, msg, fix string) {
	c.err(code, sp, field, obj, msg, fix)
	c.diags[len(c.diags)-1].Severity = diag.Warning
}

func (c *compiler) sortedDiags() []diag.Diagnostic {
	if len(c.diags) == 0 {
		return nil
	}
	diag.Sort(c.diags)
	return c.diags
}

func (c *compiler) eval(e cadcore.Expr, vars map[string]float64, field, obj string) (float64, bool) {
	v, err := EvalExpr(e.Raw, vars)
	if err != nil {
		c.err(diag.CodeCADExpr, e.Span, field, obj, err.Error(), "")
		return 0, false
	}
	return v, true
}

func (c *compiler) evalOpt(e cadcore.Expr, def float64, vars map[string]float64, field, obj string) (float64, bool) {
	if !e.Set {
		return def, true
	}
	return c.eval(e, vars, field, obj)
}

func (c *compiler) evalIntOpt(e cadcore.Expr, def int, vars map[string]float64, field, obj string) (int, bool) {
	if !e.Set {
		return def, true
	}
	v, ok := c.eval(e, vars, field, obj)
	if !ok {
		return 0, false
	}
	return int(math.Round(v)), true
}

func (c *compiler) evalVec3(ve cadcore.Vec3Expr, vars map[string]float64, field, obj string) (cadcore.Vec3, bool) {
	x, okX := c.eval(ve.X, vars, field, obj)
	y, okY := c.eval(ve.Y, vars, field, obj)
	z, okZ := c.eval(ve.Z, vars, field, obj)
	return cadcore.Vec3{X: x, Y: y, Z: z}, okX && okY && okZ
}

func (c *compiler) evalVec2Slice(es []cadcore.Vec2Expr, vars map[string]float64, field, obj string) ([]cadcore.Vec2, bool) {
	out := make([]cadcore.Vec2, 0, len(es))
	okAll := true
	for _, p := range es {
		x, okX := c.eval(p.X, vars, field, obj)
		y, okY := c.eval(p.Y, vars, field, obj)
		if !okX || !okY {
			okAll = false
			continue
		}
		out = append(out, cadcore.Vec2{X: x, Y: y})
	}
	return out, okAll
}

func (c *compiler) evalVec3Slice(es []cadcore.Vec3Expr, vars map[string]float64, field, obj string) ([]cadcore.Vec3, bool) {
	out := make([]cadcore.Vec3, 0, len(es))
	okAll := true
	for _, p := range es {
		v, ok := c.evalVec3(p, vars, field, obj)
		if !ok {
			okAll = false
			continue
		}
		out = append(out, v)
	}
	return out, okAll
}

// buildPartList builds decls, which see one another by name in scope. A cover, and what lies on a part, waits for the parts it names, wherever they stand among decls; the model keeps the order of the file.
func (c *compiler) buildPartList(decls []cadcore.PartDecl, vars map[string]float64, scope map[string]placed, namePrefix, inheritedMat string, depth int) []CompiledPart {
	built := make([][]CompiledPart, len(decls))
	build := func(i int) {
		pd := decls[i]
		parts := c.buildPart(pd, vars, scope, namePrefix, inheritedMat, depth)
		if built[i] = parts; len(parts) == 0 || pd.Name == "" {
			return
		}
		// Register the local name's combined BBox in scope for subsequent parts' on/align, as its own warps leave it.
		parts = c.settled(parts)
		bb := cadcore.EmptyBBox()
		for _, p := range parts {
			bb.ExpandBox(p.Mesh.Bounds())
		}
		scope[pd.Name] = placed{bb, parts}
		if namePrefix != "" {
			scope[namePrefix+"."+pd.Name] = placed{bb, parts}
		}
	}
	var waiting []int
	for i := range decls {
		if coverWaits(decls, i, scope, namePrefix) {
			waiting = append(waiting, i)
			continue
		}
		build(i)
	}
	for len(waiting) > 0 {
		k := max(slices.IndexFunc(waiting, func(i int) bool { return !coverWaits(decls, i, scope, namePrefix) }), 0)
		build(waiting[k])
		waiting = slices.Delete(waiting, k, k+1)
	}
	return slices.Concat(built...)
}

// coverWaits reports whether decls[i] is a cover, or lies on a part, and names another of decls which is not built yet.
func coverWaits(decls []cadcore.PartDecl, i int, scope map[string]placed, namePrefix string) bool {
	cv := &decls[i].Cover
	var names []string
	if cv.Set {
		names = append([]string{cv.On}, cv.Except...)
	}
	if decls[i].Onto.Set {
		names = append(names, decls[i].Onto.Target)
	}
	return slices.ContainsFunc(names, func(name string) bool {
		if _, ok := scope[name]; ok {
			return false
		}
		return slices.ContainsFunc(decls, func(o cadcore.PartDecl) bool {
			return o.Name != "" && o.Name != decls[i].Name && (o.Name == name || namePrefix+"."+o.Name == name)
		})
	})
}

func (c *compiler) buildPart(pd cadcore.PartDecl, vars map[string]float64, scope map[string]placed, namePrefix, inheritedMat string, depth int) []CompiledPart {
	if c.cancelled() {
		return nil
	}
	localName := pd.Name
	if localName == "" {
		base := pd.Primitive
		if base == "" {
			base = pd.Use
		}
		if pd.Cover.Set {
			base = "cover"
		}
		if pd.Heap.Set {
			base = "heap"
		}
		if base == "" {
			base = "group"
		}
		localName = c.nextAnon(base)
	}
	fullName := localName
	if namePrefix != "" {
		fullName = namePrefix + "." + localName
	}

	if slices.ContainsFunc(pd.Patterns, func(p cadcore.PatternSpec) bool { return len(p.With) > 0 }) {
		return c.buildCopies(pd, localName, vars, scope, namePrefix, inheritedMat, depth)
	}

	matName := inheritedMat
	if pd.Material != "" {
		if _, ok := c.matMap[pd.Material]; !ok {
			c.err(diag.CodeCADRef, pd.Span, "material", fullName, fmt.Sprintf("unknown material %q", pd.Material), "declare it under top-level materials:")
			return nil
		}
		matName = pd.Material
	}

	bare := c.bareGears
	defer func() { c.bareGears = bare }()
	c.bareGears = bare || bevels(pd.Ops)
	if !c.stand(&pd, vars, fullName) {
		return nil
	}
	if pd.Onto.Set && !c.fitOnto(&pd, vars, scope, fullName) {
		return nil
	}
	var items []CompiledPart
	switch {
	case pd.Primitive != "":
		mesh, ok := c.buildPrimitive(pd, vars, fullName)
		if !ok {
			return nil
		}
		items = []CompiledPart{{
			Name:     fullName,
			Material: matName,
			Mesh:     mesh,
			Span:     pd.Span,
			asIs:     kindOf(pd) == "mesh" || kindOf(pd) == "thread" || pd.Onto.Set || pd.Font == cadcore.BrushFont,
			lapped:   kindOf(pd) == "text" || kindOf(pd) == "gear",
			stiff:    kindOf(pd) == "mesh" || kindOf(pd) == "thread" || kindOf(pd) == "gear",
			strip:    kindOf(pd) == "loft" || kindOf(pd) == "sweep",
		}}

	case pd.Use != "":
		if depth >= maxTemplateDepth {
			c.err(diag.CodeCADRef, pd.Span, "use", fullName, fmt.Sprintf("template expansion exceeded max depth (%d) for %q", maxTemplateDepth, pd.Use), "remove circular template references")
			return nil
		}
		tmpl, ok := c.templates[pd.Use]
		if !ok {
			c.err(diag.CodeCADRef, pd.Span, "use", fullName, fmt.Sprintf("unknown template %q", pd.Use), "declare it under top-level templates:")
			return nil
		}
		childVars := make(map[string]float64, len(vars)+len(tmpl.Params)+len(pd.With))
		for k, v := range vars {
			childVars[k] = v
		}
		// Evaluate template default params first, then override with caller's `with:`.
		withOverride := make(map[string]cadcore.ParamDecl, len(pd.With))
		for _, w := range pd.With {
			withOverride[w.Name] = w
		}
		for _, tp := range tmpl.Params {
			if ov, has := withOverride[tp.Name]; has {
				v, ok := c.eval(ov.Expr, vars, "with."+ov.Name, fullName)
				if !ok {
					return nil
				}
				childVars[tp.Name] = v
				delete(withOverride, tp.Name)
			} else {
				v, ok := c.eval(tp.Expr, childVars, "templates."+tmpl.Name+".params."+tp.Name, fullName)
				if !ok {
					return nil
				}
				childVars[tp.Name] = v
			}
		}
		// Any additional `with:` params not declared as defaults in template.
		for _, w := range pd.With {
			if _, remaining := withOverride[w.Name]; !remaining {
				continue
			}
			v, ok := c.eval(w.Expr, vars, "with."+w.Name, fullName)
			if !ok {
				return nil
			}
			childVars[w.Name] = v
		}
		childScope := make(map[string]placed)
		items = c.buildPartList(tmpl.Parts, childVars, childScope, fullName, matName, depth+1)

	case len(pd.Parts) > 0:
		childScope := make(map[string]placed)
		items = c.buildPartList(pd.Parts, vars, childScope, fullName, matName, depth+1)

	case pd.Cover.Set:
		items = c.buildCover(pd, vars, scope, matName, fullName)

	case pd.Heap.Set:
		items = c.buildHeap(pd, vars, scope, matName, fullName)
	}

	if len(items) == 0 || !c.mark(items, pd, vars, localName, fullName) {
		return nil
	}

	// 0. Apply sequential hard-surface modifiers and manifold booleans in local part space, up to the first op in the world frame.
	localOps, worldOps := pd.Ops, []cadcore.OpDecl(nil)
	if k := slices.IndexFunc(pd.Ops, func(o cadcore.OpDecl) bool { return o.World }); k >= 0 {
		localOps, worldOps = pd.Ops[:k], pd.Ops[k:]
	}
	if c.rough {
		localOps, worldOps = nil, nil
	}
	c.bareGears = bare || bevels(worldOps)
	if len(localOps) > 0 {
		items = c.settled(items)
		marks := marksOf(items)
		if !c.applyOps(items, localOps, 0, false, vars, scope, matName, fullName, depth) {
			return nil
		}
		setMarks(items, marks)
	}

	if len(pd.Warp) > 0 && !c.rough && !c.warp(items, &pd, vars, fullName) {
		return nil
	}

	// 1. Apply local transforms: scale -> mirror -> rot/rotDeg -> move/pos.
	if !c.applyTransforms(items, pd, vars, fullName) {
		return nil
	}

	// 2. Apply relational placement: `onto`, `on` and `align`.
	if pd.Onto.Set {
		items = c.settled(items)
	}
	if pd.Onto.Set && !c.applyOnto(items, pd, vars, scope, fullName) {
		return nil
	}
	if pd.On.Set {
		if !c.applyOn(items, pd.On, vars, scope, fullName) {
			return nil
		}
	}
	if pd.Align.Set {
		if !c.applyAlign(items, pd.Align, vars, scope, fullName) {
			return nil
		}
	}

	// 3. Ops in the world frame run on the placed part, before it is repeated.
	c.bareGears = bare
	if len(worldOps) > 0 {
		items = c.settled(items)
		marks := marksOf(items)
		if !c.applyOps(items, worldOps, len(localOps), true, vars, scope, matName, fullName, depth) {
			return nil
		}
		setMarks(items, marks)
	}

	if pd.Edges.Set {
		if !c.partEdges(items, pd.Edges, vars, fullName) {
			return nil
		}
	}

	if pd.Fasten.Set && !c.partFasten(items, &pd, vars, namePrefix, fullName) {
		return nil
	}

	if !c.partFinish(items, &pd, vars, fullName) {
		return nil
	}

	// 4. Apply pattern expansion.
	for k := range pd.Patterns {
		if items = c.applyPattern(items, nil, &pd.Patterns[k], k, vars, matName, fullName); items == nil {
			return nil
		}
	}
	return items
}

// bevels reports whether one of ops is a bevel.
func bevels(ops []cadcore.OpDecl) bool {
	return slices.ContainsFunc(ops, func(o cadcore.OpDecl) bool { return o.Op == "bevel" })
}

func kindOf(pd cadcore.PartDecl) string { return strings.ToLower(strings.TrimSpace(pd.Primitive)) }

func (c *compiler) buildPrimitive(pd cadcore.PartDecl, vars map[string]float64, obj string) (*cadcore.PolyMesh, bool) {
	kind := kindOf(pd)
	var (
		mesh *cadcore.PolyMesh
		err  error
	)
	switch kind {
	case "box", "cube":
		var w, h, d float64
		if pd.Size.Set {
			sz, ok := c.evalVec3(pd.Size, vars, "size", obj)
			if !ok {
				return nil, false
			}
			sz = c.extent(sz)
			w, h, d = sz.X, sz.Y, sz.Z
		} else {
			var okW, okH, okD bool
			w, okW = c.evalOpt(pd.Width, 1, vars, "width", obj)
			h, okH = c.evalOpt(pd.Height, 1, vars, "height", obj)
			d, okD = c.evalOpt(pd.Depth, 1, vars, "depth", obj)
			if !okW || !okH || !okD {
				return nil, false
			}
		}
		mesh, err = cadcore.Box(w, h, d)

	case "cylinder":
		r, okR := c.evalOpt(pd.Radius, 0.5, vars, "radius", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		segs, okS := c.evalIntOpt(pd.Segments, c.roundSegs(r, 32), vars, "segments", obj)
		if !okR || !okH || !okS {
			return nil, false
		}
		mesh, err = cadcore.Cylinder(r, h, segs)

	case "cone", "frustum":
		rBotExpr := pd.RadiusBottom
		if !rBotExpr.Set {
			rBotExpr = pd.Radius
		}
		rBot, okB := c.evalOpt(rBotExpr, 0.5, vars, "radiusBottom", obj)
		rTop, okT := c.evalOpt(pd.RadiusTop, 0, vars, "radiusTop", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		segs, okS := c.evalIntOpt(pd.Segments, c.roundSegs(max(rBot, rTop), 32), vars, "segments", obj)
		if !okB || !okT || !okH || !okS {
			return nil, false
		}
		mesh, err = cadcore.Cone(rBot, rTop, h, segs)

	case "sphere":
		r, okR := c.evalOpt(pd.Radius, 0.5, vars, "radius", obj)
		segs, okS := c.evalIntOpt(pd.Segments, c.roundSegs(r, 32), vars, "segments", obj)
		rings, okRi := c.evalIntOpt(pd.Rings, c.roundSegs(r, 32)/2, vars, "rings", obj)
		if !okR || !okS || !okRi {
			return nil, false
		}
		mesh, err = cadcore.Sphere(r, segs, rings)

	case "torus":
		maj, okMaj := c.evalOpt(pd.MajorRadius, 0.5, vars, "majorRadius", obj)
		min, okMin := c.evalOpt(pd.MinorRadius, 0.15, vars, "minorRadius", obj)
		majSegs, okMS := c.evalIntOpt(pd.MajorSegments, c.roundSegs(maj+min, 32), vars, "majorSegments", obj)
		minSegs, okNS := c.evalIntOpt(pd.MinorSegments, c.roundSegs(min, 16), vars, "minorSegments", obj)
		if !okMaj || !okMin || !okMS || !okNS {
			return nil, false
		}
		mesh, err = cadcore.Torus(maj, min, majSegs, minSegs)

	case "pipe", "tube":
		outR, okO := c.evalOpt(pd.OuterRadius, 0.5, vars, "outerRadius", obj)
		inR, okI := c.evalOpt(pd.InnerRadius, 0.3, vars, "innerRadius", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		segs, okS := c.evalIntOpt(pd.Segments, c.roundSegs(outR, 32), vars, "segments", obj)
		if !okO || !okI || !okH || !okS {
			return nil, false
		}
		mesh, err = cadcore.Pipe(outR, inR, h, segs)

	case "extrude2d":
		outer, okP := c.evalProfile(pd.Profile, true, vars, "profile", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		if !okP || !okH {
			return nil, false
		}
		var holes [][]cadcore.Vec2
		for hi, hExpr := range pd.Holes {
			hp, ok := c.evalProfile(hExpr, true, vars, fmt.Sprintf("holes[%d]", hi), obj)
			if !ok {
				return nil, false
			}
			holes = append(holes, hp)
		}
		if mesh, err = c.extrude(pd, outer, holes, h, obj); mesh == nil && err == nil {
			return nil, false
		}

	case "revolve", "lathe":
		prof, okP := c.evalProfile(pd.Profile, false, vars, "profile", obj)
		wide := 0.0
		for _, p := range prof {
			wide = max(wide, p.X)
		}
		segs, okS := c.evalIntOpt(pd.Segments, c.roundSegs(wide, 32), vars, "segments", obj)
		if !okP || !okS {
			return nil, false
		}
		var ang float64
		if pd.Angle.Set {
			var ok bool
			ang, ok = c.eval(pd.Angle, vars, "angle", obj)
			if !ok {
				return nil, false
			}
		} else if pd.AngleDeg.Set {
			deg, ok := c.eval(pd.AngleDeg, vars, "angleDeg", obj)
			if !ok {
				return nil, false
			}
			ang = deg * math.Pi / 180.0
		}
		if cadcore.RevolvesRing(prof) {
			c.warn(diag.CodeCADGeometry, pd.Profile.Span, "profile", obj, "the profile starts and ends off the axis with its ends beside each other, so it is closed onto itself and the middle stays open", "repeat the first point at the end to say so, or start and end at r = 0 for a solid")
			prof = append(slices.Clone(prof), prof[0])
		}
		mesh, err = cadcore.Revolve(prof, segs, ang)

	case "loft":
		var secs [][]cadcore.Vec3
		for si, sExpr := range pd.Sections {
			pts, ok := c.evalVec3Slice(sExpr, vars, fmt.Sprintf("sections[%d]", si), obj)
			if !ok {
				return nil, false
			}
			for i := range pts {
				pts[i] = c.pt(pts[i])
			}
			secs = append(secs, pts)
		}
		mesh, err = cadcore.Loft(secs, pd.Closed)
		if !c.rough {
			c.lofts[pd.Span] = secs
		}

	case "sweep":
		prof, okP := c.evalProfile(pd.Profile, true, vars, "profile", obj)
		endSc, okES := c.evalOpt(pd.EndScale, 1.0, vars, "endScale", obj)
		if !okP || !okES {
			return nil, false
		}
		if !pd.Profile.Set {
			if !pd.Radius.Set {
				c.err(diag.CodeCADGeometry, pd.Span, "profile", obj, "sweep needs a profile or a radius", "give profile: [[x, y], ...] or radius: r for a circle")
				return nil, false
			}
			r, okR := c.eval(pd.Radius, vars, "radius", obj)
			segs, okS := c.evalIntOpt(pd.Segments, c.roundSegs(r, 16), vars, "segments", obj)
			if !okR || !okS {
				return nil, false
			}
			if r <= 0 || segs < 3 {
				c.err(diag.CodeCADGeometry, pd.Span, "radius", obj, fmt.Sprintf("a circular sweep profile needs a positive radius and at least 3 segments, got radius %g and %d segments", r, segs), "")
				return nil, false
			}
			for i := range segs {
				th := 2 * math.Pi * float64(i) / float64(segs)
				prof = append(prof, cadcore.Vec2{X: r * math.Cos(th), Y: r * math.Sin(th)})
			}
		} else if pd.Radius.Set {
			c.err(diag.CodeCADGeometry, pd.Radius.Span, "radius", obj, "sweep takes a profile or a radius, not both", "")
			return nil, false
		}
		closed := pd.Closed
		var path []cadcore.Vec3
		if pd.PathCurve.Set {
			pts, full, ok := c.curvePoints(pd.PathCurve, vars, closed, obj)
			if !ok {
				return nil, false
			}
			path, closed = pts, closed || full
		} else {
			pts, ok := c.evalVec3Slice(pd.Path, vars, "path", obj)
			if !ok {
				return nil, false
			}
			for i := range pts {
				pts[i] = c.pt(pts[i])
			}
			path = pts
		}
		var twist float64
		if pd.Twist.Set {
			var ok bool
			twist, ok = c.eval(pd.Twist, vars, "twist", obj)
			if !ok {
				return nil, false
			}
		} else if pd.TwistDeg.Set {
			deg, ok := c.eval(pd.TwistDeg, vars, "twistDeg", obj)
			if !ok {
				return nil, false
			}
			twist = deg * math.Pi / 180.0
		}
		opts := cadcore.SweepOptions{EndScale: endSc, Twist: twist, Closed: closed}
		if pd.ProfileAxis.Set {
			axis, ok := c.evalVec3(pd.ProfileAxis, vars, "profileAxis", obj)
			if !ok {
				return nil, false
			}
			axis = c.pt(axis)
			opts.ProfileAxis = &axis
		}
		if len(pd.PathScales) > 0 {
			if pd.EndScale.Set {
				c.err(diag.CodeCADGeometry, pd.EndScale.Span, "endScale", obj, "sweep takes pathScales or endScale, not both", "")
				return nil, false
			}
			scales, ok := c.evalVec2Slice(pd.PathScales, vars, "pathScales", obj)
			if !ok {
				return nil, false
			}
			if n := len(pd.PathCurve.Smooth); n == len(scales) && n > 0 {
				scales = smoothScales(scales, len(path), closed)
			}
			opts.PathScales = scales
		}
		if pd.Sag.Set {
			sag, ok := c.eval(pd.Sag, vars, "sag", obj)
			if !ok {
				return nil, false
			}
			if sag < 0 || math.IsNaN(sag) || math.IsInf(sag, 0) {
				c.err(diag.CodeCADGeometry, pd.Sag.Span, "sag", obj, "sag must be finite and nonnegative", "")
				return nil, false
			}
			if sag > 0 {
				if closed || pd.PathCurve.Set || len(path) != 2 || (path[0].X == path[1].X && path[0].Z == path[1].Z) || len(opts.PathScales) != 0 {
					c.err(diag.CodeCADGeometry, pd.Sag.Span, "sag", obj, "sag needs two horizontally separated endpoints on an open sweep without pathScales", "use endScale for taper")
					return nil, false
				}
				// Keep the support points exact and sample the midpoint even on sloping spans.
				const spans = 24
				a, b := path[0], path[1]
				path = make([]cadcore.Vec3, spans+1)
				path[0], path[spans] = a, b
				for i := 1; i < spans; i++ {
					t := float64(i) / spans
					path[i] = a.Lerp(b, t)
					path[i].Y -= 4 * t * (1 - t) * sag
				}
			}
		}
		mesh, err = cadcore.Sweep(prof, path, opts)
		if err == nil && len(pd.PathCurve.Smooth) > 0 {
			var tight string
			if mesh, tight = easeSweep(mesh, prof, path, opts); tight != "" && !c.rough {
				c.tight[pd.Span] = tight
			}
		}

	case "gear":
		teeth, okTe := c.evalIntOpt(pd.Teeth, 12, vars, "teeth", obj)
		mod, okM := c.evalOpt(pd.Module, 0.02, vars, "module", obj)
		thickExpr := pd.Thickness
		if !thickExpr.Set {
			thickExpr = pd.Height
		}
		thick, okTh := c.evalOpt(thickExpr, 0.05, vars, "thickness", obj)
		bore, okB := c.evalOpt(pd.BoreRadius, 0, vars, "boreRadius", obj)
		boreSegs, okBS := c.evalIntOpt(pd.BoreSegments, cadcore.GearBoreSegs, vars, "boreSegments", obj)
		flank, okF := c.evalIntOpt(pd.FlankSegments, cadcore.GearFlankSegs, vars, "flankSegments", obj)
		fillet, okRF := c.evalOpt(pd.RootFillet, cadcore.GearRootFillet*mod, vars, "rootFillet", obj)
		cham := cadcore.GearChamfer * mod
		if pd.Chamfer == nil && c.bareGears || pd.Chamfer != nil && !*pd.Chamfer {
			cham = 0
		}
		cham, okC := c.evalOpt(pd.ChamferWidth, cham, vars, "chamfer", obj)
		if !okTe || !okM || !okTh || !okB || !okBS || !okF || !okRF || !okC {
			return nil, false
		}
		if fillet < 0 || cham < 0 {
			c.err(diag.CodeCADGeometry, pd.Span, "primitive", obj, fmt.Sprintf("a gear's rootFillet and chamfer must not be negative, got %g and %g", fillet, cham), "0 leaves the corner square")
			return nil, false
		}
		if flank < 1 {
			c.err(diag.CodeCADGeometry, pd.FlankSegments.Span, "flankSegments", obj, fmt.Sprintf("flankSegments must be at least 1, got %d", flank), "")
			return nil, false
		}
		var pa float64
		if pd.PressureAngle.Set {
			var ok bool
			pa, ok = c.eval(pd.PressureAngle, vars, "pressureAngle", obj)
			if !ok {
				return nil, false
			}
		} else if pd.PressureAngleDeg.Set {
			deg, ok := c.eval(pd.PressureAngleDeg, vars, "pressureAngleDeg", obj)
			if !ok {
				return nil, false
			}
			pa = deg * math.Pi / 180.0
		}
		mesh, err = cadcore.Gear(cadcore.GearOptions{
			Teeth:         teeth,
			Module:        mod,
			Thickness:     thick,
			PressureAngle: pa,
			BoreRadius:    bore,
			BoreSegs:      boreSegs,
			FlankSegs:     flank,
			RootFillet:    fillet,
			Chamfer:       cham,
		})

	case "mesh":
		if mesh = c.buildMesh(pd, obj); mesh == nil {
			return nil, false
		}

	case "thread":
		if pd.Size.Set {
			mesh, err = c.buildISOThread(pd, vars, obj)
			if mesh == nil && err == nil {
				return nil, false
			}
			break
		}
		if pd.Length.Set || pd.Internal || pd.LeftHand || pd.Chamfer != nil {
			c.err(diag.CodeSchema, pd.Span, "size", obj, "length, internal, hand and chamfer shape an ISO thread, which needs size", "give size: the nominal diameter, such as 8 for M8 in mm")
			return nil, false
		}
		r, okR := c.evalOpt(pd.Radius, 0.05, vars, "radius", obj)
		pitch, okPi := c.evalOpt(pd.Pitch, 0.015, vars, "pitch", obj)
		turns, okTu := c.evalIntOpt(pd.Turns, 4, vars, "turns", obj)
		depth, okD := c.evalOpt(pd.Depth, 0, vars, "depth", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 24, vars, "segments", obj)
		if !okR || !okPi || !okTu || !okD || !okS {
			return nil, false
		}
		mesh, err = cadcore.Thread(cadcore.ThreadOptions{
			Radius: r,
			Pitch:  pitch,
			Turns:  turns,
			Depth:  depth,
			Segs:   segs,
		})

	case "text":
		if pd.Text == "" {
			c.err(diag.CodeSchema, pd.Span, "text", obj, "text needs text: the string to write", "")
			return nil, false
		}
		size := 1.0
		if pd.Size.Set {
			v, ok := c.eval(pd.Size.X, vars, "size", obj)
			if !ok {
				return nil, false
			}
			size = v
		}
		thick := size / 5
		if pd.Onto.Set {
			thick = paintDepth * size
		}
		depth, okD := c.evalOpt(pd.Depth, thick, vars, "depth", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 4, vars, "segments", obj)
		if !okD || !okS {
			return nil, false
		}
		face, ok := c.face(pd, obj)
		if !ok {
			return nil, false
		}
		mesh, err = cadcore.Text(cadcore.TextOptions{Text: pd.Text, Font: pd.Font, Face: face, Size: size, Depth: depth, Align: pd.TextAlign, Segs: segs, Vertical: pd.Vertical})

	default:
		c.err(diag.CodeCADGeometry, pd.Span, "primitive", obj,
			fmt.Sprintf("unknown primitive %q", pd.Primitive),
			formspec.ValueFix("primitive", pd.Primitive, []string{"box", "cylinder", "cone", "sphere", "torus", "pipe", "extrude2d", "revolve", "loft", "sweep", "gear", "thread", "text", "mesh"}, "supported primitives: box, cylinder, cone, sphere, torus, pipe, extrude2d, revolve, loft, sweep, gear, thread, text, mesh"))
		return nil, false
	}

	if err != nil {
		c.err(diag.CodeCADGeometry, pd.Span, "primitive", obj, err.Error(), "")
		return nil, false
	}
	if kind != "gear" && (pd.RootFillet.Set || pd.FlankSegments.Set || pd.ChamferWidth.Set) {
		c.err(diag.CodeSchema, pd.Span, "chamfer", obj, fmt.Sprintf("rootFillet, flankSegments and the width of a chamfer shape a gear, not %s", kind), "round other parts with a bevel op or edges")
		return nil, false
	}
	if kind != "mesh" && (pd.File != "" || pd.Repair) {
		c.err(diag.CodeSchema, pd.Span, "file", obj, fmt.Sprintf("file and repair apply to mesh, not %s", kind), "")
		return nil, false
	}
	if pd.Axis != "" {
		switch kind {
		case "cylinder", "cone", "frustum", "pipe", "tube", "thread":
		default:
			c.err(diag.CodeSchema, pd.Span, "axis", obj, fmt.Sprintf("axis applies to cylinder, cone and pipe, not %s", kind), "turn other primitives with rot or rotDeg")
			return nil, false
		}
	}
	if d := c.axisDir(pd.Axis); d.Y < 0.5 {
		// Laid on its side, the ends are no longer the top and bottom faces.
		mesh.Transform(cadcore.YOnto(d))
		end := "cap"
		if kind == "pipe" || kind == "tube" {
			end = "rim"
		}
		for i, f := range mesh.Faces {
			if f.Tag == "top" || f.Tag == "bottom" {
				mesh.Faces[i].Tag = end
			}
		}
	}
	return mesh, true
}

func (c *compiler) applyTransforms(items []CompiledPart, pd cadcore.PartDecl, vars map[string]float64, obj string) bool {
	mat := cadcore.Mat4Identity()
	changed := false

	if pd.Scale.Set {
		sc, ok := c.evalVec3(pd.Scale, vars, "scale", obj)
		if !ok {
			return false
		}
		sc = c.extent(sc)
		if sc.X == 0 || sc.Y == 0 || sc.Z == 0 {
			c.err(diag.CodeCADGeometry, pd.Scale.Span, "scale", obj, "scale components must be non-zero", "")
			return false
		}
		mat = cadcore.Mat4Scale(sc).Mul(mat)
		changed = true
	}

	if pd.Mirror[0] || pd.Mirror[1] || pd.Mirror[2] {
		ms := cadcore.Vec3{X: 1, Y: 1, Z: 1}
		for a, on := range pd.Mirror {
			if on {
				k, _ := c.axisIndex(a)
				ms.SetAxis(k, -1)
			}
		}
		mat = cadcore.Mat4Scale(ms).Mul(mat)
		changed = true
	}

	if pd.Rot.Set {
		r, ok := c.evalVec3(pd.Rot, vars, "rot", obj)
		if !ok {
			return false
		}
		mat = c.rotation(cadcore.Mat4RotateEuler(r)).Mul(mat)
		changed = true
	} else if pd.RotDeg.Set {
		rd, ok := c.evalVec3(pd.RotDeg, vars, "rotDeg", obj)
		if !ok {
			return false
		}
		rad := rd.Scale(math.Pi / 180.0)
		mat = c.rotation(cadcore.Mat4RotateEuler(rad)).Mul(mat)
		changed = true
	}

	if pd.From.Set || pd.Dir.Set {
		if changed {
			for i := range items {
				items[i].Mesh.Transform(mat)
			}
		}
		if mat, changed = c.standing(items, pd, vars, obj); !changed {
			return false
		}
	}

	if pd.Move.Set {
		mv, ok := c.evalVec3(pd.Move, vars, "move", obj)
		if !ok {
			return false
		}
		mat = cadcore.Mat4Translate(c.pt(mv)).Mul(mat)
		changed = true
	}

	if changed {
		for i := range items {
			items[i].Mesh.Transform(mat)
		}
	}
	return true
}

func combinedBounds(items []CompiledPart) cadcore.BBox {
	bb := cadcore.EmptyBBox()
	for _, it := range items {
		bb.ExpandBox(it.Mesh.Bounds())
	}
	return bb
}

// wholeOf is the box around items, which a group is bent, twisted, tapered or sheared in, or nil for a single part, which is deformed by itself.
func wholeOf(items []CompiledPart) *cadcore.BBox {
	if len(items) < 2 {
		return nil
	}
	b := combinedBounds(items)
	return &b
}

func (c *compiler) applyOn(items []CompiledPart, on cadcore.OnSpec, vars map[string]float64, scope map[string]placed, obj string) bool {
	targetBB, ok := scope[on.Target]
	if !ok {
		c.err(diag.CodeCADRef, on.Span, "on", obj, fmt.Sprintf("on target part %q not found (must be declared earlier in the same scope)", on.Target), "")
		return false
	}
	off, ok := c.evalOpt(on.Offset, 0, vars, "on.offset", obj)
	if !ok {
		return false
	}
	cur := combinedBounds(items)
	var delta cadcore.Vec3
	on.Face = c.axisLabel(strings.ToLower(strings.TrimSpace(on.Face)))
	switch strings.ToLower(strings.TrimSpace(on.Face)) {
	case "", "top", "+y":
		delta.Y = targetBB.Max.Y - cur.Min.Y + off
	case "bottom", "-y":
		delta.Y = targetBB.Min.Y - cur.Max.Y - off
	case "right", "+x":
		delta.X = targetBB.Max.X - cur.Min.X + off
	case "left", "-x":
		delta.X = targetBB.Min.X - cur.Max.X - off
	case "front", "+z":
		delta.Z = targetBB.Max.Z - cur.Min.Z + off
	case "back", "-z":
		delta.Z = targetBB.Min.Z - cur.Max.Z - off
	}
	for i := range items {
		items[i].Mesh.Translate(delta)
	}
	return true
}

func (c *compiler) applyAlign(items []CompiledPart, al cadcore.AlignSpec, vars map[string]float64, scope map[string]placed, obj string) bool {
	cur := combinedBounds(items)
	var delta cadcore.Vec3

	axes := [3]struct {
		idx  int
		name string
		spec cadcore.AxisAlignSpec
	}{
		{0, "x", al.X},
		{1, "y", al.Y},
		{2, "z", al.Z},
	}

	for _, ax := range axes {
		if !ax.spec.Set {
			continue
		}
		// An axis that points the other way in kiln's frame swaps min and max and negates coordinates.
		k, sign := c.axisIndex(ax.idx)
		flip := func(a string) string {
			switch {
			case sign > 0:
				return a
			case a == "min":
				return "max"
			case a == "max":
				return "min"
			}
			return a
		}
		curVal := bboxAnchor(cur, k, flip(ax.spec.Anchor))
		off, ok := c.evalOpt(ax.spec.Offset, 0, vars, "align."+ax.name+".offset", obj)
		if !ok {
			return false
		}
		off *= sign
		var targetVal float64
		if ax.spec.ToKeyword != "" {
			tName := ax.spec.Target
			if tName == "" {
				tName = al.Target
			}
			if tName == "" {
				c.err(diag.CodeCADRef, ax.spec.Span, "align."+ax.name, obj,
					fmt.Sprintf("align.%s=%q requires a target part (set align.target or align.%s.target)", ax.name, ax.spec.ToKeyword, ax.name), "")
				return false
			}
			tBB, ok := scope[tName]
			if !ok {
				c.err(diag.CodeCADRef, ax.spec.Span, "align."+ax.name, obj,
					fmt.Sprintf("align target part %q not found (must be declared earlier in the same scope)", tName), "")
				return false
			}
			targetVal = bboxAnchor(tBB.BBox, k, flip(ax.spec.ToKeyword))
		} else {
			v, ok := c.eval(ax.spec.ToValue, vars, "align."+ax.name, obj)
			if !ok {
				return false
			}
			targetVal = sign * v
		}
		delta.SetAxis(k, targetVal-curVal+off)
	}

	for i := range items {
		items[i].Mesh.Translate(delta)
	}
	return true
}

func bboxAnchor(b cadcore.BBox, axis int, anchor string) float64 {
	switch anchor {
	case "min":
		return b.Min.Axis(axis)
	case "max":
		return b.Max.Axis(axis)
	default:
		return 0.5 * (b.Min.Axis(axis) + b.Max.Axis(axis))
	}
}

func (c *compiler) compileMaterial(md cadcore.MaterialDecl) (CompiledMaterial, bool) {
	if !c.sealed[md.Name] {
		md = glassOf(md)
	}
	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.65, Y: 0.68, Z: 0.72, W: 1},
		Roughness: 0.45,
		Metallic:  0.0,
	}
	if strings.TrimSpace(md.Color) != "" {
		rgba, err := parseHexColorLinear(md.Color)
		if err != nil {
			c.err(diag.CodeSchema, md.Span, "materials."+md.Name+".color", md.Name, err.Error(), "use #rrggbb or #rrggbbaa")
			return CompiledMaterial{}, false
		}
		mat.BaseColor = rgba
	}
	if md.Roughness != nil {
		mat.Roughness = float32(*md.Roughness)
	}
	if md.Metallic != nil {
		mat.Metallic = float32(*md.Metallic)
	}
	if md.Alpha != nil {
		mat.BaseColor.W = float32(*md.Alpha)
	}
	if mat.BaseColor.W < 0.999 {
		mat.AlphaMode = render3d.AlphaBlend
	}
	if strings.TrimSpace(md.Emissive) != "" {
		em, err := parseHexColorLinear(md.Emissive)
		if err != nil {
			c.err(diag.CodeSchema, md.Span, "materials."+md.Name+".emissive", md.Name, err.Error(), "use #rrggbb")
			return CompiledMaterial{}, false
		}
		intensity := float32(1.0)
		if md.EmissiveIntensity != nil {
			intensity = float32(*md.EmissiveIntensity)
		}
		mat.Emissive = math3d.Vec3{X: em.X * intensity, Y: em.Y * intensity, Z: em.Z * intensity}
	}
	color := strings.TrimSpace(md.Color)
	glass := md.Transmission != nil && *md.Transmission > 0
	if glass {
		ior, depth := 0.0, 0.0
		if md.IOR != nil {
			ior = *md.IOR
		}
		if md.ColorDepth != nil {
			us, _ := cadcore.UnitScale(c.doc.Units)
			depth = *md.ColorDepth * us
		}
		glassvolume.Fill(&mat, *md.Transmission, ior, depth)
		if md.Roughness == nil {
			mat.Roughness = glassvolume.Roughness
		}
		// What is drawn on glass lies on what Fill left of its color.
		color = hexColor(mat.BaseColor)
	}
	if md.Clearcoat != nil {
		mat.Clearcoat = float32(*md.Clearcoat)
	}
	if md.ClearcoatRoughness != nil {
		mat.ClearcoatRoughness = float32(*md.ClearcoatRoughness)
	}
	if sh := md.Sheen; sh != nil {
		// As a material file's sheen: the colour times the strength, white, 1 and resource.DefaultSheenRoughness when left out.
		col := math3d.Vec4{X: 1, Y: 1, Z: 1}
		if strings.TrimSpace(sh.Color) != "" {
			var err error
			if col, err = parseHexColorLinear(sh.Color); err != nil {
				c.err(diag.CodeSchema, sh.Span, "materials."+md.Name+".sheen.color", md.Name, err.Error(), "use #rrggbb")
				return CompiledMaterial{}, false
			}
		}
		strength, rough := float32(1), resource.DefaultSheenRoughness
		if sh.Strength != nil {
			strength = float32(*sh.Strength)
		}
		if sh.Roughness != nil {
			rough = float32(*sh.Roughness)
		}
		mat.Sheen = render3d.SheenFeature{Color: [3]float32{col.X * strength, col.Y * strength, col.Z * strength}, Roughness: rough}
	}
	if ss := md.Subsurface; ss != nil {
		col := math3d.Vec4{X: 1, Y: 1, Z: 1}
		if strings.TrimSpace(ss.Color) != "" {
			var err error
			if col, err = parseHexColorLinear(ss.Color); err != nil {
				c.err(diag.CodeSchema, ss.Span, "materials."+md.Name+".subsurface.color", md.Name, err.Error(), "use #rrggbb")
				return CompiledMaterial{}, false
			}
		}
		mat.Subsurface.Color = [3]float32{col.X, col.Y, col.Z}
		if ss.Amount != nil {
			mat.Subsurface.Amount = float32(*ss.Amount)
		}
		if ss.Radius != nil && *ss.Radius > 0 {
			us, _ := cadcore.UnitScale(c.doc.Units)
			mat.Subsurface.Radius = float32(*ss.Radius * us)
		}
	}
	td, at, span := md.Texture, "texture", md.Span
	if td != nil {
		span = td.Span
		if strings.TrimSpace(td.WearColor) != "" {
			if _, err := parseHexColorLinear(td.WearColor); err != nil {
				c.err(diag.CodeSchema, td.Span, "materials."+md.Name+".texture.wearColor", md.Name, err.Error(), "use #rrggbb")
				return CompiledMaterial{}, false
			}
		}
		if strings.TrimSpace(td.GrimeColor) != "" {
			if _, err := parseHexColorLinear(td.GrimeColor); err != nil {
				c.err(diag.CodeSchema, td.Span, "materials."+md.Name+".texture.grimeColor", md.Name, err.Error(), "use #rrggbb")
				return CompiledMaterial{}, false
			}
		}
	}
	if td == nil && len(md.Coats) > 0 {
		td, at, span = &cadcore.TextureDecl{}, "coats", md.Coats[0].Span
	}
	if td != nil {
		spec := TextureSpec{
			Preset:       td.Preset,
			Color:        color,
			WearColor:    strings.TrimSpace(td.WearColor),
			GrimeColor:   strings.TrimSpace(td.GrimeColor),
			Roughness:    md.Roughness,
			Metallic:     md.Metallic,
			Scale:        1,
			Bump:         td.Bump,
			EdgeWear:     td.EdgeWear,
			CreviceGrime: td.CreviceGrime,
			Coats:        slices.Clone(md.Coats),
		}
		if td.Scale != nil {
			spec.Scale = *td.Scale
		}
		if td.Size != nil {
			spec.Size = *td.Size
		}
		if td.Seed != nil {
			spec.Seed = *td.Seed
		}
		for i := range spec.Coats {
			if r := spec.Coats[i].Reach; r != nil {
				us, _ := cadcore.UnitScale(c.doc.Units)
				m := *r * us
				spec.Coats[i].Reach = &m
			}
		}
		if c.opts.SynthesizeTexture != nil {
			ctx := c.opts.Context
			if ctx == nil {
				ctx = context.Background()
			}
			synthesized, err := c.opts.SynthesizeTexture(ctx, md.Name, mat, spec)
			if err != nil {
				c.err(diag.CodeBuildFailed, span, "materials."+md.Name+"."+at, md.Name, err.Error(), "")
				return CompiledMaterial{}, false
			}
			mat = synthesized
		}
	}
	return CompiledMaterial{Name: md.Name, Material: mat}, true
}

// glassOf is md as glass when its name says so and it sets no key that says it looks otherwise.
func glassOf(md cadcore.MaterialDecl) cadcore.MaterialDecl {
	kind, ok := glassvolume.Named(md.Name)
	if !ok || md.Metallic != nil || md.Emissive != "" || md.EmissiveIntensity != nil || md.Alpha != nil || md.Transmission != nil || md.Clearcoat != nil || md.Sheen != nil || md.Subsurface != nil || md.Texture != nil || len(md.Coats) > 0 {
		return md
	}
	md.Transmission, md.IOR = new(1.0), cmp.Or(md.IOR, &kind.IOR)
	md.Roughness = cmp.Or(md.Roughness, &kind.Roughness)
	if strings.TrimSpace(md.Color) == "" {
		md.Color = glassvolume.Clear
	}
	return md
}

// sealGlass makes what is glass by its name alone opaque when it lies on something, as a pane on a solid wall does, since it would show the wall and not itself.
func (c *compiler) sealGlass(asm *CompiledAssembly) {
	var named []cadcore.MaterialDecl
	at := map[string]int{}
	for _, md := range c.doc.Materials {
		if md.Transmission == nil && md.IOR == nil && md.ColorDepth == nil && glassOf(md).Transmission != nil {
			at[md.Name] = len(named)
			named = append(named, md)
		}
	}
	if len(named) == 0 {
		return
	}
	c.sealed = map[string]bool{}
	var solids []glassdepth.Solid
	for _, bp := range asm.Parts {
		s := glassdepth.Solid{Glass: -1}
		if g, ok := at[bp.Material]; ok {
			s.Glass = g
		} else if m := asm.MaterialMap[bp.Material].Material; m.Transmission > 0 || m.AlphaMode == render3d.AlphaBlend {
			continue
		}
		for _, t := range bp.Triangulate() {
			if _, ok := at[t.Material]; ok && t.Material != bp.Material {
				// A face of a solid of another material.
				c.sealed[t.Material] = true
			}
			for _, i := range t.Mesh.Indices {
				p := t.Mesh.Positions[i]
				s.Corners = append(s.Corners, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			}
		}
		solids = append(solids, s)
	}
	for g, sealed := range glassdepth.Sealed(solids, len(named)) {
		if !sealed && !c.sealed[named[g].Name] {
			continue
		}
		c.sealed[named[g].Name] = true
		said := len(c.diags)
		if cm, ok := c.compileMaterial(named[g]); ok {
			asm.MaterialMap[cm.Name] = cm
			for i := range asm.Materials {
				if asm.Materials[i].Name == cm.Name {
					asm.Materials[i] = cm
				}
			}
		}
		c.diags = c.diags[:said]
	}
}

// fitGlass gives every glass the way light goes through the parts made of it.
func (asm *CompiledAssembly) fitGlass() {
	type solid struct{ volume, area float64 }
	of := map[string]solid{}
	for _, bp := range asm.Parts {
		s := of[bp.Material]
		of[bp.Material] = solid{s.volume + math.Abs(bp.Topology.Volume), s.area + bp.Topology.SurfaceArea}
	}
	for i := range asm.Materials {
		m := &asm.Materials[i]
		if s, ok := of[m.Name]; ok && glassvolume.Filled(&m.Material) {
			glassvolume.Fit(&m.Material, glassvolume.Through(s.volume, s.area))
			asm.MaterialMap[m.Name] = *m
		}
	}
}

// hexColor is the linear color c as #rrggbb.
func hexColor(c math3d.Vec4) string {
	to := func(v float32) int {
		s := float64(v) * 12.92
		if v > 0.0031308 {
			s = 1.055*math.Pow(float64(v), 1/2.4) - 0.055
		}
		return int(math.Round(255 * min(max(s, 0), 1)))
	}
	return fmt.Sprintf("#%02x%02x%02x", to(c.X), to(c.Y), to(c.Z))
}

func parseHexColorLinear(s string) (math3d.Vec4, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2], 'f', 'f'})
	case 6:
		h += "ff"
	case 8:
	default:
		return math3d.Vec4{}, fmt.Errorf("invalid hex color %q", s)
	}
	parseByte := func(sub string) (float64, error) {
		v, err := strconv.ParseUint(sub, 16, 8)
		if err != nil {
			return 0, fmt.Errorf("invalid hex color %q", s)
		}
		return float64(v) / 255.0, nil
	}
	r, err := parseByte(h[0:2])
	if err != nil {
		return math3d.Vec4{}, err
	}
	g, err := parseByte(h[2:4])
	if err != nil {
		return math3d.Vec4{}, err
	}
	b, err := parseByte(h[4:6])
	if err != nil {
		return math3d.Vec4{}, err
	}
	a, err := parseByte(h[6:8])
	if err != nil {
		return math3d.Vec4{}, err
	}
	return math3d.Vec4{
		X: float32(srgbToLinear(r)),
		Y: float32(srgbToLinear(g)),
		Z: float32(srgbToLinear(b)),
		W: float32(a),
	}, nil
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func (c *compiler) checkOptMaterial(mat string, sp cadcore.Span, field, obj string) bool {
	if mat == "" {
		return true
	}
	if _, ok := c.matMap[mat]; !ok {
		c.err(diag.CodeCADRef, sp, field, obj, fmt.Sprintf("unknown material %q", mat), "declare it under top-level materials:")
		return false
	}
	return true
}

func (c *compiler) evalRegion(rs cadcore.RegionSpec, vars map[string]float64, field, obj string) (cadcore.RegionFilter, bool) {
	var rf cadcore.RegionFilter
	if !rs.Set {
		return rf, true
	}
	if rs.Min.Set {
		v, ok := c.evalVec3(rs.Min, vars, field+".min", obj)
		if !ok {
			return rf, false
		}
		rf.Min = v
		rf.HasMin = [3]bool{true, true, true}
	}
	if rs.Max.Set {
		v, ok := c.evalVec3(rs.Max, vars, field+".max", obj)
		if !ok {
			return rf, false
		}
		rf.Max = v
		rf.HasMax = [3]bool{true, true, true}
	}
	if rs.MinX.Set {
		v, ok := c.eval(rs.MinX, vars, field+".minX", obj)
		if !ok {
			return rf, false
		}
		rf.Min.X = v
		rf.HasMin[0] = true
	}
	if rs.MaxX.Set {
		v, ok := c.eval(rs.MaxX, vars, field+".maxX", obj)
		if !ok {
			return rf, false
		}
		rf.Max.X = v
		rf.HasMax[0] = true
	}
	if rs.MinY.Set {
		v, ok := c.eval(rs.MinY, vars, field+".minY", obj)
		if !ok {
			return rf, false
		}
		rf.Min.Y = v
		rf.HasMin[1] = true
	}
	if rs.MaxY.Set {
		v, ok := c.eval(rs.MaxY, vars, field+".maxY", obj)
		if !ok {
			return rf, false
		}
		rf.Max.Y = v
		rf.HasMax[1] = true
	}
	if rs.MinZ.Set {
		v, ok := c.eval(rs.MinZ, vars, field+".minZ", obj)
		if !ok {
			return rf, false
		}
		rf.Min.Z = v
		rf.HasMin[2] = true
	}
	if rs.MaxZ.Set {
		v, ok := c.eval(rs.MaxZ, vars, field+".maxZ", obj)
		if !ok {
			return rf, false
		}
		rf.Max.Z = v
		rf.HasMax[2] = true
	}
	return c.Region(rf), true
}

func (c *compiler) evalEdgeSelector(d cadcore.EdgeSelectorDecl, defaultKind string, vars map[string]float64, field, obj string) (cadcore.EdgeSelector, bool) {
	if !d.Set {
		return cadcore.EdgeSelector{Kind: defaultKind}, true
	}
	if len(d.Union) > 0 {
		subs := make([]cadcore.EdgeSelector, 0, len(d.Union))
		for i, u := range d.Union {
			s, ok := c.evalEdgeSelector(u, defaultKind, vars, fmt.Sprintf("%s[%d]", field, i), obj)
			if !ok {
				return cadcore.EdgeSelector{}, false
			}
			subs = append(subs, s)
		}
		return cadcore.EdgeSelector{Union: subs, Invert: d.Invert}, true
	}
	minAng, ok1 := c.evalOpt(d.MinAngleDeg, 0, vars, field+".minAngleDeg", obj)
	maxAng, ok2 := c.evalOpt(d.MaxAngleDeg, 0, vars, field+".maxAngleDeg", obj)
	reg, ok3 := c.evalRegion(d.Region, vars, field+".region", obj)
	if !ok1 || !ok2 || !ok3 || !c.checkOptMaterial(d.Material, d.Span, field+".material", obj) {
		return cadcore.EdgeSelector{}, false
	}
	kind := d.Kind
	if kind == "" {
		kind = defaultKind
	}
	return cadcore.EdgeSelector{
		Kind:        kind,
		Axis:        c.axisLabel(strings.ToLower(strings.TrimSpace(d.Axis))),
		MinAngleDeg: minAng,
		MaxAngleDeg: maxAng,
		Material:    d.Material,
		Tag:         d.Tag,
		Region:      reg,
		Invert:      d.Invert,
	}, true
}

func (c *compiler) evalFaceSelector(d cadcore.FaceSelectorDecl, defaultKind string, vars map[string]float64, field, obj string) (cadcore.FaceSelector, bool) {
	if !d.Set {
		return cadcore.FaceSelector{Kind: defaultKind}, true
	}
	if len(d.Union) > 0 {
		subs := make([]cadcore.FaceSelector, 0, len(d.Union))
		for i, u := range d.Union {
			s, ok := c.evalFaceSelector(u, defaultKind, vars, fmt.Sprintf("%s[%d]", field, i), obj)
			if !ok {
				return cadcore.FaceSelector{}, false
			}
			subs = append(subs, s)
		}
		return cadcore.FaceSelector{Union: subs, Invert: d.Invert}, true
	}
	var norm cadcore.Vec3
	hasNorm := false
	if d.Normal.Set {
		v, ok := c.evalVec3(d.Normal, vars, field+".normal", obj)
		if !ok {
			return cadcore.FaceSelector{}, false
		}
		norm = c.pt(v)
		hasNorm = true
	}
	reg, ok := c.evalRegion(d.Region, vars, field+".region", obj)
	if !ok || !c.checkOptMaterial(d.Material, d.Span, field+".material", obj) {
		return cadcore.FaceSelector{}, false
	}
	kind := d.Kind
	if kind == "" {
		kind = defaultKind
	}
	return cadcore.FaceSelector{
		Kind:      kind,
		Axis:      c.axisLabel(strings.ToLower(strings.TrimSpace(d.Axis))),
		HasNormal: hasNorm,
		Normal:    norm,
		Material:  d.Material,
		Tag:       d.Tag,
		Region:    reg,
		Invert:    d.Invert,
	}, true
}

// applyOps runs ops in order; first is the index of ops[0] in the part's ops list and world whether the part is placed already, for diagnostics.
func (c *compiler) applyOps(items []CompiledPart, ops []cadcore.OpDecl, first int, world bool, vars map[string]float64, scope map[string]placed, inheritedMat, obj string, depth int) bool {
	bare := c.bareGears
	defer func() { c.bareGears = bare }()
	for i := range items {
		items[i].strip = false
	}
	for oi, op := range ops {
		c.bareGears = bare || bevels(ops[oi+1:]) || op.Op == "subtract" || op.Op == "intersect"
		opField := fmt.Sprintf("ops[%d]", first+oi)
		switch op.Op {
		case "bevel":
			w, okW := c.eval(op.Width, vars, opField+".width", obj)
			segs, okS := c.evalIntOpt(op.Segments, 1, vars, opField+".segments", obj)
			sel, okE := c.evalEdgeSelector(op.Edges, "sharp", vars, opField+".edges", obj)
			if !okW || !okS || !okE {
				return false
			}
			clamp := true
			if op.Clamp != nil {
				clamp = *op.Clamp
			}
			for i := range items {
				res, br, err := cadcore.Bevel(items[i].Mesh, cadcore.BevelOptions{
					Edges:    sel,
					Width:    w,
					Segments: segs,
					Clamp:    clamp,
				})
				if err != nil {
					code := diag.CodeCADGeometry
					if strings.Contains(err.Error(), "non-manifold") {
						code = diag.CodeCADNonManifold
					}
					c.err(code, op.Span, opField, items[i].Name, err.Error(), "check bevel width, segments, and edge selector")
					return false
				}
				if br.Chamfered > 0 {
					c.warn(diag.CodeCADEdgesSkipped, op.Span, opField, items[i].Name,
						fmt.Sprintf("bevel on part %q left out %d edges of a gear's own chamfer", items[i].Name, br.Chamfered),
						"give the gear chamfer: false to bevel its edges here instead")
				}
				switch {
				case br.Edges == 0 && br.Chamfered > 0:
				case br.Edges == 0:
					sp := op.Edges.Span
					if !op.Edges.Set {
						sp = op.Span
					}
					c.warn(diag.CodeCADNoEffect, sp, opField+".edges", items[i].Name,
						fmt.Sprintf("bevel on part %q matches no edge, so it changes nothing", items[i].Name),
						"widen the edge selector or its region; edges between coplanar faces are never bevelled")
				case br.Width < w*(1-1e-9):
					msg := fmt.Sprintf("bevel on part %q asked for width %.6g but applied %.6g, the most its %d edges allow before a face folds", items[i].Name, w, br.Width, br.Edges)
					if br.Narrowed < br.Edges {
						msg = fmt.Sprintf("bevel on part %q asked for width %.6g but narrowed %d of its %d edges, down to %.6g, before a face folds or two bevels meet", items[i].Name, w, br.Narrowed, br.Edges, br.Width)
					}
					c.warn(diag.CodeCADBevelClamped, op.Width.Span, opField+".width", items[i].Name, msg,
						fmt.Sprintf("use width: %.4g or less, or select fewer short edges; clamp: false applies the full width and may fold faces", cadcore.FloorDigits(br.Width, 4)))
				}
				items[i].Mesh = res
			}

		case "shell", "solidify":
			th, okT := c.eval(op.Thickness, vars, opField+".thickness", obj)
			if !okT {
				return false
			}
			if !c.checkOptMaterial(op.InnerMaterial, op.Span, opField+".innerMaterial", obj) {
				return false
			}
			var openSel cadcore.FaceSelector
			hasOpen := op.OpenFaces.Set
			if hasOpen {
				var okF bool
				openSel, okF = c.evalFaceSelector(op.OpenFaces, "top", vars, opField+".openFaces", obj)
				if !okF {
					return false
				}
			}
			if hasOpen {
				c.warnNoFaces("shell", items, openSel, op.OpenFaces, op.Span, opField+".openFaces", obj, "opens nothing")
			}
			if op.OpenTop {
				c.warnNoFaces("shell", items, cadcore.FaceSelector{Kind: "top"}, cadcore.FaceSelectorDecl{}, op.Span, opField+".openTop", obj, "opens nothing")
			}
			for i := range items {
				res, err := cadcore.Shell(items[i].Mesh, cadcore.ShellOptions{
					Thickness:     th,
					OpenTop:       op.OpenTop,
					HasOpenFaces:  hasOpen,
					OpenFaces:     openSel,
					InnerMaterial: op.InnerMaterial,
				})
				var fold *cadcore.ShellFoldError
				if errors.As(err, &fold) {
					units := cmp.Or(c.doc.Units, "m")
					fix := "thin the wall"
					if fold.MaxThickness != 0 {
						fix = fmt.Sprintf("use thickness: %.3g or less", fold.MaxThickness)
					}
					c.err(diag.CodeCADGeometry, op.Thickness.Span, opField+".thickness", items[i].Name,
						fmt.Sprintf("shell on part %q with thickness %g %s passes through itself near [%.4g, %.4g, %.4g] %s (%s): the wall is thicker than the part there", items[i].Name, th, units, fold.At.X, fold.At.Y, fold.At.Z, units, fold.How()),
						fix)
					return false
				}
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "check shell thickness and openFaces")
					return false
				}
				items[i].Mesh, items[i].Shelled = res, true
			}

		case "inset":
			amt, okA := c.eval(op.Amount, vars, opField+".amount", obj)
			dep, okD := c.evalOpt(op.Depth, 0, vars, opField+".depth", obj)
			sel, okF := c.evalFaceSelector(op.Faces, "all", vars, opField+".faces", obj)
			if !okA || !okD || !okF {
				return false
			}
			if !c.checkOptMaterial(op.Material, op.Span, opField+".material", obj) ||
				!c.checkOptMaterial(op.SideMaterial, op.Span, opField+".sideMaterial", obj) {
				return false
			}
			c.warnNoFaces("inset", items, sel, op.Faces, op.Span, opField+".faces", obj, "changes nothing")
			for i := range items {
				res, err := cadcore.Inset(items[i].Mesh, cadcore.InsetOptions{
					Faces:        sel,
					Amount:       amt,
					Depth:        dep,
					Material:     op.Material,
					SideMaterial: op.SideMaterial,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "check inset amount, depth, and faces selector")
					return false
				}
				items[i].Mesh = res
			}

		case "extrude":
			dist, okD := c.eval(op.Distance, vars, opField+".distance", obj)
			sc, okS := c.evalOpt(op.Scale, 1.0, vars, opField+".scale", obj)
			sel, okF := c.evalFaceSelector(op.Faces, "top", vars, opField+".faces", obj)
			if !okD || !okS || !okF {
				return false
			}
			if !c.checkOptMaterial(op.Material, op.Span, opField+".material", obj) ||
				!c.checkOptMaterial(op.SideMaterial, op.Span, opField+".sideMaterial", obj) {
				return false
			}
			c.warnNoFaces("extrude", items, sel, op.Faces, op.Span, opField+".faces", obj, "changes nothing")
			for i := range items {
				res, err := cadcore.Extrude(items[i].Mesh, cadcore.ExtrudeOptions{
					Faces:        sel,
					Distance:     dist,
					Scale:        sc,
					Material:     op.Material,
					SideMaterial: op.SideMaterial,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "check extrude distance, scale, and faces selector")
					return false
				}
				items[i].Mesh = res
			}

		case "remesh":
			res, ok := c.evalIntOpt(op.Resolution, 64, vars, opField+".resolution", obj)
			if !ok {
				return false
			}
			for i := range items {
				out, err := cadcore.Remesh(items[i].Mesh, res)
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "use a resolution of 12 to 1024 on a closed part")
					return false
				}
				items[i].Mesh = out
			}

		case "subsurf":
			lv, okL := c.evalIntOpt(op.Levels, 1, vars, opField+".levels", obj)
			if !okL {
				return false
			}
			crease := true
			if op.Crease != nil {
				crease = *op.Crease
			}
			smooth := true
			if op.Smooth != nil {
				smooth = *op.Smooth
			}
			for i := range items {
				res, err := cadcore.Subsurf(items[i].Mesh, cadcore.SubsurfOptions{
					Levels: lv,
					Crease: crease,
					Smooth: smooth,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "use levels in 1..6")
					return false
				}
				items[i].Mesh = res
			}

		case "draft":
			var ang float64
			okA := true
			if op.Angle.Set {
				ang, okA = c.eval(op.Angle, vars, opField+".angle", obj)
			} else {
				var deg float64
				deg, okA = c.eval(op.AngleDeg, vars, opField+".angleDeg", obj)
				ang = deg * math.Pi / 180
			}
			sel, okF := c.evalFaceSelector(op.Faces, "sides", vars, opField+".faces", obj)
			if !okA || !okF {
				return false
			}
			for i := range items {
				neutral, okN := c.evalOpt(op.Neutral, items[i].Mesh.Bounds().Min.Y, vars, opField+".neutral", obj)
				if !okN {
					return false
				}
				res, n, err := cadcore.Draft(items[i].Mesh, cadcore.DraftOptions{Faces: sel, Angle: ang, Neutral: neutral})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "draft vertical faces (faces: sides, inner) with a smaller angle, or move neutral")
					return false
				}
				if n == 0 {
					c.warn(diag.CodeCADNoEffect, op.Span, opField+".faces", items[i].Name,
						fmt.Sprintf("draft on part %q matches no face, so it changes nothing", items[i].Name), "select vertical faces, such as sides or inner")
				}
				items[i].Mesh = res
			}

		case "bend":
			var ang float64
			whole := wholeOf(items)
			okA := true
			if op.Angle.Set {
				ang, okA = c.eval(op.Angle, vars, opField+".angle", obj)
			} else {
				var deg float64
				deg, okA = c.eval(op.AngleDeg, vars, opField+".angleDeg", obj)
				ang = deg * math.Pi / 180
			}
			segs, okS := c.evalIntOpt(op.Segments, 16, vars, opField+".segments", obj)
			if !okA || !okS {
				return false
			}
			for i := range items {
				res, err := cadcore.Bend(items[i].Mesh, cadcore.BendOptions{
					Axis:     op.Axis,
					Dir:      op.Dir,
					Angle:    ang,
					Segments: segs,
					Frame:    whole,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "use a smaller bend angle or check axis and dir")
					return false
				}
				items[i].Mesh = res
			}

		case "twist":
			var ang float64
			whole := wholeOf(items)
			okA := true
			if op.Angle.Set {
				ang, okA = c.eval(op.Angle, vars, opField+".angle", obj)
			} else {
				var deg float64
				deg, okA = c.eval(op.AngleDeg, vars, opField+".angleDeg", obj)
				ang = deg * math.Pi / 180
			}
			segs, okS := c.evalIntOpt(op.Segments, 16, vars, opField+".segments", obj)
			if !okA || !okS {
				return false
			}
			for i := range items {
				res, err := cadcore.Twist(items[i].Mesh, cadcore.TwistOptions{
					Axis:     op.Axis,
					Angle:    ang,
					Segments: segs,
					Frame:    whole,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "check twist angle, axis and segments")
					return false
				}
				items[i].Mesh = res
			}

		case "taper":
			fac, okF := c.eval(op.Factor, vars, opField+".factor", obj)
			if !okF {
				return false
			}
			whole := wholeOf(items)
			for i := range items {
				res, err := cadcore.Taper(items[i].Mesh, cadcore.TaperOptions{
					Axis:   op.Axis,
					Factor: fac,
					Frame:  whole,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "use a positive taper factor")
					return false
				}
				items[i].Mesh = res
			}

		case "shear":
			amt, okA := c.eval(op.Amount, vars, opField+".amount", obj)
			if !okA {
				return false
			}
			whole := wholeOf(items)
			for i := range items {
				res, err := cadcore.Shear(items[i].Mesh, cadcore.ShearOptions{
					Axis:   op.Axis,
					Dir:    op.Dir,
					Amount: amt,
					Frame:  whole,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "check shear amount, axis and dir")
					return false
				}
				items[i].Mesh = res
			}

		case "flutes":
			if !c.flutes(items, op, opField, obj, vars) {
				return false
			}

		case "wireframe":
			th, okT := c.eval(op.Thickness, vars, opField+".thickness", obj)
			segs, okS := c.evalIntOpt(op.Segments, 8, vars, opField+".segments", obj)
			if !okT || !okS {
				return false
			}
			if !c.checkOptMaterial(op.Material, op.Span, opField+".material", obj) {
				return false
			}
			var edgeSel cadcore.EdgeSelector
			hasEdges := op.Edges.Set
			if hasEdges {
				var okE bool
				edgeSel, okE = c.evalEdgeSelector(op.Edges, "all", vars, opField+".edges", obj)
				if !okE {
					return false
				}
			}
			for i := range items {
				res, err := cadcore.Wireframe(items[i].Mesh, cadcore.WireframeOptions{
					Thickness: th,
					Edges:     edgeSel,
					HasEdges:  hasEdges,
					Segments:  segs,
					Material:  op.Material,
				})
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "check wireframe thickness, segments and edges selector")
					return false
				}
				items[i].Mesh = res
			}

		case "hull":
			for i := range items {
				meshes := []*cadcore.PolyMesh{items[i].Mesh}
				if len(op.Parts) > 0 {
					toolParts, ok := c.buildTools(op, items[i], vars, scope, inheritedMat, depth)
					if !ok {
						return false
					}
					for _, tp := range toolParts {
						meshes = append(meshes, tp.Mesh)
					}
				}
				res, err := cadcore.Hull(meshes)
				if err != nil {
					c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name, err.Error(), "hull parts that span a volume, not points on one plane or line")
					return false
				}
				items[i].Mesh = res
			}

		case "union", "subtract", "intersect":
			var boolOp cadcore.BooleanOp
			switch op.Op {
			case "union":
				boolOp = cadcore.BoolUnion
			case "subtract":
				boolOp = cadcore.BoolSubtract
			case "intersect":
				boolOp = cadcore.BoolIntersect
			}
			clearance, okC := c.evalOpt(op.Clearance, 0, vars, opField+".clearance", obj)
			if !okC {
				return false
			}
			for i := range items {
				toolParts, ok := c.buildTools(op, items[i], vars, scope, inheritedMat, depth)
				if !ok {
					return false
				}
				toolMeshes := make([]*cadcore.PolyMesh, 0, len(toolParts))
				partBounds := items[i].Mesh.Bounds()
				missed := false
				for ti, tp := range toolParts {
					tp.Mesh.SetDefaultMaterial(tp.Material)
					if clearance != 0 {
						grown, err := cadcore.OffsetSolid(tp.Mesh, clearance)
						if err != nil {
							c.err(diag.CodeCADGeometry, op.Clearance.Span, opField+".clearance", items[i].Name, fmt.Sprintf("%s tool %q: %v", op.Op, tp.Name, err), "use a smaller negative clearance")
							return false
						}
						tp.Mesh = grown
					}
					toolMeshes = append(toolMeshes, tp.Mesh)
					if boolOp != cadcore.BoolUnion && !cadcore.BoxesOverlap(partBounds, tp.Mesh.Bounds(), 0) {
						missed = true
						c.warn(diag.CodeCADNoEffect, tp.Span, fmt.Sprintf("%s.parts[%d]", opField, ti), items[i].Name,
							fmt.Sprintf("%s tool %q does not reach part %q: the tool spans %s and the part %s", op.Op, tp.Name, items[i].Name, c.fmtBBox(tp.Mesh.Bounds()), c.fmtBBox(partBounds)),
							toolFrameFix(world, "place the tool relative to the part's origin, align it to self, or set frame: world on the op", "place the tool where the part ends up, or align it to self"))
					}
				}
				res, err := cadcore.BooleanBatch(items[i].Mesh, toolMeshes, boolOp)
				if err != nil {
					code := diag.CodeCADGeometry
					if strings.Contains(err.Error(), "non-manifold") {
						code = diag.CodeCADNonManifold
					}
					c.err(code, op.Span, opField, items[i].Name, err.Error(), "ensure boolean operands are valid watertight solids with non-degenerate overlap")
					return false
				}
				if boolOp == cadcore.BoolSubtract && !missed {
					before, after := items[i].Mesh.CheckTopology().Volume, res.CheckTopology().Volume
					if math.Abs(before-after) <= 1e-9*math.Max(1, math.Abs(before)) {
						c.warn(diag.CodeCADNoEffect, op.Span, opField, items[i].Name,
							fmt.Sprintf("subtract removed nothing from part %q: its tools touch the part without cutting into it", items[i].Name),
							toolFrameFix(world, "make each tool overlap the part", "make each tool overlap the part"))
					}
				}
				items[i].Mesh = res
			}
		}
		// Every op must leave a closed manifold, so a break is reported where it happens rather than at export.
		for i := range items {
			if rep := items[i].Mesh.CheckTopology(); !rep.Watertight {
				c.err(diag.CodeCADNonManifold, op.Span, opField, items[i].Name,
					fmt.Sprintf("%s on part %q left it open or non-manifold (boundary=%d, nonManifold=%d, orientErr=%d)",
						op.Op, items[i].Name, rep.BoundaryEdges, rep.NonManifoldEdges, rep.OrientationErrors),
					"check the op's selector and dimensions against the part's geometry")
				return false
			}
			// Shell checks its own folds, a hull is convex, and booleans of solids that do not cross themselves return one that does not.
			if op.Op == "shell" || op.Op == "solidify" || op.Op == "hull" || op.Op == "union" || op.Op == "subtract" || op.Op == "intersect" {
				continue
			}
			if n, at := items[i].Mesh.SelfIntersections(); n > 0 {
				c.err(diag.CodeCADGeometry, op.Span, opField, items[i].Name,
					fmt.Sprintf("%s on part %q made it pass through itself near [%.4g, %.4g, %.4g] %s (%d crossing triangle pairs), so it bounds no solid", op.Op, items[i].Name, at.X, at.Y, at.Z, cmp.Or(c.doc.Units, "m"), n),
					selfIntersectFix(op.Op))
				return false
			}
		}
	}
	return true
}

// warnNoFaces reports an op whose face selector sel, written as decl or at the op when it has none, matches no face of any of items, the part named obj, so that the op does effect.
func (c *compiler) warnNoFaces(op string, items []CompiledPart, sel cadcore.FaceSelector, decl cadcore.FaceSelectorDecl, at cadcore.Span, field, obj, effect string) {
	if slices.ContainsFunc(items, func(it CompiledPart) bool { return len(it.Mesh.SelectFaces(sel)) > 0 }) {
		return
	}
	if len(items) == 1 {
		obj = items[0].Name
	}
	if decl.Set {
		at = decl.Span
	}
	c.warn(diag.CodeCADNoEffect, at, field, obj, fmt.Sprintf("%s on part %q matches no face, so it %s", op, obj, effect),
		"widen the face selector or its region, or select faces the part has: a material or tag selects only the faces that carry it")
}

// selfIntersectFix names the usual cause of a fold for the op that made it.
func selfIntersectFix(op string) string {
	switch op {
	case "inset":
		return "use a smaller amount or select fewer faces: an inset wider than a face, such as a bevel's strip that top or sides also selects, turns it inside out; a region narrows the selector"
	case "extrude":
		return "use a shorter distance or a scale nearer 1, or select faces whose extrusions do not meet"
	case "bevel":
		return "use a narrower width, or leave clamp at true so corners never pass each other"
	case "draft":
		return "use a smaller angle, or move neutral nearer the faces' middle"
	case "bend":
		return "use a smaller bend angle, or increase segments so the curve does not fold"
	case "twist":
		return "use a smaller twist angle, or increase segments so side triangles do not cross"
	case "flutes":
		return "use a smaller depth, or fewer flutes over more of the part"
	case "wireframe":
		return "use a smaller wireframe thickness relative to the shortest edge"
	}
	return "check the op's dimensions against the part's geometry"
}

// toolFrameFix says which space a boolean's tools sit in, that of the placed part when world is set, before local or placed, what to do about a tool that misses.
func toolFrameFix(world bool, local, placed string) string {
	if world {
		return "tools of a frame: world op, and of every op after one, sit in the space the part is placed in, after its rot, move, on and align: " + placed
	}
	return "tools sit in the part's local space, before the part's own rot, move, on and align: " + local
}

// buildTools builds an op's tool parts in item's local space, where self is the item's current bounds.
func (c *compiler) buildTools(op cadcore.OpDecl, item CompiledPart, vars map[string]float64, scope map[string]placed, inheritedMat string, depth int) ([]CompiledPart, bool) {
	toolScope := make(map[string]placed, len(scope)+1)
	for k, v := range scope {
		toolScope[k] = v
	}
	toolScope["self"] = placed{item.Mesh.Bounds(), []CompiledPart{item}}
	toolParts := c.settled(c.buildPartList(op.Parts, vars, toolScope, item.Name+"."+op.Op, inheritedMat, depth+1))
	c.warnToolEdges(toolParts, op.Op)
	return toolParts, !diag.HasErrors(c.diags)
}

// fmtBBox formats b as its min and max corners for a diagnostic.
func fmtBBox(b cadcore.BBox) string {
	return fmt.Sprintf("[%.4g, %.4g, %.4g]..[%.4g, %.4g, %.4g]", b.Min.X, b.Min.Y, b.Min.Z, b.Max.X, b.Max.Y, b.Max.Z)
}

// buildISOThread builds a thread given by its nominal diameter, size, as an ISO metric thread; it returns nil and no error after reporting a diagnostic.
func (c *compiler) buildISOThread(pd cadcore.PartDecl, vars map[string]float64, obj string) (*cadcore.PolyMesh, error) {
	if pd.Radius.Set || pd.Turns.Set || pd.Depth.Set {
		c.err(diag.CodeSchema, pd.Span, "size", obj, "an ISO thread (size) takes length and pitch, not radius, turns or depth", "drop radius, turns and depth, or size for the plain helical thread")
		return nil, nil
	}
	d, ok := c.eval(pd.Size.X, vars, "size", obj)
	if !ok {
		return nil, nil
	}
	us, _ := cadcore.UnitScale(c.doc.Units)
	var pitch float64
	if pd.Pitch.Set {
		if pitch, ok = c.eval(pd.Pitch, vars, "pitch", obj); !ok {
			return nil, nil
		}
	} else {
		mm := d * us * 1000
		p, listed := cadcore.ISOCoarsePitch(mm)
		if !listed {
			c.err(diag.CodeSchema, pd.Size.Span, "pitch", obj, fmt.Sprintf("M%g has no ISO coarse pitch to default to", mm), "give pitch")
			return nil, nil
		}
		pitch = p / (us * 1000)
	}
	length, okL := c.evalOpt(pd.Length, 2*d, vars, "length", obj)
	segs, okS := c.evalIntOpt(pd.Segments, 48, vars, "segments", obj)
	if !okL || !okS {
		return nil, nil
	}
	chamfer := pd.Chamfer == nil || *pd.Chamfer
	return cadcore.ISOThread(cadcore.ISOThreadOptions{Diameter: d, Pitch: pitch, Length: length, Internal: pd.Internal, LeftHand: pd.LeftHand, Chamfer: chamfer, Segs: segs, Metres: us})
}

// flutes works the flutes of op into each of items.
func (c *compiler) flutes(items []CompiledPart, op cadcore.OpDecl, field, obj string, vars map[string]float64) bool {
	o := cadflute.Options{Axis: map[string]int{"x": 0, "": 1, "y": 1, "z": 2}[op.Axis], Radial: op.Radial, From: .08, To: .92}
	ok := true
	eval := func(e cadcore.Expr, def float64, name string) float64 {
		v, good := c.evalOpt(e, def, vars, field+"."+name, obj)
		ok = ok && good
		return v
	}
	count, good := c.evalIntOpt(op.Count, 0, vars, field+".count", obj)
	ok = ok && good
	o.Count = count
	o.Depth = eval(op.Depth, 0, "depth")
	if op.Between != nil {
		o.From, o.To = eval(op.Between.X, 0, "between"), eval(op.Between.Y, 1, "between")
	}
	o.Fan = eval(op.Fan, 1, "fan")
	o.Arc = eval(op.Angle, 0, "angle")
	if !op.Angle.Set {
		o.Arc = eval(op.AngleDeg, 0, "angleDeg") * math.Pi / 180
	}
	o.Turn = eval(op.TurnDeg, 0, "turnDeg") * math.Pi / 180
	if !ok {
		return false
	}
	for i := range items {
		res, err := cadflute.Work(items[i].Mesh, o)
		if err != nil {
			c.err(diag.CodeCADGeometry, op.Span, field, items[i].Name, err.Error(), "count says how many, depth how deep, between where they start and end as shares of the part's length")
			return false
		}
		items[i].Mesh = res
	}
	return true
}
