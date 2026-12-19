package authorglb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"go.yaml.in/yaml/v3"
)

// SurfaceExtrasKey is the extras key that carries a material's or collision node's surface type in the glTF.
const SurfaceExtrasKey = "kiln_surface"

// SurfaceDefault is the surface of materials nothing identifies.
const SurfaceDefault = "default"

// Ways two touching surfaces combine their friction or restitution, as Unity and Unreal name them.
const (
	SurfaceCombineAverage  = "average"
	SurfaceCombineMin      = "min"
	SurfaceCombineMax      = "max"
	SurfaceCombineMultiply = "multiply"
)

var surfaceCombines = []string{SurfaceCombineAverage, SurfaceCombineMin, SurfaceCombineMax, SurfaceCombineMultiply}

// Engines SurfaceTypeGLB writes physics materials for.
const (
	SurfaceEngineUnreal = "unreal"
	SurfaceEngineUnity  = "unity"
	SurfaceEngineGodot  = "godot"
	SurfaceEngineNSGo   = "nsgo"
)

// SurfaceEngines lists the engines in the order their files are written.
var SurfaceEngines = []string{SurfaceEngineUnreal, SurfaceEngineUnity, SurfaceEngineGodot, SurfaceEngineNSGo}

// SurfaceType is a physical surface: what footsteps, impacts, decals and friction look up.
type SurfaceType struct {
	Name string `json:"name"`
	// Friction is the dynamic (sliding) Coulomb coefficient; StaticFriction the one that holds a resting body.
	Friction       float64 `json:"friction"`
	StaticFriction float64 `json:"staticFriction"`
	// Restitution is the bounce, from 0 (stops dead) to 1.
	Restitution float64 `json:"restitution"`
	// Density is in kg/m³.
	Density         float64 `json:"density"`
	FrictionCombine string  `json:"frictionCombine"`
	BounceCombine   string  `json:"bounceCombine"`
	// Keywords are the material name words -auto reads as this surface.
	Keywords []string `json:"-"`
}

// BuiltinSurfaceTypes returns the built-in surface set, default first. The values are typical game-physics coefficients against a generic partner surface, not measurements.
func BuiltinSurfaceTypes() []SurfaceType {
	st := func(name string, f, sf, r, d float64, kw ...string) SurfaceType {
		return SurfaceType{Name: name, Friction: f, StaticFriction: sf, Restitution: r, Density: d, FrictionCombine: SurfaceCombineAverage, BounceCombine: SurfaceCombineAverage, Keywords: kw}
	}
	out := []SurfaceType{
		st(SurfaceDefault, 0.5, 0.6, 0.1, 1000),
		st("concrete", 0.6, 0.7, 0.1, 2400, "concrete", "cement", "asphalt", "pavement", "sidewalk", "road"),
		st("metal", 0.4, 0.5, 0.15, 7850, "metal", "metallic", "steel", "iron", "rail", "rails", "chrome", "gold", "silver", "copper", "bronze", "brass", "aluminium", "aluminum", "titanium", "tin", "rust", "rusted", "rusty"),
		st("wood", 0.45, 0.55, 0.2, 700, "wood", "wooden", "oak", "walnut", "pine", "plank", "planks", "crate", "timber", "bark", "plywood", "log", "logs"),
		st("dirt", 0.65, 0.75, 0.05, 1500, "dirt", "mud", "soil", "earth", "clay"),
		st("grass", 0.55, 0.65, 0.05, 1300, "grass", "lawn", "turf", "moss"),
		st("sand", 0.6, 0.7, 0, 1600, "sand", "sandy", "beach", "desert", "dune"),
		st("gravel", 0.6, 0.7, 0.05, 1800, "gravel", "pebble", "pebbles", "shingle"),
		st("water", 0.05, 0.05, 0, 1000, "water", "ocean", "sea", "lake", "river", "pond", "puddle"),
		st("glass", 0.3, 0.4, 0.2, 2500, "glass", "window", "windows", "windshield", "windscreen", "pane", "crystal"),
		st("fabric", 0.6, 0.7, 0.05, 300, "fabric", "cloth", "cotton", "wool", "silk", "linen", "carpet", "rug", "curtain", "leather", "canvas", "textile", "velvet", "denim"),
		st("flesh", 0.6, 0.7, 0.05, 1050, "flesh", "skin", "meat"),
		st("plastic", 0.35, 0.45, 0.3, 950, "plastic", "pvc", "acrylic", "nylon", "vinyl"),
		st("rubber", 0.8, 0.9, 0.7, 1100, "rubber", "tire", "tires", "tyre", "tyres", "latex"),
		st("snow", 0.2, 0.3, 0, 300, "snow", "snowy"),
		st("ice", 0.03, 0.05, 0.05, 917, "ice", "icy", "frost", "frozen"),
		st("stone", 0.55, 0.65, 0.1, 2600, "stone", "rock", "rocks", "granite", "marble", "brick", "bricks", "cobble", "cobblestone", "boulder", "cliff", "slate"),
		st("tile", 0.4, 0.5, 0.1, 2300, "tile", "tiles", "tiled", "ceramic", "porcelain"),
	}
	for i := range out {
		switch out[i].Name {
		case "ice", "water":
			out[i].FrictionCombine = SurfaceCombineMin
		case "rubber":
			out[i].FrictionCombine, out[i].BounceCombine = SurfaceCombineMax, SurfaceCombineMax
		}
		switch out[i].Name {
		case "sand", "snow", "water":
			out[i].BounceCombine = SurfaceCombineMin
		}
	}
	return out
}

