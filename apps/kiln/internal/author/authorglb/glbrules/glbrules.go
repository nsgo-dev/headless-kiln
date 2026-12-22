// Package glbrules holds the file formats of kiln surfacetype -types, kiln namelint -rules and kiln budgetfit -budget-file, which override authorglb's built-in surfaces, naming rules and platform budgets. It imports only formspec, so authoruv, which authorglb depends on, can describe them.
package glbrules

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Ways two touching surfaces combine their friction or restitution, as Unity and Unreal name them.
const (
	SurfaceCombineAverage  = "average"
	SurfaceCombineMin      = "min"
	SurfaceCombineMax      = "max"
	SurfaceCombineMultiply = "multiply"
)

// SurfaceCombines are the accepted combine modes.
var SurfaceCombines = []string{SurfaceCombineAverage, SurfaceCombineMin, SurfaceCombineMax, SurfaceCombineMultiply}

// SurfaceTypeFile is one surface's entry in a -types file: every field is optional and sets that field of the surface.
type SurfaceTypeFile struct {
	Friction        *float64 `yaml:"friction"`
	StaticFriction  *float64 `yaml:"staticFriction"`
	Restitution     *float64 `yaml:"restitution"`
	Density         *float64 `yaml:"density"`
	FrictionCombine *string  `yaml:"frictionCombine"`
	BounceCombine   *string  `yaml:"bounceCombine"`
	Keywords        []string `yaml:"keywords"`
}

// Asset kinds a naming rule set can name.
const (
	NameKindStaticMesh   = "staticMesh"
	NameKindSkeletalMesh = "skeletalMesh"
	NameKindSkeleton     = "skeleton"
	NameKindClip         = "clip"
	NameKindMaterial     = "material"
	NameKindTexture      = "texture"
)

// NameKinds lists the asset kinds in the order they are linted and reported.
var NameKinds = []string{NameKindStaticMesh, NameKindSkeletalMesh, NameKindSkeleton, NameKindClip, NameKindMaterial, NameKindTexture}

// Texture roles, how the materials sample an image; a texture suffix names one.
const (
	TextureRoleBaseColor         = "baseColor"
	TextureRoleNormal            = "normal"
	TextureRoleORM               = "orm"
	TextureRoleMetallicRoughness = "metallicRoughness"
	TextureRoleOcclusion         = "occlusion"
	TextureRoleEmissive          = "emissive"
)

// TextureRoles lists the texture roles.
var TextureRoles = []string{TextureRoleBaseColor, TextureRoleNormal, TextureRoleORM, TextureRoleMetallicRoughness, TextureRoleOcclusion, TextureRoleEmissive}

// NameCases are the cases a kind's name may be held to.
var NameCases = []string{"pascal", "snake", "any"}

// NameRulesFile is the -rules YAML: every field is optional and overrides the engine's rule set.
type NameRulesFile struct {
	MaxLength        *int                        `yaml:"maxLength"`
	InvalidChars     *string                     `yaml:"invalidChars"`
	NodeInvalidChars *string                     `yaml:"nodeInvalidChars"`
	Kinds            map[string]NameKindRuleFile `yaml:"kinds"`
	TextureSuffixes  map[string][]string         `yaml:"textureSuffixes"`
	Remove           []string                    `yaml:"remove"`
}

// NameKindRuleFile overrides how one asset kind is named.
type NameKindRuleFile struct {
	Prefixes      []string `yaml:"prefixes"`
	ExtraPrefixes []string `yaml:"extraPrefixes"`
	Case          *string  `yaml:"case"`
}

// BudgetLimits is one profile's entry in a -budget-file; a field left out keeps the profile's limit.
type BudgetLimits struct {
	MaxTriangles  *int     `yaml:"maxTriangles"`
	MaxDrawCalls  *int     `yaml:"maxDrawCalls"`
	MaxMaterials  *int     `yaml:"maxMaterials"`
	MaxBones      *int     `yaml:"maxBones"`
	MaxInfluences *int     `yaml:"maxInfluences"`
	MaxTextureDim *int     `yaml:"maxTextureDim"`
	MaxFileMB     *float64 `yaml:"maxFileMB"`
	MaxVRAMMB     *float64 `yaml:"maxVramMB"`
}

// ParseBudgetFile decodes a -budget-file strictly: limits by profile name, the names lower-cased.
func ParseBudgetFile(data []byte) (map[string]BudgetLimits, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var m map[string]BudgetLimits
	if err := dec.Decode(&m); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	out := make(map[string]BudgetLimits, len(m))
	for k, v := range m {
		out[strings.ToLower(strings.TrimSpace(k))] = v
	}
	return out, nil
}
