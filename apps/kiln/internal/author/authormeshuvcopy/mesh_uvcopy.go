package authormeshuvcopy

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const (
	muvcpyGLBMagic    uint32 = 0x46546C67 // "glTF"
	muvcpyGLBVersion  uint32 = 2
	muvcpyChunkJSON   uint32 = 0x4E4F534A // "JSON"
	muvcpyChunkBIN    uint32 = 0x004E4942 // "BIN\0"
	muvcpyDefaultMode string = "copy"
	muvcpyDefaultFrom int    = 0
	muvcpyDefaultTo   int    = 1
	muvcpyMinChannel  int    = 0
	muvcpyMaxChannel  int    = 3
)

// MeshUVCopyOptions configures CopyMeshUVGLBBytes and CopyMeshUVGLB.
type MeshUVCopyOptions struct {
	// Mode selects the UV channel operation: "copy" (default), "swap", or "move".
	Mode string
	// From is the source UV channel index in [0, 3] (default 0 -> TEXCOORD_0).
	From int
	// To is the destination UV channel index in [0, 3] (default 1 -> TEXCOORD_1); must differ from From.
	To int
	// OnlyMissing, when true in "copy" mode, skips primitives that already define TEXCOORD_<To>.
	OnlyMissing bool
	// RequireBoth, when true in "swap" mode, skips primitives that lack either TEXCOORD_<From> or TEXCOORD_<To>.
	RequireBoth bool
	// Match is an optional case-insensitive substring filter on material names (empty targets all primitives).
	Match string
}

// DefaultMeshUVCopyOptions returns the default UV copy options (copy TEXCOORD_0 -> TEXCOORD_1).
func DefaultMeshUVCopyOptions() MeshUVCopyOptions {
	return MeshUVCopyOptions{
		Mode: muvcpyDefaultMode,
		From: muvcpyDefaultFrom,
		To:   muvcpyDefaultTo,
	}
}

// ParseMeshUVCopyMode validates and canonicalizes a UV copy mode ("copy", "swap", or "move").
func ParseMeshUVCopyMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "copy", "swap", "move":
		return mode, nil
	default:
		return "", fmt.Errorf("uvfix: invalid mode %q (want copy, swap or move)", raw)
	}
}

// MeshUVCopyReport summarizes a CopyMeshUVGLBBytes or CopyMeshUVGLB run.
type MeshUVCopyReport struct {
	Input              string `json:"input,omitempty"`
	Output             string `json:"output,omitempty"`
	Mode               string `json:"mode"`
	From               int    `json:"from"`
	To                 int    `json:"to"`
	TotalPrimitives    int    `json:"totalPrimitives"`
	ModifiedPrimitives int    `json:"modifiedPrimitives"`
	SkippedPrimitives  int    `json:"skippedPrimitives"`
}

type muvcpyChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type muvcpyGLBContainer struct {
	doc         map[string]json.RawMessage
	extraChunks []muvcpyChunk
}

