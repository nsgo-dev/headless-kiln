package sceneperf

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PerfTarget selects a target platform performance budget preset for ProfilePerf.
type PerfTarget string

const (
	PerfTargetMobile  PerfTarget = "mobile"
	PerfTargetWeb     PerfTarget = "web"
	PerfTargetVR      PerfTarget = "vr"
	PerfTargetConsole PerfTarget = "console"
	PerfTargetDesktop PerfTarget = "desktop"
)

// PerfStatus is the pass/warn/fail grade for a performance check or overall report.
type PerfStatus string

const (
	PerfStatusOK   PerfStatus = "ok"
	PerfStatusWarn PerfStatus = "warn"
	PerfStatusFail PerfStatus = "fail"
)

const (
	perfMipmapFactor  = 4.0 / 3.0
	perfBytesPerMB    = 1024.0 * 1024.0
	perfWarnThreshold = 80.0
	perfDefaultTopN   = 5
	perfGLBMagic      = 0x46546C67
	perfGLBChunkJSON  = 0x4E4F534A
	perfGLBChunkBIN   = 0x004E4942
)

// PerfBudget defines engine performance limits for a target platform.
type PerfBudget struct {
	Target              PerfTarget `json:"target"`
	MaxTriangles        int        `json:"maxTriangles"`
	MaxDrawCalls        int        `json:"maxDrawCalls"`
	MaxVRAMMB           float64    `json:"maxVramMB"`
	MaxBonesPerRig      int        `json:"maxBonesPerRig"`
	MaxShadowLights     int        `json:"maxShadowLights"`
	MaxBlendDrawCallPct float64    `json:"maxBlendDrawCallPct"`
	MaxTextureDimension int        `json:"maxTextureDimension"`
}

// PerfOptions configures ProfilePerf.
type PerfOptions struct {
	Target       PerfTarget
	MaxTriangles int
	MaxDrawCalls int
	MaxVRAMMB    float64
	MaxBones     int
	TopN         int
}

// PerfSceneSummary summarizes high-level object, asset, and camera counts.
type PerfSceneSummary struct {
	Objects          int `json:"objects"`
	UniqueAssets     int `json:"uniqueAssets"`
	InstancedObjects int `json:"instancedObjects"`
	Cameras          int `json:"cameras"`
}

// PerfGeometryMetrics summarizes static triangle, vertex, and draw-call counts.
type PerfGeometryMetrics struct {
	TotalTriangles     int `json:"totalTriangles"`
	UniqueTriangles    int `json:"uniqueTriangles"`
	TotalVertices      int `json:"totalVertices"`
	UniqueVertices     int `json:"uniqueVertices"`
	DrawCalls          int `json:"drawCalls"`
	InstancedDrawCalls int `json:"instancedDrawCalls"`
	Meshes             int `json:"meshes"`
	Primitives         int `json:"primitives"`
}

// PerfMaterialMetrics summarizes material slots, transparency overdraw risk, and shader variants.
type PerfMaterialMetrics struct {
	UniqueMaterials       int     `json:"uniqueMaterials"`
	OpaquePrimitives      int     `json:"opaquePrimitives"`
	BlendPrimitives       int     `json:"blendPrimitives"`
	MaskPrimitives        int     `json:"maskPrimitives"`
	DoubleSidedPrimitives int     `json:"doubleSidedPrimitives"`
	BlendDrawCallPct      float64 `json:"blendDrawCallPct"`
	ShaderVariants        int     `json:"shaderVariants"`
}

// PerfVRAMMetrics summarizes deduplicated texture and geometry GPU memory estimates in megabytes.
type PerfVRAMMetrics struct {
	TextureCount        int     `json:"textureCount"`
	TextureRGBA8MB      float64 `json:"textureRgba8MB"`
	TextureCompressedMB float64 `json:"textureCompressedMB"`
	GeometryMB          float64 `json:"geometryMB"`
	TotalMB             float64 `json:"totalMB"`
	TotalCompressedMB   float64 `json:"totalCompressedMB"`
	MaxTextureWidth     int     `json:"maxTextureWidth"`
	MaxTextureHeight    int     `json:"maxTextureHeight"`
}

// PerfRiggingMetrics summarizes skeletal skinning metrics across the scene or asset.
type PerfRiggingMetrics struct {
	SkinnedMeshes    int `json:"skinnedMeshes"`
	UniqueSkeletons  int `json:"uniqueSkeletons"`
	MaxBonesPerRig   int `json:"maxBonesPerRig"`
	TotalActiveBones int `json:"totalActiveBones"`
}

// PerfLightingMetrics summarizes light counts by type and real-time shadow casters.
type PerfLightingMetrics struct {
	TotalLights         int `json:"totalLights"`
	DirectionalLights   int `json:"directionalLights"`
	PointLights         int `json:"pointLights"`
	SpotLights          int `json:"spotLights"`
	AreaLights          int `json:"areaLights"`
	ShadowCastingLights int `json:"shadowCastingLights"`
}

// PerfBudgetCheck is one evaluated budget metric with its utilization percentage.
type PerfBudgetCheck struct {
	Metric         string     `json:"metric"`
	Status         PerfStatus `json:"status"`
	Value          float64    `json:"value"`
	Budget         float64    `json:"budget"`
	Unit           string     `json:"unit"`
	UtilizationPct float64    `json:"utilizationPct"`
	Message        string     `json:"message"`
}

// PerfOffender identifies one heavy asset or scene object contributing to performance cost.
type PerfOffender struct {
	Name           string  `json:"name"`
	Asset          string  `json:"asset,omitempty"`
	Instances      int     `json:"instances"`
	Triangles      int     `json:"triangles"`
	DrawCalls      int     `json:"drawCalls"`
	TextureVRAMMB  float64 `json:"textureVramMB"`
	GeometryVRAMMB float64 `json:"geometryVramMB"`
}

// PerfTopOffenders groups top-N heaviest assets/objects by triangles, draw calls, and texture VRAM.
type PerfTopOffenders struct {
	ByTriangles   []PerfOffender `json:"byTriangles"`
	ByDrawCalls   []PerfOffender `json:"byDrawCalls"`
	ByTextureVRAM []PerfOffender `json:"byTextureVram"`
}

// PerfReport is the complete static performance profile and budget evaluation for a scene or GLB asset.
type PerfReport struct {
	Input           string              `json:"input"`
	InputKind       string              `json:"inputKind"`
	Target          PerfTarget          `json:"target"`
	Status          PerfStatus          `json:"status"`
	Passed          bool                `json:"passed"`
	Budget          PerfBudget          `json:"budget"`
	Scene           PerfSceneSummary    `json:"scene"`
	Geometry        PerfGeometryMetrics `json:"geometry"`
	Materials       PerfMaterialMetrics `json:"materials"`
	VRAM            PerfVRAMMetrics     `json:"vram"`
	Rigging         PerfRiggingMetrics  `json:"rigging"`
	Lighting        PerfLightingMetrics `json:"lighting"`
	Checks          []PerfBudgetCheck   `json:"checks"`
	TopOffenders    PerfTopOffenders    `json:"topOffenders"`
	Recommendations []string            `json:"recommendations"`
}

