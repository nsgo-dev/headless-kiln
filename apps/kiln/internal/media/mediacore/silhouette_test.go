package mediacore

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"testing"
)

func rectMask(w, h int, r image.Rectangle) Mask {
	m := NewMask(w, h)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			m.Bits[y*w+x] = true
		}
	}
	return m
}

func TestCompareMasksIdentical(t *testing.T) {
	m := rectMask(40, 30, image.Rect(5, 6, 25, 20))
	c := CompareMasks(m, m, 16)
	if c.IoU != 1 || len(c.Regions) != 0 || c.Model != 280 || c.Intersection != 280 {
		t.Fatalf("identical masks: %+v", c)
	}
}

func TestCompareMasksShift(t *testing.T) {
	ref := rectMask(60, 40, image.Rect(10, 10, 30, 30))
	model := rectMask(60, 40, image.Rect(15, 10, 35, 30))
	c := CompareMasks(model, ref, 16)
	if c.Intersection != 300 || c.Union != 500 || c.IoU != 0.6 {
		t.Fatalf("areas: %+v", c)
	}
	if *c.ModelBox != (MaskBox{15, 10, 35, 30}) || *c.ReferenceBox != (MaskBox{10, 10, 30, 30}) {
		t.Fatalf("boxes %+v %+v", c.ModelBox, c.ReferenceBox)
	}
	if len(c.Regions) != 2 {
		t.Fatalf("regions: %+v", c.Regions)
	}
	var over, under *MaskRegion
	for i := range c.Regions {
		r := &c.Regions[i]
		switch r.Kind {
		case RegionOver:
			over = r
		case RegionUnder:
			under = r
		}
	}
	if over == nil || under == nil || over.Pixels != 100 || under.Pixels != 100 || over.Depth != 5 || under.Depth != 5 {
		t.Fatalf("over %+v under %+v", over, under)
	}
	// The over region's deepest pixel is in the model's rightmost column, its nearest reference pixel 5 px left; the under region's attribution pixel is on the model.
	if over.Deepest.X != 34 || over.Site.X != 29 || over.Attribution != over.Deepest {
		t.Errorf("over %+v", over)
	}
	if under.Deepest.X != 10 || under.Site.X != 15 || under.Attribution != under.Site || !model.Bits[under.Attribution.Y*60+under.Attribution.X] {
		t.Errorf("under %+v", under)
	}
	// Ties order the regions by their top row, then their left column: the under region starts further left.
	if c.Regions[0].Kind != RegionUnder {
		t.Errorf("order: %+v", c.Regions)
	}
}

func TestCompareMasksJitterIsNoise(t *testing.T) {
	ref := rectMask(50, 50, image.Rect(10, 10, 40, 40))
	model := rectMask(50, 50, image.Rect(11, 9, 41, 39))
	c := CompareMasks(model, ref, 16)
	if len(c.Regions) != 0 || c.IoU >= 1 {
		t.Fatalf("1 px jitter: iou %v regions %+v", c.IoU, c.Regions)
	}
}

func TestCompareMasksLimit(t *testing.T) {
	ref := NewMask(80, 20)
	model := NewMask(80, 20)
	for k := range 5 {
		for y := 5; y < 15; y++ {
			for x := k*15 + 2; x < k*15+8+k; x++ {
				model.Bits[y*80+x] = true
			}
		}
	}
	ref.Bits[6*80+3] = true
	c := CompareMasks(model, ref, 3)
	if len(c.Regions) != 3 || c.Omitted != 2 {
		t.Fatalf("got %d regions, %d omitted", len(c.Regions), c.Omitted)
	}
	if c.Regions[0].Pixels < c.Regions[1].Pixels || c.Regions[1].Pixels < c.Regions[2].Pixels {
		t.Errorf("not largest first: %+v", c.Regions)
	}
	// With either mask empty there is no edge to measure depth from: no region is listed, though the areas still count.
	c = CompareMasks(model, NewMask(80, 20), 0)
	if len(c.Regions) != 0 || c.Omitted != 0 || c.Model == 0 || c.IoU != 0 {
		t.Fatalf("empty reference: %+v", c)
	}
	c = CompareMasks(NewMask(80, 20), model, 0)
	if len(c.Regions) != 0 || c.Omitted != 0 || c.Reference == 0 || c.IoU != 0 {
		t.Fatalf("empty model: %+v", c)
	}
}

