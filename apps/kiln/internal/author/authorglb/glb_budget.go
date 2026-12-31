package authorglb

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"
)

const (
	glbbGLBMagic   uint32 = 0x46546C67 // "glTF"
	glbbGLBVersion uint32 = 2
	glbbChunkJSON  uint32 = 0x4E4F534A // "JSON"
	glbbChunkBIN   uint32 = 0x004E4942 // "BIN\0"
	glbbMiB        int64  = 1024 * 1024
)

// GLBBudgetProfile selects a target game platform budget preset, one of the platform profiles scene.PlatformBudgetFor defines.
type GLBBudgetProfile string

const (
	GLBBudgetProfileMobile  GLBBudgetProfile = GLBBudgetProfile(scenepreflight.PlatformMobile)
	GLBBudgetProfileWeb     GLBBudgetProfile = GLBBudgetProfile(scenepreflight.PlatformWeb)
	GLBBudgetProfileDesktop GLBBudgetProfile = GLBBudgetProfile(scenepreflight.PlatformDesktop)
	GLBBudgetProfileConsole GLBBudgetProfile = GLBBudgetProfile(scenepreflight.PlatformConsole)
	GLBBudgetProfileHero    GLBBudgetProfile = GLBBudgetProfile(scenepreflight.PlatformHero)
)

// ParseGLBBudgetProfile parses a platform budget profile name.
func ParseGLBBudgetProfile(s string) (GLBBudgetProfile, error) {
	p, err := scenepreflight.ParsePlatformProfile(s)
	if err != nil {
		return "", fmt.Errorf("unknown budget profile %q (want %s)", s, scenepreflight.PlatformProfileNames())
	}
	return GLBBudgetProfile(p), nil
}

// ListGLBBudgetProfiles returns all supported platform budget profiles in order.
func ListGLBBudgetProfiles() []GLBBudgetProfile {
	var out []GLBBudgetProfile
	for _, p := range scenepreflight.PlatformProfiles() {
		out = append(out, GLBBudgetProfile(p))
	}
	return out
}

// GLBBudgetLimits holds the maximum resource budgets for a platform profile. A zero limit is no limit.
type GLBBudgetLimits struct {
	MaxFileBytes  int64 `json:"maxFileBytes"`
	MaxVRAMBytes  int64 `json:"maxVramBytes"`
	MaxTriangles  int   `json:"maxTriangles"`
	MaxDrawCalls  int   `json:"maxDrawCalls"`
	MaxMaterials  int   `json:"maxMaterials"`
	MaxBones      int   `json:"maxBones"`
	MaxInfluences int   `json:"maxInfluences"`
	MaxTexDim     int   `json:"maxTexDim"`
}

// GLBBudgetLimitsForProfile returns the default budget limits for profile p. Unrecognized profiles fall back to web.
func GLBBudgetLimitsForProfile(p GLBBudgetProfile) GLBBudgetLimits {
	pb, err := scenepreflight.PlatformBudgetFor(scenepreflight.PlatformProfile(p))
	if err != nil {
		pb, _ = scenepreflight.PlatformBudgetFor(scenepreflight.PlatformWeb)
	}
	return GLBBudgetLimits{
		MaxFileBytes:  pb.MaxFileBytes,
		MaxVRAMBytes:  pb.MaxVRAMBytes,
		MaxTriangles:  pb.MaxTriangles,
		MaxDrawCalls:  pb.MaxDrawCalls,
		MaxMaterials:  pb.MaxMaterials,
		MaxBones:      pb.MaxBones,
		MaxInfluences: pb.MaxInfluences,
		MaxTexDim:     pb.MaxTextureDim,
	}
}

// GLBBudgetOptions configures AuditGLBBudget.
// Zero-valued override fields inherit the selected Profile's defaults.
type GLBBudgetOptions struct {
	Profile      GLBBudgetProfile
	MaxTriangles int
	MaxDrawCalls int
	MaxMaterials int
	MaxBones     int
	// MaxInfluences overrides the most bone influences one vertex may have.
	MaxInfluences int
	MaxTexDim     int
	MaxFileMB     float64
	MaxVRAMMB     float64
}