// surfacePresetSurfaces maps Kiln's calibrated material presets (MaterialPresetNames) and procedural texture presets (scene.ProcTexPresets) to the surface each one is; presets with no physical surface, such as the neon and stylized ones, are absent.
var SurfacePresetSurfaces = map[string]string{
	"gold": "metal", "silver": "metal", "copper": "metal", "bronze": "metal", "iron": "metal", "brushed-steel": "metal", "chrome": "metal", "titanium": "metal", "rusted-iron": "metal",
	"oak-wood": "wood", "dark-walnut": "wood",
	"stone": "stone", "granite": "stone", "marble": "stone",
	"clay":    "dirt",
	"leather": "fabric", "cloth": "fabric",
	"rubber":        "rubber",
	"plastic-gloss": "plastic", "plastic-matte": "plastic",
	"clear-glass": "glass", "frosted-glass": "glass",
	"brushed-metal": "metal", "painted-metal": "metal", "metal-plate": "metal",
	"wood": "wood", "planks": "wood",
	"fabric": "fabric",
	"brick":  "stone", "cobblestone": "stone",
	"tiles": "tile",
	"skin":  "flesh",
}

// surfaceNoPresets are the presets without a physical surface, listed so a test notices a new preset that needs a decision.
var SurfaceNoPresets = []string{"neon-cyan", "neon-magenta", "hologram", "lava-glow", "stylized-flat", "stylized-toon", "eye", "hair"}

var surfaceTypeName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type surfaceTypeFile struct {
	Friction        *float64 `yaml:"friction"`
	StaticFriction  *float64 `yaml:"staticFriction"`
	Restitution     *float64 `yaml:"restitution"`
	Density         *float64 `yaml:"density"`
	FrictionCombine *string  `yaml:"frictionCombine"`
	BounceCombine   *string  `yaml:"bounceCombine"`
	Keywords        []string `yaml:"keywords"`
}

// ApplySurfaceTypesYAML returns base with the surfaces of a -types document, a map from surface name to the fields to set: a known surface keeps the fields left out, a new one starts from default's values and joins the set after the others in name order. Keywords add to a surface's.
func ApplySurfaceTypesYAML(base []SurfaceType, data []byte) ([]SurfaceType, error) {
	var f map[string]surfaceTypeFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("types: %w", err)
	}
	out := slices.Clone(base)
	for i := range out {
		out[i].Keywords = slices.Clone(out[i].Keywords)
	}
	names := SortedKeys(f)
	for _, name := range names {
		if !surfaceTypeName.MatchString(name) {
			return nil, fmt.Errorf("types: surface name %q must be lower case letters, digits and underscores, starting with a letter", name)
		}
		i := slices.IndexFunc(out, func(s SurfaceType) bool { return s.Name == name })
		if i < 0 {
			def := out[slices.IndexFunc(out, func(s SurfaceType) bool { return s.Name == SurfaceDefault })]
			out = append(out, SurfaceType{Name: name, Friction: def.Friction, StaticFriction: def.StaticFriction, Restitution: def.Restitution, Density: def.Density, FrictionCombine: SurfaceCombineAverage, BounceCombine: SurfaceCombineAverage})
			i = len(out) - 1
		}
		s, v := &out[i], f[name]
		for _, p := range []struct {
			dst *float64
			src *float64
		}{{&s.Friction, v.Friction}, {&s.StaticFriction, v.StaticFriction}, {&s.Restitution, v.Restitution}, {&s.Density, v.Density}} {
			if p.src != nil {
				*p.dst = *p.src
			}
		}
		if v.FrictionCombine != nil {
			s.FrictionCombine = strings.ToLower(strings.TrimSpace(*v.FrictionCombine))
		}
		if v.BounceCombine != nil {
			s.BounceCombine = strings.ToLower(strings.TrimSpace(*v.BounceCombine))
		}
		for _, k := range v.Keywords {
			if k = strings.ToLower(strings.TrimSpace(k)); k != "" && !slices.Contains(s.Keywords, k) {
				s.Keywords = append(s.Keywords, k)
			}
		}
		if err := s.Validate(); err != nil {
			return nil, fmt.Errorf("types: %w", err)
		}
	}
	return out, nil
}

