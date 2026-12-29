package authorbuild

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const (
	maudGLBMagic         uint32  = 0x46546C67 // "glTF"
	maudGLBVersion       uint32  = 2
	maudChunkJSON        uint32  = 0x4E4F534A // "JSON"
	MaudChunkBIN         uint32  = 0x004E4942 // "BIN\0"
	maudDefaultMaxMats   int     = 16
	maudMinSafeRoughness float64 = 0.04
	maudMetallicLow      float64 = 0.05
	maudMetallicHigh     float64 = 0.95
	maudOpaqueAlphaMin   float64 = 0.999
)

// MatAuditOptions configures AuditMaterialsGLB.
type MatAuditOptions struct {
	MaxMaterials   int
	Dedupe         bool
	PruneUnused    bool
	ClampRoughness float64
	FixOpaqueBlend bool
}

// MatAuditEntry describes one glTF material slot and its audit findings.
type MatAuditEntry struct {
	Index            int        `json:"index"`
	Name             string     `json:"name"`
	UsedByPrimitives int        `json:"usedByPrimitives"`
	AlphaMode        string     `json:"alphaMode"`
	DoubleSided      bool       `json:"doubleSided"`
	BaseColor        [4]float64 `json:"baseColor"`
	Metallic         float64    `json:"metallic"`
	Roughness        float64    `json:"roughness"`
	HasBaseColorTex  bool       `json:"hasBaseColorTex"`
	HasNormalTex     bool       `json:"hasNormalTex"`
	HasMRTex         bool       `json:"hasMRTex"`
	HasEmissive      bool       `json:"hasEmissive"`
	Issues           []string   `json:"issues"`
}

// MatAuditIssue is one real-time material issue reported by AuditMaterialsGLB.
type MatAuditIssue struct {
	Severity      string `json:"severity"`
	Code          string `json:"code"`
	MaterialIndex int    `json:"materialIndex"`
	MaterialName  string `json:"materialName,omitempty"`
	Message       string `json:"message"`
}

// MatAuditReport summarizes the material audit and any auto-fixes applied.
type MatAuditReport struct {
	Input            string          `json:"input"`
	Output           string          `json:"output,omitempty"`
	MaterialCount    int             `json:"materialCount"`
	UsedCount        int             `json:"usedCount"`
	UnusedCount      int             `json:"unusedCount"`
	DuplicateGroups  int             `json:"duplicateGroups"`
	DoubleSidedCount int             `json:"doubleSidedCount"`
	BlendCount       int             `json:"blendCount"`
	Materials        []MatAuditEntry `json:"materials"`
	Issues           []MatAuditIssue `json:"issues"`
	FixedCount       int             `json:"fixedCount"`
	Pass             bool            `json:"pass"`
}

type MaudChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type MaudGLBContainer struct {
	Doc         map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	ExtraChunks []MaudChunk
}

