package mediatexpack

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TextureFormat identifies a GPU texture memory format for VRAM estimation.
type TextureFormat string

const (
	TextureFormatBC7   TextureFormat = "bc7"
	TextureFormatBC1   TextureFormat = "bc1"
	TextureFormatASTC4 TextureFormat = "astc4"
	TextureFormatASTC6 TextureFormat = "astc6"
	TextureFormatRGBA8 TextureFormat = "rgba8"
)

// ParseTextureFormat parses a GPU texture format flag value.
func ParseTextureFormat(s string) (TextureFormat, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "bc7":
		return TextureFormatBC7, nil
	case "bc1":
		return TextureFormatBC1, nil
	case "astc4":
		return TextureFormatASTC4, nil
	case "astc6":
		return TextureFormatASTC6, nil
	case "rgba8":
		return TextureFormatRGBA8, nil
	default:
		return "", fmt.Errorf("unknown texture format %q (want bc7, bc1, astc4, astc6 or rgba8)", s)
	}
}

// IsPowerOfTwo reports whether n is a positive power of two.
func IsPowerOfTwo(n int) bool {
	return n > 0 && (n&(n-1)) == 0
}

// NearestPowerOfTwoCapped returns the power of two nearest to n that does not
// exceed maxSize (when maxSize > 0). Ties break toward the smaller power of two
// to conserve VRAM.
func NearestPowerOfTwoCapped(n, maxSize int) int {
	if maxSize > 0 && n > maxSize {
		n = maxSize
	}
	if n <= 1 {
		return 1
	}
	lo := 1
	for lo<<1 <= n {
		lo <<= 1
	}
	if lo == n {
		return lo
	}
	hi := lo << 1
	if maxSize > 0 && hi > maxSize {
		return lo
	}
	if hi-n < n-lo {
		return hi
	}
	return lo
}

// EstimateVRAMBytes returns the GPU memory footprint in bytes for a w x h
// texture in format. When mipmaps is true, the full mip chain down to 1x1 is
// summed (~1.333x base size). Block-compressed formats round each mip level up
// to whole hardware blocks (4x4 for BC7/BC1/ASTC-4x4, 6x6 for ASTC-6x6).
func EstimateVRAMBytes(w, h int, format TextureFormat, mipmaps bool) int64 {
	if w <= 0 || h <= 0 {
		return 0
	}
	levelBytes := func(lw, lh int) int64 {
		switch format {
		case TextureFormatRGBA8:
			return int64(lw) * int64(lh) * 4
		case TextureFormatBC1:
			return int64((lw+3)/4) * int64((lh+3)/4) * 8
		case TextureFormatASTC6:
			return int64((lw+5)/6) * int64((lh+5)/6) * 16
		default: // TextureFormatBC7, TextureFormatASTC4
			return int64((lw+3)/4) * int64((lh+3)/4) * 16
		}
	}
	total := levelBytes(w, h)
	if !mipmaps {
		return total
	}
	lw, lh := w, h
	for lw > 1 || lh > 1 {
		lw = max(1, lw/2)
		lh = max(1, lh/2)
		total += levelBytes(lw, lh)
	}
	return total
}

// TextureVRAM holds estimated GPU VRAM across common game-engine formats.
type TextureVRAM struct {
	RGBA8Bytes int64   `json:"rgba8Bytes"`
	RGBA8MB    float64 `json:"rgba8MB"`
	BC7Bytes   int64   `json:"bc7Bytes"`
	BC7MB      float64 `json:"bc7MB"`
	BC1Bytes   int64   `json:"bc1Bytes"`
	BC1MB      float64 `json:"bc1MB"`
	ASTC4Bytes int64   `json:"astc4Bytes"`
	ASTC4MB    float64 `json:"astc4MB"`
	ASTC6Bytes int64   `json:"astc6Bytes"`
	ASTC6MB    float64 `json:"astc6MB"`
}

// ForFormat returns the byte count for the requested GPU texture format.
func (v TextureVRAM) ForFormat(format TextureFormat) int64 {
	switch format {
	case TextureFormatRGBA8:
		return v.RGBA8Bytes
	case TextureFormatBC1:
		return v.BC1Bytes
	case TextureFormatASTC4:
		return v.ASTC4Bytes
	case TextureFormatASTC6:
		return v.ASTC6Bytes
	default:
		return v.BC7Bytes
	}
}

func (v *TextureVRAM) Add(other TextureVRAM) {
	v.RGBA8Bytes += other.RGBA8Bytes
	v.BC7Bytes += other.BC7Bytes
	v.BC1Bytes += other.BC1Bytes
	v.ASTC4Bytes += other.ASTC4Bytes
	v.ASTC6Bytes += other.ASTC6Bytes
	v.recomputeMB()
}

func (v *TextureVRAM) recomputeMB() {
	v.RGBA8MB = bytesToMB(v.RGBA8Bytes)
	v.BC7MB = bytesToMB(v.BC7Bytes)
	v.BC1MB = bytesToMB(v.BC1Bytes)
	v.ASTC4MB = bytesToMB(v.ASTC4Bytes)
	v.ASTC6MB = bytesToMB(v.ASTC6Bytes)
}

