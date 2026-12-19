package authorglb

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
)

const (
	// DefaultTexResizeMaxSize is the default maximum width or height in pixels for ResizeGLBTextures.
	DefaultTexResizeMaxSize = 1024
	// DefaultTexResizeJPEGQuality is the default JPEG encoding quality (1-100) for ResizeGLBTextures.
	DefaultTexResizeJPEGQuality = 85

	txrszGLBMagic   uint32 = 0x46546C67 // "glTF"
	txrszGLBVersion uint32 = 2
	txrszChunkJSON  uint32 = 0x4E4F534A // "JSON"
	txrszChunkBIN   uint32 = 0x004E4942 // "BIN\0"
)

// TexResizeFormat controls output image encoding in ResizeGLBTextures.
type TexResizeFormat string

const (
	TexResizeFormatKeep TexResizeFormat = "keep"
	TexResizeFormatAuto TexResizeFormat = "auto"
	TexResizeFormatPNG  TexResizeFormat = "png"
	TexResizeFormatJPEG TexResizeFormat = "jpeg"
)

// ParseTexResizeFormat validates and canonicalizes a -format flag value.
func ParseTexResizeFormat(raw string) (TexResizeFormat, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return TexResizeFormatKeep, nil
	}
	switch TexResizeFormat(s) {
	case TexResizeFormatKeep, TexResizeFormatAuto, TexResizeFormatPNG, TexResizeFormatJPEG:
		return TexResizeFormat(s), nil
	default:
		return "", fmt.Errorf("unknown format %q (want keep, auto, png or jpeg)", raw)
	}
}

// TexResizeOptions configures ResizeGLBTextures.
type TexResizeOptions struct {
	MaxSize     int
	Pow2        bool
	Format      TexResizeFormat
	JPEGQuality int
}

// DefaultTexResizeOptions returns the default game-export texture optimization settings.
func DefaultTexResizeOptions() TexResizeOptions {
	return TexResizeOptions{
		MaxSize:     DefaultTexResizeMaxSize,
		Pow2:        false,
		Format:      TexResizeFormatKeep,
		JPEGQuality: DefaultTexResizeJPEGQuality,
	}
}

// TexResizeImageReport describes one embedded image before and after ResizeGLBTextures.
type TexResizeImageReport struct {
	Index        int    `json:"index"`
	Role         string `json:"role"`
	WidthBefore  int    `json:"widthBefore"`
	HeightBefore int    `json:"heightBefore"`
	WidthAfter   int    `json:"widthAfter"`
	HeightAfter  int    `json:"heightAfter"`
	MimeBefore   string `json:"mimeBefore"`
	MimeAfter    string `json:"mimeAfter"`
	BytesBefore  int    `json:"bytesBefore"`
	BytesAfter   int    `json:"bytesAfter"`
	HasAlpha     bool   `json:"hasAlpha"`
	Resized      bool   `json:"resized"`
	Converted    bool   `json:"converted"`
}

// TexResizeReport summarizes a ResizeGLBTextures run.
type TexResizeReport struct {
	ImagesTotal     int                    `json:"imagesTotal"`
	ImagesResized   int                    `json:"imagesResized"`
	ImagesConverted int                    `json:"imagesConverted"`
	FileBytesBefore int                    `json:"fileBytesBefore"`
	FileBytesAfter  int                    `json:"fileBytesAfter"`
	SavingsPct      float64                `json:"savingsPct"`
	VRAMMBBefore    float64                `json:"vramMBBefore"`
	VRAMMBAfter     float64                `json:"vramMBAfter"`
	Images          []TexResizeImageReport `json:"images"`
}

type txrszChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type txrszGLBContainer struct {
	doc         map[string]json.RawMessage
	binData     []byte
	hasBinChunk bool
	binChunkIdx int
	extraChunks []txrszChunk
}

