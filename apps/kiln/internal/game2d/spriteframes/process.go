package spriteframes

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	ngsf "github.com/nsgo-dev/nsgo-game/pkg/tooling/spriteframes"
)

// Key, loop and anchor modes.
const (
	KeyAuto            = "auto"
	KeyNone            = "none"
	LoopAuto           = "auto"
	LoopNone           = "none"
	AnchorBottomCenter = string(ngsf.AnchorBottomCenter)
	AnchorCenter       = string(ngsf.AnchorCenter)
	AnchorNone         = "none"
)

// DefaultFPS is the frame rate of PNG frames when neither -fps nor a manifest.json gives one.
const DefaultFPS = 12

// Thresholds of the findings.
const (
	// SeamRatioLimit is the seam ratio above which the loop's jump back is reported: the jump from the last frame to the first changes the picture more than twice as much as the source's own step there.
	SeamRatioLimit = 2.0
	// SeamStill is the seam score at or below which a seam counts as smooth even when the frames barely move.
	SeamStill = 0.01
	// ResidueLimit is the number of a frame's spill band pixels (see SpillBand) that may keep the key's tint, as a fraction of its edge pixels before it is reported.
	ResidueLimit = 0.02
	// DriftLimit is the fraction of the cell's width the subject may wander, at least DriftMinPixels pixels, before it is reported.
	DriftLimit     = 0.1
	DriftMinPixels = 2.0
)

// Options are the steps Process runs; the zero value of a step's field turns it off except where noted.
type Options struct {
	// Key is KeyAuto (the median colour of every frame's border, skipped when the border is already transparent), KeyNone, or a colour as #rrggbb or green, blue, magenta, black or white.
	Key string
	// Tolerance, Softness and Despill are ngsf.KeyOptions' as fractions from 0 to 1 of an RGB distance of 255 and of full strength.
	Tolerance, Softness, Despill float64
	// Loop is LoopAuto (ngsf.LoopSeam), LoopNone or start:end, the frames start to end-1 numbered from 0.
	Loop string
	// MinLoop and MaxLoop bound an automatic loop; MinLoop 0 is a quarter of the frames (at least 2), MaxLoop 0 no limit.
	MinLoop, MaxLoop int
	// Anchor is AnchorBottomCenter, AnchorCenter or AnchorNone.
	Anchor string
	// Trim crops every frame to the union of their opaque bounding boxes.
	Trim bool
	// Height scales the frames to this many pixels high, or Scale by this factor, with nearest-neighbour sampling; 0 keeps the size.
	Height int
	Scale  float64
	// FPS replaces the source's timing; 0 keeps a GIF's delays, then a manifest.json's frame rate, then DefaultFPS.
	FPS float64
	// Dedupe merges consecutive frames whose final pixels are identical into one frame showing for their total time.
	Dedupe bool
}

// Frame is one frame of the flipbook.
type Frame struct {
	Image *image.NRGBA `json:"-"`
	// Source are the 0-based input frames it shows, more than one when Dedupe merged them.
	Source     []int `json:"source"`
	DurationMs int   `json:"durationMs"`
}

// KeyReport says how the backdrop was keyed.
type KeyReport struct {
	Mode      string  `json:"mode"`
	Color     string  `json:"color,omitempty"`
	Tolerance float64 `json:"tolerance,omitempty"`
	Softness  float64 `json:"softness,omitempty"`
	Despill   float64 `json:"despill,omitempty"`
	// Residue is the most spill band pixels of a frame that keep the key's tint, as a fraction of its edge pixels.
	Residue float64 `json:"residue"`
	// ResidueFrames are the 0-based input frames over ResidueLimit.
	ResidueFrames []int `json:"residueFrames,omitempty"`
}

