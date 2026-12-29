package authorglb

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const (
	gtexGLBMagic   uint32 = 0x46546C67 // "glTF"
	gtexGLBVersion uint32 = 2
	gtexChunkJSON  uint32 = 0x4E4F534A // "JSON"
	gtexChunkBIN   uint32 = 0x004E4942 // "BIN\0"
)

// GLBTexEntry describes one extracted embedded texture from a GLB file.
type GLBTexEntry struct {
	Index    int      `json:"index"`
	Name     string   `json:"name"`
	MimeType string   `json:"mimeType"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	Bytes    int      `json:"bytes"`
	File     string   `json:"file"`
	Usages   []string `json:"usages"`
}

// GLBTexManifest records all textures extracted from a GLB by UnpackGLBTextures.
type GLBTexManifest struct {
	Source       string        `json:"source"`
	TextureCount int           `json:"textureCount"`
	TotalBytes   int           `json:"totalBytes"`
	Textures     []GLBTexEntry `json:"textures"`
}

// GLBTexPackReport summarizes a PackGLBTextures run.
type GLBTexPackReport struct {
	Input         string `json:"input"`
	TexDir        string `json:"texDir"`
	Output        string `json:"output"`
	ReplacedCount int    `json:"replacedCount"`
	BytesBefore   int    `json:"bytesBefore"`
	BytesAfter    int    `json:"bytesAfter"`
}

type gtexChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type gtexGLBContainer struct {
	Doc         map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	binData     []byte
	hasBinChunk bool
	binChunkIdx int
	extraChunks []gtexChunk
}

type gtexImageSource struct {
	rawBytes      []byte
	mimeType      string
	isDataURI     bool
	external      bool
	bufferViewIdx int
}

// UnpackGLBTextures extracts all embedded textures (both bufferView-backed and
// data: URI images) from glbPath into outDir with deterministic filenames and
// writes manifest.json alongside them.
func UnpackGLBTextures(glbPath, outDir string) (GLBTexManifest, error) {
	glbBytes, err := os.ReadFile(glbPath)
	if err != nil {
		return GLBTexManifest{}, fmt.Errorf("glbtex unpack: read %s: %w", glbPath, err)
	}

	c, err := GtexUnpackGLB(glbBytes)
	if err != nil {
		return GLBTexManifest{}, fmt.Errorf("glbtex unpack: %w", err)
	}

	images, err := GtexParseObjectArray(c.Doc, "images")
	if err != nil {
		return GLBTexManifest{}, fmt.Errorf("glbtex unpack: parse images: %w", err)
	}
	bufferViews, err := GtexParseObjectArray(c.Doc, "bufferViews")
	if err != nil {
		return GLBTexManifest{}, fmt.Errorf("glbtex unpack: parse bufferViews: %w", err)
	}

	usagesByImg := gtexCollectImageUsages(c.Doc, len(images))
	texNamesByImg := gtexCollectTextureNames(c.Doc, len(images))

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return GLBTexManifest{}, fmt.Errorf("glbtex unpack: mkdir %s: %w", outDir, err)
	}

	entries := make([]GLBTexEntry, 0, len(images))
	totalBytes := 0

	for i, imgObj := range images {
		src, err := gtexExtractImageSource(imgObj, bufferViews, c.binData)
		if err != nil {
			return GLBTexManifest{}, fmt.Errorf("glbtex unpack: image %d: %w", i, err)
		}
		if src.external {
			continue
		}

		mimeType := src.mimeType
		if mimeType == "" {
			mimeType = gtexSniffMime(src.rawBytes)
		}
		ext := gtexExtForMime(mimeType)

		var imgName string
		if rawName, ok := imgObj["name"]; ok && len(rawName) > 0 {
			_ = json.Unmarshal(rawName, &imgName)
			imgName = strings.TrimSpace(imgName)
		}

		fileStem := imgName
		if fileStem == "" {
			fileStem = texNamesByImg[i]
		}
		if fileStem == "" && len(usagesByImg[i]) > 0 {
			fileStem = gtexSlotHint(usagesByImg[i][0])
		}
		sanitized := GtexSanitizeName(fileStem)
		fileName := fmt.Sprintf("tex_%02d_%s%s", i, sanitized, ext)

		var width, height int
		if cfg, _, decErr := image.DecodeConfig(bytes.NewReader(src.rawBytes)); decErr == nil {
			width = cfg.Width
			height = cfg.Height
		}

		dstPath := filepath.Join(outDir, fileName)
		if err := gtexWriteFileAtomic(dstPath, src.rawBytes); err != nil {
			return GLBTexManifest{}, fmt.Errorf("glbtex unpack: write %s: %w", dstPath, err)
		}

		usages := usagesByImg[i]
		if usages == nil {
			usages = []string{}
		}

		entries = append(entries, GLBTexEntry{
			Index:    i,
			Name:     imgName,
			MimeType: mimeType,
			Width:    width,
			Height:   height,
			Bytes:    len(src.rawBytes),
			File:     fileName,
			Usages:   usages,
		})
		totalBytes += len(src.rawBytes)
	}

	manifest := GLBTexManifest{
		Source:       glbPath,
		TextureCount: len(entries),
		TotalBytes:   totalBytes,
		Textures:     entries,
	}

	manifestBytes, err := gtexMarshalPrettyJSON(manifest)
	if err != nil {
		return GLBTexManifest{}, fmt.Errorf("glbtex unpack: marshal manifest: %w", err)
	}
	manifestPath := filepath.Join(outDir, "manifest.json")
	if err := gtexWriteFileAtomic(manifestPath, manifestBytes); err != nil {
		return GLBTexManifest{}, fmt.Errorf("glbtex unpack: write manifest: %w", err)
	}

	return manifest, nil
}

// PackGLBTextures replaces embedded images in glbPath with files from texDir
// (guided by manifest.json when present, or matching tex_%02d* filenames),
// rebuilds the GLB binary buffer with 4-byte-aligned bufferViews and updated
// MIME types, and writes the result atomically to outPath.
func PackGLBTextures(glbPath, texDir, outPath string) (GLBTexPackReport, error) {
	glbBytes, err := os.ReadFile(glbPath)
	if err != nil {
		return GLBTexPackReport{}, fmt.Errorf("glbtex pack: read %s: %w", glbPath, err)
	}

	c, err := GtexUnpackGLB(glbBytes)
	if err != nil {
		return GLBTexPackReport{}, fmt.Errorf("glbtex pack: %w", err)
	}

	images, err := GtexParseObjectArray(c.Doc, "images")
	if err != nil {
		return GLBTexPackReport{}, fmt.Errorf("glbtex pack: parse images: %w", err)
	}
	bufferViews, err := GtexParseObjectArray(c.Doc, "bufferViews")
	if err != nil {
		return GLBTexPackReport{}, fmt.Errorf("glbtex pack: parse bufferViews: %w", err)
	}

	replFiles, err := gtexResolvePackFiles(texDir)
	if err != nil {
		return GLBTexPackReport{}, fmt.Errorf("glbtex pack: %w", err)
	}

	var (
		bvReplacements = make(map[int][]byte)
		bvClaimed      = make(map[int]bool)
		replacedCount  = 0
		anyBinChanged  = false
		anyDocChanged  = false
	)

	for i, imgObj := range images {
		filePath, ok := replFiles[i]
		if !ok {
			continue
		}

		newBytes, err := os.ReadFile(filePath)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: read replacement for image %d (%s): %w", i, filePath, err)
		}
		if len(newBytes) == 0 {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: replacement for image %d (%s) is empty", i, filePath)
		}

		newMime := gtexSniffMime(newBytes)
		if newMime == "" {
			newMime = gtexMimeForExt(filepath.Ext(filePath))
		}
		if newMime == "" {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: cannot determine MIME type for image %d (%s)", i, filePath)
		}

		src, err := gtexExtractImageSource(imgObj, bufferViews, c.binData)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: image %d: %w", i, err)
		}

		if src.isDataURI {
			uriVal := "data:" + newMime + ";base64," + base64.StdEncoding.EncodeToString(newBytes)
			rawURI, err := json.Marshal(uriVal)
			if err != nil {
				return GLBTexPackReport{}, fmt.Errorf("glbtex pack: image %d: marshal uri: %w", i, err)
			}
			imgObj["uri"] = rawURI
			rawMime, err := json.Marshal(newMime)
			if err != nil {
				return GLBTexPackReport{}, fmt.Errorf("glbtex pack: image %d: marshal mimeType: %w", i, err)
			}
			imgObj["mimeType"] = rawMime
			anyDocChanged = true
			replacedCount++
			continue
		}

		var bvIdx int
		if src.external {
			// Promote external image to embedded bufferView.
			bvIdx = len(bufferViews)
			bufferViews = append(bufferViews, map[string]json.RawMessage{
				"buffer":     json.RawMessage("0"),
				"byteOffset": json.RawMessage("0"),
				"byteLength": json.RawMessage(strconv.Itoa(len(newBytes))),
			})
			delete(imgObj, "uri")
			rawBVIdx, err := json.Marshal(bvIdx)
			if err != nil {
				return GLBTexPackReport{}, fmt.Errorf("glbtex pack: image %d: marshal bufferView: %w", i, err)
			}
			imgObj["bufferView"] = rawBVIdx
		} else {
			bvIdx = src.bufferViewIdx
			if bvClaimed[bvIdx] {
				// Allocate a dedicated bufferView when two images shared one.
				newBVIdx := len(bufferViews)
				bufferViews = append(bufferViews, map[string]json.RawMessage{
					"buffer":     json.RawMessage("0"),
					"byteOffset": json.RawMessage("0"),
					"byteLength": json.RawMessage(strconv.Itoa(len(newBytes))),
				})
				rawBVIdx, err := json.Marshal(newBVIdx)
				if err != nil {
					return GLBTexPackReport{}, fmt.Errorf("glbtex pack: image %d: marshal bufferView: %w", i, err)
				}
				imgObj["bufferView"] = rawBVIdx
				bvIdx = newBVIdx
			}
		}

		bvClaimed[bvIdx] = true
		bvReplacements[bvIdx] = newBytes

		rawMime, err := json.Marshal(newMime)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: image %d: marshal mimeType: %w", i, err)
		}
		imgObj["mimeType"] = rawMime
		anyBinChanged = true
		anyDocChanged = true
		replacedCount++
	}

	if anyBinChanged {
		newBin, err := gtexRepackBin(bufferViews, c.binData, bvReplacements)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: repack bin: %w", err)
		}
		c.binData = newBin
		if c.hasBinChunk {
			c.extraChunks[c.binChunkIdx].Data = newBin
		} else {
			c.binChunkIdx = len(c.extraChunks)
			c.extraChunks = append(c.extraChunks, gtexChunk{
				ChunkType: gtexChunkBIN,
				Data:      newBin,
			})
			c.hasBinChunk = true
		}

		rawBVs, err := json.Marshal(bufferViews)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: marshal bufferViews: %w", err)
		}
		c.Doc["bufferViews"] = rawBVs

		buffers, err := GtexParseObjectArray(c.Doc, "buffers")
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: parse buffers: %w", err)
		}
		if len(buffers) == 0 {
			buffers = []map[string]json.RawMessage{{}}
		}
		rawBufLen, err := json.Marshal(len(newBin))
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: marshal buffer byteLength: %w", err)
		}
		buffers[0]["byteLength"] = rawBufLen
		rawBuffers, err := json.Marshal(buffers)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: marshal buffers: %w", err)
		}
		c.Doc["buffers"] = rawBuffers
	}

	var outGLB []byte
	if anyDocChanged {
		rawImages, err := json.Marshal(images)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: marshal images: %w", err)
		}
		c.Doc["images"] = rawImages

		outGLB, err = GtexPackGLB(c)
		if err != nil {
			return GLBTexPackReport{}, fmt.Errorf("glbtex pack: %w", err)
		}
	} else {
		outGLB = make([]byte, len(glbBytes))
		copy(outGLB, glbBytes)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return GLBTexPackReport{}, fmt.Errorf("glbtex pack: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := gtexWriteFileAtomic(outPath, outGLB); err != nil {
		return GLBTexPackReport{}, fmt.Errorf("glbtex pack: write %s: %w", outPath, err)
	}

	return GLBTexPackReport{
		Input:         glbPath,
		TexDir:        texDir,
		Output:        outPath,
		ReplacedCount: replacedCount,
		BytesBefore:   len(glbBytes),
		BytesAfter:    len(outGLB),
	}, nil
}

func gtexResolvePackFiles(texDir string) (map[int]string, error) {
	info, err := os.Stat(texDir)
	if err != nil {
		return nil, fmt.Errorf("stat texture directory %s: %w", texDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("texture path %s is not a directory", texDir)
	}

	files := make(map[int]string)
	manifestPath := filepath.Join(texDir, "manifest.json")
	if raw, err := os.ReadFile(manifestPath); err == nil {
		var manifest GLBTexManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return nil, fmt.Errorf("parse %s: %w", manifestPath, err)
		}
		for _, entry := range manifest.Textures {
			if entry.Index < 0 || strings.TrimSpace(entry.File) == "" {
				continue
			}
			cleanFile := filepath.Base(entry.File)
			files[entry.Index] = filepath.Join(texDir, cleanFile)
		}
		return files, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", manifestPath, err)
	}

	// Fallback: match tex_<NN>* files in texDir (sorted by os.ReadDir).
	dirEntries, err := os.ReadDir(texDir)
	if err != nil {
		return nil, fmt.Errorf("read directory %s: %w", texDir, err)
	}
	for _, de := range dirEntries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		if !strings.HasPrefix(name, "tex_") {
			continue
		}
		rest := strings.TrimPrefix(name, "tex_")
		digitsEnd := 0
		for digitsEnd < len(rest) && rest[digitsEnd] >= '0' && rest[digitsEnd] <= '9' {
			digitsEnd++
		}
		if digitsEnd == 0 {
			continue
		}
		idx, err := strconv.Atoi(rest[:digitsEnd])
		if err != nil || idx < 0 {
			continue
		}
		if _, exists := files[idx]; !exists {
			files[idx] = filepath.Join(texDir, name)
		}
	}
	return files, nil
}

func GtexUnpackGLB(glb []byte) (*gtexGLBContainer, error) {
	if len(glb) < 20 {
		return nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != gtexGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != gtexGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &gtexGLBContainer{binChunkIdx: -1}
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

		if chunkType == gtexChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			c.Doc = doc
			foundJSON = true
		} else {
			cp := make([]byte, len(chunkData))
			copy(cp, chunkData)
			if chunkType == gtexChunkBIN && !c.hasBinChunk {
				c.binData = cp
				c.hasBinChunk = true
				c.binChunkIdx = len(c.extraChunks)
			}
			c.extraChunks = append(c.extraChunks, gtexChunk{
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

func GtexPackGLB(c *gtexGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.Doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jsonPadded := gtexPadChunk(jsonBytes, 0x20)

	totalLen := 12 + 8 + len(jsonPadded)
	paddedExtra := make([]gtexChunk, len(c.extraChunks))
	for i, ch := range c.extraChunks {
		padByte := byte(0x00)
		if ch.ChunkType == gtexChunkJSON {
			padByte = 0x20
		}
		padded := gtexPadChunk(ch.Data, padByte)
		paddedExtra[i] = gtexChunk{ChunkType: ch.ChunkType, Data: padded}
		totalLen += 8 + len(padded)
	}

	out := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(out[0:4], gtexGLBMagic)
	binary.LittleEndian.PutUint32(out[4:8], gtexGLBVersion)
	binary.LittleEndian.PutUint32(out[8:12], uint32(totalLen))

	pos := 12
	binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(jsonPadded)))
	binary.LittleEndian.PutUint32(out[pos+4:pos+8], gtexChunkJSON)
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

func gtexPadChunk(data []byte, pad byte) []byte {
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

func GtexParseObjectArray(doc map[string]json.RawMessage, key string) ([]map[string]json.RawMessage, error) {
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

func gtexCollectTextureNames(doc map[string]json.RawMessage, numImages int) []string {
	names := make([]string, numImages)
	type texEntry struct {
		Name   string `json:"name"`
		Source *int   `json:"source"`
	}
	var textures []texEntry
	if raw, ok := doc["textures"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &textures)
	}
	for _, t := range textures {
		if t.Source == nil || strings.TrimSpace(t.Name) == "" {
			continue
		}
		ii := *t.Source
		if ii >= 0 && ii < numImages && names[ii] == "" {
			names[ii] = strings.TrimSpace(t.Name)
		}
	}
	return names
}

func gtexCollectImageUsages(doc map[string]json.RawMessage, numImages int) [][]string {
	usages := make([][]string, numImages)

	type texEntry struct {
		Source *int `json:"source"`
	}
	var textures []texEntry
	if raw, ok := doc["textures"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &textures)
	}

	type texRef struct {
		Index *int `json:"index"`
	}
	type pbrEntry struct {
		BaseColorTexture         *texRef `json:"baseColorTexture"`
		MetallicRoughnessTexture *texRef `json:"metallicRoughnessTexture"`
	}
	type matEntry struct {
		PBRMetallicRoughness *pbrEntry `json:"pbrMetallicRoughness"`
		NormalTexture        *texRef   `json:"normalTexture"`
		OcclusionTexture     *texRef   `json:"occlusionTexture"`
		EmissiveTexture      *texRef   `json:"emissiveTexture"`
	}
	var materials []matEntry
	if raw, ok := doc["materials"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &materials)
	}

	record := func(ref *texRef, matIdx int, slot string) {
		if ref == nil || ref.Index == nil {
			return
		}
		ti := *ref.Index
		if ti < 0 || ti >= len(textures) || textures[ti].Source == nil {
			return
		}
		ii := *textures[ti].Source
		if ii < 0 || ii >= numImages {
			return
		}
		usages[ii] = append(usages[ii], fmt.Sprintf("material[%d].%s", matIdx, slot))
	}

	for mIdx, m := range materials {
		if m.PBRMetallicRoughness != nil {
			record(m.PBRMetallicRoughness.BaseColorTexture, mIdx, "baseColorTexture")
			record(m.PBRMetallicRoughness.MetallicRoughnessTexture, mIdx, "metallicRoughnessTexture")
		}
		record(m.NormalTexture, mIdx, "normalTexture")
		record(m.OcclusionTexture, mIdx, "occlusionTexture")
		record(m.EmissiveTexture, mIdx, "emissiveTexture")
	}

	return usages
}

func gtexSlotHint(usage string) string {
	_, slot, ok := strings.Cut(usage, ".")
	if !ok {
		return ""
	}
	switch slot {
	case "baseColorTexture":
		return "basecolor"
	case "metallicRoughnessTexture":
		return "metallic_roughness"
	case "normalTexture":
		return "normal"
	case "occlusionTexture":
		return "occlusion"
	case "emissiveTexture":
		return "emissive"
	default:
		return slot
	}
}

func GtexSanitizeName(name string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-':
			b.WriteRune(r)
			prevUnderscore = false
		default:
			if !prevUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				prevUnderscore = true
			}
		}
	}
	s := strings.Trim(b.String(), "_-")
	if len(s) > 48 {
		s = strings.TrimRight(s[:48], "_-")
	}
	if s == "" {
		return "image"
	}
	return s
}

func gtexExtractImageSource(imgObj map[string]json.RawMessage, bufferViews []map[string]json.RawMessage, binData []byte) (gtexImageSource, error) {
	var mimeType string
	if rawMime, ok := imgObj["mimeType"]; ok && len(rawMime) > 0 {
		_ = json.Unmarshal(rawMime, &mimeType)
		mimeType = strings.ToLower(strings.TrimSpace(mimeType))
	}

	if rawBV, ok := imgObj["bufferView"]; ok && len(rawBV) > 0 {
		var bvIdx int
		if err := json.Unmarshal(rawBV, &bvIdx); err != nil {
			return gtexImageSource{}, fmt.Errorf("invalid bufferView index: %w", err)
		}
		if bvIdx < 0 || bvIdx >= len(bufferViews) {
			return gtexImageSource{}, fmt.Errorf("bufferView %d out of range [0, %d)", bvIdx, len(bufferViews))
		}
		bufIdx, byteOffset, byteLength, err := gtexReadBufferViewSpan(bufferViews[bvIdx])
		if err != nil {
			return gtexImageSource{}, err
		}
		if bufIdx != 0 {
			return gtexImageSource{mimeType: mimeType, external: true}, nil
		}
		if byteOffset < 0 || byteLength < 0 || byteOffset+byteLength > len(binData) {
			return gtexImageSource{}, fmt.Errorf("bufferView %d span [%d:%d] exceeds BIN chunk (%d bytes)", bvIdx, byteOffset, byteOffset+byteLength, len(binData))
		}
		cp := make([]byte, byteLength)
		copy(cp, binData[byteOffset:byteOffset+byteLength])
		return gtexImageSource{
			rawBytes:      cp,
			mimeType:      mimeType,
			bufferViewIdx: bvIdx,
		}, nil
	}

	if rawURI, ok := imgObj["uri"]; ok && len(rawURI) > 0 {
		var uri string
		if err := json.Unmarshal(rawURI, &uri); err != nil {
			return gtexImageSource{}, fmt.Errorf("invalid uri: %w", err)
		}
		if strings.HasPrefix(uri, "data:") {
			mediaType, payload, err := gtexDecodeDataURI(uri)
			if err != nil {
				return gtexImageSource{}, err
			}
			if mimeType == "" {
				mimeType = mediaType
			}
			return gtexImageSource{
				rawBytes:  payload,
				mimeType:  mimeType,
				isDataURI: true,
			}, nil
		}
		return gtexImageSource{mimeType: mimeType, external: true}, nil
	}

	return gtexImageSource{mimeType: mimeType, external: true}, nil
}

func gtexReadBufferViewSpan(bv map[string]json.RawMessage) (bufferIdx, byteOffset, byteLength int, err error) {
	if raw, ok := bv["buffer"]; ok && len(raw) > 0 {
		if err := json.Unmarshal(raw, &bufferIdx); err != nil {
			return 0, 0, 0, fmt.Errorf("invalid bufferView.buffer: %w", err)
		}
	}
	if raw, ok := bv["byteOffset"]; ok && len(raw) > 0 {
		if err := json.Unmarshal(raw, &byteOffset); err != nil {
			return 0, 0, 0, fmt.Errorf("invalid bufferView.byteOffset: %w", err)
		}
	}
	if raw, ok := bv["byteLength"]; ok && len(raw) > 0 {
		if err := json.Unmarshal(raw, &byteLength); err != nil {
			return 0, 0, 0, fmt.Errorf("invalid bufferView.byteLength: %w", err)
		}
	}
	return bufferIdx, byteOffset, byteLength, nil
}

func gtexDecodeDataURI(uri string) (string, []byte, error) {
	rest := strings.TrimPrefix(uri, "data:")
	meta, data, ok := strings.Cut(rest, ",")
	if !ok {
		return "", nil, errors.New("malformed data URI: missing comma")
	}
	parts := strings.Split(meta, ";")
	mediaType := strings.ToLower(strings.TrimSpace(parts[0]))
	isBase64 := false
	for _, p := range parts[1:] {
		if strings.EqualFold(strings.TrimSpace(p), "base64") {
			isBase64 = true
		}
	}
	if !isBase64 {
		return "", nil, errors.New("unsupported non-base64 data URI")
	}
	cleaned := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, data)
	decoded, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return "", nil, fmt.Errorf("decode data URI base64: %w", err)
	}
	return mediaType, decoded, nil
}

func gtexSniffMime(data []byte) string {
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png"
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg"
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	if len(data) >= 12 && bytes.Equal(data[:12], []byte{0xab, 'K', 'T', 'X', ' ', '2', '0', 0xbb, '\r', '\n', 0x1a, '\n'}) {
		return "image/ktx2"
	}
	return ""
}

func gtexExtForMime(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/ktx2":
		return ".ktx2"
	default:
		return ".bin"
	}
}

func gtexMimeForExt(ext string) string {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".ktx2":
		return "image/ktx2"
	default:
		return ""
	}
}

func gtexRepackBin(bufferViews []map[string]json.RawMessage, oldBin []byte, replacements map[int][]byte) ([]byte, error) {
	var newBin []byte
	for i, bv := range bufferViews {
		bufIdx, oldOffset, oldLength, err := gtexReadBufferViewSpan(bv)
		if err != nil {
			return nil, fmt.Errorf("bufferView %d: %w", i, err)
		}
		if bufIdx != 0 {
			continue
		}
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0x00)
		}
		newOffset := len(newBin)
		var payload []byte
		if repl, ok := replacements[i]; ok {
			payload = repl
		} else {
			if oldOffset < 0 || oldLength < 0 || oldOffset+oldLength > len(oldBin) {
				return nil, fmt.Errorf("bufferView %d span [%d:%d] exceeds BIN chunk (%d bytes)", i, oldOffset, oldOffset+oldLength, len(oldBin))
			}
			payload = oldBin[oldOffset : oldOffset+oldLength]
		}
		newBin = append(newBin, payload...)

		rawOff, err := json.Marshal(newOffset)
		if err != nil {
			return nil, err
		}
		rawLen, err := json.Marshal(len(payload))
		if err != nil {
			return nil, err
		}
		bv["byteOffset"] = rawOff
		bv["byteLength"] = rawLen
	}
	for len(newBin)%4 != 0 {
		newBin = append(newBin, 0x00)
	}
	return newBin, nil
}

func gtexMarshalPrettyJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gtexWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".glbtex-*.tmp")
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
