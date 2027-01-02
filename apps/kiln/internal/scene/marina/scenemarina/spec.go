package scenemarina

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Enumerations the sculpt compiler checks values against, shared with the format description; TestSculptSpecEnums holds each to the switch that reads it.
var (
	SculptShapes           = []string{"sphere", "ellipsoid", "capsule", "box", "torus", "tube", "panel", "band", "beard", "eye", "garment"}
	SculptPrimOps          = []string{"union", "subtract", "intersect", "paint"}
	sculptGroupOps         = []string{"union", "subtract", "intersect"}
	SculptAxes             = []string{"x", "y", "z"}
	InternalSculptSurfaces = []string{"fused", "separate"}
	SculptShells           = []string{"group", "member"}
	SculptDetailTypes      = []string{"fbm", "ridged", "stripes", "voronoi", "cracks"}
	SculptDeformTypes      = []string{"twist", "bend", "taper", "wave"}
	SculptLayers           = []string{"mesh", "normal", "both"}
	SculptRegions          = []string{"sphere", "ellipsoid", "capsule", "box"}
	SculptEases            = []string{"linear", "in", "out", "inOut"}
	SculptAligns           = []string{"tangent", "none"}
	SculptSections         = []string{"stadium", "ellipse", "lens", "crescent"}
	SculptSnapModes        = []string{"onto", "outside", "inside"}
	SculptOrients          = []string{"world", "bone"}
)

var SculptSnapObj = &formspec.Object{Name: "Snap", Doc: "Moves pos/capsule a/tube points to gap from solid so far.", Fields: []formspec.Field{
	formspec.Key("gap", formspec.Num()).Def("0").In("m").Note("<0 sinks in"),
	formspec.Key("dir", formspec.Vec(formspec.Num(), 3)).Note("default: closest point"),
	formspec.Key("mode", formspec.Enum(SculptSnapModes...)).Def("onto"),
	formspec.Key("to", formspec.Str()).Note("group name"),
	formspec.Key("reach", formspec.Num()).In("m"),
	formspec.Key("align", formspec.Bool()).Def("false").Note("+Y (panel: +Z) out of the surface"),
}}

var SculptCoatObj = &formspec.Object{Name: "Coat", Fields: []formspec.Field{
	formspec.Key("name", formspec.Enum(scenelook.CoatNames()...)),
	formspec.Key("color", formspec.Str()).Note("needed without name"),
	formspec.Key("roughness", formspec.Num()),
	formspec.Key("metallic", formspec.Num()),
	formspec.Key("where", formspec.Enum(scenelook.Masks...)).Note("low, high: of detail"),
	formspec.Key("amount", formspec.Num()).Def("0.5").Note("0..1"),
	formspec.Key("reach", formspec.Num()).Def("aoRadius").Note("m; gap seen"),
	formspec.Key("film", formspec.Str()).Note("patina, rust"),
	formspec.Key("from", formspec.AnyOf(formspec.Str(), formspec.List(formspec.Str()))).Note("materials"),
}}

// SculptFurObj is a fur key's mapping.
var SculptFurObj = &formspec.Object{Name: "Fur", Doc: "Soft shells over the mesh.", Fields: []formspec.Field{
	formspec.Key("length", formspec.Num()).In("m").Def("3% of the model"),
	formspec.Key("density", formspec.Num()).In("strands/cm²"),
	formspec.Key("clump", formspec.Num()).Def("0.5").Note("0 plush..1 shaggy"),
	formspec.Key("colors", formspec.List(formspec.Str())).Note("[root,tip]; def the surface's"),
	formspec.Key("comb", formspec.Vec(formspec.Num(), 3)).Def("[0,-0.4,-0.7]"),
	formspec.Key("triangles", formspec.Int()).Def("60000"),
}}