func (s SurfaceType) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case !finite(s.Friction) || s.Friction < 0 || !finite(s.StaticFriction) || s.StaticFriction < 0:
		return fmt.Errorf("%s: friction and staticFriction must be finite and not negative", s.Name)
	case !finite(s.Restitution) || s.Restitution < 0 || s.Restitution > 1:
		return fmt.Errorf("%s: restitution must be from 0 to 1, got %g", s.Name, s.Restitution)
	case !finite(s.Density) || s.Density <= 0:
		return fmt.Errorf("%s: density must be a positive kg/m³, got %g", s.Name, s.Density)
	case !slices.Contains(surfaceCombines, s.FrictionCombine) || !slices.Contains(surfaceCombines, s.BounceCombine):
		return fmt.Errorf("%s: frictionCombine and bounceCombine must be one of %s", s.Name, strings.Join(surfaceCombines, ", "))
	}
	return nil
}

// SurfaceMapRule assigns a surface to the materials whose names match a glob.
type SurfaceMapRule struct {
	Glob    string `json:"glob"`
	Surface string `json:"surface"`
}

// ParseSurfaceMap parses glob=surface pairs separated by commas, such as Metal_*=metal,Wood_*=wood. Globs follow path.Match and ignore case; the first that matches a material wins.
func ParseSurfaceMap(s string) ([]SurfaceMapRule, error) {
	var out []SurfaceMapRule
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		glob, surface, ok := strings.Cut(part, "=")
		glob, surface = strings.TrimSpace(glob), strings.ToLower(strings.TrimSpace(surface))
		if !ok || glob == "" || surface == "" {
			return nil, fmt.Errorf("%q: want glob=surface", part)
		}
		if _, err := path.Match(strings.ToLower(glob), ""); err != nil {
			return nil, fmt.Errorf("%q: %w", glob, err)
		}
		out = append(out, SurfaceMapRule{Glob: glob, Surface: surface})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no glob=surface pairs in %q", s)
	}
	return out, nil
}

// SurfaceTypeOptions configures SurfaceTypeGLB.
type SurfaceTypeOptions struct {
	// Auto infers surfaces from material names, Kiln preset names and, failing those, PBR values.
	Auto bool
	// Map rules win over Auto.
	Map []SurfaceMapRule
	// Types is the surface set; empty is BuiltinSurfaceTypes.
	Types []SurfaceType
	// Engines are SurfaceEngines to write physics materials for.
	Engines []string
	// OutDir holds one directory per engine; empty is the output model's directory.
	OutDir string
	// Scene, for nsgo, is a scene file whose objects that place the model get its dominant surface's physics material on their body3d, rewritten in place. AssetRoot is the directory the scene's paths are relative to; empty is the scene's directory.
	Scene     string
	AssetRoot string
}

// Where a material's surface came from.
const (
	SurfaceFromMap      = "map"
	SurfaceFromPreset   = "preset"
	SurfaceFromName     = "name"
	SurfaceFromPBR      = "pbr"
	SurfaceFromExisting = "existing"
	SurfaceFromNone     = "none"
)

// SurfaceMaterial is one material and the surface it was given.
type SurfaceMaterial struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Surface string `json:"surface"`
	// From is map, preset, name, pbr, existing (a kiln_surface tag already in the file) or none.
	From string `json:"from"`
	// Confidence is high, medium, low or none.
	Confidence string `json:"confidence"`
	// Evidence is the glob, preset, words or PBR values the surface follows from.
	Evidence string `json:"evidence,omitempty"`
}

