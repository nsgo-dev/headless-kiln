package scene

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// DefaultMaterialMergeTolerance is the default per-channel PBR tolerance used when
// deduplicating near-identical material slots in MergeMaterials and ListMaterials.
const DefaultMaterialMergeTolerance = 0.01

// MaterialSlotInfo describes one material slot found in a scene or GLB model.
type MaterialSlotInfo struct {
	Index             int      `json:"index"`
	MaterialID        uint32   `json:"materialId,omitempty"`
	Name              string   `json:"name"`
	BaseColor         string   `json:"baseColor"`
	Roughness         float32  `json:"roughness"`
	Metallic          float32  `json:"metallic"`
	Emissive          string   `json:"emissive"`
	EmissiveIntensity float32  `json:"emissiveIntensity,omitempty"`
	AlphaMode         string   `json:"alphaMode"`
	AlphaCutoff       float32  `json:"alphaCutoff,omitempty"`
	DoubleSided       bool     `json:"doubleSided"`
	Textures          []string `json:"textures,omitempty"`
	Triangles         int      `json:"triangles"`
	Parts             int      `json:"parts"`
	Unused            bool     `json:"unused,omitempty"`
}

// MaterialListReport summarizes every material slot and draw-call audit warning in a model.
type MaterialListReport struct {
	Slots          []MaterialSlotInfo `json:"slots"`
	MaterialCount  int                `json:"materialCount"`
	ActiveCount    int                `json:"activeCount"`
	UnusedCount    int                `json:"unusedCount"`
	DuplicateCount int                `json:"duplicateCount"`
	DrawCalls      int                `json:"drawCalls"`
	Triangles      int                `json:"triangles"`
	Warnings       []string           `json:"warnings,omitempty"`
}

// MaterialMergeOptions controls MergeMaterials.
type MaterialMergeOptions struct {
	// Tolerance is the maximum per-channel difference for scalar and color PBR
	// parameters to be considered identical. Zero requires exact equality.
	Tolerance float64
	// JoinParts concatenates compatible static rigid parts that share a material
	// into one primitive per material to reduce draw calls.
	JoinParts bool
}

// MaterialMergeGroup records one canonical material and the duplicate slots merged into it.
type MaterialMergeGroup struct {
	Kept   string   `json:"kept"`
	Merged []string `json:"merged"`
}

// MaterialMergeReport summarizes before/after material and draw-call counts from MergeMaterials.
type MaterialMergeReport struct {
	MaterialsBefore int                  `json:"materialsBefore"`
	MaterialsAfter  int                  `json:"materialsAfter"`
	UnusedRemoved   int                  `json:"unusedRemoved"`
	DrawCallsBefore int                  `json:"drawCallsBefore"`
	DrawCallsAfter  int                  `json:"drawCallsAfter"`
	MergedGroups    []MaterialMergeGroup `json:"mergedGroups,omitempty"`
}

// MaterialEditOptions specifies non-destructive PBR overrides for EditMaterials.
type MaterialEditOptions struct {
	Match             string
	BaseColor         *[3]float64
	BaseAlpha         *float64
	Roughness         *float64
	Metallic          *float64
	Emissive          *[3]float64
	EmissiveIntensity *float64
	DoubleSided       *bool
	AlphaMode         *render3d.AlphaMode
	Rename            string
	BaseColorTex      *scenemodel.Texture
	NormalTex         *scenemodel.Texture
	ORMTex            *scenemodel.Texture
}

// MaterialEditReport records which material slots and parts EditMaterials updated.
type MaterialEditReport struct {
	MatchedSlots  []string `json:"matchedSlots"`
	ModifiedParts int      `json:"modifiedParts"`
}

// MaterialAssignOptions specifies the target part glob and material source for AssignMaterial.
type MaterialAssignOptions struct {
	PartPattern  string
	SlotName     string
	Material     *scenemodel.Material
	MaterialName string
}

// MaterialAssignReport records which parts AssignMaterial updated.
type MaterialAssignReport struct {
	AssignedMaterial string   `json:"assignedMaterial"`
	MatchedParts     []string `json:"matchedParts"`
	ModifiedParts    int      `json:"modifiedParts"`
}

// ParseHexColorRGBA parses #rgb, #rgba, #rrggbb or #rrggbbaa (with optional leading #)
// into sRGB color channels in [0, 1] and linear alpha in [0, 1].
func ParseHexColorRGBA(s string) (r, g, b, a float64, hasAlpha bool, err error) {
	raw := strings.TrimSpace(s)
	hexStr := strings.TrimPrefix(raw, "#")
	switch len(hexStr) {
	case 3:
		hexStr = string([]byte{hexStr[0], hexStr[0], hexStr[1], hexStr[1], hexStr[2], hexStr[2]})
	case 4:
		hasAlpha = true
		hexStr = string([]byte{hexStr[0], hexStr[0], hexStr[1], hexStr[1], hexStr[2], hexStr[2], hexStr[3], hexStr[3]})
	case 6:
	case 8:
		hasAlpha = true
	default:
		return 0, 0, 0, 0, false, fmt.Errorf("invalid hex color %q (want #rrggbb or #rrggbbaa)", s)
	}
	v, perr := strconv.ParseUint(hexStr, 16, 32)
	if perr != nil {
		return 0, 0, 0, 0, false, fmt.Errorf("invalid hex color %q: %w", s, perr)
	}
	if hasAlpha {
		r = float64((v>>24)&0xff) / 255.0
		g = float64((v>>16)&0xff) / 255.0
		b = float64((v>>8)&0xff) / 255.0
		a = float64(v&0xff) / 255.0
	} else {
		r = float64((v>>16)&0xff) / 255.0
		g = float64((v>>8)&0xff) / 255.0
		b = float64(v&0xff) / 255.0
		a = 1.0
	}
	return r, g, b, a, hasAlpha, nil
}