// GLBBudgetViolation records a single exceeded budget metric.
type GLBBudgetViolation struct {
	Metric  string `json:"metric"`
	Actual  int64  `json:"actual"`
	Limit   int64  `json:"limit"`
	Message string `json:"message"`
}

// GLBBudgetReport summarizes the file size, GPU VRAM, geometry, rigging, and
// animation budget audit of a GLB asset.
type GLBBudgetReport struct {
	Input             string           `json:"input"`
	Profile           GLBBudgetProfile `json:"profile"`
	FileBytes         int64            `json:"fileBytes"`
	JSONChunkBytes    int64            `json:"jsonChunkBytes"`
	BinChunkBytes     int64            `json:"binChunkBytes"`
	GeometryVRAMBytes int64            `json:"geometryVramBytes"`
	TextureVRAMBytes  int64            `json:"textureVramBytes"`
	TotalVRAMBytes    int64            `json:"totalVramBytes"`
	Triangles         int              `json:"triangles"`
	Vertices          int              `json:"vertices"`
	DrawCalls         int              `json:"drawCalls"`
	Meshes            int              `json:"meshes"`
	Materials         int              `json:"materials"`
	Textures          int              `json:"textures"`
	MaxTextureDim     int              `json:"maxTextureDim"`
	Skins             int              `json:"skins"`
	MaxSkinJoints     int              `json:"maxSkinJoints"`
	Animations        int              `json:"animations"`
	MorphTargets      int              `json:"morphTargets"`
	// MorphTargetBytes is the binary data of the morph target deltas, and MorphCompressedBytes what kiln shape compress at its default tolerances would leave of it, stored as float.
	MorphTargetBytes     int64 `json:"morphTargetBytes,omitempty"`
	MorphCompressedBytes int64 `json:"morphCompressedBytes,omitempty"`
	// MaxInfluences is the most bone influences with a weight above zero one vertex has, across every JOINTS_n / WEIGHTS_n set.
	MaxInfluences int                  `json:"maxInfluences"`
	Violations    []GLBBudgetViolation `json:"violations"`
	Pass          bool                 `json:"pass"`
}

type glbbBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type glbbAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
}

type glbbPrimitive struct {
	Attributes map[string]int   `json:"attributes"`
	Indices    *int             `json:"indices"`
	Material   *int             `json:"material"`
	Mode       *int             `json:"mode"`
	Targets    []map[string]int `json:"targets"`
}

type glbbMesh struct {
	Name       string          `json:"name"`
	Primitives []glbbPrimitive `json:"primitives"`
}

type glbbTexture struct {
	Source *int `json:"source"`
}

type glbbImage struct {
	BufferView *int   `json:"bufferView"`
	MimeType   string `json:"mimeType"`
	URI        string `json:"uri"`
}

type glbbSkin struct {
	Joints []int `json:"joints"`
}

type glbbGLTFDoc struct {
	BufferViews []glbbBufferView  `json:"bufferViews"`
	Accessors   []glbbAccessor    `json:"accessors"`
	Meshes      []glbbMesh        `json:"meshes"`
	Materials   []json.RawMessage `json:"materials"`
	Textures    []glbbTexture     `json:"textures"`
	Images      []glbbImage       `json:"images"`
	Skins       []glbbSkin        `json:"skins"`
	Animations  []json.RawMessage `json:"animations"`
}