func estimateTextureVRAM(w, h int, mipmaps bool) TextureVRAM {
	v := TextureVRAM{
		RGBA8Bytes: EstimateVRAMBytes(w, h, TextureFormatRGBA8, mipmaps),
		BC7Bytes:   EstimateVRAMBytes(w, h, TextureFormatBC7, mipmaps),
		BC1Bytes:   EstimateVRAMBytes(w, h, TextureFormatBC1, mipmaps),
		ASTC4Bytes: EstimateVRAMBytes(w, h, TextureFormatASTC4, mipmaps),
		ASTC6Bytes: EstimateVRAMBytes(w, h, TextureFormatASTC6, mipmaps),
	}
	v.recomputeMB()
	return v
}

func bytesToMB(b int64) float64 {
	return math.Round(float64(b)/(1024.0*1024.0)*10000.0) / 10000.0
}

// TextureAuditOptions configures a texture VRAM and compliance audit.
type TextureAuditOptions struct {
	MaxSize  int           // maximum allowed width or height in pixels (default 2048)
	Mipmaps  bool          // include mipmap chain (~1.333x) in VRAM estimates
	Format   TextureFormat // target format for budget comparison (default bc7)
	BudgetMB float64       // >0 fails the audit when total target VRAM exceeds this limit
	Strict   bool          // fail the audit when any texture is non-Po2 or oversized
}

func (o TextureAuditOptions) Normalized() TextureAuditOptions {
	if o.MaxSize <= 0 {
		o.MaxSize = 2048
	}
	if o.Format == "" {
		o.Format = TextureFormatBC7
	}
	return o
}

// TextureAuditEntry is the audit result for one texture image.
type TextureAuditEntry struct {
	Name            string      `json:"name"`
	Source          string      `json:"source"`
	Format          string      `json:"format"`
	Width           int         `json:"width"`
	Height          int         `json:"height"`
	FileBytes       int64       `json:"fileBytes"`
	IsPowerOfTwo    bool        `json:"isPowerOfTwo"`
	Oversized       bool        `json:"oversized"`
	HasAlphaChannel bool        `json:"hasAlphaChannel"`
	WastedAlpha     bool        `json:"wastedAlpha"`
	VRAM            TextureVRAM `json:"vram"`
	TargetVRAMBytes int64       `json:"targetVRAMBytes"`
	TargetVRAMMB    float64     `json:"targetVRAMMB"`
	Issues          []string    `json:"issues,omitempty"`
}

// TextureAuditReport summarizes a texture audit over a file, directory or GLB.
type TextureAuditReport struct {
	Input            string              `json:"input"`
	InputKind        string              `json:"inputKind"`
	TargetFormat     TextureFormat       `json:"targetFormat"`
	Mipmaps          bool                `json:"mipmaps"`
	MaxSize          int                 `json:"maxSize"`
	BudgetMB         float64             `json:"budgetMB,omitempty"`
	Strict           bool                `json:"strict,omitempty"`
	TextureCount     int                 `json:"textureCount"`
	NonPOTCount      int                 `json:"nonPOTCount"`
	OversizedCount   int                 `json:"oversizedCount"`
	WastedAlphaCount int                 `json:"wastedAlphaCount"`
	TotalFileBytes   int64               `json:"totalFileBytes"`
	TotalVRAM        TextureVRAM         `json:"totalVRAM"`
	TargetVRAMBytes  int64               `json:"targetVRAMBytes"`
	TargetVRAMMB     float64             `json:"targetVRAMMB"`
	OverBudget       bool                `json:"overBudget,omitempty"`
	Passed           bool                `json:"passed"`
	FailureReasons   []string            `json:"failureReasons,omitempty"`
	Textures         []TextureAuditEntry `json:"textures"`
}

// TextureFixOptions configures batch downscaling and alpha stripping.
type TextureFixOptions struct {
	Audit      TextureAuditOptions
	OutDir     string
	Pow2       bool
	StripAlpha bool
}

// TextureFixEntry records the before/after transformation of one texture.
type TextureFixEntry struct {
	Name            string `json:"name"`
	OutFile         string `json:"outFile"`
	BeforeWidth     int    `json:"beforeWidth"`
	BeforeHeight    int    `json:"beforeHeight"`
	AfterWidth      int    `json:"afterWidth"`
	AfterHeight     int    `json:"afterHeight"`
	Resized         bool   `json:"resized,omitempty"`
	StrippedAlpha   bool   `json:"strippedAlpha,omitempty"`
	BeforeVRAMBytes int64  `json:"beforeVRAMBytes"`
	AfterVRAMBytes  int64  `json:"afterVRAMBytes"`
	SavedVRAMBytes  int64  `json:"savedVRAMBytes"`
}

