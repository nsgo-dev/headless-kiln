package cad

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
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
	Mesh     *PolyMesh
	Bounds   BBox
	Topology TopologyReport
	Span     Span
}

// CompiledAssembly is the complete compiled output of a *.cad.yaml document.
type CompiledAssembly struct {
	Name        string
	Units       string
	UnitScale   float64
	Materials   []CompiledMaterial
	MaterialMap map[string]CompiledMaterial
	Parts       []CompiledPart
	Bounds      BBox
	Volume      float64
	SurfaceArea float64
	Triangles   int
	Vertices    int
	Watertight  bool
}

const maxTemplateDepth = 16

// Compile evaluates parameters, expands templates/groups/patterns, resolves
// relational placement (on/align), converts units to metres, and validates
// watertight manifold topology on every part.
func Compile(doc *Doc) (*CompiledAssembly, []diag.Diagnostic) {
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
		templates: make(map[string]TemplateDecl, len(doc.Templates)),
		matMap:    make(map[string]CompiledMaterial),
		vars:      make(map[string]float64),
	}

	unitScale, ok := UnitScale(doc.Units)
	if !ok {
		c.err(diag.CodeSchema, Span{Line: 1, Col: 1}, "units", "", fmt.Sprintf("unknown units %q", doc.Units), "use m, mm, cm or in")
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
	scope := make(map[string]BBox)
	built := c.buildPartList(doc.Parts, c.vars, scope, "", DefaultMaterialName, 0)
	if diag.HasErrors(c.diags) {
		return nil, c.sortedDiags()
	}

	// Convert all parts to metres and verify watertight manifold topology.
	scaleMat := Mat4Scale(Vec3{unitScale, unitScale, unitScale})
	asm := &CompiledAssembly{
		Name:        doc.Name,
		Units:       doc.Units,
		UnitScale:   unitScale,
		Materials:   c.materials,
		MaterialMap: c.matMap,
		Bounds:      EmptyBBox(),
		Watertight:  len(built) > 0,
	}
	if asm.Units == "" {
		asm.Units = "m"
	}

	for _, bp := range built {
		if unitScale != 1.0 {
			bp.Mesh.Transform(scaleMat)
		}
		bp.Mesh.SetDefaultMaterial(bp.Material)
		bp.Bounds = bp.Mesh.Bounds()
		bp.Topology = bp.Mesh.CheckTopology()
		if !bp.Topology.Watertight || bp.Topology.NonManifoldEdges > 0 || bp.Topology.BoundaryEdges > 0 {
			asm.Watertight = false
			c.err(diag.CodeCADNonManifold, bp.Span, "parts", bp.Name,
				fmt.Sprintf("part %q is not watertight/manifold (boundary=%d, nonManifold=%d, orientErr=%d)",
					bp.Name, bp.Topology.BoundaryEdges, bp.Topology.NonManifoldEdges, bp.Topology.OrientationErrors),
				"check profile orientation, non-zero dimensions, and non-self-intersecting geometry")
		}
		asm.Parts = append(asm.Parts, bp)
		asm.Bounds.ExpandBox(bp.Bounds)
		asm.Volume += bp.Topology.Volume
		asm.SurfaceArea += bp.Topology.SurfaceArea
		asm.Triangles += bp.Topology.Triangles
		asm.Vertices += bp.Topology.Vertices
	}

	return asm, c.sortedDiags()
}

type compiler struct {
	doc       *Doc
	templates map[string]TemplateDecl
	materials []CompiledMaterial
	matMap    map[string]CompiledMaterial
	vars      map[string]float64
	diags     []diag.Diagnostic
	anonSeq   int
}

func (c *compiler) nextAnon(prefix string) string {
	c.anonSeq++
	return fmt.Sprintf("%s_%d", prefix, c.anonSeq)
}