// AuditGLBBudget parses the GLB binary at inPath, computes exact file chunk
// sizes, geometry and mipmapped RGBA texture VRAM, draw-call, triangle,
// material, skin, animation, and morph target counts, and evaluates them
// against the configured budget profile and overrides.
func AuditGLBBudget(inPath string, opts GLBBudgetOptions) (GLBBudgetReport, error) {
	profile := opts.Profile
	if profile == "" {
		profile = GLBBudgetProfileWeb
	} else {
		var err error
		profile, err = ParseGLBBudgetProfile(string(profile))
		if err != nil {
			return GLBBudgetReport{}, fmt.Errorf("glb budget: %w", err)
		}
	}

	if opts.MaxTriangles < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-tris must be >= 0, got %d", opts.MaxTriangles)
	}
	if opts.MaxDrawCalls < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-draw-calls must be >= 0, got %d", opts.MaxDrawCalls)
	}
	if opts.MaxMaterials < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-materials must be >= 0, got %d", opts.MaxMaterials)
	}
	if opts.MaxBones < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-bones must be >= 0, got %d", opts.MaxBones)
	}
	if opts.MaxTexDim < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-tex-dim must be >= 0, got %d", opts.MaxTexDim)
	}
	if math.IsNaN(opts.MaxFileMB) || math.IsInf(opts.MaxFileMB, 0) || opts.MaxFileMB < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-file-mb must be >= 0, got %v", opts.MaxFileMB)
	}
	if math.IsNaN(opts.MaxVRAMMB) || math.IsInf(opts.MaxVRAMMB, 0) || opts.MaxVRAMMB < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-vram-mb must be >= 0, got %v", opts.MaxVRAMMB)
	}

	if opts.MaxInfluences < 0 {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: max-influences must be >= 0, got %d", opts.MaxInfluences)
	}

	glbBytes, err := os.ReadFile(inPath)
	if err != nil {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: read %s: %w", inPath, err)
	}
	rep, err := MeasureGLBBudget(glbBytes)
	if err != nil {
		return GLBBudgetReport{}, err
	}
	rep.Input = inPath
	rep.Profile = profile
	CheckGLBBudget(&rep, glbbResolveLimits(profile, opts))
	return rep, nil
}

