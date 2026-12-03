package scene

import (
	"fmt"
	"math"
	"reflect"
	"strconv"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// fullTurn is the largest rotation in radians a scene plausibly means; a larger value was most likely written in degrees.
const fullTurn = 2*math.Pi + 0.01

// touchGap is how far apart, in metres along some axis, two CSG parts' bounds must be before csg-disjoint-union calls them separate.
const touchGap = 1e-4

// Lint checks the scene file as written against kiln's document rules, rules that catch what the format accepts but almost never means, or what scenemodel would only reject at build time without a line. It reads the document before instanced scenes are resolved, so it lints this file only; Load already includes its findings.
func Lint(s *Scene) []diag.Diagnostic {
	if s == nil || s.src == nil {
		return nil
	}
	l := linter{s: s}
	shadowed := map[sceneformat.LightKind]string{}
	walkDoc(s.src, func(o, parent *sceneformat.ObjectDoc, path string) {
		l.object(o, parent, path)
		if o.Light != nil && o.Light.Shadows {
			if first, ok := shadowed[o.Light.Kind]; ok {
				l.add(o.ID, "light.shadows", diag.Warning, diag.CodeExtraShadowLight,
					fmt.Sprintf("%s light %q also casts shadows, but only the first shadowed %s light (%q) gets a shadow map", o.Light.Kind, o.ID, o.Light.Kind, first),
					fmt.Sprintf("remove shadows: true here, or move it from %q to this light", first))
			} else {
				shadowed[o.Light.Kind] = o.ID
			}
		}
	})
	l.environment(s.src.Environment)
	return l.ds
}

type linter struct {
	s  *Scene
	ds []diag.Diagnostic
	// node is the scene file as a YAML node tree, decoded on first use by yamlRoot; nil when it is not YAML.
	node     *yaml.Node
	nodeDone bool
}

// yamlRoot returns the scene file as a YAML node tree, decoding it once.
func (l *linter) yamlRoot() *yaml.Node {
	if !l.nodeDone {
		l.nodeDone = true
		var n yaml.Node
		if yaml.Unmarshal(l.s.Data, &n) == nil {
			l.node = &n
		}
	}
	return l.node
}

// add records a finding about field on the object id, placed on its line.
func (l *linter) add(id, field, severity, code, msg, fix string) {
	d := diag.Diagnostic{Severity: severity, Code: code, Stage: diag.StageLint, File: l.s.Path, Object: id, Message: msg, Fix: fix}
	d.Field, d.Line, d.Column = l.s.Locate(id, field)
	l.ds = append(l.ds, d)
}

// addDoc records a finding about field, a path from the document root.
func (l *linter) addDoc(field, severity, code, msg, fix string) {
	d := diag.Diagnostic{Severity: severity, Code: code, Stage: diag.StageLint, File: l.s.Path, Field: field, Message: msg, Fix: fix}
	d.Locate(l.s.Data)
	l.ds = append(l.ds, d)
}

// object lints o, found at path in the document, whose parent object is parent (nil at the top of a layer).
func (l *linter) object(o, parent *sceneformat.ObjectDoc, path string) {
	l.rotations(o)
	if has3DPayload(o) {
		if z, ok := l.drawOrder(o, path); ok {
			l.add(o.ID, "z", diag.Warning, diag.CodeZIsDrawOrder,
				fmt.Sprintf("z: %s is the 2D draw order, not a position; it does not move a 3D object", z),
				fmt.Sprintf("posZ: %s", z))
		}
	}
	if o.Rotation != 0 && subtreeIs3D(o) {
		l.add(o.ID, "rotation", diag.Warning, diag.CodeRotationIs2D,
			"rotation is the 2D turn and does not rotate a 3D object",
			fmt.Sprintf("rotZ: %s (counter-clockwise radians about Z; rotation turns clockwise)", num(-float64(o.Rotation))))
	}
	if o.CSG != nil {
		l.csg(o, parent)
	}
	if len(o.Children) > 0 && !isCombiner(o) {
		sx, sy, sz := o.EffectiveScaleX(), o.EffectiveScaleY(), o.EffectiveScaleZ()
		if sx != sy || sy != sz {
			field := "scaleX"
			switch {
			case o.ScaleX != nil:
			case o.ScaleY != nil:
				field = "scaleY"
			default:
				field = "scaleZ"
			}
			l.add(o.ID, field, diag.Warning, diag.CodeScaledParent,
				fmt.Sprintf("non-uniform scale (%s, %s, %s) on an object with children shears their rotations, so their world transforms are inexact", num(float64(sx)), num(float64(sy)), num(float64(sz))),
				"keep parents and joints unscaled: move the scale to a leaf child that holds the geometry")
		}
	}
	l.unrenderedObject(o)
}

// drawOrder returns o's z as the file spells it, when it is set and not zero. Parsing truncates z to an integer, so the parsed value would lose the fraction of a depth written there by mistake, such as 2.9.
func (l *linter) drawOrder(o *sceneformat.ObjectDoc, path string) (string, bool) {
	raw, ok := scalarAt(l.yamlRoot(), path+".z")
	if !ok {
		return strconv.Itoa(int(o.Z)), o.Z != 0
	}
	if v, err := strconv.ParseFloat(raw, 64); err == nil {
		return num(v), v != 0
	}
	return raw, o.Z != 0
}

// rotations flags rotX, rotY and rotZ values beyond a full turn in radians.
func (l *linter) rotations(o *sceneformat.ObjectDoc) {
	for _, r := range []struct {
		name string
		v    float32
	}{{"rotX", o.RotX}, {"rotY", o.RotY}, {"rotZ", o.RotZ}} {
		if math.Abs(float64(r.v)) <= fullTurn {
			continue
		}
		deg := float64(r.v)
		l.add(o.ID, r.name, diag.Warning, diag.CodeRadiansExpected,
			fmt.Sprintf("%s: %s is more than a full turn; scene rotations are radians", r.name, num(deg)),
			fmt.Sprintf("%s: %s (%s degrees in radians)", r.name, num(deg*math.Pi/180), num(deg)))
	}
}

// csg checks a CSG node for combinations sceneformat accepts but Build mishandles: csg with other geometry (https://github.com/nsgo-dev/nsgo-game/issues/3089) and a primitive outside a combiner, which game check rejects (https://github.com/nsgo-dev/nsgo-game/issues/3087).
func (l *linter) csg(o, parent *sceneformat.ObjectDoc) {
	c := o.CSG
	for _, other := range []struct{ field, value string }{{"mesh", o.Mesh}, {"model", o.Model}, {"gridMap", o.GridMap}, {"terrain", o.Terrain}} {
		if other.value != "" {
			l.add(o.ID, other.field, diag.Error, diag.CodeCSGMeshConflict,
				fmt.Sprintf("an object with csg draws only the CSG solid: its %s is dropped", other.field),
				fmt.Sprintf("move the %s to its own object", other.field))
			break
		}
	}
	if c.Shape == "" {
		l.combiner(o)
		return
	}
	if !isCombiner(parent) {
		l.add(o.ID, "csg", diag.Info, diag.CodeCSGStandalone,
			"a CSG primitive outside a combiner renders here, but game check rejects it",
			"make it the only child of an object with csg: {op: union}")
	}
	if c.Shape == "polygon" {
		l.polygon(o)
	}
}

// combiner checks a CSG combiner's children: the first child's op, which Build ignores (https://github.com/nsgo-dev/nsgo-game/issues/3088), and unions of parts that do not touch.
func (l *linter) combiner(o *sceneformat.ObjectDoc) {
	var parts []*sceneformat.ObjectDoc
	for i := range o.Children {
		if o.Children[i].CSG != nil {
			parts = append(parts, &o.Children[i])
		}
	}
	if len(parts) == 0 {
		return
	}
	if op := parts[0].CSG.Op; op != "" && op != "union" {
		l.add(parts[0].ID, "csg.op", diag.Warning, diag.CodeCSGFirstOpIgnored,
			fmt.Sprintf("op: %s on the first part of combiner %q is ignored: the first part is the solid the others combine with", op, o.ID),
			"put the solid to cut from first and give this part's op to a later part, or remove the op")
	}
	if len(parts) < 2 {
		return
	}
	boxes := make([]math3d.AABB, len(parts))
	for i, p := range parts {
		if op := p.CSG.Op; i > 0 && op != "" && op != "union" {
			return
		}
		b, ok := csgBounds(p)
		if !ok {
			return
		}
		boxes[i] = b.Transform(sceneformat.ObjectLocalTransform3D(p).ToMat4())
	}
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if !apart(boxes[i], boxes[j]) {
				return
			}
		}
	}
	l.add(o.ID, "csg", diag.Warning, diag.CodeCSGDisjointUnion,
		fmt.Sprintf("union %q joins %d parts that do not touch, which costs a boolean and merges separate parts into one mesh", o.ID, len(parts)),
		"make each part its own object under an empty parent, and keep csg unions for parts that overlap")
}