// SurfaceCollider is one collision node and the surface it inherits.
type SurfaceCollider struct {
	Node    int    `json:"node"`
	Name    string `json:"name"`
	Surface string `json:"surface"`
	// Source names the render node the collider was built from, or is model when it matches none and takes the whole model's dominant surface, or self for a collider drawn with its own materials.
	Source string `json:"source"`
	// Physics reports that friction and restitution were written to the node's extras.collider, which NSGo Game's glTF collider loader reads.
	Physics bool `json:"physics"`
}

// SurfaceScene is what SurfaceTypeGLB changed in a scene.
type SurfaceScene struct {
	File            string   `json:"file"`
	PhysicsMaterial string   `json:"physicsMaterial"`
	Objects         []string `json:"objects"`
}

// SurfaceTypeReport is what SurfaceTypeGLB assigned and wrote.
type SurfaceTypeReport struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	// Surfaces are the surfaces in use, in set order.
	Surfaces  []SurfaceType     `json:"surfaces"`
	Materials []SurfaceMaterial `json:"materials"`
	Colliders []SurfaceCollider `json:"colliders,omitempty"`
	// Dominant is the surface covering the most triangles of the drawn meshes.
	Dominant string        `json:"dominant"`
	Scene    *SurfaceScene `json:"scene,omitempty"`
	Warnings []string      `json:"warnings,omitempty"`
	Notes    []string      `json:"notes,omitempty"`
	// Written lists the engine files written, sorted.
	Written []string `json:"written"`
}

// surfaceDoc is the parts of a glTF document SurfaceTypeGLB reads and edits.
type surfaceDoc struct {
	c         *gtexGLBContainer
	materials []map[string]json.RawMessage
	nodes     []map[string]json.RawMessage
	meshes    []map[string]json.RawMessage
	accessors []map[string]json.RawMessage
}

// SurfaceTypeGLB tags each material of the binary glTF at inPath with a surface type in extras.kiln_surface, gives every collision node the surface of the render mesh it was built from, writes the result to outPath and writes physics materials for opts.Engines.
func SurfaceTypeGLB(inPath, outPath string, opts SurfaceTypeOptions) (SurfaceTypeReport, error) {
	rep := SurfaceTypeReport{Input: inPath, Output: outPath, Materials: []SurfaceMaterial{}, Written: []string{}}
	types := opts.Types
	if len(types) == 0 {
		types = BuiltinSurfaceTypes()
	}
	byName := map[string]SurfaceType{}
	for _, t := range types {
		byName[t.Name] = t
	}
	if _, ok := byName[SurfaceDefault]; !ok {
		return rep, fmt.Errorf("surfacetype: the surface set has no %s", SurfaceDefault)
	}
	for _, r := range opts.Map {
		if _, ok := byName[r.Surface]; !ok {
			return rep, fmt.Errorf("surfacetype: -map %s=%s: unknown surface (known: %s)", r.Glob, r.Surface, strings.Join(surfaceNames(types), ", "))
		}
	}
	for _, e := range opts.Engines {
		if !slices.Contains(SurfaceEngines, e) {
			return rep, fmt.Errorf("surfacetype: engine %q must be one of %s", e, strings.Join(SurfaceEngines, ", "))
		}
	}
	if opts.Scene != "" && !slices.Contains(opts.Engines, SurfaceEngineNSGo) {
		return rep, errors.New("surfacetype: a scene needs the nsgo engine")
	}
	if !opts.Auto && len(opts.Map) == 0 {
		return rep, errors.New("surfacetype: give -auto or -map")
	}
	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, err
	}
	d, err := loadSurfaceDoc(glb)
	if err != nil {
		return rep, fmt.Errorf("surfacetype: %s: %w", inPath, err)
	}

	colliders := d.colliderNodes()
	colliderOnly := d.colliderOnlyMaterials(colliders)
	surfaceOf := make([]string, len(d.materials))
	for i, m := range d.materials {
		if colliderOnly[i] {
			continue
		}
		sm := assignSurface(i, m, opts, types)
		if sm.Surface == SurfaceDefault && sm.From == SurfaceFromNone {
			name := sm.Name
			if name == "" {
				name = "(unnamed)"
			}
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("material %d %s: nothing identifies its surface; tagged %s", i, name, SurfaceDefault))
		}
		surfaceOf[i] = sm.Surface
		rep.Materials = append(rep.Materials, sm)
		if err := SetExtrasString(m, SurfaceExtrasKey, sm.Surface); err != nil {
			return rep, fmt.Errorf("surfacetype: material %d: %w", i, err)
		}
	}

	model := d.dominant(d.renderMeshNodes(colliders), surfaceOf)
	rep.Dominant = model
	for _, col := range colliders {
		sc := SurfaceCollider{Node: col.node, Name: col.name}
		switch {
		case col.drawn:
			sc.Source, sc.Surface = "self", d.dominant([]int{col.node}, surfaceOf)
		default:
			if src := d.colliderSource(col, colliders); len(src) > 0 {
				sc.Source, sc.Surface = RawString(d.nodes[src[0]], "name"), d.dominant(src, surfaceOf)
			} else {
				sc.Source, sc.Surface = "model", model
			}
		}
		n := d.nodes[col.node]
		if err := SetExtrasString(n, SurfaceExtrasKey, sc.Surface); err != nil {
			return rep, fmt.Errorf("surfacetype: node %d: %w", col.node, err)
		}
		if col.nsgo {
			if err := setColliderPhysics(n, byName[sc.Surface]); err != nil {
				return rep, fmt.Errorf("surfacetype: node %d: %w", col.node, err)
			}
			sc.Physics = true
		}
		rep.Colliders = append(rep.Colliders, sc)
	}

	used := map[string]bool{model: true}
	for _, s := range surfaceOf {
		if s != "" {
			used[s] = true
		}
	}
	for _, c := range rep.Colliders {
		used[c.Surface] = true
	}
	for _, t := range types {
		if used[t.Name] {
			rep.Surfaces = append(rep.Surfaces, t)
		}
	}

	out, err := d.Pack()
	if err != nil {
		return rep, err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return rep, err
	}
	if err := mediaexr.WriteFile(outPath, out); err != nil {
		return rep, err
	}
	if err := writeSurfaceEngines(&rep, types, opts); err != nil {
		return rep, err
	}
	slices.Sort(rep.Written)
	return rep, nil
}