// MeasureGLBBudget measures the binary glTF glb as AuditGLBBudget does, leaving Input and Profile empty and the report passing until CheckGLBBudget judges it.
func MeasureGLBBudget(glbBytes []byte) (GLBBudgetReport, error) {
	doc, jsonChunkBytes, binChunkBytes, binData, err := glbbParseGLB(glbBytes)
	if err != nil {
		return GLBBudgetReport{}, fmt.Errorf("glb budget: %w", err)
	}

	var (
		triangles     int
		vertices      int
		drawCalls     int
		morphTargets  int
		geomBVSeen    = make(map[int]bool)
		geomAccSeen   = make(map[int]bool)
		geomVRAMBytes int64
	)

	recordGeomAcc := func(accIdx int) {
		if accIdx < 0 || accIdx >= len(doc.Accessors) || geomAccSeen[accIdx] {
			return
		}
		geomAccSeen[accIdx] = true
		acc := doc.Accessors[accIdx]
		if acc.BufferView != nil {
			bvIdx := *acc.BufferView
			if bvIdx >= 0 && bvIdx < len(doc.BufferViews) {
				if !geomBVSeen[bvIdx] {
					geomBVSeen[bvIdx] = true
					if doc.BufferViews[bvIdx].ByteLength > 0 {
						geomVRAMBytes += int64(doc.BufferViews[bvIdx].ByteLength)
					}
				}
				return
			}
		}
		if acc.Count > 0 {
			geomVRAMBytes += int64(acc.Count) * int64(glbbAccessorElementBytes(acc.ComponentType, acc.Type))
		}
	}

	for _, mesh := range doc.Meshes {
		for _, prim := range mesh.Primitives {
			drawCalls++
			morphTargets += len(prim.Targets)

			posCount := 0
			if posIdx, ok := prim.Attributes["POSITION"]; ok && posIdx >= 0 && posIdx < len(doc.Accessors) {
				posCount = doc.Accessors[posIdx].Count
			}
			vertices += posCount

			for _, accIdx := range prim.Attributes {
				recordGeomAcc(accIdx)
			}
			if prim.Indices != nil {
				recordGeomAcc(*prim.Indices)
			}
			for _, target := range prim.Targets {
				for _, accIdx := range target {
					recordGeomAcc(accIdx)
				}
			}

			elemCount := posCount
			if prim.Indices != nil && *prim.Indices >= 0 && *prim.Indices < len(doc.Accessors) {
				elemCount = doc.Accessors[*prim.Indices].Count
			}
			mode := 4 // glTF default: TRIANGLES
			if prim.Mode != nil {
				mode = *prim.Mode
			}
			triangles += glbbCountPrimitiveTriangles(mode, elemCount)
		}
	}

	var (
		texVRAMBytes  int64
		maxTextureDim int
	)
	for _, img := range doc.Images {
		rawBytes := glbbExtractImageBytes(img, doc.BufferViews, binData)
		if len(rawBytes) == 0 {
			continue
		}
		cfg, _, decErr := image.DecodeConfig(bytes.NewReader(rawBytes))
		if decErr != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			continue
		}
		if cfg.Width > maxTextureDim {
			maxTextureDim = cfg.Width
		}
		if cfg.Height > maxTextureDim {
			maxTextureDim = cfg.Height
		}
		// Uncompressed RGBA8 (4 bytes/pixel) plus ~1.333x mipmap chain overhead (4/3).
		texVRAMBytes += int64(cfg.Width) * int64(cfg.Height) * 4 * 4 / 3
	}

	maxSkinJoints := 0
	for _, skin := range doc.Skins {
		if len(skin.Joints) > maxSkinJoints {
			maxSkinJoints = len(skin.Joints)
		}
	}

	texCount := len(doc.Textures)
	if texCount == 0 && len(doc.Images) > 0 {
		texCount = len(doc.Images)
	}

	rep := GLBBudgetReport{
		FileBytes:         int64(len(glbBytes)),
		JSONChunkBytes:    jsonChunkBytes,
		BinChunkBytes:     binChunkBytes,
		GeometryVRAMBytes: geomVRAMBytes,
		TextureVRAMBytes:  texVRAMBytes,
		TotalVRAMBytes:    geomVRAMBytes + texVRAMBytes,
		Triangles:         triangles,
		Vertices:          vertices,
		DrawCalls:         drawCalls,
		Meshes:            len(doc.Meshes),
		Materials:         len(doc.Materials),
		Textures:          texCount,
		MaxTextureDim:     maxTextureDim,
		Skins:             len(doc.Skins),
		MaxSkinJoints:     maxSkinJoints,
		Animations:        len(doc.Animations),
		MorphTargets:      morphTargets,
		MaxInfluences:     glbbMaxInfluences(doc, binData),
		Violations:        []GLBBudgetViolation{},
		Pass:              true,
	}
	if morphTargets > 0 {
		// Files compress cannot read, such as meshopt-compressed ones, leave the two counts at zero.
		if _, mrep, err := scenecore8.CompressMorphTargetsGLB(glbBytes, scenecore2.MorphCompressOptions{PositionTolerance: scenecore2.DefaultMorphPositionTolerance, NormalTolerance: scenecore2.DefaultMorphNormalTolerance}); err == nil {
			for _, tc := range mrep.Targets {
				rep.MorphTargetBytes += int64(tc.BytesBefore)
				rep.MorphCompressedBytes += int64(tc.BytesAfter)
			}
		}
	}
	return rep, nil
}

// CheckGLBBudget sets the violations of rep, a measured report, against limits, and whether it passes.
func CheckGLBBudget(rep *GLBBudgetReport, limits GLBBudgetLimits) {
	rep.Violations = glbbCheckLimits(*rep, limits)
	rep.Pass = len(rep.Violations) == 0
}

// GLBImage is one image a binary glTF embeds: its size in pixels and its encoded bytes.
type GLBImage struct {
	Width, Height int
	Bytes         int
	// Index is its place among the images of the file.
	Index int
}

