package blendgpmod

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Key says when the drawing Apply evaluates is shown, for the modifiers that change over time. The zero Key evaluates them as at no particular frame: Build leaves the drawing whole.
type Key struct {
	// Shown says the drawing is the one its layer shows at Frame, the scene frame evaluated.
	Shown bool
	Frame float64
	// Start is the frame of the drawing's key and End that of the layer's next key, 0 when it has none.
	Start, End int
}

// Build settings (GreasePencilBuildModifierData).
const (
	buildRestrictTime = 1 << 0
	buildFading       = 1 << 14

	buildSequential = 0
	buildConcurrent = 1
	buildAdditive   = 2

	buildGrow   = 0
	buildShrink = 1
	buildVanish = 2

	buildAlignEnd = 1

	buildFrames     = 0
	buildPercentage = 1
	buildDrawSpeed  = 2
)

// build is the Build modifier at the frame e's key is evaluated at, which draws strokes on or erases them over Length frames from the key's frame plus Start Delay, ending at the next key when that comes first, or at a fixed Percentage; the strokes it leaves out come first, then those it builds. Sequential mode keeps the first ⌊P·t⌋ of the P points of those strokes, taken in order, at the fraction t of the way through, Shrink and Vanish ⌊P·(1 − t)⌋; Vanish first turns all their points round as Blender does (see vanish). Concurrent mode runs every stroke at once, each at the speed that builds the longest (a cyclic stroke's closing segment counted) in the time, starting together or, with End alignment, ending together, and keeps the same share of its own points, Vanish its last ones. Fading in sequential mode fades and thins the points in a band of Fade·P points at the front of the build, point k of the band [lo, hi) by (k − lo + 1)/(hi − lo + 1) times its strengths; concurrently it is noted and left out. A stroke left without points is removed. The Restrict Frame Range keeps the modifier to its frames. Build is not animated: a key the layer does not show at the frame evaluated is drawn whole, which is noted; Additive mode builds only the strokes after as many as the layer's key before has. Drawing speed timing grows strokes in sequence as they were drawn, by their recorded times sped up by the speed factor and the gaps between them shortened to the maximum gap; with other transitions or concurrently it is left out.
func build(e *Eval, md blend.Modifier) error {
	v := md.Value
	flag := v.Int("flag")
	mode, transition := v.Int("mode"), v.Int("transition")
	if mode != buildSequential && mode != buildConcurrent && mode != buildAdditive {
		return unsupported("its mode")
	}
	var t float64
	timeMode := v.Int("time_mode")
	switch timeMode {
	case buildFrames:
		if !e.Key.Shown {
			e.Note("the Build modifier %s leaves drawings not shown at the frame imported whole; it is not animated", md.Name)
			return nil
		}
		e.Note("the Build modifier %s is evaluated at frame %g; it is not animated", md.Name, e.Key.Frame)
		if flag&buildRestrictTime != 0 && (e.Key.Frame < v.Float("start_frame") || e.Key.Frame > v.Float("end_frame")) {
			return nil
		}
		start := float64(e.Key.Start) + v.Float("start_delay")
		length := v.Float("length")
		if e.Key.End > e.Key.Start {
			length = min(length, float64(e.Key.End)-start)
		}
		t = 1
		if length > 0 {
			t = (e.Key.Frame - start) / length
		}
	case buildPercentage:
		t = v.Float("percentage_fac")
	case buildDrawSpeed:
		if transition != buildGrow || mode != buildSequential || flag&buildFading != 0 {
			return unsupported("drawing speed timing but for growing strokes in sequence without fading")
		}
		if !e.Key.Shown {
			e.Note("the Build modifier %s leaves drawings not shown at the frame imported whole; it is not animated", md.Name)
			return nil
		}
		e.Note("the Build modifier %s is evaluated at frame %g; it is not animated", md.Name, e.Key.Frame)
	default:
		return unsupported("its timing")
	}
	t = max(0, min(t, 1))
	sel := e.Strokes(md)
	if len(sel) == 0 {
		return nil
	}
	in := map[int]bool{}
	for _, i := range sel {
		in[i] = true
	}
	fade := 0.0
	if flag&buildFading != 0 {
		fade = v.Float("fade_fac")
	}
	fadeOpacity, fadeThickness := v.Float("fade_opacity_strength"), v.Float("fade_thickness_strength")
	strokes := e.Drawing.Strokes
	// The strokes Build leaves out come first, as in Blender.
	var out []blend.Stroke
	var built []blend.Stroke
	// Additive mode builds only the strokes after those the layer's key before showed.
	prev := 0
	if mode == buildAdditive {
		mode = buildSequential
		prev = e.previousStrokes()
	}
	for i, s := range strokes {
		if in[i] && i >= prev {
			built = append(built, s)
		} else {
			out = append(out, s)
		}
	}
	if len(built) == 0 {
		e.Drawing.Strokes = out
		return nil
	}
	if timeMode == buildDrawSpeed {
		if built[0].DeltaTime == nil {
			return unsupported("drawing speed timing for strokes with no recorded times")
		}
		fps := 24.0
		if md.Scene != nil && md.Scene.FPS > 0 {
			fps = md.Scene.FPS
		}
		at := (e.Key.Frame - float64(e.Key.Start)) / fps * v.Float("speed_fac")
		for _, s := range drawn(built, at, v.Float("speed_maxgap")) {
			if len(s.Positions) > 0 {
				out = append(out, s)
			}
		}
		e.Drawing.Strokes = out
		return nil
	}
	grow := transition == buildGrow
	// keep returns how many of n points are kept at fraction f, and the band of points [lo, hi) fading.
	keep := func(n int, f float64) (int, int, int) {
		if !grow {
			f = 1 - f
		}
		fn := float64(n)
		if fade <= 0 {
			k := int(math.Floor(fn * f))
			return k, k, k
		}
		band := fade * fn
		front := (fn + band) * f
		hi := int(math.Floor(front))
		lo := max(int(math.Ceil(front-band)), 0)
		return min(hi, n), lo, hi
	}
	// add appends stroke s keeping its points from..from+n, the point numbered first+k across the strokes faded when it falls in [lo, hi).
	add := func(s blend.Stroke, from, n, lo, hi, first int) {
		if n <= 0 {
			return
		}
		ps := points(&s)[from : from+n]
		for k := range ps {
			g := first + k
			if g >= lo && g < hi {
				x := float64(g-lo+1) / float64(hi-lo+1)
				ps[k].opacity *= 1 - fadeOpacity*x
				ps[k].radius *= 1 - fadeThickness*x
			}
		}
		setPoints(&s, ps)
		out = append(out, s)
	}
	switch mode {
	case buildSequential:
		if transition == buildVanish {
			vanish(built)
		}
		total := 0
		for _, s := range built {
			total += len(s.Positions)
		}
		n, lo, hi := keep(total, t)
		seen := 0
		for _, s := range built {
			add(s, 0, min(len(s.Positions), n-seen), lo, hi, seen)
			seen += len(s.Positions)
		}
	case buildConcurrent:
		if fade > 0 {
			e.Note("the Build modifier %s does not fade strokes built concurrently", md.Name)
		}
		lengths := make([]float64, len(built))
		longest := 0.0
		for i, s := range built {
			ps := points(&s)
			for k := 1; k < len(ps); k++ {
				lengths[i] += dist(ps[k-1], ps[k])
			}
			if s.Cyclic && len(ps) > 1 {
				lengths[i] += dist(ps[len(ps)-1], ps[0])
			}
			longest = max(longest, lengths[i])
		}
		for i, s := range built {
			f := 1.0
			if lengths[i] > 0 {
				share := lengths[i] / longest
				if v.Int("time_alignment") == buildAlignEnd {
					f = (t - (1 - share)) / share
				} else {
					f = t / share
				}
			}
			n := int(math.Floor(float64(len(s.Positions)) * max(0, min(f, 1))))
			if !grow {
				n = int(math.Floor(float64(len(s.Positions)) * (1 - max(0, min(f, 1)))))
			}
			from := 0
			if transition == buildVanish {
				from = len(s.Positions) - n
			}
			add(s, from, n, 0, 0, 0)
		}
	}
	e.Drawing.Strokes = out
	return nil
}

