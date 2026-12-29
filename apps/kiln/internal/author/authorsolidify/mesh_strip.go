package authorsolidify

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const (
	mstpGLBMagic   uint32 = 0x46546C67 // "glTF"
	mstpGLBVersion uint32 = 2
	mstpChunkJSON  uint32 = 0x4E4F534A // "JSON"
	mstpChunkBIN   uint32 = 0x004E4942 // "BIN\0"
)

// MeshStripOptions configures StripMeshGLBBytes and StripMeshGLB.
// All fields default to false; at least one Drop* flag or Compact must be true.
type MeshStripOptions struct {
	// DropUV0 removes TEXCOORD_0 vertex attributes from all primitives.
	DropUV0 bool
	// DropUV1 removes TEXCOORD_1 vertex attributes from all primitives.
	DropUV1 bool
	// DropTangents removes TANGENT vertex attributes from all primitives and morph targets.
	DropTangents bool
	// DropColors removes COLOR_0 vertex attributes from all primitives.
	DropColors bool
	// DropNormals removes NORMAL vertex attributes from all primitives and morph targets.
	DropNormals bool
	// DropSkins removes JOINTS_*/WEIGHTS_* attributes, skins array, and node skin references.
	DropSkins bool
	// DropAnims removes the animations array.
	DropAnims bool
	// DropTextures removes images, textures, samplers, and material texture references while keeping PBR scalar factors.
	DropTextures bool
	// DropExtras removes extras metadata across the document and removes cameras.
	DropExtras bool
	// Compact garbage-collects unreferenced accessors/bufferViews and repacks the BIN chunk even when no Drop* flag is set.
	Compact bool
}

// DefaultMeshStripOptions returns the default options (all flags false).
func DefaultMeshStripOptions() MeshStripOptions {
	return MeshStripOptions{}
}

// HasAnyAction reports whether at least one strip option or Compact is enabled.
func (o MeshStripOptions) HasAnyAction() bool {
	return o.DropUV0 ||
		o.DropUV1 ||
		o.DropTangents ||
		o.DropColors ||
		o.DropNormals ||
		o.DropSkins ||
		o.DropAnims ||
		o.DropTextures ||
		o.DropExtras ||
		o.Compact
}

// MeshStripReport summarizes a StripMeshGLBBytes or StripMeshGLB run.
type MeshStripReport struct {
	Input              string   `json:"input,omitempty"`
	Output             string   `json:"output,omitempty"`
	InputBytes         int      `json:"inputBytes"`
	OutputBytes        int      `json:"outputBytes"`
	BytesSaved         int      `json:"bytesSaved"`
	SavingsPct         float64  `json:"savingsPct"`
	StrippedAttributes []string `json:"strippedAttributes"`
	RemovedAccessors   int      `json:"removedAccessors"`
	RemovedBufferViews int      `json:"removedBufferViews"`
	RemovedAnimations  int      `json:"removedAnimations"`
	RemovedSkins       int      `json:"removedSkins"`
	RemovedTextures    int      `json:"removedTextures"`
}

type mstpChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type mstpGLBContainer struct {
	doc         map[string]json.RawMessage
	binData     []byte
	hasBin      bool
	extraChunks []mstpChunk
}