// polygon checks a polygon's profile: spin points left of the axis and clockwise winding, rules Build enforces without a position (https://github.com/nsgo-dev/nsgo-game/issues/3090).
func (l *linter) polygon(o *sceneformat.ObjectDoc) {
	c := o.CSG
	mode := c.Mode
	if mode == "" {
		mode = "depth"
	}
	if mode == "spin" {
		for i, p := range c.Points {
			if p[0] < 0 {
				l.add(o.ID, "csg.points["+strconv.Itoa(i)+"]", diag.Error, diag.CodeSpinNegativeX,
					fmt.Sprintf("spin profile point %d has x = %s; a spin needs every x >= 0 (the axis is local Y), or the build fails", i, num(float64(p[0]))),
					"move the profile to x >= 0, putting points on the axis at x: 0")
				break
			}
		}
	}
	if (mode == "spin" || mode == "depth") && len(c.Points) >= 3 && signedArea(c.Points) < 0 {
		l.add(o.ID, "csg.points", diag.Info, diag.CodePolygonWinding,
			"the profile points run clockwise; the CSG builder reverses them to counter-clockwise",
			"list the points counter-clockwise so the file matches what is built")
	}
}

// unrenderedObject flags object settings scenemodel's renderer records but does not draw.
func (l *linter) unrenderedObject(o *sceneformat.ObjectDoc) {
	if lt := o.Light; lt != nil {
		if !reflect.ValueOf(lt.Shadow).IsZero() {
			l.unrendered(o.ID, "light.shadow")
		}
		if !reflect.ValueOf(lt.Fade).IsZero() {
			l.unrendered(o.ID, "light.fade")
		}
		if lt.Projector != "" {
			l.unrendered(o.ID, "light.projector")
		}
	}
	if o.Camera != nil && o.Camera.DOF != nil {
		l.unrendered(o.ID, "camera.dof")
	}
	for _, f := range []struct {
		field string
		set   bool
	}{{"decal", o.Decal != nil}, {"label3d", o.Label3D != nil}, {"sprite3d", o.Sprite3D != nil}, {"particles3d", o.Particles3D != nil}} {
		if f.set {
			l.unrendered(o.ID, f.field)
		}
	}
}