// AuditMaterialsGLB inspects every material in inPath for real-time game-engine
// issues. When outPath is non-empty, it applies requested fixes, remaps mesh
// primitive material indices cleanly, writes the updated GLB atomically to
// outPath, and returns the post-fix audit report.
func AuditMaterialsGLB(inPath, outPath string, opts MatAuditOptions) (MatAuditReport, error) {
	if opts.MaxMaterials < 0 {
		return MatAuditReport{}, fmt.Errorf("mataudit: max-materials must be >= 0, got %d", opts.MaxMaterials)
	}
	maxMats := opts.MaxMaterials
	if maxMats == 0 {
		maxMats = maudDefaultMaxMats
	}
	if math.IsNaN(opts.ClampRoughness) || math.IsInf(opts.ClampRoughness, 0) || opts.ClampRoughness < 0 || opts.ClampRoughness > 1 {
		return MatAuditReport{}, fmt.Errorf("mataudit: clamp-roughness must be in [0, 1], got %v", opts.ClampRoughness)
	}

	inBytes, err := os.ReadFile(inPath)
	if err != nil {
		return MatAuditReport{}, fmt.Errorf("mataudit: read %s: %w", inPath, err)
	}

	c, err := MaudUnpackGLB(inBytes)
	if err != nil {
		return MatAuditReport{}, fmt.Errorf("mataudit: %w", err)
	}

	fixedCount := 0
	if strings.TrimSpace(outPath) != "" {
		n, err := maudApplyFixes(c, opts)
		if err != nil {
			return MatAuditReport{}, fmt.Errorf("mataudit: apply fixes: %w", err)
		}
		fixedCount = n

		outBytes, err := MaudPackGLB(c)
		if err != nil {
			return MatAuditReport{}, fmt.Errorf("mataudit: pack glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return MatAuditReport{}, fmt.Errorf("mataudit: mkdir %s: %w", filepath.Dir(outPath), err)
		}
		if err := maudWriteFileAtomic(outPath, outBytes); err != nil {
			return MatAuditReport{}, fmt.Errorf("mataudit: write %s: %w", outPath, err)
		}
	}

	rep, err := maudInspectDoc(c.Doc, maxMats)
	if err != nil {
		return MatAuditReport{}, fmt.Errorf("mataudit: %w", err)
	}
	rep.Input = inPath
	rep.Output = outPath
	rep.FixedCount = fixedCount
	return rep, nil
}

func maudInspectDoc(doc map[string]json.RawMessage, maxMats int) (MatAuditReport, error) {
	materials, err := maudParseObjectArray(doc, "materials")
	if err != nil {
		return MatAuditReport{}, fmt.Errorf("parse materials: %w", err)
	}
	usedCounts, err := maudCountPrimitiveUses(doc, len(materials))
	if err != nil {
		return MatAuditReport{}, fmt.Errorf("count primitive material uses: %w", err)
	}

	entries := make([]MatAuditEntry, len(materials))
	issues := make([]MatAuditIssue, 0)

	usedCount := 0
	unusedCount := 0
	doubleSidedCount := 0
	blendCount := 0

	sigFirstIdx := make(map[string]int, len(materials))
	sigDupCounted := make(map[string]bool)
	dupGroups := 0

	addMatIssue := func(idx int, name, severity, code, msg string) {
		entries[idx].Issues = append(entries[idx].Issues, code)
		issues = append(issues, MatAuditIssue{
			Severity:      severity,
			Code:          code,
			MaterialIndex: idx,
			MaterialName:  name,
			Message:       msg,
		})
	}

	for i, matObj := range materials {
		e := maudParseMaterialEntry(i, matObj, usedCounts[i])
		entries[i] = e

		if e.UsedByPrimitives > 0 {
			usedCount++
		} else {
			unusedCount++
			addMatIssue(i, e.Name, "warning", "unused-material",
				fmt.Sprintf("material[%d] (%s) is not referenced by any mesh primitive", i, maudDisplayName(i, e.Name)))
		}

		if e.DoubleSided {
			doubleSidedCount++
			if e.AlphaMode == "OPAQUE" {
				addMatIssue(i, e.Name, "warning", "double-sided-opaque",
					fmt.Sprintf("material[%d] (%s) is doubleSided with OPAQUE alphaMode, disabling backface culling", i, maudDisplayName(i, e.Name)))
			}
		}

		if e.AlphaMode == "BLEND" {
			blendCount++
			if e.BaseColor[3] >= maudOpaqueAlphaMin && !e.HasBaseColorTex {
				addMatIssue(i, e.Name, "warning", "opaque-blend",
					fmt.Sprintf("material[%d] (%s) uses BLEND alphaMode with alpha=%.3f and no baseColorTexture", i, maudDisplayName(i, e.Name), e.BaseColor[3]))
			}
		}

		if !e.HasMRTex && e.Metallic > maudMetallicLow && e.Metallic < maudMetallicHigh {
			addMatIssue(i, e.Name, "warning", "non-pbr-metallic",
				fmt.Sprintf("material[%d] (%s) has mid-range metallic=%.3f without metallicRoughnessTexture (PBR expects <=%.2f dielectric or >=%.2f conductor)",
					i, maudDisplayName(i, e.Name), e.Metallic, maudMetallicLow, maudMetallicHigh))
		}

		if e.Roughness < maudMinSafeRoughness && (!e.HasMRTex || e.Roughness <= 1e-6) {
			addMatIssue(i, e.Name, "warning", "zero-roughness",
				fmt.Sprintf("material[%d] (%s) has near-zero roughness=%.3f (< %.2f), causing mirror specular aliasing",
					i, maudDisplayName(i, e.Name), e.Roughness, maudMinSafeRoughness))
		}

		sig := maudMaterialSignature(matObj)
		if firstIdx, exists := sigFirstIdx[sig]; exists {
			if !sigDupCounted[sig] {
				sigDupCounted[sig] = true
				dupGroups++
			}
			addMatIssue(i, e.Name, "warning", "duplicate-material",
				fmt.Sprintf("material[%d] (%s) is identical to material[%d] (%s)",
					i, maudDisplayName(i, e.Name), firstIdx, maudDisplayName(firstIdx, entries[firstIdx].Name)))
		} else {
			sigFirstIdx[sig] = i
		}
	}

	if len(materials) > maxMats {
		issues = append(issues, MatAuditIssue{
			Severity:      "warning",
			Code:          "excessive-materials",
			MaterialIndex: -1,
			Message:       fmt.Sprintf("model has %d material slots, exceeding budget of %d", len(materials), maxMats),
		})
	}

	pass := true
	for _, iss := range issues {
		if iss.Severity == "error" || iss.Severity == "warning" {
			pass = false
			break
		}
	}

	return MatAuditReport{
		MaterialCount:    len(materials),
		UsedCount:        usedCount,
		UnusedCount:      unusedCount,
		DuplicateGroups:  dupGroups,
		DoubleSidedCount: doubleSidedCount,
		BlendCount:       blendCount,
		Materials:        entries,
		Issues:           issues,
		Pass:             pass,
	}, nil
}

func maudApplyFixes(c *MaudGLBContainer, opts MatAuditOptions) (int, error) {
	materials, err := maudParseObjectArray(c.Doc, "materials")
	if err != nil {
		return 0, fmt.Errorf("parse materials: %w", err)
	}
	if len(materials) == 0 {
		return 0, nil
	}

	usedCounts, err := maudCountPrimitiveUses(c.Doc, len(materials))
	if err != nil {
		return 0, fmt.Errorf("count primitive material uses: %w", err)
	}

	fixedCount := 0
	matsChanged := false

	// Step 1: In-place parameter fixes before deduplication so newly identical
	// materials can also be merged when Dedupe is enabled.
	for i, matObj := range materials {
		e := maudParseMaterialEntry(i, matObj, usedCounts[i])

		if opts.FixOpaqueBlend && e.AlphaMode == "BLEND" && e.BaseColor[3] >= maudOpaqueAlphaMin && !e.HasBaseColorTex {
			rawOpaque, err := json.Marshal("OPAQUE")
			if err != nil {
				return 0, err
			}
			matObj["alphaMode"] = rawOpaque
			fixedCount++
			matsChanged = true
		}

		if opts.ClampRoughness > 0 && e.Roughness < opts.ClampRoughness && (!e.HasMRTex || e.Roughness <= 1e-6) {
			pbr, err := maudParseSubObject(matObj, "pbrMetallicRoughness")
			if err != nil {
				return 0, fmt.Errorf("material %d pbrMetallicRoughness: %w", i, err)
			}
			rawRough, err := json.Marshal(opts.ClampRoughness)
			if err != nil {
				return 0, err
			}
			pbr["roughnessFactor"] = rawRough
			rawPBR, err := json.Marshal(pbr)
			if err != nil {
				return 0, err
			}
			matObj["pbrMetallicRoughness"] = rawPBR
			fixedCount++
			matsChanged = true
		}
	}

	// Step 2: Prune unused materials and/or deduplicate identical materials.
	if opts.PruneUnused || opts.Dedupe {
		oldToNew := make([]int, len(materials))
		for i := range oldToNew {
			oldToNew[i] = -1
		}
		newMaterials := make([]map[string]json.RawMessage, 0, len(materials))
		sigToNew := make(map[string]int, len(materials))

		for i, matObj := range materials {
			if opts.PruneUnused && usedCounts[i] == 0 {
				fixedCount++
				matsChanged = true
				continue
			}
			if opts.Dedupe {
				sig := maudMaterialSignature(matObj)
				if existing, ok := sigToNew[sig]; ok {
					oldToNew[i] = existing
					fixedCount++
					matsChanged = true
					continue
				}
				newIdx := len(newMaterials)
				sigToNew[sig] = newIdx
				oldToNew[i] = newIdx
				newMaterials = append(newMaterials, matObj)
				continue
			}
			oldToNew[i] = len(newMaterials)
			newMaterials = append(newMaterials, matObj)
		}

		if matsChanged {
			if err := maudRemapMeshMaterials(c.Doc, oldToNew); err != nil {
				return 0, err
			}
			materials = newMaterials
		}
	}

	if matsChanged {
		if len(materials) == 0 {
			delete(c.Doc, "materials")
		} else {
			rawMats, err := json.Marshal(materials)
			if err != nil {
				return 0, fmt.Errorf("marshal materials: %w", err)
			}
			c.Doc["materials"] = rawMats
		}
	}

	return fixedCount, nil
}

func maudRemapMeshMaterials(doc map[string]json.RawMessage, oldToNew []int) error {
	meshes, err := maudParseObjectArray(doc, "meshes")
	if err != nil {
		return fmt.Errorf("parse meshes: %w", err)
	}
	if len(meshes) == 0 {
		return nil
	}

	meshesChanged := false
	for mIdx, meshObj := range meshes {
		prims, err := maudParseObjectArray(meshObj, "primitives")
		if err != nil {
			return fmt.Errorf("mesh %d parse primitives: %w", mIdx, err)
		}
		primsChanged := false
		for pIdx, prim := range prims {
			if rawMat, ok := prim["material"]; ok && len(rawMat) > 0 {
				var oldIdx int
				if err := json.Unmarshal(rawMat, &oldIdx); err != nil {
					return fmt.Errorf("mesh %d primitive %d material: %w", mIdx, pIdx, err)
				}
				if oldIdx >= 0 && oldIdx < len(oldToNew) {
					newIdx := oldToNew[oldIdx]
					if newIdx < 0 {
						return fmt.Errorf("mesh %d primitive %d references pruned material %d", mIdx, pIdx, oldIdx)
					}
					if newIdx != oldIdx {
						rawNew, err := json.Marshal(newIdx)
						if err != nil {
							return err
						}
						prim["material"] = rawNew
						primsChanged = true
					}
				}
			}

			// Also remap KHR_materials_variants mappings on the primitive if present.
			if changed, err := maudRemapPrimitiveVariants(prim, oldToNew); err != nil {
				return fmt.Errorf("mesh %d primitive %d variants: %w", mIdx, pIdx, err)
			} else if changed {
				primsChanged = true
			}
		}
		if primsChanged {
			rawPrims, err := json.Marshal(prims)
			if err != nil {
				return err
			}
			meshObj["primitives"] = rawPrims
			meshesChanged = true
		}
	}

	if meshesChanged {
		rawMeshes, err := json.Marshal(meshes)
		if err != nil {
			return fmt.Errorf("marshal meshes: %w", err)
		}
		doc["meshes"] = rawMeshes
	}
	return nil
}

func maudRemapPrimitiveVariants(prim map[string]json.RawMessage, oldToNew []int) (bool, error) {
	rawExt, ok := prim["extensions"]
	if !ok || len(rawExt) == 0 {
		return false, nil
	}
	var exts map[string]json.RawMessage
	if err := json.Unmarshal(rawExt, &exts); err != nil {
		return false, nil
	}
	rawVar, ok := exts["KHR_materials_variants"]
	if !ok || len(rawVar) == 0 {
		return false, nil
	}
	var varObj map[string]json.RawMessage
	if err := json.Unmarshal(rawVar, &varObj); err != nil {
		return false, nil
	}
	mappings, err := maudParseObjectArray(varObj, "mappings")
	if err != nil || len(mappings) == 0 {
		return false, nil
	}
	changed := false
	for _, m := range mappings {
		rawMat, ok := m["material"]
		if !ok || len(rawMat) == 0 {
			continue
		}
		var oldIdx int
		if err := json.Unmarshal(rawMat, &oldIdx); err != nil {
			continue
		}
		if oldIdx >= 0 && oldIdx < len(oldToNew) && oldToNew[oldIdx] >= 0 && oldToNew[oldIdx] != oldIdx {
			rawNew, err := json.Marshal(oldToNew[oldIdx])
			if err != nil {
				return false, err
			}
			m["material"] = rawNew
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	rawMappings, err := json.Marshal(mappings)
	if err != nil {
		return false, err
	}
	varObj["mappings"] = rawMappings
	rawVarNew, err := json.Marshal(varObj)
	if err != nil {
		return false, err
	}
	exts["KHR_materials_variants"] = rawVarNew
	rawExtNew, err := json.Marshal(exts)
	if err != nil {
		return false, err
	}
	prim["extensions"] = rawExtNew
	return true, nil
}

func maudCountPrimitiveUses(doc map[string]json.RawMessage, numMaterials int) ([]int, error) {
	counts := make([]int, numMaterials)
	meshes, err := maudParseObjectArray(doc, "meshes")
	if err != nil {
		return nil, err
	}
	for _, meshObj := range meshes {
		prims, err := maudParseObjectArray(meshObj, "primitives")
		if err != nil {
			return nil, err
		}
		for _, prim := range prims {
			if rawMat, ok := prim["material"]; ok && len(rawMat) > 0 {
				var idx int
				if err := json.Unmarshal(rawMat, &idx); err == nil {
					if idx >= 0 && idx < numMaterials {
						counts[idx]++
					}
				}
			}
			// Count KHR_materials_variants references as used so pruning does not break variants.
			if rawExt, ok := prim["extensions"]; ok && len(rawExt) > 0 {
				var exts struct {
					Variants *struct {
						Mappings []struct {
							Material *int `json:"material"`
						} `json:"mappings"`
					} `json:"KHR_materials_variants"`
				}
				if err := json.Unmarshal(rawExt, &exts); err == nil && exts.Variants != nil {
					for _, m := range exts.Variants.Mappings {
						if m.Material != nil && *m.Material >= 0 && *m.Material < numMaterials {
							counts[*m.Material]++
						}
					}
				}
			}
		}
	}
	return counts, nil
}

func maudParseMaterialEntry(idx int, matObj map[string]json.RawMessage, usedBy int) MatAuditEntry {
	e := MatAuditEntry{
		Index:            idx,
		UsedByPrimitives: usedBy,
		AlphaMode:        "OPAQUE",
		BaseColor:        [4]float64{1, 1, 1, 1},
		Metallic:         1.0,
		Roughness:        1.0,
		Issues:           []string{},
	}

	if raw, ok := matObj["name"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &e.Name)
	}
	if raw, ok := matObj["alphaMode"]; ok && len(raw) > 0 {
		var mode string
		if err := json.Unmarshal(raw, &mode); err == nil && strings.TrimSpace(mode) != "" {
			e.AlphaMode = strings.ToUpper(strings.TrimSpace(mode))
		}
	}
	if raw, ok := matObj["doubleSided"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &e.DoubleSided)
	}
	if raw, ok := matObj["normalTexture"]; ok && maudHasTexRef(raw) {
		e.HasNormalTex = true
	}
	if raw, ok := matObj["emissiveTexture"]; ok && maudHasTexRef(raw) {
		e.HasEmissive = true
	}
	if raw, ok := matObj["emissiveFactor"]; ok && len(raw) > 0 {
		var ef []float64
		if err := json.Unmarshal(raw, &ef); err == nil {
			for _, v := range ef {
				if v > 1e-6 {
					e.HasEmissive = true
					break
				}
			}
		}
	}
	if raw, ok := matObj["pbrMetallicRoughness"]; ok && len(raw) > 0 {
		var pbr map[string]json.RawMessage
		if err := json.Unmarshal(raw, &pbr); err == nil && pbr != nil {
			if rawBC, ok := pbr["baseColorFactor"]; ok && len(rawBC) > 0 {
				var bcf []float64
				if err := json.Unmarshal(rawBC, &bcf); err == nil {
					for k := 0; k < len(bcf) && k < 4; k++ {
						e.BaseColor[k] = bcf[k]
					}
				}
			}
			if rawM, ok := pbr["metallicFactor"]; ok && len(rawM) > 0 {
				_ = json.Unmarshal(rawM, &e.Metallic)
			}
			if rawR, ok := pbr["roughnessFactor"]; ok && len(rawR) > 0 {
				_ = json.Unmarshal(rawR, &e.Roughness)
			}
			if rawBCT, ok := pbr["baseColorTexture"]; ok && maudHasTexRef(rawBCT) {
				e.HasBaseColorTex = true
			}
			if rawMRT, ok := pbr["metallicRoughnessTexture"]; ok && maudHasTexRef(rawMRT) {
				e.HasMRTex = true
			}
		}
	}

	return e
}

func maudHasTexRef(raw json.RawMessage) bool {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return false
	}
	var ref struct {
		Index *int `json:"index"`
	}
	if err := json.Unmarshal(raw, &ref); err != nil {
		return false
	}
	return ref.Index != nil && *ref.Index >= 0
}

