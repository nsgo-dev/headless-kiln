package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/game/pkg/ktx2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatexspecaa"
	"golang.org/x/image/draw"
)

// Texture formats CompactGLBTextures can write.
const (
	TextureFormatKeep = "keep"
	TextureFormatPNG  = "png"
	TextureFormatJPEG = "jpeg"
	TextureFormatKTX2 = "ktx2"
)

// TextureCompactOptions says how CompactGLBTextures rewrites the images of a binary glTF.
type TextureCompactOptions struct {
	// MaxSize caps the longer side of every image in pixels, keeping its aspect ratio; 0 keeps every size.
	MaxSize int
	// Format is TextureFormatKeep, TextureFormatPNG, TextureFormatJPEG or TextureFormatKTX2. Keep writes each image in the format it has. JPEG applies only to opaque images that are not normal maps, whose blocks would bend the surface, so those stay PNG. KTX2 writes every PNG and JPEG image as a Basis Universal UASTC container that the textures select through a required KHR_texture_basisu, the only Basis codec NSGo Game's encoder writes, with each side rounded to a multiple of 4 as the extension requires.
	Format string
	// JPEGQuality is the JPEG quality from 1 to 100; 0 is 90.
	JPEGQuality int
	// KTX2Mipmaps writes a full mip chain into each KTX2 image, which the extension expects of a texture sampled with mipmaps.
	KTX2Mipmaps bool
	// SpecularAA raises the roughness of each KTX2 metallic-roughness image's mips after the first by the variance of its material's normal map over each texel's footprint (media.ApplySpecularAA), so shiny normal-mapped surfaces stop shimmering at a distance. It needs Format TextureFormatKTX2 and KTX2Mipmaps.
	SpecularAA bool
}

// Active reports whether opts changes anything.
func (opts TextureCompactOptions) Active() bool {
	return opts.MaxSize > 0 || (opts.Format != "" && opts.Format != TextureFormatKeep)
}

// TextureChange records what CompactGLBTextures did to one image.
type TextureChange struct {
	Image int    `json:"image"`
	Name  string `json:"name,omitempty"`
	// Role is how the materials sample the image: baseColor, metallicRoughness, normal, occlusion, emissive, or other for extension maps.
	Role        string `json:"role"`
	From        [2]int `json:"from"`
	To          [2]int `json:"to"`
	MimeType    string `json:"mimeType"`
	BytesBefore int    `json:"bytesBefore"`
	BytesAfter  int    `json:"bytesAfter"`
	// ColorSpace (srgb or linear) and Levels describe a KTX2 image.
	ColorSpace string `json:"colorSpace,omitempty"`
	Levels     int    `json:"levels,omitempty"`
}

// TextureSkip names an image CompactGLBTextures left as it was and why.
type TextureSkip struct {
	Image  int    `json:"image"`
	Name   string `json:"name,omitempty"`
	Reason string `json:"reason"`
}