func surfaceNames(types []SurfaceType) []string {
	out := make([]string, len(types))
	for i, t := range types {
		out[i] = t.Name
	}
	return out
}

func loadSurfaceDoc(glb []byte) (*surfaceDoc, error) {
	c, err := GtexUnpackGLB(glb)
	if err != nil {
		return nil, err
	}
	d := &surfaceDoc{c: c}
	for _, a := range []struct {
		key string
		dst *[]map[string]json.RawMessage
	}{{"materials", &d.materials}, {"nodes", &d.nodes}, {"meshes", &d.meshes}, {"accessors", &d.accessors}} {
		if *a.dst, err = GtexParseObjectArray(c.Doc, a.key); err != nil {
			return nil, fmt.Errorf("%s: %w", a.key, err)
		}
	}
	return d, nil
}

func (d *surfaceDoc) Pack() ([]byte, error) {
	for _, a := range []struct {
		key string
		arr []map[string]json.RawMessage
	}{{"materials", d.materials}, {"nodes", d.nodes}} {
		if len(a.arr) == 0 {
			continue
		}
		raw, err := json.Marshal(a.arr)
		if err != nil {
			return nil, err
		}
		d.c.Doc[a.key] = raw
	}
	return GtexPackGLB(d.c)
}

// surfaceWords are the lower-case words of a material name.
func surfaceWords(name string) []string {
	words := NameWords(name)
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return words
}