// ParseAlphaMode parses "opaque", "mask" or "blend".
func ParseAlphaMode(s string) (render3d.AlphaMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "opaque":
		return render3d.AlphaOpaque, nil
	case "mask":
		return render3d.AlphaMask, nil
	case "blend":
		return render3d.AlphaBlend, nil
	default:
		return render3d.AlphaOpaque, fmt.Errorf("alpha mode must be opaque, mask or blend, got %q", s)
	}
}

// LoadTextureFile decodes a PNG or JPEG image file into a scenemodel.Texture with
// linear-mipmap repeat sampling for GLB embedding.
func LoadTextureFile(texPath string) (*scenemodel.Texture, error) {
	f, err := os.Open(texPath)
	if err != nil {
		return nil, fmt.Errorf("open texture %q: %w", texPath, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode texture %q: %w", texPath, err)
	}
	return &scenemodel.Texture{
		Name:    filepath.Base(texPath),
		Image:   img,
		Mipmaps: true,
		Sampler: defaultRepeatSampler(),
	}, nil
}

func defaultRepeatSampler() render3d.SamplerOptions {
	return render3d.SamplerOptions{
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressRepeat,
		AddressV:     gpu.AddressRepeat,
	}
}

// LoadMaterialFile loads a standalone *.material.yaml file and its referenced textures
// by building a minimal single-object scene through NSGo Game's material loader.
func LoadMaterialFile(matPath string) (scenemodel.Material, string, []diag.Diagnostic, error) {
	absMat, err := filepath.Abs(matPath)
	if err != nil {
		return scenemodel.Material{}, "", nil, err
	}
	if _, err := os.Stat(absMat); err != nil {
		return scenemodel.Material{}, "", nil, err
	}
	matDir := filepath.Dir(absMat)
	baseDir := matDir
	if strings.EqualFold(filepath.Base(matDir), "materials") {
		baseDir = filepath.Dir(matDir)
	}
	relMat, err := filepath.Rel(baseDir, absMat)
	if err != nil || strings.HasPrefix(relMat, "..") {
		baseDir = matDir
		relMat = filepath.Base(absMat)
	}
	relMat = filepath.ToSlash(relMat)

	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(matPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".material")
	if stem == "" {
		stem = "material"
	}

	stageYAML := fmt.Sprintf(`version: 4
name: MaterialAssign
layers:
  - name: main
    objects:
      - id: specimen
        mesh: box
        material: %q
`, relMat)
	logicalPath := filepath.Join(baseDir, "_kiln_material_assign.scene.yaml")
	sc, ds, err := LoadBytes(logicalPath, []byte(stageYAML), LoadOptions{FS: os.DirFS(baseDir)})
	if err != nil && sc == nil {
		return scenemodel.Material{}, "", ds, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 || len(sc.Built.Drawables[0].Parts) == 0 {
		if err == nil {
			err = fmt.Errorf("failed to load material file %q", matPath)
		}
		return scenemodel.Material{}, "", ds, err
	}
	mat := sc.Built.Drawables[0].Parts[0].Material
	mat.Name = stem
	return mat, stem, ds, nil
}

type gltfMatRef struct {
	modelKey string
	matIndex int
	name     string
}

// resolveGLTFMaterials inspects b.Models to map every built part to its source glTF material
// name and collects which glTF material indices are referenced by at least one part.
func resolveGLTFMaterials(b *scenemodel.Built) (partNames map[*scenemodel.Part]string, usedGLTF map[string]map[int]bool) {
	partNames = map[*scenemodel.Part]string{}
	usedGLTF = map[string]map[int]bool{}
	walkGLTFPartMaterials(b, func(modelKey string) {
		usedGLTF[modelKey] = map[int]bool{}
	}, func(modelKey string, p *scenemodel.Part, mi int, mat *gltf.Material) {
		usedGLTF[modelKey][mi] = true
		name := mat.Name
		if name == "" {
			name = fmt.Sprintf("material_%d", mi)
		}
		partNames[p] = name
	})
	return partNames, usedGLTF
}

// walkGLTFPartMaterials calls part for every built part drawn from a glTF primitive with its source material, after model for the model it comes from, in model key order.
func walkGLTFPartMaterials(b *scenemodel.Built, model func(modelKey string), part func(modelKey string, p *scenemodel.Part, mi int, mat *gltf.Material)) {
	if b == nil || len(b.Models) == 0 {
		return
	}
	byNode := make(map[*scene3d.Node]*scenemodel.Drawable, len(b.Drawables))
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			byNode[d.Node] = d
		}
	}
	modelKeys := make([]string, 0, len(b.Models))
	for k := range b.Models {
		modelKeys = append(modelKeys, k)
	}
	sort.Strings(modelKeys)
	for _, mk := range modelKeys {
		m := b.Models[mk]
		if m == nil || m.Doc == nil {
			continue
		}
		model(mk)
		for ni, n := range m.Nodes {
			if n == nil || ni >= len(m.Doc.Nodes) {
				continue
			}
			d := byNode[n]
			if d == nil {
				continue
			}
			meshIdx := m.Doc.Nodes[ni].Mesh
			if meshIdx < 0 || meshIdx >= len(m.Doc.Meshes) {
				continue
			}
			var mats []int
			for _, prim := range m.Doc.Meshes[meshIdx].Primitives {
				if prim.Mode == gltf.ModeTriangles || prim.Mode == gltf.ModeTriangleStrip || prim.Mode == gltf.ModeTriangleFan {
					mats = append(mats, prim.Material)
				}
			}
			if len(mats) != len(d.Parts) {
				continue
			}
			for pi, mi := range mats {
				if mi < 0 || mi >= len(m.Doc.Materials) {
					continue
				}
				part(mk, &d.Parts[pi], mi, &m.Doc.Materials[mi])
			}
		}
	}
}