// LoopReport is the loop kept: input frames Start to End-1.
type LoopReport struct {
	Mode  string `json:"mode"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	// SeamScore is the change, from 0 to 1, between the last frame and the first that the loop jumps back to; SeamStep is the change the source makes from that last frame to the frame after it (the median step between the loop's frames when the loop ends the source); SeamRatio is the score over the step, 1 for a seam as smooth as the source's own motion.
	SeamScore float64 `json:"seamScore"`
	SeamStep  float64 `json:"seamStep"`
	SeamRatio float64 `json:"seamRatio"`
}

// AnchorOffset is where one input frame's opaque bounding box Box ([x, y, w, h] in its canvas) went in the anchored cell: Shift is the move from the canvas to the cell.
type AnchorOffset struct {
	Frame int    `json:"frame"`
	Box   [4]int `json:"box"`
	Shift [2]int `json:"shift"`
}

// AnchorReport says how the subject was held in place.
type AnchorReport struct {
	Mode string `json:"mode"`
	// Pivot is the anchor as a fraction of the cell, which the atlas metadata gives every frame.
	Pivot *[2]float64 `json:"pivot,omitempty"`
	// Drift is how far, in pixels of the cell before scaling, the subject's centre of mass wanders across the loop (with AnchorNone, its bounding box's bottom centre), and DriftFrames the 0-based input frames farthest out.
	Drift       float64        `json:"drift"`
	DriftFrames []int          `json:"driftFrames,omitempty"`
	Offsets     []AnchorOffset `json:"offsets,omitempty"`
}

// Report is what Process did.
type Report struct {
	Source    string `json:"source"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	FramesIn  int    `json:"framesIn"`
	FramesOut int    `json:"framesOut"`
	// FPS is the frame rate the timing came from, 0 for a GIF's own delays.
	FPS    float64      `json:"fps"`
	Key    KeyReport    `json:"key"`
	Loop   LoopReport   `json:"loop"`
	Anchor AnchorReport `json:"anchor"`
	// Trim is the union bounding box [x, y, w, h] the frames were cropped to, in the cell before scaling.
	Trim *[4]int `json:"trim,omitempty"`
	// Cell is the frames' size before scaling, Size after.
	Cell       [2]int `json:"cell"`
	Size       [2]int `json:"size"`
	DurationMs int    `json:"durationMs"`
}

// Result is the flipbook and its report.
type Result struct {
	Frames []Frame
	Report Report
}