// assignSurface picks material i's surface: a -map glob first, then with Auto a Kiln preset name in the material name, a keyword, an existing tag and the PBR values, in that order.
func assignSurface(i int, m map[string]json.RawMessage, opts SurfaceTypeOptions, types []SurfaceType) SurfaceMaterial {
	name := RawString(m, "name")
	sm := SurfaceMaterial{Index: i, Name: name, Surface: SurfaceDefault, From: SurfaceFromNone, Confidence: "none"}
	lower := strings.ToLower(name)
	for _, r := range opts.Map {
		if ok, _ := path.Match(strings.ToLower(r.Glob), lower); ok {
			sm.Surface, sm.From, sm.Confidence, sm.Evidence = r.Surface, SurfaceFromMap, "high", r.Glob
			return sm
		}
	}
	existing := extrasString(m, SurfaceExtrasKey)
	known := slices.ContainsFunc(types, func(t SurfaceType) bool { return t.Name == existing })
	if existing != "" && existing != SurfaceDefault && known {
		sm.Surface, sm.From, sm.Confidence, sm.Evidence = existing, SurfaceFromExisting, "high", "extras."+SurfaceExtrasKey
		return sm
	}
	if !opts.Auto {
		return sm
	}
	words := surfaceWords(name)
	joined := "-" + strings.Join(words, "-") + "-"
	// The longest preset name inside the name wins, so brushed-steel beats steel.
	best := ""
	for p := range SurfacePresetSurfaces {
		if strings.Contains(joined, "-"+p+"-") && (len(p) > len(best) || len(p) == len(best) && p < best) {
			best = p
		}
	}
	if best != "" && strings.Contains(best, "-") {
		sm.Surface, sm.From, sm.Confidence, sm.Evidence = SurfacePresetSurfaces[best], SurfaceFromPreset, "high", best
		return sm
	}
	var hits []string
	var hitWords []string
	for _, w := range words {
		for _, t := range types {
			if slices.Contains(t.Keywords, w) || w == t.Name && t.Name != SurfaceDefault {
				if !slices.Contains(hits, t.Name) {
					hits = append(hits, t.Name)
				}
				hitWords = append(hitWords, w)
				break
			}
		}
	}
	switch {
	case len(hits) == 1:
		sm.Surface, sm.From, sm.Confidence, sm.Evidence = hits[0], SurfaceFromName, "high", strings.Join(hitWords, ", ")
		return sm
	case len(hits) > 1:
		// Words for different surfaces: the first names the material, as in Metal_Wood_Trim.
		sm.Surface, sm.From, sm.Confidence, sm.Evidence = hits[0], SurfaceFromName, "medium", strings.Join(hitWords, ", ")
		return sm
	case best != "":
		sm.Surface, sm.From, sm.Confidence, sm.Evidence = SurfacePresetSurfaces[best], SurfaceFromPreset, "high", best
		return sm
	}
	if s, ev := surfaceFromPBR(m); s != "" {
		sm.Surface, sm.From, sm.Confidence, sm.Evidence = s, SurfaceFromPBR, "low", ev
	}
	return sm
}

// InferSurface is the surface `kiln surfacetype -auto` reads from a material's name alone, SurfaceDefault when the name says nothing.
func InferSurface(name string) string {
	raw, _ := json.Marshal(name)
	return assignSurface(0, map[string]json.RawMessage{"name": raw}, SurfaceTypeOptions{Auto: true}, BuiltinSurfaceTypes()).Surface
}

// surfaceFromPBR is the weak fallback: transmission reads as glass and a fully metallic surface as metal.
func surfaceFromPBR(m map[string]json.RawMessage) (string, string) {
	var mat struct {
		PBR *struct {
			Metallic *float64 `json:"metallicFactor"`
		} `json:"pbrMetallicRoughness"`
		Extensions struct {
			Transmission *struct {
				Factor float64 `json:"transmissionFactor"`
			} `json:"KHR_materials_transmission"`
		} `json:"extensions"`
	}
	raw, _ := json.Marshal(m)
	_ = json.Unmarshal(raw, &mat)
	if t := mat.Extensions.Transmission; t != nil && t.Factor >= 0.5 {
		return "glass", fmt.Sprintf("transmission %g", t.Factor)
	}
	metallic := 1.0 // glTF's default
	if mat.PBR != nil && mat.PBR.Metallic != nil {
		metallic = *mat.PBR.Metallic
	}
	if mat.PBR != nil && metallic >= 0.9 {
		return "metal", fmt.Sprintf("metallic %g", metallic)
	}
	return "", ""
}

func extrasString(obj map[string]json.RawMessage, key string) string {
	var extras map[string]json.RawMessage
	if err := json.Unmarshal(obj["extras"], &extras); err != nil {
		return ""
	}
	return RawString(extras, key)
}

