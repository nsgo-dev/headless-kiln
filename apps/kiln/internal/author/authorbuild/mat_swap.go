package authorbuild

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const (
	mswapGLBMagic    uint32 = 0x46546C67 // "glTF"
	mswapGLBVersion  uint32 = 2
	mswapChunkJSON   uint32 = 0x4E4F534A // "JSON"
	mswapChunkBIN    uint32 = 0x004E4942 // "BIN\0"
	mswapExtEmissive string = "KHR_materials_emissive_strength"
)

// MatSwapPreset names a built-in instant PBR game-skin preset for SwapGLBMaterials.
type MatSwapPreset string

const (
	MatSwapPresetGold     MatSwapPreset = "gold"
	MatSwapPresetChrome   MatSwapPreset = "chrome"
	MatSwapPresetObsidian MatSwapPreset = "obsidian"
	MatSwapPresetHologram MatSwapPreset = "hologram"
	MatSwapPresetClay     MatSwapPreset = "clay"
	MatSwapPresetDamaged  MatSwapPreset = "damaged"
	MatSwapPresetFrozen   MatSwapPreset = "frozen"
	MatSwapPresetMolten   MatSwapPreset = "molten"
)

// MatSwapPresetNames returns all built-in preset names in canonical order.
func MatSwapPresetNames() []string {
	return []string{
		string(MatSwapPresetGold),
		string(MatSwapPresetChrome),
		string(MatSwapPresetObsidian),
		string(MatSwapPresetHologram),
		string(MatSwapPresetClay),
		string(MatSwapPresetDamaged),
		string(MatSwapPresetFrozen),
		string(MatSwapPresetMolten),
	}
}

// ParseMatSwapPreset parses a -preset flag value. Empty selects no preset.
func ParseMatSwapPreset(raw string) (MatSwapPreset, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	for _, name := range MatSwapPresetNames() {
		if s == name {
			return MatSwapPreset(name), nil
		}
	}
	return "", fmt.Errorf("unknown preset %q (want one of %s)", raw, strings.Join(MatSwapPresetNames(), ", "))
}

// ParseMatSwapAlphaMode parses a -alpha-mode flag value into canonical glTF alphaMode.
func ParseMatSwapAlphaMode(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	switch s {
	case "OPAQUE", "MASK", "BLEND":
		return s, nil
	default:
		return "", fmt.Errorf("unknown alpha-mode %q (want opaque, mask or blend)", raw)
	}
}

// MatSwapOptions configures SwapGLBMaterials.
// Only fields explicitly set (non-empty strings or Has* == true) modify targeted materials.
// Explicit flags override values applied by Preset.
type MatSwapOptions struct {
	Slot   string
	Preset MatSwapPreset
	// Library, when set, replaces each picked slot's material with a calibrated library material before Preset and the other overrides apply.
	Library             *MatSwapLibrary
	Color               string
	Tint                string
	Alpha               float64
	HasAlpha            bool
	Metallic            float64
	HasMetallic         bool
	Roughness           float64
	HasRoughness        bool
	Emissive            string
	EmissiveStrength    float64
	HasEmissiveStrength bool
	DoubleSided         bool
	HasDoubleSided      bool
	AlphaMode           string
	StripTextures       bool
	// Rename gives the picked slots this name.
	Rename string
	// AlphaCutoff sets glTF alphaCutoff, the alpha below which mask mode discards, when HasAlphaCutoff.
	AlphaCutoff    float64
	HasAlphaCutoff bool
	// BaseColorTex, NormalTex and ORMTex, when set, are embedded as the picked slots' base colour, tangent-space normal and occlusion-roughness-metallic maps, which the factors multiply.
	BaseColorTex, NormalTex, ORMTex *MatSwapTexture
	maps                            matSwapMaps
}

// HasAnyOverride reports whether at least one preset or direct PBR override is configured.
func (o MatSwapOptions) HasAnyOverride() bool {
	return strings.TrimSpace(string(o.Preset)) != "" ||
		o.Library != nil ||
		strings.TrimSpace(o.Color) != "" ||
		strings.TrimSpace(o.Tint) != "" ||
		o.HasAlpha ||
		o.HasMetallic ||
		o.HasRoughness ||
		strings.TrimSpace(o.Emissive) != "" ||
		o.HasEmissiveStrength ||
		o.HasDoubleSided ||
		strings.TrimSpace(o.AlphaMode) != "" ||
		o.StripTextures ||
		strings.TrimSpace(o.Rename) != "" ||
		o.HasAlphaCutoff ||
		o.BaseColorTex != nil || o.NormalTex != nil || o.ORMTex != nil
}