func TestMaskEDTBruteForce(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	for trial := range 40 {
		w, h := 24, 24
		if trial%3 == 1 {
			w, h = 17, 9
		}
		mask := make([]bool, w*h)
		density := rng.Float64() * 0.2
		for i := range mask {
			mask[i] = rng.Float64() < density
		}
		mask[rng.IntN(w*h)] = true
		d2, site := maskEDTSites(mask, w, h)
		for y := range h {
			for x := range w {
				best := math.Inf(1)
				for sy := range h {
					for sx := range w {
						if mask[sy*w+sx] {
							best = math.Min(best, float64((sx-x)*(sx-x)+(sy-y)*(sy-y)))
						}
					}
				}
				i := y*w + x
				if d2[i] != best {
					t.Fatalf("trial %d pixel %d,%d: %v, want %v", trial, x, y, d2[i], best)
				}
				s := int(site[i])
				if !mask[s] || float64((s%w-x)*(s%w-x)+(s/w-y)*(s/w-y)) != best {
					t.Fatalf("trial %d pixel %d,%d: site %d is not a nearest foreground pixel", trial, x, y, s)
				}
			}
		}
	}
	if d := MaskEDT(make([]bool, 6), 3, 2); !math.IsInf(d[0], 1) {
		t.Errorf("empty mask: %v", d)
	}
}

func fillImage(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestReferenceMaskAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	img.SetNRGBA(3, 4, color.NRGBA{R: 10, A: 200})
	img.SetNRGBA(4, 4, color.NRGBA{R: 10, A: 100})
	img.SetNRGBA(12, 5, color.NRGBA{A: 255})
	m, alpha := ReferenceMask(img, image.Rect(2, 2, 14, 8), nil)
	if !alpha || m.W != 12 || m.H != 6 || m.Count() != 2 || !m.Bits[2*12+1] || !m.Bits[3*12+10] {
		t.Fatalf("alpha mask: alpha %v %+v", alpha, m)
	}
}

func TestReferenceMaskFloodFill(t *testing.T) {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	ink := color.RGBA{R: 20, G: 20, B: 30, A: 255}
	// A closed square outline: its white inside is foreground.
	img := fillImage(30, 30, white)
	for i := 5; i < 25; i++ {
		img.Set(i, 5, ink)
		img.Set(i, 24, ink)
		img.Set(5, i, ink)
		img.Set(24, i, ink)
	}
	// A near-white speck outside is background.
	img.Set(1, 1, color.RGBA{R: 240, G: 250, B: 235, A: 255})
	m, alpha := ReferenceMask(img, img.Rect, nil)
	if alpha || m.Count() != 400 {
		t.Fatalf("closed outline: %d foreground pixels, want 400", m.Count())
	}
	// Opening the outline lets the fill leak inside: only the stroke is left.
	img.Set(24, 12, white)
	m, _ = ReferenceMask(img, img.Rect, nil)
	if m.Count() != 75 {
		t.Fatalf("open outline: %d foreground pixels, want 75", m.Count())
	}
	// An explicit background colour wins over the corner pixel.
	grey := fillImage(10, 10, color.RGBA{R: 128, G: 128, B: 128, A: 255})
	grey.Set(0, 0, ink)
	m, _ = ReferenceMask(grey, grey.Rect, &color.RGBA{R: 128, G: 128, B: 128, A: 255})
	if m.Count() != 1 {
		t.Fatalf("background colour: %d foreground pixels", m.Count())
	}
}

func TestDrawSilhouetteOverlay(t *testing.T) {
	ref := rectMask(60, 40, image.Rect(10, 10, 30, 30))
	model := rectMask(60, 40, image.Rect(15, 10, 35, 30))
	img := fillImage(60, 40, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	c := CompareMasks(model, ref, 16)
	out := DrawSilhouetteOverlay(img, img.Rect, model, ref, c)
	if got := out.RGBAAt(20, 20); got != SilhouetteBoth {
		t.Errorf("both: %v", got)
	}
	if got := out.RGBAAt(12, 25); got != SilhouetteUnder {
		t.Errorf("under: %v", got)
	}
	if got := out.RGBAAt(50, 5); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("background: %v", got)
	}
	if got := out.RGBAAt(15, 20); got != silhouetteOutline {
		t.Errorf("outline: %v", got)
	}
}

func TestMaskDownsample(t *testing.T) {
	// 5x3, downsampled by 2 to 3x2: a block is foreground when at least half its 4 pixels are, the missing pixels past the edges counting as background.
	m := Mask{W: 5, H: 3, Bits: []bool{
		true, true, false, false, true,
		true, false, true, false, true,
		false, false, true, true, true,
	}}
	got := m.Downsample(2)
	want := []bool{true, false, true, false, true, false}
	if got.W != 3 || got.H != 2 {
		t.Fatalf("size %dx%d, want 3x2", got.W, got.H)
	}
	for i := range want {
		if got.Bits[i] != want[i] {
			t.Errorf("block %d,%d is %v, want %v", i%3, i/3, got.Bits[i], want[i])
		}
	}
	if same := m.Downsample(1); &same.Bits[0] != &m.Bits[0] {
		t.Error("a factor of 1 copies the mask")
	}
}
