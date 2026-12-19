package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"reflect"
	"testing"
)

func ssFill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func ssRects(rep SpriteSliceReport) []image.Rectangle {
	var out []image.Rectangle
	for _, f := range rep.Frames {
		out = append(out, f.Rect())
	}
	return out
}

func ssSlice(t *testing.T, img image.Image, mod func(*SpriteSliceOptions)) (*image.NRGBA, SpriteSliceReport) {
	t.Helper()
	o := DefaultSpriteSliceOptions()
	if mod != nil {
		mod(&o)
	}
	out, rep, err := SliceSprites(img, o)
	if err != nil {
		t.Fatalf("SliceSprites: %v", err)
	}
	return out, rep
}

var ssInk = color.NRGBA{40, 60, 200, 255}

// TestSliceSpritesGrid slices a 4x2 grid of figures, each placed differently in its cell, into their own boxes in reading order.
func TestSliceSpritesGrid(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	var want []image.Rectangle
	for row := range 2 {
		for col := range 4 {
			r := image.Rect(col*16+2+col, row*16+3, col*16+10, row*16+14)
			ssFill(img, r, ssInk)
			want = append(want, r)
		}
	}
	_, rep := ssSlice(t, img, nil)
	if got := ssRects(rep); !reflect.DeepEqual(got, want) {
		t.Fatalf("rects %v, want %v", got, want)
	}
	if rep.Rows != 2 || rep.Key != SpriteSliceKeyAlpha || rep.Parts != 8 || rep.Merged != 0 || rep.Dropped != 0 {
		t.Fatalf("report %+v", rep)
	}
	for i, f := range rep.Frames {
		if f.Row != i/4 {
			t.Errorf("frame %d row %d, want %d", i, f.Row, i/4)
		}
	}
}

// TestSliceSpritesIrregular slices frames of different sizes, one raised in its row as a jump is, into rows that read left to right.
func TestSliceSpritesIrregular(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 80))
	rects := []image.Rectangle{
		image.Rect(40, 2, 52, 30),  // row 0, raised
		image.Rect(5, 10, 20, 34),  // row 0
		image.Rect(70, 8, 95, 34),  // row 0, wide
		image.Rect(30, 50, 36, 75), // row 1, thin
		image.Rect(4, 45, 24, 70),  // row 1
	}
	for _, r := range rects {
		ssFill(img, r, ssInk)
	}
	_, rep := ssSlice(t, img, nil)
	want := []image.Rectangle{rects[1], rects[0], rects[2], rects[4], rects[3]}
	if got := ssRects(rep); !reflect.DeepEqual(got, want) {
		t.Fatalf("rects %v, want %v", got, want)
	}
	rows := []int{0, 0, 0, 1, 1}
	for i, f := range rep.Frames {
		if f.Row != rows[i] {
			t.Errorf("frame %d row %d, want %d", i, f.Row, rows[i])
		}
	}
}

// TestSliceSpritesMergeAndDrop merges a detached blade and a spark into their figure and drops a speck far from every frame, clearing it from the cleaned sheet, while a speck between two frames joins the nearer without bridging them.
func TestSliceSpritesMergeAndDrop(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 40))
	body := image.Rect(5, 10, 15, 30)
	blade := image.Rect(17, 12, 27, 16) // 2 empty columns from the body: a part of its own of 40 pixels
	spark := image.Rect(29, 5, 31, 7)   // 4 pixels, 1 empty column from the blade's box
	other := image.Rect(50, 10, 60, 30)
	speck := image.Rect(70, 36, 71, 37)
	between := image.Rect(37, 20, 38, 21) // 1 pixel: 6 columns from the spark, 12 from the other frame
	for _, r := range []image.Rectangle{body, blade, spark, other, speck, between} {
		ssFill(img, r, ssInk)
	}
	out, rep := ssSlice(t, img, func(o *SpriteSliceOptions) { o.MergeGap = 7 })
	want := []image.Rectangle{body.Union(blade).Union(spark).Union(between), other}
	if got := ssRects(rep); !reflect.DeepEqual(got, want) {
		t.Fatalf("rects %v, want %v", got, want)
	}
	if rep.Parts != 6 || rep.Merged != 3 || rep.Dropped != 1 || rep.DroppedPixels != 1 {
		t.Fatalf("report %+v", rep)
	}
	if f := rep.Frames[0]; f.Parts != 4 || f.Pixels != body.Dx()*body.Dy()+blade.Dx()*blade.Dy()+4+1 {
		t.Fatalf("merged frame %+v", f)
	}
	if out.NRGBAAt(70, 36).A != 0 {
		t.Fatal("dropped speck left on the cleaned sheet")
	}

	// With the default gap the blade, 2 columns off, still joins, but the spark, 3 off, is dropped with the other specks; -merge-gap 0 keeps the blade a frame of its own.
	_, rep = ssSlice(t, img, nil)
	if len(rep.Frames) != 2 || rep.Dropped != 3 {
		t.Fatalf("default gap: %d frames, %d dropped", len(rep.Frames), rep.Dropped)
	}
	_, rep = ssSlice(t, img, func(o *SpriteSliceOptions) { o.MergeGap = 0 })
	if got := ssRects(rep); !reflect.DeepEqual(got, []image.Rectangle{body, blade, other}) {
		t.Fatalf("merge-gap 0: rects %v", got)
	}
	// -min-area 1 keeps every speck as a frame.
	_, rep = ssSlice(t, img, func(o *SpriteSliceOptions) { o.MinArea = 1 })
	if rep.Dropped != 0 || len(rep.Frames) != 5 {
		t.Fatalf("min-area 1: %d frames, %d dropped", len(rep.Frames), rep.Dropped)
	}
}

