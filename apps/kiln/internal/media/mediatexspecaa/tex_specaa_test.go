package mediatexspecaa

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

func specAAFill(w, h int, f func(x, y int) color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.SetNRGBA(x, y, f(x, y))
		}
	}
	return m
}

// specAAEncodeNormal packs a unit normal the way tangent-space normal maps store it.
func specAAEncodeNormal(x, y, z float64) color.NRGBA {
	return color.NRGBA{uint8(math.Round((x + 1) * 127.5)), uint8(math.Round((y + 1) * 127.5)), uint8(math.Round((z + 1) * 127.5)), 255}
}

// specAANoiseNormal is a deterministic normal map with detail at every scale, so each coarser level averages more of it away.
func specAANoiseNormal(w, h int) *image.NRGBA {
	return specAAFill(w, h, func(x, y int) color.NRGBA {
		var nx, ny float64
		amp := 0.12
		for s := 1; s <= w; s *= 2 {
			hsh := uint32((x/s)*73856093) ^ uint32((y/s)*19349663) ^ uint32(s*83492791)
			hsh ^= hsh >> 13
			hsh *= 0x5bd1e995
			hsh ^= hsh >> 15
			nx += amp * (float64(hsh&0xff)/127.5 - 1)
			ny += amp * (float64((hsh>>8)&0xff)/127.5 - 1)
		}
		l := math.Sqrt(nx*nx + ny*ny + 1)
		return specAAEncodeNormal(nx/l, ny/l, 1/l)
	})
}

func specAAORM(w, h int, rough uint8) *image.NRGBA {
	return specAAFill(w, h, func(x, y int) color.NRGBA {
		return color.NRGBA{uint8(200 + x%7), rough, uint8(30 + y%5), 255}
	})
}

func specAAMips(t *testing.T, img image.Image) []*image.NRGBA {
	t.Helper()
	opts := mediacore.DefaultTexMipOptions()
	opts.SRGB = false
	mips, _, err := mediacore.TexMip(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	return mips
}

func specAAEqual(a, b []*image.NRGBA) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !bytes.Equal(a[i].Pix, b[i].Pix) {
			return false
		}
	}
	return true
}

func TestSpecularAAFlatNormalLeavesRoughnessUnchanged(t *testing.T) {
	orm := specAAFill(32, 32, func(x, y int) color.NRGBA { return color.NRGBA{uint8(x * 8), uint8(y*7 + x), uint8(x ^ y), 255} })
	flat := specAAFill(32, 32, func(int, int) color.NRGBA { return color.NRGBA{128, 128, 255, 255} })
	want := specAAMips(t, orm)
	got := specAAMips(t, orm)
	stats, err := ApplySpecularAA(got, flat, mediacore.SpecularAAOptions{Channel: 1, Strength: 4, Wrap: true})
	if err != nil {
		t.Fatal(err)
	}
	if !specAAEqual(got, want) {
		t.Fatal("a flat normal map changed the mips")
	}
	for _, s := range stats {
		if s.Mean != 0 || s.Max != 0 {
			t.Fatalf("level %d raised by %v", s.Level, s)
		}
	}
}

