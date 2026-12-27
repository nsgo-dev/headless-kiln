package scenevertex

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// KitbashSpec is the declarative *.kitbash.yaml specification for assembling modular
// game props, weapons and characters and generating deterministic batch variants.
type KitbashSpec struct {
	Name     string           `yaml:"name,omitempty" json:"name,omitempty"`
	Slots    []KitbashSlot    `yaml:"slots" json:"slots"`
	Palettes []KitbashPalette `yaml:"palettes,omitempty" json:"palettes,omitempty"`
}

// KitbashSlot defines one modular attachment slot and its weighted candidate asset pool.
type KitbashSlot struct {
	Name           string          `yaml:"name" json:"name"`
	AttachTo       string          `yaml:"attachTo,omitempty" json:"attachTo,omitempty"`
	AttachFace     string          `yaml:"attachFace,omitempty" json:"attachFace,omitempty"`
	Offset         [3]float64      `yaml:"offset,omitempty" json:"offset,omitempty"`
	Rotation       [3]float64      `yaml:"rotation,omitempty" json:"rotation,omitempty"`
	RotationJitter [3]float64      `yaml:"rotationJitter,omitempty" json:"rotationJitter,omitempty"`
	Scale          *[3]float64     `yaml:"scale,omitempty" json:"scale,omitempty"`
	ScaleRange     *[2]float64     `yaml:"scaleRange,omitempty" json:"scaleRange,omitempty"`
	ScaleJitter    float64         `yaml:"scaleJitter,omitempty" json:"scaleJitter,omitempty"`
	Optional       bool            `yaml:"optional,omitempty" json:"optional,omitempty"`
	Chance         *float64        `yaml:"chance,omitempty" json:"chance,omitempty"`
	Options        []KitbashOption `yaml:"options" json:"options"`
}

// KitbashOption is one weighted candidate asset file for a slot.
type KitbashOption struct {
	File   string  `yaml:"file" json:"file"`
	Weight float64 `yaml:"weight,omitempty" json:"weight,omitempty"`
}

// KitbashPalette defines a named material override preset applied via EditMaterials.
type KitbashPalette struct {
	Name      string                             `yaml:"name" json:"name"`
	Weight    float64                            `yaml:"weight,omitempty" json:"weight,omitempty"`
	Overrides map[string]KitbashMaterialOverride `yaml:"overrides" json:"overrides"`
}

// KitbashMaterialOverride specifies non-destructive PBR overrides for matching material slots.
type KitbashMaterialOverride struct {
	Color             string   `yaml:"color,omitempty" json:"color,omitempty"`
	Roughness         *float64 `yaml:"roughness,omitempty" json:"roughness,omitempty"`
	Metallic          *float64 `yaml:"metallic,omitempty" json:"metallic,omitempty"`
	Emissive          string   `yaml:"emissive,omitempty" json:"emissive,omitempty"`
	EmissiveIntensity *float64 `yaml:"emissiveIntensity,omitempty" json:"emissiveIntensity,omitempty"`
	DoubleSided       *bool    `yaml:"doubleSided,omitempty" json:"doubleSided,omitempty"`
	AlphaMode         string   `yaml:"alphaMode,omitempty" json:"alphaMode,omitempty"`
	Rename            string   `yaml:"rename,omitempty" json:"rename,omitempty"`
}

// KitbashPlanOptions controls deterministic variant planning.
type KitbashPlanOptions struct {
	Count   int
	Seed    int64
	Palette string
}

// KitbashSlotChoice records the selected option and transform jitter for one slot in a variant.
type KitbashSlotChoice struct {
	Slot           string     `json:"slot"`
	File           string     `json:"file,omitempty"`
	Skipped        bool       `json:"skipped,omitempty"`
	ScaleMul       float64    `json:"scaleMul,omitempty"`
	RotationJitter [3]float64 `json:"rotationJitter,omitempty"`
}

// KitbashVariantPlan is the deterministic combination plan for a single generated variant.
type KitbashVariantPlan struct {
	Index     int                 `json:"index"`
	Choices   []KitbashSlotChoice `json:"choices"`
	Palette   string              `json:"palette,omitempty"`
	Signature string              `json:"signature"`
}

// KitbashBuildOptions controls how a planned variant is assembled into a scene.
type KitbashBuildOptions struct {
	MergeMaterials bool
	MergeTolerance float64
}

// KitbashChosenPart summarizes one placed (or skipped) slot in an assembled variant.
type KitbashChosenPart struct {
	Slot        string          `json:"slot"`
	File        string          `json:"file,omitempty"`
	Skipped     bool            `json:"skipped,omitempty"`
	AttachTo    string          `json:"attachTo,omitempty"`
	AttachFace  string          `json:"attachFace,omitempty"`
	Position    scenecore2.Vec  `json:"position,omitempty"`
	RotationDeg scenecore2.Vec  `json:"rotationDeg,omitempty"`
	Scale       scenecore2.Vec  `json:"scale,omitempty"`
	Triangles   int             `json:"triangles,omitempty"`
	Bounds      *scenecore4.Box `json:"bounds,omitempty"`
}