// GLBImages lists the decodable images the binary glTF glb embeds, in the order it holds them.
func GLBImages(glbBytes []byte) ([]GLBImage, error) {
	doc, _, _, binData, err := glbbParseGLB(glbBytes)
	if err != nil {
		return nil, fmt.Errorf("glb budget: %w", err)
	}
	var out []GLBImage
	for i, img := range doc.Images {
		raw := glbbExtractImageBytes(img, doc.BufferViews, binData)
		if len(raw) == 0 {
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			continue
		}
		out = append(out, GLBImage{Width: cfg.Width, Height: cfg.Height, Bytes: len(raw), Index: i})
	}
	return out, nil
}

// glbbMaxInfluences returns the most weights above zero one vertex of doc has across its WEIGHTS_n sets. Weights it cannot read count as none.
func glbbMaxInfluences(doc glbbGLTFDoc, bin []byte) int {
	most := 0
	for _, mesh := range doc.Meshes {
		for _, prim := range mesh.Primitives {
			var counts []int
			for set := 0; ; set++ {
				acc, ok := prim.Attributes[fmt.Sprintf("WEIGHTS_%d", set)]
				if !ok {
					break
				}
				vals, n := glbbReadVec4(doc, bin, acc)
				if counts == nil {
					counts = make([]int, n)
				}
				for v := 0; v < n && v < len(counts); v++ {
					for c := range 4 {
						if vals[v*4+c] > 0 {
							counts[v]++
						}
					}
				}
			}
			for _, c := range counts {
				most = max(most, c)
			}
		}
	}
	return most
}

// glbbReadVec4 reads the VEC4 accessor acc of doc as floats, positive where the stored value is, with its count; float, unsigned byte and unsigned short components are read, others give nothing.
func glbbReadVec4(doc glbbGLTFDoc, bin []byte, acc int) ([]float32, int) {
	if acc < 0 || acc >= len(doc.Accessors) {
		return nil, 0
	}
	a := doc.Accessors[acc]
	if a.Type != "VEC4" || a.BufferView == nil || *a.BufferView < 0 || *a.BufferView >= len(doc.BufferViews) {
		return nil, 0
	}
	size := map[int]int{5126: 4, 5121: 1, 5123: 2}[a.ComponentType]
	if size == 0 {
		return nil, 0
	}
	bv := doc.BufferViews[*a.BufferView]
	stride := bv.ByteStride
	if stride == 0 {
		stride = size * 4
	}
	base := bv.ByteOffset + a.ByteOffset
	if bv.Buffer != 0 || a.Count <= 0 || base < 0 || base+(a.Count-1)*stride+size*4 > len(bin) {
		return nil, 0
	}
	out := make([]float32, a.Count*4)
	for v := range a.Count {
		for c := range 4 {
			off := base + v*stride + c*size
			switch a.ComponentType {
			case 5126:
				out[v*4+c] = math.Float32frombits(binary.LittleEndian.Uint32(bin[off:]))
			case 5121:
				out[v*4+c] = float32(bin[off])
			case 5123:
				out[v*4+c] = float32(binary.LittleEndian.Uint16(bin[off:]))
			}
		}
	}
	return out, a.Count
}

func glbbResolveLimits(profile GLBBudgetProfile, opts GLBBudgetOptions) GLBBudgetLimits {
	limits := GLBBudgetLimitsForProfile(profile)
	if opts.MaxTriangles > 0 {
		limits.MaxTriangles = opts.MaxTriangles
	}
	if opts.MaxDrawCalls > 0 {
		limits.MaxDrawCalls = opts.MaxDrawCalls
	}
	if opts.MaxMaterials > 0 {
		limits.MaxMaterials = opts.MaxMaterials
	}
	if opts.MaxBones > 0 {
		limits.MaxBones = opts.MaxBones
	}
	if opts.MaxInfluences > 0 {
		limits.MaxInfluences = opts.MaxInfluences
	}
	if opts.MaxTexDim > 0 {
		limits.MaxTexDim = opts.MaxTexDim
	}
	if opts.MaxFileMB > 0 {
		limits.MaxFileBytes = int64(math.Round(opts.MaxFileMB * float64(glbbMiB)))
	}
	if opts.MaxVRAMMB > 0 {
		limits.MaxVRAMBytes = int64(math.Round(opts.MaxVRAMMB * float64(glbbMiB)))
	}
	return limits
}