// SculptGradientObj and SculptStopObj are a gradient's mapping and one of its stops.
var (
	SculptStopObj = &formspec.Object{Name: "Stop", Fields: []formspec.Field{
		formspec.Key("t", formspec.Num()),
		formspec.Key("color", formspec.Str()),
		formspec.Key("emissive", formspec.Str()).Note("light; def color"),
		formspec.Key("strength", formspec.Num()).Def("1"),
	}}
	SculptGradientObj = &formspec.Object{Name: "Gradient", Doc: "Over its wearer along axis, or from..to, or out from over radius.", Fields: []formspec.Field{
		formspec.Key("axis", formspec.Enum(scenesculpt.SculptGradientAxes...)).Def("y"),
		formspec.Key("from", formspec.Vec(formspec.Num(), 3)),
		formspec.Key("to", formspec.Vec(formspec.Num(), 3)),
		formspec.Key("radius", formspec.Num()),
		formspec.Key("stops", formspec.List(formspec.AnyOf(formspec.Tuple(formspec.Num(), formspec.Str()), formspec.Ref(SculptStopObj)).Labeled("[t,hex]|Stop"))),
		formspec.Key("edge", formspec.AnyOf(formspec.Str(), formspec.Ref(SculptEdgeObj)).Labeled("hex|Edge")).Note("at the lobes' edges"),
	}}
)

// The mappings of the keys that may also be written short: a gradient's edge as a colour, lobes and joints as a count, ribs as their body and an ornament as its motif.
var (
	SculptEdgeObj = &formspec.Object{Name: "Edge", Fields: []formspec.Field{
		formspec.Key("color", formspec.Str()),
		formspec.Key("emissive", formspec.Str()),
		formspec.Key("strength", formspec.Num()).Def("0.25"),
	}}
	SculptLobesObj = &formspec.Object{Name: "Lobes", Doc: "Panels round +Y or a tube.", Fields: []formspec.Field{
		formspec.Key("count", formspec.Int()).Note("2..128"),
		formspec.Key("depth", formspec.Num()).Note("m; <0 flutes, 0 flat"),
		formspec.Key("sharp", formspec.Num()).Def("0.85"),
		formspec.Key("phase", formspec.Num()).Def("0"),
	}}
	SculptRibsObj = &formspec.Object{Name: "Ribs", Doc: "A tube up each groove of on's lobes, or count.", Fields: []formspec.Field{
		formspec.Key("on", formspec.Str()),
		formspec.Key("count", formspec.Int()),
		formspec.Key("phase", formspec.Num()),
		formspec.Key("from", formspec.Num()).Def("0.04"),
		formspec.Key("to", formspec.Num()).Def("0.96"),
	}}
	SculptJointsObj = &formspec.Object{Name: "Joints", Doc: "Knots.", Fields: []formspec.Field{
		formspec.Key("count", formspec.Int()),
		formspec.Key("size", formspec.Num()).Note("0.2; ribs 0.45"),
		formspec.Key("width", formspec.Num()).In("m"),
	}}
	SculptOrnamentObj = &formspec.Object{Name: "Ornament", Doc: "Gold unless color or material.", Fields: []formspec.Field{
		formspec.Key("motif", formspec.Enum(scenesculpt.SculptMotifs...)),
		formspec.Key("count", formspec.Int()),
		formspec.Key("color", formspec.Str()),
		formspec.Key("material", formspec.Str()),
		formspec.Key("relief", formspec.Num()).In("m"),
		formspec.Key("lines", formspec.Bool()).Def("true"),
	}}
)