// KitbashVariantReport summarizes the geometry, materials and chosen parts of one variant.
type KitbashVariantReport struct {
	Index     int                 `json:"index"`
	Palette   string              `json:"palette,omitempty"`
	Signature string              `json:"signature"`
	Parts     []KitbashChosenPart `json:"parts"`
	Bounds    *scenecore4.Box     `json:"bounds,omitempty"`
	Triangles int                 `json:"triangles"`
	Vertices  int                 `json:"vertices"`
	Materials int                 `json:"materials"`
	DrawCalls int                 `json:"drawCalls"`
}

// ParseKitbashSpec decodes and validates a *.kitbash.yaml specification strictly.
func ParseKitbashSpec(data []byte) (*KitbashSpec, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var spec KitbashSpec
	if err := dec.Decode(&spec); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("kitbash spec is empty")
		}
		return nil, fmt.Errorf("parse kitbash spec: %w", err)
	}
	if err := ValidateKitbashSpec(&spec); err != nil {
		return nil, err
	}
	return &spec, nil
}

// ValidateKitbashSpec checks all slot, attachment, jitter and palette constraints in spec.
func ValidateKitbashSpec(spec *KitbashSpec) error {
	if spec == nil {
		return errors.New("kitbash spec is nil")
	}
	if len(spec.Slots) == 0 {
		return errors.New("kitbash spec must define at least one slot")
	}

	slotByName := make(map[string]*KitbashSlot, len(spec.Slots))
	for i := range spec.Slots {
		s := &spec.Slots[i]
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return fmt.Errorf("slot[%d]: name is required", i)
		}
		if name != s.Name {
			return fmt.Errorf("slot[%d]: name %q must not have leading or trailing whitespace", i, s.Name)
		}
		if _, dup := slotByName[name]; dup {
			return fmt.Errorf("duplicate slot name %q", name)
		}
		slotByName[name] = s

		if len(s.Options) == 0 {
			return fmt.Errorf("slot %q: must define at least one option", name)
		}
		var weightSum float64
		for oi, opt := range s.Options {
			if strings.TrimSpace(opt.File) == "" {
				return fmt.Errorf("slot %q option[%d]: file is required", name, oi)
			}
			if !isFinite(opt.Weight) || opt.Weight < 0 {
				return fmt.Errorf("slot %q option[%d]: weight must be finite and >= 0, got %v", name, oi, opt.Weight)
			}
			w := opt.Weight
			if w == 0 {
				w = 1
			}
			weightSum += w
		}
		if weightSum <= 0 {
			return fmt.Errorf("slot %q: total option weight must be > 0", name)
		}

		if s.Chance != nil {
			if !isFinite(*s.Chance) || *s.Chance < 0 || *s.Chance > 1 {
				return fmt.Errorf("slot %q: chance must be in [0, 1], got %v", name, *s.Chance)
			}
		}

		for k, v := range s.Offset {
			if !isFinite(v) {
				return fmt.Errorf("slot %q: offset[%d] must be finite", name, k)
			}
		}
		for k, v := range s.Rotation {
			if !isFinite(v) {
				return fmt.Errorf("slot %q: rotation[%d] must be finite", name, k)
			}
		}
		for k, v := range s.RotationJitter {
			if !isFinite(v) || v < 0 {
				return fmt.Errorf("slot %q: rotationJitter[%d] must be finite and >= 0, got %v", name, k, v)
			}
		}
		if s.Scale != nil {
			for k, v := range *s.Scale {
				if !isFinite(v) || v <= 0 {
					return fmt.Errorf("slot %q: scale[%d] must be finite and > 0, got %v", name, k, v)
				}
			}
		}
		if !isFinite(s.ScaleJitter) || s.ScaleJitter < 0 || s.ScaleJitter >= 1 {
			return fmt.Errorf("slot %q: scaleJitter must be in [0, 1), got %v", name, s.ScaleJitter)
		}
		if s.ScaleRange != nil {
			if s.ScaleJitter > 0 {
				return fmt.Errorf("slot %q: scaleRange and scaleJitter are mutually exclusive", name)
			}
			lo, hi := s.ScaleRange[0], s.ScaleRange[1]
			if !isFinite(lo) || !isFinite(hi) || lo <= 0 || lo > hi {
				return fmt.Errorf("slot %q: scaleRange must satisfy 0 < min <= max, got [%v, %v]", name, lo, hi)
			}
		}
	}

	// Validate attachments and check for cycles.
	for i := range spec.Slots {
		s := &spec.Slots[i]
		if s.AttachTo == "" {
			if strings.TrimSpace(s.AttachFace) != "" {
				return fmt.Errorf("slot %q: attachFace %q requires attachTo", s.Name, s.AttachFace)
			}
			continue
		}
		if s.AttachTo == s.Name {
			return fmt.Errorf("slot %q: cannot attachTo itself", s.Name)
		}
		if _, ok := slotByName[s.AttachTo]; !ok {
			return fmt.Errorf("slot %q: unknown attachTo slot %q", s.Name, s.AttachTo)
		}
		if err := validateAttachFace(s.AttachFace); err != nil {
			return fmt.Errorf("slot %q: %w", s.Name, err)
		}
	}
	if _, err := topoSortKitbashSlots(spec.Slots); err != nil {
		return err
	}

	// Validate palettes.
	seenPalettes := make(map[string]bool, len(spec.Palettes))
	for pi, pal := range spec.Palettes {
		name := strings.TrimSpace(pal.Name)
		if name == "" {
			return fmt.Errorf("palette[%d]: name is required", pi)
		}
		if seenPalettes[name] {
			return fmt.Errorf("duplicate palette name %q", name)
		}
		seenPalettes[name] = true
		if !isFinite(pal.Weight) || pal.Weight < 0 {
			return fmt.Errorf("palette %q: weight must be finite and >= 0, got %v", name, pal.Weight)
		}
		for pattern, ov := range pal.Overrides {
			if strings.TrimSpace(pattern) == "" {
				return fmt.Errorf("palette %q: override pattern must be non-empty", name)
			}
			if _, err := path.Match(pattern, ""); err != nil {
				return fmt.Errorf("palette %q: invalid override glob %q: %w", name, pattern, err)
			}
			if _, err := materialEditOptionsFromOverride(pattern, ov); err != nil {
				return fmt.Errorf("palette %q override %q: %w", name, pattern, err)
			}
		}
	}
	return nil
}

