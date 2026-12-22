package authorbuild

import (
	"encoding/json"
	"math"
	"slices"
)

// MatSwapLibrary is a calibrated material from kiln's material library (kiln matlib -list) that replaces each picked slot's material before matswap's other overrides apply: the slot keeps its name and extras and loses its textures and extensions, as a material built from the preset alone would.
type MatSwapLibrary struct {
	// Name is the preset's name, which the report gives.
	Name string
	// BaseColor is the linear RGBA base colour.
	BaseColor          [4]float64
	Metallic           float64
	Roughness          float64
	IOR                float64
	Transmission       float64
	Clearcoat          float64
	ClearcoatRoughness float64
	// AlphaMode is the glTF alpha mode: OPAQUE, MASK or BLEND.
	AlphaMode   string
	AlphaCutoff float64
	DoubleSided bool
	// Emissive is the linear emitted colour with its strength folded in, so components may exceed 1.
	Emissive [3]float64
}

// matSwapLibraryExtensions are the material extensions a library material can write, which a GLB using them must list in extensionsUsed.
var matSwapLibraryExtensions = []string{"KHR_materials_ior", "KHR_materials_transmission", "KHR_materials_clearcoat", mswapExtEmissive}

// mswapReplaceWithLibrary replaces mat, but for its name and extras, with lib.
func mswapReplaceWithLibrary(mat map[string]json.RawMessage, lib *MatSwapLibrary) error {
	for k := range mat {
		if k != "name" && k != "extras" {
			delete(mat, k)
		}
	}
	set := func(m map[string]json.RawMessage, key string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		m[key] = b
		return nil
	}
	pbr := map[string]json.RawMessage{}
	bc := [4]float64{}
	for i, c := range lib.BaseColor {
		bc[i] = mswapRound6(mswapClamp01(c))
	}
	if err := set(pbr, "baseColorFactor", bc); err != nil {
		return err
	}
	if err := set(pbr, "metallicFactor", mswapRound6(mswapClamp01(lib.Metallic))); err != nil {
		return err
	}
	if err := set(pbr, "roughnessFactor", mswapRound6(mswapClamp01(lib.Roughness))); err != nil {
		return err
	}
	if err := set(mat, "pbrMetallicRoughness", pbr); err != nil {
		return err
	}
	if err := set(mat, "alphaMode", lib.AlphaMode); err != nil {
		return err
	}
	if lib.AlphaMode == "MASK" {
		if err := set(mat, "alphaCutoff", mswapRound6(lib.AlphaCutoff)); err != nil {
			return err
		}
	}
	if lib.DoubleSided {
		if err := set(mat, "doubleSided", true); err != nil {
			return err
		}
	}
	exts := map[string]json.RawMessage{}
	peak := max(lib.Emissive[0], lib.Emissive[1], lib.Emissive[2])
	if peak > 0 {
		strength := 1.0
		if peak > 1 {
			strength = peak
		}
		em := [3]float64{}
		for i, c := range lib.Emissive {
			em[i] = mswapRound6(mswapClamp01(c / strength))
		}
		if err := set(mat, "emissiveFactor", em); err != nil {
			return err
		}
		if strength != 1 {
			if err := set(exts, mswapExtEmissive, map[string]float64{"emissiveStrength": mswapRound6(strength)}); err != nil {
				return err
			}
		}
	}
	if lib.IOR > 0 && math.Abs(lib.IOR-1.5) > 1e-9 {
		if err := set(exts, "KHR_materials_ior", map[string]float64{"ior": mswapRound6(lib.IOR)}); err != nil {
			return err
		}
	}
	if lib.Transmission > 0 {
		if err := set(exts, "KHR_materials_transmission", map[string]float64{"transmissionFactor": mswapRound6(mswapClamp01(lib.Transmission))}); err != nil {
			return err
		}
	}
	if lib.Clearcoat > 0 {
		if err := set(exts, "KHR_materials_clearcoat", map[string]float64{
			"clearcoatFactor":          mswapRound6(mswapClamp01(lib.Clearcoat)),
			"clearcoatRoughnessFactor": mswapRound6(mswapClamp01(lib.ClearcoatRoughness)),
		}); err != nil {
			return err
		}
	}
	if len(exts) > 0 {
		if err := set(mat, "extensions", exts); err != nil {
			return err
		}
	}
	return nil
}

// mswapListLibraryExtensions adds to the document's extensionsUsed every library material extension a material in mats uses.
func mswapListLibraryExtensions(doc map[string]json.RawMessage, mats []map[string]json.RawMessage) error {
	var used []string
	for _, mat := range mats {
		raw, ok := mat["extensions"]
		if !ok {
			continue
		}
		var exts map[string]json.RawMessage
		if err := json.Unmarshal(raw, &exts); err != nil {
			continue
		}
		for _, ext := range matSwapLibraryExtensions {
			if _, ok := exts[ext]; ok && !slices.Contains(used, ext) {
				used = append(used, ext)
			}
		}
	}
	for _, ext := range used {
		if err := mswapEnsureExtensionUsed(doc, ext); err != nil {
			return err
		}
	}
	return nil
}