// CompactGLBTextures downsizes and re-encodes the images embedded in the binary glTF glb as opts asks and repacks its binary chunk, leaving everything else in the file as it was. Images it cannot decode, such as KTX2, or that share a buffer view with geometry are reported in skips and kept. Normal maps are renormalised after resizing so their vectors stay unit length. With opts.SpecularAA, specAA lists every material with a metallic-roughness or normal texture and whether its roughness mips were raised.
func CompactGLBTextures(glb []byte, opts TextureCompactOptions) (out []byte, changes []TextureChange, skips []TextureSkip, specAA []SpecularAAMaterial, err error) {
	if !opts.Active() {
		return glb, nil, nil, nil, nil
	}
	if opts.SpecularAA && (opts.Format != TextureFormatKTX2 || !opts.KTX2Mipmaps) {
		return nil, nil, nil, nil, errors.New("compact glb textures: specular anti-aliasing needs KTX2 textures with mipmaps")
	}
	switch opts.Format {
	case "", TextureFormatKeep, TextureFormatPNG, TextureFormatJPEG, TextureFormatKTX2:
	default:
		return nil, nil, nil, nil, fmt.Errorf("compact glb textures: unknown format %q", opts.Format)
	}
	quality := opts.JPEGQuality
	if quality == 0 {
		quality = 90
	}
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, nil, nil, nil, errors.New("compact glb textures: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, nil, nil, errors.New("compact glb textures: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, nil, nil, nil, errors.New("compact glb textures: malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("compact glb textures: %w", err)
	}
	var (
		images      []map[string]json.RawMessage
		bufferViews []map[string]json.RawMessage
		buffers     []map[string]json.RawMessage
		accessors   []struct {
			BufferView *int `json:"bufferView"`
		}
	)
	for key, dst := range map[string]any{"images": &images, "bufferViews": &bufferViews, "buffers": &buffers, "accessors": &accessors} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, nil, nil, nil, fmt.Errorf("compact glb textures: %s: %w", key, err)
			}
		}
	}
	if len(images) == 0 {
		return glb, nil, nil, nil, nil
	}
	if len(buffers) != 1 || buffers[0]["uri"] != nil {
		return nil, nil, nil, nil, errors.New("compact glb textures: the file must keep all its data in the GLB binary chunk")
	}
	roles := glbImageRoles(doc, len(images))
	toKTX2 := opts.Format == TextureFormatKTX2
	var srgb []bool
	if toKTX2 {
		srgb = GLBImageSRGB(doc, len(images))
	}

	type view struct {
		buffer, offset, length int
		extensions             bool
	}
	views := make([]view, len(bufferViews))
	for i, bv := range bufferViews {
		var v struct {
			Buffer     int             `json:"buffer"`
			ByteOffset int             `json:"byteOffset"`
			ByteLength int             `json:"byteLength"`
			Extensions json.RawMessage `json:"extensions"`
		}
		raw, _ := json.Marshal(bv)
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("compact glb textures: bufferViews[%d]: %w", i, err)
		}
		if v.Buffer != 0 || v.ByteOffset < 0 || v.ByteLength < 0 || v.ByteOffset+v.ByteLength > len(bin) {
			return nil, nil, nil, nil, fmt.Errorf("compact glb textures: bufferViews[%d] lies outside the binary chunk", i)
		}
		views[i] = view{v.Buffer, v.ByteOffset, v.ByteLength, len(v.Extensions) > 0}
		if views[i].extensions {
			return nil, nil, nil, nil, fmt.Errorf("compact glb textures: bufferViews[%d] is compressed, which this rewrite would break", i)
		}
	}
	geometryViews := map[int]bool{}
	for _, a := range accessors {
		if a.BufferView != nil {
			geometryViews[*a.BufferView] = true
		}
	}
	viewImages := map[int]int{}
	for _, im := range images {
		var bv int
		if raw, ok := im["bufferView"]; ok && json.Unmarshal(raw, &bv) == nil {
			viewImages[bv]++
		}
	}

	type job struct {
		image, view int
		name, mime  string
		role        string
		result      []byte
		newMime     string
		from, to    [2]int
		levels      int
		skip        string
		// aa reports that the roughness mips were raised from the paired normal map; aaSkip says why they were not.
		aa     bool
		aaSkip string
	}
	var aaPairs map[int]SpecularAAPair
	if opts.SpecularAA {
		aaPairs, specAA = GLBSpecularAAPairs(doc, len(images))
	}
	// decodeImage decodes image i from its buffer view for the variance of a normal map, or says why it cannot.
	decodeImage := func(i int) (image.Image, string) {
		var bv int
		if raw, ok := images[i]["bufferView"]; !ok || json.Unmarshal(raw, &bv) != nil || bv < 0 || bv >= len(views) {
			return nil, "its normal image is not embedded in a buffer view"
		}
		v := views[bv]
		img, _, err := image.Decode(bytes.NewReader(bin[v.offset : v.offset+v.length]))
		if err != nil {
			return nil, "Kiln cannot decode its normal image"
		}
		return img, ""
	}
	var jobs []*job
	for i, im := range images {
		name := ""
		_ = json.Unmarshal(im["name"], &name)
		var bv int
		raw, ok := im["bufferView"]
		if !ok || json.Unmarshal(raw, &bv) != nil || bv < 0 || bv >= len(views) {
			skips = append(skips, TextureSkip{Image: i, Name: name, Reason: "the image is not embedded in a buffer view"})
			continue
		}
		if geometryViews[bv] || viewImages[bv] > 1 {
			skips = append(skips, TextureSkip{Image: i, Name: name, Reason: "the image shares its buffer view"})
			continue
		}
		mime := ""
		_ = json.Unmarshal(im["mimeType"], &mime)
		if toKTX2 && mime != "image/png" && mime != "image/jpeg" {
			skips = append(skips, TextureSkip{Image: i, Name: name, Reason: "KTX2 conversion takes PNG and JPEG images"})
			continue
		}
		jobs = append(jobs, &job{image: i, view: bv, name: name, mime: mime, role: roles[i]})
	}

	// Each job holds a decoded image and a full-size copy, so at most GOMAXPROCS run at once.
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			v := views[j.view]
			src := bin[v.offset : v.offset+v.length]
			img, _, derr := image.Decode(bytes.NewReader(src))
			if derr != nil {
				j.skip = "Kiln cannot decode " + j.mime + " images"
				return
			}
			bnd := img.Bounds()
			j.from = [2]int{bnd.Dx(), bnd.Dy()}
			w, h := j.from[0], j.from[1]
			if opts.MaxSize > 0 && max(w, h) > opts.MaxSize {
				s := float64(opts.MaxSize) / float64(max(w, h))
				w, h = max(1, int(math.Round(float64(w)*s))), max(1, int(math.Round(float64(h)*s)))
			}
			if toKTX2 {
				w, h = multipleOf4(w, opts.MaxSize), multipleOf4(h, opts.MaxSize)
			}
			j.to = [2]int{w, h}
			// keep writes each image in its own format; only an explicit jpeg falls back to PNG for normal maps and images with alpha.
			format := opts.Format
			if format == "" || format == TextureFormatKeep {
				format = TextureFormatPNG
				if j.mime == "image/jpeg" {
					format = TextureFormatJPEG
				}
			} else if format == TextureFormatJPEG && (j.role == "normal" || !opaqueImage(img)) {
				format = TextureFormatPNG
			}
			resized := w != j.from[0] || h != j.from[1]
			if !toKTX2 && !resized && (format == TextureFormatJPEG) == (j.mime == "image/jpeg") {
				j.skip = "unchanged"
				return
			}
			dst := image.NewNRGBA(image.Rect(0, 0, w, h))
			if resized {
				draw.CatmullRom.Scale(dst, dst.Bounds(), img, bnd, draw.Src, nil)
				if j.role == "normal" {
					renormalizeNormalMap(dst)
				}
			} else {
				draw.Draw(dst, dst.Bounds(), img, bnd.Min, draw.Src)
			}
			if opts.Format == TextureFormatJPEG && format == TextureFormatJPEG && !opaqueNRGBA(dst) {
				format = TextureFormatPNG
			}
			if toKTX2 {
				var data []byte
				var err error
				if pair, ok := aaPairs[j.image]; ok {
					data, err = specularAAKTX2(dst, srgb[j.image], pair, decodeImage, &j.aa, &j.aaSkip)
				} else {
					data, err = mediacore.EncodeBasisKTX2(dst, srgb[j.image], opts.KTX2Mipmaps)
				}
				if err != nil {
					j.skip = err.Error()
					return
				}
				j.result, j.newMime, j.levels = data, "image/ktx2", 1
				if opts.KTX2Mipmaps {
					j.levels = ktx2.MipLevelCount(w, h)
				}
				return
			}
			var buf bytes.Buffer
			if format == TextureFormatJPEG {
				if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
					j.skip = err.Error()
					return
				}
				j.newMime = "image/jpeg"
			} else {
				if err := png.Encode(&buf, dst); err != nil {
					j.skip = err.Error()
					return
				}
				j.newMime = "image/png"
			}
			j.result = buf.Bytes()
		})
	}
	wg.Wait()

	replaced := map[int][]byte{}
	basisImages := map[int]bool{}
	if opts.SpecularAA {
		applied, why := map[int]bool{}, map[int]string{}
		for _, j := range jobs {
			applied[j.image] = j.aa && j.result != nil
			why[j.image] = j.aaSkip
			if j.result == nil && j.skip != "" {
				why[j.image] = "its metallic-roughness image was kept: " + j.skip
			}
		}
		for _, s := range skips {
			why[s.Image] = "its metallic-roughness image was kept: " + s.Reason
		}
		for i := range specAA {
			if m := &specAA[i]; m.Reason == "" && !applied[m.Roughness] {
				m.Reason = why[m.Roughness]
				if m.Reason == "" {
					m.Reason = "its metallic-roughness image was not rewritten"
				}
			}
		}
	}
	for _, j := range jobs {
		if j.result == nil {
			if j.skip != "unchanged" {
				skips = append(skips, TextureSkip{Image: j.image, Name: j.name, Reason: j.skip})
			}
			continue
		}
		replaced[j.view] = j.result
		mt, _ := json.Marshal(j.newMime)
		images[j.image]["mimeType"] = mt
		change := TextureChange{
			Image: j.image, Name: j.name, Role: j.role, From: j.from, To: j.to, MimeType: j.newMime,
			BytesBefore: views[j.view].length, BytesAfter: len(j.result),
		}
		if toKTX2 {
			basisImages[j.image] = true
			change.ColorSpace, change.Levels = "linear", j.levels
			if srgb[j.image] {
				change.ColorSpace = "srgb"
			}
		}
		changes = append(changes, change)
	}
	if len(replaced) == 0 {
		return glb, changes, skips, specAA, nil
	}
	if len(basisImages) > 0 {
		if err := selectBasisImages(doc, basisImages); err != nil {
			return nil, nil, nil, nil, err
		}
	}

	// Repack every view in order, 4-byte aligned, so the binary chunk holds the new images and no gaps where the old ones were.
	var nb []byte
	for i, v := range views {
		for len(nb)%4 != 0 {
			nb = append(nb, 0)
		}
		data := bin[v.offset : v.offset+v.length]
		if r, ok := replaced[i]; ok {
			data = r
		}
		off, _ := json.Marshal(len(nb))
		bufferViews[i]["byteOffset"] = off
		bl, _ := json.Marshal(len(data))
		bufferViews[i]["byteLength"] = bl
		nb = append(nb, data...)
	}
	bl, _ := json.Marshal(len(nb))
	buffers[0]["byteLength"] = bl
	for key, v := range map[string]any{"images": images, "bufferViews": bufferViews, "buffers": buffers} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		doc[key] = raw
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return packGLB(jb, nb), changes, skips, specAA, nil
}