func validateAttachFace(face string) error {
	trimmed := strings.TrimSpace(face)
	if trimmed == "" {
		return nil // defaults to "top"
	}
	lower := strings.ToLower(trimmed)
	switch lower {
	case "top", "bottom", "front", "back", "left", "right":
		return nil
	}
	if strings.HasPrefix(lower, "socket:") {
		nodeName := strings.TrimSpace(trimmed[len("socket:"):])
		if nodeName == "" {
			return errors.New("attachFace socket:<nodeName> requires a non-empty node name")
		}
		return nil
	}
	return fmt.Errorf("invalid attachFace %q (want top, bottom, front, back, left, right or socket:<nodeName>)", face)
}

func parseAttachFace(face string) (kind string, socketName string) {
	trimmed := strings.TrimSpace(face)
	if trimmed == "" {
		return "top", ""
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "socket:") {
		return "socket", strings.TrimSpace(trimmed[len("socket:"):])
	}
	return lower, ""
}

func topoSortKitbashSlots(slots []KitbashSlot) ([]int, error) {
	idxByName := make(map[string]int, len(slots))
	for i, s := range slots {
		idxByName[s.Name] = i
	}
	// 0 = unvisited, 1 = visiting, 2 = visited
	state := make([]int, len(slots))
	order := make([]int, 0, len(slots))
	var visit func(i int) error
	visit = func(i int) error {
		switch state[i] {
		case 1:
			return fmt.Errorf("kitbash slot attachment cycle involving %q", slots[i].Name)
		case 2:
			return nil
		}
		state[i] = 1
		if parent := slots[i].AttachTo; parent != "" {
			if pi, ok := idxByName[parent]; ok {
				if err := visit(pi); err != nil {
					return err
				}
			}
		}
		state[i] = 2
		order = append(order, i)
		return nil
	}
	for i := range slots {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// KitbashReferencedFiles returns all unique option file paths referenced by spec in deterministic order.
func KitbashReferencedFiles(spec *KitbashSpec) []string {
	if spec == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, s := range spec.Slots {
		for _, opt := range s.Options {
			if !seen[opt.File] {
				seen[opt.File] = true
				out = append(out, opt.File)
			}
		}
	}
	return out
}

func slotInclusionChance(s KitbashSlot) float64 {
	if s.Chance != nil {
		return *s.Chance
	}
	if s.Optional {
		return 0.5
	}
	return 1.0
}

func optionEffectiveWeight(w float64) float64 {
	if w <= 0 {
		return 1
	}
	return w
}

// PlanKitbashVariants deterministically plans opts.Count variants from spec,
// deduplicating discrete part+palette combinations whenever unseen combinations exist.
func PlanKitbashVariants(spec *KitbashSpec, opts KitbashPlanOptions) ([]KitbashVariantPlan, error) {
	if err := ValidateKitbashSpec(spec); err != nil {
		return nil, err
	}
	count := opts.Count
	if count <= 0 {
		count = 1
	}

	forcedPalette := strings.TrimSpace(opts.Palette)
	if forcedPalette != "" {
		found := false
		for _, p := range spec.Palettes {
			if p.Name == forcedPalette {
				found = true
				break
			}
		}
		if !found {
			names := make([]string, len(spec.Palettes))
			for i, p := range spec.Palettes {
				names[i] = p.Name
			}
			return nil, fmt.Errorf("unknown palette %q (available: %s)", forcedPalette, strings.Join(names, ", "))
		}
	}

	topoOrder, err := topoSortKitbashSlots(spec.Slots)
	if err != nil {
		return nil, err
	}

	// Precompute bounded discrete combination space for deterministic fallback when
	// random retries collide near saturation.
	const maxEnumCombos = 4096
	allCombos := enumerateDiscreteCombinations(spec, topoOrder, forcedPalette, maxEnumCombos)

	plans := make([]KitbashVariantPlan, 0, count)
	seen := make(map[string]bool, count)
	const maxRandomAttempts = 64

	for vi := 0; vi < count; vi++ {
		var chosen KitbashVariantPlan
		foundUnique := false

		for attempt := 0; attempt < maxRandomAttempts; attempt++ {
			rng := kitbashRNG(opts.Seed, vi, attempt)
			cand := sampleKitbashVariant(spec, topoOrder, forcedPalette, vi, rng)
			if attempt == 0 {
				chosen = cand
			}
			if !seen[cand.Signature] {
				chosen = cand
				foundUnique = true
				break
			}
		}

		if !foundUnique && len(allCombos) > 0 && len(seen) < len(allCombos) {
			rng := kitbashRNG(opts.Seed, vi, maxRandomAttempts)
			start := rng.IntN(len(allCombos))
			for off := 0; off < len(allCombos); off++ {
				dc := allCombos[(start+off)%len(allCombos)]
				if !seen[dc.signature] {
					chosen = materializeDiscreteCombo(spec, topoOrder, dc, vi, rng)
					foundUnique = true
					break
				}
			}
		}

		seen[chosen.Signature] = true
		plans = append(plans, chosen)
	}
	return plans, nil
}

type discreteCombo struct {
	slotOptionIdx []int // indexed by topoOrder position; -1 means skipped
	palette       string
	signature     string
}

func enumerateDiscreteCombinations(spec *KitbashSpec, topoOrder []int, forcedPalette string, limit int) []discreteCombo {
	var palettes []string
	if forcedPalette != "" {
		palettes = []string{forcedPalette}
	} else if len(spec.Palettes) > 0 {
		palettes = make([]string, len(spec.Palettes))
		for i, p := range spec.Palettes {
			palettes[i] = p.Name
		}
	} else {
		palettes = []string{""}
	}

	nameToTopoPos := make(map[string]int, len(topoOrder))
	for pos, si := range topoOrder {
		nameToTopoPos[spec.Slots[si].Name] = pos
	}

	var out []discreteCombo
	cur := make([]int, len(topoOrder))
	exceeded := false

	var dfs func(pos int)
	dfs = func(pos int) {
		if exceeded {
			return
		}
		if pos == len(topoOrder) {
			for _, pal := range palettes {
				if len(out) >= limit {
					exceeded = true
					return
				}
				cp := make([]int, len(cur))
				copy(cp, cur)
				sig := buildSignatureFromIndices(spec, topoOrder, cp, pal)
				out = append(out, discreteCombo{
					slotOptionIdx: cp,
					palette:       pal,
					signature:     sig,
				})
			}
			return
		}
		s := spec.Slots[topoOrder[pos]]
		parentSkipped := false
		if s.AttachTo != "" {
			ppos := nameToTopoPos[s.AttachTo]
			parentSkipped = cur[ppos] < 0
		}
		chance := slotInclusionChance(s)
		if parentSkipped || chance <= 0 {
			cur[pos] = -1
			dfs(pos + 1)
			return
		}
		for oi := range s.Options {
			cur[pos] = oi
			dfs(pos + 1)
			if exceeded {
				return
			}
		}
		if chance < 1.0 {
			cur[pos] = -1
			dfs(pos + 1)
		}
	}
	dfs(0)
	if exceeded {
		return nil
	}
	return out
}

func buildSignatureFromIndices(spec *KitbashSpec, topoOrder []int, optIdx []int, palette string) string {
	parts := make([]string, 0, len(topoOrder)+1)
	for pos, si := range topoOrder {
		s := spec.Slots[si]
		oi := optIdx[pos]
		if oi < 0 {
			parts = append(parts, s.Name+"=<skipped>")
		} else {
			parts = append(parts, s.Name+"="+s.Options[oi].File)
		}
	}
	if palette != "" {
		parts = append(parts, "palette="+palette)
	}
	return strings.Join(parts, "|")
}

func sampleKitbashVariant(spec *KitbashSpec, topoOrder []int, forcedPalette string, variantIdx int, rng *rand.Rand) KitbashVariantPlan {
	choices := make([]KitbashSlotChoice, 0, len(topoOrder))
	skipped := make(map[string]bool, len(topoOrder))
	sigParts := make([]string, 0, len(topoOrder)+1)

	for _, si := range topoOrder {
		s := spec.Slots[si]
		if s.AttachTo != "" && skipped[s.AttachTo] {
			skipped[s.Name] = true
			choices = append(choices, KitbashSlotChoice{Slot: s.Name, Skipped: true})
			sigParts = append(sigParts, s.Name+"=<skipped>")
			continue
		}
		chance := slotInclusionChance(s)
		if chance <= 0 || (chance < 1.0 && rng.Float64() >= chance) {
			skipped[s.Name] = true
			choices = append(choices, KitbashSlotChoice{Slot: s.Name, Skipped: true})
			sigParts = append(sigParts, s.Name+"=<skipped>")
			continue
		}

		oi := pickWeightedOption(s.Options, rng)
		opt := s.Options[oi]
		scaleMul, rotJitter := sampleSlotJitter(s, rng)
		choices = append(choices, KitbashSlotChoice{
			Slot:           s.Name,
			File:           opt.File,
			ScaleMul:       scaleMul,
			RotationJitter: rotJitter,
		})
		sigParts = append(sigParts, s.Name+"="+opt.File)
	}

	palette := forcedPalette
	if palette == "" && len(spec.Palettes) > 0 {
		pi := pickWeightedPalette(spec.Palettes, rng)
		palette = spec.Palettes[pi].Name
	}
	if palette != "" {
		sigParts = append(sigParts, "palette="+palette)
	}

	return KitbashVariantPlan{
		Index:     variantIdx,
		Choices:   choices,
		Palette:   palette,
		Signature: strings.Join(sigParts, "|"),
	}
}

func materializeDiscreteCombo(spec *KitbashSpec, topoOrder []int, dc discreteCombo, variantIdx int, rng *rand.Rand) KitbashVariantPlan {
	choices := make([]KitbashSlotChoice, 0, len(topoOrder))
	for pos, si := range topoOrder {
		s := spec.Slots[si]
		oi := dc.slotOptionIdx[pos]
		if oi < 0 {
			choices = append(choices, KitbashSlotChoice{Slot: s.Name, Skipped: true})
			continue
		}
		scaleMul, rotJitter := sampleSlotJitter(s, rng)
		choices = append(choices, KitbashSlotChoice{
			Slot:           s.Name,
			File:           s.Options[oi].File,
			ScaleMul:       scaleMul,
			RotationJitter: rotJitter,
		})
	}
	return KitbashVariantPlan{
		Index:     variantIdx,
		Choices:   choices,
		Palette:   dc.palette,
		Signature: dc.signature,
	}
}

func sampleSlotJitter(s KitbashSlot, rng *rand.Rand) (float64, [3]float64) {
	scaleMul := 1.0
	if s.ScaleRange != nil {
		lo, hi := s.ScaleRange[0], s.ScaleRange[1]
		scaleMul = lo + rng.Float64()*(hi-lo)
	} else if s.ScaleJitter > 0 {
		scaleMul = 1.0 + (rng.Float64()*2.0-1.0)*s.ScaleJitter
	}
	var rotJitter [3]float64
	for k := range 3 {
		if s.RotationJitter[k] > 0 {
			rotJitter[k] = (rng.Float64()*2.0 - 1.0) * s.RotationJitter[k]
		}
	}
	return scaleMul, rotJitter
}

func pickWeightedOption(options []KitbashOption, rng *rand.Rand) int {
	var total float64
	for _, o := range options {
		total += optionEffectiveWeight(o.Weight)
	}
	u := rng.Float64() * total
	var acc float64
	for i, o := range options {
		acc += optionEffectiveWeight(o.Weight)
		if u < acc {
			return i
		}
	}
	return len(options) - 1
}

func pickWeightedPalette(palettes []KitbashPalette, rng *rand.Rand) int {
	var total float64
	for _, p := range palettes {
		total += optionEffectiveWeight(p.Weight)
	}
	u := rng.Float64() * total
	var acc float64
	for i, p := range palettes {
		acc += optionEffectiveWeight(p.Weight)
		if u < acc {
			return i
		}
	}
	return len(palettes) - 1
}

func kitbashRNG(seed int64, variantIdx, attempt int) *rand.Rand {
	s1 := splitMix64(uint64(seed) ^ (uint64(variantIdx)+1)*0x9e3779b97f4a7c15)
	s2 := splitMix64(uint64(attempt+1)*0xbf58476d1ce4e5b9 ^ s1)
	return rand.New(rand.NewPCG(s1, s2))
}

func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// AssembleKitbashVariant builds one modular variant scene from spec, plan and preloaded assets.
// The input template scenes in assets are never mutated.
func AssembleKitbashVariant(spec *KitbashSpec, plan KitbashVariantPlan, assets map[string]*sceneclothedit1.Scene, opts KitbashBuildOptions) (*sceneclothedit1.Scene, KitbashVariantReport, error) {
	if err := ValidateKitbashSpec(spec); err != nil {
		return nil, KitbashVariantReport{}, err
	}

	slotByName := make(map[string]KitbashSlot, len(spec.Slots))
	for _, s := range spec.Slots {
		slotByName[s.Name] = s
	}

	root := scene3d.NewNode("main")
	merged := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node),
	}

	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1

	type placedSlot struct {
		node   *scene3d.Node
		bounds scenecore4.Box
		hasBox bool
	}
	placed := make(map[string]placedSlot, len(plan.Choices))

	report := KitbashVariantReport{
		Index:     plan.Index,
		Palette:   plan.Palette,
		Signature: plan.Signature,
		Parts:     make([]KitbashChosenPart, 0, len(plan.Choices)),
	}

	for _, choice := range plan.Choices {
		slot, ok := slotByName[choice.Slot]
		if !ok {
			return nil, KitbashVariantReport{}, fmt.Errorf("kitbash plan references unknown slot %q", choice.Slot)
		}
		if choice.Skipped {
			report.Parts = append(report.Parts, KitbashChosenPart{
				Slot:       slot.Name,
				Skipped:    true,
				AttachTo:   slot.AttachTo,
				AttachFace: slot.AttachFace,
			})
			continue
		}

		src := assets[choice.File]
		if src == nil || src.Built == nil {
			return nil, KitbashVariantReport{}, fmt.Errorf("slot %q: missing preloaded asset %q", slot.Name, choice.File)
		}

		// Resolve source material names without mutating template geometry.
		partNames, _ := scenelod.ResolveGLTFMaterials(src.Built)

		slotNode := scene3d.NewNode(scenecore8.PartNodeName(slot.Name))
		nodeMap := map[*scene3d.Node]*scene3d.Node{}
		scenescatter.CloneSceneLayersInto(src.Built, slotNode, nodeMap)

		// Copy drawables and assign fresh MeshID / MaterialID per slot.
		slotMatMap := map[uint32]uint32{}
		var slotDrawables []*scenemodel.Drawable
		slotTris := 0

		for _, d := range src.Built.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			clonedNode := nodeMap[d.Node]
			if clonedNode == nil {
				continue
			}
			parts := make([]scenemodel.Part, len(d.Parts))
			for pi := range d.Parts {
				p := d.Parts[pi]
				if p.Material.Name == "" {
					if nm := partNames[&d.Parts[pi]]; nm != "" {
						p.Material.Name = nm
					} else if src.MaterialNames != nil && src.MaterialNames[p.MaterialID] != "" {
						p.Material.Name = src.MaterialNames[p.MaterialID]
					} else {
						p.Material.Name = fmt.Sprintf("%s_mat_%d", slot.Name, p.MaterialID)
					}
				}
				p.MeshID = nextMeshID
				nextMeshID++
				mid, exists := slotMatMap[p.MaterialID]
				if !exists {
					mid = nextMatID
					nextMatID++
					slotMatMap[p.MaterialID] = mid
				}
				p.MaterialID = mid
				parts[pi] = p
				slotTris += len(p.Mesh.Indices) / 3
			}
			nd := &scenemodel.Drawable{
				Node:            clonedNode,
				Object:          slot.Name,
				Parts:           parts,
				Shadow:          d.Shadow,
				VisibilityRange: d.VisibilityRange,
				ExtraCullMargin: d.ExtraCullMargin,
				SkipOcclusion:   d.SkipOcclusion,
			}
			slotDrawables = append(slotDrawables, nd)
		}

		// Compute slot local rotation and scale.
		rotDeg := scenecore2.Vec{
			slot.Rotation[0] + choice.RotationJitter[0],
			slot.Rotation[1] + choice.RotationJitter[1],
			slot.Rotation[2] + choice.RotationJitter[2],
		}
		rotQuat := eulerDegToQuat(rotDeg[0], rotDeg[1], rotDeg[2])

		scaleMul := choice.ScaleMul
		if scaleMul <= 0 {
			scaleMul = 1
		}
		baseScale := [3]float64{1, 1, 1}
		if slot.Scale != nil {
			baseScale = *slot.Scale
		}
		scaleVec := scenecore2.Vec{
			baseScale[0] * scaleMul,
			baseScale[1] * scaleMul,
			baseScale[2] * scaleMul,
		}

		slotNode.SetRotation(rotQuat)
		slotNode.SetScale(math3d.Vec3{
			X: float32(scaleVec[0]),
			Y: float32(scaleVec[1]),
			Z: float32(scaleVec[2]),
		})

		effectiveFace := slot.AttachFace
		if slot.AttachTo == "" {
			slotNode.SetPosition(math3d.Vec3{
				X: float32(slot.Offset[0]),
				Y: float32(slot.Offset[1]),
				Z: float32(slot.Offset[2]),
			})
			if err := root.AddChild(slotNode); err != nil {
				return nil, KitbashVariantReport{}, err
			}
		} else {
			parent, ok := placed[slot.AttachTo]
			if !ok {
				return nil, KitbashVariantReport{}, fmt.Errorf("slot %q: parent slot %q was not placed", slot.Name, slot.AttachTo)
			}
			faceKind, socketName := parseAttachFace(slot.AttachFace)
			if effectiveFace == "" {
				effectiveFace = faceKind
			}
			if faceKind == "socket" {
				sockNode := findNodeByName(parent.node, socketName)
				if sockNode == nil {
					avail := collectNodeNames(parent.node)
					return nil, KitbashVariantReport{}, fmt.Errorf("slot %q: socket node %q not found in slot %q (available nodes: %s)",
						slot.Name, socketName, slot.AttachTo, strings.Join(avail, ", "))
				}
				slotNode.SetPosition(math3d.Vec3{
					X: float32(slot.Offset[0]),
					Y: float32(slot.Offset[1]),
					Z: float32(slot.Offset[2]),
				})
				if err := scenecore8.AttachPart(sockNode, slotNode); err != nil {
					return nil, KitbashVariantReport{}, err
				}
			} else {
				// Bounding-box flush face snapping.
				slotNode.SetPosition(math3d.Vec3{})
				if err := root.AddChild(slotNode); err != nil {
					return nil, KitbashVariantReport{}, err
				}
				childBox, hasChildBox := drawablesWorldBox(slotDrawables)
				pos := scenecore2.Vec{slot.Offset[0], slot.Offset[1], slot.Offset[2]}
				if parent.hasBox && hasChildBox {
					snap := computeFaceSnapTranslation(parent.bounds, childBox, faceKind)
					pos[0] += snap[0]
					pos[1] += snap[1]
					pos[2] += snap[2]
				}
				slotNode.SetPosition(math3d.Vec3{
					X: float32(pos[0]),
					Y: float32(pos[1]),
					Z: float32(pos[2]),
				})
			}
		}

		merged.Objects[slot.Name] = slotNode
		merged.Drawables = append(merged.Drawables, slotDrawables...)

		finalBox, hasFinalBox := drawablesWorldBox(slotDrawables)
		placed[slot.Name] = placedSlot{
			node:   slotNode,
			bounds: finalBox,
			hasBox: hasFinalBox,
		}

		wt := slotNode.WorldTransform()
		var boxPtr *scenecore4.Box
		if hasFinalBox {
			bCopy := finalBox
			boxPtr = &bCopy
		}
		report.Parts = append(report.Parts, KitbashChosenPart{
			Slot:        slot.Name,
			File:        choice.File,
			AttachTo:    slot.AttachTo,
			AttachFace:  effectiveFace,
			Position:    scenecore2.Vec{float64(wt.Pos.X), float64(wt.Pos.Y), float64(wt.Pos.Z)},
			RotationDeg: rotDeg,
			Scale:       scaleVec,
			Triangles:   slotTris,
			Bounds:      boxPtr,
		})
	}

	if len(merged.Drawables) == 0 {
		return nil, KitbashVariantReport{}, errors.New("kitbash variant produced no drawable geometry")
	}

	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = int(nextMatID - 1)

	// Apply palette material overrides via EditMaterials.
	if plan.Palette != "" {
		if err := applyKitbashPalette(merged, spec, plan.Palette); err != nil {
			return nil, KitbashVariantReport{}, err
		}
	}

	// Optional material deduplication and rigid part joining to reduce draw calls.
	if opts.MergeMaterials {
		tol := opts.MergeTolerance
		if tol <= 0 {
			tol = scenelod.DefaultMaterialMergeTolerance
		}
		if _, err := scenelod.MergeMaterials(merged, scenelod.MaterialMergeOptions{
			Tolerance: tol,
			JoinParts: true,
		}); err != nil {
			return nil, KitbashVariantReport{}, err
		}
	}

	// Compute final stats across the assembled variant.
	totalBox, hasTotalBox := drawablesWorldBox(merged.Drawables)
	if hasTotalBox {
		report.Bounds = &totalBox
	}
	matIDs := map[uint32]bool{}
	for _, d := range merged.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			report.DrawCalls++
			report.Triangles += len(p.Mesh.Indices) / 3
			report.Vertices += len(p.Mesh.Positions)
			matIDs[p.MaterialID] = true
		}
	}
	report.Materials = len(matIDs)
	merged.Materials = report.Materials

	name := spec.Name
	if name == "" {
		name = "kitbash"
	}
	return &sceneclothedit1.Scene{
		Path:  fmt.Sprintf("%s_variant_%03d.glb", name, plan.Index),
		Built: merged,
	}, report, nil
}