// TextureFixReport summarizes a batch fix run and its VRAM savings.
type TextureFixReport struct {
	OutDir            string             `json:"outDir"`
	Before            TextureAuditReport `json:"before"`
	After             TextureAuditReport `json:"after"`
	ModifiedCount     int                `json:"modifiedCount"`
	SavedVRAMBytes    int64              `json:"savedVRAMBytes"`
	SavedVRAMMB       float64            `json:"savedVRAMMB"`
	SavedVRAMPercent  float64            `json:"savedVRAMPercent"`
	SavedRGBA8Bytes   int64              `json:"savedRGBA8Bytes"`
	SavedRGBA8MB      float64            `json:"savedRGBA8MB"`
	SavedRGBA8Percent float64            `json:"savedRGBA8Percent"`
	Entries           []TextureFixEntry  `json:"entries"`
}

type loadedTexture struct {
	name      string
	relPath   string
	source    string // "file" or "glb"
	index     int    // position in the glTF images array, for source "glb"
	rawBytes  []byte
	img       image.Image
	format    string // "png" or "jpeg"
	fileBytes int64
}

// AuditTexturePath audits a single PNG/JPEG image, a directory of PNG/JPEG
// images, or a GLB model containing embedded PNG/JPEG textures.
func AuditTexturePath(input string, opts TextureAuditOptions) (TextureAuditReport, error) {
	opts = opts.Normalized()
	kind, textures, err := loadTexturesFromInput(input)
	if err != nil {
		return TextureAuditReport{}, err
	}
	return buildAuditReport(input, kind, textures, opts), nil
}

// AuditTextureImage audits a single decoded in-memory image.
func AuditTextureImage(name string, img image.Image, opts TextureAuditOptions) (TextureAuditEntry, error) {
	if img == nil {
		return TextureAuditEntry{}, fmt.Errorf("media: texture image %q is nil", name)
	}
	opts = opts.Normalized()
	lt := loadedTexture{
		name:   name,
		source: "memory",
		img:    img,
		format: "image",
	}
	return auditLoadedTexture(lt, opts), nil
}

// FixTexturePath audits input, resizes oversized or non-Po2 textures (and
// optionally strips opaque alpha channels), writes the outputs atomically into
// opts.OutDir, and returns before/after audit reports with VRAM savings.
func FixTexturePath(input string, opts TextureFixOptions) (TextureFixReport, error) {
	if strings.TrimSpace(opts.OutDir) == "" {
		return TextureFixReport{}, fmt.Errorf("media: out-dir is required for texture fix")
	}
	auditOpts := opts.Audit.Normalized()
	kind, textures, err := loadTexturesFromInput(input)
	if err != nil {
		return TextureFixReport{}, err
	}
	before := buildAuditReport(input, kind, textures, auditOpts)

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return TextureFixReport{}, fmt.Errorf("media: create output directory %s: %w", opts.OutDir, err)
	}

	entries := make([]TextureFixEntry, 0, len(textures))
	afterLoaded := make([]loadedTexture, 0, len(textures))
	modifiedCount := 0

	for i, lt := range textures {
		bEntry := before.Textures[i]
		tw, th := computeTargetDimensions(bEntry.Width, bEntry.Height, auditOpts.MaxSize, opts.Pow2)
		resized := tw != bEntry.Width || th != bEntry.Height
		stripAlpha := opts.StripAlpha && bEntry.WastedAlpha

		outRel := lt.relPath
		outFormat := lt.format
		if stripAlpha && outFormat != "png" {
			outFormat = "png"
			outRel = replaceExt(outRel, ".png")
		}
		outPath := filepath.Join(opts.OutDir, filepath.FromSlash(outRel))
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return TextureFixReport{}, fmt.Errorf("media: create directory for %s: %w", outPath, err)
		}

		var outBytes []byte
		if !resized && !stripAlpha && len(lt.rawBytes) > 0 {
			if err := writeRawAtomic(outPath, lt.rawBytes); err != nil {
				return TextureFixReport{}, err
			}
			outBytes = lt.rawBytes
		} else {
			modifiedCount++
			processed := InternalToNRGBA(lt.img)
			if resized {
				processed = ResizeTextureNRGBA(processed, tw, th)
			}
			if stripAlpha {
				for off := 3; off < len(processed.Pix); off += 4 {
					processed.Pix[off] = 255
				}
			}
			var buf bytes.Buffer
			if outFormat == "jpeg" {
				if err := jpeg.Encode(&buf, processed, &jpeg.Options{Quality: 92}); err != nil {
					return TextureFixReport{}, fmt.Errorf("media: encode jpeg %s: %w", outPath, err)
				}
			} else {
				if err := mediaexr.EncodePNG(&buf, processed); err != nil {
					return TextureFixReport{}, fmt.Errorf("media: encode png %s: %w", outPath, err)
				}
			}
			outBytes = buf.Bytes()
			if err := writeRawAtomic(outPath, outBytes); err != nil {
				return TextureFixReport{}, err
			}
		}

		decodedImg, decodedFmt, err := image.Decode(bytes.NewReader(outBytes))
		if err != nil {
			return TextureFixReport{}, fmt.Errorf("media: verify written texture %s: %w", outPath, err)
		}
		afterLT := loadedTexture{
			name:      outRel,
			relPath:   outRel,
			source:    "file",
			rawBytes:  outBytes,
			img:       decodedImg,
			format:    decodedFmt,
			fileBytes: int64(len(outBytes)),
		}
		afterLoaded = append(afterLoaded, afterLT)
		afterEntry := auditLoadedTexture(afterLT, auditOpts)

		entries = append(entries, TextureFixEntry{
			Name:            lt.name,
			OutFile:         outPath,
			BeforeWidth:     bEntry.Width,
			BeforeHeight:    bEntry.Height,
			AfterWidth:      afterEntry.Width,
			AfterHeight:     afterEntry.Height,
			Resized:         resized,
			StrippedAlpha:   stripAlpha,
			BeforeVRAMBytes: bEntry.TargetVRAMBytes,
			AfterVRAMBytes:  afterEntry.TargetVRAMBytes,
			SavedVRAMBytes:  bEntry.TargetVRAMBytes - afterEntry.TargetVRAMBytes,
		})
	}

	after := buildAuditReport(opts.OutDir, "directory", afterLoaded, auditOpts)
	savedBytes := before.TargetVRAMBytes - after.TargetVRAMBytes
	savedPct := 0.0
	if before.TargetVRAMBytes > 0 {
		savedPct = math.Round(float64(savedBytes)/float64(before.TargetVRAMBytes)*10000.0) / 100.0
	}
	savedRGBA8 := before.TotalVRAM.RGBA8Bytes - after.TotalVRAM.RGBA8Bytes
	savedRGBA8Pct := 0.0
	if before.TotalVRAM.RGBA8Bytes > 0 {
		savedRGBA8Pct = math.Round(float64(savedRGBA8)/float64(before.TotalVRAM.RGBA8Bytes)*10000.0) / 100.0
	}

	return TextureFixReport{
		OutDir:            opts.OutDir,
		Before:            before,
		After:             after,
		ModifiedCount:     modifiedCount,
		SavedVRAMBytes:    savedBytes,
		SavedVRAMMB:       bytesToMB(savedBytes),
		SavedVRAMPercent:  savedPct,
		SavedRGBA8Bytes:   savedRGBA8,
		SavedRGBA8MB:      bytesToMB(savedRGBA8),
		SavedRGBA8Percent: savedRGBA8Pct,
		Entries:           entries,
	}, nil
}

