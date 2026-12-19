package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/ktx2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatexspecaa"
)

// specAATestGLB packs imgs as PNGs, each in its own buffer view and texture, under the given materials JSON array.
func specAATestGLB(t *testing.T, imgs []*image.NRGBA, materials string) []byte {
	t.Helper()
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
	js := fmt.Sprintf(`{"asset":{"version":"2.0"},"buffers":[{"byteLength":%d}],"bufferViews":[%s],"images":[%s],"samplers":[{"minFilter":9987}],"textures":[%s],"materials":%s}`,
		len(bin), strings.Join(views, ","), strings.Join(images, ","), strings.Join(textures, ","), materials)
	return packGLB([]byte(js), bin)
}

func specAAFillImage(w, h int, f func(x, y int) color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.SetNRGBA(x, y, f(x, y))
		}
	}
	return m
}

// specAAGLBImages decodes the KTX2 image i of a binary glTF CompactGLBTextures wrote.
func specAAGLBImage(t *testing.T, glb []byte, i int) []byte {
	t.Helper()
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	var doc struct {
		Images      []struct{ BufferView int } `json:"images"`
		BufferViews []struct {
			ByteOffset int `json:"byteOffset"`
			ByteLength int `json:"byteLength"`
		} `json:"bufferViews"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	bin := glb[20+jLen+8:]
	v := doc.BufferViews[doc.Images[i].BufferView]
	return bin[v.ByteOffset : v.ByteOffset+v.ByteLength]
}

func TestCompactGLBTexturesSpecularAA(t *testing.T) {
	const theta = 0.35
	enc := func(x, z float64) color.NRGBA {
		return color.NRGBA{uint8(math.Round((x + 1) * 127.5)), 128, uint8(math.Round((z + 1) * 127.5)), 255}
	}
	bumpy := specAAFillImage(32, 32, func(x, y int) color.NRGBA {
		if (x+y)%2 == 0 {
			return enc(math.Sin(theta), math.Cos(theta))
		}
		return enc(-math.Sin(theta), math.Cos(theta))
	})
	orm := specAAFillImage(32, 32, func(x, y int) color.NRGBA { return color.NRGBA{255, 90, uint8(x * 4), 255} })
	other := specAAFillImage(32, 32, func(x, y int) color.NRGBA { return color.NRGBA{255, 90, 10, 255} })
	imgs := []*image.NRGBA{orm, bumpy, other}
	// Material 0 pairs ORM 0 with normal 1; material 1 samples image 2 through another UV set than its normal map; material 2 has no normal map.
	materials := `[{"name":"bumpy","pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":0}},"normalTexture":{"index":1},"occlusionTexture":{"index":0}},
		{"name":"uv1","pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":2,"texCoord":1}},"normalTexture":{"index":1}},
		{"name":"plain","pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":2}}}]`
	glb := specAATestGLB(t, imgs, materials)

	opts := TextureCompactOptions{Format: TextureFormatKTX2, KTX2Mipmaps: true}
	plainOut, _, _, specAA, err := CompactGLBTextures(glb, opts)
	if err != nil || specAA != nil {
		t.Fatalf("without -specular-aa: %v, %v", err, specAA)
	}
	opts.SpecularAA = true
	out, changes, _, specAA, err := CompactGLBTextures(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 3 {
		t.Fatalf("changed %d images, want 3", len(changes))
	}
	want := []SpecularAAMaterial{
		{Material: 0, Name: "bumpy", Roughness: 0, Normal: 1},
		{Material: 1, Name: "uv1", Roughness: 2, Normal: 1, Reason: "its normal and metallic-roughness textures use different UVs"},
		{Material: 2, Name: "plain", Roughness: 2, Normal: -1, Reason: "it has no normal texture"},
	}
	if fmt.Sprint(specAA) != fmt.Sprint(want) {
		t.Fatalf("materials\n got %+v\nwant %+v", specAA, want)
	}

	// The skipped image and the normal map are written as without the flag.
	for _, i := range []int{1, 2} {
		if !bytes.Equal(specAAGLBImage(t, out, i), specAAGLBImage(t, plainOut, i)) {
			t.Fatalf("image %d changed", i)
		}
	}

	// The paired image carries the raised mips: decode each level and compare with the chain built directly.
	data := specAAGLBImage(t, out, 0)
	levels := ktx2.GenerateMipmaps(orm, false)
	if _, err := mediatexspecaa.ApplySpecularAA(levels, bumpy, mediacore.SpecularAAOptions{Channel: 1, Strength: 1, Wrap: true}); err != nil {
		t.Fatal(err)
	}
	plainData := specAAGLBImage(t, plainOut, 0)
	r := 90.0 / 255
	sigma2 := (1 - math.Cos(theta)) / math.Cos(theta)
	toksvig := math.Pow(math.Pow(r, 4)+2*sigma2, 0.25)
	for lvl := range levels {
		got, err := ktx2.DecodeRGBA(data, lvl)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := ktx2.DecodeRGBA(plainData, lvl)
		if err != nil {
			t.Fatal(err)
		}
		for p := 0; p < len(got.Pix); p++ {
			if d := int(got.Pix[p]) - int(levels[lvl].Pix[p]); d < -3 || d > 3 {
				t.Fatalf("level %d byte %d: decoded %d, built %d", lvl, p, got.Pix[p], levels[lvl].Pix[p])
			}
			if lvl == 0 && got.Pix[p] != plain.Pix[p] {
				t.Fatalf("mip 0 byte %d changed", p)
			}
		}
		if lvl > 0 {
			g := float64(got.Pix[1]) / 255
			if math.Abs(g-toksvig) > 3.0/255 {
				t.Fatalf("level %d roughness %.4f, want Toksvig %.4f", lvl, g, toksvig)
			}
			if got.Pix[1] <= plain.Pix[1] {
				t.Fatalf("level %d roughness %d not above %d", lvl, got.Pix[1], plain.Pix[1])
			}
		}
	}

	again, _, _, _, err := CompactGLBTextures(glb, opts)
	if err != nil || !bytes.Equal(again, out) {
		t.Fatalf("second run differs (%v)", err)
	}

	if _, _, _, _, err := CompactGLBTextures(glb, TextureCompactOptions{Format: TextureFormatKTX2, SpecularAA: true}); err == nil {
		t.Fatal("-specular-aa without mipmaps: no error")
	}
}

func TestGLBSpecularAAPairsConflicts(t *testing.T) {
	doc := map[string]json.RawMessage{
		"textures": json.RawMessage(`[{"source":0},{"source":1},{"source":2},{"source":3}]`),
		"materials": json.RawMessage(`[
			{"pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":0}},"normalTexture":{"index":1}},
			{"pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":0}},"normalTexture":{"index":2}},
			{"pbrMetallicRoughness":{"baseColorTexture":{"index":3},"metallicRoughnessTexture":{"index":3}},"normalTexture":{"index":1}},
			{"pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":2,"extensions":{"KHR_texture_transform":{"scale":[2,2]}}}},"normalTexture":{"index":1}},
			{"normalTexture":{"index":1}}]`),
	}
	pairs, mats := GLBSpecularAAPairs(doc, 4)
	if len(pairs) != 0 {
		t.Fatalf("pairs %v, want none", pairs)
	}
	want := []string{
		"materials sharing its metallic-roughness image use different normal maps",
		"materials sharing its metallic-roughness image use different normal maps",
		"its metallic-roughness image is also sampled as baseColorTexture",
		"its normal and metallic-roughness textures use different UVs",
		"it has no metallic-roughness texture to carry the variance",
	}
	for i, m := range mats {
		if m.Reason != want[i] {
			t.Fatalf("material %d: %q, want %q", i, m.Reason, want[i])
		}
	}
}
