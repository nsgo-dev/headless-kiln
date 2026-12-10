package scene

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// AssetStats is what a game engine pays for the visible parts of a built asset, as kiln check -budget measures it and kiln inspect reports it.
type AssetStats struct {
	Triangles int `json:"triangles"`
	Vertices  int `json:"vertices"`
	// Materials counts distinct materials; DrawCalls counts parts, one draw each per pass.
	Materials int `json:"materials"`
	DrawCalls int `json:"drawCalls"`
	Bones     int `json:"bones"`
	// Morphs counts distinct morph target names.
	Morphs   int           `json:"morphs"`
	Textures []TextureInfo `json:"textures"`
	// TextureBytes estimates the textures in GPU memory as uncompressed RGBA8 and CompressedTextureBytes as 4x4 block-compressed (BC7 or ASTC 4x4, one byte per texel), each with a full mip chain, which engines generate for 3D textures.
	TextureBytes           int64 `json:"textureBytes"`
	CompressedTextureBytes int64 `json:"compressedTextureBytes"`
	// TexelDensity lists the textured parts with UVs; TexelSpread is the highest density over the lowest.
	TexelDensity []PartTexelDensity `json:"texelDensity,omitempty"`
	TexelSpread  float64            `json:"texelSpread,omitempty"`
}

// TextureInfo is one texture the visible parts sample, with the material slots that sample it.
type TextureInfo struct {
	Name            string   `json:"name"`
	Width           int      `json:"width"`
	Height          int      `json:"height"`
	Slots           []string `json:"slots"`
	Bytes           int64    `json:"bytes"`
	CompressedBytes int64    `json:"compressedBytes"`
}

// PartTexelDensity is the texels per metre of one part's largest texture over its surface at the current pose.
type PartTexelDensity struct {
	Object         string  `json:"object"`
	Node           string  `json:"node,omitempty"`
	Part           int     `json:"part"`
	TexelsPerMetre float64 `json:"texelsPerMetre"`
}

// materialSlots are a material's texture slots in the order stats list them.
func materialSlots(m *scenemodel.Material) []struct {
	name string
	tex  *scenemodel.Texture
} {
	return []struct {
		name string
		tex  *scenemodel.Texture
	}{
		{"baseColor", m.BaseColorTexture},
		{"metallicRoughness", m.MetallicRoughnessTexture},
		{"roughness", m.RoughnessTexture},
		{"normal", m.NormalTexture},
		{"occlusion", m.OcclusionTexture},
		{"emissive", m.EmissiveTexture},
		{"transmission", m.TransmissionTexture},
	}
}

// visibleParts calls fn for every part of every drawable whose node chain is visible, in drawable order.
func visibleParts(b *scenemodel.Built, fn func(d *scenemodel.Drawable, pi int)) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			fn(d, pi)
		}
	}
}

// MeasureAsset measures the visible parts of s at its current pose.
func MeasureAsset(s *Scene) *AssetStats {
	if s == nil || s.Built == nil {
		return nil
	}
	st := &AssetStats{Textures: []TextureInfo{}, Bones: SkinJointCount(s.Built)}
	mats := map[uint32]bool{}
	morphs := map[string]bool{}
	texIndex := map[*scenemodel.Texture]int{}
	seenDrawable := map[*scenemodel.Drawable]bool{}
	var jm []math3d.Mat4
	visibleParts(s.Built, func(d *scenemodel.Drawable, pi int) {
		if !seenDrawable[d] {
			seenDrawable[d] = true
			for _, n := range d.MorphTargetNames() {
				morphs[n] = true
			}
		}
		p := &d.Parts[pi]
		m := p.Mesh
		if len(m.Indices) >= 3 {
			st.Triangles += len(m.Indices) / 3
		} else {
			st.Triangles += len(m.Positions) / 3
		}
		st.Vertices += len(m.Positions)
		st.DrawCalls++
		mats[p.MaterialID] = true
		var largest *TextureInfo
		for _, sl := range materialSlots(&p.Material) {
			if sl.tex == nil {
				continue
			}
			i, ok := texIndex[sl.tex]
			if !ok {
				i = len(st.Textures)
				texIndex[sl.tex] = i
				st.Textures = append(st.Textures, textureInfo(sl.tex))
			}
			ti := &st.Textures[i]
			if !slices.Contains(ti.Slots, sl.name) {
				ti.Slots = append(ti.Slots, sl.name)
			}
			if largest == nil || ti.Width*ti.Height > largest.Width*largest.Height {
				largest = ti
			}
		}
		if largest == nil || largest.Width == 0 || p.Material.Triplanar || len(m.UVs) != len(m.Positions) {
			return
		}
		if tpm, ok := texelsPerMetre(partWorldPositions(d, pi, &jm), m.UVs, m.Indices, p.Material.UVTransform.Scale, largest.Width, largest.Height); ok {
			st.TexelDensity = append(st.TexelDensity, PartTexelDensity{Object: d.Object, Node: nodeName(d), Part: pi, TexelsPerMetre: round2(tpm)})
		}
	})
	st.Materials, st.Morphs = len(mats), len(morphs)
	for _, t := range st.Textures {
		st.TextureBytes += t.Bytes
		st.CompressedTextureBytes += t.CompressedBytes
	}
	if lo, hi, ok := densityRange(st.TexelDensity); ok && st.TexelDensity[lo].TexelsPerMetre > 0 {
		st.TexelSpread = round2(st.TexelDensity[hi].TexelsPerMetre / st.TexelDensity[lo].TexelsPerMetre)
	}
	return st
}