// TestSliceSpritesChromaAuto keys an opaque magenta backdrop found from the corners and slices the figures it leaves; an explicit key does the same, and alpha keeps the opaque sheet whole.
func TestSliceSpritesChromaAuto(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 60, 30))
	ssFill(img, img.Rect, color.NRGBA{255, 0, 255, 255})
	a, b := image.Rect(4, 4, 20, 26), image.Rect(30, 6, 52, 24)
	ssFill(img, a, color.NRGBA{30, 160, 60, 255})
	ssFill(img, b, color.NRGBA{230, 200, 40, 255})
	for _, key := range []string{"auto", "#ff00ff", "magenta"} {
		out, rep := ssSlice(t, img, func(o *SpriteSliceOptions) { o.Key = key })
		if rep.Key != "#ff00ff" || !rep.ColorKeyed() {
			t.Fatalf("key %s: keyed %s", key, rep.Key)
		}
		if got := ssRects(rep); !reflect.DeepEqual(got, []image.Rectangle{a, b}) {
			t.Fatalf("key %s: rects %v", key, got)
		}
		if out.NRGBAAt(0, 0).A != 0 || out.NRGBAAt(10, 10).A != 255 {
			t.Fatalf("key %s: backdrop alpha %d, figure alpha %d", key, out.NRGBAAt(0, 0).A, out.NRGBAAt(10, 10).A)
		}
	}
	_, rep := ssSlice(t, img, func(o *SpriteSliceOptions) { o.Key = SpriteSliceKeyAlpha })
	if len(rep.Frames) != 1 || rep.Frames[0].Rect() != img.Rect {
		t.Fatalf("alpha key on an opaque sheet: %v", ssRects(rep))
	}
}

// TestSliceSpritesPivots puts anchors under the feet, which a sword held out does not move, on the row's baseline, which a jump does not lift, and at the centroid.
func TestSliceSpritesPivots(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 40))
	ssFill(img, image.Rect(4, 8, 12, 32), ssInk)   // standing, feet 4..12, bottom 32
	ssFill(img, image.Rect(12, 14, 24, 16), ssInk) // sword held out to the right, joined to the body
	ssFill(img, image.Rect(40, 2, 48, 24), ssInk)  // jumping, bottom 24
	slice := func(pivot string) []SpriteSliceFrame {
		_, rep := ssSlice(t, img, func(o *SpriteSliceOptions) { o.Pivot = pivot })
		if len(rep.Frames) != 2 {
			t.Fatalf("%s: %d frames", pivot, len(rep.Frames))
		}
		return rep.Frames
	}
	type xy struct{ x, y int }
	anchors := func(fs []SpriteSliceFrame) []xy {
		return []xy{{fs[0].AnchorX, fs[0].AnchorY}, {fs[1].AnchorX, fs[1].AnchorY}}
	}
	if got, want := anchors(slice(SpriteSlicePivotBottomCenter)), []xy{{8, 32}, {44, 24}}; !reflect.DeepEqual(got, want) {
		t.Errorf("bottom-center %v, want %v", got, want)
	}
	if got, want := anchors(slice(SpriteSlicePivotBaseline)), []xy{{8, 32}, {44, 32}}; !reflect.DeepEqual(got, want) {
		t.Errorf("baseline %v, want %v", got, want)
	}
	if got := anchors(slice(SpriteSlicePivotCentroid)); got[1] != (xy{44, 13}) {
		t.Errorf("centroid of the jump %v, want {44 13}", got[1])
	}
}

// TestSliceSpritesDeterministic slices the same keyed sheet twice to the same report and pixels.
func TestSliceSpritesDeterministic(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 90, 50))
	ssFill(img, img.Rect, color.NRGBA{0, 255, 0, 255})
	for i := range 6 {
		ssFill(img, image.Rect(3+i*14, 5+i%3*4, 12+i*14, 20+i%2*20), color.NRGBA{uint8(40 * i), 30, 200, 255})
	}
	img.SetNRGBA(80, 2, color.NRGBA{200, 10, 10, 255})
	o1, r1 := ssSlice(t, img, nil)
	o2, r2 := ssSlice(t, img, nil)
	if !reflect.DeepEqual(r1, r2) || !bytes.Equal(o1.Pix, o2.Pix) {
		t.Fatal("two runs differ")
	}
}

func TestSliceSpritesErrors(t *testing.T) {
	empty := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	if _, _, err := SliceSprites(empty, DefaultSpriteSliceOptions()); err == nil {
		t.Fatal("an empty sheet sliced")
	}
	for _, mod := range []func(*SpriteSliceOptions){
		func(o *SpriteSliceOptions) { o.Key = "teal" },
		func(o *SpriteSliceOptions) { o.MinArea = 0 },
		func(o *SpriteSliceOptions) { o.MergeGap = -1 },
		func(o *SpriteSliceOptions) { o.Threshold = 1 },
		func(o *SpriteSliceOptions) { o.Pivot = "top" },
	} {
		o := DefaultSpriteSliceOptions()
		mod(&o)
		if err := ValidateSpriteSliceOptions(o); err == nil {
			t.Errorf("%+v accepted", o)
		}
	}
}
