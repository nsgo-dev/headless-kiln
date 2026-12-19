package authormeshobservatory

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	mmasGLBMagic       uint32  = 0x46546C67 // "glTF"
	mmasGLBVersion     uint32  = 2
	mmasChunkJSON      uint32  = 0x4E4F534A // "JSON"
	mmasChunkBIN       uint32  = 0x004E4942 // "BIN\0"
	mmasExtEmissive    string  = "KHR_materials_emissive_strength"
	mmasDefaultMatName string  = "material"
	mmasDefaultEmisStr float64 = 1.0
)

// MeshMatAssignOptions configures AssignMeshMatBytes and AssignMeshMatGLB.
// Only explicitly set fields (non-empty strings or Set* == true) modify targeted materials.
type MeshMatAssignOptions struct {
	// Match is an optional case-insensitive substring filter on material names.
	// Empty matches all materials; if the GLB has zero materials, a new material
	// named Rename (or "material") is created and assigned to all primitives.
	Match string
	// Rename optionally renames matched material(s) (or names a newly created material).
	Rename string
	// Color is an optional sRGB hex color (#RRGGBB or #RRGGBBAA) overriding baseColorFactor
	// after converting sRGB channels to linear PBR float32.
	Color string
	// Alpha optionally overrides baseColorFactor[3] in [0, 1] when SetAlpha is true.
	Alpha    float64
	SetAlpha bool
	// Metallic optionally overrides metallicFactor in [0, 1] when SetMetallic is true.
	Metallic    float64
	SetMetallic bool
	// Roughness optionally overrides roughnessFactor in [0, 1] when SetRoughness is true.
	Roughness    float64
	SetRoughness bool
	// Emissive is an optional sRGB hex color (#RRGGBB) overriding emissiveFactor
	// (scaled by EmissiveStrength, default 1.0).
	Emissive string
	// EmissiveStrength scales emissiveFactor (default 1.0, must be >= 0).
	EmissiveStrength    float64
	SetEmissiveStrength bool
	// AlphaMode optionally overrides glTF alphaMode: "opaque", "mask", or "blend".
	AlphaMode string
	// AlphaCutoff optionally overrides glTF alphaCutoff in [0, 1] when SetAlphaCutoff is true.
	AlphaCutoff    float64
	SetAlphaCutoff bool
	// DoubleSided optionally overrides glTF doubleSided when SetDoubleSided is true.
	DoubleSided    bool
	SetDoubleSided bool
}

// DefaultMeshMatAssignOptions returns default options for AssignMeshMatGLB.
func DefaultMeshMatAssignOptions() MeshMatAssignOptions {
	return MeshMatAssignOptions{
		EmissiveStrength: mmasDefaultEmisStr,
	}
}

// HasAnyOverride reports whether at least one material property override is configured.
func (o MeshMatAssignOptions) HasAnyOverride() bool {
	return strings.TrimSpace(o.Rename) != "" ||
		strings.TrimSpace(o.Color) != "" ||
		o.SetAlpha ||
		o.SetMetallic ||
		o.SetRoughness ||
		strings.TrimSpace(o.Emissive) != "" ||
		o.SetEmissiveStrength ||
		strings.TrimSpace(o.AlphaMode) != "" ||
		o.SetAlphaCutoff ||
		o.SetDoubleSided
}

// ParseMeshMatAssignAlphaMode validates and normalizes an alpha-mode value to glTF's
// canonical OPAQUE, MASK, or BLEND string. Empty input returns "".
func ParseMeshMatAssignAlphaMode(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	switch s {
	case "OPAQUE", "MASK", "BLEND":
		return s, nil
	default:
		return "", fmt.Errorf("meshmatassign: alpha-mode %q must be opaque, mask or blend", raw)
	}
}