// StripMeshGLB loads inPath, strips requested attributes and sections, garbage-collects
// and compacts the GLB binary buffer, and writes the deterministic GLB atomically to outPath.
func StripMeshGLB(inPath, outPath string, opts MeshStripOptions) (MeshStripReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshStripReport{}, errors.New("meshstrip: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshStripReport{}, errors.New("meshstrip: output path is required")
	}
	if !opts.HasAnyAction() {
		return MeshStripReport{}, errors.New("meshstrip: at least one strip option or Compact must be enabled")
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshStripReport{}, fmt.Errorf("meshstrip: resolve %s: %w", inPath, err)
	}
	glbBytes, err := os.ReadFile(absIn)
	if err != nil {
		return MeshStripReport{}, fmt.Errorf("meshstrip: read %s: %w", inPath, err)
	}

	outBytes, rep, err := StripMeshGLBBytes(glbBytes, opts)
	if err != nil {
		return MeshStripReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshStripReport{}, fmt.Errorf("meshstrip: mkdir: %w", err)
	}
	if err := mstpWriteFileAtomic(outPath, outBytes); err != nil {
		return MeshStripReport{}, fmt.Errorf("meshstrip: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// StripMeshGLBBytes strips requested attributes and sections from a GLB byte slice,
// garbage-collects unreferenced accessors and bufferViews, compacts the BIN chunk to
// 4-byte-aligned live views, and returns the deterministic GLB bytes and report.
func StripMeshGLBBytes(in []byte, opts MeshStripOptions) ([]byte, MeshStripReport, error) {
	if !opts.HasAnyAction() {
		return nil, MeshStripReport{}, errors.New("meshstrip: at least one strip option or Compact must be enabled")
	}

	c, err := mstpUnpackGLB(in)
	if err != nil {
		return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
	}

	rep := MeshStripReport{
		InputBytes:         len(in),
		StrippedAttributes: []string{},
	}

	// 1. Strip requested primitive attributes (and matching morph target attributes).
	strippedAttrs, err := mstpStripMeshAttributes(c.doc, opts)
	if err != nil {
		return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
	}
	rep.StrippedAttributes = strippedAttrs

	// 2. Strip skins and node skin references.
	if opts.DropSkins {
		n, err := mstpArrayLen(c.doc, "skins")
		if err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
		rep.RemovedSkins = n
		delete(c.doc, "skins")
		if err := mstpDeleteNodeKey(c.doc, "skin"); err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
	}

	// 3. Strip animations.
	if opts.DropAnims {
		n, err := mstpArrayLen(c.doc, "animations")
		if err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
		rep.RemovedAnimations = n
		delete(c.doc, "animations")
	}

	// 4. Strip textures, images, samplers, and material texture references.
	if opts.DropTextures {
		n, err := mstpArrayLen(c.doc, "textures")
		if err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
		rep.RemovedTextures = n
		delete(c.doc, "textures")
		delete(c.doc, "images")
		delete(c.doc, "samplers")
		if err := mstpStripMaterialTextures(c.doc); err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
		if err := mstpRemoveExtensionRef(c.doc, "KHR_texture_transform"); err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
	}

	// 5. Strip extras metadata and cameras.
	if opts.DropExtras {
		delete(c.doc, "cameras")
		if err := mstpDeleteNodeKey(c.doc, "camera"); err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
		if err := mstpStripAllExtras(c.doc); err != nil {
			return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
		}
	}

	// 6. Garbage-collect accessors, bufferViews, and compact BIN buffer.
	removedAcc, removedBV, err := mstpCompactBuffers(c)
	if err != nil {
		return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
	}
	rep.RemovedAccessors = removedAcc
	rep.RemovedBufferViews = removedBV

	// 7. Pack deterministic GLB.
	outBytes, err := mstpPackGLB(c)
	if err != nil {
		return nil, MeshStripReport{}, fmt.Errorf("meshstrip: %w", err)
	}
	rep.OutputBytes = len(outBytes)
	rep.BytesSaved = rep.InputBytes - rep.OutputBytes
	if rep.InputBytes > 0 {
		rep.SavingsPct = float64(rep.BytesSaved) * 100.0 / float64(rep.InputBytes)
	}
	return outBytes, rep, nil
}

func mstpShouldDropAttr(name string, opts MeshStripOptions) bool {
	switch name {
	case "TEXCOORD_0":
		return opts.DropUV0
	case "TEXCOORD_1":
		return opts.DropUV1
	case "TANGENT":
		return opts.DropTangents
	case "COLOR_0":
		return opts.DropColors
	case "NORMAL":
		return opts.DropNormals
	}
	if opts.DropSkins && (strings.HasPrefix(name, "JOINTS_") || strings.HasPrefix(name, "WEIGHTS_")) {
		return true
	}
	return false
}

func mstpStripMeshAttributes(doc map[string]json.RawMessage, opts MeshStripOptions) ([]string, error) {
	if !opts.DropUV0 && !opts.DropUV1 && !opts.DropTangents && !opts.DropColors && !opts.DropNormals && !opts.DropSkins {
		return []string{}, nil
	}
	rawMeshes, ok := doc["meshes"]
	if !ok || len(rawMeshes) == 0 || string(rawMeshes) == "null" {
		return []string{}, nil
	}
	var meshes []map[string]json.RawMessage
	if err := json.Unmarshal(rawMeshes, &meshes); err != nil {
		return nil, fmt.Errorf("decode meshes: %w", err)
	}

	strippedSet := map[string]struct{}{}
	changed := false
	for mi := range meshes {
		rawPrims, ok := meshes[mi]["primitives"]
		if !ok || len(rawPrims) == 0 || string(rawPrims) == "null" {
			continue
		}
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(rawPrims, &prims); err != nil {
			return nil, fmt.Errorf("decode mesh %d primitives: %w", mi, err)
		}
		primChanged := false
		for pi := range prims {
			if rawAttrs, ok := prims[pi]["attributes"]; ok && len(rawAttrs) > 0 && string(rawAttrs) != "null" {
				var attrs map[string]int
				if err := json.Unmarshal(rawAttrs, &attrs); err != nil {
					return nil, fmt.Errorf("decode mesh %d primitive %d attributes: %w", mi, pi, err)
				}
				attrChanged := false
				for k := range attrs {
					if mstpShouldDropAttr(k, opts) {
						delete(attrs, k)
						strippedSet[k] = struct{}{}
						attrChanged = true
					}
				}
				if attrChanged {
					b, err := json.Marshal(attrs)
					if err != nil {
						return nil, err
					}
					prims[pi]["attributes"] = b
					primChanged = true
				}
			}

			// Strip matching attributes from morph targets (e.g. NORMAL, TANGENT).
			if rawTargets, ok := prims[pi]["targets"]; ok && len(rawTargets) > 0 && string(rawTargets) != "null" {
				var targets []map[string]int
				if err := json.Unmarshal(rawTargets, &targets); err != nil {
					return nil, fmt.Errorf("decode mesh %d primitive %d targets: %w", mi, pi, err)
				}
				targetsChanged := false
				for ti := range targets {
					for k := range targets[ti] {
						if mstpShouldDropAttr(k, opts) {
							delete(targets[ti], k)
							strippedSet[k] = struct{}{}
							targetsChanged = true
						}
					}
				}
				if targetsChanged {
					b, err := json.Marshal(targets)
					if err != nil {
						return nil, err
					}
					prims[pi]["targets"] = b
					primChanged = true
				}
			}
		}
		if primChanged {
			b, err := json.Marshal(prims)
			if err != nil {
				return nil, err
			}
			meshes[mi]["primitives"] = b
			changed = true
		}
	}

	if changed {
		b, err := json.Marshal(meshes)
		if err != nil {
			return nil, err
		}
		doc["meshes"] = b
	}

	out := make([]string, 0, len(strippedSet))
	for k := range strippedSet {
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}

func mstpArrayLen(doc map[string]json.RawMessage, key string) (int, error) {
	raw, ok := doc[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return 0, fmt.Errorf("decode %s: %w", key, err)
	}
	return len(items), nil
}

func mstpDeleteNodeKey(doc map[string]json.RawMessage, key string) error {
	raw, ok := doc["nodes"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var nodes []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return fmt.Errorf("decode nodes: %w", err)
	}
	changed := false
	for i := range nodes {
		if _, exists := nodes[i][key]; exists {
			delete(nodes[i], key)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	b, err := json.Marshal(nodes)
	if err != nil {
		return err
	}
	doc["nodes"] = b
	return nil
}

func mstpStripMaterialTextures(doc map[string]json.RawMessage) error {
	raw, ok := doc["materials"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var mats []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &mats); err != nil {
		return fmt.Errorf("decode materials: %w", err)
	}

	changed := false
	for i := range mats {
		if mats[i] == nil {
			continue
		}
		for _, k := range []string{"normalTexture", "occlusionTexture", "emissiveTexture"} {
			if _, exists := mats[i][k]; exists {
				delete(mats[i], k)
				changed = true
			}
		}
		if rawPBR, ok := mats[i]["pbrMetallicRoughness"]; ok && len(rawPBR) > 0 && string(rawPBR) != "null" {
			var pbr map[string]json.RawMessage
			if err := json.Unmarshal(rawPBR, &pbr); err != nil {
				return fmt.Errorf("decode material %d pbrMetallicRoughness: %w", i, err)
			}
			pbrChanged := false
			for _, k := range []string{"baseColorTexture", "metallicRoughnessTexture"} {
				if _, exists := pbr[k]; exists {
					delete(pbr, k)
					pbrChanged = true
				}
			}
			if pbrChanged {
				b, err := json.Marshal(pbr)
				if err != nil {
					return err
				}
				mats[i]["pbrMetallicRoughness"] = b
				changed = true
			}
		}
		if rawExts, ok := mats[i]["extensions"]; ok && len(rawExts) > 0 && string(rawExts) != "null" {
			var exts map[string]json.RawMessage
			if err := json.Unmarshal(rawExts, &exts); err == nil {
				extsChanged := false
				for extName, extRaw := range exts {
					var extObj map[string]json.RawMessage
					if err := json.Unmarshal(extRaw, &extObj); err != nil {
						continue
					}
					objChanged := false
					for k := range extObj {
						if strings.HasSuffix(k, "Texture") {
							delete(extObj, k)
							objChanged = true
						}
					}
					if objChanged {
						b, err := json.Marshal(extObj)
						if err != nil {
							return err
						}
						exts[extName] = b
						extsChanged = true
					}
				}
				if extsChanged {
					b, err := json.Marshal(exts)
					if err != nil {
						return err
					}
					mats[i]["extensions"] = b
					changed = true
				}
			}
		}
	}

	if !changed {
		return nil
	}
	b, err := json.Marshal(mats)
	if err != nil {
		return err
	}
	doc["materials"] = b
	return nil
}

func mstpRemoveExtensionRef(doc map[string]json.RawMessage, ext string) error {
	for _, field := range []string{"extensionsUsed", "extensionsRequired"} {
		raw, ok := doc[field]
		if !ok || len(raw) == 0 || string(raw) == "null" {
			continue
		}
		var list []string
		if err := json.Unmarshal(raw, &list); err != nil {
			return fmt.Errorf("decode %s: %w", field, err)
		}
		filtered := list[:0]
		removed := false
		for _, item := range list {
			if item == ext {
				removed = true
				continue
			}
			filtered = append(filtered, item)
		}
		if !removed {
			continue
		}
		if len(filtered) == 0 {
			delete(doc, field)
		} else {
			b, err := json.Marshal(filtered)
			if err != nil {
				return err
			}
			doc[field] = b
		}
	}
	return nil
}

func mstpStripAllExtras(doc map[string]json.RawMessage) error {
	delete(doc, "extras")
	for k, raw := range doc {
		cleaned, changed, err := mstpStripExtrasRaw(raw)
		if err != nil {
			return fmt.Errorf("strip extras in %s: %w", k, err)
		}
		if changed {
			doc[k] = cleaned
		}
	}
	return nil
}

func mstpStripExtrasRaw(raw json.RawMessage) (json.RawMessage, bool, error) {
	trimmed := strings.TrimSpace(string(raw))
	if len(trimmed) == 0 {
		return raw, false, nil
	}
	switch trimmed[0] {
	case '{':
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, false, err
		}
		changed := false
		if _, exists := obj["extras"]; exists {
			delete(obj, "extras")
			changed = true
		}
		for k, v := range obj {
			cleaned, c, err := mstpStripExtrasRaw(v)
			if err != nil {
				return nil, false, err
			}
			if c {
				obj[k] = cleaned
				changed = true
			}
		}
		if !changed {
			return raw, false, nil
		}
		b, err := json.Marshal(obj)
		return b, true, err
	case '[':
		var arr []json.RawMessage
		if err := json.Unmarshal(raw, &arr); err != nil {
			return nil, false, err
		}
		changed := false
		for i, v := range arr {
			cleaned, c, err := mstpStripExtrasRaw(v)
			if err != nil {
				return nil, false, err
			}
			if c {
				arr[i] = cleaned
				changed = true
			}
		}
		if !changed {
			return raw, false, nil
		}
		b, err := json.Marshal(arr)
		return b, true, err
	default:
		return raw, false, nil
	}
}

func mstpCompactBuffers(c *mstpGLBContainer) (removedAcc int, removedBV int, err error) {
	// Parse existing accessors and bufferViews.
	var oldAccessors []map[string]json.RawMessage
	if raw, ok := c.doc["accessors"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &oldAccessors); err != nil {
			return 0, 0, fmt.Errorf("decode accessors: %w", err)
		}
	}
	var oldBufferViews []map[string]json.RawMessage
	if raw, ok := c.doc["bufferViews"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &oldBufferViews); err != nil {
			return 0, 0, fmt.Errorf("decode bufferViews: %w", err)
		}
	}

	// Step A: Collect all live accessor indices.
	liveAcc := map[int]bool{}
	markAcc := func(idx int) error {
		if idx < 0 || idx >= len(oldAccessors) {
			return fmt.Errorf("accessor index %d out of range [0, %d)", idx, len(oldAccessors))
		}
		liveAcc[idx] = true
		return nil
	}

	if err := mstpVisitAccessorRefs(c.doc, markAcc, nil); err != nil {
		return 0, 0, err
	}

	// Build deterministic old->new accessor remap in ascending index order.
	accRemap := make(map[int]int, len(liveAcc))
	newAccessors := make([]map[string]json.RawMessage, 0, len(liveAcc))
	for oldIdx, acc := range oldAccessors {
		if !liveAcc[oldIdx] {
			continue
		}
		accRemap[oldIdx] = len(newAccessors)
		newAccessors = append(newAccessors, acc)
	}
	removedAcc = len(oldAccessors) - len(newAccessors)

	// Rewrite all accessor references with remapped indices.
	if removedAcc > 0 {
		if err := mstpVisitAccessorRefs(c.doc, nil, accRemap); err != nil {
			return 0, 0, err
		}
	}

	// Step B: Collect all live bufferView indices from live accessors, images, and extensions.
	liveBV := map[int]bool{}
	markBV := func(idx int) error {
		if idx < 0 || idx >= len(oldBufferViews) {
			return fmt.Errorf("bufferView index %d out of range [0, %d)", idx, len(oldBufferViews))
		}
		liveBV[idx] = true
		return nil
	}

	if err := mstpVisitBufferViewRefs(c.doc, newAccessors, markBV, nil); err != nil {
		return 0, 0, err
	}

	// Build deterministic old->new bufferView remap in ascending index order.
	bvRemap := make(map[int]int, len(liveBV))
	newBufferViews := make([]map[string]json.RawMessage, 0, len(liveBV))
	for oldIdx, bv := range oldBufferViews {
		if !liveBV[oldIdx] {
			continue
		}
		bvRemap[oldIdx] = len(newBufferViews)
		newBufferViews = append(newBufferViews, bv)
	}
	removedBV = len(oldBufferViews) - len(newBufferViews)

	// Rewrite all bufferView references.
	if removedBV > 0 {
		if err := mstpVisitBufferViewRefs(c.doc, newAccessors, nil, bvRemap); err != nil {
			return 0, 0, err
		}
	}

	// Write back compacted accessors.
	if len(newAccessors) == 0 {
		delete(c.doc, "accessors")
	} else {
		b, err := json.Marshal(newAccessors)
		if err != nil {
			return 0, 0, err
		}
		c.doc["accessors"] = b
	}

	// Step C: Repack live bufferViews referencing GLB BIN chunk (buffer 0 with no URI).
	var buffers []map[string]json.RawMessage
	if raw, ok := c.doc["buffers"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &buffers); err != nil {
			return 0, 0, fmt.Errorf("decode buffers: %w", err)
		}
	}

	glbBinBuffer := len(buffers) > 0 && !mstpHasNonEmptyKey(buffers[0], "uri") && c.hasBin
	if glbBinBuffer {
		newBin := make([]byte, 0, len(c.binData))
		for i := range newBufferViews {
			bufIdx, err := mstpReadIntField(newBufferViews[i], "buffer", 0)
			if err != nil {
				return 0, 0, fmt.Errorf("bufferView %d buffer: %w", i, err)
			}
			if bufIdx != 0 {
				continue
			}
			oldOff, err := mstpReadIntField(newBufferViews[i], "byteOffset", 0)
			if err != nil {
				return 0, 0, fmt.Errorf("bufferView %d byteOffset: %w", i, err)
			}
			byteLen, err := mstpReadIntField(newBufferViews[i], "byteLength", -1)
			if err != nil || byteLen < 0 {
				return 0, 0, fmt.Errorf("bufferView %d missing valid byteLength", i)
			}
			if oldOff < 0 || oldOff+byteLen > len(c.binData) {
				return 0, 0, fmt.Errorf("bufferView %d range [%d:%d] exceeds BIN chunk length %d", i, oldOff, oldOff+byteLen, len(c.binData))
			}

			// Align every packed bufferView to a 4-byte boundary.
			for len(newBin)%4 != 0 {
				newBin = append(newBin, 0)
			}
			newOff := len(newBin)
			newBin = append(newBin, c.binData[oldOff:oldOff+byteLen]...)

			if newOff == 0 {
				delete(newBufferViews[i], "byteOffset")
			} else {
				rawOff, err := json.Marshal(newOff)
				if err != nil {
					return 0, 0, err
				}
				newBufferViews[i]["byteOffset"] = rawOff
			}
		}
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}

		c.binData = newBin
		c.hasBin = len(newBin) > 0

		if len(newBin) == 0 && len(buffers) == 1 {
			delete(c.doc, "buffers")
		} else {
			rawLen, err := json.Marshal(len(newBin))
			if err != nil {
				return 0, 0, err
			}
			buffers[0]["byteLength"] = rawLen
			b, err := json.Marshal(buffers)
			if err != nil {
				return 0, 0, err
			}
			c.doc["buffers"] = b
		}
	}

	if len(newBufferViews) == 0 {
		delete(c.doc, "bufferViews")
	} else {
		b, err := json.Marshal(newBufferViews)
		if err != nil {
			return 0, 0, err
		}
		c.doc["bufferViews"] = b
	}

	return removedAcc, removedBV, nil
}

// mstpVisitAccessorRefs either marks live accessor indices (when mark != nil) or
// remaps them in-place (when remap != nil) across meshes, skins, animations, and GPU instancing nodes.
func mstpVisitAccessorRefs(doc map[string]json.RawMessage, mark func(int) error, remap map[int]int) error {
	// Meshes: primitives[*].attributes[*], primitives[*].indices, primitives[*].targets[*][*]
	if rawMeshes, ok := doc["meshes"]; ok && len(rawMeshes) > 0 && string(rawMeshes) != "null" {
		var meshes []map[string]json.RawMessage
		if err := json.Unmarshal(rawMeshes, &meshes); err != nil {
			return fmt.Errorf("decode meshes: %w", err)
		}
		meshesChanged := false
		for mi := range meshes {
			rawPrims, ok := meshes[mi]["primitives"]
			if !ok || len(rawPrims) == 0 || string(rawPrims) == "null" {
				continue
			}
			var prims []map[string]json.RawMessage
			if err := json.Unmarshal(rawPrims, &prims); err != nil {
				return fmt.Errorf("decode mesh %d primitives: %w", mi, err)
			}
			primsChanged := false
			for pi := range prims {
				if rawAttrs, ok := prims[pi]["attributes"]; ok && len(rawAttrs) > 0 && string(rawAttrs) != "null" {
					var attrs map[string]int
					if err := json.Unmarshal(rawAttrs, &attrs); err != nil {
						return fmt.Errorf("decode mesh %d primitive %d attributes: %w", mi, pi, err)
					}
					for k, idx := range attrs {
						if mark != nil {
							if err := mark(idx); err != nil {
								return err
							}
						}
						if remap != nil {
							attrs[k] = remap[idx]
						}
					}
					if remap != nil {
						b, err := json.Marshal(attrs)
						if err != nil {
							return err
						}
						prims[pi]["attributes"] = b
						primsChanged = true
					}
				}
				if rawIdx, ok := prims[pi]["indices"]; ok && len(rawIdx) > 0 && string(rawIdx) != "null" {
					var idx int
					if err := json.Unmarshal(rawIdx, &idx); err != nil {
						return fmt.Errorf("decode mesh %d primitive %d indices: %w", mi, pi, err)
					}
					if mark != nil {
						if err := mark(idx); err != nil {
							return err
						}
					}
					if remap != nil {
						b, err := json.Marshal(remap[idx])
						if err != nil {
							return err
						}
						prims[pi]["indices"] = b
						primsChanged = true
					}
				}
				if rawTargets, ok := prims[pi]["targets"]; ok && len(rawTargets) > 0 && string(rawTargets) != "null" {
					var targets []map[string]int
					if err := json.Unmarshal(rawTargets, &targets); err != nil {
						return fmt.Errorf("decode mesh %d primitive %d targets: %w", mi, pi, err)
					}
					for ti := range targets {
						for k, idx := range targets[ti] {
							if mark != nil {
								if err := mark(idx); err != nil {
									return err
								}
							}
							if remap != nil {
								targets[ti][k] = remap[idx]
							}
						}
					}
					if remap != nil {
						b, err := json.Marshal(targets)
						if err != nil {
							return err
						}
						prims[pi]["targets"] = b
						primsChanged = true
					}
				}
			}
			if primsChanged {
				b, err := json.Marshal(prims)
				if err != nil {
					return err
				}
				meshes[mi]["primitives"] = b
				meshesChanged = true
			}
		}
		if meshesChanged {
			b, err := json.Marshal(meshes)
			if err != nil {
				return err
			}
			doc["meshes"] = b
		}
	}

	// Skins: skins[*].inverseBindMatrices
	if rawSkins, ok := doc["skins"]; ok && len(rawSkins) > 0 && string(rawSkins) != "null" {
		var skins []map[string]json.RawMessage
		if err := json.Unmarshal(rawSkins, &skins); err != nil {
			return fmt.Errorf("decode skins: %w", err)
		}
		skinsChanged := false
		for si := range skins {
			rawIBM, ok := skins[si]["inverseBindMatrices"]
			if !ok || len(rawIBM) == 0 || string(rawIBM) == "null" {
				continue
			}
			var idx int
			if err := json.Unmarshal(rawIBM, &idx); err != nil {
				return fmt.Errorf("decode skin %d inverseBindMatrices: %w", si, err)
			}
			if mark != nil {
				if err := mark(idx); err != nil {
					return err
				}
			}
			if remap != nil {
				b, err := json.Marshal(remap[idx])
				if err != nil {
					return err
				}
				skins[si]["inverseBindMatrices"] = b
				skinsChanged = true
			}
		}
		if skinsChanged {
			b, err := json.Marshal(skins)
			if err != nil {
				return err
			}
			doc["skins"] = b
		}
	}

	// Animations: animations[*].samplers[*].input & output
	if rawAnims, ok := doc["animations"]; ok && len(rawAnims) > 0 && string(rawAnims) != "null" {
		var anims []map[string]json.RawMessage
		if err := json.Unmarshal(rawAnims, &anims); err != nil {
			return fmt.Errorf("decode animations: %w", err)
		}
		animsChanged := false
		for ai := range anims {
			rawSamplers, ok := anims[ai]["samplers"]
			if !ok || len(rawSamplers) == 0 || string(rawSamplers) == "null" {
				continue
			}
			var samplers []map[string]json.RawMessage
			if err := json.Unmarshal(rawSamplers, &samplers); err != nil {
				return fmt.Errorf("decode animation %d samplers: %w", ai, err)
			}
			samplersChanged := false
			for si := range samplers {
				for _, field := range []string{"input", "output"} {
					rawIdx, ok := samplers[si][field]
					if !ok || len(rawIdx) == 0 || string(rawIdx) == "null" {
						continue
					}
					var idx int
					if err := json.Unmarshal(rawIdx, &idx); err != nil {
						return fmt.Errorf("decode animation %d sampler %d %s: %w", ai, si, field, err)
					}
					if mark != nil {
						if err := mark(idx); err != nil {
							return err
						}
					}
					if remap != nil {
						b, err := json.Marshal(remap[idx])
						if err != nil {
							return err
						}
						samplers[si][field] = b
						samplersChanged = true
					}
				}
			}
			if samplersChanged {
				b, err := json.Marshal(samplers)
				if err != nil {
					return err
				}
				anims[ai]["samplers"] = b
				animsChanged = true
			}
		}
		if animsChanged {
			b, err := json.Marshal(anims)
			if err != nil {
				return err
			}
			doc["animations"] = b
		}
	}

	// Nodes: optional EXT_mesh_gpu_instancing attributes
	if rawNodes, ok := doc["nodes"]; ok && len(rawNodes) > 0 && string(rawNodes) != "null" {
		var nodes []map[string]json.RawMessage
		if err := json.Unmarshal(rawNodes, &nodes); err != nil {
			return fmt.Errorf("decode nodes: %w", err)
		}
		nodesChanged := false
		for ni := range nodes {
			rawExts, ok := nodes[ni]["extensions"]
			if !ok || len(rawExts) == 0 || string(rawExts) == "null" {
				continue
			}
			var exts map[string]json.RawMessage
			if err := json.Unmarshal(rawExts, &exts); err != nil {
				continue
			}
			rawInst, ok := exts["EXT_mesh_gpu_instancing"]
			if !ok || len(rawInst) == 0 || string(rawInst) == "null" {
				continue
			}
			var inst map[string]json.RawMessage
			if err := json.Unmarshal(rawInst, &inst); err != nil {
				continue
			}
			rawAttrs, ok := inst["attributes"]
			if !ok || len(rawAttrs) == 0 || string(rawAttrs) == "null" {
				continue
			}
			var attrs map[string]int
			if err := json.Unmarshal(rawAttrs, &attrs); err != nil {
				continue
			}
			for k, idx := range attrs {
				if mark != nil {
					if err := mark(idx); err != nil {
						return err
					}
				}
				if remap != nil {
					attrs[k] = remap[idx]
				}
			}
			if remap != nil {
				bAttrs, err := json.Marshal(attrs)
				if err != nil {
					return err
				}
				inst["attributes"] = bAttrs
				bInst, err := json.Marshal(inst)
				if err != nil {
					return err
				}
				exts["EXT_mesh_gpu_instancing"] = bInst
				bExts, err := json.Marshal(exts)
				if err != nil {
					return err
				}
				nodes[ni]["extensions"] = bExts
				nodesChanged = true
			}
		}
		if nodesChanged {
			b, err := json.Marshal(nodes)
			if err != nil {
				return err
			}
			doc["nodes"] = b
		}
	}

	return nil
}

// mstpVisitBufferViewRefs either marks live bufferView indices (when mark != nil) or
// remaps them in-place (when remap != nil) across accessors, sparse accessors, images,
// and KHR_draco_mesh_compression extensions.
func mstpVisitBufferViewRefs(
	doc map[string]json.RawMessage,
	accessors []map[string]json.RawMessage,
	mark func(int) error,
	remap map[int]int,
) error {
	// Accessors: bufferView, sparse.indices.bufferView, sparse.values.bufferView
	for ai := range accessors {
		if rawBV, ok := accessors[ai]["bufferView"]; ok && len(rawBV) > 0 && string(rawBV) != "null" {
			var idx int
			if err := json.Unmarshal(rawBV, &idx); err != nil {
				return fmt.Errorf("decode accessor %d bufferView: %w", ai, err)
			}
			if mark != nil {
				if err := mark(idx); err != nil {
					return err
				}
			}
			if remap != nil {
				b, err := json.Marshal(remap[idx])
				if err != nil {
					return err
				}
				accessors[ai]["bufferView"] = b
			}
		}
		if rawSparse, ok := accessors[ai]["sparse"]; ok && len(rawSparse) > 0 && string(rawSparse) != "null" {
			var sparse map[string]json.RawMessage
			if err := json.Unmarshal(rawSparse, &sparse); err != nil {
				return fmt.Errorf("decode accessor %d sparse: %w", ai, err)
			}
			sparseChanged := false
			for _, sub := range []string{"indices", "values"} {
				rawSub, ok := sparse[sub]
				if !ok || len(rawSub) == 0 || string(rawSub) == "null" {
					continue
				}
				var subObj map[string]json.RawMessage
				if err := json.Unmarshal(rawSub, &subObj); err != nil {
					return fmt.Errorf("decode accessor %d sparse.%s: %w", ai, sub, err)
				}
				rawBV, ok := subObj["bufferView"]
				if !ok || len(rawBV) == 0 || string(rawBV) == "null" {
					continue
				}
				var idx int
				if err := json.Unmarshal(rawBV, &idx); err != nil {
					return fmt.Errorf("decode accessor %d sparse.%s.bufferView: %w", ai, sub, err)
				}
				if mark != nil {
					if err := mark(idx); err != nil {
						return err
					}
				}
				if remap != nil {
					b, err := json.Marshal(remap[idx])
					if err != nil {
						return err
					}
					subObj["bufferView"] = b
					bSub, err := json.Marshal(subObj)
					if err != nil {
						return err
					}
					sparse[sub] = bSub
					sparseChanged = true
				}
			}
			if sparseChanged {
				b, err := json.Marshal(sparse)
				if err != nil {
					return err
				}
				accessors[ai]["sparse"] = b
			}
		}
	}

	// Images: images[*].bufferView
	if rawImages, ok := doc["images"]; ok && len(rawImages) > 0 && string(rawImages) != "null" {
		var images []map[string]json.RawMessage
		if err := json.Unmarshal(rawImages, &images); err != nil {
			return fmt.Errorf("decode images: %w", err)
		}
		imagesChanged := false
		for ii := range images {
			rawBV, ok := images[ii]["bufferView"]
			if !ok || len(rawBV) == 0 || string(rawBV) == "null" {
				continue
			}
			var idx int
			if err := json.Unmarshal(rawBV, &idx); err != nil {
				return fmt.Errorf("decode image %d bufferView: %w", ii, err)
			}
			if mark != nil {
				if err := mark(idx); err != nil {
					return err
				}
			}
			if remap != nil {
				b, err := json.Marshal(remap[idx])
				if err != nil {
					return err
				}
				images[ii]["bufferView"] = b
				imagesChanged = true
			}
		}
		if imagesChanged {
			b, err := json.Marshal(images)
			if err != nil {
				return err
			}
			doc["images"] = b
		}
	}

	// Meshes: optional KHR_draco_mesh_compression.bufferView
	if rawMeshes, ok := doc["meshes"]; ok && len(rawMeshes) > 0 && string(rawMeshes) != "null" {
		var meshes []map[string]json.RawMessage
		if err := json.Unmarshal(rawMeshes, &meshes); err != nil {
			return fmt.Errorf("decode meshes: %w", err)
		}
		meshesChanged := false
		for mi := range meshes {
			rawPrims, ok := meshes[mi]["primitives"]
			if !ok || len(rawPrims) == 0 || string(rawPrims) == "null" {
				continue
			}
			var prims []map[string]json.RawMessage
			if err := json.Unmarshal(rawPrims, &prims); err != nil {
				return fmt.Errorf("decode mesh %d primitives: %w", mi, err)
			}
			primsChanged := false
			for pi := range prims {
				rawExts, ok := prims[pi]["extensions"]
				if !ok || len(rawExts) == 0 || string(rawExts) == "null" {
					continue
				}
				var exts map[string]json.RawMessage
				if err := json.Unmarshal(rawExts, &exts); err != nil {
					continue
				}
				rawDraco, ok := exts["KHR_draco_mesh_compression"]
				if !ok || len(rawDraco) == 0 || string(rawDraco) == "null" {
					continue
				}
				var draco map[string]json.RawMessage
				if err := json.Unmarshal(rawDraco, &draco); err != nil {
					continue
				}
				rawBV, ok := draco["bufferView"]
				if !ok || len(rawBV) == 0 || string(rawBV) == "null" {
					continue
				}
				var idx int
				if err := json.Unmarshal(rawBV, &idx); err != nil {
					continue
				}
				if mark != nil {
					if err := mark(idx); err != nil {
						return err
					}
				}
				if remap != nil {
					bBV, err := json.Marshal(remap[idx])
					if err != nil {
						return err
					}
					draco["bufferView"] = bBV
					bDraco, err := json.Marshal(draco)
					if err != nil {
						return err
					}
					exts["KHR_draco_mesh_compression"] = bDraco
					bExts, err := json.Marshal(exts)
					if err != nil {
						return err
					}
					prims[pi]["extensions"] = bExts
					primsChanged = true
				}
			}
			if primsChanged {
				b, err := json.Marshal(prims)
				if err != nil {
					return err
				}
				meshes[mi]["primitives"] = b
				meshesChanged = true
			}
		}
		if meshesChanged {
			b, err := json.Marshal(meshes)
			if err != nil {
				return err
			}
			doc["meshes"] = b
		}
	}

	return nil
}

func mstpReadIntField(obj map[string]json.RawMessage, key string, defaultVal int) (int, error) {
	raw, ok := obj[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return defaultVal, nil
	}
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, err
	}
	return v, nil
}