// MatSwapState captures a material slot's PBR parameters for reporting.
type MatSwapState struct {
	BaseColorHex     string  `json:"baseColorHex"`
	Alpha            float64 `json:"alpha"`
	Metallic         float64 `json:"metallic"`
	Roughness        float64 `json:"roughness"`
	EmissiveHex      string  `json:"emissiveHex"`
	EmissiveStrength float64 `json:"emissiveStrength"`
	AlphaMode        string  `json:"alphaMode"`
	DoubleSided      bool    `json:"doubleSided"`
	HasBaseColorTex  bool    `json:"hasBaseColorTexture,omitempty"`
	// Textures names the maps the slot has, such as baseColor, normal and metallicRoughness.
	Textures []string `json:"textures,omitempty"`
}

// MatSwapSlotReport describes one material slot before and after SwapGLBMaterials.
type MatSwapSlotReport struct {
	Index    int           `json:"index"`
	Name     string        `json:"name"`
	Modified bool          `json:"modified"`
	Before   MatSwapState  `json:"before"`
	After    *MatSwapState `json:"after,omitempty"`
	// Parts, Triangles and Unused say how much of the model the slot draws, in the report of kiln matswap -list; a slot only a material variant draws is not unused.
	Parts     int  `json:"parts,omitempty"`
	Triangles int  `json:"triangles,omitempty"`
	Unused    bool `json:"unused,omitempty"`
}

// MatSwapReport summarizes a ListGLBMaterials or SwapGLBMaterials run.
type MatSwapReport struct {
	MaterialsTotal    int    `json:"materialsTotal"`
	MaterialsModified int    `json:"materialsModified"`
	Preset            string `json:"preset,omitempty"`
	// Library is the calibrated library material that replaced the picked slots.
	Library      string              `json:"library,omitempty"`
	SlotSelector string              `json:"slotSelector,omitempty"`
	Slots        []MatSwapSlotReport `json:"slots"`
	// MaterialsCreated counts the materials EnsureGLBMaterial added to a GLB that had none.
	MaterialsCreated int `json:"materialsCreated,omitempty"`
	// Variants lists the KHR_materials_variants entries a -variant run added.
	Variants []MatSwapVariantReport `json:"variants,omitempty"`
}

type mswapPresetSpec struct {
	color               string
	tint                string
	alpha               *float64
	metallic            *float64
	roughness           *float64
	roughnessDelta      *float64
	roughnessDeltaClamp float64
	emissive            string
	emissiveStrength    *float64
	alphaMode           string
	doubleSided         *bool
	stripTextures       bool
}

func mswapFloatPtr(v float64) *float64 { return &v }

func mswapBoolPtr(v bool) *bool { return &v }

func mswapPresetDef(p MatSwapPreset) (mswapPresetSpec, bool) {
	switch p {
	case MatSwapPresetGold:
		return mswapPresetSpec{
			color:     "#d9a441",
			metallic:  mswapFloatPtr(0.95),
			roughness: mswapFloatPtr(0.22),
		}, true
	case MatSwapPresetChrome:
		return mswapPresetSpec{
			color:     "#e6e8eb",
			metallic:  mswapFloatPtr(1.0),
			roughness: mswapFloatPtr(0.08),
		}, true
	case MatSwapPresetObsidian:
		return mswapPresetSpec{
			color:            "#141418",
			metallic:         mswapFloatPtr(0.2),
			roughness:        mswapFloatPtr(0.15),
			emissive:         "#3b1d5e",
			emissiveStrength: mswapFloatPtr(1.0),
		}, true
	case MatSwapPresetHologram:
		return mswapPresetSpec{
			color:            "#00e5ff",
			alpha:            mswapFloatPtr(0.45),
			emissive:         "#00e5ff",
			emissiveStrength: mswapFloatPtr(1.0),
			alphaMode:        "BLEND",
			doubleSided:      mswapBoolPtr(true),
		}, true
	case MatSwapPresetClay:
		return mswapPresetSpec{
			color:         "#c8bfb4",
			metallic:      mswapFloatPtr(0.0),
			roughness:     mswapFloatPtr(0.85),
			stripTextures: true,
		}, true
	case MatSwapPresetDamaged:
		return mswapPresetSpec{
			tint:                "#706860",
			roughnessDelta:      mswapFloatPtr(0.3),
			roughnessDeltaClamp: 0.95,
		}, true
	case MatSwapPresetFrozen:
		return mswapPresetSpec{
			tint:             "#a8e4ff",
			roughness:        mswapFloatPtr(0.18),
			emissive:         "#3888a8",
			emissiveStrength: mswapFloatPtr(1.0),
		}, true
	case MatSwapPresetMolten:
		return mswapPresetSpec{
			color:            "#221815",
			emissive:         "#ff4500",
			emissiveStrength: mswapFloatPtr(2.0),
		}, true
	default:
		return mswapPresetSpec{}, false
	}
}

type mswapChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type mswapGLBContainer struct {
	doc         map[string]json.RawMessage
	extraChunks []mswapChunk
}

