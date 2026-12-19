package authorglb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"go.yaml.in/yaml/v3"
)

// NameLintEngines are the naming rule sets LintGLBNames ships.
var NameLintEngines = []string{"unreal", "unity", "godot", "nsgo"}

// Asset kinds a naming rule set can name.
const (
	NameKindStaticMesh   = "staticMesh"
	NameKindSkeletalMesh = "skeletalMesh"
	NameKindSkeleton     = "skeleton"
	NameKindClip         = "clip"
	NameKindMaterial     = "material"
	NameKindTexture      = "texture"
)

// nameKinds lists the asset kinds in the order they are linted and reported.
var nameKinds = []string{NameKindStaticMesh, NameKindSkeletalMesh, NameKindSkeleton, NameKindClip, NameKindMaterial, NameKindTexture}

// Texture roles, how the materials sample an image; a texture suffix names one.
const (
	TextureRoleBaseColor         = "baseColor"
	TextureRoleNormal            = "normal"
	TextureRoleORM               = "orm"
	TextureRoleMetallicRoughness = "metallicRoughness"
	TextureRoleOcclusion         = "occlusion"
	TextureRoleEmissive          = "emissive"
)

var textureRoles = []string{TextureRoleBaseColor, TextureRoleNormal, TextureRoleORM, TextureRoleMetallicRoughness, TextureRoleOcclusion, TextureRoleEmissive}

// srgbTextureRole reports whether a role holds colour, sampled through the sRGB transfer function; the others hold linear data.
func srgbTextureRole(role string) bool {
	return role == TextureRoleBaseColor || role == TextureRoleEmissive
}

// NameKindRule is how one asset kind is named.
type NameKindRule struct {
	// Prefixes are the accepted prefixes, the first the one -fix writes; none means the kind takes no prefix.
	Prefixes []string `json:"prefixes,omitempty"`
	// Case is pascal, snake or any, for the name between prefix and texture suffix.
	Case string `json:"case,omitempty"`
}

// NameRules is a naming rule set: LintGLBNames checks only the asset kinds it lists.
type NameRules struct {
	Engine string                  `json:"engine"`
	Kinds  map[string]NameKindRule `json:"kinds"`
	// TextureSuffixes maps a texture role to its accepted suffixes, the first the one -fix writes.
	TextureSuffixes map[string][]string `json:"textureSuffixes,omitempty"`
	// InvalidChars are the characters an asset name may not hold; MaxLength (0: none) caps its length.
	InvalidChars string `json:"invalidChars,omitempty"`
	MaxLength    int    `json:"maxLength,omitempty"`
	// NodeInvalidChars are the characters a node name may not hold.
	NodeInvalidChars string `json:"nodeInvalidChars,omitempty"`
	// NodePaths requires node names a cutscene track can address by path: named, unique, without '/' and not starting with '#'.
	NodePaths bool `json:"nodePaths,omitempty"`
	// UniqueBones requires the joints of the file's skins to have distinct names.
	UniqueBones bool `json:"uniqueBones,omitempty"`
	// Replaced are prefixes a rules file took away from a kind, which -fix still strips from a name before giving it the new one.
	Replaced []string `json:"replaced,omitempty"`
}

// unrealInvalidChars is INVALID_OBJECTNAME_CHARACTERS from Unreal Engine's Core/Public/UObject/NameTypes.h, the characters an asset (object) name may not hold.
const unrealInvalidChars = "\"' ,/.:|&!~\n\r\t@#(){}[]=;^%$`"

// fileNameInvalidChars are the characters Windows forbids in file names, which Unity and Godot assets are saved as.
const fileNameInvalidChars = "/\\:*?\"<>|\n\r\t"

// defaultNameMaxLength is Kiln's own cap on asset names, not an engine limit: it keeps engine content paths well inside Windows' 260-character path limit.
const defaultNameMaxLength = 64