// glbImageRoles maps each image index to how the materials sample it through their textures: one of the core material slots when every use agrees, else other. KHR_materials_clearcoat's normal map counts as a normal map, so a glb whose writer kept clearcoat is resized correctly; other extension maps do not count.
func glbImageRoles(doc map[string]json.RawMessage, n int) []string {
	slotRoles := map[string]string{
		"baseColorTexture":         "baseColor",
		"metallicRoughnessTexture": "metallicRoughness",
		"normalTexture":            "normal",
		"occlusionTexture":         "occlusion",
		"emissiveTexture":          "emissive",
		"clearcoatNormalTexture":   "normal",
	}
	roles := make([]string, n)
	for i, use := range GLBImageUses(doc, n) {
		for _, slot := range use.Slots {
			switch r := slotRoles[slot]; {
			case r == "":
			case roles[i] == "", roles[i] == r:
				roles[i] = r
			default:
				roles[i] = "other"
			}
		}
		if roles[i] == "" {
			roles[i] = "other"
		}
	}
	return roles
}

// multipleOf4 rounds a KTX2 side n to the nearest multiple of 4, at least 4 and, when maxSize caps it, not over the cap.
func multipleOf4(n, maxSize int) int {
	m := (n + 2) / 4 * 4
	if maxSize > 0 && m > maxSize {
		m = maxSize / 4 * 4
	}
	return max(4, m)
}

