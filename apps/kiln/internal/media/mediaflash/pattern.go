package mediaflash

// The pattern test follows ITU-R BT.1702-3 (11/2023), Annex 1, Guideline 2 and its Attachment 1, which repeat the Ofcom Guidance Note on Flashing Images and Regular Patterns in Television (Section 2 guidance notes, Annex 1, paragraphs 5 and 5.1), and XAG 118's spatial pattern failure:
//   - BT.1702: https://www.itu.int/rec/R-REC-BT.1702
//   - Ofcom Guidance Notes, Section 2: Harm and Offence, Issue Twelve (2017), Annex 1: https://www.ofcom.org.uk/__data/assets/pdf_file/0023/104657/Section-2-Guidance-Notes.pdf
//   - XAG 118: https://learn.microsoft.com/en-us/gaming/accessibility/xbox-accessibility-guidelines/118
//
// BT.1702 and Ofcom: "Potentially harmful regular patterning may occur if an image contains more than five light and dark pairs of clearly discernible stripes in any orientation", parallel or radial, curved or straight, or "formed by rows of repetitive elements such as polka dots"; "the difference between the luminance of the darker and lighter bars of the pattern will be the same as the difference between the darker and brighter images of a potentially harmful flash", 20 cd/m2 or more of a 200 cd/m2 peak with the darker below 160 cd/m2, which is GeneralDelta and DarkerLimit in relative luminance. Stationary stripes are limited to 40% of the screen and stripes that "change direction, oscillate, flash, or reverse in contrast" to 25%, and patterns that "obviously flow smoothly across, into, or out of the screen in one direction" are exempt.
//
// XAG 118 fails alternating high-contrast bands over "approximately 20 percent or more" of the screen whether they move or not. Where the sources disagree Kiln takes the stricter rule: every pattern that does not flow smoothly in one direction, stationary or changing, is held to the area limit (-area, 25% by default, BT.1702's limit for changing stripes and for flashes), not to BT.1702's 40% for stationary stripes. The smooth-flow exemption, which XAG does not contradict, stays.
//
// Motion is judged per patternTile tile of samples: a tile drifts when it matches the frames before and after shifted the same way by under half the stripes' shortest period, as a larger shift cannot be told from a reversal; drifting tiles are left out of the area, and a tile mixing a drifting pattern with a still one is judged.
//
// What the documents leave open Kiln settles as NSGo Game's gametest analyser does: a stripe may be a single pixel wide, since gametest compares adjacent pixels. Its other thresholds, a 0.5 luminance step between neighbours over 20% of the frame, ask far more contrast than BT.1702 and XAG 118's 10% and are not used. Regularity, which none of them quantifies, is a light-dark period within a factor of patternRegularity of the one before.

import "math"

// Pattern thresholds.
const (
	// MinPatternPairs is the fewest light-dark stripe pairs of a pattern: "more than five".
	MinPatternPairs = 6
	// MaxPatternEdge bounds the pattern samples along a frame's longer side: larger frames are box-averaged down by a whole factor, so stripes down to two pixels of a 640-pixel frame stay resolved and finer ones blend to grey.
	MaxPatternEdge = 2 * MaxGridEdge
	// patternRegularity is how much a light-dark period may differ from the one before it and still continue a regular pattern.
	patternRegularity = 1.5
	// patternMatch is the mean luminance difference under which a frame's pattern matches the next frame's, still or shifted: half a pattern's least contrast.
	patternMatch = GeneralDelta / 2
	// maxPatternShift bounds the per-frame drift, in samples, that the smooth-flow test looks for.
	maxPatternShift = 8
	// patternTile is the side, in samples, of the tiles whose motion is judged on its own, so a still pattern beside a drifting one stays still.
	patternTile = 32
	// patternSamples bounds the pattern samples a tile's motion match compares.
	patternSamples = 128
)

// Motions of a pattern.
const (
	// MotionStationary stripes stay where they are.
	MotionStationary = "stationary"
	// MotionChanging stripes change direction, oscillate, flash or reverse in contrast, or move too fast to tell which.
	MotionChanging = "changing"
	// MotionDrifting stripes flow smoothly in one direction, which BT.1702 exempts.
	MotionDrifting = "drifting"
)

// patFrame is one frame's pattern samples.
type patFrame struct {
	// lum is each sample's relative luminance, mask the samples inside a pattern (nil when none are).
	lum  []float32
	mask []bool
	// shift is the largest per-frame shift that cannot be mistaken for a reversal: under half the pattern's shortest light-dark period.
	shift int
}

// Kinds of pattern motion between two frames.
const (
	moveNone uint8 = iota // no neighbouring frame, or no pattern
	moveStill
	moveDrift
	moveChange
)