// NameRulesFor returns the built-in rule set of engine.
//
// unreal follows Epic's "Recommended Asset Naming Conventions" (https://dev.epicgames.com/documentation/en-us/unreal-engine/recommended-asset-naming-conventions-in-unreal-engine-projects): SM_ static mesh, SK_ skeletal mesh, SKEL_ skeleton, AS_ animation sequence, M_ material, MI_ material instance and T_ texture, with A_ also accepted for clips as many projects write it. Epic's page names no texture suffixes; the _D, _N, _ORM, _R, _M, _AO and _E it checks are the common community convention that page's [AssetTypePrefix]_[AssetName]_[Descriptor] pattern leaves room for.
//
// unity is a common convention rather than an engine rule, since Unity prescribes none: PascalCase names without type prefixes and _Albedo, _Normal, _ORM, _Occlusion and _Emission texture suffixes.
//
// godot is snake_case names, as Godot's project organization guide asks of files, with _albedo, _normal, _orm, _ao and _emission texture suffixes after StandardMaterial3D's slots, and node names free of the characters a NodePath reserves.
//
// nsgo is minimal, since NSGo Game's documentation recommends no asset naming: clips need distinct names, and node names must be ones a cutscene track can address by path.
func NameRulesFor(engine string) (NameRules, error) {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "unreal":
		return NameRules{
			Engine: "unreal",
			Kinds: map[string]NameKindRule{
				NameKindStaticMesh:   {Prefixes: []string{"SM_"}, Case: "any"},
				NameKindSkeletalMesh: {Prefixes: []string{"SK_"}, Case: "any"},
				NameKindSkeleton:     {Prefixes: []string{"SKEL_"}, Case: "any"},
				NameKindClip:         {Prefixes: []string{"AS_", "A_"}, Case: "any"},
				NameKindMaterial:     {Prefixes: []string{"M_", "MI_"}, Case: "any"},
				NameKindTexture:      {Prefixes: []string{"T_"}, Case: "any"},
			},
			TextureSuffixes: map[string][]string{
				TextureRoleBaseColor:         {"_D", "_BC"},
				TextureRoleNormal:            {"_N"},
				TextureRoleORM:               {"_ORM"},
				TextureRoleMetallicRoughness: {"_ORM", "_MR", "_R", "_M"},
				TextureRoleOcclusion:         {"_AO", "_ORM"},
				TextureRoleEmissive:          {"_E"},
			},
			InvalidChars: unrealInvalidChars,
			MaxLength:    defaultNameMaxLength,
			UniqueBones:  true,
		}, nil
	case "unity":
		pascal := NameKindRule{Case: "pascal"}
		return NameRules{
			Engine: "unity",
			Kinds: map[string]NameKindRule{
				NameKindStaticMesh: pascal, NameKindSkeletalMesh: pascal, NameKindSkeleton: pascal,
				NameKindClip: pascal, NameKindMaterial: pascal, NameKindTexture: pascal,
			},
			TextureSuffixes: map[string][]string{
				TextureRoleBaseColor:         {"_Albedo", "_BaseMap", "_BaseColor"},
				TextureRoleNormal:            {"_Normal"},
				TextureRoleORM:               {"_ORM", "_MaskMap"},
				TextureRoleMetallicRoughness: {"_ORM", "_MaskMap", "_Metallic"},
				TextureRoleOcclusion:         {"_Occlusion", "_ORM", "_MaskMap"},
				TextureRoleEmissive:          {"_Emission"},
			},
			InvalidChars: fileNameInvalidChars,
			MaxLength:    defaultNameMaxLength,
			UniqueBones:  true,
		}, nil
	case "godot":
		snake := NameKindRule{Case: "snake"}
		return NameRules{
			Engine: "godot",
			Kinds: map[string]NameKindRule{
				NameKindStaticMesh: snake, NameKindSkeletalMesh: snake, NameKindSkeleton: snake,
				NameKindClip: snake, NameKindMaterial: snake, NameKindTexture: snake,
			},
			TextureSuffixes: map[string][]string{
				TextureRoleBaseColor:         {"_albedo", "_basecolor"},
				TextureRoleNormal:            {"_normal"},
				TextureRoleORM:               {"_orm"},
				TextureRoleMetallicRoughness: {"_orm", "_roughness", "_metallic"},
				TextureRoleOcclusion:         {"_ao", "_orm"},
				TextureRoleEmissive:          {"_emission"},
			},
			InvalidChars:     fileNameInvalidChars,
			MaxLength:        defaultNameMaxLength,
			NodeInvalidChars: "/:@%\"",
			UniqueBones:      true,
		}, nil
	case "nsgo":
		return NameRules{
			Engine:    "nsgo",
			Kinds:     map[string]NameKindRule{NameKindClip: {Case: "any"}},
			NodePaths: true,
		}, nil
	}
	return NameRules{}, fmt.Errorf("engine %q is not one of %s", engine, strings.Join(NameLintEngines, ", "))
}

// nameRulesFile is the -rules YAML: every field is optional and overrides the engine's rule set.
type nameRulesFile struct {
	MaxLength        *int                        `yaml:"maxLength"`
	InvalidChars     *string                     `yaml:"invalidChars"`
	NodeInvalidChars *string                     `yaml:"nodeInvalidChars"`
	Kinds            map[string]nameKindRuleFile `yaml:"kinds"`
	TextureSuffixes  map[string][]string         `yaml:"textureSuffixes"`
	Remove           []string                    `yaml:"remove"`
}

type nameKindRuleFile struct {
	Prefixes      []string `yaml:"prefixes"`
	ExtraPrefixes []string `yaml:"extraPrefixes"`
	Case          *string  `yaml:"case"`
}