// selectBasisImages points every texture whose source is one of images at it through KHR_texture_basisu instead and declares the extension used and required, since core glTF loaders cannot read a KTX2 source.
func selectBasisImages(doc map[string]json.RawMessage, images map[int]bool) error {
	var textures []map[string]json.RawMessage
	if err := json.Unmarshal(doc["textures"], &textures); err != nil {
		return fmt.Errorf("compact glb textures: textures: %w", err)
	}
	for i, tex := range textures {
		var src int
		if raw, ok := tex["source"]; !ok || json.Unmarshal(raw, &src) != nil || !images[src] {
			continue
		}
		exts := map[string]json.RawMessage{}
		if raw, ok := tex["extensions"]; ok {
			if err := json.Unmarshal(raw, &exts); err != nil {
				return fmt.Errorf("compact glb textures: textures[%d].extensions: %w", i, err)
			}
		}
		exts["KHR_texture_basisu"] = json.RawMessage(fmt.Sprintf(`{"source":%d}`, src))
		raw, _ := json.Marshal(exts)
		tex["extensions"] = raw
		delete(tex, "source")
	}
	raw, err := json.Marshal(textures)
	if err != nil {
		return err
	}
	doc["textures"] = raw
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		var names []string
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, &names); err != nil {
				return fmt.Errorf("compact glb textures: %s: %w", key, err)
			}
		}
		if !slices.Contains(names, "KHR_texture_basisu") {
			names = append(names, "KHR_texture_basisu")
		}
		doc[key], _ = json.Marshal(names)
	}
	return nil
}