// hydrateMaterialNames ensures every part in b has a non-empty Material.Name resolved
// from its existing Material.Name, its source glTF material name, or material_<MaterialID>.
func hydrateMaterialNames(b *scenemodel.Built) map[string]map[int]bool {
	partNames, usedGLTF := resolveGLTFMaterials(b)
	if b == nil {
		return usedGLTF
	}
	idNames := map[uint32]string{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Material.Name != "" {
				if _, ok := idNames[p.MaterialID]; !ok {
					idNames[p.MaterialID] = p.Material.Name
				}
				continue
			}
			if n := partNames[p]; n != "" {
				p.Material.Name = n
				if _, ok := idNames[p.MaterialID]; !ok {
					idNames[p.MaterialID] = n
				}
			}
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Material.Name == "" {
				if n := idNames[p.MaterialID]; n != "" {
					p.Material.Name = n
				} else {
					p.Material.Name = fmt.Sprintf("material_%d", p.MaterialID)
				}
			}
		}
	}
	return usedGLTF
}

func formatLinearRGBAHex(c math3d.Vec4) string {
	r := linearToSRGBByte(float64(c.X))
	g := linearToSRGBByte(float64(c.Y))
	b := linearToSRGBByte(float64(c.Z))
	a := clampUnit8(float64(c.W))
	if a < 255 {
		return fmt.Sprintf("#%02x%02x%02x%02x", r, g, b, a)
	}
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

func formatLinearEmissive(e math3d.Vec3) (string, float32) {
	peak := max(e.X, max(e.Y, e.Z))
	if peak <= 0 {
		return "#000000", 0
	}
	if peak > 1 {
		r := linearToSRGBByte(float64(e.X / peak))
		g := linearToSRGBByte(float64(e.Y / peak))
		b := linearToSRGBByte(float64(e.Z / peak))
		return fmt.Sprintf("#%02x%02x%02x", r, g, b), peak
	}
	r := linearToSRGBByte(float64(e.X))
	g := linearToSRGBByte(float64(e.Y))
	b := linearToSRGBByte(float64(e.Z))
	return fmt.Sprintf("#%02x%02x%02x", r, g, b), 1
}

func clampUnit8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255))
}

func alphaModeString(m render3d.AlphaMode) string {
	switch m {
	case render3d.AlphaMask:
		return "mask"
	case render3d.AlphaBlend:
		return "blend"
	default:
		return "opaque"
	}
}

func gltfAlphaModeString(m gltf.AlphaMode) string {
	switch m {
	case gltf.AlphaMask:
		return "mask"
	case gltf.AlphaBlend:
		return "blend"
	default:
		return "opaque"
	}
}

func materialTextureSlots(m scenemodel.Material) []string {
	var slots []string
	if m.BaseColorTexture != nil {
		slots = append(slots, "baseColor")
	}
	if m.NormalTexture != nil {
		slots = append(slots, "normal")
	}
	if m.MetallicRoughnessTexture != nil {
		slots = append(slots, "metallicRoughness")
	}
	if m.RoughnessTexture != nil {
		slots = append(slots, "roughness")
	}
	if m.OcclusionTexture != nil {
		slots = append(slots, "occlusion")
	}
	if m.EmissiveTexture != nil {
		slots = append(slots, "emissive")
	}
	if m.TransmissionTexture != nil {
		slots = append(slots, "transmission")
	}
	if m.HeightTexture != nil {
		slots = append(slots, "height")
	}
	if m.SheenColorTexture != nil {
		slots = append(slots, "sheenColor")
	}
	if m.SheenRoughnessTexture != nil {
		slots = append(slots, "sheenRoughness")
	}
	if m.SubsurfaceTexture != nil {
		slots = append(slots, "subsurface")
	}
	if m.SubsurfaceColorTexture != nil {
		slots = append(slots, "subsurfaceColor")
	}
	if m.ThicknessTexture != nil {
		slots = append(slots, "thickness")
	}
	return slots
}

func gltfMaterialTextureSlots(gm gltf.Material) []string {
	var slots []string
	if gm.BaseColorTexture != nil {
		slots = append(slots, "baseColor")
	}
	if gm.NormalTexture != nil {
		slots = append(slots, "normal")
	}
	if gm.MetallicRoughnessTexture != nil {
		slots = append(slots, "metallicRoughness")
	}
	if gm.OcclusionTexture != nil {
		slots = append(slots, "occlusion")
	}
	if gm.EmissiveTexture != nil {
		slots = append(slots, "emissive")
	}
	if gm.Transmission != nil && gm.Transmission.Texture != nil {
		slots = append(slots, "transmission")
	}
	if gm.Sheen != nil && gm.Sheen.ColorTexture != nil {
		slots = append(slots, "sheenColor")
	}
	if gm.Sheen != nil && gm.Sheen.RoughnessTexture != nil {
		slots = append(slots, "sheenRoughness")
	}
	if gm.DiffuseTransmission != nil && gm.DiffuseTransmission.Texture != nil {
		slots = append(slots, "subsurface")
	}
	if gm.DiffuseTransmission != nil && gm.DiffuseTransmission.ColorTexture != nil {
		slots = append(slots, "subsurfaceColor")
	}
	if gm.Volume != nil && gm.Volume.ThicknessTexture != nil {
		slots = append(slots, "thickness")
	}
	return slots
}

