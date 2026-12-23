package scenecore2

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Extensions written by WritePointerAnimationGLB.
const (
	ExtAnimationPointer          = "KHR_animation_pointer"
	ExtTextureTransform          = "KHR_texture_transform"
	ExtMaterialsEmissiveStrength = "KHR_materials_emissive_strength"
	ExtMaterialsIOR              = "KHR_materials_ior"
	ExtMaterialsTransmission     = "KHR_materials_transmission"
	ExtMaterialsClearcoat        = "KHR_materials_clearcoat"
	ExtMaterialsSheen            = "KHR_materials_sheen"
	ExtMaterialsSpecular         = "KHR_materials_specular"
	ExtMaterialsAnisotropy       = "KHR_materials_anisotropy"
	ExtMaterialsIridescence      = "KHR_materials_iridescence"
)

// Pointer target kinds: the glTF object a PointerTarget names.
const (
	PointerMaterial = "material"
	PointerLight    = "light"
	PointerCamera   = "camera"
)

// pointerProp is one animatable property: its path below the object, its width in floats, the value glTF assumes when it is absent (nil when there is none, so the property must be present), the extension the path enters and, for lights and cameras, the type the object must have.
type PointerProp struct {
	Path     []string `json:"-" yaml:"-" xml:"-"`
	Width    int      `json:"-" yaml:"-" xml:"-"`
	Absent   []float64
	Ext      string
	ObjType  string `json:"-" yaml:"-" xml:"-"`
	Textured string `json:"-" yaml:"-" xml:"-"`
}

// pointerTextures are the material textureInfo slots, by their name in a target, and their path below the material.
var PointerTextures = map[string][]string{
	"baseColorTexture":         {"pbrMetallicRoughness", "baseColorTexture"},
	"metallicRoughnessTexture": {"pbrMetallicRoughness", "metallicRoughnessTexture"},
	"normalTexture":            {"normalTexture"},
	"occlusionTexture":         {"occlusionTexture"},
	"emissiveTexture":          {"emissiveTexture"},
}

// PointerTarget is a parsed animation target, "<kind>:<name>.<property>", such as material:Lava.baseColorTexture.offset, light:Torch.intensity or camera:Main.yfov. Name is a material name or, for lights and cameras, the name of the node they are on; "#N" names the material or node with index N.
type PointerTarget struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Property string `json:"property"`
	// Width is the number of floats in one value: 1 for SCALAR, 2 to 4 for VEC2 to VEC4.
	Width int `json:"width"`
}

func (t PointerTarget) String() string { return t.Kind + ":" + t.Name + "." + t.Property }

// PointerChannelReport describes one channel WritePointerAnimationGLB wrote.
type PointerChannelReport struct {
	Target        string `json:"target"`
	Pointer       string `json:"pointer"`
	Accessor      string `json:"accessorType"`
	Keys          int    `json:"keys"`
	Interpolation string `json:"interpolation"`
	// Replaced is true when the clip already animated this pointer.
	Replaced bool `json:"replaced,omitempty"`
}

var AccessorTypes = [...]string{1: "SCALAR", 2: "VEC2", 3: "VEC3", 4: "VEC4"}

// channelForPointer returns the index of the pointer channel animating ptr, or -1.
func ChannelForPointer(channels []map[string]json.RawMessage, ptr string) int {
	for i, ch := range channels {
		var target struct {
			Path       string `json:"path"`
			Extensions struct {
				Pointer struct {
					Pointer string `json:"pointer"`
				} `json:"KHR_animation_pointer"`
			} `json:"extensions"`
		}
		if json.Unmarshal(ch["target"], &target) == nil && target.Path == "pointer" && target.Extensions.Pointer.Pointer == ptr {
			return i
		}
	}
	return -1
}

// addExtensionsUsed appends the names doc's extensionsUsed lacks and returns them.
func AddExtensionsUsed(doc map[string]json.RawMessage, names []string) ([]string, error) {
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return nil, fmt.Errorf("extensionsUsed: %w", err)
		}
	}
	var added []string
	for _, n := range names {
		if !slices.Contains(used, n) {
			used = append(used, n)
			added = append(added, n)
		}
	}
	doc["extensionsUsed"], _ = json.Marshal(used)
	return added, nil
}

// pickByName returns the index of the one object in list called name, or with index N for "#N".
func PickByName(list []any, name, kind string) (int, error) {
	if n, ok := strings.CutPrefix(name, "#"); ok {
		if i, err := strconv.Atoi(n); err == nil {
			if i < 0 || i >= len(list) {
				return 0, fmt.Errorf("%s #%d out of range (the file has %d)", kind, i, len(list))
			}
			return i, nil
		}
	}
	found := -1
	var names []string
	for i, o := range list {
		m, _ := o.(map[string]any)
		s, _ := m["name"].(string)
		if s == "" {
			continue
		}
		names = append(names, strconv.Quote(s))
		if s != name {
			continue
		}
		if found >= 0 {
			return 0, fmt.Errorf("%s name %q is shared by #%d and #%d; name it by index", kind, name, found, i)
		}
		found = i
	}
	if found < 0 {
		if len(names) == 0 {
			return 0, fmt.Errorf("no %s named %q (the file has no named %ss)", kind, name, kind)
		}
		return 0, fmt.Errorf("no %s named %q (have %s)", kind, name, strings.Join(names, ", "))
	}
	return found, nil
}

func Walk(v any, path []string) any {
	for _, k := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

// ensureProperty makes sure obj has the property at path, creating the objects on the way and writing absent, glTF's value for a missing property, when it has none.
func EnsureProperty(obj map[string]any, path []string, absent []float64, width int) error {
	m := obj
	for _, k := range path[:len(path)-1] {
		next, ok := m[k]
		if !ok {
			child := map[string]any{}
			m[k] = child
			m = child
			continue
		}
		if m, ok = next.(map[string]any); !ok {
			return fmt.Errorf("%s is not a JSON object", k)
		}
	}
	leaf := path[len(path)-1]
	if v, ok := m[leaf]; ok {
		n := 1
		if arr, isArr := v.([]any); isArr {
			n = len(arr)
		}
		if n != width {
			return fmt.Errorf("%s holds %d values, want %d", leaf, n, width)
		}
		return nil
	}
	if absent == nil {
		return fmt.Errorf("%s is not set, and glTF gives it no default to animate from", leaf)
	}
	if width == 1 {
		m[leaf] = absent[0]
	} else {
		m[leaf] = slices.Clone(absent)
	}
	return nil
}