func applyKitbashPalette(b *scenemodel.Built, spec *KitbashSpec, paletteName string) error {
	var pal *KitbashPalette
	for i := range spec.Palettes {
		if spec.Palettes[i].Name == paletteName {
			pal = &spec.Palettes[i]
			break
		}
	}
	if pal == nil {
		return fmt.Errorf("kitbash palette %q not found", paletteName)
	}
	if len(pal.Overrides) == 0 {
		return nil
	}

	patterns := make([]string, 0, len(pal.Overrides))
	for pat := range pal.Overrides {
		patterns = append(patterns, pat)
	}
	sort.Strings(patterns)

	scenelod.HydrateMaterialNames(b)

	for _, pat := range patterns {
		if !hasMatchingMaterialSlot(b, pat) {
			continue
		}
		editOpts, err := materialEditOptionsFromOverride(pat, pal.Overrides[pat])
		if err != nil {
			return fmt.Errorf("palette %q override %q: %w", paletteName, pat, err)
		}
		if _, err := scenelod.EditMaterials(b, editOpts); err != nil {
			return fmt.Errorf("palette %q override %q: %w", paletteName, pat, err)
		}
	}
	return nil
}

func hasMatchingMaterialSlot(b *scenemodel.Built, pattern string) bool {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if ok, _ := path.Match(pattern, d.Parts[pi].Material.Name); ok {
				return true
			}
		}
	}
	return false
}