// MaterialSignature is the canonical JSON form AuditMaterialsGLB compares glTF materials by: the material object without its name, with omitted and explicit glTF defaults made equal. Texture indices stay as written, so a caller comparing materials across files replaces them first.
func MaterialSignature(mat map[string]json.RawMessage) string {
	return maudMaterialSignature(mat)
}

// maudMaterialSignature produces a canonical JSON string for a material with
// its "name" field stripped and standard glTF 2.0 default values normalized, so
// functionally identical materials match deterministically.
func maudMaterialSignature(matObj map[string]json.RawMessage) string {
	norm := make(map[string]any, len(matObj))
	for k, v := range matObj {
		if k == "name" {
			continue
		}
		var decoded any
		if err := json.Unmarshal(v, &decoded); err != nil {
			continue
		}
		norm[k] = decoded
	}

	// Normalize glTF 2.0 defaults so omitted vs explicit defaults compare equal.
	if mode, ok := norm["alphaMode"].(string); !ok || strings.ToUpper(strings.TrimSpace(mode)) == "OPAQUE" {
		delete(norm, "alphaMode")
	} else {
		norm["alphaMode"] = strings.ToUpper(strings.TrimSpace(mode))
	}
	if ds, ok := norm["doubleSided"].(bool); ok && !ds {
		delete(norm, "doubleSided")
	}
	if ef, ok := norm["emissiveFactor"].([]any); ok && maudAllZero(ef) {
		delete(norm, "emissiveFactor")
	}
	if pbr, ok := norm["pbrMetallicRoughness"].(map[string]any); ok {
		if bcf, ok := pbr["baseColorFactor"].([]any); ok && maudAllOne(bcf, 4) {
			delete(pbr, "baseColorFactor")
		}
		if mf, ok := pbr["metallicFactor"].(float64); ok && math.Abs(mf-1.0) <= 1e-9 {
			delete(pbr, "metallicFactor")
		}
		if rf, ok := pbr["roughnessFactor"].(float64); ok && math.Abs(rf-1.0) <= 1e-9 {
			delete(pbr, "roughnessFactor")
		}
		if len(pbr) == 0 {
			delete(norm, "pbrMetallicRoughness")
		}
	}

	b, err := json.Marshal(norm)
	if err != nil {
		return ""
	}
	return string(b)
}