// ListGLBMaterials inspects every material slot in glbBytes without modifying the asset.
func ListGLBMaterials(glbBytes []byte) (MatSwapReport, error) {
	c, err := mswapUnpackGLB(glbBytes)
	if err != nil {
		return MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		return MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	rep := MatSwapReport{
		MaterialsTotal: len(mats),
		Slots:          make([]MatSwapSlotReport, 0, len(mats)),
	}
	for i, mat := range mats {
		name := mswapMaterialName(mat, i)
		st := mswapReadMaterialState(mat)
		rep.Slots = append(rep.Slots, MatSwapSlotReport{
			Index:    i,
			Name:     name,
			Modified: false,
			Before:   st,
		})
	}
	return rep, nil
}

// SwapGLBMaterials applies preset and/or direct PBR overrides to targeted material slots in glbBytes.
// Geometry, UVs, normals, tangents, skinning, animations, and non-targeted slots are preserved untouched.
func SwapGLBMaterials(glbBytes []byte, opts MatSwapOptions) ([]byte, MatSwapReport, error) {
	if err := mswapValidateOptions(&opts); err != nil {
		return nil, MatSwapReport{}, err
	}

	c, err := mswapUnpackGLB(glbBytes)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}

	if err := mswapEmbedTextures(c, &opts); err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	rep, usedEmissiveExt, err := mswapApply(mats, opts)
	if err != nil {
		return nil, MatSwapReport{}, err
	}

	if len(mats) > 0 {
		rawMats, err := json.Marshal(mats)
		if err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: marshal materials: %w", err)
		}
		c.doc["materials"] = rawMats
	}
	if usedEmissiveExt {
		if err := mswapEnsureExtensionUsed(c.doc, mswapExtEmissive); err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: update extensionsUsed: %w", err)
		}
	}
	if opts.Library != nil {
		if err := mswapListLibraryExtensions(c.doc, mats); err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: update extensionsUsed: %w", err)
		}
	}

	outGLB, err := mswapPackGLB(c)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	return outGLB, rep, nil
}

// mswapApply applies opts to the materials of mats its slot selector picks, in place, and reports every slot. It also reports whether a modified material needs KHR_materials_emissive_strength.
func mswapApply(mats []map[string]json.RawMessage, opts MatSwapOptions) (MatSwapReport, bool, error) {
	selector := strings.TrimSpace(opts.Slot)
	if selector == "" {
		selector = "*"
	}

	names := make([]string, len(mats))
	for i, mat := range mats {
		names[i] = mswapMaterialName(mat, i)
	}

	selected, err := mswapSelectSlots(names, selector)
	if err != nil {
		return MatSwapReport{}, false, fmt.Errorf("matswap: %w", err)
	}

	var presetSpec mswapPresetSpec
	hasPreset := false
	if opts.Preset != "" {
		presetSpec, hasPreset = mswapPresetDef(opts.Preset)
	}

	var explicitColor, explicitTint, explicitEmissive [3]float64
	if opts.Color != "" {
		var alpha float64
		var hasAlpha bool
		explicitColor, alpha, hasAlpha, err = mswapParseHexLinearAlpha(opts.Color)
		if err != nil {
			return MatSwapReport{}, false, fmt.Errorf("matswap: -color: %w", err)
		}
		// The alpha of a #RRGGBBAA colour sets the base colour alpha unless -alpha does.
		if hasAlpha && !opts.HasAlpha {
			opts.Alpha, opts.HasAlpha = alpha, true
		}
	}
	if opts.Tint != "" {
		explicitTint, err = mswapParseHexLinear(opts.Tint)
		if err != nil {
			return MatSwapReport{}, false, fmt.Errorf("matswap: -tint: %w", err)
		}
	}
	if opts.Emissive != "" {
		explicitEmissive, err = mswapParseHexLinear(opts.Emissive)
		if err != nil {
			return MatSwapReport{}, false, fmt.Errorf("matswap: -emissive: %w", err)
		}
	}

	rep := MatSwapReport{
		MaterialsTotal: len(mats),
		Preset:         string(opts.Preset),
		SlotSelector:   selector,
		Slots:          make([]MatSwapSlotReport, 0, len(mats)),
	}
	if opts.Library != nil {
		rep.Library = opts.Library.Name
	}

	usedEmissiveExt := false
	for i, mat := range mats {
		before := mswapReadMaterialState(mat)
		if !selected[i] {
			afterCopy := before
			rep.Slots = append(rep.Slots, MatSwapSlotReport{
				Index:    i,
				Name:     names[i],
				Modified: false,
				Before:   before,
				After:    &afterCopy,
			})
			continue
		}

		needsEmissiveExt, err := mswapApplyToMaterial(mat, opts, hasPreset, presetSpec, explicitColor, explicitTint, explicitEmissive)
		if err != nil {
			return MatSwapReport{}, false, fmt.Errorf("matswap: slot %d (%s): %w", i, names[i], err)
		}
		if needsEmissiveExt {
			usedEmissiveExt = true
		}

		after := mswapReadMaterialState(mat)
		rep.MaterialsModified++
		rep.Slots = append(rep.Slots, MatSwapSlotReport{
			Index:    i,
			Name:     names[i],
			Modified: true,
			Before:   before,
			After:    &after,
		})
	}
	return rep, usedEmissiveExt, nil
}

