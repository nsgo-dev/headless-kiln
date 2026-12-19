package mediasprite

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// SliceSprites defaults.
const (
	DefaultSpriteSliceThreshold = 0.02
	DefaultSpriteSliceMinArea   = 16
	DefaultSpriteSliceMergeGap  = 3
)

// SliceSprites keys and pivots: SpriteSliceKeyAlpha keeps the sheet's own alpha; the pivots put each frame's anchor under the middle of its lowest pixels (bottom-center), at its alpha-weighted centroid, or above that middle on its row's lowest pixel row (baseline), so a jump keeps its height above the ground.
const (
	SpriteSliceKeyAlpha          = "alpha"
	SpriteSlicePivotBottomCenter = "bottom-center"
	SpriteSlicePivotCentroid     = "centroid"
	SpriteSlicePivotBaseline     = "baseline"
)

// SpriteSlicePivots are the pivots SliceSprites takes.
var SpriteSlicePivots = []string{SpriteSlicePivotBottomCenter, SpriteSlicePivotCentroid, SpriteSlicePivotBaseline}

// SpriteSliceOptions configures SliceSprites.
type SpriteSliceOptions struct {
	// Key is how the background goes: auto keeps the sheet's alpha when any pixel is not opaque and otherwise keys the colour of its corners; alpha keeps the alpha; a KeyTexChroma preset or #rrggbb keys that colour.
	Key string
	// Tolerance is KeyTexChroma's tolerance for a colour key.
	Tolerance float64
	// Threshold is the alpha fraction a pixel must exceed to belong to a frame.
	Threshold float64
	// MinArea is the fewest opaque pixels a part needs to start a frame; smaller parts join a frame within MergeGap or are dropped.
	MinArea int
	// MergeGap merges parts whose bounding boxes are fewer than this many empty pixels apart; boxes that overlap always merge, so frames never do.
	MergeGap int
	Pivot    string
}

// DefaultSpriteSliceOptions returns SliceSprites' defaults.
func DefaultSpriteSliceOptions() SpriteSliceOptions {
	return SpriteSliceOptions{
		Key:       mediatexpack.TexChromaKeyAuto,
		Tolerance: mediatexpack.DefaultTexChromaOptions().Tolerance,
		Threshold: DefaultSpriteSliceThreshold,
		MinArea:   DefaultSpriteSliceMinArea,
		MergeGap:  DefaultSpriteSliceMergeGap,
		Pivot:     SpriteSlicePivotBottomCenter,
	}
}

// SpriteSliceFrame is one frame SliceSprites found: its rectangle on the sheet, its opaque pixels, the connected parts merged into it, its 0-based row in reading order and its anchor, in pixel-edge coordinates of the sheet.
type SpriteSliceFrame struct {
	X       int `json:"x"`
	Y       int `json:"y"`
	W       int `json:"w"`
	H       int `json:"h"`
	Pixels  int `json:"pixels"`
	Parts   int `json:"parts"`
	Row     int `json:"row"`
	AnchorX int `json:"anchorX"`
	AnchorY int `json:"anchorY"`
}

// Rect is the frame's rectangle on the sheet.
func (f SpriteSliceFrame) Rect() image.Rectangle { return image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H) }

// SpriteSliceReport is what SliceSprites found: the key it used ("alpha" or the keyed colour), the connected parts, how many it merged into another frame's and dropped as specks, and the frames in reading order.
type SpriteSliceReport struct {
	Width         int                `json:"width"`
	Height        int                `json:"height"`
	Key           string             `json:"key"`
	Pivot         string             `json:"pivot"`
	Parts         int                `json:"parts"`
	Merged        int                `json:"merged"`
	Dropped       int                `json:"dropped"`
	DroppedPixels int                `json:"droppedPixels"`
	Rows          int                `json:"rows"`
	Frames        []SpriteSliceFrame `json:"frames"`
}

// ColorKeyed reports whether the background was keyed by colour rather than taken from the sheet's alpha.
func (r SpriteSliceReport) ColorKeyed() bool { return r.Key != SpriteSliceKeyAlpha }