// setExtrasString sets extras[key], keeping the other extras.
func SetExtrasString(obj map[string]json.RawMessage, key, value string) error {
	extras := map[string]json.RawMessage{}
	if raw := bytes.TrimSpace(obj["extras"]); len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		if err := json.Unmarshal(raw, &extras); err != nil {
			return fmt.Errorf("extras is not an object")
		}
	}
	v, _ := json.Marshal(value)
	extras[key] = v
	raw, err := json.Marshal(extras)
	if err != nil {
		return err
	}
	obj["extras"] = raw
	return nil
}

// setColliderPhysics writes the surface's friction and restitution into extras.collider, turning the shorthand forms ("box", true) into the object form that means the same.
func setColliderPhysics(obj map[string]json.RawMessage, s SurfaceType) error {
	extras := map[string]json.RawMessage{}
	if raw := bytes.TrimSpace(obj["extras"]); len(raw) > 0 {
		if err := json.Unmarshal(raw, &extras); err != nil {
			return fmt.Errorf("extras is not an object")
		}
	}
	col := map[string]json.RawMessage{}
	raw := bytes.TrimSpace(extras["collider"])
	switch {
	case len(raw) == 0 || bytes.Equal(raw, []byte("true")):
	case raw[0] == '"':
		col["shape"] = raw
	case raw[0] == '{':
		if err := json.Unmarshal(raw, &col); err != nil {
			return fmt.Errorf("extras.collider: %w", err)
		}
	default:
		return fmt.Errorf("extras.collider %s is not a collider", raw)
	}
	col["friction"], _ = json.Marshal(s.Friction)
	col["restitution"], _ = json.Marshal(s.Restitution)
	var err error
	if extras["collider"], err = json.Marshal(col); err != nil {
		return err
	}
	obj["extras"], err = json.Marshal(extras)
	return err
}

// surfaceCollider is a collision node: one NSGo Game's loader reads (gltf.ParseNodeCollider), or an Unreal UCX_, UBX_, USP_ or UCP_ mesh.
type surfaceCollider struct {
	node  int
	name  string
	base  string
	drawn bool
	nsgo  bool
}

func (d *surfaceDoc) nodeMesh(i int) int {
	var m *int
	_ = json.Unmarshal(d.nodes[i]["mesh"], &m)
	if m == nil || *m < 0 || *m >= len(d.meshes) {
		return -1
	}
	return *m
}

func (d *surfaceDoc) nodeChildren(i int) []int {
	var ch []int
	_ = json.Unmarshal(d.nodes[i]["children"], &ch)
	return ch
}

func (d *surfaceDoc) colliderNodes() []surfaceCollider {
	var out []surfaceCollider
	for i, n := range d.nodes {
		name := RawString(n, "name")
		gn := gltf.Node{Name: name, Mesh: d.nodeMesh(i), Extras: n["extras"]}
		if info, ok, err := gltf.ParseNodeCollider(gn); err == nil && ok {
			out = append(out, surfaceCollider{node: i, name: name, base: info.BaseName, drawn: info.Draw && gn.Mesh >= 0, nsgo: true})
			continue
		}
		if m := unrealColliderName.FindStringSubmatch(name); m != nil {
			out = append(out, surfaceCollider{node: i, name: name, base: m[2]})
		}
	}
	return out
}

func isColliderOnly(i int, colliders []surfaceCollider) bool {
	return slices.ContainsFunc(colliders, func(c surfaceCollider) bool { return c.node == i && !c.drawn })
}

// renderMeshNodes are the nodes drawing a mesh, collision-only nodes left out.
func (d *surfaceDoc) renderMeshNodes(colliders []surfaceCollider) []int {
	var out []int
	for i := range d.nodes {
		if d.nodeMesh(i) >= 0 && !isColliderOnly(i, colliders) {
			out = append(out, i)
		}
	}
	return out
}

// colliderOnlyMaterials marks the materials only collision-only nodes use, such as a collider's preview material; they have no surface of their own.
func (d *surfaceDoc) colliderOnlyMaterials(colliders []surfaceCollider) map[int]bool {
	byCollider, byRender := map[int]bool{}, map[int]bool{}
	for i := range d.nodes {
		m := d.nodeMesh(i)
		if m < 0 {
			continue
		}
		dst := byRender
		if isColliderOnly(i, colliders) {
			dst = byCollider
		}
		for _, p := range d.primitives(m) {
			if p.material >= 0 {
				dst[p.material] = true
			}
		}
	}
	out := map[int]bool{}
	for m := range byCollider {
		if !byRender[m] {
			out[m] = true
		}
	}
	return out
}

