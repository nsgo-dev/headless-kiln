package scene

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/autorig"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// AssemblyDoc is the top-level Kiln *.assembly.yaml recipe that combines organic *.sculpt.yaml
// meshes (preserving skeletons and skins), hard-surface *.cad.yaml parts, standard 3D models,
// and deterministic procedural PBR materials into a single standard .glb and/or *.scene.yaml.
type AssemblyDoc struct {
	Version int    `yaml:"version"`
	Name    string `yaml:"name"`
	// Params and Seed are as a sculpt file's: named numbers and the key of rand calls, which kiln assemble -param and -seed replace. A set seed also replaces the seed of every sculpt part.
	Params map[string]float64 `yaml:"params,omitempty"`
	Seed   *int64             `yaml:"seed,omitempty"`
	// Palette is a .hex palette file, relative to this file, holding every colour the file may write; kiln check, kiln assemble and pkg/kiln builds enforce it (LintPalette).
	Palette   string                      `yaml:"palette,omitempty"`
	Materials map[string]AssemblyMaterial `yaml:"materials,omitempty"`
	Parts     []AssemblyPart              `yaml:"parts"`
}

// AssemblyMaterial declares a deterministic procedural PBR material, a preset or a *.texture.yaml layer stack, reusable across assembly parts.
type AssemblyMaterial struct {
	Preset  string `yaml:"preset,omitempty"`
	Texture string `yaml:"texture,omitempty"`
	// TileSize is the metres one repeat covers across the texture's width on a part (DefaultTileSize when unset); 0 stretches one repeat over the part's UV atlas.
	TileSize *float64 `yaml:"tileSize,omitempty"`
	// Strip names the strip of a trim sheet texture every part with the material maps onto, in place of tiling.
	Strip        string      `yaml:"strip,omitempty"`
	Size         *TexPair    `yaml:"size,omitempty"`
	Seed         int64       `yaml:"seed,omitempty"`
	Scale        float64     `yaml:"scale,omitempty"`
	Color        string      `yaml:"color,omitempty"`
	WearColor    string      `yaml:"wearColor,omitempty"`
	GrimeColor   string      `yaml:"grimeColor,omitempty"`
	Roughness    *[2]float64 `yaml:"roughness,omitempty"`
	Metallic     *float64    `yaml:"metallic,omitempty"`
	Bump         *float64    `yaml:"bump,omitempty"`
	EdgeWear     *float64    `yaml:"edgeWear,omitempty"`
	CreviceGrime *float64    `yaml:"creviceGrime,omitempty"`
}

// AssemblyPart is one organic sculpt, hard-surface CAD assembly, or 3D model placed into the hybrid scene.
type AssemblyPart struct {
	ID               string      `yaml:"id"`
	Sculpt           string      `yaml:"sculpt,omitempty"`
	CAD              string      `yaml:"cad,omitempty"`
	Model            string      `yaml:"model,omitempty"`
	AttachTo         string      `yaml:"attachTo,omitempty"`
	Pos              [3]float64  `yaml:"pos,omitempty"`
	Rot              [3]float64  `yaml:"rot,omitempty"` // pitch (X), yaw (Y), roll (Z) in radians
	Scale            *[3]float64 `yaml:"scale,omitempty"`
	Material         string      `yaml:"material,omitempty"`
	BakePBR          bool        `yaml:"bakePBR,omitempty"`
	TexSize          int         `yaml:"texSize,omitempty"`
	HideMaterials    []string    `yaml:"hideMaterials,omitempty"`
	ConformTo        string      `yaml:"conformTo,omitempty"`
	ConformOffset    float64     `yaml:"conformOffset,omitempty"`
	TransferSkinFrom string      `yaml:"transferSkinFrom,omitempty"`
	ReferenceOnly    bool        `yaml:"referenceOnly,omitempty"`
	// MergeByMaterial, on unless set to false, merges a cad part's static sub-parts into one mesh per material (MergeAssemblyByMaterial).
	MergeByMaterial *bool `yaml:"mergeByMaterial,omitempty"`
	// Params override the cad or sculpt file's top-level params, so one file can be placed at several sizes.
	Params map[string]float64 `yaml:"params,omitempty"`
	// Build sets how a sculpt part is built, as kiln sculpt's flags of the same names do.
	Build *AssemblyBuild `yaml:"build,omitempty"`
	// Shapes adds morph targets to the part, in its own coordinates, before it joins the assembly.
	Shapes []AssemblyShape `yaml:"shapes,omitempty"`
	// AutoRig fits a skeleton to the part and skins it at build time, as kiln rig does, so later parts can transferSkinFrom or attachTo it.
	AutoRig *AssemblyAutoRig `yaml:"autoRig,omitempty"`
}

// AssemblyShape is one entry of a part's shapes: a preset set generated on the part's face (AddFaceShapes), or a named morph target moving soft regions of the part.
type AssemblyShape struct {
	Preset  string                `yaml:"preset,omitempty"`
	Name    string                `yaml:"name,omitempty"`
	Regions []AssemblyShapeRegion `yaml:"regions,omitempty"`
}

// AssemblyShapeRegion moves every point of the part within radius of center by move, in full at the centre and fading smoothly to nothing at the radius.
type AssemblyShapeRegion struct {
	Center [3]float64 `yaml:"center"`
	Radius float64    `yaml:"radius"`
	Move   [3]float64 `yaml:"move"`
}