// ValidateSpriteSliceOptions checks o's key, ranges and pivot.
func ValidateSpriteSliceOptions(o SpriteSliceOptions) error {
	key := strings.ToLower(strings.TrimSpace(o.Key))
	if key != SpriteSliceKeyAlpha {
		if _, err := mediatexpack.ParseTexChromaKey(key); err != nil {
			return fmt.Errorf("key must be auto, alpha, green, blue, magenta, black, white or #rrggbb, got %q", o.Key)
		}
	}
	if !(o.Tolerance >= 0 && o.Tolerance <= 1) {
		return fmt.Errorf("tolerance must be from 0 to 1, got %v", o.Tolerance)
	}
	if !(o.Threshold >= 0 && o.Threshold < 1) {
		return fmt.Errorf("threshold must be from 0 up to 1, got %v", o.Threshold)
	}
	if o.MinArea < 1 {
		return fmt.Errorf("min-area must be at least 1, got %d", o.MinArea)
	}
	if o.MergeGap < 0 {
		return fmt.Errorf("merge-gap must be at least 0, got %d", o.MergeGap)
	}
	if !slices.Contains(SpriteSlicePivots, o.Pivot) {
		return fmt.Errorf("pivot must be %s, got %q", strings.Join(SpriteSlicePivots, ", "), o.Pivot)
	}
	return nil
}

