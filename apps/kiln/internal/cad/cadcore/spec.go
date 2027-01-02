package cadcore

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Enumerations the parser and compiler check values against, shared with the format description.
var (
	// unitNames are the accepted units, canonical names first (UnitScale).
	unitNames = []string{"m", "mm", "cm", "in", "meter", "meters", "metre", "metres", "millimeter", "millimeters", "millimetre", "millimetres", "centimeter", "centimeters", "centimetre", "centimetres", "inch", "inches"}
	// faceNames are the faces on places a part against.
	faceNames = []string{"top", "bottom", "left", "right", "front", "back", "+y", "-y", "-x", "+x", "+z", "-z"}
	// edgeSelectorKinds and faceSelectorKinds are the semantic selector names.
	edgeSelectorKinds = []string{"all", "sharp", "vertical", "horizontal", "top_rim", "bottom_rim", "outer_rim"}
	faceSelectorKinds = []string{"all", "top", "bottom", "sides", "rim", "cap", "planar", "front", "back", "left", "right", "inner", "outer"}
	axisNames         = []string{"x", "y", "z"}
	anchorNames       = []string{"min", "center", "max"}
	patternKinds      = []string{"linear", "radial", "grid", "points", "along", "mirror"}
	curvePlanes       = []string{"xy", "xz", "yz"}
	texturePresets    = []string{"brushed-metal", "painted-metal", "leather", "wood", "fabric", "stone", "brick", "tiles", "planks", "cobblestone", "metal-plate", "stylized-flat", "stylized-toon", "concrete", "bark", "sand-ripples", "hex-scifi", "glaze"}
	// profileShapes are the outlines a profile names.
	profileShapes = []string{"rect", "circle", "slot", "oval", "arch", "polygon", "spiral", "smooth"}
	// coverForms, coverFaces and coverBonds are what a cover lays, where and how (package cadlay).
	coverForms = []string{"brick", "stone", "shingle", "scale", "plank", "plate", "rivet"}
	coverFaces = []string{"sides", "top", "bottom", "front", "back", "left", "right", "all"}
	coverBonds = []string{"running", "stack", "third", "random"}
	// heapForms are the pieces of a heap and heapOrders how its materials are spread.
	heapForms  = []string{"chunk", "stone"}
	heapOrders = []string{"mixed", "middle"}
	// JoinKinds are what holds two parts together (package cadjoin).
	JoinKinds = []string{"screw", "nail", "bolt", "peg", "rivet", "collar", "weld"}
	// exprFuncs and exprConsts are the functions and constants of numeric expressions (package expr).
	exprFuncs  = expr.Funcs
	exprConsts = expr.Consts
)

// exprFuncText lists the expression functions, stating what deg and rad return: deg turns degrees into radians and rad radians into degrees, the opposite of what their names suggest when read as a target unit.
func exprFuncText() string {
	names := make([]string, len(exprFuncs))
	for i, f := range exprFuncs {
		switch f {
		case "deg":
			f = "deg(x)=x*pi/180"
		case "rad":
			f = "rad(x)=x*180/pi"
		}
		names[i] = f
	}
	return strings.Join(names, " ")
}

// Objects of the *.cad.yaml format. The parser accepts exactly their keys and aliases (TestCADSpecMatchesParser).
var (
	cadDocObj, cadEdgesObj, cadFastenObj, cadHandObj, cadFoldsObj, cadHemObj, cadMaterialObj, cadSheenObj, cadSubsurfaceObj, cadTextureObj, cadCoatObj, cadTemplateObj, CadPartObj, cadOnObj, cadOntoObj, cadAlignObj, cadAxisAlignObj, cadPatternObj, cadJitterObj, cadCoverObj, cadHeapObj, cadWarpObj, cadCurveObj, cadOpObj, cadEdgeSelObj, cadFaceSelObj, cadRegionObj, cadSegObj, cadShapeObj *formspec.Object
	cadFormat                                                                                                                                                                                                                                                                                                                                                                                       *formspec.Format
)