// AssemblyAutoRig is a part's kiln rig settings; an unset one keeps kiln rig's default.
type AssemblyAutoRig struct {
	Template  string                `yaml:"template,omitempty"`
	Up        string                `yaml:"up,omitempty"`
	Front     string                `yaml:"front,omitempty"`
	Voxels    int                   `yaml:"voxels,omitempty"`
	Orient    string                `yaml:"orient,omitempty"`
	Landmarks map[string][3]float64 `yaml:"landmarks,omitempty"`
}

// problems lists what is wrong with the rig settings, each beginning with the key it is about.
func (r *AssemblyAutoRig) problems() []string {
	var out []string
	names := autorig.TemplateLandmarks(r.template())
	if names == nil {
		out = append(out, fmt.Sprintf("template must be %s, got %q", strings.Join(autorig.Templates, " or "), r.Template))
	}
	if _, err := RigTurn(r.Up, r.Front); err != nil {
		out = append(out, "up, front: "+err.Error())
	}
	if r.Voxels != 0 && (r.Voxels < autorig.MinResolution || r.Voxels > autorig.MaxResolution) {
		out = append(out, fmt.Sprintf("voxels must be %d to %d, got %d", autorig.MinResolution, autorig.MaxResolution, r.Voxels))
	}
	if r.Orient != "" && r.Orient != "world" && r.Orient != "bone" {
		out = append(out, fmt.Sprintf("orient must be world or bone, got %q", r.Orient))
	}
	for _, name := range slices.Sorted(maps.Keys(r.Landmarks)) {
		if names != nil && !slices.Contains(names, name) {
			out = append(out, fmt.Sprintf("landmarks.%s is not a %s landmark (want one of %s)", name, r.template(), strings.Join(names, ", ")))
		}
		for _, c := range r.Landmarks[name] {
			if math.IsNaN(c) || math.IsInf(c, 0) {
				out = append(out, fmt.Sprintf("landmarks.%s must be finite", name))
				break
			}
		}
	}
	return out
}

func (r *AssemblyAutoRig) template() string {
	if r.Template == "" {
		return autorig.TemplateHumanoid
	}
	return r.Template
}

// AssemblyBuild is a sculpt part's kiln sculpt build settings; an unset one keeps kiln sculpt's default.
type AssemblyBuild struct {
	Resolution int     `yaml:"resolution,omitempty"`
	Smooth     *int    `yaml:"smooth,omitempty"`
	Decimate   float64 `yaml:"decimate,omitempty"`
	TargetTris int     `yaml:"targetTris,omitempty"`
	// ColorTexture, NormalMap, AOMap and ORMMap are auto, off or a texture size, one size shared by all.
	ColorTexture string   `yaml:"colorTexture,omitempty"`
	NormalMap    string   `yaml:"normalMap,omitempty"`
	AOMap        string   `yaml:"aoMap,omitempty"`
	ORMMap       string   `yaml:"ormMap,omitempty"`
	AORadius     float64  `yaml:"aoRadius,omitempty"`
	AOStrength   *float64 `yaml:"aoStrength,omitempty"`
	Pose         string   `yaml:"pose,omitempty"`
}

// ParseAssembly strictly decodes and validates a *.assembly.yaml document.
func ParseAssembly(path string, raw []byte) (*AssemblyDoc, []diag.Diagnostic) {
	return ParseAssemblyVars(path, raw, Vars{})
}