// ListMaterials audits every material slot in b (including unused glTF materials),
// counts triangles and parts per slot, and warns on unused slots, duplicate materials,
// and draw-call reduction opportunities.
func ListMaterials(b *scenemodel.Built) MaterialListReport {
	var rep MaterialListReport
	if b == nil {
		return rep
	}
	partNames, usedGLTF := resolveGLTFMaterials(b)

	type activeSlot struct {
		id             uint32
		name           string
		mat            scenemodel.Material
		tris           int
		parts          int
		mergeableParts int
	}
	var active []*activeSlot
	byID := map[uint32]*activeSlot{}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tris := len(p.Mesh.Indices) / 3
			rep.DrawCalls++
			rep.Triangles += tris

			slot, ok := byID[p.MaterialID]
			if !ok {
				name := p.Material.Name
				if name == "" {
					name = partNames[p]
				}
				if name == "" {
					name = fmt.Sprintf("material_%d", p.MaterialID)
				}
				slot = &activeSlot{
					id:   p.MaterialID,
					name: name,
					mat:  p.Material,
				}
				byID[p.MaterialID] = slot
				active = append(active, slot)
			}
			slot.tris += tris
			slot.parts++
			if mergeablePart(p) && d.Skin == nil && d.MorphTargetNames() == nil {
				slot.mergeableParts++
			}
		}
	}

	for _, s := range active {
		emHex, emInt := formatLinearEmissive(s.mat.Emissive)
		info := MaterialSlotInfo{
			Index:             len(rep.Slots),
			MaterialID:        s.id,
			Name:              s.name,
			BaseColor:         formatLinearRGBAHex(s.mat.BaseColor),
			Roughness:         s.mat.Roughness,
			Metallic:          s.mat.Metallic,
			Emissive:          emHex,
			EmissiveIntensity: emInt,
			AlphaMode:         alphaModeString(s.mat.AlphaMode),
			DoubleSided:       s.mat.DoubleSided,
			Textures:          materialTextureSlots(s.mat),
			Triangles:         s.tris,
			Parts:             s.parts,
		}
		if s.mat.AlphaMode == render3d.AlphaMask {
			info.AlphaCutoff = s.mat.AlphaCutoff
		}
		rep.Slots = append(rep.Slots, info)
	}
	rep.ActiveCount = len(active)

	// Detect unused glTF materials in b.Models.
	modelKeys := make([]string, 0, len(b.Models))
	for k := range b.Models {
		modelKeys = append(modelKeys, k)
	}
	sort.Strings(modelKeys)
	for _, mk := range modelKeys {
		m := b.Models[mk]
		if m == nil || m.Doc == nil {
			continue
		}
		used := usedGLTF[mk]
		for mi, gm := range m.Doc.Materials {
			if used[mi] {
				continue
			}
			name := gm.Name
			if name == "" {
				name = fmt.Sprintf("material_%d", mi)
			}
			emStrength, err := gm.EmissiveStrength()
			if err != nil || emStrength <= 0 {
				emStrength = 1
			}
			emVec := math3d.Vec3{
				X: gm.EmissiveFactor.X * emStrength,
				Y: gm.EmissiveFactor.Y * emStrength,
				Z: gm.EmissiveFactor.Z * emStrength,
			}
			emHex, emInt := formatLinearEmissive(emVec)
			info := MaterialSlotInfo{
				Index:             len(rep.Slots),
				Name:              name,
				BaseColor:         formatLinearRGBAHex(gm.BaseColorFactor),
				Roughness:         gm.RoughnessFactor,
				Metallic:          gm.MetallicFactor,
				Emissive:          emHex,
				EmissiveIntensity: emInt,
				AlphaMode:         gltfAlphaModeString(gm.AlphaMode),
				DoubleSided:       gm.DoubleSided,
				Textures:          gltfMaterialTextureSlots(gm),
				Unused:            true,
			}
			if gm.AlphaMode == gltf.AlphaMask {
				info.AlphaCutoff = gm.AlphaCutoff
			}
			rep.Slots = append(rep.Slots, info)
			rep.UnusedCount++
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("unused material slot %q (index %d): referenced by 0 parts", name, info.Index))
		}
	}

	rep.MaterialCount = len(rep.Slots)

	// Audit duplicate active materials within DefaultMaterialMergeTolerance.
	texHashes := map[*scenemodel.Texture][32]byte{}
	grouped := make([]bool, len(active))
	for i := range active {
		if grouped[i] {
			continue
		}
		dups := []string{active[i].name}
		for j := i + 1; j < len(active); j++ {
			if grouped[j] {
				continue
			}
			if materialsApproxEqual(active[i].mat, active[j].mat, DefaultMaterialMergeTolerance, texHashes) {
				grouped[j] = true
				dups = append(dups, active[j].name)
				rep.DuplicateCount++
			}
		}
		if len(dups) > 1 {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("duplicate materials (%s): identical PBR parameters and textures; run 'kiln matops merge' to deduplicate", strings.Join(dups, ", ")))
		}
	}

	// Audit draw-call reduction opportunities for rigid parts sharing a material.
	for _, s := range active {
		if s.mergeableParts > 1 {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%d rigid parts share material %q; run 'kiln matops merge -join-parts' to reduce draw calls", s.mergeableParts, s.name))
		}
	}

	return rep
}

func textureContentHash(t *scenemodel.Texture, cache map[*scenemodel.Texture][32]byte) [32]byte {
	if h, ok := cache[t]; ok {
		return h
	}
	h := sha256.New()
	if t.KTX2 != nil {
		_, _ = h.Write([]byte("ktx2:"))
		_, _ = h.Write(t.KTX2.Bytes)
	} else if t.Image != nil {
		bounds := t.Image.Bounds()
		var hdr [16]byte
		binary.LittleEndian.PutUint32(hdr[0:4], uint32(bounds.Dx()))
		binary.LittleEndian.PutUint32(hdr[4:8], uint32(bounds.Dy()))
		_, _ = h.Write([]byte("img:"))
		_, _ = h.Write(hdr[:8])
		row := make([]byte, bounds.Dx()*4)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				r, g, b, a := t.Image.At(x, y).RGBA()
				off := (x - bounds.Min.X) * 4
				row[off] = byte(r >> 8)
				row[off+1] = byte(g >> 8)
				row[off+2] = byte(b >> 8)
				row[off+3] = byte(a >> 8)
			}
			_, _ = h.Write(row)
		}
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	cache[t] = sum
	return sum
}