func mswapValidateOptions(opts *MatSwapOptions) error {
	if !opts.HasAnyOverride() {
		return errors.New("matswap: no preset or material overrides specified")
	}
	if opts.Preset != "" {
		p, err := ParseMatSwapPreset(string(opts.Preset))
		if err != nil {
			return fmt.Errorf("matswap: %w", err)
		}
		opts.Preset = p
	}
	if opts.AlphaMode != "" {
		am, err := ParseMatSwapAlphaMode(opts.AlphaMode)
		if err != nil {
			return fmt.Errorf("matswap: %w", err)
		}
		opts.AlphaMode = am
	}
	if opts.HasAlpha && (math.IsNaN(opts.Alpha) || math.IsInf(opts.Alpha, 0) || opts.Alpha < 0 || opts.Alpha > 1) {
		return fmt.Errorf("matswap: alpha must be in [0, 1], got %v", opts.Alpha)
	}
	if opts.HasMetallic && (math.IsNaN(opts.Metallic) || math.IsInf(opts.Metallic, 0) || opts.Metallic < 0 || opts.Metallic > 1) {
		return fmt.Errorf("matswap: metallic must be in [0, 1], got %v", opts.Metallic)
	}
	if opts.HasRoughness && (math.IsNaN(opts.Roughness) || math.IsInf(opts.Roughness, 0) || opts.Roughness < 0 || opts.Roughness > 1) {
		return fmt.Errorf("matswap: roughness must be in [0, 1], got %v", opts.Roughness)
	}
	if opts.HasEmissiveStrength && (math.IsNaN(opts.EmissiveStrength) || math.IsInf(opts.EmissiveStrength, 0) || opts.EmissiveStrength < 0) {
		return fmt.Errorf("matswap: emissive-strength must be >= 0, got %v", opts.EmissiveStrength)
	}
	if opts.HasAlphaCutoff && (math.IsNaN(opts.AlphaCutoff) || math.IsInf(opts.AlphaCutoff, 0) || opts.AlphaCutoff < 0 || opts.AlphaCutoff > 1) {
		return fmt.Errorf("matswap: alpha-cutoff must be in [0, 1], got %v", opts.AlphaCutoff)
	}
	return nil
}

func mswapUnpackGLB(glb []byte) (*mswapGLBContainer, error) {
	if len(glb) < 20 {
		return nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != mswapGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != mswapGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &mswapGLBContainer{}
	offset := 12
	foundJSON := false
	for offset+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(glb[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(glb[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > int(totalLen) {
			return nil, fmt.Errorf("truncated GLB chunk (type 0x%08x, len %d)", chunkType, chunkLen)
		}
		chunkData := glb[offset : offset+chunkLen]
		offset += chunkLen

		if chunkType == mswapChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			c.doc = doc
			foundJSON = true
		} else {
			cp := make([]byte, len(chunkData))
			copy(cp, chunkData)
			c.extraChunks = append(c.extraChunks, mswapChunk{
				ChunkType: chunkType,
				Data:      cp,
			})
		}
	}
	if !foundJSON {
		return nil, errors.New("GLB missing JSON chunk")
	}
	return c, nil
}

func mswapPackGLB(c *mswapGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jsonPadded := mswapPadChunk(jsonBytes, 0x20)

	totalLen := 12 + 8 + len(jsonPadded)
	paddedExtra := make([]mswapChunk, len(c.extraChunks))
	for i, ch := range c.extraChunks {
		padByte := byte(0x00)
		if ch.ChunkType == mswapChunkJSON {
			padByte = 0x20
		}
		padded := mswapPadChunk(ch.Data, padByte)
		paddedExtra[i] = mswapChunk{ChunkType: ch.ChunkType, Data: padded}
		totalLen += 8 + len(padded)
	}

	out := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(out[0:4], mswapGLBMagic)
	binary.LittleEndian.PutUint32(out[4:8], mswapGLBVersion)
	binary.LittleEndian.PutUint32(out[8:12], uint32(totalLen))

	pos := 12
	binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(jsonPadded)))
	binary.LittleEndian.PutUint32(out[pos+4:pos+8], mswapChunkJSON)
	pos += 8
	copy(out[pos:pos+len(jsonPadded)], jsonPadded)
	pos += len(jsonPadded)

	for _, ch := range paddedExtra {
		binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(ch.Data)))
		binary.LittleEndian.PutUint32(out[pos+4:pos+8], ch.ChunkType)
		pos += 8
		copy(out[pos:pos+len(ch.Data)], ch.Data)
		pos += len(ch.Data)
	}
	return out, nil
}

func mswapPadChunk(data []byte, pad byte) []byte {
	rem := len(data) % 4
	if rem == 0 {
		return data
	}
	padLen := 4 - rem
	out := make([]byte, len(data)+padLen)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = pad
	}
	return out
}

