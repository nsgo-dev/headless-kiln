package clitests11

import (
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// mergeInputs writes the images the merged texture commands were recorded with.
func mergeInputs(t *testing.T, dir string) {
	t.Helper()
	gray := func(w, h, k int, step int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				v := uint8((x*37 + y*91 + x*y*k + k*13) % 256 / step * step)
				img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
			}
		}
		return img
	}
	rgb := func(w, h, k int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				i := y*w + x
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(i*4 + k), G: uint8(i*11 + 5*k), B: uint8(255 - i*3), A: uint8(40 + i*3)})
			}
		}
		return img
	}
	normal := func(w, h, k int, alpha bool) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				i := y*w + x
				a := uint8(255)
				if alpha {
					a = uint8(30 + i*3)
				}
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(70 + (i*k)%116), G: uint8(75 + (i*k*3)%107), B: uint8(190 + i%60), A: a})
			}
		}
		return img
	}
	hald := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range 64 {
		r, g, b := i%4, i/4%4, i/16
		hald.SetNRGBA(i%8, i/8, color.NRGBA{R: uint8(255 - r*70), G: uint8(20 + b*60), B: uint8(g * 85), A: 255})
	}
	for name, img := range map[string]*image.NRGBA{
		"ao.png": gray(8, 8, 1, 1), "rough.png": gray(8, 8, 2, 1), "metal.png": gray(8, 8, 3, 1), "smooth.png": gray(8, 8, 4, 1), "detail.png": gray(8, 8, 5, 1), "height.png": gray(8, 8, 6, 1),
		"small.png": gray(4, 4, 7, 16), "color.png": rgb(8, 8, 3), "base.png": normal(8, 8, 7, true), "micro.png": normal(4, 4, 11, false), "hald.png": hald, "packed.png": rgb(8, 8, 90),
	} {
		clitest3.WriteTestNRGBA(t, filepath.Join(dir, name), img)
	}
}

// runMerge runs one line of kiln arguments in which every image, and OUT, a folder, is a path in dir.
func runMerge(t *testing.T, dir, line string) {
	t.Helper()
	args := strings.Fields(line)
	for i, a := range args {
		if strings.Contains(a, ".png") || a == "OUT" {
			pre := ""
			if rest, ok := strings.CutPrefix(a, "~"); ok {
				pre, a = "~", rest
			}
			args[i] = pre + filepath.Join(dir, a)
		}
	}
	if code, out, errOut := clitest1.RunCapture(t, args...); code != 0 {
		t.Errorf("kiln %s: exit %d: %s%s", line, code, out, errOut)
	}
}

// TestTextureMerges checks that the call the note of a merged texture command maps an old call to gives the old command's pixels, which clitests11/testdata/texmerge.txt holds as they were before the command was removed.
func TestTextureMerges(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("clitests11", "testdata", "texmerge.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][][]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		f := strings.Fields(l)
		want[f[0]] = append(want[f[0]], f[1:])
	}
	for _, l := range strings.Split(strings.TrimSpace(textureMerges), "\n") {
		name, rest, _ := strings.Cut(l, " | ")
		cmd, files, _ := strings.Cut(rest, " | ")
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			mergeInputs(t, dir)
			for _, c := range strings.Split(cmd, " ; ") {
				runMerge(t, dir, c)
			}
			if files == "" {
				files = "out.png"
			}
			outs := strings.Fields(files)
			if len(outs) != len(want[name]) {
				t.Fatalf("%d files, %d recorded", len(outs), len(want[name]))
			}
			for i, f := range outs {
				img := clitest3.ReadTestNRGBA(t, filepath.Join(dir, f))
				size, data := want[name][i][0], want[name][i][1]
				if got := fmt.Sprintf("%dx%d", img.Bounds().Dx(), img.Bounds().Dy()); got != size {
					t.Fatalf("%s is %s, was %s", f, got, size)
				}
				old, err := base64.StdEncoding.DecodeString(data)
				if err != nil {
					t.Fatal(err)
				}
				most, count := 0, 0
				for j, v := range old {
					if d := max(int(v), int(img.Pix[j])) - min(int(v), int(img.Pix[j])); d > 0 {
						most, count = max(most, d), count+1
					}
				}
				// The pixels were recorded on arm64, which rounds a product and its sum once.
				within := mergeTolerance[name]
				if runtime.GOARCH != "arm64" {
					within++
				}
				if most > within {
					t.Errorf("%s: %d of %d values differ, by up to %d", f, count, len(old), most)
				}
			}
		})
	}
}

