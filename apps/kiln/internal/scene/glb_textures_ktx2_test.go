package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/ktx2"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/texsample"
)

// ktx2TestGLB packs a glTF whose material samples a base colour, a normal map, one ORM image as both metallic-roughness and occlusion, an emissive map whose 30x18 sides are not multiples of 4, and a sheen colour map, each a PNG in its own buffer view.
func ktx2TestGLB(t *testing.T) ([]byte, []*image.NRGBA) {
	t.Helper()
	fill := func(w, h int, f func(x, y int) color.NRGBA) *image.NRGBA {
		m := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				m.SetNRGBA(x, y, f(x, y))
			}
		}
		return m
	}
	imgs := []*image.NRGBA{
		fill(32, 32, func(x, y int) color.NRGBA { return color.NRGBA{uint8(x * 8), uint8(y * 8), 120, 255} }),
		fill(32, 32, func(x, y int) color.NRGBA { return color.NRGBA{uint8(96 + x*2), uint8(96 + y*2), 230, 255} }),
		fill(32, 32, func(x, y int) color.NRGBA { return color.NRGBA{255, uint8(40 + x*6), uint8(y * 7), 255} }),
		fill(30, 18, func(x, y int) color.NRGBA { return color.NRGBA{uint8(x * 8), 200, uint8(y * 14), 255} }),
		fill(16, 16, func(x, y int) color.NRGBA { return color.NRGBA{200, uint8(x * 16), 60, 255} }),
	}
	var bin []byte
	var images, views, textures []string
	for i, m := range imgs {
		var buf bytes.Buffer
		if err := png.Encode(&buf, m); err != nil {
			t.Fatal(err)
		}
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		views = append(views, fmt.Sprintf(`{"buffer":0,"byteOffset":%d,"byteLength":%d}`, len(bin), buf.Len()))
		bin = append(bin, buf.Bytes()...)
		images = append(images, fmt.Sprintf(`{"bufferView":%d,"mimeType":"image/png"}`, i))
		textures = append(textures, fmt.Sprintf(`{"sampler":0,"source":%d}`, i))
	}
	js := fmt.Sprintf(`{"asset":{"version":"2.0"},"extensionsUsed":["KHR_materials_sheen"],"buffers":[{"byteLength":%d}],"bufferViews":[%s],"images":[%s],"samplers":[{"minFilter":9987}],"textures":[%s],
		"materials":[{"pbrMetallicRoughness":{"baseColorTexture":{"index":0},"metallicRoughnessTexture":{"index":2}},"normalTexture":{"index":1},"occlusionTexture":{"index":2},"emissiveTexture":{"index":3},
		"extensions":{"KHR_materials_sheen":{"sheenColorTexture":{"index":4}}}}]}`,
		len(bin), strings.Join(views, ","), strings.Join(images, ","), strings.Join(textures, ","))
	return packGLB([]byte(js), bin), imgs
}

