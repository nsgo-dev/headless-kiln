// Package assetlink is the *.link.yaml format of kiln link: a file that references a .glb by path with one instance's overrides (a KHR_materials_variants choice, material parameters, morph target weights and a root transform). Package linkbuild builds it; this package only reads it, so kiln spec can describe it without the build's dependencies.
package assetlink

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// FormatVersion is the only version of the *.link.yaml format.
const FormatVersion = 1

// Presets are kiln matswap's material presets a material override may name, in its order: authorbuild.MatSwapPresetNames, which this package cannot import, since authorbuild depends on the package behind kiln spec, which imports this one.
var Presets = []string{"gold", "chrome", "obsidian", "hologram", "clay", "damaged", "frozen", "molten"}

// AlphaModes are the glTF alpha modes a material override may set.
var AlphaModes = []string{"opaque", "mask", "blend"}

// File is a *.link.yaml file: the model it links and the overrides of this instance, applied in the order the fields are listed.
type File struct {
	Version int `yaml:"version"`
	// Source is the linked model, a .glb, as a slash-separated path relative to the link file.
	Source string `yaml:"source"`
	// Variant is the KHR_materials_variants variant every primitive draws, as kiln matswap's -variant names one.
	Variant   string     `yaml:"variant,omitempty"`
	Materials []Material `yaml:"materials,omitempty"`
	// Morphs set the default weight of the morph targets of these names on every mesh that has them.
	Morphs    map[string]float64 `yaml:"morphs,omitempty"`
	Transform *Transform         `yaml:"transform,omitempty"`
}

// Material changes the material slots its selector picks, as kiln matswap's flags of the same names do.
type Material struct {
	Slot             string   `yaml:"slot"`
	Preset           string   `yaml:"preset,omitempty"`
	Color            string   `yaml:"color,omitempty"`
	Tint             string   `yaml:"tint,omitempty"`
	Alpha            *float64 `yaml:"alpha,omitempty"`
	Metallic         *float64 `yaml:"metallic,omitempty"`
	Roughness        *float64 `yaml:"roughness,omitempty"`
	Emissive         string   `yaml:"emissive,omitempty"`
	EmissiveStrength *float64 `yaml:"emissiveStrength,omitempty"`
	AlphaMode        string   `yaml:"alphaMode,omitempty"`
	DoubleSided      *bool    `yaml:"doubleSided,omitempty"`
	StripTextures    bool     `yaml:"stripTextures,omitempty"`
}

// Transform places the whole model: a node holding every root node of each scene, moved by pos, turned by rot and sized by scale.
type Transform struct {
	Pos [3]float64 `yaml:"pos,omitempty"`
	// Rot is pitch about X, yaw about Y and roll about Z in radians, applied yaw first as NSGo Game's math3d.QuatFromEuler does.
	Rot   [3]float64  `yaml:"rot,omitempty"`
	Scale *[3]float64 `yaml:"scale,omitempty"`
}

// FixDoc is the fix of a link file error that names no better one.
const FixDoc = "correct the link file to match kiln spec link"

// Parse reads a *.link.yaml file named file, whose content is data, and checks every value it can without the source.
func Parse(file string, data []byte) (*File, error) {
	f, err := parse(data)
	if err != nil {
		return nil, loaderr.Locate(err, file, data, FixDoc)
	}
	return f, nil
}

func parse(data []byte) (*File, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", "write version: 1 and the source .glb", "link: empty file")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("link: decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, loaderr.Errorf("", "keep one YAML document in the file", "link: unexpected trailing YAML document")
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	return &f, nil
}