func materialEditOptionsFromOverride(pattern string, ov KitbashMaterialOverride) (scenelod.MaterialEditOptions, error) {
	opts := scenelod.MaterialEditOptions{
		Match:  pattern,
		Rename: ov.Rename,
	}
	if strings.TrimSpace(ov.Color) != "" {
		r, g, b, a, hasA, err := scenelod.ParseHexColorRGBA(ov.Color)
		if err != nil {
			return opts, fmt.Errorf("color: %w", err)
		}
		c := [3]float64{r, g, b}
		opts.BaseColor = &c
		if hasA {
			opts.BaseAlpha = &a
		}
	}
	if ov.Roughness != nil {
		if !isFinite(*ov.Roughness) || *ov.Roughness < 0 || *ov.Roughness > 1 {
			return opts, fmt.Errorf("roughness must be in [0, 1], got %v", *ov.Roughness)
		}
		v := *ov.Roughness
		opts.Roughness = &v
	}
	if ov.Metallic != nil {
		if !isFinite(*ov.Metallic) || *ov.Metallic < 0 || *ov.Metallic > 1 {
			return opts, fmt.Errorf("metallic must be in [0, 1], got %v", *ov.Metallic)
		}
		v := *ov.Metallic
		opts.Metallic = &v
	}
	if strings.TrimSpace(ov.Emissive) != "" {
		c, err := sceneproctex.ParseHexColorRGB(ov.Emissive)
		if err != nil {
			return opts, fmt.Errorf("emissive: %w", err)
		}
		opts.Emissive = &c
	}
	if ov.EmissiveIntensity != nil {
		if !isFinite(*ov.EmissiveIntensity) || *ov.EmissiveIntensity < 0 {
			return opts, fmt.Errorf("emissiveIntensity must be >= 0, got %v", *ov.EmissiveIntensity)
		}
		v := *ov.EmissiveIntensity
		opts.EmissiveIntensity = &v
	}
	if ov.DoubleSided != nil {
		v := *ov.DoubleSided
		opts.DoubleSided = &v
	}
	if strings.TrimSpace(ov.AlphaMode) != "" {
		am, err := scenelod.ParseAlphaMode(ov.AlphaMode)
		if err != nil {
			return opts, fmt.Errorf("alphaMode: %w", err)
		}
		opts.AlphaMode = &am
	}
	return opts, nil
}