// GLBImageSRGB reports for each image whether it holds color, and so is encoded with the sRGB transfer function: an image a color slot samples (base color, emissive, and the *ColorTexture maps of material extensions such as sheen and specular), or one no data slot samples, as NSGo Game's model packer decides.
func GLBImageSRGB(doc map[string]json.RawMessage, n int) []bool {
	out := make([]bool, n)
	for i, use := range GLBImageUses(doc, n) {
		color, data := false, false
		for _, slot := range use.Slots {
			if GLBColorSlot(slot) {
				color = true
			} else {
				data = true
			}
		}
		out[i] = color || !data
	}
	return out
}

// GLBColorSlot reports whether a material slot named as in GLBImageUse.Slots samples color: base color, emissive, or an extension's *ColorTexture map.
func GLBColorSlot(slot string) bool {
	return slot == "baseColorTexture" || slot == "emissiveTexture" || strings.HasSuffix(slot, "ColorTexture")
}

// GLBImageUse records how the materials of a glTF document sample one image.
type GLBImageUse struct {
	// Slots are the material slots that sample the image, sorted and without repeats, named by their glTF keys: baseColorTexture, metallicRoughnessTexture, normalTexture, occlusionTexture, emissiveTexture, or a material extension's *Texture key such as clearcoatNormalTexture.
	Slots []string `json:"slots,omitempty"`
	// Alpha reports that a material blending or masking by alpha (alphaMode BLEND or MASK) samples the image as its base color.
	Alpha bool `json:"alpha,omitempty"`
}