func nodeName(d *scenemodel.Drawable) string {
	if d.Node.Name == d.Object {
		return ""
	}
	return d.Node.Name
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// densityRange returns the indices of the lowest and highest densities of ds.
func densityRange(ds []PartTexelDensity) (lo, hi int, ok bool) {
	if len(ds) == 0 {
		return 0, 0, false
	}
	for i, d := range ds {
		if d.TexelsPerMetre < ds[lo].TexelsPerMetre {
			lo = i
		}
		if d.TexelsPerMetre > ds[hi].TexelsPerMetre {
			hi = i
		}
	}
	return lo, hi, true
}

// textureInfo sizes t, reading a KTX2 container's size from its header.
func textureInfo(t *scenemodel.Texture) TextureInfo {
	ti := TextureInfo{Name: t.Name}
	switch {
	case t.Image != nil:
		b := t.Image.Bounds()
		ti.Width, ti.Height = b.Dx(), b.Dy()
	case t.KTX2 != nil && len(t.KTX2.Bytes) >= 28:
		// KTX2 header: 12-byte identifier, vkFormat, typeSize, then pixelWidth and pixelHeight.
		ti.Width = int(binary.LittleEndian.Uint32(t.KTX2.Bytes[20:]))
		ti.Height = max(1, int(binary.LittleEndian.Uint32(t.KTX2.Bytes[24:])))
	}
	if ti.Name == "" {
		ti.Name = fmt.Sprintf("%dx%d texture", ti.Width, ti.Height)
	}
	for w, h := ti.Width, ti.Height; w > 0 && h > 0; w, h = max(1, w/2), max(1, h/2) {
		ti.Bytes += int64(w) * int64(h) * 4
		ti.CompressedBytes += int64((w+3)/4) * int64((h+3)/4) * 16
		if w == 1 && h == 1 {
			break
		}
	}
	return ti
}

// texelsPerMetre is sqrt(texture texels covered / world area) over a part's triangles: how many texels of a w x h texture, repeated uvScale times, span a metre of its surface.
func texelsPerMetre(pos []math3d.Vec3, uvs []math3d.Vec2, idx []uint32, uvScale [2]float32, w, h int) (float64, bool) {
	at := func(i int) int { return i }
	n := len(pos)
	if len(idx) >= 3 {
		n = len(idx)
		at = func(i int) int { return int(idx[i]) }
	}
	var worldArea, uvArea float64
	for i := 0; i+2 < n; i += 3 {
		a, b, c := at(i), at(i+1), at(i+2)
		if max(a, b, c) >= len(pos) {
			continue
		}
		e1, e2 := pos[b].Sub(pos[a]), pos[c].Sub(pos[a])
		worldArea += float64(e1.Cross(e2).Len()) / 2
		u1, v1 := float64(uvs[b].X-uvs[a].X), float64(uvs[b].Y-uvs[a].Y)
		u2, v2 := float64(uvs[c].X-uvs[a].X), float64(uvs[c].Y-uvs[a].Y)
		uvArea += math.Abs(u1*v2-u2*v1) / 2
	}
	sx, sy := float64(uvScale[0]), float64(uvScale[1])
	if sx == 0 && sy == 0 {
		sx, sy = 1, 1
	}
	uvArea *= math.Abs(sx * sy)
	if worldArea <= 1e-12 || uvArea <= 0 {
		return 0, false
	}
	return math.Sqrt(uvArea * float64(w) * float64(h) / worldArea), true
}

// samplePixels calls fn with at most about 256x256 evenly spaced texels of img, non-premultiplied.
func samplePixels(img image.Image, fn func(c color.NRGBA)) {
	b := img.Bounds()
	step := max(1, (max(b.Dx(), b.Dy())+255)/256)
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			fn(color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
		}
	}
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

func (d PartTexelDensity) label() string {
	id := d.Object
	if d.Node != "" {
		id += "/" + d.Node
	}
	return fmt.Sprintf("%s part %d", id, d.Part)
}

// PBR plausibility: albedo between about 30 and 240 in sRGB (charcoal to fresh snow), and metalness at 0 or 1 except at the transitions between them.
const (
	albedoMinSRGB         = 30
	albedoMaxSRGB         = 240
	metallicMixedFraction = 0.25
	metallicMixedLow      = 0.1
	metallicMixedHigh     = 0.9
	albedoMinAlpha        = 0.5
)

// pbrFindings warns on each visible lit material whose mean base colour lies outside the PBR albedo range, or whose metalness is mostly neither 0 nor 1. Emissive, unlit and custom-shader materials and KTX2 textures are skipped.
func pbrFindings(s *Scene) []diag.Diagnostic {
	var ds []diag.Diagnostic
	seen := map[uint32]bool{}
	visibleParts(s.Built, func(d *scenemodel.Drawable, pi int) {
		p := &d.Parts[pi]
		m := &p.Material
		if seen[p.MaterialID] {
			return
		}
		seen[p.MaterialID] = true
		if m.Unlit || m.Shader != nil || m.EmissiveTexture != nil || m.Emissive != (math3d.Vec3{}) {
			return
		}
		where := d.Object
		if n := nodeName(d); n != "" {
			where += "/" + n
		}
		add := func(code, msg, fix string) {
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageScene, File: s.Path, Object: d.Object, Message: fmt.Sprintf("material %d of %s: %s", p.MaterialID, where, msg), Fix: fix})
		}
		if lum, ok := meanAlbedo(m, texImage(m.BaseColorTexture)); ok {
			if v := 255 * linearToSRGB(lum); v < albedoMinSRGB || v > albedoMaxSRGB {
				add(diag.CodePBRAlbedoRange, fmt.Sprintf("mean base colour luminance %.0f (sRGB 0-255) is outside the PBR albedo range %d-%d", v, albedoMinSRGB, albedoMaxSRGB),
					"keep base colour between charcoal and fresh snow and put darkness in occlusion and brightness in lighting or emission")
			}
		}
		if frac, ok := mixedMetalness(m, texImage(m.MetallicRoughnessTexture)); ok && frac > metallicMixedFraction {
			add(diag.CodePBRMetallicRange, fmt.Sprintf("%.0f%% of its surface has metalness between %g and %g", 100*frac, metallicMixedLow, metallicMixedHigh),
				"set metalness to 0 for dielectrics and 1 for bare metal, and blend only where one meets the other")
		}
	})
	return ds
}