func (l *linter) unrendered(id, field string) {
	l.add(id, field, diag.Info, diag.CodeUnrenderedField,
		fmt.Sprintf("%s is recorded, but the renderer kiln uses ignores it", field),
		"remove it, or expect no visible effect")
}

// environment flags environment settings the renderer records but does not draw.
func (l *linter) environment(env *sceneformat.EnvironmentDoc) {
	if env == nil {
		return
	}
	var fields []string
	if env.Sky != nil && (env.Sky.Kind == sceneformat.SkyProcedural || env.Sky.Kind == sceneformat.SkyPhysical) {
		fields = append(fields, "environment.sky.kind")
	}
	if env.Glow != nil {
		fields = append(fields, "environment.glow")
	}
	if env.SSAO != nil {
		fields = append(fields, "environment.ssao")
	}
	if env.Antialiasing != "" {
		fields = append(fields, "environment.antialiasing")
	}
	for _, f := range fields {
		msg := fmt.Sprintf("%s is recorded, but the renderer kiln uses ignores it", f)
		fix := "remove it, or expect no visible effect"
		switch f {
		case "environment.sky.kind":
			msg = fmt.Sprintf("sky kind %s draws no sky in the renderer kiln uses", env.Sky.Kind)
			fix = "use kind: gradient, color or hdr"
		case "environment.antialiasing":
			fix = "remove it and pass -ss 2 or -ss 3 to supersample instead"
		}
		l.addDoc(f, diag.Info, diag.CodeUnrenderedField, msg, fix)
	}
}

