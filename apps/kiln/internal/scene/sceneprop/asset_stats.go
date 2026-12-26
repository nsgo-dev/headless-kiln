package sceneprop

import (
	"fmt"
	"image"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeasureAsset measures the visible parts of s at its current pose.
func MeasureAsset(s *sceneclothedit1.Scene) *scenecore4.AssetStats {
	if s == nil || s.Built == nil {
		return nil
	}
	st := &scenecore4.AssetStats{Textures: []scenecore1.TextureInfo{}, Bones: scenecore6.SkinJointCount(s.Built), Skins: len(scenecore5.SceneSkins(s.Built))}
	mats := map[uint32]bool{}
	morphs := map[string]bool{}
	texIndex := map[*scenemodel.Texture]int{}
	seenDrawable := map[*scenemodel.Drawable]bool{}
	var jm []math3d.Mat4
	scenecore4.VisibleParts(s.Built, func(d *scenemodel.Drawable, pi int) {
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
		if !mats[p.MaterialID] {
			mats[p.MaterialID] = true
			st.MaterialNames = append(st.MaterialNames, p.MaterialExportName())
		}
		var largest *scenecore1.TextureInfo
		for _, sl := range scenecore1.MaterialSlots(&p.Material) {
			if sl.Tex == nil {
				continue
			}
			i, ok := texIndex[sl.Tex]
			if !ok {
				i = len(st.Textures)
				texIndex[sl.Tex] = i
				st.Textures = append(st.Textures, scenecore4.InternalTextureInfo(sl.Tex))
			}
			ti := &st.Textures[i]
			if !slices.Contains(ti.Slots, sl.Name) {
				ti.Slots = append(ti.Slots, sl.Name)
			}
			if largest == nil || ti.Width*ti.Height > largest.Width*largest.Height {
				largest = ti
			}
		}
		if largest == nil || largest.Width == 0 || p.Material.Triplanar || len(m.UVs) != len(m.Positions) {
			return
		}
		at := sceneuvsets.Lead(&p.Material)
		uvs := sceneuvsets.At(&m, render3d.TextureUV{UVSet: at.UVSet})
		if tpm, ok := scenecore1.TexelsPerMetre(scenecore6.PartWorldPositions(d, pi, &jm), uvs, m.Indices, at.Transform.Scale, largest.Width, largest.Height); ok {
			st.TexelDensity = append(st.TexelDensity, scenecore1.PartTexelDensity{Object: d.Object, Node: scenecore1.NodeName(d), Part: pi, TexelsPerMetre: scenecore1.Round2(tpm)})
		}
	})
	st.Materials, st.Morphs = len(mats), len(morphs)
	for _, t := range st.Textures {
		st.TextureBytes += t.Bytes
		st.CompressedTextureBytes += t.CompressedBytes
	}
	if lo, hi, ok := scenecore4.DensityRange(st.TexelDensity); ok && st.TexelDensity[lo].TexelsPerMetre > 0 {
		st.TexelSpread = scenecore1.Round2(st.TexelDensity[hi].TexelsPerMetre / st.TexelDensity[lo].TexelsPerMetre)
	}
	return st
}

// pbrFindings warns on each visible lit material whose mean base colour lies outside the PBR albedo range, whose metalness is mostly neither 0 nor 1, or whose emissive texture duplicates its base colour texture with a non-zero emissive factor. Unlit and custom-shader materials are skipped.
func pbrFindings(s *sceneclothedit1.Scene) []diag.Diagnostic {
	var ds []diag.Diagnostic
	seen := map[uint32]bool{}
	scenecore4.VisibleParts(s.Built, func(d *scenemodel.Drawable, pi int) {
		p := &d.Parts[pi]
		m := &p.Material
		if seen[p.MaterialID] {
			return
		}
		seen[p.MaterialID] = true
		if m.Unlit || m.Shader != nil {
			return
		}
		where := d.Object
		if n := scenecore1.NodeName(d); n != "" {
			where += "/" + n
		}
		add := func(code, msg, fix string) {
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageScene, File: s.Path, Object: d.Object, Message: fmt.Sprintf("material %d of %s: %s", p.MaterialID, where, msg), Fix: fix})
		}
		if m.BaseColorTexture != nil && m.EmissiveTexture != nil && (m.Emissive.X > 0.1 || m.Emissive.Y > 0.1 || m.Emissive.Z > 0.1) &&
			sameTextureImage(scenecore1.TexImage(m.BaseColorTexture), scenecore1.TexImage(m.EmissiveTexture)) {
			add(diag.CodePBRDuplicateEmissive,
				fmt.Sprintf("emissive texture duplicates base colour texture with emissive factor (%.2g, %.2g, %.2g), doubling diffuse luminance and blowing out highlights", m.Emissive.X, m.Emissive.Y, m.Emissive.Z),
				"remove the duplicate emissive texture or zero emissiveFactor, and use a dedicated emissive mask only for self-lit areas")
			return
		}
		if m.EmissiveTexture != nil || m.Emissive != (math3d.Vec3{}) {
			return
		}
		if lum, ok := scenecore4.MeanAlbedo(m, scenecore1.TexImage(m.BaseColorTexture)); ok {
			if v := 255 * scenecore1.InternalLinearToSRGB(lum); v < scenecore1.AlbedoMinSRGB || v > scenecore1.AlbedoMaxSRGB {
				add(diag.CodePBRAlbedoRange, fmt.Sprintf("mean base colour luminance %.0f (sRGB 0-255) is outside the PBR albedo range %d-%d", v, scenecore1.AlbedoMinSRGB, scenecore1.AlbedoMaxSRGB),
					"keep base colour between charcoal and fresh snow and put darkness in occlusion and brightness in lighting or emission")
			}
		}
		if frac, ok := scenecore4.MixedMetalness(m, scenecore1.TexImage(m.MetallicRoughnessTexture)); ok && frac > scenecore1.MetallicMixedFraction {
			add(diag.CodePBRMetallicRange, fmt.Sprintf("%.0f%% of its surface has metalness between %g and %g", 100*frac, scenecore1.MetallicMixedLow, scenecore1.MetallicMixedHigh),
				"set metalness to 0 for dielectrics and 1 for bare metal, and blend only where one meets the other")
		}
	})
	return ds
}

// sameTextureImage reports whether a and b hold identical image dimensions and pixel content.
func sameTextureImage(a, b image.Image) bool {
	if a == nil || b == nil {
		return false
	}
	if a == b {
		return true
	}
	ab, bb := a.Bounds(), b.Bounds()
	if ab.Dx() != bb.Dx() || ab.Dy() != bb.Dy() || ab.Empty() {
		return false
	}
	w, h := ab.Dx(), ab.Dy()
	stepX, stepY := max(1, w/16), max(1, h/16)
	for y := 0; y < h; y += stepY {
		for x := 0; x < w; x += stepX {
			ar, ag, al, aa := a.At(ab.Min.X+x, ab.Min.Y+y).RGBA()
			br, bg, bl, ba := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			if ar != br || ag != bg || al != bl || aa != ba {
				return false
			}
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ar, ag, al, aa := a.At(ab.Min.X+x, ab.Min.Y+y).RGBA()
			br, bg, bl, ba := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			if ar != br || ag != bg || al != bl || aa != ba {
				return false
			}
		}
	}
	return true
}