// ParseAssemblyVars is ParseAssembly with v replacing the file's params and seed.
func ParseAssemblyVars(path string, raw []byte, v Vars) (*AssemblyDoc, []diag.Diagnostic) {
	var doc AssemblyDoc
	if ds := decodeStrict(path, "assembly", raw, &doc, &v); ds != nil {
		return nil, ds
	}
	if v.Seed != nil {
		doc.Seed = v.Seed
	}

	var ds []diag.Diagnostic
	addErr := func(msg, fix string) {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeSchema,
			Stage:    diag.StageSchema,
			File:     path,
			Message:  msg,
			Fix:      fix,
		})
	}

	if doc.Version != 1 {
		addErr(fmt.Sprintf("assembly version must be 1, got %d", doc.Version), "set version: 1")
	}

	// Validate declared procedural materials in sorted key order for determinism.
	matNames := make([]string, 0, len(doc.Materials))
	for k := range doc.Materials {
		matNames = append(matNames, k)
	}
	sort.Strings(matNames)
	for _, mName := range matNames {
		m := doc.Materials[mName]
		switch {
		case m.Texture != "" && m.Preset != "":
			addErr(fmt.Sprintf("materials.%s: set preset or texture, not both", mName), "keep the preset or the *.texture.yaml path")
		case m.Texture != "":
			if l := strings.ToLower(m.Texture); !strings.HasSuffix(l, ".texture.yaml") && !strings.HasSuffix(l, ".texture.yml") {
				addErr(fmt.Sprintf("materials.%s.texture must name a *.texture.yaml file, got %q", mName, m.Texture), "point texture at a *.texture.yaml layer stack, relative to this file")
			}
			for _, f := range []struct {
				key string
				set bool
			}{{"color", m.Color != ""}, {"roughness", m.Roughness != nil}, {"metallic", m.Metallic != nil}} {
				if f.set {
					addErr(fmt.Sprintf("materials.%s.%s applies to a preset; set it in %s instead", mName, f.key, m.Texture), "move "+f.key+" into the texture file")
				}
			}
		default:
			if _, err := ParseProcTexPreset(m.Preset); err != nil {
				addErr(fmt.Sprintf("materials.%s: %v", mName, err), "set texture: to a *.texture.yaml file, or preset: to one of "+strings.Join(ProcTexPresets(), ", "))
			}
		}
		if m.Size != nil && (!IsValidTextureSize(m.Size[0]) || !IsValidTextureSize(m.Size[1])) {
			addErr(fmt.Sprintf("materials.%s.size must be powers of two in 64..%d, got %v", mName, MaxTextureSize, *m.Size), "use 64, 128, 256, 512, 1024, 2048 or 4096, or [width, height] of those")
		}
		if m.Strip != "" && m.Texture == "" {
			addErr(fmt.Sprintf("materials.%s.strip needs texture: a *.texture.yaml trim sheet with strips", mName), "set texture: to the trim sheet, or drop strip")
		}
		if m.Strip != "" && m.TileSize != nil {
			addErr(fmt.Sprintf("materials.%s: strip maps faces onto the strip at its own aspect, so tileSize does not apply", mName), "drop tileSize")
		}
		if m.TileSize != nil && (math.IsNaN(*m.TileSize) || math.IsInf(*m.TileSize, 0) || *m.TileSize < 0) {
			addErr(fmt.Sprintf("materials.%s.tileSize must be a non-negative number of metres, got %v", mName, *m.TileSize), "set the metres one repeat covers, or 0 to stretch it over the part's UV atlas")
		}
		if m.Scale < 0 || math.IsNaN(m.Scale) || math.IsInf(m.Scale, 0) {
			addErr(fmt.Sprintf("materials.%s.scale must be positive, got %v", mName, m.Scale), "omit scale or set a positive number")
		}
		if m.Color != "" {
			if _, err := ParseHexColorRGB(m.Color); err != nil {
				addErr(fmt.Sprintf("materials.%s.color: %v", mName, err), "use a CSS hex color like '#3b5998'")
			}
		}
		if m.WearColor != "" {
			if _, err := ParseHexColorRGB(m.WearColor); err != nil {
				addErr(fmt.Sprintf("materials.%s.wearColor: %v", mName, err), "use a CSS hex color like '#c8cdd4'")
			}
		}
		if m.GrimeColor != "" {
			if _, err := ParseHexColorRGB(m.GrimeColor); err != nil {
				addErr(fmt.Sprintf("materials.%s.grimeColor: %v", mName, err), "use a CSS hex color like '#241f1b'")
			}
		}
		if m.Metallic != nil && (*m.Metallic < 0 || *m.Metallic > 1 || math.IsNaN(*m.Metallic)) {
			addErr(fmt.Sprintf("materials.%s.metallic must be in [0, 1]", mName), "set metallic between 0 and 1")
		}
		if m.Bump != nil && (*m.Bump < 0 || math.IsNaN(*m.Bump)) {
			addErr(fmt.Sprintf("materials.%s.bump must be non-negative", mName), "set bump >= 0")
		}
		if m.EdgeWear != nil && (*m.EdgeWear < 0 || *m.EdgeWear > 1 || math.IsNaN(*m.EdgeWear)) {
			addErr(fmt.Sprintf("materials.%s.edgeWear must be in [0, 1]", mName), "set edgeWear between 0 and 1")
		}
		if m.CreviceGrime != nil && (*m.CreviceGrime < 0 || *m.CreviceGrime > 1 || math.IsNaN(*m.CreviceGrime)) {
			addErr(fmt.Sprintf("materials.%s.creviceGrime must be in [0, 1]", mName), "set creviceGrime between 0 and 1")
		}
	}

	if len(doc.Parts) == 0 {
		addErr("assembly must declare at least one part", "add a part under parts:")
	}

	seenIDs := make(map[string]bool, len(doc.Parts))
	for i, p := range doc.Parts {
		id := strings.TrimSpace(p.ID)
		if id == "" {
			addErr(fmt.Sprintf("parts[%d]: id is required", i), "give every part a unique id")
		} else if seenIDs[id] {
			addErr(fmt.Sprintf("parts[%d]: duplicate part id %q", i, id), "use distinct part ids")
		} else {
			seenIDs[id] = true
		}

		sources := 0
		if strings.TrimSpace(p.Sculpt) != "" {
			sources++
		}
		if strings.TrimSpace(p.CAD) != "" {
			sources++
		}
		if strings.TrimSpace(p.Model) != "" {
			sources++
		}
		if sources != 1 {
			addErr(fmt.Sprintf("parts[%d] (%s): specify exactly one of sculpt, cad or model", i, id), "set one source path per part")
		}
		if p.Material != "" {
			if _, ok := doc.Materials[p.Material]; !ok {
				// Allow using a built-in preset name directly as a shorthand too.
				if _, perr := ParseProcTexPreset(p.Material); perr != nil {
					addErr(fmt.Sprintf("parts[%d] (%s): unknown material %q", i, id, p.Material), "declare it under materials: or use a built-in preset name")
				}
			}
		}
		if p.TexSize != 0 && !IsValidTextureSize(p.TexSize) {
			addErr(fmt.Sprintf("parts[%d] (%s): texSize must be a power of two in 64..%d, got %d", i, id, MaxTextureSize, p.TexSize), "use 64, 128, 256, 512, 1024, 2048 or 4096")
		}
		if p.Scale != nil {
			for axis, sv := range p.Scale {
				if sv == 0 || math.IsNaN(sv) || math.IsInf(sv, 0) {
					addErr(fmt.Sprintf("parts[%d] (%s): scale[%d] must be finite and non-zero", i, id, axis), "use positive scale factors")
				}
			}
		}
		if len(p.Params) > 0 && strings.TrimSpace(p.CAD) == "" && strings.TrimSpace(p.Sculpt) == "" {
			addErr(fmt.Sprintf("parts[%d] (%s): params is only supported on cad and sculpt parts", i, id), "remove params or set cad: or sculpt:")
		}
		for _, k := range slices.Sorted(maps.Keys(p.Params)) {
			if v := p.Params[k]; math.IsNaN(v) || math.IsInf(v, 0) {
				addErr(fmt.Sprintf("parts[%d] (%s): params.%s must be finite", i, id, k), "set a number in the cad file's units")
			}
		}
		if p.Build != nil {
			if strings.TrimSpace(p.Sculpt) == "" {
				addErr(fmt.Sprintf("parts[%d] (%s): build is only supported on sculpt parts", i, id), "remove build or set sculpt:")
			} else {
				for _, msg := range p.Build.problems() {
					addErr(fmt.Sprintf("parts[%d] (%s): build.%s", i, id, msg), "use a value kiln sculpt's flag of the same name takes; see kiln sculpt -h")
				}
			}
		}
		if p.AutoRig != nil {
			for _, msg := range p.AutoRig.problems() {
				addErr(fmt.Sprintf("parts[%d] (%s): autoRig.%s", i, id, msg), "use a value kiln rig's flag of the same name takes; see kiln rig -h")
			}
			if strings.TrimSpace(p.TransferSkinFrom) != "" || strings.TrimSpace(p.AttachTo) != "" {
				addErr(fmt.Sprintf("parts[%d] (%s): autoRig skins the part to a skeleton of its own, so it cannot also take transferSkinFrom or attachTo", i, id), "drop autoRig, or transferSkinFrom and attachTo")
			}
		}
		if p.MergeByMaterial != nil && strings.TrimSpace(p.CAD) == "" {
			addErr(fmt.Sprintf("parts[%d] (%s): mergeByMaterial is only supported on cad parts", i, id), "remove mergeByMaterial or set cad:")
		}
		if len(p.HideMaterials) > 0 && strings.TrimSpace(p.Model) == "" {
			addErr(fmt.Sprintf("parts[%d] (%s): hideMaterials is only supported on model parts", i, id), "remove hideMaterials or set model:")
		}
		if math.IsNaN(p.ConformOffset) || math.IsInf(p.ConformOffset, 0) || p.ConformOffset < 0 {
			addErr(fmt.Sprintf("parts[%d] (%s): conformOffset must be finite and >= 0", i, id), "set a non-negative clearance in metres (e.g. 0.008)")
		}
		if p.ConformOffset > 0 && strings.TrimSpace(p.ConformTo) == "" {
			addErr(fmt.Sprintf("parts[%d] (%s): conformOffset requires conformTo", i, id), "set conformTo: <earlierPartID>")
		}
		if ct := strings.TrimSpace(p.ConformTo); ct != "" {
			if ct == id || !seenIDs[ct] {
				addErr(fmt.Sprintf("parts[%d] (%s): conformTo target %q must reference an earlier part id", i, id, ct), "declare the reference part before this part")
			}
		}
		for _, msg := range assemblyShapeProblems(p.Shapes) {
			addErr(fmt.Sprintf("parts[%d] (%s): %s", i, id, msg), "give each shape preset: visemes or arkit, or a unique name: with regions: of center, radius > 0 and move")
		}
		if ts := strings.TrimSpace(p.TransferSkinFrom); ts != "" {
			if ts == id || !seenIDs[ts] {
				addErr(fmt.Sprintf("parts[%d] (%s): transferSkinFrom target %q must reference an earlier part id", i, id, ts), "declare the rigged source part before this part")
			}
			if strings.TrimSpace(p.AttachTo) != "" {
				addErr(fmt.Sprintf("parts[%d] (%s): cannot combine transferSkinFrom with attachTo", i, id), "use attachTo for rigid single-bone attachments or transferSkinFrom for multi-bone skinned garments")
			}
		}
	}

	if len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	return &doc, nil
}