func texturesEqual(a, b *scenemodel.Texture, cache map[*scenemodel.Texture][32]byte) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Sampler != b.Sampler || a.Mipmaps != b.Mipmaps {
		return false
	}
	return textureContentHash(a, cache) == textureContentHash(b, cache)
}

func approxF32(a, b float32, tol float64) bool {
	return math.Abs(float64(a)-float64(b)) <= tol
}

func approxVec3(a, b math3d.Vec3, tol float64) bool {
	return approxF32(a.X, b.X, tol) && approxF32(a.Y, b.Y, tol) && approxF32(a.Z, b.Z, tol)
}

func approxVec4(a, b math3d.Vec4, tol float64) bool {
	return approxF32(a.X, b.X, tol) && approxF32(a.Y, b.Y, tol) && approxF32(a.Z, b.Z, tol) && approxF32(a.W, b.W, tol)
}

func toonEqual(a, b scenemodel.ToonShading) bool {
	if (a.Threshold == nil) != (b.Threshold == nil) {
		return false
	}
	if a.Threshold != nil && *a.Threshold != *b.Threshold {
		return false
	}
	a.Threshold, b.Threshold = nil, nil
	return a == b
}

func materialsApproxEqual(a, b scenemodel.Material, tol float64, texCache map[*scenemodel.Texture][32]byte) bool {
	if a.AlphaMode != b.AlphaMode || a.AlphaHash != b.AlphaHash ||
		a.DoubleSided != b.DoubleSided || a.Unlit != b.Unlit ||
		a.CullFront != b.CullFront || a.DepthWrite != b.DepthWrite ||
		a.Blend != b.Blend || a.NoDepthTest != b.NoDepthTest || a.Triplanar != b.Triplanar ||
		a.Shading != b.Shading || a.UVTransform != b.UVTransform ||
		a.Shader != b.Shader || a.OutlineScreen != b.OutlineScreen ||
		a.OutlineWidthSource != b.OutlineWidthSource ||
		!toonEqual(a.Toon, b.Toon) || a.Rim != b.Rim || a.Backlight != b.Backlight ||
		a.Anisotropy != b.Anisotropy || a.Sheen != b.Sheen ||
		a.Subsurface != b.Subsurface || a.Volume != b.Volume || a.Height != b.Height {
		return false
	}
	if !approxVec4(a.BaseColor, b.BaseColor, tol) ||
		!approxF32(a.Metallic, b.Metallic, tol) ||
		!approxF32(a.Roughness, b.Roughness, tol) ||
		!approxF32(a.Clearcoat, b.Clearcoat, tol) ||
		!approxF32(a.ClearcoatRoughness, b.ClearcoatRoughness, tol) ||
		!approxF32(a.Transmission, b.Transmission, tol) ||
		!approxF32(a.EffectiveIOR(), b.EffectiveIOR(), tol) ||
		!approxVec3(a.Emissive, b.Emissive, tol) ||
		!approxF32(a.NormalScale, b.NormalScale, tol) ||
		!approxF32(a.OcclusionStrength, b.OcclusionStrength, tol) ||
		!approxF32(a.AlphaCutoff, b.AlphaCutoff, tol) ||
		!approxVec4(a.OutlineColor, b.OutlineColor, tol) ||
		!approxF32(a.OutlineWidth, b.OutlineWidth, tol) {
		return false
	}
	return texturesEqual(a.BaseColorTexture, b.BaseColorTexture, texCache) &&
		texturesEqual(a.MetallicRoughnessTexture, b.MetallicRoughnessTexture, texCache) &&
		texturesEqual(a.RoughnessTexture, b.RoughnessTexture, texCache) &&
		texturesEqual(a.NormalTexture, b.NormalTexture, texCache) &&
		texturesEqual(a.OcclusionTexture, b.OcclusionTexture, texCache) &&
		texturesEqual(a.EmissiveTexture, b.EmissiveTexture, texCache) &&
		texturesEqual(a.TransmissionTexture, b.TransmissionTexture, texCache) &&
		texturesEqual(a.HeightTexture, b.HeightTexture, texCache) &&
		texturesEqual(a.SheenColorTexture, b.SheenColorTexture, texCache) &&
		texturesEqual(a.SheenRoughnessTexture, b.SheenRoughnessTexture, texCache) &&
		texturesEqual(a.SubsurfaceTexture, b.SubsurfaceTexture, texCache) &&
		texturesEqual(a.SubsurfaceColorTexture, b.SubsurfaceColorTexture, texCache) &&
		texturesEqual(a.ThicknessTexture, b.ThicknessTexture, texCache)
}