func computeTargetDimensions(w, h, maxSize int, pow2 bool) (int, int) {
	tw, th := w, h
	if pow2 {
		if !IsPowerOfTwo(tw) || (maxSize > 0 && tw > maxSize) {
			tw = NearestPowerOfTwoCapped(tw, maxSize)
		}
		if !IsPowerOfTwo(th) || (maxSize > 0 && th > maxSize) {
			th = NearestPowerOfTwoCapped(th, maxSize)
		}
		return max(1, tw), max(1, th)
	}
	if maxSize > 0 && (tw > maxSize || th > maxSize) {
		scale := float64(maxSize) / float64(max(tw, th))
		tw = max(1, int(math.Round(float64(tw)*scale)))
		th = max(1, int(math.Round(float64(th)*scale)))
	}
	return max(1, tw), max(1, th)
}

func buildAuditReport(input, kind string, textures []loadedTexture, opts TextureAuditOptions) TextureAuditReport {
	rep := TextureAuditReport{
		Input:        input,
		InputKind:    kind,
		TargetFormat: opts.Format,
		Mipmaps:      opts.Mipmaps,
		MaxSize:      opts.MaxSize,
		BudgetMB:     opts.BudgetMB,
		Strict:       opts.Strict,
		TextureCount: len(textures),
		Passed:       true,
		Textures:     make([]TextureAuditEntry, 0, len(textures)),
	}
	for _, lt := range textures {
		entry := auditLoadedTexture(lt, opts)
		rep.Textures = append(rep.Textures, entry)
		rep.TotalFileBytes += entry.FileBytes
		rep.TotalVRAM.Add(entry.VRAM)
		if !entry.IsPowerOfTwo {
			rep.NonPOTCount++
		}
		if entry.Oversized {
			rep.OversizedCount++
		}
		if entry.WastedAlpha {
			rep.WastedAlphaCount++
		}
	}
	rep.TargetVRAMBytes = rep.TotalVRAM.ForFormat(opts.Format)
	rep.TargetVRAMMB = bytesToMB(rep.TargetVRAMBytes)

	if opts.BudgetMB > 0 {
		actualMB := float64(rep.TargetVRAMBytes) / (1024.0 * 1024.0)
		if actualMB > opts.BudgetMB {
			rep.OverBudget = true
			rep.Passed = false
			rep.FailureReasons = append(rep.FailureReasons,
				fmt.Sprintf("total %s VRAM %.4f MB exceeds budget %.4f MB", opts.Format, actualMB, opts.BudgetMB))
		}
	}
	if opts.Strict {
		if rep.NonPOTCount > 0 {
			rep.Passed = false
			rep.FailureReasons = append(rep.FailureReasons,
				fmt.Sprintf("%d texture(s) have non-power-of-2 dimensions", rep.NonPOTCount))
		}
		if rep.OversizedCount > 0 {
			rep.Passed = false
			rep.FailureReasons = append(rep.FailureReasons,
				fmt.Sprintf("%d texture(s) exceed max resolution %d", rep.OversizedCount, opts.MaxSize))
		}
	}
	return rep
}