func TestCompactGLBTexturesKTX2(t *testing.T) {
	glb, srcs := ktx2TestGLB(t)
	opts := TextureCompactOptions{Format: TextureFormatKTX2, KTX2Mipmaps: true}
	out, changes, skips, err := CompactGLBTextures(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(skips) != 0 || len(changes) != len(srcs) {
		t.Fatalf("changes %+v, skips %+v, want every image converted", changes, skips)
	}
	again, _, _, err := CompactGLBTextures(glb, opts)
	if err != nil || !bytes.Equal(out, again) {
		t.Fatalf("a second conversion differs (err %v)", err)
	}

	jLen := int(binary.LittleEndian.Uint32(out[12:16]))
	var doc struct {
		ExtensionsUsed     []string `json:"extensionsUsed"`
		ExtensionsRequired []string `json:"extensionsRequired"`
		Images             []struct {
			BufferView int    `json:"bufferView"`
			MimeType   string `json:"mimeType"`
		} `json:"images"`
		BufferViews []struct {
			ByteOffset int `json:"byteOffset"`
			ByteLength int `json:"byteLength"`
		} `json:"bufferViews"`
		Textures []struct {
			Source     *int `json:"source"`
			Extensions struct {
				Basis *struct {
					Source int `json:"source"`
				} `json:"KHR_texture_basisu"`
			} `json:"extensions"`
		} `json:"textures"`
	}
	if err := json.Unmarshal(out[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(doc.ExtensionsUsed, "KHR_texture_basisu") || !slices.Contains(doc.ExtensionsUsed, "KHR_materials_sheen") || !slices.Equal(doc.ExtensionsRequired, []string{"KHR_texture_basisu"}) {
		t.Fatalf("extensionsUsed %v, extensionsRequired %v", doc.ExtensionsUsed, doc.ExtensionsRequired)
	}
	bin := out[20+jLen+8:]

	// UASTC is lossy: a decoded texel stays within maxDiff of the source per channel and the mean error within meanDiff.
	const maxDiff, meanDiff = 16, 3.0
	srgbWant := []bool{true, false, false, true, true}
	for i, tex := range doc.Textures {
		if tex.Source != nil || tex.Extensions.Basis == nil || tex.Extensions.Basis.Source != i {
			t.Fatalf("textures[%d] = %+v, want only a KHR_texture_basisu source %d", i, tex, i)
		}
		im := doc.Images[i]
		if im.MimeType != "image/ktx2" {
			t.Fatalf("images[%d] is %s", i, im.MimeType)
		}
		v := doc.BufferViews[im.BufferView]
		data := bin[v.ByteOffset : v.ByteOffset+v.ByteLength]
		tx, err := ktx2.Decode(data)
		if err != nil {
			t.Fatalf("images[%d]: %v", i, err)
		}
		w, h := srcs[i].Bounds().Dx(), srcs[i].Bounds().Dy()
		if i == 3 {
			w, h = 32, 20
		}
		if tx.Format != ktx2.FormatUASTC || tx.Width != w || tx.Height != h || tx.Width%4 != 0 || tx.Height%4 != 0 {
			t.Fatalf("images[%d] is %s %dx%d, want UASTC %dx%d", i, tx.Format, tx.Width, tx.Height, w, h)
		}
		if tx.Header.SupercompressionScheme != ktx2.SupercompressionNone || tx.Header.VkFormat != 0 {
			t.Errorf("images[%d] supercompression %d vkFormat %d, want 0 and 0", i, tx.Header.SupercompressionScheme, tx.Header.VkFormat)
		}
		if levels := ktx2.MipLevelCount(w, h); len(tx.Levels) != levels || changes[i].Levels != levels {
			t.Errorf("images[%d] has %d levels (report %d), want %d", i, len(tx.Levels), changes[i].Levels, levels)
		}
		primaries, space := uint8(0), "linear"
		if srgbWant[i] {
			primaries, space = ktx2.DFDPrimariesBT709, "srgb"
		}
		if tx.SRGB != srgbWant[i] || tx.DFD.ColorPrimaries != primaries || changes[i].ColorSpace != space {
			t.Errorf("images[%d] sRGB %v primaries %d (report %s), want %v %d %s", i, tx.SRGB, tx.DFD.ColorPrimaries, changes[i].ColorSpace, srgbWant[i], primaries, space)
		}
		if i == 3 {
			continue
		}
		dec, err := texsample.DecodeKTX2(data, 0)
		if err != nil {
			t.Fatal(err)
		}
		worst, sum := 0, 0
		for p := range dec.Pix {
			d := int(dec.Pix[p]) - int(srcs[i].Pix[p])
			d = max(d, -d)
			worst, sum = max(worst, d), sum+d
		}
		if mean := float64(sum) / float64(len(dec.Pix)); worst > maxDiff || mean > meanDiff {
			t.Errorf("images[%d] decodes %d off at worst, %.2f on average, want at most %d and %.1f", i, worst, mean, maxDiff, meanDiff)
		}
	}

	// Without mips each image keeps its base level only.
	flat, changes, _, err := CompactGLBTextures(glb, TextureCompactOptions{Format: TextureFormatKTX2})
	if err != nil {
		t.Fatal(err)
	}
	if changes[0].Levels != 1 || len(flat) >= len(out) {
		t.Errorf("without mips: levels %d, %d bytes against %d with them", changes[0].Levels, len(flat), len(out))
	}
	// A converted file is not converted again.
	if _, changes, skips, err := CompactGLBTextures(out, opts); err != nil || len(changes) != 0 || len(skips) != len(srcs) {
		t.Errorf("reconverting: changes %d, skips %d, err %v", len(changes), len(skips), err)
	}
}

func TestMultipleOf4(t *testing.T) {
	for _, c := range [][3]int{{30, 0, 32}, {18, 0, 20}, {17, 0, 16}, {1, 0, 4}, {64, 0, 64}, {18, 18, 16}, {16, 16, 16}} {
		if got := multipleOf4(c[0], c[1]); got != c[2] {
			t.Errorf("multipleOf4(%d, %d) = %d, want %d", c[0], c[1], got, c[2])
		}
	}
}
