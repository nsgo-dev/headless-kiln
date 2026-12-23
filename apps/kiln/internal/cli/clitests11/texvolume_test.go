package clitests11

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func runTexvolume(t *testing.T, args ...string) clitintmask.TexvolumeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"gen", "tex", "volume", "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc clitintmask.TexvolumeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func readTexvolumeMeta(t *testing.T, path string) (clitintmask.TexvolumeMeta, []byte) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var meta clitintmask.TexvolumeMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	return meta, raw
}

func TestTexvolumeNubis(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "clouds")
	doc := runTexvolume(t, "-resolution", "32", "-frequency", "4", "-octaves", "2", "-seed", "5", "-o", out, "-weather", filepath.Join(dir, "weather.png"), "-weather-size", "32")
	if !doc.OK || len(doc.Files) != 3 || doc.Weather == "" {
		t.Fatalf("doc %+v", doc)
	}
	meta, raw := readTexvolumeMeta(t, doc.Meta)

	// The descriptor round-trips: decoding and encoding it again gives the same bytes.
	again, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(again, '\n'), raw) {
		t.Fatalf("volume.json does not round-trip:\n%s\nvs\n%s", raw, again)
	}

	var names []string
	for _, tex := range meta.Textures {
		names = append(names, tex.Name)
	}
	if !slices.Equal(names, []string{"shape", "detail", "curl"}) || meta.Weather == nil || meta.Weather.File != "../weather.png" {
		t.Fatalf("textures %v weather %+v", names, meta.Weather)
	}
	shape, detail, curl := meta.Textures[0], meta.Textures[1], meta.Textures[2]
	if shape.Resolution != [3]int{32, 32, 32} || detail.Resolution != [3]int{8, 8, 8} || curl.Resolution != [3]int{32, 32, 1} {
		t.Fatalf("resolutions %v %v %v", shape.Resolution, detail.Resolution, curl.Resolution)
	}
	var shapeNoise []string
	var shapeFreq []int
	for _, ch := range shape.Channels {
		shapeNoise = append(shapeNoise, ch.Noise)
		shapeFreq = append(shapeFreq, ch.Frequency)
	}
	if !slices.Equal(shapeNoise, []string{"perlin-worley", "worley", "worley", "worley"}) || !slices.Equal(shapeFreq, []int{4, 4, 8, 16}) {
		t.Fatalf("shape channels %+v", shape.Channels)
	}
	// 16 cells across 32 voxels keep two voxels a cell, so A has one octave and the others two.
	if len(shape.Channels[3].Octaves) != 1 || len(shape.Channels[0].Octaves) != 2 || shape.Channels[1].Octaves[1] != [3]int{8, 8, 8} {
		t.Fatalf("shape octaves %+v", shape.Channels)
	}
	if len(detail.Channels) != 3 || detail.Channels[0].Frequency != 1 || detail.Channels[2].Frequency != 4 {
		t.Fatalf("detail channels %+v", detail.Channels)
	}
	if len(curl.Channels) != 3 || curl.Channels[0].Range != [2]int{-1, 1} || curl.Atlas != nil || curl.Encoding.Offset != -1 {
		t.Fatalf("curl %+v", curl)
	}
	if shape.Atlas == nil || shape.Atlas.Columns*shape.Atlas.Rows != 32 || shape.Atlas.TileWidth != 32 {
		t.Fatalf("shape atlas %+v", shape.Atlas)
	}

	// The descriptor alone rebuilds every texture: each channel's noise, octaves and seed regenerate what the atlas holds, within one 16-bit step.
	for _, tex := range meta.Textures {
		img := decodeTestPNG(t, filepath.Join(out, tex.File))
		cols := 1
		if tex.Atlas != nil {
			cols = tex.Atlas.Columns
		}
		nx, ny, nz := tex.Resolution[0], tex.Resolution[1], tex.Resolution[2]
		var want [][]float32
		for i := 0; i < len(tex.Channels); {
			ch := tex.Channels[i]
			n := mediatrimsheet.VolumeNoise{Type: ch.Noise, Octaves: ch.Octaves, Seed: ch.Seed}
			v := n.Fill(tex.Resolution)
			want = append(want, v...)
			i += len(v)
		}
		for k := range nz {
			for j := range ny {
				for i := range nx {
					c := color.NRGBA64Model.Convert(img.At((k%cols)*nx+i, (k/cols)*ny+ny-1-j)).(color.NRGBA64)
					stored := []uint16{c.R, c.G, c.B, c.A}
					if len(want) == 1 {
						stored[0] = color.Gray16Model.Convert(img.At((k%cols)*nx+i, (k/cols)*ny+ny-1-j)).(color.Gray16).Y
					}
					for ch := range want {
						got := float64(stored[ch])*tex.Encoding.Scale + tex.Encoding.Offset
						if d := math.Abs(got - float64(want[ch][(k*ny+j)*nx+i])); d > tex.Encoding.Scale {
							t.Fatalf("%s voxel (%d %d %d) channel %d: atlas %v, noise %v", tex.Name, i, j, k, ch, got, want[ch][(k*ny+j)*nx+i])
						}
					}
				}
			}
		}
	}
	if w := decodeTestPNG(t, doc.Weather); w.Bounds().Dx() != 32 {
		t.Fatalf("weather %v", w.Bounds())
	}

	// The same seed gives the same bytes and another seed other noise.
	out2 := filepath.Join(dir, "again")
	runTexvolume(t, "-resolution", "32", "-frequency", "4", "-octaves", "2", "-seed", "5", "-o", out2)
	out3 := filepath.Join(dir, "other")
	runTexvolume(t, "-resolution", "32", "-frequency", "4", "-octaves", "2", "-seed", "6", "-o", out3)
	for _, f := range []string{"shape.png", "detail.png", "curl.png"} {
		a, _ := os.ReadFile(filepath.Join(out, f))
		b, _ := os.ReadFile(filepath.Join(out2, f))
		c, _ := os.ReadFile(filepath.Join(out3, f))
		if !bytes.Equal(a, b) || bytes.Equal(a, c) {
			t.Fatalf("%s: same seed equal %v, other seed equal %v", f, bytes.Equal(a, b), bytes.Equal(a, c))
		}
	}
}