func mstpHasNonEmptyKey(obj map[string]json.RawMessage, key string) bool {
	raw, ok := obj[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s) != ""
	}
	return true
}

func mstpUnpackGLB(glb []byte) (*mstpGLBContainer, error) {
	if len(glb) < 20 {
		return nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != mstpGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != mstpGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &mstpGLBContainer{}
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

		if chunkType == mstpChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			if doc == nil {
				return nil, errors.New("glTF JSON chunk is null")
			}
			c.doc = doc
			foundJSON = true
			continue
		}
		if chunkType == mstpChunkBIN && !c.hasBin {
			copied := make([]byte, len(chunkData))
			copy(copied, chunkData)
			c.binData = copied
			c.hasBin = true
			continue
		}
		copied := make([]byte, len(chunkData))
		copy(copied, chunkData)
		c.extraChunks = append(c.extraChunks, mstpChunk{
			ChunkType: chunkType,
			Data:      copied,
		})
	}
	if !foundJSON {
		return nil, errors.New("GLB is missing a JSON chunk")
	}
	return c, nil
}

func mstpPackGLB(c *mstpGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jPad := (4 - len(jsonBytes)%4) % 4
	jLen := len(jsonBytes) + jPad

	total := 12 + 8 + jLen
	if c.hasBin && len(c.binData) > 0 {
		bPad := (4 - len(c.binData)%4) % 4
		total += 8 + len(c.binData) + bPad
	}
	for _, ch := range c.extraChunks {
		pad := (4 - len(ch.Data)%4) % 4
		total += 8 + len(ch.Data) + pad
	}

	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], mstpGLBMagic)
	binary.LittleEndian.PutUint32(hdr[4:8], mstpGLBVersion)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var chHdr [8]byte
	binary.LittleEndian.PutUint32(chHdr[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(chHdr[4:8], mstpChunkJSON)
	out = append(out, chHdr[:]...)
	out = append(out, jsonBytes...)
	for range jPad {
		out = append(out, 0x20)
	}

	if c.hasBin && len(c.binData) > 0 {
		bPad := (4 - len(c.binData)%4) % 4
		bLen := len(c.binData) + bPad
		binary.LittleEndian.PutUint32(chHdr[0:4], uint32(bLen))
		binary.LittleEndian.PutUint32(chHdr[4:8], mstpChunkBIN)
		out = append(out, chHdr[:]...)
		out = append(out, c.binData...)
		for range bPad {
			out = append(out, 0x00)
		}
	}

	for _, ch := range c.extraChunks {
		pad := (4 - len(ch.Data)%4) % 4
		cLen := len(ch.Data) + pad
		binary.LittleEndian.PutUint32(chHdr[0:4], uint32(cLen))
		binary.LittleEndian.PutUint32(chHdr[4:8], ch.ChunkType)
		out = append(out, chHdr[:]...)
		out = append(out, ch.Data...)
		padByte := byte(0x00)
		if ch.ChunkType == mstpChunkJSON {
			padByte = 0x20
		}
		for range pad {
			out = append(out, padByte)
		}
	}
	return out, nil
}

func mstpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstrip-*.tmp")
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