// ParsePerfTarget parses a target platform name (empty defaults to desktop).
func ParsePerfTarget(s string) (PerfTarget, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(PerfTargetDesktop):
		return PerfTargetDesktop, nil
	case string(PerfTargetMobile):
		return PerfTargetMobile, nil
	case string(PerfTargetWeb):
		return PerfTargetWeb, nil
	case string(PerfTargetVR):
		return PerfTargetVR, nil
	case string(PerfTargetConsole):
		return PerfTargetConsole, nil
	default:
		return "", fmt.Errorf("unknown perf target %q (want mobile, web, vr, console or desktop)", s)
	}
}

// PerfTargetBudget returns the preset performance budget for target.
func PerfTargetBudget(target PerfTarget) (PerfBudget, error) {
	t, err := ParsePerfTarget(string(target))
	if err != nil {
		return PerfBudget{}, err
	}
	switch t {
	case PerfTargetMobile:
		return PerfBudget{
			Target:              t,
			MaxTriangles:        150000,
			MaxDrawCalls:        100,
			MaxVRAMMB:           128,
			MaxBonesPerRig:      64,
			MaxShadowLights:     2,
			MaxBlendDrawCallPct: 15,
			MaxTextureDimension: 2048,
		}, nil
	case PerfTargetWeb:
		return PerfBudget{
			Target:              t,
			MaxTriangles:        250000,
			MaxDrawCalls:        150,
			MaxVRAMMB:           192,
			MaxBonesPerRig:      64,
			MaxShadowLights:     2,
			MaxBlendDrawCallPct: 20,
			MaxTextureDimension: 2048,
		}, nil
	case PerfTargetVR:
		return PerfBudget{
			Target:              t,
			MaxTriangles:        400000,
			MaxDrawCalls:        150,
			MaxVRAMMB:           256,
			MaxBonesPerRig:      75,
			MaxShadowLights:     2,
			MaxBlendDrawCallPct: 15,
			MaxTextureDimension: 2048,
		}, nil
	case PerfTargetConsole:
		return PerfBudget{
			Target:              t,
			MaxTriangles:        2000000,
			MaxDrawCalls:        1000,
			MaxVRAMMB:           1024,
			MaxBonesPerRig:      128,
			MaxShadowLights:     6,
			MaxBlendDrawCallPct: 25,
			MaxTextureDimension: 4096,
		}, nil
	default:
		return PerfBudget{
			Target:              PerfTargetDesktop,
			MaxTriangles:        5000000,
			MaxDrawCalls:        2000,
			MaxVRAMMB:           2048,
			MaxBonesPerRig:      256,
			MaxShadowLights:     8,
			MaxBlendDrawCallPct: 30,
			MaxTextureDimension: 4096,
		}, nil
	}
}

// ProfilePerf statically profiles a .scene.yaml file or standalone .glb asset against a target platform budget.
func ProfilePerf(path string, opts PerfOptions) (PerfReport, error) {
	budget, err := PerfTargetBudget(opts.Target)
	if err != nil {
		return PerfReport{}, err
	}
	if opts.MaxTriangles > 0 {
		budget.MaxTriangles = opts.MaxTriangles
	}
	if opts.MaxDrawCalls > 0 {
		budget.MaxDrawCalls = opts.MaxDrawCalls
	}
	if opts.MaxVRAMMB > 0 {
		budget.MaxVRAMMB = opts.MaxVRAMMB
	}
	if opts.MaxBones > 0 {
		budget.MaxBonesPerRig = opts.MaxBones
	}
	topN := opts.TopN
	if topN <= 0 {
		topN = perfDefaultTopN
	}

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".glb":
		return perfProfileGLBFile(path, budget, topN)
	case ".yaml", ".yml":
		return perfProfileSceneFile(path, budget, topN)
	default:
		return PerfReport{}, fmt.Errorf("perf: unsupported input %q (expected .scene.yaml or .glb)", path)
	}
}

// --- GLB static parser ---

type perfGLTFDoc struct {
	Scene       *int              `json:"scene"`
	Scenes      []perfGLTFScene   `json:"scenes"`
	Nodes       []perfGLTFNode    `json:"nodes"`
	Meshes      []perfGLTFMesh    `json:"meshes"`
	Accessors   []perfGLTFAcc     `json:"accessors"`
	BufferViews []perfGLTFBV      `json:"bufferViews"`
	Materials   []perfGLTFMat     `json:"materials"`
	Textures    []perfGLTFTex     `json:"textures"`
	Images      []perfGLTFImage   `json:"images"`
	Skins       []perfGLTFSkin    `json:"skins"`
	Cameras     []json.RawMessage `json:"cameras"`
	Extensions  struct {
		LightsPunctual *struct {
			Lights []perfGLTFLight `json:"lights"`
		} `json:"KHR_lights_punctual"`
	} `json:"extensions"`
}

type perfGLTFScene struct {
	Nodes []int `json:"nodes"`
}

type perfGLTFNode struct {
	Name       string `json:"name"`
	Mesh       *int   `json:"mesh"`
	Skin       *int   `json:"skin"`
	Camera     *int   `json:"camera"`
	Children   []int  `json:"children"`
	Extensions struct {
		LightsPunctual *struct {
			Light int `json:"light"`
		} `json:"KHR_lights_punctual"`
	} `json:"extensions"`
}

type perfGLTFMesh struct {
	Name       string         `json:"name"`
	Primitives []perfGLTFPrim `json:"primitives"`
}

type perfGLTFPrim struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices"`
	Material   *int           `json:"material"`
	Mode       *int           `json:"mode"`
}