// mergeTolerance is how far a value may be from the recorded one in the cases that are not exact.
var mergeTolerance = map[string]int{
	// A constant 0.5 was rounded before it was inverted.
	"pack-mask-default": 1,
	// The blend's ramp and the horizon's falloff have other curves.
	"filter-seamless": 2,
	"filter-ao":       8,
}

// textureMerges are the cases, each a name, the calls and, unless it is out.png, the files they write.
const textureMerges = `
orm-gltf | texpack -preset orm -ao ao.png -roughness rough.png -metallic metal.png -o out.png
orm-gltf-default | texpack -preset orm -ao ao.png -roughness 0.5 -o out.png
orm-gltf-smooth | texpack -preset orm -ao ao.png -smoothness smooth.png -metallic metal.png -o out.png
orm-gltf-mixed | texpack -preset orm -ao small.png -roughness rough.png -size 8 -o out.png
orm-gltf-size | texpack -preset orm -roughness 0.5 -size 5x3 -o out.png
orm-hdrp | texpack -preset unity-mask -ao ao.png -roughness rough.png -metallic metal.png -detail detail.png -o out.png
orm-hdrp-height | texpack -preset unity-mask -ao ao.png -roughness 0.5 -detail height.png -o out.png
orm-hdrp-smooth | texpack -preset unity-mask -smoothness smooth.png -metallic metal.png -o out.png
orm-urp | texpack -preset unity-urp -roughness rough.png -metallic metal.png -o out.png
orm-urp-smooth | texpack -preset unity-urp -smoothness smooth.png -metallic metal.png -o out.png
orm-urp-default | texpack -preset unity-urp -roughness 0.5 -metallic metal.png -o out.png
orm-mrao | texpack -preset mra -ao ao.png -roughness rough.png -metallic metal.png -o out.png
orm-mrao-default | texpack -preset mra -ao ao.png -roughness 0.5 -metallic metal.png -o out.png
orm-albedo-alpha | texpack -preset albedo-alpha -albedo color.png -alpha height.png -o out.png
orm-custom | texpack -r color.png -g ~rough.png -b 0.25 -o out.png
pack-orm | texpack -preset orm -ao ao.png -roughness rough.png -metallic metal.png -a height.png -o out.png
pack-orm-default | texpack -preset orm -ao ao.png -roughness 0.5 -metallic metal.png -o out.png
pack-orm-invert | texpack -preset orm -ao ao.png -smoothness rough.png -metallic metal.png -o out.png
pack-orm-values | texpack -preset orm -ao 0.2 -roughness 0.4 -metallic 0.6 -a 0.8 -size 5x3 -o out.png
pack-mra | texpack -preset mra -ao ao.png -roughness rough.png -metallic metal.png -a height.png -o out.png
pack-mask | texpack -preset unity-mask -ao ao.png -roughness rough.png -metallic metal.png -detail height.png -o out.png
pack-mask-default | texpack -preset unity-mask -ao ao.png -roughness 0.5 -metallic metal.png -o out.png
pack-mask-invert | texpack -preset unity-mask -ao ao.png -smoothness rough.png -metallic metal.png -o out.png
un-gltf | texunpack -in packed.png -preset orm -channels rgb -out-dir OUT | OUT/packed_ao.png OUT/packed_roughness.png OUT/packed_metallic.png
un-hdrp | texunpack -in packed.png -preset unity-mask -emit-roughness -out-dir OUT | OUT/packed_metallic.png OUT/packed_ao.png OUT/packed_detail.png OUT/packed_smoothness.png OUT/packed_roughness.png
un-urp | texunpack -in packed.png -preset unity-urp -emit-roughness -out-dir OUT | OUT/packed_metallic.png OUT/packed_smoothness.png OUT/packed_roughness.png
un-mrao | texunpack -in packed.png -preset mra -channels rgb -out-dir OUT | OUT/packed_metallic.png OUT/packed_roughness.png OUT/packed_ao.png
un-albedo-alpha | texunpack -in packed.png -preset albedo-alpha -out-dir OUT | OUT/packed_albedo.png OUT/packed_alpha.png
un-custom | texunpack -in packed.png -skip-opaque-alpha=false -out-dir OUT | OUT/packed_r.png OUT/packed_g.png OUT/packed_b.png OUT/packed_a.png
unpack-orm | texunpack -in packed.png -preset orm -invert-channels g -skip-opaque-alpha=false -out-dir OUT | OUT/packed_ao.png OUT/packed_roughness.png OUT/packed_metallic.png OUT/packed_alpha.png
unpack-mra | texunpack -in packed.png -preset mra -skip-opaque-alpha=false -out-dir OUT | OUT/packed_ao.png OUT/packed_roughness.png OUT/packed_metallic.png OUT/packed_alpha.png
unpack-mask | texunpack -in packed.png -preset unity-mask -emit-roughness -out-dir OUT | OUT/packed_ao.png OUT/packed_roughness.png OUT/packed_metallic.png OUT/packed_detail.png OUT/packed_smoothness.png
gamma-linear | texsrgb -in color.png -o out.png
gamma-srgb | texsrgb -mode to-srgb -in color.png -o out.png
gamma-pow | texsrgb -mode gamma -exponent 0.6 -in color.png -o out.png
gamma-exposure | texsrgb -mode exposure -exposure 1.5 -in color.png -o out.png
gamma-exposure-down | texsrgb -mode exposure -exposure -7 -in color.png -o out.png
gamma-rec709 | texsrgb -mode rec709-to-srgb -preserve-alpha=false -in color.png -o out.png
hald-strip | texlut -mode gen -size 5 -o out.png
hald-level | texlut -mode gen -layout hald -size 4 -o out.png
hald-apply-strip | texlut -mode gen -preset teal-orange -size 8 -o lut.png ; texlut -lut lut.png -mix 0.7 -o out.png color.png
hald-apply-hald | texlut -lut hald.png -o out.png color.png
hald-apply-hald-mix | texlut -lut hald.png -mix 0.3 -o out.png color.png
detail-rnm | texnormalblend -preserve-alpha -detail-tile 4 -o out.png base.png micro.png
detail-whiteout | texnormalblend -preserve-alpha -method whiteout -detail-strength 1.7 -detail-tile 2 -o out.png base.png micro.png
detail-udn | texnormalblend -preserve-alpha -method udn -detail-tile-x 3 -detail-tile-y 1.5 -detail-offset-x 0.3 -detail-offset-y -0.2 -o out.png base.png micro.png
detail-linear | texnormalblend -preserve-alpha -method additive -detail-strength 0.8 -detail-tile 4 -mask height.png -o out.png base.png micro.png
detail-strong | texnormalblend -preserve-alpha -detail-strength 6 -base-directx -detail-directx -directx -o out.png base.png micro.png
detail-mask | texnormalblend -preserve-alpha -detail-tile 4 -mask small.png -o out.png base.png micro.png
filter-invert-y | texchannel -flip-y -o out.png base.png
filter-rough-invert | texchannel -invert-channels rgb -o out.png color.png
filter-desaturate | texgrayscale -in color.png -o out.png
filter-desaturate-half | texcolorgrade -saturation 0.5 -in color.png -o out.png
filter-blur | texblur -preserve-alpha=false -o out.png color.png
filter-sharpen | texblur -mode unsharp -radius 1 -o out.png color.png
filter-seamless | texseamless -overlap 0.2 -o out.png color.png
filter-normal | texheight2normal -filter scharr -wrap=false -in height.png -o out.png
filter-ao | texao -radius 8 -dirs 8 -bias 0 -height-scale 4 -wrap=false -o out.png height.png
filter-curv | texcurvature -input normal -radius 1 -strength 2 -wrap=false -o out.png micro.png
`