func glbbCheckLimits(rep GLBBudgetReport, limits GLBBudgetLimits) []GLBBudgetViolation {
	violations := make([]GLBBudgetViolation, 0)
	if limits.MaxFileBytes > 0 && rep.FileBytes > limits.MaxFileBytes {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "file_bytes",
			Actual:  rep.FileBytes,
			Limit:   limits.MaxFileBytes,
			Message: fmt.Sprintf("file size %d bytes (%.2f MB) exceeds limit %d bytes (%.2f MB)", rep.FileBytes, float64(rep.FileBytes)/float64(glbbMiB), limits.MaxFileBytes, float64(limits.MaxFileBytes)/float64(glbbMiB)),
		})
	}
	if limits.MaxVRAMBytes > 0 && rep.TotalVRAMBytes > limits.MaxVRAMBytes {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "total_vram_bytes",
			Actual:  rep.TotalVRAMBytes,
			Limit:   limits.MaxVRAMBytes,
			Message: fmt.Sprintf("total VRAM %d bytes (%.2f MB) exceeds limit %d bytes (%.2f MB)", rep.TotalVRAMBytes, float64(rep.TotalVRAMBytes)/float64(glbbMiB), limits.MaxVRAMBytes, float64(limits.MaxVRAMBytes)/float64(glbbMiB)),
		})
	}
	if limits.MaxTriangles > 0 && rep.Triangles > limits.MaxTriangles {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "triangles",
			Actual:  int64(rep.Triangles),
			Limit:   int64(limits.MaxTriangles),
			Message: fmt.Sprintf("triangle count %d exceeds limit %d", rep.Triangles, limits.MaxTriangles),
		})
	}
	if limits.MaxDrawCalls > 0 && rep.DrawCalls > limits.MaxDrawCalls {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "draw_calls",
			Actual:  int64(rep.DrawCalls),
			Limit:   int64(limits.MaxDrawCalls),
			Message: fmt.Sprintf("draw call count %d exceeds limit %d", rep.DrawCalls, limits.MaxDrawCalls),
		})
	}
	if limits.MaxMaterials > 0 && rep.Materials > limits.MaxMaterials {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "materials",
			Actual:  int64(rep.Materials),
			Limit:   int64(limits.MaxMaterials),
			Message: fmt.Sprintf("material count %d exceeds limit %d", rep.Materials, limits.MaxMaterials),
		})
	}
	if limits.MaxBones > 0 && rep.MaxSkinJoints > limits.MaxBones {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "max_skin_joints",
			Actual:  int64(rep.MaxSkinJoints),
			Limit:   int64(limits.MaxBones),
			Message: fmt.Sprintf("max skin joints %d exceeds limit %d", rep.MaxSkinJoints, limits.MaxBones),
		})
	}
	if limits.MaxInfluences > 0 && rep.MaxInfluences > limits.MaxInfluences {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "max_influences",
			Actual:  int64(rep.MaxInfluences),
			Limit:   int64(limits.MaxInfluences),
			Message: fmt.Sprintf("max bone influences per vertex %d exceeds limit %d", rep.MaxInfluences, limits.MaxInfluences),
		})
	}
	if limits.MaxTexDim > 0 && rep.MaxTextureDim > limits.MaxTexDim {
		violations = append(violations, GLBBudgetViolation{
			Metric:  "max_texture_dim",
			Actual:  int64(rep.MaxTextureDim),
			Limit:   int64(limits.MaxTexDim),
			Message: fmt.Sprintf("max texture dimension %d exceeds limit %d", rep.MaxTextureDim, limits.MaxTexDim),
		})
	}
	return violations
}