// assemblyShapeProblems lists what is wrong with a part's shapes, each beginning with the key it is about.
func assemblyShapeProblems(shapes []AssemblyShape) []string {
	var out []string
	names := map[string]bool{}
	presets := map[string]bool{}
	finite := func(v ...float64) bool {
		for _, x := range v {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return false
			}
		}
		return true
	}
	for j, sh := range shapes {
		key := fmt.Sprintf("shapes[%d]", j)
		switch {
		case sh.Preset != "" && (sh.Name != "" || len(sh.Regions) > 0):
			out = append(out, key+": set preset, or name and regions, not both")
		case sh.Preset != "":
			if !slices.Contains(FaceShapeSets, sh.Preset) {
				out = append(out, fmt.Sprintf("%s.preset must be %s, got %q", key, strings.Join(FaceShapeSets, " or "), sh.Preset))
			} else if presets[sh.Preset] {
				out = append(out, fmt.Sprintf("%s.preset %q is given twice", key, sh.Preset))
			}
			presets[sh.Preset] = true
		default:
			if !morphNameRE.MatchString(sh.Name) {
				out = append(out, fmt.Sprintf("%s.name must be letters, digits, _, . and -, got %q", key, sh.Name))
			} else if names[sh.Name] {
				out = append(out, fmt.Sprintf("%s.name %q is given twice", key, sh.Name))
			}
			names[sh.Name] = true
			if len(sh.Regions) == 0 {
				out = append(out, key+".regions must list at least one region")
			}
			for k, r := range sh.Regions {
				if !finite(r.Radius) || r.Radius <= 0 {
					out = append(out, fmt.Sprintf("%s.regions[%d].radius must be positive, got %v", key, k, r.Radius))
				}
				if !finite(r.Center[:]...) || !finite(r.Move[:]...) {
					out = append(out, fmt.Sprintf("%s.regions[%d]: center and move must be finite", key, k))
				}
			}
		}
	}
	for _, set := range []struct {
		preset string
		names  []string
	}{{"visemes", VisemeShapeNames}, {"arkit", ARKitShapeNames}} {
		if !presets[set.preset] {
			continue
		}
		for _, n := range set.names {
			if names[n] {
				out = append(out, fmt.Sprintf("shapes: %q is also a name the %s preset adds", n, set.preset))
			}
		}
	}
	return out
}

var morphNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ApplyAssemblyShapes adds a part's shapes to its built scene, in order, in the part's own coordinates.
func ApplyAssemblyShapes(b *scenemodel.Built, shapes []AssemblyShape) error {
	for _, sh := range shapes {
		if sh.Preset != "" {
			if _, _, err := AddFaceShapes(b, []string{sh.Preset}); err != nil {
				return fmt.Errorf("shape preset %s: %w", sh.Preset, err)
			}
			continue
		}
		regions := make([]ShapeRegion, len(sh.Regions))
		for i, r := range sh.Regions {
			regions[i] = ShapeRegion{Center: r.Center, Radius: r.Radius, Move: r.Move}
		}
		if _, err := AddShapeDeltas(b, []ShapeDelta{{Name: sh.Name, Delta: RegionShapeDelta(regions)}}, false); err != nil {
			return fmt.Errorf("shape %s: %w", sh.Name, err)
		}
	}
	return nil
}

// problems lists what is wrong with the build settings, each beginning with the key it is about.
func (b *AssemblyBuild) problems() []string {
	var out []string
	if b.Resolution != 0 && (b.Resolution < SculptMinResolution || b.Resolution > SculptMaxResolution) {
		out = append(out, fmt.Sprintf("resolution must be between %d and %d, got %d", SculptMinResolution, SculptMaxResolution, b.Resolution))
	}
	if b.Smooth != nil && (*b.Smooth < 0 || *b.Smooth > 50) {
		out = append(out, fmt.Sprintf("smooth must be between 0 and 50, got %d", *b.Smooth))
	}
	if b.Decimate != 0 && (math.IsNaN(b.Decimate) || b.Decimate <= 0 || b.Decimate >= 1) {
		out = append(out, fmt.Sprintf("decimate must be in (0, 1), got %v", b.Decimate))
	}
	if b.TargetTris < 0 {
		out = append(out, fmt.Sprintf("targetTris must be non-negative, got %d", b.TargetTris))
	}
	if b.Decimate != 0 && b.TargetTris != 0 {
		out = append(out, "decimate and targetTris cannot be used together")
	}
	shared, sharedKey := 0, ""
	for _, m := range []struct{ key, v string }{{"colorTexture", b.ColorTexture}, {"normalMap", b.NormalMap}, {"aoMap", b.AOMap}, {"ormMap", b.ORMMap}} {
		switch m.v {
		case "", "auto", "off":
			continue
		}
		n, err := strconv.Atoi(m.v)
		if err != nil || !IsValidBakeSize(n) {
			out = append(out, fmt.Sprintf("%s must be auto, off or a power of two from 64 to %d, got %q", m.key, MaxTextureSize, m.v))
			continue
		}
		if shared > 0 && n != shared {
			out = append(out, fmt.Sprintf("%s %d and %s %d must be the same size: the baked textures share one UV atlas", sharedKey, shared, m.key, n))
		}
		shared, sharedKey = n, m.key
	}
	if math.IsNaN(b.AORadius) || math.IsInf(b.AORadius, 0) || b.AORadius < 0 {
		out = append(out, fmt.Sprintf("aoRadius must be non-negative, got %v", b.AORadius))
	}
	if b.AOStrength != nil && (math.IsNaN(*b.AOStrength) || *b.AOStrength < 0 || *b.AOStrength > 1) {
		out = append(out, fmt.Sprintf("aoStrength must be between 0 and 1, got %v", *b.AOStrength))
	}
	return out
}