func TestSpecularAARisesWithLevel(t *testing.T) {
	mips := specAAMips(t, specAAORM(64, 64, 77))
	stats, err := ApplySpecularAA(mips, specAANoiseNormal(64, 64), mediacore.SpecularAAOptions{Channel: 1, Strength: 1, Wrap: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != len(mips)-1 {
		t.Fatalf("got %d level stats for %d mips", len(stats), len(mips))
	}
	prev := 77.0 / 255
	for i, m := range mips[1:] {
		var sum float64
		for p := 1; p < len(m.Pix); p += 4 {
			sum += float64(m.Pix[p]) / 255
		}
		mean := sum / float64(len(m.Pix)/4)
		if mean < prev {
			t.Fatalf("level %d mean roughness %.4f fell below level %d's %.4f", i+1, mean, i, prev)
		}
		prev = mean
	}
	if prev < 77.0/255+0.05 {
		t.Fatalf("the 1x1 level rose only to %.4f", prev)
	}
}

func TestSpecularAAMatchesToksvig(t *testing.T) {
	const theta = 0.3
	pos := specAAEncodeNormal(math.Sin(theta), 0, math.Cos(theta))
	neg := specAAEncodeNormal(-math.Sin(theta), 0, math.Cos(theta))
	checker := specAAFill(16, 16, func(x, y int) color.NRGBA {
		if (x+y)%2 == 0 {
			return pos
		}
		return neg
	})
	for _, strength := range []float64{0.5, 1, 2} {
		mips := specAAMips(t, specAAORM(16, 16, 128))
		if _, err := ApplySpecularAA(mips, checker, mediacore.SpecularAAOptions{Channel: 1, Strength: strength}); err != nil {
			t.Fatal(err)
		}
		// Every 2x2 footprint averages two of each normal: |n̄| = cos θ, σ² = (1 − cos θ) / cos θ, α'² = α² + 2·strength·σ².
		r := 128.0 / 255
		sigma2 := (1 - math.Cos(theta)) / math.Cos(theta)
		want := math.Pow(math.Min(1, math.Pow(r, 4)+2*strength*sigma2), 0.25)
		for lvl := 1; lvl < len(mips); lvl++ {
			for p := 1; p < len(mips[lvl].Pix); p += 4 {
				if got := float64(mips[lvl].Pix[p]) / 255; math.Abs(got-want) > 1.0/255 {
					t.Fatalf("strength %v level %d: roughness %.4f, want Toksvig %.4f", strength, lvl, got, want)
				}
			}
		}
	}
}

func TestSpecularAAChannelAndConvention(t *testing.T) {
	normal := specAANoiseNormal(32, 32)
	dx := specAAFill(32, 32, func(x, y int) color.NRGBA {
		c := normal.NRGBAAt(x, y)
		c.G = 255 - c.G
		return c
	})
	orm := specAAFill(32, 32, func(x, y int) color.NRGBA { return color.NRGBA{90, 100, 110, 120} })
	plain := specAAMips(t, orm)
	for ch := range 4 {
		gl := specAAMips(t, orm)
		if _, err := ApplySpecularAA(gl, normal, mediacore.SpecularAAOptions{Channel: ch, Strength: 1, Wrap: true}); err != nil {
			t.Fatal(err)
		}
		d := specAAMips(t, orm)
		if _, err := ApplySpecularAA(d, dx, mediacore.SpecularAAOptions{Channel: ch, Strength: 1, Wrap: true}); err != nil {
			t.Fatal(err)
		}
		if !specAAEqual(gl, d) {
			t.Fatalf("channel %d: the DirectX copy of the normal map gave other mips", ch)
		}
		if !bytes.Equal(gl[0].Pix, plain[0].Pix) {
			t.Fatalf("channel %d: mip 0 changed", ch)
		}
		raised := false
		for lvl := 1; lvl < len(gl); lvl++ {
			for p := range gl[lvl].Pix {
				switch {
				case p%4 != ch && gl[lvl].Pix[p] != plain[lvl].Pix[p]:
					t.Fatalf("channel %d: level %d byte %d of another channel changed", ch, lvl, p)
				case p%4 == ch && gl[lvl].Pix[p] > plain[lvl].Pix[p]:
					raised = true
				}
			}
		}
		if !raised {
			t.Fatalf("channel %d was not raised", ch)
		}
	}
}

func TestSpecularAASmoothness(t *testing.T) {
	normal := specAANoiseNormal(32, 32)
	rough := specAAMips(t, specAAFill(32, 32, func(int, int) color.NRGBA { return color.NRGBA{0, 0, 0, 60} }))
	smooth := specAAMips(t, specAAFill(32, 32, func(int, int) color.NRGBA { return color.NRGBA{0, 0, 0, 195} }))
	if _, err := ApplySpecularAA(rough, normal, mediacore.SpecularAAOptions{Channel: 3, Strength: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplySpecularAA(smooth, normal, mediacore.SpecularAAOptions{Channel: 3, Strength: 1, Smoothness: true}); err != nil {
		t.Fatal(err)
	}
	for lvl := range rough {
		for p := 3; p < len(rough[lvl].Pix); p += 4 {
			if smooth[lvl].Pix[p] != 255-rough[lvl].Pix[p] {
				t.Fatalf("level %d: smoothness %d is not 255 - roughness %d", lvl, smooth[lvl].Pix[p], rough[lvl].Pix[p])
			}
		}
	}
}

func TestSpecularAADeterministic(t *testing.T) {
	normal := specAANoiseNormal(48, 40)
	a := specAAMips(t, specAAORM(48, 40, 50))
	b := specAAMips(t, specAAORM(48, 40, 50))
	for _, m := range [][]*image.NRGBA{a, b} {
		if _, err := ApplySpecularAA(m, normal, mediacore.SpecularAAOptions{Channel: 1, Strength: 1, Wrap: true}); err != nil {
			t.Fatal(err)
		}
	}
	if !specAAEqual(a, b) {
		t.Fatal("two runs differ")
	}
}

func TestSpecularAAOptionErrors(t *testing.T) {
	mips := specAAMips(t, specAAORM(8, 8, 10))
	n := specAANoiseNormal(8, 8)
	for _, o := range []mediacore.SpecularAAOptions{{Channel: 4}, {Channel: -1}, {Strength: -1}, {Strength: math.NaN()}, {NormalScale: math.Inf(1)}} {
		if _, err := ApplySpecularAA(mips, n, o); err == nil {
			t.Fatalf("%+v: no error", o)
		}
	}
	if _, err := ApplySpecularAA(mips, nil, mediacore.SpecularAAOptions{}); err == nil {
		t.Fatal("nil normal map: no error")
	}
}

func TestEncodeBasisKTX2Levels(t *testing.T) {
	src := specAAORM(32, 32, 100)
	// The chain NSGo Game would generate itself must encode to the same bytes as letting it generate them.
	want, err := mediacore.EncodeBasisKTX2(src, false, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := mediacore.EncodeBasisKTX2Levels(ktx2.GenerateMipmaps(src, false), false)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("EncodeBasisKTX2Levels of NSGo Game's own chain differs from EncodeBasisKTX2")
	}
	// Levels of their own come back as written, within UASTC's error on flat blocks.
	levels := ktx2.GenerateMipmaps(src, false)
	for i := 1; i < len(levels); i++ {
		for p := 1; p < len(levels[i].Pix); p += 4 {
			levels[i].Pix[p] = uint8(100 + 20*i)
		}
	}
	data, err := mediacore.EncodeBasisKTX2Levels(levels, false)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(levels); i++ {
		back, err := ktx2.DecodeRGBA(data, i)
		if err != nil {
			t.Fatal(err)
		}
		for p := 1; p < len(back.Pix); p += 4 {
			if d := int(back.Pix[p]) - int(levels[i].Pix[p]); d < -2 || d > 2 {
				t.Fatalf("level %d green %d, wrote %d", i, back.Pix[p], levels[i].Pix[p])
			}
		}
	}
	if _, err := mediacore.EncodeBasisKTX2Levels(levels[:3], false); err == nil {
		t.Fatal("a partial chain: no error")
	}
}