// CopyMeshUVGLB loads inPath, copies, swaps, or moves the requested TEXCOORD channel
// across all or material-matched primitives while preserving the BIN chunk and all other
// glTF data losslessly, and writes the deterministic GLB atomically to outPath.
func CopyMeshUVGLB(inPath, outPath string, opts MeshUVCopyOptions) (MeshUVCopyReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshUVCopyReport{}, errors.New("uvfix: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshUVCopyReport{}, errors.New("uvfix: output path is required")
	}
	if err := muvcpyNormalizeOptions(&opts); err != nil {
		return MeshUVCopyReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshUVCopyReport{}, fmt.Errorf("uvfix: resolve %s: %w", inPath, err)
	}
	inBytes, err := os.ReadFile(absIn)
	if err != nil {
		return MeshUVCopyReport{}, fmt.Errorf("uvfix: read %s: %w", inPath, err)
	}

	outBytes, rep, err := CopyMeshUVGLBBytes(inBytes, opts)
	if err != nil {
		return MeshUVCopyReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshUVCopyReport{}, fmt.Errorf("uvfix: mkdir: %w", err)
	}
	if err := muvcpyWriteFileAtomic(outPath, outBytes); err != nil {
		return MeshUVCopyReport{}, fmt.Errorf("uvfix: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// CopyMeshUVGLBBytes applies the configured UV channel copy, swap, or move directly to
// GLB bytes and returns the updated deterministic GLB bytes and report.
func CopyMeshUVGLBBytes(in []byte, opts MeshUVCopyOptions) ([]byte, MeshUVCopyReport, error) {
	if err := muvcpyNormalizeOptions(&opts); err != nil {
		return nil, MeshUVCopyReport{}, err
	}

	c, err := muvcpyUnpackGLB(in)
	if err != nil {
		return nil, MeshUVCopyReport{}, fmt.Errorf("uvfix: %w", err)
	}

	matNames, err := muvcpyParseMaterialNames(c.doc)
	if err != nil {
		return nil, MeshUVCopyReport{}, fmt.Errorf("uvfix: %w", err)
	}

	rep := MeshUVCopyReport{
		Mode: opts.Mode,
		From: opts.From,
		To:   opts.To,
	}

	if err := muvcpyApplyToMeshes(c.doc, matNames, opts, &rep); err != nil {
		return nil, MeshUVCopyReport{}, fmt.Errorf("uvfix: %w", err)
	}

	outGLB, err := muvcpyPackGLB(c)
	if err != nil {
		return nil, MeshUVCopyReport{}, fmt.Errorf("uvfix: %w", err)
	}
	return outGLB, rep, nil
}

func muvcpyNormalizeOptions(o *MeshUVCopyOptions) error {
	if strings.TrimSpace(o.Mode) == "" {
		o.Mode = muvcpyDefaultMode
	} else {
		mode, err := ParseMeshUVCopyMode(o.Mode)
		if err != nil {
			return err
		}
		o.Mode = mode
	}
	if o.From < muvcpyMinChannel || o.From > muvcpyMaxChannel {
		return fmt.Errorf("uvfix: from channel must be in [%d, %d], got %d", muvcpyMinChannel, muvcpyMaxChannel, o.From)
	}
	if o.To < muvcpyMinChannel || o.To > muvcpyMaxChannel {
		return fmt.Errorf("uvfix: to channel must be in [%d, %d], got %d", muvcpyMinChannel, muvcpyMaxChannel, o.To)
	}
	if o.From == o.To {
		return fmt.Errorf("uvfix: from and to channels must differ (both %d)", o.From)
	}
	o.Match = strings.TrimSpace(o.Match)
	return nil
}

func muvcpyApplyToMeshes(doc map[string]json.RawMessage, matNames []string, opts MeshUVCopyOptions, rep *MeshUVCopyReport) error {
	rawMeshes, ok := doc["meshes"]
	if !ok || len(rawMeshes) == 0 || string(rawMeshes) == "null" {
		return nil
	}
	var meshes []map[string]json.RawMessage
	if err := json.Unmarshal(rawMeshes, &meshes); err != nil {
		return fmt.Errorf("decode meshes: %w", err)
	}

	srcKey := fmt.Sprintf("TEXCOORD_%d", opts.From)
	dstKey := fmt.Sprintf("TEXCOORD_%d", opts.To)
	matchLower := strings.ToLower(opts.Match)
	anyModified := false

	for mi := range meshes {
		rawPrims, ok := meshes[mi]["primitives"]
		if !ok || len(rawPrims) == 0 || string(rawPrims) == "null" {
			continue
		}
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(rawPrims, &prims); err != nil {
			return fmt.Errorf("decode mesh %d primitives: %w", mi, err)
		}

		meshModified := false
		for pi := range prims {
			rep.TotalPrimitives++
			if matchLower != "" && !muvcpyPrimitiveMatchesMaterial(prims[pi], matNames, matchLower) {
				rep.SkippedPrimitives++
				continue
			}

			rawAttrs, ok := prims[pi]["attributes"]
			if !ok || len(rawAttrs) == 0 || string(rawAttrs) == "null" {
				rep.SkippedPrimitives++
				continue
			}
			var attrs map[string]json.RawMessage
			if err := json.Unmarshal(rawAttrs, &attrs); err != nil {
				return fmt.Errorf("decode mesh %d primitive %d attributes: %w", mi, pi, err)
			}

			srcVal, hasSrc := attrs[srcKey]
			dstVal, hasDst := attrs[dstKey]
			modified := false

			switch opts.Mode {
			case "copy":
				if hasSrc && (!opts.OnlyMissing || !hasDst) {
					attrs[dstKey] = srcVal
					modified = true
				}
			case "swap":
				switch {
				case hasSrc && hasDst:
					attrs[srcKey] = dstVal
					attrs[dstKey] = srcVal
					modified = true
				case hasSrc && !opts.RequireBoth:
					attrs[dstKey] = srcVal
					delete(attrs, srcKey)
					modified = true
				case hasDst && !opts.RequireBoth:
					attrs[srcKey] = dstVal
					delete(attrs, dstKey)
					modified = true
				}
			case "move":
				if hasSrc {
					attrs[dstKey] = srcVal
					delete(attrs, srcKey)
					modified = true
				}
			}

			if !modified {
				rep.SkippedPrimitives++
				continue
			}

			b, err := json.Marshal(attrs)
			if err != nil {
				return fmt.Errorf("encode mesh %d primitive %d attributes: %w", mi, pi, err)
			}
			prims[pi]["attributes"] = b
			rep.ModifiedPrimitives++
			meshModified = true
			anyModified = true
		}

		if meshModified {
			b, err := json.Marshal(prims)
			if err != nil {
				return fmt.Errorf("encode mesh %d primitives: %w", mi, err)
			}
			meshes[mi]["primitives"] = b
		}
	}

	if anyModified {
		b, err := json.Marshal(meshes)
		if err != nil {
			return fmt.Errorf("encode meshes: %w", err)
		}
		doc["meshes"] = b
	}
	return nil
}

func muvcpyPrimitiveMatchesMaterial(prim map[string]json.RawMessage, matNames []string, matchLower string) bool {
	rawMat, ok := prim["material"]
	if !ok || len(rawMat) == 0 || string(rawMat) == "null" {
		return false
	}
	var matIdx int
	if err := json.Unmarshal(rawMat, &matIdx); err != nil {
		return false
	}
	if matIdx < 0 || matIdx >= len(matNames) {
		return false
	}
	return strings.Contains(strings.ToLower(matNames[matIdx]), matchLower)
}

func muvcpyParseMaterialNames(doc map[string]json.RawMessage) ([]string, error) {
	raw, ok := doc["materials"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var mats []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &mats); err != nil {
		return nil, fmt.Errorf("decode materials: %w", err)
	}
	names := make([]string, len(mats))
	for i, mat := range mats {
		names[i] = muvcpyMaterialName(mat, i)
	}
	return names, nil
}

func muvcpyMaterialName(mat map[string]json.RawMessage, index int) string {
	if raw, ok := mat["name"]; ok && len(raw) > 0 {
		var name string
		if err := json.Unmarshal(raw, &name); err == nil && strings.TrimSpace(name) != "" {
			return name
		}
	}
	return fmt.Sprintf("material_%d", index)
}

func muvcpyUnpackGLB(glb []byte) (*muvcpyGLBContainer, error) {
	if len(glb) < 20 {
		return nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != muvcpyGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != muvcpyGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &muvcpyGLBContainer{}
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

		if chunkType == muvcpyChunkJSON && !foundJSON {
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
		c.extraChunks = append(c.extraChunks, muvcpyChunk{
			ChunkType: chunkType,
			Data:      copied,
		})
	}
	if !foundJSON {
		return nil, errors.New("GLB is missing a JSON chunk")
	}
	return c, nil
}

func muvcpyPackGLB(c *muvcpyGLBContainer) ([]byte, error) {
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
	binary.LittleEndian.PutUint32(hdr[0:4], muvcpyGLBMagic)
	binary.LittleEndian.PutUint32(hdr[4:8], muvcpyGLBVersion)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var chHdr [8]byte
	binary.LittleEndian.PutUint32(chHdr[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(chHdr[4:8], muvcpyChunkJSON)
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
		if ch.ChunkType == muvcpyChunkJSON {
			padByte = 0x20
		}
		for range pad {
			out = append(out, padByte)
		}
	}
	return out, nil
}

func muvcpyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshuvcopy-*.tmp")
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