// drawn returns strokes as far as they were drawn at time at, in seconds, by their recorded times: each stroke starts after the one before ended by the gap between when they were drawn, at most maxGap, and keeps its points drawn before at.
func drawn(strokes []blend.Stroke, at, maxGap float64) []blend.Stroke {
	out := make([]blend.Stroke, len(strokes))
	start, end, lastEnd := 0.0, 0.0, 0.0
	for i, s := range strokes {
		n := len(s.DeltaTime)
		if n == 0 || n != len(s.Positions) {
			out[i] = s
			continue
		}
		if i > 0 {
			start = end + min(float64(s.InitTime)-lastEnd, maxGap)
		}
		k := 0
		for k < n && start+float64(s.DeltaTime[k]) < at {
			k++
		}
		d := cloneStroke(s)
		ps := points(&d)
		setPoints(&d, ps[:k])
		out[i] = d
		end = start + float64(s.DeltaTime[n-1])
		lastEnd = float64(s.InitTime) + float64(s.DeltaTime[n-1])
	}
	return out
}

// previousStrokes returns how many strokes the drawing of the layer's key before e's shows, 0 when there is none.
func (e *Eval) previousStrokes() int {
	gp := e.Object.GreasePencil
	if gp == nil || e.Layer >= len(gp.Layers) {
		return 0
	}
	n := 0
	for _, k := range gp.Layers[e.Layer].Frames {
		if k.Frame < e.Key.Start && k.Drawing >= 0 && k.Drawing < len(gp.Drawings) && gp.Drawings[k.Drawing] != nil {
			n = len(gp.Drawings[k.Drawing].Strokes)
		}
	}
	return n
}