// Process runs the steps opts turns on over seq's frames, in order: key, anchor, loop, trim, scale and dedupe.
func Process(seq *Sequence, opts Options) (*Result, error) {
	if seq == nil || len(seq.Frames) == 0 {
		return nil, fmt.Errorf("no frames")
	}
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	n := len(seq.Frames)
	rep := Report{Source: seq.Source, Width: seq.Frames[0].Rect.Dx(), Height: seq.Frames[0].Rect.Dy(), FramesIn: n}
	durations, fps := frameDurations(seq, opts.FPS)
	rep.FPS = fps

	frames := seq.Frames
	var err error
	if frames, rep.Key, err = keyFrames(frames, opts); err != nil {
		return nil, err
	}

	rep.Anchor.Mode = opts.Anchor
	var boxes []image.Rectangle
	if opts.Anchor != AnchorNone {
		boxes = make([]image.Rectangle, n)
		for i, f := range frames {
			if boxes[i] = alphaBounds(f); boxes[i].Empty() {
				return nil, fmt.Errorf("input frame %d is fully transparent after keying, so it cannot be anchored: lower -tolerance or use -anchor none", i)
			}
		}
		if frames, err = ngsf.Anchor(frames, ngsf.AnchorMode(opts.Anchor)); err != nil {
			return nil, err
		}
	}

	start, end := 0, n
	rep.Loop.Mode = LoopNone
	switch {
	case opts.Loop == LoopAuto:
		minLoop := opts.MinLoop
		if minLoop == 0 {
			minLoop = max(2, n/4)
		}
		if n <= max(minLoop, 2) {
			return nil, fmt.Errorf("-loop auto needs more than %d frames to choose a loop of at least %d, got %d: use -loop none or a smaller -min-loop", max(minLoop, 2), max(minLoop, 2), n)
		}
		if start, end, _, err = ngsf.LoopSeam(frames, ngsf.SeamOptions{MinFrames: minLoop, MaxFrames: opts.MaxLoop}); err != nil {
			return nil, err
		}
		rep.Loop.Mode = LoopAuto
	case opts.Loop != LoopNone:
		start, end, _ = parseRange(opts.Loop)
		if end > n {
			return nil, fmt.Errorf("-loop %s ends past the %d input frames", opts.Loop, n)
		}
		rep.Loop.Mode = "range"
	}
	rep.Loop.Start, rep.Loop.End = start, end
	loop := frames[start:end]
	rep.Loop.SeamScore, rep.Loop.SeamStep, rep.Loop.SeamRatio = seam(frames, start, end)

	if opts.Anchor != AnchorNone {
		cell := loop[0].Rect
		for i := start; i < end; i++ {
			b := boxes[i]
			dx := (cell.Dx() - b.Dx()) / 2
			dy := cell.Dy() - b.Dy()
			if opts.Anchor == AnchorCenter {
				dy /= 2
			}
			rep.Anchor.Offsets = append(rep.Anchor.Offsets, AnchorOffset{Frame: i, Box: [4]int{b.Min.X, b.Min.Y, b.Dx(), b.Dy()}, Shift: [2]int{dx - b.Min.X, dy - b.Min.Y}})
		}
		pivot := [2]float64{0.5, 1}
		if opts.Anchor == AnchorCenter {
			pivot[1] = 0.5
		}
		rep.Anchor.Pivot = &pivot
	}
	rep.Anchor.Drift, rep.Anchor.DriftFrames = drift(loop, opts.Anchor, start)

	if opts.Trim {
		var u image.Rectangle
		for _, f := range loop {
			u = u.Union(alphaBounds(f))
		}
		if u.Empty() {
			return nil, fmt.Errorf("every frame of the loop is fully transparent, so there is nothing to trim to")
		}
		cropped := make([]*image.NRGBA, len(loop))
		for i, f := range loop {
			cropped[i] = crop(f, u)
		}
		loop = cropped
		rep.Trim = &[4]int{u.Min.X, u.Min.Y, u.Dx(), u.Dy()}
	}
	cw, ch := loop[0].Rect.Dx(), loop[0].Rect.Dy()
	rep.Cell = [2]int{cw, ch}
	w, h := cw, ch
	switch {
	case opts.Height > 0:
		h = opts.Height
		w = max(1, int(math.Round(float64(cw)*float64(h)/float64(ch))))
	case opts.Scale > 0:
		w, h = max(1, int(math.Round(float64(cw)*opts.Scale))), max(1, int(math.Round(float64(ch)*opts.Scale)))
	}
	if w != cw || h != ch {
		if loop, err = ngsf.ResizeNearest(loop, w, h); err != nil {
			return nil, err
		}
	}
	rep.Size = [2]int{w, h}

	var out []Frame
	for i, f := range loop {
		src := start + i
		if opts.Dedupe && len(out) > 0 && bytes.Equal(out[len(out)-1].Image.Pix, f.Pix) {
			last := &out[len(out)-1]
			last.Source = append(last.Source, src)
			last.DurationMs += durations[src]
			continue
		}
		out = append(out, Frame{Image: f, Source: []int{src}, DurationMs: durations[src]})
	}
	rep.FramesOut = len(out)
	for _, f := range out {
		rep.DurationMs += f.DurationMs
	}
	return &Result{Frames: out, Report: rep}, nil
}

// Validate checks the options before any frame is read.
func (o Options) Validate() error {
	if o.Key != KeyAuto && o.Key != KeyNone {
		if _, err := ParseKeyColor(o.Key); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		name string
		v    float64
	}{{"tolerance", o.Tolerance}, {"softness", o.Softness}, {"despill", o.Despill}} {
		if math.IsNaN(f.v) || f.v < 0 || f.v > 1 {
			return fmt.Errorf("-%s must be between 0 and 1, got %v", f.name, f.v)
		}
	}
	if o.Loop != LoopAuto && o.Loop != LoopNone {
		if _, _, err := parseRange(o.Loop); err != nil {
			return err
		}
	}
	if o.MinLoop < 0 || o.MaxLoop < 0 || (o.MaxLoop > 0 && o.MaxLoop < max(o.MinLoop, 2)) {
		return fmt.Errorf("-min-loop and -max-loop must not be negative, and -max-loop at least -min-loop and 2, got %d and %d", o.MinLoop, o.MaxLoop)
	}
	switch o.Anchor {
	case AnchorBottomCenter, AnchorCenter, AnchorNone:
	default:
		return fmt.Errorf("-anchor must be %s, %s or %s, got %q", AnchorBottomCenter, AnchorCenter, AnchorNone, o.Anchor)
	}
	if o.Height < 0 || math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) || o.Scale < 0 || (o.Height > 0 && o.Scale > 0) {
		return fmt.Errorf("give -height in pixels above 0 or -scale above 0, not both, got %d and %v", o.Height, o.Scale)
	}
	if math.IsNaN(o.FPS) || math.IsInf(o.FPS, 0) || o.FPS < 0 || o.FPS > 1000 {
		return fmt.Errorf("-fps must be between 0 and 1000, got %v", o.FPS)
	}
	return nil
}