func maudAllZero(vals []any) bool {
	for _, v := range vals {
		f, ok := v.(float64)
		if !ok || math.Abs(f) > 1e-9 {
			return false
		}
	}
	return true
}

func maudAllOne(vals []any, wantLen int) bool {
	if len(vals) != wantLen {
		return false
	}
	for _, v := range vals {
		f, ok := v.(float64)
		if !ok || math.Abs(f-1.0) > 1e-9 {
			return false
		}
	}
	return true
}

func maudDisplayName(idx int, name string) string {
	if strings.TrimSpace(name) == "" {
		return "material_" + strconv.Itoa(idx)
	}
	return name
}

func maudParseSubObject(obj map[string]json.RawMessage, key string) (map[string]json.RawMessage, error) {
	raw, ok := obj[key]
	if !ok || len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return map[string]json.RawMessage{}, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]json.RawMessage{}
	}
	return m, nil
}

func maudParseObjectArray(doc map[string]json.RawMessage, key string) ([]map[string]json.RawMessage, error) {
	raw, ok := doc[key]
	if !ok || len(raw) == 0 {
		return nil, nil
	}
	var arr []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, err
	}
	for i := range arr {
		if arr[i] == nil {
			arr[i] = map[string]json.RawMessage{}
		}
	}
	return arr, nil
}