// MergeMaterials deduplicates identical or near-identical material slots within opts.Tolerance
// and optionally concatenates compatible static rigid parts sharing the same material.
func MergeMaterials(b *scenemodel.Built, opts MaterialMergeOptions) (MaterialMergeReport, error) {
	var rep MaterialMergeReport
	if b == nil {
		return rep, errors.New("scene: nil built scene")
	}
	if math.IsNaN(opts.Tolerance) || math.IsInf(opts.Tolerance, 0) || opts.Tolerance < 0 {
		return rep, fmt.Errorf("material merge tolerance must be >= 0, got %v", opts.Tolerance)
	}

	usedGLTF := hydrateMaterialNames(b)

	// Count unused glTF materials that will be dropped on export.
	for mk, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		used := usedGLTF[mk]
		for mi := range m.Doc.Materials {
			if !used[mi] {
				rep.UnusedRemoved++
			}
		}
	}

	type slot struct {
		id     uint32
		mat    scenemodel.Material
		merged []string
	}
	var slots []*slot
	idToSlot := map[uint32]*slot{}
	seenActive := map[uint32]bool{}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			rep.DrawCallsBefore++
			if !seenActive[p.MaterialID] {
				seenActive[p.MaterialID] = true
				s := &slot{id: p.MaterialID, mat: p.Material}
				idToSlot[p.MaterialID] = s
				slots = append(slots, s)
			}
		}
	}
	rep.MaterialsBefore = len(slots) + rep.UnusedRemoved

	texCache := map[*scenemodel.Texture][32]byte{}
	remap := map[uint32]*slot{}
	var kept []*slot

	for _, s := range slots {
		var match *slot
		for _, k := range kept {
			if materialsApproxEqual(k.mat, s.mat, opts.Tolerance, texCache) {
				match = k
				break
			}
		}
		if match != nil {
			remap[s.id] = match
			match.merged = append(match.merged, s.mat.Name)
		} else {
			remap[s.id] = s
			kept = append(kept, s)
		}
	}

	// Apply canonical material IDs and values to all parts.
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if target, ok := remap[p.MaterialID]; ok {
				p.MaterialID = target.id
				p.Material = target.mat
			}
		}
	}

	for _, k := range kept {
		if len(k.merged) > 0 {
			rep.MergedGroups = append(rep.MergedGroups, MaterialMergeGroup{
				Kept:   k.mat.Name,
				Merged: k.merged,
			})
		}
	}

	if opts.JoinParts {
		joinPartsByMaterial(b)
	}

	// Recompute final counts.
	finalMats := map[uint32]bool{}
	var nextMesh uint32 = 1
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = nextMesh
			nextMesh++
			finalMats[d.Parts[pi].MaterialID] = true
			rep.DrawCallsAfter++
		}
	}
	b.Meshes = int(nextMesh - 1)
	b.Materials = len(finalMats)
	rep.MaterialsAfter = len(finalMats)
	return rep, nil
}

// animatedNodes returns the set of nodes targeted by any glTF animation channel in b.Models.
func animatedNodes(b *scenemodel.Built) map[*scene3d.Node]bool {
	out := map[*scene3d.Node]bool{}
	if b == nil {
		return out
	}
	for _, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		for _, anim := range m.Doc.Animations {
			for _, ch := range anim.Channels {
				if ch.TargetNode >= 0 && ch.TargetNode < len(m.Nodes) && m.Nodes[ch.TargetNode] != nil {
					out[m.Nodes[ch.TargetNode]] = true
				}
			}
		}
	}
	return out
}

func hasAnimatedAncestor(n *scene3d.Node, anim map[*scene3d.Node]bool) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if anim[cur] {
			return true
		}
	}
	return false
}

// joinPartsByMaterial concatenates compatible rigid parts sharing a MaterialID:
// first within each drawable, then across static un-animated rigid drawables.
func joinPartsByMaterial(b *scenemodel.Built) {
	if b == nil {
		return
	}
	// Step 1: Merge compatible parts within each drawable.
	type innerKey struct {
		matID uint32
		attrs meshAttrs
	}
	for _, d := range b.Drawables {
		if d == nil || len(d.Parts) < 2 || d.Skin != nil || d.MorphTargetNames() != nil {
			continue
		}
		var groups [][]scenemodel.Part
		index := map[innerKey]int{}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !mergeablePart(p) {
				groups = append(groups, []scenemodel.Part{*p})
				continue
			}
			k := innerKey{p.MaterialID, partAttrs(p)}
			g, ok := index[k]
			if !ok {
				g = len(groups)
				index[k] = g
				groups = append(groups, nil)
			}
			groups[g] = append(groups[g], *p)
		}
		if len(groups) < len(d.Parts) {
			merged := make([]scenemodel.Part, len(groups))
			for g, members := range groups {
				if len(members) == 1 {
					merged[g] = members[0]
				} else {
					merged[g] = concatParts(members)
				}
			}
			d.Parts = merged
		}
	}

	// Step 2: Merge compatible static rigid parts across drawables.
	anim := animatedNodes(b)
	type drawSettingsKey struct {
		shadow          render3d.ShadowMode
		visibilityRange render3d.VisibilityRange
		extraCullMargin float32
		skipOcclusion   bool
	}
	type crossKey struct {
		matID    uint32
		attrs    meshAttrs
		settings drawSettingsKey
	}
	type partRef struct {
		di int
		pi int
	}

	groups := map[crossKey][]partRef{}
	var groupOrder []crossKey
	for di, d := range b.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		if d.Skin != nil || d.MorphTargetNames() != nil || hasAnimatedAncestor(d.Node, anim) {
			continue
		}
		ds := drawSettingsKey{d.Shadow, d.VisibilityRange, d.ExtraCullMargin, d.SkipOcclusion}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !mergeablePart(p) {
				continue
			}
			k := crossKey{p.MaterialID, partAttrs(p), ds}
			if _, ok := groups[k]; !ok {
				groupOrder = append(groupOrder, k)
			}
			groups[k] = append(groups[k], partRef{di: di, pi: pi})
		}
	}

	removed := make([][]bool, len(b.Drawables))
	for di, d := range b.Drawables {
		if d != nil {
			removed[di] = make([]bool, len(d.Parts))
		}
	}
	dirtyDrawable := map[int]bool{}

	for _, k := range groupOrder {
		refs := groups[k]
		if len(refs) < 2 {
			continue
		}
		// Check if the group spans more than one drawable.
		dstIdx := refs[0].di
		dstPartIdx := refs[0].pi
		dst := b.Drawables[dstIdx]
		dstWorld := dst.Node.WorldMatrix()
		dstWorldInv, ok := dstWorld.Inverse()
		if !ok {
			continue
		}

		srcParts := []scenemodel.Part{dst.Parts[dstPartIdx]}
		mergedAny := false
		for _, r := range refs[1:] {
			src := b.Drawables[r.di]
			p := src.Parts[r.pi]
			if r.di != dstIdx {
				rel := dstWorldInv.Mul(src.Node.WorldMatrix())
				p = transformPart(p, rel)
			}
			srcParts = append(srcParts, p)
			removed[r.di][r.pi] = true
			mergedAny = true
		}
		if mergedAny {
			dst.Parts[dstPartIdx] = concatParts(srcParts)
			dirtyDrawable[dstIdx] = true
		}
	}

	if len(dirtyDrawable) == 0 {
		return
	}

	// Compact parts and drop empty drawables.
	outDrawables := b.Drawables[:0]
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		keptParts := d.Parts[:0]
		for pi := range d.Parts {
			if !removed[di][pi] {
				keptParts = append(keptParts, d.Parts[pi])
			}
		}
		if len(keptParts) == 0 {
			if d.Node != nil && len(d.Node.Children()) == 0 {
				for name, n := range b.Objects {
					if n == d.Node {
						delete(b.Objects, name)
					}
				}
				d.Node.Detach(false)
			}
			continue
		}
		d.Parts = keptParts
		if dirtyDrawable[di] && d.Node != nil {
			bounds := math3d.AABBEmpty()
			for pi := range d.Parts {
				for _, pos := range d.Parts[pi].Mesh.Positions {
					bounds = bounds.ExpandPoint(pos)
				}
			}
			d.Node.SetLocalBounds(bounds)
		}
		outDrawables = append(outDrawables, d)
	}
	b.Drawables = outDrawables
}