// parseRange reads start:end, 0 <= start < end - 1.
func parseRange(s string) (start, end int, err error) {
	a, b, ok := strings.Cut(strings.TrimSpace(s), ":")
	start, errA := strconv.Atoi(strings.TrimSpace(a))
	end, errB := strconv.Atoi(strings.TrimSpace(b))
	if !ok || errA != nil || errB != nil || start < 0 || end < start+2 {
		return 0, 0, fmt.Errorf("-loop must be auto, none or start:end keeping frames start to end-1 (at least 2, numbered from 0), got %q", s)
	}
	return start, end, nil
}

// ParseKeyColor reads a key colour as kiln texchroma does (mediatexpack.ParseTexChromaKey): #rrggbb or green, blue, magenta, black or white.
func ParseKeyColor(s string) (color.NRGBA, error) {
	v, err := mediatexpack.ParseTexChromaKey(s)
	if err == nil && v != mediatexpack.TexChromaKeyAuto {
		if x, perr := strconv.ParseUint(v[1:], 16, 32); perr == nil {
			return color.NRGBA{uint8(x >> 16), uint8(x >> 8), uint8(x), 255}, nil
		}
	}
	return color.NRGBA{}, fmt.Errorf("-key must be auto, none, green, blue, magenta, black, white or #rrggbb, got %q", s)
}

// frameDurations returns each input frame's time in milliseconds and the frame rate it came from (0 for a GIF's delays). Times from a frame rate are rounded so their running total stays on the rate's clock.
func frameDurations(seq *Sequence, fps float64) ([]int, float64) {
	n := len(seq.Frames)
	if fps == 0 && seq.Source == SourceGIF && len(seq.Durations) == n {
		return slices.Clone(seq.Durations), 0
	}
	if fps == 0 {
		fps = DefaultFPS
		if seq.FPS > 0 {
			fps = float64(seq.FPS)
		}
	}
	out := make([]int, n)
	for i := range out {
		out[i] = max(1, int(math.Round(float64(i+1)*1000/fps))-int(math.Round(float64(i)*1000/fps)))
	}
	return out, fps
}

// keyFrames removes the backdrop opts.Key names with ngsf.ChromaKey and measures the key's tint left on the edges.
func keyFrames(frames []*image.NRGBA, opts Options) ([]*image.NRGBA, KeyReport, error) {
	rep := KeyReport{Mode: opts.Key}
	var key color.NRGBA
	switch opts.Key {
	case KeyNone:
		return frames, rep, nil
	case KeyAuto:
		var ok bool
		if key, ok = borderColor(frames); !ok {
			rep.Mode = "transparent"
			return frames, rep, nil
		}
	default:
		key, _ = ParseKeyColor(opts.Key)
		rep.Mode = "color"
	}
	rep.Color = fmt.Sprintf("#%02x%02x%02x", key.R, key.G, key.B)
	rep.Tolerance, rep.Softness, rep.Despill = opts.Tolerance, opts.Softness, opts.Despill
	ko := ngsf.KeyOptions{Color: key, Tolerance: unit8(opts.Tolerance), Softness: unit8(opts.Softness), Despill: opts.Despill}
	keyed, err := ngsf.ChromaKey(frames, ko)
	if err != nil {
		return nil, rep, err
	}
	for i, f := range keyed {
		decontaminate(frames[i], f, key, opts.Despill)
		despillBand(f, key, opts.Despill)
		clearTransparent(f)
		r := residue(f, key, float64(ko.Tolerance)+float64(ko.Softness))
		rep.Residue = max(rep.Residue, round6(r))
		if r > ResidueLimit {
			rep.ResidueFrames = append(rep.ResidueFrames, i)
		}
	}
	return keyed, rep, nil
}