func mswapParseMaterials(doc map[string]json.RawMessage) ([]map[string]json.RawMessage, error) {
	raw, ok := doc["materials"]
	if !ok || len(raw) == 0 {
		return nil, nil
	}
	var mats []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &mats); err != nil {
		return nil, fmt.Errorf("parse materials array: %w", err)
	}
	for i := range mats {
		if mats[i] == nil {
			mats[i] = map[string]json.RawMessage{}
		}
	}
	return mats, nil
}

func mswapMaterialName(mat map[string]json.RawMessage, index int) string {
	if raw, ok := mat["name"]; ok {
		var name string
		if err := json.Unmarshal(raw, &name); err == nil && strings.TrimSpace(name) != "" {
			return name
		}
	}
	return fmt.Sprintf("material_%d", index)
}

func mswapSelectSlots(names []string, selector string) ([]bool, error) {
	n := len(names)
	selected := make([]bool, n)
	if n == 0 {
		if selector != "*" {
			return nil, fmt.Errorf("GLB has no materials to match slot %q", selector)
		}
		return selected, nil
	}

	tokens := strings.Split(selector, ",")
	matchedAny := false
	for _, rawTok := range tokens {
		tok := strings.TrimSpace(rawTok)
		if tok == "" {
			continue
		}
		if tok == "*" {
			for i := range selected {
				selected[i] = true
			}
			matchedAny = true
			continue
		}
		if idx, err := strconv.Atoi(tok); err == nil {
			if idx < 0 || idx >= n {
				return nil, fmt.Errorf("material slot index %d out of range [0, %d]", idx, n-1)
			}
			selected[idx] = true
			matchedAny = true
			continue
		}

		tokLower := strings.ToLower(tok)
		if strings.ContainsAny(tok, "*?[") {
			for i, name := range names {
				if ok, err := path.Match(tokLower, strings.ToLower(name)); err == nil && ok {
					selected[i] = true
					matchedAny = true
				}
			}
			continue
		}

		// Prefer exact case-insensitive match; fall back to case-insensitive substring match.
		exactMatched := false
		for i, name := range names {
			if strings.ToLower(name) == tokLower {
				selected[i] = true
				exactMatched = true
				matchedAny = true
			}
		}
		if !exactMatched {
			for i, name := range names {
				if strings.Contains(strings.ToLower(name), tokLower) {
					selected[i] = true
					matchedAny = true
				}
			}
		}
	}

	if !matchedAny {
		return nil, fmt.Errorf("no material slot matched %q", selector)
	}
	return selected, nil
}

func mswapReadPBR(mat map[string]json.RawMessage) map[string]json.RawMessage {
	pbr := map[string]json.RawMessage{}
	if raw, ok := mat["pbrMetallicRoughness"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &pbr)
	}
	return pbr
}

func mswapReadMaterialState(mat map[string]json.RawMessage) MatSwapState {
	pbr := mswapReadPBR(mat)

	baseColor := [4]float64{1, 1, 1, 1}
	if raw, ok := pbr["baseColorFactor"]; ok {
		var f []float64
		if err := json.Unmarshal(raw, &f); err == nil && len(f) == 4 {
			copy(baseColor[:], f)
		}
	}

	metallic := 1.0
	if raw, ok := pbr["metallicFactor"]; ok {
		var v float64
		if err := json.Unmarshal(raw, &v); err == nil {
			metallic = v
		}
	}

	roughness := 1.0
	if raw, ok := pbr["roughnessFactor"]; ok {
		var v float64
		if err := json.Unmarshal(raw, &v); err == nil {
			roughness = v
		}
	}

	emissive := [3]float64{0, 0, 0}
	if raw, ok := mat["emissiveFactor"]; ok {
		var f []float64
		if err := json.Unmarshal(raw, &f); err == nil && len(f) == 3 {
			copy(emissive[:], f)
		}
	}

	emissiveStrength := 0.0
	if emissive[0] > 0 || emissive[1] > 0 || emissive[2] > 0 {
		emissiveStrength = 1.0
	}
	if rawExt, ok := mat["extensions"]; ok {
		var exts map[string]json.RawMessage
		if err := json.Unmarshal(rawExt, &exts); err == nil {
			if rawES, ok := exts[mswapExtEmissive]; ok {
				var es struct {
					EmissiveStrength *float64 `json:"emissiveStrength"`
				}
				if err := json.Unmarshal(rawES, &es); err == nil && es.EmissiveStrength != nil {
					emissiveStrength = *es.EmissiveStrength
				}
			}
		}
	}

	alphaMode := "OPAQUE"
	if raw, ok := mat["alphaMode"]; ok {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil && s != "" {
			alphaMode = s
		}
	}

	doubleSided := false
	if raw, ok := mat["doubleSided"]; ok {
		var b bool
		if err := json.Unmarshal(raw, &b); err == nil {
			doubleSided = b
		}
	}

	_, hasBaseColorTex := pbr["baseColorTexture"]

	return MatSwapState{
		BaseColorHex:     mswapLinearToHex(baseColor[0], baseColor[1], baseColor[2]),
		Alpha:            mswapRound6(mswapClamp01(baseColor[3])),
		Metallic:         mswapRound6(mswapClamp01(metallic)),
		Roughness:        mswapRound6(mswapClamp01(roughness)),
		EmissiveHex:      mswapLinearToHex(emissive[0], emissive[1], emissive[2]),
		EmissiveStrength: mswapRound6(emissiveStrength),
		AlphaMode:        alphaMode,
		DoubleSided:      doubleSided,
		HasBaseColorTex:  hasBaseColorTex,
		Textures:         mswapTextureSlots(mat),
	}
}