func init() {
	e, s := formspec.Expr, formspec.Str
	v2, v3 := formspec.Vec(e(), 2).Labeled("v2"), formspec.Vec(e(), 3).Labeled("v3")
	key := formspec.Key
	cadEdgesObj = &formspec.Object{Name: "Edges", Doc: "Bevels, fitted.", Fields: []formspec.Field{
		key("share", e()).Def("0.02").Note("of size"), key("width", e()), key("segments", e()),
	}}
	edgesVal := formspec.AnyOf(formspec.Bool(), e(), formspec.Ref(cadEdgesObj)).Labeled("b|e|Edges")
	cadFastenObj = &formspec.Object{Name: "Fasten", Fields: []formspec.Field{
		key("to", formspec.AnyOf(s(), formspec.List(s()))),
		key("with", formspec.Enum(JoinKinds...)).Note("def by material"),
		key("size", e()), key("count", e()), key("material", s()),
		key("along", s()).Note("studs"), key("gap", e()),
	}}
	cadHandObj = &formspec.Object{Name: "Handmade", Doc: "Crooked, each copy anew.", Fields: []formspec.Field{key("amount", e()).Def("1"), key("seed", formspec.Int()).Def("0")}}
	handVal := formspec.AnyOf(formspec.Bool(), e(), formspec.Ref(cadHandObj)).Labeled("b|e|Handmade")
	cadFoldsObj = &formspec.Object{Name: "Folds", Doc: "Thin sheet as cloth.", Fields: []formspec.Field{
		key("count", e()), key("depth", e()), key("along", formspec.Enum("x", "y", "z")), key("seed", formspec.Int()).Def("0"),
	}}
	cadHemObj = &formspec.Object{Name: "Hem", Fields: []formspec.Field{key("width", e()), key("material", s())}}
	cadSheenObj = &formspec.Object{Name: "Sheen", Fields: []formspec.Field{
		key("color", s()),
		key("strength", formspec.Num()),
		key("roughness", formspec.Num()),
	}}
	cadSubsurfaceObj = &formspec.Object{Name: "Subsurface", Fields: []formspec.Field{
		key("color", s()),
		key("amount", formspec.Num()),
		key("radius", formspec.Num()),
	}}
	cadTextureObj = &formspec.Object{Name: "Texture", Fields: []formspec.Field{
		key("preset", s()).Req(),
		key("wearColor", s()),
		key("grimeColor", s()),
		key("scale", formspec.Num()).Def("1"),
		key("size", formspec.Int()).Def("512"),
		key("seed", formspec.Int()).Def("0"),
		key("bump", formspec.Num()),
		key("edgeWear", formspec.Num()),
		key("creviceGrime", formspec.Num()),
	}}
	cadCoatObj = &formspec.Object{Name: "Coat", Doc: "As a sculpt's.", Fields: []formspec.Field{
		key("name", s()),
		key("color", s()),
		key("film", s()),
		key("roughness", formspec.Num()),
		key("metallic", formspec.Num()),
		key("reach", formspec.Num()),
		key("where", formspec.Enum("up", "cavity", "edge", "noise", "patina", "rust", "weather")),
		key("amount", formspec.Num()).Def("0.5"),
		key("from", formspec.AnyOf(s(), formspec.List(s()))).Note("materials or parts"),
	}}
	cadMaterialObj = &formspec.Object{Name: "Material", Fields: []formspec.Field{
		key("name", s()),
		key("color", s()).Def("'#d3d7dd'").Note("#rrggbb[aa]"),
		key("roughness", formspec.Num()).Def("0.45"),
		key("metallic", formspec.Num()).Def("0"),
		key("emissive", s()),
		key("emissiveIntensity", formspec.Num()).Def("1"),
		key("alpha", formspec.Num()).Def("1"),
		key("transmission", formspec.Num()).Def("0").Note("glass: 1"),
		key("ior", formspec.Num()),
		key("colorDepth", formspec.Num()),
		key("clearcoat", formspec.Num()).Def("0"),
		key("clearcoatRoughness", formspec.Num()).Def("0"),
		key("sheen", formspec.Ref(cadSheenObj)),
		key("subsurface", formspec.Ref(cadSubsurfaceObj)),
		key("texture", formspec.AnyOf(s(), formspec.Ref(cadTextureObj)).Labeled("s|Texture")),
		key("coats", formspec.List(formspec.AnyOf(s(), formspec.Ref(cadCoatObj)).Labeled("s|Coat"))),
	}}
	CadPartObj = &formspec.Object{Name: "Part", Tag: "primitive"}
	cadTemplateObj = &formspec.Object{Name: "Template", Fields: []formspec.Field{
		key("name", s()),
		key("params", formspec.Map(e())),
		key("parts", formspec.List(formspec.Ref(CadPartObj))).Req(),
	}}
	cadOnObj = &formspec.Object{Name: "On", Doc: "Flush on target's face.", Fields: []formspec.Field{
		key("target", s()).Alias("part").Req(),
		key("face", formspec.Enum(faceNames...).Labeled("top|bottom|left|right|front|back|+x|-x..")).Def("top"),
		key("offset", e()).Def("0").Note("gap"),
	}}
	cadOntoObj = &formspec.Object{Name: "Onto", Doc: "Along target's surface; text fits it.", Fields: []formspec.Field{
		key("target", s()).Alias("part").Req(),
		key("face", formspec.Enum(faceNames...).Labeled("as On")).Def("front"),
		key("at", v2).Def("[0,0]"),
		key("turnDeg", e()),
	}}
	cadAxisAlignObj = &formspec.Object{Name: "AxisAlign", Fields: []formspec.Field{
		key("target", s()).Alias("part"),
		key("anchor", formspec.Enum(anchorNames...)).Alias("from").Def("center"),
		key("to", formspec.AnyOf(formspec.Enum(anchorNames...), e())).Def("anchor"),
		key("offset", e()).Def("0"),
	}}
	axisAlign := formspec.AnyOf(formspec.Enum(anchorNames...), e(), formspec.Ref(cadAxisAlignObj))
	cadAlignObj = &formspec.Object{Name: "Align", Fields: []formspec.Field{
		key("target", s()).Alias("part"),
		key("x", axisAlign), key("y", axisAlign), key("z", axisAlign),
	}}
	cadCurveObj = &formspec.Object{Name: "Curve", Doc: "smooth|arc|ellipse|helix, from the plane's +1st axis toward +2nd; a helix climbs its normal.", Fields: []formspec.Field{
		key("smooth", formspec.List(v3)),
		key("helix", e()), key("turns", e()), key("height", e()),
		key("arc", e()), key("ellipse", v2),
		key("center", v3).Def("[0,0,0]"),
		key("plane", formspec.Enum(curvePlanes...)).Def("xy"),
		key("start", e()), key("startDeg", e()),
		key("angle", e()).Def("2pi"), key("angleDeg", e()),
		key("segments", e()).Def("32"),
	}}
	cadJitterObj = &formspec.Object{Name: "Jitter", Doc: "Per copy, +- up to.", Fields: []formspec.Field{
		key("offset", v3), key("rot", v3), key("rotDeg", v3),
		key("scale", formspec.AnyOf(e(), v3)),
		key("seed", formspec.Int()).Def("0"),
	}}
	cadPatternObj = &formspec.Object{Name: "Pattern", Doc: "A list nests.", Fields: []formspec.Field{
		key("kind", formspec.Enum(patternKinds...)).Alias("type"),
		key("count", formspec.AnyOf(e(), v3)).Note("grid: per axis"),
		key("points", formspec.List(formspec.AnyOf(v3, formspec.Vec(e(), 4)).Labeled("v3|[x,y,z,scale]"))),
		key("along", formspec.AnyOf(formspec.List(v3), formspec.Ref(cadCurveObj))).Note("+X ahead"),
		key("step", v3).Alias("offset").Def("[0,0,0]"),
		key("center", formspec.AnyOf(formspec.Bool(), v3)).Note("radial: pivot"),
		key("axis", formspec.Enum(axisNames...)),
		key("radius", e()).Def("0"),
		key("startAngle", e()), key("startAngleDeg", e()),
		key("angle", e()).Def("2pi").Note("<2pi: both ends"),
		key("angleDeg", e()),
		key("rotate", formspec.Bool()).Def("true"),
		key("scale", e()).Def("1"),
		key("jitter", formspec.Ref(cadJitterObj)),
		key("materials", formspec.List(s())).Note("drawn"),
		key("skip", formspec.List(formspec.AnyOf(e(), v3))).Note("from 0; grid: [i,j,k]"),
		key("with", formspec.Map(formspec.AnyOf(e(), formspec.List(e())))).Note("per copy: list, or e of i, n, t, rand(a,b)"),
	}}
	cadWarpObj = &formspec.Object{Name: "Warp", Doc: "Bends the group as one, foot still.", Fields: []formspec.Field{
		key("bend", formspec.AnyOf(e(), formspec.List(v3))).Note("deg|centre line"),
		key("taper", e()).Note("width factor at top"), key("swell", e()).Note("halfway"),
		key("sag", e()).Note("mid drop"), key("twist", e()).Note("deg"),
		key("axis", formspec.Enum(axisNames...)).Note("def up; sag: span"),
		key("dir", s()).Note("bend to, -x"), key("whole", formspec.Bool()).Note("sag: foot too"),
	}}
	cadHeapObj = &formspec.Object{Name: "Heap", Doc: "In a hollow or on top.", Fields: []formspec.Field{
		key("on", s()).Req(),
		key("size", e()).Req(),
		key("form", formspec.Enum(heapForms...)).Def("chunk"),
		key("width", formspec.AnyOf(e(), v2)).Note("[x,z]; def all"),
		key("height", e()).Note("middle"),
		key("at", v2),
		key("materials", formspec.List(s())).Note("last beneath"),
		key("order", formspec.Enum(heapOrders...)).Def("mixed"),
		key("jitter", e()).Def(".6"),
		key("seed", formspec.Int()).Def("0"),
	}}
	cadCoverObj = &formspec.Object{Name: "Cover", Doc: "Courses over a part.", Fields: []formspec.Field{
		key("on", s()).Req(),
		key("form", formspec.Enum(coverForms...)).Def("brick"),
		key("face", formspec.Enum(coverFaces...)),
		key("size", formspec.AnyOf(e(), v2)).Note("[l,h]"),
		key("gap", e()), key("thickness", e()),
		key("bond", formspec.Enum(coverBonds...)),
		key("jitter", e()),
		key("materials", formspec.List(s())),
		key("except", formspec.List(s())),
		key("from", e()).Def("0"), key("to", e()).Def("1"),
		key("along", s()).Def("up").Note("x|-x|y.."),
		key("seed", formspec.Int()).Def("0"),
	}}
	cadSegObj = &formspec.Object{Name: "Seg", Doc: "From the last point.", Fields: []formspec.Field{
		key("arc", v2), key("radius", e()), key("through", v2), key("cw", formspec.Bool()),
		key("fillet", e()), key("smooth", formspec.List(v2)), key("segments", e()).Def("48"),
	}}
	cadShapeObj = &formspec.Object{Name: "Shape", Fields: []formspec.Field{
		key("rect", v2), key("circle", e()), key("slot", v2).Note("[len,r]"), key("oval", v2), key("arch", v2).Note("[w,h], foot flat"), key("polygon", v2).Note("[corners,r]"), key("spiral", v2).Note("[r0,r1]"), key("turns", e()).Note("spiral"), key("width", e()).Note("spiral"), key("smooth", formspec.List(v2)),
		key("radius", e()).Note("rect"), key("center", v2), key("segments", e()).Def("48"),
	}}
	profile := formspec.AnyOf(formspec.List(formspec.AnyOf(v2, formspec.Ref(cadSegObj))), formspec.Ref(cadShapeObj))
	cadRegionObj = &formspec.Object{Name: "Region", Fields: []formspec.Field{
		key("min", v3), key("max", v3),
		key("minX", e()), key("maxX", e()), key("minY", e()), key("maxY", e()), key("minZ", e()), key("maxZ", e()),
	}}
	edgeSel := formspec.Enum(edgeSelectorKinds...)
	cadEdgeSelObj = &formspec.Object{Name: "EdgeSel", Fields: []formspec.Field{
		key("select", edgeSel).Alias("kind"),
		key("axis", formspec.Enum(axisNames...)),
		key("minAngleDeg", e()).Def("30"),
		key("maxAngleDeg", e()),
		key("material", s()), key("tag", s()), key("region", formspec.Ref(cadRegionObj)),
		key("minX", e()), key("maxX", e()), key("minY", e()), key("maxY", e()), key("minZ", e()), key("maxZ", e()),
		key("invert", formspec.Bool()),
	}}
	faceSel := formspec.Enum(faceSelectorKinds...)
	cadFaceSelObj = &formspec.Object{Name: "FaceSel", Fields: []formspec.Field{
		key("select", faceSel).Alias("kind"),
		key("axis", s()), key("normal", v3),
		key("material", s()), key("tag", s()), key("region", formspec.Ref(cadRegionObj)),
		key("minX", e()), key("maxX", e()), key("minY", e()), key("maxY", e()), key("minZ", e()), key("maxZ", e()),
		key("invert", formspec.Bool()),
	}}
	edges := formspec.AnyOf(edgeSel, formspec.List(formspec.AnyOf(edgeSel, formspec.Ref(cadEdgeSelObj))), formspec.Ref(cadEdgeSelObj)).Labeled("EdgeSel")
	faces := formspec.AnyOf(faceSel, formspec.List(formspec.AnyOf(faceSel, formspec.Ref(cadFaceSelObj))), formspec.Ref(cadFaceSelObj)).Labeled("FaceSel")
	toolParams := []formspec.Param{formspec.PDoc("part", "or"), formspec.P("parts", ""), formspec.P("clearance", "")}
	cadOpObj = &formspec.Object{Name: "Op", Tag: "op", Fields: []formspec.Field{
		key("op", s()).Alias("type", "kind").Req(),
		key("frame", formspec.Enum("local", "world")).Def("local"),
		key("edges", edges), key("width", e()), key("segments", e()), key("clamp", formspec.Bool()),
		key("thickness", e()), key("openTop", formspec.Bool()), key("openFaces", faces), key("innerMaterial", s()),
		key("faces", faces), key("amount", e()), key("depth", e()), key("distance", e()), key("scale", e()),
		key("material", s()), key("sideMaterial", s()),
		key("levels", e()), key("crease", formspec.Bool()), key("smooth", formspec.Bool()), key("resolution", e()),
		key("angle", e()), key("angleDeg", e()), key("neutral", e()), key("clearance", e()),
		key("axis", formspec.Enum(axisNames...)), key("dir", formspec.Enum(axisNames...)), key("factor", e()),
		key("count", e()), key("between", v2), key("fan", e()), key("turnDeg", e()), key("along", formspec.Enum("axis", "radius")),
		key("part", formspec.Ref(CadPartObj)).Alias("target"),
		key("parts", formspec.List(formspec.Ref(CadPartObj))).Alias("targets"),
	}, Variants: []formspec.Variant{
		{Name: "bevel", Params: []formspec.Param{formspec.P("edges", "sharp"), formspec.PReq("width"), formspec.P("segments", "1"), formspec.Param{Name: "clamp", Default: "true"}}},
		{Name: "shell", Aliases: []string{"solidify"}, Params: []formspec.Param{{Name: "thickness", Required: true, Doc: "inward"}, formspec.P("openTop", "false"), formspec.P("openFaces", ""), formspec.P("innerMaterial", "")}},
		{Name: "inset", Params: []formspec.Param{formspec.P("faces", "all"), formspec.PReq("amount"), {Name: "depth", Default: "0", Doc: ">0 pushes in"}, formspec.P("material", ""), formspec.P("sideMaterial", "")}},
		{Name: "extrude", Params: []formspec.Param{formspec.P("faces", "top"), {Name: "distance", Required: true}, formspec.P("scale", "1"), formspec.P("material", ""), formspec.P("sideMaterial", "")}},
		{Name: "subsurf", Params: []formspec.Param{{Name: "levels", Default: "1"}, formspec.Param{Name: "crease", Default: "true"}, formspec.P("smooth", "true")}},
		{Name: "remesh", Params: []formspec.Param{{Name: "resolution", Default: "64", Doc: "longest side"}}},
		{Name: "draft", Params: []formspec.Param{formspec.P("faces", "sides"), {Name: "angle|angleDeg", Required: true, Doc: ">0 narrows up"}, {Name: "neutral", Default: "bottom"}}},
		{Name: "bend", Params: []formspec.Param{formspec.P("axis", "y"), formspec.P("dir", ""), formspec.PReq("angle|angleDeg"), formspec.P("segments", "16")}},
		{Name: "twist", Params: []formspec.Param{formspec.P("axis", "y"), formspec.PReq("angle|angleDeg"), formspec.P("segments", "16")}},
		{Name: "taper", Params: []formspec.Param{formspec.P("axis", "y"), formspec.PReq("factor")}},
		{Name: "shear", Params: []formspec.Param{formspec.P("axis", "y"), formspec.P("dir", ""), formspec.PReq("amount")}},
		{Name: "flutes", Doc: "channels round axis", Params: []formspec.Param{formspec.PReq("count"), {Name: "depth", Required: true, Doc: "<0 beads"}, {Name: "between", Default: "[.08,.92]", Doc: "shares of the length; 0,1 open"}, {Name: "fan", Default: "1", Doc: "width at the start / end"}, {Name: "angle|angleDeg", Default: "all"}, formspec.P("turnDeg", "0"), formspec.P("axis", "y"), {Name: "along", Default: "axis"}}},
		{Name: "wireframe", Params: []formspec.Param{formspec.PReq("thickness"), formspec.P("edges", "all"), formspec.P("segments", "8"), formspec.P("material", "")}},
		{Name: "hull", Doc: "with part|parts"},
		{Name: "union", Aliases: []string{"subtract", "intersect"}, Params: toolParams},
	}}
	CadPartObj.Fields = []formspec.Field{
		key("name", s()),
		key("material", s()).Note("inherited"),
		key("primitive", s()).Alias("shape"),
		key("use", s()),
		key("with", formspec.Map(e())),
		key("parts", formspec.List(formspec.Ref(CadPartObj))).Alias("children"),
		key("cover", formspec.Ref(cadCoverObj)),
		key("heap", formspec.Ref(cadHeapObj)),
		key("size", formspec.AnyOf(e(), v3)),
		key("width", e()), key("height", e()), key("depth", e()),
		key("radius", e()), key("radiusBottom", e()), key("radiusTop", e()),
		key("majorRadius", e()), key("minorRadius", e()), key("outerRadius", e()), key("innerRadius", e()),
		key("segments", e()), key("rings", e()), key("majorSegments", e()), key("minorSegments", e()),
		key("profile", profile).Alias("points"),
		key("holes", formspec.List(profile)),
		key("sections", formspec.List(formspec.List(v3))),
		key("path", formspec.AnyOf(formspec.List(v3), formspec.Ref(cadCurveObj))),
		key("closed", formspec.Bool()),
		key("angle", e()), key("angleDeg", e()),
		key("endScale", e()), key("profileAxis", v3), key("sag", e()), key("pathScales", formspec.List(v2)),
		key("twist", e()), key("twistDeg", e()),
		key("teeth", e()), key("module", e()), key("thickness", e()),
		key("pressureAngle", e()), key("pressureAngleDeg", e()),
		key("boreRadius", e()).Alias("bore"), key("boreSegments", e()), key("rootFillet", e()), key("flankSegments", e()),
		key("pitch", e()), key("turns", e()),
		key("length", e()), key("internal", formspec.Bool()), key("hand", formspec.Enum("right", "left")), key("chamfer", formspec.AnyOf(formspec.Bool(), e())),
		key("text", s()), key("font", formspec.AnyOf(formspec.Enum(append(slices.Clone(fontNames), BrushFont)...), s().Labeled("file"), formspec.Map(s()).Labeled("{brush: file}"))), key("vertical", formspec.Bool()), key("textAlign", formspec.Enum(textAligns...)),
		key("axis", formspec.Enum(axisNames...)),
		key("file", s()), key("repair", formspec.Bool()),
		key("pivot", v3).Note("own node, turns there"),
		key("warp", formspec.List(formspec.Ref(cadWarpObj))), key("rigid", formspec.Bool()).Note("in warps"),
		key("move", v3).Alias("pos"),
		key("rot", v3).Note("Rz·Ry·Rx"),
		key("rotDeg", v3),
		key("from", v3).Note("foot, with to or dir"), key("to", v3), key("dir", v3).Note("up points"),
		key("scale", formspec.AnyOf(e(), v3)),
		key("mirror", formspec.AnyOf(formspec.Enum(axisNames...), formspec.List(formspec.Enum(axisNames...)), formspec.Vec(formspec.Bool(), 3)).Labeled("x|y|z|[axes]|[b,b,b]")).Note("about origin"),
		key("on", formspec.AnyOf(s(), formspec.Ref(cadOnObj)).Labeled("s|On")),
		key("onto", formspec.AnyOf(s(), formspec.Ref(cadOntoObj)).Labeled("s|Onto")),
		key("align", formspec.Ref(cadAlignObj)),
		key("pattern", formspec.AnyOf(formspec.Ref(cadPatternObj), formspec.List(formspec.Ref(cadPatternObj)))),
		key("ops", formspec.List(formspec.Ref(cadOpObj))).Alias("modifiers"),
		key("edges", edgesVal).Note("else file's"),
		key("fasten", formspec.AnyOf(formspec.Bool(), formspec.Enum(JoinKinds...), formspec.Ref(cadFastenObj)).Labeled("b|kind|Fasten")),
		key("handmade", handVal),
		key("folds", formspec.AnyOf(formspec.Bool(), e(), formspec.Ref(cadFoldsObj)).Labeled("b|e|Folds")),
		key("hem", formspec.AnyOf(formspec.Bool(), e(), formspec.Ref(cadHemObj)).Labeled("b|e|Hem")),
	}
	CadPartObj.Variants = []formspec.Variant{
		{Name: "box", Aliases: []string{"cube"}, Params: []formspec.Param{{Name: "size", Doc: "or:", Type: v3}, formspec.P("width", "1"), formspec.P("height", "1"), formspec.P("depth", "1")}},
		{Name: "cylinder", Params: []formspec.Param{formspec.P("radius", "0.5"), formspec.P("height", "1"), formspec.P("segments", "32"), formspec.P("axis", "")}},
		{Name: "cone", Aliases: []string{"frustum"}, Params: []formspec.Param{{Name: "radiusBottom", Default: "0.5", Doc: "or radius"}, formspec.P("radiusTop", "0"), formspec.P("height", "1"), formspec.P("segments", "32"), formspec.P("axis", "")}},
		{Name: "sphere", Params: []formspec.Param{formspec.P("radius", "0.5"), formspec.P("segments", "32"), formspec.P("rings", "16")}},
		{Name: "torus", Params: []formspec.Param{formspec.P("majorRadius", "0.5"), formspec.P("minorRadius", "0.15"), formspec.P("majorSegments", "32"), formspec.P("minorSegments", "16")}},
		{Name: "pipe", Aliases: []string{"tube"}, Params: []formspec.Param{formspec.P("outerRadius", "0.5"), formspec.P("innerRadius", "0.3"), formspec.P("height", "1"), formspec.P("segments", "32"), formspec.P("axis", "")}},
		{Name: "extrude2d", Params: []formspec.Param{{Name: "profile", Required: true, Doc: "[x,y] from above, +y back"}, formspec.P("holes", ""), formspec.P("height", "1")}, Doc: "extruded up"},
		{Name: "revolve", Aliases: []string{"lathe"}, Params: []formspec.Param{{Name: "profile", Required: true, Doc: "[r,h]; r=0: pole"}, formspec.P("segments", "32"), {Name: "angle|angleDeg", Default: "full"}}, Doc: "about up"},
		{Name: "loft", Params: []formspec.Param{{Name: "sections", Required: true, Doc: "closed loops"}, formspec.P("closed", "false")}},
		{Name: "sweep", Params: []formspec.Param{formspec.P("profile", ""), {Name: "radius", Doc: "or: circle"}, formspec.P("segments", "16"), {Name: "path", Required: true}, formspec.P("endScale", "1"), {Name: "sag", Default: "0", Doc: "mid drop"}, {Name: "pathScales", Doc: "XY/pt"}, {Name: "profileAxis", Doc: "init X"}, formspec.P("twist|twistDeg", "0"), {Name: "closed", Default: "false"}}},
		{Name: "gear", Params: []formspec.Param{{Name: "teeth", Default: "12", Doc: ">=4"}, {Name: "module", Default: "0.02"}, {Name: "thickness", Default: "0.05"}, formspec.P("pressureAngle|pressureAngleDeg", "20deg"), formspec.P("boreRadius", "0"), formspec.P("boreSegments", "48"), {Name: "rootFillet", Doc: "0.38m"}, {Name: "chamfer", Doc: "0.2m"}, formspec.P("flankSegments", "6")}, Doc: "m: module"},
		{Name: "mesh", Params: []formspec.Param{formspec.PReq("file"), formspec.P("repair", "false")}},
		{Name: "thread", Params: []formspec.Param{{Name: "size", Doc: "ISO M", Type: e()}, {Name: "radius", Default: "0.05", Doc: "major"}, formspec.P("turns", "4"), {Name: "depth", Default: "0", Doc: "0: 0.54*pitch"}, {Name: "pitch", Default: "0.015", Doc: "ISO: coarse"}, {Name: "length", Doc: "ISO: 2size"}, formspec.P("internal", "false"), formspec.P("hand", "right"), {Name: "chamfer", Doc: ""}, {Name: "segments", Default: "24", Doc: ""}, formspec.P("axis", "")}},
		{Name: "text", Params: []formspec.Param{formspec.PReq("text"), {Name: "size", Default: "1", Doc: "em", Type: e()}, formspec.P("depth", "size/5"), formspec.P("font", "regular"), formspec.P("textAlign", "center"), formspec.P("vertical", "false"), formspec.P("segments", "4")}, Doc: "in XZ, up; CJK: a font file"},
	}
	way := formspec.Str().Labeled("axis")
	cadTrackObj = &formspec.Object{Name: "Track", Doc: "axis: x or -x.", Fields: []formspec.Field{
		key("part", s()).Req().Note("wheel_*: each copy"),
		key("spin", way), key("swing", way), key("bob", way), key("turn", way), key("slide", way),
		key("by", e()).Note("deg|length"),
		key("turns", e()).Def("1"), key("times", e()).Def("1"), key("phase", formspec.AnyOf(e(), s())).Note("0..1|each"),
		key("at", v2).Note("s"), key("ease", s()),
	}}
	cadMotionObj = &formspec.Object{Name: "Motion", Fields: []formspec.Field{
		key("name", s()).Def("play"), key("seconds", e()).Def("4"), key("loop", formspec.Bool()).Def("true"),
		key("tracks", formspec.List(formspec.Ref(cadTrackObj))).Req(),
	}}
	cadDocObj = &formspec.Object{Name: "File", Fields: []formspec.Field{
		key("version", formspec.Int()).Req().Note("1"),
		key("name", s()),
		key("units", formspec.Enum(unitNames...).Labeled("m|mm|cm|in")).Def("m"),
		key("up", formspec.Enum("y", "z")).Def("y"),
		key("edges", edgesVal),
		key("joints", formspec.Bool()).Note("screws, pegs"),
		key("handmade", handVal),
		key("palette", s()).Note(".hex"),
		key("params", formspec.Map(e())),
		key("materials", formspec.AnyOf(formspec.Map(formspec.Ref(cadMaterialObj)), formspec.List(formspec.Ref(cadMaterialObj)))),
		key("templates", formspec.AnyOf(formspec.Map(formspec.Ref(cadTemplateObj)), formspec.List(formspec.Ref(cadTemplateObj)))),
		key("parts", formspec.List(formspec.Ref(CadPartObj))).Req(),
		key("warp", formspec.List(formspec.Ref(cadWarpObj))),
		key("motion", formspec.Ref(cadMotionObj)).Note("or list"),
	}}
	cadFormat = &formspec.Format{
		Name:  "cad",
		Title: "kiln cad: *.cad.yaml, watertight solids; kiln cad <file> -o out.glb",
		Notes: []string{
			"+Y up (up:z +Z), +Z front, +X right; RH rot. revolve/loft/sweep/mesh keep coords; others centre.",
			"Types: s str, b bool, i int, n num, e expr over params ('w/2+1'; + - * / % ^, " + strings.Join(exprConsts, " ") + ", " + exprFuncText() + "), v2 [e,e], v3 [e,e,e]; variant keys: e. rad/*Deg. ! req, =def, a|b choice.",
			"Order: local ops, warp, scale, mirror, rot, from/dir, move, on, align, world ops, pattern. on/align: earlier siblings; booleans union tools.",
			"Selectors: name, list(OR), map(AND). top/bottom ±up, sides vertical, *_rim borders, cut walls inner.",
		},
		Root: cadDocObj,
		Example: `version: 1
units: mm
edges: true
joints: true
params: {w: 80, t: 8}
parts:
  - name: plate
    primitive: box
    size: [w, t, 50]
    ops:
      - {op: bevel, edges: vertical, width: 4}
      - op: subtract
        part: {primitive: cylinder, radius: 4, height: t * 2, pattern: {kind: linear, count: 2, step: [w - 20, 0, 0], center: true}}
  - {name: boss, primitive: cylinder, radius: 10, height: 12, on: plate}
`,
	}
}

// Format returns the description of the *.cad.yaml format.
func Format() *formspec.Format { return cadFormat }

// validFaceName reports whether f names a face on accepts.
func validFaceName(f string) bool {
	return slices.Contains(faceNames, strings.ToLower(strings.TrimSpace(f)))
}