func unit8(v float64) uint8 { return uint8(math.Round(min(1, v) * 255)) }

// borderColor is the per-channel median of the opaque pixels on every frame's one-pixel border, and false when fewer than half of them are opaque, as for frames already cut out.
func borderColor(frames []*image.NRGBA) (color.NRGBA, bool) {
	var rs, gs, bs []uint8
	total := 0
	for _, f := range frames {
		b := f.Rect
		visit := func(x, y int) {
			total++
			p := f.NRGBAAt(x, y)
			if p.A >= 128 {
				rs, gs, bs = append(rs, p.R), append(gs, p.G), append(bs, p.B)
			}
		}
		for x := b.Min.X; x < b.Max.X; x++ {
			visit(x, b.Min.Y)
			if b.Dy() > 1 {
				visit(x, b.Max.Y-1)
			}
		}
		for y := b.Min.Y + 1; y < b.Max.Y-1; y++ {
			visit(b.Min.X, y)
			if b.Dx() > 1 {
				visit(b.Max.X-1, y)
			}
		}
	}
	if 2*len(rs) < total {
		return color.NRGBA{}, false
	}
	med := func(v []uint8) uint8 {
		slices.Sort(v)
		return v[len(v)/2]
	}
	return color.NRGBA{med(rs), med(gs), med(bs), 255}, true
}

// MixOffLine is how far, in RGB units, an edge pixel may lie from the line between its subject colour and the key for decontaminate to read it as a mix of the two.
const MixOffLine = 24

// SpillBand is how many pixels in from the matte's edge despill reaches. ngsf.ChromaKey despills only pixels it left partly transparent and opaque pixels beside a fully transparent one, but an anti-aliased edge mixes the backdrop into a pixel or two further in, behind the partly transparent ones, and those keep the key's tint.
const SpillBand = 2

// spillBand marks f's visible pixels within SpillBand pixels (in both axes) of a pixel that is not opaque, and, in inner, those of them ngsf.ChromaKey did not despill: opaque, with no fully transparent 4-neighbour.
func spillBand(f *image.NRGBA) (band, inner []bool) {
	b := f.Rect
	w, h := b.Dx(), b.Dy()
	alpha := func(x, y int) uint8 { return f.Pix[f.PixOffset(b.Min.X+x, b.Min.Y+y)+3] }
	band, inner = make([]bool, w*h), make([]bool, w*h)
	for y := range h {
		for x := range w {
			if alpha(x, y) == 255 {
				continue
			}
			for dy := -SpillBand; dy <= SpillBand; dy++ {
				for dx := -SpillBand; dx <= SpillBand; dx++ {
					if qx, qy := x+dx, y+dy; qx >= 0 && qy >= 0 && qx < w && qy < h && alpha(qx, qy) > 0 {
						band[qy*w+qx] = true
					}
				}
			}
		}
	}
	for y := range h {
		for x := range w {
			i := y*w + x
			if !band[i] || alpha(x, y) != 255 {
				continue
			}
			inner[i] = true
			for _, q := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
				if q[0] >= 0 && q[1] >= 0 && q[0] < w && q[1] < h && alpha(q[0], q[1]) == 0 {
					inner[i] = false
					break
				}
			}
		}
	}
	return band, inner
}