func transformPart(p scenemodel.Part, m math3d.Mat4) scenemodel.Part {
	if m.ApproxEqual(math3d.Mat4Identity(), 1e-6) {
		return p
	}
	out := p
	mesh := p.Mesh
	det := m.Det()
	flipWinding := det < 0

	if len(mesh.Positions) > 0 {
		pos := make([]math3d.Vec3, len(mesh.Positions))
		for i, v := range mesh.Positions {
			pos[i] = m.TransformPoint(v)
		}
		mesh.Positions = pos
	}
	if len(mesh.Normals) > 0 {
		nMat := m
		if inv, ok := m.Inverse(); ok {
			nMat = inv.Transpose()
		}
		nrm := make([]math3d.Vec3, len(mesh.Normals))
		for i, v := range mesh.Normals {
			n := nMat.TransformDir(v)
			if l := n.Len(); l > 1e-12 {
				n = n.Scale(1 / l)
			}
			nrm[i] = n
		}
		mesh.Normals = nrm
	}
	if len(mesh.Tangents) > 0 {
		tan := make([]math3d.Vec4, len(mesh.Tangents))
		for i, t := range mesh.Tangents {
			d := m.TransformDir(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
			if l := d.Len(); l > 1e-12 {
				d = d.Scale(1 / l)
			}
			w := t.W
			if flipWinding {
				w = -w
			}
			tan[i] = math3d.Vec4{X: d.X, Y: d.Y, Z: d.Z, W: w}
		}
		mesh.Tangents = tan
	}
	if flipWinding && len(mesh.Indices) > 0 {
		idx := make([]uint32, len(mesh.Indices))
		copy(idx, mesh.Indices)
		for i := 0; i+2 < len(idx); i += 3 {
			idx[i+1], idx[i+2] = idx[i+2], idx[i+1]
		}
		mesh.Indices = idx
	}
	out.Mesh = mesh
	return out
}

// EditMaterials applies non-destructive PBR parameter and texture overrides to all
// material slots whose name matches opts.Match (glob pattern using path.Match).
func EditMaterials(b *scenemodel.Built, opts MaterialEditOptions) (MaterialEditReport, error) {
	var rep MaterialEditReport
	if b == nil {
		return rep, errors.New("scene: nil built scene")
	}
	pattern := strings.TrimSpace(opts.Match)
	if pattern == "" {
		return rep, errors.New("material edit requires a non-empty -match pattern")
	}
	if _, err := path.Match(pattern, ""); err != nil {
		return rep, fmt.Errorf("invalid -match glob %q: %w", pattern, err)
	}

	hydrateMaterialNames(b)

	matchedIDs := map[uint32]bool{}
	var available []string
	seenAvail := map[string]bool{}
	seenMatched := map[string]bool{}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			name := p.Material.Name
			if !seenAvail[name] {
				seenAvail[name] = true
				available = append(available, name)
			}
			ok, _ := path.Match(pattern, name)
			if ok {
				matchedIDs[p.MaterialID] = true
				if !seenMatched[name] {
					seenMatched[name] = true
					rep.MatchedSlots = append(rep.MatchedSlots, name)
				}
			}
		}
	}

	if len(matchedIDs) == 0 {
		return rep, fmt.Errorf("no material slot matches %q (available: %s)", pattern, strings.Join(available, ", "))
	}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !matchedIDs[p.MaterialID] {
				continue
			}
			applyMaterialEdit(&p.Material, opts)
			rep.ModifiedParts++
		}
	}
	return rep, nil
}

