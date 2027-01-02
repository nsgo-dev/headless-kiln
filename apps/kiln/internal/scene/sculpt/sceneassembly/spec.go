package sceneassembly

import (
	"reflect"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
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
			case "EyeSpec":
				return "Eye"
			case "CutSpec":
				return "Cut"
			case "Spec":
				return "Feathers"
			case "HandSpec":
				return "Hand"
			case "BodySpec":
				return "Body"
			case "SculptTubeGather":
				return "Gather"
			}
			return strings.TrimPrefix(strings.TrimPrefix(n, "Sculpt"), "Assembly")
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[scenesculpt.SculptCurve]():       scenemarina.InternalSculptCurve,
			reflect.TypeFor[scenesculpt.SculptRepeatVec]():   formspec.AnyOf(v3, formspec.List(formspec.Tuple(formspec.Num(), v3))).Labeled("v3|[[t,v3]]"),
			reflect.TypeFor[scenesculpt.SculptRepeatColor](): formspec.AnyOf(formspec.Str(), formspec.List(formspec.Tuple(formspec.Num(), formspec.Str()))).Labeled("hex|[[t,hex]]"),
			reflect.TypeFor[scenesculpt.SculptRepeatAlong](): formspec.AnyOf(formspec.Str(), formspec.List(v3)).Labeled("s|[v3]"),
			reflect.TypeFor[scenesculpt.SculptSnap]():        formspec.AnyOf(formspec.Ref(scenemarina.SculptSnapObj), formspec.Bool()).Labeled("Snap|false"),
			reflect.TypeFor[scenesculpt.FurComb]():           formspec.AnyOf(formspec.Vec(formspec.Num(), 3), formspec.List(formspec.List(formspec.Vec(formspec.Num(), 3)))).Labeled("v3|[[v3]]"),
			reflect.TypeFor[scenesculpt.SculptFur]():         formspec.AnyOf(formspec.Num(), formspec.Bool(), formspec.Ref(scenemarina.SculptFurObj)).Labeled("m|bool|Fur"),
			reflect.TypeFor[scenesculpt.SculptCoat]():        formspec.AnyOf(formspec.Str(), formspec.Ref(scenemarina.SculptCoatObj)).Labeled("name|Coat"),
			reflect.TypeFor[scenesculpt.SculptKeys]():        formspec.List(formspec.Tuple(formspec.Num(), formspec.Str())).Labeled("[[t,s]]"),
			reflect.TypeFor[scenesculpt.SculptGradient]():    formspec.AnyOf(formspec.Ref(scenemarina.SculptGradientObj), formspec.List(formspec.Tuple(formspec.Num(), formspec.Str()))).Labeled("Gradient|[[t,hex]]"),
			reflect.TypeFor[scenesculpt.SculptLobes]():       formspec.AnyOf(formspec.Int(), formspec.Ref(scenemarina.SculptLobesObj)).Labeled("i|Lobes"),
			reflect.TypeFor[scenesculpt.SculptRibs]():        formspec.AnyOf(formspec.Str(), formspec.Ref(scenemarina.SculptRibsObj)).Labeled("on|Ribs"),
			reflect.TypeFor[scenesculpt.SculptJoints]():      formspec.AnyOf(formspec.Int(), formspec.Ref(scenemarina.SculptJointsObj)).Labeled("i|Joints"),
			reflect.TypeFor[scenesculpt.SculptFolds]():       formspec.AnyOf(formspec.Bool(), formspec.Int(), formspec.Ref(scenemarina.SculptFoldsObj)).Labeled("b|i|Folds"),
			reflect.TypeFor[scenesculpt.SculptHem]():         formspec.AnyOf(formspec.Bool(), formspec.Num(), formspec.Ref(scenemarina.SculptHemObj)).Labeled("b|m|Hem"),
			reflect.TypeFor[scenesculpt.SculptOrnament]():    formspec.AnyOf(formspec.Str(), formspec.Ref(scenemarina.SculptOrnamentObj)).Labeled("motif|Ornament"),
			reflect.TypeFor[[]float64]():                     formspec.List(formspec.Num()),
		},
		Notes: scenemarina.SculptNotes,
	}
	root, objs, err := formspec.FromStruct(reflect.TypeFor[scenesculpt.SculptDoc](), opts)
	if err != nil {
		scenemarina.FormatErr = err
		return
	}
	scenemarina.InternalSculptPrimitive = objs["SculptPrimitive"]
	scenemarina.InternalSculptPrimitive.Tag = "shape"
	scenemarina.InternalSculptPrimitive.Variants = []formspec.Variant{
		{Name: "sphere", Params: []formspec.Param{formspec.P("pos", ""), {Name: "radius", Required: true, Type: formspec.Num()}, formspec.P("lobes", "")}},
		{Name: "ellipsoid", Params: []formspec.Param{formspec.P("pos", ""), formspec.PReq("radii"), formspec.P("rot", ""), formspec.P("lobes", "")}},
		{Name: "capsule", Params: []formspec.Param{formspec.PReq("a"), formspec.PReq("b"), {Name: "radius", Required: true, Type: formspec.Num()}, formspec.P("radiusB", ""), formspec.P("rot", "")}},
		{Name: "box", Params: []formspec.Param{formspec.P("pos", ""), formspec.PReq("size"), formspec.P("round", "0"), formspec.P("rot", "")}},
		{Name: "torus", Params: []formspec.Param{formspec.P("pos", ""), {Name: "radius", Required: true, Type: formspec.Num()}, formspec.PReq("tubeRadius"), formspec.P("rot", "")}, Doc: "ring in XZ"},
		{Name: "tube", Params: []formspec.Param{formspec.PDoc("points", "or:"), formspec.PDoc("from", "or:"), formspec.PDoc("to", "or:"), formspec.P("dir", ""), formspec.P("length", ""), formspec.P("profile", ""), formspec.P("radius", ""), formspec.P("width", "0"), formspec.P("twist", "0"), formspec.P("bend", ""), {Name: "segments", Default: "8", Doc: "from only"}, formspec.P("up", ""), formspec.P("closed", "false"), formspec.P("section", "stadium"), formspec.P("edge", "0.2"), formspec.P("rot", ""), formspec.P("bones", ""), formspec.P("mirrorBones", ""), formspec.P("gather", ""), formspec.P("strands", ""), formspec.P("locks", ""), formspec.P("ribs", ""), formspec.P("joints", ""), formspec.P("lobes", ""), formspec.P("trim", "")}, Doc: "a profile fills keys left out"},
		{Name: "panel", Params: []formspec.Param{formspec.P("pos", ""), formspec.PDoc("outline", "or cover"), formspec.PReq("thickness"), formspec.P("wrap", ""), formspec.P("aspect", "1"), formspec.P("conform", ""), formspec.P("folds", ""), formspec.P("hem", ""), formspec.P("roll", "0"), formspec.P("trim", ""), formspec.P("rot", "")}},
		{Name: "band", Params: []formspec.Param{formspec.PReq("on"), formspec.P("pos", ""), formspec.P("rot", ""), formspec.PReq("width"), formspec.PReq("thickness"), formspec.P("around", ""), formspec.P("roll", "0"), formspec.P("ornament", ""), formspec.P("trim", "")}, Doc: "belt across on's +Y"},
		{Name: "beard", Params: []formspec.Param{formspec.PReq("on"), formspec.PReq("line"), formspec.PReq("tips"), formspec.PReq("thickness"), formspec.P("tufts", "12"), formspec.P("fullness", "3.2")}},
		{Name: "layer", Params: []formspec.Param{formspec.PReq("pos"), formspec.PReq("radii"), formspec.P("rot", ""), formspec.PReq("thickness"), formspec.P("ragged", "1"), formspec.P("on", "")}, Doc: "moss, snow, icing"},
		{Name: "eye", Params: []formspec.Param{formspec.PReq("pos"), {Name: "radius", Required: true, Type: formspec.Num(), Doc: "half height"}, {Name: "style", Default: "cartoon", Type: formspec.Enum(scenelay.EyeStyleNames...)}, formspec.P("eye", "")}, Doc: "both, on the face nearest pos; color: iris; op: paint: flat"},
		{Name: "garment", Params: []formspec.Param{{Name: "style", Default: "waistcoat", Type: formspec.Enum(scenelay.GarmentStyles...)}, formspec.P("cut", ""), formspec.P("folds", ""), formspec.P("hem", ""), formspec.P("on", ""), formspec.P("thickness", ""), formspec.P("roll", "0"), formspec.P("trim", "")}, Doc: "no pos"},
		{Name: "wing", Params: []formspec.Param{formspec.PDoc("pos", "shoulder"), formspec.PReq("length"), formspec.P("dir", ""), formspec.P("feathers", "")}},
		{Name: "fan", Params: []formspec.Param{formspec.PReq("pos"), formspec.PReq("length")}, Doc: "tail"},
		{Name: "plume", Params: []formspec.Param{formspec.P("points", ""), formspec.P("up", "")}, Doc: "crest"},
		{Name: "plumage", Params: []formspec.Param{formspec.PReq("on")}},
		{Name: "hand", Params: []formspec.Param{formspec.PReq("a"), formspec.PReq("b"), {Name: "style", Default: scenelay.HandStyles[0], Type: formspec.Enum(scenelay.HandStyles...)}, formspec.P("hand", "")}, Doc: "wrist to tips"},
		{Name: "body", Params: []formspec.Param{{Name: "style", Default: scenelay.BodyStyles[0], Type: formspec.Enum(scenelay.BodyStyles...)}, formspec.P("body", "")}, Doc: "a person, rigged"},
	}
	scenemarina.InternalSculptFormat = &formspec.Format{
		Name:  "sculpt",
		Title: "kiln sculpt: *.sculpt.yaml, blended SDF solids; kiln sculpt <file> -o out.glb",
		Notes: []string{
			"Axes: +Y up, +Z front, +X right; m, rad.",
			"Types: s str, b bool, i int, n num, v3 [n,n,n], hex '#rrggbb'. ! req, =def, a|b choice.",
			scenemarina.ExprNote,
			"Primitives fold in order; union, subtract, intersect blend by k, paint colours the nearest surface.",
		},
		Root:  root,
		Exprs: true,
		Example: `# nsgo.dev/kiln/docs/authoring/#sculpt-files
version: 1
resolution: 128
smoothness: 0.04
mirror: x
surface: scaly-hide
color: '#5f8a5a'
materials: [{name: horn, surface: horn}]
groups: [{name: fin, surface: separate}]
primitives:
  - {shape: ellipsoid, pos: [0, 0.3, 0], radii: [0.25, 0.2, 0.35], detail: [{type: fbm, amplitude: 0.006, scale: 0.12}]}
  - {shape: sphere, pos: [0, 0.5, 0.3], radius: 0.14}
  - {shape: eye, style: slit, color: '#eab325', pos: [0.07, 0.55, 0.4], radius: 0.035}
  - {shape: box, op: subtract, k: 0, sharp: true, pos: [0, .45, .43], size: [.14, .016, .06]}
  - {shape: tube, material: horn, k: .02, colorBlend: 0, from: [.06, .6, .27], to: [.11, .74, .2], radius: [[0, .03], [1, .01]]}
  - {group: fin, shape: tube, from: [.2, .36, 0], to: [.34, .4, -.1], radius: .006, width: .025}
`,
	}

	assemblyOpts := formspec.StructOptions{Name: opts.Name, Notes: scenemarina.AssemblyNotes, Types: map[reflect.Type]*formspec.Type{
		reflect.TypeFor[scenecore3.TexPair](): formspec.AnyOf(formspec.Int(), formspec.Vec(formspec.Int(), 2)),
	}}
	aroot, aobjs, err := formspec.FromStruct(reflect.TypeFor[AssemblyDoc](), assemblyOpts)
	if err != nil {
		scenemarina.FormatErr = err
		return
	}
	presets := sceneproctex.ProcTexPresets()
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
	if f, ok := rig.Field("rigid"); ok {
		f.Type = formspec.Enum(autorig.RigidModes...)
	}
	scenemarina.InternalAssemblyFormat = &formspec.Format{
		Name:  "assembly",
		Title: "kiln assembly: *.assembly.yaml, sculpt, CAD and model parts with procedural PBR materials merged into one .glb; build with kiln assemble <file> -o out.glb [-scene out.scene.yaml]",
		Notes: []string{
			"Axes: +Y up, lengths m, angles rad. Paths are relative to this file.",
			"Types: s string, b bool, i integer, n number, v3 [n,n,n]. ! required, =default, a|b choice. material also takes a preset name directly.",
			scenemarina.ExprNote,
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

// SculptFormat returns the description of the *.sculpt.yaml format, read from the Go types ParseSculpt decodes.
func SculptFormat() (*formspec.Format, error) {
	scenemarina.SculptOnce.Do(buildFormats)
	return scenemarina.InternalSculptFormat, scenemarina.FormatErr
}

// AssemblyFormat returns the description of the *.assembly.yaml format, read from the Go types ParseAssembly decodes.
func AssemblyFormat() (*formspec.Format, error) {
	scenemarina.SculptOnce.Do(buildFormats)
	return scenemarina.InternalAssemblyFormat, scenemarina.FormatErr
}