// decontaminate takes the backdrop back out of f's spill band, as Photoshop's Decontaminate Colors and Keylight's edge colour correction do. An anti-aliased edge pixel C of src mixes the subject's colour with the key K; S, the colour of an opaque pixel of f outside the band within SpillBand+2 (the one C lies nearest the line to K from), stands in for the subject's, and the share of K in C is its projection f onto the line from S to K. The pixel's colour becomes C less f times K-S, which leaves S plus whatever C had that is neither, and its alpha at most 1-f of opaque, so the mix reads as partial coverage instead of an olive or teal fringe that despill alone leaves (pulling the key channel down only to the larger of the other two turns red-on-green yellow and purple-on-green teal). strength blends from f's colour and alpha to the result. Pixels with no such S, or whose S is near the key, are left to despill. NSGo Game's ChromaKey leaves this fringe itself: https://github.com/nsgo-dev/nsgo-game/issues/4153
func decontaminate(src, f *image.NRGBA, key color.NRGBA, strength float64) {
	if strength == 0 {
		return
	}
	band, _ := spillBand(f)
	b := f.Rect
	w, h := b.Dx(), b.Dy()
	off := func(img *image.NRGBA, x, y int) int { return img.PixOffset(img.Rect.Min.X+x, img.Rect.Min.Y+y) }
	interior := func(x, y int) bool { return !band[y*w+x] && f.Pix[off(f, x, y)+3] == 255 }
	k := [3]float64{float64(key.R), float64(key.G), float64(key.B)}
	type fix struct {
		i int
		c [3]uint8
		a uint8
	}
	ki := dominant(key)
	var fixes []fix
	const reach = SpillBand + 2
	for i, in := range band {
		if !in {
			continue
		}
		x, y := i%w, i/w
		cp := src.Pix[off(src, x, y):]
		c := [3]float64{float64(cp[0]), float64(cp[1]), float64(cp[2])}
		// S is the interior pixel within reach that C lies nearest the line from it to K, the nearer on a tie, so a thin region beside another picks its own colour.
		var sc [3]float64
		share, bestOff, bestDist := 0.0, math.Inf(1), math.Inf(1)
		for dy := -reach; dy <= reach; dy++ {
			for dx := -reach; dx <= reach; dx++ {
				qx, qy := x+dx, y+dy
				if qx < 0 || qy < 0 || qx >= w || qy >= h || !interior(qx, qy) {
					continue
				}
				sp := f.Pix[off(f, qx, qy):]
				cand := [3]float64{float64(sp[0]), float64(sp[1]), float64(sp[2])}
				var dot, dd float64
				for ch := range 3 {
					dot += (c[ch] - cand[ch]) * (k[ch] - cand[ch])
					dd += (k[ch] - cand[ch]) * (k[ch] - cand[ch])
				}
				if dd < 40*40 {
					continue
				}
				sh := min(1, max(0, dot/dd))
				var off2 float64
				for ch := range 3 {
					e := c[ch] - cand[ch] - sh*(k[ch]-cand[ch])
					off2 += e * e
				}
				dist := float64(dx*dx + dy*dy)
				if off2 < bestOff || (off2 == bestOff && dist < bestDist) {
					sc, share, bestOff, bestDist = cand, sh, off2, dist
				}
			}
		}
		fp := f.Pix[off(f, x, y):]
		// C must lie near the line from S to K. When it lies near none, as in a region too thin to have an interior (a tuft of hair) or a hard pixel-art edge beside another region, it keeps its colour unless its key channel leads the other two; then that channel is pulled down to their mean, which keeps the region's hue where pulling it to their larger would leave it olive or teal.
		if bestOff > MixOffLine*MixOffLine {
			lead := c[ki] - max(c[(ki+1)%3], c[(ki+2)%3])
			if lead <= 0 {
				continue
			}
			mean := (c[(ki+1)%3] + c[(ki+2)%3]) / 2
			out := fix{i: i, a: fp[3]}
			for ch := range 3 {
				clean := c[ch]
				if ch == ki {
					clean = mean
				}
				out.c[ch] = uint8(math.Round(float64(fp[ch]) + strength*(clean-float64(fp[ch]))))
			}
			fixes = append(fixes, out)
			continue
		}
		var out fix
		out.i = i
		for ch := range 3 {
			clean := min(255, max(0, c[ch]-share*(k[ch]-sc[ch])))
			out.c[ch] = uint8(math.Round(float64(fp[ch]) + strength*(clean-float64(fp[ch]))))
		}
		a := float64(fp[3])
		out.a = uint8(math.Round(a + strength*(min(a, 255*(1-share))-a)))
		fixes = append(fixes, out)
	}
	// Every pixel is judged from f as keyed, so the order of the fixes does not matter.
	for _, fx := range fixes {
		p := f.Pix[off(f, fx.i%w, fx.i/w):]
		p[0], p[1], p[2], p[3] = fx.c[0], fx.c[1], fx.c[2], fx.a
	}
}

