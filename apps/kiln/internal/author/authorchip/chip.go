// Package authorchip cuts chipped and worn edges into rigid props for kiln chip: it picks the convex feature edges of each closed mesh by dihedral angle and ridge curvature, places seeded stone chunks, wood splinters or metal nicks and dents along them, subtracts them with cadcore's exact boolean, and rebuilds every part with its attributes, a damage mask and, optionally, a fresh-material chip surface.
package authorchip

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Preset names the damage style chips are shaped in.
type Preset string

const (
	// PresetStone cuts angular conchoidal chunks.
	PresetStone Preset = "stone"
	// PresetWood cuts long splinters that follow the grain.
	PresetWood Preset = "wood"
	// PresetMetal cuts flat bevelled nicks and smooth dents.
	PresetMetal Preset = "metal"
)

// PresetNames lists the presets in the order help text gives them.
var PresetNames = []string{string(PresetStone), string(PresetWood), string(PresetMetal)}

// Defaults and limits of Options.
const (
	DefaultAmount        = 0.5
	DefaultDepth         = 0.5
	MinDepth             = 0.05
	MaxDepth             = 1.0
	DefaultRoughness     = 0.5
	DefaultAngle         = 40.0
	DefaultMaskAttribute = "_DAMAGE"
	DefaultProtect       = "bottom"
	DefaultGrain         = "auto"
	DefaultChipColor     = "auto"
	// AutoSizeMin and AutoSizeMax are the automatic chip size range as shares of the model's bounds diagonal.
	AutoSizeMin = 0.025
	AutoSizeMax = 0.08
	// AutoNoiseCycles is the automatic cluster noise frequency in cycles over the bounds diagonal.
	AutoNoiseCycles = 3.0
)

// ParsePreset returns the preset s names.
func ParsePreset(s string) (Preset, error) {
	p := Preset(strings.ToLower(strings.TrimSpace(s)))
	if !slices.Contains(PresetNames, string(p)) {
		return "", fmt.Errorf("unknown preset %q, want %s", s, strings.Join(PresetNames, ", "))
	}
	return p, nil
}

// MaskKind says where a Mask reads its value.
type MaskKind string

const (
	MaskNone     MaskKind = ""
	MaskMaterial MaskKind = "material"
	MaskAttr     MaskKind = "attr"
	MaskColor    MaskKind = "color"
	MaskTexture  MaskKind = "texture"
)

// Mask limits chips to part of the surface: a value in [0, 1] at each point of an edge scales how likely a chip lands there, and edges where it is 0 get none.
type Mask struct {
	Kind MaskKind
	// Names are the material names a material mask keeps, compared case-insensitively with each part's exported material name.
	Names []string
	// Attr is the application-specific FLOAT vertex attribute an attr mask reads (its first component).
	Attr string
	// Texture is the image a texture mask samples through TEXCOORD_0 (Rec. 709 luminance, repeating).
	Texture image.Image
}

