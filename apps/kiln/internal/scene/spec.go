package scene

import (
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/autorig"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

// Enumerations the sculpt compiler checks values against, shared with the format description; TestSculptSpecEnums holds each to the switch that reads it.
var (
	sculptShapes      = []string{"sphere", "ellipsoid", "capsule", "box", "torus", "tube", "panel"}
	sculptPrimOps     = []string{"union", "subtract", "intersect", "paint"}
	sculptGroupOps    = []string{"union", "subtract", "intersect"}
	sculptAxes        = []string{"x", "y", "z"}
	sculptSurfaces    = []string{"fused", "separate"}
	sculptShells      = []string{"group", "member"}
	sculptDetailTypes = []string{"fbm", "ridged", "stripes", "voronoi", "cracks"}
	sculptLayers      = []string{"mesh", "normal", "both"}
	sculptRegions     = []string{"sphere", "ellipsoid", "capsule", "box"}
	sculptEases       = []string{"linear", "in", "out", "inOut"}
	sculptAligns      = []string{"tangent", "none"}
	sculptSections    = []string{"stadium", "ellipse", "lens"}
	sculptSnapModes   = []string{"onto", "outside", "inside"}
	sculptOrients     = []string{"world", "bone"}
)

var sculptSnapObj = &formspec.Object{Name: "Snap", Doc: "Moves pos (capsule a, tube points) to gap from the solid built so far.", Fields: []formspec.Field{
	formspec.Key("gap", formspec.Num()).Def("0").In("m").Note("<0 sinks in"),
	formspec.Key("dir", formspec.Vec(formspec.Num(), 3)).Note("search direction; default closest point"),
	formspec.Key("mode", formspec.Enum(sculptSnapModes...)).Def("onto"),
	formspec.Key("to", formspec.Str()).Note("group name to snap to"),
	formspec.Key("reach", formspec.Num()).In("m").Note("search distance"),
}}

var sculptNotes = map[string]formspec.Note{
	"SculptDoc.version":            {Required: true, Doc: strconv.Itoa(SculptVersion)},
	"SculptDoc.params":             {Type: formspec.Map(formspec.Expr())},
	"AssemblyDoc.params":           {Type: formspec.Map(formspec.Expr())},
	"AssemblyDoc.seed":             {Doc: "also sculpt parts'"},
	"SculptDoc.resolution":         {Default: "48", Doc: "voxels on longest side, 12..1024"},
	"SculptDoc.triangles":          {Doc: "decimate to; 0 keeps all"},
	"SculptDoc.smoothness":         {Default: "0", Doc: "default k"},
	"SculptDoc.mirror":             {Enum: sculptAxes, Doc: "mirror across axis=0"},
	"SculptDoc.color":              {Default: "'#dddad7'", Doc: "#rrggbb"},
	"SculptDoc.roughness":          {Default: "0.55"},
	"SculptDoc.metallic":           {Default: "0"},
	"SculptDoc.aoRadius":           {Doc: "baked AO reach"},
	"SculptDoc.aoStrength":         {Default: "1"},
	"SculptDoc.aoDarken":           {Default: "0", Doc: "0..1"},
	"SculptDoc.curvatureRoughness": {Default: "0", Doc: "-1..1"},
	"SculptDoc.skinBlend":          {Doc: "weight blend"},
	"SculptDoc.colorBlend":         {Doc: "blend band; default k"},
	"SculptDoc.groups":             {Doc: "at most 256"},
	"SculptDoc.frames":             {Doc: "parents first"},
	"SculptDoc.poses":              {Doc: "pose: frame: override; kiln sculpt -pose"},
	"SculptDoc.primitives":         {Required: true, Doc: "folded in order"},
	"SculptDoc.profiles":           {Doc: "tube profiles"},
	"SculptDoc.detail":             {Doc: "at most 4 per owner"},
	"SculptDoc.shapes":             {Doc: "morph targets"},
	"SculptShape":                  {Doc: "A morph target: frames as in a pose, primitives by name."},
	"SculptShape.name":             {Required: true},
	"SculptShapeEdit":              {Doc: "Replaces the keys it sets; move adds to pos, a, b, points."},

	"SculptMaterial":                {Doc: "Unset keys fall back to the file's."},
	"SculptMaterial.name":           {Required: true},
	"SculptMaterial.color":          {Doc: "#rrggbb"},
	"SculptBone.name":               {Required: true},
	"SculptBone.parent":             {Doc: "earlier bone; empty is a root"},
	"SculptBone.head":               {Unit: "m"},
	"SculptBone.tail":               {Unit: "m"},
	"SculptBone.orient":             {Enum: sculptOrients, Default: "world", Doc: "bone: joint +Y along it, +Z to the front"},
	"SculptGroup":                   {Doc: "Members fold first, then join the sculpt at the first member. No nesting."},
	"SculptGroup.name":              {Required: true},
	"SculptGroup.op":                {Enum: sculptGroupOps, Default: "union"},
	"SculptGroup.k":                 {Doc: "blend into the sculpt; default smoothness"},
	"SculptGroup.colorBlend":        {Unit: "m"},
	"SculptGroup.frame":             {Doc: "frame of members without one"},
	"SculptGroup.surface":           {Enum: sculptSurfaces, Default: "fused", Doc: "separate: own shells"},
	"SculptGroup.shells":            {Enum: sculptShells, Default: "group", Doc: "separate only"},
	"SculptGroup.resolution":        {Doc: "separate only"},
	"SculptGroup.smooth":            {Default: "0", Doc: "separate only"},
	"SculptFrame":                   {Doc: "parent·T(pos)·R(rot)·S(scale); or axes: x or lookAt, with up."},
	"SculptFrame.name":              {Required: true},
	"SculptFrame.parent":            {Doc: "earlier frame"},
	"SculptFrame.pos":               {Unit: "m"},
	"SculptFrame.rot":               {Unit: "rad"},
	"SculptFrame.scale":             {Default: "1"},
	"SculptFramePose":               {Doc: "Replaces the frame's keys it sets."},
	"SculptFramePose.rot":           {Unit: "rad"},
	"SculptPrimitive":               {Doc: "One SDF shape; keys its shape does not read are refused."},
	"SculptPrimitive.name":          {Doc: "unique"},
	"SculptPrimitive.shape":         {Required: true},
	"SculptPrimitive.op":            {Enum: sculptPrimOps, Default: "union", Doc: "first must be union"},
	"SculptPrimitive.k":             {Doc: "blend radius; default smoothness"},
	"SculptPrimitive.colorBlend":    {Unit: "m"},
	"SculptPrimitive.pos":           {Doc: "centre"},
	"SculptPrimitive.radius":        {Doc: "tube from: also [[t,r]]"},
	"SculptPrimitive.radiusB":       {Doc: "capsule radius at b; 0 is radius"},
	"SculptPrimitive.tubeRadius":    {Doc: "torus minor"},
	"SculptPrimitive.radii":         {Doc: "ellipsoid half-axes"},
	"SculptPrimitive.size":          {Doc: "box full size"},
	"SculptPrimitive.round":         {Doc: "box edge radius"},
	"SculptPrimitive.a":             {Unit: "m"},
	"SculptPrimitive.b":             {Unit: "m"},
	"SculptPrimitive.mirror":        {Doc: "override the file's mirror"},
	"SculptPrimitive.material":      {Doc: "materials name"},
	"SculptPrimitive.color":         {Doc: "#rrggbb"},
	"SculptPrimitive.bone":          {Doc: "bone the surface follows"},
	"SculptPrimitive.mirrorBone":    {Doc: "for the mirrored copy"},
	"SculptPrimitive.group":         {Doc: "groups name"},
	"SculptPrimitive.frame":         {Doc: "frames name"},
	"SculptPrimitive.sharp":         {Doc: "crisp creases; pair with k: 0"},
	"SculptPrimitive.sharpWith":     {Doc: "earlier primitives to seam crisply"},
	"SculptPrimitive.rot":           {Doc: "Rz·Ry·Rx"},
	"SculptPrimitive.up":            {Doc: "section up hint"},
	"SculptPrimitive.closed":        {Doc: "loop back to the first point"},
	"SculptPrimitive.from":          {Unit: "m"},
	"SculptPrimitive.to":            {Unit: "m"},
	"SculptPrimitive.dir":           {Doc: "with length"},
	"SculptPrimitive.length":        {Unit: "m"},
	"SculptPrimitive.bend":          {Doc: "tip offset"},
	"SculptPrimitive.segments":      {Default: "8", Doc: "generated points, 3..64"},
	"SculptPrimitive.width":         {Doc: "ribbon half-width"},
	"SculptPrimitive.twist":         {Unit: "rad"},
	"SculptPrimitive.profile":       {Doc: "leaf|quill|horn|blade or a profiles name"},
	"SculptPrimitive.section":       {Enum: sculptSections, Default: "stadium"},
	"SculptPrimitive.edge":          {Default: "0.2", Doc: "rim fraction of radius, 0..1"},
	"SculptTubePoint":               {Doc: "Section: radius disc swept across half-width width, turned by twist."},
	"SculptTubePoint.pos":           {Required: true},
	"SculptTubePoint.radius":        {Unit: "m"},
	"SculptTubePoint.width":         {Default: "0"},
	"SculptTubePoint.twist":         {Default: "0"},
	"SculptTubePoint.snap":          {Doc: "false keeps this point"},
	"SculptTubePoint.frame":         {Doc: "frame it is written in"},
	"SculptTubeProfile":             {Doc: "Curves over t 0..1; radius, width as fractions of length."},
	"SculptTubeProfile.name":        {Required: true},
	"SculptTubeProfile.section":     {Enum: sculptSections},
	"SculptRepeat":                  {Doc: "Copy j gets t=ease(j/(count-1)) of offset, rot (about pivot), scale and color; along places copies on a curve."},
	"SculptRepeat.count":            {Required: true, Doc: "2..256"},
	"SculptRepeat.offset":           {Unit: "m"},
	"SculptRepeat.rot":              {Unit: "rad"},
	"SculptRepeat.scale":            {Default: "1"},
	"SculptRepeat.pivot":            {Doc: "default centre"},
	"SculptRepeat.ease":             {Enum: sculptEases, Default: "linear"},
	"SculptRepeat.t":                {Default: "[0,1]", Doc: "along: arc-length range"},
	"SculptRepeat.align":            {Enum: sculptAligns, Default: "tangent", Doc: "along only"},
	"SculptRepeat.closed":           {Doc: "along: spread over a loop"},
	"SculptRepeatAlternate":         {Doc: "Changes every n-th copy."},
	"SculptRepeatAlternate.every":   {Default: "2", Doc: "2..count"},
	"SculptRepeatAlternate.first":   {Default: "every-1"},
	"SculptRepeatAlternate.offset":  {Unit: "m"},
	"SculptRepeatAlternate.rot":     {Unit: "rad"},
	"SculptDetail":                  {Doc: "Offsets the surface by amplitude·pattern(-1..1)."},
	"SculptDetail.type":             {Enum: sculptDetailTypes, Required: true},
	"SculptDetail.amplitude":        {Required: true, Doc: "<= scale/2"},
	"SculptDetail.scale":            {Doc: "wavelength; or frequency"},
	"SculptDetail.frequency":        {Doc: "1/m"},
	"SculptDetail.octaves":          {Doc: "1..6; 3 fbm/ridged, else 1"},
	"SculptDetail.lacunarity":       {Default: "2"},
	"SculptDetail.gain":             {Default: "0.5"},
	"SculptDetail.seed":             {Default: "0"},
	"SculptDetail.dir":              {Doc: "stripes: required"},
	"SculptDetail.ridge":            {Doc: "sharpen"},
	"SculptDetail.invert":           {Doc: "recess"},
	"SculptDetail.layer":            {Enum: sculptLayers, Default: "mesh", Doc: "normal: map only"},
	"SculptDetail.region":           {Doc: "mask, 1 inside"},
	"SculptDetail.falloff":          {Doc: "region edge; default scale"},
	"SculptDetail.stretch":          {Default: "4", Doc: "with flow, 1..16"},
	"SculptFlow":                    {Doc: "Exactly one key."},
	"SculptFlow.tube":               {Doc: "follow the tube's centre line"},
	"SculptRegion":                  {Doc: "Keys as on a primitive of that shape."},
	"SculptRegion.shape":            {Enum: sculptRegions, Required: true},
	"SculptRegion.rot":              {Unit: "rad"},
	"AssemblyDoc.version":           {Required: true, Doc: "1"},
	"AssemblyDoc.materials":         {Doc: "procedural PBR materials"},
	"AssemblyDoc.palette":           {Doc: ".hex file every colour must be from"},
	"AssemblyMaterial.strip":        {Doc: "trim sheet strip to map faces onto; not with tileSize"},
	"AssemblyDoc.parts":             {Required: true, Doc: "in order"},
	"AssemblyMaterial.texture":      {Doc: "*.texture.yaml path; not with preset, color, roughness, metallic"},
	"AssemblyMaterial.tileSize":     {Default: "1", Unit: "m", Doc: "per repeat across the width, box-projected; 0 stretches over a UV atlas"},
	"AssemblyMaterial.size":         {Default: "512", Doc: "texture px, N or [w,h], powers of two 64..4096"},
	"AssemblyMaterial.seed":         {Default: "0"},
	"AssemblyMaterial.scale":        {Doc: "pattern scale"},
	"AssemblyMaterial.color":        {Doc: "#rrggbb"},
	"AssemblyMaterial.wearColor":    {Doc: "#rrggbb"},
	"AssemblyMaterial.grimeColor":   {Doc: "#rrggbb"},
	"AssemblyMaterial.roughness":    {Doc: "[min,max]"},
	"AssemblyMaterial.metallic":     {Doc: "0..1"},
	"AssemblyMaterial.bump":         {Doc: ">=0"},
	"AssemblyMaterial.edgeWear":     {Doc: "0..1"},
	"AssemblyMaterial.creviceGrime": {Doc: "0..1"},
	"AssemblyPart":                  {Doc: "Exactly one of sculpt, cad or model."},
	"AssemblyPart.id":               {Required: true, Doc: "unique"},
	"AssemblyPart.sculpt":           {Doc: "*.sculpt.yaml path"},
	"AssemblyPart.cad":              {Doc: "*.cad.yaml path"},
	"AssemblyPart.model":            {Doc: ".glb/.gltf/.obj/.stl path"},
	"AssemblyPart.attachTo":         {Doc: "bone or node of an earlier part to parent a rigid part under"},
	"AssemblyPart.pos":              {Unit: "m"},
	"AssemblyPart.rot":              {Doc: "XYZ Euler"},
	"AssemblyPart.scale":            {Default: "[1,1,1]"},
	"AssemblyPart.material":         {Doc: "materials name or preset"},
	"AssemblyPart.bakePBR":          {Doc: "bake the material into textures"},
	"AssemblyPart.texSize":          {Doc: "atlas px at tileSize 0, power of two 64..4096"},
	"AssemblyPart.hideMaterials":    {Doc: "model only: material name globs to drop"},
	"AssemblyPart.conformTo":        {Doc: "earlier part whose surface this one is pushed out of"},
	"AssemblyPart.conformOffset":    {Doc: ">=0 clearance; needs conformTo"},
	"AssemblyPart.transferSkinFrom": {Doc: "earlier rigged part to copy skin weights from; not with attachTo"},
	"AssemblyPart.referenceOnly":    {Doc: "use for conformTo/transferSkinFrom only, not exported"},
	"AssemblyPart.mergeByMaterial":  {Default: "true", Doc: "cad only: one mesh per material, dropping static sub-part nodes"},
	"AssemblyPart.params":           {Doc: "cad or sculpt: values for the file's params"},
	"AssemblyPart.build":            {Doc: "sculpt only: kiln sculpt flags"},
	"AssemblyPart.shapes":           {Doc: "morph targets added in the part's own space"},
	"AssemblyShape":                 {Doc: "preset, or name with regions."},
	"AssemblyShape.preset":          {Enum: FaceShapeSets, Doc: "procedural face shapes, approximate"},
	"AssemblyShape.name":            {Doc: "morph target name"},
	"AssemblyShape.regions":         {Doc: "soft regions, added where they overlap"},
	"AssemblyShapeRegion.center":    {Required: true, Unit: "m"},
	"AssemblyShapeRegion.radius":    {Required: true, Unit: "m", Doc: "> 0; the move fades to 0 at it"},
	"AssemblyShapeRegion.move":      {Required: true, Unit: "m"},
	"AssemblyPart.autoRig":          {Doc: "rig and skin at build time, as kiln rig; not with attachTo, transferSkinFrom"},
	"AssemblyAutoRig":               {Doc: "kiln rig's flags of the same names."},
	"AssemblyAutoRig.template":      {Default: "humanoid"},
	"AssemblyAutoRig.up":            {Default: "+y", Doc: "axis the part stands along"},
	"AssemblyAutoRig.front":         {Default: "+z", Doc: "axis it faces"},
	"AssemblyAutoRig.voxels":        {Default: "160", Doc: "48..256"},
	"AssemblyAutoRig.orient":        {Default: "world"},
	"AssemblyAutoRig.landmarks":     {Doc: "joint positions in the part's frame; names in kiln rig -h"},
	"AssemblyBuild":                 {Doc: "kiln sculpt's flags of the same names; unset keeps its defaults."},
	"AssemblyBuild.resolution":      {Doc: "12..1024; default the file's"},
	"AssemblyBuild.smooth":          {Default: "2", Doc: "0..50"},
	"AssemblyBuild.decimate":        {Doc: "ratio in (0,1); not with targetTris"},
	"AssemblyBuild.targetTris":      {Doc: "default the file's triangles"},
	"AssemblyBuild.colorTexture":    {Default: "auto", Doc: "auto|off|64..4096; one size for all maps"},
	"AssemblyBuild.normalMap":       {Default: "auto"},
	"AssemblyBuild.aoMap":           {Default: "auto"},
	"AssemblyBuild.ormMap":          {Default: "auto"},
	"AssemblyBuild.aoRadius":        {Unit: "m"},
	"AssemblyBuild.aoStrength":      {Doc: "0..1"},
	"AssemblyBuild.pose":            {Doc: "the sculpt's poses name"},
	"AssemblyMaterial.preset":       {Doc: "or texture"},
	"SculptPrimitive.repeat":        {Doc: "expand into copies"},
	"SculptPrimitive.points":        {Doc: "tube control points, >= 2"},
	"SculptRepeat.color":            {Doc: "last copy's"},
	"SculptRepeat.along":            {Doc: "tube name or points"},
	"SculptTubeProfile.twist":       {Unit: "rad"},
	"SculptFlow.toward":             {Doc: "point"},
	"SculptDoc.bones":               {Doc: "parents first"},

	"SculptMaterial.alpha":            {Default: "1"},
	"SculptMaterial.emissiveStrength": {Default: "1"},
	"SculptPrimitive.outline":         {Doc: "[u,v] or [u,v,corner radius]"},
	"SculptPrimitive.thickness":       {Unit: "m"},
	"SculptPrimitive.wrap":            {Doc: "[r,y] meridian; u around, v along it"},
	"SculptPrimitive.aspect":          {Doc: "wrap depth"},
	"SculptStrands":                   {Doc: "Tubes interpolated between guides; clump pulls tips together."},
	"SculptStrands.guides":            {Required: true},
	"SculptStrands.count":             {Required: true, Doc: "2..256"},
	"SculptStrands.clump":             {Default: "0.6"},
	"SculptStrands.length":            {Doc: "fraction range"},
	"SculptStrands.flyaway":           {Doc: "[fraction, m]"},
	"SculptStrands.jitter":            {Unit: "m"},
	"SculptTubeGather":                {Doc: "Folds a ribbon by f^falloff·(flare+depth·sin(2π·count·t+phase)), f 0..1 across."},
	"SculptRepeatJitter":              {Doc: "Seeded ± per copy."},
	"SculptRepeatJitter.length":       {Doc: "tube, capsule"},
}

// exprNote states where sculpt and assembly files take expressions.
var exprNote = "n, i take expressions of seed, earlier params (-param, -seed), cad functions, rand(lo,hi) randint(lo,hi) jitter(x,d)."

// sculptCurve is a value along a tube: a number or [t, value] keys.
var sculptCurve = formspec.AnyOf(formspec.Num(), formspec.List(formspec.Vec(formspec.Num(), 2))).Labeled("n|[[t,n]]")

var (
	sculptOnce      sync.Once
	sculptFormat    *formspec.Format
	assemblyFormat  *formspec.Format
	formatErr       error
	sculptPrimitive *formspec.Object
)

func buildFormats() {
	v3 := formspec.Vec(formspec.Num(), 3)
	opts := formspec.StructOptions{
		Name: func(n string) string {
			switch n {
			case "SculptDoc", "AssemblyDoc":
				return "File"
			case "SculptTubeProfile":
				return "Profile"
			case "SculptRepeatAlternate":
				return "Alternate"
			case "SculptRepeatJitter":
				return "Jitter"
			case "SculptTubeGather":
				return "Gather"
			}
			return strings.TrimPrefix(strings.TrimPrefix(n, "Sculpt"), "Assembly")
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[SculptCurve]():       sculptCurve,
			reflect.TypeFor[SculptRepeatVec]():   formspec.AnyOf(v3, formspec.List(formspec.Tuple(formspec.Num(), v3))).Labeled("v3|[[t,v3]]"),
			reflect.TypeFor[SculptRepeatColor](): formspec.AnyOf(formspec.Str(), formspec.List(formspec.Tuple(formspec.Num(), formspec.Str()))).Labeled("hex|[[t,hex]]"),
			reflect.TypeFor[SculptRepeatAlong](): formspec.AnyOf(formspec.Str(), formspec.List(v3)).Labeled("s|[v3]"),
			reflect.TypeFor[SculptSnap]():        formspec.AnyOf(formspec.Ref(sculptSnapObj), formspec.Bool()).Labeled("Snap|false"),
			reflect.TypeFor[SculptKeys]():        formspec.List(formspec.Tuple(formspec.Num(), formspec.Str())).Labeled("[[t,s]]"),
			reflect.TypeFor[[]float64]():         formspec.List(formspec.Num()),
		},
		Notes: sculptNotes,
	}
	root, objs, err := formspec.FromStruct(reflect.TypeFor[SculptDoc](), opts)
	if err != nil {
		formatErr = err
		return
	}
	sculptPrimitive = objs["SculptPrimitive"]
	sculptPrimitive.Tag = "shape"
	sculptPrimitive.Variants = []formspec.Variant{
		{Name: "sphere", Params: []formspec.Param{formspec.P("pos", "[0,0,0]"), {Name: "radius", Required: true, Type: formspec.Num()}}},
		{Name: "ellipsoid", Params: []formspec.Param{formspec.P("pos", "[0,0,0]"), formspec.PReq("radii"), formspec.P("rot", "")}},
		{Name: "capsule", Params: []formspec.Param{formspec.PReq("a"), formspec.PReq("b"), {Name: "radius", Required: true, Type: formspec.Num()}, formspec.PDoc("radiusB", "at b"), formspec.P("rot", "")}},
		{Name: "box", Params: []formspec.Param{formspec.P("pos", "[0,0,0]"), formspec.PReq("size"), formspec.P("round", "0"), formspec.P("rot", "")}},
		{Name: "torus", Params: []formspec.Param{formspec.P("pos", "[0,0,0]"), {Name: "radius", Required: true, Type: formspec.Num(), Doc: "major"}, formspec.PReq("tubeRadius"), formspec.P("rot", "")}, Doc: "ring in XZ"},
		{Name: "tube", Params: []formspec.Param{formspec.PDoc("points", "or:"), formspec.PDoc("from", "or:"), formspec.PDoc("to", "or:"), formspec.P("dir", ""), formspec.P("length", ""), formspec.P("profile", ""), formspec.P("radius", ""), formspec.P("width", "0"), formspec.P("twist", "0"), formspec.P("bend", ""), formspec.P("segments", "8"), formspec.P("up", ""), formspec.P("closed", "false"), formspec.P("section", "stadium"), formspec.P("edge", "0.2"), formspec.P("rot", ""), formspec.P("gradient", ""), formspec.P("bones", ""), formspec.P("gather", ""), formspec.P("strands", "")}, Doc: "swept through its centre line; a profile fills keys left out"},
		{Name: "panel", Params: []formspec.Param{formspec.P("pos", "[0,0,0]"), formspec.PReq("outline"), formspec.PReq("thickness"), formspec.P("wrap", ""), formspec.P("aspect", "1"), formspec.P("rot", "")}, Doc: "outline in XY, or wrapped about Y"},
	}
	sculptFormat = &formspec.Format{
		Name:  "sculpt",
		Title: "kiln sculpt: *.sculpt.yaml, smooth-blended SDF solids meshed watertight; build with kiln sculpt <file> -o out.glb",
		Notes: []string{
			"Axes: +Y up, +Z front, +X right. Lengths m, angles rad.",
			"Types: s string, b bool, i integer, n number, v3 [n,n,n], hex '#rrggbb'. ! required, =default, a|b choice.",
			exprNote,
			"Primitives fold in order: union blends by smooth radius k, subtract and intersect cut with k, paint only colours. A group folds its members first.",
		},
		Root:  root,
		Exprs: true,
		Example: `version: 1
resolution: 64
smoothness: 0.02
color: '#c8a27a'
mirror: x
primitives:
  - {name: body, shape: ellipsoid, pos: [0, 0.3, 0], radii: [0.25, 0.2, 0.35]}
  - {name: head, shape: sphere, pos: [0, 0.5, 0.3], radius: 0.14}
  - {name: leg, shape: capsule, a: [0.12, 0.2, 0.15], b: [0.14, 0, 0.18], radius: 0.05}
  - {name: eye, shape: sphere, op: paint, color: '#101010', pos: [0.06, 0.55, 0.42], radius: 0.025}
`,
	}

	assemblyOpts := formspec.StructOptions{Name: opts.Name, Notes: assemblyNotes, Types: map[reflect.Type]*formspec.Type{
		reflect.TypeFor[TexPair](): formspec.AnyOf(formspec.Int(), formspec.Vec(formspec.Int(), 2)),
	}}
	aroot, aobjs, err := formspec.FromStruct(reflect.TypeFor[AssemblyDoc](), assemblyOpts)
	if err != nil {
		formatErr = err
		return
	}
	presets := ProcTexPresets()
	mat := aobjs["AssemblyMaterial"]
	if f, ok := mat.Field("preset"); ok {
		f.Type = formspec.Enum(presets...)
	}
	rig := aobjs["AssemblyAutoRig"]
	if f, ok := rig.Field("template"); ok {
		f.Type = formspec.Enum(autorig.Templates...)
	}
	if f, ok := rig.Field("orient"); ok {
		f.Type = formspec.Enum("world", "bone")
	}
	assemblyFormat = &formspec.Format{
		Name:  "assembly",
		Title: "kiln assembly: *.assembly.yaml, sculpt, CAD and model parts with procedural PBR materials merged into one .glb; build with kiln assemble <file> -o out.glb [-scene out.scene.yaml]",
		Notes: []string{
			"Axes: +Y up, lengths m, angles rad. Paths are relative to this file.",
			"Types: s string, b bool, i integer, n number, v3 [n,n,n]. ! required, =default, a|b choice. material also takes a preset name directly.",
			exprNote,
		},
		Root:  aroot,
		Exprs: true,
		Example: `version: 1
name: hero
materials:
  armor: {preset: painted-metal, color: '#3b5998', edgeWear: 0.6}
parts:
  - {id: body, sculpt: body.sculpt.yaml}
  - {id: helmet, cad: helmet.cad.yaml, attachTo: head, pos: [0, 0.1, 0], material: armor}
`,
	}
}

// The notes are written as one table; init moves the assembly format's into assemblyNotes so each FromStruct sees only notes of its own types.
func init() {
	for k, n := range sculptNotes {
		if strings.HasPrefix(k, "Assembly") {
			assemblyNotes[k] = n
			delete(sculptNotes, k)
		}
	}
}

var assemblyNotes = map[string]formspec.Note{}

// SculptFormat returns the description of the *.sculpt.yaml format, read from the Go types ParseSculpt decodes.
func SculptFormat() (*formspec.Format, error) {
	sculptOnce.Do(buildFormats)
	return sculptFormat, formatErr
}

// AssemblyFormat returns the description of the *.assembly.yaml format, read from the Go types ParseAssembly decodes.
func AssemblyFormat() (*formspec.Format, error) {
	sculptOnce.Do(buildFormats)
	return assemblyFormat, formatErr
}