// despillBand pulls the key's strongest channel down towards the larger of the other two, by strength, on the band pixels ngsf.ChromaKey's despill skipped, as it does on its own edge pixels.
func despillBand(f *image.NRGBA, key color.NRGBA, strength float64) {
	if strength == 0 {
		return
	}
	k := dominant(key)
	_, inner := spillBand(f)
	for i, in := range inner {
		if !in {
			continue
		}
		p := f.Pix[f.PixOffset(f.Rect.Min.X+i%f.Rect.Dx(), f.Rect.Min.Y+i/f.Rect.Dx()):]
		limit := max(p[(k+1)%3], p[(k+2)%3])
		if p[k] > limit {
			p[k] -= uint8(math.Round(float64(p[k]-limit) * strength))
		}
	}
}

// clearTransparent zeroes the colour of f's fully transparent pixels, which still hold the backdrop's, so an engine filtering the atlas does not bleed it into the edges.
func clearTransparent(f *image.NRGBA) {
	for p := 0; p < len(f.Pix); p += 4 {
		if f.Pix[p+3] == 0 {
			f.Pix[p], f.Pix[p+1], f.Pix[p+2] = 0, 0, 0
		}
	}
}

// dominant is the index of c's strongest channel, the first on a tie, as ngsf.ChromaKey's despill picks it.
func dominant(c color.NRGBA) int {
	k, v := 0, c.R
	if c.G > v {
		k, v = 1, c.G
	}
	if c.B > v {
		k = 2
	}
	return k
}

// ResidueLead is how far, out of 255, a band pixel's key channel may lead the other two before it counts as tinted.
const ResidueLead = 8

// residue is how many of f's spill band pixels (visible pixels within SpillBand of a pixel that is not opaque, partly transparent ones included) keep the key's tint, as a fraction of its edge pixels (partly transparent, or beside a pixel that is not opaque), so a fringe a pixel or two deep counts against the outline's length: for a coloured key, its strongest channel leading the other two by more than ResidueLead; for a grey key (black or white), a colour within reach of the key's ramp plus a fifth of 255.
func residue(f *image.NRGBA, key color.NRGBA, reach float64) float64 {
	k := [3]float64{float64(key.R), float64(key.G), float64(key.B)}
	ki := dominant(key)
	lead := k[ki] - max(k[(ki+1)%3], k[(ki+2)%3])
	band, _ := spillBand(f)
	w, h := f.Rect.Dx(), f.Rect.Dy()
	at := func(x, y int) []uint8 { return f.Pix[f.PixOffset(f.Rect.Min.X+x, f.Rect.Min.Y+y):] }
	edges, tinted := 0, 0
	for i, in := range band {
		if !in {
			continue
		}
		x, y := i%w, i/w
		p := at(x, y)
		edge := p[3] < 255
		for _, q := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
			if !edge && q[0] >= 0 && q[1] >= 0 && q[0] < w && q[1] < h && at(q[0], q[1])[3] < 255 {
				edge = true
			}
		}
		if edge {
			edges++
		}
		c := [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
		if lead >= 64 {
			if c[ki]-max(c[(ki+1)%3], c[(ki+2)%3]) > ResidueLead {
				tinted++
			}
			continue
		}
		d := math.Sqrt((c[0]-k[0])*(c[0]-k[0]) + (c[1]-k[1])*(c[1]-k[1]) + (c[2]-k[2])*(c[2]-k[2]))
		if d < reach+51 {
			tinted++
		}
	}
	if edges == 0 {
		return 0
	}
	return min(1, float64(tinted)/float64(edges))
}

// change is how much two frames of one size differ, from 0 to 1: the mean over their pixels of the difference in alpha-weighted Rec. 601 luminance and in alpha, each over 255, averaged.
func change(a, b *image.NRGBA) float64 {
	var sum float64
	n := len(a.Pix) / 4
	for i := 0; i < len(a.Pix); i += 4 {
		pa, pb := a.Pix[i:i+4:i+4], b.Pix[i:i+4:i+4]
		la := (0.299*float64(pa[0]) + 0.587*float64(pa[1]) + 0.114*float64(pa[2])) * float64(pa[3]) / 255
		lb := (0.299*float64(pb[0]) + 0.587*float64(pb[1]) + 0.114*float64(pb[2])) * float64(pb[3]) / 255
		sum += (math.Abs(la-lb) + math.Abs(float64(pa[3])-float64(pb[3]))) / 510
	}
	return sum / float64(n)
}

