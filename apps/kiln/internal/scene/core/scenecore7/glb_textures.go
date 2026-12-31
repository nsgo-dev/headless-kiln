package scenecore7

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
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"golang.org/x/image/draw"
)

// CompactGLBTextures downsizes and re-encodes the images embedded in the binary glTF glb as opts asks and repacks its binary chunk, leaving everything else in the file as it was. Images it cannot decode, such as KTX2, or that share a buffer view with geometry are reported in skips and kept. Normal maps are renormalised after resizing so their vectors stay unit length. With opts.SpecularAA, specAA lists every material with a metallic-roughness or normal texture and whether its roughness mips were raised.
func CompactGLBTextures(glb []byte, opts scenecore4.TextureCompactOptions) (out []byte, changes []scenecore2.TextureChange, skips []scenecore2.TextureSkip, specAA []scenecore2.SpecularAAMaterial, err error) {
	if !opts.Active() {
		return glb, nil, nil, nil, nil
	}
	if opts.SpecularAA && (opts.Format != scenecore2.TextureFormatKTX2 || !opts.KTX2Mipmaps) {
		return nil, nil, nil, nil, errors.New("compact glb textures: specular anti-aliasing needs KTX2 textures with mipmaps")
	}
	switch opts.Format {
	case "", scenecore2.TextureFormatKeep, scenecore2.TextureFormatPNG, scenecore2.TextureFormatJPEG, scenecore2.TextureFormatAuto, scenecore2.TextureFormatKTX2:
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
	roles := scenecore6.GlbImageRoles(doc, len(images))
	toKTX2 := opts.Format == scenecore2.TextureFormatKTX2
	var srgb []bool
	if toKTX2 {
		srgb = scenecore6.GLBImageSRGB(doc, len(images))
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
	var aaPairs map[int]scenecore2.SpecularAAPair
	if opts.SpecularAA {
		aaPairs, specAA = scenecore6.GLBSpecularAAPairs(doc, len(images))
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
			skips = append(skips, scenecore2.TextureSkip{Image: i, Name: name, Reason: "the image is not embedded in a buffer view"})
			continue
		}
		if geometryViews[bv] || viewImages[bv] > 1 {
			skips = append(skips, scenecore2.TextureSkip{Image: i, Name: name, Reason: "the image shares its buffer view"})
			continue
		}
		mime := ""
		_ = json.Unmarshal(im["mimeType"], &mime)
		if toKTX2 && mime != "image/png" && mime != "image/jpeg" {
			skips = append(skips, scenecore2.TextureSkip{Image: i, Name: name, Reason: "KTX2 conversion takes PNG and JPEG images"})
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
			limit := opts.MaxSize
			if d := opts.MaxSizeData; d > 0 && (limit == 0 || d < limit) && !scenecore6.ColorImageRole(j.role) {
				limit = d
			}
			if limit > 0 && max(w, h) > limit {
				s := float64(limit) / float64(max(w, h))
				w, h = max(1, int(math.Round(float64(w)*s))), max(1, int(math.Round(float64(h)*s)))
			}
			if opts.PowerOfTwo {
				w, h = floorPowerOfTwo(w), floorPowerOfTwo(h)
			}
			if toKTX2 {
				w, h = scenecore2.MultipleOf4(w, limit), scenecore2.MultipleOf4(h, limit)
			}
			j.to = [2]int{w, h}
			// keep writes each image in its own format; only an explicit jpeg falls back to PNG for normal maps and images with alpha.
			format := opts.Format
			if format == "" || format == scenecore2.TextureFormatKeep {
				format = scenecore2.TextureFormatPNG
				if j.mime == "image/jpeg" {
					format = scenecore2.TextureFormatJPEG
				}
			} else if format == scenecore2.TextureFormatAuto {
				format = scenecore2.TextureFormatPNG
				if scenecore6.ColorImageRole(j.role) && scenecore2.OpaqueImage(img) {
					format = scenecore2.TextureFormatJPEG
				}
			} else if format == scenecore2.TextureFormatJPEG && (j.role == "normal" || !scenecore2.OpaqueImage(img)) {
				format = scenecore2.TextureFormatPNG
			}
			resized := w != j.from[0] || h != j.from[1]
			if !toKTX2 && !resized && (format == scenecore2.TextureFormatJPEG) == (j.mime == "image/jpeg") {
				j.skip = "unchanged"
				return
			}
			dst := image.NewNRGBA(image.Rect(0, 0, w, h))
			if resized {
				draw.CatmullRom.Scale(dst, dst.Bounds(), img, bnd, draw.Src, nil)
				if j.role == "normal" {
					scenecore2.RenormalizeNormalMap(dst)
				}
			} else {
				draw.Draw(dst, dst.Bounds(), img, bnd.Min, draw.Src)
			}
			if (opts.Format == scenecore2.TextureFormatJPEG || opts.Format == scenecore2.TextureFormatAuto) && format == scenecore2.TextureFormatJPEG && !scenecore2.OpaqueNRGBA(dst) {
				format = scenecore2.TextureFormatPNG
			}
			if toKTX2 {
				var data []byte
				var err error
				if pair, ok := aaPairs[j.image]; ok {
					data, err = scenecore4.SpecularAAKTX2(dst, srgb[j.image], pair, decodeImage, &j.aa, &j.aaSkip)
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
			if format == scenecore2.TextureFormatJPEG {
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
				skips = append(skips, scenecore2.TextureSkip{Image: j.image, Name: j.name, Reason: j.skip})
			}
			continue
		}
		replaced[j.view] = j.result
		mt, _ := json.Marshal(j.newMime)
		images[j.image]["mimeType"] = mt
		change := scenecore2.TextureChange{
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
		if err := scenecore2.SelectBasisImages(doc, basisImages); err != nil {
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
	return scenecore1.PackGLB(jb, nb), changes, skips, specAA, nil
}

// floorPowerOfTwo returns the largest power of two at most n, and 1 for n below 2.
func floorPowerOfTwo(n int) int {
	p := 1
	for p*2 <= n {
		p *= 2
	}
	return p
}