func computeFaceSnapTranslation(parent, child scenecore4.Box, face string) scenecore2.Vec {
	pCenter := scenecore2.Vec{
		(parent.Min[0] + parent.Max[0]) * 0.5,
		(parent.Min[1] + parent.Max[1]) * 0.5,
		(parent.Min[2] + parent.Max[2]) * 0.5,
	}
	cCenter := scenecore2.Vec{
		(child.Min[0] + child.Max[0]) * 0.5,
		(child.Min[1] + child.Max[1]) * 0.5,
		(child.Min[2] + child.Max[2]) * 0.5,
	}
	switch face {
	case "top":
		return scenecore2.Vec{pCenter[0] - cCenter[0], parent.Max[1] - child.Min[1], pCenter[2] - cCenter[2]}
	case "bottom":
		return scenecore2.Vec{pCenter[0] - cCenter[0], parent.Min[1] - child.Max[1], pCenter[2] - cCenter[2]}
	case "right":
		return scenecore2.Vec{parent.Max[0] - child.Min[0], pCenter[1] - cCenter[1], pCenter[2] - cCenter[2]}
	case "left":
		return scenecore2.Vec{parent.Min[0] - child.Max[0], pCenter[1] - cCenter[1], pCenter[2] - cCenter[2]}
	case "front":
		return scenecore2.Vec{pCenter[0] - cCenter[0], pCenter[1] - cCenter[1], parent.Max[2] - child.Min[2]}
	case "back":
		return scenecore2.Vec{pCenter[0] - cCenter[0], pCenter[1] - cCenter[1], parent.Min[2] - child.Max[2]}
	default:
		return scenecore2.Vec{}
	}
}