// AssemblyMaterialOptions returns the texture options and tile size of the material a part names: an entry of doc's materials, or a preset name used directly (512 texels, DefaultTileSize). read returns the path and contents of the *.texture.yaml an entry's texture names, relative to the assembly.
func AssemblyMaterialOptions(doc *AssemblyDoc, name string, read func(rel string) (string, []byte, error)) (ProcTexOptions, TileOptions, error) {
	m, ok := doc.Materials[name]
	if !ok {
		preset, err := ParseProcTexPreset(name)
		if err != nil {
			return ProcTexOptions{}, TileOptions{}, err
		}
		return ProcTexOptions{Preset: preset, Size: 512, Scale: 1}, TileOptions{TileSize: DefaultTileSize}, nil
	}
	tile := TileOptions{TileSize: DefaultTileSize, Strip: m.Strip}
	if m.TileSize != nil {
		tile.TileSize = *m.TileSize
	}
	if m.Texture == "" {
		opts, err := ProcTexOptionsFromAssembly(m)
		return opts, tile, err
	}
	path, raw, err := read(m.Texture)
	if err != nil {
		return ProcTexOptions{}, TileOptions{}, err
	}
	st, ds := ParseTexture(path, raw)
	if len(ds) > 0 {
		return ProcTexOptions{}, TileOptions{}, errors.New(ds[0].String())
	}
	if err := st.ResolveStrips(func(rel string) (string, []byte, error) {
		if !filepath.IsAbs(rel) {
			rel = pathpkg.Join(pathpkg.Dir(filepath.ToSlash(m.Texture)), filepath.ToSlash(rel))
		}
		return read(rel)
	}); err != nil {
		return ProcTexOptions{}, TileOptions{}, err
	}
	if m.Strip != "" && !st.IsTrimSheet() {
		return ProcTexOptions{}, TileOptions{}, fmt.Errorf("strip %q: %s has no strips", m.Strip, m.Texture)
	}
	opts, err := ProcTexOptionsFromAssembly(m)
	opts.Stack = st
	return opts, tile, err
}

// AssemblyMaterialKey identifies the texture a part's material synthesizes, so materials that differ only in how they map it, their strip or tile size, share one synthesis.
func AssemblyMaterialKey(doc *AssemblyDoc, name string) string {
	m, ok := doc.Materials[name]
	if !ok {
		return name
	}
	m.Strip, m.TileSize = "", nil
	key, _ := json.Marshal(m)
	return string(key)
}

// ProcTexOptionsFromAssembly converts an AssemblyMaterial's preset, or with a texture file only its overrides, into ProcTexOptions; the caller sets Stack from the texture file.
func ProcTexOptionsFromAssembly(m AssemblyMaterial) (ProcTexOptions, error) {
	opts := ProcTexOptions{
		Seed:         m.Seed,
		Scale:        m.Scale,
		Roughness:    m.Roughness,
		Metallic:     m.Metallic,
		BumpStrength: m.Bump,
		EdgeWear:     m.EdgeWear,
		CreviceGrime: m.CreviceGrime,
	}
	if m.Texture == "" {
		preset, err := ParseProcTexPreset(m.Preset)
		if err != nil {
			return ProcTexOptions{}, err
		}
		opts.Preset = preset
	}
	if m.Size != nil {
		opts.Size, opts.Height = m.Size[0], m.Size[1]
	}
	if m.Color != "" {
		c, err := ParseHexColorRGB(m.Color)
		if err != nil {
			return ProcTexOptions{}, err
		}
		opts.BaseColor = &c
	}
	if m.WearColor != "" {
		c, err := ParseHexColorRGB(m.WearColor)
		if err != nil {
			return ProcTexOptions{}, err
		}
		opts.SecondaryColor = &c
	}
	if m.GrimeColor != "" {
		c, err := ParseHexColorRGB(m.GrimeColor)
		if err != nil {
			return ProcTexOptions{}, err
		}
		opts.GrimeColor = &c
	}
	return opts, nil
}

// LoadedAssemblyPart pairs an AssemblyPart specification with its compiled *Scene.
type LoadedAssemblyPart struct {
	Spec  AssemblyPart
	Scene *Scene
}

// AssemblyAttachment records one hard-surface/model attachment to a skeleton joint or scene node.
type AssemblyAttachment struct {
	Part     string `json:"part"`
	AttachTo string `json:"attachTo"`
}