func applyMaterialEdit(m *scenemodel.Material, opts MaterialEditOptions) {
	if opts.BaseColor != nil {
		m.BaseColor.X = float32(srgbToLinear(opts.BaseColor[0]))
		m.BaseColor.Y = float32(srgbToLinear(opts.BaseColor[1]))
		m.BaseColor.Z = float32(srgbToLinear(opts.BaseColor[2]))
		if opts.BaseAlpha != nil {
			m.BaseColor.W = float32(*opts.BaseAlpha)
		} else if m.BaseColor.W == 0 {
			m.BaseColor.W = 1
		}
	} else if opts.BaseAlpha != nil {
		m.BaseColor.W = float32(*opts.BaseAlpha)
	}
	if opts.Roughness != nil {
		m.Roughness = float32(*opts.Roughness)
	}
	if opts.Metallic != nil {
		m.Metallic = float32(*opts.Metallic)
	}
	if opts.Emissive != nil {
		lin := math3d.Vec3{
			X: float32(srgbToLinear(opts.Emissive[0])),
			Y: float32(srgbToLinear(opts.Emissive[1])),
			Z: float32(srgbToLinear(opts.Emissive[2])),
		}
		intensity := float32(1)
		if opts.EmissiveIntensity != nil {
			intensity = float32(*opts.EmissiveIntensity)
		}
		m.Emissive = math3d.Vec3{X: lin.X * intensity, Y: lin.Y * intensity, Z: lin.Z * intensity}
	} else if opts.EmissiveIntensity != nil {
		target := float32(*opts.EmissiveIntensity)
		peak := max(m.Emissive.X, max(m.Emissive.Y, m.Emissive.Z))
		if target == 0 {
			m.Emissive = math3d.Vec3{}
		} else if peak > 0 {
			scale := target / peak
			m.Emissive = math3d.Vec3{X: m.Emissive.X * scale, Y: m.Emissive.Y * scale, Z: m.Emissive.Z * scale}
		} else {
			m.Emissive = math3d.Vec3{X: target, Y: target, Z: target}
		}
	}
	if opts.DoubleSided != nil {
		m.DoubleSided = *opts.DoubleSided
	}
	if opts.AlphaMode != nil {
		m.AlphaMode = *opts.AlphaMode
		if m.AlphaMode == render3d.AlphaMask && m.AlphaCutoff == 0 {
			m.AlphaCutoff = 0.5
		}
	}
	if opts.Rename != "" {
		m.Name = opts.Rename
	}
	if opts.BaseColorTex != nil {
		m.BaseColorTexture = opts.BaseColorTex
	}
	if opts.NormalTex != nil {
		m.NormalTexture = opts.NormalTex
		if m.NormalScale == 0 {
			m.NormalScale = 1
		}
	}
	if opts.ORMTex != nil {
		m.MetallicRoughnessTexture = opts.ORMTex
		m.RoughnessTexture = nil
		m.OcclusionTexture = opts.ORMTex
		if m.OcclusionStrength == 0 {
			m.OcclusionStrength = 1
		}
	}
}

// AssignMaterial assigns either an external material (e.g. loaded from *.material.yaml)
// or an existing material slot in b to all parts whose node/object name matches opts.PartPattern.
func AssignMaterial(b *scenemodel.Built, opts MaterialAssignOptions) (MaterialAssignReport, error) {
	var rep MaterialAssignReport
	if b == nil {
		return rep, errors.New("scene: nil built scene")
	}
	pattern := strings.TrimSpace(opts.PartPattern)
	if pattern == "" {
		return rep, errors.New("material assign requires a non-empty -part pattern")
	}
	if _, err := path.Match(pattern, ""); err != nil {
		return rep, fmt.Errorf("invalid -part glob %q: %w", pattern, err)
	}

	hydrateMaterialNames(b)

	var (
		targetMat   scenemodel.Material
		targetMatID uint32
		maxMatID    uint32
	)
	type existingSlot struct {
		id  uint32
		mat scenemodel.Material
	}
	slotsByName := map[string]existingSlot{}
	var slotNames []string

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MaterialID > maxMatID {
				maxMatID = p.MaterialID
			}
			if _, ok := slotsByName[p.Material.Name]; !ok {
				slotsByName[p.Material.Name] = existingSlot{id: p.MaterialID, mat: p.Material}
				slotNames = append(slotNames, p.Material.Name)
			}
		}
	}

	if opts.Material != nil {
		targetMat = *opts.Material
		if opts.MaterialName != "" {
			targetMat.Name = opts.MaterialName
		}
		if targetMat.Name == "" {
			targetMat.Name = "assigned_material"
		}
		targetMatID = maxMatID + 1
	} else {
		slotName := strings.TrimSpace(opts.SlotName)
		if slotName == "" {
			return rep, errors.New("material assign requires -material <file.material.yaml|slot-name>")
		}
		if s, ok := slotsByName[slotName]; ok {
			targetMat = s.mat
			targetMatID = s.id
		} else {
			// Case-insensitive fallback on existing slot names.
			found := false
			for _, name := range slotNames {
				if strings.EqualFold(name, slotName) {
					s := slotsByName[name]
					targetMat = s.mat
					targetMatID = s.id
					found = true
					break
				}
			}
			if !found {
				return rep, fmt.Errorf("material slot %q not found (available: %s)", slotName, strings.Join(slotNames, ", "))
			}
		}
	}

	var availableParts []string
	seenParts := map[string]bool{}
	seenMatched := map[string]bool{}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		nodeName := d.Object
		if d.Node != nil && d.Node.Name != "" {
			nodeName = d.Node.Name
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			partLabel := nodeName
			if len(d.Parts) > 1 {
				partLabel = fmt.Sprintf("%s[%d]", nodeName, pi)
			}
			if !seenParts[nodeName] && nodeName != "" {
				seenParts[nodeName] = true
				availableParts = append(availableParts, nodeName)
			}
			if matchPart(pattern, nodeName, d.Object, partLabel, p.Material.Name) {
				p.Material = targetMat
				p.MaterialID = targetMatID
				rep.ModifiedParts++
				if !seenMatched[partLabel] {
					seenMatched[partLabel] = true
					rep.MatchedParts = append(rep.MatchedParts, partLabel)
				}
			}
		}
	}

	if rep.ModifiedParts == 0 {
		return rep, fmt.Errorf("no part matches %q (available: %s)", pattern, strings.Join(availableParts, ", "))
	}

	// Update distinct material count.
	mats := map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mats[d.Parts[pi].MaterialID] = true
		}
	}
	b.Materials = len(mats)
	rep.AssignedMaterial = targetMat.Name
	return rep, nil
}

func matchPart(pattern, nodeName, objectID, partLabel, matName string) bool {
	candidates := []string{nodeName, objectID, partLabel}
	if matName != "" {
		candidates = append(candidates, nodeName+":"+matName)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if ok, _ := path.Match(pattern, c); ok {
			return true
		}
	}
	return false
}