func (c *compiler) err(code string, sp Span, field, obj, msg, fix string) {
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

func (c *compiler) sortedDiags() []diag.Diagnostic {
	if len(c.diags) == 0 {
		return nil
	}
	diag.Sort(c.diags)
	return c.diags
}

func (c *compiler) eval(e Expr, vars map[string]float64, field, obj string) (float64, bool) {
	v, err := EvalExpr(e.Raw, vars)
	if err != nil {
		c.err(diag.CodeCADExpr, e.Span, field, obj, err.Error(), "")
		return 0, false
	}
	return v, true
}

func (c *compiler) evalOpt(e Expr, def float64, vars map[string]float64, field, obj string) (float64, bool) {
	if !e.Set {
		return def, true
	}
	return c.eval(e, vars, field, obj)
}

func (c *compiler) evalIntOpt(e Expr, def int, vars map[string]float64, field, obj string) (int, bool) {
	if !e.Set {
		return def, true
	}
	v, ok := c.eval(e, vars, field, obj)
	if !ok {
		return 0, false
	}
	return int(math.Round(v)), true
}

func (c *compiler) evalVec3(ve Vec3Expr, vars map[string]float64, field, obj string) (Vec3, bool) {
	x, okX := c.eval(ve.X, vars, field, obj)
	y, okY := c.eval(ve.Y, vars, field, obj)
	z, okZ := c.eval(ve.Z, vars, field, obj)
	return Vec3{x, y, z}, okX && okY && okZ
}

func (c *compiler) evalVec2Slice(es []Vec2Expr, vars map[string]float64, field, obj string) ([]Vec2, bool) {
	out := make([]Vec2, 0, len(es))
	okAll := true
	for _, p := range es {
		x, okX := c.eval(p.X, vars, field, obj)
		y, okY := c.eval(p.Y, vars, field, obj)
		if !okX || !okY {
			okAll = false
			continue
		}
		out = append(out, Vec2{x, y})
	}
	return out, okAll
}

func (c *compiler) evalVec3Slice(es []Vec3Expr, vars map[string]float64, field, obj string) ([]Vec3, bool) {
	out := make([]Vec3, 0, len(es))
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

func (c *compiler) buildPartList(decls []PartDecl, vars map[string]float64, scope map[string]BBox, namePrefix, inheritedMat string, depth int) []CompiledPart {
	var out []CompiledPart
	for _, pd := range decls {
		parts := c.buildPart(pd, vars, scope, namePrefix, inheritedMat, depth)
		if len(parts) == 0 {
			continue
		}
		// Register the local name's combined BBox in scope for subsequent parts' on/align.
		if pd.Name != "" {
			bb := EmptyBBox()
			for _, p := range parts {
				bb.ExpandBox(p.Mesh.Bounds())
			}
			scope[pd.Name] = bb
			if namePrefix != "" {
				scope[namePrefix+"."+pd.Name] = bb
			}
		}
		out = append(out, parts...)
	}
	return out
}

func (c *compiler) buildPart(pd PartDecl, vars map[string]float64, scope map[string]BBox, namePrefix, inheritedMat string, depth int) []CompiledPart {
	localName := pd.Name
	if localName == "" {
		base := pd.Primitive
		if base == "" {
			base = pd.Use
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

	matName := inheritedMat
	if pd.Material != "" {
		if _, ok := c.matMap[pd.Material]; !ok {
			c.err(diag.CodeCADRef, pd.Span, "material", fullName, fmt.Sprintf("unknown material %q", pd.Material), "declare it under top-level materials:")
			return nil
		}
		matName = pd.Material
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
		withOverride := make(map[string]ParamDecl, len(pd.With))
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
		childScope := make(map[string]BBox)
		items = c.buildPartList(tmpl.Parts, childVars, childScope, fullName, matName, depth+1)

	case len(pd.Parts) > 0:
		childScope := make(map[string]BBox)
		items = c.buildPartList(pd.Parts, vars, childScope, fullName, matName, depth+1)
	}

	if len(items) == 0 {
		return nil
	}

	// 1. Apply local transforms: scale -> mirror -> rot/rotDeg -> move/pos.
	if !c.applyTransforms(items, pd, vars, fullName) {
		return nil
	}

	// 2. Apply relational placement: `on` and `align`.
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

	// 3. Apply pattern expansion (linear / radial).
	if pd.Pattern.Set {
		expanded, ok := c.applyPattern(items, pd.Pattern, vars, fullName)
		if !ok {
			return nil
		}
		items = expanded
	}

	return items
}

func (c *compiler) buildPrimitive(pd PartDecl, vars map[string]float64, obj string) (*PolyMesh, bool) {
	kind := strings.ToLower(strings.TrimSpace(pd.Primitive))
	var (
		mesh *PolyMesh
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
		mesh, err = Box(w, h, d)

	case "cylinder":
		r, okR := c.evalOpt(pd.Radius, 0.5, vars, "radius", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 32, vars, "segments", obj)
		if !okR || !okH || !okS {
			return nil, false
		}
		mesh, err = Cylinder(r, h, segs)

	case "cone", "frustum":
		rBotExpr := pd.RadiusBottom
		if !rBotExpr.Set {
			rBotExpr = pd.Radius
		}
		rBot, okB := c.evalOpt(rBotExpr, 0.5, vars, "radiusBottom", obj)
		rTop, okT := c.evalOpt(pd.RadiusTop, 0, vars, "radiusTop", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 32, vars, "segments", obj)
		if !okB || !okT || !okH || !okS {
			return nil, false
		}
		mesh, err = Cone(rBot, rTop, h, segs)

	case "sphere":
		r, okR := c.evalOpt(pd.Radius, 0.5, vars, "radius", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 32, vars, "segments", obj)
		rings, okRi := c.evalIntOpt(pd.Rings, 16, vars, "rings", obj)
		if !okR || !okS || !okRi {
			return nil, false
		}
		mesh, err = Sphere(r, segs, rings)

	case "torus":
		maj, okMaj := c.evalOpt(pd.MajorRadius, 0.5, vars, "majorRadius", obj)
		min, okMin := c.evalOpt(pd.MinorRadius, 0.15, vars, "minorRadius", obj)
		majSegs, okMS := c.evalIntOpt(pd.MajorSegments, 32, vars, "majorSegments", obj)
		minSegs, okNS := c.evalIntOpt(pd.MinorSegments, 16, vars, "minorSegments", obj)
		if !okMaj || !okMin || !okMS || !okNS {
			return nil, false
		}
		mesh, err = Torus(maj, min, majSegs, minSegs)

	case "pipe", "tube":
		outR, okO := c.evalOpt(pd.OuterRadius, 0.5, vars, "outerRadius", obj)
		inR, okI := c.evalOpt(pd.InnerRadius, 0.3, vars, "innerRadius", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 32, vars, "segments", obj)
		if !okO || !okI || !okH || !okS {
			return nil, false
		}
		mesh, err = Pipe(outR, inR, h, segs)

	case "extrude2d":
		outer, okP := c.evalVec2Slice(pd.Profile, vars, "profile", obj)
		h, okH := c.evalOpt(pd.Height, 1.0, vars, "height", obj)
		if !okP || !okH {
			return nil, false
		}
		var holes [][]Vec2
		for hi, hExpr := range pd.Holes {
			hp, ok := c.evalVec2Slice(hExpr, vars, fmt.Sprintf("holes[%d]", hi), obj)
			if !ok {
				return nil, false
			}
			holes = append(holes, hp)
		}
		mesh, err = Extrude2D(outer, holes, h)

	case "revolve", "lathe":
		prof, okP := c.evalVec2Slice(pd.Profile, vars, "profile", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 32, vars, "segments", obj)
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
		mesh, err = Revolve(prof, segs, ang)

	case "loft":
		var secs [][]Vec3
		for si, sExpr := range pd.Sections {
			pts, ok := c.evalVec3Slice(sExpr, vars, fmt.Sprintf("sections[%d]", si), obj)
			if !ok {
				return nil, false
			}
			secs = append(secs, pts)
		}
		mesh, err = Loft(secs, pd.Closed)

	case "sweep":
		prof, okP := c.evalVec2Slice(pd.Profile, vars, "profile", obj)
		path, okPa := c.evalVec3Slice(pd.Path, vars, "path", obj)
		endSc, okES := c.evalOpt(pd.EndScale, 1.0, vars, "endScale", obj)
		if !okP || !okPa || !okES {
			return nil, false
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
		mesh, err = Sweep(prof, path, SweepOptions{
			EndScale: endSc,
			Twist:    twist,
			Closed:   pd.Closed,
		})

	case "gear":
		teeth, okTe := c.evalIntOpt(pd.Teeth, 12, vars, "teeth", obj)
		mod, okM := c.evalOpt(pd.Module, 0.02, vars, "module", obj)
		thickExpr := pd.Thickness
		if !thickExpr.Set {
			thickExpr = pd.Height
		}
		thick, okTh := c.evalOpt(thickExpr, 0.05, vars, "thickness", obj)
		bore, okB := c.evalOpt(pd.BoreRadius, 0, vars, "boreRadius", obj)
		boreSegs, okBS := c.evalIntOpt(pd.BoreSegments, 24, vars, "boreSegments", obj)
		if !okTe || !okM || !okTh || !okB || !okBS {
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
		mesh, err = Gear(GearOptions{
			Teeth:         teeth,
			Module:        mod,
			Thickness:     thick,
			PressureAngle: pa,
			BoreRadius:    bore,
			BoreSegs:      boreSegs,
		})

	case "thread":
		r, okR := c.evalOpt(pd.Radius, 0.05, vars, "radius", obj)
		pitch, okPi := c.evalOpt(pd.Pitch, 0.015, vars, "pitch", obj)
		turns, okTu := c.evalIntOpt(pd.Turns, 4, vars, "turns", obj)
		depth, okD := c.evalOpt(pd.Depth, 0, vars, "depth", obj)
		segs, okS := c.evalIntOpt(pd.Segments, 24, vars, "segments", obj)
		if !okR || !okPi || !okTu || !okD || !okS {
			return nil, false
		}
		mesh, err = Thread(ThreadOptions{
			Radius: r,
			Pitch:  pitch,
			Turns:  turns,
			Depth:  depth,
			Segs:   segs,
		})

	default:
		c.err(diag.CodeCADGeometry, pd.Span, "primitive", obj,
			fmt.Sprintf("unknown primitive %q", pd.Primitive),
			"supported primitives: box, cylinder, cone, sphere, torus, pipe, extrude2d, revolve, loft, sweep, gear, thread")
		return nil, false
	}

	if err != nil {
		c.err(diag.CodeCADGeometry, pd.Span, "primitive", obj, err.Error(), "")
		return nil, false
	}
	return mesh, true
}

func (c *compiler) applyTransforms(items []CompiledPart, pd PartDecl, vars map[string]float64, obj string) bool {
	mat := Mat4Identity()
	changed := false

	if pd.Scale.Set {
		sc, ok := c.evalVec3(pd.Scale, vars, "scale", obj)
		if !ok {
			return false
		}
		if sc.X == 0 || sc.Y == 0 || sc.Z == 0 {
			c.err(diag.CodeCADGeometry, pd.Scale.Span, "scale", obj, "scale components must be non-zero", "")
			return false
		}
		mat = Mat4Scale(sc).Mul(mat)
		changed = true
	}

	if pd.Mirror[0] || pd.Mirror[1] || pd.Mirror[2] {
		ms := Vec3{1, 1, 1}
		if pd.Mirror[0] {
			ms.X = -1
		}
		if pd.Mirror[1] {
			ms.Y = -1
		}
		if pd.Mirror[2] {
			ms.Z = -1
		}
		mat = Mat4Scale(ms).Mul(mat)
		changed = true
	}

	if pd.Rot.Set {
		r, ok := c.evalVec3(pd.Rot, vars, "rot", obj)
		if !ok {
			return false
		}
		mat = Mat4RotateEuler(r).Mul(mat)
		changed = true
	} else if pd.RotDeg.Set {
		rd, ok := c.evalVec3(pd.RotDeg, vars, "rotDeg", obj)
		if !ok {
			return false
		}
		rad := rd.Scale(math.Pi / 180.0)
		mat = Mat4RotateEuler(rad).Mul(mat)
		changed = true
	}

	if pd.Move.Set {
		mv, ok := c.evalVec3(pd.Move, vars, "move", obj)
		if !ok {
			return false
		}
		mat = Mat4Translate(mv).Mul(mat)
		changed = true
	}

	if changed {
		for i := range items {
			items[i].Mesh.Transform(mat)
		}
	}
	return true
}

func combinedBounds(items []CompiledPart) BBox {
	bb := EmptyBBox()
	for _, it := range items {
		bb.ExpandBox(it.Mesh.Bounds())
	}
	return bb
}

func (c *compiler) applyOn(items []CompiledPart, on OnSpec, vars map[string]float64, scope map[string]BBox, obj string) bool {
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
	var delta Vec3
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

func (c *compiler) applyAlign(items []CompiledPart, al AlignSpec, vars map[string]float64, scope map[string]BBox, obj string) bool {
	cur := combinedBounds(items)
	var delta Vec3

	axes := [3]struct {
		idx  int
		name string
		spec AxisAlignSpec
	}{
		{0, "x", al.X},
		{1, "y", al.Y},
		{2, "z", al.Z},
	}

	for _, ax := range axes {
		if !ax.spec.Set {
			continue
		}
		curVal := bboxAnchor(cur, ax.idx, ax.spec.Anchor)
		off, ok := c.evalOpt(ax.spec.Offset, 0, vars, "align."+ax.name+".offset", obj)
		if !ok {
			return false
		}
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
			targetVal = bboxAnchor(tBB, ax.idx, ax.spec.ToKeyword)
		} else {
			v, ok := c.eval(ax.spec.ToValue, vars, "align."+ax.name, obj)
			if !ok {
				return false
			}
			targetVal = v
		}
		delta.SetAxis(ax.idx, targetVal-curVal+off)
	}

	for i := range items {
		items[i].Mesh.Translate(delta)
	}
	return true
}

func bboxAnchor(b BBox, axis int, anchor string) float64 {
	switch anchor {
	case "min":
		return b.Min.Axis(axis)
	case "max":
		return b.Max.Axis(axis)
	default:
		return 0.5 * (b.Min.Axis(axis) + b.Max.Axis(axis))
	}
}

func (c *compiler) applyPattern(items []CompiledPart, pat PatternSpec, vars map[string]float64, obj string) ([]CompiledPart, bool) {
	count, ok := c.evalIntOpt(pat.Count, 1, vars, "pattern.count", obj)
	if !ok {
		return nil, false
	}
	if count < 1 {
		c.err(diag.CodeCADGeometry, pat.Count.Span, "pattern.count", obj, fmt.Sprintf("pattern count must be >= 1, got %d", count), "")
		return nil, false
	}
	if count > 4096 {
		c.err(diag.CodeCADGeometry, pat.Count.Span, "pattern.count", obj, fmt.Sprintf("pattern count %d exceeds limit 4096", count), "")
		return nil, false
	}

	var out []CompiledPart
	switch pat.Kind {
	case "linear":
		var step Vec3
		if pat.Step.Set {
			var ok bool
			step, ok = c.evalVec3(pat.Step, vars, "pattern.step", obj)
			if !ok {
				return nil, false
			}
		}
		startOff := Vec3{}
		if pat.CenterLinear && count > 1 {
			startOff = step.Scale(-0.5 * float64(count-1))
		}
		for i := range count {
			delta := startOff.Add(step.Scale(float64(i)))
			for _, it := range items {
				cp := it
				cp.Name = fmt.Sprintf("%s_%d", it.Name, i)
				cp.Mesh = it.Mesh.Clone()
				cp.Mesh.Translate(delta)
				out = append(out, cp)
			}
		}

	case "radial":
		var center Vec3
		if pat.CenterPoint.Set {
			var ok bool
			center, ok = c.evalVec3(pat.CenterPoint, vars, "pattern.center", obj)
			if !ok {
				return nil, false
			}
		}
		rad, okR := c.evalOpt(pat.Radius, 0, vars, "pattern.radius", obj)
		if !okR {
			return nil, false
		}
		var startAng float64
		if pat.StartAngle.Set {
			var ok bool
			startAng, ok = c.eval(pat.StartAngle, vars, "pattern.startAngle", obj)
			if !ok {
				return nil, false
			}
		} else if pat.StartAngleDeg.Set {
			d, ok := c.eval(pat.StartAngleDeg, vars, "pattern.startAngleDeg", obj)
			if !ok {
				return nil, false
			}
			startAng = d * math.Pi / 180.0
		}
		sweepAng := 2 * math.Pi
		fullCircle := true
		if pat.Angle.Set {
			var ok bool
			sweepAng, ok = c.eval(pat.Angle, vars, "pattern.angle", obj)
			if !ok {
				return nil, false
			}
			fullCircle = math.Abs(sweepAng-2*math.Pi) < 1e-9
		} else if pat.AngleDeg.Set {
			d, ok := c.eval(pat.AngleDeg, vars, "pattern.angleDeg", obj)
			if !ok {
				return nil, false
			}
			sweepAng = d * math.Pi / 180.0
			fullCircle = math.Abs(d-360) < 1e-9
		}
		rotate := true
		if pat.Rotate != nil {
			rotate = *pat.Rotate
		}
		var axisVec, radDir Vec3
		switch pat.Axis {
		case "x":
			axisVec = Vec3{1, 0, 0}
			radDir = Vec3{0, 1, 0}
		case "z":
			axisVec = Vec3{0, 0, 1}
			radDir = Vec3{1, 0, 0}
		default: // "y"
			axisVec = Vec3{0, 1, 0}
			radDir = Vec3{1, 0, 0}
		}

		denom := float64(count)
		if !fullCircle && count > 1 {
			denom = float64(count - 1)
		}
		for i := range count {
			th := startAng + sweepAng*float64(i)/denom
			rotM := Mat4RotateAxisAngle(axisVec, th)
			radOff := rotM.TransformPoint(radDir.Scale(rad))
			for _, it := range items {
				cp := it
				cp.Name = fmt.Sprintf("%s_%d", it.Name, i)
				cp.Mesh = it.Mesh.Clone()
				if rotate {
					// Rotate around center, then apply radial offset.
					tMat := Mat4Translate(center.Add(radOff)).Mul(rotM).Mul(Mat4Translate(center.Neg()))
					cp.Mesh.Transform(tMat)
				} else {
					// Translate copy around center without changing part orientation.
					curC := it.Mesh.Bounds().Center()
					rel := curC.Sub(center)
					newC := center.Add(rotM.TransformPoint(rel)).Add(radOff)
					cp.Mesh.Translate(newC.Sub(curC))
				}
				out = append(out, cp)
			}
		}
	}
	return out, true
}

func (c *compiler) compileMaterial(md MaterialDecl) (CompiledMaterial, bool) {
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
	if md.Transmission != nil && *md.Transmission > 0 {
		mat.Transmission = float32(*md.Transmission)
	}
	return CompiledMaterial{Name: md.Name, Material: mat}, true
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