// ResizeGLBTextures downscales embedded PNG/JPEG textures in glbBytes to at most opts.MaxSize,
// optionally converts opaque color textures to JPEG, re-normalizes tangent-space normal maps,
// and cleanly repacks the GLB binary buffer with 4-byte alignment.
func ResizeGLBTextures(glbBytes []byte, opts TexResizeOptions) ([]byte, TexResizeReport, error) {
	if err := txrszNormalizeOptions(&opts); err != nil {
		return nil, TexResizeReport{}, err
	}

	c, err := txrszUnpackGLB(glbBytes)
	if err != nil {
		return nil, TexResizeReport{}, fmt.Errorf("texresize: %w", err)
	}

	rep := TexResizeReport{
		FileBytesBefore: len(glbBytes),
		Images:          []TexResizeImageReport{},
	}

	images, err := txrszParseObjectArray(c.doc, "images")
	if err != nil {
		return nil, TexResizeReport{}, fmt.Errorf("texresize: parse images: %w", err)
	}
	if len(images) == 0 {
		out := make([]byte, len(glbBytes))
		copy(out, glbBytes)
		rep.FileBytesAfter = len(out)
		return out, rep, nil
	}

	bufferViews, err := txrszParseObjectArray(c.doc, "bufferViews")
	if err != nil {
		return nil, TexResizeReport{}, fmt.Errorf("texresize: parse bufferViews: %w", err)
	}

	roles := txrszClassifyImageRoles(c.doc, len(images))
	rep.ImagesTotal = len(images)
	rep.Images = make([]TexResizeImageReport, 0, len(images))

	var (
		vramBytesBefore int64
		vramBytesAfter  int64
		bvReplacements  = make(map[int][]byte)
		bvClaimed       = make(map[int]bool)
		anyBinChanged   = false
		anyDocChanged   = false
	)

	for i := range images {
		imgObj := images[i]
		role := roles[i]

		src, err := txrszExtractImageSource(imgObj, bufferViews, c.binData)
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: image %d: %w", i, err)
		}
		if src.external {
			// External file URI cannot be decoded from in-memory GLB bytes; leave untouched.
			rep.Images = append(rep.Images, TexResizeImageReport{
				Index:      i,
				Role:       role,
				MimeBefore: src.mimeType,
				MimeAfter:  src.mimeType,
			})
			continue
		}

		mimeBefore := src.mimeType
		if mimeBefore == "" {
			mimeBefore = txrszSniffMime(src.rawBytes)
		}
		if mimeBefore != "image/png" && mimeBefore != "image/jpeg" {
			// Leave non-PNG/JPEG payloads (e.g. WebP, KTX2) untouched.
			rep.Images = append(rep.Images, TexResizeImageReport{
				Index:       i,
				Role:        role,
				MimeBefore:  mimeBefore,
				MimeAfter:   mimeBefore,
				BytesBefore: len(src.rawBytes),
				BytesAfter:  len(src.rawBytes),
			})
			continue
		}

		decoded, _, err := image.Decode(bytes.NewReader(src.rawBytes))
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: image %d: decode %s: %w", i, mimeBefore, err)
		}

		bounds := decoded.Bounds()
		wBefore, hBefore := bounds.Dx(), bounds.Dy()
		hasAlpha := txrszHasNonOpaqueAlpha(decoded, mimeBefore)
		vramBytesBefore += int64(wBefore) * int64(hBefore) * 4

		wAfter, hAfter := txrszTargetDimensions(wBefore, hBefore, opts.MaxSize, opts.Pow2)
		resized := wAfter != wBefore || hAfter != hBefore

		mimeAfter := txrszTargetMime(mimeBefore, role, hasAlpha, opts.Format)
		converted := mimeAfter != mimeBefore

		outImgBytes := src.rawBytes
		if resized || converted {
			var workImg *image.NRGBA
			if resized {
				nrgba := txrszToNRGBA(decoded)
				workImg = txrszDownscaleBox(nrgba, wAfter, hAfter, role == "normal", hasAlpha)
			} else {
				workImg = txrszToNRGBA(decoded)
			}

			encoded, err := txrszEncodeImage(workImg, mimeAfter, opts.JPEGQuality)
			if err != nil {
				return nil, TexResizeReport{}, fmt.Errorf("texresize: image %d: encode %s: %w", i, mimeAfter, err)
			}
			outImgBytes = encoded

			if src.isDataURI {
				uriVal := "data:" + mimeAfter + ";base64," + base64.StdEncoding.EncodeToString(outImgBytes)
				rawURI, err := json.Marshal(uriVal)
				if err != nil {
					return nil, TexResizeReport{}, fmt.Errorf("texresize: image %d: marshal uri: %w", i, err)
				}
				imgObj["uri"] = rawURI
				if _, hasMime := imgObj["mimeType"]; hasMime || converted {
					rawMime, err := json.Marshal(mimeAfter)
					if err != nil {
						return nil, TexResizeReport{}, fmt.Errorf("texresize: image %d: marshal mimeType: %w", i, err)
					}
					imgObj["mimeType"] = rawMime
				}
				anyDocChanged = true
			} else {
				bvIdx := src.bufferViewIdx
				if bvClaimed[bvIdx] {
					// Another image already replaced this shared bufferView; allocate a fresh bufferView.
					newBVIdx := len(bufferViews)
					newBV := map[string]json.RawMessage{
						"buffer":     json.RawMessage("0"),
						"byteOffset": json.RawMessage("0"),
						"byteLength": json.RawMessage(fmt.Sprintf("%d", len(outImgBytes))),
					}
					bufferViews = append(bufferViews, newBV)
					rawBVIdx, err := json.Marshal(newBVIdx)
					if err != nil {
						return nil, TexResizeReport{}, fmt.Errorf("texresize: image %d: marshal bufferView: %w", i, err)
					}
					imgObj["bufferView"] = rawBVIdx
					bvIdx = newBVIdx
				}
				bvClaimed[bvIdx] = true
				bvReplacements[bvIdx] = outImgBytes

				rawMime, err := json.Marshal(mimeAfter)
				if err != nil {
					return nil, TexResizeReport{}, fmt.Errorf("texresize: image %d: marshal mimeType: %w", i, err)
				}
				imgObj["mimeType"] = rawMime
				anyBinChanged = true
				anyDocChanged = true
			}
		}

		vramBytesAfter += int64(wAfter) * int64(hAfter) * 4
		if resized {
			rep.ImagesResized++
		}
		if converted {
			rep.ImagesConverted++
		}

		rep.Images = append(rep.Images, TexResizeImageReport{
			Index:        i,
			Role:         role,
			WidthBefore:  wBefore,
			HeightBefore: hBefore,
			WidthAfter:   wAfter,
			HeightAfter:  hAfter,
			MimeBefore:   mimeBefore,
			MimeAfter:    mimeAfter,
			BytesBefore:  len(src.rawBytes),
			BytesAfter:   len(outImgBytes),
			HasAlpha:     hasAlpha,
			Resized:      resized,
			Converted:    converted,
		})
	}

	if anyBinChanged {
		newBin, err := txrszRepackBin(bufferViews, c.binData, bvReplacements)
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: repack bin: %w", err)
		}
		c.binData = newBin
		if c.hasBinChunk {
			c.extraChunks[c.binChunkIdx].Data = newBin
		} else {
			c.binChunkIdx = len(c.extraChunks)
			c.extraChunks = append(c.extraChunks, txrszChunk{
				ChunkType: txrszChunkBIN,
				Data:      newBin,
			})
			c.hasBinChunk = true
		}

		rawBVs, err := json.Marshal(bufferViews)
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: marshal bufferViews: %w", err)
		}
		c.doc["bufferViews"] = rawBVs

		buffers, err := txrszParseObjectArray(c.doc, "buffers")
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: parse buffers: %w", err)
		}
		if len(buffers) == 0 {
			buffers = []map[string]json.RawMessage{{}}
		}
		rawBufLen, err := json.Marshal(len(newBin))
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: marshal buffer byteLength: %w", err)
		}
		buffers[0]["byteLength"] = rawBufLen
		rawBuffers, err := json.Marshal(buffers)
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: marshal buffers: %w", err)
		}
		c.doc["buffers"] = rawBuffers
	}

	var outGLB []byte
	if anyDocChanged {
		rawImages, err := json.Marshal(images)
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: marshal images: %w", err)
		}
		c.doc["images"] = rawImages

		outGLB, err = txrszPackGLB(c)
		if err != nil {
			return nil, TexResizeReport{}, fmt.Errorf("texresize: %w", err)
		}
	} else {
		outGLB = make([]byte, len(glbBytes))
		copy(outGLB, glbBytes)
	}

	rep.FileBytesAfter = len(outGLB)
	if rep.FileBytesBefore > 0 {
		rep.SavingsPct = math.Round((float64(rep.FileBytesBefore-rep.FileBytesAfter)*100.0/float64(rep.FileBytesBefore))*100) / 100
	}
	rep.VRAMMBBefore = math.Round((float64(vramBytesBefore)/(1024.0*1024.0))*1e6) / 1e6
	rep.VRAMMBAfter = math.Round((float64(vramBytesAfter)/(1024.0*1024.0))*1e6) / 1e6

	return outGLB, rep, nil
}