func MaudUnpackGLB(glb []byte) (*MaudGLBContainer, error) {
	if len(glb) < 20 {
		return nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != maudGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != maudGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &MaudGLBContainer{}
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

		if chunkType == maudChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			c.Doc = doc
			foundJSON = true
		} else {
			cp := make([]byte, len(chunkData))
			copy(cp, chunkData)
			c.ExtraChunks = append(c.ExtraChunks, MaudChunk{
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

func MaudPackGLB(c *MaudGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.Doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jsonPadded := maudPadChunk(jsonBytes, 0x20)

	totalLen := 12 + 8 + len(jsonPadded)
	paddedExtra := make([]MaudChunk, len(c.ExtraChunks))
	for i, ch := range c.ExtraChunks {
		padByte := byte(0x00)
		if ch.ChunkType == maudChunkJSON {
			padByte = 0x20
		}
		padded := maudPadChunk(ch.Data, padByte)
		paddedExtra[i] = MaudChunk{ChunkType: ch.ChunkType, Data: padded}
		totalLen += 8 + len(padded)
	}

	out := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(out[0:4], maudGLBMagic)
	binary.LittleEndian.PutUint32(out[4:8], maudGLBVersion)
	binary.LittleEndian.PutUint32(out[8:12], uint32(totalLen))

	pos := 12
	binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(jsonPadded)))
	binary.LittleEndian.PutUint32(out[pos+4:pos+8], maudChunkJSON)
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

func maudPadChunk(data []byte, pad byte) []byte {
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

func maudWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mataudit-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