// SliceSprites finds the frames of an irregular sprite sheet, as Unity's automatic slicing does: it removes the background (KeyTexChroma for a colour key), takes the 8-connected parts of the pixels whose alpha exceeds the threshold, merges parts whose boxes lie within MergeGap of each other (a detached weapon tip or particle joins its figure) and lets parts smaller than MinArea join the nearest frame within MergeGap or drops them, so a speck never bridges two frames. Frames are ordered in reading order: rows of frames that share at least half the height of the shorter, top to bottom, each left to right. It returns the cleaned sheet, keyed and holding only the frames' pixels.
func SliceSprites(src image.Image, o SpriteSliceOptions) (*image.NRGBA, SpriteSliceReport, error) {
	if err := ValidateSpriteSliceOptions(o); err != nil {
		return nil, SpriteSliceReport{}, fmt.Errorf("media: %w", err)
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Rect.Dx(), in.Rect.Dy()
	if w == 0 || h == 0 {
		return nil, SpriteSliceReport{}, fmt.Errorf("media: sprite sheet is empty")
	}
	rep := SpriteSliceReport{Width: w, Height: h, Pivot: o.Pivot}
	key := strings.ToLower(strings.TrimSpace(o.Key))
	var out *image.NRGBA
	if key == SpriteSliceKeyAlpha || ((key == "" || key == mediatexpack.TexChromaKeyAuto) && ssTranslucent(in)) {
		out = image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			copy(out.Pix[y*out.Stride:y*out.Stride+4*w], in.Pix[y*in.Stride:y*in.Stride+4*w])
		}
		rep.Key = SpriteSliceKeyAlpha
	} else {
		co := mediatexpack.DefaultTexChromaOptions()
		co.Key, co.Tolerance = key, o.Tolerance
		keyed, cr, err := mediatexpack.KeyTexChroma(in, co)
		if err != nil {
			return nil, SpriteSliceReport{}, err
		}
		out, rep.Key = keyed, cr.Key
	}

	mask := mediacore.NewMask(w, h)
	cut := o.Threshold * 255
	for i := range mask.Bits {
		mask.Bits[i] = float64(out.Pix[i*4+3]) > cut
	}
	label, sizes := mask.Parts()
	rep.Parts = len(sizes)
	boxes := make([]image.Rectangle, len(sizes))
	for i, l := range label {
		if l != 0 {
			p := image.Rect(i%w, i/w, i%w+1, i/w+1)
			if boxes[l-1].Empty() {
				boxes[l-1] = p
			} else {
				boxes[l-1] = boxes[l-1].Union(p)
			}
		}
	}

	type frameGroup struct {
		r             image.Rectangle
		pixels, parts int
		alive         bool
		members       []int
	}
	var groups []*frameGroup
	// group[p] is the frame part p belongs to, -1 for a dropped speck.
	group := make([]int, len(sizes))
	near := func(a, b image.Rectangle) (int, bool) {
		g := max(b.Min.X-a.Max.X, a.Min.X-b.Max.X, b.Min.Y-a.Max.Y, a.Min.Y-b.Max.Y)
		return g, g < 0 || g < o.MergeGap
	}
	for p, n := range sizes {
		group[p] = -1
		if n >= o.MinArea {
			groups = append(groups, &frameGroup{r: boxes[p], pixels: n, parts: 1, alive: true, members: []int{p}})
		}
	}
	if len(groups) == 0 {
		return nil, SpriteSliceReport{}, fmt.Errorf("media: no part of the sheet keyed by %s has the minimum area of %d opaque pixels", rep.Key, o.MinArea)
	}
	mergeAll := func() {
		for changed := true; changed; {
			changed = false
			for i, a := range groups {
				if !a.alive {
					continue
				}
				for _, b := range groups[i+1:] {
					if !b.alive {
						continue
					}
					if _, ok := near(a.r, b.r); ok {
						a.r = a.r.Union(b.r)
						a.pixels += b.pixels
						a.parts += b.parts
						a.members = append(a.members, b.members...)
						b.alive = false
						changed = true
					}
				}
			}
		}
	}
	mergeAll()
	for p, n := range sizes {
		if n >= o.MinArea {
			continue
		}
		best, bestGap := -1, 0
		for gi, g := range groups {
			if !g.alive {
				continue
			}
			if gap, ok := near(boxes[p], g.r); ok && (best < 0 || gap < bestGap) {
				best, bestGap = gi, gap
			}
		}
		if best < 0 {
			rep.Dropped++
			rep.DroppedPixels += n
			continue
		}
		g := groups[best]
		g.r = g.r.Union(boxes[p])
		g.pixels += n
		g.parts++
		g.members = append(g.members, p)
	}
	mergeAll()
	for gi, g := range groups {
		if g.alive {
			for _, p := range g.members {
				group[p] = gi
			}
		}
	}

	var frames []SpriteSliceFrame
	var owner []int
	for gi, g := range groups {
		if !g.alive {
			continue
		}
		rep.Merged += g.parts - 1
		frames = append(frames, SpriteSliceFrame{X: g.r.Min.X, Y: g.r.Min.Y, W: g.r.Dx(), H: g.r.Dy(), Pixels: g.pixels, Parts: g.parts})
		owner = append(owner, gi)
	}
	order := make([]int, len(frames))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(frames[a].Y, frames[b].Y), cmp.Compare(frames[a].X, frames[b].X))
	})
	type row struct {
		y0, y1  int
		members []int
	}
	var rows []*row
	for _, i := range order {
		f := frames[i]
		var into *row
		for _, r := range rows {
			overlap := min(r.y1, f.Y+f.H) - max(r.y0, f.Y)
			if overlap > 0 && 2*overlap >= min(f.H, r.y1-r.y0) {
				into = r
				break
			}
		}
		if into == nil {
			into = &row{y0: f.Y, y1: f.Y + f.H}
			rows = append(rows, into)
		}
		into.y1 = max(into.y1, f.Y+f.H)
		into.members = append(into.members, i)
	}
	rep.Rows = len(rows)
	for ri, r := range rows {
		slices.SortStableFunc(r.members, func(a, b int) int {
			return cmp.Or(cmp.Compare(frames[a].X, frames[b].X), cmp.Compare(frames[a].Y, frames[b].Y))
		})
		baseline := 0
		for _, i := range r.members {
			baseline = max(baseline, frames[i].Y+frames[i].H)
		}
		for _, i := range r.members {
			f := frames[i]
			f.Row = ri
			gi := owner[i]
			mine := func(x, y int) bool {
				l := label[y*w+x]
				return l != 0 && group[l-1] == gi
			}
			switch o.Pivot {
			case SpriteSlicePivotCentroid:
				var sx, sy, sa float64
				for y := f.Y; y < f.Y+f.H; y++ {
					for x := f.X; x < f.X+f.W; x++ {
						if mine(x, y) {
							a := float64(out.Pix[y*out.Stride+x*4+3])
							sx += (float64(x) + 0.5) * a
							sy += (float64(y) + 0.5) * a
							sa += a
						}
					}
				}
				f.AnchorX, f.AnchorY = int(math.Round(sx/sa)), int(math.Round(sy/sa))
			default:
				// The middle of the lowest eighth of the frame's pixels: the feet, which a weapon held out to one side does not move.
				band := max(1, f.H/8)
				minX, maxX := f.X+f.W, f.X-1
				for y := f.Y + f.H - band; y < f.Y+f.H; y++ {
					for x := f.X; x < f.X+f.W; x++ {
						if mine(x, y) {
							minX, maxX = min(minX, x), max(maxX, x)
						}
					}
				}
				f.AnchorX, f.AnchorY = (minX+maxX+1)/2, f.Y+f.H
				if o.Pivot == SpriteSlicePivotBaseline {
					f.AnchorY = baseline
				}
			}
			rep.Frames = append(rep.Frames, f)
		}
	}

	// Keep only the frames' pixels, so dropped specks and faint haze below the threshold leave the sheet.
	inside := make([]bool, w*h)
	for _, f := range rep.Frames {
		for y := f.Y; y < f.Y+f.H; y++ {
			for x := f.X; x < f.X+f.W; x++ {
				inside[y*w+x] = true
			}
		}
	}
	for i, keep := range inside {
		if !keep {
			p := (i/w)*out.Stride + (i%w)*4
			clear(out.Pix[p : p+4])
		}
	}
	return out, rep, nil
}