func txrszNormalizeOptions(opts *TexResizeOptions) error {
	if opts.MaxSize == 0 {
		opts.MaxSize = DefaultTexResizeMaxSize
	}
	if opts.MaxSize < 1 {
		return fmt.Errorf("texresize: max-size must be >= 1, got %d", opts.MaxSize)
	}
	format, err := ParseTexResizeFormat(string(opts.Format))
	if err != nil {
		return fmt.Errorf("texresize: %w", err)
	}
	opts.Format = format
	if opts.JPEGQuality == 0 {
		opts.JPEGQuality = DefaultTexResizeJPEGQuality
	}
	if opts.JPEGQuality < 1 || opts.JPEGQuality > 100 {
		return fmt.Errorf("texresize: jpeg-quality must be in [1, 100], got %d", opts.JPEGQuality)
	}
	return nil
}

func txrszUnpackGLB(glb []byte) (*txrszGLBContainer, error) {
	if len(glb) < 20 {
		return nil, errors.New("input is too short to be a valid GLB")
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != txrszGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != txrszGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &txrszGLBContainer{binChunkIdx: -1}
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

		if chunkType == txrszChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			c.doc = doc
			foundJSON = true
		} else {
			cp := make([]byte, len(chunkData))
			copy(cp, chunkData)
			if chunkType == txrszChunkBIN && !c.hasBinChunk {
				c.binData = cp
				c.hasBinChunk = true
				c.binChunkIdx = len(c.extraChunks)
			}
			c.extraChunks = append(c.extraChunks, txrszChunk{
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

func txrszPackGLB(c *txrszGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jsonPadded := txrszPadChunk(jsonBytes, 0x20)

	totalLen := 12 + 8 + len(jsonPadded)
	paddedExtra := make([]txrszChunk, len(c.extraChunks))
	for i, ch := range c.extraChunks {
		padByte := byte(0x00)
		if ch.ChunkType == txrszChunkJSON {
			padByte = 0x20
		}
		padded := txrszPadChunk(ch.Data, padByte)
		paddedExtra[i] = txrszChunk{ChunkType: ch.ChunkType, Data: padded}
		totalLen += 8 + len(padded)
	}

	out := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(out[0:4], txrszGLBMagic)
	binary.LittleEndian.PutUint32(out[4:8], txrszGLBVersion)
	binary.LittleEndian.PutUint32(out[8:12], uint32(totalLen))

	pos := 12
	binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(jsonPadded)))
	binary.LittleEndian.PutUint32(out[pos+4:pos+8], txrszChunkJSON)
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

func txrszPadChunk(data []byte, pad byte) []byte {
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

func txrszParseObjectArray(doc map[string]json.RawMessage, key string) ([]map[string]json.RawMessage, error) {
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

func txrszRolePriority(role string) int {
	switch role {
	case "normal":
		return 5
	case "metallicRoughness":
		return 4
	case "occlusion":
		return 3
	case "baseColor":
		return 2
	case "emissive":
		return 1
	default:
		return 0
	}
}

func txrszClassifyImageRoles(doc map[string]json.RawMessage, numImages int) []string {
	roles := make([]string, numImages)
	for i := range roles {
		roles[i] = "other"
	}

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

	assign := func(ref *texRef, role string) {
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
		if txrszRolePriority(role) > txrszRolePriority(roles[ii]) {
			roles[ii] = role
		}
	}

	for _, m := range materials {
		if m.PBRMetallicRoughness != nil {
			assign(m.PBRMetallicRoughness.BaseColorTexture, "baseColor")
			assign(m.PBRMetallicRoughness.MetallicRoughnessTexture, "metallicRoughness")
		}
		assign(m.NormalTexture, "normal")
		assign(m.OcclusionTexture, "occlusion")
		assign(m.EmissiveTexture, "emissive")
	}
	return roles
}

type txrszImageSource struct {
	rawBytes      []byte
	mimeType      string
	isDataURI     bool
	external      bool
	bufferViewIdx int
}

func txrszExtractImageSource(imgObj map[string]json.RawMessage, bufferViews []map[string]json.RawMessage, binData []byte) (txrszImageSource, error) {
	var mimeType string
	if rawMime, ok := imgObj["mimeType"]; ok && len(rawMime) > 0 {
		_ = json.Unmarshal(rawMime, &mimeType)
		mimeType = strings.ToLower(strings.TrimSpace(mimeType))
	}

	if rawBV, ok := imgObj["bufferView"]; ok && len(rawBV) > 0 {
		var bvIdx int
		if err := json.Unmarshal(rawBV, &bvIdx); err != nil {
			return txrszImageSource{}, fmt.Errorf("invalid bufferView index: %w", err)
		}
		if bvIdx < 0 || bvIdx >= len(bufferViews) {
			return txrszImageSource{}, fmt.Errorf("bufferView %d out of range [0, %d)", bvIdx, len(bufferViews))
		}
		bufIdx, byteOffset, byteLength, err := txrszReadBufferViewSpan(bufferViews[bvIdx])
		if err != nil {
			return txrszImageSource{}, err
		}
		if bufIdx != 0 {
			return txrszImageSource{mimeType: mimeType, external: true}, nil
		}
		if byteOffset < 0 || byteLength < 0 || byteOffset+byteLength > len(binData) {
			return txrszImageSource{}, fmt.Errorf("bufferView %d span [%d:%d] exceeds BIN chunk (%d bytes)", bvIdx, byteOffset, byteOffset+byteLength, len(binData))
		}
		cp := make([]byte, byteLength)
		copy(cp, binData[byteOffset:byteOffset+byteLength])
		return txrszImageSource{
			rawBytes:      cp,
			mimeType:      mimeType,
			bufferViewIdx: bvIdx,
		}, nil
	}

	if rawURI, ok := imgObj["uri"]; ok && len(rawURI) > 0 {
		var uri string
		if err := json.Unmarshal(rawURI, &uri); err != nil {
			return txrszImageSource{}, fmt.Errorf("invalid uri: %w", err)
		}
		if strings.HasPrefix(uri, "data:") {
			mediaType, payload, err := txrszDecodeDataURI(uri)
			if err != nil {
				return txrszImageSource{}, err
			}
			if mimeType == "" {
				mimeType = mediaType
			}
			return txrszImageSource{
				rawBytes:  payload,
				mimeType:  mimeType,
				isDataURI: true,
			}, nil
		}
		return txrszImageSource{mimeType: mimeType, external: true}, nil
	}

	return txrszImageSource{mimeType: mimeType, external: true}, nil
}

func txrszReadBufferViewSpan(bv map[string]json.RawMessage) (bufferIdx, byteOffset, byteLength int, err error) {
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

func txrszDecodeDataURI(uri string) (string, []byte, error) {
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

func txrszSniffMime(data []byte) string {
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png"
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg"
	}
	return ""
}

func txrszHasNonOpaqueAlpha(img image.Image, mimeType string) bool {
	if mimeType == "image/jpeg" {
		return false
	}
	switch img.(type) {
	case *image.YCbCr, *image.Gray, *image.Gray16, *image.CMYK:
		return false
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a < 0xffff {
				return true
			}
		}
	}
	return false
}

func txrszTargetDimensions(w, h, maxSize int, pow2 bool) (int, int) {
	if w <= 0 || h <= 0 {
		return w, h
	}
	newW, newH := w, h
	if w > maxSize || h > maxSize {
		if w >= h {
			newW = maxSize
			newH = int(math.Round(float64(h) * float64(maxSize) / float64(w)))
		} else {
			newH = maxSize
			newW = int(math.Round(float64(w) * float64(maxSize) / float64(h)))
		}
		if newW < 1 {
			newW = 1
		}
		if newH < 1 {
			newH = 1
		}
	}
	if pow2 {
		newW = txrszFloorPow2(newW)
		newH = txrszFloorPow2(newH)
	}
	return newW, newH
}

func txrszFloorPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p<<1 <= n {
		p <<= 1
	}
	return p
}

func txrszTargetMime(mimeBefore, role string, hasAlpha bool, format TexResizeFormat) string {
	switch format {
	case TexResizeFormatAuto:
		if (role == "baseColor" || role == "emissive") && !hasAlpha {
			return "image/jpeg"
		}
		return "image/png"
	case TexResizeFormatPNG:
		return "image/png"
	case TexResizeFormatJPEG:
		if hasAlpha {
			return "image/png"
		}
		return "image/jpeg"
	default:
		return mimeBefore
	}
}

func txrszToNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if nrgba, ok := src.(*image.NRGBA); ok {
		for y := 0; y < h; y++ {
			srcOff := (y + b.Min.Y - nrgba.Rect.Min.Y) * nrgba.Stride
			srcStart := srcOff + (b.Min.X-nrgba.Rect.Min.X)*4
			dstStart := y * dst.Stride
			copy(dst.Pix[dstStart:dstStart+w*4], nrgba.Pix[srcStart:srcStart+w*4])
		}
		return dst
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			dst.SetNRGBA(x, y, c)
		}
	}
	return dst
}

// txrszDownscaleBox performs exact area-averaged box downsampling from src to dstW x dstH.
// For tangent-space normal maps (isNormal == true), RGB vectors are averaged in [-1, 1]^3
// and re-normalized to unit length before re-encoding to [0, 255].
func txrszDownscaleBox(src *image.NRGBA, dstW, dstH int, isNormal, hasAlpha bool) *image.NRGBA {
	srcW := src.Bounds().Dx()
	srcH := src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	for dy := 0; dy < dstH; dy++ {
		sy0 := float64(dy) * scaleY
		sy1 := float64(dy+1) * scaleY
		iy0 := int(math.Floor(sy0))
		iy1 := int(math.Ceil(sy1)) - 1
		if iy0 < 0 {
			iy0 = 0
		}
		if iy1 >= srcH {
			iy1 = srcH - 1
		}

		for dx := 0; dx < dstW; dx++ {
			sx0 := float64(dx) * scaleX
			sx1 := float64(dx+1) * scaleX
			ix0 := int(math.Floor(sx0))
			ix1 := int(math.Ceil(sx1)) - 1
			if ix0 < 0 {
				ix0 = 0
			}
			if ix1 >= srcW {
				ix1 = srcW - 1
			}

			var sumW float64
			if isNormal {
				var sumX, sumY, sumZ, sumA float64
				for sy := iy0; sy <= iy1; sy++ {
					wy := math.Min(sy1, float64(sy+1)) - math.Max(sy0, float64(sy))
					if wy <= 0 {
						continue
					}
					rowOff := sy * src.Stride
					for sx := ix0; sx <= ix1; sx++ {
						wx := math.Min(sx1, float64(sx+1)) - math.Max(sx0, float64(sx))
						if wx <= 0 {
							continue
						}
						w := wx * wy
						off := rowOff + sx*4
						nx := (float64(src.Pix[off])/255.0)*2.0 - 1.0
						ny := (float64(src.Pix[off+1])/255.0)*2.0 - 1.0
						nz := (float64(src.Pix[off+2])/255.0)*2.0 - 1.0
						sumX += nx * w
						sumY += ny * w
						sumZ += nz * w
						sumA += float64(src.Pix[off+3]) * w
						sumW += w
					}
				}
				var nx, ny, nz float64 = 0, 0, 1
				var a uint8 = 255
				if sumW > 0 {
					vx, vy, vz := sumX/sumW, sumY/sumW, sumZ/sumW
					length := math.Sqrt(vx*vx + vy*vy + vz*vz)
					if length > 1e-8 {
						nx, ny, nz = vx/length, vy/length, vz/length
					}
					a = txrszClampByte(math.Round(sumA / sumW))
				}
				off := dy*dst.Stride + dx*4
				dst.Pix[off] = txrszClampByte(math.Round((nx*0.5 + 0.5) * 255.0))
				dst.Pix[off+1] = txrszClampByte(math.Round((ny*0.5 + 0.5) * 255.0))
				dst.Pix[off+2] = txrszClampByte(math.Round((nz*0.5 + 0.5) * 255.0))
				dst.Pix[off+3] = a
				continue
			}

			if hasAlpha {
				var sumR, sumG, sumB, sumAW, sumA float64
				for sy := iy0; sy <= iy1; sy++ {
					wy := math.Min(sy1, float64(sy+1)) - math.Max(sy0, float64(sy))
					if wy <= 0 {
						continue
					}
					rowOff := sy * src.Stride
					for sx := ix0; sx <= ix1; sx++ {
						wx := math.Min(sx1, float64(sx+1)) - math.Max(sx0, float64(sx))
						if wx <= 0 {
							continue
						}
						w := wx * wy
						off := rowOff + sx*4
						af := float64(src.Pix[off+3]) / 255.0
						aw := w * af
						sumR += float64(src.Pix[off]) * aw
						sumG += float64(src.Pix[off+1]) * aw
						sumB += float64(src.Pix[off+2]) * aw
						sumAW += aw
						sumA += float64(src.Pix[off+3]) * w
						sumW += w
					}
				}
				var r, g, b, a uint8
				if sumW > 0 {
					a = txrszClampByte(math.Round(sumA / sumW))
				}
				if sumAW > 1e-8 {
					r = txrszClampByte(math.Round(sumR / sumAW))
					g = txrszClampByte(math.Round(sumG / sumAW))
					b = txrszClampByte(math.Round(sumB / sumAW))
				}
				off := dy*dst.Stride + dx*4
				dst.Pix[off] = r
				dst.Pix[off+1] = g
				dst.Pix[off+2] = b
				dst.Pix[off+3] = a
				continue
			}

			var sumR, sumG, sumB float64
			for sy := iy0; sy <= iy1; sy++ {
				wy := math.Min(sy1, float64(sy+1)) - math.Max(sy0, float64(sy))
				if wy <= 0 {
					continue
				}
				rowOff := sy * src.Stride
				for sx := ix0; sx <= ix1; sx++ {
					wx := math.Min(sx1, float64(sx+1)) - math.Max(sx0, float64(sx))
					if wx <= 0 {
						continue
					}
					w := wx * wy
					off := rowOff + sx*4
					sumR += float64(src.Pix[off]) * w
					sumG += float64(src.Pix[off+1]) * w
					sumB += float64(src.Pix[off+2]) * w
					sumW += w
				}
			}
			var r, g, b uint8
			if sumW > 0 {
				r = txrszClampByte(math.Round(sumR / sumW))
				g = txrszClampByte(math.Round(sumG / sumW))
				b = txrszClampByte(math.Round(sumB / sumW))
			}
			off := dy*dst.Stride + dx*4
			dst.Pix[off] = r
			dst.Pix[off+1] = g
			dst.Pix[off+2] = b
			dst.Pix[off+3] = 255
		}
	}
	return dst
}

func txrszClampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func txrszEncodeImage(img *image.NRGBA, mimeType string, jpegQuality int) ([]byte, error) {
	var buf bytes.Buffer
	switch mimeType {
	case "image/png":
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, img); err != nil {
			return nil, err
		}
	case "image/jpeg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported target mimeType %q", mimeType)
	}
	return buf.Bytes(), nil
}

func txrszRepackBin(bufferViews []map[string]json.RawMessage, oldBin []byte, replacements map[int][]byte) ([]byte, error) {
	var newBin []byte
	for i, bv := range bufferViews {
		bufIdx, oldOffset, oldLength, err := txrszReadBufferViewSpan(bv)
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