// MergeAssemblyParts combines multiple compiled parts (organic sculpts with optional skins,
// hard-surface CAD assemblies, and standard models) into one unified *Scene with preserved
// skeletons, skins, PBR materials, and parent-child bone attachments. Identical materials
// share one MaterialID, and the Scene's MaterialNames carry the parts' own names for them.
// A part with autoRig is rigged first (AutoRigAssemblyPart), and what the fit guessed is
// returned as diagnostics on file.
func MergeAssemblyParts(file, name string, parts []LoadedAssemblyPart) (*Scene, []AssemblyAttachment, []diag.Diagnostic, error) {
	if name == "" {
		name = "assembly"
	}
	root := scene3d.NewNode("main")
	merged := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node),
	}

	nodesByName := map[string]*scene3d.Node{"main": root}
	partDrawables := make(map[string][]*scenemodel.Drawable, len(parts))
	partSkins := make(map[string]*scenemodel.Skin, len(parts))
	partBVHs := make(map[string]*garmentSurfaceBVH)
	getPartBVH := func(id string) *garmentSurfaceBVH {
		if bvh, ok := partBVHs[id]; ok {
			return bvh
		}
		bvh := buildGarmentSurfaceBVH(partDrawables[id])
		partBVHs[id] = bvh
		return bvh
	}
	var attachments []AssemblyAttachment
	var ds []diag.Diagnostic
	// drawableNames holds the material names of the part each drawable came from, by its MaterialID there.
	drawableNames := map[*scenemodel.Drawable]map[uint32]string{}

	indexTree := func(n *scene3d.Node) {
		n.Walk(func(cur *scene3d.Node) bool {
			if cur.Name != "" {
				if _, exists := nodesByName[cur.Name]; !exists {
					nodesByName[cur.Name] = cur
				}
			}
			return true
		})
	}

	for i, lp := range parts {
		if lp.Scene == nil || lp.Scene.Built == nil {
			return nil, nil, nil, fmt.Errorf("assembly part %q has no built scene", lp.Spec.ID)
		}
		if lp.Spec.AutoRig != nil {
			rds, err := AutoRigAssemblyPart(lp.Scene, lp.Spec, file, i)
			ds = append(ds, rds...)
			if err != nil {
				return nil, nil, ds, err
			}
		}
		if err := ApplyAssemblyShapes(lp.Scene.Built, lp.Spec.Shapes); err != nil {
			return nil, nil, ds, fmt.Errorf("assembly part %q: %w", lp.Spec.ID, err)
		}
		parent := root
		if lp.Spec.AttachTo != "" {
			target, ok := nodesByName[lp.Spec.AttachTo]
			if !ok {
				return nil, nil, nil, fmt.Errorf("assembly part %q: attachTo target %q not found in earlier parts", lp.Spec.ID, lp.Spec.AttachTo)
			}
			parent = target
			attachments = append(attachments, AssemblyAttachment{
				Part:     lp.Spec.ID,
				AttachTo: lp.Spec.AttachTo,
			})
		}

		// Create a dedicated transform wrapper node for this part under parent.
		partNode := scene3d.NewNode(lp.Spec.ID)
		partNode.SetPosition(math3d.Vec3{
			X: float32(lp.Spec.Pos[0]),
			Y: float32(lp.Spec.Pos[1]),
			Z: float32(lp.Spec.Pos[2]),
		})
		if lp.Spec.Rot != [3]float64{} {
			partNode.SetRotation(math3d.QuatFromEuler(
				float32(lp.Spec.Rot[0]),
				float32(lp.Spec.Rot[1]),
				float32(lp.Spec.Rot[2]),
			))
		}
		if lp.Spec.Scale != nil {
			partNode.SetScale(math3d.Vec3{
				X: float32(lp.Spec.Scale[0]),
				Y: float32(lp.Spec.Scale[1]),
				Z: float32(lp.Spec.Scale[2]),
			})
		}
		if err := parent.AddChild(partNode); err != nil {
			return nil, nil, nil, fmt.Errorf("assembly part %q: attach node: %w", lp.Spec.ID, err)
		}
		merged.Objects[lp.Spec.ID] = partNode
		nodesByName[lp.Spec.ID] = partNode

		// Collect top-level layer roots from the part scene in deterministic key order.
		sb := lp.Scene.Built
		layerNames := make([]string, 0, len(sb.Layers))
		for ln := range sb.Layers {
			layerNames = append(layerNames, ln)
		}
		sort.Strings(layerNames)
		for _, ln := range layerNames {
			layerNode := sb.Layers[ln]
			if layerNode == nil {
				continue
			}
			children := append([]*scene3d.Node(nil), layerNode.Children()...)
			for _, ch := range children {
				if err := ch.SetParent(partNode, false); err != nil {
					return nil, nil, nil, fmt.Errorf("assembly part %q: reparent child %q: %w", lp.Spec.ID, ch.Name, err)
				}
				indexTree(ch)
			}
		}

		// Copy objects map entries (preserving unique names).
		objNames := make([]string, 0, len(sb.Objects))
		for on := range sb.Objects {
			objNames = append(objNames, on)
		}
		sort.Strings(objNames)
		for _, on := range objNames {
			if _, exists := merged.Objects[on]; !exists {
				merged.Objects[on] = sb.Objects[on]
			}
		}

		// Copy drawables and skins.
		var curDrawables []*scenemodel.Drawable
		for _, d := range sb.Drawables {
			if d == nil {
				continue
			}
			curDrawables = append(curDrawables, d)
		}
		partDrawables[lp.Spec.ID] = curDrawables
		var primarySkin *scenemodel.Skin
		for _, sk := range sb.Skins {
			if sk != nil {
				primarySkin = sk
				break
			}
		}
		if primarySkin == nil {
			for _, d := range curDrawables {
				if d.Skin != nil {
					primarySkin = d.Skin
					break
				}
			}
		}
		if primarySkin != nil {
			partSkins[lp.Spec.ID] = primarySkin
		}

		// Optional surface-conform clearance pass against an earlier reference part.
		if ct := strings.TrimSpace(lp.Spec.ConformTo); ct != "" {
			targetBVH := getPartBVH(ct)
			if targetBVH == nil || len(targetBVH.tris) == 0 {
				return nil, nil, nil, fmt.Errorf("assembly part %q: conformTo target %q has no triangle geometry", lp.Spec.ID, ct)
			}
			conformDrawablesToSurface(curDrawables, targetBVH, lp.Spec.ConformOffset)
		}

		// Optional BVH nearest-surface skin weight transfer from an earlier rigged part.
		if ts := strings.TrimSpace(lp.Spec.TransferSkinFrom); ts != "" {
			targetSkin := partSkins[ts]
			targetBVH := getPartBVH(ts)
			if targetSkin == nil || targetBVH == nil || !targetBVH.hasSkin {
				return nil, nil, nil, fmt.Errorf("assembly part %q: transferSkinFrom target %q has no rigged skin", lp.Spec.ID, ts)
			}
			if err := transferSkinToDrawables(root, curDrawables, targetSkin, targetBVH); err != nil {
				return nil, nil, nil, fmt.Errorf("assembly part %q: %w", lp.Spec.ID, err)
			}
			partSkins[lp.Spec.ID] = targetSkin
		}

		if !lp.Spec.ReferenceOnly {
			merged.Drawables = append(merged.Drawables, curDrawables...)
			for _, d := range curDrawables {
				drawableNames[d] = lp.Scene.MaterialNames
			}
		}
		for _, sk := range sb.Skins {
			if sk == nil {
				continue
			}
			merged.Skins = append(merged.Skins, sk)
		}
	}

	// Assign deterministic MeshIDs, and MaterialIDs that identical materials share, so the export writes each once; a shared material takes the name of the first part using it that Kiln named.
	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1
	matIDs := map[scenemodel.Material]uint32{}
	matNames := map[uint32]string{}
	for _, d := range merged.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			p.MeshID = nextMeshID
			nextMeshID++
			id, ok := matIDs[p.Material]
			if !ok {
				id = nextMatID
				nextMatID++
				matIDs[p.Material] = id
			}
			if name, named := drawableNames[d][p.MaterialID]; named && matNames[id] == "" {
				matNames[id] = name
			}
			p.MaterialID = id
		}
	}
	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = int(nextMatID - 1)

	if len(merged.Drawables) == 0 {
		return nil, nil, nil, errors.New("assembly produced no drawable geometry")
	}
	return &Scene{Path: name + ".assembly.yaml", Built: merged, MaterialNames: matNames}, attachments, ds, nil
}