// MeshMatAssignReport summarizes an AssignMeshMatBytes or AssignMeshMatGLB run.
type MeshMatAssignReport struct {
	Input             string   `json:"input,omitempty"`
	Output            string   `json:"output,omitempty"`
	MaterialsTotal    int      `json:"materialsTotal"`
	MaterialsModified int      `json:"materialsModified"`
	MaterialsCreated  int      `json:"materialsCreated"`
	ModifiedNames     []string `json:"modifiedNames"`
}

type mmasChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type mmasGLBContainer struct {
	doc         map[string]json.RawMessage
	extraChunks []mmasChunk
}

type mmasParsedOverrides struct {
	match            string
	rename           string
	hasColor         bool
	colorRGB         [3]float64
	hasColorAlpha    bool
	colorAlpha       float64
	setAlpha         bool
	alpha            float64
	setMetallic      bool
	metallic         float64
	setRoughness     bool
	roughness        float64
	hasEmissive      bool
	emissiveRGB      [3]float64
	emissiveStrength float64
	setEmissiveStr   bool
	alphaMode        string
	setAlphaCutoff   bool
	alphaCutoff      float64
	setDoubleSided   bool
	doubleSided      bool
}

// AssignMeshMatGLB loads inPath, applies only explicitly set PBR material overrides to
// matching materials (or creates and binds a new material if the GLB has none), preserves
// all geometry, textures, skins, and animations, and writes the deterministic GLB atomically
// to outPath.
func AssignMeshMatGLB(inPath, outPath string, opts MeshMatAssignOptions) (MeshMatAssignReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshMatAssignReport{}, errors.New("meshmatassign: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshMatAssignReport{}, errors.New("meshmatassign: output path is required")
	}
	if _, err := mmasValidateOptions(opts); err != nil {
		return MeshMatAssignReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshMatAssignReport{}, fmt.Errorf("meshmatassign: resolve %s: %w", inPath, err)
	}
	glbBytes, err := os.ReadFile(absIn)
	if err != nil {
		return MeshMatAssignReport{}, fmt.Errorf("meshmatassign: read %s: %w", inPath, err)
	}

	outBytes, rep, err := AssignMeshMatBytes(glbBytes, opts)
	if err != nil {
		return MeshMatAssignReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMatAssignReport{}, fmt.Errorf("meshmatassign: mkdir: %w", err)
	}
	if err := mmasWriteFileAtomic(outPath, outBytes); err != nil {
		return MeshMatAssignReport{}, fmt.Errorf("meshmatassign: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// AssignMeshMatBytes applies PBR material overrides directly to glbBytes and returns the
// updated deterministic GLB bytes and report.
func AssignMeshMatBytes(glbBytes []byte, opts MeshMatAssignOptions) ([]byte, MeshMatAssignReport, error) {
	ov, err := mmasValidateOptions(opts)
	if err != nil {
		return nil, MeshMatAssignReport{}, err
	}

	c, err := mmasUnpackGLB(glbBytes)
	if err != nil {
		return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: %w", err)
	}
	mats, err := mmasParseMaterials(c.doc)
	if err != nil {
		return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: %w", err)
	}

	rep := MeshMatAssignReport{
		ModifiedNames: []string{},
	}
	usedEmissiveExt := false

	if len(mats) == 0 {
		if ov.match != "" {
			return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: GLB has no materials to match %q", ov.match)
		}
		matName := ov.rename
		if matName == "" {
			matName = mmasDefaultMatName
		}
		newMat := map[string]json.RawMessage{}
		rawName, err := json.Marshal(matName)
		if err != nil {
			return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: marshal name: %w", err)
		}
		newMat["name"] = rawName

		extUsed, err := mmasApplyToMaterial(newMat, ov)
		if err != nil {
			return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: apply created material: %w", err)
		}
		if extUsed {
			usedEmissiveExt = true
		}

		mats = append(mats, newMat)
		if err := mmasBindMaterialToAllPrimitives(c.doc, 0); err != nil {
			return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: bind created material: %w", err)
		}
		rep.MaterialsTotal = 1
		rep.MaterialsModified = 1
		rep.MaterialsCreated = 1
		rep.ModifiedNames = append(rep.ModifiedNames, matName)
	} else {
		rep.MaterialsTotal = len(mats)
		matchLower := strings.ToLower(ov.match)
		for i, mat := range mats {
			name := mmasMaterialName(mat, i)
			if matchLower != "" && !strings.Contains(strings.ToLower(name), matchLower) {
				continue
			}
			if ov.rename != "" {
				rawName, err := json.Marshal(ov.rename)
				if err != nil {
					return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: marshal name: %w", err)
				}
				mat["name"] = rawName
				name = ov.rename
			}
			extUsed, err := mmasApplyToMaterial(mat, ov)
			if err != nil {
				return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: material %d (%s): %w", i, name, err)
			}
			if extUsed {
				usedEmissiveExt = true
			}
			rep.MaterialsModified++
			rep.ModifiedNames = append(rep.ModifiedNames, name)
		}
		if ov.match != "" && rep.MaterialsModified == 0 {
			return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: no material matched %q", ov.match)
		}
	}

	rawMats, err := json.Marshal(mats)
	if err != nil {
		return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: marshal materials: %w", err)
	}
	c.doc["materials"] = rawMats

	if usedEmissiveExt {
		if err := mmasEnsureExtensionUsed(c.doc, mmasExtEmissive); err != nil {
			return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: update extensionsUsed: %w", err)
		}
	}

	outGLB, err := mmasPackGLB(c)
	if err != nil {
		return nil, MeshMatAssignReport{}, fmt.Errorf("meshmatassign: %w", err)
	}
	return outGLB, rep, nil
}

func mmasValidateOptions(opts MeshMatAssignOptions) (mmasParsedOverrides, error) {
	if !opts.HasAnyOverride() {
		return mmasParsedOverrides{}, errors.New("meshmatassign: no material overrides specified")
	}

	ov := mmasParsedOverrides{
		match:            strings.TrimSpace(opts.Match),
		rename:           strings.TrimSpace(opts.Rename),
		setAlpha:         opts.SetAlpha,
		alpha:            opts.Alpha,
		setMetallic:      opts.SetMetallic,
		metallic:         opts.Metallic,
		setRoughness:     opts.SetRoughness,
		roughness:        opts.Roughness,
		setEmissiveStr:   opts.SetEmissiveStrength,
		emissiveStrength: mmasDefaultEmisStr,
		setAlphaCutoff:   opts.SetAlphaCutoff,
		alphaCutoff:      opts.AlphaCutoff,
		setDoubleSided:   opts.SetDoubleSided,
		doubleSided:      opts.DoubleSided,
	}

	if colorRaw := strings.TrimSpace(opts.Color); colorRaw != "" {
		rgb, a, hasA, err := mmasParseHexColorLinear(colorRaw)
		if err != nil {
			return mmasParsedOverrides{}, fmt.Errorf("meshmatassign: color: %w", err)
		}
		ov.hasColor = true
		ov.colorRGB = rgb
		ov.hasColorAlpha = hasA
		ov.colorAlpha = a
	}

	if ov.setAlpha && (!mmasIsFinite(ov.alpha) || ov.alpha < 0 || ov.alpha > 1) {
		return mmasParsedOverrides{}, fmt.Errorf("meshmatassign: alpha must be in [0, 1], got %v", ov.alpha)
	}
	if ov.setMetallic && (!mmasIsFinite(ov.metallic) || ov.metallic < 0 || ov.metallic > 1) {
		return mmasParsedOverrides{}, fmt.Errorf("meshmatassign: metallic must be in [0, 1], got %v", ov.metallic)
	}
	if ov.setRoughness && (!mmasIsFinite(ov.roughness) || ov.roughness < 0 || ov.roughness > 1) {
		return mmasParsedOverrides{}, fmt.Errorf("meshmatassign: roughness must be in [0, 1], got %v", ov.roughness)
	}

	if !mmasIsFinite(opts.EmissiveStrength) || opts.EmissiveStrength < 0 {
		return mmasParsedOverrides{}, fmt.Errorf("meshmatassign: emissive-strength must be >= 0 and finite, got %v", opts.EmissiveStrength)
	}
	if opts.SetEmissiveStrength {
		ov.emissiveStrength = opts.EmissiveStrength
	} else if opts.EmissiveStrength > 0 {
		ov.emissiveStrength = opts.EmissiveStrength
	}

	if emissiveRaw := strings.TrimSpace(opts.Emissive); emissiveRaw != "" {
		rgb, err := mmasParseHexRGBLinear(emissiveRaw)
		if err != nil {
			return mmasParsedOverrides{}, fmt.Errorf("meshmatassign: emissive: %w", err)
		}
		ov.hasEmissive = true
		ov.emissiveRGB = rgb
	}

	if alphaModeRaw := strings.TrimSpace(opts.AlphaMode); alphaModeRaw != "" {
		am, err := ParseMeshMatAssignAlphaMode(alphaModeRaw)
		if err != nil {
			return mmasParsedOverrides{}, err
		}
		ov.alphaMode = am
	}

	if ov.setAlphaCutoff && (!mmasIsFinite(ov.alphaCutoff) || ov.alphaCutoff < 0 || ov.alphaCutoff > 1) {
		return mmasParsedOverrides{}, fmt.Errorf("meshmatassign: alpha-cutoff must be in [0, 1], got %v", ov.alphaCutoff)
	}

	return ov, nil
}

func mmasApplyToMaterial(mat map[string]json.RawMessage, ov mmasParsedOverrides) (bool, error) {
	pbr := mmasReadPBR(mat)
	pbrModified := false

	if ov.hasColor || ov.setAlpha {
		baseColor := [4]float32{1, 1, 1, 1}
		if raw, ok := pbr["baseColorFactor"]; ok {
			var f []float32
			if err := json.Unmarshal(raw, &f); err == nil && len(f) == 4 {
				copy(baseColor[:], f)
			}
		}
		if ov.hasColor {
			baseColor[0] = mmasCleanZero32(float32(mmasClamp01(ov.colorRGB[0])))
			baseColor[1] = mmasCleanZero32(float32(mmasClamp01(ov.colorRGB[1])))
			baseColor[2] = mmasCleanZero32(float32(mmasClamp01(ov.colorRGB[2])))
			if ov.hasColorAlpha {
				baseColor[3] = mmasCleanZero32(float32(mmasClamp01(ov.colorAlpha)))
			}
		}
		if ov.setAlpha {
			baseColor[3] = mmasCleanZero32(float32(mmasClamp01(ov.alpha)))
		}
		b, err := json.Marshal(baseColor)
		if err != nil {
			return false, err
		}
		pbr["baseColorFactor"] = b
		pbrModified = true
	}

	if ov.setMetallic {
		b, err := json.Marshal(mmasCleanZero32(float32(mmasClamp01(ov.metallic))))
		if err != nil {
			return false, err
		}
		pbr["metallicFactor"] = b
		pbrModified = true
	}

	if ov.setRoughness {
		b, err := json.Marshal(mmasCleanZero32(float32(mmasClamp01(ov.roughness))))
		if err != nil {
			return false, err
		}
		pbr["roughnessFactor"] = b
		pbrModified = true
	}

	if pbrModified {
		b, err := json.Marshal(pbr)
		if err != nil {
			return false, err
		}
		mat["pbrMetallicRoughness"] = b
	}

	usedEmissiveExt := false
	if ov.hasEmissive {
		scaled := [3]float64{
			ov.emissiveRGB[0] * ov.emissiveStrength,
			ov.emissiveRGB[1] * ov.emissiveStrength,
			ov.emissiveRGB[2] * ov.emissiveStrength,
		}
		peak := max(scaled[0], max(scaled[1], scaled[2]))
		if peak > 1.0 {
			em := [3]float32{
				mmasCleanZero32(float32(mmasClamp01(scaled[0] / peak))),
				mmasCleanZero32(float32(mmasClamp01(scaled[1] / peak))),
				mmasCleanZero32(float32(mmasClamp01(scaled[2] / peak))),
			}
			b, err := json.Marshal(em)
			if err != nil {
				return false, err
			}
			mat["emissiveFactor"] = b
			if err := mmasSetEmissiveStrengthExt(mat, float32(peak)); err != nil {
				return false, err
			}
			usedEmissiveExt = true
		} else {
			em := [3]float32{
				mmasCleanZero32(float32(mmasClamp01(scaled[0]))),
				mmasCleanZero32(float32(mmasClamp01(scaled[1]))),
				mmasCleanZero32(float32(mmasClamp01(scaled[2]))),
			}
			b, err := json.Marshal(em)
			if err != nil {
				return false, err
			}
			mat["emissiveFactor"] = b
			if err := mmasClearEmissiveStrengthExt(mat); err != nil {
				return false, err
			}
		}
	} else if ov.setEmissiveStr {
		if math.Abs(ov.emissiveStrength-1.0) > 1e-6 {
			if err := mmasSetEmissiveStrengthExt(mat, mmasCleanZero32(float32(ov.emissiveStrength))); err != nil {
				return false, err
			}
			usedEmissiveExt = true
		} else {
			if err := mmasClearEmissiveStrengthExt(mat); err != nil {
				return false, err
			}
		}
	}

	if ov.alphaMode != "" {
		b, err := json.Marshal(ov.alphaMode)
		if err != nil {
			return false, err
		}
		mat["alphaMode"] = b
	}

	if ov.setAlphaCutoff {
		b, err := json.Marshal(mmasCleanZero32(float32(mmasClamp01(ov.alphaCutoff))))
		if err != nil {
			return false, err
		}
		mat["alphaCutoff"] = b
	}

	if ov.setDoubleSided {
		b, err := json.Marshal(ov.doubleSided)
		if err != nil {
			return false, err
		}
		mat["doubleSided"] = b
	}

	return usedEmissiveExt, nil
}

func mmasSetEmissiveStrengthExt(mat map[string]json.RawMessage, strength float32) error {
	exts := map[string]json.RawMessage{}
	if rawExt, ok := mat["extensions"]; ok && len(rawExt) > 0 {
		_ = json.Unmarshal(rawExt, &exts)
	}
	extVal, err := json.Marshal(map[string]float32{"emissiveStrength": mmasCleanZero32(strength)})
	if err != nil {
		return err
	}
	exts[mmasExtEmissive] = extVal
	b, err := json.Marshal(exts)
	if err != nil {
		return err
	}
	mat["extensions"] = b
	return nil
}

func mmasClearEmissiveStrengthExt(mat map[string]json.RawMessage) error {
	rawExt, ok := mat["extensions"]
	if !ok || len(rawExt) == 0 {
		return nil
	}
	exts := map[string]json.RawMessage{}
	if err := json.Unmarshal(rawExt, &exts); err != nil {
		return nil
	}
	if _, exists := exts[mmasExtEmissive]; !exists {
		return nil
	}
	delete(exts, mmasExtEmissive)
	if len(exts) == 0 {
		delete(mat, "extensions")
		return nil
	}
	b, err := json.Marshal(exts)
	if err != nil {
		return err
	}
	mat["extensions"] = b
	return nil
}

func mmasBindMaterialToAllPrimitives(doc map[string]json.RawMessage, matIndex int) error {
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

func mmasUnpackGLB(glb []byte) (*mmasGLBContainer, error) {
	if len(glb) < 20 {
		return nil, errors.New("input is too short to be a valid GLB")
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != mmasGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != mmasGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &mmasGLBContainer{}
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

		if chunkType == mmasChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			c.doc = doc
			foundJSON = true
			continue
		}
		copied := make([]byte, len(chunkData))
		copy(copied, chunkData)
		c.extraChunks = append(c.extraChunks, mmasChunk{
			ChunkType: chunkType,
			Data:      copied,
		})
	}
	if !foundJSON {
		return nil, errors.New("GLB is missing a JSON chunk")
	}
	return c, nil
}

func mmasPackGLB(c *mmasGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jPad := (4 - len(jsonBytes)%4) % 4
	jLen := len(jsonBytes) + jPad

	total := 12 + 8 + jLen
	for _, ch := range c.extraChunks {
		pad := (4 - len(ch.Data)%4) % 4
		total += 8 + len(ch.Data) + pad
	}

	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], mmasGLBMagic)
	binary.LittleEndian.PutUint32(hdr[4:8], mmasGLBVersion)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var chHdr [8]byte
	binary.LittleEndian.PutUint32(chHdr[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(chHdr[4:8], mmasChunkJSON)
	out = append(out, chHdr[:]...)
	out = append(out, jsonBytes...)
	for range jPad {
		out = append(out, 0x20)
	}

	for _, ch := range c.extraChunks {
		pad := (4 - len(ch.Data)%4) % 4
		cLen := len(ch.Data) + pad
		binary.LittleEndian.PutUint32(chHdr[0:4], uint32(cLen))
		binary.LittleEndian.PutUint32(chHdr[4:8], ch.ChunkType)
		out = append(out, chHdr[:]...)
		out = append(out, ch.Data...)
		padByte := byte(0x00)
		if ch.ChunkType == mmasChunkJSON {
			padByte = 0x20
		}
		for range pad {
			out = append(out, padByte)
		}
	}
	return out, nil
}

func mmasParseMaterials(doc map[string]json.RawMessage) ([]map[string]json.RawMessage, error) {
	raw, ok := doc["materials"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var mats []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &mats); err != nil {
		return nil, fmt.Errorf("decode materials: %w", err)
	}
	for i := range mats {
		if mats[i] == nil {
			mats[i] = map[string]json.RawMessage{}
		}
	}
	return mats, nil
}

func mmasReadPBR(mat map[string]json.RawMessage) map[string]json.RawMessage {
	pbr := map[string]json.RawMessage{}
	if raw, ok := mat["pbrMetallicRoughness"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &pbr)
	}
	return pbr
}

func mmasMaterialName(mat map[string]json.RawMessage, index int) string {
	if raw, ok := mat["name"]; ok && len(raw) > 0 {
		var name string
		if err := json.Unmarshal(raw, &name); err == nil && strings.TrimSpace(name) != "" {
			return name
		}
	}
	return fmt.Sprintf("material_%d", index)
}

func mmasEnsureExtensionUsed(doc map[string]json.RawMessage, ext string) error {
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

func mmasParseHexColorLinear(raw string) ([3]float64, float64, bool, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 && len(s) != 8 {
		return [3]float64{}, 0, false, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, 0, false, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", raw)
	}
	rgb := [3]float64{
		mmasSRGBToLinear(float64(r) / 255.0),
		mmasSRGBToLinear(float64(g) / 255.0),
		mmasSRGBToLinear(float64(b) / 255.0),
	}
	if len(s) == 8 {
		a, errA := strconv.ParseUint(s[6:8], 16, 8)
		if errA != nil {
			return [3]float64{}, 0, false, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", raw)
		}
		return rgb, float64(a) / 255.0, true, nil
	}
	return rgb, 1.0, false, nil
}

func mmasParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mmasSRGBToLinear(float64(r) / 255.0),
		mmasSRGBToLinear(float64(g) / 255.0),
		mmasSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mmasSRGBToLinear(c float64) float64 {
	c = mmasClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mmasClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mmasIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmasCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mmasWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshmatassign-*.tmp")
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