// ssTranslucent reports whether any pixel of img is not opaque.
func ssTranslucent(img *image.NRGBA) bool {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := range h {
		row := img.Pix[y*img.Stride : y*img.Stride+4*w]
		for x := 3; x < len(row); x += 4 {
			if row[x] < 255 {
				return true
			}
		}
	}
	return false
}

// spriteSliceRowColors outline the frames of successive rows in SpriteSliceOverlay.
var spriteSliceRowColors = []color.NRGBA{{0, 200, 255, 255}, {255, 170, 0, 255}, {120, 230, 60, 255}, {230, 80, 230, 255}}

// SpriteSliceOverlay draws sheet over a grey checkerboard with each frame of rep outlined in its row's colour and its anchor marked by a red cross, to check a slicing by eye.
func SpriteSliceOverlay(sheet *image.NRGBA, rep SpriteSliceReport) *image.NRGBA {
	w, h := sheet.Rect.Dx(), sheet.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			bg := 96.0
			if (x/8+y/8)%2 == 1 {
				bg = 128
			}
			s := sheet.Pix[y*sheet.Stride+x*4:]
			a := float64(s[3]) / 255
			d := out.Pix[y*out.Stride+x*4:]
			for c := range 3 {
				d[c] = mediatexpack.QuantizeU8((float64(s[c])*a + bg*(1-a)) / 255)
			}
			d[3] = 255
		}
	}
	set := func(x, y int, c color.NRGBA) {
		if x >= 0 && y >= 0 && x < w && y < h {
			out.SetNRGBA(x, y, c)
		}
	}
	for _, f := range rep.Frames {
		c := spriteSliceRowColors[f.Row%len(spriteSliceRowColors)]
		for x := f.X - 1; x <= f.X+f.W; x++ {
			set(x, f.Y-1, c)
			set(x, f.Y+f.H, c)
		}
		for y := f.Y - 1; y <= f.Y+f.H; y++ {
			set(f.X-1, y, c)
			set(f.X+f.W, y, c)
		}
	}
	red := color.NRGBA{255, 40, 40, 255}
	for _, f := range rep.Frames {
		for d := -3; d <= 3; d++ {
			set(f.AnchorX+d, f.AnchorY, red)
			set(f.AnchorX, f.AnchorY+d, red)
		}
	}
	return out
}