// AutoRigAssemblyPart rigs sc, the built part spec at index i of the assembly file, with spec.AutoRig, joining the joints to the part's first object (by name) at the top of a layer, and returns what the fit guessed as diagnostics on the part's autoRig field; a fit that fails is an error.
func AutoRigAssemblyPart(sc *Scene, spec AssemblyPart, file string, i int) ([]diag.Diagnostic, error) {
	r := spec.AutoRig
	field := fmt.Sprintf("parts[%d].autoRig", i)
	tops := map[*scene3d.Node]bool{}
	for _, l := range sc.Built.Layers {
		tops[l] = true
	}
	root := ""
	for _, id := range slices.Sorted(maps.Keys(sc.Built.Objects)) {
		if n := sc.Built.Objects[id]; n != nil && tops[n.Parent()] {
			root = id
			break
		}
	}
	if root == "" {
		return nil, fmt.Errorf("assembly part %q: autoRig: the part has no object to join the joints to", spec.ID)
	}
	rep, err := AutoRig(sc, root, AutoRigOptions{Template: r.Template, Up: r.Up, Front: r.Front, Resolution: r.Voxels, Landmarks: r.Landmarks, OrientBone: r.Orient == "bone"})
	if err != nil {
		return nil, fmt.Errorf("assembly part %q: autoRig: %w; set the landmarks the fit could not find under autoRig.landmarks", spec.ID, err)
	}
	var ds []diag.Diagnostic
	for _, w := range rep.Warnings {
		d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRigLandmarkEstimated, Stage: diag.StageMesh, File: file, Object: spec.ID, Field: field, Message: fmt.Sprintf("part %q: %s", spec.ID, w.Message), Fix: "check the joints in kiln rig -preview of the part, and set any that are off under autoRig.landmarks"}
		if w.Kind == "orientation" {
			d.Code, d.Fix = diag.CodeRigOrientationSuspect, "set autoRig.front to the axis the part faces (and autoRig.up to the one it stands along)"
		}
		ds = append(ds, d)
	}
	if len(rep.DroppedLODs) > 0 {
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: file, Object: spec.ID, Field: field,
			Message: fmt.Sprintf("part %q: the coarser LOD levels of %s are dropped, since a skinned part has none", spec.ID, strings.Join(rep.DroppedLODs, ", ")),
			Fix:     "rebuild the LOD chain from the assembled model with kiln mesh -lods"})
	}
	return ds, nil
}

// FormatAssemblySceneYAML generates a standard NSGo Game version 4 *.scene.yaml that loads
// the companion .glb asset with a calibrated camera framing its bounding box.
func FormatAssemblySceneYAML(name, glbRel string, bounds math3d.AABB) string {
	if name == "" {
		name = "Assembly"
	}
	cx := (bounds.Min.X + bounds.Max.X) * 0.5
	cy := (bounds.Min.Y + bounds.Max.Y) * 0.5
	cz := (bounds.Min.Z + bounds.Max.Z) * 0.5
	dx := bounds.Max.X - bounds.Min.X
	dy := bounds.Max.Y - bounds.Min.Y
	dz := bounds.Max.Z - bounds.Min.Z
	span := float32(math.Sqrt(float64(dx*dx + dy*dy + dz*dz)))
	if span < 0.5 {
		span = 1.0
	}
	camZ := cz + span*1.85
	camY := cy + span*0.38
	pitch := -float32(math.Atan2(float64(camY-cy), float64(camZ-cz)))

	return fmt.Sprintf(`version: 4
name: %q
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam
        "x": %.4f
        "y": %.4f
        posZ: %.4f
        rotX: %.4f
        camera:
          fov: 38
          current: true
      - id: key_light
        "x": %.4f
        "y": %.4f
        posZ: %.4f
        rotX: -0.65
        rotY: 0.55
        light:
          kind: directional
          color: '#fff6ea'
          intensity: 2.2
      - id: asset
        model: %q
`, name, cx, camY, camZ, pitch, cx+span, cy+span*1.5, cz+span, glbRel)
}