// vanish turns the points of strokes round as Blender's Vanish does: all their points in reverse order, the strokes' point counts reversed too, but each stroke keeping its own cyclic flag, material and fill.
func vanish(strokes []blend.Stroke) {
	var all []point
	var sizes []int
	for _, s := range strokes {
		all = append(all, points(&s)...)
		sizes = append(sizes, len(s.Positions))
	}
	slices.Reverse(all)
	slices.Reverse(sizes)
	for i := range strokes {
		s := cloneStroke(strokes[i])
		setPoints(&s, all[:sizes[i]])
		all = all[sizes[i]:]
		strokes[i] = s
	}
}

// Time Offset settings (GreasePencilTimeModifierData).
const (
	timeKeepLoop    = 1 << 0
	timeCustomRange = 1 << 1

	timeNormal   = 0
	timeReverse  = 1
	timeFix      = 2
	timePingPong = 3
	timeChain    = 4

	segmentReverse  = 1
	segmentPingPong = 2
)

// Frame returns the frame whose drawing layer li of Grease Pencil object o shows at scene frame frame, after the object's Time Offset modifiers on in the viewport that let the layer in, and notes on what it evaluates differently from Blender. Normal mode shows frame f = ⌊frame·Scale + Offset⌋, Reverse frame end + start − f, and Ping Pong runs forwards and back over the frame range from f; with Keep Loop, or in Reverse and Ping Pong, the frame wraps round the scene's frame range or the modifier's own. Fixed Frame shows frame Offset. Chain mode plays its segments' frames one a scene frame, the i-th at f - the scene's start frame, looping over them with Keep Loop and otherwise showing nothing before them and holding the last after. A second Time Offset modifier on a layer, which Blender composes in a way not matched yet, is left out.
func Frame(o *blend.Object, li int, frame float64, sceneStart, sceneEnd int) (float64, []string) {
	e := &Eval{Object: o, Layer: li, Drawing: &blend.Drawing{}}
	done := false
	for _, md := range o.Modifiers {
		if !md.Viewport || md.Kind != "greasepenciltime" {
			continue
		}
		e.Drawing.Strokes = []blend.Stroke{{}}
		if len(e.Strokes(md)) == 0 {
			continue
		}
		if done {
			e.Note("the Time Offset modifier %s is left out: only the first Time Offset modifier on a layer is evaluated", md.Name)
			continue
		}
		v := md.Value
		flag := v.Int("flag")
		sfra, efra := float64(sceneStart), float64(sceneEnd)
		if flag&timeCustomRange != 0 {
			sfra, efra = v.Float("sfra"), v.Float("efra")
		}
		efra = max(efra, sfra)
		f := math.Floor(frame*v.Float("frame_scale") + v.Float("offset"))
		switch v.Int("mode") {
		case timeNormal:
			if flag&timeKeepLoop != 0 {
				f = wrap(f-sfra, efra-sfra+1) + sfra
			}
		case timeReverse:
			f = wrap(efra-f, efra-sfra+1) + sfra
		case timeFix:
			f = v.Float("offset")
		case timePingPong:
			span := efra - sfra
			if span <= 0 {
				f = sfra
				break
			}
			u := wrap(f-sfra, 2*span)
			if u > span {
				u = 2*span - u
			}
			f = sfra + u
		case timeChain:
			seq := chainFrames(v)
			if len(seq) == 0 {
				continue
			}
			i := int(f) - sceneStart
			switch {
			case flag&timeKeepLoop != 0:
				i = int(wrap(float64(i), float64(len(seq))))
			case i < 0:
				// Before the chain starts the layer shows nothing.
				frame, done = math.Inf(-1), true
				continue
			default:
				i = min(i, len(seq)-1)
			}
			f = float64(seq[i])
		default:
			e.Note("the Time Offset modifier %s is left out: its mode is not evaluated", md.Name)
			continue
		}
		frame, done = f, true
	}
	return frame, e.notes
}

// chainFrames returns the frames a Time Offset modifier in Chain mode plays, one a scene frame: each segment's frames from its lower to its higher end, backwards in Reverse, there and back without repeating the ends in Ping Pong, as many times as it repeats.
func chainFrames(v blend.Value) []int {
	segs := v.Elems("segments_array")
	segs = segs[:min(len(segs), max(0, int(v.Int("segments_num"))))]
	var out []int
	for _, s := range segs {
		lo, hi := int(s.Int("segment_start")), int(s.Int("segment_end"))
		lo, hi = min(lo, hi), max(lo, hi)
		var one []int
		for f := lo; f <= hi; f++ {
			one = append(one, f)
		}
		switch s.Int("segment_mode") {
		case segmentReverse:
			slices.Reverse(one)
		case segmentPingPong:
			for f := hi - 1; f > lo; f-- {
				one = append(one, f)
			}
		}
		for range max(1, int(s.Int("segment_repeat"))) {
			out = append(out, one...)
		}
	}
	return out
}

// wrap returns x modulo n in [0, n).
func wrap(x, n float64) float64 {
	if n <= 0 {
		return 0
	}
	return x - n*math.Floor(x/n)
}