func mswapApplyToMaterial(
	mat map[string]json.RawMessage,
	opts MatSwapOptions,
	hasPreset bool,
	preset mswapPresetSpec,
	explicitColor [3]float64,
	explicitTint [3]float64,
	explicitEmissive [3]float64,
) (bool, error) {
	if opts.Library != nil {
		if err := mswapReplaceWithLibrary(mat, opts.Library); err != nil {
			return false, err
		}
	}
	pbr := mswapReadPBR(mat)

	baseColor := [4]float64{1, 1, 1, 1}
	if raw, ok := pbr["baseColorFactor"]; ok {
		var f []float64
		if err := json.Unmarshal(raw, &f); err == nil && len(f) == 4 {
			copy(baseColor[:], f)
		}
	}
	metallic := 1.0
	if raw, ok := pbr["metallicFactor"]; ok {
		_ = json.Unmarshal(raw, &metallic)
	}
	roughness := 1.0
	if raw, ok := pbr["roughnessFactor"]; ok {
		_ = json.Unmarshal(raw, &roughness)
	}
	emissive := [3]float64{0, 0, 0}
	if raw, ok := mat["emissiveFactor"]; ok {
		var f []float64
		if err := json.Unmarshal(raw, &f); err == nil && len(f) == 3 {
			copy(emissive[:], f)
		}
	}
	emissiveStrength := 1.0
	if rawExt, ok := mat["extensions"]; ok {
		var exts map[string]json.RawMessage
		if err := json.Unmarshal(rawExt, &exts); err == nil {
			if rawES, ok := exts[mswapExtEmissive]; ok {
				var es struct {
					EmissiveStrength *float64 `json:"emissiveStrength"`
				}
				if err := json.Unmarshal(rawES, &es); err == nil && es.EmissiveStrength != nil {
					emissiveStrength = *es.EmissiveStrength
				}
			}
		}
	}

	touchBaseColor := false
	touchMetallic := false
	touchRoughness := false
	touchEmissive := false
	touchEmissiveStrength := false
	touchAlphaMode := false
	alphaMode := ""
	touchDoubleSided := false
	doubleSided := false
	stripTextures := false

	// 1. Apply preset defaults first.
	if hasPreset {
		if preset.color != "" {
			c, err := mswapParseHexLinear(preset.color)
			if err != nil {
				return false, err
			}
			baseColor[0], baseColor[1], baseColor[2] = c[0], c[1], c[2]
			touchBaseColor = true
		}
		if preset.tint != "" {
			t, err := mswapParseHexLinear(preset.tint)
			if err != nil {
				return false, err
			}
			baseColor[0] = mswapClamp01(baseColor[0] * t[0])
			baseColor[1] = mswapClamp01(baseColor[1] * t[1])
			baseColor[2] = mswapClamp01(baseColor[2] * t[2])
			touchBaseColor = true
		}
		if preset.alpha != nil {
			baseColor[3] = mswapClamp01(*preset.alpha)
			touchBaseColor = true
		}
		if preset.metallic != nil {
			metallic = mswapClamp01(*preset.metallic)
			touchMetallic = true
		}
		if preset.roughness != nil {
			roughness = mswapClamp01(*preset.roughness)
			touchRoughness = true
		}
		if preset.roughnessDelta != nil {
			roughness = math.Min(preset.roughnessDeltaClamp, mswapClamp01(roughness+*preset.roughnessDelta))
			touchRoughness = true
		}
		if preset.emissive != "" {
			e, err := mswapParseHexLinear(preset.emissive)
			if err != nil {
				return false, err
			}
			emissive = e
			touchEmissive = true
		}
		if preset.emissiveStrength != nil {
			emissiveStrength = *preset.emissiveStrength
			touchEmissiveStrength = true
		}
		if preset.alphaMode != "" {
			alphaMode = preset.alphaMode
			touchAlphaMode = true
		}
		if preset.doubleSided != nil {
			doubleSided = *preset.doubleSided
			touchDoubleSided = true
		}
		if preset.stripTextures {
			stripTextures = true
		}
	}

	// 2. Apply explicit flags (override preset values).
	if opts.Color != "" {
		baseColor[0], baseColor[1], baseColor[2] = explicitColor[0], explicitColor[1], explicitColor[2]
		touchBaseColor = true
	}
	if opts.Tint != "" {
		baseColor[0] = mswapClamp01(baseColor[0] * explicitTint[0])
		baseColor[1] = mswapClamp01(baseColor[1] * explicitTint[1])
		baseColor[2] = mswapClamp01(baseColor[2] * explicitTint[2])
		touchBaseColor = true
	}
	if opts.HasAlpha {
		baseColor[3] = mswapClamp01(opts.Alpha)
		touchBaseColor = true
	}
	if opts.HasMetallic {
		metallic = mswapClamp01(opts.Metallic)
		touchMetallic = true
	}
	if opts.HasRoughness {
		roughness = mswapClamp01(opts.Roughness)
		touchRoughness = true
	}
	if opts.Emissive != "" {
		emissive = explicitEmissive
		touchEmissive = true
		if !opts.HasEmissiveStrength {
			emissiveStrength = 1.0
			touchEmissiveStrength = true
		}
	}
	if opts.HasEmissiveStrength {
		emissiveStrength = opts.EmissiveStrength
		touchEmissiveStrength = true
	}
	if opts.AlphaMode != "" {
		alphaMode = opts.AlphaMode
		touchAlphaMode = true
	}
	if opts.HasDoubleSided {
		doubleSided = opts.DoubleSided
		touchDoubleSided = true
	}
	if opts.StripTextures {
		stripTextures = true
	}

	// 3. Persist updated fields back into the glTF material JSON object.
	pbrModified := false
	if touchBaseColor {
		bc := [4]float64{
			mswapRound6(mswapClamp01(baseColor[0])),
			mswapRound6(mswapClamp01(baseColor[1])),
			mswapRound6(mswapClamp01(baseColor[2])),
			mswapRound6(mswapClamp01(baseColor[3])),
		}
		b, err := json.Marshal(bc)
		if err != nil {
			return false, err
		}
		pbr["baseColorFactor"] = b
		pbrModified = true
	}
	if touchMetallic {
		b, err := json.Marshal(mswapRound6(mswapClamp01(metallic)))
		if err != nil {
			return false, err
		}
		pbr["metallicFactor"] = b
		pbrModified = true
	}
	if touchRoughness {
		b, err := json.Marshal(mswapRound6(mswapClamp01(roughness)))
		if err != nil {
			return false, err
		}
		pbr["roughnessFactor"] = b
		pbrModified = true
	}
	if stripTextures {
		if _, exists := pbr["baseColorTexture"]; exists {
			delete(pbr, "baseColorTexture")
			pbrModified = true
		}
	}
	if opts.maps != (matSwapMaps{}) {
		if err := mswapSetMaps(mat, pbr, opts.maps); err != nil {
			return false, err
		}
		pbrModified = true
	}
	if pbrModified {
		b, err := json.Marshal(pbr)
		if err != nil {
			return false, err
		}
		mat["pbrMetallicRoughness"] = b
	}

	if touchEmissive {
		em := [3]float64{
			mswapRound6(mswapClamp01(emissive[0])),
			mswapRound6(mswapClamp01(emissive[1])),
			mswapRound6(mswapClamp01(emissive[2])),
		}
		b, err := json.Marshal(em)
		if err != nil {
			return false, err
		}
		mat["emissiveFactor"] = b
	}

	usedEmissiveExt := false
	if touchEmissiveStrength {
		exts := map[string]json.RawMessage{}
		if rawExt, ok := mat["extensions"]; ok && len(rawExt) > 0 {
			_ = json.Unmarshal(rawExt, &exts)
		}
		strength := mswapRound6(emissiveStrength)
		if math.Abs(strength-1.0) > 1e-6 {
			extVal, err := json.Marshal(map[string]float64{"emissiveStrength": strength})
			if err != nil {
				return false, err
			}
			exts[mswapExtEmissive] = extVal
			usedEmissiveExt = true
		} else {
			delete(exts, mswapExtEmissive)
		}
		if len(exts) > 0 {
			b, err := json.Marshal(exts)
			if err != nil {
				return false, err
			}
			mat["extensions"] = b
		} else {
			delete(mat, "extensions")
		}
	}

	if touchAlphaMode {
		b, err := json.Marshal(alphaMode)
		if err != nil {
			return false, err
		}
		mat["alphaMode"] = b
	}
	if touchDoubleSided {
		b, err := json.Marshal(doubleSided)
		if err != nil {
			return false, err
		}
		mat["doubleSided"] = b
	}
	if opts.HasAlphaCutoff {
		b, err := json.Marshal(mswapRound6(opts.AlphaCutoff))
		if err != nil {
			return false, err
		}
		mat["alphaCutoff"] = b
	}
	if name := strings.TrimSpace(opts.Rename); name != "" {
		b, err := json.Marshal(name)
		if err != nil {
			return false, err
		}
		mat["name"] = b
	}

	return usedEmissiveExt, nil
}