func auditLoadedTexture(lt loadedTexture, opts TextureAuditOptions) TextureAuditEntry {
	b := lt.img.Bounds()
	w, h := b.Dx(), b.Dy()
	isPOT := IsPowerOfTwo(w) && IsPowerOfTwo(h)
	oversized := w > opts.MaxSize || h > opts.MaxSize
	hasAlpha := imageHasAlphaChannel(lt.rawBytes, lt.format, lt.img)
	wastedAlpha := hasAlpha && imageIsFullyOpaque(lt.img)
	vram := estimateTextureVRAM(w, h, opts.Mipmaps)
	targetBytes := vram.ForFormat(opts.Format)

	var issues []string
	if !isPOT {
		issues = append(issues, fmt.Sprintf("non-power-of-2 (%dx%d)", w, h))
	}
	if oversized {
		issues = append(issues, fmt.Sprintf("exceeds max-size %d (%dx%d)", opts.MaxSize, w, h))
	}
	if wastedAlpha {
		issues = append(issues, "wasted opaque alpha channel (all pixels A=255)")
	}

	return TextureAuditEntry{
		Name:            lt.name,
		Source:          lt.source,
		Format:          lt.format,
		Width:           w,
		Height:          h,
		FileBytes:       lt.fileBytes,
		IsPowerOfTwo:    isPOT,
		Oversized:       oversized,
		HasAlphaChannel: hasAlpha,
		WastedAlpha:     wastedAlpha,
		VRAM:            vram,
		TargetVRAMBytes: targetBytes,
		TargetVRAMMB:    bytesToMB(targetBytes),
		Issues:          issues,
	}
}

func loadTexturesFromInput(input string) (string, []loadedTexture, error) {
	info, err := os.Stat(input)
	if err != nil {
		return "", nil, fmt.Errorf("media: stat %s: %w", input, err)
	}
	if info.IsDir() {
		var relPaths []string
		err := filepath.WalkDir(input, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			if isSupportedTextureExt(path) {
				rel, err := filepath.Rel(input, path)
				if err != nil {
					return err
				}
				relPaths = append(relPaths, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			return "", nil, fmt.Errorf("media: scan directory %s: %w", input, err)
		}
		sort.Strings(relPaths)
		textures := make([]loadedTexture, 0, len(relPaths))
		for _, rel := range relPaths {
			full := filepath.Join(input, filepath.FromSlash(rel))
			lt, err := loadTextureFile(full, rel)
			if err != nil {
				return "", nil, err
			}
			textures = append(textures, lt)
		}
		return "directory", textures, nil
	}

	ext := strings.ToLower(filepath.Ext(input))
	if ext == ".glb" {
		textures, err := extractGLBTextures(input)
		if err != nil {
			return "", nil, err
		}
		return "glb", textures, nil
	}
	if !isSupportedTextureExt(input) {
		return "", nil, fmt.Errorf("media: unsupported texture input %q (want directory, .png, .jpg/.jpeg or .glb)", input)
	}
	lt, err := loadTextureFile(input, filepath.Base(input))
	if err != nil {
		return "", nil, err
	}
	return "file", []loadedTexture{lt}, nil
}

func isSupportedTextureExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
		return true
	default:
		return false
	}
}

func loadTextureFile(fullPath, relName string) (loadedTexture, error) {
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return loadedTexture{}, fmt.Errorf("media: read %s: %w", fullPath, err)
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return loadedTexture{}, fmt.Errorf("media: decode %s: %w", fullPath, err)
	}
	return loadedTexture{
		name:      relName,
		relPath:   relName,
		source:    "file",
		rawBytes:  raw,
		img:       img,
		format:    format,
		fileBytes: int64(len(raw)),
	}, nil
}

const (
	glbMagic     = 0x46546C67 // "glTF"
	glbVersion   = 2
	glbChunkJSON = 0x4E4F534A // "JSON"
	glbChunkBIN  = 0x004E4942 // "BIN\0"
)

type glbDocument struct {
	Images      []glbImage      `json:"images"`
	BufferViews []glbBufferView `json:"bufferViews"`
}

type glbImage struct {
	Name       string `json:"name"`
	MimeType   string `json:"mimeType"`
	BufferView *int   `json:"bufferView"`
	URI        string `json:"uri"`
}

type glbBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
}

func extractGLBTextures(path string) ([]loadedTexture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("media: read glb %s: %w", path, err)
	}
	return glbTextures(path, data, false)
}