func TestTexvolumeRawAndChannels(t *testing.T) {
	dir := t.TempDir()
	doc := runTexvolume(t, "-type", "worley", "-channels", "2", "-resolution", "16x16x8", "-frequency", "2", "-format", "raw-float", "-o", dir)
	meta, _ := readTexvolumeMeta(t, doc.Meta)
	tex := meta.Textures[0]
	if tex.File != "worley.raw" || len(tex.Channels) != 2 || tex.Channels[1].Frequency != 4 || tex.Atlas != nil {
		t.Fatalf("texture %+v", tex)
	}
	data, err := os.ReadFile(filepath.Join(dir, tex.File))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 4*2*16*16*8 {
		t.Fatalf("raw holds %d bytes", len(data))
	}
	g := mediatrimsheet.VolumeNoise{Type: "worley", Octaves: tex.Channels[1].Octaves, Seed: tex.Channels[1].Seed}.Fill(tex.Resolution)[0]
	// Voxel 37's second component.
	if got := math.Float32frombits(binary.LittleEndian.Uint32(data[4*(2*37+1):])); got != g[37] {
		t.Fatalf("raw voxel 37 G = %v, want %v", got, g[37])
	}

	doc = runTexvolume(t, "-type", "curl", "-resolution", "32x32x1", "-format", "raw-half", "-o", filepath.Join(dir, "curl"))
	meta, _ = readTexvolumeMeta(t, doc.Meta)
	if tex := meta.Textures[0]; tex.File != "curl-half.raw" || tex.Encoding.Type != "float16" || len(tex.Channels) != 3 {
		t.Fatalf("curl %+v", tex)
	}
}

// The texvolume atlas puts every channel where sdfbake's grayscale atlas puts its one, so the two load the same way.
func TestTexvolumeAtlasMatchesSDFBake(t *testing.T) {
	dims := [3]int{5, 3, 7}
	chans := make([][]float32, 4)
	for c := range chans {
		chans[c] = make([]float32, dims[0]*dims[1]*dims[2])
		for i := range chans[c] {
			chans[c][i] = float32(i*4 + c)
		}
	}
	quant := func(x float32) uint16 { return uint16(x) }
	for _, grid := range [][2]int{{3, 3}, {7, 1}} {
		rgba, err := clispatial.EncodeAtlas16(chans, dims, grid[0], grid[1], quant)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(rgba))
		if err != nil {
			t.Fatal(err)
		}
		for c := range chans {
			gray, err := clispatial.EncodeGray16Atlas(chans[c], dims, grid[0], grid[1], quant)
			if err != nil {
				t.Fatal(err)
			}
			g, err := png.Decode(bytes.NewReader(gray))
			if err != nil {
				t.Fatal(err)
			}
			if g.Bounds() != img.Bounds() {
				t.Fatalf("bounds %v vs %v", g.Bounds(), img.Bounds())
			}
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					p := img.(*image.NRGBA64).NRGBA64At(x, y)
					want := g.(*image.Gray16).Gray16At(x, y).Y
					if got := []uint16{p.R, p.G, p.B, p.A}[c]; got != want {
						t.Fatalf("grid %v pixel (%d %d) channel %d = %d, sdfbake's atlas has %d", grid, x, y, c, got, want)
					}
				}
			}
		}
	}

	for _, tc := range []struct {
		dims [3]int
		want [2]int
	}{
		{[3]int{128, 128, 128}, [2]int{16, 8}},
		{[3]int{32, 32, 32}, [2]int{8, 4}},
		{[3]int{32, 32, 1}, [2]int{1, 1}},
		{[3]int{256, 256, 131}, [2]int{12, 11}}, // prime: 131 columns would pass 16384 pixels, so sdfbake's grid
	} {
		if c, r := clitintmask.TexvolumeAtlasGrid(tc.dims); c != tc.want[0] || r != tc.want[1] {
			t.Fatalf("texvolumeAtlasGrid(%v) = %d x %d, want %v", tc.dims, c, r, tc.want)
		}
	}
}

func TestTexvolumeUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-channels", "2"},
		{"-type", "curl", "-channels", "3"},
		{"-type", "worley", "-channels", "5"},
		{"-type", "fog"},
		{"-format", "dds"},
		{"-resolution", "2"},
		{"-resolution", "16x16"},
		{"-resolution", "8"},
		{"-type", "worley", "-resolution", "16", "-frequency", "9"},
		{"-octaves", "9"},
		{"-weather", "w.exr"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"gen", "tex", "volume", "-o", t.TempDir()}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage: %s", args, code, stderr.String())
		}
	}
}

func decodeTestPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}