type surfacePrim struct {
	material  int
	triangles float64
}

func (d *surfaceDoc) primitives(mesh int) []surfacePrim {
	var prims []struct {
		Material   *int           `json:"material"`
		Indices    *int           `json:"indices"`
		Attributes map[string]int `json:"attributes"`
	}
	_ = json.Unmarshal(d.meshes[mesh]["primitives"], &prims)
	out := make([]surfacePrim, len(prims))
	for i, p := range prims {
		acc := -1
		if p.Indices != nil {
			acc = *p.Indices
		} else if pos, ok := p.Attributes["POSITION"]; ok {
			acc = pos
		}
		count := 0.0
		if acc >= 0 && acc < len(d.accessors) {
			_ = json.Unmarshal(d.accessors[acc]["count"], &count)
		}
		out[i] = surfacePrim{material: -1, triangles: count / 3}
		if p.Material != nil {
			out[i].material = *p.Material
		}
	}
	return out
}

// colliderSource finds the render nodes a collider was built from: those named its base name, or failing that drawing a mesh of that name, with their descendants when they draw nothing themselves.
func (d *surfaceDoc) colliderSource(col surfaceCollider, colliders []surfaceCollider) []int {
	if col.base == "" {
		return nil
	}
	var roots []int
	for _, byMesh := range []bool{false, true} {
		for i, n := range d.nodes {
			if i == col.node || isColliderOnly(i, colliders) {
				continue
			}
			name := RawString(n, "name")
			if byMesh {
				m := d.nodeMesh(i)
				if m < 0 {
					continue
				}
				name = RawString(d.meshes[m], "name")
			}
			if strings.EqualFold(name, col.base) {
				roots = append(roots, i)
			}
		}
		if len(roots) > 0 {
			break
		}
	}
	var out []int
	seen := map[int]bool{}
	var walk func(i int)
	walk = func(i int) {
		if seen[i] || isColliderOnly(i, colliders) {
			return
		}
		seen[i] = true
		if d.nodeMesh(i) >= 0 {
			out = append(out, i)
			return
		}
		for _, c := range d.nodeChildren(i) {
			if c >= 0 && c < len(d.nodes) {
				walk(c)
			}
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

// dominant is the surface covering the most triangles of the nodes' meshes, ties going to the name first in order; a primitive without a material counts as default.
func (d *surfaceDoc) dominant(nodes []int, surfaceOf []string) string {
	area := map[string]float64{}
	for _, n := range nodes {
		m := d.nodeMesh(n)
		if m < 0 {
			continue
		}
		for _, p := range d.primitives(m) {
			s := SurfaceDefault
			if p.material >= 0 && p.material < len(surfaceOf) && surfaceOf[p.material] != "" {
				s = surfaceOf[p.material]
			}
			area[s] += max(p.triangles, 1e-9)
		}
	}
	best := SurfaceDefault
	for _, s := range SortedKeys(area) {
		if area[s] > area[best] {
			best = s
		}
	}
	return best
}

// ApplySurfaceScene points the body3d of every object of doc whose model is one of models at the physics material physMat. It returns the ids of the objects changed, in document order.
func ApplySurfaceScene(doc *sceneformat.SceneDoc, models []string, physMat string) []string {
	var ids []string
	var walk func(objs []sceneformat.ObjectDoc)
	walk = func(objs []sceneformat.ObjectDoc) {
		for i := range objs {
			o := &objs[i]
			if slices.Contains(models, path.Clean(filepath.ToSlash(o.Model))) {
				if body, ok := o.Components[sceneformat.Body3DComponentName].(map[string]any); ok {
					delete(body, "material")
					body["physicsMaterial"] = physMat
					ids = append(ids, o.ID)
				}
			}
			walk(o.Children)
		}
	}
	for li := range doc.Layers {
		walk(doc.Layers[li].Objects)
	}
	return ids
}

// surfaceSceneModels are the paths, relative to root and in slash form, a scene may place the model by: the output model's and the input model's.
func surfaceSceneModels(root string, paths ...string) []string {
	var out []string
	for _, p := range paths {
		if rel, err := surfaceRel(root, p); err == nil && !slices.Contains(out, rel) {
			out = append(out, rel)
		}
	}
	return out
}

func surfaceRel(root, p string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%s is not inside %s", p, root)
	}
	return filepath.ToSlash(rel), nil
}