// ParseMask parses -mask: material:<name>[|<name>...], attr:<_NAME>, color (COLOR_0 luminance) or texture:<file.png>; empty for none.
func ParseMask(spec string) (Mask, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return Mask{}, nil
	}
	kind, arg, _ := strings.Cut(spec, ":")
	arg = strings.TrimSpace(arg)
	switch MaskKind(strings.ToLower(strings.TrimSpace(kind))) {
	case MaskMaterial:
		var names []string
		for n := range strings.SplitSeq(arg, "|") {
			if n = strings.TrimSpace(n); n != "" {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			return Mask{}, errors.New("material mask needs material:<name>[|<name>...]")
		}
		return Mask{Kind: MaskMaterial, Names: names}, nil
	case MaskAttr:
		if !strings.HasPrefix(arg, "_") {
			return Mask{}, fmt.Errorf("attr mask needs attr:<_NAME>, an attribute name starting with an underscore, got %q", arg)
		}
		return Mask{Kind: MaskAttr, Attr: arg}, nil
	case MaskColor:
		if arg != "" {
			return Mask{}, fmt.Errorf("color mask takes no argument, got %q", arg)
		}
		return Mask{Kind: MaskColor}, nil
	case MaskTexture:
		if !strings.EqualFold(strings.TrimSpace(arg[max(0, len(arg)-4):]), ".png") {
			return Mask{}, fmt.Errorf("texture mask needs texture:<file.png>, got %q", arg)
		}
		f, err := os.Open(arg)
		if err != nil {
			return Mask{}, fmt.Errorf("texture mask: %w", err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			return Mask{}, fmt.Errorf("texture mask %s: %w", arg, err)
		}
		return Mask{Kind: MaskTexture, Texture: img}, nil
	}
	return Mask{}, fmt.Errorf("unknown mask %q, want material:<name>, attr:<_NAME>, color or texture:<file.png>", spec)
}

// Protect keeps chips off faces: those facing within 30 degrees of Axis, or drawn with Material.
type Protect struct {
	Name     string
	Axis     cadcore.Vec3
	Material string
}

var protectAxes = map[string]cadcore.Vec3{
	"bottom": {Y: -1}, "top": {Y: 1},
	"+x": {X: 1}, "-x": {X: -1}, "+y": {Y: 1}, "-y": {Y: -1}, "+z": {Z: 1}, "-z": {Z: -1},
}

// ParseProtect parses -protect: a comma-separated list of bottom, top, +x, -x, +y, -y, +z, -z and material:<name>, or none.
func ParseProtect(list string) ([]Protect, error) {
	var out []Protect
	for item := range strings.SplitSeq(list, ",") {
		item = strings.TrimSpace(item)
		low := strings.ToLower(item)
		switch {
		case item == "":
		case low == "none":
			if strings.TrimSpace(list) != item {
				return nil, errors.New("protect none cannot be combined with other faces")
			}
		case strings.HasPrefix(low, "material:"):
			name := strings.TrimSpace(item[len("material:"):])
			if name == "" {
				return nil, errors.New("protect material needs material:<name>")
			}
			out = append(out, Protect{Name: item, Material: name})
		default:
			ax, ok := protectAxes[low]
			if !ok {
				return nil, fmt.Errorf("unknown protected faces %q, want bottom, top, +x, -x, +y, -y, +z, -z, material:<name> or none", item)
			}
			out = append(out, Protect{Name: low, Axis: ax})
		}
	}
	return out, nil
}

// Options control ChipBuilt.
type Options struct {
	Preset Preset
	// Amount is the share in [0, 1] of the eligible edge length chips cover.
	Amount float64
	// SizeMin and SizeMax are the chip size range in metres; zero takes AutoSizeMin and AutoSizeMax of the bounds diagonal.
	SizeMin, SizeMax float64
	// Depth is how deep a chip bites as a share of its size, in [MinDepth, MaxDepth].
	Depth float64
	// Roughness in [0, 1] is how irregular each chip's outline is.
	Roughness float64
	// NoiseFreq is the spatial frequency of the noise that clusters chips along the edges, in cycles per metre; zero takes AutoNoiseCycles over the bounds diagonal.
	NoiseFreq float64
	// Angle is the ridge turning angle in degrees at and above which an edge is chipped.
	Angle   float64
	Mask    Mask
	Protect []Protect
	// Grain is the wood grain direction: auto (along each edge), x, y or z.
	Grain string
	// ChipColor is the colour of the surface chips reveal: auto (the preset's fresh material), none (the cut face keeps its source material) or #rrggbb.
	ChipColor string
	// MaskAttribute names the FLOAT vertex attribute written 1 on chip faces and 0 elsewhere.
	MaskAttribute string
	// MaxTris caps the triangles of the result by dropping the lowest-priority chips; 0 for no cap.
	MaxTris int
	Seed    int64
}

// DefaultOptions returns the options kiln chip starts from.
func DefaultOptions() Options {
	return Options{
		Preset: PresetStone, Amount: DefaultAmount, Depth: DefaultDepth, Roughness: DefaultRoughness,
		Angle: DefaultAngle, Protect: []Protect{{Name: "bottom", Axis: cadcore.Vec3{Y: -1}}},
		Grain: DefaultGrain, ChipColor: DefaultChipColor, MaskAttribute: DefaultMaskAttribute, Seed: 1,
	}
}

func bad(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }

// Validate reports the first option out of range.
func (o *Options) Validate() error {
	switch {
	case !slices.Contains(PresetNames, string(o.Preset)):
		return fmt.Errorf("unknown preset %q, want %s", o.Preset, strings.Join(PresetNames, ", "))
	case bad(o.Amount) || o.Amount < 0 || o.Amount > 1:
		return fmt.Errorf("amount must be in [0, 1], got %v", o.Amount)
	case bad(o.SizeMin) || bad(o.SizeMax) || o.SizeMin < 0 || o.SizeMax < o.SizeMin || (o.SizeMax > 0 && o.SizeMin <= 0):
		return fmt.Errorf("size must be min,max metres with 0 < min <= max, got %v,%v", o.SizeMin, o.SizeMax)
	case bad(o.Depth) || o.Depth < MinDepth || o.Depth > MaxDepth:
		return fmt.Errorf("depth must be in [%g, %g], got %v", MinDepth, MaxDepth, o.Depth)
	case bad(o.Roughness) || o.Roughness < 0 || o.Roughness > 1:
		return fmt.Errorf("roughness must be in [0, 1], got %v", o.Roughness)
	case bad(o.NoiseFreq) || o.NoiseFreq < 0:
		return fmt.Errorf("noise frequency must be >= 0, got %v", o.NoiseFreq)
	case bad(o.Angle) || o.Angle <= 0 || o.Angle >= 180:
		return fmt.Errorf("angle must be in (0, 180) degrees, got %v", o.Angle)
	case !slices.Contains([]string{"auto", "x", "y", "z"}, o.Grain):
		return fmt.Errorf("grain must be auto, x, y or z, got %q", o.Grain)
	case !strings.HasPrefix(o.MaskAttribute, "_") || len(o.MaskAttribute) < 2:
		return fmt.Errorf("mask attribute %q must start with an underscore, as glTF requires of application-specific attributes", o.MaskAttribute)
	case o.MaxTris < 0:
		return fmt.Errorf("max-tris must be >= 0, got %d", o.MaxTris)
	}
	if c := o.ChipColor; c != "auto" && c != "none" {
		if _, err := authormeshislands.ParseBooleanHexColor(c); err != nil {
			return diag.Usagef("-chip-color must be auto, none or #rrggbb, got %q", c)
		}
	}
	return nil
}

// Skipped is a drawable ChipBuilt left as it was, and why.
type Skipped struct {
	Object string `json:"object"`
	Reason string `json:"reason"`
}

// Report is what ChipBuilt did.
type Report struct {
	Preset Preset `json:"preset"`
	Seed   int64  `json:"seed"`
	// Chips counts the chips cut; Shapes splits them by shape (chunk, splinter, nick, dent).
	Chips  int            `json:"chips"`
	Shapes map[string]int `json:"shapes,omitempty"`
	// EdgeLength is the metres of edge at or above -angle that the mask and the protected faces leave open to chips.
	EdgeLength float64 `json:"edgeLength"`
	SizeMin    float64 `json:"sizeMin"`
	SizeMax    float64 `json:"sizeMax"`
	// TrianglesBefore and TrianglesAfter count the visible triangles of the whole model; ChipTriangles those of the chip faces.
	TrianglesBefore int `json:"trianglesBefore"`
	TrianglesAfter  int `json:"trianglesAfter"`
	ChipTriangles   int `json:"chipTriangles"`
	MaxTris         int `json:"maxTris,omitempty"`
	// BudgetDropped counts the chips left out to stay within MaxTris; FailedCuts those the boolean could not cut.
	BudgetDropped int `json:"budgetDropped,omitempty"`
	FailedCuts    int `json:"failedCuts,omitempty"`
	// WatertightBefore and WatertightAfter report whether every drawable was one closed, consistently wound solid.
	WatertightBefore bool      `json:"watertightBefore"`
	WatertightAfter  bool      `json:"watertightAfter"`
	Drawables        int       `json:"drawables"`
	Damaged          int       `json:"damagedDrawables"`
	Skipped          []Skipped `json:"skipped,omitempty"`
	MaskAttribute    string    `json:"maskAttribute"`
	ChipMaterials    []string  `json:"chipMaterials,omitempty"`
	// DroppedLODs counts the detail levels removed from rebuilt parts, which no longer matched them.
	DroppedLODs int `json:"droppedLods,omitempty"`
}

// ChipBuilt cuts edge chips into every visible rigid drawable of b in place, as opts says; names are the material names Kiln built itself by MaterialID (sceneclothedit1.Scene.MaterialNames), which -mask and -protect also match, or nil. Skinned and morphing drawables are an error; drawables that are not closed solids are left as they were and listed in Report.Skipped.
func ChipBuilt(b *scenemodel.Built, names map[uint32]string, opts Options) (Report, error) {
	if b == nil {
		return Report{}, errors.New("chip: nil built scene")
	}
	if err := opts.Validate(); err != nil {
		return Report{}, fmt.Errorf("chip: %w", err)
	}
	rep := Report{Preset: opts.Preset, Seed: opts.Seed, MaskAttribute: opts.MaskAttribute, MaxTris: opts.MaxTris, WatertightBefore: true}
	var works []*drawWork
	bounds := cadcore.EmptyBBox()
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) || len(d.Parts) == 0 {
			continue
		}
		name := drawableName(d)
		if d.Skin != nil {
			return Report{}, fmt.Errorf("chip: %s is skinned; chip cuts rigid props only, so chip the mesh before skinning it", name)
		}
		for i := range d.Parts {
			if d.Parts[i].Skin != nil {
				return Report{}, fmt.Errorf("chip: %s is skinned; chip cuts rigid props only, so chip the mesh before skinning it", name)
			}
		}
		if len(d.MorphTargetNames()) > 0 {
			return Report{}, fmt.Errorf("chip: %s has morph targets, which chips would no longer match", name)
		}
		w := newDrawWork(len(works), d, name)
		if w == nil {
			continue
		}
		works = append(works, w)
		bounds.ExpandBox(w.bounds)
	}
	if len(works) == 0 {
		return Report{}, errors.New("chip: model has no visible triangles")
	}
	diag := bounds.Size().Len()
	if !(diag > 0) {
		return Report{}, errors.New("chip: model has no extent")
	}
	rep.SizeMin, rep.SizeMax = opts.SizeMin, opts.SizeMax
	if rep.SizeMax == 0 {
		rep.SizeMin, rep.SizeMax = AutoSizeMin*diag, AutoSizeMax*diag
	}
	freq := opts.NoiseFreq
	if freq == 0 {
		freq = AutoNoiseCycles / diag
	}
	env := &placeEnv{opts: opts, sizeMin: rep.SizeMin, sizeMax: rep.SizeMax, freq: freq, diag: diag, b: b, names: names}

	var all []*chip
	for _, w := range works {
		rep.Drawables++
		rep.TrianglesBefore += len(w.tris)
		if err := w.analyse(env); err != nil {
			return Report{}, err
		}
		if !w.closed {
			rep.WatertightBefore = false
			rep.Skipped = append(rep.Skipped, Skipped{Object: w.name, Reason: w.reason})
			continue
		}
		rep.EdgeLength += w.edgeLength
		w.place(env)
		all = append(all, w.chips...)
	}
	rep.EdgeLength = round6(rep.EdgeLength)
	if opts.MaxTris > 0 && rep.TrianglesBefore > opts.MaxTris {
		return Report{}, fmt.Errorf("chip: -max-tris %d is below the model's own %d triangles", opts.MaxTris, rep.TrianglesBefore)
	}
	slices.SortStableFunc(all, func(a, c *chip) int { return cmpChip(a, c) })

	// Cut, then drop the lowest-priority chips until the result fits the budget.
	limit := len(all)
	for iter := 0; ; iter++ {
		total, used := rep.TrianglesBefore, 0
		for _, w := range works {
			if !w.closed {
				continue
			}
			w.cut(all[:limit])
			total += w.resultTris - len(w.tris)
			used += len(w.used)
		}
		if opts.MaxTris == 0 || total <= opts.MaxTris || used == 0 {
			break
		}
		perChip := float64(total-rep.TrianglesBefore) / float64(used)
		next := int(float64(opts.MaxTris-rep.TrianglesBefore) / max(perChip, 1))
		if iter >= 2 {
			next = min(next, limit*3/4)
		}
		limit = max(0, min(next, limit-1))
	}
	rep.BudgetDropped = len(all) - limit

	reb := newRebuilder(b, env)
	rep.WatertightAfter = rep.WatertightBefore
	for _, w := range works {
		if !w.closed {
			continue
		}
		rep.FailedCuts += w.failed
		if len(w.used) == 0 {
			continue
		}
		tris, chipTris, lods := reb.rebuild(w)
		rep.Damaged++
		rep.Chips += len(w.used)
		rep.TrianglesAfter += tris - len(w.tris)
		rep.ChipTriangles += chipTris
		rep.DroppedLODs += lods
		if !w.resultClosed {
			rep.WatertightAfter = false
		}
		for _, c := range w.used {
			if rep.Shapes == nil {
				rep.Shapes = map[string]int{}
			}
			rep.Shapes[c.shape]++
		}
	}
	rep.TrianglesAfter += rep.TrianglesBefore
	rep.ChipMaterials = reb.materialNames()
	return rep, nil
}

func drawableName(d *scenemodel.Drawable) string {
	if d.Node != nil && d.Node.Name != "" {
		return d.Node.Name
	}
	if d.Object != "" {
		return d.Object
	}
	return "drawable"
}

func round6(v float64) float64 {
	if bad(v) {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func vec3(v math3d.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)}
}