// SplitGLB returns the JSON and BIN chunks of data, a binary glTF file read from path, which errors name; binChunk is nil when there is none.
func SplitGLB(path string, data []byte) (jsonChunk, binChunk []byte, err error) {
	if len(data) < 12 {
		return nil, nil, fmt.Errorf("media: %s is too short to be a GLB file", path)
	}
	magic := binary.LittleEndian.Uint32(data[0:4])
	version := binary.LittleEndian.Uint32(data[4:8])
	totalLen := binary.LittleEndian.Uint32(data[8:12])
	if magic != glbMagic {
		return nil, nil, fmt.Errorf("media: %s is not a valid GLB file (bad magic 0x%08x)", path, magic)
	}
	if version != glbVersion {
		return nil, nil, fmt.Errorf("media: %s has unsupported GLB version %d (want 2)", path, version)
	}
	if int(totalLen) > len(data) {
		return nil, nil, fmt.Errorf("media: %s is truncated (header length %d > file size %d)", path, totalLen, len(data))
	}

	offset := 12
	end := int(totalLen)
	for offset+8 <= end {
		chunkLen := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > end {
			return nil, nil, fmt.Errorf("media: %s has truncated GLB chunk", path)
		}
		chunkData := data[offset : offset+chunkLen]
		switch chunkType {
		case glbChunkJSON:
			if jsonChunk == nil {
				jsonChunk = chunkData
			}
		case glbChunkBIN:
			if binChunk == nil {
				binChunk = chunkData
			}
		}
		offset += chunkLen
	}
	if jsonChunk == nil {
		return nil, nil, fmt.Errorf("media: %s is missing its GLB JSON chunk", path)
	}
	return jsonChunk, binChunk, nil
}

// EmbeddedImage is one image a binary glTF file embeds, decoded.
type EmbeddedImage struct {
	// Index is the image's position in the glTF images array.
	Index int
	// Name is the image's name, made unique within the file, with the extension of its encoding.
	Name string
	// Format is the encoding image.Decode found, such as png or jpeg.
	Format string
	Image  image.Image
	// Bytes is the size of the encoded image.
	Bytes int64
}

// GLBImages decodes every image data, a binary glTF file read from path, embeds in its BIN chunk or a data URI, in image order; images kept in separate files, and those no registered image decoder reads (such as KTX2), are skipped.
func GLBImages(path string, data []byte) ([]EmbeddedImage, error) {
	textures, err := glbTextures(path, data, true)
	if err != nil {
		return nil, err
	}
	out := make([]EmbeddedImage, len(textures))
	for i, t := range textures {
		out[i] = EmbeddedImage{Index: t.index, Name: t.name, Format: t.format, Image: t.img, Bytes: t.fileBytes}
	}
	return out, nil
}

// glbTextures decodes the images data embeds; skipUndecodable skips an image no decoder reads instead of failing.
func glbTextures(path string, data []byte, skipUndecodable bool) ([]loadedTexture, error) {
	jsonChunk, binChunk, err := SplitGLB(path, data)
	if err != nil {
		return nil, err
	}

	var doc glbDocument
	if err := json.Unmarshal(jsonChunk, &doc); err != nil {
		return nil, fmt.Errorf("media: parse GLB JSON in %s: %w", path, err)
	}

	usedNames := make(map[string]int, len(doc.Images))
	textures := make([]loadedTexture, 0, len(doc.Images))
	for i, imgMeta := range doc.Images {
		var raw []byte
		switch {
		case imgMeta.BufferView != nil:
			bvIdx := *imgMeta.BufferView
			if bvIdx < 0 || bvIdx >= len(doc.BufferViews) {
				return nil, fmt.Errorf("media: %s image[%d] references invalid bufferView %d", path, i, bvIdx)
			}
			bv := doc.BufferViews[bvIdx]
			if bv.ByteOffset < 0 || bv.ByteLength < 0 || bv.ByteOffset+bv.ByteLength > len(binChunk) {
				return nil, fmt.Errorf("media: %s image[%d] bufferView %d out of BIN bounds", path, i, bvIdx)
			}
			raw = binChunk[bv.ByteOffset : bv.ByteOffset+bv.ByteLength]
		case strings.HasPrefix(imgMeta.URI, "data:"):
			decoded, err := decodeDataURI(imgMeta.URI)
			if err != nil {
				return nil, fmt.Errorf("media: %s image[%d]: %w", path, i, err)
			}
			raw = decoded
		default:
			continue
		}

		decodedImg, format, err := image.Decode(bytes.NewReader(raw))
		if err != nil && skipUndecodable {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("media: %s image[%d] decode: %w", path, i, err)
		}
		ext := ".png"
		if format == "jpeg" || strings.Contains(strings.ToLower(imgMeta.MimeType), "jpeg") {
			ext = ".jpg"
		}
		name := uniqueGLBTextureName(imgMeta.Name, i, ext, usedNames)
		textures = append(textures, loadedTexture{
			name:      name,
			relPath:   name,
			source:    "glb",
			index:     i,
			rawBytes:  raw,
			img:       decodedImg,
			format:    format,
			fileBytes: int64(len(raw)),
		})
	}
	return textures, nil
}