// GLBImageUses reports for each of the n images of the glTF document doc which material slots sample it through its textures.
func GLBImageUses(doc map[string]json.RawMessage, n int) []GLBImageUse {
	var textures []struct {
		Source *int `json:"source"`
	}
	_ = json.Unmarshal(doc["textures"], &textures)
	type ref struct {
		Index *int `json:"index"`
	}
	var materials []struct {
		PBR *struct {
			BaseColor         *ref `json:"baseColorTexture"`
			MetallicRoughness *ref `json:"metallicRoughnessTexture"`
		} `json:"pbrMetallicRoughness"`
		Normal     *ref                                  `json:"normalTexture"`
		Occlusion  *ref                                  `json:"occlusionTexture"`
		Emissive   *ref                                  `json:"emissiveTexture"`
		AlphaMode  string                                `json:"alphaMode"`
		Extensions map[string]map[string]json.RawMessage `json:"extensions"`
	}
	_ = json.Unmarshal(doc["materials"], &materials)
	uses := make([]GLBImageUse, n)
	mark := func(r *ref, slot string) int {
		if r == nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(textures) {
			return -1
		}
		src := textures[*r.Index].Source
		if src == nil || *src < 0 || *src >= n {
			return -1
		}
		if !slices.Contains(uses[*src].Slots, slot) {
			uses[*src].Slots = append(uses[*src].Slots, slot)
		}
		return *src
	}
	for _, m := range materials {
		if m.PBR != nil {
			if i := mark(m.PBR.BaseColor, "baseColorTexture"); i >= 0 && (m.AlphaMode == "BLEND" || m.AlphaMode == "MASK") {
				uses[i].Alpha = true
			}
			mark(m.PBR.MetallicRoughness, "metallicRoughnessTexture")
		}
		mark(m.Normal, "normalTexture")
		mark(m.Occlusion, "occlusionTexture")
		mark(m.Emissive, "emissiveTexture")
		for _, ext := range m.Extensions {
			for key, raw := range ext {
				var r ref
				if !strings.HasSuffix(key, "Texture") || json.Unmarshal(raw, &r) != nil {
					continue
				}
				mark(&r, key)
			}
		}
	}
	for i := range uses {
		slices.Sort(uses[i].Slots)
	}
	return uses
}

// renormalizeNormalMap rescales each texel of a tangent-space normal map to a unit vector, which averaging neighbours in a resize shortens.
func renormalizeNormalMap(m *image.NRGBA) {
	for i := 0; i+3 < len(m.Pix); i += 4 {
		x := float64(m.Pix[i])/127.5 - 1
		y := float64(m.Pix[i+1])/127.5 - 1
		z := float64(m.Pix[i+2])/127.5 - 1
		l := math.Sqrt(x*x + y*y + z*z)
		if l < 1e-6 {
			continue
		}
		m.Pix[i] = uint8(math.Round((x/l + 1) * 127.5))
		m.Pix[i+1] = uint8(math.Round((y/l + 1) * 127.5))
		m.Pix[i+2] = uint8(math.Round((z/l + 1) * 127.5))
	}
}

// opaqueImage reports whether every pixel of m is fully opaque.
func opaqueImage(m image.Image) bool {
	if o, ok := m.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := m.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

func opaqueNRGBA(m *image.NRGBA) bool {
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] != 0xff {
			return false
		}
	}
	return true
}

// specularAAKTX2 encodes the metallic-roughness image mr as a KTX2 mip chain whose green (roughness) channel media.ApplySpecularAA raises from the paired normal map, setting *applied, or encodes it plainly with the reason in *skip when the normal map cannot be decoded.
func specularAAKTX2(mr *image.NRGBA, srgb bool, pair SpecularAAPair, decode func(int) (image.Image, string), applied *bool, skip *string) ([]byte, error) {
	normal, reason := decode(pair.Normal)
	if normal == nil {
		*skip = reason
		return mediacore.EncodeBasisKTX2(mr, srgb, true)
	}
	levels := ktx2.GenerateMipmaps(mr, srgb)
	if _, err := mediatexspecaa.ApplySpecularAA(levels, normal, mediacore.SpecularAAOptions{Channel: 1, Strength: 1, NormalScale: pair.Scale, Wrap: true}); err != nil {
		return nil, err
	}
	*applied = true
	return mediacore.EncodeBasisKTX2Levels(levels, srgb)
}
