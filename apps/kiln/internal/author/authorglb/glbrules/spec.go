package glbrules

import (
	"reflect"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// SurfaceTypeFormat describes the kiln surfacetype -types file, reflected from SurfaceTypeFile, for kiln spec surfacetype.
func SurfaceTypeFormat() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[SurfaceTypeFile](), formspec.StructOptions{
		Name: func(string) string { return "Surface" },
		Notes: map[string]formspec.Note{
			"SurfaceTypeFile.friction":        {Doc: ">= 0, dynamic (sliding) Coulomb coefficient"},
			"SurfaceTypeFile.staticFriction":  {Doc: ">= 0, holds a resting body"},
			"SurfaceTypeFile.restitution":     {Doc: "bounce, 0 stops dead .. 1"},
			"SurfaceTypeFile.density":         {Unit: "kg/m3", Doc: "> 0; kiln physprop weighs the surface's triangles by it"},
			"SurfaceTypeFile.frictionCombine": {Enum: SurfaceCombines, Doc: "how two touching surfaces combine it"},
			"SurfaceTypeFile.bounceCombine":   {Enum: SurfaceCombines},
			"SurfaceTypeFile.keywords":        {Doc: "material name words -auto reads as the surface, added to its own"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "surfacetype",
		Title: "kiln surfacetype: *.surfacetype.yaml, physical surfaces changed or added to the built-in set; tag a model with kiln surfacetype <model.glb> -types <file> -auto -o out.glb",
		Notes: []string{
			"Types: s string, n number, [t] list. Every key is optional.",
			"Surface names are lower case letters, digits and underscores, starting with a letter. A built-in surface keeps the keys left out; a new one starts from default's values, with average combines.",
		},
		Root:    root,
		Map:     true,
		Example: surfaceTypeExample,
	}, nil
}

const surfaceTypeExample = `ice:
  friction: 0.02
mud:
  friction: 0.8
  staticFriction: 0.9
  restitution: 0
  density: 1700
  bounceCombine: min
  keywords: [mud, bog, swamp]
`

// NameLintFormat describes the kiln namelint -rules file, reflected from NameRulesFile, for kiln spec namelint.
func NameLintFormat() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[NameRulesFile](), formspec.StructOptions{
		Name: func(n string) string {
			return map[string]string{"NameRulesFile": "File", "NameKindRuleFile": "Kind"}[n]
		},
		Notes: map[string]formspec.Note{
			"NameRulesFile.maxLength":        {Doc: "asset name length cap; 0 removes it"},
			"NameRulesFile.invalidChars":     {Doc: "characters an asset name may not hold"},
			"NameRulesFile.nodeInvalidChars": {Doc: "characters a node name may not hold"},
			"NameRulesFile.kinds":            {Doc: "by kind: " + strings.Join(NameKinds, ", ") + "; a kind the engine leaves unchecked is added"},
			"NameRulesFile.textureSuffixes":  {Doc: "by role, replacing its suffixes, the first the one -fix writes: " + strings.Join(TextureRoles, ", ")},
			"NameRulesFile.remove":           {Doc: "kinds to stop checking"},
			"NameKindRuleFile.prefixes":      {Doc: "replace the accepted prefixes, the first the one -fix writes; -fix strips the replaced ones"},
			"NameKindRuleFile.extraPrefixes": {Doc: "appended to the accepted prefixes"},
			"NameKindRuleFile.case":          {Enum: NameCases, Doc: "of the name between prefix and texture suffix; default the engine's, any for an added kind"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "namelint",
		Title: "kiln namelint: *.namelint.yaml, overrides of an engine's asset naming rules; lint with kiln namelint <model.glb> -engine <engine> -rules <file>, and -fix -o to rename",
		Notes: []string{
			"Types: s string, i integer, [t] list, {name:t} mapping. Every key is optional and overrides the -engine rule set's.",
		},
		Root:    root,
		Example: nameLintExample,
	}, nil
}

const nameLintExample = `maxLength: 48
kinds:
  staticMesh: {prefixes: [SM_], extraPrefixes: [S_]}
  material: {case: pascal}
textureSuffixes:
  baseColor: [_BaseColor, _D]
remove: [skeleton]
`

// BudgetFitFormat describes the kiln budgetfit -budget-file, reflected from BudgetLimits, for kiln spec budgetfit.
func BudgetFitFormat() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[BudgetLimits](), formspec.StructOptions{
		Name: func(string) string { return "Limits" },
		Notes: map[string]formspec.Note{
			"BudgetLimits.maxBones":      {Doc: "joints per skin"},
			"BudgetLimits.maxInfluences": {Doc: "joints per vertex"},
			"BudgetLimits.maxTextureDim": {Doc: "largest image side, pixels"},
			"BudgetLimits.maxFileMB":     {Unit: "MiB"},
			"BudgetLimits.maxVramMB":     {Unit: "MiB", Doc: "estimated GPU memory"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "budgetfit",
		Title: "kiln budgetfit: *.budgetfit.yaml, platform budgets a model is reduced to fit; fit with kiln budgetfit <model.glb> -profile <names> -budget-file <file> -out-dir <dir>",
		Notes: []string{
			"Types: i integer, n number. Every key is optional, >= 0, and 0 leaves the metric unchecked.",
			"Profile names ignore case. The name of a platform profile kiln budgetfit -profile lists overrides that profile's limits with those given; any other name defines a profile checking only those given.",
		},
		Root:    root,
		Map:     true,
		Example: budgetFitExample,
	}, nil
}

const budgetFitExample = `mobile:
  maxTriangles: 30000
  maxTextureDim: 1024
handheld:
  maxTriangles: 60000
  maxMaterials: 4
  maxFileMB: 12
`