var SculptNotes = map[string]formspec.Note{
	"SculptDoc.version":            {Required: true, Doc: strconv.Itoa(scenesculpt.SculptVersion)},
	"SculptDoc.params":             {Type: formspec.Map(formspec.Expr())},
	"AssemblyDoc.params":           {Type: formspec.Map(formspec.Expr())},
	"AssemblyDoc.seed":             {Doc: "also sculpt parts'"},
	"SculptDoc.resolution":         {Default: "48", Doc: "longest side, 12..1024"},
	"SculptDoc.smoothness":         {Default: "0", Doc: "default k"},
	"SculptDoc.mirror":             {Enum: SculptAxes},
	"SculptDoc.color":              {Default: "'#dddad7'"},
	"SculptDoc.roughness":          {Default: "0.55"},
	"SculptDoc.metallic":           {Default: "0"},
	"SculptDoc.aoStrength":         {Default: "1"},
	"SculptDoc.aoDarken":           {Default: "0", Doc: "0..1"},
	"SculptDoc.curvatureRoughness": {Default: "0", Doc: "-1..1"},
	"SculptDoc.colorBlend":         {Doc: "default k"},
	"SculptDoc.surface":            {Doc: "to coats: as Material's"},
	"SculptDoc.fur":                {Doc: "plush; not on eyes, glossy or bare-named parts, separate groups"},
	"SculptDoc.frames":             {Doc: "parents first"},
	"SculptDoc.primitives":         {Required: true},
	"SculptDoc.detail":             {Doc: "<=4/owner"},
	"SculptDoc.deform":             {Doc: "<=8"},
	"SculptShape":                  {Doc: "A morph target."},
	"SculptShape.name":             {Required: true},
	"SculptShapeEdit":              {Doc: "Replaces set keys; move adds to pos/a/b/points."},

	"SculptMaterial":                {Doc: "Unset keys: the file's."},
	"SculptMaterial.name":           {Required: true},
	"SculptMaterial.surface":        {Enum: scenelook.Names(), Doc: "baked"},
	"SculptMaterial.surfaceScale":   {Default: "1"},
	"SculptMaterial.surfaceRelief":  {Default: "1"},
	"SculptMaterial.variation":      {Doc: "0..1, tint per primitive"},
	"SculptGlow":                    {Doc: "A lamp inside."},
	"SculptGlow.from":               {Doc: "def middle"},
	"SculptGlow.color":              {Required: true},
	"SculptGlow.strength":           {Default: "1"},
	"SculptBone.name":               {Required: true},
	"SculptBone.parent":             {Doc: "earlier bone"},
	"SculptBone.head":               {Unit: "m"},
	"SculptBone.tail":               {Unit: "m"},
	"SculptBone.mirror":             {Doc: "x.L adds x.R"},
	"SculptBone.orient":             {Enum: SculptOrients, Default: "world", Doc: "bone: +Y along, +Z front"},
	"SculptGroup":                   {Doc: "Members fold first; no nesting."},
	"SculptGroup.name":              {Required: true},
	"SculptGroup.op":                {Enum: sculptGroupOps, Default: "union"},
	"SculptGroup.k":                 {Doc: "default smoothness"},
	"SculptGroup.colorBlend":        {Unit: "m"},
	"SculptGroup.frame":             {Doc: "members' default"},
	"SculptGroup.surface":           {Enum: InternalSculptSurfaces, Default: "fused", Doc: "separate: own shells"},
	"SculptGroup.shells":            {Enum: SculptShells, Default: "group"},
	"SculptGroup.resolution":        {Doc: "each shell's bounds"},
	"SculptGroup.smooth":            {Default: "0"},
	"SculptGroup.blend":             {Doc: "fillet by k"},
	"SculptGroup.deform":            {Doc: "<=8"},
	"SculptFrame":                   {Doc: "parent·T(pos)·R(rot)·S(scale); or axes: x or lookAt, with up."},
	"SculptFrame.name":              {Required: true},
	"SculptFrame.parent":            {Doc: "earlier frame"},
	"SculptFrame.pos":               {Unit: "m"},
	"SculptFrame.rot":               {Unit: "rad"},
	"SculptFrame.scale":             {Default: "1"},
	"SculptFramePose":               {Doc: "Replaces keys it sets."},
	"SculptFramePose.rot":           {Unit: "rad"},
	"SculptPrimitive.name":          {Doc: "unique"},
	"SculptPrimitive.shape":         {Required: true},
	"SculptPrimitive.op":            {Enum: SculptPrimOps, Default: "union", Doc: "first must be union"},
	"SculptPrimitive.k":             {Doc: "blend radius; default smoothness"},
	"SculptPrimitive.colorBlend":    {Unit: "m"},
	"SculptPrimitive.pos":           {Doc: "centre"},
	"SculptPrimitive.radius":        {Doc: "tube from: also [[t,r]]"},
	"SculptPrimitive.radiusB":       {Doc: "capsule radius at b; 0 is radius"},
	"SculptPrimitive.tubeRadius":    {Doc: "torus minor"},
	"SculptPrimitive.radii":         {Doc: "ellipsoid half-axes"},
	"SculptPrimitive.size":          {Doc: "box full size"},
	"SculptPrimitive.round":         {Doc: "edge, beyond size"},
	"SculptPrimitive.a":             {Unit: "m"},
	"SculptPrimitive.b":             {Unit: "m"},
	"SculptPrimitive.mirror":        {Doc: "over the file's"},
	"SculptPrimitive.mirrorBones":   {Doc: "def bones' other side"},
	"SculptPrimitive.sharp":         {Doc: "crisp; with k: 0"},
	"SculptPrimitive.sharpWith":     {Doc: "earlier"},
	"SculptPrimitive.rot":           {Doc: "Rz·Ry·Rx"},
	"SculptPrimitive.up":            {Doc: "section up hint"},
	"SculptPrimitive.closed":        {Doc: "loop back to the first point"},
	"SculptPrimitive.from":          {Unit: "m"},
	"SculptPrimitive.to":            {Unit: "m"},
	"SculptPrimitive.dir":           {Doc: "with length"},
	"SculptPrimitive.length":        {Unit: "m"},
	"SculptPrimitive.bend":          {Doc: "tip offset"},
	"SculptPrimitive.segments":      {Default: "8", Doc: "from tubes, 3..64"},
	"SculptPrimitive.width":         {Doc: "ribbon half-width"},
	"SculptPrimitive.twist":         {Unit: "rad"},
	"SculptPrimitive.profile":       {Doc: "leaf|quill|horn|blade or profile"},
	"SculptPrimitive.section":       {Enum: SculptSections, Default: "stadium"},
	"SculptPrimitive.edge":          {Default: "0.2", Doc: "0..1 of radius"},
	"SculptTubePoint":               {Doc: "Swept disc; width: half-width."},
	"SculptTubePoint.pos":           {Required: true},
	"SculptTubePoint.radius":        {Unit: "m"},
	"SculptTubePoint.width":         {Default: "0"},
	"SculptTubePoint.twist":         {Default: "0"},
	"SculptTubePoint.snap":          {Doc: "false keeps point"},
	"SculptTubeProfile":             {Doc: "Curves over t 0..1; radius, width: of length."},
	"SculptTubeProfile.name":        {Required: true},
	"SculptTubeProfile.section":     {Enum: SculptSections},
	"SculptRepeat":                  {Doc: "Copy j gets t=ease(j/(count-1)) of offset, rot, scale, color."},
	"SculptRepeat.count":            {Doc: "2..256, or at"},
	"SculptRepeat.at":               {Doc: "[x,y,z,scale?] from the origin"},
	"SculptRepeat.offset":           {Unit: "m"},
	"SculptRepeat.rot":              {Unit: "rad"},
	"SculptRepeat.scale":            {Default: "1"},
	"SculptRepeat.pivot":            {Doc: "default centre"},
	"SculptRepeat.ease":             {Enum: SculptEases, Default: "linear"},
	"SculptRepeat.t":                {Default: "[0,1]", Doc: "along: arc-length range"},
	"SculptRepeat.align":            {Enum: SculptAligns, Default: "tangent", Doc: "along only"},
	"SculptRepeat.closed":           {Doc: "along: loop"},
	"SculptRepeatAlternate":         {Doc: "Every n-th copy."},
	"SculptRepeatAlternate.every":   {Default: "2"},
	"SculptRepeatAlternate.first":   {Default: "every-1"},
	"SculptRepeatAlternate.offset":  {Unit: "m"},
	"SculptRepeatAlternate.rot":     {Unit: "rad"},
	"SculptDetail":                  {Doc: "Surface offset amplitude·pattern(-1..1)."},
	"SculptDetail.type":             {Enum: SculptDetailTypes, Required: true},
	"SculptDetail.amplitude":        {Required: true, Doc: "<= scale/2"},
	"SculptDetail.scale":            {Doc: "wavelength; or frequency"},
	"SculptDetail.frequency":        {Doc: "1/m"},
	"SculptDetail.octaves":          {Doc: "1..6; 3 fbm/ridged, else 1"},
	"SculptDetail.lacunarity":       {Default: "2"},
	"SculptDetail.gain":             {Default: "0.5"},
	"SculptDetail.seed":             {Default: "0"},
	"SculptDetail.dir":              {Doc: "stripes: req"},
	"SculptDetail.ridge":            {Doc: "sharpen"},
	"SculptDetail.invert":           {Doc: "recess"},
	"SculptDetail.layer":            {Enum: SculptLayers, Default: "mesh", Doc: "normal: map only"},
	"SculptDetail.region":           {Doc: "mask, 1 inside"},
	"SculptDetail.falloff":          {Doc: "region edge; def scale"},
	"SculptDetail.stretch":          {Default: "4", Doc: "with flow, 1..16"},
	"SculptDeform.type":             {Enum: SculptDeformTypes, Required: true},
	"SculptDeform.axis":             {Enum: SculptAxes, Default: "y"},
	"SculptDeform.dir":              {Enum: SculptAxes},
	"SculptDeform.angle":            {Unit: "rad"},
	"SculptDeform.factor":           {Doc: ">0"},
	"SculptDeform.amplitude":        {Unit: "m"},
	"SculptDeform.frequency":        {Doc: "1/m"},
	"SculptDeform.phase":            {Unit: "rad", Default: "0"},
	"SculptFlow":                    {Doc: "One key."},
	"SculptFlow.tube":               {Doc: "follow tube centre; on a group, each of its tubes'"},
	"SculptRegion.shape":            {Enum: SculptRegions, Required: true},
	"SculptRegion.rot":              {Unit: "rad"},
	"AssemblyDoc.version":           {Required: true, Doc: "1"},
	"AssemblyDoc.materials":         {Doc: "procedural PBR materials"},
	"AssemblyDoc.palette":           {Doc: ".hex file every colour must be from"},
	"AssemblyMaterial.strip":        {Doc: "trim sheet strip to map faces onto; not with tileSize"},
	"AssemblyDoc.parts":             {Required: true, Doc: "in order"},
	"AssemblyDoc.motion":            {Doc: "or one without the list"},
	"Motion.name":                   {Default: "play"},
	"Motion.seconds":                {Default: "4"},
	"Motion.loop":                   {Default: "true"},
	"Motion.tracks":                 {Required: true},
	"MotionTrack":                   {Doc: "A way to move with an axis of the part, x or -x, about or along which it goes from pos."},
	"MotionTrack.part":              {Required: true, Doc: "id, or wheel_* for several"},
	"MotionTrack.spin":              {Doc: "on and on"},
	"MotionTrack.swing":             {Doc: "turns to and fro"},
	"MotionTrack.bob":               {Doc: "moves to and fro"},
	"MotionTrack.turn":              {Doc: "to an angle"},
	"MotionTrack.slide":             {Doc: "to a place"},
	"MotionTrack.turns":             {Default: "1", Doc: "of spin"},
	"MotionTrack.by":                {Doc: "degrees of swing and turn, m of bob and slide"},
	"MotionTrack.times":             {Default: "1", Doc: "to and fro in the clip"},
	"MotionTrack.phase":             {Doc: "0..1, or each: spread over the parts"},
	"MotionTrack.at":                {Unit: "s", Doc: "from, to"},
	"MotionTrack.ease":              {Default: "sine", Doc: "of turn and slide"},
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
	"AssemblyPart.hideMaterials":    {Doc: "model only: parts of the material names to drop"},
	"AssemblyPart.conformTo":        {Doc: "earlier part whose surface this one is pushed out of"},
	"AssemblyPart.conformOffset":    {Doc: ">=0 clearance; needs conformTo"},
	"AssemblyPart.transferSkinFrom": {Doc: "earlier rigged part to copy skin weights from; not with attachTo"},
	"AssemblyPart.referenceOnly":    {Doc: "use for conformTo/transferSkinFrom only, not exported"},
	"AssemblyPart.mergeByMaterial":  {Default: "true", Doc: "cad only: one mesh per material, dropping static sub-part nodes"},
	"AssemblyPart.params":           {Doc: "cad or sculpt: values for the file's params"},
	"AssemblyPart.build":            {Doc: "sculpt only: kiln sculpt flags"},
	"AssemblyPart.shapes":           {Doc: "morph targets added in the part's own space"},
	"AssemblyShape":                 {Doc: "preset, or name with regions."},
	"AssemblyShape.preset":          {Enum: scenecore1.FaceShapeSets, Doc: "procedural face shapes, approximate"},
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
	"SculptPrimitive.points":        {Doc: "tube control points, >= 2"},
	"SculptRepeat.color":            {Doc: "last copy's"},
	"SculptRepeat.along":            {Doc: "tube name or points"},
	"SculptTubeProfile.twist":       {Unit: "rad"},
	"SculptFlow.toward":             {Doc: "point"},
	"SculptDoc.bones":               {Doc: "parents first"},

	"SculptMaterial.alpha":            {Default: "1"},
	"SculptMaterial.emissiveStrength": {Default: "1"},
	"SculptPrimitive.thickness":       {Unit: "m"},
	"SculptPrimitive.on":              {Doc: "band, beard, eye: earlier part or group; garment: what wears it"},
	"SculptPrimitive.style":           {Enum: slices.Concat(scenelay.EyeStyleNames, scenelay.GarmentStyles)},
	"SculptPrimitive.cut":             {Doc: "garment: changes to the style"},
	"CutSpec":                         {Doc: "hem, top, waist: heights."},
	"CutSpec.neckline":                {Enum: scenelay.CutWords["neckline"]},
	"CutSpec.collar":                  {Enum: scenelay.CutWords["collar"]},
	"CutSpec.front":                   {Enum: scenelay.CutWords["front"]},
	"CutSpec.pockets":                 {Enum: scenelay.CutWords["pockets"]},
	"CutSpec.buttonStyle":             {Enum: scenelay.CutWords["buttonStyle"]},
	"CutSpec.back":                    {Doc: "motif"},
	"CutSpec.chest":                   {Doc: "motif"},
	"CutSpec.hemBand":                 {Doc: "motif"},
	"SculptPrimitive.eye":             {Doc: "changes to the style"},
	"EyeSpec.white":                   {Unit: "hex"},
	"EyeSpec.line":                    {Unit: "hex", Doc: "lid"},
	"EyeSpec.pupil":                   {Unit: "hex"},
	"EyeSpec.irisSize":                {Default: "1"},
	"EyeSpec.pupilSize":               {Default: "1"},
	"EyeSpec.lineWidth":               {Default: "1"},
	"EyeSpec.highlights":              {Default: "2"},
	"EyeSpec.aspect":                  {Doc: "w/h"},
	"EyeSpec.bulge":                   {Doc: "of radius"},
	"EyeSpec.look":                    {Doc: "-1..1, viewer's right, up"},
	"EyeSpec.tilt":                    {Unit: "rad", Doc: "outer corner up"},
	"EyeSpec.blink":                   {Doc: "morph target"},
	"SculptPrimitive.around":          {Unit: "rad", Doc: "open band, from +Z"},
	"SculptPrimitive.line":            {Doc: "ear to lip, one side"},
	"SculptPrimitive.tips":            {Doc: "where it ends"},
	"SculptPrimitive.tufts":           {Default: "12"},
	"SculptPrimitive.fullness":        {Default: "3.2", Doc: "1 cone..8"},
	"SculptTrim":                      {Doc: "Along edges."},
	"SculptStitch":                    {Doc: "{} suits the part."},
	"SculptStitch.length":             {Unit: "m"},
	"SculptStrands.guides":            {Required: true},
	"SculptStrands.count":             {Required: true, Doc: "2..256"},
	"SculptStrands.clump":             {Default: "0.6"},
	"SculptStrands.jitter":            {Unit: "m"},
	"SculptLocks.count":               {Required: true, Doc: "1..256"},
	"SculptLocks.length":              {Unit: "m"},
	"SculptLocks.lift":                {Unit: "m"},
	"SculptLocks.flare":               {Unit: "rad"},
	"SculptLocks.flick":               {Unit: "m"},
	"SculptPrimitive.cover":           {Doc: "plates or scales in rows"},
	"SculptCover.on":                  {Required: true},
	"SculptCover.along":               {Enum: scenesculpt.SculptCoverAxes, Default: "y"},
	"SculptCover.form":                {Enum: scenesculpt.SculptCoverForms, Default: "plate"},
	"SculptCover.size":                {Unit: "m"},
	"SculptCover.rows":                {Doc: "or size"},
	"SculptCover.overlap":             {Doc: "<0 gaps"},
	"SculptCover.lift":                {Unit: "rad"},
	"SculptCover.to":                  {Default: "1", Doc: "from, to: 0..1"},
	"SculptCover.around":              {Unit: "rad", Doc: "[from,to]"},
	"SculptCover.jitter":              {Doc: "0..1"},
}

// exprNote states where sculpt and assembly files take expressions.
var ExprNote = "n, i take expressions of seed, earlier params (-param, -seed), cad functions, rand(lo,hi) randint(lo,hi) jitter(x,d)."

// sculptCurve is a value along a tube: a number or [t, value] keys.
var InternalSculptCurve = formspec.AnyOf(formspec.Num(), formspec.List(formspec.Vec(formspec.Num(), 2))).Labeled("n|[[t,n]]")

var (
	SculptOnce              sync.Once
	InternalSculptFormat    *formspec.Format
	InternalAssemblyFormat  *formspec.Format
	FormatErr               error
	InternalSculptPrimitive *formspec.Object
)

// The notes are written as one table; init moves the assembly format's into assemblyNotes so each FromStruct sees only notes of its own types.
func init() {
	for k, n := range SculptNotes {
		if strings.HasPrefix(k, "Assembly") || strings.HasPrefix(k, "Motion") {
			AssemblyNotes[k] = n
			delete(SculptNotes, k)
		}
	}
}

var AssemblyNotes = map[string]formspec.Note{}