func mswapEnsureExtensionUsed(doc map[string]json.RawMessage, ext string) error {
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok && len(raw) > 0 {
		if err := json.Unmarshal(raw, &used); err != nil {
			return err
		}
	}
	if slices.Contains(used, ext) {
		return nil
	}
	used = append(used, ext)
	b, err := json.Marshal(used)
	if err != nil {
		return err
	}
	doc["extensionsUsed"] = b
	return nil
}

// mswapParseHexLinearAlpha parses #RRGGBB or #RRGGBBAA into a linear colour, with the straight alpha of the second form.
func mswapParseHexLinearAlpha(raw string) (rgb [3]float64, alpha float64, hasAlpha bool, err error) {
	s := mswapLongHex(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	if len(s) != 8 {
		rgb, err = mswapParseHexLinear(raw)
		return rgb, 1, false, err
	}
	a, errA := strconv.ParseUint(s[6:8], 16, 8)
	if rgb, err = mswapParseHexLinear(s[:6]); err != nil || errA != nil {
		return [3]float64{}, 0, false, fmt.Errorf("invalid hex color %q (want #RRGGBB, #RRGGBBAA or RRGGBB)", raw)
	}
	return rgb, float64(a) / 255.0, true, nil
}

// mswapLongHex doubles the digits of a short RGB or RGBA hex colour, as CSS reads it.
func mswapLongHex(s string) string {
	if len(s) != 3 && len(s) != 4 {
		return s
	}
	long := make([]byte, 0, 8)
	for i := range len(s) {
		long = append(long, s[i], s[i])
	}
	return string(long)
}

func mswapParseHexLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = mswapLongHex(strings.TrimPrefix(s, "#"))
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or RRGGBB)", raw)
	}
	return [3]float64{
		mswapSRGBToLinear(float64(r) / 255.0),
		mswapSRGBToLinear(float64(g) / 255.0),
		mswapSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mswapSRGBToLinear(c float64) float64 {
	c = mswapClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mswapLinearToSRGB(c float64) float64 {
	c = mswapClamp01(c)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func mswapLinearToHex(r, g, b float64) string {
	ri := uint8(math.Round(mswapLinearToSRGB(r) * 255.0))
	gi := uint8(math.Round(mswapLinearToSRGB(g) * 255.0))
	bi := uint8(math.Round(mswapLinearToSRGB(b) * 255.0))
	return fmt.Sprintf("#%02x%02x%02x", ri, gi, bi)
}

func mswapClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mswapRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

// DefaultCreatedMaterialName names the material EnsureGLBMaterial adds when no name is given.
const DefaultCreatedMaterialName = "material"

// EnsureGLBMaterial gives a GLB without materials one, named name or DefaultCreatedMaterialName, and assigns it to every mesh primitive so that material overrides have a slot to change. A GLB that has materials comes back unchanged with created false.
func EnsureGLBMaterial(glbBytes []byte, name string) (out []byte, created bool, err error) {
	c, err := mswapUnpackGLB(glbBytes)
	if err != nil {
		return nil, false, fmt.Errorf("matswap: %w", err)
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		return nil, false, fmt.Errorf("matswap: %w", err)
	}
	if len(mats) > 0 {
		return glbBytes, false, nil
	}
	name = cmp.Or(strings.TrimSpace(name), DefaultCreatedMaterialName)
	rawName, err := json.Marshal(name)
	if err != nil {
		return nil, false, err
	}
	rawMats, err := json.Marshal([]map[string]json.RawMessage{{"name": rawName}})
	if err != nil {
		return nil, false, err
	}
	c.doc["materials"] = rawMats
	if err := mswapBindMaterialToAllPrimitives(c.doc, 0); err != nil {
		return nil, false, fmt.Errorf("matswap: bind created material: %w", err)
	}
	if out, err = mswapPackGLB(c); err != nil {
		return nil, false, fmt.Errorf("matswap: %w", err)
	}
	return out, true, nil
}

// mswapBindMaterialToAllPrimitives sets the material of every primitive of every mesh in doc to matIndex.
func mswapBindMaterialToAllPrimitives(doc map[string]json.RawMessage, matIndex int) error {
	rawMeshes, ok := doc["meshes"]
	if !ok || len(rawMeshes) == 0 {
		return nil
	}
	var meshes []map[string]json.RawMessage
	if err := json.Unmarshal(rawMeshes, &meshes); err != nil {
		return fmt.Errorf("decode meshes: %w", err)
	}
	rawIdx, err := json.Marshal(matIndex)
	if err != nil {
		return err
	}
	for mi := range meshes {
		rawPrims, ok := meshes[mi]["primitives"]
		if !ok || len(rawPrims) == 0 {
			continue
		}
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(rawPrims, &prims); err != nil {
			return fmt.Errorf("decode mesh %d primitives: %w", mi, err)
		}
		for pi := range prims {
			prims[pi]["material"] = rawIdx
		}
		b, err := json.Marshal(prims)
		if err != nil {
			return err
		}
		meshes[mi]["primitives"] = b
	}
	b, err := json.Marshal(meshes)
	if err != nil {
		return err
	}
	doc["meshes"] = b
	return nil
}