// has3DPayload reports whether o draws, lights or looks at a 3D scene.
func has3DPayload(o *sceneformat.ObjectDoc) bool {
	return o.Mesh != "" || o.Model != "" || o.CSG != nil || o.Light != nil || o.Camera != nil || o.GridMap != "" || o.Terrain != ""
}

// subtreeIs3D reports whether o or any of its descendants has a 3D payload, so o is a 3D object or a 3D pivot.
func subtreeIs3D(o *sceneformat.ObjectDoc) bool {
	if has3DPayload(o) {
		return true
	}
	for i := range o.Children {
		if subtreeIs3D(&o.Children[i]) {
			return true
		}
	}
	return false
}

// isCombiner reports whether o is a CSG combiner: a csg block with no shape.
func isCombiner(o *sceneformat.ObjectDoc) bool {
	return o != nil && o.CSG != nil && o.CSG.Shape == ""
}

// csgBounds returns the local bounds of the CSG node o before its own transform, following world3d/csg's shape conventions (centred on the origin, round shapes about Y, depth polygons centred on Z, spins about Y). It reports false for shapes whose bounds it cannot tell without building them.
func csgBounds(o *sceneformat.ObjectDoc) (math3d.AABB, bool) {
	c := o.CSG
	box := func(x, y, z float32) (math3d.AABB, bool) {
		return math3d.AABB{Min: math3d.Vec3{X: -x, Y: -y, Z: -z}, Max: math3d.Vec3{X: x, Y: y, Z: z}}, true
	}
	switch c.Shape {
	case "":
		out := math3d.AABBEmpty()
		any := false
		for i := range o.Children {
			ch := &o.Children[i]
			if ch.CSG == nil {
				continue
			}
			b, ok := csgBounds(ch)
			if !ok {
				return math3d.AABB{}, false
			}
			out = out.Union(b.Transform(sceneformat.ObjectLocalTransform3D(ch).ToMat4()))
			any = true
		}
		return out, any
	case "box", "plane":
		return box(c.Size[0]/2, c.Size[1]/2, c.Size[2]/2)
	case "sphere":
		return box(c.Radius, c.Radius, c.Radius)
	case "cylinder", "cone":
		return box(c.Radius, c.Height/2, c.Radius)
	case "capsule":
		return box(c.Radius, max(c.Height/2, c.Radius), c.Radius)
	case "torus":
		return box(c.Radius+c.TubeRadius, c.TubeRadius, c.Radius+c.TubeRadius)
	case "polygon":
		if len(c.Points) == 0 {
			return math3d.AABB{}, false
		}
		minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
		maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
		for _, p := range c.Points {
			minX, maxX = min(minX, p[0]), max(maxX, p[0])
			minY, maxY = min(minY, p[1]), max(maxY, p[1])
		}
		switch c.Mode {
		case "", "depth":
			return math3d.AABB{Min: math3d.Vec3{X: minX, Y: minY, Z: -c.Depth / 2}, Max: math3d.Vec3{X: maxX, Y: maxY, Z: c.Depth / 2}}, true
		case "spin":
			r := max(maxX, -minX)
			return math3d.AABB{Min: math3d.Vec3{X: -r, Y: minY, Z: -r}, Max: math3d.Vec3{X: r, Y: maxY, Z: r}}, true
		}
	}
	return math3d.AABB{}, false
}

// apart reports whether a and b are separated by more than touchGap along some axis.
func apart(a, b math3d.AABB) bool {
	return a.Min.X-b.Max.X > touchGap || b.Min.X-a.Max.X > touchGap ||
		a.Min.Y-b.Max.Y > touchGap || b.Min.Y-a.Max.Y > touchGap ||
		a.Min.Z-b.Max.Z > touchGap || b.Min.Z-a.Max.Z > touchGap
}

// signedArea is the shoelace area of the polygon pts, positive when they run counter-clockwise.
func signedArea(pts [][2]float32) float64 {
	var a float64
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		a += float64(p[0])*float64(q[1]) - float64(q[0])*float64(p[1])
	}
	return a / 2
}

// num formats v rounded to 4 decimals, without trailing zeros.
func num(v float64) string {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		r = 0 // drop the sign of -0
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}