func drawablesWorldBox(drawables []*scenemodel.Drawable) (scenecore4.Box, bool) {
	var b scenecore4.Box
	first := true
	for _, d := range drawables {
		if d == nil || d.Node == nil {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			for _, pos := range d.Parts[pi].Mesh.Positions {
				w := wm.TransformPoint(pos)
				wx, wy, wz := float64(w.X), float64(w.Y), float64(w.Z)
				if first {
					b.Min = scenecore2.Vec{wx, wy, wz}
					b.Max = scenecore2.Vec{wx, wy, wz}
					first = false
					continue
				}
				if wx < b.Min[0] {
					b.Min[0] = wx
				}
				if wy < b.Min[1] {
					b.Min[1] = wy
				}
				if wz < b.Min[2] {
					b.Min[2] = wz
				}
				if wx > b.Max[0] {
					b.Max[0] = wx
				}
				if wy > b.Max[1] {
					b.Max[1] = wy
				}
				if wz > b.Max[2] {
					b.Max[2] = wz
				}
			}
		}
	}
	return b, !first
}

func findNodeByName(root *scene3d.Node, name string) *scene3d.Node {
	if root == nil {
		return nil
	}
	if root.Name == name {
		return root
	}
	for _, ch := range root.Children() {
		if found := findNodeByName(ch, name); found != nil {
			return found
		}
	}
	return nil
}

func collectNodeNames(root *scene3d.Node) []string {
	var names []string
	var walk func(n *scene3d.Node)
	walk = func(n *scene3d.Node) {
		if n == nil {
			return
		}
		if n.Name != "" && !slices.Contains(names, n.Name) {
			names = append(names, n.Name)
		}
		for _, ch := range n.Children() {
			walk(ch)
		}
	}
	walk(root)
	return names
}

func eulerDegToQuat(rxDeg, ryDeg, rzDeg float64) math3d.Quat {
	qx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rxDeg*math.Pi/180))
	qy := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(ryDeg*math.Pi/180))
	qz := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(rzDeg*math.Pi/180))
	return qz.Mul(qy).Mul(qx).Norm()
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