// seam measures the loop frames[start:end]'s jump from its last frame back to its first against the step the source itself takes from that last frame, to frames[end]; a loop that runs to the end of the source has no such step, so the median step between its own frames stands in.
func seam(frames []*image.NRGBA, start, end int) (score, step, ratio float64) {
	if end-start < 2 {
		return 0, 0, 0
	}
	score = change(frames[end-1], frames[start])
	if end < len(frames) {
		step = change(frames[end-1], frames[end])
	} else {
		steps := make([]float64, 0, end-start-1)
		for i := start + 1; i < end; i++ {
			steps = append(steps, change(frames[i-1], frames[i]))
		}
		slices.Sort(steps)
		step = steps[len(steps)/2]
	}
	switch {
	case step > 0:
		ratio = min(score/step, 1e6)
	case score > 0:
		ratio = 1e6
	default:
		ratio = 1
	}
	return round6(score), round6(step), round6(ratio)
}

// PoorSeam reports whether a loop's seam jumps more than SeamRatioLimit steps and more than SeamStill.
func (l LoopReport) PoorSeam() bool { return l.SeamScore > SeamStill && l.SeamRatio > SeamRatioLimit }

// drift measures how far the subject wanders across frames: its alpha-weighted centre (x, and y for AnchorCenter) once anchored, or its bounding box's bottom centre with AnchorNone. It returns the largest spread in pixels and the frames (offset by first) more than half of it from the median.
func drift(frames []*image.NRGBA, mode string, first int) (float64, []int) {
	xs, ys := make([]float64, len(frames)), make([]float64, len(frames))
	for i, f := range frames {
		if mode == AnchorNone {
			b := alphaBounds(f)
			xs[i], ys[i] = float64(b.Min.X+b.Max.X)/2, float64(b.Max.Y)
			continue
		}
		var sx, sy, sw float64
		for y := f.Rect.Min.Y; y < f.Rect.Max.Y; y++ {
			for x := f.Rect.Min.X; x < f.Rect.Max.X; x++ {
				if a := float64(f.Pix[f.PixOffset(x, y)+3]); a > 0 {
					sx, sy, sw = sx+a*(float64(x)+0.5), sy+a*(float64(y)+0.5), sw+a
				}
			}
		}
		if sw > 0 {
			xs[i], ys[i] = sx/sw, sy/sw
		}
		if mode == AnchorBottomCenter {
			ys[i] = 0
		}
	}
	spread := func(v []float64) (float64, float64) {
		s := slices.Clone(v)
		slices.Sort(s)
		return s[len(s)-1] - s[0], s[len(s)/2]
	}
	dx, mx := spread(xs)
	dy, my := spread(ys)
	d := max(dx, dy)
	if d == 0 {
		return 0, nil
	}
	var far []int
	for i := range frames {
		if math.Abs(xs[i]-mx) > d/2 || math.Abs(ys[i]-my) > d/2 {
			far = append(far, first+i)
		}
	}
	return round6(d), far
}

// Drifts reports whether the subject wanders more than DriftLimit of a cell w pixels wide, and more than DriftMinPixels.
func (a AnchorReport) Drifts(w int) bool {
	return a.Drift > max(DriftMinPixels, DriftLimit*float64(w))
}

// alphaBounds is the smallest rectangle holding every pixel of img with alpha above 0, empty when there is none.
func alphaBounds(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	b := img.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)]
		x0, x1 := -1, -1
		for x := 0; x < b.Dx(); x++ {
			if row[4*x+3] != 0 {
				if x0 < 0 {
					x0 = x
				}
				x1 = x
			}
		}
		if x0 >= 0 {
			r = r.Union(image.Rect(b.Min.X+x0, y, b.Min.X+x1+1, y+1))
		}
	}
	return r
}

// crop copies r of f into a new image from the origin.
func crop(f *image.NRGBA, r image.Rectangle) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+4*r.Dx()], f.Pix[f.PixOffset(r.Min.X, r.Min.Y+y):])
	}
	return out
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