// move is how a frame's pattern moved to or from a neighbouring frame.
type move struct {
	kind   uint8
	dx, dy int8
}

// patStat is what a frame's pattern test keeps.
type patStat struct {
	// mask holds a bit for each sample inside a pattern, nil when the frame has none.
	mask []uint64
	// pairs is the most light-dark pairs of any run of stripes.
	pairs int
	// in is each tile's motion from the frame before, out to the frame after.
	in, out []move
}

// bitset packs a mask.
func bitset(mask []bool) []uint64 {
	b := make([]uint64, (len(mask)+63)/64)
	for i, m := range mask {
		if m {
			b[i/64] |= 1 << (i % 64)
		}
	}
	return b
}

// extreme is a peak or valley along a line of samples, at the first sample of its plateau.
type extreme struct {
	pos int
	v   float32
}

// lineExtremes segments a line into alternating extremes at least GeneralDelta apart, as zigzag does over time.
func lineExtremes(vals []float32, out []extreme) []extreme {
	out = out[:0]
	if len(vals) == 0 {
		return out
	}
	const d = GeneralDelta - eps
	lo, hi := extreme{0, vals[0]}, extreme{0, vals[0]}
	var cur extreme
	dir := 0
	for i, v := range vals[1:] {
		i++
		switch dir {
		case 0:
			switch {
			case float64(v-lo.v) >= d:
				out, dir, cur = append(out, lo), 1, extreme{i, v}
			case float64(hi.v-v) >= d:
				out, dir, cur = append(out, hi), -1, extreme{i, v}
			default:
				if v < lo.v {
					lo = extreme{i, v}
				}
				if v > hi.v {
					hi = extreme{i, v}
				}
			}
		case 1:
			if v > cur.v {
				cur = extreme{i, v}
			} else if float64(cur.v-v) >= d {
				out, dir, cur = append(out, cur), -1, extreme{i, v}
			}
		case -1:
			if v < cur.v {
				cur = extreme{i, v}
			} else if float64(v-cur.v) >= d {
				out, dir, cur = append(out, cur), 1, extreme{i, v}
			}
		}
	}
	if dir != 0 {
		out = append(out, cur)
	}
	return out
}

// lineRuns calls mark for every run of regular, high-contrast stripes along a line of n samples with more than five light-dark pairs: the samples [a, b) it covers, its pairs and its shortest light-dark period.
func lineRuns(ex []extreme, n int, mark func(a, b, pairs, period int)) {
	start := 0
	flush := func(end int) { // the run of extremes [start, end]
		cnt := end - start + 1
		if cnt < 2*MinPatternPairs {
			return
		}
		period := math.MaxInt
		for k := start; k+2 <= end; k++ {
			period = min(period, ex[k+2].pos-ex[k].pos)
		}
		// the end stripes' outer edges are unknown: take them as wide as their neighbours
		a := max(ex[start].pos, ex[start+1].pos-(ex[start+2].pos-ex[start+1].pos))
		b := min(n, ex[end].pos+(ex[end].pos-ex[end-1].pos))
		mark(a, b, cnt/2, period)
	}
	for j := 1; j < len(ex); j++ {
		if float64(min(ex[j-1].v, ex[j].v)) >= DarkerLimit {
			flush(j - 1)
			start = j
			continue
		}
		if j-start >= 3 {
			p0, p1 := float64(ex[j-1].pos-ex[j-3].pos), float64(ex[j].pos-ex[j-2].pos)
			if p1 > patternRegularity*p0+eps || p0 > patternRegularity*p1+eps {
				flush(j - 1)
				start = j - 2
			}
		}
	}
	if len(ex) > 0 {
		flush(len(ex) - 1)
	}
}

// findPatterns marks the samples of a w x h frame inside regular stripe patterns, scanning every row and every column: stripes at any angle cross one or the other at no more than 1.4 times their width. It returns the mask (nil when nothing is marked), the most pairs and the shortest period found.
func findPatterns(lum []float32, w, h int) ([]bool, int, int) {
	var mask []bool
	pairs, period := 0, math.MaxInt
	line := make([]float32, max(w, h))
	var ex []extreme
	for y := range h {
		ex = lineExtremes(lum[y*w:(y+1)*w], ex)
		lineRuns(ex, w, func(a, b, p, per int) {
			if mask == nil {
				mask = make([]bool, w*h)
			}
			for x := a; x < b; x++ {
				mask[y*w+x] = true
			}
			pairs, period = max(pairs, p), min(period, per)
		})
	}
	for x := range w {
		for y := range h {
			line[y] = lum[y*w+x]
		}
		ex = lineExtremes(line[:h], ex)
		lineRuns(ex, h, func(a, b, p, per int) {
			if mask == nil {
				mask = make([]bool, w*h)
			}
			for y := a; y < b; y++ {
				mask[y*w+x] = true
			}
			pairs, period = max(pairs, p), min(period, per)
		})
	}
	return mask, pairs, period
}