// check validates f's values.
func (f *File) check() error {
	if f.Version != FormatVersion {
		return loaderr.Errorf("version", fmt.Sprintf("set version to %d", FormatVersion), "link: unsupported version %d", f.Version)
	}
	switch src := f.Source; {
	case strings.TrimSpace(src) == "":
		return loaderr.Errorf("source", "name the linked .glb, relative to this file", "link: no source")
	case path.IsAbs(src) || filepath.IsAbs(src) || strings.Contains(src, `\`):
		return loaderr.Errorf("source", "write the path relative to this file with / separators", "link: source %q is not a slash-separated relative path", src)
	case !strings.EqualFold(path.Ext(src), ".glb"):
		return loaderr.Errorf("source", "link a .glb; convert other models first, such as with kiln convert", "link: source %q is not a .glb", src)
	}
	if f.Variant != "" && strings.TrimSpace(f.Variant) != f.Variant {
		return loaderr.Errorf("variant", "remove the surrounding spaces", "link: variant %q has surrounding spaces", f.Variant)
	}
	for i, m := range f.Materials {
		if err := m.check(loaderr.Join("materials", i)); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(f.Morphs)) {
		w := f.Morphs[name]
		field := loaderr.Join("morphs", name)
		if name == "" {
			return loaderr.Errorf("morphs", "name each morph target", "link: a morph weight has no target name")
		}
		if math.IsNaN(w) || math.IsInf(w, 0) {
			return loaderr.Errorf(field, "give a finite weight", "link: morph %q weight %v is not finite", name, w)
		}
	}
	if t := f.Transform; t != nil {
		for _, v := range []struct {
			key string
			v   [3]float64
		}{{"pos", t.Pos}, {"rot", t.Rot}} {
			for _, x := range v.v {
				if math.IsNaN(x) || math.IsInf(x, 0) {
					return loaderr.Errorf(loaderr.Join("transform", v.key), "give finite numbers", "link: transform %s %v is not finite", v.key, v.v)
				}
			}
		}
		if t.Scale != nil {
			for _, x := range t.Scale {
				if math.IsNaN(x) || math.IsInf(x, 0) || x == 0 {
					return loaderr.Errorf("transform.scale", "give finite, non-zero scales", "link: transform scale %v has a zero or non-finite component", *t.Scale)
				}
			}
		}
	}
	return nil
}

// check validates one material override at field.
func (m Material) check(field string) error {
	if strings.TrimSpace(m.Slot) == "" {
		return loaderr.Errorf(loaderr.Join(field, "slot"), "pick slots by name, glob or index list, or * for every slot", "link: material override without a slot")
	}
	if m.Preset == "" && m.Color == "" && m.Tint == "" && m.Alpha == nil && m.Metallic == nil && m.Roughness == nil && m.Emissive == "" && m.EmissiveStrength == nil && m.AlphaMode == "" && m.DoubleSided == nil && !m.StripTextures {
		return loaderr.Errorf(field, "set a preset or at least one parameter", "link: material override for %q changes nothing", m.Slot)
	}
	if m.Preset != "" && !slices.Contains(Presets, m.Preset) {
		return loaderr.Errorf(loaderr.Join(field, "preset"), "use one of "+strings.Join(Presets, ", "), "link: unknown preset %q", m.Preset)
	}
	if m.AlphaMode != "" && !slices.Contains(AlphaModes, m.AlphaMode) {
		return loaderr.Errorf(loaderr.Join(field, "alphaMode"), "use one of "+strings.Join(AlphaModes, ", "), "link: unknown alphaMode %q", m.AlphaMode)
	}
	for _, c := range []struct{ key, v string }{{"color", m.Color}, {"tint", m.Tint}, {"emissive", m.Emissive}} {
		if c.v != "" && !isHexRGB(c.v) {
			return loaderr.Errorf(loaderr.Join(field, c.key), "write the colour as #rrggbb", "link: %s %q is not #rrggbb", c.key, c.v)
		}
	}
	for _, u := range []struct {
		key string
		v   *float64
	}{{"alpha", m.Alpha}, {"metallic", m.Metallic}, {"roughness", m.Roughness}} {
		if u.v != nil && (math.IsNaN(*u.v) || *u.v < 0 || *u.v > 1) {
			return loaderr.Errorf(loaderr.Join(field, u.key), "give a value from 0 to 1", "link: %s %v is outside [0, 1]", u.key, *u.v)
		}
	}
	if v := m.EmissiveStrength; v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0) {
		return loaderr.Errorf(loaderr.Join(field, "emissiveStrength"), "give a finite multiplier of 0 or more", "link: emissiveStrength %v is negative or not finite", *v)
	}
	return nil
}

// isHexRGB reports whether s is #rrggbb or rrggbb, as kiln matswap reads colours.
func isHexRGB(s string) bool {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// OverridesHash is the SHA-256 of f's overrides and source path in a canonical form, so reformatting the file or editing its comments changes nothing.
func (f *File) OverridesHash() string {
	b, err := json.Marshal(f)
	if err != nil {
		// File holds only strings, numbers, booleans and maps with string keys, which always marshal.
		panic(fmt.Sprintf("assetlink: marshal link file: %v", err))
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

const example = `version: 1
source: crate.glb
variant: rusty
materials:
  - {slot: Paint, color: '#2e6b3a', roughness: 0.7}
morphs: {lid_open: 0.4}
transform: {pos: [0, 0.5, 0], rot: [0, 1.57, 0], scale: [1.2, 1.2, 1.2]}
`

// Format describes *.link.yaml for kiln spec and kiln schema.
func Format() (*formspec.Format, error) {
	unit := "0..1"
	root, _, err := formspec.FromStruct(reflect.TypeFor[File](), formspec.StructOptions{
		Notes: map[string]formspec.Note{
			"File.version":              {Required: true, Doc: "1"},
			"File.source":               {Required: true, Doc: "the linked .glb, relative to this file"},
			"File.variant":              {Doc: "KHR_materials_variants variant every primitive draws"},
			"File.materials":            {Doc: "applied in order, after the variant"},
			"File.morphs":               {Doc: "target name: default weight, on every mesh with that target"},
			"File.transform":            {Doc: "wraps each scene's root nodes in one node"},
			"Material.slot":             {Required: true, Doc: "*, name, substring, glob or index list such as 0,2"},
			"Material.preset":           {Enum: Presets},
			"Material.color":            {Doc: "#rrggbb base colour"},
			"Material.tint":             {Doc: "#rrggbb base colour multiplier"},
			"Material.alpha":            {Unit: unit},
			"Material.metallic":         {Unit: unit},
			"Material.roughness":        {Unit: unit},
			"Material.emissive":         {Doc: "#rrggbb"},
			"Material.emissiveStrength": {Default: "1 with emissive"},
			"Material.alphaMode":        {Enum: AlphaModes},
			"Material.stripTextures":    {Doc: "drop the base colour texture"},
			"Transform.pos":             {Unit: "m"},
			"Transform.rot":             {Unit: "rad", Doc: "pitch X, yaw Y, roll Z; intrinsic YXZ"},
			"Transform.scale":           {Default: "[1,1,1]", Doc: "non-zero"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "link",
		Title: "kiln link: *.link.yaml, one instance of a linked .glb with its own material, variant, morph and transform overrides; build with kiln link <file|dir> (writes <name>.glb beside it, rebuilding only what changed)",
		Notes: []string{
			"Types: s string, b bool, n number, v3 [n,n,n], [t] list, {name:t} mapping. ! required, =default.",
			"A rebuild starts from the source again, so a change to the source reaches every link while each keeps its overrides.",
		},
		Root:    root,
		Example: example,
	}, nil
}