func glbbParseGLB(glb []byte) (glbbGLTFDoc, int64, int64, []byte, error) {
	if len(glb) < 20 {
		return glbbGLTFDoc{}, 0, 0, nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != glbbGLBMagic {
		return glbbGLTFDoc{}, 0, 0, nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != glbbGLBVersion {
		return glbbGLTFDoc{}, 0, 0, nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return glbbGLTFDoc{}, 0, 0, nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	var (
		doc            glbbGLTFDoc
		foundJSON      bool
		foundBin       bool
		jsonChunkBytes int64
		binChunkBytes  int64
		binData        []byte
	)

	offset := 12
	for offset+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(glb[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(glb[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > int(totalLen) {
			return glbbGLTFDoc{}, 0, 0, nil, fmt.Errorf("truncated GLB chunk (type 0x%08x, len %d)", chunkType, chunkLen)
		}
		chunkData := glb[offset : offset+chunkLen]
		offset += chunkLen

		if chunkType == glbbChunkJSON && !foundJSON {
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return glbbGLTFDoc{}, 0, 0, nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			jsonChunkBytes = int64(chunkLen)
			foundJSON = true
		} else if chunkType == glbbChunkBIN && !foundBin {
			binChunkBytes = int64(chunkLen)
			binData = chunkData
			foundBin = true
		}
	}

	if !foundJSON {
		return glbbGLTFDoc{}, 0, 0, nil, errors.New("GLB missing JSON chunk")
	}
	return doc, jsonChunkBytes, binChunkBytes, binData, nil
}

func glbbCountPrimitiveTriangles(mode, elemCount int) int {
	switch mode {
	case 4: // TRIANGLES
		return elemCount / 3
	case 5, 6: // TRIANGLE_STRIP, TRIANGLE_FAN
		if elemCount < 3 {
			return 0
		}
		return elemCount - 2
	default:
		return 0
	}
}

func glbbAccessorElementBytes(componentType int, accType string) int {
	compSize := 0
	switch componentType {
	case 5120, 5121: // BYTE, UNSIGNED_BYTE
		compSize = 1
	case 5122, 5123: // SHORT, UNSIGNED_SHORT
		compSize = 2
	case 5125, 5126: // UNSIGNED_INT, FLOAT
		compSize = 4
	}
	numComps := 0
	switch accType {
	case "SCALAR":
		numComps = 1
	case "VEC2":
		numComps = 2
	case "VEC3":
		numComps = 3
	case "VEC4", "MAT2":
		numComps = 4
	case "MAT3":
		numComps = 9
	case "MAT4":
		numComps = 16
	}
	return compSize * numComps
}

func glbbExtractImageBytes(img glbbImage, bufferViews []glbbBufferView, binData []byte) []byte {
	if img.BufferView != nil {
		bvIdx := *img.BufferView
		if bvIdx < 0 || bvIdx >= len(bufferViews) {
			return nil
		}
		bv := bufferViews[bvIdx]
		if bv.Buffer != 0 || bv.ByteOffset < 0 || bv.ByteLength <= 0 || bv.ByteOffset+bv.ByteLength > len(binData) {
			return nil
		}
		return binData[bv.ByteOffset : bv.ByteOffset+bv.ByteLength]
	}
	if strings.HasPrefix(img.URI, "data:") {
		rest := strings.TrimPrefix(img.URI, "data:")
		meta, data, ok := strings.Cut(rest, ",")
		if !ok {
			return nil
		}
		isBase64 := false
		for _, p := range strings.Split(meta, ";")[1:] {
			if strings.EqualFold(strings.TrimSpace(p), "base64") {
				isBase64 = true
				break
			}
		}
		if !isBase64 {
			return nil
		}
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return nil
		}
		return raw
	}
	return nil
}