func decodeDataURI(uri string) ([]byte, error) {
	comma := strings.IndexByte(uri, ',')
	if comma < 0 {
		return nil, fmt.Errorf("malformed data URI")
	}
	header := uri[:comma]
	payload := uri[comma+1:]
	if !strings.Contains(strings.ToLower(header), ";base64") {
		return nil, fmt.Errorf("only base64 data URIs are supported")
	}
	return base64.StdEncoding.DecodeString(payload)
}

func uniqueGLBTextureName(rawName string, index int, ext string, used map[string]int) string {
	base := strings.TrimSpace(rawName)
	base = strings.ReplaceAll(base, "/", "_")
	base = strings.ReplaceAll(base, "\\", "_")
	base = strings.ReplaceAll(base, "..", "_")
	if base == "" {
		base = fmt.Sprintf("image_%02d", index)
	}
	lowExt := strings.ToLower(filepath.Ext(base))
	if lowExt != ".png" && lowExt != ".jpg" && lowExt != ".jpeg" {
		base += ext
	}
	key := strings.ToLower(base)
	count := used[key]
	used[key] = count + 1
	if count == 0 {
		return base
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return fmt.Sprintf("%s_%d%s", stem, count, filepath.Ext(base))
}

func replaceExt(path, newExt string) string {
	ext := filepath.Ext(path)
	if ext == "" {
		return path + newExt
	}
	return strings.TrimSuffix(path, ext) + newExt
}

// imageHasAlphaChannel reports whether the texture carries an alpha channel.
// For PNG files it inspects the IHDR color type (and tRNS chunk for paletted
// PNGs) directly, since Go's image/png decodes 24-bit RGB PNGs into *image.RGBA.
func imageHasAlphaChannel(raw []byte, format string, img image.Image) bool {
	if format == "jpeg" {
		return false
	}
	if len(raw) >= 26 && bytes.Equal(raw[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) && string(raw[12:16]) == "IHDR" {
		colorType := raw[25]
		switch colorType {
		case 0, 2: // Grayscale or Truecolor RGB (no alpha channel)
			return false
		case 4, 6: // Grayscale+Alpha or Truecolor RGBA
			return true
		case 3: // Indexed palette: alpha only if tRNS chunk exists
			return pngHasTRNSChunk(raw)
		}
	}
	switch img.(type) {
	case *image.YCbCr, *image.Gray, *image.Gray16, *image.CMYK:
		return false
	default:
		return true
	}
}

func pngHasTRNSChunk(raw []byte) bool {
	offset := 8
	for offset+8 <= len(raw) {
		chunkLen := int(binary.BigEndian.Uint32(raw[offset : offset+4]))
		chunkType := string(raw[offset+4 : offset+8])
		if chunkType == "tRNS" {
			return true
		}
		if chunkType == "IDAT" || chunkType == "IEND" {
			return false
		}
		offset += 8 + chunkLen + 4
		if chunkLen < 0 || offset > len(raw) {
			return false
		}
	}
	return false
}

func imageIsFullyOpaque(img image.Image) bool {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return true
	}
	switch im := img.(type) {
	case *image.NRGBA:
		for y := range h {
			off := im.PixOffset(b.Min.X, b.Min.Y+y) + 3
			for x := range w {
				if im.Pix[off+x*4] != 255 {
					return false
				}
			}
		}
		return true
	case *image.RGBA:
		for y := range h {
			off := im.PixOffset(b.Min.X, b.Min.Y+y) + 3
			for x := range w {
				if im.Pix[off+x*4] != 255 {
					return false
				}
			}
		}
		return true
	case *image.NRGBA64:
		for y := range h {
			off := im.PixOffset(b.Min.X, b.Min.Y+y) + 6
			for x := range w {
				if im.Pix[off+x*8] != 255 || im.Pix[off+x*8+1] != 255 {
					return false
				}
			}
		}
		return true
	case *image.RGBA64:
		for y := range h {
			off := im.PixOffset(b.Min.X, b.Min.Y+y) + 6
			for x := range w {
				if im.Pix[off+x*8] != 255 || im.Pix[off+x*8+1] != 255 {
					return false
				}
			}
		}
		return true
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				if a != 0xffff {
					return false
				}
			}
		}
		return true
	}
}