type perfGLTFAcc struct {
	BufferView    *int   `json:"bufferView"`
	ComponentType int    `json:"componentType"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
}

type perfGLTFBV struct {
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
}

type perfGLTFMat struct {
	Name                 string                     `json:"name"`
	AlphaMode            string                     `json:"alphaMode"`
	DoubleSided          bool                       `json:"doubleSided"`
	PBRMetallicRoughness *perfGLTFPBR               `json:"pbrMetallicRoughness"`
	NormalTexture        json.RawMessage            `json:"normalTexture"`
	OcclusionTexture     json.RawMessage            `json:"occlusionTexture"`
	EmissiveTexture      json.RawMessage            `json:"emissiveTexture"`
	Extensions           map[string]json.RawMessage `json:"extensions"`
}

type perfGLTFPBR struct {
	BaseColorTexture         json.RawMessage `json:"baseColorTexture"`
	MetallicRoughnessTexture json.RawMessage `json:"metallicRoughnessTexture"`
}

type perfGLTFTex struct {
	Source *int `json:"source"`
}

type perfGLTFImage struct {
	Name       string `json:"name"`
	MimeType   string `json:"mimeType"`
	BufferView *int   `json:"bufferView"`
}

type perfGLTFSkin struct {
	Name   string `json:"name"`
	Joints []int  `json:"joints"`
}

type perfGLTFLight struct {
	Type string `json:"type"`
}

type perfTextureInfo struct {
	Name       string
	Width      int
	Height     int
	RGBA8Bytes float64
	CompBytes  float64
}

type perfGLBStats struct {
	UniqueTriangles       int
	InstancedTriangles    int
	UniqueVertices        int
	InstancedVertices     int
	DrawCalls             int
	InstancedDrawCalls    int
	Meshes                int
	Primitives            int
	UniqueMaterials       int
	OpaquePrimitives      int
	BlendPrimitives       int
	MaskPrimitives        int
	DoubleSidedPrimitives int
	ShaderVariants        map[string]struct{}
	GeometryBytes         float64
	Textures              []perfTextureInfo
	TextureRGBA8Bytes     float64
	TextureCompBytes      float64
	MaxTextureWidth       int
	MaxTextureHeight      int
	SkinnedMeshes         int
	UniqueSkeletons       int
	MaxBonesPerRig        int
	TotalActiveBones      int
	DirectionalLights     int
	PointLights           int
	SpotLights            int
	Cameras               int
	NodeOffenders         []PerfOffender
}

func perfParseGLB(data []byte, assetLabel string) (*perfGLBStats, error) {
	if len(data) < 20 || binary.LittleEndian.Uint32(data[0:4]) != perfGLBMagic {
		return nil, diag.ErrNotGLB
	}
	jLen := int(binary.LittleEndian.Uint32(data[12:16]))
	if binary.LittleEndian.Uint32(data[16:20]) != perfGLBChunkJSON || 20+jLen > len(data) {
		return nil, errors.New("malformed or truncated GLB JSON chunk")
	}
	var bin []byte
	if rest := data[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if binary.LittleEndian.Uint32(rest[4:8]) == perfGLBChunkBIN && 8+bLen <= len(rest) {
			bin = rest[8 : 8+bLen]
		}
	}

	var doc perfGLTFDoc
	if err := json.Unmarshal(data[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("parse GLB JSON: %w", err)
	}

	st := &perfGLBStats{
		ShaderVariants: make(map[string]struct{}),
	}

	// Compute per-mesh stats and unique geometry buffer views.
	type meshSummary struct {
		name       string
		triangles  int
		vertices   int
		primitives int
		geomBytes  float64
	}
	meshSummaries := make([]meshSummary, len(doc.Meshes))
	usedGeomBVs := make(map[int]struct{})
	var fallbackGeomBytes float64

	for mi, mesh := range doc.Meshes {
		ms := meshSummary{
			name:       mesh.Name,
			primitives: len(mesh.Primitives),
		}
		if ms.name == "" {
			ms.name = fmt.Sprintf("mesh_%d", mi)
		}
		meshBVs := make(map[int]struct{})
		for _, prim := range mesh.Primitives {
			tris, verts := perfPrimCounts(prim, doc.Accessors)
			ms.triangles += tris
			ms.vertices += verts
			st.UniqueTriangles += tris
			st.UniqueVertices += verts
			st.Primitives++

			// Collect geometry buffer views for VRAM estimate.
			addAcc := func(accIdx int) {
				if accIdx < 0 || accIdx >= len(doc.Accessors) {
					return
				}
				acc := doc.Accessors[accIdx]
				if acc.BufferView != nil && *acc.BufferView >= 0 && *acc.BufferView < len(doc.BufferViews) {
					bvIdx := *acc.BufferView
					usedGeomBVs[bvIdx] = struct{}{}
					if _, seen := meshBVs[bvIdx]; !seen {
						meshBVs[bvIdx] = struct{}{}
						ms.geomBytes += float64(doc.BufferViews[bvIdx].ByteLength)
					}
				} else {
					b := float64(perfAccessorByteSize(acc))
					fallbackGeomBytes += b
					ms.geomBytes += b
				}
			}
			if prim.Indices != nil {
				addAcc(*prim.Indices)
			}
			// Sort attribute names for deterministic iteration.
			attrKeys := make([]string, 0, len(prim.Attributes))
			for k := range prim.Attributes {
				attrKeys = append(attrKeys, k)
			}
			sort.Strings(attrKeys)
			for _, k := range attrKeys {
				addAcc(prim.Attributes[k])
			}
		}
		meshSummaries[mi] = ms
	}
	st.Meshes = len(doc.Meshes)

	for bvIdx := range usedGeomBVs {
		st.GeometryBytes += float64(doc.BufferViews[bvIdx].ByteLength)
	}
	st.GeometryBytes += fallbackGeomBytes

	// Decode embedded image dimensions for texture VRAM estimates.
	seenImgBVs := make(map[int]struct{})
	for ii, im := range doc.Images {
		if im.BufferView == nil {
			continue
		}
		bvIdx := *im.BufferView
		if bvIdx < 0 || bvIdx >= len(doc.BufferViews) {
			continue
		}
		if _, dup := seenImgBVs[bvIdx]; dup {
			continue
		}
		seenImgBVs[bvIdx] = struct{}{}
		bv := doc.BufferViews[bvIdx]
		if bv.ByteOffset < 0 || bv.ByteLength <= 0 || bv.ByteOffset+bv.ByteLength > len(bin) {
			continue
		}
		w, h, ok := perfDecodeImageSize(bin[bv.ByteOffset : bv.ByteOffset+bv.ByteLength])
		if !ok || w <= 0 || h <= 0 {
			continue
		}
		rgba := float64(w) * float64(h) * 4.0 * perfMipmapFactor
		comp := float64(w) * float64(h) * 1.0 * perfMipmapFactor
		name := im.Name
		if name == "" {
			name = fmt.Sprintf("%s#image%d", assetLabel, ii)
		}
		st.Textures = append(st.Textures, perfTextureInfo{
			Name:       name,
			Width:      w,
			Height:     h,
			RGBA8Bytes: rgba,
			CompBytes:  comp,
		})
		st.TextureRGBA8Bytes += rgba
		st.TextureCompBytes += comp
		if w > st.MaxTextureWidth {
			st.MaxTextureWidth = w
		}
		if h > st.MaxTextureHeight {
			st.MaxTextureHeight = h
		}
	}

	// Collect reachable scene nodes (or all nodes if no scene list is present).
	var activeNodes []int
	if len(doc.Scenes) > 0 {
		sceneIdx := 0
		if doc.Scene != nil && *doc.Scene >= 0 && *doc.Scene < len(doc.Scenes) {
			sceneIdx = *doc.Scene
		}
		visited := make(map[int]bool)
		var walk func(idx int)
		walk = func(idx int) {
			if idx < 0 || idx >= len(doc.Nodes) || visited[idx] {
				return
			}
			visited[idx] = true
			activeNodes = append(activeNodes, idx)
			for _, child := range doc.Nodes[idx].Children {
				walk(child)
			}
		}
		for _, root := range doc.Scenes[sceneIdx].Nodes {
			walk(root)
		}
	} else {
		for ni := range doc.Nodes {
			activeNodes = append(activeNodes, ni)
		}
	}

	usedMaterials := make(map[int]struct{})
	usedSkins := make(map[int]struct{})
	uniqueInstDrawKeys := make(map[string]struct{})
	meshInstanceCounts := make(map[int]int)
	hasDefaultMat := false

	for _, ni := range activeNodes {
		node := doc.Nodes[ni]
		if node.Camera != nil {
			st.Cameras++
		}
		if node.Extensions.LightsPunctual != nil && doc.Extensions.LightsPunctual != nil {
			li := node.Extensions.LightsPunctual.Light
			if li >= 0 && li < len(doc.Extensions.LightsPunctual.Lights) {
				switch strings.ToLower(doc.Extensions.LightsPunctual.Lights[li].Type) {
				case "directional":
					st.DirectionalLights++
				case "point":
					st.PointLights++
				case "spot":
					st.SpotLights++
				}
			}
		}
		if node.Mesh == nil || *node.Mesh < 0 || *node.Mesh >= len(doc.Meshes) {
			continue
		}
		mi := *node.Mesh
		mesh := doc.Meshes[mi]
		ms := meshSummaries[mi]
		meshInstanceCounts[mi]++

		skinned := false
		if node.Skin != nil && *node.Skin >= 0 && *node.Skin < len(doc.Skins) {
			skinned = true
			skinIdx := *node.Skin
			usedSkins[skinIdx] = struct{}{}
			bones := len(doc.Skins[skinIdx].Joints)
			st.SkinnedMeshes++
			st.TotalActiveBones += bones
			if bones > st.MaxBonesPerRig {
				st.MaxBonesPerRig = bones
			}
		}

		st.InstancedTriangles += ms.triangles
		st.InstancedVertices += ms.vertices
		st.DrawCalls += ms.primitives

		for pi, prim := range mesh.Primitives {
			matIdx := -1
			var mat perfGLTFMat
			if prim.Material != nil && *prim.Material >= 0 && *prim.Material < len(doc.Materials) {
				matIdx = *prim.Material
				mat = doc.Materials[matIdx]
				usedMaterials[matIdx] = struct{}{}
			} else {
				hasDefaultMat = true
			}

			alphaMode := strings.ToUpper(mat.AlphaMode)
			if alphaMode == "" {
				alphaMode = "OPAQUE"
			}
			switch alphaMode {
			case "BLEND":
				st.BlendPrimitives++
			case "MASK":
				st.MaskPrimitives++
			default:
				st.OpaquePrimitives++
			}
			if mat.DoubleSided {
				st.DoubleSidedPrimitives++
			}

			_, hasVCol := prim.Attributes["COLOR_0"]
			vKey := perfShaderVariantKeyGLB(mat, alphaMode, skinned, hasVCol)
			st.ShaderVariants[vKey] = struct{}{}

			drawKey := fmt.Sprintf("m%d:p%d:mat%d:s%t", mi, pi, matIdx, skinned)
			uniqueInstDrawKeys[drawKey] = struct{}{}
		}
	}

	// If the GLB had meshes but no nodes referencing them, still count them once.
	if len(activeNodes) == 0 && len(doc.Meshes) > 0 {
		for mi, mesh := range doc.Meshes {
			ms := meshSummaries[mi]
			meshInstanceCounts[mi] = 1
			st.InstancedTriangles += ms.triangles
			st.InstancedVertices += ms.vertices
			st.DrawCalls += ms.primitives
			for pi, prim := range mesh.Primitives {
				matIdx := -1
				var mat perfGLTFMat
				if prim.Material != nil && *prim.Material >= 0 && *prim.Material < len(doc.Materials) {
					matIdx = *prim.Material
					mat = doc.Materials[matIdx]
					usedMaterials[matIdx] = struct{}{}
				} else {
					hasDefaultMat = true
				}
				alphaMode := strings.ToUpper(mat.AlphaMode)
				if alphaMode == "" {
					alphaMode = "OPAQUE"
				}
				switch alphaMode {
				case "BLEND":
					st.BlendPrimitives++
				case "MASK":
					st.MaskPrimitives++
				default:
					st.OpaquePrimitives++
				}
				if mat.DoubleSided {
					st.DoubleSidedPrimitives++
				}
				_, hasVCol := prim.Attributes["COLOR_0"]
				st.ShaderVariants[perfShaderVariantKeyGLB(mat, alphaMode, false, hasVCol)] = struct{}{}
				uniqueInstDrawKeys[fmt.Sprintf("m%d:p%d:mat%d:sfalse", mi, pi, matIdx)] = struct{}{}
			}
		}
	}

	st.InstancedDrawCalls = len(uniqueInstDrawKeys)
	st.UniqueMaterials = len(usedMaterials)
	if hasDefaultMat && st.UniqueMaterials == 0 && st.DrawCalls > 0 {
		st.UniqueMaterials = 1
	}
	st.UniqueSkeletons = len(usedSkins)
	if st.Cameras == 0 && len(doc.Cameras) > 0 && len(activeNodes) == 0 {
		st.Cameras = len(doc.Cameras)
	}

	// Build per-mesh offenders for standalone GLB profiling (deterministic order by mesh index).
	for mi, ms := range meshSummaries {
		count := meshInstanceCounts[mi]
		if count == 0 {
			continue
		}
		st.NodeOffenders = append(st.NodeOffenders, PerfOffender{
			Name:           ms.name,
			Asset:          assetLabel,
			Instances:      count,
			Triangles:      ms.triangles * count,
			DrawCalls:      ms.primitives * count,
			TextureVRAMMB:  perfRound4(st.TextureRGBA8Bytes / perfBytesPerMB),
			GeometryVRAMMB: perfRound4(ms.geomBytes / perfBytesPerMB),
		})
	}

	return st, nil
}

func perfPrimCounts(prim perfGLTFPrim, accessors []perfGLTFAcc) (tris, verts int) {
	if posIdx, ok := prim.Attributes["POSITION"]; ok && posIdx >= 0 && posIdx < len(accessors) {
		verts = accessors[posIdx].Count
	}
	idxCount := verts
	if prim.Indices != nil && *prim.Indices >= 0 && *prim.Indices < len(accessors) {
		idxCount = accessors[*prim.Indices].Count
	}
	mode := 4 // TRIANGLES
	if prim.Mode != nil {
		mode = *prim.Mode
	}
	switch mode {
	case 4: // TRIANGLES
		tris = idxCount / 3
	case 5, 6: // TRIANGLE_STRIP, TRIANGLE_FAN
		if idxCount >= 3 {
			tris = idxCount - 2
		}
	}
	return tris, verts
}

func perfAccessorByteSize(acc perfGLTFAcc) int {
	compBytes := 4
	switch acc.ComponentType {
	case 5120, 5121: // BYTE, UNSIGNED_BYTE
		compBytes = 1
	case 5122, 5123: // SHORT, UNSIGNED_SHORT
		compBytes = 2
	case 5125, 5126: // UNSIGNED_INT, FLOAT
		compBytes = 4
	}
	numComps := 1
	switch acc.Type {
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
	return acc.Count * compBytes * numComps
}

func perfDecodeImageSize(data []byte) (int, int, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height, true
	}
	// Check KTX2 container header: 12-byte magic followed by vkFormat(4), typeSize(4), pixelWidth(4), pixelHeight(4).
	if len(data) >= 28 && string(data[0:12]) == "\xabKTX 20\xbb\r\n\x1a\n" {
		w := int(binary.LittleEndian.Uint32(data[20:24]))
		h := int(binary.LittleEndian.Uint32(data[24:28]))
		if w > 0 && h > 0 {
			return w, h, true
		}
	}
	return 0, 0, false
}

func perfShaderVariantKeyGLB(mat perfGLTFMat, alphaMode string, skinned, hasVCol bool) string {
	_, unlit := mat.Extensions["KHR_materials_unlit"]
	hasBase := mat.PBRMetallicRoughness != nil && len(mat.PBRMetallicRoughness.BaseColorTexture) > 0
	hasMR := mat.PBRMetallicRoughness != nil && len(mat.PBRMetallicRoughness.MetallicRoughnessTexture) > 0
	hasNorm := len(mat.NormalTexture) > 0
	hasOcc := len(mat.OcclusionTexture) > 0
	hasEmis := len(mat.EmissiveTexture) > 0
	return fmt.Sprintf("a=%s|ds=%t|u=%t|sk=%t|bc=%t|mr=%t|n=%t|o=%t|e=%t|vc=%t",
		alphaMode, mat.DoubleSided, unlit, skinned, hasBase, hasMR, hasNorm, hasOcc, hasEmis, hasVCol)
}

func perfShaderVariantKeyMat(m scenemodel.Material, skinned, hasVCol bool) string {
	alphaMode := "OPAQUE"
	switch m.AlphaMode {
	case render3d.AlphaBlend:
		alphaMode = "BLEND"
	case render3d.AlphaMask:
		alphaMode = "MASK"
	}
	hasBase := m.BaseColorTexture != nil
	hasMR := m.MetallicRoughnessTexture != nil || m.RoughnessTexture != nil
	hasNorm := m.NormalTexture != nil
	hasOcc := m.OcclusionTexture != nil
	hasEmis := m.EmissiveTexture != nil
	return fmt.Sprintf("a=%s|ds=%t|u=%t|sk=%t|bc=%t|mr=%t|n=%t|o=%t|e=%t|vc=%t|sh=%d",
		alphaMode, m.DoubleSided, m.Unlit, skinned, hasBase, hasMR, hasNorm, hasOcc, hasEmis, hasVCol, m.Shading)
}

// --- Standalone GLB profiler ---

func perfProfileGLBFile(path string, budget PerfBudget, topN int) (PerfReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PerfReport{}, err
	}
	label := filepath.Base(path)
	st, err := perfParseGLB(data, label)
	if err != nil {
		return PerfReport{}, fmt.Errorf("perf %s: %w", path, err)
	}

	rep := PerfReport{
		Input:     path,
		InputKind: "glb",
		Target:    budget.Target,
		Budget:    budget,
		Scene: PerfSceneSummary{
			Objects:          len(st.NodeOffenders),
			UniqueAssets:     1,
			InstancedObjects: len(st.NodeOffenders),
			Cameras:          st.Cameras,
		},
		Geometry: PerfGeometryMetrics{
			TotalTriangles:     st.InstancedTriangles,
			UniqueTriangles:    st.UniqueTriangles,
			TotalVertices:      st.InstancedVertices,
			UniqueVertices:     st.UniqueVertices,
			DrawCalls:          st.DrawCalls,
			InstancedDrawCalls: st.InstancedDrawCalls,
			Meshes:             st.Meshes,
			Primitives:         st.Primitives,
		},
		Materials: PerfMaterialMetrics{
			UniqueMaterials:       st.UniqueMaterials,
			OpaquePrimitives:      st.OpaquePrimitives,
			BlendPrimitives:       st.BlendPrimitives,
			MaskPrimitives:        st.MaskPrimitives,
			DoubleSidedPrimitives: st.DoubleSidedPrimitives,
			ShaderVariants:        len(st.ShaderVariants),
		},
		VRAM: PerfVRAMMetrics{
			TextureCount:        len(st.Textures),
			TextureRGBA8MB:      perfRound4(st.TextureRGBA8Bytes / perfBytesPerMB),
			TextureCompressedMB: perfRound4(st.TextureCompBytes / perfBytesPerMB),
			GeometryMB:          perfRound4(st.GeometryBytes / perfBytesPerMB),
			TotalMB:             perfRound4((st.TextureRGBA8Bytes + st.GeometryBytes) / perfBytesPerMB),
			TotalCompressedMB:   perfRound4((st.TextureCompBytes + st.GeometryBytes) / perfBytesPerMB),
			MaxTextureWidth:     st.MaxTextureWidth,
			MaxTextureHeight:    st.MaxTextureHeight,
		},
		Rigging: PerfRiggingMetrics{
			SkinnedMeshes:    st.SkinnedMeshes,
			UniqueSkeletons:  st.UniqueSkeletons,
			MaxBonesPerRig:   st.MaxBonesPerRig,
			TotalActiveBones: st.TotalActiveBones,
		},
		Lighting: PerfLightingMetrics{
			TotalLights:       st.DirectionalLights + st.PointLights + st.SpotLights,
			DirectionalLights: st.DirectionalLights,
			PointLights:       st.PointLights,
			SpotLights:        st.SpotLights,
		},
	}

	if rep.Geometry.DrawCalls > 0 {
		rep.Materials.BlendDrawCallPct = perfRound2(float64(rep.Materials.BlendPrimitives) * 100.0 / float64(rep.Geometry.DrawCalls))
	}

	rep.TopOffenders = perfRankOffenders(st.NodeOffenders, topN)
	rep.Checks, rep.Status = perfEvaluateBudget(rep)
	rep.Passed = rep.Status != PerfStatusFail
	rep.Recommendations = perfBuildRecommendations(rep, st.NodeOffenders, st.Textures)
	return rep, nil
}

// --- Scene (.scene.yaml) profiler ---

type perfGLBAssetAgg struct {
	relPath   string
	absPath   string
	instances int
	stats     *perfGLBStats
}

func perfCollectGLBObjects(doc *sceneformat.SceneDoc, dir string) (map[string]string, int) {
	modelObjects := make(map[string]string)
	totalObjects := 0
	var walk func(objs []sceneformat.ObjectDoc, parentVisible bool)
	walk = func(objs []sceneformat.ObjectDoc, parentVisible bool) {
		for i := range objs {
			obj := &objs[i]
			vis := parentVisible && obj.IsVisible()
			if vis {
				totalObjects++
				if obj.Model != "" &&
					strings.ToLower(filepath.Ext(obj.Model)) == ".glb" &&
					obj.ModelNode == "" &&
					obj.ModelMesh == "" &&
					obj.Array == nil {
					absPath := filepath.Clean(filepath.Join(dir, filepath.FromSlash(obj.Model)))
					if _, err := os.Stat(absPath); err == nil {
						modelObjects[obj.ID] = obj.Model
					}
				}
			}
			if len(obj.Children) > 0 {
				walk(obj.Children, vis)
			}
		}
	}
	if doc != nil {
		for i := range doc.Layers {
			layer := &doc.Layers[i]
			if layer.Visible != nil && !*layer.Visible {
				continue
			}
			walk(layer.Objects, true)
		}
	}
	return modelObjects, totalObjects
}

func perfProfileSceneFile(path string, budget PerfBudget, topN int) (PerfReport, error) {
	sc, _, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{SkipAutoLightmaps: true})
	if err != nil && (sc == nil || (sc.Doc == nil && sc.Built == nil)) {
		return PerfReport{}, fmt.Errorf("perf %s: %w", path, err)
	}

	glbObjects, docObjectCount := perfCollectGLBObjects(sc.Doc, sc.Dir)

	// Aggregate GLB model instances by canonical file path so geometry and texture VRAM are deduplicated.
	assetByAbs := make(map[string]*perfGLBAssetAgg)
	var assetOrder []string

	// Sort object IDs for deterministic asset ordering.
	objIDs := make([]string, 0, len(glbObjects))
	for id := range glbObjects {
		objIDs = append(objIDs, id)
	}
	sort.Strings(objIDs)

	for _, id := range objIDs {
		rel := glbObjects[id]
		abs := filepath.Clean(filepath.Join(sc.Dir, filepath.FromSlash(rel)))
		agg, ok := assetByAbs[abs]
		if !ok {
			data, rerr := os.ReadFile(abs)
			if rerr != nil {
				return PerfReport{}, fmt.Errorf("perf %s: read model %q: %w", path, rel, rerr)
			}
			st, perr := perfParseGLB(data, rel)
			if perr != nil {
				return PerfReport{}, fmt.Errorf("perf %s: parse model %q: %w", path, rel, perr)
			}
			agg = &perfGLBAssetAgg{
				relPath: rel,
				absPath: abs,
				stats:   st,
			}
			assetByAbs[abs] = agg
			assetOrder = append(assetOrder, abs)
		}
		agg.instances++
	}
	sort.Strings(assetOrder)

	rep := PerfReport{
		Input:     path,
		InputKind: "scene",
		Target:    budget.Target,
		Budget:    budget,
	}

	shaderVariants := make(map[string]struct{})
	var (
		texRGBA8Bytes float64
		texCompBytes  float64
		geomBytes     float64
		allTextures   []perfTextureInfo
		offenders     []PerfOffender
	)

	// 1. Fold deduplicated GLB assets.
	for _, abs := range assetOrder {
		agg := assetByAbs[abs]
		st := agg.stats
		n := agg.instances

		rep.Scene.UniqueAssets++
		rep.Scene.InstancedObjects += n

		// Unique metrics counted once per unique GLB asset.
		rep.Geometry.UniqueTriangles += st.UniqueTriangles
		rep.Geometry.UniqueVertices += st.UniqueVertices
		rep.Geometry.Meshes += st.Meshes
		rep.Geometry.Primitives += st.Primitives
		rep.Materials.UniqueMaterials += st.UniqueMaterials
		rep.Rigging.UniqueSkeletons += st.UniqueSkeletons

		// Instanced metrics multiplied by placement count.
		rep.Geometry.TotalTriangles += st.InstancedTriangles * n
		rep.Geometry.TotalVertices += st.InstancedVertices * n
		rep.Geometry.DrawCalls += st.DrawCalls * n
		rep.Geometry.InstancedDrawCalls += st.InstancedDrawCalls

		rep.Materials.OpaquePrimitives += st.OpaquePrimitives * n
		rep.Materials.BlendPrimitives += st.BlendPrimitives * n
		rep.Materials.MaskPrimitives += st.MaskPrimitives * n
		rep.Materials.DoubleSidedPrimitives += st.DoubleSidedPrimitives * n
		for k := range st.ShaderVariants {
			shaderVariants[k] = struct{}{}
		}

		// Deduplicated VRAM per unique GLB asset.
		geomBytes += st.GeometryBytes
		texRGBA8Bytes += st.TextureRGBA8Bytes
		texCompBytes += st.TextureCompBytes
		rep.VRAM.TextureCount += len(st.Textures)
		allTextures = append(allTextures, st.Textures...)
		if st.MaxTextureWidth > rep.VRAM.MaxTextureWidth {
			rep.VRAM.MaxTextureWidth = st.MaxTextureWidth
		}
		if st.MaxTextureHeight > rep.VRAM.MaxTextureHeight {
			rep.VRAM.MaxTextureHeight = st.MaxTextureHeight
		}

		// Rigging metrics.
		rep.Rigging.SkinnedMeshes += st.SkinnedMeshes * n
		rep.Rigging.TotalActiveBones += st.TotalActiveBones * n
		if st.MaxBonesPerRig > rep.Rigging.MaxBonesPerRig {
			rep.Rigging.MaxBonesPerRig = st.MaxBonesPerRig
		}

		offenders = append(offenders, PerfOffender{
			Name:           filepath.Base(agg.relPath),
			Asset:          agg.relPath,
			Instances:      n,
			Triangles:      st.InstancedTriangles * n,
			DrawCalls:      st.DrawCalls * n,
			TextureVRAMMB:  perfRound4(st.TextureRGBA8Bytes / perfBytesPerMB),
			GeometryVRAMMB: perfRound4(st.GeometryBytes / perfBytesPerMB),
		})
	}

	// 2. Fold non-GLB drawables (primitives, CSG, .obj/.stl, arrayed models, etc.) from sc.Built.
	if sc.Built != nil {
		seenMeshIDs := make(map[uint32]struct{})
		seenMatIDs := make(map[uint32]struct{})
		seenTextures := make(map[*scenemodel.Texture]struct{})
		seenSkins := make(map[*scenemodel.Skin]struct{})
		seenInstKeys := make(map[string]struct{})

		type objAgg struct {
			name      string
			tris      int
			draws     int
			geomBytes float64
			texBytes  float64
		}
		objAggs := make(map[string]*objAgg)
		var objAggOrder []string

		for _, d := range sc.Built.Drawables {
			if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			if _, handled := glbObjects[d.Object]; handled {
				continue
			}
			oa, ok := objAggs[d.Object]
			if !ok {
				oa = &objAgg{name: d.Object}
				objAggs[d.Object] = oa
				objAggOrder = append(objAggOrder, d.Object)
			}

			skinned := d.Skin != nil
			if skinned {
				bones := len(d.Skin.Joints)
				rep.Rigging.SkinnedMeshes++
				rep.Rigging.TotalActiveBones += bones
				if bones > rep.Rigging.MaxBonesPerRig {
					rep.Rigging.MaxBonesPerRig = bones
				}
				if _, seen := seenSkins[d.Skin]; !seen {
					seenSkins[d.Skin] = struct{}{}
					rep.Rigging.UniqueSkeletons++
				}
			}

			objSeenTex := make(map[*scenemodel.Texture]struct{})
			for pi := range d.Parts {
				p := &d.Parts[pi]
				verts := len(p.Mesh.Positions)
				tris := len(p.Mesh.Indices) / 3
				if len(p.Mesh.Indices) == 0 {
					tris = verts / 3
				}
				rep.Geometry.TotalTriangles += tris
				rep.Geometry.TotalVertices += verts
				rep.Geometry.DrawCalls++
				oa.tris += tris
				oa.draws++

				partGeom := perfMeshBufferBytes(p.Mesh)
				if _, seen := seenMeshIDs[p.MeshID]; !seen {
					seenMeshIDs[p.MeshID] = struct{}{}
					rep.Geometry.UniqueTriangles += tris
					rep.Geometry.UniqueVertices += verts
					rep.Geometry.Meshes++
					rep.Geometry.Primitives++
					geomBytes += partGeom
					oa.geomBytes += partGeom
				}

				if _, seen := seenMatIDs[p.MaterialID]; !seen {
					seenMatIDs[p.MaterialID] = struct{}{}
					rep.Materials.UniqueMaterials++
				}

				switch p.Material.AlphaMode {
				case render3d.AlphaBlend:
					rep.Materials.BlendPrimitives++
				case render3d.AlphaMask:
					rep.Materials.MaskPrimitives++
				default:
					rep.Materials.OpaquePrimitives++
				}
				if p.Material.DoubleSided {
					rep.Materials.DoubleSidedPrimitives++
				}

				hasVCol := len(p.VertexColors) > 0 || p.Material.VertexColors
				shaderVariants[perfShaderVariantKeyMat(p.Material, skinned, hasVCol)] = struct{}{}

				instKey := fmt.Sprintf("mesh%d:mat%d:sk%t", p.MeshID, p.MaterialID, skinned)
				if _, seen := seenInstKeys[instKey]; !seen {
					seenInstKeys[instKey] = struct{}{}
					rep.Geometry.InstancedDrawCalls++
				}

				for _, tex := range perfMaterialTextures(p.Material) {
					if tex == nil {
						continue
					}
					w, h := perfSceneTextureSize(tex)
					if w <= 0 || h <= 0 {
						continue
					}
					rgba := float64(w) * float64(h) * 4.0 * perfMipmapFactor
					comp := float64(w) * float64(h) * 1.0 * perfMipmapFactor
					if _, seenObj := objSeenTex[tex]; !seenObj {
						objSeenTex[tex] = struct{}{}
						oa.texBytes += rgba
					}
					if _, seen := seenTextures[tex]; !seen {
						seenTextures[tex] = struct{}{}
						texRGBA8Bytes += rgba
						texCompBytes += comp
						rep.VRAM.TextureCount++
						name := scenecore1.TextureName(tex)
						if name == "" {
							name = d.Object
						}
						allTextures = append(allTextures, perfTextureInfo{
							Name:       name,
							Width:      w,
							Height:     h,
							RGBA8Bytes: rgba,
							CompBytes:  comp,
						})
						if w > rep.VRAM.MaxTextureWidth {
							rep.VRAM.MaxTextureWidth = w
						}
						if h > rep.VRAM.MaxTextureHeight {
							rep.VRAM.MaxTextureHeight = h
						}
					}
				}
			}
		}

		sort.Strings(objAggOrder)
		for _, id := range objAggOrder {
			oa := objAggs[id]
			rep.Scene.UniqueAssets++
			rep.Scene.InstancedObjects++
			offenders = append(offenders, PerfOffender{
				Name:           oa.name,
				Instances:      1,
				Triangles:      oa.tris,
				DrawCalls:      oa.draws,
				TextureVRAMMB:  perfRound4(oa.texBytes / perfBytesPerMB),
				GeometryVRAMMB: perfRound4(oa.geomBytes / perfBytesPerMB),
			})
		}

		// 3. Lights & cameras from built scene.
		for _, l := range sc.Built.Lights {
			if l == nil {
				continue
			}
			rep.Lighting.TotalLights++
			switch l.Doc.Kind {
			case sceneformat.LightDirectional:
				rep.Lighting.DirectionalLights++
			case sceneformat.LightPoint:
				rep.Lighting.PointLights++
			case sceneformat.LightSpot:
				rep.Lighting.SpotLights++
			case sceneformat.LightArea:
				rep.Lighting.AreaLights++
			}
			if l.Doc.Shadows {
				rep.Lighting.ShadowCastingLights++
			}
		}
		rep.Scene.Cameras = len(sc.Built.Cameras)
	}

	rep.Scene.Objects = docObjectCount
	rep.Materials.ShaderVariants = len(shaderVariants)
	if rep.Geometry.DrawCalls > 0 {
		rep.Materials.BlendDrawCallPct = perfRound2(float64(rep.Materials.BlendPrimitives) * 100.0 / float64(rep.Geometry.DrawCalls))
	}

	rep.VRAM.TextureRGBA8MB = perfRound4(texRGBA8Bytes / perfBytesPerMB)
	rep.VRAM.TextureCompressedMB = perfRound4(texCompBytes / perfBytesPerMB)
	rep.VRAM.GeometryMB = perfRound4(geomBytes / perfBytesPerMB)
	rep.VRAM.TotalMB = perfRound4((texRGBA8Bytes + geomBytes) / perfBytesPerMB)
	rep.VRAM.TotalCompressedMB = perfRound4((texCompBytes + geomBytes) / perfBytesPerMB)

	rep.TopOffenders = perfRankOffenders(offenders, topN)
	rep.Checks, rep.Status = perfEvaluateBudget(rep)
	rep.Passed = rep.Status != PerfStatusFail
	rep.Recommendations = perfBuildRecommendations(rep, offenders, allTextures)
	return rep, nil
}

func perfMeshBufferBytes(m render3d.Mesh) float64 {
	var b int
	b += len(m.Positions) * 12
	b += len(m.Normals) * 12
	b += len(m.UVs) * 8
	b += len(m.Tangents) * 16
	b += len(m.Colors) * 4
	b += len(m.LinearColors) * 16
	b += len(m.Indices) * 4
	return float64(b)
}

func perfMaterialTextures(m scenemodel.Material) []*scenemodel.Texture {
	return []*scenemodel.Texture{
		m.BaseColorTexture,
		m.MetallicRoughnessTexture,
		m.RoughnessTexture,
		m.NormalTexture,
		m.OcclusionTexture,
		m.EmissiveTexture,
		m.TransmissionTexture,
		m.HeightTexture,
		m.SheenColorTexture,
		m.SheenRoughnessTexture,
		m.SubsurfaceTexture,
		m.SubsurfaceColorTexture,
		m.ThicknessTexture,
	}
}

func perfSceneTextureSize(tex *scenemodel.Texture) (int, int) {
	if tex.Image != nil {
		b := tex.Image.Bounds()
		return b.Dx(), b.Dy()
	}
	return 0, 0
}

// --- Budget evaluation, ranking, and recommendations ---

func perfEvaluateBudget(rep PerfReport) ([]PerfBudgetCheck, PerfStatus) {
	b := rep.Budget
	checks := []PerfBudgetCheck{
		perfCheckMetric("triangles", float64(rep.Geometry.TotalTriangles), float64(b.MaxTriangles), "tris"),
		perfCheckMetric("draw_calls", float64(rep.Geometry.DrawCalls), float64(b.MaxDrawCalls), "draws"),
		perfCheckMetric("vram_mb", rep.VRAM.TotalMB, b.MaxVRAMMB, "MB"),
		perfCheckMetric("max_bones", float64(rep.Rigging.MaxBonesPerRig), float64(b.MaxBonesPerRig), "bones"),
		perfCheckMetric("shadow_lights", float64(rep.Lighting.ShadowCastingLights), float64(b.MaxShadowLights), "lights"),
		perfCheckMetric("blend_draw_calls", rep.Materials.BlendDrawCallPct, b.MaxBlendDrawCallPct, "%"),
	}

	overall := PerfStatusOK
	for _, c := range checks {
		if c.Status == PerfStatusFail {
			overall = PerfStatusFail
		} else if c.Status == PerfStatusWarn && overall != PerfStatusFail {
			overall = PerfStatusWarn
		}
	}
	return checks, overall
}

func perfCheckMetric(metric string, val, limit float64, unit string) PerfBudgetCheck {
	var util float64
	if limit > 0 {
		util = perfRound2(val * 100.0 / limit)
	}
	status := PerfStatusOK
	msg := fmt.Sprintf("%s within budget (%.1f%%)", metric, util)
	if limit > 0 && val > limit {
		status = PerfStatusFail
		msg = fmt.Sprintf("%s exceeds budget: %s > %s %s (%.1f%%)", metric, perfFmtNum(val), perfFmtNum(limit), unit, util)
	} else if limit > 0 && util >= perfWarnThreshold {
		status = PerfStatusWarn
		msg = fmt.Sprintf("%s nearing budget limit: %s / %s %s (%.1f%%)", metric, perfFmtNum(val), perfFmtNum(limit), unit, util)
	}
	return PerfBudgetCheck{
		Metric:         metric,
		Status:         status,
		Value:          perfRound4(val),
		Budget:         perfRound4(limit),
		Unit:           unit,
		UtilizationPct: util,
		Message:        msg,
	}
}

func perfRankOffenders(items []PerfOffender, topN int) PerfTopOffenders {
	rank := func(less func(a, b PerfOffender) bool, nonzero func(a PerfOffender) bool) []PerfOffender {
		var filtered []PerfOffender
		for _, it := range items {
			if nonzero(it) {
				filtered = append(filtered, it)
			}
		}
		sort.Slice(filtered, func(i, j int) bool {
			if less(filtered[i], filtered[j]) {
				return true
			}
			if less(filtered[j], filtered[i]) {
				return false
			}
			if filtered[i].Name != filtered[j].Name {
				return filtered[i].Name < filtered[j].Name
			}
			return filtered[i].Asset < filtered[j].Asset
		})
		if len(filtered) > topN {
			filtered = filtered[:topN]
		}
		if filtered == nil {
			filtered = []PerfOffender{}
		}
		return filtered
	}

	return PerfTopOffenders{
		ByTriangles: rank(
			func(a, b PerfOffender) bool { return a.Triangles > b.Triangles },
			func(a PerfOffender) bool { return a.Triangles > 0 },
		),
		ByDrawCalls: rank(
			func(a, b PerfOffender) bool { return a.DrawCalls > b.DrawCalls },
			func(a PerfOffender) bool { return a.DrawCalls > 0 },
		),
		ByTextureVRAM: rank(
			func(a, b PerfOffender) bool { return a.TextureVRAMMB > b.TextureVRAMMB },
			func(a PerfOffender) bool { return a.TextureVRAMMB > 0 },
		),
	}
}

func perfBuildRecommendations(rep PerfReport, offenders []PerfOffender, textures []perfTextureInfo) []string {
	var recs []string

	// 1. GPU instancing opportunity for repeated assets.
	var repeated []PerfOffender
	for _, o := range offenders {
		if o.Instances > 1 && o.DrawCalls > 1 {
			repeated = append(repeated, o)
		}
	}
	sort.Slice(repeated, func(i, j int) bool {
		if repeated[i].DrawCalls != repeated[j].DrawCalls {
			return repeated[i].DrawCalls > repeated[j].DrawCalls
		}
		return repeated[i].Name < repeated[j].Name
	})
	for i, o := range repeated {
		if i >= 3 {
			break
		}
		perInst := o.DrawCalls / o.Instances
		saved := o.DrawCalls - perInst
		if saved > 0 {
			label := o.Asset
			if label == "" {
				label = o.Name
			}
			recs = append(recs, fmt.Sprintf("Enable GPU instancing for repeated asset %q (%d instances, saves %d draw calls)", label, o.Instances, saved))
		}
	}

	// 2. Triangle budget exceeded.
	if rep.Geometry.TotalTriangles > rep.Budget.MaxTriangles {
		topName := ""
		if len(rep.TopOffenders.ByTriangles) > 0 {
			topName = rep.TopOffenders.ByTriangles[0].Name
		}
		if topName != "" {
			recs = append(recs, fmt.Sprintf("Reduce triangle count (%d vs %d budget) using LODs or mesh decimation starting with %q", rep.Geometry.TotalTriangles, rep.Budget.MaxTriangles, topName))
		} else {
			recs = append(recs, fmt.Sprintf("Reduce triangle count (%d vs %d budget) using LODs or mesh decimation", rep.Geometry.TotalTriangles, rep.Budget.MaxTriangles))
		}
	}

	// 3. Draw call budget exceeded.
	if rep.Geometry.DrawCalls > rep.Budget.MaxDrawCalls {
		recs = append(recs, fmt.Sprintf("Reduce draw calls (%d vs %d budget) by merging static meshes sharing materials or packing texture atlases", rep.Geometry.DrawCalls, rep.Budget.MaxDrawCalls))
	}

	// 4. Transparent overdraw risk.
	if rep.Materials.BlendPrimitives > 0 && rep.Materials.BlendDrawCallPct > rep.Budget.MaxBlendDrawCallPct {
		recs = append(recs, fmt.Sprintf("Reduce transparent overdraw: %d/%d draw calls (%.1f%%) use alpha BLEND (budget %.0f%%); prefer OPAQUE or alpha MASK where possible",
			rep.Materials.BlendPrimitives, rep.Geometry.DrawCalls, rep.Materials.BlendDrawCallPct, rep.Budget.MaxBlendDrawCallPct))
	}

	// 5. Oversized textures.
	maxDim := rep.Budget.MaxTextureDimension
	if maxDim > 0 {
		var oversized []perfTextureInfo
		for _, t := range textures {
			if t.Width > maxDim || t.Height > maxDim {
				oversized = append(oversized, t)
			}
		}
		sort.Slice(oversized, func(i, j int) bool {
			if oversized[i].RGBA8Bytes != oversized[j].RGBA8Bytes {
				return oversized[i].RGBA8Bytes > oversized[j].RGBA8Bytes
			}
			return oversized[i].Name < oversized[j].Name
		})
		for i, t := range oversized {
			if i >= 3 {
				break
			}
			recs = append(recs, fmt.Sprintf("Downscale oversized texture %q (%dx%d, %.2f MB RGBA8) to %dpx or smaller",
				t.Name, t.Width, t.Height, t.RGBA8Bytes/perfBytesPerMB, maxDim))
		}
	}

	// 6. Texture compression savings when VRAM budget is tight or exceeded.
	if rep.VRAM.TextureRGBA8MB > 0 && (rep.VRAM.TotalMB > rep.Budget.MaxVRAMMB || rep.VRAM.TotalMB >= rep.Budget.MaxVRAMMB*0.8) {
		recs = append(recs, fmt.Sprintf("Compress textures with BC7/ASTC (KTX2) to cut texture VRAM from %.2f MB to ~%.2f MB",
			rep.VRAM.TextureRGBA8MB, rep.VRAM.TextureCompressedMB))
	}

	// 7. Bone count budget exceeded.
	if rep.Rigging.MaxBonesPerRig > rep.Budget.MaxBonesPerRig {
		recs = append(recs, fmt.Sprintf("Reduce skeleton bone count (%d vs %d max per rig) by merging helper/twist bones or splitting skinned meshes",
			rep.Rigging.MaxBonesPerRig, rep.Budget.MaxBonesPerRig))
	}

	// 8. Shadow-casting lights exceeded.
	if rep.Lighting.ShadowCastingLights > rep.Budget.MaxShadowLights {
		recs = append(recs, fmt.Sprintf("Reduce real-time shadow-casting lights (%d vs %d budget) by baking static lighting into lightmaps",
			rep.Lighting.ShadowCastingLights, rep.Budget.MaxShadowLights))
	}

	// 9. Double-sided primitives notice when significant.
	if rep.Materials.DoubleSidedPrimitives > 0 && rep.Geometry.DrawCalls > 0 &&
		float64(rep.Materials.DoubleSidedPrimitives)/float64(rep.Geometry.DrawCalls) > 0.25 {
		recs = append(recs, fmt.Sprintf("Disable double-sided rendering on solid geometry (%d/%d primitives disable backface culling)",
			rep.Materials.DoubleSidedPrimitives, rep.Geometry.DrawCalls))
	}

	if recs == nil {
		recs = []string{}
	}
	return recs
}

func perfRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func perfRound2(v float64) float64 {
	return math.Round(v*100) / 100
}

func perfFmtNum(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}