func texImage(t *scenemodel.Texture) image.Image {
	if t == nil {
		return nil
	}
	return t.Image
}

// meanAlbedo is the mean linear luminance of m's base colour over its opaque texels; ok is false for a KTX2 base colour or no opaque texels.
func meanAlbedo(m *scenemodel.Material, img image.Image) (float64, bool) {
	f := m.BaseColor
	lum := func(r, g, b float64) float64 {
		return 0.2126*r*float64(f.X) + 0.7152*g*float64(f.Y) + 0.0722*b*float64(f.Z)
	}
	if m.BaseColorTexture == nil {
		return lum(1, 1, 1), true
	}
	if img == nil {
		return 0, false
	}
	var sum float64
	n := 0
	samplePixels(img, func(c color.NRGBA) {
		if float64(c.A)/255*float64(f.W) < albedoMinAlpha {
			return
		}
		sum += lum(srgbToLinear(float64(c.R)/255), srgbToLinear(float64(c.G)/255), srgbToLinear(float64(c.B)/255))
		n++
	})
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}

// mixedMetalness is the fraction of m's surface, sampled over its metallic-roughness texture, whose metalness lies strictly between metallicMixedLow and metallicMixedHigh.
func mixedMetalness(m *scenemodel.Material, img image.Image) (float64, bool) {
	mixed := func(v float64) bool { return v > metallicMixedLow && v < metallicMixedHigh }
	if m.MetallicRoughnessTexture == nil {
		if mixed(float64(m.Metallic)) {
			return 1, true
		}
		return 0, true
	}
	if img == nil {
		return 0, false
	}
	n, k := 0, 0
	samplePixels(img, func(c color.NRGBA) {
		n++
		if mixed(float64(c.B) / 255 * float64(m.Metallic)) {
			k++
		}
	})
	if n == 0 {
		return 0, false
	}
	return float64(k) / float64(n), true
}