// ApplyNameRulesYAML returns base with the overrides of a -rules YAML document: maxLength, invalidChars and nodeInvalidChars replace the engine's; kinds.<kind>.prefixes and case replace that kind's (adding the kind when the engine checks none), extraPrefixes append accepted prefixes; textureSuffixes.<role> replaces that role's suffixes; remove lists kinds to stop checking.
func ApplyNameRulesYAML(base NameRules, data []byte) (NameRules, error) {
	var f nameRulesFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return base, fmt.Errorf("rules: %w", err)
	}
	out := base
	out.Replaced = slices.Clone(base.Replaced)
	out.Kinds = map[string]NameKindRule{}
	for k, v := range base.Kinds {
		out.Kinds[k] = NameKindRule{Prefixes: slices.Clone(v.Prefixes), Case: v.Case}
	}
	out.TextureSuffixes = map[string][]string{}
	for k, v := range base.TextureSuffixes {
		out.TextureSuffixes[k] = slices.Clone(v)
	}
	if f.MaxLength != nil {
		if *f.MaxLength < 0 {
			return base, fmt.Errorf("rules: maxLength must not be negative, got %d", *f.MaxLength)
		}
		out.MaxLength = *f.MaxLength
	}
	if f.InvalidChars != nil {
		out.InvalidChars = *f.InvalidChars
	}
	if f.NodeInvalidChars != nil {
		out.NodeInvalidChars = *f.NodeInvalidChars
	}
	for _, kind := range SortedKeys(f.Kinds) {
		if !slices.Contains(nameKinds, kind) {
			return base, fmt.Errorf("rules: unknown kind %q, want one of %s", kind, strings.Join(nameKinds, ", "))
		}
		v := f.Kinds[kind]
		r, ok := out.Kinds[kind]
		if !ok {
			r.Case = "any"
		}
		if v.Prefixes != nil {
			for _, p := range r.Prefixes {
				if !slices.Contains(v.Prefixes, p) && !slices.Contains(out.Replaced, p) {
					out.Replaced = append(out.Replaced, p)
				}
			}
			r.Prefixes = slices.Clone(v.Prefixes)
		}
		for _, p := range v.ExtraPrefixes {
			if !slices.Contains(r.Prefixes, p) {
				r.Prefixes = append(r.Prefixes, p)
			}
		}
		if v.Case != nil {
			switch *v.Case {
			case "pascal", "snake", "any":
				r.Case = *v.Case
			default:
				return base, fmt.Errorf("rules: kinds.%s.case must be pascal, snake or any, got %q", kind, *v.Case)
			}
		}
		out.Kinds[kind] = r
	}
	for _, role := range SortedKeys(f.TextureSuffixes) {
		if !slices.Contains(textureRoles, role) {
			return base, fmt.Errorf("rules: unknown texture role %q, want one of %s", role, strings.Join(textureRoles, ", "))
		}
		out.TextureSuffixes[role] = slices.Clone(f.TextureSuffixes[role])
	}
	for _, kind := range f.Remove {
		if !slices.Contains(nameKinds, kind) {
			return base, fmt.Errorf("rules: unknown kind %q in remove, want one of %s", kind, strings.Join(nameKinds, ", "))
		}
		delete(out.Kinds, kind)
	}
	return out, nil
}