// ResizeTextureNRGBA resizes src to (tw, th) using a separable two-pass filter:
// exact fractional area-averaging box filtering on downscaled axes (preventing
// aliasing when shrinking by >2x) and pixel-center linear interpolation on
// upscaled axes.
func ResizeTextureNRGBA(src image.Image, tw, th int) *image.NRGBA {
	im := InternalToNRGBA(src)
	sw, sh := im.Bounds().Dx(), im.Bounds().Dy()
	if tw <= 0 || th <= 0 || sw <= 0 || sh <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, max(0, tw), max(0, th)))
	}
	if sw == tw && sh == th {
		return CloneNRGBA(im)
	}

	// Horizontal pass: sw x sh -> tw x sh (float64 intermediate).
	horiz := make([]float64, tw*sh*4)
	if tw == sw {
		for y := range sh {
			srcRow := y * im.Stride
			dstRow := y * tw * 4
			for x := range sw {
				so := srcRow + x*4
				do := dstRow + x*4
				horiz[do+0] = float64(im.Pix[so+0])
				horiz[do+1] = float64(im.Pix[so+1])
				horiz[do+2] = float64(im.Pix[so+2])
				horiz[do+3] = float64(im.Pix[so+3])
			}
		}
	} else if tw < sw {
		scale := float64(sw) / float64(tw)
		for y := range sh {
			srcRow := y * im.Stride
			dstRow := y * tw * 4
			for x := range tw {
				left := float64(x) * scale
				right := float64(x+1) * scale
				i0 := int(math.Floor(left))
				i1 := int(math.Ceil(right)) - 1
				if i0 < 0 {
					i0 = 0
				}
				if i1 >= sw {
					i1 = sw - 1
				}
				var r, g, b, a, wSum float64
				for sx := i0; sx <= i1; sx++ {
					lo := math.Max(left, float64(sx))
					hi := math.Min(right, float64(sx+1))
					w := hi - lo
					if w <= 0 {
						continue
					}
					so := srcRow + sx*4
					r += float64(im.Pix[so+0]) * w
					g += float64(im.Pix[so+1]) * w
					b += float64(im.Pix[so+2]) * w
					a += float64(im.Pix[so+3]) * w
					wSum += w
				}
				do := dstRow + x*4
				if wSum > 0 {
					horiz[do+0] = r / wSum
					horiz[do+1] = g / wSum
					horiz[do+2] = b / wSum
					horiz[do+3] = a / wSum
				}
			}
		}
	} else {
		for y := range sh {
			srcRow := y * im.Stride
			dstRow := y * tw * 4
			for x := range tw {
				u := (float64(x)+0.5)*float64(sw)/float64(tw) - 0.5
				x0 := int(math.Floor(u))
				fx := u - float64(x0)
				x1 := min(sw-1, max(0, x0+1))
				x0 = min(sw-1, max(0, x0))
				o0 := srcRow + x0*4
				o1 := srcRow + x1*4
				do := dstRow + x*4
				for c := range 4 {
					horiz[do+c] = float64(im.Pix[o0+c])*(1-fx) + float64(im.Pix[o1+c])*fx
				}
			}
		}
	}

	// Vertical pass: tw x sh -> tw x th.
	out := image.NewNRGBA(image.Rect(0, 0, tw, th))
	if th == sh {
		for y := range th {
			srcRow := y * tw * 4
			dstRow := y * out.Stride
			for x := range tw {
				so := srcRow + x*4
				do := dstRow + x*4
				for c := range 4 {
					out.Pix[do+c] = QuantizeU8(horiz[so+c] / 255.0)
				}
			}
		}
		return out
	}

	if th < sh {
		scale := float64(sh) / float64(th)
		for y := range th {
			top := float64(y) * scale
			bot := float64(y+1) * scale
			j0 := int(math.Floor(top))
			j1 := int(math.Ceil(bot)) - 1
			if j0 < 0 {
				j0 = 0
			}
			if j1 >= sh {
				j1 = sh - 1
			}
			dstRow := y * out.Stride
			for x := range tw {
				var r, g, b, a, wSum float64
				for sy := j0; sy <= j1; sy++ {
					lo := math.Max(top, float64(sy))
					hi := math.Min(bot, float64(sy+1))
					w := hi - lo
					if w <= 0 {
						continue
					}
					so := (sy*tw + x) * 4
					r += horiz[so+0] * w
					g += horiz[so+1] * w
					b += horiz[so+2] * w
					a += horiz[so+3] * w
					wSum += w
				}
				do := dstRow + x*4
				if wSum > 0 {
					out.Pix[do+0] = QuantizeU8((r / wSum) / 255.0)
					out.Pix[do+1] = QuantizeU8((g / wSum) / 255.0)
					out.Pix[do+2] = QuantizeU8((b / wSum) / 255.0)
					out.Pix[do+3] = QuantizeU8((a / wSum) / 255.0)
				}
			}
		}
		return out
	}

	for y := range th {
		v := (float64(y)+0.5)*float64(sh)/float64(th) - 0.5
		y0 := int(math.Floor(v))
		fy := v - float64(y0)
		y1 := min(sh-1, max(0, y0+1))
		y0 = min(sh-1, max(0, y0))
		dstRow := y * out.Stride
		for x := range tw {
			o0 := (y0*tw + x) * 4
			o1 := (y1*tw + x) * 4
			do := dstRow + x*4
			for c := range 4 {
				val := horiz[o0+c]*(1-fy) + horiz[o1+c]*fy
				out.Pix[do+c] = QuantizeU8(val / 255.0)
			}
		}
	}
	return out
}

func writeRawAtomic(path string, data []byte) error {
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