// shiftDirs are the directions a drift is looked for in: across, down and both diagonals.
var shiftDirs = [4][2]int{{1, 0}, {0, 1}, {1, 1}, {1, -1}}

// tiles returns the number of tiles across and down a w x h frame of samples.
func tiles(w, h int) (int, int) {
	return (w + patternTile - 1) / patternTile, (h + patternTile - 1) / patternTile
}

// motionOf matches each tile of cur's pattern against ref, unmoved and shifted by up to cur.shift samples in each direction, and returns how each moved from ref to cur; nil when cur has no pattern.
func motionOf(ref []float32, cur *patFrame, w, h int) []move {
	if cur.mask == nil {
		return nil
	}
	tw, th := tiles(w, h)
	out := make([]move, tw*th)
	var idx []int
	for t := range out {
		x0, y0 := t%tw*patternTile, t/tw*patternTile
		idx = idx[:0]
		for y := y0; y < min(y0+patternTile, h); y++ {
			for x := x0; x < min(x0+patternTile, w); x++ {
				if cur.mask[y*w+x] {
					idx = append(idx, y*w+x)
				}
			}
		}
		if len(idx) > 0 {
			out[t] = matchShift(ref, cur, idx, w, h)
		}
	}
	return out
}

// matchShift finds how the samples idx of cur moved from ref.
func matchShift(ref []float32, cur *patFrame, idx []int, w, h int) move {
	if step := (len(idx) + patternSamples - 1) / patternSamples; step > 1 {
		// one sample from each run of step, at a hashed offset so the samples do not fall in step with the stripes
		k := 0
		for i := 0; i < len(idx); i += step {
			idx[k] = idx[min(len(idx)-1, i+int(uint32(k)*2654435761>>16)%step)]
			k++
		}
		idx = idx[:k]
	}
	diff := func(dx, dy int) float64 {
		sum, n := 0.0, 0
		for _, i := range idx {
			x, y := i%w-dx, i/w-dy
			if x < 0 || y < 0 || x >= w || y >= h {
				continue
			}
			sum += math.Abs(float64(cur.lum[i] - ref[y*w+x]))
			n++
		}
		if n*2 < len(idx) {
			return math.Inf(1)
		}
		return sum / float64(n)
	}
	// the closest match wins, unmoved on a tie, so a slow drift of wide stripes is not taken for still
	best, bx, by := diff(0, 0), 0, 0
	if best == 0 {
		return move{kind: moveStill}
	}
	for d := 1; d <= min(cur.shift, maxPatternShift); d++ {
		for _, dir := range shiftDirs {
			for _, s := range [2]int{d, -d} {
				if e := diff(dir[0]*s, dir[1]*s); e < best {
					best, bx, by = e, dir[0]*s, dir[1]*s
				}
			}
		}
	}
	switch {
	case best > patternMatch+eps:
		return move{kind: moveChange}
	case bx == 0 && by == 0:
		return move{kind: moveStill}
	}
	return move{kind: moveDrift, dx: int8(bx), dy: int8(by)}
}

// reversedAll reverses every move.
func reversedAll(ms []move) []move {
	for i := range ms {
		ms[i] = ms[i].reversed()
	}
	return ms
}

// reversed is m as seen from the other frame.
func (m move) reversed() move { return move{kind: m.kind, dx: -m.dx, dy: -m.dy} }

// tileMove is ms's move for tile t, or no move when there is none.
func tileMove(ms []move, t int) move {
	if ms == nil {
		return move{}
	}
	return ms[t]
}

// motionClass judges a tile of a frame's pattern by its motion from the frame before and to the frame after: drifting when every motion it has is a drift and both point the same way, stationary when every one is still, and changing otherwise.
func motionClass(in, out move) string {
	switch {
	case in.kind == moveNone && out.kind == moveNone:
		return MotionStationary
	case (in.kind == moveDrift || in.kind == moveNone) && (out.kind == moveDrift || out.kind == moveNone):
		if in.kind == moveNone || out.kind == moveNone || int(in.dx)*int(out.dx)+int(in.dy)*int(out.dy) > 0 {
			return MotionDrifting
		}
	case (in.kind == moveStill || in.kind == moveNone) && (out.kind == moveStill || out.kind == moveNone):
		return MotionStationary
	}
	return MotionChanging
}