func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// NameRename is one name FixGLBNames changed.
type NameRename struct {
	// Kind is an asset kind, node or bone.
	Kind string `json:"kind"`
	// Field is the glTF JSON path of the name or image uri, such as materials[0].name.
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`

	array string
	index int
}

// nameEntry is one named glTF object.
type nameEntry struct {
	kind  string
	array string
	index int
	name  string
	// fallback names an unnamed object: a mesh after its node, an image after its texture or file.
	fallback string
	role     string
	srgb     bool
}

func (e nameEntry) field() string { return fmt.Sprintf("%s[%d].name", e.array, e.index) }

// nameDoc is a GLB's JSON arrays that hold names.
type nameDoc struct {
	g      *authorcrowd.GlbSocketDoc
	arrays map[string][]map[string]json.RawMessage
}

var nameArrays = []string{"meshes", "skins", "animations", "materials", "images", "textures", "nodes"}

func decodeNameDoc(glb []byte) (*nameDoc, error) {
	g, err := authorcrowd.DecodeGLBSocketDoc(glb)
	if err != nil {
		return nil, err
	}
	d := &nameDoc{g: g, arrays: map[string][]map[string]json.RawMessage{}}
	for _, key := range nameArrays {
		arr, err := GtexParseObjectArray(g.Doc, key)
		if err != nil {
			return nil, fmt.Errorf("parse GLB %s: %w", key, err)
		}
		d.arrays[key] = arr
	}
	return d, nil
}

func RawString(obj map[string]json.RawMessage, key string) string {
	var s string
	if raw, ok := obj[key]; ok {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

// entries lists the file's named assets by kind, in index order.
func (d *nameDoc) entries() map[string][]nameEntry {
	out := map[string][]nameEntry{}
	nodes := d.g.Nodes
	skinned := map[int]bool{}
	meshNode := map[int]string{}
	for _, n := range nodes {
		if n.Mesh == nil {
			continue
		}
		if n.Skin != nil {
			skinned[*n.Mesh] = true
		}
		if _, ok := meshNode[*n.Mesh]; !ok && n.Name != "" {
			meshNode[*n.Mesh] = n.Name
		}
	}
	for i, m := range d.arrays["meshes"] {
		kind := NameKindStaticMesh
		if skinned[i] {
			kind = NameKindSkeletalMesh
		}
		fb := meshNode[i]
		if fb == "" {
			fb = fmt.Sprintf("Mesh%d", i)
		}
		out[kind] = append(out[kind], nameEntry{kind: kind, array: "meshes", index: i, name: RawString(m, "name"), fallback: fb})
	}
	for i, s := range d.arrays["skins"] {
		out[NameKindSkeleton] = append(out[NameKindSkeleton], nameEntry{kind: NameKindSkeleton, array: "skins", index: i, name: RawString(s, "name"), fallback: fmt.Sprintf("Skeleton%d", i)})
	}
	for i, a := range d.arrays["animations"] {
		out[NameKindClip] = append(out[NameKindClip], nameEntry{kind: NameKindClip, array: "animations", index: i, name: RawString(a, "name"), fallback: fmt.Sprintf("Clip%d", i)})
	}
	for i, m := range d.arrays["materials"] {
		out[NameKindMaterial] = append(out[NameKindMaterial], nameEntry{kind: NameKindMaterial, array: "materials", index: i, name: RawString(m, "name"), fallback: fmt.Sprintf("Material%d", i)})
	}
	images := d.arrays["images"]
	texNames := gtexCollectTextureNames(d.g.Doc, len(images))
	usages := gtexCollectImageUsages(d.g.Doc, len(images))
	srgb := scenecore6.GLBImageSRGB(d.g.Doc, len(images))
	for i, img := range images {
		e := nameEntry{kind: NameKindTexture, array: "images", index: i, name: RawString(img, "name"), srgb: srgb[i], role: textureRoleOf(usages[i])}
		e.fallback = texNames[i]
		if uri := RawString(img, "uri"); e.fallback == "" && uri != "" && !strings.HasPrefix(uri, "data:") {
			e.fallback = strings.TrimSuffix(path.Base(uri), path.Ext(uri))
		}
		if e.name == "" && e.fallback != "" {
			// An unnamed image goes by its texture's or file's name, which is what importers call it.
			e.name = e.fallback
		}
		if e.fallback == "" {
			e.fallback = fmt.Sprintf("Texture%d", i)
		}
		out[NameKindTexture] = append(out[NameKindTexture], e)
	}
	return out
}

// textureRoleOf names the role of an image from the material slots that sample it (gtexCollectImageUsages); "" when no slot samples it or its slots disagree.
func textureRoleOf(usages []string) string {
	slots := map[string]bool{}
	for _, u := range usages {
		if s := gtexSlotHint(u); s != "" {
			slots[s] = true
		}
	}
	switch {
	case len(slots) == 1 && slots["basecolor"]:
		return TextureRoleBaseColor
	case len(slots) == 1 && slots["normal"]:
		return TextureRoleNormal
	case len(slots) == 1 && slots["emissive"]:
		return TextureRoleEmissive
	case len(slots) == 1 && slots["occlusion"]:
		return TextureRoleOcclusion
	case len(slots) == 1 && slots["metallic_roughness"]:
		return TextureRoleMetallicRoughness
	case len(slots) == 2 && slots["metallic_roughness"] && slots["occlusion"]:
		return TextureRoleORM
	}
	return ""
}

var (
	pascalName = regexp.MustCompile(`^[A-Z0-9][A-Za-z0-9]*(_[A-Z0-9][A-Za-z0-9]*)*$`)
	snakeName  = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)
)

// matchPrefix returns the prefix of prefixes name starts with, longest first.
func matchPrefix(name string, prefixes []string) string {
	best := ""
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) && len(p) > len(best) {
			best = p
		}
	}
	return best
}

// matchSuffix returns the suffix of suffixes name ends with, case-insensitively and longest first.
func matchSuffix(name string, suffixes []string) string {
	best := ""
	l := strings.ToLower(name)
	for _, s := range suffixes {
		if len(s) < len(name) && strings.HasSuffix(l, strings.ToLower(s)) && len(s) > len(best) {
			best = name[len(name)-len(s):]
		}
	}
	return best
}

// allSuffixes lists every texture suffix of r.
func (r NameRules) allSuffixes() []string {
	var all []string
	for _, role := range textureRoles {
		for _, s := range r.TextureSuffixes[role] {
			if !slices.Contains(all, s) {
				all = append(all, s)
			}
		}
	}
	return all
}

// suffixColorSpace reports whether suffix names a colour (sRGB) map, a data (linear) map, or both, by the roles that accept it.
func (r NameRules) suffixColorSpace(suffix string) (srgb, linear bool) {
	for _, role := range textureRoles {
		for _, s := range r.TextureSuffixes[role] {
			if strings.EqualFold(s, suffix) {
				if srgbTextureRole(role) {
					srgb = true
				} else {
					linear = true
				}
			}
		}
	}
	return srgb, linear
}

// allPrefixes lists every prefix of r, so -fix can strip another kind's prefix, such as SM_ from a skinned mesh, and the prefixes a rules file replaced.
func (r NameRules) allPrefixes() []string {
	var all []string
	for _, kind := range nameKinds {
		for _, p := range r.Kinds[kind].Prefixes {
			if !slices.Contains(all, p) {
				all = append(all, p)
			}
		}
	}
	for _, p := range r.Replaced {
		if !slices.Contains(all, p) {
			all = append(all, p)
		}
	}
	return all
}

// nameLint is the findings for one GLB and the renames that fix them.
type nameLint struct {
	file    string
	diags   []diag.Diagnostic
	renames []NameRename
	// textures maps an image index to its new name, for the texture and uri renames that follow it.
	textures map[int]string
}

func (l *nameLint) Add(sev, code, field, object, msg, fix string) {
	l.diags = append(l.diags, diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageLint, File: l.file, Field: field, Object: object, Message: msg, Fix: fix})
}

// lintNames checks d's names against r and plans the renames that fix them.
func lintNames(d *nameDoc, r NameRules, file string) *nameLint {
	l := &nameLint{file: file, textures: map[int]string{}}
	entries := d.entries()
	suffixes := r.allSuffixes()
	prefixes := r.allPrefixes()
	for _, kind := range nameKinds {
		rule, ok := r.Kinds[kind]
		if !ok {
			continue
		}
		flagged := map[int]bool{}
		seen := map[string]bool{}
		es := entries[kind]
		for k, e := range es {
			name := e.name
			bad := false
			if name == "" {
				if len(rule.Prefixes) > 0 || (rule.Case != "" && rule.Case != "any") {
					l.Add(diag.Warning, diag.CodeNameMissing, e.field(), "", fmt.Sprintf("%s %d has no name, so the engine names it for you", kind, e.index), "name it, or let kiln namelint -fix name it after "+e.fallback)
					flagged[k] = true
				}
				continue
			}
			if i := strings.IndexAny(name, r.InvalidChars); r.InvalidChars != "" && i >= 0 {
				l.Add(diag.Error, diag.CodeNameInvalidChar, e.field(), name, fmt.Sprintf("%s name %q holds %q, which %s does not allow in an asset name", kind, name, name[i:i+1], r.Engine), "")
				bad = true
			}
			if r.MaxLength > 0 && len(name) > r.MaxLength {
				l.Add(diag.Error, diag.CodeNameTooLong, e.field(), name, fmt.Sprintf("%s name %q is %d characters, over the %d allowed", kind, name, len(name), r.MaxLength), "")
				bad = true
			}
			key := strings.ToLower(name)
			if seen[key] {
				l.Add(diag.Error, diag.CodeNameDuplicate, e.field(), name, fmt.Sprintf("%s name %q is used by an earlier %s too (names compare without case), so the imported assets collide", kind, name, kind), "")
				bad = true
			}
			seen[key] = true
			base := name
			if len(rule.Prefixes) > 0 {
				if p := matchPrefix(name, rule.Prefixes); p != "" {
					base = name[len(p):]
				} else {
					msg := fmt.Sprintf("%s %q lacks the %s prefix", kind, name, strings.Join(rule.Prefixes, " or "))
					if other := matchPrefix(name, prefixes); other != "" {
						msg = fmt.Sprintf("%s %q has the prefix %s of another kind; a %s takes %s", kind, name, other, kind, strings.Join(rule.Prefixes, " or "))
						base = name[len(other):]
					}
					l.Add(diag.Warning, diag.CodeNamePrefix, e.field(), name, msg, "")
					bad = true
				}
			}
			if kind == NameKindTexture && e.role != "" && len(r.TextureSuffixes[e.role]) > 0 {
				suffix := matchSuffix(base, suffixes)
				accepted := r.TextureSuffixes[e.role]
				want := "the linear (data) colour space"
				if e.srgb {
					want = "the sRGB colour space"
				}
				switch {
				case suffix == "":
					l.Add(diag.Warning, diag.CodeNameTextureSuffix, e.field(), name, fmt.Sprintf("texture %q is sampled as a %s map but has no %s suffix", name, e.role, strings.Join(accepted, " or ")), "")
					bad = true
				case suffix != "" && !slices.ContainsFunc(accepted, func(s string) bool { return strings.EqualFold(s, suffix) }):
					srgb, linear := r.suffixColorSpace(suffix)
					if (e.srgb && linear && !srgb) || (!e.srgb && srgb && !linear) {
						l.Add(diag.Error, diag.CodeNameTextureColorSpace, e.field(), name, fmt.Sprintf("texture %q has the suffix %s of a %s map, but the materials sample it as a %s map in %s, so an importer that sets colour space by suffix decodes it wrongly", name, suffix, map[bool]string{true: "colour (sRGB)", false: "data (linear)"}[srgb], e.role, want), "")
					} else {
						l.Add(diag.Warning, diag.CodeNameTextureSuffix, e.field(), name, fmt.Sprintf("texture %q has the suffix %s, but the materials sample it as a %s map, which takes %s", name, suffix, e.role, strings.Join(accepted, " or ")), "")
					}
					bad = true
				}
				if suffix != "" {
					base = base[:len(base)-len(suffix)]
				}
			}
			if !caseOK(base, rule.Case) {
				l.Add(diag.Warning, diag.CodeNameCase, e.field(), name, fmt.Sprintf("%s %q is not %s case", kind, name, rule.Case), "")
				bad = true
			}
			flagged[k] = bad
		}
		// Plan the renames: names that stay are reserved first, so a fixed name never takes one of them.
		used := map[string]bool{}
		for k, e := range es {
			if !flagged[k] && e.name != "" {
				used[strings.ToLower(e.name)] = true
			}
		}
		for k, e := range es {
			if !flagged[k] {
				continue
			}
			to := r.fixAssetName(e, rule, prefixes, suffixes, used)
			used[strings.ToLower(to)] = true
			for j := range l.diags {
				if l.diags[j].Field == e.field() && l.diags[j].Fix == "" {
					l.diags[j].Fix = fmt.Sprintf("rename it %s (kiln namelint -fix)", to)
				}
			}
			if to == e.name && RawString(d.arrays[e.array][e.index], "name") == to {
				continue
			}
			l.renames = append(l.renames, NameRename{Kind: kind, Field: e.field(), From: e.name, To: to, array: e.array, index: e.index})
			if kind == NameKindTexture {
				l.textures[e.index] = to
			}
		}
	}
	l.lintNodes(d, r)
	return l
}

func caseOK(base, c string) bool {
	switch c {
	case "pascal":
		return pascalName.MatchString(base)
	case "snake":
		return snakeName.MatchString(base)
	}
	return true
}

// fixAssetName is e's name under rule: the prefix of its kind, its base in the rule's case with invalid characters replaced, the suffix of its texture role, cut to the length limit and numbered past the names in used.
func (r NameRules) fixAssetName(e nameEntry, rule NameKindRule, prefixes, suffixes []string, used map[string]bool) string {
	base := e.name
	if base == "" {
		base = e.fallback
	}
	if p := matchPrefix(base, prefixes); p != "" && len(p) < len(base) {
		base = base[len(p):]
	}
	suffix := ""
	if e.kind == NameKindTexture && e.role != "" && len(r.TextureSuffixes[e.role]) > 0 {
		if s := matchSuffix(base, suffixes); s != "" {
			base = base[:len(base)-len(s)]
		}
		suffix = r.TextureSuffixes[e.role][0]
	}
	base = convertCase(sanitizeName(base, r.InvalidChars), rule.Case)
	if base == "" {
		base = convertCase(sanitizeName(e.fallback, r.InvalidChars), rule.Case)
	}
	prefix := ""
	if len(rule.Prefixes) > 0 {
		prefix = rule.Prefixes[0]
	}
	compose := func(variant string) string {
		b := base + variant
		if r.MaxLength > 0 && len(prefix)+len(b)+len(suffix) > r.MaxLength {
			keep := max(1, r.MaxLength-len(prefix)-len(suffix)-len(variant))
			b = strings.TrimRight(base[:min(keep, len(base))], "_") + variant
		}
		return prefix + b + suffix
	}
	name := compose("")
	for k := 2; used[strings.ToLower(name)]; k++ {
		name = compose(fmt.Sprintf("_%d", k))
	}
	return name
}

// sanitizeName replaces each character of invalid with an underscore, collapsing runs and trimming them from the ends.
func sanitizeName(s, invalid string) string {
	var b strings.Builder
	for _, c := range s {
		if strings.ContainsRune(invalid, c) {
			c = '_'
		}
		if c == '_' && strings.HasSuffix(b.String(), "_") {
			continue
		}
		b.WriteRune(c)
	}
	return strings.Trim(b.String(), "_")
}

// nameWords splits s at underscores, hyphens and lower-to-upper case changes.
func NameWords(s string) []string {
	var words []string
	var cur []rune
	prev := rune(0)
	for _, c := range s {
		if c == '_' || c == '-' || unicode.IsSpace(c) {
			if len(cur) > 0 {
				words = append(words, string(cur))
			}
			cur, prev = nil, 0
			continue
		}
		if unicode.IsUpper(c) && (unicode.IsLower(prev) || unicode.IsDigit(prev)) && len(cur) > 0 {
			words = append(words, string(cur))
			cur = nil
		}
		cur = append(cur, c)
		prev = c
	}
	if len(cur) > 0 {
		words = append(words, string(cur))
	}
	return words
}

func convertCase(s, c string) string {
	switch c {
	case "pascal":
		words := NameWords(s)
		for i, w := range words {
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			words[i] = string(r)
		}
		out := strings.Join(words, "")
		if out != "" && !pascalName.MatchString(out) {
			// Characters outside ASCII letters and digits cannot be PascalCase; keep only those that can.
			out = strings.Map(func(c rune) rune {
				if c < 128 && (unicode.IsLetter(c) || unicode.IsDigit(c)) {
					return c
				}
				return -1
			}, out)
			if out != "" {
				out = strings.ToUpper(out[:1]) + out[1:]
			}
		}
		return out
	case "snake":
		words := NameWords(s)
		for i, w := range words {
			words[i] = strings.Map(func(c rune) rune {
				c = unicode.ToLower(c)
				if c < 128 && (unicode.IsLetter(c) || unicode.IsDigit(c)) {
					return c
				}
				return -1
			}, w)
		}
		words = slices.DeleteFunc(words, func(w string) bool { return w == "" })
		return strings.Join(words, "_")
	}
	return s
}

// lintNodes checks node names: characters r forbids in them, names a cutscene track cannot address by path when r asks for that, and joints that share a name when r asks for unique bones.
func (l *nameLint) lintNodes(d *nameDoc, r NameRules) {
	nodes := d.g.Nodes
	if len(nodes) == 0 || (r.NodeInvalidChars == "" && !r.NodePaths && !r.UniqueBones) {
		return
	}
	field := func(i int) string { return fmt.Sprintf("nodes[%d].name", i) }
	count := map[string]int{}
	for _, n := range nodes {
		count[n.Name]++
	}
	flagged := map[int]string{}
	for i, n := range nodes {
		name := n.Name
		if r.NodeInvalidChars != "" {
			if j := strings.IndexAny(name, r.NodeInvalidChars); j >= 0 {
				l.Add(diag.Warning, diag.CodeNameInvalidChar, field(i), name, fmt.Sprintf("node name %q holds %q, which %s does not allow in a node name, so the importer renames it", name, name[j:j+1], r.Engine), "")
				flagged[i] = "node"
			}
		}
		if r.NodePaths {
			why := ""
			switch {
			case name == "":
				why = "has no name"
			case strings.HasPrefix(name, "#"):
				why = "starts with #"
			case strings.Contains(name, "/"):
				why = "contains /"
			case count[name] > 1:
				why = fmt.Sprintf("is shared by %d nodes", count[name])
			}
			if why != "" {
				l.Add(diag.Warning, diag.CodeNameNodePath, field(i), name, fmt.Sprintf("node %d %s, so a cutscene track can only address it by index (<object>/#%d)", i, why, i), "")
				flagged[i] = "node"
			}
		}
	}
	if r.UniqueBones {
		seen := map[string]bool{}
		for i, n := range nodes {
			if !d.g.SkinJoints[i] || n.Name == "" {
				continue
			}
			key := strings.ToLower(n.Name)
			if seen[key] {
				l.Add(diag.Error, diag.CodeNameDuplicate, field(i), n.Name, fmt.Sprintf("bone %q shares its name with an earlier joint (names compare without case), which a skeleton cannot hold", n.Name), "")
				flagged[i] = "bone"
			}
			seen[key] = true
		}
	}
	// The first of nodes sharing a name keeps it, as do the nodes not flagged.
	keeps := func(i int) bool {
		_, ok := flagged[i]
		return !ok || (count[nodes[i].Name] > 1 && firstNode(nodes, nodes[i].Name) == i)
	}
	used := map[string]bool{}
	for i, n := range nodes {
		if keeps(i) {
			used[strings.ToLower(n.Name)] = true
		}
	}
	for i, n := range nodes {
		kind, ok := flagged[i]
		if !ok {
			continue
		}
		base := strings.TrimLeft(n.Name, "#")
		base = sanitizeName(strings.ReplaceAll(base, "/", "_"), r.NodeInvalidChars)
		if base == "" {
			base = fmt.Sprintf("Node%d", i)
		}
		// Duplicates are numbered as Blender numbers them, .001 on, which NSGo Game's collider and LOD suffixes read through.
		to := base
		if keeps(i) && base == n.Name {
			continue
		}
		for k := 1; used[strings.ToLower(to)]; k++ {
			to = fmt.Sprintf("%s.%03d", base, k)
		}
		used[strings.ToLower(to)] = true
		for j := range l.diags {
			if l.diags[j].Field == field(i) && l.diags[j].Fix == "" {
				l.diags[j].Fix = fmt.Sprintf("rename it %s (kiln namelint -fix)", to)
			}
		}
		if to != n.Name {
			l.renames = append(l.renames, NameRename{Kind: kind, Field: field(i), From: n.Name, To: to, array: "nodes", index: i})
		}
	}
}

func firstNode(nodes []authormeshislands.GlbNodeView, name string) int {
	return slices.IndexFunc(nodes, func(n authormeshislands.GlbNodeView) bool { return n.Name == name })
}

// LintGLBNames checks the names in the binary glTF glb against rules and returns the findings, each locating its name by glTF JSON path in Field and naming the rename -fix makes in Fix; file is the path the findings name.
func LintGLBNames(glb []byte, file string, rules NameRules) ([]diag.Diagnostic, error) {
	d, err := decodeNameDoc(glb)
	if err != nil {
		return nil, err
	}
	return lintNames(d, rules, file).diags, nil
}

// FixGLBNames renames what LintGLBNames finds in glb as its fixes say and returns the new file and each rename. Only names change, and the uris of images stored beside the file, which keep their directory and extension: the binary chunk and every other JSON value stay as they were, and the renames are a function of the file and rules alone.
func FixGLBNames(glb []byte, rules NameRules) ([]byte, []NameRename, error) {
	d, err := decodeNameDoc(glb)
	if err != nil {
		return nil, nil, err
	}
	l := lintNames(d, rules, "")
	if len(l.renames) == 0 {
		return glb, nil, nil
	}
	var renames []NameRename
	set := func(array string, i int, key, to string) {
		d.arrays[array][i][key], _ = json.Marshal(to)
	}
	for _, rn := range l.renames {
		renames = append(renames, rn)
		array, i := rn.array, rn.index
		set(array, i, "name", rn.To)
		if array != "images" {
			continue
		}
		for j, tex := range d.arrays["textures"] {
			var src *int
			_ = json.Unmarshal(tex["source"], &src)
			if src != nil && *src == i && RawString(tex, "name") != "" && RawString(tex, "name") != rn.To {
				renames = append(renames, NameRename{Kind: NameKindTexture, Field: fmt.Sprintf("textures[%d].name", j), From: RawString(tex, "name"), To: rn.To})
				set("textures", j, "name", rn.To)
			}
		}
		if uri := RawString(d.arrays["images"][i], "uri"); uri != "" && !strings.HasPrefix(uri, "data:") {
			to := url.PathEscape(rn.To) + path.Ext(uri)
			if dir := path.Dir(uri); dir != "." {
				to = dir + "/" + to
			}
			if to != uri {
				renames = append(renames, NameRename{Kind: NameKindTexture, Field: fmt.Sprintf("images[%d].uri", i), From: uri, To: to})
				set("images", i, "uri", to)
			}
		}
	}
	for _, key := range nameArrays {
		if len(d.arrays[key]) == 0 {
			continue
		}
		raw, err := json.Marshal(d.arrays[key])
		if err != nil {
			return nil, nil, err
		}
		d.g.Doc[key] = raw
	}
	jb, err := json.Marshal(d.g.Doc)
	if err != nil {
		return nil, nil, err
	}
	return authormeshislands.PackGLBBytes(jb, d.g.Bin), renames, nil
}

// GLBImageFileURIs lists the uris of the binary glTF glb's images that name files beside it, leaving out data: uris and absolute ones.
func GLBImageFileURIs(glb []byte) ([]string, error) {
	d, err := decodeNameDoc(glb)
	if err != nil {
		return nil, err
	}
	var uris []string
	for _, img := range d.arrays["images"] {
		u := RawString(img, "uri")
		if u == "" || strings.HasPrefix(u, "data:") || strings.Contains(u, "://") || strings.HasPrefix(u, "/") {
			continue
		}
		uris = append(uris, u)
	}
	return uris, nil
}
